package recovery

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
)

// MailEnabled implements organization.AccountActivator.
func (uc *RecoveryUseCase) MailEnabled() bool { return uc.deps.Mail.Enabled() }

// IssueActivation menerbitkan tautan aktivasi (membuat password pertama) untuk akun tanpa password
// yang dibuat company. Pembatasan target sama dengan link reset.
func (uc *RecoveryUseCase) IssueActivation(ctx context.Context, actor *principal.Principal, u *entity.User, companyID, delivery, locale string) (*dto.ActivationResponse, error) {
	if u.HasPassword() || !u.IsActive() {
		return nil, domainerr.New(constant.CodeResetTargetProtected)
	}
	privileged, err := uc.canResetPrivileged(ctx, actor, companyID)
	if err != nil {
		return nil, err
	}
	ok, err := uc.linkTargetAllowed(ctx, u, companyID, privileged)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domainerr.New(constant.CodeResetTargetProtected)
	}
	sol, err := uc.actorSolution(ctx, actor)
	if err != nil {
		return nil, err
	}

	via := entity.DeliveryLink
	if delivery == string(entity.DeliveryEmail) {
		via = entity.DeliveryEmail
	}
	if err := uc.auditIssued(ctx, auditconstant.ActionUserActivationIssued, u.ID, companyID, via); err != nil {
		return nil, err
	}
	if via == entity.DeliveryEmail {
		if !uc.deps.Mail.Enabled() {
			return nil, domainerr.New(constant.CodeMailDisabled)
		}
		if u.Email.Value() == "" {
			return nil, domainerr.New(constant.CodeUserEmailMissing)
		}
		if err := uc.limit(ctx, "activation:"+u.ID); err != nil {
			return nil, err
		}
		if err := uc.sendToken(ctx, u, entity.PurposeActivation, sol, locale); err != nil {
			return nil, err
		}
		return &dto.ActivationResponse{Delivery: delivery, ExpiresAt: uc.now().UTC().Add(uc.deps.InvitationTTL)}, nil
	}

	raw, hash, err := newToken()
	if err != nil {
		return nil, err
	}
	t := entity.NewUserToken(u.ID, entity.PurposeActivation, hash, uc.deps.InvitationTTL, uc.now())
	t.DeliveredVia, t.CompanyID, t.AllowPrivileged = entity.DeliveryLink, &companyID, privileged
	if sol != nil {
		t.SolutionID = &sol.ID
	}
	if err := uc.deps.Tokens.Create(ctx, t); err != nil {
		return nil, err
	}
	link := uc.link(entity.PurposeActivation, raw)
	return &dto.ActivationResponse{Delivery: string(entity.DeliveryLink), Link: &link, ExpiresAt: t.ExpiresAt}, nil
}

// SendInvitation mengirim email undangan (tanpa token; user masuk lalu menjawab di console).
// Dibatasi per user agar undangan tidak bisa dipakai membanjiri kotak masuk orang.
func (uc *RecoveryUseCase) SendInvitation(ctx context.Context, u *entity.User, companyName, locale string) error {
	if !uc.deps.Mail.Enabled() || u.Email.Value() == "" || !u.IsActive() {
		return nil
	}
	if uc.deps.LimitPerIdentifier > 0 {
		allowed, _, err := uc.deps.Limiter.Allow(ctx, "recovery:invitation:"+u.ID, uc.deps.LimitPerIdentifier, limitWindow)
		if err != nil || !allowed {
			return err
		}
	}
	return uc.deps.Mail.Enqueue(ctx, port.MailJob{
		Kind: port.MailJobMessage, Locale: locale, Template: port.MailTemplateInvitation, To: u.Email.Value(), Name: u.Name,
		App: companyName, Link: uc.deps.ConsoleURL + "/invitations",
	}, uc.now().Add(noticeTTL))
}
