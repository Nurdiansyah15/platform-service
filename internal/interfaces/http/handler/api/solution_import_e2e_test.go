//go:build e2e

// Uji kontrak end-to-end impor company (plan F9, docs/domain/solution-import.md#uji-kontrak). Klien
// referensi (testhelper/importclient) memanggil server lewat HTTP sungguhan.
//
//	go test -tags e2e ./internal/interfaces/http/handler/api/ -run TestImportE2E -v -timeout 30m
//
// IMPORT_E2E_SCALE=small memperkecil bundle besar F9.1 (untuk CI cepat).
package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper/importclient"
)

// Hash bcrypt dari PHP password_hash() (fixture impor); passwordnya Rahasia-Impor-1.
const (
	e2eHash     = "$2y$10$GfTi7kfP7v2l0788NAeFHeeC.KSzGaJMFs73kHU6H2334mk2ux3v."
	e2ePassword = "Rahasia-Impor-1"
)

type e2eEnv struct {
	s      importSolution
	srv    *httptest.Server
	client *importclient.Client // token service org:import
	admin  *importclient.Client // token platform admin
}

func newE2E(t *testing.T) e2eEnv {
	t.Helper()
	srv := httptest.NewServer(testSrv.Engine)
	t.Cleanup(srv.Close)
	s := newImportSolution(t)
	tok := mustServiceToken(t, s.client, "")
	return e2eEnv{
		s: s, srv: srv,
		client: &importclient.Client{BaseURL: srv.URL, SolutionID: s.id, Token: tok},
		admin:  &importclient.Client{BaseURL: srv.URL, SolutionID: s.id, Token: testAdminTok},
	}
}

func e2eBundle(o importclient.GenOptions) map[string]any {
	sfx := uuid.NewString()[:8]
	o.Suffix, o.Instance, o.CompanyRef = sfx, "inst-"+sfx, "c1"
	if o.Permissions == nil {
		o.Permissions = []string{"sales.create", "stock.view"}
	}
	if o.PasswordHash == nil {
		h := e2eHash
		o.PasswordHash = &h
	}
	return importclient.Generate(o)
}

// ── F9.1 Bundle besar ───────────────────────────────────────────────────────

type heapSampler struct {
	stop chan struct{}
	done chan struct{}
	peak atomic.Uint64
}

func sampleHeap() *heapSampler {
	h := &heapSampler{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(h.done)
		var m runtime.MemStats
		for {
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > h.peak.Load() {
				h.peak.Store(m.HeapAlloc)
			}
			select {
			case <-h.stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return h
}

func (h *heapSampler) Stop() uint64 {
	close(h.stop)
	<-h.done
	return h.peak.Load()
}

func TestImportE2E_LargeBundle(t *testing.T) {
	e := newE2E(t)
	o := importclient.GenOptions{Branches: 1000, Roles: 20, Users: 5000, Assignments: 20000, PlanCode: "standard"}
	if os.Getenv("IMPORT_E2E_SCALE") == "small" {
		o = importclient.GenOptions{Branches: 100, Roles: 10, Users: 500, Assignments: 2000, PlanCode: "standard"}
	}
	if shape := os.Getenv("IMPORT_E2E_SHAPE"); shape != "" { // "cabang,role,user,penugasan"
		_, err := fmt.Sscanf(shape, "%d,%d,%d,%d", &o.Branches, &o.Roles, &o.Users, &o.Assignments)
		require.NoError(t, err)
	}
	b := e2eBundle(o)
	raw := importclient.Encode(b)
	ctx := context.Background()

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()
	h := sampleHeap()
	dry, err := e.client.DryRun(ctx, raw)
	dryPeak := h.Stop()
	dryDur := time.Since(start)
	require.NoError(t, err)
	require.True(t, dry.Valid, "%s %v", dry.ErrorCode, dry.Errors)

	start = time.Now()
	h = sampleHeap()
	res, err := e.client.Apply(ctx, raw, dry.PlanFingerprint)
	applyPeak := h.Stop()
	applyDur := time.Since(start)
	require.NoError(t, err)
	require.Equal(t, 201, res.HTTPStatus)

	start = time.Now()
	replay, err := e.client.Apply(ctx, raw, "")
	replayDur := time.Since(start)
	require.NoError(t, err)
	assert.True(t, replay.Replay)

	start = time.Now()
	refs, err := e.client.Refs(ctx, res.ImportID, "")
	refsDur := time.Since(start)
	require.NoError(t, err)

	assert.Equal(t, o.Branches, res.Counts["branches"]["created"])
	assert.Equal(t, o.Users, res.Counts["users"]["created"])
	assert.Equal(t, o.Assignments, res.Counts["assignments"]["created"])
	assert.Len(t, refs, 1+o.Branches+o.Roles+o.Users+o.Assignments)
	assert.Equal(t, o.Assignments, countRows(t, `SELECT COUNT(*) FROM user_role_assignments ura JOIN roles r ON r.id = ura.role_id
		WHERE ura.company_id = $1 AND r.company_id = $1`, res.CompanyID), "di luar company_admin owner")

	t.Logf("F9.1 bundle %d B: %d cabang, %d role, %d user, %d penugasan", len(raw), o.Branches, o.Roles, o.Users, o.Assignments)
	t.Logf("F9.1 dry run %s (puncak heap %d MiB)", dryDur.Round(time.Millisecond), dryPeak>>20)
	t.Logf("F9.1 apply   %s (= lama kunci impor; puncak heap %d MiB, heap awal %d MiB)", applyDur.Round(time.Millisecond), applyPeak>>20, before.HeapAlloc>>20)
	t.Logf("F9.1 replay  %s, refs (%d, halaman 500) %s", replayDur.Round(time.Millisecond), len(refs), refsDur.Round(time.Millisecond))
}

// ── F9.2 Alur penuh ─────────────────────────────────────────────────────────

func TestImportE2E_FullFlow(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()
	b := e2eBundle(importclient.GenOptions{Branches: 3, Roles: 2, Users: 4, Assignments: 6, PlanCode: "standard"})
	raw := importclient.Encode(b)

	// Skema resmi tersedia untuk validasi offline.
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/v1/import-schemas/1", nil)
	req.Header.Set("Authorization", "Bearer "+e.client.Token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	schema, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)
	assert.Contains(t, string(schema), `"$schema"`)

	res, refs, err := e.client.Migrate(ctx, raw)
	require.NoError(t, err)
	assert.Equal(t, 201, res.HTTPStatus)
	byType := map[string]int{}
	for _, r := range refs {
		byType[r.EntityType]++
		assert.Equal(t, "created", r.Origin)
	}
	assert.Equal(t, map[string]int{"company": 1, "branch": 3, "role": 2, "user": 4, "assignment": 6}, byType)

	// User hasil impor login ke solution dengan password lamanya (hash PHP $2y$).
	email := bundleUser(b, 0)["email"].(string)
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"email": email, "password": e2ePassword, "solution": e.s.code})
	require.Equal(t, 200, w.Code, w.Body.String())

	// Dan masuk console, memilih company hasil impor, lalu SSO ke solution lain.
	w = testSrv.POST("/api/v1/auth/login", map[string]any{"email": email, "password": e2ePassword, "solution": testConsoleSolution})
	require.Equal(t, 200, w.Code, w.Body.String())
	console := mustSwitchCompany(t, decodeTokens(w.Body.Bytes()).AccessToken, res.CompanyID)
	sso := mustSSOSession(t, console)
	assert.NotEmpty(t, sso.AccessToken)

	done, err := e.client.Complete(ctx, res.ImportID)
	require.NoError(t, err)
	assert.Equal(t, "completed", done.Status)
	again, err := e.client.Complete(ctx, res.ImportID)
	require.NoError(t, err)
	assert.Equal(t, "completed", again.Status)
}

// ── F9.3 Retry ──────────────────────────────────────────────────────────────

// dropAfterCommit menjalankan request sampai selesai lalu membuang responsnya, seolah koneksi putus
// setelah server commit.
type dropAfterCommit struct {
	drops atomic.Int32
	calls atomic.Int32
}

func (d *dropAfterCommit) RoundTrip(req *http.Request) (*http.Response, error) {
	d.calls.Add(1)
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if d.drops.Add(-1) >= 0 {
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return nil, io.ErrUnexpectedEOF
	}
	return resp, nil
}

func TestImportE2E_Retry(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()

	t.Run("respons hilang setelah commit", func(t *testing.T) {
		b := e2eBundle(importclient.GenOptions{Branches: 2, Roles: 1, Users: 3, Assignments: 3})
		raw := importclient.Encode(b)
		rt := &dropAfterCommit{}
		rt.drops.Store(2)
		c := *e.client
		c.HTTP = &http.Client{Transport: rt}
		res, err := c.Apply(ctx, raw, "")
		require.NoError(t, err)
		assert.Equal(t, 3, res.Attempts)
		assert.True(t, res.Replay, "percobaan ulang = replay")
		assert.Equal(t, 200, res.HTTPStatus)
		assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE id = $1`, res.ImportID))
		assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_import_runs WHERE import_id = $1`, res.ImportID))
		assert.Equal(t, 3, countRows(t, `SELECT COUNT(*) FROM company_members WHERE company_id = $1`, res.CompanyID))
	})

	t.Run("dua klien bersamaan", func(t *testing.T) {
		raw := importclient.Encode(e2eBundle(importclient.GenOptions{Branches: 5, Roles: 2, Users: 50, Assignments: 100}))
		var (
			wg      sync.WaitGroup
			results [2]*importclient.Result
			errs    [2]error
		)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c := *e.client
				results[i], errs[i] = c.Apply(ctx, raw, "")
			}()
		}
		wg.Wait()
		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		assert.ElementsMatch(t, []int{201, 200}, []int{results[0].HTTPStatus, results[1].HTTPStatus})
		assert.Equal(t, results[0].ImportID, results[1].ImportID)
		assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_import_runs WHERE import_id = $1`, results[0].ImportID))
	})

	t.Run("bundle lama sesudah bundle baru", func(t *testing.T) {
		b := e2eBundle(importclient.GenOptions{Branches: 1, Users: 1})
		old := importclient.Encode(b)
		_, err := e.client.Apply(ctx, old, "")
		require.NoError(t, err)
		importclient.NextExport(b, time.Hour)
		b["branches"].([]any)[0].(map[string]any)["name"] = "Pusat Baru"
		_, err = e.client.Apply(ctx, importclient.Encode(b), "")
		require.NoError(t, err)

		_, err = e.client.Apply(ctx, old, "")
		assert.Equal(t, "IMPORT_STALE", importclient.Code(err), "%v", err)
	})
}

// ── F9.4 Jalan ulang, revert, complete ──────────────────────────────────────

func TestImportE2E_Lifecycle(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()

	t.Run("perubahan console di antara run dipertahankan", func(t *testing.T) {
		b := e2eBundle(importclient.GenOptions{Branches: 2, Users: 2})
		res, refs, err := e.client.Migrate(ctx, importclient.Encode(b))
		require.NoError(t, err)
		var branchID string
		for _, r := range refs {
			if r.EntityType == "branch" && r.ExternalRef == "b0" {
				branchID = r.PlatformID
			}
		}
		w := testSrv.PATCH("/api/v1/branches/"+branchID, map[string]any{"name": "Diubah Console"}, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())

		importclient.NextExport(b, time.Hour)
		branches := b["branches"].([]any)
		branches[0].(map[string]any)["name"] = "Dari Solution"
		branches[1].(map[string]any)["name"] = "Cabang 1 Baru"
		rerun := importclient.Encode(b)
		dry, err := e.client.DryRun(ctx, rerun)
		require.NoError(t, err)
		require.True(t, dry.Valid)
		plan := dry.Entries("branches")
		require.Len(t, plan, 2)
		assert.Equal(t, "keep_platform", plan[0].Action)
		assert.Equal(t, []string{"name"}, plan[0].Kept)
		assert.Equal(t, "update", plan[1].Action)

		applied, err := e.client.Apply(ctx, rerun, dry.PlanFingerprint)
		require.NoError(t, err)
		assert.Equal(t, res.ImportID, applied.ImportID)
		assert.Equal(t, dry.PlanFingerprint, applied.PlanFingerprint)
		var name string
		require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT name FROM branches WHERE id = $1`, branchID).Scan(&name))
		assert.Equal(t, "Diubah Console", name)
	})

	t.Run("revert lalu impor ulang", func(t *testing.T) {
		b := e2eBundle(importclient.GenOptions{Branches: 2, Roles: 1, Users: 3, Assignments: 3, PlanCode: "standard"})
		raw := importclient.Encode(b)
		first, _, err := e.client.Migrate(ctx, raw)
		require.NoError(t, err)

		_, err = e.client.Revert(ctx, first.ImportID)
		require.Error(t, err, "client solution tidak boleh revert")
		reverted, err := e.admin.Revert(ctx, first.ImportID)
		require.NoError(t, err)
		assert.Equal(t, "reverted", reverted.Status)
		assert.Equal(t, 1, reverted.RevertCounts["company_closed"])

		second, _, err := e.client.Migrate(ctx, raw)
		require.NoError(t, err)
		assert.NotEqual(t, first.CompanyID, second.CompanyID)
		email := bundleUser(b, 0)["email"].(string)
		w := testSrv.POST("/api/v1/auth/login", map[string]any{"email": email, "password": e2ePassword, "solution": e.s.code})
		assert.Equal(t, 200, w.Code, "owner yang dipakai kembali dapat login: %s", w.Body.String())
	})

	t.Run("complete lalu bundle berbeda", func(t *testing.T) {
		b := e2eBundle(importclient.GenOptions{Branches: 1, Users: 1})
		raw := importclient.Encode(b)
		res, _, err := e.client.Migrate(ctx, raw)
		require.NoError(t, err)
		_, err = e.client.Complete(ctx, res.ImportID)
		require.NoError(t, err)

		replay, err := e.client.Apply(ctx, raw, "")
		require.NoError(t, err)
		assert.True(t, replay.Replay)
		importclient.NextExport(b, time.Hour)
		_, err = e.client.Apply(ctx, importclient.Encode(b), "")
		assert.Equal(t, "IMPORT_ALREADY_COMPLETED", importclient.Code(err))
		_, err = e.admin.Revert(ctx, res.ImportID)
		assert.Equal(t, "IMPORT_ALREADY_COMPLETED", importclient.Code(err))
	})
}

// ── F9.5 Merge dengan webhook solution lain ─────────────────────────────────

func TestImportE2E_MergeWebhooks(t *testing.T) {
	e := newE2E(t)
	ctx := context.Background()

	// Company yang sudah memakai solution B (berlangganan, webhook tercatat).
	other := newSubFixture(t)
	mustSubscribe(t, other.companyID, other.basicPlan)
	existingBranch := mustCreateBranch(t, adminHeader(), other.companyID, "B00000")
	recv := newHookReceiver(t, 204)
	mustCreateWebhook(t, other.solutionID, recv.URL+"/hooks", "branch.created", "branch.updated", "company.updated",
		"company_member.added", "company_member.updated")
	d := testSrv.NewDispatcher()
	_, _, err := d.RunOnce(ctx) // kirim event persiapan lebih dulu
	require.NoError(t, err)
	seen := len(recv.all())

	b := e2eBundle(importclient.GenOptions{Branches: 3, Roles: 1, Users: 2, Assignments: 2})
	b["mode"], b["target_company_id"] = "merge", other.companyID
	res, refs, err := e.client.Migrate(ctx, importclient.Encode(b))
	require.NoError(t, err)
	matched := 0
	for _, r := range refs {
		if r.EntityType == "branch" && r.Origin == "matched" {
			matched++
			assert.Equal(t, existingBranch, r.PlatformID)
		}
	}
	assert.Equal(t, 1, matched, "B00000 ditautkan")

	_, _, err = d.RunOnce(ctx)
	require.NoError(t, err)
	got := recv.all()[seen:]
	types := map[string]int{}
	for _, h := range got {
		var body struct {
			Type string `json:"type"`
			Data struct {
				ID       string `json:"id"`
				Origin   string `json:"origin"`
				ImportID string `json:"import_id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(h.body, &body))
		types[body.Type]++
		assert.Equal(t, "import", body.Data.Origin, body.Type)
		assert.Equal(t, res.ImportID, body.Data.ImportID)
		assert.NotEqual(t, existingBranch, body.Data.ID, "cabang yang ditautkan tidak menghasilkan event")
	}
	assert.Equal(t, map[string]int{"branch.created": 2, "company_member.added": 2}, types,
		"solution B hanya menerima entitas yang benar-benar baru")
	t.Logf("F9.5 webhook solution lain: %v", fmt.Sprint(types))
}
