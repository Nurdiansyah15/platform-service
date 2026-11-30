-- event_type_since: {jenis event: waktu mulai}. Event yang terjadi sebelum jenis itu dipilih, atau
-- saat endpoint dimatikan, tidak dikirim. Jenis tanpa entri mulai dari created_at.
ALTER TABLE webhook_endpoints
    ADD COLUMN event_type_since JSONB NOT NULL DEFAULT '{}',
    ADD COLUMN deleted_at TIMESTAMPTZ NULL,
    ADD CONSTRAINT ck_webhook_endpoints_event_type_since CHECK (jsonb_typeof(event_type_since) = 'object');

CREATE INDEX idx_webhook_deliveries_endpoint ON webhook_deliveries (webhook_endpoint_id, created_at DESC, id);
