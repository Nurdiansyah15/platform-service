package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// RegisterCompanySubscriptionRoutes — langganan dari sisi company dan pengajuan plan.
func RegisterCompanySubscriptionRoutes(r Routes, h *api.CompanySubscriptionHandler) {
	const base = "/companies/:companyId/solutions/:solutionId"
	r.Authenticated.GET(base+"/subscription", middleware.RequireUserOrService(scopeEntitlementsRead), h.Get)

	user := r.Authenticated.Group("", middleware.RequireUser())
	user.GET(base+"/plans", h.ListPlans)
	user.GET(base+"/plan-requests", h.ListCompanyRequests)

	// Permission subscription.manage diperiksa usecase.
	write := r.Authenticated.Group("", middleware.RequireUser(), r.Deployment.LicenseManaged())
	write.POST(base+"/subscribe", h.Subscribe)
	write.POST(base+"/subscription/change-plan", h.ChangePlan)
	write.POST(base+"/subscription/cancel", h.Cancel)
	write.POST(base+"/subscription/resume", h.Resume)
	write.POST(base+"/subscription/scheduled-change/cancel", h.CancelScheduledChange)
	write.POST(base+"/plan-requests", h.RequestPlan)
	write.POST("/plan-requests/:planRequestId/cancel", h.CancelRequest)

	r.Authenticated.GET("/plan-requests", middleware.RequirePlatformAdmin(), h.ListRequests)
	admin := r.Authenticated.Group("/plan-requests/:planRequestId", middleware.RequirePlatformAdmin(), r.Deployment.LicenseManaged())
	admin.POST("/approve", h.ApproveRequest)
	admin.POST("/reject", h.RejectRequest)
}
