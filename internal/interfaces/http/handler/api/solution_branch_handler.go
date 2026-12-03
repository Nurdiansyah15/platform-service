package api

import (
	"github.com/gin-gonic/gin"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/organization"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

// SolutionBranchHandler — cabang company yang aktif di satu solution (solution ber-batas cabang).
type SolutionBranchHandler struct {
	uc *organization.SolutionBranchUseCase
}

func NewSolutionBranchHandler(uc *organization.SolutionBranchUseCase) *SolutionBranchHandler {
	return &SolutionBranchHandler{uc: uc}
}

// List godoc
//
//	@Summary		List solution branches
//	@Description	Cabang company (belum dihapus) beserta keadaannya di solution. Solution ber-batas cabang (benefit platform.branches ber-enforcement hard, access_mode subscription) hanya boleh memakai cabang `active`; solution lain: semua cabang active, `limited` false. Token service hanya untuk solution miliknya.
//	@Tags			Organization
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId		path		string	true	"Company ID"
//	@Param			solutionId		path		string	true	"Solution ID"
//	@Param			active			query		bool	false	"true: hanya cabang aktif; false: hanya yang tidak aktif"
//	@Param			status			query		string	false	"Status cabang: active | inactive"
//	@Param			search			query		string	false	"Cari di code / name"
//	@Param			page			query		int		false	"Halaman"
//	@Param			limit			query		int		false	"Jumlah per halaman (maks 100)"
//	@Param			sort_by			query		string	false	"code | name | created_at | activated_at"
//	@Param			sort_type		query		string	false	"asc | desc"
//	@Success		200				{object}	respond.SuccessBody{data=[]dto.SolutionBranchResponse,meta=dto.Meta}
//	@Failure		401,403,404,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/branches [get]
func (h *SolutionBranchHandler) List(c *gin.Context) {
	var param dto.CompanySolutionParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	var req dto.ListSolutionBranchQuery
	if err := c.ShouldBindQuery(&req); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	items, meta, err := h.uc.List(c.Request.Context(), actor, param.CompanyID, param.SolutionID, req)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.SuccessWithMeta(c, 200, "solution branches", items, meta)
}

// Activate godoc
//
//	@Summary		Activate branch for solution
//	@Description	Mengaktifkan cabang (status active) di solution ber-batas cabang; sudah aktif = tanpa perubahan. Melewati batas paket → 409 DOMAIN_BRANCH_LIMIT_REACHED; solution tidak membatasi cabang → 409 DOMAIN_SOLUTION_BRANCHES_NOT_LIMITED. Token user butuh branch.manage pada cabang.
//	@Tags			Organization
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId			path		string	true	"Company ID"
//	@Param			solutionId			path		string	true	"Solution ID"
//	@Param			branchId			path		string	true	"Branch ID"
//	@Success		200					{object}	respond.SuccessBody
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/branches/{branchId} [put]
func (h *SolutionBranchHandler) Activate(c *gin.Context) {
	var param dto.CompanySolutionBranchParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	if err := h.uc.Activate(c.Request.Context(), actor, param.CompanyID, param.SolutionID, param.BranchID); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "branch activated", nil)
}

// Deactivate godoc
//
//	@Summary		Deactivate branch for solution
//	@Description	Menonaktifkan cabang di solution ber-batas cabang; belum aktif = tanpa perubahan. Token sesi solution ber-bid cabang itu ditolak (401); refresh melepas cabangnya.
//	@Tags			Organization
//	@Security		BearerAuth
//	@Produce		json
//	@Param			companyId			path		string	true	"Company ID"
//	@Param			solutionId			path		string	true	"Solution ID"
//	@Param			branchId			path		string	true	"Branch ID"
//	@Success		200					{object}	respond.SuccessBody
//	@Failure		401,403,404,409,422	{object}	respond.ErrorBody
//	@Router			/api/v1/companies/{companyId}/solutions/{solutionId}/branches/{branchId} [delete]
func (h *SolutionBranchHandler) Deactivate(c *gin.Context) {
	var param dto.CompanySolutionBranchParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	if err := h.uc.Deactivate(c.Request.Context(), actor, param.CompanyID, param.SolutionID, param.BranchID); err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "branch deactivated", nil)
}
