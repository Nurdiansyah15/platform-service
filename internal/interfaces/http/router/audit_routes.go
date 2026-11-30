package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// RegisterAuditRoutes — jejak audit, hanya untuk token user.
func RegisterAuditRoutes(r Routes, h *api.AuditHandler) {
	r.Authenticated.GET("/companies/:companyId/audit-logs", middleware.RequireUser(), h.ListCompany)
	r.Authenticated.GET("/admin/audit-logs", middleware.RequirePlatformAdmin(), h.ListAll)
}
