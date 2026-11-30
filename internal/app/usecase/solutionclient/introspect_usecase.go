package solutionclient

import (
	"context"
	"errors"

	"platform-service/internal/app/dto"
	domainerr "platform-service/internal/domain/errors"
)

// Introspect memeriksa token user secara langsung (RFC 7662): sesi, user, solution, dan company
// masih berlaku saat ini. Hanya token ber-aud solution milik client; token lain — token service,
// solution lain, refresh token, atau bukan token — dijawab tidak aktif tanpa alasan.
//
// Required — auth: publik (kredensial client) | scope: -
func (uc *SolutionClientUseCase) Introspect(ctx context.Context, req dto.IntrospectRequest) (*dto.IntrospectResponse, error) {
	_, sol, err := uc.authenticate(ctx, req.ClientID, req.ClientSecret, req.UsedBasicAuth)
	if err != nil {
		return nil, err
	}
	if req.Token == "" {
		return nil, dto.NewOAuthInvalidRequest("token is required")
	}
	inactive := &dto.IntrospectResponse{}

	tok, err := uc.deps.Verifier.VerifyUserToken(ctx, req.Token)
	if err != nil || tok.Principal.SolutionCode != sol.Code.Value() || !uc.now().Before(tok.ExpiresAt) {
		return inactive, nil //nolint:nilerr // token tidak valid bukan error bagi pemanggil (RFC 7662 §2.2)
	}
	if _, err := uc.deps.ResolveUser(ctx, tok.Principal); err != nil {
		// Gangguan database bukan "token tidak aktif".
		var de *domainerr.DomainError
		if !errors.As(err, &de) || de.Err != nil {
			return nil, mapSolutionClientDomainError(err)
		}
		return inactive, nil
	}
	return &dto.IntrospectResponse{
		Active: true, TokenType: tokenTypeBearer, Iss: tok.Issuer, Sub: tok.Principal.UserID, Aud: tok.Principal.SolutionCode,
		Exp: tok.ExpiresAt.Unix(), Iat: tok.IssuedAt.Unix(), Sid: tok.Principal.SessionID, Cid: tok.Principal.CompanyID,
	}, nil
}
