package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// RegisterSolutionBranchRoutes — cabang aktif company per solution (plan PB).
func RegisterSolutionBranchRoutes(r Routes, h *api.SolutionBranchHandler) {
	g := r.Authenticated.Group("/companies/:companyId/solutions/:solutionId/branches")
	g.GET("", middleware.RequireUserOrService(scopeOrgRead), h.List)
	g.PUT("/:branchId", middleware.RequireUserOrService(scopeOrgWrite), h.Activate)
	g.DELETE("/:branchId", middleware.RequireUserOrService(scopeOrgWrite), h.Deactivate)
}
