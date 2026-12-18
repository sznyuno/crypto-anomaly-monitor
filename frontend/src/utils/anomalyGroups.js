import { formatAnomalyType, formatSource } from "./labels";

const SEVERITY_RANK = {
  low: 1,
  medium: 2,
  high: 3,
  critical: 4,
};

const HOLDER_STATUS_RANK = {
  found: 5,
  history_unavailable: 4,
  provider_limited: 4,
  provider_error: 3,
  no_activity: 2,
  no_contract: 2,
  native_asset: 2,
  deduplicated: 1,
  pending: 0,
};

function unique(values) {
  return [...new Set(values.filter(Boolean))];
}

function holderStatus(item) {
  return item?.details?.holder_analysis?.status || "";
}

function numericScore(item) {
  const score = Number(item?.score || 0);
  return Number.isFinite(score) ? score : 0;
}

function strongerSeverity(left, right) {
  const leftRank = SEVERITY_RANK[left?.severity] || 0;
  const rightRank = SEVERITY_RANK[right?.severity] || 0;
  if (rightRank > leftRank) return right;
  if (rightRank < leftRank) return left;
  return numericScore(right) > numericScore(left) ? right : left;
}

function holderRepresentative(left, right) {
  const leftRank = HOLDER_STATUS_RANK[holderStatus(left)] ?? -1;
  const rightRank = HOLDER_STATUS_RANK[holderStatus(right)] ?? -1;
  if (rightRank > leftRank) return right;
  if (rightRank < leftRank) return left;
  return numericScore(right) > numericScore(left) ? right : left;
}

function anomalyMinuteKey(item) {
  return [item.symbol, item.ts, item.chain, item.status].join("|");
}

function itemTypes(item) {
  return item?.anomaly_types?.length ? item.anomaly_types : [item?.anomaly_type];
}

function itemSources(item) {
  return item?.sources?.length ? item.sources : [item?.source];
}

export function groupAnomalyRows(items) {
  const buckets = new Map();
  for (const item of items || []) {
    const key = anomalyMinuteKey(item);
    if (!buckets.has(key)) buckets.set(key, []);
    buckets.get(key).push(item);
  }

  return [...buckets.values()].map((group) => {
    if (group.length === 1) {
      const item = group[0];
      return {
        ...item,
        anomaly_types: itemTypes(item),
        sources: itemSources(item),
        grouped_count: item.grouped_count || 1,
        grouped_ids: item.grouped_ids?.length ? item.grouped_ids : [item.id],
      };
    }

    const holderItem = group.reduce(holderRepresentative);
    const scoreItem = group.reduce((best, item) => (numericScore(item) > numericScore(best) ? item : best));
    const severityItem = group.reduce(strongerSeverity);
    const anomalyTypes = unique(group.flatMap(itemTypes));
    const sources = unique(group.flatMap(itemSources));
    const groupedIds = unique(group.flatMap((item) => (item.grouped_ids?.length ? item.grouped_ids : [item.id])));

    return {
      ...holderItem,
      anomaly_type: anomalyTypes.join("+"),
      anomaly_types: anomalyTypes,
      source: sources[0] || holderItem.source,
      sources,
      score: scoreItem.score,
      severity: severityItem.severity,
      grouped_count: group.length,
      grouped_ids: groupedIds,
      details: {
        ...(holderItem.details || {}),
        grouped_anomaly_count: group.length,
        grouped_anomaly_ids: groupedIds,
        grouped_anomaly_types: anomalyTypes,
        grouped_sources: sources,
      },
    };
  });
}

export function formatAnomalyTypeSummary(item) {
  const types = item?.anomaly_types?.length ? item.anomaly_types : [item?.anomaly_type];
  return unique(types).map(formatAnomalyType).join(" / ");
}

export function formatSourceSummary(item) {
  const sources = item?.sources?.length ? item.sources : [item?.source];
  return unique(sources).map(formatSource).join(" / ");
}
