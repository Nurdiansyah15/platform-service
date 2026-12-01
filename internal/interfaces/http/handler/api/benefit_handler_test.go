package api_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func benefitsPath(solutionID string) string {
	return "/api/v1/solutions/" + solutionID + "/benefits"
}

type benefitData struct {
	ID                  string  `json:"id"`
	SolutionID          string  `json:"solution_id"`
	Code                string  `json:"code"`
	ValueType           string  `json:"value_type"`
	AggregationStrategy string  `json:"aggregation_strategy"`
	Unit                *string `json:"unit"`
	Metering            string  `json:"metering"`
	UsageReset          string  `json:"usage_reset"`
}

func benefitBody(code string) map[string]any {
	return map[string]any{"code": code, "name": "Max Employees", "value_type": "integer", "aggregation_strategy": "sum"}
}

// ── Create ───────────────────────────────────────────────────────────────────

func TestBenefit_Create_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.POST(benefitsPath(uuid.NewString()), benefitBody("max_employees")).Code)
}

func TestBenefit_Create_Forbidden_NonAdmin(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	assert.Equal(t, 403, testSrv.POST(benefitsPath(solID), benefitBody("max_employees"), userHeader()).Code)
}

func TestBenefit_Create_Forbidden_LicenseManaged(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	w := testOnPremSrv.POST(benefitsPath(solID), benefitBody("max_employees"), adminHeader())
	require.Equal(t, 403, w.Code, w.Body.String())
	assert.Equal(t, "LICENSE_MANAGED", testhelper.DecodeError(t, w).ErrorCode)
}

func TestBenefit_Create_InvalidPayload(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	tests := map[string]map[string]any{
		"tanpa value_type":           {"code": "a", "name": "A", "aggregation_strategy": "sum"},
		"value_type tak dikenal":     {"code": "a", "name": "A", "value_type": "float", "aggregation_strategy": "sum"},
		"code kebab-case":            {"code": "max-employees", "name": "A", "value_type": "integer", "aggregation_strategy": "sum"},
		"boolean dengan sum":         {"code": "a", "name": "A", "value_type": "boolean", "aggregation_strategy": "sum"},
		"string di-meter":            {"code": "a", "name": "A", "value_type": "string", "aggregation_strategy": "override", "metering": "counter"},
		"gauge dengan reset bulanan": {"code": "a", "name": "A", "value_type": "integer", "aggregation_strategy": "max", "metering": "gauge", "usage_reset": "monthly"},
		"unit terlalu panjang":       {"code": "a", "name": "A", "value_type": "integer", "aggregation_strategy": "sum", "unit": strings.Repeat("u", 51)},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.POST(benefitsPath(solID), body, adminHeader()).Code)
		})
	}
}

func TestBenefit_Create_SolutionNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.POST(benefitsPath(uuid.NewString()), benefitBody("max_employees"), adminHeader()).Code)
}

func TestBenefit_Create_Duplicate(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	mustCreateBenefit(t, solID, "max_employees", "integer", "sum", nil)
	assert.Equal(t, 409, testSrv.POST(benefitsPath(solID), benefitBody("max_employees"), adminHeader()).Code)

	// Code sama di solution lain boleh.
	otherSol := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	mustCreateBenefit(t, otherSol, "max_employees", "integer", "sum", nil)
}

func TestBenefit_Create_Success_MeteredCounter(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	w := testSrv.POST(benefitsPath(solID), map[string]any{
		"code": "api_calls", "name": "API Calls", "value_type": "integer", "aggregation_strategy": "sum",
		"unit": "call", "metering": "counter", "usage_reset": "monthly",
	}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())

	var got benefitData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, solID, got.SolutionID)
	assert.Equal(t, "api_calls", got.Code)
	assert.Equal(t, "counter", got.Metering)
	assert.Equal(t, "monthly", got.UsageReset)
	require.NotNil(t, got.Unit)
	assert.Equal(t, "call", *got.Unit)
}

func TestBenefit_Create_Success_Defaults(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	w := testSrv.POST(benefitsPath(solID), map[string]any{
		"code": "export_pdf", "name": "Export PDF", "value_type": "boolean", "aggregation_strategy": "any_true",
	}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got benefitData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "none", got.Metering)
	assert.Equal(t, "never", got.UsageReset)
	assert.Nil(t, got.Unit)
}

// ── List ─────────────────────────────────────────────────────────────────────

func TestBenefit_List_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(benefitsPath(uuid.NewString())).Code)
}

func TestBenefit_List_SolutionNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.GET(benefitsPath(uuid.NewString()), userHeader()).Code)
}

func TestBenefit_List_InactiveSolutionHiddenFromNonAdmin(t *testing.T) {
	solID := testhelper.MustSeedSolution(t, testSrv.DB, testhelper.UniqueCode("off"), "inactive")
	assert.Equal(t, 404, testSrv.GET(benefitsPath(solID), userHeader()).Code)
	assert.Equal(t, 200, testSrv.GET(benefitsPath(solID), adminHeader()).Code)
}

func TestBenefit_List_Success_Filter(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	mustCreateBenefit(t, solID, "max_employees", "integer", "sum", nil)
	mustCreateBenefit(t, solID, "api_calls", "integer", "sum", map[string]any{"metering": "counter"})
	mustCreateBenefit(t, solID, "export_pdf", "boolean", "any_true", nil)

	w := testSrv.GET(benefitsPath(solID)+"?value_type=integer", userHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var resp struct {
		Data []benefitData `json:"data"`
		Meta struct {
			Total int64 `json:"total"`
		} `json:"meta"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	codes := []string{}
	for _, b := range resp.Data {
		codes = append(codes, b.Code)
	}
	assert.Equal(t, []string{"api_calls", "max_employees"}, codes)
	assert.Equal(t, int64(2), resp.Meta.Total)

	w = testSrv.GET(benefitsPath(solID)+"?metering=counter", userHeader())
	require.Equal(t, 200, w.Code)
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	require.Len(t, resp.Data, 1)
	assert.Equal(t, "api_calls", resp.Data[0].Code)
}

func TestBenefit_List_ServiceToken(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	mustCreateBenefit(t, solID, "max_employees", "integer", "sum", nil)
	c := mustCreateClient(t, solID, "entitlements:read")
	assert.Equal(t, 200, testSrv.GET(benefitsPath(solID), testhelper.BearerHeader(mustServiceToken(t, c, ""))).Code)
}

// ── Get ──────────────────────────────────────────────────────────────────────

func TestBenefit_Get_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET("/api/v1/benefits/"+uuid.NewString()).Code)
}

func TestBenefit_Get_InvalidID(t *testing.T) {
	assert.Equal(t, 422, testSrv.GET("/api/v1/benefits/abc", userHeader()).Code)
}

func TestBenefit_Get_NotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.GET("/api/v1/benefits/"+uuid.NewString(), userHeader()).Code)
}

func TestBenefit_Get_InactiveSolutionHidden(t *testing.T) {
	code := testhelper.UniqueCode("bn")
	solID := mustCreateSolution(t, code)
	id := mustCreateBenefit(t, solID, "max_employees", "integer", "sum", nil)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE solutions SET status = 'inactive' WHERE id = $1`, solID)
	require.NoError(t, err)

	w := testSrv.GET("/api/v1/benefits/"+id, userHeader())
	require.Equal(t, 404, w.Code)
	assert.Equal(t, "Benefit not found.", errorMessage(t, testhelper.DecodeError(t, w)))
}

func TestBenefit_Get_Success(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	id := mustCreateBenefit(t, solID, "storage_gb", "decimal", "max", map[string]any{"metering": "gauge", "unit": "GB"})

	w := testSrv.GET("/api/v1/benefits/"+id, userHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got benefitData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "storage_gb", got.Code)
	assert.Equal(t, "decimal", got.ValueType)
	assert.Equal(t, "max", got.AggregationStrategy)
	assert.Equal(t, "gauge", got.Metering)
	assert.Equal(t, "never", got.UsageReset)
}

// ── Ubah ─────────────────────────────────────────────────────────────────────

type benefitCatalogData struct {
	benefitData
	Name      string  `json:"name"`
	Source    string  `json:"source"`
	Status    string  `json:"status"`
	GroupName *string `json:"group_name"`
	SortOrder int     `json:"sort_order"`
}

func benefitPath(id string) string { return "/api/v1/benefits/" + id }

func mustGetBenefit(t *testing.T, id string) benefitCatalogData {
	t.Helper()
	w := testSrv.GET(benefitPath(id), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got benefitCatalogData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestBenefit_Create_NestedCode(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	id := mustCreateBenefit(t, solID, "attendance.overtime", "boolean", "any_true", map[string]any{"group_name": " Absensi ", "sort_order": 3})
	got := mustGetBenefit(t, id)
	assert.Equal(t, "attendance.overtime", got.Code)
	assert.Equal(t, "Absensi", *got.GroupName)
	assert.Equal(t, 3, got.SortOrder)
	assert.Equal(t, "manual", got.Source)
	assert.Equal(t, "active", got.Status)
	for _, code := range []string{"attendance.", ".overtime", "a..b", "a.1b", "a.B"} {
		assert.Equal(t, 422, testSrv.POST(benefitsPath(solID), benefitBody(code), adminHeader()).Code, code)
	}

	// Kode berjenjang dapat dibaca lewat endpoint entitlement.
	company := mustCreateCompany(t, adminHeader())
	planID := mustCreatePlan(t, solID, "pro", nil)
	mustReplacePlanBenefits(t, planID, map[string]any{id: true})
	mustSubscribe(t, company, planID)
	_, byCode := getEntitlements(t, company, solID, adminHeader())
	assert.True(t, byCode["attendance.overtime"].Granted)
}

func TestBenefit_Update_Guards(t *testing.T) {
	id := mustCreateBenefit(t, mustCreateSolution(t, testhelper.UniqueCode("bn")), "seats", "integer", "sum", nil)
	body := map[string]any{"name": "X"}
	assert.Equal(t, 401, testSrv.PATCH(benefitPath(id), body).Code)
	assert.Equal(t, 403, testSrv.PATCH(benefitPath(id), body, userHeader()).Code)
	assert.Equal(t, 403, testOnPremSrv.PATCH(benefitPath(id), body, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PATCH(benefitPath(uuid.NewString()), body, adminHeader()).Code)
	for name, body := range map[string]map[string]any{
		"nama kosong":           {"name": " "},
		"agregasi tak cocok":    {"aggregation_strategy": "any_true"},
		"reset tanpa counter":   {"usage_reset": "monthly"},
		"status tak dikenal":    {"status": "hidden"},
		"nama grup kepanjangan": {"group_name": strings.Repeat("g", 101)},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.PATCH(benefitPath(id), body, adminHeader()).Code)
		})
	}
	assert.Equal(t, 0, auditCount(t, "benefit.updated", id))
}

func TestBenefit_Update_Success_ImmutableFieldsIgnored(t *testing.T) {
	id := mustCreateBenefit(t, mustCreateSolution(t, testhelper.UniqueCode("bn")), "seats", "integer", "sum",
		map[string]any{"unit": "orang", "group_name": "Umum", "metering": "counter", "usage_reset": "monthly"})
	require.Equal(t, 200, testSrv.PATCH(benefitPath(id), map[string]any{
		"name": "Kursi", "unit": "", "aggregation_strategy": "max", "sort_order": 4, "usage_reset": "never",
		"code": "lain", "value_type": "boolean", "metering": "none",
	}, adminHeader()).Code)
	got := mustGetBenefit(t, id)
	assert.Equal(t, "Kursi", got.Name)
	assert.Nil(t, got.Unit)
	assert.Equal(t, "Umum", *got.GroupName, "tidak dikirim → tetap")
	assert.Equal(t, "max", got.AggregationStrategy)
	assert.Equal(t, "never", got.UsageReset)
	assert.Equal(t, 4, got.SortOrder)
	assert.Equal(t, "seats", got.Code)
	assert.Equal(t, "integer", got.ValueType)
	assert.Equal(t, "counter", got.Metering)
	assert.Equal(t, 1, auditCount(t, "benefit.created", id))
	assert.Equal(t, 1, auditCount(t, "benefit.updated", id))
}

func TestBenefit_Deprecate(t *testing.T) {
	solID, planID, maxEmp, payroll := catalogFixture(t)
	addonID := mustCreateAddon(t, solID, "extra", nil)
	deprecate := func(id string) int {
		return testSrv.PATCH(benefitPath(id), map[string]any{"status": "deprecated"}, adminHeader()).Code
	}
	planBenefit, addonBenefit := planBenefitsPath(planID)+"/"+maxEmp, addonBenefitsPath(addonID)+"/"+maxEmp

	require.Equal(t, 200, testSrv.PUT(planBenefit, map[string]any{"value": 1}, adminHeader()).Code)
	assert.Equal(t, 409, deprecate(maxEmp), "dipakai plan aktif")
	require.Equal(t, 200, testSrv.DELETE(planBenefit, adminHeader()).Code)

	require.Equal(t, 200, testSrv.PUT(addonBenefit, map[string]any{"value": 1}, adminHeader()).Code)
	assert.Equal(t, 409, deprecate(maxEmp), "dipakai add-on aktif")
	require.Equal(t, 200, testSrv.DELETE(addonBenefit, adminHeader()).Code)

	require.Equal(t, 200, testSrv.PATCH(planPath(planID), map[string]any{"price_model": "per_unit", "unit_benefit_id": maxEmp}, adminHeader()).Code)
	assert.Equal(t, 409, deprecate(maxEmp), "unit harga plan aktif")
	require.Equal(t, 200, testSrv.PATCH(planPath(planID), map[string]any{"price_model": "flat"}, adminHeader()).Code)

	// Plan nonaktif tidak menghalangi; nilainya boleh dipertahankan tetapi tidak dipasang baru.
	require.Equal(t, 200, testSrv.PUT(planBenefit, map[string]any{"value": 1}, adminHeader()).Code)
	require.Equal(t, 200, testSrv.PATCH(planPath(planID), map[string]any{"is_active": false}, adminHeader()).Code)
	require.Equal(t, 200, deprecate(maxEmp))
	assert.Equal(t, 200, testSrv.PUT(planBenefit, map[string]any{"value": 2}, adminHeader()).Code)
	mustReplacePlanBenefits(t, planID, map[string]any{maxEmp: 3, payroll: true})
	w := testSrv.PUT(addonBenefit, map[string]any{"value": 1}, adminHeader())
	assert.Equal(t, 422, w.Code)
	assertErrorKey(t, w, "DOMAIN_BENEFIT_DEPRECATED")

	w = testSrv.GET(benefitsPath(solID)+"?status=deprecated", adminHeader())
	var list []benefitCatalogData
	testhelper.DecodeBody(t, w, &list)
	require.Len(t, list, 1)
	assert.Equal(t, maxEmp, list[0].ID)
	require.Equal(t, 200, testSrv.PATCH(benefitPath(maxEmp), map[string]any{"status": "active"}, adminHeader()).Code)
}

// Deprecate dan pemasangan bersamaan: benefit deprecated tidak boleh terpasang di plan / add-on aktif.
func TestBenefit_Deprecate_ConcurrentAssign(t *testing.T) {
	solID, planID, maxEmp, _ := catalogFixture(t)
	addonID := mustCreateAddon(t, solID, "extra", nil)
	for i := 0; i < 60; i++ {
		path := []string{planBenefitsPath(planID), addonBenefitsPath(addonID)}[i%2]
		var (
			wg          sync.WaitGroup
			dep, assign int
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			dep = testSrv.PATCH(benefitPath(maxEmp), map[string]any{"status": "deprecated"}, adminHeader()).Code
		}()
		go func() {
			defer wg.Done()
			assign = testSrv.PUT(path+"/"+maxEmp, map[string]any{"value": 1}, adminHeader()).Code
		}()
		wg.Wait()
		assert.Contains(t, [][2]int{{200, 422}, {409, 200}}, [2]int{dep, assign})
		require.Equal(t, 200, testSrv.PATCH(benefitPath(maxEmp), map[string]any{"status": "active"}, adminHeader()).Code)
		require.Equal(t, 200, testSrv.PUT(path, map[string]any{"benefits": []any{}}, adminHeader()).Code)
	}
}

// ── Sync ─────────────────────────────────────────────────────────────────────

func benefitSyncPath(solutionID string) string { return benefitsPath(solutionID) + "/sync" }

func benefitDef(code string, extra map[string]any) map[string]any {
	d := map[string]any{"code": code, "name": "B " + code, "value_type": "integer", "aggregation_strategy": "sum"}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

func benefitCatalog(version string, defs ...map[string]any) map[string]any {
	items := []any{}
	for _, d := range defs {
		items = append(items, d)
	}
	return map[string]any{"version": version, "benefits": items}
}

type benefitSyncData struct {
	Changed     bool `json:"changed"`
	Created     int  `json:"created"`
	Updated     int  `json:"updated"`
	Reactivated int  `json:"reactivated"`
	Deprecated  int  `json:"deprecated"`
	Unchanged   int  `json:"unchanged"`
}

func mustSyncBenefits(t *testing.T, solutionID string, h map[string]string, body map[string]any) benefitSyncData {
	t.Helper()
	w := testSrv.PUT(benefitSyncPath(solutionID), body, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got benefitSyncData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestBenefit_Sync_Guards(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	body := benefitCatalog("1", benefitDef("seats", nil))
	assert.Equal(t, 401, testSrv.PUT(benefitSyncPath(solID), body).Code)
	assert.Equal(t, 403, testSrv.PUT(benefitSyncPath(solID), body, userHeader()).Code)
	assert.Equal(t, 403, testOnPremSrv.PUT(benefitSyncPath(solID), body, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PUT(benefitSyncPath(uuid.NewString()), body, adminHeader()).Code)

	noScope := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "usage:write"), ""))
	assert.Equal(t, 403, testSrv.PUT(benefitSyncPath(solID), body, noScope).Code)
	otherSol := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, otherSol, "catalog:sync"), ""))
	assert.Equal(t, 403, testSrv.PUT(benefitSyncPath(solID), body, other).Code)

	for name, body := range map[string]map[string]any{
		"tanpa version":     {"benefits": []any{}},
		"version spasi":     benefitCatalog("  "),
		"tanpa benefits":    {"version": "1"},
		"code ganda":        benefitCatalog("1", benefitDef("seats", nil), benefitDef("seats", nil)),
		"code tak valid":    benefitCatalog("1", benefitDef("Seats", nil)),
		"agregasi salah":    benefitCatalog("1", benefitDef("seats", map[string]any{"aggregation_strategy": "any_true"})),
		"value_type kosong": benefitCatalog("1", benefitDef("seats", map[string]any{"value_type": ""})),
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.PUT(benefitSyncPath(solID), body, adminHeader()).Code)
		})
	}
	w := testSrv.GET(benefitsPath(solID), adminHeader())
	var list []benefitCatalogData
	testhelper.DecodeBody(t, w, &list)
	assert.Empty(t, list)
}

func TestBenefit_Sync_Lifecycle(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	h := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "catalog:sync"), ""))
	manual := mustCreateBenefit(t, solID, "manual_one", "integer", "sum", nil)
	byCode := func() map[string]benefitCatalogData {
		out := map[string]benefitCatalogData{}
		var list []benefitCatalogData
		testhelper.DecodeBody(t, testSrv.GET(benefitsPath(solID), adminHeader()), &list)
		for _, b := range list {
			out[b.Code] = b
		}
		return out
	}

	got := mustSyncBenefits(t, solID, h, benefitCatalog("1", benefitDef("seats", nil),
		benefitDef("att.overtime", map[string]any{"value_type": "boolean", "aggregation_strategy": "any_true", "group": "Absensi"})))
	assert.Equal(t, benefitSyncData{Changed: true, Created: 2}, got)
	list := byCode()
	assert.Equal(t, "sync", list["seats"].Source)
	assert.Equal(t, 1, list["att.overtime"].SortOrder, "urutan array menjadi urutan tampil")
	assert.Equal(t, "Absensi", *list["att.overtime"].GroupName)

	assert.Equal(t, benefitSyncData{}, mustSyncBenefits(t, solID, h, benefitCatalog("1")), "versi sama dilewati")
	assert.Contains(t, testSrv.GET("/api/v1/solutions/"+solID+"/catalog-version", h).Body.String(), `"benefit_catalog_version":"1"`)

	// Nilai plan tidak ikut sync, dan benefit yang hilang tetap dapat di-deprecate walau dipakai.
	planID := mustCreatePlan(t, solID, "pro", nil)
	company := mustCreateCompany(t, adminHeader())
	mustReplacePlanBenefits(t, planID, map[string]any{list["seats"].ID: 5})
	mustSubscribe(t, company, planID)
	got = mustSyncBenefits(t, solID, h, benefitCatalog("2",
		benefitDef("att.overtime", map[string]any{"value_type": "boolean", "aggregation_strategy": "any_true", "name": "Lembur"})))
	assert.Equal(t, benefitSyncData{Changed: true, Updated: 1, Deprecated: 1}, got)
	list = byCode()
	assert.Equal(t, "deprecated", list["seats"].Status)
	assert.Equal(t, "Lembur", list["att.overtime"].Name)
	assert.Nil(t, list["att.overtime"].GroupName)
	assert.Equal(t, "active", list["manual_one"].Status, "benefit manual tidak disentuh")
	assert.Len(t, decodeAssigned(t, testSrv.GET(planBenefitsPath(planID), adminHeader()).Body.Bytes()), 1)
	_, ent := getEntitlements(t, company, solID, adminHeader())
	assert.True(t, ent["seats"].Granted, "hak langganan berjalan tetap")

	got = mustSyncBenefits(t, solID, h, benefitCatalog("3", benefitDef("seats", nil),
		benefitDef("att.overtime", map[string]any{"value_type": "boolean", "aggregation_strategy": "any_true", "name": "Lembur"})))
	assert.Equal(t, 1, got.Reactivated)
	assert.Equal(t, "active", byCode()["seats"].Status)
	assert.Equal(t, 3, auditCount(t, "benefit.catalog_synced", solID))

	// Benefit sync hanya dikelola katalog.
	w := testSrv.PATCH(benefitPath(list["seats"].ID), map[string]any{"name": "X"}, adminHeader())
	assert.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_BENEFIT_SYNC_MANAGED")
	_ = manual
}

func TestBenefit_Sync_Conflicts_NothingSaved(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("bn"))
	mustCreateBenefit(t, solID, "manual_one", "integer", "sum", nil)
	mustSyncBenefits(t, solID, adminHeader(), benefitCatalog("1", benefitDef("seats", nil)))
	for want, def := range map[string]map[string]any{
		"DOMAIN_BENEFIT_SOURCE_CONFLICT": benefitDef("manual_one", nil),
		"DOMAIN_BENEFIT_IMMUTABLE":       benefitDef("seats", map[string]any{"value_type": "decimal"}),
	} {
		w := testSrv.PUT(benefitSyncPath(solID), benefitCatalog("2", benefitDef("new_one", nil), def), adminHeader())
		assert.Equal(t, 409, w.Code)
		assertErrorKey(t, w, want)
	}
	w := testSrv.PUT(benefitSyncPath(solID), benefitCatalog("2", benefitDef("seats", map[string]any{"metering": "gauge"})), adminHeader())
	assert.Equal(t, 409, w.Code, "metering tidak dapat diubah")
	assert.NotContains(t, testSrv.GET(benefitsPath(solID), adminHeader()).Body.String(), "new_one")
	assert.Contains(t, testSrv.GET("/api/v1/solutions/"+solID+"/catalog-version", adminHeader()).Body.String(), `"benefit_catalog_version":"1"`)
}
