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

// Apply godoc
//
//	@Summary		Import a company from a standalone solution
//	@Description	Bundle impor v1 (docs/domain/solution-import.md, skema di GET /import-schemas/1). Divalidasi penuh lalu diterapkan dalam satu transaksi. 201 impor pertama; 200 replay (bundle identik dengan run terakhir, tidak ada yang ditulis). Galat per path: 422 IMPORT_INVALID dengan errors = [{path, code}]. Body maks 10 MiB (413 IMPORT_TOO_LARGE).
//	@Tags			Solution Import
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			solutionId				path		string	true	"Solution ID"
//	@Param			body					body		object	true	"Bundle impor v1"
//	@Success		200,201					{object}	respond.SuccessBody{data=dto.ImportResponse}
//	@Failure		400,401,403,404,409,413,422	{object}	respond.ErrorBody
//	@Router			/api/v1/solutions/{solutionId}/imports [post]
func (h *SolutionImportHandler) Apply(c *gin.Context) {
	var param dto.SolutionIDParam
	if err := c.ShouldBindUri(&param); err != nil {
		httperror.Handle(c, err)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, constant.MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httperror.Handle(c, apperror.New(apperror.CodeImportTooLarge, string(constant.CodeImportTooLarge), nil))
			return
		}
		httperror.Handle(c, apperror.BadRequest(string(constant.CodeImportMalformed), err))
		return
	}
	actor, _ := middleware.PrincipalFrom(c)
	resp, created, err := h.useCase.Apply(c.Request.Context(), actor, param.SolutionID, raw)
	if err != nil {
		httperror.Handle(c, err)
		return
	}
	if created {
		respond.Created(c, "company imported", resp)
		return
	}
	respond.OK(c, "company import replayed", resp)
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
