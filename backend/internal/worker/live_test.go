package worker

import (
	"context"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/exchange"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

// One explicitly requested public cycle. No configured endpoints, keys or notification consumers.
func TestPublicCycle(t *testing.T) {
	if os.Getenv("PUBLIC_CYCLE") != "true" {
		t.Skip("requires explicit opt-in")
	}
	db := testdb.New(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	var wg sync.WaitGroup
	start := time.Now()
	for name, url := range exchange.URLs {
		wg.Go(func() {
			market := &exchange.Market{Exchange: name, URL: url, Limit: 50, Client: &http.Client{Timeout: 15 * time.Second}}
			market.Gate.Interval = time.Second / 6
			feed := Feed{Source: market}
			err := feed.Collect(ctx, db, detection.Defaults())
			var n, c int
			if e := db.QueryRowContext(t.Context(), "select count(distinct symbol_id),count(*) from features_1m join symbols on symbols.id=symbol_id where source=$1", market.Name()).Scan(&n, &c); e != nil {
				t.Error(e)
			}
			t.Logf("%s discovered=%d pairs_with_closed_candles=%d features=%d elapsed=%s", name, len(feed.Symbols), n, c, time.Since(start))
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	t.Log("cycle", time.Since(start))
}
