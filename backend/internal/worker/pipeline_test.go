package worker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/onchain"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

func TestPostgresMissingMinuteArrivesLate(t *testing.T) {
	ctx := t.Context()
	db := testdb.New(t)
	symbols := []detection.Symbol{{Code: "GAPUSDT", Chain: "cex", Source: "bitget_spot"}}
	if err := Register(ctx, db, symbols[0].Source, symbols); err != nil {
		t.Fatal(err)
	}
	s := symbols[0]
	now := time.Now().UTC().Truncate(time.Minute)
	var candles []detection.Candle
	for i := 16; i > 0; i-- {
		candles = append(candles, detection.Candle{TS: now.Add(-time.Duration(i) * time.Minute), Close: 10, Volume: 1, Quote: 80000})
	}
	candles[15].Close, candles[15].Volume = 11, 100
	check := func(batch []detection.Candle, gap bool, expectedSignals int) {
		t.Helper()
		if err := Process(ctx, db, s, batch, detection.Defaults(), now); err != nil {
			t.Fatal(err)
		}
		var marked bool
		var signals int
		err := db.QueryRowContext(ctx, `select coalesce(baseline_meta->>'minute_gap','false')='true',
 (select count(*) from anomalies where symbol_id=$1) from features_1m where symbol_id=$1 and ts=$2`,
			s.ID, candles[15].TS).Scan(&marked, &signals)
		if err != nil || marked != gap || signals != expectedSignals {
			t.Fatal(err, marked, signals)
		}
	}
	check(append(candles[:14:14], candles[15]), true, 0)
	check(candles[14:15], false, 3)
	check(candles[14:15], false, 3)
}

func TestPostgresRevision(t *testing.T) {
	ctx := t.Context()
	db := testdb.New(t)
	var err error
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	symbols := []detection.Symbol{{Code: "EXAMPLEUSDT", Chain: "cex", Source: name}}
	if err = Register(ctx, db, name, symbols); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := database.Settings(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Minute)
	var delivered, cancelled atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bottest/getUpdates":
			fmt.Fprint(w, `{"ok":true,"result":[{"update_id":32,"message":{"text":"/start","chat":{"id":12,"type":"private"}}}]}`)
		case "/bottest/sendMessage":
			var data Details
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data["chat_id"] != "12" {
				t.Error(data, err)
			}
			msg := fmt.Sprint(data["text"])
			if !strings.Contains(msg, "Onchain-подтверждение") {
				for _, label := range []string{"Изменение цены", "Всплеск объёма", "Рост волатильности"} {
					if !strings.Contains(msg, label) {
						t.Errorf("missing %s in %q", label, msg)
					}
				}
				if strings.Count(msg, "#") != 3 {
					t.Error(msg)
				}
			}
			if strings.Contains(msg, "Отмена") {
				cancelled.Add(1)
			}
			delivered.Add(1)
			fmt.Fprint(w, `{"ok":true}`)
		case "/v2/api":
			if r.URL.Query().Get("action") == "tokenholderlist" {
				fmt.Fprint(w, `{"status":"1","result":[{"TokenHolderAddress":"0xabc","TokenHolderQuantity":"300000"}]}`)
			} else {
				fmt.Fprintf(w, `{"status":"1","result":[{"from":"0xdef","to":"0xabc","hash":"0x1","timeStamp":"%d","value":"100000"}]}`, now.Unix()-60)
			}
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	if _, err = db.ExecContext(ctx, "update alert_settings set telegram_bot_token='test'"); err != nil {
		t.Fatal(err)
	}
	bot := Telegram{db, server.Client(), server.URL}
	if err = bot.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ETHERSCAN_BASE_URL", server.URL)
	t.Setenv("ONCHAIN_TOKEN_CONTRACTS", "EXAMPLEUSDT|ethereum|0x999|2")
	if err = onchain.Seed(ctx, db); err != nil {
		t.Fatal(err)
	}
	var candles []detection.Candle
	for i := 15; i >= 0; i-- {
		candles = append(candles, detection.Candle{TS: now.Add(-time.Duration(i) * time.Minute), Open: 10, High: 11, Low: 10, Close: 10, Volume: 1, Quote: 80000, Trades: 100})
	}
	candles[14].Close = 11
	candles[14].Volume = 100
	check := func(active, total int) {
		t.Helper()
		if err := Process(ctx, db, symbols[0], candles, cfg, now); err != nil {
			t.Fatal(err)
		}
		var a, e, f int
		if err := db.QueryRowContext(ctx, `select count(*) filter(where status='active'),(select count(*) from alert_events join anomalies on anomaly_id=anomalies.id where symbol_id=$1),(select count(*) from features_1m where symbol_id=$1) from anomalies where symbol_id=$1`, symbols[0].ID).Scan(&a, &e, &f); err != nil {
			t.Fatal(err)
		}
		if a != active || e != total || f != 15 {
			t.Fatalf("active=%d events=%d features=%d", a, e, f)
		}
	}
	check(3, 3)
	check(3, 3)
	enrich := Enricher{db, onchain.Providers(server.Client())}
	if err = enrich.Run(ctx); err != nil {
		t.Fatal(err)
	}
	var impacts int
	if err = db.QueryRowContext(ctx, "select count(*) from anomaly_holder_impacts").Scan(&impacts); err != nil || impacts != 1 {
		t.Fatal(impacts, err)
	}
	if err = bot.Deliver(ctx); err != nil {
		t.Fatal(err)
	}
	if delivered.Load() != 2 {
		t.Fatal(delivered.Load())
	}
	candles[14].Close = 10
	candles[14].Volume = 1
	check(0, 7)
	check(0, 7)
	for range 2 {
		if err = bot.Deliver(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if cancelled.Load() != 1 || delivered.Load() != 3 {
		t.Fatal(cancelled.Load(), delivered.Load())
	}
	var measured, other, groups int
	err = db.QueryRowContext(ctx, `select
 count(*) filter(where payload->>'kind'='detected' and detected_at>=ts+interval '1 minute' and sent_at>=detected_at and delivery_status='sent'),
 count(*) filter(where payload->>'kind'<>'detected' and detected_at is null),
 count(distinct payload->>'group_id')
 from alert_events join anomalies on anomaly_id=anomalies.id where symbol_id=$1`, symbols[0].ID).Scan(&measured, &other, &groups)
	if err != nil || measured != 3 || other != 4 || groups != 3 {
		t.Fatal(err, measured, other, groups)
	}
}
