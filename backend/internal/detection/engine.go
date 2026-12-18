package detection

import (
	"maps"
	"math"
	"time"
)

type Candle struct {
	TS     time.Time `json:"ts"`
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
	Trades int       `json:"trades"`
	Quote  float64   `json:"quote_volume"`
}
type Symbol struct {
	ID      int    `json:"id"`
	Code    string `json:"code"`
	Source  string `json:"source"`
	Chain   string `json:"chain"`
	Address string `json:"external_id"`
}

type Feature struct {
	TS                         time.Time
	Return, Volatility, Volume float64
	Meta                       Details
}

func (f Feature) MissingPreviousMinute() bool { return f.Meta["minute_gap"] == true }

type Settings struct {
	Thresholds map[string]float64 `json:"thresholds"`
	Weights    map[string]float64 `json:"weights"`
	Filters    Details            `json:"filters"`
	Cooldown   int                `json:"cooldown_min"`
	Days       int                `json:"baseline_days"`
}

func Defaults() Settings {
	return Settings{
		Thresholds: map[string]float64{"price_z": 3.5, "volume_z": 4, "volatility_z": 3.5, "composite": 39, "score_model_version": 3},
		Weights:    map[string]float64{"price": 1, "volume": 1, "volatility": 1},
		Filters: Details{"cex_min_abs_return_1m": 0.0015, "cex_min_quote_volume_1m": 50000.0, "cex_min_trades_1m": 60, "cex_require_two_signals": false,
			"onchain_min_abs_balance_return_1m": 0.0, "onchain_min_native_flow_1m": 0.0, "onchain_min_tx_count_1m": 1, "onchain_require_two_signals": false, "min_history_points_1m": 10},
		Cooldown: 15, Days: 14}
}

func (c Candle) Closed(now time.Time) bool {
	return !c.TS.IsZero() && c.TS.Equal(c.TS.Truncate(time.Minute)) && !c.TS.Add(time.Minute).After(now)
}

// Rebuild receives sorted candles including up to 30 preceding closes. A
// corrected close affects both its own return and the return one minute later.
func Rebuild(s Symbol, candles []Candle, from, now time.Time) []Feature {
	var returns []float64
	var prev float64
	var prevTS time.Time
	var out []Feature
	for _, c := range candles {
		if !c.Closed(now) {
			continue
		}
		r := 0.0
		gap := s.Chain == "cex" && c.TS.Sub(prevTS) != time.Minute
		if gap {
			// A move over missing minutes is not a one-minute return.
			returns = returns[:0]
		} else if prev > 0 && c.Close > 0 {
			r = math.Log(c.Close / prev)
		}
		prev, prevTS = c.Close, c.TS
		if !gap {
			returns = append(returns, r)
		}
		if len(returns) > 30 {
			returns = returns[1:]
		}
		if c.TS.Before(from) {
			continue
		}
		meta := Details{"source": s.Source}
		if s.Chain == "cex" {
			if gap {
				meta["minute_gap"] = true
			}
			meta["quote_volume_1m"] = c.Quote
			meta["trades_1m"] = c.Trades
			meta["trades_available"] = s.Source == "binance_spot" || c.Trades > 0
		} else {
			meta["chain"] = s.Chain
			meta["native_balance"] = c.Close
			meta["native_flow_1m"] = c.Volume
			meta["tx_count_1m"] = c.Trades
			meta["address"] = s.Address
		}
		out = append(out, Feature{c.TS, r, std(returns), c.Volume, meta})
	}
	return out
}

type Signal struct {
	Types   []string
	Score   float64
	Details Details
}

func Eligible(s Symbol, f Feature, cfg Settings) bool {
	if f.MissingPreviousMinute() {
		return false
	}
	filters := cfg.Filters
	cex := s.Chain == "cex"
	r := math.Abs(f.Return)
	if cex {
		if r < Number(filters, "cex_min_abs_return_1m", 0) ||
			Number(f.Meta, "quote_volume_1m", 0) < Number(filters, "cex_min_quote_volume_1m", 0) ||
			(f.Meta["trades_available"] == true && Number(f.Meta, "trades_1m", 0) < Number(filters, "cex_min_trades_1m", 0)) {
			return false
		}
	} else if r < Number(filters, "onchain_min_abs_balance_return_1m", 0) || f.Volume < Number(filters, "onchain_min_native_flow_1m", 0) || Number(f.Meta, "tx_count_1m", 0) < Number(filters, "onchain_min_tx_count_1m", 1) {
		return false
	}
	return true
}

// Evaluate expects a chronological baseline ending strictly before f.
func Evaluate(s Symbol, f Feature, history []Feature, cfg Settings) *Signal {
	if !Eligible(s, f, cfg) || len(history) < max(2, int(Number(cfg.Filters, "min_history_points_1m", 10))) {
		return nil
	}
	cex := s.Chain == "cex"
	two := cfg.Filters["onchain_require_two_signals"] == true
	if cex {
		two = cfg.Filters["cex_require_two_signals"] == true
	}
	r := math.Abs(f.Return)
	buf := make([]float64, len(history))
	for i, h := range history {
		buf[i] = math.Abs(h.Return)
	}
	zp := RobustZ(r, buf)
	for i, h := range history {
		buf[i] = h.Volume
	}
	zv := RobustZ(f.Volume, buf)
	for i, h := range history {
		buf[i] = h.Volatility
	}
	zs := RobustZ(f.Volatility, buf)
	w, t := cfg.Weights, cfg.Thresholds
	raw := max(0, zp)*w["price"] + max(0, zv)*w["volume"] + max(0, zs)*w["volatility"]
	score := Score(raw)
	if score < t["composite"] {
		return nil
	}
	names := [3]string{"price_move", "volume_spike", "volatility_spike"}
	if !cex {
		names = [3]string{"balance_move", "onchain_flow_spike", "balance_volatility_spike"}
	}
	var types []string
	if zp >= t["price_z"] {
		types = append(types, names[0])
	}
	if zv >= t["volume_z"] {
		types = append(types, names[1])
	}
	if zs >= t["volatility_z"] {
		types = append(types, names[2])
	}
	if len(types) == 0 || two && len(types) < 2 {
		return nil
	}
	d := Details{"score_model_version": 3, "score_scale": "0-100", "score_formula": "saturating_raw_v3", "raw_composite_score": raw, "composite_threshold": t["composite"], "z_volatility": zs, "vol_short": f.Volatility}
	maps.Copy(d, f.Meta)
	delete(d, "source")
	if cex {
		d["z_price"], d["z_volume"], d["return_1m"], d["volume_1m"] = zp, zv, f.Return, f.Volume
	} else {
		d["z_balance"], d["z_flow"], d["balance_return_1m"] = zp, zv, f.Return
	}
	maps.Copy(d, Confidence(score, d, types, []string{s.Source}, 1))
	return &Signal{types, score, d}
}
