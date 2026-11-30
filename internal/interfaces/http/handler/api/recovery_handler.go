package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/recovery"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

type RecoveryHandler struct {
	useCase *recovery.RecoveryUseCase
}

func NewRecoveryHandler(useCase *recovery.RecoveryUseCase) *RecoveryHandler {
	return &RecoveryHandler{useCase: useCase}
}

// PasswordPolicy godoc
//
//	@Summary	Password policy
//	@Tags		Auth
//	@Produce	json
//	@Success	200	{object}	respond.SuccessBody{data=dto.PasswordPolicyResponse}
//	@Router		/api/v1/auth/password/policy [get]
func (h *RecoveryHandler) PasswordPolicy(c *gin.Context) {
	respond.OK(c, "password policy", h.useCase.Policy())
}

// ForgotPassword godoc
//
//	@Summary		Forgot password
//	@Description	Selalu 202, baik akun ada maupun tidak. Link reset dikirim ke email akun.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.ForgotPasswordRequest	true	"Identifier"
//	@Success		202		{object}	respond.SuccessBody
//	@Failure		422,429	{object}	respond.ErrorBody
//	@Router			/api/v1/auth/password/forgot [post]
func (h *RecoveryHandler) ForgotPassword(c *gin.Context) {
	var req dto.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	if err := h.useCase.Forgot(c.Request.Context(), req, c.GetString("locale")); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Success(c, http.StatusAccepted, "if the account exists, an email will be sent", nil)
}

// Register godoc
//
//	@Summary		Register
//	@Description	Selalu 202, baik email sudah terdaftar maupun belum. Email baru menerima tautan pendaftaran; akun baru dibuat saat tautan dipakai. 403 bila pendaftaran mandiri dimatikan.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body		body		dto.RegisterRequest	true	"Email"
//	@Success		202			{object}	respond.SuccessBody
//	@Failure		403,422,429	{object}	respond.ErrorBody
//	@Router			/api/v1/auth/register [post]
func (h *RecoveryHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	if err := h.useCase.Register(c.Request.Context(), req, c.GetString("locale")); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Success(c, http.StatusAccepted, "an email will be sent to this address", nil)
}

// CompleteRegistration godoc
//
//	@Summary		Complete registration
//	@Description	Token sekali pakai dari email pendaftaran. Email langsung terverifikasi. Password yang melanggar aturan tidak menghanguskan token.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body				body		dto.CompleteRegistrationRequest	true	"Token, nama, password"
//	@Success		201					{object}	respond.SuccessBody{data=dto.RegistrationResponse}
//	@Failure		400,403,409,422,429	{object}	respond.ErrorBody
//	@Router			/api/v1/auth/register/complete [post]
func (h *RecoveryHandler) CompleteRegistration(c *gin.Context) {
	var req dto.CompleteRegistrationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.CompleteRegistration(c.Request.Context(), req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Created(c, "account created", resp)
}

// ResetPassword godoc
//
//	@Summary		Reset password
//	@Description	Token sekali pakai dari email atau link admin. Semua sesi dicabut. Password yang melanggar aturan tidak menghanguskan token.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body		body		dto.ResetPasswordRequest	true	"Token + password baru"
//	@Success		200			{object}	respond.SuccessBody{data=dto.ResetPasswordResponse}
//	@Failure		400,422,429	{object}	respond.ErrorBody
//	@Router			/api/v1/auth/password/reset [post]
func (h *RecoveryHandler) ResetPassword(c *gin.Context) {
	var req dto.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Reset(c.Request.Context(), req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "password reset", resp)
}

// VerifyEmail godoc
//
//	@Summary	Verify email
//	@Tags		Auth
//	@Accept		json
//	@Produce	json
//	@Param		body		body		dto.VerifyEmailRequest	true	"Token"
//	@Success	200			{object}	respond.SuccessBody{data=dto.ResetPasswordResponse}
//	@Failure	400,409,422,429	{object}	respond.ErrorBody
//	@Router		/api/v1/auth/email/verify [post]
func (h *RecoveryHandler) VerifyEmail(c *gin.Context) {
	var req dto.VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.VerifyEmail(c.Request.Context(), req, c.GetString("locale"))
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "email verified", resp)
}

// SendVerification godoc
//
//	@Summary		Send email verification
//	@Description	Mengirim link verifikasi ke email sendiri. Sudah terverifikasi → tidak ada efek.
//	@Tags			Users
//	@Security		BearerAuth
//	@Produce		json
//	@Success		202				{object}	respond.SuccessBody
//	@Failure		401,403,422,429	{object}	respond.ErrorBody
//	@Router			/api/v1/users/me/email/verification [post]
func (h *RecoveryHandler) SendVerification(c *gin.Context) {
	actor, _ := middleware.PrincipalFrom(c)
	if err := h.useCase.SendVerification(c.Request.Context(), actor, c.GetString("locale")); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Success(c, http.StatusAccepted, "verification email queued", nil)
}

// CompanyPasswordReset godoc
//
//	@Summary		Reset a member's password
//	@Description	delivery=link: link sekali pakai, tampil sekali. delivery=email: dikirim ke email terverifikasi. Platform admin, diri sendiri, dan (untuk link) member company lain atau pemegang role console ditolak 403.
//	@Tags			Companies
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId			path		string							true	"Company ID"
//	@Param			userId				path		string							true	"User ID"
//	@Param			body				body		dto.CompanyPasswordResetRequest	true	"Cara penyerahan"
//	@Success		200					{object}	respond.SuccessBody{data=dto.CompanyPasswordResetResponse}
//	@Failure		401,403,404,422,429	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/users/{userId}/password-reset [post]
func (h *RecoveryHandler) CompanyPasswordReset(c *gin.Context) {
	var param dto.CompanyUserParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CompanyPasswordResetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	// Respons memuat link sekali pakai.
	c.Header("Cache-Control", "no-store")
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.CompanyReset(c.Request.Context(), actor, param.CompanyID, param.UserID, req, c.GetString("locale"))
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "password reset issued", resp)
}

// CompanyUpdateIdentifiers godoc
//
//	@Summary		Update a member's login identifiers
//	@Description	Email, telepon, dan username unik di seluruh platform. Pembatasan target sama dengan password-reset delivery=link. Email baru belum terverifikasi; token hidup dibatalkan dan alamat lama diberi tahu.
//	@Tags			Companies
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId			path		string							true	"Company ID"
//	@Param			userId				path		string							true	"User ID"
//	@Param			body				body		dto.UpdateIdentifiersRequest	true	"Identifier"
//	@Success		200					{object}	respond.SuccessBody{data=dto.IdentifiersResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/users/{userId}/identifiers [patch]
func (h *RecoveryHandler) CompanyUpdateIdentifiers(c *gin.Context) {
	var param dto.CompanyUserParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.UpdateIdentifiersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.CompanyUpdateIdentifiers(c.Request.Context(), actor, param.CompanyID, param.UserID, req, c.GetString("locale"))
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "identifiers updated", resp)
}
