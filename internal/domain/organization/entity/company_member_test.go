package entity_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	vo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/testhelper"
)

func TestCompanyMember_Transitions(t *testing.T) {
	all := []vo.MemberStatus{vo.MemberStatusInvited, vo.MemberStatusActive, vo.MemberStatusSuspended, vo.MemberStatusInactive}
	allowed := map[[2]vo.MemberStatus]bool{
		{vo.MemberStatusActive, vo.MemberStatusSuspended}:   true,
		{vo.MemberStatusActive, vo.MemberStatusInactive}:    true,
		{vo.MemberStatusSuspended, vo.MemberStatusActive}:   true,
		{vo.MemberStatusSuspended, vo.MemberStatusInactive}: true,
		{vo.MemberStatusInvited, vo.MemberStatusInactive}:   true,
	}
	for _, from := range all {
		for _, to := range all {
			m := &entity.CompanyMember{Status: from}
			changed, err := m.ChangeStatus(to.String(), false)
			switch {
			case from == to:
				assert.NoError(t, err)
				assert.False(t, changed)
			case allowed[[2]vo.MemberStatus{from, to}]:
				assert.NoError(t, err, "%s → %s", from, to)
				assert.Equal(t, to, m.Status)
			default:
				testhelper.AssertDomainError(t, err, constant.CodeMemberTransitionInvalid)
				assert.Equal(t, from, m.Status)
			}
			m = &entity.CompanyMember{Status: from}
			_, err = m.ChangeStatus(to.String(), true)
			assert.NoError(t, err, "platform admin")
		}
	}
	_, err := (&entity.CompanyMember{Status: vo.MemberStatusActive}).ChangeStatus("banned", true)
	testhelper.AssertDomainError(t, err, constant.CodeMemberStatusInvalid)
}

func TestCompanyMember_Invitation(t *testing.T) {
	now := time.Now()
	by := "admin"
	m, err := entity.NewCompanyMember("c", "u", "invited", now)
	require.NoError(t, err)
	require.NoError(t, m.Invite(&by, time.Hour, now))
	assert.False(t, m.InvitationExpired(now.Add(59*time.Minute)))
	assert.True(t, m.InvitationExpired(now.Add(time.Hour)))
	testhelper.AssertDomainError(t, m.Accept(now.Add(time.Hour)), constant.CodeInvitationExpired)
	require.NoError(t, m.Accept(now))
	assert.True(t, m.IsActive())
	assert.Nil(t, m.InvitationExpiresAt)
	testhelper.AssertDomainError(t, m.Accept(now), constant.CodeInvitationNotFound)
	testhelper.AssertDomainError(t, m.Decline(), constant.CodeInvitationNotFound)
	testhelper.AssertDomainError(t, m.Invite(&by, time.Hour, now), constant.CodeInvitationNotFound)

	// Undangan lama tanpa batas waktu tetap bisa diterima.
	assert.NoError(t, (&entity.CompanyMember{Status: vo.MemberStatusInvited}).Accept(now))
}

func TestCompanyMember_ControlsAccount(t *testing.T) {
	for _, tt := range []struct {
		status  vo.MemberStatus
		created bool
		want    bool
	}{
		{vo.MemberStatusActive, false, true}, {vo.MemberStatusSuspended, false, true},
		{vo.MemberStatusInvited, false, false}, {vo.MemberStatusInvited, true, true},
		{vo.MemberStatusInactive, false, false}, {vo.MemberStatusInactive, true, false},
	} {
		assert.Equal(t, tt.want, (&entity.CompanyMember{Status: tt.status, CreatedAccount: tt.created}).ControlsAccount(), "%+v", tt)
	}
	// Keluar lalu diundang lagi: company tidak lagi berkuasa atas akun yang pernah dibuatnya.
	m := &entity.CompanyMember{Status: vo.MemberStatusActive, CreatedAccount: true}
	_, err := m.ChangeStatus("inactive", false)
	require.NoError(t, err)
	require.NoError(t, m.Rejoin("invited", time.Now()))
	assert.False(t, m.ControlsAccount())
}
