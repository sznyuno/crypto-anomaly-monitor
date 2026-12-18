import React, { useMemo, useState } from "react";

import { formatAddressType, getAddressExplorerUrl, getTransactionExplorerUrl } from "../utils/onchain";

const MAX_GRAPH_LINKS = 10;
const LEFT_X = 18;
const RIGHT_X = 82;
const CENTER_X = 50;
const CENTER_Y = 50;
const NODE_INNER_OFFSET_X = 13;
const CENTER_INNER_OFFSET_X = 14;
const TYPE_FILTERS = [
  { value: "all", label: "Все" },
  { value: "cex", label: "CEX" },
  { value: "dex", label: "DEX" },
  { value: "bridge", label: "Bridge" },
  { value: "market_maker", label: "MM" },
  { value: "unknown", label: "Unknown" },
];
const DIRECTION_FILTERS = [
  { value: "all", label: "Все потоки" },
  { value: "inflow", label: "Вход" },
  { value: "outflow", label: "Выход" },
  { value: "mixed", label: "Оба" },
];
const LEGEND_TYPES = [
  { value: "cex", label: "CEX" },
  { value: "dex", label: "DEX" },
  { value: "bridge", label: "Bridge" },
  { value: "market_maker", label: "Market maker" },
  { value: "unknown", label: "Unknown" },
];

function clamp(value, min, max) {
  return Math.min(Math.max(value, min), max);
}

function formatNumber(value, maximumFractionDigits = 2) {
  const number = Number(value);
  if (!Number.isFinite(number)) return "-";
  return number.toLocaleString(undefined, { maximumFractionDigits });
}

function formatAmount(value) {
  return formatNumber(value, 4);
}

function formatNodeTitle(link) {
  if (link?.address_label && link.address_type !== "unknown") return link.address_label;
  return link?.address_short || link?.address || "-";
}

function walletTitle(summary, wallet) {
  if (summary?.holder_label && summary.holder_address_type !== "unknown") return summary.holder_label;
  if (wallet?.label) return wallet.label;
  return summary?.holder_short || wallet?.address || "-";
}

function walletSubtitle(summary, wallet) {
  const chain = summary?.chain || wallet?.chain || "";
  const short = summary?.holder_short || wallet?.address || "";
  return [chain, short].filter(Boolean).join(" · ");
}

function nodePosition(link, index, total) {
  const yStep = total <= 1 ? 0 : 76 / (total - 1);
  const y = clamp(12 + index * yStep, 12, 88);
  return {
    x: link.side === "right" ? RIGHT_X : LEFT_X,
    y,
  };
}

function edgePoints(link, node) {
  const nodeInnerX = link.side === "right" ? node.x - NODE_INNER_OFFSET_X : node.x + NODE_INNER_OFFSET_X;
  const centerInnerX = link.side === "right" ? CENTER_X + CENTER_INNER_OFFSET_X : CENTER_X - CENTER_INNER_OFFSET_X;
  const nodePoint = { x: nodeInnerX, y: node.y };
  const centerPoint = { x: centerInnerX, y: CENTER_Y };
  if (link.direction === "inflow") {
    return {
      x1: nodePoint.x,
      y1: nodePoint.y,
      x2: centerPoint.x,
      y2: centerPoint.y,
      labelX: (nodePoint.x + centerPoint.x) / 2,
      labelY: (nodePoint.y + centerPoint.y) / 2,
      markerEnd: "url(#wallet-graph-arrow)",
    };
  }
  if (link.direction === "outflow") {
    return {
      x1: centerPoint.x,
      y1: centerPoint.y,
      x2: nodePoint.x,
      y2: nodePoint.y,
      labelX: (nodePoint.x + centerPoint.x) / 2,
      labelY: (nodePoint.y + centerPoint.y) / 2,
      markerEnd: "url(#wallet-graph-arrow)",
    };
  }
  return {
    x1: centerPoint.x,
    y1: centerPoint.y,
    x2: nodePoint.x,
    y2: nodePoint.y,
    labelX: (nodePoint.x + centerPoint.x) / 2,
    labelY: (nodePoint.y + centerPoint.y) / 2,
    markerStart: "url(#wallet-graph-arrow-start)",
    markerEnd: "url(#wallet-graph-arrow)",
  };
}

function linkSide(link, index) {
  if (link.direction === "outflow") return "right";
  if (link.direction === "inflow") return "left";
  return index % 2 === 0 ? "right" : "left";
}

function graphLayout(links) {
  const withSides = links.map((link, index) => ({ ...link, side: linkSide(link, index) }));
  const left = withSides.filter((link) => link.side === "left");
  const right = withSides.filter((link) => link.side === "right");
  const maxSideCount = Math.max(left.length, right.length, 1);
  const heightRem = Math.max(30, maxSideCount * 7.5 + 8);

  const sideIndex = { left: 0, right: 0 };
  const sideTotal = { left: left.length, right: right.length };
  const nodes = withSides.map((link) => {
    const index = sideIndex[link.side];
    sideIndex[link.side] += 1;
    return {
      link,
      position: nodePosition(link, index, sideTotal[link.side]),
    };
  });

  return { heightRem, nodes };
}

function WalletGraph({ summary, wallet, links, onOpenWallet }) {
  const [typeFilter, setTypeFilter] = useState("all");
  const [directionFilter, setDirectionFilter] = useState("all");
  const allLinks = links || [];
  const filteredLinks = useMemo(
    () =>
      allLinks.filter((link) => {
        const typeMatches = typeFilter === "all" || link.address_type === typeFilter;
        const directionMatches = directionFilter === "all" || link.direction === directionFilter;
        return typeMatches && directionMatches;
      }),
    [allLinks, typeFilter, directionFilter],
  );
  const graphLinks = filteredLinks.slice(0, MAX_GRAPH_LINKS);

  const openLinkedWallet = (link) => {
    if (!onOpenWallet || !link?.chain || !link?.address) return;
    onOpenWallet({
      chain: link.chain,
      address: link.address,
      label: formatNodeTitle(link),
    });
  };

  if (!allLinks.length) {
    return (
      <section className="card wallet-graph-card">
        <div className="table-head">
          <h2>Граф связей</h2>
          <p className="table-meta">0 связей</p>
        </div>
        <p className="settings-intro">Для графа пока нет сохраненных onchain-переводов с контрагентами.</p>
      </section>
    );
  }

  const layout = graphLayout(graphLinks);

  return (
    <section className="card wallet-graph-card">
      <div className="table-head">
        <div>
          <h2>Граф связей</h2>
          <p className="settings-intro">
            Визуальная карта ближайших контрагентов: стрелки показывают направление движения относительно кошелька.
          </p>
        </div>
        <p className="table-meta">{graphLinks.length} из {allLinks.length}</p>
      </div>

      <div className="wallet-graph-toolbar">
        <div className="wallet-graph-filter-group" aria-label="Тип адреса">
          {TYPE_FILTERS.map((filter) => (
            <button
              className={typeFilter === filter.value ? "wallet-graph-filter active" : "wallet-graph-filter"}
              key={filter.value}
              type="button"
              onClick={() => setTypeFilter(filter.value)}
            >
              {filter.label}
            </button>
          ))}
        </div>
        <div className="wallet-graph-filter-group" aria-label="Направление связи">
          {DIRECTION_FILTERS.map((filter) => (
            <button
              className={directionFilter === filter.value ? "wallet-graph-filter active" : "wallet-graph-filter"}
              key={filter.value}
              type="button"
              onClick={() => setDirectionFilter(filter.value)}
            >
              {filter.label}
            </button>
          ))}
        </div>
      </div>

      <div className="wallet-graph-legend" aria-label="Легенда графа">
        {LEGEND_TYPES.map((item) => (
          <span key={item.value}>
            <i className={`wallet-graph-legend-swatch wallet-graph-node-${item.value}`} />
            {item.label}
          </span>
        ))}
      </div>

      {graphLinks.length === 0 ? (
        <p className="settings-intro">По выбранным фильтрам связей нет.</p>
      ) : (
        <div className="wallet-graph" role="img" aria-label="Граф связей кошелька" style={{ minHeight: `${layout.heightRem}rem` }}>
          <svg className="wallet-graph-edges" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            <defs>
              <marker id="wallet-graph-arrow" viewBox="0 0 12 12" refX="10.5" refY="6" markerWidth="8" markerHeight="8" orient="auto">
                <path d="M 0 0 L 12 6 L 0 12 z" />
              </marker>
              <marker id="wallet-graph-arrow-start" viewBox="0 0 12 12" refX="1.5" refY="6" markerWidth="8" markerHeight="8" orient="auto">
                <path d="M 12 0 L 0 6 L 12 12 z" />
              </marker>
            </defs>
            {layout.nodes.map(({ link, position }) => {
              const edge = edgePoints(link, position);
              return (
                <g key={`edge:${link.chain}:${link.address}`}>
                  <line
                    className={`wallet-graph-edge wallet-graph-edge-${link.direction || "unknown"}`}
                    x1={edge.x1}
                    y1={edge.y1}
                    x2={edge.x2}
                    y2={edge.y2}
                    markerStart={edge.markerStart}
                    markerEnd={edge.markerEnd}
                  />
                </g>
              );
            })}
          </svg>

          <div className="wallet-graph-node wallet-graph-node-center" style={{ left: "50%", top: "50%" }}>
            <strong>{walletTitle(summary, wallet)}</strong>
            <span>{walletSubtitle(summary, wallet)}</span>
            <small>центральный кошелек</small>
          </div>

          {layout.nodes.map(({ link, position }) => {
            const addressUrl = getAddressExplorerUrl(link.chain, link.address);
            const txUrl = getTransactionExplorerUrl(link.chain, link.last_tx_hash);
            const title = formatNodeTitle(link);
            return (
              <div
                className={`wallet-graph-node wallet-graph-node-${link.address_type || "unknown"}`}
                key={`node:${link.chain}:${link.address}`}
                style={{ left: `${position.x}%`, top: `${position.y}%` }}
              >
                {onOpenWallet ? (
                  <button
                    className="wallet-graph-node-title"
                    type="button"
                    title={link.address}
                    onClick={() => openLinkedWallet(link)}
                  >
                    {title}
                  </button>
                ) : (
                  <strong title={link.address}>{title}</strong>
                )}
                <span>{formatAddressType(link.address_type)} · {link.direction_label}</span>
                <small>
                  {link.tx_count} tx · {formatAmount(link.total_amount)}
                  {addressUrl && (
                    <>
                      {" · "}
                      <a href={addressUrl} target="_blank" rel="noreferrer">
                        адрес
                      </a>
                    </>
                  )}
                  {txUrl && (
                    <>
                      {" · "}
                      <a href={txUrl} target="_blank" rel="noreferrer">
                        tx
                      </a>
                    </>
                  )}
                </small>
              </div>
            );
          })}

          {layout.nodes.map(({ link, position }) => {
            const edge = edgePoints(link, position);
            return (
              <span
                className="wallet-graph-edge-label"
                key={`label:${link.chain}:${link.address}`}
                style={{ left: `${edge.labelX}%`, top: `${edge.labelY}%` }}
              >
                {link.tx_count} tx
              </span>
            );
          })}
        </div>
      )}
    </section>
  );
}

export default WalletGraph;
