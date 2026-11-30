package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/audit"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

type AuditHandler struct{ useCase *audit.AuditUseCase }

func NewAuditHandler(useCase *audit.AuditUseCase) *AuditHandler {
	return &AuditHandler{useCase: useCase}
}

// ListCompany godoc
//
//	@Summary		List company audit logs
//	@Description	Identitas dan alamat platform admin disamarkan bagi selain platform admin.
//	@Tags			Audit
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId		path		string					true	"Company ID"
//	@Param			query			query		dto.ListAuditLogQuery	false	"Filter"
//	@Success		200				{object}	respond.SuccessBody{data=[]dto.AuditLogResponse,meta=dto.Meta}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/audit-logs [get]
func (h *AuditHandler) ListCompany(c *gin.Context) {
	var param dto.CompanyIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var q dto.ListAuditLogQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	items, meta, err := h.useCase.ListCompany(c.Request.Context(), actor, param.CompanyID, q)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, http.StatusOK, "audit logs", items, meta)
}

// ListAll godoc
//
//	@Summary	List platform audit logs
//	@Tags		Audit
//	@Security	BearerAuth
//	@Produce	json
//	@Param		query		query		dto.ListAdminAuditLogQuery	false	"Filter"
//	@Success	200			{object}	respond.SuccessBody{data=[]dto.AuditLogResponse,meta=dto.Meta}
//	@Failure	401,403,422	{object}	respond.ErrorBody
//	@Router		/api/v1/admin/audit-logs [get]
func (h *AuditHandler) ListAll(c *gin.Context) {
	var q dto.ListAdminAuditLogQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httperror.Handle(c, err)
		return
	}
	items, meta, err := h.useCase.ListAll(c.Request.Context(), q)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, http.StatusOK, "audit logs", items, meta)
}
