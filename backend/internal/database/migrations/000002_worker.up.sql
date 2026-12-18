ALTER TABLE features_1m ADD COLUMN IF NOT EXISTS swap_count_1m double precision NOT NULL DEFAULT 0;
ALTER TABLE features_1m ADD COLUMN IF NOT EXISTS unique_traders_1m double precision NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS ix_anomaly_cooldown ON anomalies(symbol_id,ts,anomaly_type);
CREATE INDEX IF NOT EXISTS ix_pending_alert ON alert_events(id) WHERE delivery_status='pending';
CREATE INDEX IF NOT EXISTS ix_runs_job_finish ON system_runs(job_name,finished_at DESC) WHERE status='success';
