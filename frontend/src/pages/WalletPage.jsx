import React, { useEffect, useState } from "react";

import { fetchWalletProfile } from "../api/client";
import WalletGraph from "../components/WalletGraph";
import { formatHolderDirection } from "../utils/labels";
import {
  formatActivityType,
  formatAddressType,
  formatConfidenceLevel,
  formatTokenChain,
  getAddressExplorerUrl,
  getTransactionExplorerUrl,
} from "../utils/onchain";
import { formatTimestamp } from "../utils/time";

function formatNumber(value, maximumFractionDigits = 2) {
  const number = Number(value);
  if (!Number.isFinite(number)) return "-";
  return number.toLocaleString(undefined, { maximumFractionDigits });
}

function formatAmount(value) {
  return formatNumber(value, 4);
}

function formatScore(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return "-";
  return `${Math.round(number)}/100`;
}

function formatDelta(seconds) {
  const number = Number(seconds);
  if (!Number.isFinite(number)) return "-";
  const minutes = Math.abs(number) / 60;
  return `${number >= 0 ? "+" : "-"}${minutes.toFixed(1)} мин`;
}

function formatWalletTitle(summary, wallet) {
  if (summary?.holder_label && summary.holder_address_type !== "unknown") return summary.holder_label;
  if (wallet?.label) return wallet.label;
  return summary?.holder_short || wallet?.address || "-";
}

function formatLinkTitle(link) {
  if (link?.address_label && link.address_type !== "unknown") return link.address_label;
  return link?.address_short || link?.address || "-";
}

function WalletPage({ token, timezoneMode, wallet, onOpenWallet }) {
  const [profile, setProfile] = useState(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!wallet?.chain || !wallet?.address) {
      setProfile(null);
      return undefined;
    }

    let isActive = true;
    const load = async () => {
      setLoading(true);
      setError("");
      try {
        const data = await fetchWalletProfile(token, wallet.chain, wallet.address, 100);
        if (isActive) setProfile(data);
      } catch (err) {
        if (isActive) setError(err.message || "Не удалось загрузить профиль кошелька");
      } finally {
        if (isActive) setLoading(false);
      }
    };

    load();
    return () => {
      isActive = false;
    };
  }, [token, wallet?.chain, wallet?.address]);

  if (!wallet) {
    return (
      <section className="card">
        <h2>Профиль кошелька</h2>
        <p className="settings-intro">Выберите холдера в таблице аномалий, чтобы открыть его историю.</p>
      </section>
    );
  }

  const summary = profile?.summary;
  const items = profile?.items || [];
  const links = profile?.links || [];
  const title = formatWalletTitle(summary, wallet);
  const address = summary?.holder_address || wallet.address;
  const chain = summary?.chain || wallet.chain;

  return (
    <div className="stack">
      <section className="card wallet-profile-card">
        <div className="table-head">
          <div>
            <p className="eyebrow">Профиль кошелька</p>
            <h2>{title}</h2>
            <p className="wallet-address" title={address}>
              {address}
            </p>
          </div>
          <p className="table-meta">
            {formatTokenChain(chain)}
            {summary?.holder_address_type_label ? ` · ${summary.holder_address_type_label}` : ""}
          </p>
        </div>

        {loading && <p className="status">Загрузка</p>}
        {error && <p className="error">{error}</p>}

        {summary && (
          <>
            <div className="wallet-metrics">
              <div className="wallet-metric">
                <span>сигналы</span>
                <strong>{summary.total_impacts}</strong>
              </div>
              <div className="wallet-metric">
                <span>токены</span>
                <strong>{summary.unique_symbols}</strong>
              </div>
              <div className="wallet-metric">
                <span>покупки / продажи</span>
                <strong>
                  {summary.buy_count} / {summary.sell_count}
                </strong>
              </div>
              <div className="wallet-metric">
                <span>средняя уверенность</span>
                <strong>{formatScore(summary.avg_confidence_score)}</strong>
              </div>
              <div className="wallet-metric">
                <span>средний вклад</span>
                <strong>{formatNumber(summary.avg_impact_score, 2)}</strong>
              </div>
              <div className="wallet-metric">
                <span>последний сигнал</span>
                <strong>{summary.last_seen_ts ? formatTimestamp(summary.last_seen_ts, timezoneMode) : "-"}</strong>
              </div>
            </div>

            {summary.symbols.length > 0 && (
              <p className="settings-intro">
                Токены: {summary.symbols.join(", ")}
              </p>
            )}
          </>
        )}
      </section>

      <WalletGraph summary={summary} wallet={wallet} links={links} onOpenWallet={onOpenWallet} />

      <section className="card">
        <div className="table-head">
          <div>
            <h2>Связанные адреса</h2>
            <p className="settings-intro">
              Топ контрагентов по сохраненным onchain-переводам этого кошелька.
            </p>
          </div>
          <p className="table-meta">{links.length} адресов</p>
        </div>
        {!loading && links.length === 0 && (
          <p className="settings-intro">Пока нет сохраненных переводов с контрагентами для построения связей.</p>
        )}
        {links.length > 0 && (
          <table>
            <thead>
              <tr>
                <th>Контрагент</th>
                <th>Тип</th>
                <th>Связь</th>
                <th>Tx</th>
                <th>Объем</th>
                <th>Токены</th>
                <th>Последний контакт</th>
                <th>Сканер</th>
              </tr>
            </thead>
            <tbody>
              {links.map((link) => {
                const addressUrl = getAddressExplorerUrl(link.chain, link.address);
                const txUrl = getTransactionExplorerUrl(link.chain, link.last_tx_hash);
                return (
                  <tr key={`${link.chain}:${link.address}`}>
                    <td>
                      <div className="wallet-link-name">
                        {addressUrl ? (
                          <a href={addressUrl} target="_blank" rel="noreferrer">
                            {formatLinkTitle(link)}
                          </a>
                        ) : (
                          formatLinkTitle(link)
                        )}
                        {link.address_label && link.address_short !== link.address_label && (
                          <span>{link.address_short}</span>
                        )}
                      </div>
                    </td>
                    <td>{formatAddressType(link.address_type)}</td>
                    <td>{link.direction_label}</td>
                    <td>
                      {link.tx_count}
                      <span className="wallet-link-flow">
                        {link.inflow_count} in / {link.outflow_count} out
                      </span>
                    </td>
                    <td>{formatAmount(link.total_amount)}</td>
                    <td>{(link.symbols || []).join(", ") || "-"}</td>
                    <td>{link.last_seen_ts ? formatTimestamp(link.last_seen_ts, timezoneMode) : "-"}</td>
                    <td>
                      {txUrl ? (
                        <a href={txUrl} target="_blank" rel="noreferrer" onClick={(event) => event.stopPropagation()}>
                          tx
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
      </section>

      <section className="card">
        <div className="table-head">
          <h2>История влияния</h2>
          <p className="table-meta">{profile?.total ?? 0} записей</p>
        </div>
        {!loading && items.length === 0 && (
          <p className="settings-intro">По этому адресу пока нет сохраненных связей с аномалиями.</p>
        )}
        {items.length > 0 && (
          <table>
            <thead>
              <tr>
                <th>{timezoneMode === "local" ? "Время (локальное)" : "Время (UTC)"}</th>
                <th>Пара</th>
                <th>Цепь</th>
                <th>Действие</th>
                <th>Объем</th>
                <th>Смещение</th>
                <th>Уверенность</th>
                <th>Tx</th>
              </tr>
            </thead>
            <tbody>
              {items.map((impact) => {
                const url = getTransactionExplorerUrl(impact.token_chain, impact.tx_hash);
                const confidenceScore = Number(impact.confidence_score);
                const confidence = Number.isFinite(confidenceScore)
                  ? `${formatConfidenceLevel(impact.confidence_level)} ${Math.round(confidenceScore)}/100`
                  : `${Math.round(Number(impact.confidence || 0) * 100)}%`;
                const action = impact.activity_label
                  || (impact.activity_type ? formatActivityType(impact.activity_type) : formatHolderDirection(impact.direction));
                return (
                  <tr key={impact.id}>
                    <td>{formatTimestamp(impact.tx_ts, timezoneMode)}</td>
                    <td>{impact.symbol}</td>
                    <td>{formatTokenChain(impact.token_chain)}</td>
                    <td title={impact.counterparty_label || ""}>{action}</td>
                    <td>{formatAmount(impact.amount)}</td>
                    <td>{formatDelta(impact.time_delta_seconds)}</td>
                    <td>{confidence}</td>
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
      </section>
    </div>
  );
}

export default WalletPage;
