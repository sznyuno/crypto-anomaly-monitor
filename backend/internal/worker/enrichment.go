package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/onchain"
)

type Enricher struct {
	DB        *sql.DB
	Providers map[string]*onchain.Provider
}
type candidate struct {
	ID                 int
	Code, Source, Kind string
	TS                 time.Time
	Score              float64
	Details            Details
}

func (e Enricher) Run(ctx context.Context) error {
	if !config.Enabled("ONCHAIN_HOLDER_ENRICHMENT_ENABLED", true) {
		return nil
	}
	for range max(1, config.Int("ONCHAIN_HOLDER_ENRICHMENT_BATCH_SIZE", 5)) {
		var a candidate
		var raw []byte
		err := e.DB.QueryRowContext(ctx, `select a.id,s.code,s.source,a.anomaly_type,a.ts,a.score,a.details from anomalies a join symbols s on s.id=a.symbol_id
  where a.status='active' and s.chain='cex' and a.ts>=now()-make_interval(hours=>$1)
  and coalesce(a.details->'holder_analysis'->>'status','pending')='pending' order by a.ts desc,a.score desc,a.id limit 1`, max(1, config.Int("ONCHAIN_HOLDER_ENRICHMENT_LOOKBACK_HOURS", 24))).Scan(&a.ID, &a.Code, &a.Source, &a.Kind, &a.TS, &a.Score, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &a.Details); err != nil {
			return err
		}
		contracts, status, err := e.Providers["coingecko"].Contracts(ctx, e.DB, a.Code)
		if err != nil {
			return err
		}
		var evidence []onchain.Evidence
		for _, c := range contracts {
			p := e.Providers[c.Chain]
			if p == nil {
				status = "provider_error"
				continue
			}
			v, err := p.Evidence(ctx, c, a.TS)
			if err != nil {
				status = onchain.Status(err)
				continue
			}
			evidence = append(evidence, v)
		}
		if err = e.save(ctx, a, status, evidence); err != nil {
			return err
		}
	}
	return nil
}

func (e Enricher) save(ctx context.Context, a candidate, status string, evidence []onchain.Evidence) error {
	tx, err := e.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	err = tx.QueryRowContext(ctx, "select details from anomalies where id=$1 and status='active' and score=$2 for update", a.ID, a.Score).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var current Details
	if err = json.Unmarshal(raw, &current); err != nil {
		return err
	}
	ret := detection.Number(a.Details, "return_1m", 0)
	if detection.Number(current, "return_1m", 0) != ret {
		return nil
	}
	best := Details{"status": status}
	bestScore := -1.0
	for _, v := range evidence {
		c := v.Contract
		holders := map[string]onchain.Holder{}
		for _, h := range v.Holders {
			holders[h.Address] = h
			_, err = tx.ExecContext(ctx, `insert into token_holder_snapshots(token_contract_id,holder_address,token_account,holder_rank,balance,snapshot_ts) values($1,$2,nullif($3,''),$4,$5,$6)`, c.ID, h.Address, h.Account, h.Rank, h.Balance, a.TS)
			if err != nil {
				return err
			}
		}
		for _, tr := range v.Transfers {
			for _, direction := range []string{"buy", "sell"} {
				address, counter := tr.To, tr.From
				if direction == "sell" {
					address, counter = counter, address
				}
				address, counter = onchain.Normalize(c.Chain, address), onchain.Normalize(c.Chain, counter)
				if address == "" {
					continue
				}
				h, ok := holders[address]
				conf := .85
				if v.Fallback {
					if ret != 0 && (ret > 0) != (direction == "buy") {
						continue
					}
					conf = .45
					if c.Chain == "hyperevm" {
						conf = .35
					}
				} else if !ok {
					continue
				} else if c.Chain == "solana" {
					conf = .7
				}
				var owner int
				err = tx.QueryRowContext(ctx, `select i.anomaly_id from anomaly_holder_impacts i join anomalies a on a.id=i.anomaly_id where token_contract_id=$1 and tx_hash=$2 and holder_address=$3 and direction=$4 and a.status='active' and i.anomaly_id<>$5 order by i.score desc limit 1`, c.ID, tr.Hash, address, direction, a.ID).Scan(&owner)
				if err == nil {
					if bestScore < 0 {
						best = Details{"status": "deduplicated", "deduplicated_to_anomaly_id": owner, "reason": "same_transfer_already_attributed"}
					}
					continue
				}
				if !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				delta := int(tr.TS.Sub(a.TS).Seconds())
				d := Details{"status": "found", "holder_address": address, "counterparty_address": counter, "holder_balance": h.Balance, "holder_rank": h.Rank, "direction": direction, "amount": tr.Amount, "token_chain": c.Chain, "contract_address": c.Address, "tx_hash": tr.Hash, "tx_ts": tr.TS, "time_delta_seconds": delta, "confidence": conf}
				var recurrence []byte
				err = tx.QueryRowContext(ctx, `select json_build_object('holder_recent_anomaly_count',count(distinct i.anomaly_id),'holder_recent_tx_count',count(distinct i.tx_hash),'holder_recent_window_hours',24,'holder_recent_last_seen_ts',max(a.ts),'holder_recent_symbols',coalesce(array_agg(distinct c.symbol_code),'{}'),'holder_recent_directions',coalesce(array_agg(distinct i.direction),'{}')) from anomaly_holder_impacts i join anomalies a on a.id=i.anomaly_id join token_contracts c on c.id=i.token_contract_id
     where c.base_asset=(select base_asset from token_contracts where id=$2)
     and case when $3::text='solana' or c.chain='solana' then c.chain=$3 and i.holder_address=$1 else lower(i.holder_address)=lower($1) end
     and a.ts between $4::timestamp-interval '24 hours' and $4 and a.id<>$5`, address, c.ID, c.Chain, a.TS, a.ID).Scan(&recurrence)
				if err != nil {
					return err
				}
				if err = json.Unmarshal(recurrence, &d); err != nil {
					return err
				}
				onchain.Analyze(d, ret)
				impact := detection.Number(d, "impact_score", 0)
				explanation := fmt.Sprintf("%s · %v · %s · %.6g", c.Chain, d["activity_label"], onchain.Short(address), tr.Amount)
				d["explanation"] = explanation
				rec := maps.Clone(tr.Raw)
				if rec == nil {
					rec = Details{}
				}
				rec["_counterparty_address"] = counter
				rec["_holder_activity"] = d
				_, err = tx.ExecContext(ctx, `insert into token_transfers(token_contract_id,tx_hash,ts,holder_address,counterparty_address,direction,amount,raw) values($1,$2,$3,$4,$5,$6,$7,$8) on conflict do nothing`, c.ID, tr.Hash, tr.TS, address, counter, direction, tr.Amount, rec)
				if err != nil {
					return err
				}
				_, err = tx.ExecContext(ctx, `insert into anomaly_holder_impacts(anomaly_id,token_contract_id,holder_address,holder_rank,holder_balance,direction,amount,tx_hash,tx_ts,time_delta_seconds,confidence,score,explanation,raw,created_at)
    values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,now()) on conflict do nothing`, a.ID, c.ID, address, h.Rank, h.Balance, direction, tr.Amount, tr.Hash, tr.TS, delta, conf, impact, explanation, rec)
				if err != nil {
					return err
				}
				if impact > bestScore {
					bestScore = impact
					best = d
				}
			}
		}
	}
	boost := detection.Round(min(max(0, bestScore*config.Float("ONCHAIN_HOLDER_SCORE_BOOST_MULTIPLIER", .8)), max(0, config.Float("ONCHAIN_HOLDER_SCORE_BOOST_MAX", 8))), 4)
	final := detection.Round(min(100, a.Score+boost), 4)
	best["score_boost"] = boost
	current["holder_analysis"], current["holder_score_boost"], current["market_score"], current["market_severity"] = best, boost, a.Score, detection.Severity(a.Score)
	current["holder_adjusted_score"], current["holder_adjusted_severity"] = final, detection.Severity(final)
	maps.Copy(current, detection.Confidence(final, current, []string{a.Kind}, []string{a.Source}, 1))
	if _, err = tx.ExecContext(ctx, "update anomalies set score=$2,severity=$3,details=$4 where id=$1", a.ID, final, detection.Severity(final), current); err != nil {
		return err
	}
	copy := maps.Clone(best)
	if bestScore >= 0 {
		if err = Queue(ctx, tx, a.ID, "holder"); err != nil {
			return err
		}
		copy = Details{"status": "deduplicated", "deduplicated_to_anomaly_id": a.ID, "reason": "same_episode_holder_analysis_already_attributed"}
	}
	_, err = tx.ExecContext(ctx, `update anomalies a set details=jsonb_set(a.details::jsonb,'{holder_analysis}',$1::jsonb)::json from symbols s where s.id=a.symbol_id and s.code=$2 and s.chain='cex' and a.status='active' and a.id<>$3 and a.ts between $4::timestamp-interval '120 seconds' and $4::timestamp+interval '120 seconds' and a.details->'holder_analysis'->>'status'='pending'`, copy, a.Code, a.ID, a.TS)
	if err != nil {
		return err
	}
	return tx.Commit()
}
