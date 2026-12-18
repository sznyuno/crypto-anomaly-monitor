package worker

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

func TestTelegramBatchBoundaries(t *testing.T) {
	ctx := t.Context()
	db := testdb.New(t)
	if _, err := db.ExecContext(ctx, "update alert_settings set telegram_enabled=true,telegram_bot_token='test'"); err != nil {
		t.Fatal(err)
	}
	bot := Telegram{DB: db}
	minute := time.Now().UTC().Truncate(time.Minute).Add(-3 * time.Minute)
	register := func(source, code string) detection.Symbol {
		t.Helper()
		syms := []detection.Symbol{{Code: code, Source: source, Chain: "cex"}}
		if err := Register(ctx, db, source, syms); err != nil {
			t.Fatal(err)
		}
		return syms[0]
	}
	a := register("bitget_spot", "BTCUSDT")
	b := register("binance_spot", "BTCUSDT")
	c := register("bitget_spot", "ETHUSDT")
	record := func(s detection.Symbol, ts time.Time, types ...string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		sig := &detection.Signal{Types: types, Details: Details{}, Score: 80}
		if err = reconcile(ctx, tx, s, ts, 0, sig, true); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(s detection.Symbol, ts time.Time, kind string, want int) noticeBatch {
		t.Helper()
		batch, err := bot.nextBatch(ctx)
		if err != nil || len(batch) != want {
			t.Fatal(err, batch)
		}
		for _, n := range batch {
			if n.Code != s.Code || n.Source != s.Source || !n.TS.Equal(ts) || n.Kind != kind {
				t.Fatal(n)
			}
		}
		if err = bot.finishBatch(ctx, batch, "sent", 1, 0); err != nil {
			t.Fatal(err)
		}
		return batch
	}
	record(a, minute, "price_move", "volume_spike")
	record(b, minute, "price_move")
	record(c, minute, "volume_spike")
	record(a, minute.Add(time.Minute), "price_move")
	first := check(a, minute, "detected", 2)
	check(b, minute, "detected", 1)
	check(c, minute, "detected", 1)
	check(a, minute.Add(time.Minute), "detected", 1)

	// A correction removes volume only. Keep the original anomaly ID, and
	// never label the remaining price signal as cancelled.
	record(a, minute, "price_move")
	cancel := check(a, minute, "retracted", 1)
	if cancel[0].Anomaly != first[1].Anomaly || strings.Contains(cancel.text(), "Изменение цены") ||
		!strings.Contains(cancel.text(), fmt.Sprintf("#%d · Всплеск объёма", first[1].Anomaly)) {
		t.Fatal(cancel.text())
	}
	if batch, err := bot.nextBatch(ctx); err != nil || len(batch) != 0 {
		t.Fatal(batch, err)
	}
}
