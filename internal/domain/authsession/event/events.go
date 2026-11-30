// Package event mendefinisikan event outbox sesi.
package event

import "time"

const TypeUserSessionsRevoked = "user.sessions_revoked"

// Alasan pencabutan sesi.
const (
	ReasonLogout            = "logout"
	ReasonSessionRevoked    = "session_revoked"
	ReasonLogoutAll         = "logout_all"
	ReasonPasswordChanged   = "password_changed"
	ReasonPasswordReset     = "password_reset"
	ReasonRefreshTokenReuse = "refresh_token_reuse"
)

// SessionsRevokedPayload — event level user, jadi user_id wajib ada (routing event user).
type SessionsRevokedPayload struct {
	UserID     string    `json:"user_id"`
	SessionIDs []string  `json:"session_ids"`
	Reason     string    `json:"reason"`
	RevokedAt  time.Time `json:"revoked_at"`
}
