const API_BASE_URL = import.meta.env.VITE_API_URL || "http://localhost:8000/api/v1";
const AUTH_EXPIRED_EVENT = "auth:expired";
const ERROR_MESSAGES = {
  "Invalid credentials": "Неверные учетные данные",
  "Incorrect username or password": "Неверный логин или пароль",
  "Anomaly not found": "Аномалия не найдена",
  "Detection settings not initialized": "Настройки обнаружения не инициализированы",
  "Alert settings not initialized": "Настройки оповещений не инициализированы",
  "cooldown_min must be >= 1": "Пауза должна быть не меньше 1 минуты",
  "baseline_days must be >= 3": "Окно базовой истории должно быть не меньше 3 дней",
  "from must be <= to": "Дата начала должна быть не позже даты окончания",
};

export async function apiRequest(path, token, options = {}) {
  const headers = {
    "Content-Type": "application/json",
    ...(options.headers || {}),
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }

  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...options,
    headers,
  });

  if (!res.ok) {
    if (res.status === 401 && token) {
      localStorage.removeItem("auth_token");
      window.dispatchEvent(new CustomEvent(AUTH_EXPIRED_EVENT));
    }

    let detail = `${res.status}`;
    try {
      const json = await res.json();
      detail = json.detail || detail;
    } catch (_err) {
      detail = `${res.status}`;
    }
    if (res.status === 401 && token) {
      detail = "Сессия истекла. Войдите снова.";
    }
    detail = ERROR_MESSAGES[detail] || detail;
    throw new Error(detail);
  }

  return res.json();
}

export async function login(username, password) {
  return apiRequest("/auth/login", null, {
    method: "POST",
    body: JSON.stringify({ username, password }),
  });
}

export async function fetchSymbols(token) {
  return apiRequest("/symbols", token);
}

export async function fetchAnomalies(token, params = "") {
  return apiRequest(`/anomalies${params ? `?${params}` : ""}`, token);
}

export async function fetchHolderImpacts(token, anomalyId) {
  return apiRequest(`/anomalies/${anomalyId}/holder-impacts`, token);
}

export async function fetchWalletProfile(token, chain, address, limit = 50, linksLimit = 20) {
  const params = new URLSearchParams({ limit: String(limit), links_limit: String(linksLimit) });
  return apiRequest(
    `/anomalies/wallets/${encodeURIComponent(chain)}/${encodeURIComponent(address)}?${params.toString()}`,
    token,
  );
}

export async function fetchDetectionSettings(token) {
  return apiRequest("/settings/detection", token);
}

export async function updateDetectionSettings(token, payload) {
  return apiRequest("/settings/detection", token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export async function fetchAlertSettings(token) {
  return apiRequest("/settings/alerts", token);
}

export async function updateAlertSettings(token, payload) {
  return apiRequest("/settings/alerts", token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export async function fetchMetricsSummary(token) {
  return apiRequest("/system/metrics-summary", token);
}

export async function fetchCandles(token, symbol, fromTs, toTs, source = "binance_spot") {
  const params = new URLSearchParams({
    symbol,
    source,
    interval: "1m",
    from: fromTs,
    to: toTs,
  });
  return apiRequest(`/market/candles?${params.toString()}`, token);
}

export { AUTH_EXPIRED_EVENT };
