package api

import (
	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/entitlement"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

type EntitlementHandler struct {
	useCase   *entitlement.EntitlementUseCase
	overrides *entitlement.OverrideUseCase
}

func NewEntitlementHandler(useCase *entitlement.EntitlementUseCase, overrides *entitlement.OverrideUseCase) *EntitlementHandler {
	return &EntitlementHandler{useCase: useCase, overrides: overrides}
}

// List godoc
//
//	@Summary		Effective entitlements
//	@Description	Dihitung dari snapshot subscription (sum: plan + add-on × quantity; max/min; any_true; override: add-on terbaru). -1 = unlimited. Benefit di-meter memuat limit, used, remaining. Override company menggantikan hasil akhirnya. ETag mencakup seluruh isi; kirim If-None-Match untuk 304.
//	@Tags			Entitlements
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId		path		string	true	"Company ID"
//	@Param			solutionId		path		string	true	"Solution ID"
//	@Success		200				{object}	respond.SuccessBody{data=dto.EntitlementsResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/entitlements [get]
func (h *EntitlementHandler) List(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.List(c.Request.Context(), actor, param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OKWithETag(c, "entitlements", resp)
}

// Get godoc
//
//	@Summary	Effective entitlement of one benefit
//	@Tags		Entitlements
//	@Security	BearerAuth
//	@Produce	json
//	@Param		companyId		path		string	true	"Company ID"
//	@Param		solutionId		path		string	true	"Solution ID"
//	@Param		benefitCode		path		string	true	"Benefit code"
//	@Success	200				{object}	respond.SuccessBody{data=dto.EntitlementResponse}
//	@Failure	401,403,404,422	{object}	respond.ErrorBody
//	@Router		/api/v1/companies/{companyId}/solutions/{solutionId}/entitlements/{benefitCode} [get]
func (h *EntitlementHandler) Get(c *gin.Context) {
	var param dto.EntitlementBenefitParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Get(c.Request.Context(), actor, param.CompanyID, param.SolutionID, param.BenefitCode)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "entitlement", resp)
}

// Check godoc
//
//	@Summary		Check quota
//	@Description	Memeriksa apakah pemakaian boleh ditambah. Hanya membaca, tidak memesan kuota. adding default 1; tanpa current memakai pemakaian terakhir.
//	@Tags			Entitlements
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			body	body	dto.CheckEntitlementsRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.CheckEntitlementsResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/entitlements/check [post]
func (h *EntitlementHandler) Check(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CheckEntitlementsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Check(c.Request.Context(), actor, param.CompanyID, param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "entitlements checked", resp)
}

// ListUsage godoc
//
//	@Summary		Current usage
//	@Description	Semua benefit yang di-meter, termasuk yang tidak diberikan plan.
//	@Tags			Usage
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=[]dto.UsageItemResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/usage [get]
func (h *EntitlementHandler) ListUsage(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Usage(c.Request.Context(), actor, param.CompanyID, param.SolutionID, "")
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "usage", resp)
}

// GetUsage godoc
//
//	@Summary		Current usage of one benefit
//	@Description	404 bila benefit tidak ada atau tidak di-meter.
//	@Tags			Usage
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			benefitCode	path	string	true	"Benefit code"
//	@Success		200	{object}	respond.SuccessBody{data=dto.UsageItemResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/usage/{benefitCode} [get]
func (h *EntitlementHandler) GetUsage(c *gin.Context) {
	var param dto.EntitlementBenefitParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Usage(c.Request.Context(), actor, param.CompanyID, param.SolutionID, param.BenefitCode)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "usage", resp[0])
}

// ListOverrides godoc
//
//	@Summary		List entitlement overrides
//	@Description	Termasuk yang sudah berakhir.
//	@Tags			Entitlements
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=[]dto.OverrideResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/overrides [get]
func (h *EntitlementHandler) ListOverrides(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.overrides.List(c.Request.Context(), param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "overrides", resp)
}

// SetOverride godoc
//
//	@Summary		Set entitlement override
//	@Description	Menggantikan hasil akhir satu benefit untuk company, setelah agregasi plan dan add-on. Satu per benefit.
//	@Tags			Entitlements
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			benefitCode	path	string	true	"Benefit code"
//	@Param			body	body	dto.SetOverrideRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.OverrideResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/overrides/{benefitCode} [put]
func (h *EntitlementHandler) SetOverride(c *gin.Context) {
	var param dto.EntitlementBenefitParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.SetOverrideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.overrides.Set(c.Request.Context(), actor, param.CompanyID, param.SolutionID, param.BenefitCode, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "override set", resp)
}

// RemoveOverride godoc
//
//	@Summary		Remove entitlement override
//	@Description	Hak kembali mengikuti plan dan add-on.
//	@Tags			Entitlements
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			benefitCode	path	string	true	"Benefit code"
//	@Success		200	{object}	respond.SuccessBody
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/overrides/{benefitCode} [delete]
func (h *EntitlementHandler) RemoveOverride(c *gin.Context) {
	var param dto.EntitlementBenefitParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	if err := h.overrides.Remove(c.Request.Context(), param.CompanyID, param.SolutionID, param.BenefitCode); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "override removed", nil)
}
