package router

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/port"
	"platform-service/internal/config"
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
)

// Handlers berisi semua handler HTTP. Tambah field per domain baru.
type Handlers struct {
	System              *api.SystemHandler
	Solution            *api.SolutionHandler
	JWKS                *api.JWKSHandler
	Auth                *api.AuthHandler
	User                *api.UserHandler
	Client              *api.SolutionClientHandler
	Org                 *api.OrganizationHandler
	SolutionBranch      *api.SolutionBranchHandler
	Benefit             *api.BenefitHandler
	Plan                *api.PlanHandler
	Addon               *api.AddonHandler
	Sub                 *api.SubscriptionHandler
	CompanySubscription *api.CompanySubscriptionHandler
	Usage               *api.UsageHandler
	Ent                 *api.EntitlementHandler
	Recovery            *api.RecoveryHandler
	Perm                *api.PermissionHandler
	Role                *api.RoleHandler
	Authz               *api.AuthzHandler
	Audit               *api.AuditHandler
	Webhook             *api.WebhookHandler
	Dash                *api.DashboardHandler
	Import              *api.SolutionImportHandler
}

type Deps struct {
	Config        *config.Config
	Logger        *slog.Logger
	Authenticator port.TokenAuthenticator
	// Origins — origin solution yang diizinkan CORS di luar CORS_ALLOW_ORIGINS (boleh nil).
	Origins port.OriginAllowlist
	// Limiter — rate limit per IP di endpoint auth publik.
	Limiter  port.RateLimiter
	Audit    port.AuditLog
	Handlers Handlers
}

// Routes adalah konteks yang diterima setiap RegisterXxxRoutes.
type Routes struct {
	// V1 adalah group /api/v1 tanpa autentikasi.
	V1 *gin.RouterGroup
	// Authenticated adalah group /api/v1 yang mewajibkan bearer token valid.
	Authenticated *gin.RouterGroup
	// Deployment menyediakan guard LicenseManaged / OnPremOnly / CloudOnly.
	Deployment *middleware.DeploymentGuard
	// LoginLimit & TokenLimit — rate limit per IP (login; refresh & tukar kode). OAuthLimit sama
	// dengan TokenLimit, tetapi respons 429-nya berformat OAuth.
	LoginLimit, TokenLimit, OAuthLimit gin.HandlerFunc
	// IntrospectLimit — satu backend solution memeriksa banyak token, jadi batasnya tersendiri.
	IntrospectLimit gin.HandlerFunc
	// RecoveryLimit — lupa/reset password & verifikasi email.
	RecoveryLimit gin.HandlerFunc
}

// Setup membangun engine Gin lengkap. Dipakai cmd/app dan testhelper — jangan
// mendaftarkan route di tempat lain.
func Setup(d Deps) *gin.Engine {
	r := gin.New()
	// Tanpa TRUSTED_PROXIES, X-Forwarded-For diabaikan agar IP klien tidak bisa dipalsukan.
	// Nilainya sudah divalidasi config.Validate.
	if err := r.SetTrustedProxies(d.Config.App.TrustedProxies); err != nil {
		panic("router: TRUSTED_PROXIES tidak valid: " + err.Error())
	}
	if len(d.Config.App.TrustedProxies) == 0 && d.Config.App.Env == "production" {
		d.Logger.Warn("TRUSTED_PROXIES kosong: di belakang reverse proxy, semua klien berbagi satu IP dan rate limit")
	}
	r.Use(
		middleware.RequestID(),
		middleware.CORS(d.Config.CORS.AllowOrigins, d.Origins),
		middleware.Locale(),
		middleware.AuditOrigin(),
		middleware.RequestLogger(d.Logger),
		httperror.Middleware(d.Logger),
	)
	r.NoRoute(httperror.NoRoute)

	RegisterSystemRoutes(r, d.Handlers.System)
	RegisterDiscoveryRoutes(r, d.Handlers.JWKS)

	v1 := r.Group("/api/v1")
	limits := d.Config.RateLimit
	routes := Routes{
		RecoveryLimit:   middleware.IPRateLimit(d.Limiter, "recovery", limits.RecoveryPerIP, limits.Window, nil),
		LoginLimit:      middleware.IPRateLimit(d.Limiter, "login", limits.LoginPerIP, limits.Window, nil),
		TokenLimit:      middleware.IPRateLimit(d.Limiter, "token", limits.TokenPerIP, limits.Window, nil),
		OAuthLimit:      middleware.IPRateLimit(d.Limiter, "oauth", limits.TokenPerIP, limits.Window, api.WriteOAuthRateLimited),
		IntrospectLimit: middleware.IPRateLimit(d.Limiter, "introspect", limits.IntrospectPerIP, limits.Window, api.WriteOAuthRateLimited),
		V1:              v1,
		Authenticated:   v1.Group("", middleware.Authenticate(d.Authenticator), middleware.AuditDenied(d.Audit, d.Limiter)),
		Deployment:      middleware.NewDeploymentGuard(d.Config.App.DeploymentMode),
	}
	registerDomainRoutes(routes, d.Handlers)

	return r
}

// registerDomainRoutes memanggil RegisterXxxRoutes tiap domain.
func registerDomainRoutes(r Routes, h Handlers) {
	RegisterSolutionRoutes(r, h.Solution)
	RegisterJWKSRoutes(r, h.JWKS)
	RegisterAuthRoutes(r, h.Auth)
	RegisterUserRoutes(r, h.User)
	RegisterRecoveryRoutes(r, h.Recovery)
	RegisterSolutionClientRoutes(r, h.Client)
	RegisterOrganizationRoutes(r, h.Org)
	RegisterSolutionBranchRoutes(r, h.SolutionBranch)
	RegisterBenefitRoutes(r, h.Benefit)
	RegisterPlanRoutes(r, h.Plan)
	RegisterAddonRoutes(r, h.Addon)
	RegisterSubscriptionRoutes(r, h.Sub)
	RegisterCompanySubscriptionRoutes(r, h.CompanySubscription)
	RegisterUsageRoutes(r, h.Usage)
	RegisterEntitlementRoutes(r, h.Ent)
	RegisterPermissionRoutes(r, h.Perm)
	RegisterRoleRoutes(r, h.Role)
	RegisterAuthzRoutes(r, h.Authz)
	RegisterWebhookRoutes(r, h.Webhook)
	RegisterAuditRoutes(r, h.Audit)
	RegisterDashboardRoutes(r, h.Dash)
	RegisterSolutionImportRoutes(r, h.Import)
}
