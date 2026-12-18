CREATE TABLE IF NOT EXISTS alert_settings (
	id SERIAL NOT NULL,
	telegram_enabled BOOLEAN NOT NULL,
	telegram_bot_token TEXT NOT NULL,
	telegram_chat_id VARCHAR(128) NOT NULL,
	updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id)
);

CREATE TABLE IF NOT EXISTS detection_settings (
	id SERIAL NOT NULL,
	thresholds JSON NOT NULL,
	weights JSON NOT NULL,
	filters JSON NOT NULL,
	cooldown_min INTEGER NOT NULL,
	baseline_days INTEGER NOT NULL,
	updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id)
);

CREATE TABLE IF NOT EXISTS symbols (
	id SERIAL NOT NULL,
	code VARCHAR(128) NOT NULL,
	base_asset VARCHAR(50) NOT NULL,
	quote_asset VARCHAR(50) NOT NULL,
	source VARCHAR(30) NOT NULL,
	chain VARCHAR(20) NOT NULL,
	external_id VARCHAR(128),
	is_active BOOLEAN NOT NULL,
	created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id),
	CONSTRAINT uq_symbols_source_code UNIQUE (source, code),
	CONSTRAINT uq_symbols_source_external_id UNIQUE (source, external_id)
);

CREATE INDEX IF NOT EXISTS ix_symbols_chain ON symbols (chain);

CREATE INDEX IF NOT EXISTS ix_symbols_code ON symbols (code);

CREATE INDEX IF NOT EXISTS ix_symbols_external_id ON symbols (external_id);

CREATE INDEX IF NOT EXISTS ix_symbols_source ON symbols (source);

CREATE TABLE IF NOT EXISTS system_runs (
	id SERIAL NOT NULL,
	job_name VARCHAR(100) NOT NULL,
	started_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	finished_at TIMESTAMP WITHOUT TIME ZONE,
	status VARCHAR(30) NOT NULL,
	message TEXT NOT NULL,
	PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS ix_system_runs_job_name ON system_runs (job_name);

CREATE TABLE IF NOT EXISTS telegram_subscribers (
	id SERIAL NOT NULL,
	chat_id VARCHAR(128) NOT NULL,
	username VARCHAR(128) NOT NULL,
	first_name VARCHAR(255) NOT NULL,
	last_name VARCHAR(255) NOT NULL,
	is_active BOOLEAN NOT NULL,
	subscribed_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	last_seen_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS ix_telegram_subscribers_chat_id ON telegram_subscribers (chat_id);

CREATE TABLE IF NOT EXISTS telegram_sync_state (
	id SERIAL NOT NULL,
	updates_offset INTEGER NOT NULL,
	updated_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id)
);

CREATE TABLE IF NOT EXISTS token_contracts (
	id SERIAL NOT NULL,
	symbol_code VARCHAR(128) NOT NULL,
	base_asset VARCHAR(50) NOT NULL,
	chain VARCHAR(20) NOT NULL,
	contract_address VARCHAR(128) NOT NULL,
	decimals INTEGER NOT NULL,
	is_active BOOLEAN NOT NULL,
	created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id),
	CONSTRAINT uq_token_contract_symbol_chain_address UNIQUE (symbol_code, chain, contract_address)
);

CREATE INDEX IF NOT EXISTS ix_token_contracts_base_asset ON token_contracts (base_asset);

CREATE INDEX IF NOT EXISTS ix_token_contracts_chain ON token_contracts (chain);

CREATE INDEX IF NOT EXISTS ix_token_contracts_contract_address ON token_contracts (contract_address);

CREATE INDEX IF NOT EXISTS ix_token_contracts_symbol_code ON token_contracts (symbol_code);

CREATE TABLE IF NOT EXISTS users (
	id SERIAL NOT NULL,
	username VARCHAR(100) NOT NULL,
	password_hash VARCHAR(255) NOT NULL,
	is_active BOOLEAN NOT NULL,
	created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id)
);

CREATE UNIQUE INDEX IF NOT EXISTS ix_users_username ON users (username);

CREATE TABLE IF NOT EXISTS anomalies (
	id SERIAL NOT NULL,
	symbol_id INTEGER NOT NULL,
	ts TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	anomaly_type VARCHAR(50) NOT NULL,
	score FLOAT NOT NULL,
	severity VARCHAR(20) NOT NULL,
	details JSON NOT NULL,
	status VARCHAR(20) NOT NULL,
	PRIMARY KEY (id),
	FOREIGN KEY(symbol_id) REFERENCES symbols (id)
);

CREATE INDEX IF NOT EXISTS ix_anomalies_anomaly_type ON anomalies (anomaly_type);

CREATE INDEX IF NOT EXISTS ix_anomalies_severity ON anomalies (severity);

CREATE INDEX IF NOT EXISTS ix_anomalies_symbol_id ON anomalies (symbol_id);

CREATE INDEX IF NOT EXISTS ix_anomalies_ts ON anomalies (ts);

CREATE TABLE IF NOT EXISTS candles_1m (
	id SERIAL NOT NULL,
	symbol_id INTEGER NOT NULL,
	ts TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	open NUMERIC(24, 10) NOT NULL,
	high NUMERIC(24, 10) NOT NULL,
	low NUMERIC(24, 10) NOT NULL,
	close NUMERIC(24, 10) NOT NULL,
	volume NUMERIC(24, 10) NOT NULL,
	trades INTEGER NOT NULL,
	quote_volume NUMERIC(24, 10) NOT NULL,
	PRIMARY KEY (id),
	CONSTRAINT uq_candles_symbol_ts UNIQUE (symbol_id, ts),
	FOREIGN KEY(symbol_id) REFERENCES symbols (id)
);

CREATE INDEX IF NOT EXISTS ix_candles_1m_symbol_id ON candles_1m (symbol_id);

CREATE INDEX IF NOT EXISTS ix_candles_1m_ts ON candles_1m (ts);

CREATE TABLE IF NOT EXISTS features_1m (
	id SERIAL NOT NULL,
	symbol_id INTEGER NOT NULL,
	ts TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	return_1m FLOAT NOT NULL,
	vol_short FLOAT NOT NULL,
	volume_1m FLOAT NOT NULL,
	swap_count_1m FLOAT NOT NULL,
	unique_traders_1m FLOAT NOT NULL,
	baseline_meta JSON NOT NULL,
	PRIMARY KEY (id),
	CONSTRAINT uq_features_symbol_ts UNIQUE (symbol_id, ts),
	FOREIGN KEY(symbol_id) REFERENCES symbols (id)
);

CREATE INDEX IF NOT EXISTS ix_features_1m_symbol_id ON features_1m (symbol_id);

CREATE INDEX IF NOT EXISTS ix_features_1m_ts ON features_1m (ts);

CREATE TABLE IF NOT EXISTS token_holder_snapshots (
	id SERIAL NOT NULL,
	token_contract_id INTEGER NOT NULL,
	holder_address VARCHAR(128) NOT NULL,
	token_account VARCHAR(128),
	holder_rank INTEGER NOT NULL,
	balance NUMERIC(36, 12) NOT NULL,
	share_percent FLOAT,
	snapshot_ts TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id),
	FOREIGN KEY(token_contract_id) REFERENCES token_contracts (id)
);

CREATE INDEX IF NOT EXISTS ix_token_holder_snapshots_holder_address ON token_holder_snapshots (holder_address);

CREATE INDEX IF NOT EXISTS ix_token_holder_snapshots_snapshot_ts ON token_holder_snapshots (snapshot_ts);

CREATE INDEX IF NOT EXISTS ix_token_holder_snapshots_token_account ON token_holder_snapshots (token_account);

CREATE INDEX IF NOT EXISTS ix_token_holder_snapshots_token_contract_id ON token_holder_snapshots (token_contract_id);

CREATE TABLE IF NOT EXISTS token_transfers (
	id SERIAL NOT NULL,
	token_contract_id INTEGER NOT NULL,
	tx_hash VARCHAR(128) NOT NULL,
	ts TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	holder_address VARCHAR(128) NOT NULL,
	counterparty_address VARCHAR(128) NOT NULL,
	direction VARCHAR(20) NOT NULL,
	amount NUMERIC(36, 12) NOT NULL,
	amount_usd NUMERIC(24, 6),
	raw JSON NOT NULL,
	PRIMARY KEY (id),
	CONSTRAINT uq_token_transfer_holder_tx UNIQUE (token_contract_id, tx_hash, holder_address, direction),
	FOREIGN KEY(token_contract_id) REFERENCES token_contracts (id)
);

CREATE INDEX IF NOT EXISTS ix_token_transfers_direction ON token_transfers (direction);

CREATE INDEX IF NOT EXISTS ix_token_transfers_holder_address ON token_transfers (holder_address);

CREATE INDEX IF NOT EXISTS ix_token_transfers_token_contract_id ON token_transfers (token_contract_id);

CREATE INDEX IF NOT EXISTS ix_token_transfers_ts ON token_transfers (ts);

CREATE INDEX IF NOT EXISTS ix_token_transfers_tx_hash ON token_transfers (tx_hash);

CREATE TABLE IF NOT EXISTS alert_events (
	id SERIAL NOT NULL,
	anomaly_id INTEGER NOT NULL,
	channel VARCHAR(20) NOT NULL,
	sent_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	delivery_status VARCHAR(20) NOT NULL,
	payload JSON NOT NULL,
	PRIMARY KEY (id),
	FOREIGN KEY(anomaly_id) REFERENCES anomalies (id)
);

CREATE INDEX IF NOT EXISTS ix_alert_events_anomaly_id ON alert_events (anomaly_id);

CREATE TABLE IF NOT EXISTS anomaly_holder_impacts (
	id SERIAL NOT NULL,
	anomaly_id INTEGER NOT NULL,
	token_contract_id INTEGER NOT NULL,
	holder_address VARCHAR(128) NOT NULL,
	holder_rank INTEGER NOT NULL,
	holder_balance NUMERIC(36, 12) NOT NULL,
	holder_share_percent FLOAT,
	direction VARCHAR(20) NOT NULL,
	amount NUMERIC(36, 12) NOT NULL,
	amount_usd NUMERIC(24, 6),
	tx_hash VARCHAR(128) NOT NULL,
	tx_ts TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	time_delta_seconds INTEGER NOT NULL,
	confidence FLOAT NOT NULL,
	score FLOAT NOT NULL,
	explanation TEXT NOT NULL,
	raw JSON NOT NULL,
	created_at TIMESTAMP WITHOUT TIME ZONE NOT NULL,
	PRIMARY KEY (id),
	CONSTRAINT uq_anomaly_holder_impact_tx UNIQUE (anomaly_id, tx_hash, holder_address),
	FOREIGN KEY(anomaly_id) REFERENCES anomalies (id),
	FOREIGN KEY(token_contract_id) REFERENCES token_contracts (id)
);

CREATE INDEX IF NOT EXISTS ix_anomaly_holder_impacts_anomaly_id ON anomaly_holder_impacts (anomaly_id);

CREATE INDEX IF NOT EXISTS ix_anomaly_holder_impacts_direction ON anomaly_holder_impacts (direction);

CREATE INDEX IF NOT EXISTS ix_anomaly_holder_impacts_holder_address ON anomaly_holder_impacts (holder_address);

CREATE INDEX IF NOT EXISTS ix_anomaly_holder_impacts_token_contract_id ON anomaly_holder_impacts (token_contract_id);

CREATE INDEX IF NOT EXISTS ix_anomaly_holder_impacts_tx_hash ON anomaly_holder_impacts (tx_hash);

CREATE INDEX IF NOT EXISTS ix_anomaly_holder_impacts_tx_ts ON anomaly_holder_impacts (tx_ts);
