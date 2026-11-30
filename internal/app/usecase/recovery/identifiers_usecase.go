package recovery

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/user"
	auditconstant "platform-service/internal/domain/audit/constant"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/event"
	"platform-service/internal/domain/user/service"
	"platform-service/internal/domain/user/valueobject"
)

// CompanyUpdateIdentifiers mengubah identifier login member. Mengganti email setara dengan
// mengambil alih akun, jadi pembatasan targetnya sama dengan link reset.
//
// Required — auth: user (platform admin / member dengan permission member.manage) atau service | scope: users:write
func (uc *RecoveryUseCase) CompanyUpdateIdentifiers(ctx context.Context, actor *principal.Principal, companyID, userID string,
	req dto.UpdateIdentifiersRequest, locale string) (*dto.IdentifiersResponse, error) {
	a := accessorOf(actor)
	if err := uc.deps.Access.EnsureCanAccess(ctx, a, companyID); err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	if _, err := uc.deps.Companies.FindByID(ctx, companyID); err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	if err := uc.deps.Admin.EnsurePermission(ctx, a, companyID, authzconstant.PermMemberManage, authzservice.CompanyScope(companyID)); err != nil {
		return nil, mapRecoveryDomainError(err)
	}

	var resp *dto.IdentifiersResponse
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.companyTarget(ctx, actor, companyID, userID)
		if err != nil {
			return err
		}
		privileged, err := uc.canResetPrivileged(ctx, actor, companyID)
		if err != nil {
			return err
		}
		ok, err := uc.linkTargetAllowed(ctx, u, companyID, privileged)
		if err != nil {
			return err
		}
		if !ok {
			return domainerr.New(constant.CodeResetTargetProtected)
		}
		change := service.Change{Email: req.Email, Phone: req.Phone, Username: req.Username}
		if err := uc.ApplyIdentifiers(ctx, u, change, companyID, locale); err != nil {
			return err
		}
		if err := uc.deps.Users.Save(ctx, u); err != nil {
			return err
		}
		resp = &dto.IdentifiersResponse{
			UserID: u.ID, Email: u.Email.Ptr(), Phone: u.Phone.Ptr(), Username: u.Username.Ptr(), EmailVerifiedAt: u.EmailVerifiedAt,
		}
		return uc.deps.Outbox.Append(ctx, user.Event(event.TypeUserUpdated, u))
	})
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	return resp, nil
}

// ApplyIdentifiers mengubah identifier user yang sudah dikunci. Email berubah → token hidup
// dibatalkan dan alamat lama diberi tahu. Pemanggil menyimpan user.
func (uc *RecoveryUseCase) ApplyIdentifiers(ctx context.Context, u *entity.User, change service.Change, companyID, locale string) error {
	before, old := u.Identifiers, u.Email
	now := uc.now()
	emailChanged, err := uc.deps.Identifiers.Apply(u, change, now)
	if err != nil {
		return err
	}
	if fields := changedFields(before, u.Identifiers); len(fields) > 0 {
		e := user.AuditEntry(auditconstant.ActionUserIdentifiersChanged, u.ID, map[string]any{"fields": fields})
		e.CompanyID = &companyID
		if err := uc.deps.Audit.Record(ctx, e); err != nil {
			return err
		}
	}
	if !emailChanged {
		return nil
	}
	if err := uc.deps.Tokens.InvalidateAll(ctx, u.ID, now); err != nil {
		return err
	}
	return uc.notifyOldEmail(ctx, u, old, locale)
}

// changedFields — nama identifier yang berubah; nilainya tidak masuk audit.
func changedFields(before, after entity.Identifiers) []string {
	var fields []string
	if before.Email != after.Email {
		fields = append(fields, "email")
	}
	if before.Phone != after.Phone {
		fields = append(fields, "phone")
	}
	if before.Username != after.Username {
		fields = append(fields, "username")
	}
	return fields
}

// RequestEmailChange mengirim tautan konfirmasi ke alamat baru; email akun baru berubah setelah
// dikonfirmasi. Alamat milik akun lain tidak dikirimi apa pun dan responsnya sama, agar tidak
// bisa dipakai memeriksa email terdaftar. Dipanggil di dalam transaksi dengan user terkunci.
func (uc *RecoveryUseCase) RequestEmailChange(ctx context.Context, u *entity.User, rawEmail, solutionCode, locale string) (string, error) {
	email, err := valueobject.NewEmail(rawEmail)
	if err != nil {
		return "", err
	}
	if email == u.Email {
		return "", nil
	}
	if !uc.deps.Mail.Enabled() {
		return "", domainerr.New(constant.CodeMailDisabled)
	}
	if err := uc.limit(ctx, "email-change:"+u.ID); err != nil {
		return "", err
	}
	if err := uc.deps.Audit.Record(ctx, user.AuditEntry(auditconstant.ActionUserEmailChangeRequested, u.ID, nil)); err != nil {
		return "", err
	}
	_, err = uc.deps.Users.FindByEmail(ctx, email.Value())
	if err == nil {
		return email.Value(), nil
	}
	if !isDomainCode(err, constant.CodeUserNotFound) {
		return "", err
	}
	return email.Value(), uc.sendTokenTo(ctx, u, email.Value(), entity.PurposeEmailChange, uc.solution(ctx, solutionCode), locale)
}

// notifyOldEmail memberi tahu alamat lama bahwa email akun diganti.
func (uc *RecoveryUseCase) notifyOldEmail(ctx context.Context, u *entity.User, old valueobject.Email, locale string) error {
	if old.Value() == "" || !uc.deps.Mail.Enabled() {
		return nil
	}
	return uc.deps.Mail.Enqueue(ctx, port.MailJob{
		Kind: port.MailJobMessage, Locale: locale, Template: port.MailTemplateEmailChanged, To: old.Value(), Name: u.Name,
		Link: uc.deps.ConsoleURL + "/login",
	}, uc.now().Add(noticeTTL))
}
