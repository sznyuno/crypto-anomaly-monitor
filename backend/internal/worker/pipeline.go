package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

type Details = detection.Details

func Register(ctx context.Context, db *sql.DB, source string, symbols []detection.Symbol) error {
	if len(symbols) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "update symbols set is_active=false where source=$1 and is_active", source); err != nil {
		return err
	}
	for i, s := range symbols {
		if s.Address != "" {
			if _, err = tx.ExecContext(ctx, "update symbols set code=$1 where source=$2 and external_id=$3", s.Code, source, s.Address); err != nil {
				return err
			}
		}
		err = tx.QueryRowContext(ctx, `insert into symbols(code,base_asset,quote_asset,source,chain,external_id,is_active,created_at)
  values($1::text,case when $3::text='cex' then left($1,-4) else split_part($1,':',1) end,case when $3='cex' then 'USDT' else 'NATIVE_FLOW' end,$2,$3,nullif($4,''),true,now())
  on conflict(source,code) do update set is_active=true,external_id=excluded.external_id,base_asset=excluded.base_asset,chain=excluded.chain returning id`, s.Code, source, s.Chain, s.Address).Scan(&symbols[i].ID)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

const candleSQL = `with changed as (
 insert into candles_1m(symbol_id,ts,open,high,low,close,volume,trades,quote_volume)
 select $1,ts,open,high,low,close,volume,trades,quote_volume from jsonb_to_recordset($2::jsonb)
 as c(ts timestamp,open numeric(24,10),high numeric(24,10),low numeric(24,10),close numeric(24,10),volume numeric(24,10),trades int,quote_volume numeric(24,10))
 on conflict(symbol_id,ts) do update set open=excluded.open,high=excluded.high,low=excluded.low,close=excluded.close,volume=excluded.volume,trades=excluded.trades,quote_volume=excluded.quote_volume
 where (candles_1m.open,candles_1m.high,candles_1m.low,candles_1m.close,candles_1m.volume,candles_1m.trades,candles_1m.quote_volume)
 is distinct from (excluded.open,excluded.high,excluded.low,excluded.close,excluded.volume,excluded.trades,excluded.quote_volume)
 returning ts)
 select min(ts) from (
   select ts from changed
   union all
   select c.ts from jsonb_to_recordset($2::jsonb) as c(ts timestamp)
   where not exists(select from features_1m f where f.symbol_id=$1 and f.ts=c.ts)
 ) pending`

// A single transaction serializes changes to one symbol, including corrections,
// dependent features, cooldown decisions and notification records.
func Process(ctx context.Context, db *sql.DB, s detection.Symbol, candles []detection.Candle, cfg detection.Settings, now time.Time) error {
	closed := []detection.Candle{}
	for _, c := range candles {
		if c.Closed(now) {
			closed = append(closed, c)
		}
	}
	if len(closed) == 0 {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "select pg_advisory_xact_lock(87912,$1)", s.ID); err != nil {
		return err
	}
	var from sql.NullTime
	if err = tx.QueryRowContext(ctx, candleSQL, s.ID, closed).Scan(&from); err != nil {
		return err
	}
	if !from.Valid {
		return tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, `select ts,close,volume,trades,quote_volume from candles_1m where symbol_id=$1 and ts<$3 and ts>=coalesce(
 (select min(ts) from (select ts from candles_1m where symbol_id=$1 and ts<$2 order by ts desc limit 30) p),$2)
 order by ts`, s.ID, from.Time, now.UTC().Truncate(time.Minute))
	if err != nil {
		return err
	}
	defer rows.Close()
	var window []detection.Candle
	for rows.Next() {
		var c detection.Candle
		if err = rows.Scan(&c.TS, &c.Close, &c.Volume, &c.Trades, &c.Quote); err != nil {
			return err
		}
		window = append(window, c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	features := detection.Rebuild(s, window, from.Time, now)
	batch := []Details{}
	for _, f := range features {
		batch = append(batch, Details{"ts": f.TS, "r": f.Return, "v": f.Volatility, "amount": f.Volume, "meta": f.Meta})
	}
	_, err = tx.ExecContext(ctx, `insert into features_1m(symbol_id,ts,return_1m,vol_short,volume_1m,swap_count_1m,unique_traders_1m,baseline_meta)
 select $1,ts,r,v,amount,0,0,meta from jsonb_to_recordset($2::jsonb) as f(ts timestamp,r float8,v float8,amount float8,meta json)
 on conflict(symbol_id,ts) do update set return_1m=excluded.return_1m,vol_short=excluded.vol_short,volume_1m=excluded.volume_1m,baseline_meta=excluded.baseline_meta`, s.ID, batch)
	if err != nil {
		return err
	}
	history := []detection.Feature{}
	loaded := false
	age := config.Int("MAX_ALERT_FEATURE_AGE_MINUTES", 30)
	for i, f := range features {
		fresh := age <= 0 || !f.TS.Before(now.Add(-time.Duration(age)*time.Minute))
		start := f.TS.AddDate(0, 0, -cfg.Days)
		// Avoid reading a multi-day baseline for quiet minutes.
		if !loaded && detection.Eligible(s, f, cfg) {
			h, err := tx.QueryContext(ctx, `select return_1m,volume_1m,vol_short,ts from features_1m
 where symbol_id=$1 and ts >= $2 and ts < $3 and baseline_meta->>'minute_gap' is distinct from 'true'
 order by ts`, s.ID, start, f.TS)
			if err != nil {
				return err
			}
			defer h.Close()
			for h.Next() {
				var p detection.Feature
				if err = h.Scan(&p.Return, &p.Volume, &p.Volatility, &p.TS); err != nil {
					return err
				}
				history = append(history, p)
			}
			if err = h.Err(); err != nil {
				return err
			}
			loaded = true
		}
		for len(history) > 0 && history[0].TS.Before(start) {
			history = history[1:]
		}
		sig := detection.Evaluate(s, f, history, cfg)
		if err = reconcile(ctx, tx, s, f.TS, cfg.Cooldown, sig, fresh); err != nil {
			return fmt.Errorf("at %s: %w", features[i].TS, err)
		}
		if loaded && !f.MissingPreviousMinute() {
			history = append(history, f)
		}
	}
	return tx.Commit()
}

type prior struct {
	id      int
	status  string
	details Details
}

func reconcile(ctx context.Context, tx *sql.Tx, s detection.Symbol, ts time.Time, cooldown int, sig *detection.Signal, fresh bool) error {
	rows, err := tx.QueryContext(ctx, `select id,ts,anomaly_type,status,details from anomalies where symbol_id=$1 and ts between $2 and $3 order by id`, s.ID, ts.Add(-time.Minute*time.Duration(cooldown)), ts)
	if err != nil {
		return err
	}
	defer rows.Close()
	existing := map[string]prior{}
	blocked := map[string]bool{}
	for rows.Next() {
		var p prior
		var raw []byte
		var kind string
		var stamp time.Time
		if err = rows.Scan(&p.id, &stamp, &kind, &p.status, &raw); err != nil {
			return err
		}
		if stamp.Before(ts) {
			if p.status == "active" {
				blocked[kind] = true
			}
			continue
		}
		if err = json.Unmarshal(raw, &p.details); err != nil {
			return err
		}
		existing[kind] = p
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if sig != nil {
		for _, kind := range sig.Types {
			if blocked[kind] {
				continue
			}
			p, ok := existing[kind]
			delete(existing, kind)
			if !fresh && (!ok || p.status != "active") || ok && p.status == "resolved" {
				continue
			}
			d := maps.Clone(sig.Details)
			if s.Chain == "cex" && config.Enabled("ONCHAIN_HOLDER_ENRICHMENT_ENABLED", true) {
				d["holder_analysis"] = Details{"status": "pending"}
			}
			score := sig.Score
			if ok && p.status == "active" {
				if analysis, found := p.details["holder_analysis"]; found {
					d["holder_analysis"] = analysis
					boost := detection.Number(p.details, "holder_score_boost", 0)
					d["market_score"], d["market_severity"], d["holder_score_boost"] = score, detection.Severity(score), boost
					score = detection.Round(min(score+boost, 100), 4)
					d["holder_adjusted_score"], d["holder_adjusted_severity"] = score, detection.Severity(score)
				}
			}
			maps.Copy(d, detection.Confidence(score, d, sig.Types, []string{s.Source}, 1))
			if ok {
				_, err = tx.ExecContext(ctx, "update anomalies set score=$2,severity=$3,details=$4,status='active' where id=$1", p.id, score, detection.Severity(score), d)
			} else {
				err = tx.QueryRowContext(ctx, `insert into anomalies(symbol_id,ts,anomaly_type,score,severity,details,status) values($1,$2,$3,$4,$5,$6,'active') returning id`, s.ID, ts, kind, score, detection.Severity(score), d).Scan(&p.id)
			}
			if err != nil {
				return err
			}
			if !ok || p.status == "retracted" {
				if err = Queue(ctx, tx, p.id, "detected"); err != nil {
					return err
				}
			}
		}
	}
	for _, p := range existing {
		if p.status != "active" {
			continue
		}
		if _, err = tx.ExecContext(ctx, "update anomalies set status='retracted' where id=$1", p.id); err != nil {
			return err
		}
		if err = Queue(ctx, tx, p.id, "retracted"); err != nil {
			return err
		}
	}
	return nil
}

func Queue(ctx context.Context, tx *sql.Tx, id int, kind string) error {
	// now() would record the start of the transaction, before feature calculation.
	_, err := tx.ExecContext(ctx, `insert into alert_events(anomaly_id,channel,sent_at,delivery_status,payload,detected_at)
 select $1,'telegram',stamp,case when exists(select from alert_settings where telegram_enabled and telegram_bot_token<>'') then 'pending' else 'skipped' end,
 json_build_object('kind',$2::text),case when $2::text='detected' then stamp end
 from (select clock_timestamp() at time zone 'UTC' as stamp) t`, id, kind)
	return err
}
