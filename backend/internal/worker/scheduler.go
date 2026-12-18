package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/exchange"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/onchain"
)

type Feed struct {
	Source  exchange.Source
	Symbols []detection.Symbol
	Refresh time.Time
}

func (f *Feed) Collect(ctx context.Context, db *sql.DB, settings detection.Settings) error {
	now := time.Now().UTC()
	if len(f.Symbols) == 0 || !now.Before(f.Refresh) {
		symbols, err := f.Source.Discover(ctx)
		if err != nil && len(f.Symbols) == 0 {
			return err
		}
		if err == nil && len(symbols) > 0 {
			if err = Register(ctx, db, f.Source.Name(), symbols); err != nil {
				return err
			}
			f.Symbols = symbols
			f.Refresh = now.Truncate(24 * time.Hour).Add(24*time.Hour + 10*time.Minute)
		}
	}
	var wg sync.WaitGroup
	jobs := make(chan detection.Symbol, len(f.Symbols))
	errs := make(chan error, len(f.Symbols))
	for _, s := range f.Symbols {
		jobs <- s
	}
	close(jobs)
	for range min(max(1, config.Int("EXCHANGE_CONCURRENCY", 5)), len(f.Symbols)) {
		wg.Go(func() {
			for s := range jobs {
				if ctx.Err() != nil {
					return
				}
				// Capture before the request so a minute boundary during I/O cannot
				// cause an unfinished candle to be treated as closed.
				asOf := time.Now().UTC()
				candles, err := f.Source.Fetch(ctx, s)
				if err == nil {
					err = Process(ctx, db, s, candles, settings, asOf)
				}
				if err != nil {
					errs <- fmt.Errorf("%s %s: %w", s.Source, s.Code, err)
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d/%d failed: %w", len(errs), len(f.Symbols), <-errs)
	}
	return nil
}

func cleanup(ctx context.Context, db *sql.DB) error {
	cutoff := time.Now().UTC().AddDate(0, 0, -max(1, config.Int("RETENTION_DAYS", 90)))
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		"delete from alert_events where sent_at<$1 or anomaly_id in(select id from anomalies where ts<$1)",
		"delete from anomaly_holder_impacts where created_at<$1 or anomaly_id in(select id from anomalies where ts<$1)",
		"delete from anomalies where ts<$1",
		"delete from features_1m where ts<$1",
		"delete from candles_1m where ts<$1",
		"delete from token_holder_snapshots where snapshot_ts<$1",
		"delete from token_transfers where ts<$1",
	} {
		if _, err = tx.ExecContext(ctx, stmt, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Anchor polling to UTC, including after a restart or a slow cycle. With a
// 20-second interval the slots are :02, :22 and :42, leaving time for close.
func nextCollection(now time.Time, interval time.Duration) time.Time {
	const offset = 2 * time.Second
	return now.UTC().Add(-offset).Truncate(interval).Add(interval + offset)
}

func Run(ctx context.Context, db *sql.DB) error {
	// Keep a single scheduler and Telegram consumer per database.
	lock, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	var ok bool
	if err = lock.QueryRowContext(ctx, "select pg_try_advisory_lock(8103405)").Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("worker already running")
	}
	defer lock.ExecContext(context.Background(), "select pg_advisory_unlock(8103405)")
	client := &http.Client{Timeout: 15 * time.Second}
	providers := onchain.Providers(client)
	if err = onchain.Seed(ctx, db); err != nil {
		return err
	}
	var feeds []*Feed
	for name, url := range exchange.URLs {
		k := strings.ToUpper(name)
		limit := config.Int(k+"_TOP_N", 200)
		if !config.Enabled(k+"_ENABLED", true) || limit <= 0 {
			continue
		}
		m := &exchange.Market{Exchange: name, URL: config.Env(k+"_BASE_URL", url), Client: client, Limit: limit}
		m.Gate.Interval = time.Second / time.Duration(max(1, config.Int(k+"_REQUESTS_PER_SECOND", 6)))
		feeds = append(feeds, &Feed{Source: m})
	}
	for _, name := range []string{"ethereum", "solana"} {
		k := strings.ToUpper(name)
		if config.Enabled(k+"_ENABLED", false) && config.Env(k+"_WATCH_ADDRESSES", "") != "" && (name != "ethereum" || config.Env("ETHERSCAN_API_KEY", "") != "") {
			feeds = append(feeds, &Feed{Source: providers[name]})
		}
	}
	bot := Telegram{db, client, "https://api.telegram.org"}
	enrich := Enricher{db, providers}
	var wg sync.WaitGroup
	schedule := func(name string, interval time.Duration, run func(context.Context) error) {
		wg.Go(func() {
			if name == "cleanup_retention" {
				now := time.Now().UTC()
				next := now.Truncate(24 * time.Hour).Add(time.Hour)
				if !next.After(now) {
					next = next.Add(24 * time.Hour)
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(next.Sub(now)):
				}
			}
			var ticker *time.Ticker
			if name != "detect_anomalies" {
				ticker = time.NewTicker(interval)
				defer ticker.Stop()
			}
			for ctx.Err() == nil {
				if ticker == nil {
					// Recompute after each run. Missed slots never queue up.
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Until(nextCollection(time.Now(), interval))):
					}
				}
				start := time.Now().UTC()
				err := run(ctx)
				if ctx.Err() != nil {
					return
				}
				status, message := "success", ""
				if err != nil {
					status, message = "failed", err.Error()
					slog.Error(name, "err", err)
				}
				if name != "telegram_delivery" {
					_, err = db.ExecContext(ctx, "insert into system_runs(job_name,started_at,finished_at,status,message) values($1,$2,now(),$3,$4)", name, start, status, message)
					if err != nil {
						slog.Error("system_runs", "err", err)
					}
				}
				if ticker != nil {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
					}
				}
			}
		})
	}
	schedule("detect_anomalies", config.Seconds("INGEST_INTERVAL_SECONDS", 20), func(ctx context.Context) error {
		cfg, _, err := database.Settings(ctx, db)
		if err != nil {
			return err
		}
		var group sync.WaitGroup
		results := make(chan error, len(feeds))
		for _, f := range feeds {
			group.Go(func() { results <- f.Collect(ctx, db, cfg) })
		}
		group.Wait()
		close(results)
		var failures []error
		for err := range results {
			if err != nil {
				failures = append(failures, err)
			}
		}
		return errors.Join(failures...)
	})
	schedule("sync_telegram_subscribers", config.Seconds("TELEGRAM_SUBSCRIBERS_SYNC_INTERVAL_SECONDS", 20), bot.Sync)
	schedule("telegram_delivery", 2*time.Second, bot.Deliver)
	schedule("enrich_recent_holder_impacts", config.Seconds("ONCHAIN_HOLDER_ENRICHMENT_INTERVAL_SECONDS", 60), enrich.Run)
	schedule("cleanup_retention", 24*time.Hour, func(ctx context.Context) error { return cleanup(ctx, db) })
	wg.Wait()
	return nil
}
