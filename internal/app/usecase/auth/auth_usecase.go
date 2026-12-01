package auth

import (
	"context"
	"time"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/audit"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/session"
	"platform-service/internal/app/usecase/user"
	auditconstant "platform-service/internal/domain/audit/constant"
	"platform-service/internal/domain/authsession/constant"
	"platform-service/internal/domain/authsession/entity"
	"platform-service/internal/domain/authsession/event"
	sessionrepo "platform-service/internal/domain/authsession/repository"
	domainerr "platform-service/internal/domain/errors"
	orgrepo "platform-service/internal/domain/organization/repository"
	solutionentity "platform-service/internal/domain/solution/entity"
	solutionrepo "platform-service/internal/domain/solution/repository"
	subrepo "platform-service/internal/domain/subscription/repository"
	userentity "platform-service/internal/domain/user/entity"
	userrepo "platform-service/internal/domain/user/repository"
	userservice "platform-service/internal/domain/user/service"
)

type AuthDeps struct {
	Identifiers     userservice.Identifiers
	Tx              port.Transactor
	Users           userrepo.UserRepository
	Solutions       solutionrepo.SolutionRepository
	Sessions        sessionrepo.AuthSessionRepository
	Codes           sessionrepo.AuthorizationCodeRepository
	Companies       orgrepo.CompanyRepository
	Members         orgrepo.CompanyMemberRepository
	Subscriptions   subrepo.SubscriptionRepository
	Selectable      port.SubscriptionQueryReadModel
	Hasher          port.PasswordHasher
	Tokens          port.TokenIssuer
	RefreshTokenTTL time.Duration
	SessionQuery    port.SessionQueryReadModel
	// Revoker mencabut sesi + turunannya dan menulis event user.sessions_revoked.
	Revoker *session.Revoker
	// Guard mengunci login setelah beberapa kegagalan; Limiter membatasi login per identifier.
	Guard       port.LoginGuard
	Limiter     port.RateLimiter
	LoginLimit  int // 0 = tidak dibatasi
	LoginWindow time.Duration
	// ConsoleSolutionCode — solution console platform; hanya sesinya yang boleh
	// menerbitkan authorization code SSO ke solution lain.
	ConsoleSolutionCode string
	Audit               port.AuditLog
	// AutoSubscriber memasang plan default saat company pertama membuka solution. nil = tidak ada (on-prem).
	AutoSubscriber AutoSubscriber
}

// AutoSubscriber memasang plan default bila solution memintanya dan company belum pernah berlangganan.
type AutoSubscriber interface {
	AutoSubscribe(ctx context.Context, companyID, solutionID string) error
}

// autoSubscribe berjalan di transaksinya sendiri, sebelum sesi diubah: urutan kuncinya (company) berbeda
// dari urutan kunci sesi (user).
func (uc *AuthUseCase) autoSubscribe(ctx context.Context, companyID, solutionID string) error {
	if uc.deps.AutoSubscriber == nil {
		return nil
	}
	if err := uc.deps.AutoSubscriber.AutoSubscribe(ctx, companyID, solutionID); err != nil {
		return mapAuthDomainError(err)
	}
	return nil
}

// refreshReuseGrace — refresh token lama yang dipakai lagi dalam rentang ini dianggap refresh
// bersamaan, bukan pencurian.
const refreshReuseGrace = 30 * time.Second

type AuthUseCase struct {
	deps AuthDeps
	now  func() time.Time
	// dummyHash dipakai saat email tidak terdaftar agar waktu respons login
	// setara dengan email terdaftar (mencegah enumerasi user lewat timing).
	dummyHash string
}

func NewAuthUseCase(deps AuthDeps) (*AuthUseCase, error) {
	dummy, err := deps.Hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &AuthUseCase{deps: deps, now: time.Now, dummyHash: dummy}, nil
}

// Login memverifikasi kredensial dan membuat sesi baru pada solution tujuan.
//
// Required — auth: publik | scope: -
func (uc *AuthUseCase) Login(ctx context.Context, req dto.LoginRequest, client dto.ClientInfo) (*dto.AuthTokenResponse, error) {
	sol, err := uc.activeSolutionByCode(ctx, req.Solution)
	if err != nil {
		return nil, err
	}

	raw := req.Identifier
	if raw == "" {
		raw = req.Email
	}
	identifier := uc.deps.Identifiers.Key(raw)
	if uc.deps.LoginLimit > 0 {
		allowed, retryAfter, err := uc.deps.Limiter.Allow(ctx, "login:"+identifier, uc.deps.LoginLimit, uc.deps.LoginWindow)
		if err != nil {
			return nil, mapAuthDomainError(err)
		}
		if !allowed {
			return nil, apperror.TooManyRequests(retryAfter)
		}
	}

	u, err := uc.deps.Identifiers.Find(ctx, uc.deps.Users, raw)
	if err != nil && !isNotFound(err) {
		return nil, mapAuthDomainError(err)
	}
	// Akun ada / tidak ada, terkunci / tidak: langkah dan waktu responsnya sama.
	guardKey, hash := port.IdentifierGuardKey(identifier), uc.dummyHash
	if err == nil {
		guardKey = port.UserGuardKey(u.ID)
		if u.HasPassword() {
			hash = *u.PasswordHash
		}
	}
	known := err == nil && u.HasPassword()
	unlocked, err := uc.deps.Guard.Reserve(ctx, guardKey)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if matched := uc.deps.Hasher.Verify(hash, req.Password); !matched || !known || !unlocked {
		uc.auditLoginFailure(ctx, sol.ID, u, unlocked)
		return nil, mapAuthDomainError(domainerr.New(constant.CodeInvalidCredentials))
	}
	if err := uc.deps.Guard.Clear(ctx, guardKey); err != nil {
		return nil, mapAuthDomainError(err)
	}
	// Status dicek setelah password benar agar tidak membocorkan status akun.
	if !u.IsActive() {
		uc.deps.Audit.RecordDetached(ctx, loginEntry(auditconstant.ActionLoginFailed, sol.ID, u.ID, map[string]any{"reason": "user_not_active"}))
		return nil, mapAuthDomainError(domainerr.New(constant.CodeUserNotActive))
	}

	// Spec §2.7: bila user hanya punya satu company yang bisa dipilih untuk solution
	// ini, company tersebut langsung menjadi company aktif sesi.
	companyID, err := uc.singleSelectableCompany(ctx, u.ID, sol.ID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	var resp *dto.AuthTokenResponse
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		// Password yang diganti setelah diperiksa di atas membatalkan login ini; baris user
		// dikunci agar pencabutan sesi oleh penggantian password tidak melewatkan sesi ini.
		current, err := uc.deps.Users.FindByIDForShare(ctx, u.ID)
		if err != nil {
			return err
		}
		if !current.HasPassword() || *current.PasswordHash != hash {
			return domainerr.New(constant.CodeInvalidCredentials)
		}
		if resp, err = uc.startSession(ctx, sessionStart{UserID: u.ID, Solution: sol, CompanyID: companyID, Client: client}); err != nil {
			return err
		}
		e := loginEntry(auditconstant.ActionLogin, sol.ID, u.ID, map[string]any{"session_id": resp.SessionID})
		e.CompanyID = companyID
		return uc.deps.Audit.Record(audit.WithActor(ctx, audit.UserActor(u.ID, u.IsPlatformAdmin)), e)
	})
	if err != nil {
		return nil, asAppError(err)
	}
	return resp, nil
}

// auditLoginFailure mencatat login gagal. Identifier yang diketik tidak pernah dicatat: user sering
// salah mengetik password di kolom itu. Dipanggil juga untuk akun yang tidak ada agar waktunya sama.
func (uc *AuthUseCase) auditLoginFailure(ctx context.Context, solutionID string, u *userentity.User, unlocked bool) {
	action, userID := auditconstant.ActionLoginFailed, ""
	if !unlocked {
		action = auditconstant.ActionLoginLocked
	}
	if u != nil {
		userID = u.ID
	}
	uc.deps.Audit.RecordDetached(ctx, loginEntry(action, solutionID, userID, nil))
}

func loginEntry(action, solutionID, userID string, meta map[string]any) port.AuditEntry {
	e := port.AuditEntry{Action: action, SolutionID: &solutionID, Metadata: meta}
	if userID != "" {
		e.TargetType, e.TargetID = auditconstant.TargetUser, userID
	}
	return e
}

// sessionStart — parameter pembuatan sesi baru (login password atau tukar kode SSO).
type sessionStart struct {
	UserID          string
	Solution        *solutionentity.Solution
	CompanyID       *string
	ParentSessionID *string
	Client          dto.ClientInfo
}

// startSession membuat auth_sessions baru lalu menerbitkan pasangan token-nya.
func (uc *AuthUseCase) startSession(ctx context.Context, p sessionStart) (*dto.AuthTokenResponse, error) {
	refreshToken, refreshHash, err := newRefreshToken()
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	session, err := entity.NewAuthSession(entity.NewAuthSessionParams{
		UserID:           p.UserID,
		SolutionID:       p.Solution.ID,
		CompanyID:        p.CompanyID,
		ParentSessionID:  p.ParentSessionID,
		RefreshTokenHash: refreshHash,
		UserAgent:        p.Client.UserAgent,
		IPAddress:        p.Client.IPAddress,
		TTL:              uc.deps.RefreshTokenTTL,
	}, uc.now())
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if err := uc.deps.Sessions.Create(ctx, session); err != nil {
		return nil, mapAuthDomainError(err)
	}
	return uc.issueTokens(ctx, session, p.Solution.Code.Value(), refreshToken)
}

// singleSelectableCompany — company satu-satunya yang bisa dipilih user untuk solution,
// atau nil bila tidak ada / lebih dari satu.
func (uc *AuthUseCase) singleSelectableCompany(ctx context.Context, userID, solutionID string) (*string, error) {
	selectable, err := uc.deps.Selectable.ListSelectableCompanies(ctx, userID, solutionID)
	if err != nil {
		return nil, err
	}
	if len(selectable) == 1 {
		return &selectable[0].ID, nil
	}
	return nil, nil
}

// Refresh menukar refresh token dengan pasangan token baru (refresh token di-rotate).
// Bila membership / company aktif sesi tidak lagi active, sesi dilepas dari company: token
// baru tanpa cid, agar user dapat memilih company lain.
//
// Required — auth: publik (refresh token) | scope: -
func (uc *AuthUseCase) Refresh(ctx context.Context, req dto.RefreshTokenRequest) (*dto.AuthTokenResponse, error) {
	resp, err := uc.refreshOnce(ctx, req)
	if isDomainCode(err, constant.CodeSessionRotationConflict) {
		// Kalah balapan dengan pelepasan company (refresh token masih sama) → coba sekali lagi.
		// Bila kalah dari refresh lain, hash-nya sudah berganti sehingga percobaan ini ditolak.
		resp, err = uc.refreshOnce(ctx, req)
	}
	if err != nil {
		if isDomainCode(err, constant.CodeSessionRotationConflict) {
			err = domainerr.New(constant.CodeRefreshTokenInvalid)
		}
		return nil, asAppError(err)
	}
	return resp, nil
}

func (uc *AuthUseCase) refreshOnce(ctx context.Context, req dto.RefreshTokenRequest) (*dto.AuthTokenResponse, error) {
	invalid := domainerr.New(constant.CodeRefreshTokenInvalid)

	tokenHash := hashRefreshToken(req.RefreshToken)
	session, err := uc.deps.Sessions.FindByRefreshTokenHash(ctx, tokenHash)
	if err != nil {
		if isNotFound(err) {
			if err := uc.detectReuse(ctx, tokenHash); err != nil {
				return nil, err
			}
			return nil, invalid
		}
		return nil, err
	}
	if err := session.EnsureUsable(uc.now()); err != nil {
		return nil, invalid
	}

	u, err := uc.deps.Users.FindByID(ctx, session.UserID)
	if err != nil || !u.IsActive() {
		return nil, invalid
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, session.SolutionID)
	if err != nil || !sol.IsActive() {
		return nil, invalid
	}
	previousCompanyID := session.CompanyID
	if session.CompanyID != nil {
		ok, err := uc.companyStillAccessible(ctx, u.ID, *session.CompanyID)
		if err != nil {
			return nil, err
		}
		if !ok {
			session.DetachCompany()
		}
	}

	refreshToken, refreshHash, err := newRefreshToken()
	if err != nil {
		return nil, err
	}
	previousHash, err := session.Rotate(refreshHash, uc.deps.RefreshTokenTTL, uc.now())
	if err != nil {
		return nil, invalid
	}
	if err := uc.deps.Sessions.SaveRotation(ctx, session, previousHash, previousCompanyID); err != nil {
		return nil, err
	}
	return uc.issueTokens(ctx, session, sol.Code.Value(), refreshToken)
}

// Logout me-revoke sesi milik token yang sedang dipakai, beserta sesi solution yang
// dibuat lewat SSO dari sesi ini (logout console = keluar dari semua solution turunannya).
//
// Required — auth: user | scope: -
func (uc *AuthUseCase) Logout(ctx context.Context, actor *principal.Principal) error {
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		return uc.deps.Revoker.Session(ctx, actor.UserID, actor.SessionID, event.ReasonLogout, uc.now())
	})
	if err != nil {
		return mapAuthDomainError(err)
	}
	return nil
}

// Me mengembalikan user dan sesi dari token yang sedang dipakai.
//
// Required — auth: user | scope: -
func (uc *AuthUseCase) Me(ctx context.Context, actor *principal.Principal) (*dto.MeResponse, error) {
	u, err := uc.deps.Users.FindByID(ctx, actor.UserID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	session, err := uc.deps.Sessions.FindByID(ctx, actor.SessionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, session.SolutionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	return &dto.MeResponse{
		User: user.ToUserResponse(u),
		Session: dto.SessionResponse{
			ID:        session.ID,
			Solution:  dto.SolutionSummary{ID: sol.ID, Code: sol.Code.Value(), Name: sol.Name},
			CompanyID: session.CompanyID,
			ExpiresAt: session.ExpiresAt,
			CreatedAt: session.CreatedAt,
		},
	}, nil
}

// Companies menampilkan company yang bisa dipilih untuk solution sesi: user member active,
// company active, dan company subscribe solution (trialing / active). Company yang terakhir dipilih
// ditandai sebagai saran.
// GATE-SUBSCRIPTION (nonaktif sementara): syarat subscribe tidak diterapkan.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *AuthUseCase) Companies(ctx context.Context, actor *principal.Principal) ([]dto.SelectableCompanyResponse, error) {
	session, err := uc.deps.Sessions.FindByID(ctx, actor.SessionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	items, err := uc.deps.Selectable.ListSelectableCompanies(ctx, actor.UserID, session.SolutionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	last, err := uc.deps.Users.LastCompany(ctx, actor.UserID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	out := make([]dto.SelectableCompanyResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.SelectableCompanyResponse{
			ID: it.ID, Name: it.Name, Slug: it.Slug, Status: it.Status, IsActive: it.ID == actor.CompanyID,
			IsLast: last != nil && it.ID == *last,
		})
	}
	return out, nil
}

// SwitchCompany mengganti company aktif sesi lalu menerbitkan access & refresh token baru
// (spec §2.7). Refresh token lama tidak berlaku lagi.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *AuthUseCase) SwitchCompany(ctx context.Context, actor *principal.Principal, req dto.SwitchCompanyRequest) (*dto.AuthTokenResponse, error) {
	session, err := uc.deps.Sessions.FindByID(ctx, actor.SessionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, session.SolutionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}

	notSelectable := mapAuthDomainError(domainerr.New(constant.CodeCompanyNotSelectable))
	ok, err := uc.companyStillAccessible(ctx, actor.UserID, req.CompanyID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if !ok {
		return nil, notSelectable
	}
	if err := uc.autoSubscribe(ctx, req.CompanyID, session.SolutionID); err != nil {
		return nil, err
	}
	// GATE-SUBSCRIPTION (nonaktif sementara): company tidak wajib subscribe solution sesi.
	// usable, err := uc.deps.Subscriptions.HasUsable(ctx, req.CompanyID, session.SolutionID)
	// if err != nil {
	// 	return nil, mapAuthDomainError(err)
	// }
	// if !usable {
	// 	return nil, notSelectable
	// }

	refreshToken, refreshHash, err := newRefreshToken()
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	previousCompanyID := session.CompanyID
	previousHash, err := session.SwitchCompany(req.CompanyID, refreshHash, uc.deps.RefreshTokenTTL, uc.now())
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	// Urutan kunci user → sesi.
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Users.SetLastCompany(ctx, actor.UserID, req.CompanyID); err != nil {
			return err
		}
		return uc.deps.Sessions.SaveRotation(ctx, session, previousHash, previousCompanyID)
	})
	if err != nil {
		if isDomainCode(err, constant.CodeSessionRotationConflict) {
			return nil, mapAuthDomainError(domainerr.New(constant.CodeSessionInvalid))
		}
		return nil, mapAuthDomainError(err)
	}
	return uc.issueTokens(ctx, session, sol.Code.Value(), refreshToken)
}

// companyStillAccessible — company ada & active dan user member active-nya.
func (uc *AuthUseCase) companyStillAccessible(ctx context.Context, userID, companyID string) (bool, error) {
	return uc.deps.Members.HasActiveAccess(ctx, companyID, userID)
}

// ResolveUserPrincipal memvalidasi principal dari token user terhadap DB dan
// melengkapinya (IsPlatformAdmin). Dipanggil authenticator di setiap request:
// token ditolak bila sesi revoked/expired, user tidak active, solution tidak
// active, member / company aktif (cid) tidak lagi active, atau claim token tidak cocok dengan sesi.
//
// Required — auth: internal (authenticator) | scope: -
func (uc *AuthUseCase) ResolveUserPrincipal(ctx context.Context, p *principal.Principal) (*principal.Principal, error) {
	invalid := domainerr.New(constant.CodeSessionInvalid)

	session, err := uc.deps.Sessions.FindByID(ctx, p.SessionID)
	if err != nil {
		return nil, err
	}
	if err := session.EnsureUsable(uc.now()); err != nil {
		return nil, err
	}
	if session.UserID != p.UserID || derefString(session.CompanyID) != p.CompanyID {
		return nil, invalid
	}

	sol, err := uc.deps.Solutions.FindByID(ctx, session.SolutionID)
	if err != nil {
		return nil, err
	}
	if !sol.IsActive() || sol.Code.Value() != p.SolutionCode {
		return nil, invalid
	}

	u, err := uc.deps.Users.FindByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if !u.IsActive() {
		return nil, invalid
	}

	// Menutup celah sesi yang menyimpan cid bersamaan dengan pelepasan company (login, switch,
	// SSO) dan perubahan status langsung di DB.
	if p.CompanyID != "" {
		ok, err := uc.companyStillAccessible(ctx, p.UserID, p.CompanyID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, invalid
		}
	}

	resolved := *p
	resolved.IsPlatformAdmin = u.IsPlatformAdmin
	return &resolved, nil
}

func (uc *AuthUseCase) activeSolutionByCode(ctx context.Context, code string) (*solutionentity.Solution, error) {
	sol, err := uc.deps.Solutions.FindByCode(ctx, code)
	if err != nil {
		if isNotFound(err) {
			return nil, mapAuthDomainError(domainerr.New(constant.CodeSolutionUnavailable))
		}
		return nil, mapAuthDomainError(err)
	}
	if !sol.IsActive() {
		return nil, mapAuthDomainError(domainerr.New(constant.CodeSolutionUnavailable))
	}
	return sol, nil
}

func (uc *AuthUseCase) issueTokens(ctx context.Context, s *entity.AuthSession, solutionCode, refreshToken string) (*dto.AuthTokenResponse, error) {
	access, err := uc.deps.Tokens.IssueUserToken(ctx, port.UserTokenClaims{
		UserID:       s.UserID,
		SolutionCode: solutionCode,
		CompanyID:    derefString(s.CompanyID),
		SessionID:    s.ID,
	})
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	return &dto.AuthTokenResponse{
		AccessToken:           access.Token,
		TokenType:             "Bearer",
		ExpiresIn:             int64(time.Until(access.ExpiresAt).Round(time.Second).Seconds()),
		AccessTokenExpiresAt:  access.ExpiresAt,
		RefreshToken:          refreshToken,
		RefreshTokenExpiresAt: s.ExpiresAt,
		SessionID:             s.ID,
		CompanyID:             s.CompanyID,
	}, nil
}
