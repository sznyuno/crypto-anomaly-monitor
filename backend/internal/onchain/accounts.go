package onchain

import (
	"context"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

func (p *Provider) Name() string {
	if p.Chain == "ethereum" {
		return "etherscan_account"
	}
	return "solana_rpc"
}
func (p *Provider) Discover(ctx context.Context) ([]detection.Symbol, error) {
	prefix := strings.ToUpper(p.Chain)
	asset := "SOL"
	if p.Chain == "ethereum" {
		asset = "ETH"
	}
	seen := map[string]bool{}
	var out []detection.Symbol
	for _, entry := range strings.Split(config.Env(prefix+"_WATCH_ADDRESSES", ""), ",") {
		label, addr, ok := strings.Cut(entry, ":")
		if !ok {
			addr = entry
			label = ""
		}
		addr = strings.TrimSpace(addr)
		key := Normalize(p.Chain, addr)
		if addr == "" || seen[key] {
			continue
		}
		seen[key] = true
		label = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
				return unicode.ToUpper(r)
			}
			return -1
		}, label)
		if label == "" {
			// Account codes are persisted identifiers, distinct from UI abbreviations.
			label = strings.ToUpper(addr)
			if len(addr) > 14 {
				label = strings.ToUpper(addr[:6] + "..." + addr[len(addr)-4:])
			}
		}
		if len([]rune(label)) > 48 {
			label = string([]rune(label)[:48])
		}
		out = append(out, detection.Symbol{Code: asset + ":" + label, Source: p.Name(), Chain: p.Chain, Address: addr})
	}
	return out[:min(len(out), max(0, config.Int(prefix+"_TOP_N", 50)))], nil
}

func (p *Provider) Fetch(ctx context.Context, s detection.Symbol) ([]detection.Candle, error) {
	now := time.Now().UTC().Truncate(time.Minute)
	balance := 0.0
	if p.Chain == "ethereum" {
		var value string
		if err := p.call(ctx, "balance", url.Values{"module": {"account"}, "address": {s.Address}, "tag": {"latest"}}, &value); err != nil {
			return nil, err
		}
		balance = numeric(value) / 1e18
	} else {
		var result struct{ Value uint64 }
		if err := p.call(ctx, "getBalance", []any{s.Address, Details{"commitment": "confirmed"}}, &result); err != nil {
			return nil, err
		}
		balance = float64(result.Value) / 1e9
	}
	rows, err := p.transactions(ctx, s.Address, max(1, config.Int("ONCHAIN_TX_FETCH_LIMIT", 50)))
	if err != nil {
		return nil, err
	}
	var candles [5]detection.Candle
	var net [5]float64
	for _, r := range rows {
		ts := stamp(r["timeStamp"])
		if p.Chain == "solana" {
			ts = stamp(r["blockTime"])
		}
		i := 4 - int(now.Sub(ts.Truncate(time.Minute))/time.Minute)
		if i < 0 || i > 4 || r["err"] != nil || r["isError"] == "1" {
			continue
		}
		delta := 0.0
		if p.Chain == "ethereum" {
			amount := numeric(r["value"]) / 1e18
			if strings.EqualFold(str(r["to"]), s.Address) {
				delta += amount
			}
			if strings.EqualFold(str(r["from"]), s.Address) {
				delta -= amount + numeric(r["gasUsed"])*numeric(r["gasPrice"])/1e18
			}
			if delta == 0 {
				continue
			}
		} else {
			tx, e := p.transaction(ctx, str(r["signature"]))
			if e != nil {
				return nil, e
			}
			meta := obj(tx["meta"])
			pre, post := list(meta["preBalances"]), list(meta["postBalances"])
			for j, key := range list(obj(obj(tx["transaction"])["message"])["accountKeys"]) {
				if (str(key) == s.Address || obj(key)["pubkey"] == s.Address) && j < len(pre) && j < len(post) {
					delta = (numeric(post[j]) - numeric(pre[j])) / 1e9
					break
				}
			}
		}
		net[i] += delta
		candles[i].Volume += math.Abs(delta)
		candles[i].Trades++
	}
	for i := 4; i >= 0; i-- {
		c := &candles[i]
		c.TS = now.Add(time.Duration(i-4) * time.Minute)
		c.Close = balance
		balance = max(0, balance-net[i])
		c.Open = balance
		c.High, c.Low, c.Quote = max(c.Open, c.Close), min(c.Open, c.Close), c.Volume
	}
	return candles[:], nil
}
