package api_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

type timezoneData struct {
	ID       string  `json:"id"`
	Timezone *string `json:"timezone"`
}

func TestTimezone_Company(t *testing.T) {
	h, _, companyID := mustCompanyOwner(t)
	patch := func(body map[string]any) (int, *string) {
		w := testSrv.PATCH(companyPath(companyID), body, h)
		var got timezoneData
		if w.Code == 200 {
			testhelper.DecodeBody(t, w, &got)
		}
		return w.Code, got.Timezone
	}
	code, tz := patch(map[string]any{"timezone": "Asia/Jakarta"})
	require.Equal(t, 200, code)
	require.NotNil(t, tz)
	assert.Equal(t, "Asia/Jakarta", *tz)
	_, tz = patch(map[string]any{"name": "Baru"})
	assert.NotNil(t, tz, "tidak dikirim = tidak berubah")
	for _, bad := range []string{"Local", "Asia/Nowhere", "../etc/passwd", "+07:00"} {
		code, _ = patch(map[string]any{"timezone": bad})
		assert.Equal(t, 422, code, bad)
	}
	_, tz = patch(map[string]any{"timezone": ""})
	assert.Nil(t, tz, "kosong = dihapus")

	slug := testhelper.UniqueCode("tz")
	w := testSrv.POST("/api/v1/companies", map[string]any{"name": slug, "slug": slug, "timezone": "Asia/Makassar"}, adminHeader())
	require.Equal(t, 201, w.Code)
	assert.Contains(t, w.Body.String(), "Asia/Makassar")
	assert.Contains(t, testSrv.GET("/api/v1/companies?search="+slug, adminHeader()).Body.String(), "Asia/Makassar", "list")
}

func TestTimezone_Branch(t *testing.T) {
	h, _, companyID := mustCompanyOwner(t)
	w := testSrv.POST(branchesPath(companyID), map[string]any{"name": "B", "code": "B1", "timezone": "Asia/Jayapura"}, h)
	require.Equal(t, 201, w.Code, w.Body.String())
	var b timezoneData
	testhelper.DecodeBody(t, w, &b)
	assert.Contains(t, testSrv.GET(branchesPath(companyID), h).Body.String(), "Asia/Jayapura")
	assert.Equal(t, 422, testSrv.PATCH(branchPath(b.ID), map[string]any{"timezone": "X/Y"}, h).Code)
	assert.Equal(t, 422, testSrv.POST(branchesPath(companyID), map[string]any{"name": "B", "code": "B2", "timezone": "X/Y"}, h).Code)
	require.Equal(t, 200, testSrv.PATCH(branchPath(b.ID), map[string]any{"timezone": ""}, h).Code)
	assert.NotContains(t, testSrv.GET(branchPath(b.ID), h).Body.String(), "Asia/Jayapura")
}

func TestBranch_Get(t *testing.T) {
	h, _, companyID := mustCompanyOwner(t)
	id := mustCreateBranch(t, h, companyID, "G1")
	assert.Equal(t, 401, testSrv.GET(branchPath(id)).Code)
	assert.Equal(t, 404, testSrv.GET(branchPath(uuid.NewString()), h).Code)
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 404, testSrv.GET(branchPath(id), strangerH).Code, "company lain")

	w := testSrv.GET(branchPath(id), h)
	require.Equal(t, 200, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"G1"`)

	solID := mustCreateSolution(t, testhelper.UniqueCode("br"))
	read := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "org:read"), ""))
	assert.Equal(t, 200, testSrv.GET(branchPath(id), read).Code)
	write := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:read"), ""))
	assert.Equal(t, 403, testSrv.GET(branchPath(id), write).Code, "scope kurang")
}
