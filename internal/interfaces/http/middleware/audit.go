package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/audit"
	"platform-service/internal/app/port"
	"platform-service/internal/domain/audit/constant"
)

const (
	deniedLimit  = 60
	deniedWindow = time.Hour
)

// AuditOrigin menyimpan asal request di context untuk pencatatan audit.
func AuditOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(audit.WithOrigin(c.Request.Context(), c.ClientIP(), c.Request.UserAgent(), c.GetString("request_id")))
		c.Next()
	}
}

// AuditDenied mencatat operasi tulis yang ditolak 403, dibatasi per pelaku agar log tidak bisa
// dibanjiri. Company diambil dari token, bukan path: pemanggil tidak boleh menulis ke log company lain.
func AuditDenied(log port.AuditLog, limiter port.RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		code := apperror.Code(c.GetString("request_err_code"))
		if c.Writer.Status() != http.StatusForbidden || c.Request.Method == http.MethodGet ||
			code == apperror.CodeLicenseManaged || code == apperror.CodeSubscriptionRequired {
			return
		}
		p, ok := PrincipalFrom(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		a := audit.ActorFrom(ctx)
		if allowed, _, err := limiter.Allow(ctx, "audit-denied:"+a.Type+":"+a.ID, deniedLimit, deniedWindow); err != nil || !allowed {
			return
		}
		e := port.AuditEntry{
			Action: constant.ActionAccessDenied, TargetType: constant.TargetRoute,
			Metadata: map[string]any{"method": c.Request.Method, "route": c.FullPath(), "reason": c.GetString("request_err_message")},
		}
		if p.IsUser() {
			e.CompanyID = &p.CompanyID
		} else {
			e.SolutionID = &p.SolutionID
		}
		log.RecordDetached(ctx, e)
	}
}
