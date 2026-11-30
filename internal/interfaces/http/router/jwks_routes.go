package router

import (
	"github.com/gin-gonic/gin"

	"platform-service/internal/interfaces/http/handler/api"
)

// RegisterDiscoveryRoutes — dokumen discovery berada di root issuer (OpenID Connect Discovery §4).
func RegisterDiscoveryRoutes(r *gin.Engine, h *api.JWKSHandler) {
	r.GET("/.well-known/openid-configuration", h.OpenIDConfiguration)
}

// RegisterJWKSRoutes — endpoint publik discovery key (spec §3.16).
func RegisterJWKSRoutes(r Routes, h *api.JWKSHandler) {
	r.V1.GET("/.well-known/jwks.json", h.JWKS)
}
