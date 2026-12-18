package onchain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/exchange"
)

type Provider struct {
	Chain, URL string
	Client     *http.Client
	Gate       exchange.Gate
	mu         sync.Mutex
	until      time.Time
}

func Providers(client *http.Client) map[string]*Provider {
	out := map[string]*Provider{}
	for chain, endpoint := range map[string]string{
		"ethereum":  config.Env("ETHERSCAN_BASE_URL", "https://api.etherscan.io"),
		"bnb":       config.Env("BNB_RPC_URL", "https://bsc.publicnode.com"),
		"solana":    config.Env("SOLANA_RPC_URL", "https://api.mainnet-beta.solana.com"),
		"hyperevm":  config.Env("HYPEREVM_RPC_URL", "https://rpc.hyperliquid.xyz/evm"),
		"coingecko": config.Env("COINGECKO_BASE_URL", "https://api.coingecko.com/api/v3"),
	} {
		interval := 100 * time.Millisecond
		if chain == "ethereum" {
			interval = 400 * time.Millisecond
		}
		if chain == "coingecko" {
			interval = time.Second
		}
		out[chain] = &Provider{Chain: chain, URL: strings.TrimRight(endpoint, "/"), Client: client, Gate: exchange.Gate{Interval: interval}}
	}
	return out
}

var limited = errors.New("provider_limited")
var unavailable = errors.New("history_unavailable")
var premium = errors.New("requires upgrade")

func (p *Provider) call(ctx context.Context, method string, params any, target any) error {
	p.mu.Lock()
	paused := time.Now().Before(p.until)
	p.mu.Unlock()
	if paused {
		return limited
	}
	if err := p.Gate.Wait(ctx); err != nil {
		return err
	}
	path, verb := p.URL, "GET"
	var body io.Reader
	switch p.Chain {
	case "ethereum":
		q := params.(url.Values)
		q.Set("action", method)
		q.Set("chainid", config.Env("ETHERSCAN_CHAIN_ID", "1"))
		q.Set("apikey", config.Env("ETHERSCAN_API_KEY", ""))
		path += "/v2/api?" + q.Encode()
	case "coingecko":
		path += method
	default:
		data, err := json.Marshal(Details{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
		verb = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, verb, path, body)
	if err != nil {
		return errors.New("invalid provider URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Chain == "coingecko" {
		key := "x-cg-demo-api-key"
		if strings.Contains(p.URL, "pro-api.coingecko") {
			key = "x-cg-pro-api-key"
		}
		if apiKey := config.Env("COINGECKO_API_KEY", ""); apiKey != "" {
			req.Header.Set(key, apiKey)
		}
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return errors.New("provider unavailable")
	}
	defer resp.Body.Close()
	cooldown := func() error { p.mu.Lock(); p.until = time.Now().Add(10 * time.Minute); p.mu.Unlock(); return limited }
	if resp.StatusCode == 429 {
		return cooldown()
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s HTTP %d", p.Chain, resp.StatusCode)
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 32<<20))
	if p.Chain == "coingecko" {
		return dec.Decode(target)
	}
	var env struct {
		Status, Message string
		Error, Result   json.RawMessage
	}
	if err = dec.Decode(&env); err != nil {
		return err
	}
	if env.Status == "0" || len(env.Error) > 0 && string(env.Error) != "null" {
		msg := strings.ToLower(env.Message + string(env.Error) + string(env.Result))
		switch {
		case strings.Contains(msg, "no transactions found"):
			return json.Unmarshal([]byte("[]"), target)
		case strings.Contains(msg, "rate limit") || strings.Contains(msg, "max calls"):
			return cooldown()
		case strings.Contains(msg, "pruned") || strings.Contains(msg, "history is not available") || strings.Contains(msg, "missing trie"):
			return unavailable
		case strings.Contains(msg, "pro") || strings.Contains(msg, "upgrade"):
			return premium
		default:
			return errors.New("provider error")
		}
	}
	if len(env.Result) == 0 || string(env.Result) == "null" {
		return unavailable
	}
	return json.Unmarshal(env.Result, target)
}

func numeric(x any) float64 {
	v := fmt.Sprint(x)
	if strings.HasPrefix(v, "0x") {
		n, ok := new(big.Int).SetString(v[2:], 16)
		if !ok {
			return 0
		}
		f, _ := n.Float64()
		return f
	}
	n, _ := strconv.ParseFloat(v, 64)
	if math.IsInf(n, 0) || math.IsNaN(n) {
		return 0
	}
	return n
}
func obj(v any) Details     { d, _ := v.(Details); return d }
func list(v any) []any      { a, _ := v.([]any); return a }
func stamp(x any) time.Time { return time.Unix(int64(numeric(x)), 0).UTC() }
func (p *Provider) transactions(ctx context.Context, account string, limit int) ([]Details, error) {
	var rows []Details
	if p.Chain == "ethereum" {
		err := p.call(ctx, "txlist", url.Values{"module": {"account"}, "address": {account}, "page": {"1"}, "offset": {strconv.Itoa(limit)}, "sort": {"desc"}}, &rows)
		return rows, err
	}
	err := p.call(ctx, "getSignaturesForAddress", []any{account, Details{"limit": min(1000, limit), "commitment": "confirmed"}}, &rows)
	return rows, err
}
func (p *Provider) transaction(ctx context.Context, sig string) (Details, error) {
	var tx Details
	err := p.call(ctx, "getTransaction", []any{sig, Details{"encoding": "jsonParsed", "commitment": "confirmed", "maxSupportedTransactionVersion": 0}}, &tx)
	return tx, err
}
