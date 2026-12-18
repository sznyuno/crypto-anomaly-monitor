import React, { useEffect, useState } from "react";

import { fetchAnomalies, fetchMetricsSummary } from "../api/client";
import AnomalyExplanationCard from "../components/AnomalyExplanationCard";
import HolderActivity from "../components/HolderActivity";
import { formatAnomalyTypeSummary, formatSourceSummary, groupAnomalyRows } from "../utils/anomalyGroups";
import { formatChain, formatSeverity, formatSource } from "../utils/labels";
import { HOLDER_ACTIVITY_LABEL } from "../utils/onchain";
import { formatTimestamp } from "../utils/time";

const SOURCE_OPTIONS = [
  { value: "", label: "Все источники" },
  { value: "binance_spot", label: formatSource("binance_spot") },
  { value: "bybit_spot", label: formatSource("bybit_spot") },
  { value: "mexc_spot", label: formatSource("mexc_spot") },
  { value: "bitget_spot", label: formatSource("bitget_spot") },
  { value: "bingx_spot", label: formatSource("bingx_spot") },
  { value: "bscscan_account", label: formatSource("bscscan_account") },
  { value: "etherscan_account", label: formatSource("etherscan_account") },
  { value: "solana_rpc", label: formatSource("solana_rpc") },
];

const seconds = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 2 });

function SignalLatency({ label, data }) {
  return (
    <div className="signal-latency">
      <span className="stat-label">{label}</span>
      {data?.count > 0 ? (
        <>
          <strong>{seconds.format(data.avg_seconds)} с в среднем</strong>
          <span>95-й процентиль — {seconds.format(data.p95_seconds)} с · Замеров за 24 ч — {data.count}</span>
        </>
      ) : (
        <span>Пока нет замеров за 24 ч</span>
      )}
    </div>
  );
}

function DashboardPage({ token, timezoneMode, onOpenWallet }) {
  const [metrics, setMetrics] = useState(null);
  const [anomalies, setAnomalies] = useState([]);
  const [expandedAnomalyId, setExpandedAnomalyId] = useState(null);
  const [source, setSource] = useState("");
  const [error, setError] = useState("");

  const load = async () => {
    try {
      setError("");
      const params = new URLSearchParams({ page: "1", page_size: "50", status: "active" });
      if (source) params.set("source", source);
      const [m, a] = await Promise.all([
        fetchMetricsSummary(token),
        fetchAnomalies(token, params.toString()),
      ]);
      setMetrics(m);
      setAnomalies(a.items || []);
    } catch (err) {
      setError(err.message || "Не удалось загрузить панель мониторинга");
    }
  };

  useEffect(() => {
    load();
    const id = setInterval(load, 12000);
    return () => clearInterval(id);
  }, [token, source]);

  useEffect(() => {
    setExpandedAnomalyId(null);
  }, [source]);

  const groupedAnomalies = groupAnomalyRows(anomalies).slice(0, 20);
  const toggleExplanation = (item) => {
    setExpandedAnomalyId((current) => (current === item.id ? null : item.id));
  };

  return (
    <div className="stack dashboard-stack">
      <section className="dashboard-hero">
        <p className="eyebrow">Обзор системы</p>
        <h2 className="dashboard-title">Мониторинг</h2>
        <p className="dashboard-lead">
          Отслеживание аномалий в реальном времени по ключевым парам с композитной оценкой,
          контролем пауз и обновлением каждые 12 секунд.
        </p>
      </section>

      <section className="stats-invert">
        <div className="stats-grid">
          <div className="stat-item">
            <p className="stat-label">Активные пары</p>
            <strong>{metrics?.active_symbols ?? "-"}</strong>
          </div>
          <div className="stat-item">
            <p className="stat-label">Аномалии за 24 ч</p>
            <strong>{metrics?.anomalies_last_24h ?? "-"}</strong>
          </div>
          <div className="stat-item">
            <p className="stat-label">Активные аномалии</p>
            <strong>{metrics?.active_anomalies ?? "-"}</strong>
          </div>
        </div>
      </section>

      {metrics?.detection_latency_24h && (
        <section className="card latency-card">
          <h2>Задержка от закрытия биржевой свечи</h2>
          <div className="latency-grid">
            <SignalLatency label="До обнаружения аномалии" data={metrics.detection_latency_24h} />
            <SignalLatency label="До подтверждения отправки Telegram" data={metrics.telegram_latency_24h} />
          </div>
        </section>
      )}

      <section className="card dashboard-table-card">
        <div className="table-head">
          <h2>Последние аномалии</h2>
          <div className="table-tools">
            <label className="dashboard-source-filter" htmlFor="dashboard-source">
              <span>Источник</span>
              <select id="dashboard-source" value={source} onChange={(e) => setSource(e.target.value)}>
                {SOURCE_OPTIONS.map((opt) => (
                  <option key={opt.value || "all"} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </label>
            <p className="table-meta">Автообновление каждые 12 с</p>
          </div>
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
            {groupedAnomalies.map((item) => {
              const isExpanded = expandedAnomalyId === item.id;
              const rowKey = item.grouped_ids?.join("-") || item.id;

              return (
                <React.Fragment key={rowKey}>
                  <tr
                    className={isExpanded ? "selected-row clickable-row" : "clickable-row"}
                    onClick={() => toggleExplanation(item)}
                  >
                    <td>{formatTimestamp(item.ts, timezoneMode)}</td>
                    <td>{item.symbol}</td>
                    <td>{formatSourceSummary(item)}</td>
                    <td>{formatChain(item.chain)}</td>
                    <td>{formatAnomalyTypeSummary(item)}</td>
                    <td className="holder-cell"><HolderActivity item={item} onOpenWallet={onOpenWallet} /></td>
                    <td>
                      <span className={`badge ${item.severity}`}>{formatSeverity(item.severity)}</span>
                    </td>
                    <td>{item.score.toFixed(2)}/100</td>
                  </tr>
                  {isExpanded && (
                    <tr className="explanation-row">
                      <td colSpan={8}>
                        <AnomalyExplanationCard item={item} timezoneMode={timezoneMode} />
                      </td>
                    </tr>
                  )}
                </React.Fragment>
              );
            })}
          </tbody>
        </table>
      </section>
    </div>
  );
}

export default DashboardPage;
