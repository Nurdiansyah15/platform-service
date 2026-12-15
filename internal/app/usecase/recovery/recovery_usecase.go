// Package recovery berisi pemulihan akun: lupa & reset password, reset oleh company, dan
// verifikasi email.
package recovery

import (
	"context"
	"strings"
	"time"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/audit"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/password"
	"platform-service/internal/app/usecase/session"
	"platform-service/internal/app/usecase/user"
	auditconstant "platform-service/internal/domain/audit/constant"
	sessionevent "platform-service/internal/domain/authsession/event"
	authzconstant "platform-service/internal/domain/authz/constant"
	authzrepo "platform-service/internal/domain/authz/repository"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgrepo "platform-service/internal/domain/organization/repository"
	orgservice "platform-service/internal/domain/organization/service"
	solutionentity "platform-service/internal/domain/solution/entity"
	solutionrepo "platform-service/internal/domain/solution/repository"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/event"
	userrepo "platform-service/internal/domain/user/repository"
	"platform-service/internal/domain/user/service"
)

type RecoveryDeps struct {
	Identifiers   service.Identifiers
	Tx            port.Transactor
	Outbox        port.EventOutbox
	Audit         port.AuditLog
	Users         userrepo.UserRepository
	Tokens        userrepo.UserTokenRepository
	Registrations userrepo.EmailRegistrationRepository
	// RegistrationOpen — pendaftaran mandiri dibuka (lihat config.RegistrationOpen).
	RegistrationOpen bool
	Passwords        *password.Manager
	Revoker          *session.Revoker
	Guard            port.LoginGuard
	Limiter          port.RateLimiter
	Mail             port.MailQueue
	Companies        orgrepo.CompanyRepository
	Members          orgrepo.CompanyMemberRepository
	Access           *orgservice.AccessPolicy
	Admin            *authzservice.CompanyAdminPolicy
	Console          authzservice.ConsoleSolution
	Assignments      authzrepo.RoleAssignmentRepository
	Grants           authzrepo.AssignedGrantReader
	Solutions        solutionrepo.SolutionRepository

	ConsoleURL string
	// EmailTTL — umur token yang dikirim lewat email; LinkTTL — link yang diserahkan admin.
	EmailTTL, LinkTTL time.Duration
	// InvitationTTL — umur tautan aktivasi.
	InvitationTTL time.Duration
	// LimitPerIdentifier — permintaan email per identifier per jam (0 = tidak dibatasi).
	LimitPerIdentifier int
}

const (
	limitWindow = time.Hour
	// noticeTTL — pemberitahuan tanpa token boleh terlambat.
	noticeTTL = 24 * time.Hour
)

type RecoveryUseCase struct {
	deps RecoveryDeps
	now  func() time.Time
}

func NewRecoveryUseCase(deps RecoveryDeps) *RecoveryUseCase {
	deps.ConsoleURL = strings.TrimRight(deps.ConsoleURL, "/")
	return &RecoveryUseCase{deps: deps, now: time.Now}
}

// Policy menampilkan aturan password untuk form.
//
// Required — auth: publik | scope: -
func (uc *RecoveryUseCase) Policy() dto.PasswordPolicyResponse {
	p := uc.deps.Passwords.Policy()
	return dto.PasswordPolicyResponse{
		MinLength: p.MinLength, MaxBytes: constant.PasswordMaxLength,
		PassphraseMinLength: constant.PassphraseMinLength, History: p.History,
		RegistrationOpen: uc.deps.RegistrationOpen,
	}
}

// Forgot menaruh permintaan lupa password ke antrean. Akun tidak dicari di sini, sehingga
// respons dan waktunya sama untuk akun yang ada maupun tidak.
//
// Required — auth: publik | scope: -
func (uc *RecoveryUseCase) Forgot(ctx context.Context, req dto.ForgotPasswordRequest, locale string) error {
	identifier := uc.deps.Identifiers.Key(req.Identifier)
	if err := uc.limit(ctx, "forgot:"+identifier); err != nil {
		return err
	}
	if !uc.deps.Mail.Enabled() {
		return nil
	}
	err := uc.deps.Mail.Enqueue(ctx, port.MailJob{
		Kind: port.MailJobForgot, Identifier: identifier, Solution: req.Solution, Locale: locale,
	}, uc.now().Add(uc.deps.EmailTTL))
	if err != nil {
		return mapRecoveryDomainError(err)
	}
	return nil
}

// ProcessForgot mencari akun dan mengirim link reset. Akun tidak ada, tidak aktif, atau tanpa
// email diabaikan. Username dan telepon hanya menunjuk akun; tautannya selalu ke email akun.
//
// Required — auth: internal (worker) | scope: -
func (uc *RecoveryUseCase) ProcessForgot(ctx context.Context, job port.MailJob) error {
	found, err := uc.deps.Identifiers.Find(ctx, uc.deps.Users, job.Identifier)
	if err != nil {
		if isDomainCode(err, constant.CodeUserNotFound) {
			return nil
		}
		return err
	}
	sol := uc.solution(ctx, job.Solution)
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.deps.Users.FindByIDForUpdate(ctx, found.ID)
		if err != nil {
			return err
		}
		// Identifier dapat berubah sejak permintaan dibuat.
		if !u.IsActive() || u.Identifiers != found.Identifiers || u.Email.Value() == "" {
			return nil
		}
		if err := uc.auditIssued(ctx, auditconstant.ActionUserResetIssued, u.ID, "", entity.DeliveryEmail); err != nil {
			return err
		}
		return uc.sendToken(ctx, u, entity.PurposePasswordReset, sol, job.Locale)
	})
}

// Reset menyetel password baru dengan token reset atau aktivasi. Semua sesi dicabut, lockout
// dibuka, dan token lain dibatalkan.
//
// Required — auth: publik (token) | scope: -
func (uc *RecoveryUseCase) Reset(ctx context.Context, req dto.ResetPasswordRequest) (*dto.ResetPasswordResponse, error) {
	hash := hashToken(req.Token)
	invalid := domainerr.New(constant.CodeUserTokenInvalid)

	// Diperiksa dulu tanpa dikonsumsi: password yang melanggar aturan tidak menghanguskan token.
	tok, err := uc.deps.Tokens.FindValid(ctx, hash, uc.now())
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	if !isPasswordToken(tok) {
		return nil, mapRecoveryDomainError(invalid)
	}
	u, err := uc.deps.Users.FindByID(ctx, tok.UserID)
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	newHash, err := uc.deps.Passwords.Prepare(ctx, u, req.NewPassword)
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}

	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		// Kunci user lebih dulu (urutan yang sama dengan penerbitan token). Kunci ini juga
		// menahan penambahan membership baru sampai reset selesai.
		u, err := uc.deps.Users.FindByIDForUpdate(ctx, tok.UserID)
		if err != nil {
			return err
		}
		now := uc.now()
		tok, err := uc.deps.Tokens.Consume(ctx, hash, now)
		if err != nil {
			return err
		}
		if !u.IsActive() {
			return invalid
		}
		switch tok.DeliveredVia {
		case entity.DeliveryEmail:
			if *tok.Email != u.Email.Value() {
				return invalid
			}
			u.MarkEmailVerified(now)
		case entity.DeliveryLink:
			// Keadaan dapat berubah sejak link diterbitkan, mis. user bergabung ke company lain.
			ok, err := uc.linkTargetAllowed(ctx, u, *tok.CompanyID, issuerFrom(tok))
			if err != nil {
				return err
			}
			if !ok {
				return invalid
			}
		}
		// Pemegang token bertindak sebagai pemilik akun.
		ctx = audit.WithActor(ctx, audit.UserActor(u.ID, u.IsPlatformAdmin))
		e := user.AuditEntry(auditconstant.ActionUserPasswordChanged, u.ID, map[string]any{"method": string(tok.Purpose), "delivery": string(tok.DeliveredVia)})
		e.CompanyID = tok.CompanyID
		if err := uc.deps.Audit.Record(ctx, e); err != nil {
			return err
		}
		u.SetPassword(newHash, now)
		if err := uc.deps.Users.Save(ctx, u); err != nil {
			return err
		}
		if err := uc.deps.Passwords.Record(ctx, u.ID, newHash, now); err != nil {
			return err
		}
		if err := uc.deps.Tokens.InvalidateAll(ctx, u.ID, now); err != nil {
			return err
		}
		if err := uc.deps.Revoker.User(ctx, u.ID, "", sessionevent.ReasonPasswordReset, now); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx, user.Event(event.TypeUserUpdated, u))
	})
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	if err := uc.deps.Guard.Clear(ctx, port.UserGuardKey(u.ID)); err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	return &dto.ResetPasswordResponse{ReturnURL: uc.returnURL(ctx, tok.SolutionID)}, nil
}

// SendVerification mengirim link verifikasi ke email user. Sudah terverifikasi → tidak ada efek.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *RecoveryUseCase) SendVerification(ctx context.Context, actor *principal.Principal, locale string) error {
	if err := uc.limit(ctx, "verify:"+actor.UserID); err != nil {
		return err
	}
	if !uc.deps.Mail.Enabled() {
		return mapRecoveryDomainError(domainerr.New(constant.CodeMailDisabled))
	}
	sol := uc.solution(ctx, actor.SolutionCode)
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.deps.Users.FindByIDForUpdate(ctx, actor.UserID)
		if err != nil || u.EmailVerifiedAt != nil {
			return err
		}
		if u.Email.Value() == "" {
			return domainerr.New(constant.CodeUserEmailMissing)
		}
		return uc.sendToken(ctx, u, entity.PurposeEmailVerification, sol, locale)
	})
	if err != nil {
		return mapRecoveryDomainError(err)
	}
	return nil
}

// VerifyEmail menandai email terverifikasi, atau mengaktifkan email baru yang diminta user.
//
// Required — auth: publik (token) | scope: -
func (uc *RecoveryUseCase) VerifyEmail(ctx context.Context, req dto.VerifyEmailRequest, locale string) (*dto.ResetPasswordResponse, error) {
	hash := hashToken(req.Token)
	invalid := domainerr.New(constant.CodeUserTokenInvalid)
	tok, err := uc.deps.Tokens.FindValid(ctx, hash, uc.now())
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	if tok.Purpose != entity.PurposeEmailVerification && tok.Purpose != entity.PurposeEmailChange {
		return nil, mapRecoveryDomainError(invalid)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.deps.Users.FindByIDForUpdate(ctx, tok.UserID)
		if err != nil {
			return err
		}
		now := uc.now()
		if _, err := uc.deps.Tokens.Consume(ctx, hash, now); err != nil {
			return err
		}
		if !u.IsActive() {
			return invalid
		}
		ctx = audit.WithActor(ctx, audit.UserActor(u.ID, u.IsPlatformAdmin))
		if tok.Purpose == entity.PurposeEmailChange {
			if err := uc.ApplyIdentifiers(ctx, u, service.Change{Email: tok.Email}, "", locale); err != nil {
				return err
			}
		} else if *tok.Email != u.Email.Value() {
			return invalid
		}
		if err := uc.deps.Audit.Record(ctx, user.AuditEntry(auditconstant.ActionUserEmailVerified, u.ID, nil)); err != nil {
			return err
		}
		u.MarkEmailVerified(now)
		if err := uc.deps.Users.Save(ctx, u); err != nil {
			return err
		}
		return uc.deps.Outbox.Append(ctx, user.Event(event.TypeUserUpdated, u))
	})
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	return &dto.ResetPasswordResponse{ReturnURL: uc.returnURL(ctx, tok.SolutionID)}, nil
}

// CompanyReset me-reset password member oleh pengelola company: link sekali pakai yang diserahkan
// admin, atau email ke pemilik akun. Password tidak pernah diketahui admin.
//
// Platform admin tidak pernah boleh menjadi target. Untuk link berlaku juga: target bukan member
// company lain, pemegang role console hanya oleh pemegang seluruh permission platform (token
// service tidak bisa), dan pelaku lain wajib memegang semua hak target.
//
// Required — auth: user (platform admin / member dengan permission member.manage) atau service | scope: users:write
func (uc *RecoveryUseCase) CompanyReset(ctx context.Context, actor *principal.Principal, companyID, userID string,
	req dto.CompanyPasswordResetRequest, locale string) (*dto.CompanyPasswordResetResponse, error) {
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
	byEmail := req.Delivery == string(entity.DeliveryEmail)
	if byEmail && !uc.deps.Mail.Enabled() {
		return nil, mapRecoveryDomainError(domainerr.New(constant.CodeMailDisabled))
	}
	if byEmail {
		if err := uc.limit(ctx, "company-reset:"+userID); err != nil {
			return nil, err
		}
	}
	sol, err := uc.actorSolution(ctx, actor)
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}

	resp := &dto.CompanyPasswordResetResponse{Delivery: req.Delivery}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.companyTarget(ctx, actor, companyID, userID)
		if err != nil {
			return err
		}
		if byEmail {
			if u.EmailVerifiedAt == nil {
				return domainerr.New(constant.CodeUserEmailUnverified)
			}
			resp.ExpiresAt = uc.now().UTC().Add(uc.deps.EmailTTL)
			if err := uc.auditIssued(ctx, auditconstant.ActionUserResetIssued, u.ID, companyID, entity.DeliveryEmail); err != nil {
				return err
			}
			return uc.sendToken(ctx, u, entity.PurposePasswordReset, sol, locale)
		}

		by, err := uc.issuerOf(ctx, actor, companyID)
		if err != nil {
			return err
		}
		ok, err := uc.linkTargetAllowed(ctx, u, companyID, by)
		if err != nil {
			return err
		}
		if !ok {
			return domainerr.New(constant.CodeResetTargetProtected)
		}
		raw, hash, err := newToken()
		if err != nil {
			return err
		}
		t := entity.NewUserToken(u.ID, entity.PurposePasswordReset, hash, uc.deps.LinkTTL, uc.now())
		t.DeliveredVia, t.CompanyID = entity.DeliveryLink, &companyID
		setIssuer(t, by)
		if sol != nil {
			t.SolutionID = &sol.ID
		}
		if err := uc.deps.Tokens.Create(ctx, t); err != nil {
			return err
		}
		link := uc.link(entity.PurposePasswordReset, raw)
		resp.Link, resp.ExpiresAt = &link, t.ExpiresAt
		return uc.auditIssued(ctx, auditconstant.ActionUserResetIssued, u.ID, companyID, entity.DeliveryLink)
	})
	if err != nil {
		return nil, mapRecoveryDomainError(err)
	}
	return resp, nil
}

// auditIssued mencatat penerbitan link reset / aktivasi (tanpa link-nya).
func (uc *RecoveryUseCase) auditIssued(ctx context.Context, action, userID, companyID string, delivery entity.TokenDelivery) error {
	e := user.AuditEntry(action, userID, map[string]any{"delivery": string(delivery)})
	e.CompanyID = &companyID
	return uc.deps.Audit.Record(ctx, e)
}

// companyTarget memuat member yang akan diubah admin company, dengan kunci baris. Bukan member →
// 404; platform admin, akun tidak aktif, atau diri sendiri → ditolak (diri sendiri wajib lewat
// profil, yang membutuhkan password lama).
func (uc *RecoveryUseCase) companyTarget(ctx context.Context, actor *principal.Principal, companyID, userID string) (*entity.User, error) {
	u, err := uc.deps.Users.FindByIDForUpdate(ctx, userID)
	if err != nil {
		if isDomainCode(err, constant.CodeUserNotFound) {
			return nil, domainerr.New(orgconstant.CodeMemberNotFound)
		}
		return nil, err
	}
	m, err := uc.deps.Members.Find(ctx, companyID, userID)
	if err != nil {
		return nil, err
	}
	if m.IsRemoved() {
		return nil, domainerr.New(orgconstant.CodeMemberNotFound)
	}
	// Undangan yang belum diterima tidak memberi hak atas akun orang.
	if !m.ControlsAccount() || u.IsPlatformAdmin || !u.IsActive() || (actor.IsUser() && actor.UserID == u.ID) {
		return nil, domainerr.New(constant.CodeResetTargetProtected)
	}
	return u, nil
}

// issuer — pihak yang mengendalikan akun lewat link atau perubahan identifier.
type issuer struct {
	// privileged — platform admin atau pemegang seluruh permission platform.
	privileged bool
	// userID kosong = token service milik solutionID.
	userID, solutionID string
}

func (uc *RecoveryUseCase) issuerOf(ctx context.Context, actor *principal.Principal, companyID string) (issuer, error) {
	if actor.IsService() {
		return issuer{solutionID: actor.SolutionID}, nil
	}
	by := issuer{userID: actor.UserID}
	consoleID, err := uc.deps.Console.ConsoleSolutionID(ctx)
	if err != nil {
		return by, err
	}
	err = uc.deps.Admin.EnsurePlatformRoleControl(ctx, accessorOf(actor), companyID, consoleID, authzservice.CompanyScope(companyID))
	if isDomainCode(err, authzconstant.CodeAdminPermissionDenied) {
		return by, nil
	}
	by.privileged = err == nil
	return by, err
}

// setIssuer menyimpan penerbit di token link, agar haknya diperiksa lagi saat link dipakai.
func setIssuer(t *entity.UserToken, by issuer) {
	t.AllowPrivileged = by.privileged
	if by.userID != "" {
		t.IssuedByUserID = &by.userID
	}
}

func issuerFrom(t *entity.UserToken) issuer {
	by := issuer{privileged: t.AllowPrivileged}
	if t.IssuedByUserID != nil {
		by.userID = *t.IssuedByUserID
	} else if t.SolutionID != nil {
		by.solutionID = *t.SolutionID
	}
	return by
}

// linkTargetAllowed — akun hanya milik company ini dan, kecuali penerbitnya privileged, tidak
// memegang role console maupun hak yang tidak dipegang penerbit (mengambil alih akun setara dengan
// memberi hak itu ke diri sendiri). Diperiksa saat link diterbitkan dan saat dipakai.
func (uc *RecoveryUseCase) linkTargetAllowed(ctx context.Context, u *entity.User, companyID string, by issuer) (bool, error) {
	if u.IsPlatformAdmin {
		return false, nil
	}
	m, err := uc.deps.Members.Find(ctx, companyID, u.ID)
	if err != nil {
		if isDomainCode(err, orgconstant.CodeMemberNotFound) {
			return false, nil
		}
		return false, err
	}
	if !m.ControlsAccount() {
		return false, nil
	}
	shared, err := uc.deps.Members.HasOtherMembership(ctx, u.ID, companyID)
	if err != nil || shared {
		return false, err
	}
	if by.privileged {
		return true, nil
	}
	consoleID, err := uc.deps.Console.ConsoleSolutionID(ctx)
	if err != nil {
		return false, err
	}
	roles, err := uc.deps.Assignments.ListByMember(ctx, companyID, u.ID, consoleID)
	if err != nil || len(roles) > 0 {
		return false, err
	}
	return uc.coversHeldGrants(ctx, u.ID, companyID, by)
}

// coversHeldGrants — penerbit memegang seluruh hak target di company. Token service dianggap
// memegang seluruh hak solution-nya sendiri; user penerbit harus masih member active.
func (uc *RecoveryUseCase) coversHeldGrants(ctx context.Context, targetID, companyID string, by issuer) (bool, error) {
	held, err := uc.deps.Grants.AssignedGrants(ctx, companyID, targetID)
	if err != nil || len(held) == 0 {
		return err == nil, err
	}
	if by.userID == "" {
		for _, h := range held {
			if h.SolutionID != by.solutionID {
				return false, nil
			}
		}
		return true, nil
	}
	m, err := uc.deps.Members.Find(ctx, companyID, by.userID)
	if err != nil {
		if isDomainCode(err, orgconstant.CodeMemberNotFound) {
			return false, nil
		}
		return false, err
	}
	if !m.IsActive() {
		return false, nil
	}
	return uc.deps.Admin.CoversGrants(ctx, by.userID, companyID, held)
}

// sendToken membuat token dan menaruh email-nya ke antrean (di dalam transaksi, baris user terkunci).
func (uc *RecoveryUseCase) sendToken(ctx context.Context, u *entity.User, purpose entity.TokenPurpose, sol *solutionentity.Solution, locale string) error {
	return uc.sendTokenTo(ctx, u, u.Email.Value(), purpose, sol, locale)
}

func (uc *RecoveryUseCase) sendTokenTo(ctx context.Context, u *entity.User, email string, purpose entity.TokenPurpose,
	sol *solutionentity.Solution, locale string) error {
	raw, hash, err := newToken()
	if err != nil {
		return err
	}
	ttl := uc.deps.EmailTTL
	if purpose == entity.PurposeActivation {
		ttl = uc.deps.InvitationTTL
	}
	t := entity.NewUserToken(u.ID, purpose, hash, ttl, uc.now())
	t.DeliveredVia, t.Email = entity.DeliveryEmail, &email
	job := port.MailJob{
		Kind: port.MailJobMessage, Locale: u.MailLocale(locale), Template: port.MailTemplatePasswordReset, To: email, Name: u.Name,
		Link: uc.link(purpose, raw), Minutes: int(ttl.Minutes()),
	}
	switch purpose {
	case entity.PurposeActivation:
		job.Template = port.MailTemplateActivation
	case entity.PurposeEmailVerification:
		job.Template = port.MailTemplateVerifyEmail
	case entity.PurposeEmailChange:
		job.Template = port.MailTemplateEmailChange
	}
	if sol != nil {
		t.SolutionID, job.App = &sol.ID, sol.Name
	}
	if err := uc.deps.Tokens.Create(ctx, t); err != nil {
		return err
	}
	return uc.deps.Mail.Enqueue(ctx, job, t.ExpiresAt)
}

// link selalu menuju console (tidak pernah dari request). Token di fragment agar tidak masuk log
// server atau header Referer.
func (uc *RecoveryUseCase) link(purpose entity.TokenPurpose, raw string) string {
	path := "/reset-password"
	if purpose == entity.PurposeEmailVerification || purpose == entity.PurposeEmailChange {
		path = "/verify-email"
	}
	return uc.deps.ConsoleURL + path + "#token=" + raw
}

func (uc *RecoveryUseCase) limit(ctx context.Context, key string) error {
	if uc.deps.LimitPerIdentifier <= 0 {
		return nil
	}
	allowed, retryAfter, err := uc.deps.Limiter.Allow(ctx, "recovery:"+key, uc.deps.LimitPerIdentifier, limitWindow)
	if err != nil {
		return mapRecoveryDomainError(err)
	}
	if !allowed {
		return apperror.TooManyRequests(retryAfter)
	}
	return nil
}

// solution mencari solution active lewat code; tidak ada → nil (hanya memengaruhi tampilan).
func (uc *RecoveryUseCase) solution(ctx context.Context, code string) *solutionentity.Solution {
	if code == "" {
		return nil
	}
	sol, err := uc.deps.Solutions.FindByCode(ctx, code)
	if err != nil || !sol.IsActive() {
		return nil
	}
	return sol
}

// actorSolution — solution pemanggil (sesi user atau client service), untuk nama dan tombol kembali.
func (uc *RecoveryUseCase) actorSolution(ctx context.Context, actor *principal.Principal) (*solutionentity.Solution, error) {
	if actor.IsService() {
		return uc.deps.Solutions.FindByID(ctx, actor.SolutionID)
	}
	return uc.solution(ctx, actor.SolutionCode), nil
}

func (uc *RecoveryUseCase) returnURL(ctx context.Context, solutionID *string) *string {
	if solutionID == nil {
		return nil
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, *solutionID)
	if err != nil || !sol.IsActive() {
		return nil
	}
	return sol.LaunchURL
}

func isPasswordToken(t *entity.UserToken) bool {
	return t.Purpose == entity.PurposePasswordReset || t.Purpose == entity.PurposeActivation
}
