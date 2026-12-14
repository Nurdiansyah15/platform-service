package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

// ── Fixture ─────────────────────────────────────────────────────────────────

type importSolution struct {
	id, code string
	client   clientCredentials
	svc      map[string]string
}

func importPath(solutionID string) string { return "/api/v1/solutions/" + solutionID + "/imports" }

// newImportSolution — solution dengan katalog yang dipakai fixture impor (permission, scope warehouse,
// role sistem acme_admin, plan standard) dan client ber-scope org:import. Dinonaktifkan di akhir test.
func newImportSolution(t *testing.T) importSolution {
	t.Helper()
	s := importSolution{code: testhelper.UniqueCode("imp")}
	s.id = mustCreateSolution(t, s.code)
	t.Cleanup(func() {
		_, _ = testSrv.DB.ExecContext(context.Background(), `UPDATE solutions SET status = 'inactive' WHERE id = $1`, s.id)
	})
	s.client = mustCreateClient(t, s.id, "org:import", "catalog:sync", "roles:write")
	s.svc = testhelper.BearerHeader(mustServiceToken(t, s.client, ""))
	mustSync(t, s.id, s.svc, map[string]any{
		"version":     "v1",
		"scope_types": []any{map[string]any{"code": "warehouse", "name": "Gudang", "parent": "branch"}},
		"permissions": []any{
			map[string]any{"code": "sales.create", "name": "Buat penjualan"},
			map[string]any{"code": "item.view", "name": "Lihat barang"},
			map[string]any{"code": "stock.adjust", "name": "Sesuaikan stok", "allowed_scopes": []string{"warehouse"}},
			map[string]any{"code": "stock.view", "name": "Lihat stok"},
		},
	})
	mustSyncRoles(t, s.id, s.svc, roleCatalog("v1", systemRole("acme_admin", false, perm("item.view", "company"))))
	mustCreatePlan(t, s.id, "standard", nil)
	return s
}

// importBundle membaca fixture lalu membuat ref sumber, slug, dan identifier unik (DB dipakai bersama).
func importBundle(t *testing.T, name string, mutate func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(testhelper.ImportFixture(t, name), &m))
	sfx := uuid.NewString()[:8]
	m["source"].(map[string]any)["instance"] = "inst-" + sfx
	company := m["company"].(map[string]any)
	if slug, ok := company["slug"].(string); ok {
		company["slug"] = slug + "-" + sfx
	}
	for _, raw := range m["users"].([]any) {
		u := raw.(map[string]any)
		if e, ok := u["email"].(string); ok {
			u["email"] = strings.Replace(e, "@", "."+sfx+"@", 1)
		}
		if n, ok := u["username"].(string); ok {
			u["username"] = n + "." + sfx
		}
		if _, ok := u["phone"].(string); ok {
			u["phone"] = fmt.Sprintf("+62812%08d", rand.IntN(100_000_000))
		}
	}
	if mutate != nil {
		mutate(m)
	}
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	return raw
}

func bundleUser(m map[string]any, i int) map[string]any {
	return m["users"].([]any)[i].(map[string]any)
}

type importResult struct {
	ImportID  string                    `json:"import_id"`
	Status    string                    `json:"status"`
	CompanyID string                    `json:"company_id"`
	Run       int                       `json:"run"`
	Replay    bool                      `json:"replay"`
	Counts    map[string]map[string]int `json:"counts"`
	Warnings  []struct {
		Path string `json:"path"`
		Code string `json:"code"`
	} `json:"warnings"`
	Refs struct {
		Company  map[string]string `json:"company"`
		Branches map[string]string `json:"branches"`
		Roles    map[string]string `json:"roles"`
		Users    map[string]string `json:"users"`
	} `json:"refs"`
}

func mustImport(t *testing.T, s importSolution, raw []byte, want int) importResult {
	t.Helper()
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, want, w.Code, w.Body.String())
	var got importResult
	testhelper.DecodeBody(t, w, &got)
	return got
}

type importFieldErr struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

func importErrors(t *testing.T, body []byte) (string, []importFieldErr) {
	t.Helper()
	var resp struct {
		ErrorCode string          `json:"error_code"`
		Errors    json.RawMessage `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(body, &resp))
	var errs []importFieldErr
	_ = json.Unmarshal(resp.Errors, &errs)
	return resp.ErrorCode, errs
}

// ── Apply ───────────────────────────────────────────────────────────────────

func TestImport_Apply_Unauthenticated(t *testing.T) {
	w := testSrv.POSTRaw(importPath(uuid.NewString()), []byte(`{}`))
	assert.Equal(t, 401, w.Code)
}

func TestImport_Apply_Forbidden(t *testing.T) {
	s := newImportSolution(t)
	raw := importBundle(t, "valid/minimal.json", nil)

	// User biasa (bukan platform admin).
	assert.Equal(t, 403, testSrv.POSTRaw(importPath(s.id), raw, userHeader()).Code)
	// Client tanpa org:import.
	noScope := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, s.id, "catalog:sync"), ""))
	assert.Equal(t, 403, testSrv.POSTRaw(importPath(s.id), raw, noScope).Code)
	// Client solution lain.
	other := newImportSolution(t)
	assert.Equal(t, 403, testSrv.POSTRaw(importPath(s.id), raw, other.svc).Code)
	// existing_accounts: activate hanya platform admin.
	activate := importBundle(t, "valid/minimal.json", func(m map[string]any) { m["existing_accounts"] = "activate" })
	w := testSrv.POSTRaw(importPath(s.id), activate, s.svc)
	assert.Equal(t, 403, w.Code, w.Body.String())

	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

func TestImport_Apply_NotFound(t *testing.T) {
	w := testSrv.POSTRaw(importPath(uuid.NewString()), importBundle(t, "valid/minimal.json", nil), adminHeader())
	assert.Equal(t, 404, w.Code, w.Body.String())
}

func TestImport_Apply_InvalidPayload(t *testing.T) {
	s := newImportSolution(t)
	for _, c := range testhelper.ImportManifest(t).Invalid {
		t.Run(c.File, func(t *testing.T) {
			w := testSrv.POSTRaw(importPath(s.id), testhelper.ImportFixture(t, c.File), s.svc)
			require.Equal(t, 422, w.Code, w.Body.String())
			code, errs := importErrors(t, w.Body.Bytes())
			if c.Code == "IMPORT_SCHEMA_UNSUPPORTED" {
				assert.Equal(t, "IMPORT_SCHEMA_UNSUPPORTED", code)
				return
			}
			assert.Equal(t, "IMPORT_INVALID", code)
			assert.Contains(t, errs, importFieldErr{Path: c.Path, Code: c.Code})
		})
	}
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

func TestImport_Apply_Malformed(t *testing.T) {
	s := newImportSolution(t)
	w := testSrv.POSTRaw(importPath(s.id), []byte(`{"schema_version": "1",`), s.svc)
	assert.Equal(t, 400, w.Code, w.Body.String())
}

func TestImport_Apply_TooLarge(t *testing.T) {
	s := newImportSolution(t)
	raw := append([]byte(`{"pad":"`), bytes.Repeat([]byte("a"), 10<<20)...)
	raw = append(raw, []byte(`"}`)...)
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, 413, w.Code, w.Body.String())
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_TOO_LARGE", code)
}

// Galat tahap platform dikumpulkan sekaligus; tidak ada yang ditulis.
func TestImport_Apply_PlatformChecks(t *testing.T) {
	s := newImportSolution(t)
	setGate(t, s.id, "subscription")
	taken := testhelper.UniqueCode("taken")
	mustCreateCompanyWithSlug(t, taken)
	raw := importBundle(t, "valid/full.json", func(m map[string]any) {
		m["company"].(map[string]any)["slug"] = taken
		role := m["roles"].([]any)[0].(map[string]any)
		role["permissions"] = []any{
			map[string]any{"code": "nope.unknown", "scope_type": "company"},
			map[string]any{"code": "stock.adjust", "scope_type": "branch"},
		}
		m["assignments"].([]any)[0].(map[string]any)["role"] = map[string]any{"system_code": "tidak_ada"}
		m["subscription"] = nil
	})
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	code, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_INVALID", code)
	assert.Equal(t, []importFieldErr{
		{Path: "assignments[0].role.system_code", Code: "ROLE_FOREIGN"},
		{Path: "company.slug", Code: "SLUG_TAKEN"},
		{Path: "roles[0].permissions[0]", Code: "PERMISSION_UNKNOWN"},
		{Path: "roles[0].permissions[1]", Code: "SCOPE_NOT_ALLOWED"},
		{Path: "subscription", Code: "SUBSCRIPTION_REQUIRED"},
	}, errs)
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))

	plan := importBundle(t, "valid/full.json", func(m map[string]any) {
		m["subscription"].(map[string]any)["plan_code"] = "premium"
	})
	w = testSrv.POSTRaw(importPath(s.id), plan, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs = importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "subscription.plan_code", Code: "PLAN_UNKNOWN"}}, errs)

	cycle := importBundle(t, "valid/full.json", func(m map[string]any) {
		m["subscription"].(map[string]any)["cycle"] = "yearly"
	})
	w = testSrv.POSTRaw(importPath(s.id), cycle, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs = importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "subscription.cycle", Code: "CYCLE_UNKNOWN"}}, errs)
}

func mustCreateCompanyWithSlug(t *testing.T, slug string) string {
	t.Helper()
	w := testSrv.POST("/api/v1/companies", map[string]any{"name": "Pemilik Slug", "slug": slug}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got struct {
		ID string `json:"id"`
	}
	testhelper.DecodeBody(t, w, &got)
	return got.ID
}

// Galat saat menulis (scope role sistem tidak lengkap, hanya diketahui setelah role dimuat) membatalkan
// seluruh impor: company, cabang, role, user, dan catatan impor tidak tersisa.
func TestImport_Apply_Atomic(t *testing.T) {
	s := newImportSolution(t)
	mustSyncRoles(t, s.id, s.svc, roleCatalog("v2", systemRole("acme_admin", false, perm("sales.create", "branch"))))
	var slug, email string
	raw := importBundle(t, "valid/full.json", func(m map[string]any) {
		slug = m["company"].(map[string]any)["slug"].(string)
		email = bundleUser(m, 0)["email"].(string)
	})
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "assignments[0].scope_values", Code: "SCOPE_VALUES_INCOMPLETE"}}, errs)

	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM companies WHERE slug = $1`, slug))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM users WHERE email = $1`, email))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE solution_id = $1`, s.id))
}

func TestImport_Apply_Success(t *testing.T) {
	s := newImportSolution(t)
	setGate(t, s.id, "subscription")
	var slug, budi string
	raw := importBundle(t, "valid/full.json", func(m map[string]any) {
		slug = m["company"].(map[string]any)["slug"].(string)
		budi = bundleUser(m, 0)["email"].(string)
	})
	got := mustImport(t, s, raw, 201)

	assert.Equal(t, "applied", got.Status)
	assert.Equal(t, 1, got.Run)
	assert.False(t, got.Replay)
	assert.Equal(t, got.CompanyID, got.Refs.Company["12"])
	assert.Len(t, got.Refs.Branches, 3)
	assert.Len(t, got.Refs.Roles, 3)
	assert.Len(t, got.Refs.Users, 5)
	assert.Equal(t, map[string]int{"created": 3}, got.Counts["branches"])
	assert.Equal(t, map[string]int{"created": 5, "linked": 0}, got.Counts["users"])
	assert.Equal(t, map[string]int{"created": 4}, got.Counts["assignments"])
	require.Len(t, got.Warnings, 1, "active_branches diabaikan: solution tidak membatasi cabang")
	assert.Equal(t, "active_branches", got.Warnings[0].Path)
	assert.Equal(t, "IMPORT_FIELD_IGNORED", got.Warnings[0].Code)

	db := testSrv.DB
	ctx := context.Background()
	var gotSlug, timezone string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT slug, timezone FROM companies WHERE id = $1`, got.CompanyID).Scan(&gotSlug, &timezone))
	assert.Equal(t, slug, gotSlug)
	assert.Equal(t, "Asia/Jakarta", timezone)
	assert.Equal(t, 3, countRows(t, `SELECT COUNT(*) FROM branches WHERE company_id = $1`, got.CompanyID))
	assert.Equal(t, 3, countRows(t, `SELECT COUNT(*) FROM roles WHERE company_id = $1`, got.CompanyID))
	assert.Equal(t, 2, countRows(t, `SELECT COUNT(*) FROM role_permissions WHERE role_id = $1`, got.Refs.Roles["8"]))

	statuses := map[string]string{}
	for ref, id := range got.Refs.Users {
		var st string
		require.NoError(t, db.QueryRowContext(ctx, `SELECT status FROM company_members WHERE company_id = $1 AND user_id = $2`,
			got.CompanyID, id).Scan(&st))
		statuses[ref] = st
	}
	assert.Equal(t, map[string]string{"101": "active", "102": "active", "103": "suspended", "104": "invited", "105": "inactive"}, statuses)

	// Owner memegang company_admin; penugasan bundle dengan nilai scope cabang & custom.
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM user_role_assignments ura JOIN roles r ON r.id = ura.role_id
		WHERE ura.company_id = $1 AND ura.user_id = $2 AND r.code = 'company_admin'`, got.CompanyID, got.Refs.Users["101"]))
	assert.Equal(t, 2, countRows(t, `SELECT COUNT(*) FROM user_role_assignments WHERE role_id = $1`, got.Refs.Roles["7"]))
	var scopes string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT scope_values::text FROM user_role_assignments WHERE role_id = $1`,
		got.Refs.Roles["8"]).Scan(&scopes))
	assert.JSONEq(t, `{"branch":"`+got.Refs.Branches["31"]+`","warehouse":"WH-1"}`, scopes)

	// Langganan dengan periode dari bundle.
	var start, status string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT to_char(current_period_start AT TIME ZONE 'UTC', 'YYYY-MM-DD'), status
		FROM subscriptions WHERE company_id = $1 AND solution_id = $2`, got.CompanyID, s.id).Scan(&start, &status))
	assert.Equal(t, "2026-12-01", start)
	assert.Equal(t, "active", status)

	// Pemetaan ref, satu run, event dengan origin, satu ringkasan.
	assert.Equal(t, 1+3+3+5+4, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1`, got.ImportID))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_import_runs WHERE import_id = $1`, got.ImportID))
	assert.Equal(t, 1, countEvents(t, "company.imported", got.CompanyID))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'company.imported' AND target_id = $1`, got.CompanyID))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND NOT (payload ? 'origin')`, got.CompanyID),
		"semua event impor membawa origin")
	assert.Equal(t, 3, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND event_type = 'branch.created'
		AND payload->>'origin' = 'import' AND payload->>'import_id' = $2`, got.CompanyID, got.ImportID))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM user_password_history WHERE user_id = $1`, got.Refs.Users["101"]),
		"hash impor bukan perubahan password")

	// User hasil impor login dengan password aslinya ($2y$).
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"email": budi, "password": "Rahasia-Impor-1", "solution": s.code})
	assert.Equal(t, 200, w.Code, w.Body.String())
}

// Hash Argon2id (format PHC dari HR / PHP) diterima apa adanya: user login dengan password aslinya, dan
// ganti password berikutnya menyimpan bcrypt.
func TestImport_Apply_Argon2idPassword(t *testing.T) {
	s := newImportSolution(t)
	raw := importBundle(t, "valid/argon2id.json", nil)
	var b struct {
		Users []struct {
			Email    string `json:"email"`
			Password struct {
				Hash string `json:"hash"`
			} `json:"password"`
		} `json:"users"`
	}
	require.NoError(t, json.Unmarshal(raw, &b))
	email := b.Users[0].Email
	got := mustImport(t, s, raw, 201)

	var stored string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT password_hash FROM users WHERE id = $1`,
		got.Refs.Users["1"]).Scan(&stored))
	assert.Equal(t, b.Users[0].Password.Hash, stored, "hash disimpan apa adanya")

	w := testSrv.POST("/api/v1/auth/login", map[string]any{"email": email, "password": "Rahasia-Impor-5", "solution": s.code})
	assert.Equal(t, 401, w.Code, w.Body.String())
	w = testSrv.POST("/api/v1/auth/login", map[string]any{"email": email, "password": "Rahasia-Impor-4", "solution": s.code})
	require.Equal(t, 200, w.Code, w.Body.String())
	tok := decodeTokens(w.Body.Bytes())

	h := testhelper.BearerHeader(tok.AccessToken)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/users/me",
		map[string]any{"password": "PasswordBaru-Argon-1", "current_password": "Rahasia-Impor-4"}, h).Code)
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT password_hash FROM users WHERE id = $1`,
		got.Refs.Users["1"]).Scan(&stored))
	assert.True(t, strings.HasPrefix(stored, "$2"), "password baru disimpan bcrypt")
	w = testSrv.POST("/api/v1/auth/login", map[string]any{"email": email, "password": "PasswordBaru-Argon-1", "solution": s.code})
	assert.Equal(t, 200, w.Code, w.Body.String())
}

// Bundle identik = replay: hasil tersimpan, tanpa tulis maupun event.
func TestImport_Apply_Replay(t *testing.T) {
	s := newImportSolution(t)
	raw := importBundle(t, "valid/minimal.json", nil)
	first := mustImport(t, s, raw, 201)
	events := countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1`, first.CompanyID)

	again := mustImport(t, s, raw, 200)
	assert.True(t, again.Replay)
	assert.Equal(t, first.ImportID, again.ImportID)
	assert.Equal(t, first.Refs, again.Refs)
	assert.Equal(t, first.Counts, again.Counts)
	assert.Equal(t, events, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1`, first.CompanyID))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_import_runs WHERE import_id = $1`, first.ImportID))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

// ── Jalan ulang ─────────────────────────────────────────────────────────────

// nextRun memajukan exported_at satu jam, menerapkan mutate pada bundle (kumulatif), lalu menyusunnya.
func nextRun(t *testing.T, m map[string]any, mutate func(m map[string]any)) []byte {
	t.Helper()
	src := m["source"].(map[string]any)
	at, err := time.Parse(time.RFC3339, src["exported_at"].(string))
	require.NoError(t, err)
	src["exported_at"] = at.Add(time.Hour).Format(time.RFC3339)
	if mutate != nil {
		mutate(m)
	}
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	return raw
}

func fullBundle(t *testing.T) (map[string]any, []byte) {
	t.Helper()
	var m map[string]any
	raw := importBundle(t, "valid/full.json", func(b map[string]any) { m = b })
	return m, raw
}

// companyFootprint — jumlah baris yang ditulis impor untuk satu company.
func companyFootprint(t *testing.T, companyID, importID string) map[string]int {
	t.Helper()
	return map[string]int{
		"branches":    countRows(t, `SELECT COUNT(*) FROM branches WHERE company_id = $1`, companyID),
		"roles":       countRows(t, `SELECT COUNT(*) FROM roles WHERE company_id = $1`, companyID),
		"members":     countRows(t, `SELECT COUNT(*) FROM company_members WHERE company_id = $1`, companyID),
		"assignments": countRows(t, `SELECT COUNT(*) FROM user_role_assignments WHERE company_id = $1`, companyID),
		"events":      countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1`, companyID),
		"audit":       countRows(t, `SELECT COUNT(*) FROM audit_logs WHERE company_id = $1 OR target_id = $1::text`, companyID),
		"refs":        countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1`, importID),
		"runs":        countRows(t, `SELECT COUNT(*) FROM solution_import_runs WHERE import_id = $1`, importID),
	}
}

type importWarning = struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

// Bundle yang sama tiga kali: data, event, dan audit identik dengan sesudah run pertama (ID2).
func TestImport_Apply_SameBundleThreeTimes(t *testing.T) {
	s := newImportSolution(t)
	_, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	after := companyFootprint(t, first.CompanyID, first.ImportID)

	for range 2 {
		again := mustImport(t, s, raw, 200)
		assert.True(t, again.Replay)
		assert.Equal(t, first.Refs, again.Refs)
	}
	assert.Equal(t, after, companyFootprint(t, first.CompanyID, first.ImportID))
}

// Bundle yang hanya berbeda exported_at: run baru dicatat, tanpa tulis maupun event (ID8).
func TestImport_Apply_RerunUnchanged_NoEvents(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	before := companyFootprint(t, first.CompanyID, first.ImportID)

	got := mustImport(t, s, nextRun(t, m, nil), 200)
	assert.False(t, got.Replay)
	assert.Equal(t, 2, got.Run)
	assert.Equal(t, first.Refs, got.Refs)
	assert.Equal(t, map[string]int{"updated": 0, "unchanged": 1}, got.Counts["company"])
	assert.Equal(t, map[string]int{"created": 0, "updated": 0, "unchanged": 3, "missing_kept": 0}, got.Counts["branches"])
	assert.Equal(t, map[string]int{"created": 0, "linked": 0, "updated": 0, "unchanged": 5, "missing_kept": 0}, got.Counts["users"])
	assert.Equal(t, map[string]int{"created": 0, "removed": 0, "unchanged": 4}, got.Counts["assignments"])

	after := companyFootprint(t, first.CompanyID, first.ImportID)
	before["runs"]++
	assert.Equal(t, before, after, "hanya run yang bertambah")
}

// Client timeout setelah server commit lalu mengirim ulang bundle yang sama: tidak ada data dobel (R2).
func TestImport_Apply_RetryAfterTimeout_NoDuplicate(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)

	changed := nextRun(t, m, func(m map[string]any) {
		m["branches"] = append(m["branches"].([]any), map[string]any{"ref": "34", "code": "B34", "name": "Cabang Baru", "status": "active", "timezone": nil})
	})
	second := mustImport(t, s, changed, 200)
	assert.Equal(t, 1, second.Counts["branches"]["created"])
	retry := mustImport(t, s, changed, 200)
	assert.True(t, retry.Replay)
	assert.Equal(t, second.Refs, retry.Refs)
	assert.Equal(t, 4, countRows(t, `SELECT COUNT(*) FROM branches WHERE company_id = $1`, first.CompanyID))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

// Dua request bersamaan untuk company yang sama: satu membuat, satu replay; tidak ada data dobel (R3).
func TestImport_Apply_ConcurrentSameCompany(t *testing.T) {
	s := newImportSolution(t)
	_, raw := fullBundle(t)

	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = testSrv.POSTRaw(importPath(s.id), raw, s.svc).Code
		}()
	}
	wg.Wait()
	assert.ElementsMatch(t, []int{201, 200}, codes)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
	assert.Equal(t, 1+3+3+5+4, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE solution_id = $1`, s.id))
}

// Ref yang sama dari instance sumber lain adalah entitas lain (R4); di instance yang sama, ref yang sudah
// dipetakan ke company lain tidak pernah menjadi baris kedua (ID1).
func TestImport_Apply_RefsScopedByInstance(t *testing.T) {
	s := newImportSolution(t)
	a := mustImport(t, s, importBundle(t, "valid/full.json", nil), 201)
	b := mustImport(t, s, importBundle(t, "valid/full.json", nil), 201)
	assert.NotEqual(t, a.CompanyID, b.CompanyID)
	assert.NotEqual(t, a.Refs.Branches["31"], b.Refs.Branches["31"])

	var instance string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT source_instance FROM solution_imports WHERE id = $1`, a.ImportID).Scan(&instance))
	other := importBundle(t, "valid/full.json", func(m map[string]any) {
		m["source"].(map[string]any)["instance"] = instance
		m["company"].(map[string]any)["ref"] = "13"
	})
	w := testSrv.POSTRaw(importPath(s.id), other, s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	assert.Equal(t, 2, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

// Ref yang sama dengan identitas lain (id lokal dipakai ulang di sumber) ditolak seluruhnya (R5).
func TestImport_Apply_RefReused_Rejected(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	before := companyFootprint(t, first.CompanyID, first.ImportID)

	w := testSrv.POSTRaw(importPath(s.id), nextRun(t, m, func(m map[string]any) {
		m["branches"].([]any)[0].(map[string]any)["code"] = "B99"
		m["roles"].([]any)[1].(map[string]any)["code"] = "lain"
		bundleUser(m, 0)["email"] = testhelper.UniqueEmail("lain")
	}), s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{
		{Path: "branches[0].code", Code: "REF_IDENTITY_CHANGED"},
		{Path: "roles[1].code", Code: "REF_IDENTITY_CHANGED"},
		{Path: "users[0]", Code: "REF_IDENTITY_CHANGED"},
	}, errs)
	assert.Equal(t, before, companyFootprint(t, first.CompanyID, first.ImportID))
}

// Field yang diubah di platform sesudah run sebelumnya tidak ditimpa; field lain tetap disamakan (R7).
func TestImport_Apply_PlatformEditKept(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	ctx := context.Background()
	_, err := testSrv.DB.ExecContext(ctx, `UPDATE branches SET name = 'Diubah Admin' WHERE id = $1`, first.Refs.Branches["31"])
	require.NoError(t, err)

	got := mustImport(t, s, nextRun(t, m, func(m map[string]any) {
		m["company"].(map[string]any)["name"] = "Toko Maju Jaya"
		branches := m["branches"].([]any)
		branches[0].(map[string]any)["name"] = "Pusat Baru"
		branches[1].(map[string]any)["name"] = "Bandung Kota"
		branches[1].(map[string]any)["timezone"] = "Asia/Makassar"
		role := m["roles"].([]any)[0].(map[string]any)
		role["description"] = "Kasir toko"
		role["permissions"] = []any{map[string]any{"code": "sales.create", "scope_type": "branch"}}
	}), 200)

	assert.Equal(t, map[string]int{"updated": 1, "unchanged": 0}, got.Counts["company"])
	assert.Equal(t, map[string]int{"created": 0, "updated": 1, "unchanged": 2, "missing_kept": 0}, got.Counts["branches"])
	assert.Equal(t, 1, got.Counts["roles"]["updated"])
	assert.Contains(t, got.Warnings, importWarning{Path: "branches[0].name", Code: "IMPORT_PLATFORM_CHANGED_KEPT"})

	var company, pusat, bandung, tz string
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT name FROM companies WHERE id = $1`, first.CompanyID).Scan(&company))
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT name FROM branches WHERE id = $1`, first.Refs.Branches["31"]).Scan(&pusat))
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT name, timezone FROM branches WHERE id = $1`, first.Refs.Branches["32"]).Scan(&bandung, &tz))
	assert.Equal(t, "Toko Maju Jaya", company)
	assert.Equal(t, "Diubah Admin", pusat, "nilai platform menang")
	assert.Equal(t, "Bandung Kota", bandung)
	assert.Equal(t, "Asia/Makassar", tz)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM role_permissions WHERE role_id = $1`, first.Refs.Roles["7"]))

	// Event hanya untuk perubahan nyata, ber-origin; satu ringkasan per run yang mengubah data.
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND event_type = 'branch.updated'
		AND payload->>'origin' = 'import'`, first.CompanyID))
	assert.Equal(t, 1, countEvents(t, "company.updated", first.CompanyID))
	assert.Equal(t, 2, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND event_type = 'role.permissions_changed'
		AND payload->>'origin' = 'import' AND payload->>'id' = $2`, first.CompanyID, first.Refs.Roles["7"]),
		"satu saat dibuat, satu saat disamakan")
	assert.Equal(t, 2, countEvents(t, "company.imported", first.CompanyID))

	// Run berikutnya dengan nilai yang sama tidak menulis lagi; peringatan tetap muncul.
	again := mustImport(t, s, nextRun(t, m, nil), 200)
	assert.Equal(t, 0, again.Counts["branches"]["updated"])
	assert.Contains(t, again.Warnings, importWarning{Path: "branches[0].name", Code: "IMPORT_PLATFORM_CHANGED_KEPT"})
	assert.Equal(t, 2, countEvents(t, "company.imported", first.CompanyID))
}

// Bundle lebih tua dari run terakhir ditolak; data tidak mundur (R8).
func TestImport_Apply_StaleBundle(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	mustImport(t, s, raw, 201)

	m["company"].(map[string]any)["name"] = "Nama Lama"
	m["source"].(map[string]any)["exported_at"] = "2020-01-01T00:00:00Z"
	stale, err := json.Marshal(m)
	require.NoError(t, err)
	w := testSrv.POSTRaw(importPath(s.id), stale, s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_STALE", code)
}

// Cabang, role, dan user yang hilang dari bundle tidak dihapus (ID5).
func TestImport_Apply_EntityMissingKept(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)

	got := mustImport(t, s, nextRun(t, m, func(m map[string]any) {
		m["branches"] = m["branches"].([]any)[:2]
		m["roles"] = m["roles"].([]any)[:2]
		m["users"] = m["users"].([]any)[:4]
	}), 200)
	assert.Equal(t, 1, got.Counts["branches"]["missing_kept"])
	assert.Equal(t, 1, got.Counts["roles"]["missing_kept"])
	assert.Equal(t, 1, got.Counts["users"]["missing_kept"])
	for _, key := range []string{"branches", "roles", "users"} {
		assert.Contains(t, got.Warnings, importWarning{Path: key, Code: "IMPORT_ENTITY_MISSING_KEPT"})
	}
	assert.Equal(t, 3, countRows(t, `SELECT COUNT(*) FROM branches WHERE company_id = $1 AND deleted_at IS NULL`, first.CompanyID))
	assert.Equal(t, 3, countRows(t, `SELECT COUNT(*) FROM roles WHERE company_id = $1 AND deleted_at IS NULL`, first.CompanyID))
	assert.Equal(t, first.Refs.Users, got.Refs.Users, "pemetaan dipertahankan")
}

// Penugasan milik impor disamakan penuh; penugasan dari platform (company_admin owner) tidak disentuh.
func TestImport_Apply_AssignmentsConverge(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	sari, budi := first.Refs.Users["102"], first.Refs.Users["101"]

	got := mustImport(t, s, nextRun(t, m, func(m map[string]any) {
		as := m["assignments"].([]any)
		as = append(as[:2], as[3:]...) // Sari tidak lagi kasir di Bandung
		as = append(as, map[string]any{"user_ref": "101", "role": map[string]any{"ref": "7"},
			"scope_values": map[string]any{"branch": map[string]any{"ref": "31"}}})
		m["assignments"] = as
	}), 200)
	assert.Equal(t, map[string]int{"created": 1, "removed": 1, "unchanged": 3}, got.Counts["assignments"])

	kasir := first.Refs.Roles["7"]
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM user_role_assignments WHERE user_id = $1 AND role_id = $2
		AND scope_values->>'branch' = $3`, sari, kasir, first.Refs.Branches["32"]))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM user_role_assignments WHERE user_id = $1 AND role_id = $2`, budi, kasir))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM user_role_assignments ura JOIN roles r ON r.id = ura.role_id
		WHERE ura.company_id = $1 AND ura.user_id = $2 AND r.code = 'company_admin'`, first.CompanyID, budi))
	assert.Equal(t, 4, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1 AND entity_type = 'assignment'`, first.ImportID))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND event_type = 'role_assignment.deleted'
		AND payload->>'origin' = 'import'`, first.CompanyID))
}

// Entitas yang dihapus / ditutup di platform tidak dihidupkan kembali (R17).
func TestImport_Apply_PlatformGone(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	ctx := context.Background()
	_, err := testSrv.DB.ExecContext(ctx, `UPDATE branches SET deleted_at = now() WHERE id = $1`, first.Refs.Branches["32"])
	require.NoError(t, err)

	// Penugasan baru ke cabang yang sudah dihapus ditolak.
	w := testSrv.POSTRaw(importPath(s.id), nextRun(t, m, func(m map[string]any) {
		m["assignments"] = append(m["assignments"].([]any), map[string]any{"user_ref": "101", "role": map[string]any{"ref": "7"},
			"scope_values": map[string]any{"branch": map[string]any{"ref": "32"}}})
	}), s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "assignments[4].scope_values.branch", Code: "REF_PLATFORM_GONE"}}, errs)

	// Tanpa rujukan baru: diterima dengan peringatan, cabang tetap terhapus.
	got := mustImport(t, s, nextRun(t, m, func(m map[string]any) {
		m["assignments"] = m["assignments"].([]any)[:4]
		m["branches"].([]any)[1].(map[string]any)["name"] = "Bandung Lagi"
	}), 200)
	assert.Contains(t, got.Warnings, importWarning{Path: "branches[1]", Code: "REF_PLATFORM_GONE"})
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM branches WHERE id = $1 AND deleted_at IS NOT NULL`, first.Refs.Branches["32"]))

	// Company yang ditutup ditolak.
	_, err = testSrv.DB.ExecContext(ctx, `UPDATE companies SET status = 'closed' WHERE id = $1`, first.CompanyID)
	require.NoError(t, err)
	w = testSrv.POSTRaw(importPath(s.id), nextRun(t, m, nil), s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs = importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "company", Code: "REF_PLATFORM_GONE"}}, errs)
}

// Status member disamakan lewat aturan transisi biasa; owner dapat dipindah dalam satu run.
func TestImport_Apply_MemberStatusSynced(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)

	got := mustImport(t, s, nextRun(t, m, func(m map[string]any) {
		m["owners"] = []any{"102"}
		bundleUser(m, 0)["member_status"] = "suspended" // Budi: owner lama
		bundleUser(m, 2)["member_status"] = "active"    // Andi: suspended → active
		bundleUser(m, 3)["member_status"] = "active"    // Dewi: invited → active butuh persetujuan
		bundleUser(m, 1)["name"] = "Sari Baru"          // akun tidak diubah
	}), 200)
	assert.Equal(t, 2, got.Counts["users"]["updated"])
	assert.Contains(t, got.Warnings, importWarning{Path: "users[3].member_status", Code: "IMPORT_FIELD_IGNORED"})
	assert.Contains(t, got.Warnings, importWarning{Path: "users[1].name", Code: "IMPORT_FIELD_IGNORED"})

	statuses := map[string]string{}
	for _, ref := range []string{"101", "102", "103", "104"} {
		var st string
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM company_members
			WHERE company_id = $1 AND user_id = $2`, first.CompanyID, first.Refs.Users[ref]).Scan(&st))
		statuses[ref] = st
	}
	assert.Equal(t, map[string]string{"101": "suspended", "102": "active", "103": "active", "104": "invited"}, statuses)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM user_role_assignments ura JOIN roles r ON r.id = ura.role_id
		WHERE ura.company_id = $1 AND ura.user_id = $2 AND r.code = 'company_admin'`, first.CompanyID, first.Refs.Users["102"]))
	var name string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name FROM users WHERE id = $1`, first.Refs.Users["102"]).Scan(&name))
	assert.Equal(t, "Sari", name)
}

// Jalan ulang tidak boleh meninggalkan company tanpa company_admin aktif (R23).
func TestImport_Apply_LastOwnerProtected(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	// Owner pengganti disuspend di platform: pemberian company_admin padanya tidak menghasilkan admin aktif.
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE company_members SET status = 'suspended'
		WHERE company_id = $1 AND user_id = $2`, first.CompanyID, first.Refs.Users["102"])
	require.NoError(t, err)

	w := testSrv.POSTRaw(importPath(s.id), nextRun(t, m, func(m map[string]any) {
		m["owners"] = []any{"102"}
		bundleUser(m, 0)["member_status"] = "suspended"
	}), s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "users[0].member_status", Code: "OWNER_NOT_ACTIVE"}}, errs)
	var st string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM company_members
		WHERE company_id = $1 AND user_id = $2`, first.CompanyID, first.Refs.Users["101"]).Scan(&st))
	assert.Equal(t, "active", st)
}

// Akun yang identifier-nya sudah ada tidak diubah dan masuk sebagai invited (K9); platform admin dengan
// existing_accounts = activate langsung active.
func TestImport_Apply_ExistingAccount(t *testing.T) {
	s := newImportSolution(t)
	email := testhelper.UniqueEmail("ada")
	existingID := mustCreateUser(t, email)
	raw := importBundle(t, "valid/full.json", func(m map[string]any) { bundleUser(m, 1)["email"] = email })
	got := mustImport(t, s, raw, 201)

	assert.Equal(t, existingID, got.Refs.Users["102"])
	assert.Equal(t, map[string]int{"created": 4, "linked": 1}, got.Counts["users"])
	assert.Contains(t, got.Warnings, struct {
		Path string `json:"path"`
		Code string `json:"code"`
	}{Path: "users[1]", Code: "IMPORT_USER_EXISTING_INVITED"})
	var status, name string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT m.status, u.name FROM company_members m
		JOIN users u ON u.id = m.user_id WHERE m.company_id = $1 AND m.user_id = $2`, got.CompanyID, existingID).Scan(&status, &name))
	assert.Equal(t, "invited", status)
	assert.Equal(t, "User "+email, name, "akun yang ada tidak diubah")
	assert.Equal(t, "origin=matched", "origin="+refOrigin(t, got.ImportID, existingID))

	other := testhelper.UniqueEmail("aktif")
	otherID := mustCreateUser(t, other)
	activate := importBundle(t, "valid/full.json", func(m map[string]any) {
		m["existing_accounts"] = "activate"
		bundleUser(m, 1)["email"] = other
	})
	w := testSrv.POSTRaw(importPath(s.id), activate, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var res importResult
	testhelper.DecodeBody(t, w, &res)
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM company_members
		WHERE company_id = $1 AND user_id = $2`, res.CompanyID, otherID).Scan(&status))
	assert.Equal(t, "active", status)
}

func refOrigin(t *testing.T, importID, platformID string) string {
	t.Helper()
	var origin string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT origin FROM external_refs WHERE import_id = $1 AND platform_id = $2`, importID, platformID).Scan(&origin))
	return origin
}

// Owner satu-satunya yang akunnya sudah ada akan menjadi invited: company tanpa admin aktif ditolak.
func TestImport_Apply_OwnerWouldBeInvited(t *testing.T) {
	s := newImportSolution(t)
	email := testhelper.UniqueEmail("owner")
	mustCreateUser(t, email)
	raw := importBundle(t, "valid/minimal.json", func(m map[string]any) { bundleUser(m, 0)["email"] = email })
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "owners", Code: "OWNER_NOT_ACTIVE"}}, errs)
}

// Slug tidak dikirim: diturunkan dari nama, diberi akhiran bila bentrok.
func TestImport_Apply_DerivedSlug(t *testing.T) {
	s := newImportSolution(t)
	name := "Toko Café " + uuid.NewString()[:8]
	base := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(name, "é", "e"), " ", "-"))
	mustCreateCompanyWithSlug(t, base)
	raw := importBundle(t, "valid/minimal.json", func(m map[string]any) {
		c := m["company"].(map[string]any)
		c["name"] = name
		c["slug"] = nil
	})
	got := mustImport(t, s, raw, 201)
	var slug string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT slug FROM companies WHERE id = $1`, got.CompanyID).Scan(&slug))
	assert.Equal(t, base+"-2", slug)
}

// ── Get ─────────────────────────────────────────────────────────────────────

func TestImport_Get(t *testing.T) {
	s := newImportSolution(t)
	created := mustImport(t, s, importBundle(t, "valid/minimal.json", nil), 201)
	path := importPath(s.id) + "/" + created.ImportID

	assert.Equal(t, 401, testSrv.GET(path).Code)
	assert.Equal(t, 403, testSrv.GET(path, userHeader()).Code)
	other := newImportSolution(t)
	assert.Equal(t, 404, testSrv.GET(importPath(other.id)+"/"+created.ImportID, other.svc).Code, "impor solution lain")
	assert.Equal(t, 404, testSrv.GET(importPath(s.id)+"/"+uuid.NewString(), s.svc).Code)

	for _, h := range []map[string]string{s.svc, adminHeader()} {
		w := testSrv.GET(path, h)
		require.Equal(t, 200, w.Code, w.Body.String())
		var got importResult
		testhelper.DecodeBody(t, w, &got)
		assert.Equal(t, created.Refs, got.Refs)
		assert.Equal(t, created.Counts, got.Counts)
		assert.False(t, got.Replay)
	}
}

// ── Schema ──────────────────────────────────────────────────────────────────

func TestImport_Schema(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET("/api/v1/import-schemas/1").Code)

	w := testSrv.GET("/api/v1/import-schemas/1", userHeader())
	require.Equal(t, 200, w.Code)
	assert.Equal(t, "application/schema+json", w.Header().Get("Content-Type"))
	var schema map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &schema))
	assert.Equal(t, "urn:platform-service:import-bundle:1", schema["$id"])

	w = testSrv.GET("/api/v1/import-schemas/2", userHeader())
	require.Equal(t, 422, w.Code)
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_SCHEMA_UNSUPPORTED", code)
}

// ── Dry run ─────────────────────────────────────────────────────────────────

func dryRunPath(solutionID string) string { return importPath(solutionID) + "/dry-run" }

type planEntry struct {
	Ref          string   `json:"ref"`
	Action       string   `json:"action"`
	PlatformID   *string  `json:"platform_id"`
	Fields       []string `json:"fields"`
	Kept         []string `json:"kept"`
	MemberStatus *string  `json:"member_status"`
}

type importPlan struct {
	Company      []planEntry `json:"company"`
	Branches     []planEntry `json:"branches"`
	Roles        []planEntry `json:"roles"`
	Users        []planEntry `json:"users"`
	Assignments  []planEntry `json:"assignments"`
	Subscription *struct {
		Action   string `json:"action"`
		PlanCode string `json:"plan_code"`
	} `json:"subscription"`
}

// withoutIDs — rencana tanpa id platform (id entitas baru hanya ada pada apply).
func (p importPlan) withoutIDs() importPlan {
	strip := func(in []planEntry) []planEntry {
		out := make([]planEntry, len(in))
		for i, e := range in {
			e.PlatformID = nil
			out[i] = e
		}
		return out
	}
	p.Company, p.Branches, p.Roles, p.Users, p.Assignments = strip(p.Company), strip(p.Branches), strip(p.Roles), strip(p.Users), strip(p.Assignments)
	return p
}

type dryRunResult struct {
	DryRun          bool                      `json:"dry_run"`
	Valid           bool                      `json:"valid"`
	Replay          bool                      `json:"replay"`
	ImportID        string                    `json:"import_id"`
	CompanyID       string                    `json:"company_id"`
	PlanFingerprint string                    `json:"plan_fingerprint"`
	Plan            importPlan                `json:"plan"`
	ErrorCode       string                    `json:"error_code"`
	Errors          []importFieldErr          `json:"errors"`
	Counts          map[string]map[string]int `json:"counts"`
	Warnings        []importWarning           `json:"warnings"`
	Refs            struct {
		Branches map[string]*string `json:"branches"`
		Users    map[string]*string `json:"users"`
	} `json:"refs"`
}

func mustDryRun(t *testing.T, s importSolution, raw []byte) dryRunResult {
	t.Helper()
	w := testSrv.POSTRaw(dryRunPath(s.id), raw, s.svc)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got dryRunResult
	testhelper.DecodeBody(t, w, &got)
	require.True(t, got.DryRun)
	return got
}

type appliedResult struct {
	PlanFingerprint string                    `json:"plan_fingerprint"`
	Plan            importPlan                `json:"plan"`
	Counts          map[string]map[string]int `json:"counts"`
	Warnings        []importWarning           `json:"warnings"`
}

func mustApplyPlan(t *testing.T, s importSolution, raw []byte, want int, expect string) appliedResult {
	t.Helper()
	path := importPath(s.id)
	if expect != "" {
		path += "?expect_plan_fingerprint=" + url.QueryEscape(expect)
	}
	w := testSrv.POSTRaw(path, raw, s.svc)
	require.Equal(t, want, w.Code, w.Body.String())
	var got appliedResult
	testhelper.DecodeBody(t, w, &got)
	return got
}

// assertSamePlan — rencana dry run identik dengan hasil apply sesudahnya.
func assertSamePlan(t *testing.T, dry dryRunResult, applied appliedResult) {
	t.Helper()
	assert.Equal(t, dry.PlanFingerprint, applied.PlanFingerprint)
	assert.Equal(t, dry.Plan.withoutIDs(), applied.Plan.withoutIDs())
	assert.Equal(t, dry.Counts, applied.Counts)
	assert.Equal(t, dry.Warnings, applied.Warnings)
}

func TestImport_DryRun_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.POSTRaw(dryRunPath(uuid.NewString()), []byte(`{}`)).Code)
}

func TestImport_DryRun_Forbidden(t *testing.T) {
	s := newImportSolution(t)
	raw := importBundle(t, "valid/minimal.json", nil)
	assert.Equal(t, 403, testSrv.POSTRaw(dryRunPath(s.id), raw, userHeader()).Code)
	other := newImportSolution(t)
	assert.Equal(t, 403, testSrv.POSTRaw(dryRunPath(s.id), raw, other.svc).Code)
	assert.Equal(t, 404, testSrv.POSTRaw(dryRunPath(uuid.NewString()), raw, adminHeader()).Code)
}

// Dry run tidak meninggalkan jejak apa pun: data, impor, run, ref, event, audit.
func TestImport_DryRun_NoSideEffects(t *testing.T) {
	s := newImportSolution(t)
	var slug, email string
	raw := importBundle(t, "valid/full.json", func(m map[string]any) {
		slug = m["company"].(map[string]any)["slug"].(string)
		email = bundleUser(m, 0)["email"].(string)
	})
	global := func() map[string]int {
		return map[string]int{
			"events":  countRows(t, `SELECT COUNT(*) FROM events`),
			"audit":   countRows(t, `SELECT COUNT(*) FROM audit_logs`),
			"imports": countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id),
			"runs":    countRows(t, `SELECT COUNT(*) FROM solution_import_runs`),
			"refs":    countRows(t, `SELECT COUNT(*) FROM external_refs WHERE solution_id = $1`, s.id),
		}
	}
	before := global()

	got := mustDryRun(t, s, raw)
	assert.True(t, got.Valid)
	assert.Empty(t, got.ImportID, "id dari transaksi yang di-rollback tidak dikembalikan")
	assert.Empty(t, got.CompanyID)
	assert.NotEmpty(t, got.PlanFingerprint)
	require.Len(t, got.Plan.Branches, 3)
	for _, e := range got.Plan.Branches {
		assert.Equal(t, "create", e.Action)
		assert.Nil(t, e.PlatformID)
	}
	assert.Contains(t, got.Refs.Branches, "31")
	assert.Nil(t, got.Refs.Branches["31"])
	assert.Equal(t, "create", got.Plan.Subscription.Action)

	assert.Equal(t, before, global())
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM companies WHERE slug = $1`, slug))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM users WHERE email = $1`, email))

	// Jalan ulang: dry run tidak mengubah company yang sudah diimpor.
	var m map[string]any
	first := mustImport(t, s, importBundle(t, "valid/full.json", func(b map[string]any) { m = b }), 201)
	footprint := companyFootprint(t, first.CompanyID, first.ImportID)
	dry := mustDryRun(t, s, nextRun(t, m, func(m map[string]any) {
		m["company"].(map[string]any)["name"] = "Nama Baru"
		m["assignments"] = m["assignments"].([]any)[:3]
	}))
	assert.Equal(t, first.ImportID, dry.ImportID)
	assert.Equal(t, []string{"name"}, dry.Plan.Company[0].Fields)
	assert.Equal(t, footprint, companyFootprint(t, first.CompanyID, first.ImportID))
	var name string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name FROM companies WHERE id = $1`, first.CompanyID).Scan(&name))
	assert.Equal(t, "Toko Maju", name)
}

// Rencana dry run identik dengan hasil apply sesudahnya: impor baru, jalan ulang, dan impor completed.
func TestImport_DryRun_MatchesApply(t *testing.T) {
	s := newImportSolution(t)
	existing := testhelper.UniqueEmail("ada")
	mustCreateUser(t, existing)
	var m map[string]any
	raw := importBundle(t, "valid/full.json", func(b map[string]any) {
		bundleUser(b, 1)["email"] = existing
		m = b
	})

	// Impor baru.
	dry := mustDryRun(t, s, raw)
	require.True(t, dry.Valid, "%+v", dry.Errors)
	assert.Equal(t, "link_existing", dry.Plan.Users[1].Action)
	assert.NotNil(t, dry.Plan.Users[1].PlatformID, "akun yang sudah ada memakai id aslinya")
	first := mustApplyPlan(t, s, raw, 201, "")
	assertSamePlan(t, dry, first)

	// Jalan ulang dengan perubahan bundle dan perubahan di platform.
	ctx := context.Background()
	var companyID, pusat string
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT company_id FROM solution_imports WHERE solution_id = $1`, s.id).Scan(&companyID))
	require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT id FROM branches WHERE company_id = $1 AND code = 'B31'`, companyID).Scan(&pusat))
	_, err := testSrv.DB.ExecContext(ctx, `UPDATE branches SET name = 'Diubah Admin' WHERE id = $1`, pusat)
	require.NoError(t, err)
	rerun := nextRun(t, m, func(m map[string]any) {
		branches := m["branches"].([]any)
		branches[0].(map[string]any)["name"] = "Pusat Baru"
		branches[1].(map[string]any)["status"] = "inactive"
		m["active_branches"] = []any{"31"}
		m["branches"] = append(branches[:2], map[string]any{"ref": "34", "code": "B34", "name": "Baru", "status": "active", "timezone": nil})
		as := m["assignments"].([]any)
		m["assignments"] = append(as[:2], as[3])
		bundleUser(m, 2)["member_status"] = "active"
	})
	dry = mustDryRun(t, s, rerun)
	require.True(t, dry.Valid, "%+v", dry.Errors)
	branchActions := map[string]string{}
	for _, e := range dry.Plan.Branches {
		branchActions[e.Ref] = e.Action
	}
	assert.Equal(t, map[string]string{"31": "keep_platform", "32": "update", "33": "missing_kept", "34": "create"}, branchActions)
	assert.Contains(t, dry.Plan.Assignments, planEntry{Ref: "102|r:7|branch=32", Action: "remove",
		PlatformID: dry.Plan.Assignments[0].PlatformID})
	second := mustApplyPlan(t, s, rerun, 200, dry.PlanFingerprint)
	assertSamePlan(t, dry, second)

	// Impor completed: bundle identik = replay, bundle berbeda = laporan galat.
	_, err = testSrv.DB.ExecContext(ctx, `UPDATE solution_imports SET status = 'completed', completed_at = now() WHERE solution_id = $1`, s.id)
	require.NoError(t, err)
	replay := mustDryRun(t, s, rerun)
	assert.True(t, replay.Valid)
	assert.True(t, replay.Replay)
	changed := nextRun(t, m, nil)
	done := mustDryRun(t, s, changed)
	assert.False(t, done.Valid)
	assert.Equal(t, "IMPORT_ALREADY_COMPLETED", done.ErrorCode)
	w := testSrv.POSTRaw(importPath(s.id), changed, s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_ALREADY_COMPLETED", code)
}

// Galat bundle dilaporkan dengan 200 valid = false; galat transport tetap 4xx.
func TestImport_DryRun_InvalidReturns200(t *testing.T) {
	s := newImportSolution(t)
	got := mustDryRun(t, s, testhelper.ImportFixture(t, "invalid/email_invalid.json"))
	assert.False(t, got.Valid)
	assert.Equal(t, "IMPORT_INVALID", got.ErrorCode)
	assert.NotEmpty(t, got.Errors)

	taken := testhelper.UniqueCode("taken")
	mustCreateCompanyWithSlug(t, taken)
	got = mustDryRun(t, s, importBundle(t, "valid/full.json", func(m map[string]any) {
		m["company"].(map[string]any)["slug"] = taken
	}))
	assert.False(t, got.Valid)
	assert.Equal(t, []importFieldErr{{Path: "company.slug", Code: "SLUG_TAKEN"}}, got.Errors)

	m, raw := fullBundle(t)
	mustImport(t, s, raw, 201)
	m["source"].(map[string]any)["exported_at"] = "2020-01-01T00:00:00Z"
	stale, err := json.Marshal(m)
	require.NoError(t, err)
	got = mustDryRun(t, s, stale)
	assert.False(t, got.Valid)
	assert.Equal(t, "IMPORT_STALE", got.ErrorCode)

	assert.Equal(t, 400, testSrv.POSTRaw(dryRunPath(s.id), []byte(`{"schema_version":`), s.svc).Code)
	assert.Equal(t, 422, testSrv.POSTRaw(dryRunPath(s.id), testhelper.ImportFixture(t, "invalid/schema_version_unsupported.json"), s.svc).Code)
}

// Keadaan platform berubah di antara dry run dan apply: apply dibatalkan dengan rencana baru (R16).
func TestImport_Apply_PlanChanged(t *testing.T) {
	s := newImportSolution(t)
	m, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)

	rerun := nextRun(t, m, func(m map[string]any) {
		m["branches"].([]any)[0].(map[string]any)["name"] = "Pusat Baru"
	})
	dry := mustDryRun(t, s, rerun)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE branches SET name = 'Diubah Admin' WHERE id = $1`, first.Refs.Branches["31"])
	require.NoError(t, err)

	w := testSrv.POSTRaw(importPath(s.id)+"?expect_plan_fingerprint="+url.QueryEscape(dry.PlanFingerprint), rerun, s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	var resp struct {
		ErrorCode string `json:"error_code"`
		Errors    struct {
			PlanFingerprint string     `json:"plan_fingerprint"`
			Plan            importPlan `json:"plan"`
		} `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "IMPORT_PLAN_CHANGED", resp.ErrorCode)
	assert.NotEqual(t, dry.PlanFingerprint, resp.Errors.PlanFingerprint)
	assert.Equal(t, "keep_platform", resp.Errors.Plan.Branches[0].Action)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_import_runs WHERE import_id = $1`, first.ImportID), "tidak ada yang diterapkan")

	// Dengan fingerprint terbaru, apply berjalan.
	applied := mustApplyPlan(t, s, rerun, 200, resp.Errors.PlanFingerprint)
	assert.Equal(t, resp.Errors.PlanFingerprint, applied.PlanFingerprint)
}

// ── Merge ───────────────────────────────────────────────────────────────────

type mergeTarget struct {
	companyID, branchID, memberID, memberEmail, otherEmail string
}

// newMergeTarget — company platform yang sudah berjalan: cabang B31, satu member active, dan satu akun
// yang belum menjadi member.
func newMergeTarget(t *testing.T) mergeTarget {
	t.Helper()
	m := mergeTarget{companyID: mustCreateCompany(t, adminHeader())}
	m.branchID = mustCreateBranch(t, adminHeader(), m.companyID, "B31")
	m.memberEmail, m.otherEmail = testhelper.UniqueEmail("member"), testhelper.UniqueEmail("lain")
	m.memberID = mustCreateUser(t, m.memberEmail)
	mustCreateUser(t, m.otherEmail)
	w := testSrv.POST(membersPath(m.companyID), map[string]any{"user_id": m.memberID, "status": "active"}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	return m
}

// mergeBundle — full.json ke company tujuan: Budi = member yang sudah ada, Sari = akun yang sudah ada.
func mergeBundle(t *testing.T, target mergeTarget, mutate func(m map[string]any)) (map[string]any, []byte) {
	t.Helper()
	var bundle map[string]any
	raw := importBundle(t, "valid/full.json", func(m map[string]any) {
		m["mode"] = "merge"
		m["target_company_id"] = target.companyID
		bundleUser(m, 0)["email"] = target.memberEmail
		bundleUser(m, 1)["email"] = target.otherEmail
		if mutate != nil {
			mutate(m)
		}
		bundle = m
	})
	return bundle, raw
}

func memberStatusOf(t *testing.T, companyID, userID string) string {
	t.Helper()
	var st string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT status FROM company_members WHERE company_id = $1 AND user_id = $2`, companyID, userID).Scan(&st))
	return st
}

// Merge ke company yang sudah berjalan: cabang dan member yang ada ditautkan tanpa diubah; event hanya
// untuk entitas yang benar-benar baru.
func TestImport_Merge_Success(t *testing.T) {
	s := newImportSolution(t)
	target := newMergeTarget(t)
	var companyName string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name FROM companies WHERE id = $1`, target.companyID).Scan(&companyName))
	_, raw := mergeBundle(t, target, nil)

	dry := mustDryRun(t, s, raw)
	require.True(t, dry.Valid, "%+v", dry.Errors)
	assert.Equal(t, target.companyID, dry.CompanyID, "company tujuan sudah ada")
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, 201, w.Code, w.Body.String())
	var got importResult
	var applied appliedResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &struct {
		Data *importResult `json:"data"`
	}{&got}))
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &struct {
		Data *appliedResult `json:"data"`
	}{&applied}))
	assertSamePlan(t, dry, applied)

	assert.Equal(t, target.companyID, got.CompanyID)
	assert.Equal(t, map[string]int{"created": 2, "matched": 1}, got.Counts["branches"])
	assert.Equal(t, map[string]int{"created": 3, "linked": 2}, got.Counts["users"])
	assert.Equal(t, target.branchID, got.Refs.Branches["31"])
	assert.Equal(t, target.memberID, got.Refs.Users["101"])
	for _, w := range []importWarning{
		{Path: "company", Code: "IMPORT_FIELD_IGNORED"},
		{Path: "owners", Code: "IMPORT_FIELD_IGNORED"},
		{Path: "branches[0]", Code: "IMPORT_BRANCH_MATCHED"},
		{Path: "users[1]", Code: "IMPORT_USER_EXISTING_INVITED"},
	} {
		assert.Contains(t, got.Warnings, w)
	}

	// Company, cabang, dan member yang ada tidak berubah; akun yang ada masuk sebagai invited.
	var name, branchName string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name FROM companies WHERE id = $1`, target.companyID).Scan(&name))
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name FROM branches WHERE id = $1`, target.branchID).Scan(&branchName))
	assert.Equal(t, companyName, name)
	assert.Equal(t, "Branch B31", branchName)
	assert.Equal(t, "active", memberStatusOf(t, target.companyID, target.memberID))
	assert.Equal(t, "invited", memberStatusOf(t, target.companyID, got.Refs.Users["102"]))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM user_role_assignments ura JOIN roles r ON r.id = ura.role_id
		WHERE ura.company_id = $1 AND r.code = 'company_admin'`, target.companyID), "merge tidak memberi company_admin")
	assert.Equal(t, "origin=matched", "origin="+refOrigin(t, got.ImportID, target.companyID))
	assert.Equal(t, "origin=matched", "origin="+refOrigin(t, got.ImportID, target.branchID))
	assert.Equal(t, "origin=created", "origin="+refOrigin(t, got.ImportID, got.Refs.Branches["32"]))

	// Event impor: hanya cabang dan keanggotaan baru, tanpa perubahan company.
	byType := func(eventType string) int {
		return countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND event_type = $2 AND payload->>'import_id' = $3`,
			target.companyID, eventType, got.ImportID)
	}
	assert.Equal(t, 2, byType("branch.created"))
	assert.Equal(t, 4, byType("company_member.added"))
	assert.Zero(t, byType("company.updated"))
	assert.Zero(t, byType("company.created"))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND payload->>'import_id' = $2
		AND event_type LIKE ANY (ARRAY['branch.%', 'company_member.%'])
		AND (payload->>'id' = $3 OR payload->>'user_id' = $4)`, target.companyID, got.ImportID, target.branchID, target.memberID),
		"cabang dan member yang ditautkan tidak menghasilkan event")
}

// Company tujuan harus ada, active, dan boleh diakses pelaku; activate hanya platform admin.
func TestImport_Merge_Forbidden(t *testing.T) {
	s := newImportSolution(t)
	target := newMergeTarget(t)

	_, activate := mergeBundle(t, target, func(m map[string]any) { m["existing_accounts"] = "activate" })
	assert.Equal(t, 403, testSrv.POSTRaw(importPath(s.id), activate, s.svc).Code)

	unavailable := func(raw []byte) {
		t.Helper()
		w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
		require.Equal(t, 422, w.Code, w.Body.String())
		_, errs := importErrors(t, w.Body.Bytes())
		assert.Equal(t, []importFieldErr{{Path: "target_company_id", Code: "TARGET_COMPANY_UNAVAILABLE"}}, errs)
	}
	_, missing := mergeBundle(t, target, func(m map[string]any) { m["target_company_id"] = uuid.NewString() })
	unavailable(missing)

	// Solution ber-langganan: company yang belum berlangganan tidak boleh diakses token service.
	setGate(t, s.id, "subscription")
	_, gated := mergeBundle(t, target, func(m map[string]any) { m["subscription"] = nil })
	unavailable(gated)
	setGate(t, s.id, "open")

	exec(t, `UPDATE companies SET status = 'closed' WHERE id = $1`, target.companyID)
	_, closed := mergeBundle(t, target, nil)
	unavailable(closed)
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

// Company yang sudah berlangganan solution ini: bundle tidak boleh membawa langganan; tanpa langganan,
// impor berjalan dan token service lolos gate.
func TestImport_Merge_SubscriptionLive(t *testing.T) {
	s := newImportSolution(t)
	setGate(t, s.id, "subscription")
	target := newMergeTarget(t)
	var planID string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT id FROM plans WHERE solution_id = $1 AND code = 'standard'`, s.id).Scan(&planID))
	mustSubscribe(t, target.companyID, planID)

	_, withSub := mergeBundle(t, target, nil)
	w := testSrv.POSTRaw(importPath(s.id), withSub, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "subscription", Code: "SUBSCRIPTION_LIVE_EXISTS"}}, errs)

	_, noSub := mergeBundle(t, target, func(m map[string]any) { m["subscription"] = nil })
	got := mustImport(t, s, noSub, 201)
	assert.Equal(t, target.companyID, got.CompanyID)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM subscriptions WHERE company_id = $1 AND solution_id = $2`, target.companyID, s.id))
}

// Satu company hanya punya satu impor live per solution, dari sumber mana pun.
func TestImport_Merge_CompanyTaken(t *testing.T) {
	s := newImportSolution(t)
	target := newMergeTarget(t)
	_, first := mergeBundle(t, target, nil)
	mustImport(t, s, first, 201)

	_, second := mergeBundle(t, target, func(m map[string]any) { m["subscription"] = nil })
	w := testSrv.POSTRaw(importPath(s.id), second, s.svc)
	assert.Equal(t, 409, w.Code, w.Body.String())
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM solution_imports WHERE solution_id = $1`, s.id))
}

// Jalan ulang merge: cabang baru yang code-nya sudah ada di company ditautkan; cabang yang ditautkan
// tidak pernah diubah; company tujuan tidak boleh berganti.
func TestImport_Merge_Rerun(t *testing.T) {
	s := newImportSolution(t)
	target := newMergeTarget(t)
	m, raw := mergeBundle(t, target, nil)
	first := mustImport(t, s, raw, 201)
	b35 := mustCreateBranch(t, adminHeader(), target.companyID, "B35")

	got := mustImport(t, s, nextRun(t, m, func(m map[string]any) {
		branches := m["branches"].([]any)
		branches[0].(map[string]any)["name"] = "Pusat Versi Sumber"
		m["branches"] = append(branches, map[string]any{"ref": "35", "code": "B35", "name": "Cabang 35", "status": "active", "timezone": nil})
	}), 200)
	assert.Equal(t, map[string]int{"created": 0, "matched": 1, "updated": 0, "unchanged": 3, "missing_kept": 0}, got.Counts["branches"])
	assert.Equal(t, b35, got.Refs.Branches["35"])
	assert.Contains(t, got.Warnings, importWarning{Path: "branches[3]", Code: "IMPORT_BRANCH_MATCHED"})
	var name string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name FROM branches WHERE id = $1`, target.branchID).Scan(&name))
	assert.Equal(t, "Branch B31", name)
	assert.Equal(t, first.Refs.Users, got.Refs.Users)

	other := newMergeTarget(t)
	w := testSrv.POSTRaw(importPath(s.id), nextRun(t, m, func(m map[string]any) { m["target_company_id"] = other.companyID }), s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Equal(t, []importFieldErr{{Path: "target_company_id", Code: "FIELD_INVALID"}}, errs)
}

// ── Complete ────────────────────────────────────────────────────────────────

func importActionPath(solutionID, importID, action string) string {
	return importPath(solutionID) + "/" + importID + "/" + action
}

type importLifecycle struct {
	ImportID     string         `json:"import_id"`
	Status       string         `json:"status"`
	CompanyID    string         `json:"company_id"`
	CompletedAt  *time.Time     `json:"completed_at"`
	RevertedAt   *time.Time     `json:"reverted_at"`
	RevertCounts map[string]int `json:"revert_counts"`
	Refs         struct {
		Users map[string]string `json:"users"`
	} `json:"refs"`
}

func mustImportAction(t *testing.T, s importSolution, importID, action string, headers map[string]string, want int) importLifecycle {
	t.Helper()
	w := testSrv.POST(importActionPath(s.id, importID, action), nil, headers)
	require.Equal(t, want, w.Code, w.Body.String())
	var got importLifecycle
	if want == 200 {
		testhelper.DecodeBody(t, w, &got)
	}
	return got
}

func TestImport_Complete_Unauthenticated(t *testing.T) {
	w := testSrv.POST(importActionPath(uuid.NewString(), uuid.NewString(), "complete"), nil)
	assert.Equal(t, 401, w.Code)
}

func TestImport_Complete_Forbidden(t *testing.T) {
	s := newImportSolution(t)
	first := mustImport(t, s, importBundle(t, "valid/minimal.json", nil), 201)

	assert.Equal(t, 403, testSrv.POST(importActionPath(s.id, first.ImportID, "complete"), nil, userHeader()).Code)
	other := newImportSolution(t)
	assert.Equal(t, 403, testSrv.POST(importActionPath(s.id, first.ImportID, "complete"), nil, other.svc).Code)
	noScope := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, s.id, "catalog:sync"), ""))
	assert.Equal(t, 403, testSrv.POST(importActionPath(s.id, first.ImportID, "complete"), nil, noScope).Code)
	assert.Equal(t, "applied", importStatusOf(t, first.ImportID))
}

func TestImport_Complete_NotFound(t *testing.T) {
	s := newImportSolution(t)
	assert.Equal(t, 404, testSrv.POST(importActionPath(s.id, uuid.NewString(), "complete"), nil, s.svc).Code)
	// Impor milik solution lain dilaporkan tidak ada.
	other := newImportSolution(t)
	first := mustImport(t, other, importBundle(t, "valid/minimal.json", nil), 201)
	assert.Equal(t, 404, testSrv.POST(importActionPath(s.id, first.ImportID, "complete"), nil, s.svc).Code)
	w := testSrv.POST(importActionPath(s.id, "bukan-uuid", "complete"), nil, s.svc)
	assert.True(t, w.Code == 400 || w.Code == 422, w.Body.String())
}

func importStatusOf(t *testing.T, importID string) string {
	t.Helper()
	var st string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM solution_imports WHERE id = $1`, importID).Scan(&st))
	return st
}

// Complete dua kali tetap satu catatan audit; sesudahnya hanya replay yang diterima.
func TestImport_Complete_Success(t *testing.T) {
	s := newImportSolution(t)
	var m map[string]any
	raw := importBundle(t, "valid/minimal.json", func(b map[string]any) { m = b })
	first := mustImport(t, s, raw, 201)

	done := mustImportAction(t, s, first.ImportID, "complete", s.svc, 200)
	assert.Equal(t, "completed", done.Status)
	require.NotNil(t, done.CompletedAt)
	assert.Equal(t, first.Refs.Users["1"], done.Refs.Users["1"])

	again := mustImportAction(t, s, first.ImportID, "complete", adminHeader(), 200)
	assert.Equal(t, "completed", again.Status)
	assert.True(t, done.CompletedAt.Equal(*again.CompletedAt), "complete kedua tidak mengubah apa pun")
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'solution_import.completed' AND target_id = $1`, first.ImportID))

	assert.True(t, mustImport(t, s, raw, 200).Replay, "bundle identik tetap replay")
	w := testSrv.POSTRaw(importPath(s.id), nextRun(t, m, nil), s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_ALREADY_COMPLETED", code)

	// Impor completed tidak dapat di-revert.
	w = testSrv.POST(importActionPath(s.id, first.ImportID, "revert"), nil, adminHeader())
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ = importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_ALREADY_COMPLETED", code)
}

// ── Revert ──────────────────────────────────────────────────────────────────

func TestImport_Revert_Unauthenticated(t *testing.T) {
	w := testSrv.POST(importActionPath(uuid.NewString(), uuid.NewString(), "revert"), nil)
	assert.Equal(t, 401, w.Code)
}

// Revert khusus platform admin: client pengimpor sekalipun ditolak.
func TestImport_Revert_Forbidden(t *testing.T) {
	s := newImportSolution(t)
	first := mustImport(t, s, importBundle(t, "valid/minimal.json", nil), 201)

	assert.Equal(t, 403, testSrv.POST(importActionPath(s.id, first.ImportID, "revert"), nil, s.svc).Code)
	assert.Equal(t, 403, testSrv.POST(importActionPath(s.id, first.ImportID, "revert"), nil, userHeader()).Code)
	assert.Equal(t, "applied", importStatusOf(t, first.ImportID))
}

func TestImport_Revert_NotFound(t *testing.T) {
	s := newImportSolution(t)
	assert.Equal(t, 404, testSrv.POST(importActionPath(s.id, uuid.NewString(), "revert"), nil, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.POST(importActionPath(uuid.NewString(), uuid.NewString(), "revert"), nil, adminHeader()).Code)
}

// Revert mode create: member dikeluarkan, company ditutup, langganan dibatalkan, akun hasil impor
// dinonaktifkan, pemetaan dilepas. Revert kedua tidak mengubah apa pun.
func TestImport_Revert_Create(t *testing.T) {
	s := newImportSolution(t)
	_, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)
	cid := first.CompanyID

	got := mustImportAction(t, s, first.ImportID, "revert", adminHeader(), 200)
	assert.Equal(t, "reverted", got.Status)
	require.NotNil(t, got.RevertedAt)
	assert.Equal(t, 1, got.RevertCounts["company_closed"])
	assert.Equal(t, 4, got.RevertCounts["members_removed"], "member inactive sudah dikeluarkan")
	assert.Equal(t, 5, got.RevertCounts["users_deactivated"])
	assert.Equal(t, first.Refs.Users, got.Refs.Users, "pemetaan akun yang dibuat impor disimpan untuk impor ulang")

	var status string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM companies WHERE id = $1`, cid).Scan(&status))
	assert.Equal(t, "closed", status)
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM company_members WHERE company_id = $1 AND status <> 'inactive'`, cid))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM user_role_assignments WHERE company_id = $1`, cid))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM subscriptions WHERE company_id = $1 AND status IN ('trialing', 'active', 'past_due')`, cid))
	for ref, id := range first.Refs.Users {
		var st string
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM users WHERE id = $1`, id).Scan(&st))
		assert.Equal(t, "inactive", st, "user %s", ref)
	}
	assert.Equal(t, 5, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1`, first.ImportID))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1 AND entity_type <> 'user'`, first.ImportID))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND (payload->>'import_id') IS DISTINCT FROM $2`, cid, first.ImportID),
		"event revert ikut ditandai origin impor")
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1 AND event_type = 'company.updated' AND payload->>'status' = 'closed'`, cid))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'solution_import.reverted' AND target_id = $1`, first.ImportID))

	events := countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1`, cid)
	again := mustImportAction(t, s, first.ImportID, "revert", adminHeader(), 200)
	assert.Equal(t, "reverted", again.Status)
	assert.Nil(t, again.RevertCounts)
	assert.Equal(t, events, countRows(t, `SELECT COUNT(*) FROM events WHERE company_id = $1`, cid))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'solution_import.reverted' AND target_id = $1`, first.ImportID))

	// Impor yang sudah di-revert tidak dapat di-complete.
	assert.Equal(t, 409, testSrv.POST(importActionPath(s.id, first.ImportID, "complete"), nil, s.svc).Code)

	// Impor ulang dengan slug eksplisit: slug masih dipegang company yang ditutup.
	w := testSrv.POSTRaw(importPath(s.id), raw, s.svc)
	require.Equal(t, 422, w.Code, w.Body.String())
	_, errs := importErrors(t, w.Body.Bytes())
	assert.Contains(t, errs, importFieldErr{Path: "company.slug", Code: "SLUG_TAKEN"})
}

// Perubahan company dari console sesudah impor menghalangi revert.
func TestImport_Revert_Blocked(t *testing.T) {
	s := newImportSolution(t)
	first := mustImport(t, s, importBundle(t, "valid/minimal.json", nil), 201)
	w := testSrv.PATCH("/api/v1/companies/"+first.CompanyID, map[string]any{"name": "Diubah Console"}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())

	w = testSrv.POST(importActionPath(s.id, first.ImportID, "revert"), nil, adminHeader())
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_REVERT_BLOCKED", code)
	assert.Equal(t, "applied", importStatusOf(t, first.ImportID))
	var status string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM companies WHERE id = $1`, first.CompanyID).Scan(&status))
	assert.Equal(t, "active", status)
	assert.NotZero(t, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1`, first.ImportID))
}

// Bundle yang sama sesudah revert menjadi impor baru dengan company baru. Akun yang dinonaktifkan revert
// dipakai kembali (aktif lagi, boleh menjadi owner), bukan diperlakukan sebagai akun yang sudah ada.
func TestImport_Revert_Reimport(t *testing.T) {
	s := newImportSolution(t)
	raw := importBundle(t, "valid/minimal.json", nil)
	first := mustImport(t, s, raw, 201)
	mustImportAction(t, s, first.ImportID, "revert", adminHeader(), 200)

	second := mustImport(t, s, raw, 201)
	assert.NotEqual(t, first.ImportID, second.ImportID)
	assert.NotEqual(t, first.CompanyID, second.CompanyID)
	assert.Equal(t, map[string]int{"created": 1, "linked": 0}, second.Counts["users"])
	assert.Equal(t, first.Refs.Users["1"], second.Refs.Users["1"], "akun yang sama dipakai kembali")
	assert.Empty(t, second.Warnings)

	var userStatus string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM users WHERE id = $1`, second.Refs.Users["1"]).Scan(&userStatus))
	assert.Equal(t, "active", userStatus)
	assert.Equal(t, "active", memberStatusOf(t, second.CompanyID, second.Refs.Users["1"]))
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM user_role_assignments ura JOIN roles r ON r.id = ura.role_id
		WHERE ura.company_id = $1 AND ura.user_id = $2 AND r.code = 'company_admin'`, second.CompanyID, second.Refs.Users["1"]))
	assert.Equal(t, "reverted", importStatusOf(t, first.ImportID))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1`, first.ImportID), "pemetaan pindah ke impor baru")
}

// Revert mode merge: hanya yang ditambahkan impor yang dicabut; company, cabang, dan member yang sudah
// ada tetap.
func TestImport_Revert_Merge(t *testing.T) {
	s := newImportSolution(t)
	target := newMergeTarget(t)
	_, raw := mergeBundle(t, target, nil)
	first := mustImport(t, s, raw, 201)
	created := first.Refs.Branches["32"]

	got := mustImportAction(t, s, first.ImportID, "revert", adminHeader(), 200)
	assert.Equal(t, "reverted", got.Status)
	assert.Zero(t, got.RevertCounts["company_closed"])
	assert.Equal(t, 1, got.RevertCounts["subscription_canceled"])
	assert.Equal(t, 2, got.RevertCounts["branches_deleted"], "B32, B33 dibuat impor; B31 ditautkan")
	assert.Equal(t, 3, got.RevertCounts["roles_deleted"])

	var status string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM companies WHERE id = $1`, target.companyID).Scan(&status))
	assert.Equal(t, "active", status)
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM branches WHERE id = $1 AND deleted_at IS NULL`, target.branchID), "cabang yang ditautkan tetap")
	assert.Equal(t, 1, countRows(t, `SELECT COUNT(*) FROM branches WHERE id = $1 AND deleted_at IS NOT NULL`, created))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM roles WHERE company_id = $1 AND deleted_at IS NULL`, target.companyID))
	assert.Equal(t, "active", memberStatusOf(t, target.companyID, target.memberID), "member yang sudah ada tetap")
	assert.Equal(t, "inactive", memberStatusOf(t, target.companyID, first.Refs.Users["102"]), "undangan impor dibatalkan")
	var linked string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM users WHERE id = $1`, first.Refs.Users["102"]).Scan(&linked))
	assert.Equal(t, "active", linked, "akun yang ditautkan tidak dinonaktifkan")
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM company_members WHERE company_id = $1 AND status <> 'inactive'`, target.companyID)-1,
		"hanya member awal yang tersisa")
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM user_role_assignments WHERE company_id = $1`, target.companyID))
	assert.Zero(t, countRows(t, `SELECT COUNT(*) FROM subscriptions WHERE company_id = $1 AND solution_id = $2
		AND status IN ('trialing', 'active', 'past_due')`, target.companyID, s.id))
}

// ── Riwayat & refs ──────────────────────────────────────────────────────────

func TestImport_List_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(importPath(uuid.NewString())).Code)
	assert.Equal(t, 401, testSrv.GET(importPath(uuid.NewString())+"/"+uuid.NewString()+"/refs").Code)
}

func TestImport_List_Forbidden(t *testing.T) {
	s := newImportSolution(t)
	other := newImportSolution(t)
	assert.Equal(t, 403, testSrv.GET(importPath(s.id), userHeader()).Code)
	assert.Equal(t, 403, testSrv.GET(importPath(s.id), other.svc).Code)
	assert.Equal(t, 403, testSrv.GET(importPath(s.id)+"/"+uuid.NewString()+"/refs", other.svc).Code)
}

func TestImport_List_InvalidPayload(t *testing.T) {
	s := newImportSolution(t)
	w := testSrv.GET(importPath(s.id)+"?status=hapus", s.svc)
	assert.True(t, w.Code == 400 || w.Code == 422, w.Body.String())
	w = testSrv.GET(importPath(s.id)+"/"+uuid.NewString()+"/refs?entity_type=plan", s.svc)
	assert.True(t, w.Code == 400 || w.Code == 422, w.Body.String())
}

func TestImport_List_Success(t *testing.T) {
	s := newImportSolution(t)
	a := mustImport(t, s, importBundle(t, "valid/minimal.json", nil), 201)
	b := mustImport(t, s, importBundle(t, "valid/minimal.json", nil), 201)
	mustImportAction(t, s, a.ImportID, "complete", s.svc, 200)

	var resp struct {
		Data []struct {
			ImportID  string `json:"import_id"`
			Status    string `json:"status"`
			CompanyID string `json:"company_id"`
			Run       int    `json:"run"`
		} `json:"data"`
		Meta struct {
			Total int64 `json:"total"`
		} `json:"meta"`
	}
	w := testSrv.GET(importPath(s.id), s.svc)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(2), resp.Meta.Total)
	require.Len(t, resp.Data, 2)
	assert.Equal(t, b.ImportID, resp.Data[0].ImportID, "terbaru lebih dulu")
	assert.Equal(t, 1, resp.Data[0].Run)

	w = testSrv.GET(importPath(s.id)+"?status=completed", adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(1), resp.Meta.Total)
	assert.Equal(t, a.ImportID, resp.Data[0].ImportID)

	w = testSrv.GET(importPath(s.id)+"?company_id="+b.CompanyID, s.svc)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Data, 1)
	assert.Equal(t, b.ImportID, resp.Data[0].ImportID)
}

func TestImport_Refs_NotFound(t *testing.T) {
	s := newImportSolution(t)
	assert.Equal(t, 404, testSrv.GET(importPath(s.id)+"/"+uuid.NewString()+"/refs", s.svc).Code)
}

func TestImport_Refs_Success(t *testing.T) {
	s := newImportSolution(t)
	_, raw := fullBundle(t)
	first := mustImport(t, s, raw, 201)

	type refItem struct {
		EntityType  string `json:"entity_type"`
		ExternalRef string `json:"external_ref"`
		PlatformID  string `json:"platform_id"`
		Origin      string `json:"origin"`
	}
	var resp struct {
		Data []refItem `json:"data"`
		Meta struct {
			Total      int64 `json:"total"`
			TotalPages int64 `json:"total_pages"`
		} `json:"meta"`
	}
	base := importPath(s.id) + "/" + first.ImportID + "/refs"
	w := testSrv.GET(base, s.svc)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(countRows(t, `SELECT COUNT(*) FROM external_refs WHERE import_id = $1`, first.ImportID)), resp.Meta.Total)
	assert.Equal(t, int64(len(resp.Data)), resp.Meta.Total)

	w = testSrv.GET(base+"?entity_type=user&limit=2", s.svc)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(5), resp.Meta.Total)
	assert.Equal(t, int64(3), resp.Meta.TotalPages)
	require.Len(t, resp.Data, 2)
	for _, it := range resp.Data {
		assert.Equal(t, "user", it.EntityType)
		assert.Equal(t, "created", it.Origin)
		assert.Equal(t, first.Refs.Users[it.ExternalRef], it.PlatformID)
	}

	w = testSrv.GET(base+"?entity_type=assignment", adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, int64(4), resp.Meta.Total)
}
