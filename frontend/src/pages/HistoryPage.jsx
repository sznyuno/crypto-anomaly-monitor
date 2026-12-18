import React, { useMemo, useState } from "react";

import { fetchAnomalies, fetchHolderImpacts } from "../api/client";
import AnomalyExplanationCard from "../components/AnomalyExplanationCard";
import HolderActivity from "../components/HolderActivity";
import { formatAnomalyTypeSummary, formatSourceSummary, groupAnomalyRows } from "../utils/anomalyGroups";
import { formatAnomalyType, formatChain, formatHolderDirection, formatSeverity, formatSource } from "../utils/labels";
import { HOLDER_ACTIVITY_LABEL, formatActivityType, formatConfidenceLevel, getTransactionExplorerUrl } from "../utils/onchain";
import { formatTimestamp } from "../utils/time";

function HistoryPage({ token, timezoneMode, onOpenWallet }) {
  const [symbol, setSymbol] = useState("");
  const [source, setSource] = useState("");
  const [chain, setChain] = useState("");
  const [status, setStatus] = useState("");
  const [minScore, setMinScore] = useState("");
  const [type, setType] = useState("");
  const [severity, setSeverity] = useState("");
  const [items, setItems] = useState([]);
  const [selectedAnomaly, setSelectedAnomaly] = useState(null);
  const [holderImpacts, setHolderImpacts] = useState([]);
  const [impactsLoading, setImpactsLoading] = useState(false);
  const [error, setError] = useState("");

  const params = useMemo(() => {
    const p = new URLSearchParams({ page: "1", page_size: "100" });
    if (symbol) p.set("symbol", symbol);
    if (source) p.set("source", source);
    if (chain) p.set("chain", chain);
    if (status) p.set("status", status);
    if (minScore) p.set("min_score", minScore);
    if (type) p.set("type", type);
    if (severity) p.set("severity", severity);
    return p.toString();
  }, [symbol, source, chain, status, minScore, type, severity]);

  const search = async () => {
    try {
      setError("");
      const data = await fetchAnomalies(token, params);
      setItems(data.items || []);
      setSelectedAnomaly(null);
      setHolderImpacts([]);
    } catch (err) {
      setError(err.message || "Не удалось выполнить поиск");
    }
  };

  const selectAnomaly = async (item) => {
    setSelectedAnomaly(item);
    setHolderImpacts([]);
    setImpactsLoading(true);
    try {
      const data = await fetchHolderImpacts(token, item.id);
      setHolderImpacts(data.items || []);
    } catch (err) {
      setError(err.message || "Не удалось загрузить действия холдеров");
    } finally {
      setImpactsLoading(false);
    }
  };

  const formatDelta = (seconds) => {
    const minutes = Math.abs(seconds) / 60;
    return `${seconds >= 0 ? "+" : "-"}${minutes.toFixed(1)} мин`;
  };

  const openImpactWallet = (impact, event) => {
    event.stopPropagation();
    if (!onOpenWallet) return;
    onOpenWallet({
      chain: impact.token_chain,
      address: impact.holder_address,
      label: impact.holder_label || `${impact.holder_address.slice(0, 8)}...${impact.holder_address.slice(-6)}`,
    });
  };

  const groupedItems = groupAnomalyRows(items);

  return (
    <div className="stack">
      <section className="card">
        <h2>История аномалий</h2>
        <div className="filters">
          <input placeholder="Пара (например, BTCUSDT)" value={symbol} onChange={(e) => setSymbol(e.target.value)} />
          <select value={source} onChange={(e) => setSource(e.target.value)}>
            <option value="">Все источники</option>
            <option value="binance_spot">{formatSource("binance_spot")}</option>
            <option value="bybit_spot">{formatSource("bybit_spot")}</option>
            <option value="mexc_spot">{formatSource("mexc_spot")}</option>
            <option value="bitget_spot">{formatSource("bitget_spot")}</option>
            <option value="bingx_spot">{formatSource("bingx_spot")}</option>
            <option value="bscscan_account">{formatSource("bscscan_account")}</option>
            <option value="etherscan_account">{formatSource("etherscan_account")}</option>
            <option value="solana_rpc">{formatSource("solana_rpc")}</option>
          </select>
          <select value={chain} onChange={(e) => setChain(e.target.value)}>
            <option value="">Все сегменты</option>
            <option value="cex">{formatChain("cex")}</option>
            <option value="bnb">{formatChain("bnb")}</option>
            <option value="ethereum">{formatChain("ethereum")}</option>
            <option value="solana">{formatChain("solana")}</option>
          </select>
          <select value={type} onChange={(e) => setType(e.target.value)}>
            <option value="">Все типы</option>
            <option value="price_move">{formatAnomalyType("price_move")}</option>
            <option value="volume_spike">{formatAnomalyType("volume_spike")}</option>
            <option value="volatility_spike">{formatAnomalyType("volatility_spike")}</option>
            <option value="balance_move">{formatAnomalyType("balance_move")}</option>
            <option value="onchain_flow_spike">{formatAnomalyType("onchain_flow_spike")}</option>
            <option value="balance_volatility_spike">{formatAnomalyType("balance_volatility_spike")}</option>
          </select>
          <select value={severity} onChange={(e) => setSeverity(e.target.value)}>
            <option value="">Любая критичность</option>
            <option value="low">{formatSeverity("low")}</option>
            <option value="medium">{formatSeverity("medium")}</option>
            <option value="high">{formatSeverity("high")}</option>
            <option value="critical">{formatSeverity("critical")}</option>
          </select>
          <select value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">Любой статус</option>
            <option value="active">активные</option>
            <option value="retracted">отменённые</option>
            <option value="resolved">закрытые</option>
          </select>
          <input
            placeholder="Мин. оценка"
            type="number"
            step="0.1"
            value={minScore}
            onChange={(e) => setMinScore(e.target.value)}
          />
          <button onClick={search}>Найти</button>
        </div>
        {error && <p className="error">{error}</p>}
        <table>
          <thead>
            <tr>
              <th>{timezoneMode === "local" ? "Время (локальное)" : "Время (UTC)"}</th>
              <th>Пара</th>
              <th>Источник</th>
              <th>Сегмент</th>
              <th>Тип</th>
              <th>{HOLDER_ACTIVITY_LABEL}</th>
              <th>Критичность</th>
              <th>Оценка</th>
            </tr>
          </thead>
          <tbody>
            {groupedItems.map((item) => (
              <tr
                key={item.id}
                className={selectedAnomaly?.id === item.id ? "selected-row" : ""}
                onClick={() => selectAnomaly(item)}
              >
                <td>{formatTimestamp(item.ts, timezoneMode)}</td>
                <td>{item.symbol}{item.status === "retracted" && <strong> · Отменено</strong>}</td>
                <td>{formatSourceSummary(item)}</td>
                <td>{formatChain(item.chain)}</td>
                <td>{formatAnomalyTypeSummary(item)}</td>
                <td className="holder-cell"><HolderActivity item={item} onOpenWallet={onOpenWallet} /></td>
                <td>
                  <span className={`badge ${item.severity}`}>{formatSeverity(item.severity)}</span>
                </td>
                <td>{item.score.toFixed(2)}/100</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      {selectedAnomaly && (
        <section className="card">
          <div className="table-head">
            <h2>Ончейн-участники</h2>
            <p className="table-meta">
              {selectedAnomaly.symbol} · {formatTimestamp(selectedAnomaly.ts, timezoneMode)}
            </p>
          </div>
          <AnomalyExplanationCard item={selectedAnomaly} timezoneMode={timezoneMode} />
          {impactsLoading && <p className="status">Загрузка</p>}
          {!impactsLoading && holderImpacts.length === 0 && (
            <p className="settings-intro">Для этой аномалии пока нет найденных действий крупных холдеров.</p>
          )}
          {holderImpacts.length > 0 && (
            <table>
              <thead>
                <tr>
                  <th>Холдер</th>
                  <th>Ранг</th>
                  <th>Действие</th>
                  <th>Объем</th>
                  <th>Смещение</th>
                  <th>Уверенность</th>
                  <th>Tx</th>
                </tr>
              </thead>
              <tbody>
                {holderImpacts.map((impact) => {
                  const url = getTransactionExplorerUrl(impact.token_chain, impact.tx_hash);
                  const confidenceScore = Number(impact.confidence_score);
                  const confidenceLabel = Number.isFinite(confidenceScore)
                    ? `${formatConfidenceLevel(impact.confidence_level)} ${Math.round(confidenceScore)}/100`
                    : `${Math.round(impact.confidence * 100)}%`;
                  return (
                    <tr key={impact.id}>
                      <td className="mono-cell" title={impact.holder_address}>
                        {onOpenWallet ? (
                          <button className="text-link-button" type="button" onClick={(event) => openImpactWallet(impact, event)}>
                            {impact.holder_label && impact.holder_address_type !== "unknown"
                              ? impact.holder_label
                              : `${impact.holder_address.slice(0, 8)}...${impact.holder_address.slice(-6)}`}
                          </button>
                        ) : (
                          <>
                            {impact.holder_label && impact.holder_address_type !== "unknown"
                              ? impact.holder_label
                              : `${impact.holder_address.slice(0, 8)}...${impact.holder_address.slice(-6)}`}
                          </>
                        )}
                      </td>
                      <td>#{impact.holder_rank}</td>
                      <td title={impact.counterparty_label || ""}>
                        {impact.activity_label || (impact.activity_type ? formatActivityType(impact.activity_type) : formatHolderDirection(impact.direction))}
                      </td>
                      <td>{Number(impact.amount).toLocaleString(undefined, { maximumFractionDigits: 4 })}</td>
                      <td>{formatDelta(impact.time_delta_seconds)}</td>
                      <td>{confidenceLabel}</td>
                      <td>
                        {url ? (
                          <a href={url} target="_blank" rel="noreferrer" onClick={(event) => event.stopPropagation()}>
                            открыть
                          </a>
                        ) : (
                          "-"
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
          {holderImpacts.slice(0, 3).map((impact) => (
            <p className="impact-explanation" key={`explain-${impact.id}`}>
              {impact.explanation}
            </p>
          ))}
        </section>
      )}
    </div>
  );
}

export default HistoryPage;
