package organization

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/event"
	userconstant "platform-service/internal/domain/user/constant"
	userentity "platform-service/internal/domain/user/entity"
)

// AccountActivator — bagian akun dari keanggotaan (email undangan, link / email aktivasi);
// diimplementasikan usecase recovery. Dipanggil di dalam transaksi dengan user terkunci / baru.
type AccountActivator interface {
	// MailEnabled = false pada instalasi tanpa email.
	MailEnabled() bool
	// IssueActivation menerbitkan token aktivasi untuk akun tanpa password.
	IssueActivation(ctx context.Context, actor *principal.Principal, u *userentity.User, companyID, delivery, locale string) (*dto.ActivationResponse, error)
	// SendInvitation mengirim email undangan bila memungkinkan; batas pengiriman terlampaui →
	// dilewati tanpa error.
	SendInvitation(ctx context.Context, u *userentity.User, companyName, locale string) error
}

// ListInvitations menampilkan undangan yang menunggu jawaban user.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *CompanyMemberUseCase) ListInvitations(ctx context.Context, actor *principal.Principal) ([]dto.InvitationResponse, error) {
	items, err := uc.deps.CompanyQuery.ListInvitations(ctx, actor.UserID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	now := uc.now()
	for i := range items {
		items[i].Expired = items[i].ExpiresAt != nil && !now.Before(*items[i].ExpiresAt)
	}
	return items, nil
}

// AcceptInvitation menerima undangan. Email akun wajib terverifikasi (bila ada dan email aktif):
// tanpa itu, pihak yang membuat akun memakai email orang lain bisa menerima undangan atas namanya.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *CompanyMemberUseCase) AcceptInvitation(ctx context.Context, actor *principal.Principal, companyID string) (*dto.CompanyMemberResponse, error) {
	return uc.answerInvitation(ctx, actor, companyID, func(u *userentity.User, m *entity.CompanyMember, now time.Time) error {
		c, err := uc.deps.Companies.FindByID(ctx, companyID)
		if err != nil {
			return err
		}
		if !c.IsActive() {
			return domainerr.New(constant.CodeCompanyNotActive)
		}
		if err := m.Accept(now); err != nil {
			return err
		}
		if u.Email.Value() != "" && u.EmailVerifiedAt == nil && uc.deps.Accounts.MailEnabled() {
			return domainerr.New(userconstant.CodeUserEmailUnverified)
		}
		return nil
	})
}

// DeclineInvitation menolak undangan; role yang sudah disiapkan ikut dihapus.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *CompanyMemberUseCase) DeclineInvitation(ctx context.Context, actor *principal.Principal, companyID string) error {
	_, err := uc.answerInvitation(ctx, actor, companyID, func(_ *userentity.User, m *entity.CompanyMember, _ time.Time) error {
		return m.Decline()
	})
	return err
}

func (uc *CompanyMemberUseCase) answerInvitation(ctx context.Context, actor *principal.Principal, companyID string,
	answer func(u *userentity.User, m *entity.CompanyMember, now time.Time) error) (*dto.CompanyMemberResponse, error) {
	now := uc.now()
	var resp dto.CompanyMemberResponse
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		// Urutan kunci user → member, sama dengan pengiriman ulang undangan.
		u, err := uc.deps.Users.FindByIDForShare(ctx, actor.UserID)
		if err != nil {
			return err
		}
		m, err := uc.deps.Members.FindForUpdate(ctx, companyID, actor.UserID)
		if err != nil {
			if isDomainCode(err, constant.CodeMemberNotFound) {
				return domainerr.New(constant.CodeInvitationNotFound)
			}
			return err
		}
		if err := answer(u, m, now); err != nil {
			return err
		}
		resp = toMemberResponse(m, u)
		return uc.saveStatus(ctx, m, now)
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	return &resp, nil
}

// ResendInvitation memperbarui masa berlaku undangan dan mengirim ulang emailnya. Untuk akun
// tanpa password yang dibuat company ini, yang diterbitkan adalah tautan aktivasi baru.
//
// Required — auth: user (platform admin, atau member dengan permission member.manage) atau service | scope: users:write
func (uc *CompanyMemberUseCase) ResendInvitation(ctx context.Context, actor *principal.Principal, companyID, userID string,
	req dto.ResendInvitationRequest, locale string) (*dto.MemberActivationResponse, error) {
	if err := uc.ensureMemberAdmin(ctx, actor, companyID); err != nil {
		return nil, err
	}
	company, err := uc.deps.Companies.FindByID(ctx, companyID)
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	now := uc.now()
	var resp dto.MemberActivationResponse
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.deps.Users.FindByIDForUpdate(ctx, userID)
		if err != nil {
			if isDomainCode(err, userconstant.CodeUserNotFound) {
				return domainerr.New(constant.CodeMemberNotFound)
			}
			return err
		}
		m, err := uc.deps.Members.FindForUpdate(ctx, companyID, userID)
		if err != nil {
			return err
		}
		needsActivation := !u.HasPassword() && m.ControlsAccount()
		if !m.IsInvited() && !needsActivation {
			return domainerr.New(constant.CodeInvitationNotFound)
		}
		if m.IsInvited() {
			if err := m.Invite(inviterOf(actor), uc.deps.InvitationTTL, now); err != nil {
				return err
			}
			if err := uc.deps.Members.Save(ctx, m); err != nil {
				return err
			}
			if err := uc.deps.Outbox.Append(ctx, memberEvent(event.TypeCompanyMemberUpdated, m, now)); err != nil {
				return err
			}
		}
		resp.CompanyMemberResponse = toMemberResponse(m, u)
		if needsActivation {
			resp.Activation, err = uc.deps.Accounts.IssueActivation(ctx, actor, u, companyID, req.Delivery, locale)
			return err
		}
		return uc.deps.Accounts.SendInvitation(ctx, u, company.Name, locale)
	})
	if err != nil {
		return nil, mapCompanyDomainError(err)
	}
	return &resp, nil
}

// saveStatus menyimpan perubahan status beserta akibatnya (panggil di dalam transaksi): tidak
// active → sesi dilepas dari company; dikeluarkan → role dihapus; event ditulis.
func (uc *CompanyMemberUseCase) saveStatus(ctx context.Context, m *entity.CompanyMember, now time.Time) error {
	return saveMemberStatus(ctx, uc.deps, m, now)
}

// saveMemberStatus — isi saveStatus, dipakai juga ImportWriter.
func saveMemberStatus(ctx context.Context, deps OrganizationDeps, m *entity.CompanyMember, now time.Time) error {
	if err := deps.Members.Save(ctx, m); err != nil {
		return err
	}
	if !m.IsActive() {
		if err := deps.Sessions.DetachCompany(ctx, m.CompanyID, &m.UserID); err != nil {
			return err
		}
	}
	eventType := event.TypeCompanyMemberUpdated
	if m.IsRemoved() {
		if err := deps.RoleAssignments.DeleteByMember(ctx, m.CompanyID, m.UserID); err != nil {
			return err
		}
		eventType = event.TypeCompanyMemberRemoved
	}
	return deps.Outbox.Append(ctx, memberEvent(eventType, m, now))
}

// inviterOf — user pengundang; token service tidak punya user.
func inviterOf(actor *principal.Principal) *string {
	if !actor.IsUser() {
		return nil
	}
	return &actor.UserID
}

func toMemberResponse(m *entity.CompanyMember, u *userentity.User) dto.CompanyMemberResponse {
	return dto.CompanyMemberResponse{
		CompanyID: m.CompanyID, UserID: u.ID, Email: u.Email.Ptr(), Phone: u.Phone.Ptr(), Username: u.Username.Ptr(), Name: u.Name,
		Status: m.Status.String(), JoinedAt: m.JoinedAt, InvitationExpiresAt: m.InvitationExpiresAt, HasPassword: u.HasPassword(),
	}
}
