package auth

import (
	"context"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	auditconstant "platform-service/internal/domain/audit/constant"
	"platform-service/internal/domain/authsession/constant"
	"platform-service/internal/domain/authsession/event"
)

// ListSessions menampilkan sesi aktif milik user di semua solution.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *AuthUseCase) ListSessions(ctx context.Context, actor *principal.Principal, req dto.ListSessionQuery) ([]dto.ActiveSessionResponse, dto.Meta, error) {
	items, meta, err := uc.deps.SessionQuery.ListActive(ctx, port.SessionListReadQuery{
		UserID: actor.UserID, PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapAuthDomainError(err)
	}
	for i := range items {
		items[i].IsCurrent = items[i].ID == actor.SessionID
	}
	return items, meta, nil
}

// RevokeSession mencabut satu sesi milik sendiri beserta turunan SSO-nya. Sesi orang lain → 404.
// Idempotent.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *AuthUseCase) RevokeSession(ctx context.Context, actor *principal.Principal, sessionID string) error {
	s, err := uc.deps.Sessions.FindByID(ctx, sessionID)
	if err != nil && !isNotFound(err) {
		return mapAuthDomainError(err)
	}
	if err != nil || s.UserID != actor.UserID {
		return apperror.NotFound(string(constant.CodeSessionNotFound))
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		return uc.deps.Revoker.Session(ctx, s.UserID, s.ID, event.ReasonSessionRevoked, uc.now())
	})
	if err != nil {
		return mapAuthDomainError(err)
	}
	return nil
}

// LogoutAll mencabut semua sesi user, termasuk sesi yang sedang dipakai.
//
// Required — auth: user (cid boleh kosong) | scope: -
func (uc *AuthUseCase) LogoutAll(ctx context.Context, actor *principal.Principal) error {
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		return uc.deps.Revoker.User(ctx, actor.UserID, "", event.ReasonLogoutAll, uc.now())
	})
	if err != nil {
		return mapAuthDomainError(err)
	}
	return nil
}

// detectReuse dipanggil saat refresh token tidak dikenal. Token yang pernah dirotasi lalu
// dipakai lagi setelah masa toleransi dianggap dicuri: sesi dan turunannya dicabut. Dalam masa
// toleransi dianggap refresh bersamaan (mis. dua tab), jadi hanya permintaan ini yang ditolak.
func (uc *AuthUseCase) detectReuse(ctx context.Context, tokenHash string) error {
	rotated, err := uc.deps.Sessions.FindRotatedToken(ctx, tokenHash)
	if err != nil || rotated == nil {
		return err
	}
	now := uc.now()
	if now.Sub(rotated.RotatedAt) <= refreshReuseGrace {
		return nil
	}
	return uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Audit.Record(ctx, port.AuditEntry{
			Action: auditconstant.ActionRefreshTokenReused, TargetType: auditconstant.TargetUser, TargetID: rotated.UserID,
			Metadata: map[string]any{"session_id": rotated.SessionID},
		}); err != nil {
			return err
		}
		return uc.deps.Revoker.Session(ctx, rotated.UserID, rotated.SessionID, event.ReasonRefreshTokenReuse, now)
	})
}
