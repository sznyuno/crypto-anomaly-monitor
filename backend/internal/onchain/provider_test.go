package onchain

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/testdb"
)

func TestProviderResponses(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	prev := now.Unix() - 60
	test := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			switch r.URL.Query().Get("action") {
			case "balance":
				fmt.Fprint(w, `{"result":"12000000000000000000"}`)
			case "txlist":
				fmt.Fprintf(w, `{"result":[{"timeStamp":"%d","to":"0xabc","value":"2000000000000000000"}]}`, prev)
			case "tokenholderlist":
				fmt.Fprint(w, `{"status":"0","result":"API Pro endpoint"}`)
			case "tokentx":
				fmt.Fprintf(w, `{"result":[{"timeStamp":"%d","to":"0xabc","from":"0xdef","value":"2000000000000000000","hash":"sample"}]}`, prev)
			default:
				if r.URL.Path == "/search" {
					fmt.Fprint(w, `{"coins":[{"id":"example","symbol":"EX"}]}`)
				} else {
					fmt.Fprint(w, `{"detail_platforms":{"solana":{"contract_address":"MintA","decimal_place":9}}}`)
				}
			}
			return
		}
		var q struct{ Method string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		switch q.Method {
		case "getBalance":
			fmt.Fprint(w, `{"result":{"value":9000000000}}`)
		case "getSignaturesForAddress":
			fmt.Fprintf(w, `{"result":[{"blockTime":%d,"signature":"sig"}]}`, prev)
		case "getTransaction":
			fmt.Fprint(w, `{"result":{"transaction":{"message":{"accountKeys":[{"pubkey":"Alice"}]}},"meta":{"preBalances":[1000000000],"postBalances":[9000000000],"preTokenBalances":[],"postTokenBalances":[{"owner":"Alice","mint":"MintA","uiTokenAmount":{"uiAmountString":"5.0"}}]}}}`)
		case "getTokenLargestAccounts":
			fmt.Fprint(w, `{"result":{"value":[{"address":"acct","uiAmountString":"20"}]}}`)
		case "getAccountInfo":
			fmt.Fprint(w, `{"result":{"value":{"data":{"parsed":{"info":{"owner":"Alice"}}}}}}`)
		case "eth_blockNumber":
			fmt.Fprint(w, `{"result":"0x1"}`)
		case "eth_getBlockByNumber":
			fmt.Fprintf(w, `{"result":{"timestamp":"0x%x","transactions":[{"from":"0x1","to":"0x2","value":"0x3635c9adc5dea00000","hash":"tx"}]}}`, prev)
		case "eth_getLogs":
			fmt.Fprint(w, `{"result":[{"topics":["topic","0x0000000000000000000000000000000000000001","0x0000000000000000000000000000000000000002"],"data":"0xde0b6b3a7640000","transactionHash":"tx","blockNumber":"0x0"}]}`)
		default:
			t.Error(q.Method)
		}
	}))
	defer test.Close()
	providers := Providers(test.Client())
	for _, p := range providers {
		p.URL = test.URL
		p.Gate.Interval = 0
	}
	t.Setenv("SOLANA_WATCH_ADDRESSES", "vault:Alice")
	t.Setenv("ETHEREUM_WATCH_ADDRESSES", "vault:0xabc")
	for _, chain := range []string{"ethereum", "solana", "bnb", "hyperevm"} {
		p := providers[chain]
		if chain == "ethereum" || chain == "solana" {
			symbols, err := p.Discover(t.Context())
			if err != nil || len(symbols) != 1 {
				t.Fatal(err)
			}
			candles, err := p.Fetch(t.Context(), symbols[0])
			if err != nil {
				t.Fatal(err)
			}
			want := 2.0
			if chain == "solana" {
				want = 8
			}
			valid := false
			for _, c := range candles {
				if c.TS.Unix() == prev && c.Volume == want && c.Trades == 1 {
					valid = true
				}
			}
			if !valid {
				t.Fatal(chain, candles)
			}
		}
		e, err := p.Evidence(t.Context(), Contract{Address: "MintA", Chain: chain, Decimals: 18}, now)
		if err != nil || len(e.Transfers) == 0 || e.Transfers[0].Amount <= 0 {
			t.Fatal(chain, err, e)
		}
		if chain == "solana" && (e.Transfers[0].To != "Alice" || e.Transfers[0].Amount != 5) {
			t.Fatal(e)
		}
	}
	t.Run("discovery", func(t *testing.T) {
		db := testdb.New(t)
		cs, _, err := providers["coingecko"].Contracts(t.Context(), db, "EXUSDT")
		if err != nil || len(cs) != 1 || cs[0].Address != "MintA" || cs[0].Decimals != 9 {
			t.Fatal(cs, err)
		}
	})
}
