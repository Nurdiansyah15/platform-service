package recovery

import (
	"context"
	"time"

	"platform-service/internal/app/audit"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/usecase/user"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/service"
	"platform-service/internal/domain/user/valueobject"
)

// registrationTTL — umur tautan pendaftaran.
const registrationTTL = 24 * time.Hour

// Register menaruh permintaan pendaftaran ke antrean. Akun tidak dicari di sini, sehingga respons
// dan waktunya sama untuk email terdaftar maupun tidak.
//
// Required — auth: publik | scope: -
func (uc *RecoveryUseCase) Register(ctx context.Context, req dto.RegisterRequest, locale string) error {
	if !uc.deps.RegistrationOpen {
		return mapRecoveryDomainError(domainerr.New(constant.CodeRegistrationDisabled))
	}
	email, err := valueobject.NewEmail(req.Email)
	if err != nil {
		return mapRecoveryDomainError(err)
	}
	if err := uc.limit(ctx, "register:"+email.Value()); err != nil {
		return err
	}
	err = uc.deps.Mail.Enqueue(ctx, port.MailJob{
		Kind: port.MailJobRegister, Identifier: email.Value(), Solution: req.Solution, Locale: locale,
	}, uc.now().Add(uc.deps.EmailTTL))
	if err != nil {
		return mapRecoveryDomainError(err)
	}
	return nil
}

// ProcessRegister mengirim tautan pendaftaran ke email baru, atau pemberitahuan ke pemilik akun
// yang sudah ada. Akun belum dibuat di sini.
//
// Required — auth: internal (worker) | scope: -
func (uc *RecoveryUseCase) ProcessRegister(ctx context.Context, job port.MailJob) error {
	if !uc.deps.RegistrationOpen {
		return nil
	}
	email, err := valueobject.NewEmail(job.Identifier)
	if err != nil {
		return err
	}
	msg := port.MailJob{Kind: port.MailJobMessage, Locale: job.Locale, To: email.Value()}
	sol := uc.solution(ctx, job.Solution)
	if sol != nil {
		msg.App = sol.Name
	}

	existing, err := uc.deps.Users.FindByEmail(ctx, email.Value())
	if err == nil {
		if !existing.IsActive() {
			return nil
		}
		msg.Template, msg.Name, msg.Link = port.MailTemplateAccountExists, existing.Name, uc.deps.ConsoleURL+"/login"
		return uc.deps.Mail.Enqueue(ctx, msg, uc.now().Add(noticeTTL))
	}
	if !isDomainCode(err, constant.CodeUserNotFound) {
		return err
	}

	raw, hash, err := newToken()
	if err != nil {
		return err
	}
	var solutionID *string
	if sol != nil {
		solutionID = &sol.ID
	}
	reg := entity.NewEmailRegistration(email, hash, solutionID, registrationTTL, uc.now())
	msg.Template, msg.Minutes = port.MailTemplateRegister, int(registrationTTL.Minutes())
	msg.Link = uc.deps.ConsoleURL + "/register/complete#token=" + raw
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Registrations.Create(ctx, reg); err != nil {
			return err
		}
		return uc.deps.Mail.Enqueue(ctx, msg, reg.ExpiresAt)
	})
}

// CompleteRegistration membuat akun dengan email yang sudah terbukti milik pendaftar. Password
// yang melanggar aturan tidak menghanguskan token.
//
// Required — auth: publik (token) | scope: -
func (uc *RecoveryUseCase) CompleteRegistration(ctx context.Context, req dto.CompleteRegistrationRequest) (*dto.RegistrationResponse, error) {
	if !uc.deps.RegistrationOpen {
		return nil, mapRecoveryDomainError(domainerr.New(constant.CodeRegistrationDisabled))
	}
	hash := hashToken(req.Token)
	reg, err := uc.deps.Registrations.FindValid(ctx, hash, uc.now())
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	email := reg.Email.Value()
	ids, err := uc.deps.Identifiers.Build(service.Change{Email: &email})
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	passwordHash, err := uc.deps.Passwords.Prepare(ctx, nil, req.Password)
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	now := uc.now()
	u, err := entity.NewUser(entity.NewUserParams{Identifiers: ids, Name: req.Name, PasswordHash: &passwordHash}, now)
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	u.MarkEmailVerified(now)

	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := uc.deps.Registrations.Consume(ctx, hash, now); err != nil {
			return err
		}
		if err := uc.deps.Users.Save(ctx, u); err != nil {
			return err
		}
		ctx = audit.WithActor(ctx, audit.UserActor(u.ID, false))
		if err := uc.deps.Audit.Record(ctx, user.AuditEntry(auditconstant.ActionUserCreated, u.ID, map[string]any{"method": "registration"})); err != nil {
			return err
		}
		return uc.deps.Passwords.Record(ctx, u.ID, passwordHash, now)
	})
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	return &dto.RegistrationResponse{UserID: u.ID, Email: email, ReturnURL: uc.returnURL(ctx, reg.SolutionID)}, nil
}
