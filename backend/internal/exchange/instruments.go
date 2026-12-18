package exchange

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

var separators = strings.NewReplacer("-", "", "_", "")

func symbolCode(row object) string {
	name, _ := first(row, "symbol", "s").(string)
	return strings.TrimSuffix(separators.Replace(strings.ToUpper(name)), "SPBL")
}

// Direct fiat markets can also rank above the crypto pairs by 24h turnover.
func fiatPair(code string) bool {
	switch code {
	case "EURUSDT", "GBPUSDT", "AUDUSDT", "BRLUSDT", "TRYUSDT", "RUBUSDT", "UAHUSDT", "ZARUSDT", "PLNUSDT", "RONUSDT", "JPYUSDT", "USDUSDT":
		return true
	}
	return false
}

// The BingX spot symbol and ticker endpoints do not expose asset classes.
// Match exact base assets only. Prefix/suffix rules would also remove BNB,
// ARB, TRX, RIVER and other unrelated crypto assets.
var bingxEquities = func() map[string]bool {
	blocked := make(map[string]bool)
	for _, base := range strings.Fields(`
		TSLAB SKHYB MUB MRVLB KORUB NBISB SOXLB QQQB AXTIB ANTB SNDKB SPCXB INTCB
		NVDAB CRCLB MSTRB SOXSB AMDB AAPLB MSFTB AMZNB GOOGLB METAB SPYB PLTRB
		SLVON TSLAON AAPLON QQQON AMZNON MSFTON CRCLON UNHON NVDAON AVGOON
		MSTRON PLTRON SPYON BABAON GOOGLON METAON COINON SOXLON SOXSON
		SPYX MSTRX COINX NVDAX METAX ANTX CRCLX TSLAX HOODX GOOGLX AAPLX AMZNX
	`) {
		blocked[base+"USDT"] = true
	}
	return blocked
}()

func noEquityTag(value any) bool {
	tags, ok := value.([]any)
	if !ok {
		return false
	}
	for _, tag := range tags {
		name, ok := tag.(string)
		if !ok {
			return false
		}
		switch strings.ToLower(name) {
		case "bstocks", "xstocks", "tokenized stocks", "tokenized etfs", "stocks", "etf":
			return false
		}
	}
	return true
}

// Refresh the catalogue only during discovery. Never fall back to ranking
// unclassified tickers when a catalogue is unavailable or changes shape.
func (m *Market) spotUniverse(ctx context.Context) (func(string) bool, error) {
	base := m.URL
	var path string
	q := url.Values{}
	var include func(object) bool
	switch m.Exchange {
	case "bitget":
		path = "/api/v3/market/instruments"
		q.Set("category", "SPOT")
		include = func(r object) bool {
			return r["status"] == "online" && r["symbolType"] == "crypto" &&
				r["instrumentType"] == "crypto" && r["isReality"] == "no"
		}
	case "bybit":
		path = "/v5/market/instruments-info"
		q.Set("category", "spot")
		include = func(r object) bool {
			return r["status"] == "Trading" && (r["symbolType"] == "" || r["symbolType"] == "adventure" || r["symbolType"] == "crypto")
		}
	case "mexc":
		path = "/api/v3/exchangeInfo"
		include = func(r object) bool {
			return r["status"] == "1" && r["isSpotTradingAllowed"] == true && noEquityTag(r["conceptPlates"])
		}
	case "binance":
		// Unlike exchangeInfo, the public product catalogue includes bStocks tags.
		if strings.TrimRight(base, "/") == URLs["binance"] {
			base = "https://www.binance.com"
		}
		path = "/bapi/asset/v2/public/asset-service/product/get-products"
		q.Set("includeEtf", "true")
		include = func(r object) bool {
			return r["st"] == "TRADING" && noEquityTag(r["tags"])
		}
	case "bingx":
		return func(code string) bool { return !bingxEquities[code] }, nil
	default:
		return nil, fmt.Errorf("no spot catalogue for %s", m.Exchange)
	}
	rows, err := m.getAt(ctx, base, path, q)
	if err != nil {
		return nil, fmt.Errorf("%s spot catalogue: %w", m.Exchange, err)
	}
	allowed := make(map[string]bool)
	for _, row := range rows {
		if r, ok := row.(object); ok && include(r) {
			allowed[symbolCode(r)] = true
		}
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("%s empty spot catalogue", m.Exchange)
	}
	return func(code string) bool { return allowed[code] }, nil
}
