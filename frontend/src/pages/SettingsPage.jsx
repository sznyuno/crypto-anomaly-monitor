import React, { useEffect, useState } from "react";
import { botStartUrl, botUsername } from "../utils/telegram";

import {
  fetchAlertSettings,
  fetchDetectionSettings,
  updateAlertSettings,
  updateDetectionSettings,
} from "../api/client";

const DEFAULT_FILTERS = {
  cex_min_abs_return_1m: 0.0015,
  cex_min_quote_volume_1m: 50000,
  cex_min_trades_1m: 60,
  cex_require_two_signals: false,
  onchain_min_abs_balance_return_1m: 0,
  onchain_min_native_flow_1m: 0,
  onchain_min_tx_count_1m: 1,
  onchain_require_two_signals: false,
  min_history_points_1m: 10,
};

const PRESET_DETECTION = {
  sensitive: {
    thresholds: { price_z: 3.0, volume_z: 3.3, volatility_z: 3.0, composite: 32.0 },
    filters: {
      cex_min_abs_return_1m: 0.001,
      cex_min_quote_volume_1m: 20000,
      cex_min_trades_1m: 35,
      cex_require_two_signals: false,
      onchain_min_abs_balance_return_1m: 0,
      onchain_min_native_flow_1m: 0,
      onchain_min_tx_count_1m: 1,
      onchain_require_two_signals: false,
      min_history_points_1m: 8,
    },
  },
  balanced: {
    thresholds: { price_z: 3.5, volume_z: 4.0, volatility_z: 3.5, composite: 39.0 },
    filters: { ...DEFAULT_FILTERS },
  },
  strict: {
    thresholds: { price_z: 4.0, volume_z: 4.5, volatility_z: 4.0, composite: 47.0 },
    filters: {
      cex_min_abs_return_1m: 0.002,
      cex_min_quote_volume_1m: 120000,
      cex_min_trades_1m: 120,
      cex_require_two_signals: true,
      onchain_min_abs_balance_return_1m: 0,
      onchain_min_native_flow_1m: 0.1,
      onchain_min_tx_count_1m: 2,
      onchain_require_two_signals: false,
      min_history_points_1m: 30,
    },
  },
};

const PRESET_LABELS = {
  sensitive: "чувствительный",
  balanced: "сбалансированный",
  strict: "строгий",
};

const normalizeFilters = (filters = {}) =>
  Object.fromEntries(Object.keys(DEFAULT_FILTERS).map((key) => [key, filters[key] ?? DEFAULT_FILTERS[key]]));

function SettingsPage({ token }) {
  const [detection, setDetection] = useState(null);
  const [alerts, setAlerts] = useState(null);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");

  const load = async () => {
    try {
      setError("");
      const [d, a] = await Promise.all([fetchDetectionSettings(token), fetchAlertSettings(token)]);
      setDetection({
        ...d,
        filters: normalizeFilters(d.filters),
      });
      setAlerts({
        telegram_enabled: a.telegram_enabled,
        telegram_chat_id: a.telegram_chat_id,
        telegram_bot_token: "",
        telegram_bot_token_masked: a.telegram_bot_token_masked,
      });
    } catch (err) {
      setError(err.message || "Не удалось загрузить настройки");
    }
  };

  useEffect(() => {
    load();
  }, [token]);

  const applyPreset = (presetName) => {
    if (!detection) return;
    const preset = PRESET_DETECTION[presetName];
    if (!preset) return;
    setDetection({
      ...detection,
      thresholds: { ...detection.thresholds, ...preset.thresholds },
      filters: { ...detection.filters, ...preset.filters },
    });
    setStatus(`Пресет применен: ${PRESET_LABELS[presetName] || presetName}`);
  };

  const saveDetection = async () => {
    if (!detection) return;
    try {
      setStatus("");
      setError("");
      await updateDetectionSettings(token, {
        thresholds: detection.thresholds,
        weights: detection.weights,
        filters: detection.filters,
        cooldown_min: Number(detection.cooldown_min),
        baseline_days: Number(detection.baseline_days),
      });
      setStatus("Настройки обнаружения сохранены");
    } catch (err) {
      setError(err.message || "Не удалось сохранить настройки обнаружения");
    }
  };

  const saveAlerts = async () => {
    if (!alerts) return;
    try {
      setStatus("");
      setError("");
      await updateAlertSettings(token, {
        telegram_enabled: alerts.telegram_enabled,
        telegram_chat_id: alerts.telegram_chat_id,
        telegram_bot_token: alerts.telegram_bot_token || null,
      });
      setStatus("Настройки оповещений сохранены");
      await load();
    } catch (err) {
      setError(err.message || "Не удалось сохранить настройки оповещений");
    }
  };

  return (
    <div className="stack">
      <section className="card">
        <h2>Настройки обнаружения</h2>
        <p className="settings-intro">
          Здесь настраивается чувствительность. Более низкие пороги и минимальные фильтры дают больше
          аномалий; более высокие значения снижают шум.
        </p>

        {detection && (
          <>
            <div className="settings-glossary">
              <p>
                <strong>Z-порог</strong>: насколько текущее значение отклоняется от нормального базового уровня.
                Чем больше значение, тем реже событие.
              </p>
              <p>
                <strong>Композитный порог</strong>: итоговая объединенная оценка аномалии, которую нужно превысить.
              </p>
              <p>
                <strong>Мин. абсолютная доходность</strong>: минимальная величина движения цены за 1 минуту,
                чтобы вообще рассматривать CEX-аномалию.
              </p>
              <p>
                <strong>Требовать 2 сигнала</strong>: аномалия должна сработать минимум по двум компонентам
                одновременно, например цена и объем.
              </p>
              <p>
                <strong>Мин. точек базы</strong>: сколько минутных исторических образцов нужно до запуска
                обнаружения по Z-оценке.
              </p>
            </div>

            <div className="filters" style={{ marginBottom: "1rem" }}>
              <button onClick={() => applyPreset("sensitive")}>Пресет: чувствительный</button>
              <button onClick={() => applyPreset("balanced")}>Пресет: сбалансированный</button>
              <button onClick={() => applyPreset("strict")}>Пресет: строгий</button>
            </div>

            <div className="grid grid-2">
              <label>
                Чувствительность движения цены (Z-порог)
                <span className="field-help">Чем выше значение, тем меньше ценовых аномалий.</span>
                <input
                  type="number"
                  step="0.1"
                  value={detection.thresholds.price_z}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      thresholds: { ...detection.thresholds, price_z: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Чувствительность скачка объема (Z-порог)
                <span className="field-help">Чем выше значение, тем меньше аномалий объема.</span>
                <input
                  type="number"
                  step="0.1"
                  value={detection.thresholds.volume_z}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      thresholds: { ...detection.thresholds, volume_z: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Чувствительность скачка волатильности (Z-порог)
                <span className="field-help">Управляет реакцией на резкую нестабильность минутной доходности.</span>
                <input
                  type="number"
                  step="0.1"
                  value={detection.thresholds.volatility_z}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      thresholds: { ...detection.thresholds, volatility_z: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Итоговая оценка аномалии (композитный порог)
                <span className="field-help">Итоговая оценка должна быть выше этого значения, чтобы создать оповещение.</span>
                <input
                  type="number"
                  min="0"
                  max="100"
                  step="0.1"
                  value={detection.thresholds.composite}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      thresholds: { ...detection.thresholds, composite: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Пауза между одинаковыми оповещениями (минуты)
                <span className="field-help">Защищает от спама: тот же тип по той же паре приглушается на время паузы.</span>
                <input
                  type="number"
                  value={detection.cooldown_min}
                  onChange={(e) => setDetection({ ...detection, cooldown_min: Number(e.target.value) })}
                />
              </label>
              <label>
                Окно базовой истории (дни)
                <span className="field-help">Сколько исторических данных используется как нормальный базовый уровень.</span>
                <input
                  type="number"
                  value={detection.baseline_days}
                  onChange={(e) => setDetection({ ...detection, baseline_days: Number(e.target.value) })}
                />
              </label>
              <label>
                Мин. точек базы (1м)
                <span className="field-help">Сколько минутных образцов нужно в базе, прежде чем обнаружение станет доступно.</span>
                <input
                  type="number"
                  min="2"
                  value={detection.filters.min_history_points_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, min_history_points_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
            </div>

            <h3 style={{ marginTop: "1rem", marginBottom: "0.55rem" }}>Фильтры распознавания: CEX</h3>
            <div className="grid grid-2">
              <label>
                Мин. абсолютная доходность (1м)
                <span className="field-help">Минимальное абсолютное минутное движение перед запуском обнаружения.</span>
                <input
                  type="number"
                  step="0.0001"
                  value={detection.filters.cex_min_abs_return_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, cex_min_abs_return_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Мин. котируемый объем (1м)
                <span className="field-help">Игнорирует низколиквидные минуты ниже этого объема в USDT.</span>
                <input
                  type="number"
                  step="1000"
                  value={detection.filters.cex_min_quote_volume_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, cex_min_quote_volume_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Мин. сделок (1м)
                <span className="field-help">Игнорирует свечи со слишком малым числом исполнений, если биржа передает счетчик сделок.</span>
                <input
                  type="number"
                  value={detection.filters.cex_min_trades_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, cex_min_trades_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Требовать 2 сигнала (CEX)
                <span className="field-help">Требует минимум два компонента аномалии одновременно.</span>
                <select
                  value={detection.filters.cex_require_two_signals ? "yes" : "no"}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, cex_require_two_signals: e.target.value === "yes" },
                    })
                  }
                >
                  <option value="no">нет</option>
                  <option value="yes">да</option>
                </select>
              </label>
            </div>

            <h3 style={{ marginTop: "1rem", marginBottom: "0.55rem" }}>Фильтры распознавания: Onchain</h3>
            <div className="grid grid-2">
              <label>
                Мин. доходность баланса (1м)
                <span className="field-help">Минимальное абсолютное изменение нативного баланса за минуту перед запуском ончейн-детектора.</span>
                <input
                  type="number"
                  step="0.0001"
                  value={detection.filters.onchain_min_abs_balance_return_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, onchain_min_abs_balance_return_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Мин. нативный поток (1м)
                <span className="field-help">Игнорирует минуты, где поток ETH/SOL ниже этого значения.</span>
                <input
                  type="number"
                  step="0.01"
                  value={detection.filters.onchain_min_native_flow_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, onchain_min_native_flow_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Мин. транзакций (1м)
                <span className="field-help">Минимум подтвержденных транзакций адреса за минуту.</span>
                <input
                  type="number"
                  value={detection.filters.onchain_min_tx_count_1m}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, onchain_min_tx_count_1m: Number(e.target.value) },
                    })
                  }
                />
              </label>
              <label>
                Требовать 2 сигнала (onchain)
                <span className="field-help">Требует минимум два компонента ончейн-аномалии одновременно.</span>
                <select
                  value={detection.filters.onchain_require_two_signals ? "yes" : "no"}
                  onChange={(e) =>
                    setDetection({
                      ...detection,
                      filters: { ...detection.filters, onchain_require_two_signals: e.target.value === "yes" },
                    })
                  }
                >
                  <option value="no">нет</option>
                  <option value="yes">да</option>
                </select>
              </label>
            </div>
          </>
        )}

        <div className="settings-actions">
          <button onClick={saveDetection}>Сохранить настройки</button>
        </div>
      </section>

      <section className="card">
        <h2>Настройки Telegram</h2>
        <p className="settings-intro">
          Чтобы подписаться, откройте{" "}
          {botStartUrl ? (
            <a href={botStartUrl} target="_blank" rel="noreferrer">@{botUsername}</a>
          ) : "бота"}{" "}
          и отправьте <code>/start</code>.
        </p>
        {alerts && (
          <div className="grid grid-2">
            <label>
              Telegram включен
              <span className="field-help">Включает или отключает отправку в Telegram.</span>
              <select
                value={alerts.telegram_enabled ? "yes" : "no"}
                onChange={(e) => setAlerts({ ...alerts, telegram_enabled: e.target.value === "yes" })}
              >
                <option value="yes">да</option>
                <option value="no">нет</option>
              </select>
            </label>
            <label>
              ID чата
              <span className="field-help">ID чата или канала, куда отправляются оповещения.</span>
              <input
                value={alerts.telegram_chat_id}
                onChange={(e) => setAlerts({ ...alerts, telegram_chat_id: e.target.value })}
              />
            </label>
            <label>
              Токен бота (необязательное обновление)
              <span className="field-help">Оставьте пустым, если текущий токен менять не нужно.</span>
              <input
                value={alerts.telegram_bot_token}
                onChange={(e) => setAlerts({ ...alerts, telegram_bot_token: e.target.value })}
                placeholder={alerts.telegram_bot_token_masked}
              />
            </label>
          </div>
        )}

        <div className="settings-actions">
          <button onClick={saveAlerts}>Сохранить оповещения</button>
        </div>
      </section>

      {status && <p className="status">{status}</p>}
      {error && <p className="error">{error}</p>}
    </div>
  );
}

export default SettingsPage;
