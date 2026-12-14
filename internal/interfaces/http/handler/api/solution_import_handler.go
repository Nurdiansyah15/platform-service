package api

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/usecase/solutionimport"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/interfaces/http/httperror"
	"platform-service/internal/interfaces/http/middleware"
	"platform-service/internal/interfaces/http/respond"
)

type SolutionImportHandler struct {
	useCase *solutionimport.ImportUseCase
}

func NewSolutionImportHandler(useCase *solutionimport.ImportUseCase) *SolutionImportHandler {
	return &SolutionImportHandler{useCase: useCase}
}

type importIDParam struct {
	SolutionID string `uri:"solutionId" binding:"required,uuid"`
	ImportID   string `uri:"importId" binding:"required,uuid"`
}

type importSchemaParam struct {
	Version string `uri:"version" binding:"required"`
}

type importApplyQuery struct {
	// ExpectPlanFingerprint — plan_fingerprint dari dry run; rencana berbeda → 409 IMPORT_PLAN_CHANGED.
	ExpectPlanFingerprint string `form:"expect_plan_fingerprint" binding:"omitempty,max=100"`
}

// Apply godoc
//
//	@Summary		Import a company from a standalone solution
//	@Description	Bundle impor v1 (docs/domain/solution-import.md, skema di GET /import-schemas/1). Divalidasi penuh lalu diterapkan dalam satu transaksi. 201 impor pertama; 200 replay (bundle identik dengan run terakhir, tidak ada yang ditulis) atau jalan ulang (bundle berbeda, disamakan per ref). Galat per path: 422 IMPORT_INVALID dengan errors = [{path, code}]. expect_plan_fingerprint (dari dry run): rencana berbeda → 409 IMPORT_PLAN_CHANGED dengan errors = {plan_fingerprint, plan}. Body maks 10 MiB (413 IMPORT_TOO_LARGE).
//	@Tags			Solution Import
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			solutionId				path		string	true	"Solution ID"
//	@Param			expect_plan_fingerprint	query		string	false	"plan_fingerprint dari dry run"
//	@Param			body					body		object	true	"Bundle impor v1"
//	@Success		200,201					{object}	respond.SuccessBody{data=dto.ImportResponse}
//	@Failure		400,401,403,404,409,413,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/imports [post]
func (h *SolutionImportHandler) Apply(c *gin.Context) {
	var (
		param dto.SolutionIDParam
		query importApplyQuery
	)
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		httperror.Handle(c, err)
		return
	}
	raw, ok := readImportBundle(c)
	if !ok {
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, created, err := h.useCase.Apply(c.Request.Context(), actor, param.SolutionID, raw, query.ExpectPlanFingerprint)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	if created {
		respond.Created(c, "company imported", resp)
		return
	}
	respond.OK(c, "company import applied", resp)
}

// DryRun godoc
//
//	@Summary		Dry run a company import
//	@Description	Menjalankan kode apply yang sama di transaksi yang selalu di-rollback dan mengembalikan rencana per entitas beserta plan_fingerprint. Tidak ada yang tersimpan (data, run, event, audit). Galat bundle tetap 200 dengan valid = false, errors, dan error_code; 4xx hanya untuk hak akses, JSON tidak terbaca, versi skema, ukuran, dan kunci impor.
//	@Tags			Solution Import
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			solutionId			path		string	true	"Solution ID"
//	@Param			body				body		object	true	"Bundle impor v1"
//	@Success		200					{object}	respond.SuccessBody{data=dto.ImportResponse}
//	@Failure		400,401,403,404,409,413,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/imports/dry-run [post]
func (h *SolutionImportHandler) DryRun(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	raw, ok := readImportBundle(c)
	if !ok {
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.DryRun(c.Request.Context(), actor, param.SolutionID, raw)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "company import dry run", resp)
}

// readImportBundle membaca body sampai batas ukuran; galat sudah ditulis ke respons bila ok = false.
func readImportBundle(c *gin.Context) ([]byte, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, constant.MaxBodyBytes))
	if err == nil {
		return raw, true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		httperror.Handle(c, apperror.New(apperror.CodeImportTooLarge, string(constant.CodeImportTooLarge), nil))
		return nil, false
	}
	httperror.Handle(c, apperror.BadRequest(string(constant.CodeImportMalformed), err))
	return nil, false
}

// Get godoc
//
//	@Summary	Get a solution import
//	@Tags		Solution Import
//	@Security	BearerAuth
//	@Produce	json
//	@Param		solutionId		path		string	true	"Solution ID"
//	@Param		importId		path		string	true	"Import ID"
//	@Success	200				{object}	respond.SuccessBody{data=dto.ImportResponse}
//	@Failure	401,403,404		{object}	respond.ErrorBody
//	@Router		/api/v1/solutions/{solutionId}/imports/{importId} [get]
func (h *SolutionImportHandler) Get(c *gin.Context) {
	var param importIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, err := h.useCase.Get(c.Request.Context(), actor, param.SolutionID, param.ImportID)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	respond.OK(c, "company import", resp)
}

// Schema godoc
//
//	@Summary		Import bundle JSON Schema
//	@Description	JSON Schema 2020-12 bundle impor (kontrak resmi). Respons tanpa envelope agar dapat dipakai validator JSON Schema langsung.
//	@Tags			Solution Import
//	@Security		BearerAuth
//	@Produce		json
//	@Param			version	path	string	true	"schema_version (1)"
//	@Success		200		{object}	object
//	@Failure		401,422	{object}	respond.ErrorBody
//	@Router			/api/v1/import-schemas/{version} [get]
func (h *SolutionImportHandler) Schema(c *gin.Context) {
	var param importSchemaParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	raw, err := h.useCase.Schema(param.Version)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	c.Data(http.StatusOK, "application/schema+json", raw)
}
