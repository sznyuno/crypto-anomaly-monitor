package onchain

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
)

type Holder struct {
	Address, Account string
	Rank             int
	Balance          float64
}
type Transfer struct {
	Hash, From, To string
	TS             time.Time
	Amount         float64
	Raw            Details
}
type Evidence struct {
	Contract  Contract
	Holders   []Holder
	Transfers []Transfer
	Fallback  bool
}

func window(ts time.Time, chain string) (time.Time, time.Time) {
	before, after := config.Int("ONCHAIN_HOLDER_WINDOW_BEFORE_MINUTES", 30), config.Int("ONCHAIN_HOLDER_WINDOW_AFTER_MINUTES", 10)
	if chain == "hyperevm" {
		before, after = config.Int("HYPEREVM_NATIVE_WINDOW_BEFORE_MINUTES", 5), config.Int("HYPEREVM_NATIVE_WINDOW_AFTER_MINUTES", 5)
	}
	return ts.Add(-time.Duration(before) * time.Minute), ts.Add(time.Duration(after) * time.Minute)
}
func (p *Provider) Evidence(ctx context.Context, c Contract, ts time.Time) (Evidence, error) {
	e := Evidence{Contract: c}
	start, end := window(ts, c.Chain)
	top, limit := max(1, config.Int("ONCHAIN_HOLDER_TOP_N", 20)), max(1, config.Int("ONCHAIN_HOLDER_TRANSFER_FETCH_LIMIT", 500))
	var err error
	switch c.Chain {
	case "ethereum":
		var rows []Details
		params := url.Values{"module": {"token"}, "contractaddress": {c.Address}, "page": {"1"}, "offset": {strconv.Itoa(top)}}
		err = p.call(ctx, "tokenholderlist", params, &rows)
		if err == premium {
			e.Fallback = true
		} else if err != nil {
			return e, err
		}
		for _, r := range rows {
			addr := cmp.Or(str(r["TokenHolderAddress"]), str(r["HolderAddress"]), str(r["holderAddress"]), str(r["address"]))
			amount := cmp.Or(numeric(r["TokenHolderQuantity"]), numeric(r["HolderQuantity"]), numeric(r["balance"]), numeric(r["quantity"]))
			if addr != "" {
				e.Holders = append(e.Holders, Holder{strings.ToLower(addr), "", len(e.Holders) + 1, amount / math.Pow10(c.Decimals)})
			}
		}
		params.Set("module", "account")
		params.Set("sort", "desc")
		params.Set("offset", strconv.Itoa(limit))
		if err = p.call(ctx, "tokentx", params, &rows); err != nil {
			return e, err
		}
		for _, r := range rows {
			decimals := cmp.Or(int(numeric(r["tokenDecimal"])), c.Decimals)
			e.Transfers = append(e.Transfers, Transfer{str(r["hash"]), str(r["from"]), str(r["to"]), stamp(r["timeStamp"]), numeric(r["value"]) / math.Pow10(decimals), r})
		}
	case "solana":
		err = p.solana(ctx, &e, start, end, top, limit)
	case "bnb", "hyperevm":
		e.Fallback = true
		err = p.evm(ctx, &e, start, end, ts, limit)
	}
	if err != nil {
		return e, err
	}
	e.Transfers = slices.DeleteFunc(e.Transfers, func(t Transfer) bool { return t.Hash == "" || t.Amount <= 0 || t.TS.Before(start) || t.TS.After(end) })
	if e.Fallback {
		slices.SortStableFunc(e.Transfers, func(a, b Transfer) int {
			if a.Amount == b.Amount {
				return cmp.Compare(a.TS.Sub(ts).Abs(), b.TS.Sub(ts).Abs())
			}
			return cmp.Compare(b.Amount, a.Amount)
		})
		e.Transfers = e.Transfers[:min(len(e.Transfers), top)]
	}
	return e, nil
}

func (p *Provider) solana(ctx context.Context, e *Evidence, start, end time.Time, top, limit int) error {
	var res struct{ Value []Details }
	if err := p.call(ctx, "getTokenLargestAccounts", []any{e.Contract.Address, Details{"commitment": "confirmed"}}, &res); err != nil {
		return err
	}
	owners := map[string]int{}
	for _, r := range res.Value[:min(top, len(res.Value))] {
		account := str(r["address"])
		if account == "" {
			continue
		}
		var data Details
		if err := p.call(ctx, "getAccountInfo", []any{account, Details{"encoding": "jsonParsed", "commitment": "confirmed"}}, &data); err != nil {
			return err
		}
		owner := str(obj(obj(obj(obj(data["value"])["data"])["parsed"])["info"])["owner"])
		if owner == "" {
			owner = account
		}
		amount := cmp.Or(numeric(r["uiAmountString"]), numeric(r["uiAmount"]), numeric(r["amount"])/math.Pow10(e.Contract.Decimals))
		if idx, ok := owners[owner]; ok {
			e.Holders[idx].Balance += amount
			continue
		}
		owners[owner] = len(e.Holders)
		e.Holders = append(e.Holders, Holder{owner, account, 0, amount})
	}
	slices.SortStableFunc(e.Holders, func(a, b Holder) int { return cmp.Compare(b.Balance, a.Balance) })
	for i, h := range e.Holders {
		e.Holders[i].Rank = i + 1
		rows, err := p.transactions(ctx, h.Account, max(1, limit/len(e.Holders)))
		if err != nil {
			return err
		}
		for _, r := range rows {
			at := stamp(r["blockTime"])
			if at.Before(start) || at.After(end) || r["err"] != nil {
				continue
			}
			sig := str(r["signature"])
			tx, err := p.transaction(ctx, sig)
			if err != nil {
				return err
			}
			balance := func(key string) float64 {
				total := 0.0
				for _, v := range list(obj(tx["meta"])[key]) {
					b := obj(v)
					if b["owner"] != h.Address || b["mint"] != e.Contract.Address {
						continue
					}
					amount := obj(b["uiTokenAmount"])
					total += cmp.Or(numeric(amount["uiAmountString"]), numeric(amount["uiAmount"]), numeric(amount["amount"])/math.Pow10(int(numeric(amount["decimals"]))))
				}
				return total
			}
			delta := balance("postTokenBalances") - balance("preTokenBalances")
			t := Transfer{Hash: sig, TS: at, Amount: math.Abs(delta), Raw: r}
			if delta > 0 {
				t.To = h.Address
			} else {
				t.From = h.Address
			}
			e.Transfers = append(e.Transfers, t)
		}
	}
	return nil
}

func (p *Provider) evm(ctx context.Context, e *Evidence, start, end, center time.Time, limit int) error {
	var latest string
	if err := p.call(ctx, "eth_blockNumber", []any{}, &latest); err != nil {
		return err
	}
	last := int(numeric(latest))
	cache := map[int]time.Time{}
	block := func(i int, full bool) (Details, error) {
		var b Details
		err := p.call(ctx, "eth_getBlockByNumber", []any{fmt.Sprintf("0x%x", i), full}, &b)
		if err == nil {
			cache[i] = stamp(b["timestamp"])
		}
		return b, err
	}
	find := func(target time.Time) (int, error) {
		lo, hi := 0, last
		for lo < hi {
			mid := (lo + hi) / 2
			if _, ok := cache[mid]; !ok {
				if _, err := block(mid, false); err != nil {
					return 0, err
				}
			}
			if cache[mid].Before(target) {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		return lo, nil
	}
	if p.Chain == "hyperevm" {
		n, err := find(center)
		if err != nil {
			return err
		}
		count := max(1, config.Int("HYPEREVM_NATIVE_TRANSFER_BLOCK_SCAN_LIMIT", 50))
		first := max(0, n-count/2)
		for i := first; i <= min(last, first+count-1); i++ {
			b, err := block(i, true)
			if err != nil {
				return err
			}
			for _, v := range list(b["transactions"]) {
				r := obj(v)
				amount := numeric(r["value"]) / 1e18
				if amount < config.Float("HYPEREVM_NATIVE_MIN_TRANSFER_AMOUNT", 100) {
					continue
				}
				e.Transfers = append(e.Transfers, Transfer{str(r["hash"]), str(r["from"]), str(r["to"]), cache[i], amount, r})
				if len(e.Transfers) >= limit {
					return nil
				}
			}
		}
		return nil
	}
	from, err := find(start)
	if err != nil {
		return err
	}
	to, err := find(end)
	if err != nil {
		return err
	}
	address := func(v any) string {
		s := str(v)
		if len(s) < 40 {
			return ""
		}
		return "0x" + s[len(s)-40:]
	}
	for i := from; i <= to; i += 75 {
		var logs []Details
		filter := Details{"address": e.Contract.Address, "fromBlock": fmt.Sprintf("0x%x", i), "toBlock": fmt.Sprintf("0x%x", min(i+74, to)), "topics": []string{"0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"}}
		if err = p.call(ctx, "eth_getLogs", []any{filter}, &logs); err != nil {
			return err
		}
		for _, r := range logs {
			topics := list(r["topics"])
			if len(topics) < 3 {
				continue
			}
			n := int(numeric(r["blockNumber"]))
			if _, ok := cache[n]; !ok {
				if _, err = block(n, false); err != nil {
					return err
				}
			}
			e.Transfers = append(e.Transfers, Transfer{str(r["transactionHash"]), address(topics[1]), address(topics[2]), cache[n], numeric(r["data"]) / math.Pow10(e.Contract.Decimals), r})
			if len(e.Transfers) >= limit {
				return nil
			}
		}
	}
	return nil
}
