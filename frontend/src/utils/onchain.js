const STATUS_LABELS = {
  pending: "\u043e\u0436\u0438\u0434\u0430\u0435\u0442",
  native_asset: "\u043d\u0435 \u043a\u043e\u043d\u0442\u0440\u0430\u043a\u0442\u043d\u044b\u0439 \u0442\u043e\u043a\u0435\u043d",
  no_contract: "\u043a\u043e\u043d\u0442\u0440\u0430\u043a\u0442 \u043d\u0435 \u043d\u0430\u0439\u0434\u0435\u043d",
  no_activity: "\u043d\u0435\u0442 \u0434\u0432\u0438\u0436\u0435\u043d\u0438\u044f",
  history_unavailable: "\u0438\u0441\u0442\u043e\u0440\u0438\u044f \u043d\u0435\u0434\u043e\u0441\u0442\u0443\u043f\u043d\u0430",
  provider_limited: "\u043b\u0438\u043c\u0438\u0442 API",
  provider_error: "\u043e\u0448\u0438\u0431\u043a\u0430 API",
  deduplicated: "\u0443\u0436\u0435 \u0443\u0447\u0442\u0435\u043d\u043e",
  found: "\u043d\u0430\u0439\u0434\u0435\u043d",
};

const DIRECTION_LABELS = {
  buy: "\u043a\u0443\u043f\u0438\u043b",
  sell: "\u043f\u0440\u043e\u0434\u0430\u043b",
};

const TOKEN_CHAIN_LABELS = {
  bnb: "BNB Chain",
  ethereum: "Ethereum",
  hyperevm: "HyperEVM",
  solana: "Solana",
};

const ATTRIBUTION_METHOD_LABELS = {
  top_holder_match: "\u0442\u043e\u043f-\u0445\u043e\u043b\u0434\u0435\u0440",
  large_transfer_fallback: "\u043a\u0440\u0443\u043f\u043d\u0430\u044f \u0441\u0434\u0435\u043b\u043a\u0430",
};

const ACTIVITY_TYPE_LABELS = {
  burn: "\u0441\u0436\u0438\u0433\u0430\u043d\u0438\u0435",
  cex_deposit: "\u043f\u0435\u0440\u0435\u0432\u043e\u0434 \u043d\u0430 CEX",
  cex_withdrawal: "\u0432\u044b\u0432\u043e\u0434 \u0441 CEX",
  dex_buy: "\u043a\u0443\u043f\u0438\u043b \u0447\u0435\u0440\u0435\u0437 DEX",
  dex_sell: "\u043f\u0440\u043e\u0434\u0430\u043b \u0447\u0435\u0440\u0435\u0437 DEX",
  bridge_in: "\u0432\u0445\u043e\u0434\u044f\u0449\u0438\u0439 \u043c\u043e\u0441\u0442",
  bridge_out: "\u0438\u0441\u0445\u043e\u0434\u044f\u0449\u0438\u0439 \u043c\u043e\u0441\u0442",
  holder_buy: "\u043a\u0443\u043f\u0438\u043b",
  holder_sell: "\u043f\u0440\u043e\u0434\u0430\u043b",
  large_inflow: "\u043a\u0440\u0443\u043f\u043d\u044b\u0439 \u0432\u0445\u043e\u0434",
  large_outflow: "\u043a\u0440\u0443\u043f\u043d\u044b\u0439 \u0432\u044b\u0445\u043e\u0434",
  market_maker_buy: "\u043c\u0430\u0440\u043a\u0435\u0442-\u043c\u0435\u0439\u043a\u0435\u0440 \u043f\u043e\u043b\u0443\u0447\u0438\u043b",
  market_maker_sell: "\u043c\u0430\u0440\u043a\u0435\u0442-\u043c\u0435\u0439\u043a\u0435\u0440 \u043e\u0442\u043f\u0440\u0430\u0432\u0438\u043b",
  mint: "\u044d\u043c\u0438\u0441\u0441\u0438\u044f",
  wallet_inflow: "\u043f\u0435\u0440\u0435\u0432\u043e\u0434 \u043d\u0430 \u043a\u043e\u0448\u0435\u043b\u0435\u043a",
  wallet_outflow: "\u043f\u0435\u0440\u0435\u0432\u043e\u0434 \u0441 \u043a\u043e\u0448\u0435\u043b\u044c\u043a\u0430",
};

const ADDRESS_TYPE_LABELS = {
  burn: "burn/mint",
  bridge: "\u043c\u043e\u0441\u0442",
  cex: "CEX",
  contract: "\u043a\u043e\u043d\u0442\u0440\u0430\u043a\u0442",
  dex: "DEX",
  market_maker: "market maker",
  unknown: "\u043d\u0435\u0438\u0437\u0432\u0435\u0441\u0442\u043d\u043e",
  whale: "\u043a\u0440\u0443\u043f\u043d\u044b\u0439 \u043a\u043e\u0448\u0435\u043b\u0435\u043a",
};

const CONFIDENCE_LEVEL_LABELS = {
  high: "\u0432\u044b\u0441\u043e\u043a\u0430\u044f",
  medium: "\u0441\u0440\u0435\u0434\u043d\u044f\u044f",
  low: "\u043d\u0438\u0437\u043a\u0430\u044f",
};

const DEFAULT_ANALYSIS_WINDOW_SECONDS = 40 * 60;

export const HOLDER_ACTIVITY_LABEL = "\u0425\u043e\u043b\u0434\u0435\u0440";

export function formatHolderStatus(status) {
  return STATUS_LABELS[status] || status || "-";
}

export function formatTokenChain(chain) {
  return TOKEN_CHAIN_LABELS[chain] || chain || "-";
}

export function formatAttributionMethod(method) {
  return ATTRIBUTION_METHOD_LABELS[method] || method || "-";
}

export function formatActivityType(type) {
  return ACTIVITY_TYPE_LABELS[type] || type || "-";
}

export function formatAddressType(type) {
  return ADDRESS_TYPE_LABELS[type] || type || "-";
}

export function formatConfidenceLevel(level) {
  return CONFIDENCE_LEVEL_LABELS[level] || level || "-";
}

function toFiniteNumber(value) {
  const number = Number(value);
  return Number.isFinite(number) ? number : null;
}

function expectedDirection(item) {
  const details = item?.details || {};
  const ret = toFiniteNumber(details.return_1m ?? details.balance_return_1m);
  if (ret === null) return "";
  if (ret > 0) return "buy";
  if (ret < 0) return "sell";
  return "";
}

function shortAddress(address) {
  if (!address) return "-";
  if (address.length <= 16) return address;
  return `${address.slice(0, 8)}...${address.slice(-6)}`;
}

function knownAddressLabel(label, type) {
  if (!label || !type || type === "unknown") return "";
  return label;
}

function formatAmount(value) {
  const amount = Number(value || 0);
  if (!Number.isFinite(amount) || amount <= 0) return "";
  return amount.toLocaleString(undefined, { maximumFractionDigits: 4 });
}

export function getHolderAnalysis(item) {
  return item?.details?.holder_analysis || null;
}

export function confidenceLevelFromScore(score) {
  const value = toFiniteNumber(score);
  if (value === null) return "";
  if (value >= 75) return "high";
  if (value >= 50) return "medium";
  return "low";
}

export function getHolderConfidenceScore(item) {
  const analysis = getHolderAnalysis(item);
  if (!analysis || analysis.status !== "found") return null;

  const storedScore = toFiniteNumber(analysis.confidence_score);
  if (storedScore !== null) return storedScore;

  const sourceScore = Math.max(Math.min(toFiniteNumber(analysis.confidence) ?? 0, 1), 0) * 40;
  const holderRank = toFiniteNumber(analysis.holder_rank) || 0;
  const methodScore = holderRank > 0 ? 20 : 8;
  const expected = expectedDirection(item);
  let directionScore = 10;
  if (expected) {
    directionScore = analysis.direction === expected ? 20 : 0;
  }
  const timeDelta = Math.abs(toFiniteNumber(analysis.time_delta_seconds) ?? DEFAULT_ANALYSIS_WINDOW_SECONDS);
  const proximity = Math.max(0, 1 - timeDelta / DEFAULT_ANALYSIS_WINDOW_SECONDS);
  const proximityScore = proximity * 10;
  const rankScore = holderRank > 0 ? Math.max(20 - holderRank + 1, 0) / 20 * 10 : 0;
  let contextScore = 0;
  const activityType = analysis.activity_type || "";
  if (["cex_deposit", "cex_withdrawal", "dex_buy", "dex_sell", "bridge_in", "bridge_out", "burn", "mint"].includes(activityType)) {
    contextScore += 8;
  } else if (["wallet_inflow", "wallet_outflow", "holder_buy", "holder_sell"].includes(activityType)) {
    contextScore += 2;
  } else if (["large_inflow", "large_outflow"].includes(activityType)) {
    contextScore -= 8;
  }
  const hasKnownAddress =
    (analysis.holder_address_type && analysis.holder_address_type !== "unknown")
    || (analysis.counterparty_type && analysis.counterparty_type !== "unknown");
  contextScore += hasKnownAddress ? 5 : -5;
  if (analysis.token_chain === "bnb") contextScore -= 3;
  const recurrenceCount = Math.max(toFiniteNumber(analysis.holder_recent_anomaly_count) || 0, 0);
  contextScore += Math.min(recurrenceCount, 5) * 2;

  return Math.round(Math.min(Math.max(sourceScore + methodScore + directionScore + proximityScore + rankScore + contextScore, 0), 100) * 100) / 100;
}

export function getHolderConfidenceLevel(item) {
  const analysis = getHolderAnalysis(item);
  if (!analysis || analysis.status !== "found") return "";
  return analysis.confidence_level || confidenceLevelFromScore(getHolderConfidenceScore(item));
}

export function formatConfidenceScore(score, level) {
  const value = toFiniteNumber(score);
  if (value === null) return "-";
  const levelText = formatConfidenceLevel(level || confidenceLevelFromScore(value));
  return `${levelText} ${Math.round(value)}/100`;
}

export function getTransactionExplorerUrl(chain, txHash) {
  if (!txHash) return "";
  if (chain === "bnb") return `https://bscscan.com/tx/${txHash}`;
  if (chain === "ethereum") return `https://etherscan.io/tx/${txHash}`;
  if (chain === "hyperevm") return `https://hypurrscan.io/evm/tx/${txHash}`;
  if (chain === "solana") return `https://solscan.io/tx/${txHash}`;
  return "";
}

export function getAddressExplorerUrl(chain, address) {
  if (!address) return "";
  if (chain === "bnb") return `https://bscscan.com/address/${address}`;
  if (chain === "ethereum") return `https://etherscan.io/address/${address}`;
  if (chain === "hyperevm") return `https://hypurrscan.io/evm/address/${address}`;
  if (chain === "solana") return `https://solscan.io/account/${address}`;
  return "";
}

export function getHolderTransactionUrl(item) {
  const analysis = getHolderAnalysis(item);
  if (!analysis || analysis.status !== "found") return "";
  return getTransactionExplorerUrl(analysis.token_chain, analysis.tx_hash);
}

export function formatHolderSummary(item) {
  const analysis = getHolderAnalysis(item);
  if (!analysis) return STATUS_LABELS.pending;

  if (analysis.status !== "found") {
    return STATUS_LABELS[analysis.status] || analysis.status || "-";
  }

  const rank = analysis.holder_rank ? `#${analysis.holder_rank}` : "";
  const chain = TOKEN_CHAIN_LABELS[analysis.token_chain] || analysis.token_chain || "";
  const holder = knownAddressLabel(analysis.holder_label, analysis.holder_address_type)
    || analysis.holder_short
    || shortAddress(analysis.holder_address);
  const direction = analysis.activity_label || (analysis.activity_type ? formatActivityType(analysis.activity_type) : "") || DIRECTION_LABELS[analysis.direction] || analysis.direction || "";
  const amount = formatAmount(analysis.amount);
  return [chain, rank, holder, direction, amount].filter(Boolean).join(" ");
}

export function formatHolderTooltip(item) {
  const analysis = getHolderAnalysis(item);
  if (!analysis) return "";
  if (analysis.status !== "found") {
    return analysis.reason || STATUS_LABELS[analysis.status] || analysis.status || "";
  }

  const boost = Number(analysis.score_boost || item?.details?.holder_score_boost || 0);
  const confidenceScore = getHolderConfidenceScore(item);
  const confidenceLevel = getHolderConfidenceLevel(item);
  const chainText = TOKEN_CHAIN_LABELS[analysis.token_chain] || analysis.token_chain || "";
  const methodText = ATTRIBUTION_METHOD_LABELS[analysis.attribution_method] || "";
  const holderLabel = knownAddressLabel(analysis.holder_label, analysis.holder_address_type);
  const holderText = holderLabel ? `${holderLabel} (${formatAddressType(analysis.holder_address_type)})` : "";
  const counterpartyText = analysis.counterparty_label && analysis.counterparty_type !== "unknown"
    ? `${analysis.counterparty_label} (${formatAddressType(analysis.counterparty_type)})`
    : "";
  const recurrenceText = Number(analysis.holder_recent_anomaly_count || 0) > 0 ? analysis.holder_recurrence_label : "";
  const boostText = Number.isFinite(boost) && boost > 0 ? `+${boost.toFixed(2)}/100 score` : "";
  const confidenceText = confidenceScore === null ? "" : formatConfidenceScore(confidenceScore, confidenceLevel);
  return [analysis.explanation, chainText, methodText, holderText, counterpartyText, recurrenceText, boostText, confidenceText].filter(Boolean).join(" | ");
}
