// Package bootstrap merangkai seluruh dependency aplikasi
// (repository → usecase → handler → router). Dipakai bersama oleh cmd/app dan
// internal/testhelper agar route & wiring yang diuji sama persis dengan produksi.
package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/addon"
	"platform-service/internal/app/usecase/audit"
	"platform-service/internal/app/usecase/auth"
	"platform-service/internal/app/usecase/authz"
	"platform-service/internal/app/usecase/benefit"
	"platform-service/internal/app/usecase/dashboard"
	"platform-service/internal/app/usecase/entitlement"
	"platform-service/internal/app/usecase/mail"
	"platform-service/internal/app/usecase/organization"
	"platform-service/internal/app/usecase/password"
	"platform-service/internal/app/usecase/permission"
	"platform-service/internal/app/usecase/plan"
	"platform-service/internal/app/usecase/recovery"
	"platform-service/internal/app/usecase/role"
	"platform-service/internal/app/usecase/session"
	"platform-service/internal/app/usecase/signingkey"
	"platform-service/internal/app/usecase/solution"
	"platform-service/internal/app/usecase/solutionclient"
	"platform-service/internal/app/usecase/solutionimport"
	"platform-service/internal/app/usecase/subscription"
	"platform-service/internal/app/usecase/system"
	"platform-service/internal/app/usecase/usage"
	"platform-service/internal/app/usecase/user"
	"platform-service/internal/app/usecase/webhook"
	"platform-service/internal/config"
	authzservice "platform-service/internal/domain/authz/service"
	benefitrepo "platform-service/internal/domain/benefit/repository"
	entservice "platform-service/internal/domain/entitlement/service"
	orgservice "platform-service/internal/domain/organization/service"
	solutionservice "platform-service/internal/domain/solution/service"
	subservice "platform-service/internal/domain/subscription/service"
	usageservice "platform-service/internal/domain/usage/service"
	userservice "platform-service/internal/domain/user/service"
	"platform-service/internal/infrastructure/crypto"
	i18n "platform-service/internal/infrastructure/i18n"
	"platform-service/internal/infrastructure/jwttoken"
	"platform-service/internal/infrastructure/keystore"
	mailinfra "platform-service/internal/infrastructure/mail"
	"platform-service/internal/infrastructure/persistence"
	webhookinfra "platform-service/internal/infrastructure/webhook"
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/router"
)

const startupTimeout = 30 * time.Second

type Options struct {
	Config *config.Config
	DB     *sql.DB
	Logger *slog.Logger

	// KeyStore — nil berarti FileKeyStore di Config.Auth.KeyStoreDir.
	KeyStore port.KeyStore

	// PasswordHasher — nil berarti bcrypt dengan cost default. Test memakai cost minimum.
	PasswordHasher port.PasswordHasher

	// ExtraAuthenticator dicoba sebelum verifier JWT (mis. FakeAuthenticator di test).
	// Produksi membiarkannya nil.
	ExtraAuthenticator port.TokenAuthenticator
}

// App adalah hasil wiring yang siap dijalankan.
type App struct {
	Engine      *gin.Engine
	TokenIssuer port.TokenIssuer
	// Users dipakai seeder/test untuk menyiapkan platform admin.
	Users *user.UserUseCase
}

// New membangun aplikasi lengkap dan menjalankan tugas startup
// (memastikan signing key active tersedia).
func New(ctx context.Context, opts Options) (*App, error) {
	if opts.Config == nil || opts.DB == nil || opts.Logger == nil {
		return nil, errors.New("bootstrap: Config, DB, dan Logger wajib diisi")
	}
	cfg := opts.Config

	bundle, err := i18n.Load(cfg.App.LocalesDir)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: load locales: %w", err)
	}
	httperror.InitBundle(bundle)
	httperror.RegisterValidatorTagNames()

	hasher := opts.PasswordHasher
	if hasher == nil {
		hasher = crypto.NewBcryptHasher(0)
	}

	keyStore := opts.KeyStore
	if keyStore == nil {
		if keyStore, err = keystore.NewFileKeyStore(cfg.Auth.KeyStoreDir); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}

	// ── Persistence ─────────────────────────────────────────────────────────
	healthProbe := persistence.NewPostgresHealthProbe(opts.DB)
	solutionRepo := persistence.NewPostgresSolutionRepository(opts.DB)
	solutionQuery := persistence.NewPostgresSolutionQuery(opts.DB)
	signingKeyRepo := persistence.NewPostgresSigningKeyRepository(opts.DB)
	userRepo := persistence.NewPostgresUserRepository(opts.DB)
	sessionRepo := persistence.NewPostgresAuthSessionRepository(opts.DB)
	clientRepo := persistence.NewPostgresSolutionClientRepository(opts.DB)
	clientQuery := persistence.NewPostgresSolutionClientQuery(opts.DB)
	companyRepo := persistence.NewPostgresCompanyRepository(opts.DB)
	memberRepo := persistence.NewPostgresCompanyMemberRepository(opts.DB)
	companyQuery := persistence.NewPostgresCompanyQuery(opts.DB)
	branchRepo := persistence.NewPostgresBranchRepository(opts.DB)
	orgQuery := persistence.NewPostgresOrganizationQuery(opts.DB)
	benefitRepo := persistence.NewPostgresBenefitRepository(opts.DB)
	benefitQuery := persistence.NewPostgresBenefitQuery(opts.DB)
	planRepo := persistence.NewPostgresPlanRepository(opts.DB)
	planBenefitRepo := persistence.NewPostgresPlanBenefitRepository(opts.DB)
	planQuery := persistence.NewPostgresPlanQuery(opts.DB)
	addonRepo := persistence.NewPostgresAddonRepository(opts.DB)
	addonBenefitRepo := persistence.NewPostgresAddonBenefitRepository(opts.DB)
	addonQuery := persistence.NewPostgresAddonQuery(opts.DB)
	subscriptionRepo := persistence.NewPostgresSubscriptionRepository(opts.DB)
	subscriptionAddonRepo := persistence.NewPostgresSubscriptionAddonRepository(opts.DB)
	snapshotRepo := persistence.NewPostgresSnapshotRepository(opts.DB)
	benefitValueSource := persistence.NewPostgresBenefitValueSource(opts.DB)
	subscriptionQuery := persistence.NewPostgresSubscriptionQuery(opts.DB)
	usageRecordRepo := persistence.NewPostgresUsageRecordRepository(opts.DB)
	companyUsageRepo := persistence.NewPostgresCompanyUsageRepository(opts.DB)
	snapshotReader := persistence.NewPostgresSnapshotReader(opts.DB)
	permissionRepo := persistence.NewPostgresPermissionRepository(opts.DB)
	permissionQuery := persistence.NewPostgresPermissionQuery(opts.DB)
	permissionGroupRepo := persistence.NewPostgresPermissionGroupRepository(opts.DB)
	scopeTypeRepo := persistence.NewPostgresScopeTypeRepository(opts.DB)
	roleRepo := persistence.NewPostgresRoleRepository(opts.DB)
	rolePermissionRepo := persistence.NewPostgresRolePermissionRepository(opts.DB)
	roleQuery := persistence.NewPostgresRoleQuery(opts.DB)
	assignmentRepo := persistence.NewPostgresRoleAssignmentRepository(opts.DB)
	grantReader := persistence.NewPostgresGrantReader(opts.DB)
	transactor := persistence.NewPostgresTransactor(opts.DB)

	// Permission platform (administrasi company) = katalog solution console.
	consoleLocator := solutionservice.NewConsoleLocator(solutionRepo, cfg.Auth.ConsoleSolutionCode)
	adminPolicy := authzservice.NewCompanyAdminPolicy(grantReader, consoleLocator)
	auditLog := persistence.NewPostgresAuditLog(opts.DB, opts.Logger)
	outbox := newOutbox(cfg, opts.DB, auditLog)
	mailQueue, err := newMailOutbox(cfg, opts.DB)
	if err != nil {
		return nil, err
	}
	tokenRepo := persistence.NewPostgresUserTokenRepository(opts.DB)
	passwords := newPasswordManager(cfg, opts.DB, hasher)
	revoker := session.NewRevoker(sessionRepo, outbox)
	rateLimiter := persistence.NewPostgresRateLimiter(opts.DB)
	loginGuard := persistence.NewPostgresLoginGuard(opts.DB, cfg.Auth.LockoutMaxAttempts, cfg.Auth.LockoutDuration)
	gate := newGate(cfg, opts.DB)
	companyAdmin := authz.NewCompanyAdminGranter(roleRepo, assignmentRepo, companyRepo, consoleLocator, gate, outbox)
	// Cabang aktif solution ber-batas cabang (benefit platform.branches hard).
	branchGuard := newBranchGuard(cfg, opts.DB, benefitRepo, outbox)

	webhookCipher, err := crypto.NewAESCipher(cfg.Webhook.SecretKey)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: webhook cipher: %w", err)
	}

	// ── Token ───────────────────────────────────────────────────────────────
	keyRing := jwttoken.NewKeyRing(signingKeyRepo, keyStore)
	tokenVerifier := jwttoken.NewAuthenticator(keyRing, cfg.App.IssuerURL)
	tokenIssuer := jwttoken.NewIssuer(keyRing, cfg.App.IssuerURL, cfg.Auth.AccessTokenTTL)

	// ── Usecases ────────────────────────────────────────────────────────────
	systemUC := system.NewSystemUseCase(system.SystemDeps{
		DB:             healthProbe,
		DeploymentMode: string(cfg.App.DeploymentMode),
		Logger:         opts.Logger,
	})
	originAllowlist := solution.NewOriginAllowlist(solutionRepo, solution.DefaultOriginCacheTTL, opts.Logger)
	solutionUC := solution.NewSolutionUseCase(solution.SolutionDeps{
		Repo: solutionRepo, Query: solutionQuery, Origins: originAllowlist,
		Tx: transactor, Audit: auditLog,
		AllowPrivateHTTPAppURLs: cfg.App.AllowPrivateHTTPAppURLs,
	})
	signingKeyUC := signingkey.NewSigningKeyUseCase(signingkey.SigningKeyDeps{
		Repo:      signingKeyRepo,
		KeyStore:  keyStore,
		Logger:    opts.Logger,
		IssuerURL: cfg.App.IssuerURL, ConsoleURL: cfg.Auth.ConsoleURL,
	})
	lifecycle := newLifecycle(cfg, opts.DB, outbox, mailQueue)
	recoveryUC := newRecoveryUseCase(cfg, recoveryParts{
		Audit: auditLog, Outbox: outbox,
		DB: opts.DB, Passwords: passwords, Mail: mailQueue, Revoker: revoker, Guard: loginGuard, Limiter: rateLimiter,
	})
	identifiers := userservice.NewIdentifiers(cfg.Auth.PhoneCallingCode)
	userUC := user.NewUserUseCase(user.UserDeps{
		Repo: userRepo, Hasher: hasher, Tx: transactor, Outbox: outbox, Query: persistence.NewPostgresUserQuery(opts.DB),
		Revoker: revoker, Guard: loginGuard, Passwords: passwords, Tokens: tokenRepo, Identifiers: identifiers, Accounts: recoveryUC, Audit: auditLog,
	})
	subscriptionUC := subscription.NewSubscriptionUseCase(subscription.SubscriptionDeps{
		Console:            consoleLocator,
		Gate:               gate,
		Lifecycle:          lifecycle,
		Trials:             persistence.NewPostgresTrialRepository(opts.DB),
		Usage:              newCurrentUsage(opts.DB),
		Overrides:          persistence.NewPostgresOverrideRepository(opts.DB),
		Audit:              auditLog,
		Benefits:           benefitRepo,
		EffectiveSnapshots: snapshotReader,
		CompanyAdmin:       companyAdmin,
		Tx:                 transactor,
		Outbox:             outbox,
		Subscriptions:      subscriptionRepo,
		SubscriptionAddons: subscriptionAddonRepo,
		Snapshots:          snapshotRepo,
		BenefitValues:      benefitValueSource,
		Companies:          companyRepo,
		Members:            memberRepo,
		Plans:              planRepo,
		Addons:             addonRepo,
		Solutions:          solutionRepo,
		Query:              subscriptionQuery,
		Branches:           branchGuard,
	})
	companySubscriptionUC := subscription.NewCompanySubscriptionUseCase(subscription.CompanySubscriptionDeps{
		Subscriptions: subscriptionUC, Admin: adminPolicy, Requests: persistence.NewPostgresPlanRequestRepository(opts.DB),
		RequestQuery: persistence.NewPostgresPlanRequestRepository(opts.DB), PlanQuery: planQuery, Audit: auditLog,
	})
	// On-prem: langganan mengikuti license.
	var autoSubscriber auth.AutoSubscriber
	if cfg.App.DeploymentMode == config.DeploymentCloud {
		autoSubscriber = subscriptionUC
	}
	authUC, err := auth.NewAuthUseCase(auth.AuthDeps{
		Gate:                gate,
		AutoSubscriber:      autoSubscriber,
		Audit:               auditLog,
		Identifiers:         identifiers,
		SessionQuery:        persistence.NewPostgresSessionQuery(opts.DB),
		Revoker:             revoker,
		Guard:               loginGuard,
		Limiter:             rateLimiter,
		LoginLimit:          cfg.RateLimit.LoginPerIdentifier,
		LoginWindow:         cfg.RateLimit.Window,
		Tx:                  transactor,
		Users:               userRepo,
		Solutions:           solutionRepo,
		Sessions:            sessionRepo,
		Codes:               persistence.NewPostgresAuthorizationCodeRepository(opts.DB),
		ConsoleSolutionCode: cfg.Auth.ConsoleSolutionCode,
		Companies:           companyRepo,
		Members:             memberRepo,
		Selectable:          subscriptionQuery,
		Branches:            persistence.NewPostgresSessionBranchQuery(opts.DB),
		Hasher:              hasher,
		Tokens:              tokenIssuer,
		RefreshTokenTTL:     cfg.Auth.RefreshTokenTTL,
	})
	if err != nil {
		return nil, fmt.Errorf("bootstrap: auth usecase: %w", err)
	}

	clientUC := solutionclient.NewSolutionClientUseCase(solutionclient.SolutionClientDeps{
		Tx:        transactor,
		Audit:     auditLog,
		Repo:      clientRepo,
		Query:     clientQuery,
		Solutions: solutionRepo,
		Verifier:  tokenVerifier, ResolveUser: authUC.ResolveUserPrincipal,
		Tokens: tokenIssuer,
		Logger: opts.Logger,
	})

	orgDeps := organization.OrganizationDeps{
		Audit:         auditLog,
		Accounts:      recoveryUC,
		InvitationTTL: cfg.Auth.InvitationTTL,
		Identifiers:   identifiers,
		Tx:            transactor,
		Outbox:        outbox,
		Companies:     companyRepo,
		Members:       memberRepo,
		Branches:      branchRepo,
		Users:         userRepo,
		CompanyQuery:  companyQuery,
		BranchQuery:   orgQuery,
		// Member dikeluarkan → role assignment-nya ikut dihapus.
		RoleAssignments: assignmentRepo,
		// Member / company tidak lagi active → sesinya dilepas dari company.
		Sessions:  sessionRepo,
		Lifecycle: lifecycle,
		// AccessPolicy: token service hanya untuk company yang boleh memakai solution-nya.
		Gate:         gate,
		Admin:        adminPolicy,
		CompanyAdmin: companyAdmin,
		Passwords:    passwords,

		Solutions:        solutionRepo,
		SolutionBranches: branchGuard,
	}
	companyUC := organization.NewCompanyUseCase(orgDeps)
	memberUC := organization.NewCompanyMemberUseCase(orgDeps)
	branchUC := organization.NewBranchUseCase(orgDeps)
	solutionBranchUC := organization.NewSolutionBranchUseCase(orgDeps)
	benefitUC := benefit.NewBenefitUseCase(benefit.BenefitDeps{Tx: transactor, Audit: auditLog, Repo: benefitRepo, Query: benefitQuery, Solutions: solutionRepo,
		Branches: branchGuard})
	planUC := plan.NewPlanUseCase(plan.PlanDeps{
		Audit:        auditLog,
		Tx:           transactor,
		Plans:        planRepo,
		PlanBenefits: planBenefitRepo,
		Benefits:     benefitRepo,
		Solutions:    solutionRepo,
		Query:        planQuery,
	})
	addonUC := addon.NewAddonUseCase(addon.AddonDeps{
		Audit:         auditLog,
		Tx:            transactor,
		Addons:        addonRepo,
		AddonBenefits: addonBenefitRepo,
		Benefits:      benefitRepo,
		Solutions:     solutionRepo,
		Query:         addonQuery,
	})
	permissionUC := permission.NewPermissionUseCase(permission.PermissionDeps{
		Tx: transactor, Permissions: permissionRepo, Groups: permissionGroupRepo, ScopeTypes: scopeTypeRepo,
		Solutions: solutionRepo, Query: permissionQuery,
	})
	roleUC := role.NewRoleUseCase(role.RoleDeps{
		Gate:            gate,
		CompanyAdmin:    companyAdmin,
		Console:         consoleLocator,
		Tx:              transactor,
		Outbox:          outbox,
		Roles:           roleRepo,
		RolePermissions: rolePermissionRepo,
		Permissions:     permissionRepo,
		ScopeTypes:      scopeTypeRepo,
		Solutions:       solutionRepo,
		Companies:       companyRepo,
		Members:         memberRepo,
		Query:           roleQuery,
		Assignments:     assignmentRepo,
		Admin:           adminPolicy,
	})
	authzUC := authz.NewAuthzUseCase(authz.AuthzDeps{
		Gate:         gate,
		Seats:        entitlement.NewSeatGuard(benefitRepo, newResolver(cfg, opts.DB), persistence.NewPostgresPlatformUsageRepository(opts.DB)),
		Console:      consoleLocator,
		CompanyAdmin: companyAdmin,
		Holders:      grantReader,
		Companies:    companyRepo,
		Tx:           transactor,
		Outbox:       outbox,
		Assignments:  assignmentRepo,
		Grants:       grantReader,
		Scopes:       authzservice.NewScopeValidator(branchRepo, scopeTypeRepo),
		Roles:        roleRepo,
		Members:      memberRepo,
		Solutions:    solutionRepo,
		Query:        persistence.NewPostgresRoleAssignmentQuery(opts.DB),
		Admin:        adminPolicy,
		Branches:     branchGuard,

		Permissions:      permissionRepo,
		PermissionGroups: permissionGroupRepo,
		RolePermissions:  rolePermissionRepo,
	})
	entitlementUC := entitlement.NewEntitlementUseCase(entitlement.EntitlementDeps{
		Gate:      gate,
		Benefits:  benefitRepo,
		Solutions: solutionRepo,
		Companies: companyRepo,
		Members:   memberRepo,
		Evaluator: newEvaluator(cfg, opts.DB),
		Usage:     newCurrentUsage(opts.DB),
	})
	overrideUC := entitlement.NewOverrideUseCase(entitlement.OverrideDeps{
		Tx: transactor, Outbox: outbox, Audit: auditLog, Overrides: persistence.NewPostgresOverrideRepository(opts.DB),
		Benefits: benefitRepo, Companies: companyRepo, Solutions: solutionRepo,
	})
	usageUC := usage.NewUsageUseCase(usage.UsageDeps{
		Gate:          gate,
		Companies:     companyRepo,
		Tx:            transactor,
		Outbox:        outbox,
		Resolver:      newResolver(cfg, opts.DB),
		Records:       usageRecordRepo,
		CompanyUsage:  companyUsageRepo,
		Benefits:      benefitRepo,
		Clients:       clientRepo,
		Subscriptions: subscriptionRepo,
		Members:       memberRepo,
	})

	importUC := solutionimport.NewImportUseCase(solutionimport.ImportDeps{
		Tx:               transactor,
		Outbox:           outbox,
		Audit:            auditLog,
		Imports:          persistence.NewPostgresImportRepository(opts.DB, 0),
		Refs:             persistence.NewPostgresExternalRefRepository(opts.DB),
		Query:            persistence.NewPostgresImportQuery(opts.DB),
		CallingCode:      cfg.Auth.PhoneCallingCode,
		Solutions:        solutionRepo,
		Clients:          clientRepo,
		Console:          consoleLocator,
		Access:           orgservice.NewAccessPolicy(memberRepo, companyRepo, gate),
		Companies:        companyRepo,
		Users:            userRepo,
		Plans:            planRepo,
		Roles:            roleRepo,
		Permissions:      permissionRepo,
		ScopeTypes:       scopeTypeRepo,
		Org:              organization.NewImportWriter(orgDeps),
		RoleWriter:       roleUC,
		Assigner:         authzUC,
		CompanyAdmin:     companyAdmin,
		Subscriptions:    subscriptionUC,
		SolutionBranches: branchGuard,
		Accounts:         userUC,
		InvitationTTL:    cfg.Auth.InvitationTTL,
	})

	webhookUC := webhook.NewWebhookUseCase(webhook.WebhookDeps{
		Endpoints:        persistence.NewPostgresWebhookEndpointRepository(opts.DB),
		Solutions:        solutionRepo,
		Events:           persistence.NewPostgresEventQuery(opts.DB),
		Cipher:           webhookCipher,
		AllowInsecureURL: cfg.Webhook.AllowInsecureURL,
		Deliveries:       persistence.NewPostgresWebhookDeliveryRepository(opts.DB),
		Query:            persistence.NewPostgresWebhookQuery(opts.DB),
		Sender:           webhookinfra.NewHTTPSender(cfg.Webhook.Timeout),
		Tx:               transactor,
		Audit:            auditLog,
	})

	// ── Authenticator ───────────────────────────────────────────────────────
	// JWT diverifikasi dulu, lalu principal divalidasi ulang ke DB
	// (user: sesi & status user; service: status client & scope terkini).
	var authn port.TokenAuthenticator = dbValidatedAuthenticator{
		token:          tokenVerifier,
		resolveUser:    authUC.ResolveUserPrincipal,
		resolveService: clientUC.ResolveServicePrincipal,
	}
	if opts.ExtraAuthenticator != nil {
		authn = chainAuthenticator{opts.ExtraAuthenticator, authn}
	}

	// ── Startup ─────────────────────────────────────────────────────────────
	startupCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	if err := signingKeyUC.EnsureActiveKey(startupCtx); err != nil {
		return nil, fmt.Errorf("bootstrap: ensure signing key: %w", err)
	}

	// ── Handlers & router ───────────────────────────────────────────────────
	engine := router.Setup(router.Deps{
		Config:        cfg,
		Logger:        opts.Logger,
		Authenticator: authn,
		Origins:       originAllowlist,
		Limiter:       rateLimiter,
		Audit:         auditLog,
		Handlers: router.Handlers{
			System:              api.NewSystemHandler(systemUC),
			Solution:            api.NewSolutionHandler(solutionUC),
			JWKS:                api.NewJWKSHandler(signingKeyUC),
			Auth:                api.NewAuthHandler(authUC),
			User:                api.NewUserHandler(userUC),
			Recovery:            api.NewRecoveryHandler(recoveryUC),
			Client:              api.NewSolutionClientHandler(clientUC),
			Org:                 api.NewOrganizationHandler(companyUC, memberUC, branchUC),
			SolutionBranch:      api.NewSolutionBranchHandler(solutionBranchUC),
			Benefit:             api.NewBenefitHandler(benefitUC),
			Plan:                api.NewPlanHandler(planUC),
			Addon:               api.NewAddonHandler(addonUC),
			Sub:                 api.NewSubscriptionHandler(subscriptionUC),
			CompanySubscription: api.NewCompanySubscriptionHandler(companySubscriptionUC),
			Usage:               api.NewUsageHandler(usageUC),
			Ent:                 api.NewEntitlementHandler(entitlementUC, overrideUC),
			Perm:                api.NewPermissionHandler(permissionUC),
			Role:                api.NewRoleHandler(roleUC),
			Authz:               api.NewAuthzHandler(authzUC),
			Audit: api.NewAuditHandler(audit.NewAuditUseCase(audit.AuditDeps{
				Query: persistence.NewPostgresAuditLogQuery(opts.DB), Companies: companyRepo, Admin: adminPolicy,
				Access: orgservice.NewAccessPolicy(memberRepo, companyRepo, gate),
			})),
			Webhook: api.NewWebhookHandler(webhookUC),
			Dash: api.NewDashboardHandler(dashboard.NewDashboardUseCase(dashboard.DashboardDeps{
				Query: persistence.NewPostgresDashboardQuery(opts.DB),
			})),
			Import: api.NewSolutionImportHandler(importUC),
		},
	})

	return &App{Engine: engine, TokenIssuer: tokenIssuer, Users: userUC}, nil
}

func newMailOutbox(cfg *config.Config, db *sql.DB) (*persistence.PostgresEmailOutbox, error) {
	cipher, err := crypto.NewAESCipher(cfg.Mail.SecretKey)
	if err != nil {
		if cfg.Mail.Enabled {
			return nil, fmt.Errorf("bootstrap: mail cipher: %w", err)
		}
		// Email dimatikan: antrean tidak pernah dipakai, jadi kunci boleh kosong.
		return persistence.NewPostgresEmailOutbox(db, nil, false), nil
	}
	return persistence.NewPostgresEmailOutbox(db, cipher, cfg.Mail.Enabled), nil
}

func newPasswordManager(cfg *config.Config, db *sql.DB, hasher port.PasswordHasher) *password.Manager {
	return password.NewManager(userservice.PasswordPolicy{MinLength: cfg.Auth.PasswordMinLength, History: cfg.Auth.PasswordHistory},
		hasher, persistence.NewPostgresPasswordHistoryRepository(db))
}

type recoveryParts struct {
	DB        *sql.DB
	Passwords *password.Manager
	Mail      port.MailQueue
	Revoker   *session.Revoker
	Guard     port.LoginGuard
	Limiter   port.RateLimiter
	Audit     port.AuditLog
	Outbox    port.EventOutbox
}

// newRecoveryUseCase dipakai API dan worker (pemrosesan lupa password).
func newRecoveryUseCase(cfg *config.Config, p recoveryParts) *recovery.RecoveryUseCase {
	solutionRepo := persistence.NewPostgresSolutionRepository(p.DB)
	companyRepo := persistence.NewPostgresCompanyRepository(p.DB)
	memberRepo := persistence.NewPostgresCompanyMemberRepository(p.DB)
	console := solutionservice.NewConsoleLocator(solutionRepo, cfg.Auth.ConsoleSolutionCode)
	return recovery.NewRecoveryUseCase(recovery.RecoveryDeps{
		InvitationTTL:      cfg.Auth.InvitationTTL,
		Identifiers:        userservice.NewIdentifiers(cfg.Auth.PhoneCallingCode),
		Tx:                 persistence.NewPostgresTransactor(p.DB),
		Outbox:             p.Outbox,
		Audit:              p.Audit,
		Users:              persistence.NewPostgresUserRepository(p.DB),
		Registrations:      persistence.NewPostgresEmailRegistrationRepository(p.DB),
		RegistrationOpen:   cfg.RegistrationOpen(),
		Tokens:             persistence.NewPostgresUserTokenRepository(p.DB),
		Passwords:          p.Passwords,
		Revoker:            p.Revoker,
		Guard:              p.Guard,
		Limiter:            p.Limiter,
		Mail:               p.Mail,
		Companies:          companyRepo,
		Members:            memberRepo,
		Access:             orgservice.NewAccessPolicy(memberRepo, companyRepo, newGate(cfg, p.DB)),
		Admin:              authzservice.NewCompanyAdminPolicy(persistence.NewPostgresGrantReader(p.DB), console),
		Console:            console,
		Assignments:        persistence.NewPostgresRoleAssignmentRepository(p.DB),
		Grants:             persistence.NewPostgresGrantReader(p.DB),
		Solutions:          solutionRepo,
		ConsoleURL:         cfg.Auth.ConsoleURL,
		EmailTTL:           cfg.Auth.ResetTokenTTL,
		LinkTTL:            cfg.Auth.ResetLinkTTL,
		LimitPerIdentifier: cfg.RateLimit.RecoveryPerIdentifier,
	})
}

// NewMailDispatcher merangkai pengirim antrean email untuk cmd/worker (dan test). mailer nil =
// SMTP, atau log bila SMTP_HOST kosong di luar production.
func NewMailDispatcher(cfg *config.Config, db *sql.DB, logger *slog.Logger, mailer port.Mailer) (*mail.Dispatcher, error) {
	bundle, err := i18n.Load(cfg.App.LocalesDir)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: load locales: %w", err)
	}
	outbox, err := newMailOutbox(cfg, db)
	if err != nil {
		return nil, err
	}
	if mailer == nil {
		if cfg.Mail.SMTPHost == "" {
			mailer = mailinfra.NewLogMailer(logger)
		} else if mailer, err = mailinfra.NewSMTPMailer(mailinfra.SMTPConfig{
			Host: cfg.Mail.SMTPHost, Port: cfg.Mail.SMTPPort, Username: cfg.Mail.SMTPUsername, Password: cfg.Mail.SMTPPassword,
			From: cfg.Mail.From, TLS: cfg.Mail.SMTPTLS, Timeout: cfg.Mail.Timeout,
		}); err != nil {
			return nil, fmt.Errorf("bootstrap: %w", err)
		}
	}
	sessions := persistence.NewPostgresAuthSessionRepository(db)
	auditLog := persistence.NewPostgresAuditLog(db, logger)
	events := audit.NewOutbox(persistence.NewPostgresEventOutbox(), auditLog)
	return mail.NewDispatcher(mail.Deps{
		Outbox:   outbox,
		Renderer: mailinfra.NewRenderer(bundle),
		Mailer:   mailer,
		Accounts: newRecoveryUseCase(cfg, recoveryParts{
			DB: db, Mail: outbox, Passwords: newPasswordManager(cfg, db, crypto.NewBcryptHasher(0)),
			Audit: auditLog, Outbox: events,
			Revoker: session.NewRevoker(sessions, events),
			Guard:   persistence.NewPostgresLoginGuard(db, cfg.Auth.LockoutMaxAttempts, cfg.Auth.LockoutDuration),
			Limiter: persistence.NewPostgresRateLimiter(db),
		}),
		Logger: logger,
		// Satu batch (20 email) dikirim berurutan.
		Lease: cfg.Mail.Timeout*20 + time.Minute,
	}), nil
}

func accessRules(cfg *config.Config) subservice.AccessRules {
	return subservice.AccessRules{Grace: cfg.Subscription.Grace, ReadOnly: cfg.Subscription.ReadOnly}
}

func newGate(cfg *config.Config, db *sql.DB) *subservice.Gate {
	return subservice.NewGate(persistence.NewPostgresSubscriptionRepository(db), accessRules(cfg), cfg.Auth.ConsoleSolutionCode)
}

func newBranchGuard(cfg *config.Config, db *sql.DB, benefits benefitrepo.BenefitRepository, outbox port.EventOutbox) *entitlement.BranchGuard {
	return entitlement.NewBranchGuard(benefits, newResolver(cfg, db), persistence.NewPostgresPlatformUsageRepository(db),
		persistence.NewPostgresSolutionBranchRepository(db), outbox)
}

func newResolver(cfg *config.Config, db *sql.DB) *entservice.Resolver {
	return entservice.NewResolver(persistence.NewPostgresSubscriptionRepository(db), persistence.NewPostgresSnapshotReader(db),
		persistence.NewPostgresCompanyRepository(db), persistence.NewPostgresOverrideRepository(db), accessRules(cfg))
}

func newEvaluator(cfg *config.Config, db *sql.DB) *entitlement.Evaluator {
	return entitlement.NewEvaluator(persistence.NewPostgresBenefitRepository(db), newResolver(cfg, db))
}

func newCurrentUsage(db *sql.DB) *usageservice.CurrentUsage {
	return usageservice.NewCurrentUsage(persistence.NewPostgresCompanyUsageRepository(db), persistence.NewPostgresPlatformUsageRepository(db))
}

// newOutbox — event dilengkapi hak terkini, diaudit, lalu ditulis ke outbox.
func newOutbox(cfg *config.Config, db *sql.DB, auditLog port.AuditLog) port.EventOutbox {
	return entitlement.NewOutbox(audit.NewOutbox(persistence.NewPostgresEventOutbox(), auditLog), newEvaluator(cfg, db))
}

func newLifecycle(cfg *config.Config, db *sql.DB, outbox port.EventOutbox, mail port.MailQueue) *subscription.Lifecycle {
	solutions := persistence.NewPostgresSolutionRepository(db)
	return subscription.NewLifecycle(subscription.LifecycleDeps{
		Tx:                 persistence.NewPostgresTransactor(db),
		Outbox:             outbox,
		Subscriptions:      persistence.NewPostgresSubscriptionRepository(db),
		SubscriptionAddons: persistence.NewPostgresSubscriptionAddonRepository(db),
		Snapshots:          persistence.NewPostgresSnapshotRepository(db),
		BenefitValues:      persistence.NewPostgresBenefitValueSource(db),
		Trials:             persistence.NewPostgresTrialRepository(db),
		Plans:              persistence.NewPostgresPlanRepository(db),
		Rules:              accessRules(cfg),
		Overrides:          persistence.NewPostgresOverrideRepository(db),
		Mail:               mail,
		Grants:             persistence.NewPostgresGrantReader(db),
		Users:              persistence.NewPostgresUserRepository(db),
		Solutions:          solutions,
		Console:            solutionservice.NewConsoleLocator(solutions, cfg.Auth.ConsoleSolutionCode),
		ConsoleURL:         cfg.Auth.ConsoleURL,
		Locale:             "id", // bahasa console; worker tidak punya bahasa request
	})
}

// NewSubscriptionLifecycle merangkai proses akhir periode dan pemberitahuan trial untuk cmd/worker (dan test).
func NewSubscriptionLifecycle(cfg *config.Config, db *sql.DB, logger *slog.Logger) (*subscription.Lifecycle, error) {
	mail, err := newMailOutbox(cfg, db)
	if err != nil {
		return nil, err
	}
	outbox := newOutbox(cfg, db, persistence.NewPostgresAuditLog(db, logger))
	return newLifecycle(cfg, db, outbox, mail), nil
}

// NewAuthDataCleaner merangkai pembersih data keamanan untuk cmd/worker (dan test).
func NewAuthDataCleaner(cfg *config.Config, db *sql.DB) port.Cleaner {
	return persistence.NewPostgresAuthDataCleaner(db, cfg.Auth.LockoutDuration, cfg.Auth.RefreshTokenTTL)
}

// NewAuditLogCleaner merangkai penghapus audit yang melewati masa simpan, untuk cmd/worker (dan test).
func NewAuditLogCleaner(cfg *config.Config, db *sql.DB) port.Cleaner {
	return persistence.NewPostgresAuditLogCleaner(db, cfg.App.AuditRetention)
}

// NewEventCleaner merangkai penghapus event & delivery yang melewati masa simpan, untuk cmd/worker (dan test).
func NewEventCleaner(cfg *config.Config, db *sql.DB) port.Cleaner {
	return persistence.NewPostgresEventCleaner(db, cfg.App.EventRetention)
}

// NewUsageRecordCleaner merangkai penghapus catatan laporan pemakaian, untuk cmd/worker (dan test).
func NewUsageRecordCleaner(cfg *config.Config, db *sql.DB) port.Cleaner {
	return persistence.NewPostgresUsageRecordCleaner(db, cfg.App.UsageRecordRetention)
}

// NewDispatcher merangkai dispatcher webhook untuk cmd/worker (dan test).
// sender nil berarti HTTP sender dengan Config.Webhook.Timeout.
func NewDispatcher(cfg *config.Config, db *sql.DB, logger *slog.Logger, sender port.WebhookSender) (*webhook.Dispatcher, error) {
	cipher, err := crypto.NewAESCipher(cfg.Webhook.SecretKey)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: webhook cipher: %w", err)
	}
	if sender == nil {
		sender = webhookinfra.NewHTTPSender(cfg.Webhook.Timeout)
	}
	return webhook.NewDispatcher(webhook.DispatcherDeps{
		Deliveries: persistence.NewPostgresWebhookDeliveryRepository(db),
		Sender:     sender,
		Cipher:     cipher,
		Logger:     logger,
		BatchSize:  cfg.Webhook.BatchSize,
		// Lease > timeout agar delivery yang masih dikirim tidak diambil worker lain.
		Lease: cfg.Webhook.Timeout*2 + 30*time.Second,
	}), nil
}

// dbValidatedAuthenticator memverifikasi JWT lalu memvalidasi principal ke DB,
// sehingga logout, suspend user, dan revoke client langsung berlaku di platform.
type dbValidatedAuthenticator struct {
	token          port.TokenAuthenticator
	resolveUser    func(ctx context.Context, p *principal.Principal) (*principal.Principal, error)
	resolveService func(ctx context.Context, p *principal.Principal) (*principal.Principal, error)
}

func (a dbValidatedAuthenticator) Authenticate(ctx context.Context, token string) (*principal.Principal, error) {
	p, err := a.token.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	switch {
	case p.IsUser():
		return a.resolveUser(ctx, p)
	case p.IsService():
		return a.resolveService(ctx, p)
	default:
		return nil, errors.New("authenticator: jenis principal tidak dikenal")
	}
}

// chainAuthenticator mencoba authenticator berurutan; yang pertama berhasil dipakai.
type chainAuthenticator []port.TokenAuthenticator

func (c chainAuthenticator) Authenticate(ctx context.Context, token string) (*principal.Principal, error) {
	var errs []error
	for _, a := range c {
		p, err := a.Authenticate(ctx, token)
		if err == nil {
			return p, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}
