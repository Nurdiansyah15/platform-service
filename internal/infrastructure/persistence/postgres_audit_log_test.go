package persistence_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/infrastructure/persistence"
	"platform-service/internal/testhelper"
)

func TestPostgresAuditLog(t *testing.T) {
	log := persistence.NewPostgresAuditLog(testDB, slog.New(slog.DiscardHandler))
	e := port.AuditEntry{Action: testhelper.UniqueCode("audit")}
	count := func() (n int) {
		require.NoError(t, testDB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE action = $1`, e.Action).Scan(&n))
		return n
	}
	require.ErrorIs(t, log.Record(context.Background(), e), persistence.ErrAuditRequiresTx)

	err := persistence.NewPostgresTransactor(testDB).WithTx(context.Background(), func(ctx context.Context) error {
		require.NoError(t, log.Record(ctx, e))
		return context.Canceled
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, count(), "ikut dibatalkan bersama perubahannya")

	// Koneksi klien putus tidak menghilangkan catatan.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	log.RecordDetached(ctx, e)
	assert.Equal(t, 1, count())

	// Kegagalan menulis tidak menggagalkan pemanggil.
	bad := "bukan-uuid"
	log.RecordDetached(context.Background(), port.AuditEntry{Action: e.Action, CompanyID: &bad})
	assert.Equal(t, 1, count())
}
