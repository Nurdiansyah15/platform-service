DROP INDEX idx_webhook_deliveries_endpoint;

-- Skema lama tidak mengenal endpoint terhapus; dimatikan agar tidak mengirim lagi.
UPDATE webhook_endpoints SET status = 'disabled' WHERE deleted_at IS NOT NULL;

ALTER TABLE webhook_endpoints
    DROP CONSTRAINT ck_webhook_endpoints_event_type_since,
    DROP COLUMN event_type_since,
    DROP COLUMN deleted_at;
