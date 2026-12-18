-- Historical events have no reliable detection timestamp.
ALTER TABLE alert_events ADD COLUMN detected_at timestamp without time zone;
