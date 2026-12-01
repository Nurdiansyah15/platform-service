package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// Scope service untuk membaca subscription & entitlement (spec §2.8).
const scopeEntitlementsRead = "entitlements:read"

// RegisterSubscriptionRoutes — Subscription & Subscription Add-ons (spec §3.8, §3.9).
func RegisterSubscriptionRoutes(r Routes, h *api.SubscriptionHandler) {
	read := r.Authenticated.Group("", middleware.RequireUserOrService(scopeEntitlementsRead))
	read.GET("/companies/:companyId/subscriptions", h.List)
	read.GET("/subscriptions/:subscriptionId", h.Get)
	read.GET("/subscriptions/:subscriptionId/addons", h.ListAddons)

	r.Authenticated.GET("/subscriptions", middleware.RequirePlatformAdmin(), h.ListAll)

	r.Authenticated.GET("/solutions/:solutionId/gate-preview", middleware.RequirePlatformAdmin(), h.GatePreview)

	admin := r.Authenticated.Group("", middleware.RequirePlatformAdmin(), r.Deployment.LicenseManaged())
	admin.POST("/plans/:planId/apply", h.ApplyPlan)
	admin.PUT("/solutions/:solutionId/access-mode", h.SetAccessMode)
	admin.POST("/solutions/:solutionId/enroll", h.Enroll)
	admin.POST("/companies/:companyId/subscriptions", h.Create)
	admin.POST("/subscriptions/:subscriptionId/change-plan", h.ChangePlan)
	admin.POST("/subscriptions/:subscriptionId/cancel", h.Cancel)
	admin.PATCH("/subscriptions/:subscriptionId", h.Update)
	admin.POST("/subscriptions/:subscriptionId/reactivate", h.Reactivate)
	admin.POST("/subscriptions/:subscriptionId/scheduled-change/cancel", h.CancelScheduledChange)
	admin.PATCH("/subscriptions/:subscriptionId/addons/:subscriptionAddonId", h.UpdateAddon)
	admin.DELETE("/subscriptions/:subscriptionId/addons/:subscriptionAddonId", h.RemoveAddon)
	admin.POST("/subscriptions/:subscriptionId/addons", h.AddAddon)
}
