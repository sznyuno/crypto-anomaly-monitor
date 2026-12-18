package api

import (
	"context"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/onchain"
)

const impactQuery = `select i.id,i.anomaly_id,c.symbol_code symbol,c.chain token_chain,c.contract_address,
 i.holder_address,i.holder_rank,i.holder_balance,i.holder_share_percent,i.direction,i.amount,i.amount_usd,
 i.tx_hash,i.tx_ts,i.time_delta_seconds,i.confidence,i.score,i.explanation,
 coalesce(nullif(i.raw->>'_counterparty_address',''), nullif(i.raw->>'counterparty_address',''),
 i.raw->'_holder_activity'->>'counterparty_address',
 case when i.direction='buy' then coalesce(i.raw->>'from_address',i.raw->>'from','0x'||right(i.raw->'topics'->>1,40))
 else coalesce(i.raw->>'to_address',i.raw->>'to','0x'||right(i.raw->'topics'->>2,40)) end,'') counterparty_address,
 (a.details->>'return_1m')::float8 ret, recent.*,24 holder_recent_window_hours
 from anomaly_holder_impacts i join token_contracts c on c.id=i.token_contract_id join anomalies a on a.id=i.anomaly_id
 cross join lateral (select count(distinct h.anomaly_id) holder_recent_anomaly_count,count(distinct h.tx_hash) holder_recent_tx_count,
 max(b.ts) holder_recent_last_seen_ts,coalesce((array_agg(distinct k.symbol_code))[1:5],'{}') holder_recent_symbols,
 coalesce(array_agg(distinct h.direction),'{}') holder_recent_directions
 from anomaly_holder_impacts h join anomalies b on b.id=h.anomaly_id join token_contracts k on k.id=h.token_contract_id
 where h.anomaly_id<>a.id and k.base_asset=c.base_asset and b.ts between a.ts-interval '24 hours' and a.ts
 and case when c.chain='solana' or k.chain='solana' then k.chain=c.chain and h.holder_address=i.holder_address
 else lower(h.holder_address)=lower(i.holder_address) end) recent where `

func decorate(items []Details) {
	for _, item := range items {
		onchain.Analyze(item, detection.Number(item, "ret", 0))
		delete(item, "ret")
	}
}

// Older snapshots have transfer evidence but lack classification and confidence.
// Load only the affected rows in one query, without rewriting historical data.
func (s Server) completeHolders(ctx context.Context, rows []Anomaly) error {
	pending := map[int]Details{}
	var ids []int
	for _, a := range rows {
		h, _ := a.Details["holder_analysis"].(Details)
		if h["status"] == "found" && (h["holder_recent_anomaly_count"] == nil || h["activity_type"] == nil || h["confidence_score"] == nil || detection.Number(h, "confidence_model_version", 0) < 2) {
			ids = append(ids, a.ID)
			pending[a.ID] = h
		}
	}
	if len(ids) == 0 {
		return nil
	}
	impacts, err := s.objects(ctx, impactQuery+`i.anomaly_id=any($1::int[])
	 and coalesce(nullif(a.details->'holder_analysis'->>'tx_hash',''),i.tx_hash)=i.tx_hash
	 and coalesce(nullif(a.details->'holder_analysis'->>'holder_address',''),i.holder_address)=i.holder_address
	 order by i.score desc,i.tx_ts`, ids)
	if err != nil {
		return err
	}
	for _, i := range impacts {
		id := int(detection.Number(i, "anomaly_id", 0))
		h, ok := pending[id]
		if !ok {
			continue
		}
		for k, v := range i {
			if strings.HasPrefix(k, "holder_recent_") || k == "counterparty_address" || k == "holder_rank" || k == "time_delta_seconds" || k == "confidence" || k == "direction" || k == "token_chain" || k == "holder_address" {
				h[k] = v
			}
		}
		delete(pending, id)
	}
	for _, a := range rows {
		h, _ := a.Details["holder_analysis"].(Details)
		if h["status"] != "found" {
			continue
		}
		if h["activity_type"] != nil && h["confidence_score"] != nil && detection.Number(h, "confidence_model_version", 0) >= 2 {
			continue
		}
		// Preserve the original market contribution and attribution method.
		computed := maps.Clone(h)
		onchain.Analyze(computed, detection.Number(a.Details, "return_1m", 0))
		delete(computed, "impact_score")
		delete(computed, "attribution_method")
		maps.Copy(h, computed)
	}
	return nil
}

func (s Server) impacts(r *http.Request) (any, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return nil, failure{422, "Invalid id"}
	}
	var exists bool
	if err = s.DB.QueryRowContext(r.Context(), "select exists(select from anomalies where id=$1)", id).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, failure{404, "Anomaly not found"}
	}
	items, err := s.objects(r.Context(), impactQuery+"i.anomaly_id=$1 order by i.score desc,i.tx_ts", id)
	if err != nil {
		return nil, err
	}
	decorate(items)
	return Details{"items": items, "total": len(items)}, nil
}

const linkQuery = `with tx as (
 select case when c.chain='solana' then holder_address else lower(holder_address) end h,
 case when c.chain='solana' then counterparty_address else lower(counterparty_address) end p,
 t.id,direction,ts,tx_hash,amount,amount_usd,c.symbol_code from token_transfers t join token_contracts c on c.id=t.token_contract_id where c.chain=$1 and counterparty_address<>''
 ), recent as (select * from tx where $2 in (h,p) order by ts desc,id limit 1000),
 peers as (select *,case when h=$2 then p else h end peer,(h=$2)=(direction='buy') incoming from recent where h<>p)
 select $1::text chain,peer address,count(*) tx_count,count(*) filter(where incoming) inflow_count,
 count(*) filter(where not incoming) outflow_count,sum(amount::float8 order by ts desc,id) total_amount,round(sum(amount_usd),2) total_amount_usd,
 array_agg(symbol_code order by ts desc,id) symbols,max(ts) last_seen_ts,(array_agg(tx_hash order by ts desc,id))[1] last_tx_hash
 from peers group by peer order by total_amount desc,tx_count desc,last_seen_ts desc,peer limit $3`

func (s Server) wallet(r *http.Request) (any, error) {
	chain, address := strings.ToLower(r.PathValue("chain")), r.PathValue("address")
	wallet := onchain.Normalize(chain, address)
	limit, err := param(r, "limit", 50, 200)
	if err != nil {
		return nil, err
	}
	maxLinks, err := param(r, "links_limit", 20, 50)
	if err != nil {
		return nil, err
	}
	items, err := s.objects(r.Context(), impactQuery+"c.chain=$1 and (case when c.chain='solana' then i.holder_address else lower(i.holder_address) end)=$2 order by i.tx_ts desc,i.id", chain, wallet)
	if err != nil {
		return nil, err
	}
	decorate(items)
	links, err := s.objects(r.Context(), linkQuery, chain, wallet, maxLinks)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		addr := l["address"].(string)
		kind, label := onchain.Classify(chain, addr)
		l["address_short"], l["address_type"], l["address_label"] = onchain.Short(addr), kind, label
		l["address_type_label"] = kind
		if kind == "unknown" {
			l["address_label"] = nil
		}
		l["total_amount"] = detection.Round(detection.Number(l, "total_amount", 0), 6)
		var codes []string
		for _, code := range l["symbols"].([]any) {
			codes = append(codes, code.(string))
		}
		codes = detection.Unique(codes)
		l["symbols"] = codes[:min(12, len(codes))]
		l["direction"], l["direction_label"] = "mixed", "входящие и исходящие"
		if l["inflow_count"] == float64(0) {
			l["direction"], l["direction_label"] = "outflow", "исходящие от кошелька"
		}
		if l["outflow_count"] == float64(0) {
			l["direction"], l["direction_label"] = "inflow", "входящие к кошельку"
		}
	}
	ids, contracts := map[any]bool{}, map[any]bool{}
	var symbols, dirs []string
	var conf, impact float64
	buys, sells := 0, 0
	for _, i := range items {
		ids[i["anomaly_id"]] = true
		contracts[i["contract_address"]] = true
		symbols = append(symbols, i["symbol"].(string))
		dirs = append(dirs, i["direction"].(string))
		if i["direction"] == "buy" {
			buys++
		} else if i["direction"] == "sell" {
			sells++
		}
		conf += detection.Number(i, "confidence_score", 0)
		impact += detection.Number(i, "score", 0)
	}
	symbols = detection.Unique(symbols)
	summary := Details{"chain": chain, "holder_address": address, "holder_short": onchain.Short(address), "total_impacts": len(items), "unique_anomalies": len(ids), "unique_contracts": len(contracts), "unique_symbols": len(symbols), "buy_count": buys, "sell_count": sells, "symbols": symbols[:min(20, len(symbols))], "directions": detection.Unique(dirs), "first_seen_ts": nil, "last_seen_ts": nil, "avg_confidence_score": nil, "avg_impact_score": nil, "holder_label": nil, "holder_address_type": nil, "holder_address_type_label": nil}
	if n := len(items); n > 0 {
		summary["first_seen_ts"], summary["last_seen_ts"] = items[n-1]["tx_ts"], items[0]["tx_ts"]
		summary["avg_confidence_score"], summary["avg_impact_score"] = detection.Round(conf/float64(n), 2), detection.Round(impact/float64(n), 2)
		for _, k := range []string{"holder_address", "holder_label", "holder_address_type", "holder_address_type_label"} {
			summary[k] = items[0][k]
		}
	}
	return Details{"summary": summary, "items": items[:min(limit, len(items))], "total": len(items), "links": links}, nil
}
