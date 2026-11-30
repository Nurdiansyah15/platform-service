package solutionclient

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	solutionentity "platform-service/internal/domain/solution/entity"
	solutionrepo "platform-service/internal/domain/solution/repository"
	"platform-service/internal/domain/solutionclient/constant"
	"platform-service/internal/domain/solutionclient/entity"
	clientrepo "platform-service/internal/domain/solutionclient/repository"
	"platform-service/internal/domain/solutionclient/valueobject"
)

const (
	grantTypeClientCredentials = "client_credentials"
	tokenTypeBearer            = "Bearer"
)

type SolutionClientDeps struct {
	Repo      clientrepo.SolutionClientRepository
	Query     port.SolutionClientQueryReadModel
	Solutions solutionrepo.SolutionRepository
	Tokens    port.TokenIssuer
	Logger    *slog.Logger
	Tx        port.Transactor
	Audit     port.AuditLog
	// Verifier & ResolveUser dipakai introspeksi token user.
	Verifier    port.UserTokenVerifier
	ResolveUser func(ctx context.Context, p *principal.Principal) (*principal.Principal, error)
}

type SolutionClientUseCase struct {
	deps SolutionClientDeps
	now  func() time.Time
}

func NewSolutionClientUseCase(deps SolutionClientDeps) *SolutionClientUseCase {
	return &SolutionClientUseCase{deps: deps, now: time.Now}
}

// Create membuat kredensial client baru untuk solution. Secret hanya dikembalikan sekali.
//
// Required — auth: user (platform admin) | scope: -
func (uc *SolutionClientUseCase) Create(ctx context.Context, solutionID string, req dto.CreateSolutionClientRequest) (*dto.SolutionClientWithSecretResponse, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, mapSolutionClientDomainError(err)
	}

	clientID, err := newClientID()
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	secret, secretHash, err := newClientSecret()
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}

	c, err := entity.NewSolutionClient(entity.NewSolutionClientParams{
		SolutionID:       solutionID,
		Name:             req.Name,
		ClientID:         clientID,
		ClientSecretHash: secretHash,
		Scopes:           req.Scopes,
	}, uc.now())
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	if err := uc.save(ctx, c, auditconstant.ActionClientCreated, map[string]any{"name": c.Name, "scopes": c.Scopes.Values()}); err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	return &dto.SolutionClientWithSecretResponse{SolutionClientResponse: toResponse(c), ClientSecret: secret}, nil
}

// List menampilkan client milik solution (tanpa secret).
//
// Required — auth: user (platform admin) | scope: -
func (uc *SolutionClientUseCase) List(ctx context.Context, solutionID string, req dto.ListSolutionClientQuery) ([]dto.SolutionClientResponse, dto.Meta, error) {
	if _, err := uc.deps.Solutions.FindByID(ctx, solutionID); err != nil {
		return nil, dto.Meta{}, mapSolutionClientDomainError(err)
	}
	items, meta, err := uc.deps.Query.List(ctx, port.SolutionClientListReadQuery{
		SolutionID: solutionID, Status: req.Status, Search: req.Search, PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapSolutionClientDomainError(err)
	}
	return items, meta, nil
}

// Get mengambil detail client (tanpa secret).
//
// Required — auth: user (platform admin) | scope: -
func (uc *SolutionClientUseCase) Get(ctx context.Context, id string) (*dto.SolutionClientResponse, error) {
	c, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	resp := toResponse(c)
	return &resp, nil
}

// Update mengubah nama / scope client. Scope baru langsung berlaku untuk token yang sudah
// terbit karena ResolveServicePrincipal meng-intersect dengan scope client terkini.
//
// Required — auth: user (platform admin) | scope: -
func (uc *SolutionClientUseCase) Update(ctx context.Context, id string, req dto.UpdateSolutionClientRequest) (*dto.SolutionClientResponse, error) {
	c, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	if err := c.Update(req.Name, req.Scopes, uc.now()); err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	if err := uc.save(ctx, c, auditconstant.ActionClientUpdated, map[string]any{"name": c.Name, "scopes": c.Scopes.Values()}); err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	resp := toResponse(c)
	return &resp, nil
}

// Revoke menonaktifkan client secara permanen; token yang sudah terbit langsung ditolak.
// Idempotent.
//
// Required — auth: user (platform admin) | scope: -
func (uc *SolutionClientUseCase) Revoke(ctx context.Context, id string) (*dto.SolutionClientResponse, error) {
	c, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	if c.IsActive() {
		c.Revoke(uc.now())
		if err := uc.save(ctx, c, auditconstant.ActionClientRevoked, nil); err != nil {
			return nil, mapSolutionClientDomainError(err)
		}
	}
	resp := toResponse(c)
	return &resp, nil
}

// RotateSecret membuat secret baru; secret lama langsung tidak berlaku.
// Token yang sudah terbit tetap berlaku sampai exp.
//
// Required — auth: user (platform admin) | scope: -
func (uc *SolutionClientUseCase) RotateSecret(ctx context.Context, id string) (*dto.SolutionClientWithSecretResponse, error) {
	c, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	secret, secretHash, err := newClientSecret()
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	if err := c.RotateSecret(secretHash, uc.now()); err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	if err := uc.save(ctx, c, auditconstant.ActionClientSecretRotated, nil); err != nil {
		return nil, mapSolutionClientDomainError(err)
	}
	return &dto.SolutionClientWithSecretResponse{SolutionClientResponse: toResponse(c), ClientSecret: secret}, nil
}

// IssueToken menjalankan grant client_credentials. Error dikembalikan sebagai
// *dto.OAuthError (format RFC 6749).
//
// Required — auth: publik (kredensial client) | scope: -
func (uc *SolutionClientUseCase) IssueToken(ctx context.Context, req dto.ClientCredentialsRequest) (*dto.OAuthTokenResponse, error) {
	if req.GrantType == "" {
		return nil, dto.NewOAuthInvalidRequest("grant_type is required")
	}
	if req.GrantType != grantTypeClientCredentials {
		return nil, dto.NewOAuthUnsupportedGrantType()
	}
	c, _, err := uc.authenticate(ctx, req.ClientID, req.ClientSecret, req.UsedBasicAuth)
	if err != nil {
		return nil, err
	}

	requested, err := valueobject.ParseScopeParam(req.Scope)
	if err != nil {
		return nil, dto.NewOAuthInvalidScope()
	}
	granted, err := c.GrantableScopes(requested)
	if err != nil {
		return nil, dto.NewOAuthInvalidScope()
	}

	issued, err := uc.deps.Tokens.IssueServiceToken(ctx, port.ServiceTokenClaims{
		ClientID:   c.ClientID,
		SolutionID: c.SolutionID,
		Scopes:     granted.Values(),
	})
	if err != nil {
		return nil, mapSolutionClientDomainError(err)
	}

	if err := uc.deps.Repo.TouchLastUsed(ctx, c.ID, uc.now()); err != nil {
		uc.deps.Logger.WarnContext(ctx, "gagal mencatat last_used_at solution client",
			slog.String("client_id", c.ClientID), slog.Any("error", err))
	}

	return &dto.OAuthTokenResponse{
		AccessToken: issued.Token,
		TokenType:   tokenTypeBearer,
		ExpiresIn:   int64(time.Until(issued.ExpiresAt).Round(time.Second).Seconds()),
		Scope:       strings.Join(granted.Values(), " "),
	}, nil
}

// authenticate memeriksa kredensial client; client dan solution-nya harus active. Semua kegagalan
// menghasilkan invalid_client yang sama.
func (uc *SolutionClientUseCase) authenticate(ctx context.Context, clientID, secret string, basicAuth bool) (*entity.SolutionClient, *solutionentity.Solution, error) {
	invalidClient := dto.NewOAuthInvalidClient(basicAuth)
	if clientID == "" || secret == "" {
		return nil, nil, invalidClient
	}
	c, err := uc.deps.Repo.FindByClientID(ctx, clientID)
	if err != nil {
		if isDomainCode(err, constant.CodeClientNotFound) {
			// Tetap hitung hash agar waktu respons setara dengan client yang ada.
			_ = hashSecret(secret)
			uc.auditAuthFailed(ctx, nil)
			return nil, nil, invalidClient
		}
		return nil, nil, mapSolutionClientDomainError(err)
	}
	if !c.SecretMatches(hashSecret(secret)) || !c.IsActive() {
		uc.auditAuthFailed(ctx, c)
		return nil, nil, invalidClient
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, c.SolutionID)
	if err != nil || !sol.IsActive() {
		return nil, nil, invalidClient
	}
	return c, sol, nil
}

// save menyimpan client beserta catatan auditnya dalam satu transaksi.
func (uc *SolutionClientUseCase) save(ctx context.Context, c *entity.SolutionClient, action string, meta map[string]any) error {
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Repo.Save(ctx, c); err != nil {
			return err
		}
		return uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: action, SolutionID: &c.SolutionID, TargetType: auditconstant.TargetClient, TargetID: c.ID, Metadata: meta,
		})
	})
}

// auditAuthFailed — c nil bila client_id tidak dikenal; nilai yang dikirim tidak dicatat.
func (uc *SolutionClientUseCase) auditAuthFailed(ctx context.Context, c *entity.SolutionClient) {
	e := port.AuditEntry{Action: auditconstant.ActionClientAuthFailed}
	if c != nil {
		e.SolutionID, e.TargetType, e.TargetID = &c.SolutionID, auditconstant.TargetClient, c.ID
	}
	uc.deps.Audit.RecordDetached(ctx, e)
}

// ResolveServicePrincipal memvalidasi token service terhadap DB di setiap request:
// client masih active, solution masih active, dan claim sol cocok. Scope dipotong
// ke scope client saat ini sehingga pengurangan scope langsung berlaku.
//
// Required — auth: internal (authenticator) | scope: -
func (uc *SolutionClientUseCase) ResolveServicePrincipal(ctx context.Context, p *principal.Principal) (*principal.Principal, error) {
	invalid := domainerr.New(constant.CodeClientInvalid)

	c, err := uc.deps.Repo.FindByClientID(ctx, p.ClientID)
	if err != nil {
		return nil, err
	}
	if !c.IsActive() || c.SolutionID != p.SolutionID {
		return nil, invalid
	}
	sol, err := uc.deps.Solutions.FindByID(ctx, c.SolutionID)
	if err != nil {
		return nil, err
	}
	if !sol.IsActive() {
		return nil, invalid
	}

	claimed, err := valueobject.NewScopes(p.Scopes)
	if err != nil {
		return nil, invalid
	}
	resolved := *p
	resolved.Scopes = claimed.Intersect(c.Scopes).Values()
	return &resolved, nil
}
