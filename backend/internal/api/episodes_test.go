package api

import (
	"testing"
	"time"
)

func TestEpisodeChain(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var rows []Anomaly
	for i, s := range []int{361, 240, 120, 0} {
		rows = append(rows, Anomaly{ID: i + 1, Symbol: "BTCUSDT", Source: "binance_spot", Type: "price_move", Chain: "cex", TS: base.Add(time.Duration(s) * time.Second), Score: 50, Severity: "medium", Details: Details{}, Status: "active"})
	}
	rows[2].Source = "bybit_spot"
	rows[2].Type = "volume_spike"
	rows[2].Score = 90
	rows[2].Severity = "critical"
	rows[3].Details["holder_analysis"] = Details{"status": "found", "confidence_score": 80}
	got := episode([]Anomaly{rows[3], rows[2], rows[1]})
	if got.ID != 4 || got.Count != 3 || got.Score != 90 || got.Severity != "critical" || got.Type != "price_move+volume_spike" || len(got.Sources) != 2 {
		t.Fatal(got)
	}
}
