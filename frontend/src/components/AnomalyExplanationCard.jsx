import React from "react";

import { formatAnomalyTypeSummary, formatSourceSummary } from "../utils/anomalyGroups";
import { formatChain, formatHolderDirection, formatSeverity } from "../utils/labels";
import {
  formatAddressType,
  formatActivityType,
  formatAttributionMethod,
  formatConfidenceScore,
  formatHolderStatus,
  formatTokenChain,
  getHolderConfidenceLevel,
  getHolderConfidenceScore,
  getHolderAnalysis,
  getHolderTransactionUrl,
} from "../utils/onchain";
import { formatTimestamp } from "../utils/time";

const STATUS_HELP = {
  history_unavailable: "\u0423 RPC-\u043f\u0440\u043e\u0432\u0430\u0439\u0434\u0435\u0440\u0430 \u043d\u0435\u0442 \u0438\u0441\u0442\u043e\u0440\u0438\u0438 \u0437\u0430 \u043d\u0443\u0436\u043d\u044b\u0439 \u0431\u043b\u043e\u043a. \u0420\u044b\u043d\u043e\u0447\u043d\u0430\u044f \u0447\u0430\u0441\u0442\u044c \u0430\u043d\u043e\u043c\u0430\u043b\u0438\u0438 \u0441\u043e\u0445\u0440\u0430\u043d\u0435\u043d\u0430, \u043d\u043e \u0434\u043b\u044f \u0445\u043e\u043b\u0434\u0435\u0440\u043e\u0432 \u043d\u0443\u0436\u0435\u043d \u0430\u0440\u0445\u0438\u0432\u043d\u044b\u0439 RPC \u0438\u043b\u0438 explorer API.",
  pending: "Анализ холдеров еще не завершен. Когда воркер обработает аномалию, здесь появится найденная сделка или причина, почему ее нет.",
  native_asset: "Токен отмечен как нативная монета: для него нет обычного ERC-20/BEP-20 контракта в текущем анализе.",
  no_contract: "Контракт токена пока не найден в поддерживаемых сетях, поэтому активность холдеров не привязана.",
  no_activity: "В окне вокруг аномалии не найдено крупных сделок, которые можно связать с движением.",
  provider_limited: "Провайдер ончейн-данных уперся в лимит. Сигнал можно повторно обогатить позже или через другой API/RPC.",
  provider_error: "Провайдер ончейн-данных вернул ошибку. Рыночная часть аномалии сохранена, но подтверждение холдера не добавлено.",
  deduplicated: "Эта же транзакция уже учтена в соседней аномалии по этому токену, поэтому дополнительный буст к оценке не добавлялся.",
};

const CONFIDENCE_FACTOR_LABELS = {
  activity_context_market_maker_buy: "\u0441\u0438\u043b\u044c\u043d\u044b\u0439 \u043a\u043e\u043d\u0442\u0435\u043a\u0441\u0442: market maker inflow",
  activity_context_market_maker_sell: "\u0441\u0438\u043b\u044c\u043d\u044b\u0439 \u043a\u043e\u043d\u0442\u0435\u043a\u0441\u0442: market maker outflow",
  large_transfer_fallback: "крупная сделка без подтверждения топ-холдера",
  direction_matches_market_move: "направление совпало с движением цены",
  direction_conflicts_with_market_move: "направление против движения цены",
  market_direction_unknown: "направление рынка не определено",
  transaction_close_to_anomaly: "транзакция близко ко времени аномалии",
  transaction_inside_analysis_window: "транзакция внутри окна анализа",
  transaction_far_from_anomaly: "транзакция далеко от центра аномалии",
  activity_context_burn: "сильный контекст: burn",
  activity_context_bridge_in: "сильный контекст: вход через мост",
  activity_context_bridge_out: "сильный контекст: выход через мост",
  activity_context_cex_deposit: "сильный контекст: перевод на CEX",
  activity_context_cex_withdrawal: "сильный контекст: вывод с CEX",
  activity_context_dex_buy: "сильный контекст: покупка через DEX",
  activity_context_dex_sell: "сильный контекст: продажа через DEX",
  activity_context_mint: "сильный контекст: mint",
  activity_context_wallet_transfer: "нейтральный контекст: кошелек-кошелек",
  generic_large_transfer_context: "слабый контекст: просто крупный перевод",
  known_address_context: "есть известная метка адреса",
  unknown_address_context: "адреса без меток",
  bnb_wrapped_token_context: "wrapped-токен на BNB Chain",
};

const ANOMALY_CONFIDENCE_FACTOR_LABELS = {
  market_score_extreme: "очень сильная рыночная оценка",
  market_score_strong: "сильная рыночная оценка",
  market_score_confirmed: "рыночная оценка выше порога",
  three_market_components: "сработали цена, объем и волатильность",
  multiple_market_components: "сработали несколько рыночных компонентов",
  single_market_component: "сработал один рыночный компонент",
  broad_source_confirmation: "движение подтвердили три и более источника",
  multi_source_confirmation: "движение подтвердили два источника",
  repeated_episode_signals: "в эпизоде несколько соседних сигналов",
  holder_confirmed: "есть ончейн-подтверждение холдера",
  holder_high_confidence: "высокая уверенность по холдеру",
  holder_medium_confidence: "средняя уверенность по холдеру",
  holder_low_confidence: "низкая уверенность по холдеру",
  holder_checked_no_activity: "холдеры проверены, сделки не найдены",
  holder_deduplicated: "транзакция учтена в соседнем сигнале",
  holder_contract_unavailable: "контракт для проверки холдеров недоступен",
  holder_provider_unavailable: "провайдер ончейн-данных недоступен",
  holder_pending: "ончейн-анализ еще ожидает обработки",
  holder_not_checked: "ончейн-анализ еще не запускался",
};

function toNumber(value) {
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function formatNumber(value, maximumFractionDigits = 2) {
  const number = toNumber(value);
  if (number === null) return "-";
  return number.toLocaleString(undefined, { maximumFractionDigits });
}

function formatSignedScore(value) {
  const number = toNumber(value);
  if (number === null) return "-";
  return `${number >= 0 ? "+" : ""}${number.toFixed(2)}`;
}

function formatScore100(value) {
  const number = toNumber(value);
  if (number === null) return "-";
  return `${number.toFixed(2)}/100`;
}

function formatSignedScore100(value) {
  const formatted = formatSignedScore(value);
  return formatted === "-" ? formatted : `${formatted}/100`;
}

function formatAmount(value) {
  const number = toNumber(value);
  if (number === null) return "-";
  return number.toLocaleString(undefined, { maximumFractionDigits: 4 });
}

function formatPercent(value) {
  const number = toNumber(value);
  if (number === null) return "-";
  return `${(number * 100).toFixed(2)}%`;
}

function formatDelta(seconds) {
  const number = toNumber(seconds);
  if (number === null) return "-";
  const minutes = Math.abs(number) / 60;
  const direction = number >= 0 ? "после" : "до";
  return `${minutes.toFixed(1)} мин ${direction}`;
}

function shortAddress(address) {
  if (!address) return "-";
  if (address.length <= 16) return address;
  return `${address.slice(0, 8)}...${address.slice(-6)}`;
}

function formatConfidenceFactor(value) {
  if (!value) return "";
  if (value.startsWith("top_holder_rank_")) {
    return `подтвержден топ-холдер #${value.replace("top_holder_rank_", "")}`;
  }
  if (value.startsWith("source_confidence_")) {
    return `доверие источника ${value.replace("source_confidence_", "")}%`;
  }
  if (value.startsWith("holder_reappeared_")) {
    const count = value.replace("holder_reappeared_", "").replace("_times_24h", "");
    return `кошелек уже появлялся в ${count} аномалиях за 24ч`;
  }
  return CONFIDENCE_FACTOR_LABELS[value] || value;
}

function formatAnomalyConfidenceFactor(value) {
  return ANOMALY_CONFIDENCE_FACTOR_LABELS[value] || value;
}

function formatFoundPrefix(action) {
  const normalized = String(action || "").toLowerCase();
  if (normalized.includes("перевод") || normalized.includes("вывод") || normalized.includes("вход")) {
    return "Найден";
  }
  return "Найдена";
}

function metricRows(details) {
  const rows = [
    ["z цены", details.z_price],
    ["z объема", details.z_volume],
    ["z волатильности", details.z_volatility],
    ["доходность 1м", details.return_1m, formatPercent],
    ["объем 1м", details.volume_1m],
    ["quote volume 1м", details.quote_volume_1m],
    ["сделки 1м", details.trades_1m],
    ["z баланса", details.z_balance],
    ["z потока", details.z_flow],
    ["изменение баланса 1м", details.balance_return_1m, formatPercent],
    ["нативный поток 1м", details.native_flow_1m],
    ["tx 1м", details.tx_count_1m],
  ];

  return rows
    .filter(([, value]) => value !== undefined && value !== null && value !== "")
    .slice(0, 8)
    .map(([label, value, formatter]) => ({
      label,
      value: formatter ? formatter(value) : formatNumber(value, 4),
    }));
}

function scoreBreakdown(item) {
  const details = item?.details || {};
  const marketScore = toNumber(details.market_score ?? details.original_score);
  const boost = toNumber(details.holder_score_boost ?? details.score_boost) ?? 0;
  const finalScore = toNumber(item?.score ?? details.holder_adjusted_score);
  const marketSeverity = details.market_severity || details.original_severity || item?.severity;
  const finalSeverity = details.holder_adjusted_severity || item?.severity;

  return {
    marketScore,
    boost,
    finalScore,
    marketSeverity,
    finalSeverity,
  };
}

function buildHolderExplanation(item, analysis) {
  if (!analysis || analysis.status !== "found") {
    return STATUS_HELP[analysis?.status] || analysis?.reason || "Ончейн-анализ пока не дал связанного действия холдера.";
  }

  const actorBase = analysis.holder_rank > 0 ? `топ-холдер #${analysis.holder_rank}` : "крупный кошелек";
  const actor = analysis.holder_label && analysis.holder_address_type !== "unknown"
    ? `${analysis.holder_label} (${actorBase})`
    : actorBase;
  const action = (analysis.activity_label || (analysis.activity_type ? formatActivityType(analysis.activity_type) : "") || formatHolderDirection(analysis.direction)).toLowerCase();
  const amount = formatAmount(analysis.amount);
  const chain = formatTokenChain(analysis.token_chain);
  const delta = formatDelta(analysis.time_delta_seconds);
  const boost = toNumber(analysis.score_boost ?? item?.details?.holder_score_boost) ?? 0;
  const relation = analysis.direction === "buy" ? "поддерживает рост" : "может объяснять давление на цену";
  const counterpartyText = analysis.counterparty_label && analysis.counterparty_type !== "unknown"
    ? ` Контрагент: ${analysis.counterparty_label}.`
    : "";
  const recurrenceText = Number(analysis.holder_recent_anomaly_count || 0) > 0
    ? ` Адрес уже появлялся: ${analysis.holder_recurrence_label}.`
    : "";
  const confidenceScore = getHolderConfidenceScore(item);
  const confidenceLevel = getHolderConfidenceLevel(item);
  const confidenceText = confidenceScore === null ? "" : ` Уверенность: ${formatConfidenceScore(confidenceScore, confidenceLevel)}.`;

  return `${formatFoundPrefix(action)} ${action}: ${actor} в сети ${chain} провел ${amount} токенов примерно ${delta} аномалии. Этот сигнал ${relation} и добавил ${formatSignedScore100(boost)} к оценке.${counterpartyText}${recurrenceText}${confidenceText}`;
}

function AnomalyExplanationCard({ item, timezoneMode }) {
  const details = item?.details || {};
  const analysis = getHolderAnalysis(item);
  const metrics = metricRows(details);
  const groupedCount = item?.grouped_count || details.grouped_anomaly_count || 1;
  const txUrl = getHolderTransactionUrl(item);
  const scores = scoreBreakdown(item);
  const hasHolderSignal = analysis?.status === "found";
  const confidenceScore = getHolderConfidenceScore(item);
  const confidenceLevel = getHolderConfidenceLevel(item);
  const confidenceFactors = Array.isArray(analysis?.confidence_factors) ? analysis.confidence_factors : [];
  const anomalyConfidenceScore = toNumber(details.anomaly_confidence_score);
  const anomalyConfidenceLevel = details.anomaly_confidence_level || "";
  const anomalyConfidenceFactors = Array.isArray(details.anomaly_confidence_factors)
    ? details.anomaly_confidence_factors
    : [];
  const episodeStart = item?.episode_start_ts || details.episode_start_ts || item?.ts;
  const episodeEnd = item?.episode_end_ts || details.episode_end_ts || item?.ts;
  const sameEpisodeTime = episodeStart === episodeEnd;

  return (
    <div className="anomaly-explanation">
      <div className="anomaly-explanation-head">
        <div>
          <p className="eyebrow">Объяснение аномалии</p>
          <h3>
            {item.symbol} · {formatAnomalyTypeSummary(item)}
          </h3>
        </div>
        <div className="anomaly-explanation-score">
          <span className={`badge ${item.severity}`}>{formatSeverity(item.severity)}</span>
          <strong>{formatScore100(item.score)}</strong>
        </div>
      </div>

      <div className="explanation-grid">
        <section className="explanation-block">
          <p className="explanation-label">Рыночный сигнал</p>
          <p>
            {formatSourceSummary(item)} · {formatChain(item.chain)} ·{" "}
            {sameEpisodeTime
              ? formatTimestamp(episodeStart, timezoneMode)
              : `${formatTimestamp(episodeStart, timezoneMode)} - ${formatTimestamp(episodeEnd, timezoneMode)}`}
          </p>
          {groupedCount > 1 && (
            <p className="explanation-muted">Объединено сигналов в эпизоде: {groupedCount}</p>
          )}
          {metrics.length > 0 && (
            <dl className="metric-list">
              {metrics.map((metric) => (
                <div key={metric.label}>
                  <dt>{metric.label}</dt>
                  <dd>{metric.value}</dd>
                </div>
              ))}
            </dl>
          )}
        </section>

        <section className="explanation-block">
          <p className="explanation-label">Ончейн-связь</p>
          {hasHolderSignal ? (
            <>
              <p>
                {formatTokenChain(analysis.token_chain)} · {formatAttributionMethod(analysis.attribution_method)}
              </p>
              <dl className="metric-list">
                <div>
                  <dt>кошелек</dt>
                  <dd title={analysis.holder_address}>
                    {analysis.holder_label && analysis.holder_address_type !== "unknown"
                      ? analysis.holder_label
                      : analysis.holder_short || shortAddress(analysis.holder_address)}
                  </dd>
                </div>
                <div>
                  <dt>тип кошелька</dt>
                  <dd>{analysis.holder_type_label || "-"}</dd>
                </div>
                <div>
                  <dt>повторяемость</dt>
                  <dd>{analysis.holder_recurrence_label || "впервые за 24ч"}</dd>
                </div>
                <div>
                  <dt>действие</dt>
                  <dd>{analysis.activity_label || (analysis.activity_type ? formatActivityType(analysis.activity_type) : formatHolderDirection(analysis.direction))}</dd>
                </div>
                <div>
                  <dt>контрагент</dt>
                  <dd title={analysis.counterparty_address || ""}>
                    {analysis.counterparty_label && analysis.counterparty_type !== "unknown"
                      ? analysis.counterparty_label
                      : analysis.counterparty_short || "-"}
                  </dd>
                </div>
                <div>
                  <dt>тип контрагента</dt>
                  <dd>{analysis.counterparty_type_label || formatAddressType(analysis.counterparty_type)}</dd>
                </div>
                <div>
                  <dt>объем</dt>
                  <dd>{formatAmount(analysis.amount)}</dd>
                </div>
                <div>
                  <dt>смещение</dt>
                  <dd>{formatDelta(analysis.time_delta_seconds)}</dd>
                </div>
                <div>
                  <dt>уверенность</dt>
                  <dd>
                    <span className={`confidence-pill ${confidenceLevel || "low"}`}>
                      {formatConfidenceScore(confidenceScore, confidenceLevel)}
                    </span>
                  </dd>
                </div>
                <div>
                  <dt>tx</dt>
                  <dd>
                    {txUrl ? (
                      <a href={txUrl} target="_blank" rel="noreferrer" onClick={(event) => event.stopPropagation()}>
                        открыть
                      </a>
                    ) : (
                      "-"
                    )}
                  </dd>
                </div>
              </dl>
              {confidenceFactors.length > 0 && (
                <ul className="confidence-factors">
                  {confidenceFactors.map((factor) => (
                    <li key={factor}>{formatConfidenceFactor(factor)}</li>
                  ))}
                </ul>
              )}
            </>
          ) : (
            <>
              <p>{formatHolderStatus(analysis?.status || "pending")}</p>
              {analysis?.reason && <p className="explanation-muted">{analysis.reason}</p>}
            </>
          )}
        </section>

        <section className="explanation-block">
          <p className="explanation-label">Влияние на оценку</p>
          <dl className="metric-list">
            <div>
              <dt>рынок</dt>
              <dd>{formatScore100(scores.marketScore)}</dd>
            </div>
            <div>
              <dt>холдер</dt>
              <dd>{formatSignedScore100(scores.boost)}</dd>
            </div>
            <div>
              <dt>итог</dt>
              <dd>{formatScore100(scores.finalScore)}</dd>
            </div>
            <div>
              <dt>критичность</dt>
              <dd>
                {formatSeverity(scores.marketSeverity)}
                {scores.finalSeverity && scores.finalSeverity !== scores.marketSeverity
                  ? ` -> ${formatSeverity(scores.finalSeverity)}`
                  : ""}
              </dd>
            </div>
            <div>
              <dt>уверенность</dt>
              <dd>
                {anomalyConfidenceScore === null ? (
                  "-"
                ) : (
                  <span className={`confidence-pill ${anomalyConfidenceLevel || "low"}`}>
                    {formatConfidenceScore(anomalyConfidenceScore, anomalyConfidenceLevel)}
                  </span>
                )}
              </dd>
            </div>
          </dl>
          {anomalyConfidenceFactors.length > 0 && (
            <ul className="confidence-factors">
              {anomalyConfidenceFactors.map((factor) => (
                <li key={factor}>{formatAnomalyConfidenceFactor(factor)}</li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <p className="explanation-summary">{buildHolderExplanation(item, analysis)}</p>
    </div>
  );
}

export default AnomalyExplanationCard;
