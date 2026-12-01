package api_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parallel menjalankan dua permintaan bersamaan; jarak mulainya digeser agar urutannya bervariasi.
func parallel(i int, a, b func() int) (codeA, codeB int) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); codeA = a() }()
	go func() {
		defer wg.Done()
		time.Sleep(time.Duration(i%6) * 200 * time.Microsecond)
		codeB = b()
	}()
	wg.Wait()
	return codeA, codeB
}

func subscriptionStatus(t *testing.T, id string) (s string) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM subscriptions WHERE id = $1`, id).Scan(&s))
	return s
}

// waitBlocked menunggu sampai ada koneksi lain yang tertahan kunci pada query yang memuat fragment.
func waitBlocked(t *testing.T, fragment string) {
	t.Helper()
	require.Eventually(t, func() bool {
		var n int
		err := testSrv.DB.QueryRowContext(context.Background(), `
			SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE '%' || $1 || '%' AND pid <> pg_backend_pid()`, fragment).Scan(&n)
		return err == nil && n > 0
	}, 5*time.Second, 5*time.Millisecond)
}

// Batal yang dilaporkan berhasil tidak pernah dihidupkan lagi oleh ganti plan yang bersamaan.
func TestSubscription_CancelVsChangePlan(t *testing.T) {
	f := newSubFixture(t)
	for i := range 30 {
		id := mustSubscribe(t, f.companyID, f.basicPlan)
		canceled, changed := parallel(i,
			func() int { return testSrv.POST(subscriptionPath(id, "cancel"), nil, adminHeader()).Code },
			func() int {
				return testSrv.POST(subscriptionPath(id, "change-plan"), map[string]any{"plan_id": f.proPlan}, adminHeader()).Code
			})
		require.Equal(t, 200, canceled)
		assert.Contains(t, []int{200, 409, 422}, changed)
		require.Equal(t, "canceled", subscriptionStatus(t, id), "change-plan=%d", changed)
	}
}

// Dua ganti plan bersamaan ke plan yang sama: satu berhasil, satu ditolak, satu event.
func TestSubscription_ChangePlan_ConcurrentSamePlan(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	change := func() int {
		return testSrv.POST(subscriptionPath(id, "change-plan"), map[string]any{"plan_id": f.proPlan}, adminHeader()).Code
	}
	a, b := parallel(0, change, change)
	assert.True(t, (a == 200) != (b == 200), "a=%d b=%d", a, b)
	assert.Equal(t, 1, countEvents(t, "subscription.plan_changed", f.companyID))
}

// Add-on tidak terpasang pada subscription yang dibatalkan bersamaan, baik baru maupun diaktifkan ulang.
func TestSubscription_AddAddonWaitsForCancel(t *testing.T) {
	f := newSubFixture(t)
	addon := addonFixture(t, f)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	ctx := context.Background()
	tx, err := testSrv.DB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `UPDATE subscriptions SET status = 'canceled' WHERE id = $1`, id)
	require.NoError(t, err)

	code := make(chan int, 1)
	go func() {
		code <- testSrv.POST("/api/v1/subscriptions/"+id+"/addons", map[string]any{"addon_id": addon}, adminHeader()).Code
	}()
	waitBlocked(t, "FROM subscriptions")
	require.NoError(t, tx.Commit())
	assert.Contains(t, []int{409, 422}, <-code)
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM subscription_addons WHERE subscription_id = $1`, id).Scan(&n))
	assert.Zero(t, n)
}

// Company yang disuspend bersamaan tidak mendapat subscription baru.
func TestSubscription_CreateWaitsForCompanySuspend(t *testing.T) {
	f := newSubFixture(t)
	ctx := context.Background()
	tx, err := testSrv.DB.BeginTx(ctx, &sql.TxOptions{})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `UPDATE companies SET status = 'suspended' WHERE id = $1`, f.companyID)
	require.NoError(t, err)

	code := make(chan int, 1)
	go func() {
		code <- testSrv.POST(subscriptionsPath(f.companyID), map[string]any{"plan_id": f.basicPlan}, adminHeader()).Code
	}()
	waitBlocked(t, "FROM companies")
	require.NoError(t, tx.Commit())
	assert.Equal(t, testSrv.POST(subscriptionsPath(f.companyID), map[string]any{"plan_id": f.basicPlan}, adminHeader()).Code, <-code,
		"sama dengan company yang sudah suspended")
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM subscriptions WHERE company_id = $1`, f.companyID).Scan(&n))
	assert.Zero(t, n)
}
