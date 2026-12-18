const ANOMALY_TYPE_LABELS = {
  price_move: "движение цены",
  volume_spike: "скачок объема",
  volatility_spike: "скачок волатильности",
  balance_move: "движение баланса",
  onchain_flow_spike: "всплеск ончейн-потока",
  balance_volatility_spike: "скачок волатильности баланса",
};

const CHAIN_LABELS = {
  bnb: "BNB Chain",
  cex: "CEX",
  ethereum: "Ethereum",
  hyperevm: "HyperEVM",
  solana: "Solana",
};

const SEVERITY_LABELS = {
  low: "низкая",
  medium: "средняя",
  high: "высокая",
  critical: "критическая",
};

const SOURCE_LABELS = {
  binance_spot: "Binance спот",
  bybit_spot: "Bybit спот",
  mexc_spot: "MEXC спот",
  bitget_spot: "Bitget спот",
  bingx_spot: "BingX спот",
  bscscan_account: "BscScan адреса",
  etherscan_account: "Etherscan адреса",
  solana_rpc: "Solana RPC адреса",
};

const HOLDER_DIRECTION_LABELS = {
  buy: "покупка",
  sell: "продажа",
};

export function formatAnomalyType(value) {
  return ANOMALY_TYPE_LABELS[value] || value || "-";
}

export function formatChain(value) {
  return CHAIN_LABELS[value] || value || "-";
}

export function formatSeverity(value) {
  return SEVERITY_LABELS[value] || value || "-";
}

export function formatSource(value) {
  return SOURCE_LABELS[value] || value || "-";
}

export function formatHolderDirection(value) {
  return HOLDER_DIRECTION_LABELS[value] || value || "-";
}
