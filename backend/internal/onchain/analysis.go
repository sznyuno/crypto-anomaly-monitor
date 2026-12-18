package onchain

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

type Details = detection.Details

//go:embed reference.json
var rawRef []byte

type Contract struct {
	ID       int
	Code     string `json:"symbol_code"`
	Chain    string `json:"chain"`
	Address  string `json:"contract_address"`
	Decimals int    `json:"decimals"`
}
type Label struct {
	Chain, Address, Label string
	Type                  string `json:"address_type"`
}

var ref struct {
	Labels            []Label
	Types, Activities map[string]string
	Native            []string
	Contracts         []Contract
}

func init() {
	if err := json.Unmarshal(rawRef, &ref); err != nil {
		panic(err)
	}
}

func Normalize(chain, address string) string {
	if chain == "solana" {
		return address
	}
	return strings.ToLower(address)
}
func Short(s string) string {
	if len(s) <= 16 {
		return s
	}
	return s[:8] + "..." + s[len(s)-6:]
}
func Classify(chain, address string) (string, string) {
	address = Normalize(chain, address)
	if chain != "solana" && (address == "0x0000000000000000000000000000000000000000" || address == "0x000000000000000000000000000000000000dead") {
		return "burn", "Burn/mint address"
	}
	for _, entry := range strings.Split(config.Env("ONCHAIN_ADDRESS_LABELS", ""), ",") {
		p := strings.SplitN(entry, "|", 4)
		if len(p) == 4 && strings.TrimSpace(p[0]) == chain && Normalize(chain, strings.TrimSpace(p[1])) == address {
			return p[2], p[3]
		}
	}
	for _, v := range ref.Labels {
		if v.Chain == chain && Normalize(chain, v.Address) == address {
			return v.Type, v.Label
		}
	}
	return "unknown", ref.Types["unknown"]
}
func str(v any) string { s, _ := v.(string); return s }

func Analyze(d Details, ret float64) {
	chain, holder, counter := str(d["token_chain"]), str(d["holder_address"]), str(d["counterparty_address"])
	counter = Normalize(chain, counter)
	d["counterparty_address"] = counter
	count := int(detection.Number(d, "holder_recent_anomaly_count", 0))
	switch count {
	case 0:
		d["holder_recurrence_label"] = "впервые за 24ч"
	case 1:
		d["holder_recurrence_label"] = "повторялся 1 раз за 24ч"
	default:
		d["holder_recurrence_label"] = fmt.Sprintf("повторялся %d раза за 24ч", count)
	}
	ht, hl := Classify(chain, holder)
	ct, cl := Classify(chain, counter)
	d["holder_address_type"], d["holder_label"], d["holder_address_type_label"] = ht, hl, ref.Types[ht]
	d["counterparty_type"], d["counterparty_label"], d["counterparty_type_label"] = ct, cl, ref.Types[ct]
	d["counterparty_short"], d["holder_short"] = Short(counter), Short(holder)
	rank := detection.Number(d, "holder_rank", 0)
	dir := str(d["direction"])
	buy := dir == "buy"
	pair := func(a, b string) string {
		if buy {
			return a
		}
		return b
	}
	activity := ""
	if rank > 0 {
		d["holder_type"], d["holder_type_label"] = "top_holder", "топ-холдер"
		activity = pair("wallet_inflow", "wallet_outflow")
	} else {
		d["holder_type"], d["holder_type_label"] = "large_wallet", "крупный кошелек"
		activity = pair("large_inflow", "large_outflow")
	}
	switch ct {
	case "burn":
		activity = pair("mint", "burn")
	case "cex":
		activity = pair("cex_withdrawal", "cex_deposit")
	case "dex":
		activity = pair("dex_buy", "dex_sell")
	case "bridge":
		activity = pair("bridge_in", "bridge_out")
	case "market_maker":
		activity = "market_maker_" + dir
	default:
		switch ht {
		case "cex":
			activity = pair("cex_deposit", "cex_withdrawal")
		case "bridge":
			activity = pair("bridge_in", "bridge_out")
		case "market_maker":
			activity = "market_maker_" + dir
		}
	}
	d["activity_type"], d["activity_label"] = activity, ref.Activities[activity]
	top := float64(max(1, config.Int("ONCHAIN_HOLDER_TOP_N", 20)))
	window := float64(max(1, config.Int("ONCHAIN_HOLDER_WINDOW_BEFORE_MINUTES", 30)+config.Int("ONCHAIN_HOLDER_WINDOW_AFTER_MINUTES", 10)) * 60)
	proximity := max(0, 1-math.Abs(detection.Number(d, "time_delta_seconds", 0))/window)
	conf := detection.Number(d, "confidence", 0)
	score := conf*40 + proximity*10
	weight, bonus := 0.65, 0.0
	factors := []string{}
	add := func(v string) { factors = append(factors, v) }
	if rank > 0 {
		bonus = max(0, top-rank+1) / top
		score += 20 + bonus*10
		add(fmt.Sprintf("top_holder_rank_%.0f", rank))
		d["attribution_method"] = "top_holder_match"
	} else {
		score += 8
		add("large_transfer_fallback")
		d["attribution_method"] = "large_transfer_fallback"
	}
	if ret == 0 {
		score += 10
		add("market_direction_unknown")
		d["direction_match"] = nil
	} else if (ret > 0) == buy {
		weight = 1
		score += 20
		add("direction_matches_market_move")
		d["direction_match"] = true
	} else {
		weight = 0.35
		add("direction_conflicts_with_market_move")
		d["direction_match"] = false
	}
	if proximity >= 0.85 {
		add("transaction_close_to_anomaly")
	} else if proximity >= 0.5 {
		add("transaction_inside_analysis_window")
	} else {
		add("transaction_far_from_anomaly")
	}
	add(fmt.Sprintf("source_confidence_%.0f", conf*100))
	switch activity {
	case "wallet_inflow", "wallet_outflow":
		score += 2
		add("activity_context_wallet_transfer")
	case "large_inflow", "large_outflow":
		score -= 8
		add("generic_large_transfer_context")
	default:
		score += 8
		add("activity_context_" + activity)
	}
	if ht != "unknown" || ct != "unknown" {
		score += 5
		add("known_address_context")
	} else {
		score -= 5
		add("unknown_address_context")
	}
	if chain == "bnb" {
		score -= 3
		add("bnb_wrapped_token_context")
	}
	if n := min(5, detection.Number(d, "holder_recent_anomaly_count", 0)); n > 0 {
		score += n * 2
		add(fmt.Sprintf("holder_reappeared_%.0f_times_24h", n))
	}
	score = detection.Round(min(100, max(0, score)), 2)
	level := "low"
	if score >= 75 {
		level = "high"
	} else if score >= 50 {
		level = "medium"
	}
	d["confidence_model_version"], d["confidence_score"], d["confidence_level"], d["confidence_factors"] = 2, score, level, factors
	d["time_proximity"] = detection.Round(proximity, 4)
	d["impact_score"] = detection.Round(conf*weight*(1+bonus)*(1+math.Log10(1+detection.Number(d, "amount", 0)))*max(.2, proximity), 4)
}
