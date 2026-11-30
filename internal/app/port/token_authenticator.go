package port

import (
	"context"
	"time"

	"platform-service/internal/app/principal"
)

// TokenAuthenticator memverifikasi bearer token (user atau service) dan
// mengembalikan principal-nya. Error apa pun dianggap token tidak valid (401).
// Implementasi JWT menyusul di Fase 2–4.
type TokenAuthenticator interface {
	Authenticate(ctx context.Context, token string) (*principal.Principal, error)
}

// VerifiedUserToken — token user yang tanda tangan & claim-nya sah (belum divalidasi ke DB).
type VerifiedUserToken struct {
	Principal           *principal.Principal
	Issuer              string
	IssuedAt, ExpiresAt time.Time
}

// UserTokenVerifier memverifikasi token user beserta waktunya (introspeksi). Token service → error.
type UserTokenVerifier interface {
	VerifyUserToken(ctx context.Context, token string) (*VerifiedUserToken, error)
}
