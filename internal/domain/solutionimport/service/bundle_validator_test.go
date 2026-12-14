package service_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/service"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	"platform-service/internal/testhelper"
)

// Kode negara config test; fixture phone_duplicate_normalized bergantung padanya.
var validator = service.NewBundleValidator("62")

func decodeRaw(t *testing.T, raw []byte) vo.Bundle {
	t.Helper()
	b, errs, err := vo.DecodeBundle(raw)
	require.NoError(t, err)
	require.Empty(t, errs, "bundle uji harus lolos decoder")
	return b
}

func fixture(t *testing.T, name string, fn func(m map[string]any)) vo.Bundle {
	t.Helper()
	raw := testhelper.ImportFixture(t, name)
	if fn != nil {
		var m map[string]any
		require.NoError(t, json.Unmarshal(raw, &m))
		fn(m)
		var err error
		raw, err = json.Marshal(m)
		require.NoError(t, err)
	}
	return decodeRaw(t, raw)
}

func assignments(m map[string]any) []any { return m["assignments"].([]any) }

func TestValidate_ValidFixtures(t *testing.T) {
	for _, name := range testhelper.ImportManifest(t).Valid {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, validator.Validate(fixture(t, name, nil)))
		})
	}
}

func TestValidate_InvalidFixtures(t *testing.T) {
	for _, c := range testhelper.ImportManifest(t).Invalid {
		if c.Stage != "validator" {
			continue
		}
		t.Run(c.File, func(t *testing.T) {
			b := decodeRaw(t, testhelper.ImportFixture(t, c.File))
			assert.Equal(t, vo.FieldErrors{{Path: c.Path, Code: constant.FieldCode(c.Code)}}, validator.Validate(b))
		})
	}
}

func TestValidate_ScopeValuesOfBundleRole(t *testing.T) {
	// Role 8 memakai scope branch dan warehouse: keduanya wajib diberi nilai.
	b := fixture(t, "valid/full.json", func(m map[string]any) {
		delete(assignments(m)[3].(map[string]any)["scope_values"].(map[string]any), "warehouse")
	})
	assert.Equal(t, vo.FieldErrors{{Path: "assignments[3].scope_values", Code: constant.ScopeValuesIncomplete}}, validator.Validate(b))

	// Role 7 hanya memakai branch: kunci lain ditolak.
	b = fixture(t, "valid/full.json", func(m map[string]any) {
		assignments(m)[1].(map[string]any)["scope_values"].(map[string]any)["warehouse"] = map[string]any{"value": "WH-1"}
	})
	assert.Equal(t, vo.FieldErrors{{Path: "assignments[1].scope_values.warehouse", Code: constant.ScopeNotAllowed}}, validator.Validate(b))

	// Role sistem tidak dikenal validator: scope-nya diperiksa platform, bukan di sini.
	b = fixture(t, "valid/full.json", func(m map[string]any) {
		assignments(m)[0].(map[string]any)["scope_values"] = map[string]any{"branch": map[string]any{"ref": "31"}}
	})
	assert.Empty(t, validator.Validate(b))
}

func TestValidate_SuspendedUserMayHoldRoles(t *testing.T) {
	// users[2] (ref 103) suspended dan memegang role 8 di full.json.
	b := fixture(t, "valid/full.json", nil)
	require.Equal(t, "suspended", b.Users[2].MemberStatus)
	assert.Empty(t, validator.Validate(b))

	b = fixture(t, "valid/full.json", func(m map[string]any) {
		m["users"].([]any)[2].(map[string]any)["member_status"] = "inactive"
	})
	assert.Equal(t, vo.FieldErrors{{Path: "assignments[3].user_ref", Code: constant.AssignmentUserNotActive}}, validator.Validate(b))
}

func TestValidate_SubscriptionPeriods(t *testing.T) {
	b := fixture(t, "valid/trialing.json", func(m map[string]any) {
		m["subscription"].(map[string]any)["trial_ends_at"] = "2026-12-10T00:00:00Z" // = start
	})
	assert.Equal(t, vo.FieldErrors{{Path: "subscription.trial_ends_at", Code: constant.PeriodInvalid}}, validator.Validate(b))

	for _, trialEnd := range []string{"2026-11-20T00:00:00Z", "2026-12-05T00:00:00Z"} {
		b = fixture(t, "valid/full.json", func(m map[string]any) {
			m["subscription"].(map[string]any)["trial_ends_at"] = trialEnd
		})
		assert.Empty(t, validator.Validate(b), "active: trial yang sudah terpakai boleh kapan pun (%s)", trialEnd)
	}
}

func TestValidate_CollectsAllErrors(t *testing.T) {
	b := fixture(t, "valid/full.json", func(m map[string]any) {
		m["owners"] = []any{"104", "999"}
		m["active_branches"] = []any{"33"}
		m["branches"].([]any)[1].(map[string]any)["code"] = "B31"
	})
	assert.Equal(t, vo.FieldErrors{
		{Path: "active_branches[0]", Code: constant.BranchNotActive},
		{Path: "branches[1].code", Code: constant.BranchCodeDuplicate},
		{Path: "owners[0]", Code: constant.OwnerNotActive},
		{Path: "owners[1]", Code: constant.RefUnknown},
	}, validator.Validate(b))
}
