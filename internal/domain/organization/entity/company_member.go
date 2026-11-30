package entity

import (
	"time"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/valueobject"
)

type CompanyMember struct {
	CompanyID string
	UserID    string
	Status    valueobject.MemberStatus
	JoinedAt  time.Time

	// Terisi saat invited. ExpiresAt nil = undangan lama tanpa batas waktu.
	InvitedBy           *string
	InvitedAt           *time.Time
	InvitationExpiresAt *time.Time
	// CreatedAccount — akun dibuat bersama keanggotaan ini (bukan akun yang sudah ada).
	CreatedAccount bool
}

// NewCompanyMember membuat keanggotaan baru. status kosong → active; hanya active / invited yang
// boleh dipakai saat menambahkan member.
func NewCompanyMember(companyID, userID, status string, now time.Time) (*CompanyMember, error) {
	st, err := initialStatus(status)
	if err != nil {
		return nil, err
	}
	return &CompanyMember{CompanyID: companyID, UserID: userID, Status: st, JoinedAt: now.UTC()}, nil
}

// Rejoin menambahkan kembali member yang sebelumnya dikeluarkan (inactive). Selain itu →
// CodeMemberAlreadyExists.
func (m *CompanyMember) Rejoin(status string, now time.Time) error {
	if m.Status != valueobject.MemberStatusInactive {
		return domainerr.New(constant.CodeMemberAlreadyExists)
	}
	st, err := initialStatus(status)
	if err != nil {
		return err
	}
	m.Status = st
	m.JoinedAt = now.UTC()
	return nil
}

// Invite mengisi data undangan (atau memperbaruinya). Hanya untuk member invited.
func (m *CompanyMember) Invite(invitedBy *string, ttl time.Duration, now time.Time) error {
	if !m.IsInvited() {
		return domainerr.New(constant.CodeInvitationNotFound)
	}
	now = now.UTC()
	expires := now.Add(ttl)
	m.InvitedBy, m.InvitedAt, m.InvitationExpiresAt = invitedBy, &now, &expires
	return nil
}

// Accept mengaktifkan undangan oleh pemilik akun.
func (m *CompanyMember) Accept(now time.Time) error {
	if !m.IsInvited() {
		return domainerr.New(constant.CodeInvitationNotFound)
	}
	if m.InvitationExpired(now) {
		return domainerr.New(constant.CodeInvitationExpired)
	}
	m.setStatus(valueobject.MemberStatusActive)
	m.JoinedAt = now.UTC()
	return nil
}

// Decline menolak undangan oleh pemilik akun (boleh walau sudah kedaluwarsa).
func (m *CompanyMember) Decline() error {
	if !m.IsInvited() {
		return domainerr.New(constant.CodeInvitationNotFound)
	}
	m.setStatus(valueobject.MemberStatusInactive)
	return nil
}

// ChangeStatus mengganti status member oleh pengelola company. Menjadi active dari invited /
// inactive hanya lewat persetujuan pemilik akun; override (platform admin) melewati aturan ini.
// Mengembalikan true bila status benar-benar berubah.
func (m *CompanyMember) ChangeStatus(raw string, override bool) (bool, error) {
	st, err := valueobject.NewMemberStatus(raw)
	if err != nil {
		return false, err
	}
	if st == m.Status {
		return false, nil
	}
	if !override && !allowedTransition(m.Status, st) {
		return false, domainerr.New(constant.CodeMemberTransitionInvalid)
	}
	m.setStatus(st)
	return true, nil
}

func allowedTransition(from, to valueobject.MemberStatus) bool {
	switch from {
	case valueobject.MemberStatusActive:
		return to == valueobject.MemberStatusSuspended || to == valueobject.MemberStatusInactive
	case valueobject.MemberStatusSuspended:
		return to == valueobject.MemberStatusActive || to == valueobject.MemberStatusInactive
	case valueobject.MemberStatusInvited:
		return to == valueobject.MemberStatusInactive // undangan dibatalkan
	}
	return false
}

func (m *CompanyMember) setStatus(st valueobject.MemberStatus) {
	m.Status = st
	if st != valueobject.MemberStatusInvited {
		m.InvitedBy, m.InvitedAt, m.InvitationExpiresAt = nil, nil, nil
	}
	if st == valueobject.MemberStatusInactive {
		// Setelah keluar, company tidak lagi berkuasa atas akun yang pernah dibuatnya.
		m.CreatedAccount = false
	}
}

// IsRemoved — member dikeluarkan dari company (status inactive).
func (m *CompanyMember) IsRemoved() bool { return m.Status == valueobject.MemberStatusInactive }

func (m *CompanyMember) IsActive() bool { return m.Status == valueobject.MemberStatusActive }

func (m *CompanyMember) IsInvited() bool { return m.Status == valueobject.MemberStatusInvited }

func (m *CompanyMember) InvitationExpired(now time.Time) bool {
	return m.IsInvited() && m.InvitationExpiresAt != nil && !now.Before(*m.InvitationExpiresAt)
}

// ControlsAccount — company boleh me-reset / mengubah identifier akun: pemilik akun sudah
// menyetujui keanggotaan, atau akunnya dibuat company ini. Undangan yang belum diterima ke akun
// yang sudah ada TIDAK memberi hak apa pun atas akun itu.
func (m *CompanyMember) ControlsAccount() bool {
	return m.Status == valueobject.MemberStatusActive || m.Status == valueobject.MemberStatusSuspended ||
		(m.IsInvited() && m.CreatedAccount)
}

func initialStatus(raw string) (valueobject.MemberStatus, error) {
	switch st := valueobject.MemberStatus(raw); st {
	case "":
		return valueobject.MemberStatusActive, nil
	case valueobject.MemberStatusActive, valueobject.MemberStatusInvited:
		return st, nil
	}
	return "", domainerr.New(constant.CodeMemberStatusInvalid)
}
