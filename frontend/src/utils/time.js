const TZ_SUFFIX_RE = /(Z|[+-]\d{2}:\d{2})$/;

function pad2(value) {
  return String(value).padStart(2, "0");
}

function parseAsUtc(ts) {
  if (!ts) return null;
  const raw = String(ts);
  const normalized = TZ_SUFFIX_RE.test(raw) ? raw : `${raw}Z`;
  const date = new Date(normalized);
  if (Number.isNaN(date.getTime())) return null;
  return date;
}

function formatUtc(date) {
  return `${date.getUTCFullYear()}-${pad2(date.getUTCMonth() + 1)}-${pad2(date.getUTCDate())} ${pad2(date.getUTCHours())}:${pad2(date.getUTCMinutes())}:${pad2(date.getUTCSeconds())}`;
}

function formatLocal(date) {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`;
}

export function formatTimestamp(ts, mode = "utc") {
  const date = parseAsUtc(ts);
  if (!date) return "-";
  return mode === "local" ? formatLocal(date) : formatUtc(date);
}
