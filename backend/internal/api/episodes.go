package api

import (
	"maps"
	"strings"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

type Details = detection.Details

type Anomaly struct {
	ID       int        `json:"id"`
	Symbol   string     `json:"symbol"`
	Source   string     `json:"source"`
	Chain    string     `json:"chain"`
	TS       time.Time  `json:"ts"`
	Start    *time.Time `json:"episode_start_ts"`
	End      *time.Time `json:"episode_end_ts"`
	Type     string     `json:"anomaly_type"`
	Types    []string   `json:"anomaly_types"`
	Sources  []string   `json:"sources"`
	Count    int        `json:"grouped_count"`
	IDs      []int      `json:"grouped_ids"`
	Score    float64    `json:"score"`
	Severity string     `json:"severity"`
	Details  Details    `json:"details"`
	Status   string     `json:"status"`
}

var ranks = map[string]int{"found": 5, "history_unavailable": 4, "provider_limited": 4, "provider_error": 3, "no_activity": 2, "no_contract": 2, "native_asset": 2, "deduplicated": 1, "pending": 0}
var severity = map[string]int{"critical": 4, "high": 3, "medium": 2, "low": 1}

func (a Anomaly) holderRank() int {
	analysis, _ := a.Details["holder_analysis"].(Details)
	status, _ := analysis["status"].(string)
	if n, ok := ranks[status]; ok {
		return n
	}
	return -1
}

func (a *Anomaly) single() {
	a.Types = []string{a.Type}
	a.Sources = []string{a.Source}
	a.IDs = []int{a.ID}
	a.Count = 1
	if a.Details == nil {
		a.Details = Details{}
	}
	maps.Copy(a.Details, detection.Confidence(a.Score, a.Details, a.Types, a.Sources, 1))
}

func episode(items []Anomaly) Anomaly {
	holder, best, strongest := items[0], items[0], items[0]
	var types, sources []string
	var ids []int
	for _, a := range items {
		if a.holderRank() > holder.holderRank() || a.holderRank() == holder.holderRank() && a.Score > holder.Score {
			holder = a
		}
		if a.Score > best.Score {
			best = a
		}
		if severity[a.Severity] > severity[strongest.Severity] {
			strongest = a
		}
		types = append(types, a.Type)
		sources = append(sources, a.Source)
		ids = append(ids, a.ID)
	}
	out := holder
	out.TS = items[0].TS
	start, end := out.TS, items[len(items)-1].TS
	out.Start, out.End = &start, &end
	out.Score, out.Severity = best.Score, strongest.Severity
	out.Sources, out.Types = detection.Unique(sources), detection.Unique(types)
	out.Source, out.Type = out.Sources[0], strings.Join(out.Types, "+")
	out.IDs, out.Count = ids, len(ids)
	d := maps.Clone(best.Details)
	if d == nil {
		d = Details{}
	}
	// Legacy details use ISO timestamps without an offset, in UTC.
	const iso = "2006-01-02T15:04:05.999999"
	d["episode_start_ts"], d["episode_end_ts"] = start.UTC().Format(iso), end.UTC().Format(iso)
	d["grouped_anomaly_count"], d["grouped_anomaly_ids"] = out.Count, ids
	d["grouped_anomaly_types"], d["grouped_sources"] = out.Types, out.Sources
	if h, ok := holder.Details["holder_analysis"].(Details); ok {
		d["holder_analysis"] = h
		d["holder_score_boost"] = detection.Number(holder.Details, "holder_score_boost", detection.Number(d, "holder_score_boost", 0))
	}
	maps.Copy(d, detection.Confidence(out.Score, d, out.Types, out.Sources, out.Count))
	out.Details = d
	return out
}

func (a *Anomaly) deduplicate(owner int) {
	h, _ := a.Details["holder_analysis"].(Details)
	a.Details["holder_score_boost"] = 0
	a.Details["holder_analysis"] = Details{"status": "deduplicated", "deduplicated_to_anomaly_id": owner, "reason": "same_transfer_already_attributed", "tx_hash": h["tx_hash"], "holder_address": h["holder_address"], "direction": h["direction"], "holder_short": h["holder_short"]}
	a.Score = detection.Number(a.Details, "market_score", detection.Number(a.Details, "original_score", a.Score))
	if v, ok := a.Details["market_severity"].(string); ok {
		a.Severity = v
	}
}
