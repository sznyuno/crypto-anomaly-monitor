package detection

import "slices"

type Details = map[string]any

func Number(m Details, key string, fallback float64) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return fallback
}

func Unique(values []string) []string {
	out := []string{}
	for _, v := range values {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func Confidence(score float64, details Details, types, sources []string, count int) Details {
	score = max(0, min(100, score))
	factors := []string{}
	add := func(f string) { factors = append(factors, f) }
	switch {
	case score >= 85:
		add("market_score_extreme")
	case score >= 65:
		add("market_score_strong")
	case score >= 40:
		add("market_score_confirmed")
	}
	nt, ns := len(Unique(types)), len(Unique(sources))
	value := score * 0.45
	switch {
	case nt >= 3:
		value += 16
		add("three_market_components")
	case nt == 2:
		value += 13
		add("multiple_market_components")
	case nt == 1:
		value += 8
		add("single_market_component")
	}
	switch {
	case ns >= 3:
		value += 18
		add("broad_source_confirmation")
	case ns == 2:
		value += 10
		add("multi_source_confirmation")
	}
	if count > max(nt, ns, 1) {
		add("repeated_episode_signals")
	}
	a, ok := details["holder_analysis"].(Details)
	if !ok {
		add("holder_not_checked")
	} else {
		switch a["status"] {
		case "found":
			h := Number(a, "confidence_score", -1)
			if h < 0 {
				h = Number(a, "confidence", 0) * 100
			}
			h = min(100, max(h, 0))
			add("holder_confirmed")
			switch {
			case h >= 75:
				add("holder_high_confidence")
			case h >= 50:
				add("holder_medium_confidence")
			default:
				add("holder_low_confidence")
			}
			value += 6 + h*0.16
		case "no_activity":
			value += 2
			add("holder_checked_no_activity")
		case "deduplicated":
			value++
			add("holder_deduplicated")
		case "no_contract", "native_asset":
			add("holder_contract_unavailable")
		case "history_unavailable", "provider_limited", "provider_error":
			add("holder_provider_unavailable")
		default:
			add("holder_pending")
		}
	}
	value = Round(min(100, value), 2)
	level := "low"
	if value >= 70 {
		level = "high"
	} else if value >= 45 {
		level = "medium"
	}
	return Details{"anomaly_confidence_model_version": 1, "anomaly_confidence_score": value, "anomaly_confidence_level": level, "anomaly_confidence_factors": factors}
}
