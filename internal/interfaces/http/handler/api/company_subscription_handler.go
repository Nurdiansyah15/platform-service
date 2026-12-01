package api

import (
	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/subscription"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

// CompanySubscriptionHandler — langganan dari sisi company dan pengajuan plan.
type CompanySubscriptionHandler struct {
	useCase *subscription.CompanySubscriptionUseCase
}

func NewCompanySubscriptionHandler(useCase *subscription.CompanySubscriptionUseCase) *CompanySubscriptionHandler {
	return &CompanySubscriptionHandler{useCase: useCase}
}

// Get godoc
//
//	@Summary		Company subscription state
//	@Description	Langganan berjalan, ketersediaan trial, dan pengajuan yang menunggu.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.CompanySubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/subscription [get]
func (h *CompanySubscriptionHandler) Get(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Get(c.Request.Context(), actor, param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription", resp)
}

// ListPlans godoc
//
//	@Summary		Plans available to the company
//	@Description	Plan publik beserta cara mendapatkannya (action) dan pemakaian yang tidak muat.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=[]dto.CompanyPlanResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/plans [get]
func (h *CompanySubscriptionHandler) ListPlans(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.ListPlans(c.Request.Context(), actor, param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "plans", resp)
}

// Subscribe godoc
//
//	@Summary		Subscribe to a self-service plan
//	@Description	Trial dimulai bila tersedia. Mengulang dengan plan yang sama menghasilkan 200 dengan langganan yang ada.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			body	body	dto.SubscribeRequest	true	"Body"
//	@Success		201	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/subscribe [post]
func (h *CompanySubscriptionHandler) Subscribe(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.SubscribeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, created, err := h.useCase.Subscribe(c.Request.Context(), actor, param.CompanyID, param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	if created {
		respond.Created(c, "subscribed", resp)
		return
	}
	respond.OK(c, "already subscribed", resp)
}

// ChangePlan godoc
//
//	@Summary		Change plan (company)
//	@Description	Hanya plan self-service, tanpa force. 409 dengan daftar benefit bila pemakaian tidak muat.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			body	body	dto.CompanyChangePlanRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/subscription/change-plan [post]
func (h *CompanySubscriptionHandler) ChangePlan(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CompanyChangePlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.ChangePlan(c.Request.Context(), actor, param.CompanyID, param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "plan changed", resp)
}

// Cancel godoc
//
//	@Summary		Cancel at period end (company)
//	@Description	Berhenti di akhir periode atau trial.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/subscription/cancel [post]
func (h *CompanySubscriptionHandler) Cancel(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Cancel(c.Request.Context(), actor, param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "cancellation scheduled", resp)
}

// Resume godoc
//
//	@Summary		Undo scheduled cancellation (company)
//	@Description	409 bila tidak ada pembatalan terjadwal.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/subscription/resume [post]
func (h *CompanySubscriptionHandler) Resume(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Resume(c.Request.Context(), actor, param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription resumed", resp)
}

// CancelScheduledChange godoc
//
//	@Summary		Cancel scheduled plan change (company)
//	@Description	409 bila tidak ada perubahan terjadwal.
//	@Tags			Company Subscription
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/subscription/scheduled-change/cancel [post]
func (h *CompanySubscriptionHandler) CancelScheduledChange(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.CancelScheduledChange(c.Request.Context(), actor, param.CompanyID, param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "scheduled change canceled", resp)
}

// RequestPlan godoc
//
//	@Summary		Request a plan
//	@Description	Untuk plan publik yang tidak dapat dipilih sendiri. Maksimal satu yang menunggu per solution.
//	@Tags			Plan Requests
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			body	body	dto.CreatePlanRequestRequest	true	"Body"
//	@Success		201	{object}	respond.SuccessBody{data=dto.PlanRequestResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/plan-requests [post]
func (h *CompanySubscriptionHandler) RequestPlan(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CreatePlanRequestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.RequestPlan(c.Request.Context(), actor, param.CompanyID, param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Created(c, "plan requested", resp)
}

// ListCompanyRequests godoc
//
//	@Summary		List company plan requests
//	@Description	Semua status.
//	@Tags			Plan Requests
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId	path	string	true	"Company ID"
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			page	query	int	false	"Halaman"
//	@Param			limit	query	int	false	"Jumlah per halaman"
//	@Success		200	{object}	respond.SuccessBody{data=[]dto.PlanRequestResponse,meta=dto.Meta}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/plan-requests [get]
func (h *CompanySubscriptionHandler) ListCompanyRequests(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var q dto.PaginationParams
	if err := c.ShouldBindQuery(&q); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	items, meta, err := h.useCase.ListCompanyRequests(c.Request.Context(), actor, param.CompanyID, param.SolutionID, q)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, 200, "plan requests", items, meta)
}

// CancelRequest godoc
//
//	@Summary		Cancel a pending plan request
//	@Description	Oleh company pengaju.
//	@Tags			Plan Requests
//	@Security		BearerAuth
//	@Produce		json
//	@Param			planRequestId	path	string	true	"Plan request ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.PlanRequestResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/plan-requests/{planRequestId}/cancel [post]
func (h *CompanySubscriptionHandler) CancelRequest(c *gin.Context) {
	var param dto.PlanRequestIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.CancelRequest(c.Request.Context(), actor, param.PlanRequestID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "plan request canceled", resp)
}

// ListRequests godoc
//
//	@Summary		List plan requests
//	@Description	Lintas company, platform admin.
//	@Tags			Plan Requests
//	@Security		BearerAuth
//	@Produce		json
//	@Param			status	query	string	false	"pending | approved | rejected | canceled"
//	@Param			company_id	query	string	false	"Filter"
//	@Param			solution_id	query	string	false	"Filter"
//	@Param			search	query	string	false	"Nama company"
//	@Param			page	query	int	false	"Halaman"
//	@Param			limit	query	int	false	"Jumlah per halaman"
//	@Success		200	{object}	respond.SuccessBody{data=[]dto.PlanRequestResponse,meta=dto.Meta}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/plan-requests [get]
func (h *CompanySubscriptionHandler) ListRequests(c *gin.Context) {
	var q dto.ListPlanRequestQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httperror.Handle(c, err)
		return
	}
	items, meta, err := h.useCase.ListRequests(c.Request.Context(), q)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, 200, "plan requests", items, meta)
}

// ApproveRequest godoc
//
//	@Summary		Approve a plan request
//	@Description	Memasang plan: langganan baru, atau ganti plan. Bila tidak dapat dipasang, pengajuan tetap menunggu.
//	@Tags			Plan Requests
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			planRequestId	path	string	true	"Plan request ID"
//	@Param			body	body	dto.ApprovePlanRequestRequest	false	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.PlanRequestResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/plan-requests/{planRequestId}/approve [post]
func (h *CompanySubscriptionHandler) ApproveRequest(c *gin.Context) {
	var param dto.PlanRequestIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ApprovePlanRequestRequest
	// Body opsional.
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			httperror.Handle(c, err)
			return
		}
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.ApproveRequest(c.Request.Context(), actor, param.PlanRequestID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "plan request approved", resp)
}

// RejectRequest godoc
//
//	@Summary		Reject a plan request
//	@Description	Alasan wajib dan terlihat oleh company.
//	@Tags			Plan Requests
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			planRequestId	path	string	true	"Plan request ID"
//	@Param			body	body	dto.RejectPlanRequestRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.PlanRequestResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/plan-requests/{planRequestId}/reject [post]
func (h *CompanySubscriptionHandler) RejectRequest(c *gin.Context) {
	var param dto.PlanRequestIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.RejectPlanRequestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.RejectRequest(c.Request.Context(), actor, param.PlanRequestID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "plan request rejected", resp)
}
