-- Plan default dipasang otomatis saat company pertama kali membuka solution ber-gate.
ALTER TABLE solutions ADD COLUMN auto_subscribe BOOLEAN NOT NULL DEFAULT FALSE;
