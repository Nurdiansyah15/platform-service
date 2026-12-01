package api_test

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func plansPath(solutionID string) string    { return "/api/v1/solutions/" + solutionID + "/plans" }
func planBenefitsPath(planID string) string { return "/api/v1/plans/" + planID + "/benefits" }

type cycleData struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Months   int    `json:"months"`
	Price    string `json:"price"`
	IsActive bool   `json:"is_active"`
}

type planData struct {
	ID            string      `json:"id"`
	SolutionID    string      `json:"solution_id"`
	Code          string      `json:"code"`
	Name          string      `json:"name"`
	Description   *string     `json:"description"`
	Price         string      `json:"price"` // add-on
	Currency      string      `json:"currency"`
	PriceModel    string      `json:"price_model"`
	UnitBenefitID *string     `json:"unit_benefit_id"`
	TrialDays     int         `json:"trial_days"`
	IsActive      bool        `json:"is_active"`
	IsPublic      bool        `json:"is_public"`
	SelfService   bool        `json:"self_service"`
	IsDefault     bool        `json:"is_default"`
	SortOrder     int         `json:"sort_order"`
	Cycles        []cycleData `json:"cycles"`
}

type assignedBenefit struct {
	BenefitID string          `json:"benefit_id"`
	Code      string          `json:"code"`
	ValueType string          `json:"value_type"`
	Value     json.RawMessage `json:"value"`
}

func decodeAssigned(t *testing.T, body []byte) []assignedBenefit {
	t.Helper()
	var resp struct {
		Data []assignedBenefit `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &resp), string(body))
	return resp.Data
}

// catalogFixture: solution + plan + dua benefit (integer & boolean).
func catalogFixture(t *testing.T) (solutionID, planID, maxEmpID, payrollID string) {
	t.Helper()
	solutionID = mustCreateSolution(t, testhelper.UniqueCode("cat"))
	planID = mustCreatePlan(t, solutionID, "pro", nil)
	maxEmpID = mustCreateBenefit(t, solutionID, "max_employees", "integer", "sum", nil)
	payrollID = mustCreateBenefit(t, solutionID, "payroll_module", "boolean", "any_true", nil)
	return
}

// ── Create ───────────────────────────────────────────────────────────────────

func TestPlan_Create_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.POST(plansPath(uuid.NewString()), map[string]any{"code": "pro", "name": "Pro"}).Code)
}

func TestPlan_Create_Forbidden_NonAdmin(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	assert.Equal(t, 403, testSrv.POST(plansPath(solID), map[string]any{"code": "pro", "name": "Pro"}, userHeader()).Code)
}

func TestPlan_Create_Forbidden_LicenseManaged(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	w := testOnPremSrv.POST(plansPath(solID), map[string]any{"code": "pro", "name": "Pro"}, adminHeader())
	require.Equal(t, 403, w.Code, w.Body.String())
	assert.Equal(t, "LICENSE_MANAGED", testhelper.DecodeError(t, w).ErrorCode)
}

func TestPlan_Create_InvalidPayload(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	tests := map[string]map[string]any{
		"tanpa name":            {"code": "pro"},
		"code ber-spasi":        {"code": "pro plan", "name": "Pro"},
		"harga negatif":         {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly", "months": 1, "price": -1}}},
		"harga 3 desimal":       {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly", "months": 1, "price": "1.234"}}},
		"harga bukan angka":     {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly", "months": 1, "price": "gratis"}}},
		"harga notasi e":        {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly", "months": 1, "price": json.RawMessage(`1e5`)}}},
		"siklus tanpa months":   {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly"}}},
		"siklus 121 bulan":      {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly", "months": 121}}},
		"code siklus tak valid": {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "1 Bulan", "months": 1}}},
		"siklus ganda": {"code": "pro", "name": "Pro", "cycles": []any{
			map[string]any{"code": "monthly", "months": 1}, map[string]any{"code": "monthly", "months": 1}}},
		"semua siklus nonaktif":   {"code": "pro", "name": "Pro", "cycles": []any{map[string]any{"code": "monthly", "months": 1, "is_active": false}}},
		"price_model tak dikenal": {"code": "pro", "name": "Pro", "price_model": "tiered"},
		"per_unit tanpa benefit":  {"code": "pro", "name": "Pro", "price_model": "per_unit"},
		"trial negatif":           {"code": "pro", "name": "Pro", "trial_days": -1},
		"trial 366 hari":          {"code": "pro", "name": "Pro", "trial_days": 366},
		"self-service tak publik": {"code": "pro", "name": "Pro", "self_service": true, "is_public": false},
		"default nonaktif":        {"code": "pro", "name": "Pro", "is_default": true, "is_active": false},
		"currency 2 huruf":        {"code": "pro", "name": "Pro", "currency": "RP"},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.POST(plansPath(solID), body, adminHeader()).Code)
		})
	}
}

func TestPlan_Create_SolutionNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.POST(plansPath(uuid.NewString()), map[string]any{"code": "pro", "name": "Pro"}, adminHeader()).Code)
}

func TestPlan_Create_Duplicate(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	mustCreatePlan(t, solID, "pro", nil)
	assert.Equal(t, 409, testSrv.POST(plansPath(solID), map[string]any{"code": "PRO", "name": "Lagi"}, adminHeader()).Code)
}

func TestPlan_Create_Success(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	w := testSrv.POST(plansPath(solID), map[string]any{
		"code": "Pro", "name": "Pro", "currency": "idr", "trial_days": 14, "self_service": true, "sort_order": 2,
		"cycles": []any{
			map[string]any{"code": "yearly", "months": 12, "price": 150000.5},
			map[string]any{"code": "quarterly", "months": 3, "price": "40000"},
		},
	}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())

	var got planData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, solID, got.SolutionID)
	assert.Equal(t, "pro", got.Code)
	assert.Equal(t, "IDR", got.Currency)
	assert.Equal(t, "flat", got.PriceModel)
	assert.Equal(t, 14, got.TrialDays)
	assert.Equal(t, 2, got.SortOrder)
	assert.True(t, got.IsPublic)
	assert.True(t, got.SelfService)
	require.Len(t, got.Cycles, 2)
	assert.Equal(t, "quarterly", got.Cycles[0].Code, "urut dari yang terpendek")
	assert.Equal(t, "150000.50", got.Cycles[1].Price)
	assert.True(t, got.IsActive)

	var dbPrice string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT price::text FROM plan_cycles WHERE plan_id = $1 AND code = 'yearly'`, got.ID).Scan(&dbPrice))
	assert.Equal(t, "150000.50", dbPrice)
}

func TestPlan_Create_Success_Defaults(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	w := testSrv.POST(plansPath(solID), map[string]any{"code": "free", "name": "Free"}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got planData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "IDR", got.Currency)
	require.Len(t, got.Cycles, 1)
	assert.Equal(t, "monthly", got.Cycles[0].Code)
	assert.Equal(t, 1, got.Cycles[0].Months)
	assert.Equal(t, "0.00", got.Cycles[0].Price)
	assert.False(t, got.IsDefault)
}

// ── List ─────────────────────────────────────────────────────────────────────

func TestPlan_List_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(plansPath(uuid.NewString())).Code)
}

func TestPlan_List_SolutionNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.GET(plansPath(uuid.NewString()), userHeader()).Code)
}

func TestPlan_List_NonAdminSeesOnlyActive_Sorted(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	mustCreatePlan(t, solID, "pro", map[string]any{"sort_order": 3})
	mustCreatePlan(t, solID, "basic", map[string]any{"sort_order": 2})
	mustCreatePlan(t, solID, "legacy", map[string]any{"sort_order": 1, "is_active": false})

	codes := func(h map[string]string, query string) []string {
		w := testSrv.GET(plansPath(solID)+query, h)
		require.Equal(t, 200, w.Code, w.Body.String())
		var resp struct {
			Data []planData `json:"data"`
		}
		require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
		out := []string{}
		for _, p := range resp.Data {
			out = append(out, p.Code)
		}
		return out
	}

	assert.Equal(t, []string{"basic", "pro"}, codes(userHeader(), "?is_active=false"), "filter is_active diabaikan untuk non-admin")
	assert.Equal(t, []string{"legacy", "basic", "pro"}, codes(adminHeader(), ""))
	assert.Equal(t, []string{"legacy"}, codes(adminHeader(), "?is_active=false"))
}

// ── Plan benefits ────────────────────────────────────────────────────────────

func TestPlanBenefits_Replace_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.PUT(planBenefitsPath(uuid.NewString()), map[string]any{"benefits": []any{}}).Code)
}

func TestPlanBenefits_Replace_Forbidden_NonAdmin(t *testing.T) {
	_, planID, _, _ := catalogFixture(t)
	assert.Equal(t, 403, testSrv.PUT(planBenefitsPath(planID), map[string]any{"benefits": []any{}}, userHeader()).Code)
}

func TestPlanBenefits_Replace_Forbidden_LicenseManaged(t *testing.T) {
	_, planID, _, _ := catalogFixture(t)
	w := testOnPremSrv.PUT(planBenefitsPath(planID), map[string]any{"benefits": []any{}}, adminHeader())
	assert.Equal(t, 403, w.Code, w.Body.String())
}

func TestPlanBenefits_Replace_PlanNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.PUT(planBenefitsPath(uuid.NewString()), map[string]any{"benefits": []any{}}, adminHeader()).Code)
}

func TestPlanBenefits_Replace_InvalidPayload(t *testing.T) {
	_, planID, maxEmpID, payrollID := catalogFixture(t)
	otherSolution := mustCreateSolution(t, testhelper.UniqueCode("other"))
	foreignBenefit := mustCreateBenefit(t, otherSolution, "max_employees", "integer", "sum", nil)

	tests := map[string]any{
		"tanpa field benefits":  map[string]any{},
		"benefit_id bukan uuid": map[string]any{"benefits": []any{map[string]any{"benefit_id": "x", "value": 1}}},
		"tanpa value":           map[string]any{"benefits": []any{map[string]any{"benefit_id": maxEmpID}}},
		"integer berdesimal":    map[string]any{"benefits": []any{map[string]any{"benefit_id": maxEmpID, "value": 1.5}}},
		"boolean berupa string": map[string]any{"benefits": []any{map[string]any{"benefit_id": payrollID, "value": "true"}}},
		"benefit duplikat": map[string]any{"benefits": []any{
			map[string]any{"benefit_id": maxEmpID, "value": 1}, map[string]any{"benefit_id": maxEmpID, "value": 2},
		}},
		"benefit tak dikenal":   map[string]any{"benefits": []any{map[string]any{"benefit_id": uuid.NewString(), "value": 1}}},
		"benefit solution lain": map[string]any{"benefits": []any{map[string]any{"benefit_id": foreignBenefit, "value": 1}}},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			w := testSrv.PUT(planBenefitsPath(planID), body, adminHeader())
			assert.Equal(t, 422, w.Code, w.Body.String())
		})
	}
}

func TestPlanBenefits_Replace_Success_ReplaceAllIdempotent(t *testing.T) {
	_, planID, maxEmpID, payrollID := catalogFixture(t)
	body := map[string]any{"benefits": []any{
		map[string]any{"benefit_id": maxEmpID, "value": 200},
		map[string]any{"benefit_id": payrollID, "value": true},
	}}

	for i := 0; i < 2; i++ { // PUT kedua dengan body sama menghasilkan state sama
		w := testSrv.PUT(planBenefitsPath(planID), body, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		got := decodeAssigned(t, w.Body.Bytes())
		require.Len(t, got, 2)
		assert.Equal(t, "max_employees", got[0].Code)
		assert.JSONEq(t, `200`, string(got[0].Value))
		assert.Equal(t, "payroll_module", got[1].Code)
		assert.JSONEq(t, `true`, string(got[1].Value))
	}

	// Replace-all: hanya payroll tersisa.
	w := testSrv.PUT(planBenefitsPath(planID), map[string]any{"benefits": []any{
		map[string]any{"benefit_id": payrollID, "value": false},
	}}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	got := decodeAssigned(t, w.Body.Bytes())
	require.Len(t, got, 1)
	assert.Equal(t, "payroll_module", got[0].Code)

	// Array kosong menghapus semua.
	w = testSrv.PUT(planBenefitsPath(planID), map[string]any{"benefits": []any{}}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Empty(t, decodeAssigned(t, w.Body.Bytes()))
}

func TestPlanBenefits_List_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(planBenefitsPath(uuid.NewString())).Code)
}

func TestPlanBenefits_List_NotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.GET(planBenefitsPath(uuid.NewString()), userHeader()).Code)
}

func TestPlanBenefits_List_InactivePlanHiddenFromNonAdmin(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	planID := mustCreatePlan(t, solID, "legacy", map[string]any{"is_active": false})
	assert.Equal(t, 404, testSrv.GET(planBenefitsPath(planID), userHeader()).Code)
	assert.Equal(t, 200, testSrv.GET(planBenefitsPath(planID), adminHeader()).Code)
}

func TestPlanBenefits_List_Success(t *testing.T) {
	_, planID, maxEmpID, _ := catalogFixture(t)
	require.Equal(t, 200, testSrv.PUT(planBenefitsPath(planID), map[string]any{"benefits": []any{
		map[string]any{"benefit_id": maxEmpID, "value": 50},
	}}, adminHeader()).Code)

	w := testSrv.GET(planBenefitsPath(planID), userHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	got := decodeAssigned(t, w.Body.Bytes())
	require.Len(t, got, 1)
	assert.Equal(t, maxEmpID, got[0].BenefitID)
	assert.Equal(t, "integer", got[0].ValueType)
	assert.JSONEq(t, `50`, string(got[0].Value))
}

// ── Detail, ubah, arsip ──────────────────────────────────────────────────────

func planPath(planID string) string { return "/api/v1/plans/" + planID }

func mustGetPlan(t *testing.T, planID string) planData {
	t.Helper()
	w := testSrv.GET(planPath(planID), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got planData
	testhelper.DecodeBody(t, w, &got)
	return got
}

// auditCount menghitung catatan audit aksi terhadap satu target.
func auditCount(t *testing.T, action, targetID string) int {
	t.Helper()
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE action = $1 AND target_id = $2`, action, targetID).Scan(&n))
	return n
}

func TestPlanCatalog_Unauthenticated(t *testing.T) {
	id, b := uuid.NewString(), uuid.NewString()
	assert.Equal(t, 401, testSrv.GET(planPath(id)).Code)
	assert.Equal(t, 401, testSrv.PATCH(planPath(id), map[string]any{}).Code)
	assert.Equal(t, 401, testSrv.DELETE(planPath(id)).Code)
	assert.Equal(t, 401, testSrv.PUT(planBenefitsPath(id)+"/"+b, map[string]any{"value": 1}).Code)
	assert.Equal(t, 401, testSrv.DELETE(planBenefitsPath(id)+"/"+b).Code)
	assert.Equal(t, 401, testSrv.POST(planPath(id)+"/apply", map[string]any{}).Code)
}

func TestPlanCatalog_Forbidden(t *testing.T) {
	_, planID, maxEmp, _ := catalogFixture(t)
	for name, code := range map[string]func(h map[string]string, onPrem bool) int{
		"update": func(h map[string]string, onPrem bool) int {
			return srv(onPrem).PATCH(planPath(planID), map[string]any{"name": "X"}, h).Code
		},
		"archive": func(h map[string]string, onPrem bool) int { return srv(onPrem).DELETE(planPath(planID), h).Code },
		"set benefit": func(h map[string]string, onPrem bool) int {
			return srv(onPrem).PUT(planBenefitsPath(planID)+"/"+maxEmp, map[string]any{"value": 1}, h).Code
		},
		"remove benefit": func(h map[string]string, onPrem bool) int {
			return srv(onPrem).DELETE(planBenefitsPath(planID)+"/"+maxEmp, h).Code
		},
		"apply": func(h map[string]string, onPrem bool) int {
			return srv(onPrem).POST(planPath(planID)+"/apply", map[string]any{}, h).Code
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 403, code(userHeader(), false), "bukan platform admin")
			assert.Equal(t, 403, code(adminHeader(), true), "LICENSE_MANAGED")
		})
	}
	assert.Equal(t, "Plan pro", mustGetPlan(t, planID).Name)
}

func srv(onPrem bool) *testhelper.TestServer {
	if onPrem {
		return testOnPremSrv
	}
	return testSrv
}

func TestPlanCatalog_NotFound(t *testing.T) {
	id, b := uuid.NewString(), uuid.NewString()
	assert.Equal(t, 404, testSrv.GET(planPath(id), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PATCH(planPath(id), map[string]any{"name": "X"}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.DELETE(planPath(id), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PUT(planBenefitsPath(id)+"/"+b, map[string]any{"value": 1}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.POST(planPath(id)+"/apply", map[string]any{}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.GET(planPath("bukan-uuid"), adminHeader()).Code)
}

// Plan nonaktif dan tidak publik hanya terlihat oleh yang berhak; siklus nonaktif hanya oleh admin.
func TestPlan_Visibility(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	private := mustCreatePlan(t, solID, "deal", map[string]any{"is_public": false, "cycles": []any{
		map[string]any{"code": "monthly", "months": 1}, map[string]any{"code": "yearly", "months": 12, "is_active": false},
	}})
	inactive := mustCreatePlan(t, solID, "legacy", map[string]any{"is_active": false})
	own := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "usage:write"), ""))
	otherSol := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, otherSol, "usage:write"), ""))

	for name, tt := range map[string]struct {
		h              map[string]string
		private, count int
		cycles         int
	}{
		"admin":         {adminHeader(), 200, 2, 2},
		"user":          {userHeader(), 404, 0, 0},
		"solution":      {own, 200, 1, 1},
		"solution lain": {other, 404, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			w := testSrv.GET(planPath(private), tt.h)
			require.Equal(t, tt.private, w.Code, w.Body.String())
			assert.Equal(t, tt.private, testSrv.GET(planBenefitsPath(private), tt.h).Code)
			if tt.private == 200 {
				var got planData
				testhelper.DecodeBody(t, w, &got)
				assert.Len(t, got.Cycles, tt.cycles)
			}
			w = testSrv.GET(plansPath(solID), tt.h)
			var list []planData
			testhelper.DecodeBody(t, w, &list)
			assert.Len(t, list, tt.count)
			for _, p := range list {
				if p.ID == private {
					assert.Len(t, p.Cycles, tt.cycles)
				}
			}
		})
	}
	assert.Equal(t, 404, testSrv.GET(planPath(inactive), own).Code)
}

func TestPlan_Update_Success(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	planID := mustCreatePlan(t, solID, "pro", map[string]any{"description": "lama"})
	seats := mustCreateBenefit(t, solID, "seats", "integer", "sum", nil)

	w := testSrv.PATCH(planPath(planID), map[string]any{
		"name": "Pro Plus", "description": "", "price_model": "per_unit", "unit_benefit_id": seats, "trial_days": 7,
		"cycles": []any{map[string]any{"code": "yearly", "months": 12, "price": "900"}},
	}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())

	got := mustGetPlan(t, planID)
	assert.Equal(t, "pro", got.Code)
	assert.Equal(t, "Pro Plus", got.Name)
	assert.Nil(t, got.Description)
	assert.Equal(t, "per_unit", got.PriceModel)
	assert.Equal(t, seats, *got.UnitBenefitID)
	assert.Equal(t, 7, got.TrialDays)
	require.Len(t, got.Cycles, 2)
	assert.False(t, got.Cycles[0].IsActive, "monthly dilepas → dinonaktifkan, tidak dihapus")
	assert.Equal(t, "900.00", got.Cycles[1].Price)
	assert.Equal(t, 1, auditCount(t, "plan.created", planID))
	assert.Equal(t, 1, auditCount(t, "plan.updated", planID))
}

func TestPlan_Update_InvalidPayload(t *testing.T) {
	solID, planID, _, payroll := catalogFixture(t)
	foreign := mustCreateBenefit(t, mustCreateSolution(t, testhelper.UniqueCode("other")), "seats", "integer", "sum", nil)
	old := mustCreateBenefit(t, solID, "old_seats", "integer", "sum", nil)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/benefits/"+old, map[string]any{"status": "deprecated"}, adminHeader()).Code)
	for name, body := range map[string]map[string]any{
		"nama kosong":             {"name": " "},
		"siklus kosong":           {"cycles": []any{}},
		"masa siklus diubah":      {"cycles": []any{map[string]any{"code": "monthly", "months": 2}}},
		"unit bukan angka":        {"price_model": "per_unit", "unit_benefit_id": payroll},
		"unit solution lain":      {"price_model": "per_unit", "unit_benefit_id": foreign},
		"unit deprecated":         {"price_model": "per_unit", "unit_benefit_id": old},
		"unit tak dikenal":        {"price_model": "per_unit", "unit_benefit_id": uuid.NewString()},
		"unit tanpa per_unit":     {"unit_benefit_id": payroll},
		"self-service tak publik": {"self_service": true, "is_public": false},
		"trial":                   {"trial_days": 366},
	} {
		t.Run(name, func(t *testing.T) {
			w := testSrv.PATCH(planPath(planID), body, adminHeader())
			assert.Equal(t, 422, w.Code, w.Body.String())
		})
	}
	assert.Equal(t, 0, auditCount(t, "plan.updated", planID))
}

func TestPlan_Default_OnePerSolution(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	a := mustCreatePlan(t, solID, "a", map[string]any{"is_default": true})
	b := mustCreatePlan(t, solID, "b", map[string]any{"is_default": true})
	assert.False(t, mustGetPlan(t, a).IsDefault, "tanda default pindah")
	require.Equal(t, 200, testSrv.PATCH(planPath(a), map[string]any{"is_default": true}, adminHeader()).Code)
	assert.True(t, mustGetPlan(t, a).IsDefault)
	assert.False(t, mustGetPlan(t, b).IsDefault)

	assert.Equal(t, 409, testSrv.PATCH(planPath(a), map[string]any{"is_active": false}, adminHeader()).Code)
	w := testSrv.DELETE(planPath(a), adminHeader())
	assert.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_PLAN_IS_DEFAULT")

	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE plans SET is_default = TRUE WHERE id = $1`, b)
	assert.Error(t, err, "partial unique menolak default kedua")

	// Bersamaan: keduanya berhasil, tepat satu default tersisa.
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		for _, id := range []string{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				assert.Equal(t, 200, testSrv.PATCH(planPath(id), map[string]any{"is_default": true}, adminHeader()).Code)
			}()
		}
	}
	wg.Wait()
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM plans WHERE solution_id = $1 AND is_default`, solID).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestPlan_Archive(t *testing.T) {
	f := newSubFixture(t)
	subID := mustSubscribe(t, f.companyID, f.basicPlan)
	w := testSrv.DELETE(planPath(f.basicPlan), adminHeader())
	require.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_PLAN_IN_USE")

	require.Equal(t, 200, testSrv.POST(subscriptionPath(subID, "cancel"), nil, adminHeader()).Code)
	require.Equal(t, 200, testSrv.DELETE(planPath(f.basicPlan), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(planPath(f.basicPlan), adminHeader()).Code)
	assert.Equal(t, 1, auditCount(t, "plan.archived", f.basicPlan))
	mustCreatePlan(t, f.solutionID, "basic", nil) // code bebas dipakai lagi

	w = testSrv.GET(subscriptionsPath(f.companyID), adminHeader())
	require.Equal(t, 200, w.Code)
	assert.Contains(t, w.Body.String(), f.basicPlan, "histori subscription tetap terbaca")
}

// Arsip dan subscribe bersamaan: plan terarsip tidak boleh punya subscription hidup.
func TestPlan_Archive_ConcurrentSubscribe(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	for i := 0; i < 30; i++ {
		planID := mustCreatePlan(t, solID, "p", nil)
		company := mustCreateCompany(t, adminHeader())
		var (
			wg           sync.WaitGroup
			arch, subscr int
		)
		wg.Add(2)
		go func() { defer wg.Done(); arch = testSrv.DELETE(planPath(planID), adminHeader()).Code }()
		go func() {
			defer wg.Done()
			subscr = testSrv.POST(subscriptionsPath(company), map[string]any{"plan_id": planID}, adminHeader()).Code
		}()
		wg.Wait()
		assert.Contains(t, [][2]int{{200, 422}, {409, 201}}, [2]int{arch, subscr})
		if subscr == 201 {
			_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE subscriptions SET status = 'canceled' WHERE company_id = $1`, company)
			require.NoError(t, err)
			require.Equal(t, 200, testSrv.DELETE(planPath(planID), adminHeader()).Code)
		}
	}
}

// ── Satu benefit ─────────────────────────────────────────────────────────────

func TestPlanBenefit_SetAndRemove(t *testing.T) {
	_, planID, maxEmp, payroll := catalogFixture(t)
	one := func(id string) string { return planBenefitsPath(planID) + "/" + id }

	require.Equal(t, 200, testSrv.PUT(one(payroll), map[string]any{"value": true}, adminHeader()).Code)
	for _, v := range []int{5, 9} {
		w := testSrv.PUT(one(maxEmp), map[string]any{"value": v}, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		got := decodeAssigned(t, w.Body.Bytes())
		require.Len(t, got, 2)
		assert.JSONEq(t, strconv.Itoa(v), string(got[0].Value))
	}
	w := testSrv.DELETE(one(maxEmp), adminHeader())
	require.Equal(t, 200, w.Code)
	assert.Len(t, decodeAssigned(t, w.Body.Bytes()), 1, "benefit lain tidak tersentuh")
	assert.Equal(t, 404, testSrv.DELETE(one(maxEmp), adminHeader()).Code)
	assert.Equal(t, 4, auditCount(t, "plan.benefits_changed", planID))

	foreign := mustCreateBenefit(t, mustCreateSolution(t, testhelper.UniqueCode("other")), "max_employees", "integer", "sum", nil)
	for name, req := range map[string]struct {
		id   string
		body map[string]any
	}{
		"tanpa value":   {maxEmp, map[string]any{}},
		"null":          {maxEmp, map[string]any{"value": nil}},
		"salah tipe":    {maxEmp, map[string]any{"value": "10"}},
		"solution lain": {foreign, map[string]any{"value": 1}},
		"tak dikenal":   {uuid.NewString(), map[string]any{"value": 1}},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.PUT(one(req.id), req.body, adminHeader()).Code)
		})
	}
}

// ── Apply ────────────────────────────────────────────────────────────────────

type applyData struct {
	DryRun        bool `json:"dry_run"`
	Subscriptions int  `json:"subscriptions"`
	Changed       int  `json:"changed"`
	ReducedCount  int  `json:"reduced_count"`
	Reduced       []struct {
		SubscriptionID string `json:"subscription_id"`
		CompanyID      string `json:"company_id"`
		CompanyName    string `json:"company_name"`
		Benefits       []struct {
			Code string          `json:"code"`
			From json.RawMessage `json:"from"`
			To   json.RawMessage `json:"to"`
		} `json:"benefits"`
	} `json:"reduced"`
}

func mustApply(t *testing.T, planID string, dryRun bool) applyData {
	t.Helper()
	w := testSrv.POST(planPath(planID)+"/apply", map[string]any{"dry_run": dryRun}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got applyData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestPlan_Apply(t *testing.T) {
	f := newSubFixture(t)
	subID := mustSubscribe(t, f.companyID, f.basicPlan)
	addon := addonFixture(t, f) // +50 karyawan
	require.Equal(t, 201, testSrv.POST(subscriptionPath(subID, "addons"), map[string]any{"addon_id": addon, "quantity": 1}, adminHeader()).Code)
	otherCompany := mustCreateCompany(t, adminHeader())
	otherSub := mustSubscribe(t, otherCompany, f.proPlan)
	canceledCompany := mustCreateCompany(t, adminHeader())
	canceled := mustSubscribe(t, canceledCompany, f.basicPlan)
	require.Equal(t, 200, testSrv.POST(subscriptionPath(canceled, "cancel"), nil, adminHeader()).Code)

	assert.Equal(t, 0, mustApply(t, f.basicPlan, false).Changed, "belum ada perubahan")

	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 4, f.payroll: true})
	events := countEvents(t, "entitlement.changed", f.companyID)
	var before planPeriod
	before.load(t, subID)

	got := mustApply(t, f.basicPlan, true)
	assert.True(t, got.DryRun)
	assert.Equal(t, 1, got.Subscriptions)
	assert.Equal(t, 1, got.Changed)
	require.Equal(t, 1, got.ReducedCount)
	require.Len(t, got.Reduced, 1)
	assert.Equal(t, subID, got.Reduced[0].SubscriptionID)
	assert.Equal(t, f.companyID, got.Reduced[0].CompanyID)
	assert.NotEmpty(t, got.Reduced[0].CompanyName)
	require.Len(t, got.Reduced[0].Benefits, 1, "payroll bertambah, bukan berkurang")
	assert.Equal(t, "max_employees", got.Reduced[0].Benefits[0].Code)
	assert.JSONEq(t, `60`, string(got.Reduced[0].Benefits[0].From), "termasuk add-on")
	assert.JSONEq(t, `54`, string(got.Reduced[0].Benefits[0].To))
	assert.Equal(t, map[string]string{f.maxEmp: "10"}, snapshotValues(t, subID, false), "dry run tidak mengubah")
	assert.Equal(t, events, countEvents(t, "entitlement.changed", f.companyID))
	assert.Equal(t, 0, auditCount(t, "plan.applied", subID))

	assert.Equal(t, 1, mustApply(t, f.basicPlan, false).Changed)
	assert.Equal(t, map[string]string{f.maxEmp: "4", f.payroll: "true"}, snapshotValues(t, subID, false))
	assert.Equal(t, map[string]string{f.maxEmp: "50"}, snapshotValues(t, subID, true), "snapshot add-on tetap")
	assert.Equal(t, events+1, countEvents(t, "entitlement.changed", f.companyID))
	assert.Equal(t, 1, auditCount(t, "plan.applied", subID))
	var after planPeriod
	after.load(t, subID)
	assert.Equal(t, before, after, "harga dan periode tidak berubah")

	assert.Equal(t, "100", snapshotValues(t, otherSub, false)[f.maxEmp], "plan lain tidak tersentuh")
	assert.Equal(t, "10", snapshotValues(t, canceled, false)[f.maxEmp], "subscription batal tidak tersentuh")

	assert.Equal(t, 0, mustApply(t, f.basicPlan, false).Changed, "pengulangan tidak mengubah apa pun")
	assert.Equal(t, 1, auditCount(t, "plan.applied", subID))

	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 5, f.payroll: true})
	got = mustApply(t, f.basicPlan, true)
	assert.Equal(t, 1, got.Changed, "hanya nilainya yang berubah")
	assert.Empty(t, got.Reduced)

	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 4})
	got = mustApply(t, f.basicPlan, true)
	assert.Equal(t, 1, got.Changed, "benefit dilepas")
	require.Len(t, got.Reduced, 1)
	assert.JSONEq(t, `null`, string(got.Reduced[0].Benefits[0].To))
}

type planPeriod struct{ start, end, price string }

func (p *planPeriod) load(t *testing.T, subID string) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT current_period_start::text, current_period_end::text, price_at_purchase::text FROM subscriptions WHERE id = $1`, subID).
		Scan(&p.start, &p.end, &p.price))
}

// ── Siklus pada subscription ─────────────────────────────────────────────────

func TestSubscription_Cycle(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	planID := mustCreatePlan(t, solID, "pro", map[string]any{"cycles": []any{
		map[string]any{"code": "monthly", "months": 1, "price": "10", "is_active": false},
		map[string]any{"code": "quarterly", "months": 3, "price": "28"},
		map[string]any{"code": "yearly", "months": 12, "price": "100"},
	}})
	company := mustCreateCompany(t, adminHeader())
	for _, cycle := range []string{"monthly", "weekly"} {
		w := testSrv.POST(subscriptionsPath(company), map[string]any{"plan_id": planID, "cycle": cycle}, adminHeader())
		require.Equal(t, 422, w.Code)
		assertErrorKey(t, w, "DOMAIN_SUBSCRIPTION_CYCLE_UNAVAILABLE")
	}
	w := testSrv.POST(subscriptionsPath(company), map[string]any{"plan_id": planID, "current_period_start": "2026-01-31T00:00:00Z"}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got subscriptionData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "quarterly", got.BillingCycle, "tanpa cycle → siklus aktif terpendek")
	assert.Equal(t, "28.00", got.PriceAtPurchase)
	assert.Equal(t, "2026-04-30", got.CurrentPeriodEnd[:10])

	change := subscriptionPath(got.ID, "change-plan")
	w = testSrv.POST(change, map[string]any{"plan_id": planID}, adminHeader())
	assertErrorKey(t, w, "DOMAIN_SUBSCRIPTION_SAME_PLAN")
	assert.Equal(t, 422, testSrv.POST(change, map[string]any{"plan_id": planID, "cycle": "quarterly"}, adminHeader()).Code)
	w = testSrv.POST(change, map[string]any{"plan_id": planID, "cycle": "yearly"}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "yearly", got.BillingCycle)
	assert.Equal(t, "100.00", got.PriceAtPurchase)
	w = testSrv.POST(change, map[string]any{"plan_id": planID}, adminHeader())
	assertErrorKey(t, w, "DOMAIN_SUBSCRIPTION_SAME_PLAN")
}

// Default solution lain tidak tersentuh, dan pembuatan default yang bersamaan tidak saling menggagalkan.
func TestPlan_Default_CreateConcurrent(t *testing.T) {
	otherDefault := mustCreatePlan(t, mustCreateSolution(t, testhelper.UniqueCode("pl")), "a", map[string]any{"is_default": true})
	solID := mustCreateSolution(t, testhelper.UniqueCode("pl"))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := testSrv.POST(plansPath(solID), map[string]any{"code": "p" + strconv.Itoa(i), "name": "P", "is_default": true}, adminHeader())
			assert.Equal(t, 201, w.Code, w.Body.String())
		}()
	}
	wg.Wait()
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM plans WHERE solution_id = $1 AND is_default`, solID).Scan(&n))
	assert.Equal(t, 1, n)
	assert.True(t, mustGetPlan(t, otherDefault).IsDefault)
}

// Subscription yang dibatalkan setelah daftar dibaca, tetapi sebelum gilirannya, tidak disentuh.
func TestPlan_Apply_CanceledMeanwhile(t *testing.T) {
	f := newSubFixture(t)
	subID := mustSubscribe(t, f.companyID, f.basicPlan)
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 4})

	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE subscriptions SET status = 'canceled' WHERE id = $1`, subID)
	require.NoError(t, err)
	done := make(chan int, 1)
	go func() {
		done <- testSrv.POST(planPath(f.basicPlan)+"/apply", map[string]any{}, adminHeader()).Code
	}()
	require.Eventually(t, func() bool { // apply menunggu kunci baris subscription
		var n int
		_ = testSrv.DB.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE '%FROM subscriptions%FOR UPDATE%'`).Scan(&n)
		return n > 0
	}, 10*time.Second, 20*time.Millisecond)
	require.NoError(t, tx.Commit())
	assert.Equal(t, 200, <-done)
	assert.Equal(t, "10", snapshotValues(t, subID, false)[f.maxEmp])
	assert.Equal(t, 0, auditCount(t, "plan.applied", subID))
}
