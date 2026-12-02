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
	subconstant "platform-service/internal/domain/subscription/constant"
	subservice "platform-service/internal/domain/subscription/service"
	userentity "platform-service/internal/domain/user/entity"
	userrepo "platform-service/internal/domain/user/repository"
	userservice "platform-service/internal/domain/user/service"
)

type AuthDeps struct {
	Identifiers userservice.Identifiers
	Tx          port.Transactor
	Users       userrepo.UserRepository
	Solutions   solutionrepo.SolutionRepository
	Sessions    sessionrepo.AuthSessionRepository
	Codes       sessionrepo.AuthorizationCodeRepository
	Companies   orgrepo.CompanyRepository
	Members     orgrepo.CompanyMemberRepository
	// Gate menentukan apakah company boleh memakai solution (langganan).
	Gate       *subservice.Gate
	Selectable port.SubscriptionQueryReadModel
	// Branches membaca dasar pemilihan cabang aktif sesi (claim bid).
	Branches        port.SessionBranchReader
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

// blocked — solution mewajibkan langganan dan company tidak punya akses. Solution open dan console
// tidak menambah query.
func (uc *AuthUseCase) blocked(ctx context.Context, companyID string, sol *solutionentity.Solution) (bool, error) {
	if !sol.RequiresSubscription() {
		return false, nil
	}
	ok, err := uc.deps.Gate.Allowed(ctx, companyID, sol.ID)
	return err == nil && !ok, err
}

// openSolution memasang plan default bila perlu, lalu menolak company yang tidak boleh memakai solution.
func (uc *AuthUseCase) openSolution(ctx context.Context, companyID string, sol *solutionentity.Solution) error {
	if err := uc.autoSubscribe(ctx, companyID, sol.ID); err != nil {
		return err
	}
	blocked, err := uc.blocked(ctx, companyID, sol)
	if err == nil && blocked {
		err = domainerr.New(subconstant.CodeSubscriptionRequired)
	}
	if err != nil {
		return mapAuthDomainError(err)
	}
	return nil
}

// needsSubscription — pasangan yang ditandai subscription_required. Company yang akan dipasangi plan
// default saat membuka solution tidak ditandai.
func (uc *AuthUseCase) needsSubscription(ctx context.Context, companyIDs, solutionIDs []string) (map[subservice.BlockedPair]bool, error) {
	blocked, err := uc.deps.Gate.Blocked(ctx, companyIDs, solutionIDs)
	if err != nil {
		return nil, err
	}
	out := map[subservice.BlockedPair]bool{}
	for _, b := range blocked {
		if !b.AutoSubscribe || uc.deps.AutoSubscriber == nil {
			out[subservice.BlockedPair{CompanyID: b.CompanyID, SolutionID: b.SolutionID}] = true
		}
	}
	return out, nil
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
	companyID, err := uc.singleSelectableCompany(ctx, u.ID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	if companyID != nil {
		// Tanpa langganan, login tetap berhasil dengan sesi tanpa company.
		if err := uc.openSolution(ctx, *companyID, sol); isSubscriptionRequired(err) {
			companyID = nil
		} else if err != nil {
			return nil, err
		}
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
	BranchID        *string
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
		BranchID:         p.BranchID,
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

// singleSelectableCompany — satu-satunya company yang dapat dipilih user, atau nil bila tidak ada / lebih dari satu.
func (uc *AuthUseCase) singleSelectableCompany(ctx context.Context, userID string) (*string, error) {
	selectable, err := uc.deps.Selectable.ListSelectableCompanies(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(selectable) == 1 {
		return &selectable[0].ID, nil
	}
	return nil, nil
}

// Refresh menukar refresh token dengan pasangan token baru (refresh token di-rotate).
// Bila membership / company aktif sesi tidak lagi active, atau langganannya berakhir, sesi
// dilepas dari company: token baru tanpa cid, agar user dapat memilih company lain.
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
		if ok {
			blocked, err := uc.blocked(ctx, *session.CompanyID, sol)
			if err != nil {
				return nil, err
			}
			ok = !blocked
		}
		if !ok {
			session.DetachCompany()
		}
	}
	if session.BranchID != nil {
		sel, err := uc.branchSelection(ctx, u.ID, *session.CompanyID, sol.ID, u.IsPlatformAdmin)
		if err != nil {
			return nil, err
		}
		if !sel.Allows(session.BranchID) {
			session.DetachBranch()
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
			BranchID:  session.BranchID,
			ExpiresAt: session.ExpiresAt,
			CreatedAt: session.CreatedAt,
		},
	}, nil
}

// Companies menampilkan company yang bisa dipilih untuk solution sesi: user member active,
// company active. Company yang terakhir dipilih ditandai sebagai saran; company yang wajib berlangganan
// lebih dulu tetap tampil dengan subscription_required.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *AuthUseCase) Companies(ctx context.Context, actor *principal.Principal) ([]dto.SelectableCompanyResponse, error) {
	session, err := uc.deps.Sessions.FindByID(ctx, actor.SessionID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	items, err := uc.deps.Selectable.ListSelectableCompanies(ctx, actor.UserID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	last, err := uc.deps.Users.LastCompany(ctx, actor.UserID)
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	needs, err := uc.needsSubscription(ctx, ids, []string{session.SolutionID})
	if err != nil {
		return nil, mapAuthDomainError(err)
	}
	out := make([]dto.SelectableCompanyResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.SelectableCompanyResponse{
			ID: it.ID, Name: it.Name, Slug: it.Slug, Status: it.Status, IsActive: it.ID == actor.CompanyID,
			IsLast:               last != nil && it.ID == *last,
			SubscriptionRequired: needs[subservice.BlockedPair{CompanyID: it.ID, SolutionID: session.SolutionID}],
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
	if err := uc.openSolution(ctx, req.CompanyID, sol); err != nil {
		return nil, err
	}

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
// active, member / company aktif (cid) tidak lagi active
// atau tidak lagi punya akses langganan, atau claim token tidak cocok dengan sesi.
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
	if session.UserID != p.UserID || derefString(session.CompanyID) != p.CompanyID ||
		derefString(session.BranchID) != p.BranchID {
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
		blocked, err := uc.blocked(ctx, p.CompanyID, sol)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, invalid
		}
	}
	// Cabang dihapus / dinonaktifkan, atau hak user di cabang itu dicabut: token ditolak;
	// refresh berikutnya melepas sesi dari cabang.
	if p.BranchID != "" {
		sel, err := uc.branchSelection(ctx, u.ID, p.CompanyID, sol.ID, u.IsPlatformAdmin)
		if err != nil {
			return nil, err
		}
		if !sel.Allows(&p.BranchID) {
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
		BranchID:     derefString(s.BranchID),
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
