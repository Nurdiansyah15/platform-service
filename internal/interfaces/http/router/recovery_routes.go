package router

import (
	"platform-service/internal/interfaces/http/handler/api"
	"platform-service/internal/interfaces/http/middleware"
)

// RegisterRecoveryRoutes — pemulihan akun: lupa & reset password, verifikasi email.
func RegisterRecoveryRoutes(r Routes, h *api.RecoveryHandler) {
	r.V1.GET("/auth/password/policy", h.PasswordPolicy)
	r.V1.POST("/auth/password/forgot", r.RecoveryLimit, h.ForgotPassword)
	r.V1.POST("/auth/register", r.RecoveryLimit, h.Register)
	r.V1.POST("/auth/register/complete", r.RecoveryLimit, h.CompleteRegistration)
	r.V1.POST("/auth/password/reset", r.RecoveryLimit, h.ResetPassword)
	r.V1.POST("/auth/email/verify", r.RecoveryLimit, h.VerifyEmail)

	r.Authenticated.POST("/users/me/email/verification", middleware.RequireUser(), h.SendVerification)
	r.Authenticated.POST("/companies/:companyId/users/:userId/password-reset",
		middleware.RequireUserOrService(scopeUsersWrite), h.CompanyPasswordReset)
	r.Authenticated.PATCH("/companies/:companyId/users/:userId/identifiers",
		middleware.RequireUserOrService(scopeUsersWrite), h.CompanyUpdateIdentifiers)
}
