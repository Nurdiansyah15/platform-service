package router

import (
	"platform-service/internal/domain/solutionclient/constant"
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// RegisterSolutionImportRoutes — impor company dari solution standalone (docs/domain/solution-import.md).
// User: hanya platform admin (dicek usecase). Service: org:import milik solution tersebut.
func RegisterSolutionImportRoutes(r Routes, h *api.SolutionImportHandler) {
	r.Authenticated.GET("/import-schemas/:version", h.Schema)
	r.Authenticated.POST("/solutions/:solutionId/imports", middleware.RequireUserOrService(constant.ScopeOrgImport), h.Apply)
	r.Authenticated.POST("/solutions/:solutionId/imports/dry-run", middleware.RequireUserOrService(constant.ScopeOrgImport), h.DryRun)
	r.Authenticated.GET("/solutions/:solutionId/imports/:importId", middleware.RequireUserOrService(constant.ScopeOrgImport), h.Get)
}
