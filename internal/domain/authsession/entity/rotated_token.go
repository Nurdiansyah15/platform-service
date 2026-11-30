package entity

import "time"

// RotatedToken — refresh token lama yang sudah dirotasi.
type RotatedToken struct {
	SessionID string
	UserID    string
	RotatedAt time.Time
}
