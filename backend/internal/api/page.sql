-- Project only the fields needed for grouping. The longer JSON descriptions
-- are read in full for the requested page, after computing transfer ownership.
WITH selected AS (
    SELECT id, code, chain, status, ts, details->'holder_analysis' AS h
    FROM (%s) filtered
), boundaries AS (
    SELECT id, code, chain, status, ts,
        lag(ts) OVER (PARTITION BY code, chain, status ORDER BY ts, id) AS prev,
        CASE WHEN h->>'status'='found' AND h->>'tx_hash'<>'' AND h->>'holder_address'<>'' THEN
            jsonb_build_array(h->>'token_chain',h->>'contract_address',h->>'tx_hash',h->>'holder_address',h->>'direction',status)
        END AS transfer
    FROM selected
), numbered AS (
    SELECT id, code, chain, status, ts,
        count(*) FILTER (WHERE prev IS NULL OR ts-prev > interval '120 seconds')
          OVER (PARTITION BY code, chain, status ORDER BY ts, id) AS episode,
        CASE WHEN transfer IS NOT NULL THEN
          first_value(id) OVER (PARTITION BY transfer ORDER BY ts DESC,id DESC)
        END AS owner
    FROM boundaries
), grouped AS (
    SELECT code, chain, status, episode, max(ts) AS ended, max(id) AS tie
    FROM numbered GROUP BY code, chain, status, episode
), page AS (
    SELECT * FROM grouped ORDER BY ended DESC,tie DESC LIMIT $%d OFFSET $%d
), members AS (
    SELECT n.id, n.owner, p.tie, p.ended
    FROM numbered n JOIN page p USING(code, chain, status, episode)
)
SELECT totals.total, m.tie, m.owner, coalesce(a.id,0), coalesce(s.code,''), coalesce(s.source,''), coalesce(s.chain,''), coalesce(a.ts, timestamp 'epoch'),
       coalesce(a.anomaly_type,''), coalesce(a.score,0), coalesce(a.severity,''), a.details, coalesce(a.status,'')
FROM (SELECT count(*) AS total FROM grouped) totals
LEFT JOIN members m ON true
LEFT JOIN anomalies a ON a.id=m.id
LEFT JOIN symbols s ON s.id=a.symbol_id
ORDER BY m.ended DESC, m.tie DESC, a.ts, a.id
