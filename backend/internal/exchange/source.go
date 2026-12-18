package exchange

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

type Source interface {
	Name() string
	Discover(context.Context) ([]detection.Symbol, error)
	Fetch(context.Context, detection.Symbol) ([]detection.Candle, error)
}

// Gate admits one request per interval. Backoff is shared across workers of a single provider.
type Gate struct {
	mu       sync.Mutex
	next     time.Time
	Interval time.Duration
}

func (g *Gate) Wait(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		g.mu.Lock()
		delay := time.Until(g.next)
		if delay <= 0 {
			g.next = time.Now().Add(g.Interval)
			g.mu.Unlock()
			return nil
		}
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (g *Gate) Pause(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Until(g.next) < d {
		g.next = time.Now().Add(d)
	}
}

type Market struct {
	Exchange, URL string
	Limit         int
	Client        *http.Client
	Gate          Gate
}

var URLs = map[string]string{"binance": "https://api.binance.com", "bybit": "https://api.bybit.com", "mexc": "https://api.mexc.com", "bitget": "https://api.bitget.com", "bingx": "https://open-api.bingx.com"}

func (m *Market) Name() string { return m.Exchange + "_spot" }

type object = map[string]any

func first(o object, keys ...string) any {
	for _, k := range keys {
		if v, ok := o[k]; ok && v != nil {
			return v
		}
	}
	return nil
}
func number(v any) float64 {
	x, err := strconv.ParseFloat(fmt.Sprint(v), 64)
	if err != nil || math.IsInf(x, 0) || math.IsNaN(x) {
		return -1
	}
	return x
}

func (m *Market) get(ctx context.Context, path string, q url.Values) ([]any, error) {
	return m.getAt(ctx, m.URL, path, q)
}

func (m *Market) getAt(ctx context.Context, base, path string, q url.Values) ([]any, error) {
	if err := m.Gate.Wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		m.Gate.Pause(time.Duration(max(seconds, 5)) * time.Second)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s HTTP %d", m.Exchange, resp.StatusCode)
	}
	var body any
	dec := json.NewDecoder(io.LimitReader(resp.Body, 16<<20))
	dec.UseNumber()
	if err = dec.Decode(&body); err != nil {
		return nil, err
	}
	if env, ok := body.(object); ok {
		if code := first(env, "retCode", "code"); code != nil && number(code) != 0 {
			return nil, fmt.Errorf("%s error %v", m.Exchange, code)
		}
		body = first(env, "result", "data", "symbols")
		if nested, ok := body.(object); ok {
			body = first(nested, "list", "tickers")
		}
	}
	rows, ok := body.([]any)
	if !ok {
		return nil, fmt.Errorf("%s invalid response", m.Exchange)
	}
	return rows, nil
}

func (m *Market) Discover(ctx context.Context) ([]detection.Symbol, error) {
	allowed, err := m.spotUniverse(ctx)
	if err != nil {
		return nil, err
	}
	path := "/api/v3/ticker/24hr"
	q := url.Values{}
	switch m.Exchange {
	case "bybit":
		path = "/v5/market/tickers"
		q.Set("category", "spot")
	case "bitget":
		path = "/api/v2/spot/market/tickers"
	case "bingx":
		path = "/openApi/spot/v1/ticker/24hr"
	}
	rows, err := m.get(ctx, path, q)
	if err != nil && m.Exchange == "bingx" {
		rows, err = m.get(ctx, "/openApi/quote/v1/ticker/24hr", q)
	}
	if err != nil {
		return nil, err
	}
	volumes := map[string]float64{}
	var codes []string
	for _, row := range rows {
		obj, _ := row.(object)
		code := symbolCode(obj)
		if !allowed(code) || fiatPair(code) {
			continue
		}
		if !strings.HasSuffix(code, "USDT") || len(code) <= 4 || len(code) > 54 || strings.Contains(code, "UPUSDT") || strings.Contains(code, "DOWNUSDT") || strings.Contains(code, "BULLUSDT") || strings.Contains(code, "BEARUSDT") {
			continue
		}
		vol := number(first(obj, "turnover24h", "quoteVolume", "quoteVol", "usdtVolume", "turnover"))
		if vol <= 0 {
			continue
		}
		if _, ok := volumes[code]; !ok {
			codes = append(codes, code)
		}
		volumes[code] = vol
	}
	slices.SortStableFunc(codes, func(a, b string) int {
		if volumes[a] > volumes[b] {
			return -1
		}
		if volumes[a] < volumes[b] {
			return 1
		}
		return 0
	})
	if len(codes) == 0 {
		return nil, fmt.Errorf("%s empty discovery", m.Exchange)
	}
	out := []detection.Symbol{}
	for _, code := range codes[:min(len(codes), m.Limit)] {
		out = append(out, detection.Symbol{Code: code, Source: m.Name(), Chain: "cex"})
	}
	return out, nil
}

func (m *Market) Fetch(ctx context.Context, s detection.Symbol) ([]detection.Candle, error) {
	q := url.Values{"symbol": {s.Code}, "limit": {"5"}, "interval": {"1m"}}
	path := "/api/v3/klines"
	switch m.Exchange {
	case "bybit":
		path = "/v5/market/kline"
		q.Set("category", "spot")
		q.Set("interval", "1")
	case "bitget":
		path = "/api/v2/spot/market/candles"
		q.Del("interval")
		q.Set("granularity", "1min")
	case "bingx":
		path = "/openApi/spot/v2/market/kline"
		q.Set("symbol", strings.TrimSuffix(s.Code, "USDT")+"-USDT")
	}
	rows, err := m.get(ctx, path, q)
	if err != nil && m.Exchange == "bingx" {
		rows, err = m.get(ctx, "/openApi/spot/v1/market/kline", q)
	}
	if err != nil {
		return nil, err
	}
	out := []detection.Candle{}
	seen := map[time.Time]bool{}
	for _, row := range rows {
		c, ok := m.parse(row)
		if ok && !seen[c.TS] {
			out = append(out, c)
			seen[c.TS] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s no valid candles", s.Code)
	}
	slices.SortFunc(out, func(a, b detection.Candle) int { return a.TS.Compare(b.TS) })
	return out[max(0, len(out)-5):], nil
}

func (m *Market) parse(row any) (detection.Candle, bool) {
	var c detection.Candle
	var quote, trades any
	a, ok := row.([]any)
	if o, dict := row.(object); dict && m.Exchange == "bingx" {
		a = []any{first(o, "time", "openTime", "t"), first(o, "open", "o"), first(o, "high", "h"), first(o, "low", "l"), first(o, "close", "c"), first(o, "volume", "v")}
		quote, trades = first(o, "quoteVolume", "qv"), first(o, "trades", "n")
	} else if !ok || len(a) < 6 {
		return c, false
	} else if m.Exchange == "binance" || m.Exchange == "mexc" || m.Exchange == "bingx" {
		// In these arrays index 6 is the close timestamp, not quote volume.
		if len(a) > 7 {
			quote = a[7]
		}
		if m.Exchange == "binance" && len(a) > 8 {
			trades = a[8]
		}
	} else if len(a) > 6 {
		quote = a[6]
	}
	stamp := int64(number(a[0]))
	if stamp <= 0 {
		return c, false
	}
	if stamp < 10000000000 {
		stamp *= 1000
	}
	c.TS = time.UnixMilli(stamp).UTC()
	c.Open, c.High, c.Low, c.Close, c.Volume = number(a[1]), number(a[2]), number(a[3]), number(a[4]), number(a[5])
	c.Quote = number(quote)
	if c.Quote < 0 {
		c.Quote = c.Close * c.Volume
	}
	c.Trades = max(0, int(number(trades)))
	return c, c.Low > 0 && c.Open > 0 && c.Close > 0 && c.High >= c.Low && c.Volume >= 0 && stamp%60000 == 0
}
