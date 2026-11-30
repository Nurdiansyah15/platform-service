package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/webhook"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

type WebhookHandler struct {
	useCase *webhook.WebhookUseCase
}

func NewWebhookHandler(useCase *webhook.WebhookUseCase) *WebhookHandler {
	return &WebhookHandler{useCase: useCase}
}

// Create godoc
//
//	@Summary		Create webhook endpoint
//	@Description	Secret HMAC hanya ditampilkan sekali di respons ini. Penerima memverifikasi X-Platform-Signature = "sha256=" + hex(HMAC-SHA256(secret, timestamp + "." + body)).
//	@Tags			Webhooks
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			solutionId		path		string						true	"Solution ID"
//	@Param			body			body		dto.CreateWebhookRequest	true	"Webhook"
//	@Success		201				{object}	respond.SuccessBody{data=dto.WebhookWithSecretResponse}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/webhooks [post]
func (h *WebhookHandler) Create(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.CreateWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Create(c.Request.Context(), param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.Created(c, "webhook created", resp)
}

// ListEvents godoc
//
//	@Summary		List events (polling / replay)
//	@Description	Event yang relevan untuk solution pemanggil, urut occurred_at naik. Lanjutkan dengan `cursor` = meta.next_cursor.
//	@Tags			Events
//	@Security		BearerAuth
//	@Produce		json
//	@Param			since		query		string	false	"RFC3339; event dengan occurred_at >= since"
//	@Param			event_type	query		string	false	"Filter tipe event"
//	@Param			company_id	query		string	false	"Filter company"
//	@Param			cursor		query		string	false	"meta.next_cursor dari halaman sebelumnya"
//	@Param			limit		query		int		false	"1–200, default 50"
//	@Success		200			{object}	respond.SuccessBody{data=[]dto.EventItem,meta=dto.CursorMeta}
//	@Failure		401,403,422	{object}	respond.ErrorBody
//	@Router			/api/v1/events [get]
func (h *WebhookHandler) ListEvents(c *gin.Context) {
	var q dto.ListEventsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	items, meta, err := h.useCase.ListEvents(c.Request.Context(), actor, q)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, http.StatusOK, "events retrieved", items, meta)
}

// List godoc
//
//	@Summary	List webhook endpoints
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	solutionId	path	string	true	"Solution ID"
//	@Param	status	query	string	false	"active | disabled"
//	@Success	200	{object}	respond.SuccessBody{data=[]dto.WebhookResponse,meta=dto.Meta}
//	@Failure	401,403,404,422	{object}	respond.ErrorBody
//	@Router	/api/v1/solutions/{solutionId}/webhooks [get]
func (h *WebhookHandler) List(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ListWebhookQuery
	if err := c.ShouldBindQuery(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	items, meta, err := h.useCase.List(c.Request.Context(), param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, http.StatusOK, "webhooks", items, meta)
}

// Get godoc
//
//	@Summary	Get webhook endpoint
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	webhookId	path	string	true	"Webhook ID"
//	@Success	200	{object}	respond.SuccessBody{data=dto.WebhookResponse}
//	@Failure	401,403,404	{object}	respond.ErrorBody
//	@Router	/api/v1/webhooks/{webhookId} [get]
func (h *WebhookHandler) Get(c *gin.Context) {
	var param dto.WebhookIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Get(c.Request.Context(), param.WebhookID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "webhook", resp)
}

// Update godoc
//
//	@Summary	Update webhook endpoint
//	@Description	Jenis event baru, dan endpoint yang diaktifkan kembali, hanya menerima event sejak perubahan.
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Accept	json
//	@Produce	json
//	@Param	webhookId	path	string	true	"Webhook ID"
//	@Param	body	body	dto.UpdateWebhookRequest	true	"Perubahan"
//	@Success	200	{object}	respond.SuccessBody{data=dto.WebhookResponse}
//	@Failure	401,403,404,422	{object}	respond.ErrorBody
//	@Router	/api/v1/webhooks/{webhookId} [patch]
func (h *WebhookHandler) Update(c *gin.Context) {
	var param dto.WebhookIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.UpdateWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Update(c.Request.Context(), param.WebhookID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "webhook updated", resp)
}

// Delete godoc
//
//	@Summary	Delete webhook endpoint
//	@Description	Pengiriman yang tersisa tidak dikirim lagi.
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	webhookId	path	string	true	"Webhook ID"
//	@Success	200	{object}	respond.SuccessBody
//	@Failure	401,403,404	{object}	respond.ErrorBody
//	@Router	/api/v1/webhooks/{webhookId} [delete]
func (h *WebhookHandler) Delete(c *gin.Context) {
	var param dto.WebhookIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	if err := h.useCase.Delete(c.Request.Context(), param.WebhookID); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "webhook deleted", nil)
}

// RotateSecret godoc
//
//	@Summary	Rotate webhook secret
//	@Description	Secret baru hanya tampil sekali; yang lama langsung tidak dipakai.
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	webhookId	path	string	true	"Webhook ID"
//	@Success	200	{object}	respond.SuccessBody{data=dto.WebhookWithSecretResponse}
//	@Failure	401,403,404	{object}	respond.ErrorBody
//	@Router	/api/v1/webhooks/{webhookId}/rotate-secret [post]
func (h *WebhookHandler) RotateSecret(c *gin.Context) {
	var param dto.WebhookIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.RotateSecret(c.Request.Context(), param.WebhookID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	respond.OK(c, "webhook secret rotated", resp)
}

// Test godoc
//
//	@Summary	Send a test event
//	@Description	Mengirim event webhook.test bertanda tangan sekarang juga dan melaporkan hasilnya. 200 walau penerima gagal; lihat data.success.
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	webhookId	path	string	true	"Webhook ID"
//	@Success	200	{object}	respond.SuccessBody{data=dto.WebhookTestResponse}
//	@Failure	401,403,404	{object}	respond.ErrorBody
//	@Router	/api/v1/webhooks/{webhookId}/test [post]
func (h *WebhookHandler) Test(c *gin.Context) {
	var param dto.WebhookIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.Test(c.Request.Context(), param.WebhookID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "webhook tested", resp)
}

// ListDeliveries godoc
//
//	@Summary	List webhook deliveries
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	webhookId	path	string	true	"Webhook ID"
//	@Param	status	query	string	false	"pending | success | failed | dead"
//	@Param	event_type	query	string	false	"Jenis event"
//	@Success	200	{object}	respond.SuccessBody{data=[]dto.WebhookDeliveryResponse,meta=dto.Meta}
//	@Failure	401,403,404,422	{object}	respond.ErrorBody
//	@Router	/api/v1/webhooks/{webhookId}/deliveries [get]
func (h *WebhookHandler) ListDeliveries(c *gin.Context) {
	var param dto.WebhookIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ListWebhookDeliveryQuery
	if err := c.ShouldBindQuery(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	items, meta, err := h.useCase.ListDeliveries(c.Request.Context(), param.WebhookID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, http.StatusOK, "webhook deliveries", items, meta)
}

// RetryDelivery godoc
//
//	@Summary	Retry a webhook delivery
//	@Description	Dijadwalkan sekarang dengan jatah percobaan baru. 409 bila masih antre atau endpoint dimatikan.
//	@Tags	Webhooks
//	@Security	BearerAuth
//	@Produce	json
//	@Param	deliveryId	path	string	true	"Delivery ID"
//	@Success	200	{object}	respond.SuccessBody{data=dto.WebhookDeliveryResponse}
//	@Failure	401,403,404,409	{object}	respond.ErrorBody
//	@Router	/api/v1/webhook-deliveries/{deliveryId}/retry [post]
func (h *WebhookHandler) RetryDelivery(c *gin.Context) {
	var param dto.WebhookDeliveryIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	resp, err := h.useCase.RetryDelivery(c.Request.Context(), param.DeliveryID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "webhook delivery queued", resp)
}

// EventTypes godoc
//
//	@Summary	List event types
//	@Description	Katalog event yang dapat dilanggan webhook.
//	@Tags	Events
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{object}	respond.SuccessBody{data=[]dto.EventTypeResponse}
//	@Failure	401	{object}	respond.ErrorBody
//	@Router	/api/v1/event-types [get]
func (h *WebhookHandler) EventTypes(c *gin.Context) {
	respond.OK(c, "event types", h.useCase.EventTypes())
}
