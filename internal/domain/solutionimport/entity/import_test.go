package entity_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	"platform-service/internal/testhelper"
)

var (
	t0       = time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	clientID = "11111111-1111-1111-1111-111111111111"
)

func newImport(t *testing.T) *entity.Import {
	t.Helper()
	b := vo.Bundle{Mode: vo.ModeCreate,
		Source:  vo.Source{System: "acme-app", Instance: "acme-cloud", ExportedAt: t0},
		Company: vo.Company{Ref: "12"}}
	i, err := entity.NewImport(entity.NewImportParams{SolutionID: "sol", CompanyID: "cmp", Bundle: b,
		BundleHash: "sha256:a", Actor: entity.Actor{ClientID: &clientID}}, t0.Add(time.Minute))
	require.NoError(t, err)
	return i
}

func TestNewImport(t *testing.T) {
	i := newImport(t)
	assert.Equal(t, entity.StatusApplied, i.Status)
	assert.Equal(t, "acme-cloud", i.SourceInstance)
	assert.Equal(t, "12", i.CompanyRef)
	assert.Equal(t, t0, i.LastExportedAt)
	assert.NotEmpty(t, i.ID)

	user := "u"
	for name, actor := range map[string]entity.Actor{"tanpa pelaku": {}, "dua pelaku": {ClientID: &clientID, UserID: &user}} {
		_, err := entity.NewImport(entity.NewImportParams{SolutionID: "s", CompanyID: "c", BundleHash: "h", Actor: actor}, t0)
		testhelper.AssertDomainError(t, err, constant.CodeImportStatusInvalid)
		_ = name
	}
}

func TestImport_RunRules(t *testing.T) {
	i := newImport(t)
	assert.True(t, i.IsReplay("sha256:a"))
	assert.False(t, i.IsReplay("sha256:b"))

	testhelper.AssertDomainError(t, i.RecordRun("sha256:b", t0.Add(-time.Second), t0), constant.CodeImportStale)
	require.NoError(t, i.RecordRun("sha256:b", t0, t0.Add(time.Hour)), "exported_at sama boleh (bundle diperbaiki tanpa ekspor ulang)")
	require.NoError(t, i.RecordRun("sha256:c", t0.Add(time.Hour), t0.Add(2*time.Hour)))
	assert.Equal(t, "sha256:c", i.LastBundleHash)
	assert.Equal(t, t0.Add(time.Hour), i.LastExportedAt)

	changed, err := i.Complete(t0.Add(3 * time.Hour))
	require.NoError(t, err)
	assert.True(t, changed)
	testhelper.AssertDomainError(t, i.EnsureCanRun(t0.Add(4*time.Hour)), constant.CodeImportAlreadyCompleted)
}

func TestImport_CompleteAndRevertAreIdempotent(t *testing.T) {
	i := newImport(t)
	changed, err := i.Complete(t0)
	require.NoError(t, err)
	assert.True(t, changed)
	require.NotNil(t, i.CompletedAt)
	changed, err = i.Complete(t0.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, changed, "complete kedua tanpa perubahan")
	assert.Equal(t, t0, *i.CompletedAt)
	_, err = i.Revert(t0)
	testhelper.AssertDomainError(t, err, constant.CodeImportAlreadyCompleted)

	i = newImport(t)
	changed, err = i.Revert(t0)
	require.NoError(t, err)
	assert.True(t, changed)
	changed, err = i.Revert(t0.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, changed)
	_, err = i.Complete(t0)
	testhelper.AssertDomainError(t, err, constant.CodeImportStatusInvalid)
	testhelper.AssertDomainError(t, i.EnsureCanRun(t0), constant.CodeImportStatusInvalid)
}
