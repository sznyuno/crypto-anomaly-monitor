package worker

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/exchange"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

// Models five independent exchanges, 50 pairs each, at six starts per second.
// Deliberately opt in to keep ordinary integration tests fast.
func Test250Pairs(t *testing.T) {
	if !testing.Verbose() || os.Getenv("LOAD_TEST") != "true" {
		t.Skip("set LOAD_TEST=true and use -v")
	}
	db := testdb.New(t)
	now := time.Now().UTC().Truncate(time.Minute)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		bybit := strings.Contains(r.URL.Path, "/v5/")
		if bybit {
			fmt.Fprint(w, `{"result":{"list":`)
		} else if strings.Contains(r.URL.Path, "bitget") || strings.Contains(r.URL.Path, "bingx") {
			fmt.Fprint(w, `{"data":`)
		}
		fmt.Fprint(w, "[")
		if r.URL.Query().Get("limit") == "" {
			for i := range 50 {
				if i != 0 {
					fmt.Fprint(w, ",")
				}
				status, class := "online", "crypto"
				if bybit {
					status, class = "Trading", ""
				} else if strings.Contains(r.URL.Path, "mexc") {
					status = "1"
				}
				fmt.Fprintf(w, `{"symbol":"A%dUSDT","quoteVolume":"1000","st":"TRADING","tags":[],"status":"%s","symbolType":"%s","instrumentType":"crypto","isReality":"no","isSpotTradingAllowed":true,"conceptPlates":[]}`, i, status, class)
			}
		} else {
			count.Add(1)
			for i := range 5 {
				if i != 0 {
					fmt.Fprint(w, ",")
				}
				fmt.Fprintf(w, `[%d,1,1,1,1,100,100,100,50]`, now.Add(time.Duration(i-5)*time.Minute).UnixMilli())
			}
		}
		fmt.Fprint(w, "]")
		if bybit {
			fmt.Fprint(w, "}}")
		} else if strings.Contains(r.URL.Path, "bitget") || strings.Contains(r.URL.Path, "bingx") {
			fmt.Fprint(w, "}")
		}
	}))
	defer server.Close()
	start := time.Now()
	var wg sync.WaitGroup
	for name := range exchange.URLs {
		wg.Go(func() {
			market := &exchange.Market{Exchange: name, URL: server.URL + "/" + name, Limit: 50, Client: server.Client()}
			market.Gate.Interval = time.Second / 6
			feed := Feed{Source: market}
			if err := feed.Collect(t.Context(), db, detection.Defaults()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var n int
	if err := db.QueryRow("select count(*) from features_1m").Scan(&n); err != nil || n != 1250 || count.Load() != 250 {
		t.Fatal(n, count.Load(), err)
	}
	t.Logf("250 pairs, %d features, 100ms mock latency per request, elapsed %s", n, time.Since(start))
}
