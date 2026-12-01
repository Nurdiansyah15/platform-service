package api_test

import (
	"context"
	"database/sql"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/bootstrap"
	"platform-service/internal/config"
	"platform-service/internal/testhelper"
)

const retentionDay = 24 * time.Hour

func cleanWith(t *testing.T, build func(*config.Config, *sql.DB) port.Cleaner, edit func(*config.Config)) int64 {
	t.Helper()
	cfg := *testSrv.Config
	edit(&cfg)
	n, err := build(&cfg, testSrv.DB).Clean(context.Background(), time.Now())
	require.NoError(t, err)
	return n
}

func cleanEvents(t *testing.T, retention time.Duration) int64 {
	t.Helper()
	return cleanWith(t, bootstrap.NewEventCleaner, func(c *config.Config) { c.App.EventRetention = retention })
}

func cleanUsage(t *testing.T, retention time.Duration) int64 {
	t.Helper()
	return cleanWith(t, bootstrap.NewUsageRecordCleaner, func(c *config.Config) { c.App.UsageRecordRetention = retention })
}

func countRows(t *testing.T, q string, args ...any) (n int) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), q, args...).Scan(&n))
	return n
}

// retentionFixture — solution dengan dua endpoint aktif (dibuat lama) untuk event branch.created.
type retentionFixture struct {
	solutionID string
	hooks      [2]string
}

func newRetentionFixture(t *testing.T) retentionFixture {
	t.Helper()
	f := retentionFixture{solutionID: mustCreateSolution(t, testhelper.UniqueCode("ret"))}
	for i := range f.hooks {
		f.hooks[i] = mustCreateWebhook(t, f.solutionID, unreachableHookURL, "branch.created").ID
	}
	exec(t, `UPDATE webhook_endpoints SET created_at = NOW() - INTERVAL '300 days', event_type_since = '{}' WHERE solution_id = $1`, f.solutionID)
	t.Cleanup(func() {
		exec(t, `UPDATE webhook_endpoints SET status = 'disabled' WHERE solution_id = $1`, f.solutionID)
	})
	return f
}

// event membuat event berumur age; statuses[i] = status delivery ke endpoint i ("" = belum ada).
func (f retentionFixture) event(t *testing.T, age time.Duration, statuses ...string) string {
	t.Helper()
	id := uuid.NewString()
	exec(t, `INSERT INTO events (id, event_type, solution_id, payload, occurred_at) VALUES ($1, 'branch.created', $2, '{}', $3)`,
		id, f.solutionID, time.Now().Add(-age))
	for i, st := range statuses {
		if st != "" {
			exec(t, `INSERT INTO webhook_deliveries (event_id, webhook_endpoint_id, status) VALUES ($1, $2, $3)`, id, f.hooks[i], st)
		}
	}
	return id
}

// left — jumlah event dan delivery tersisa.
func (f retentionFixture) left(t *testing.T, id string) [2]int {
	t.Helper()
	return [2]int{countRows(t, `SELECT COUNT(*) FROM events WHERE id = $1`, id), countRows(t, `SELECT COUNT(*) FROM webhook_deliveries WHERE event_id = $1`, id)}
}

// ── Event & delivery ──────────────────────────────────────────────────────────

func TestEventRetention(t *testing.T) {
	f := newRetentionFixture(t)
	for _, tc := range []struct {
		name     string
		age      time.Duration
		statuses []string
		want     [2]int
	}{
		{"selesai, lewat masa simpan", 90*retentionDay + time.Minute, []string{"success", "dead"}, [2]int{0, 0}},
		{"selesai, belum lewat", 90*retentionDay - time.Minute, []string{"success", "dead"}, [2]int{1, 2}},
		{"satu masih antre: riwayat utuh", 200 * retentionDay, []string{"success", "pending"}, [2]int{1, 2}},
		{"satu akan dicoba ulang", 200 * retentionDay, []string{"failed", "dead"}, [2]int{1, 2}},
		{"belum di-fan-out", 200 * retentionDay, nil, [2]int{1, 0}},
		{"fan-out sebagian", 200 * retentionDay, []string{"success"}, [2]int{1, 1}},
		{"sebelum endpoint dibuat", 400 * retentionDay, nil, [2]int{0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := f.event(t, tc.age, tc.statuses...)
			require.Zero(t, cleanEvents(t, 0), "0 = selamanya")
			cleanEvents(t, 90*retentionDay)
			assert.Equal(t, tc.want, f.left(t, id))
		})
	}
}

// Event yang tidak ditujukan ke endpoint aktif mana pun tidak tertahan.
func TestEventRetention_NoReceiver(t *testing.T) {
	for name, q := range map[string]string{
		"endpoint dimatikan":           `UPDATE webhook_endpoints SET status = 'disabled' WHERE solution_id = $1`,
		"endpoint dihapus":             `UPDATE webhook_endpoints SET deleted_at = NOW() WHERE solution_id = $1`,
		"jenis event tidak dipilih":    `UPDATE webhook_endpoints SET event_types = '{company.updated}' WHERE solution_id = $1`,
		"jenis event dipilih kemudian": `UPDATE webhook_endpoints SET event_type_since = jsonb_build_object('branch.created', NOW()) WHERE solution_id = $1`,
	} {
		f := newRetentionFixture(t)
		id := f.event(t, 200*retentionDay)
		exec(t, q, f.solutionID)
		cleanEvents(t, 90*retentionDay)
		assert.Equal(t, [2]int{0, 0}, f.left(t, id), name)
	}

	// Event company yang tidak berlangganan tidak menunggu siapa pun; yang berlangganan menunggu fan-out.
	f := newRetentionFixture(t)
	company := func(subscribe bool) string {
		c := mustCreateCompany(t, adminHeader())
		if subscribe {
			mustSubscribe(t, c, mustCreatePlan(t, f.solutionID, testhelper.UniqueCode("p"), nil))
		}
		id := f.event(t, 200*retentionDay)
		exec(t, `UPDATE events SET solution_id = NULL, company_id = $2 WHERE id = $1`, id, c)
		return id
	}
	no, yes := company(false), company(true)
	cleanEvents(t, 90*retentionDay)
	assert.Equal(t, [2]int{0, 0}, f.left(t, no))
	assert.Equal(t, [2]int{1, 0}, f.left(t, yes))
}

// Setelah dibersihkan, fan-out tidak menghidupkan event dan delivery tertunda tetap terkirim.
func TestEventRetention_NoResend(t *testing.T) {
	f := newHookFixture(t, 200)
	f.branch(t)
	dispatch(t, time.Now())
	require.Len(t, f.recv.all(), 1)
	exec(t, `UPDATE webhook_endpoints SET created_at = NOW() - INTERVAL '300 days', event_type_since = '{}' WHERE id = $1`, f.hook.ID)
	exec(t, `UPDATE events SET occurred_at = NOW() - INTERVAL '200 days' WHERE id IN (SELECT event_id FROM webhook_deliveries WHERE webhook_endpoint_id = $1)`, f.hook.ID)
	cleanEvents(t, 90*retentionDay)
	assert.Empty(t, listDeliveries(t, f.hook.ID, ""))
	dispatch(t, time.Now())
	assert.Len(t, f.recv.all(), 1)
}

// Kirim ulang yang bersamaan mempertahankan event beserta seluruh delivery-nya.
func TestEventRetention_ConcurrentRetry(t *testing.T) {
	f := newRetentionFixture(t)
	id := f.event(t, 200*retentionDay, "success", "dead")
	other := f.event(t, 200*retentionDay, "success", "success")
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE webhook_deliveries SET status = 'pending', next_attempt_at = NOW() + INTERVAL '1 day' WHERE event_id = $1 AND status = 'dead'`, id)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() {
		cfg := *testSrv.Config
		cfg.App.EventRetention = 90 * retentionDay
		_, err := bootstrap.NewEventCleaner(&cfg, testSrv.DB).Clean(context.Background(), time.Now())
		done <- err
	}()
	waitLock(t, `%webhook_deliveries%FOR UPDATE%`)
	require.NoError(t, tx.Commit())
	require.NoError(t, <-done)
	assert.Equal(t, [2]int{1, 2}, f.left(t, id))
	assert.Equal(t, [2]int{0, 0}, f.left(t, other))
}

// Baris yang sedang dikunci (mis. fan-out berjalan) dilewati, bukan ditunggu.
func TestEventRetention_SkipsLocked(t *testing.T) {
	f := newRetentionFixture(t)
	id := f.event(t, 200*retentionDay, "success", "success")
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	_, err = tx.Exec(`SELECT 1 FROM events WHERE id = $1 FOR KEY SHARE`, id)
	require.NoError(t, err)
	cleanEvents(t, 90*retentionDay)
	assert.Equal(t, [2]int{1, 2}, f.left(t, id))
	require.NoError(t, tx.Rollback())
	cleanEvents(t, 90*retentionDay)
	assert.Equal(t, [2]int{0, 0}, f.left(t, id))
}

func TestEventRetention_Batches(t *testing.T) {
	f := newRetentionFixture(t)
	exec(t, `INSERT INTO events (event_type, solution_id, payload, occurred_at)
		SELECT 'branch.deleted', $1, '{}', NOW() - INTERVAL '200 days' FROM generate_series(1, 1001)`, f.solutionID)
	// Yang tertahan lebih tua dan sebanyak satu batch, tetapi tidak menghalangi yang lain.
	exec(t, `INSERT INTO events (event_type, solution_id, payload, occurred_at)
		SELECT 'branch.created', $1, '{}', NOW() - INTERVAL '250 days' FROM generate_series(1, 1001)`, f.solutionID)
	// Delivery yang belum selesai, masing-masing lebih dari satu batch.
	for _, st := range []string{"pending", "failed"} {
		exec(t, `WITH e AS (INSERT INTO events (event_type, solution_id, payload, occurred_at)
				SELECT 'branch.updated', $1, '{}', NOW() - INTERVAL '280 days' FROM generate_series(1, 1001) RETURNING id)
			INSERT INTO webhook_deliveries (event_id, webhook_endpoint_id, status) SELECT id, $2, $3 FROM e`, f.solutionID, f.hooks[0], st)
	}
	assert.GreaterOrEqual(t, cleanEvents(t, 90*retentionDay), int64(1001))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM events WHERE solution_id = $1 AND event_type = 'branch.deleted'`, f.solutionID))
	assert.Equal(t, 1001, countRows(t, `SELECT COUNT(*) FROM events WHERE solution_id = $1 AND event_type = 'branch.created'`, f.solutionID))
	assert.Equal(t, 2002, countRows(t, `SELECT COUNT(*) FROM events WHERE solution_id = $1 AND event_type = 'branch.updated'`, f.solutionID))
	exec(t, `DELETE FROM webhook_deliveries WHERE webhook_endpoint_id = $1`, f.hooks[0])
	exec(t, `DELETE FROM events WHERE solution_id = $1 AND event_type LIKE 'branch.%'`, f.solutionID)
}

// GET /events tetap berjalan dengan cursor yang menunjuk event yang sudah dihapus.
func TestEventRetention_Cursor(t *testing.T) {
	f := newRetentionFixture(t)
	h := mustServiceToken(t, mustCreateClient(t, f.solutionID, "events:read"), "")
	old := f.event(t, 200*retentionDay, "success", "success")
	next := f.event(t, retentionDay, "success", "success")
	q := url.Values{"event_type": {"branch.created"}, "limit": {"1"}}
	page := listEvents(t, h, q)
	require.Len(t, page.Data, 1)
	require.Equal(t, old, page.Data[0].ID)
	require.NotNil(t, page.Meta.NextCursor)
	cleanEvents(t, 90*retentionDay)
	q.Set("cursor", *page.Meta.NextCursor)
	page = listEvents(t, h, q)
	require.Len(t, page.Data, 1)
	assert.Equal(t, next, page.Data[0].ID)
}

// ── Catatan pemakaian ─────────────────────────────────────────────────────────

func TestUsageRecordRetention(t *testing.T) {
	f := newUsageFixture(t)
	path := usagePath(f.companyID, f.solutionID)
	key := uuid.NewString()
	// occurred_at lama, tetapi baru diterima: masa simpan dihitung sejak diterima.
	body := f.delta("lifetime_exports", 2, key, map[string]any{"occurred_at": "2020-01-01T00:00:00Z"})
	require.Equal(t, 201, testSrv.POST(path, body, f.auth).Code)
	age := func(d time.Duration) {
		exec(t, `UPDATE usage_records SET created_at = $2 WHERE idempotency_key = $1`, key, time.Now().Add(-d))
	}
	count := func() int { return countRows(t, `SELECT COUNT(*) FROM usage_records WHERE idempotency_key = $1`, key) }

	cleanUsage(t, 400*retentionDay)
	assert.Equal(t, 1, count(), "baru diterima")
	age(400*retentionDay - time.Minute)
	cleanUsage(t, 400*retentionDay)
	require.Equal(t, 1, count())
	assert.Equal(t, 200, testSrv.POST(path, body, f.auth).Code, "masih replay")
	age(400*retentionDay + time.Minute)
	assert.Zero(t, cleanUsage(t, 0), "0 = selamanya")
	require.Equal(t, 1, count())
	cleanUsage(t, 400*retentionDay)
	assert.Zero(t, count())
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM company_usage WHERE company_id = $1 AND used = 2`, f.companyID), "total pemakaian tetap")

	// Kunci yang sudah dihapus dianggap baru.
	w := testSrv.POST(path, body, f.auth)
	require.Equal(t, 201, w.Code)
	assert.Equal(t, "4.0000", decodeUsage(t, w.Body).Used)
}

func TestUsageRecordRetention_Batches(t *testing.T) {
	f := newUsageFixture(t)
	require.Equal(t, 201, testSrv.POST(usagePath(f.companyID, f.solutionID), f.delta("api_calls", 1, uuid.NewString(), nil), f.auth).Code)
	exec(t, `INSERT INTO usage_records (company_id, solution_id, benefit_id, mode, quantity, idempotency_key, reported_by_client_id, occurred_at, created_at)
		SELECT company_id, solution_id, benefit_id, mode, quantity, 'batch-' || g, reported_by_client_id, occurred_at, NOW() - INTERVAL '500 days'
		FROM usage_records, generate_series(1, 5001) g WHERE company_id = $1`, f.companyID)
	cleanUsage(t, 400*retentionDay)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM usage_records WHERE company_id = $1`, f.companyID))
}
