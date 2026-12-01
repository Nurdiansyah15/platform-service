package api

import (
	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/subscription"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

type SubscriptionHandler struct {
	useCase *subscription.SubscriptionUseCase
}

func NewSubscriptionHandler(useCase *subscription.SubscriptionUseCase) *SubscriptionHandler {
	return &SubscriptionHandler{useCase: useCase}
}

// Create godoc
//
//	@Summary		Create subscription
//	@Description	Membekukan benefit plan ke snapshot. Maksimal satu subscription hidup (trialing/active/past_due) per company per solution.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			companyId			path		string							true	"Company ID"
//	@Param			body				body		dto.CreateSubscriptionRequest	true	"Subscription"
//	@Success		201					{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/subscriptions [post]
func (h *SubscriptionHandler) Create(c *gin.Context) {
	var param dto.CompanyIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CreateSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Create(c.Request.Context(), param.CompanyID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Created(c, "subscription created", resp)
}

// List godoc
//
//	@Summary		List company subscriptions
//	@Description	Token service hanya melihat subscription solution miliknya.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId		path		string	true	"Company ID"
//	@Param			status			query		string	false	"trialing | active | past_due | canceled | expired"
//	@Param			page			query		int		false	"Halaman"
//	@Param			limit			query		int		false	"Jumlah per halaman (maks 100)"
//	@Param			sort_by			query		string	false	"created_at | status | current_period_end"
//	@Param			sort_type		query		string	false	"asc | desc"
//	@Success		200				{object}	respond.SuccessBody{data=[]dto.SubscriptionResponse,meta=dto.Meta}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/subscriptions [get]
func (h *SubscriptionHandler) List(c *gin.Context) {
	var param dto.CompanyIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ListSubscriptionQuery
	if err := c.ShouldBindQuery(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	items, meta, err := h.useCase.List(c.Request.Context(), actor, param.CompanyID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, 200, "subscriptions", items, meta)
}

// ChangePlan godoc
//
//	@Summary		Change subscription plan
//	@Description	Tanpa effective: langsung berlaku bila tidak ada hak yang berkurang, selain itu di akhir periode. Perubahan langsung memulai periode baru, kecuali saat trial (tanggal akhirnya tetap). 409 dengan daftar benefit bila pemakaian tidak muat; force melewatinya.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			subscriptionId		path		string					true	"Subscription ID"
//	@Param			body				body		dto.ChangePlanRequest	true	"Plan baru"
//	@Success		200					{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId}/change-plan [post]
func (h *SubscriptionHandler) ChangePlan(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ChangePlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.ChangePlan(c.Request.Context(), param.SubscriptionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription plan changed", resp)
}

// Cancel godoc
//
//	@Summary	Cancel subscription
//	@Tags		Subscriptions
//	@Security	BearerAuth
//	@Produce	json
//	@Param		subscriptionId		path		string	true	"Subscription ID"
//	@Success	200					{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure	401,403,404,409,422	{object}	respond.ErrorBody
//	@Router		/api/v1/subscriptions/{subscriptionId}/cancel [post]
func (h *SubscriptionHandler) Cancel(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CancelSubscriptionRequest
	// Body opsional: tanpa body = seketika.
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			httperror.Handle(c, err)
			return
		}
	}
	resp, err := h.useCase.Cancel(c.Request.Context(), param.SubscriptionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription canceled", resp)
}

// ListAddons godoc
//
//	@Summary	List subscription add-ons
//	@Tags		Subscriptions
//	@Security	BearerAuth
//	@Produce	json
//	@Param		subscriptionId	path		string	true	"Subscription ID"
//	@Success	200				{object}	respond.SuccessBody{data=[]dto.SubscriptionAddonResponse}
//	@Failure	401,403,404,422	{object}	respond.ErrorBody
//	@Router		/api/v1/subscriptions/{subscriptionId}/addons [get]
func (h *SubscriptionHandler) ListAddons(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	items, err := h.useCase.ListAddons(c.Request.Context(), actor, param.SubscriptionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription add-ons", items)
}

// AddAddon godoc
//
//	@Summary		Add add-on to subscription
//	@Description	Membekukan benefit add-on ke snapshot. Add-on yang pernah dibatalkan diaktifkan ulang.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			subscriptionId		path		string								true	"Subscription ID"
//	@Param			body				body		dto.AddSubscriptionAddonRequest		true	"Add-on"
//	@Success		201					{object}	respond.SuccessBody{data=dto.SubscriptionAddonResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId}/addons [post]
func (h *SubscriptionHandler) AddAddon(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.AddSubscriptionAddonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.AddAddon(c.Request.Context(), param.SubscriptionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Created(c, "subscription add-on added", resp)
}

// ApplyPlan godoc
//
//	@Summary		Apply plan to live subscriptions
//	@Description	Menyegarkan snapshot semua subscription hidup plan ini dengan benefit plan saat ini. dry_run melaporkan dampaknya tanpa mengubah apa pun, termasuk company yang haknya berkurang.
//	@Tags			Plans
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			planId	path	string	true	"Plan ID"
//	@Param			body	body	dto.ApplyPlanRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.ApplyPlanResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/plans/{planId}/apply [post]
func (h *SubscriptionHandler) ApplyPlan(c *gin.Context) {
	var param dto.PlanIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ApplyPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.ApplyPlan(c.Request.Context(), param.PlanID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "plan applied", resp)
}

// Get godoc
//
//	@Summary		Get subscription
//	@Description	note hanya terisi untuk platform admin.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			subscriptionId	path	string	true	"Subscription ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId} [get]
func (h *SubscriptionHandler) Get(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Get(c.Request.Context(), actor, param.SubscriptionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription", resp)
}

// Update godoc
//
//	@Summary		Update subscription terms
//	@Description	Perpanjangan otomatis, akhir periode atau trial, harga khusus, dan catatan internal. Akhir periode baru mengaktifkan lagi past_due.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			subscriptionId	path	string	true	"Subscription ID"
//	@Param			body	body	dto.UpdateSubscriptionRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId} [patch]
func (h *SubscriptionHandler) Update(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.UpdateSubscriptionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Update(c.Request.Context(), param.SubscriptionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription updated", resp)
}

// Reactivate godoc
//
//	@Summary		Reactivate subscription
//	@Description	Mencabut pembatalan terjadwal, atau melanjutkan past_due dengan periode yang disambung. Subscription yang sudah berakhir ditolak 409.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			subscriptionId	path	string	true	"Subscription ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId}/reactivate [post]
func (h *SubscriptionHandler) Reactivate(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Reactivate(c.Request.Context(), param.SubscriptionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "subscription reactivated", resp)
}

// CancelScheduledChange godoc
//
//	@Summary		Cancel scheduled plan change
//	@Description	409 bila tidak ada perubahan terjadwal.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			subscriptionId	path	string	true	"Subscription ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId}/scheduled-change/cancel [post]
func (h *SubscriptionHandler) CancelScheduledChange(c *gin.Context) {
	var param dto.SubscriptionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.CancelScheduledChange(c.Request.Context(), param.SubscriptionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "scheduled change canceled", resp)
}

// UpdateAddon godoc
//
//	@Summary		Update subscription add-on
//	@Description	Mengubah jumlah dan menyalin ulang benefit add-on. Harga satuan saat pembelian tetap.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			subscriptionId	path	string	true	"Subscription ID"
//	@Param			subscriptionAddonId	path	string	true	"Subscription add-on ID"
//	@Param			body	body	dto.UpdateSubscriptionAddonRequest	true	"Body"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionAddonResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId}/addons/{subscriptionAddonId} [patch]
func (h *SubscriptionHandler) UpdateAddon(c *gin.Context) {
	var param dto.SubscriptionAddonIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.UpdateSubscriptionAddonRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.UpdateAddon(c.Request.Context(), param.SubscriptionID, param.SubscriptionAddonID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "add-on updated", resp)
}

// RemoveAddon godoc
//
//	@Summary		Remove subscription add-on
//	@Description	Melepas add-on beserta benefitnya. Dapat dipasang lagi.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			subscriptionId	path	string	true	"Subscription ID"
//	@Param			subscriptionAddonId	path	string	true	"Subscription add-on ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.SubscriptionAddonResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions/{subscriptionId}/addons/{subscriptionAddonId} [delete]
func (h *SubscriptionHandler) RemoveAddon(c *gin.Context) {
	var param dto.SubscriptionAddonIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.RemoveAddon(c.Request.Context(), param.SubscriptionID, param.SubscriptionAddonID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "add-on removed", resp)
}

// ListAll godoc
//
//	@Summary		List subscriptions across companies
//	@Description	Platform admin.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			status		query		string	false	"trialing | active | past_due | canceled | expired"
//	@Param			company_id	query		string	false	"Filter"
//	@Param			solution_id	query		string	false	"Filter"
//	@Param			plan_id		query		string	false	"Filter"
//	@Param			search		query		string	false	"Nama atau slug company"
//	@Param			page		query		int		false	"Halaman"
//	@Param			limit		query		int		false	"Jumlah per halaman (maks 100)"
//	@Param			sort_by		query		string	false	"created_at | status | current_period_end"
//	@Param			sort_type	query		string	false	"asc | desc"
//	@Success		200			{object}	respond.SuccessBody{data=[]dto.SubscriptionResponse,meta=dto.Meta}
//	@Failure		401,403,422	{object}	respond.ErrorBody
//	@Router			/api/v1/subscriptions [get]
func (h *SubscriptionHandler) ListAll(c *gin.Context) {
	var q dto.ListAllSubscriptionQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httperror.Handle(c, err)
		return
	}
	items, meta, err := h.useCase.ListAll(c.Request.Context(), q)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, 200, "subscriptions", items, meta)
}

// GatePreview godoc
//
//	@Summary		Preview subscription gate
//	@Description	Company yang memakai solution tetapi tidak akan punya akses bila langganan diwajibkan.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Produce		json
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Success		200	{object}	respond.SuccessBody{data=dto.GatePreviewResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/gate-preview [get]
func (h *SubscriptionHandler) GatePreview(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.GatePreview(c.Request.Context(), param.SolutionID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "gate preview", resp)
}

// SetAccessMode godoc
//
//	@Summary		Set solution access mode
//	@Description	Mewajibkan langganan (subscription) atau tidak (open). 409 bila masih ada company yang akan kehilangan akses dan confirm bukan true; 422 bila belum ada plan default aktif atau solution console.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			body	body	dto.SetAccessModeRequest	true	"Isi"
//	@Success		200	{object}	respond.SuccessBody{data=dto.GatePreviewResponse}
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/access-mode [put]
func (h *SubscriptionHandler) SetAccessMode(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.SetAccessModeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.SetAccessMode(c.Request.Context(), param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "access mode updated", resp)
}

// Enroll godoc
//
//	@Summary		Enroll existing companies
//	@Description	Membuat langganan bagi company aktif yang memakai solution (ada role atau sesi) tetapi belum pernah berlangganan. dry_run hanya melaporkan.
//	@Tags			Subscriptions
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			solutionId	path	string	true	"Solution ID"
//	@Param			body	body	dto.EnrollRequest	true	"Isi"
//	@Success		200	{object}	respond.SuccessBody{data=dto.EnrollResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/enroll [post]
func (h *SubscriptionHandler) Enroll(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.EnrollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Enroll(c.Request.Context(), param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "companies enrolled", resp)
}
