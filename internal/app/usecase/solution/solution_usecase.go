package solution

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/solution/constant"
	"platform-service/internal/domain/solution/entity"
	solutionrepo "platform-service/internal/domain/solution/repository"
	"platform-service/internal/domain/solution/valueobject"
)

type SolutionDeps struct {
	Repo  solutionrepo.SolutionRepository
	Query port.SolutionQueryReadModel
	// Origins (opsional) dimuat ulang setiap solution dibuat / diubah agar allowlist CORS
	// langsung mengikuti URL aplikasi & redirect URI terbaru.
	Origins interface{ Invalidate() }
	// AllowPrivateHTTPAppURLs — izinkan launch_url / redirect_uris http ke IP privat (LAN).
	// Hanya untuk pengembangan lokal; production wajib false.
	AllowPrivateHTTPAppURLs bool
	Tx                      port.Transactor
	Audit                   port.AuditLog
}

type SolutionUseCase struct {
	deps SolutionDeps
}

func NewSolutionUseCase(deps SolutionDeps) *SolutionUseCase {
	return &SolutionUseCase{deps: deps}
}

func (uc *SolutionUseCase) invalidateOrigins() {
	if uc.deps.Origins != nil {
		uc.deps.Origins.Invalidate()
	}
}

// Create mendaftarkan solution baru ke katalog.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SolutionUseCase) Create(ctx context.Context, req dto.CreateSolutionRequest) (*dto.SolutionResponse, error) {
	s, err := entity.NewSolution(entity.NewSolutionParams{
		Code:        req.Code,
		Name:        req.Name,
		Description: req.Description,
		Status:      req.Status,
		Links:       uc.toAppLinks(req.LaunchURL, req.IconURL, req.RedirectURIs),
	})
	if err != nil {
		return nil, mapSolutionDomainError(err)
	}
	if err := uc.save(ctx, s, auditconstant.ActionSolutionCreated); err != nil {
		return nil, mapSolutionDomainError(err)
	}
	uc.invalidateOrigins()
	resp := toSolutionResponse(s)
	return &resp, nil
}

// save menyimpan solution beserta catatan auditnya dalam satu transaksi.
func (uc *SolutionUseCase) save(ctx context.Context, s *entity.Solution, action string) error {
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Repo.Save(ctx, s); err != nil {
			return err
		}
		return uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: action, SolutionID: &s.ID, TargetType: auditconstant.TargetSolution, TargetID: s.ID,
			Metadata: map[string]any{"code": s.Code.Value(), "status": s.Status.String(), "auto_subscribe": s.AutoSubscribe, "redirect_uris": s.RedirectURIs},
		})
	})
}

// List menampilkan katalog solution. Selain platform admin hanya melihat solution active.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *SolutionUseCase) List(ctx context.Context, actor *principal.Principal, req dto.ListSolutionQuery) ([]dto.SolutionResponse, dto.Meta, error) {
	status := req.Status
	if !isPlatformAdmin(actor) {
		active := valueobject.SolutionStatusActive.String()
		status = &active
	}

	items, meta, err := uc.deps.Query.List(ctx, port.SolutionListReadQuery{
		Status:           status,
		Search:           req.Search,
		PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapSolutionDomainError(err)
	}

	out := make([]dto.SolutionResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.SolutionResponse{
			ID:                       it.ID,
			Code:                     it.Code,
			Name:                     it.Name,
			Description:              it.Description,
			Status:                   it.Status,
			PermissionCatalogVersion: it.PermissionCatalogVersion,
			RoleCatalogVersion:       it.RoleCatalogVersion,
			BenefitCatalogVersion:    it.BenefitCatalogVersion,
			AutoSubscribe:            it.AutoSubscribe,
			AccessMode:               it.AccessMode,
			LaunchURL:                it.LaunchURL,
			IconURL:                  it.IconURL,
			RedirectURIs:             nonNilStrings(it.RedirectURIs),
			CreatedAt:                it.CreatedAt,
			UpdatedAt:                it.UpdatedAt,
		})
	}
	return out, meta, nil
}

// GetByID mengambil detail solution. Solution inactive hanya terlihat oleh platform admin.
//
// Required — auth: user / service (token valid apa pun) | scope: -
func (uc *SolutionUseCase) GetByID(ctx context.Context, actor *principal.Principal, id string) (*dto.SolutionResponse, error) {
	s, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapSolutionDomainError(err)
	}
	if !s.IsActive() && !isPlatformAdmin(actor) {
		return nil, errSolutionNotFound()
	}
	resp := toSolutionResponse(s)
	return &resp, nil
}

// Update mengubah nama / deskripsi / status / tautan aplikasi solution. Solution sesi admin sendiri tidak boleh
// dinonaktifkan agar admin tidak terkunci dari console.
//
// Required — auth: user (platform admin) | scope: - | deployment: cloud (LICENSE_MANAGED di on_prem)
func (uc *SolutionUseCase) Update(ctx context.Context, actor *principal.Principal, id string, req dto.UpdateSolutionRequest) (*dto.SolutionResponse, error) {
	s, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapSolutionDomainError(err)
	}
	if req.Status != nil && *req.Status != valueobject.SolutionStatusActive.String() && s.Code.Value() == actor.SolutionCode {
		return nil, mapSolutionDomainError(domainerr.New(constant.CodeSolutionInUseBySession))
	}
	now := time.Now()
	if err := s.Update(req.Name, req.Description, req.Status, now); err != nil {
		return nil, mapSolutionDomainError(err)
	}
	if err := s.SetLinks(uc.toAppLinks(req.LaunchURL, req.IconURL, req.RedirectURIs), now); err != nil {
		return nil, mapSolutionDomainError(err)
	}
	s.SetAutoSubscribe(req.AutoSubscribe, now)
	if err := uc.save(ctx, s, auditconstant.ActionSolutionUpdated); err != nil {
		return nil, mapSolutionDomainError(err)
	}
	uc.invalidateOrigins()
	resp := toSolutionResponse(s)
	return &resp, nil
}
