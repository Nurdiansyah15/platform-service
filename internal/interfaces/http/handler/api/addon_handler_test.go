package api_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func addonsPath(solutionID string) string     { return "/api/v1/solutions/" + solutionID + "/addons" }
func addonBenefitsPath(addonID string) string { return "/api/v1/addons/" + addonID + "/benefits" }

// ── Create ───────────────────────────────────────────────────────────────────

func TestAddon_Create_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.POST(addonsPath(uuid.NewString()), map[string]any{"code": "payroll", "name": "Payroll"}).Code)
}

func TestAddon_Create_Forbidden_NonAdmin(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	assert.Equal(t, 403, testSrv.POST(addonsPath(solID), map[string]any{"code": "payroll", "name": "Payroll"}, userHeader()).Code)
}

func TestAddon_Create_Forbidden_LicenseManaged(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	w := testOnPremSrv.POST(addonsPath(solID), map[string]any{"code": "payroll", "name": "Payroll"}, adminHeader())
	require.Equal(t, 403, w.Code, w.Body.String())
	assert.Equal(t, "LICENSE_MANAGED", testhelper.DecodeError(t, w).ErrorCode)
}

func TestAddon_Create_InvalidPayload(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	tests := map[string]map[string]any{
		"tanpa name":        {"code": "payroll"},
		"code ber-spasi":    {"code": "pay roll", "name": "Payroll"},
		"harga negatif":     {"code": "payroll", "name": "Payroll", "price": "-5"},
		"billing tak valid": {"code": "payroll", "name": "Payroll", "billing_cycle": "daily"},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.POST(addonsPath(solID), body, adminHeader()).Code)
		})
	}
}

func TestAddon_Create_SolutionNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.POST(addonsPath(uuid.NewString()), map[string]any{"code": "payroll", "name": "P"}, adminHeader()).Code)
}

func TestAddon_Create_Duplicate(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	mustCreateAddon(t, solID, "payroll", nil)
	assert.Equal(t, 409, testSrv.POST(addonsPath(solID), map[string]any{"code": "PAYROLL", "name": "Lagi"}, adminHeader()).Code)

	// Code add-on boleh sama dengan code plan di solution yang sama (tabel berbeda).
	mustCreatePlan(t, solID, "payroll", nil)
}

func TestAddon_Create_Success(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	w := testSrv.POST(addonsPath(solID), map[string]any{"code": "payroll", "name": "Payroll", "price": 25000}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())

	var got planData // bentuk respons add-on identik dengan plan
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, solID, got.SolutionID)
	assert.Equal(t, "payroll", got.Code)
	assert.Equal(t, "25000.00", got.Price)
	assert.Equal(t, "IDR", got.Currency)
	assert.True(t, got.IsActive)
}

// ── List ─────────────────────────────────────────────────────────────────────

func TestAddon_List_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(addonsPath(uuid.NewString())).Code)
}

func TestAddon_List_SolutionNotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.GET(addonsPath(uuid.NewString()), userHeader()).Code)
}

func TestAddon_List_NonAdminSeesOnlyActive(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	mustCreateAddon(t, solID, "payroll", map[string]any{"price": "50000"})
	mustCreateAddon(t, solID, "attendance", map[string]any{"price": "20000"})
	mustCreateAddon(t, solID, "old", map[string]any{"is_active": false})

	codes := func(h map[string]string) []string {
		w := testSrv.GET(addonsPath(solID), h)
		require.Equal(t, 200, w.Code, w.Body.String())
		var resp struct {
			Data []planData `json:"data"`
		}
		require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
		out := []string{}
		for _, a := range resp.Data {
			out = append(out, a.Code)
		}
		return out
	}
	assert.Equal(t, []string{"attendance", "payroll"}, codes(userHeader()))
	assert.Equal(t, []string{"attendance", "old", "payroll"}, codes(adminHeader()), "old=25000 di antara 20000 dan 50000")
}

// ── Add-on benefits ──────────────────────────────────────────────────────────

func TestAddonBenefits_Replace_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.PUT(addonBenefitsPath(uuid.NewString()), map[string]any{"benefits": []any{}}).Code)
}

func TestAddonBenefits_Replace_Forbidden_NonAdmin(t *testing.T) {
	addonID := mustCreateAddon(t, mustCreateSolution(t, testhelper.UniqueCode("ad")), "payroll", nil)
	assert.Equal(t, 403, testSrv.PUT(addonBenefitsPath(addonID), map[string]any{"benefits": []any{}}, userHeader()).Code)
}

func TestAddonBenefits_Replace_Forbidden_LicenseManaged(t *testing.T) {
	addonID := mustCreateAddon(t, mustCreateSolution(t, testhelper.UniqueCode("ad")), "payroll", nil)
	assert.Equal(t, 403, testOnPremSrv.PUT(addonBenefitsPath(addonID), map[string]any{"benefits": []any{}}, adminHeader()).Code)
}

func TestAddonBenefits_Replace_NotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.PUT(addonBenefitsPath(uuid.NewString()), map[string]any{"benefits": []any{}}, adminHeader()).Code)
}

func TestAddonBenefits_Replace_InvalidPayload(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	addonID := mustCreateAddon(t, solID, "payroll", nil)
	payrollModule := mustCreateBenefit(t, solID, "payroll_module", "boolean", "any_true", nil)
	foreign := mustCreateBenefit(t, mustCreateSolution(t, testhelper.UniqueCode("other")), "payroll_module", "boolean", "any_true", nil)

	tests := map[string]any{
		"nilai salah tipe":      map[string]any{"benefits": []any{map[string]any{"benefit_id": payrollModule, "value": 1}}},
		"benefit solution lain": map[string]any{"benefits": []any{map[string]any{"benefit_id": foreign, "value": true}}},
		"tanpa benefits":        map[string]any{},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.PUT(addonBenefitsPath(addonID), body, adminHeader()).Code)
		})
	}
}

func TestAddonBenefits_Replace_And_List_Success(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ad"))
	addonID := mustCreateAddon(t, solID, "extra-employees", nil)
	maxEmp := mustCreateBenefit(t, solID, "max_employees", "integer", "sum", nil)

	w := testSrv.PUT(addonBenefitsPath(addonID), map[string]any{"benefits": []any{
		map[string]any{"benefit_id": maxEmp, "value": 50},
	}}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	got := decodeAssigned(t, w.Body.Bytes())
	require.Len(t, got, 1)
	assert.Equal(t, "max_employees", got[0].Code)

	w = testSrv.GET(addonBenefitsPath(addonID), userHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	got = decodeAssigned(t, w.Body.Bytes())
	require.Len(t, got, 1)
	assert.JSONEq(t, `50`, string(got[0].Value))
}

func TestAddonBenefits_List_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(addonBenefitsPath(uuid.NewString())).Code)
}

func TestAddonBenefits_List_InactiveAddonHiddenFromNonAdmin(t *testing.T) {
	addonID := mustCreateAddon(t, mustCreateSolution(t, testhelper.UniqueCode("ad")), "old", map[string]any{"is_active": false})
	assert.Equal(t, 404, testSrv.GET(addonBenefitsPath(addonID), userHeader()).Code)
	assert.Equal(t, 200, testSrv.GET(addonBenefitsPath(addonID), adminHeader()).Code)
}

// ── Detail, ubah, arsip ──────────────────────────────────────────────────────

func addonPath(addonID string) string { return "/api/v1/addons/" + addonID }

func TestAddonCatalog_Unauthenticated(t *testing.T) {
	id, b := uuid.NewString(), uuid.NewString()
	assert.Equal(t, 401, testSrv.GET(addonPath(id)).Code)
	assert.Equal(t, 401, testSrv.PATCH(addonPath(id), map[string]any{}).Code)
	assert.Equal(t, 401, testSrv.DELETE(addonPath(id)).Code)
	assert.Equal(t, 401, testSrv.PUT(addonBenefitsPath(id)+"/"+b, map[string]any{"value": 1}).Code)
	assert.Equal(t, 401, testSrv.DELETE(addonBenefitsPath(id)+"/"+b).Code)
}

func TestAddonCatalog_ForbiddenAndNotFound(t *testing.T) {
	addonID := mustCreateAddon(t, mustCreateSolution(t, testhelper.UniqueCode("ad")), "payroll", nil)
	b := uuid.NewString()
	for _, tt := range []struct {
		h      map[string]string
		onPrem bool
		id     string
		want   int
	}{
		{userHeader(), false, addonID, 403}, {adminHeader(), true, addonID, 403}, {adminHeader(), false, uuid.NewString(), 404},
	} {
		s := srv(tt.onPrem)
		assert.Equal(t, tt.want, s.PATCH(addonPath(tt.id), map[string]any{"name": "X"}, tt.h).Code)
		assert.Equal(t, tt.want, s.DELETE(addonPath(tt.id), tt.h).Code)
		assert.Equal(t, tt.want, s.PUT(addonBenefitsPath(tt.id)+"/"+b, map[string]any{"value": 1}, tt.h).Code)
		assert.Equal(t, tt.want, s.DELETE(addonBenefitsPath(tt.id)+"/"+b, tt.h).Code)
	}
	assert.Equal(t, 404, testSrv.GET(addonPath(uuid.NewString()), adminHeader()).Code)
}

func TestAddon_GetAndUpdate(t *testing.T) {
	addonID := mustCreateAddon(t, mustCreateSolution(t, testhelper.UniqueCode("ad")), "payroll", nil)
	for name, body := range map[string]map[string]any{
		"nama kosong": {"name": " "}, "harga": {"price": "-1"}, "siklus": {"billing_cycle": "weekly"}, "currency": {"currency": "1DR"},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 422, testSrv.PATCH(addonPath(addonID), body, adminHeader()).Code)
		})
	}
	require.Equal(t, 200, testSrv.PATCH(addonPath(addonID), map[string]any{"name": "Payroll Plus"}, adminHeader()).Code)
	w := testSrv.GET(addonPath(addonID), userHeader())
	require.Equal(t, 200, w.Code)
	var got planData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "Payroll Plus", got.Name)
	assert.Equal(t, "25000.00", got.Price, "harga tidak dikirim → tetap")

	require.Equal(t, 200, testSrv.PATCH(addonPath(addonID), map[string]any{"price": 30000, "is_active": false}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(addonPath(addonID), userHeader()).Code, "nonaktif disembunyikan dari non-admin")
	testhelper.DecodeBody(t, testSrv.GET(addonPath(addonID), adminHeader()), &got)
	assert.Equal(t, "30000.00", got.Price)
	assert.Equal(t, 1, auditCount(t, "addon.created", addonID))
	assert.Equal(t, 2, auditCount(t, "addon.updated", addonID))
}

func TestAddon_Archive(t *testing.T) {
	f := newSubFixture(t)
	addonID := addonFixture(t, f)
	subID := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 201, testSrv.POST(subscriptionPath(subID, "addons"), map[string]any{"addon_id": addonID, "quantity": 1}, adminHeader()).Code)
	w := testSrv.DELETE(addonPath(addonID), adminHeader())
	require.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_ADDON_IN_USE")

	require.Equal(t, 200, testSrv.POST(subscriptionPath(subID, "cancel"), nil, adminHeader()).Code)
	require.Equal(t, 200, testSrv.DELETE(addonPath(addonID), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(addonPath(addonID), adminHeader()).Code)
	assert.Equal(t, 1, auditCount(t, "addon.archived", addonID))
}

// Arsip dan pemasangan bersamaan: add-on terarsip tidak boleh terpasang di subscription hidup.
func TestAddon_Archive_ConcurrentAttach(t *testing.T) {
	f := newSubFixture(t)
	subID := mustSubscribe(t, f.companyID, f.basicPlan)
	for i := 0; i < 30; i++ {
		addonID := mustCreateAddon(t, f.solutionID, "ad", nil)
		var (
			wg           sync.WaitGroup
			arch, attach int
		)
		wg.Add(2)
		go func() { defer wg.Done(); arch = testSrv.DELETE(addonPath(addonID), adminHeader()).Code }()
		go func() {
			defer wg.Done()
			attach = testSrv.POST(subscriptionPath(subID, "addons"), map[string]any{"addon_id": addonID}, adminHeader()).Code
		}()
		wg.Wait()
		assert.Contains(t, [][2]int{{200, 422}, {409, 201}}, [2]int{arch, attach})
		_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE subscription_addons SET status = 'canceled' WHERE addon_id = $1`, addonID)
		require.NoError(t, err)
		if arch == 409 {
			require.Equal(t, 200, testSrv.DELETE(addonPath(addonID), adminHeader()).Code)
		}
	}
}

func TestAddonBenefit_SetAndRemove(t *testing.T) {
	f := newSubFixture(t)
	addonID := mustCreateAddon(t, f.solutionID, "extra", nil)
	one := addonBenefitsPath(addonID) + "/" + f.maxEmp
	for _, v := range []string{"5", "9"} {
		w := testSrv.PUT(one, map[string]any{"value": json.RawMessage(v)}, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		got := decodeAssigned(t, w.Body.Bytes())
		require.Len(t, got, 1)
		assert.JSONEq(t, v, string(got[0].Value))
	}
	assert.Equal(t, 422, testSrv.PUT(one, map[string]any{"value": true}, adminHeader()).Code)
	assert.Equal(t, 200, testSrv.DELETE(one, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.DELETE(one, adminHeader()).Code)
	assert.Equal(t, 3, auditCount(t, "addon.benefits_changed", addonID))
}
