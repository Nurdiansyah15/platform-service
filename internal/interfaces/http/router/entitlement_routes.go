package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// RegisterEntitlementRoutes — Effective Entitlements (spec §3.10).
func RegisterEntitlementRoutes(r Routes, h *api.EntitlementHandler) {
	g := r.Authenticated.Group("/companies/:companyId/solutions/:solutionId/entitlements",
		middleware.RequireUserOrService(scopeEntitlementsRead))
	g.GET("", h.List)
	g.GET("/:benefitCode", h.Get)
	g.POST("/check", h.Check)

	read := r.Authenticated.Group("/companies/:companyId/solutions/:solutionId", middleware.RequireUserOrService(scopeEntitlementsRead))
	read.GET("/usage", h.ListUsage)
	read.GET("/usage/:benefitCode", h.GetUsage)

	admin := r.Authenticated.Group("/companies/:companyId/solutions/:solutionId/overrides", middleware.RequirePlatformAdmin())
	admin.GET("", h.ListOverrides)
	admin.PUT("/:benefitCode", r.Deployment.LicenseManaged(), h.SetOverride)
	admin.DELETE("/:benefitCode", r.Deployment.LicenseManaged(), h.RemoveOverride)
}
