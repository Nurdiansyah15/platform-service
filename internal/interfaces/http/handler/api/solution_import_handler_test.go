package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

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

// Bundle berbeda untuk kunci impor yang sama belum didukung (jalan ulang F4); bundle lebih tua = basi.
func TestImport_Apply_Conflict(t *testing.T) {
	s := newImportSolution(t)
	var m map[string]any
	raw := importBundle(t, "valid/minimal.json", func(b map[string]any) { m = b })
	mustImport(t, s, raw, 201)

	m["company"].(map[string]any)["name"] = "Nama Baru"
	changed, err := json.Marshal(m)
	require.NoError(t, err)
	w := testSrv.POSTRaw(importPath(s.id), changed, s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ := importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_IN_PROGRESS", code)

	m["source"].(map[string]any)["exported_at"] = "2020-01-01T00:00:00Z"
	stale, err := json.Marshal(m)
	require.NoError(t, err)
	w = testSrv.POSTRaw(importPath(s.id), stale, s.svc)
	require.Equal(t, 409, w.Code, w.Body.String())
	code, _ = importErrors(t, w.Body.Bytes())
	assert.Equal(t, "IMPORT_STALE", code)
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
