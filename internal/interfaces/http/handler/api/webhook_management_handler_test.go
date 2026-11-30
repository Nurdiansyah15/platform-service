package api_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/webhook/service"
	"platform-service/internal/testhelper"
)

func webhookPath(id string) string { return "/api/v1/webhooks/" + id }

type webhookDelivery struct {
	ID           string  `json:"id"`
	EventID      string  `json:"event_id"`
	EventType    string  `json:"event_type"`
	CompanyID    *string `json:"company_id"`
	Status       string  `json:"status"`
	AttemptCount int     `json:"attempt_count"`
	LastError    *string `json:"last_error"`
}

func listDeliveries(t *testing.T, webhookID, query string) []webhookDelivery {
	t.Helper()
	w := testSrv.GET(webhookPath(webhookID)+"/deliveries"+query, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []webhookDelivery
	testhelper.DecodeBody(t, w, &got)
	return got
}

// hookFixture — solution berlangganan, penerima, dan webhook branch.created.
type hookFixture struct {
	subFixture
	recv *hookReceiver
	hook webhookData
}

func newHookFixture(t *testing.T, status int) hookFixture {
	t.Helper()
	f := hookFixture{subFixture: newSubFixture(t), recv: newHookReceiver(t, status)}
	mustSubscribe(t, f.companyID, f.basicPlan)
	f.hook = mustCreateWebhook(t, f.solutionID, f.recv.URL, "branch.created")
	return f
}

func (f hookFixture) branch(t *testing.T) string {
	t.Helper()
	return mustCreateBranch(t, adminHeader(), f.companyID, testhelper.UniqueCode("co"))
}

func (f hookFixture) patch(t *testing.T, body map[string]any) webhookData {
	t.Helper()
	w := testSrv.PATCH(webhookPath(f.hook.ID), body, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got webhookData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func dispatch(t *testing.T, at time.Time) {
	t.Helper()
	d := testSrv.NewDispatcher()
	d.SetClock(func() time.Time { return at })
	_, _, err := d.RunOnce(context.Background())
	require.NoError(t, err)
}

// receivedIDs — ID branch dari event yang diterima penerima.
func receivedIDs(t *testing.T, r *hookReceiver) []string {
	t.Helper()
	out := []string{}
	for _, h := range r.all() {
		var b struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(h.body, &b))
		out = append(out, b.Data.ID)
	}
	return out
}

// ── Akses ────────────────────────────────────────────────────────────────────

func TestWebhookManagement_Access(t *testing.T) {
	sol := mustCreateSolution(t, testhelper.UniqueCode("wm"))
	hook := mustCreateWebhook(t, sol, unreachableHookURL, "branch.created")
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, sol, "events:read"), ""))
	type call func(id string, h ...map[string]string) *httptest.ResponseRecorder
	calls := map[string]call{
		"get": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.GET(webhookPath(id), h...)
		},
		"patch": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.PATCH(webhookPath(id), map[string]any{}, h...)
		},
		"delete": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.DELETE(webhookPath(id), h...)
		},
		"rotate": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.POST(webhookPath(id)+"/rotate-secret", nil, h...)
		},
		"test": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.POST(webhookPath(id)+"/test", nil, h...)
		},
		"deliveries": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.GET(webhookPath(id)+"/deliveries", h...)
		},
		"retry": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.POST("/api/v1/webhook-deliveries/"+id+"/retry", nil, h...)
		},
		"list": func(id string, h ...map[string]string) *httptest.ResponseRecorder {
			return testSrv.GET(webhooksPath(id), h...)
		},
	}
	for name, do := range calls {
		assert.Equal(t, 401, do(hook.ID).Code, name)
		assert.Equal(t, 403, do(hook.ID, userHeader()).Code, name)
		assert.Equal(t, 403, do(hook.ID, svc).Code, name+" service")
		assert.Equal(t, 404, do(uuid.NewString(), adminHeader()).Code, name)
	}
	assert.Equal(t, 401, testSrv.GET("/api/v1/event-types").Code)
}

func TestEventTypes(t *testing.T) {
	w := testSrv.GET("/api/v1/event-types", userHeader())
	require.Equal(t, 200, w.Code)
	var got []struct {
		Type    string `json:"type"`
		Emitted bool   `json:"emitted"`
	}
	testhelper.DecodeBody(t, w, &got)
	emitted := map[string]bool{}
	for _, e := range got {
		emitted[e.Type] = e.Emitted
	}
	assert.True(t, emitted["branch.created"])
	v, listed := emitted["license.expiring"]
	assert.True(t, listed)
	assert.False(t, v)
	assert.NotContains(t, emitted, "webhook.test")
}

// ── List, get, update ────────────────────────────────────────────────────────

func TestWebhookManagement_ListAndGet(t *testing.T) {
	sol := mustCreateSolution(t, testhelper.UniqueCode("wm"))
	a := mustCreateWebhook(t, sol, unreachableHookURL, "branch.created", "role.created")
	b := mustCreateWebhook(t, sol, unreachableHookURL, "branch.created")
	mustCreateWebhook(t, mustCreateSolution(t, testhelper.UniqueCode("wm")), unreachableHookURL, "branch.created")
	require.Equal(t, 200, testSrv.PATCH(webhookPath(b.ID), map[string]any{"status": "disabled"}, adminHeader()).Code)

	list := func(q string) []string {
		w := testSrv.GET(webhooksPath(sol)+q, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		assert.NotContains(t, w.Body.String(), "secret")
		var got []webhookData
		testhelper.DecodeBody(t, w, &got)
		ids := []string{}
		for _, g := range got {
			ids = append(ids, g.ID)
		}
		return ids
	}
	assert.ElementsMatch(t, []string{a.ID, b.ID}, list(""))
	assert.Equal(t, []string{b.ID}, list("?status=disabled"))
	assert.Equal(t, 422, testSrv.GET(webhooksPath(sol)+"?status=x", adminHeader()).Code)

	w := testSrv.GET(webhookPath(a.ID), adminHeader())
	require.Equal(t, 200, w.Code)
	assert.NotContains(t, w.Body.String(), "secret")
	var got webhookData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, []string{"branch.created", "role.created"}, got.EventTypes)
	assert.Equal(t, sol, got.SolutionID)
}

func TestWebhookManagement_Update_Invalid(t *testing.T) {
	hook := mustCreateWebhook(t, mustCreateSolution(t, testhelper.UniqueCode("wm")), unreachableHookURL, "branch.created")
	for name, body := range map[string]map[string]any{
		"url":          {"url": "ftp://x"},
		"event":        {"event_types": []string{"company.exploded"}},
		"event uji":    {"event_types": []string{"webhook.test"}},
		"event kosong": {"event_types": []string{}},
		"status":       {"status": "deleted"},
	} {
		assert.Equal(t, 422, testSrv.PATCH(webhookPath(hook.ID), body, adminHeader()).Code, name)
	}
}

func TestWebhookManagement_Update_Audited(t *testing.T) {
	hook := mustCreateWebhook(t, mustCreateSolution(t, testhelper.UniqueCode("wm")), unreachableHookURL, "branch.created")
	patch := func(body map[string]any) {
		require.Equal(t, 200, testSrv.PATCH(webhookPath(hook.ID), body, adminHeader()).Code)
	}
	patch(map[string]any{"url": "http://127.0.0.1:1/rahasia?token=abc"})
	a := oneAudit(t, "webhook_endpoint.updated", hook.ID)
	raw, err := json.Marshal(a.Metadata)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "abc")
	assert.Contains(t, string(raw), "127.0.0.1:1")

	patch(map[string]any{"url": "http://127.0.0.1:1/rahasia?token=abc", "status": "active", "event_types": []string{"branch.created"}})
	oneAudit(t, "webhook_endpoint.updated", hook.ID) // tanpa perubahan → tidak dicatat
}

func TestWebhookManagement_Update_NewURLUsedForPendingDelivery(t *testing.T) {
	f := newHookFixture(t, 500)
	f.branch(t)
	now := time.Now()
	dispatch(t, now)
	moved := newHookReceiver(t, 200)
	f.patch(t, map[string]any{"url": moved.URL})
	dispatch(t, now.Add(time.Minute))
	assert.Len(t, moved.all(), 1)
	assert.Len(t, f.recv.all(), 1)
}

// Jenis event baru hanya menerima event sejak dipilih; jenis lama tidak terpengaruh.
func TestWebhookManagement_Update_NewEventTypeStartsNow(t *testing.T) {
	f := newHookFixture(t, 200)
	b1 := f.branch(t)
	rename := func(id string) {
		require.Equal(t, 200, testSrv.PATCH("/api/v1/branches/"+id, map[string]any{"name": "N " + uuid.NewString()[:6]}, adminHeader()).Code)
	}
	rename(b1)
	f.patch(t, map[string]any{"event_types": []string{"branch.created", "branch.updated"}})
	dispatch(t, time.Now())
	got := deliveryTypes(t, f.hook.ID)
	assert.Equal(t, map[string]int{"branch.created": 1}, got, "branch.updated lama tidak dikirim, branch.created tetap")
	rename(b1)
	dispatch(t, time.Now())
	assert.Equal(t, map[string]int{"branch.created": 1, "branch.updated": 1}, deliveryTypes(t, f.hook.ID))

	// Dilepas lalu dipilih lagi: yang terjadi di antaranya tidak dikirim, waktu mulai jenis lain bertahan.
	f.patch(t, map[string]any{"event_types": []string{"branch.created"}})
	rename(b1)
	f.patch(t, map[string]any{"event_types": []string{"branch.created", "branch.updated"}})
	dispatch(t, time.Now())
	assert.Equal(t, 1, deliveryTypes(t, f.hook.ID)["branch.updated"])
}

func deliveryTypes(t *testing.T, webhookID string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, d := range listDeliveries(t, webhookID, "?limit=100") {
		out[d.EventType]++
	}
	return out
}

func TestWebhookManagement_DisableAndEnable(t *testing.T) {
	f := newHookFixture(t, 500)
	queued := f.branch(t)
	now := time.Now()
	dispatch(t, now)
	require.Len(t, f.recv.all(), 1)

	assert.Equal(t, "disabled", f.patch(t, map[string]any{"status": "disabled"}).Status)
	f.branch(t) // selama dimatikan
	f.recv.setStatus(200)
	dispatch(t, now.Add(time.Minute))
	require.Len(t, f.recv.all(), 1, "tidak mengirim selama dimatikan")

	assert.Equal(t, "active", f.patch(t, map[string]any{"status": "active"}).Status)
	after := f.branch(t)
	dispatch(t, now.Add(2*time.Minute))
	assert.Equal(t, []string{queued, queued, after}, receivedIDs(t, f.recv), "yang antre dilanjutkan, event saat mati dilewati")
}

// ── Secret ───────────────────────────────────────────────────────────────────

func TestWebhookManagement_RotateSecret(t *testing.T) {
	f := newHookFixture(t, 500)
	f.branch(t)
	now := time.Now()
	dispatch(t, now)

	w := testSrv.POST(webhookPath(f.hook.ID)+"/rotate-secret", nil, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var got webhookData
	testhelper.DecodeBody(t, w, &got)
	assert.True(t, strings.HasPrefix(got.Secret, "whsec_"))
	assert.NotEqual(t, f.hook.Secret, got.Secret)
	oneAudit(t, "webhook_endpoint.secret_rotated", f.hook.ID)

	dispatch(t, now.Add(time.Minute))
	all := f.recv.all()
	require.Len(t, all, 2)
	verify := func(h receivedHook, secret string) bool {
		ts, err := strconv.ParseInt(h.headers.Get("X-Platform-Timestamp"), 10, 64)
		require.NoError(t, err)
		return service.Verify(secret, ts, h.body, h.headers.Get("X-Platform-Signature"))
	}
	assert.True(t, verify(all[0], f.hook.Secret))
	assert.True(t, verify(all[1], got.Secret), "percobaan ulang memakai secret baru")
	assert.False(t, verify(all[1], f.hook.Secret))

	var stored string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT secret_encrypted FROM webhook_endpoints WHERE id = $1`, got.ID).Scan(&stored))
	assert.NotContains(t, stored, strings.TrimPrefix(got.Secret, "whsec_"))
}

// ── Kirim uji ────────────────────────────────────────────────────────────────

func TestWebhookManagement_Test(t *testing.T) {
	f := newHookFixture(t, 204)
	send := func() (got struct {
		Success    bool    `json:"success"`
		StatusCode *int    `json:"status_code"`
		Error      *string `json:"error"`
	}) {
		w := testSrv.POST(webhookPath(f.hook.ID)+"/test", nil, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		testhelper.DecodeBody(t, w, &got)
		return got
	}
	got := send()
	assert.True(t, got.Success)
	require.NotNil(t, got.StatusCode)
	assert.Equal(t, 204, *got.StatusCode)
	assert.Nil(t, got.Error)

	require.Len(t, f.recv.all(), 1)
	h := f.recv.all()[0]
	ts, err := strconv.ParseInt(h.headers.Get("X-Platform-Timestamp"), 10, 64)
	require.NoError(t, err)
	assert.True(t, service.Verify(f.hook.Secret, ts, h.body, h.headers.Get("X-Platform-Signature")))
	assert.Equal(t, "webhook.test", h.headers.Get("X-Platform-Event-Type"))
	var body eventData
	require.NoError(t, json.Unmarshal(h.body, &body))
	assert.Equal(t, h.headers.Get("X-Platform-Event-Id"), body.ID)
	assert.Equal(t, f.solutionID, *body.SolutionID)
	assert.Nil(t, body.CompanyID)
	assert.JSONEq(t, `{"webhook_id":"`+f.hook.ID+`"}`, string(body.Data))
	assert.Empty(t, listDeliveries(t, f.hook.ID, ""), "tidak masuk riwayat")

	f.recv.setStatus(500)
	f.patch(t, map[string]any{"status": "disabled"})
	got = send()
	assert.False(t, got.Success)
	assert.Equal(t, 500, *got.StatusCode, "endpoint mati tetap dapat diuji")

	f.patch(t, map[string]any{"url": "http://127.0.0.1:1/hook?token=sangat-rahasia"})
	got = send()
	assert.False(t, got.Success)
	assert.Nil(t, got.StatusCode)
	require.NotNil(t, got.Error)
	assert.NotContains(t, *got.Error, "sangat-rahasia", "error tidak memuat URL")
}

// ── Riwayat & kirim ulang ────────────────────────────────────────────────────

func TestWebhookManagement_Deliveries(t *testing.T) {
	f := newHookFixture(t, 500)
	f.branch(t)
	dispatch(t, time.Now())
	f.recv.setStatus(200)
	f.branch(t)
	dispatch(t, time.Now())

	w := testSrv.GET(webhookPath(f.hook.ID)+"/deliveries?limit=1", adminHeader())
	require.Equal(t, 200, w.Code)
	var page struct {
		Data []webhookDelivery `json:"data"`
		Meta struct {
			Total int64 `json:"total"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	assert.EqualValues(t, 2, page.Meta.Total)
	require.Len(t, page.Data, 1)
	assert.Equal(t, "success", page.Data[0].Status, "terbaru lebih dulu")
	assert.Equal(t, "branch.created", page.Data[0].EventType)
	assert.Equal(t, f.companyID, *page.Data[0].CompanyID)
	assert.NotContains(t, w.Body.String(), "payload")

	assert.Len(t, listDeliveries(t, f.hook.ID, "?status=failed"), 1)
	assert.Len(t, listDeliveries(t, f.hook.ID, "?event_type=branch.created"), 2)
	assert.Empty(t, listDeliveries(t, f.hook.ID, "?event_type=role.created"))
	assert.Equal(t, 422, testSrv.GET(webhookPath(f.hook.ID)+"/deliveries?status=x", adminHeader()).Code)
	other := mustCreateWebhook(t, f.solutionID, unreachableHookURL, "role.created")
	assert.Empty(t, listDeliveries(t, other.ID, ""), "milik webhook lain tidak tampil")
}

func TestWebhookManagement_Retry(t *testing.T) {
	f := newHookFixture(t, 500)
	f.branch(t)
	now := time.Now()
	dispatch(t, now)
	_, err := testSrv.DB.ExecContext(context.Background(),
		`UPDATE webhook_deliveries SET status = 'dead', attempt_count = 8, next_attempt_at = NULL WHERE webhook_endpoint_id = $1`, f.hook.ID)
	require.NoError(t, err)
	d := listDeliveries(t, f.hook.ID, "")[0]
	retry := func() *httptest.ResponseRecorder {
		return testSrv.POST("/api/v1/webhook-deliveries/"+d.ID+"/retry", nil, adminHeader())
	}

	f.patch(t, map[string]any{"status": "disabled"})
	assert.Equal(t, 409, retry().Code, "endpoint dimatikan")
	f.patch(t, map[string]any{"status": "active"})

	w := retry()
	require.Equal(t, 200, w.Code, w.Body.String())
	var got webhookDelivery
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "pending", got.Status)
	assert.Zero(t, got.AttemptCount, "jatah percobaan baru")
	oneAudit(t, "webhook_endpoint.delivery_retried", f.hook.ID)
	assert.Equal(t, 409, retry().Code, "masih antre")

	f.recv.setStatus(200)
	dispatch(t, time.Now())
	assert.Equal(t, "success", listDeliveries(t, f.hook.ID, "")[0].Status)
	assert.Len(t, f.recv.all(), 2)

	require.Equal(t, 200, retry().Code, "yang sukses boleh diulang")
	dispatch(t, time.Now())
	all := f.recv.all()
	require.Len(t, all, 3)
	assert.Equal(t, all[0].headers.Get("X-Platform-Event-Id"), all[2].headers.Get("X-Platform-Event-Id"), "ID event sama, penerima dapat mengabaikan")
}

// ── Hapus ────────────────────────────────────────────────────────────────────

func TestWebhookManagement_Delete(t *testing.T) {
	f := newHookFixture(t, 500)
	f.branch(t)
	now := time.Now()
	dispatch(t, now)
	d := listDeliveries(t, f.hook.ID, "")[0]

	require.Equal(t, 200, testSrv.DELETE(webhookPath(f.hook.ID), adminHeader()).Code)
	oneAudit(t, "webhook_endpoint.deleted", f.hook.ID)
	assert.Equal(t, 404, testSrv.DELETE(webhookPath(f.hook.ID), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(webhookPath(f.hook.ID), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PATCH(webhookPath(f.hook.ID), map[string]any{"status": "active"}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.POST("/api/v1/webhook-deliveries/"+d.ID+"/retry", nil, adminHeader()).Code)
	w := testSrv.GET(webhooksPath(f.solutionID), adminHeader())
	assert.NotContains(t, w.Body.String(), f.hook.ID)

	// Walau status dipaksa aktif, endpoint terhapus tidak mengirim apa pun.
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE webhook_endpoints SET status = 'active' WHERE id = $1`, f.hook.ID)
	require.NoError(t, err)
	f.branch(t)
	dispatch(t, now.Add(time.Minute))
	assert.Len(t, f.recv.all(), 1)
	rows := deliveriesFor(t, f.hook.ID)
	require.Len(t, rows, 1, "tidak ada delivery baru")
	assert.Equal(t, 1, rows[0].attempts, "yang tersisa tidak dicoba lagi")
	var secret string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT secret_encrypted FROM webhook_endpoints WHERE id = $1`, f.hook.ID).Scan(&secret))
	assert.Empty(t, secret, "secret dibuang")
}
