package exchange

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestMarkets(t *testing.T) {
	for _, c := range []struct {
		name, tickers, candles string
		trades                 int
	}{
		{"binance", `[{"symbol":"AUSDT","quoteVolume":"5"},{"symbol":"BTCUSDT","quoteVolume":"88"},{"symbol":"DOWNUSDT","quoteVolume":"999"}]`, `[[1704067200000,"1","3","1","2","4",1704067259999,"7",42]]`, 42},
		{"mexc", `[{"symbol":"BTCUSDT","quoteVolume":"88"}]`, `[[1704067200000,"1","3","1","2","4",1704067259999,"7"]]`, 0},
		{"bybit", `{"retCode":0,"result":{"list":[{"symbol":"BTCUSDT","turnover24h":"88"}]}}`, `{"result":{"list":[["1704067260000","1","3","1","2","4","7"],["1704067200000","1","3","1","2","4","7"]]}}`, 0},
		{"bitget", `{"code":"00000","data":[{"symbol":"BTC_USDT_SPBL","quoteVol":"88"}]}`, `{"data":[[1704067200000,"1","3","1","2","4","7"]]}`, 0},
		{"bingx", `{"data":{"tickers":[{"s":"BTC-USDT","turnover":"88"}]}}`, `{"data":[{"t":1704067200,"o":1,"h":3,"l":1,"c":2,"v":4,"qv":7,"n":5}]}`, 5},
		{"bingx", `{"data":[{"symbol":"BTC-USDT","quoteVolume":"88"}]}`, `{"code":0,"data":[[1704067200000,1,3,1,2,4,1704067259999,7]]}`, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if data, ok := catalogues[r.URL.Path]; ok {
					fmt.Fprint(w, data)
					return
				}
				if r.URL.Query().Get("limit") == "" {
					fmt.Fprint(w, c.tickers)
					return
				}
				if c.name == "bingx" && (r.URL.Path != "/openApi/spot/v2/market/kline" || r.URL.Query().Get("symbol") != "BTC-USDT") {
					t.Errorf("wrong BingX spot request: %s", r.URL)
				}
				fmt.Fprint(w, c.candles)
			}))
			defer server.Close()
			m := Market{Exchange: c.name, URL: server.URL, Limit: 1, Client: server.Client()}
			symbols, err := m.Discover(t.Context())
			if err != nil || len(symbols) != 1 || symbols[0].Code != "BTCUSDT" {
				t.Fatal(symbols, err)
			}
			rows, err := m.Fetch(t.Context(), symbols[0])
			if err != nil || rows[0].TS.Unix() != 1704067200 || rows[0].Quote != 7 || rows[0].Trades != c.trades {
				t.Fatal(rows, err)
			}
		})
	}
}

var catalogues = map[string]string{
	"/api/v3/exchangeInfo": `{"symbols":[
	{"symbol":"AAPLXUSDT","status":"1","isSpotTradingAllowed":true,"conceptPlates":["Main","Tokenized Stocks"]},
	{"symbol":"BTCUSDT","status":"1","isSpotTradingAllowed":true,"conceptPlates":["Main"]}]}`,
	"/bapi/asset/v2/public/asset-service/product/get-products": `{"code":"000000","data":[
	{"s":"SOXLBUSDT","st":"TRADING","tags":["bStocks"]},{"s":"EURUSDT","st":"TRADING","tags":[]},{"s":"BTCUSDT","st":"TRADING","tags":[]}]}`,
	"/v5/market/instruments-info": `{"result":{"list":[
	{"symbol":"NVDAXUSDT","status":"Trading","symbolType":"xstocks"},{"symbol":"BTCUSDT","status":"Trading","symbolType":""}]}}`,
	"/api/v3/market/instruments": `{"code":"00000","data":[
	{"symbol":"RSPYUSDT","status":"online","symbolType":"stock","instrumentType":"etf","isReality":"yes"},
	{"symbol":"RAMDUSDT","status":"online","symbolType":"stock","instrumentType":"stock","isReality":"yes"},
	{"symbol":"BADUSDT","status":"online","symbolType":"crypto","instrumentType":"crypto","isReality":"yes"},
	{"symbol":"RIVERUSDT","status":"online","symbolType":"crypto","instrumentType":"crypto","isReality":"no"},
	{"symbol":"BTCUSDT","status":"online","symbolType":"crypto","instrumentType":"crypto","isReality":"no"}]}`,
}

func TestFilterBeforeRanking(t *testing.T) {
	for name, blocked := range map[string][]string{
		"bitget":  {"RAMD", "RSPY", "BAD", "UNKNOWN"},
		"mexc":    {"AAPLX"},
		"binance": {"SOXLB", "EUR"},
		"bybit":   {"NVDAX"},
		"bingx":   {"SNDKB", "SOXLB", "AAPLON", "SPYX"},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if data, ok := catalogues[r.URL.Path]; ok {
					if name == "bitget" && r.URL.Query().Get("category") != "SPOT" {
						t.Error("wrong category")
					}
					fmt.Fprint(w, data)
					return
				}
				fmt.Fprint(w, "[")
				for _, asset := range blocked {
					fmt.Fprintf(w, `{"symbol":"%s-USDT","quoteVolume":"999"},`, asset)
				}
				if name == "bitget" || name == "bingx" {
					fmt.Fprint(w, `{"symbol":"RIVERUSDT","quoteVolume":5},`)
				}
				fmt.Fprint(w, `{"symbol":"BTCUSDT","quoteVolume":"1"}]`)
			}))
			defer server.Close()
			limit := 1
			if name == "bitget" || name == "bingx" {
				limit = 2
			}
			m := Market{Exchange: name, URL: server.URL, Client: server.Client(), Limit: limit}
			got, err := m.Discover(t.Context())
			if err != nil || len(got) != limit || got[limit-1].Code != "BTCUSDT" || (limit == 2 && got[0].Code != "RIVERUSDT") {
				t.Fatal(got, err)
			}
		})
	}
}

func TestMissingCatalogueFailsClosed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"symbol":"RSPYUSDT","quoteVolume":100}]}`)
	}))
	defer server.Close()
	m := Market{Exchange: "bitget", URL: server.URL, Client: server.Client(), Limit: 50}
	if rows, err := m.Discover(t.Context()); err == nil || len(rows) > 0 {
		t.Fatal(rows, err)
	}
}

func TestPublicDiscovery(t *testing.T) {
	if os.Getenv("PUBLIC_DISCOVERY") != "true" {
		t.Skip("requires explicit opt-in")
	}
	for name, base := range URLs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := Market{Exchange: name, URL: base, Client: &http.Client{Timeout: 15 * time.Second}, Limit: 50}
			got, err := m.Discover(t.Context())
			if err != nil || len(got) != 50 {
				t.Fatal(len(got), err)
			}
			var codes []string
			for _, s := range got {
				codes = append(codes, s.Code)
			}
			t.Log(codes)
		})
	}
}

func TestGateCancellation(t *testing.T) {
	g := Gate{Interval: time.Hour}
	if err := g.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if g.Wait(ctx) != context.DeadlineExceeded {
		t.Fatal("did not respect timeout")
	}
}
