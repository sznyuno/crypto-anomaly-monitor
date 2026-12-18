package detection

import (
	"math"
	"testing"
	"time"
)

func TestExchangeGapResetsMinuteWindow(t *testing.T) {
	now := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	s := Symbol{Source: "bitget_spot", Chain: "cex"}
	candle := func(ago int, close float64) Candle {
		return Candle{TS: now.Add(-time.Duration(ago) * time.Minute), Close: close, Quote: 100000}
	}
	candles := []Candle{candle(35, 100), candle(34, 120), candle(2, 300), candle(1, 330)}
	cfg := Defaults()
	cfg.Filters["cex_min_abs_return_1m"] = 0.0
	f := Rebuild(s, candles, candles[2].TS, now)
	if len(f) != 2 || !f[0].MissingPreviousMinute() || Eligible(s, f[0], cfg) || f[0].Return != 0 || f[0].Volatility != 0 {
		t.Fatal(f)
	}
	if !Eligible(s, f[1], cfg) || math.Abs(f[1].Return-math.Log(1.1)) > 1e-12 || f[1].Volatility != 0 {
		t.Fatal(f[1])
	}
	s.Chain = "ethereum"
	if got := Rebuild(s, candles, candles[2].TS, now)[0]; got.MissingPreviousMinute() || got.Return == 0 {
		t.Fatal("account sampling is independent of exchange gaps", got)
	}
}

func TestClosedAndRevised(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 20, 0, 0, time.UTC)
	s := Symbol{Source: "binance_spot", Chain: "cex"}
	var candles []Candle
	for i := 15; i >= 0; i-- {
		candles = append(candles, Candle{TS: now.Add(-time.Duration(i) * time.Minute), Close: 100, Volume: 1, Trades: 100, Quote: 100000})
	}
	features := Rebuild(s, candles, time.Time{}, now)
	if len(features) != 15 {
		t.Fatal("only closed candles")
	}
	cfg := Defaults()
	if Evaluate(s, features[13], features[:13], cfg) != nil {
		t.Fatal("flat baseline")
	}
	candles[13].Close = 110
	candles[13].Volume = 100
	updated := Rebuild(s, candles, candles[13].TS, now)
	if len(updated) != 2 || updated[0].Volume != 100 || math.Abs(updated[0].Return-math.Log(1.1)) > 1e-12 || updated[1].Return >= 0 || updated[1].Volatility == 0 {
		t.Fatal(updated)
	}
	signal := Evaluate(s, updated[0], features[:13], cfg)
	if signal == nil || len(signal.Types) != 3 || signal.Score != Score(36) {
		t.Fatal(signal)
	}
	cfg.Filters["cex_min_trades_1m"] = 101
	if Evaluate(s, updated[0], features[:13], cfg) != nil {
		t.Fatal("minimum trades")
	}
	s.Source = "bybit_spot"
	candles[13].Trades = 0
	if Evaluate(s, Rebuild(s, candles, candles[13].TS, now)[0], features[:13], cfg) == nil {
		t.Fatal("trades unavailable")
	}
	s.Chain = "solana"
	s.Source = "solana_rpc"
	if Evaluate(s, Rebuild(s, candles, candles[13].TS, now)[0], features[:13], cfg) != nil {
		t.Fatal("zero tx")
	}
	candles[13].Trades = 1
	if sig := Evaluate(s, Rebuild(s, candles, candles[13].TS, now)[0], features[:13], cfg); sig == nil || sig.Types[0] != "balance_move" {
		t.Fatal(sig)
	}
}
