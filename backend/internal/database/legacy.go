package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

// Existing databases may predate the 0–100 model. Preserve the source
// scores and only rewrite rows which lack the current model versions.
func upgradeScores(ctx context.Context, tx *sql.Tx) error {
	type record struct {
		id           int
		score        float64
		kind, source string
		raw          []byte
	}
	after := 0
	for {
		rows, err := tx.QueryContext(ctx, `select a.id,a.score,a.anomaly_type,s.source,a.details
   from anomalies a join symbols s on s.id=a.symbol_id where a.id>$1
   and (coalesce(a.details->>'score_model_version','1') in ('1','2') or a.details->>'anomaly_confidence_model_version' is null)
   order by a.id limit 250`, after)
		if err != nil {
			return err
		}
		var batch []record
		for rows.Next() {
			var r record
			if err = rows.Scan(&r.id, &r.score, &r.kind, &r.source, &r.raw); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, r)
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, r := range batch {
			after = r.id
			var d detection.Details
			if err = json.Unmarshal(r.raw, &d); err != nil {
				return err
			}
			if d == nil {
				d = detection.Details{}
			}
			version := detection.Number(d, "score_model_version", 1)
			if version < 3 {
				market := detection.Number(d, "market_score", r.score)
				raw := detection.Number(d, "raw_composite_score", detection.Number(d, "legacy_market_score", -1))
				if raw < 0 && version < 2 {
					raw = detection.Number(d, "market_score", detection.Number(d, "original_score", r.score))
				}
				if raw >= 0 {
					market = detection.Score(raw)
				}
				boost := detection.Round(max(0, detection.Number(d, "holder_score_boost", detection.Number(d, "score_boost", 0))), 4)
				d["previous_score_model_version"], d["previous_model_score"] = version, r.score
				if _, ok := d["legacy_final_score"]; !ok {
					d["legacy_final_score"] = r.score
				}
				if _, ok := d["legacy_market_score"]; !ok {
					if raw >= 0 {
						d["legacy_market_score"] = raw
					} else {
						d["legacy_market_score"] = market
					}
				}
				d["score_model_version"], d["score_scale"], d["score_formula"] = 3, "0-100", "saturating_raw_v3"
				d["market_score"], d["market_severity"], d["holder_score_boost"] = market, detection.Severity(market), boost
				r.score = detection.Round(min(100, max(0, market+boost)), 4)
				d["holder_adjusted_score"], d["holder_adjusted_severity"] = r.score, detection.Severity(r.score)
			}
			maps.Copy(d, detection.Confidence(r.score, d, []string{r.kind}, []string{r.source}, 1))
			if _, err = tx.ExecContext(ctx, "update anomalies set details=$2,score=$3,severity=$4 where id=$1", r.id, d, r.score, detection.Severity(r.score)); err != nil {
				return err
			}
		}
	}
}
