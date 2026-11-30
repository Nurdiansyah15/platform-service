package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

const scopeEventsRead = "events:read"

// RegisterWebhookRoutes — Webhooks & Events (spec §3.18).
func RegisterWebhookRoutes(r Routes, h *api.WebhookHandler) {
	r.Authenticated.POST("/solutions/:solutionId/webhooks", middleware.RequirePlatformAdmin(), h.Create)
	admin := r.Authenticated.Group("", middleware.RequirePlatformAdmin())
	admin.GET("/solutions/:solutionId/webhooks", h.List)
	admin.GET("/webhooks/:webhookId", h.Get)
	admin.PATCH("/webhooks/:webhookId", h.Update)
	admin.DELETE("/webhooks/:webhookId", h.Delete)
	admin.POST("/webhooks/:webhookId/rotate-secret", h.RotateSecret)
	admin.POST("/webhooks/:webhookId/test", h.Test)
	admin.GET("/webhooks/:webhookId/deliveries", h.ListDeliveries)
	admin.POST("/webhook-deliveries/:deliveryId/retry", h.RetryDelivery)

	r.Authenticated.GET("/event-types", h.EventTypes)
	r.Authenticated.GET("/events", middleware.RequireService(scopeEventsRead), h.ListEvents)
}
