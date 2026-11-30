package port

import (
	"context"
	"time"
)

// RateLimiter membatasi jumlah permintaan per kunci dalam satu jendela waktu. Penghitung
// selalu ditulis di luar transaksi pemanggil.
type RateLimiter interface {
	// Allow mencatat satu permintaan. Ditolak → retryAfter sampai jendela berikutnya.
	Allow(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfter time.Duration, err error)
}

// LoginGuard mengunci pemeriksaan password setelah beberapa kegagalan. Percobaan dicatat
// SEBELUM password diperiksa, sehingga tebakan paralel tidak bisa melampaui batas.
type LoginGuard interface {
	// Reserve mencatat percobaan. false = terkunci (percobaan ini tidak memperpanjang kunci).
	Reserve(ctx context.Context, key string) (bool, error)
	// Clear menghapus catatan setelah password benar atau di-reset.
	Clear(ctx context.Context, key string) error
}

// UserGuardKey & IdentifierGuardKey — kunci LoginGuard. Identifier yang tidak terdaftar punya
// kunci sendiri agar tidak bisa dibedakan dari akun yang ada.
func UserGuardKey(userID string) string           { return "user:" + userID }
func IdentifierGuardKey(identifier string) string { return "identifier:" + identifier }

// AuthDataCleaner menghapus data keamanan yang sudah tidak berguna (dipanggil worker).
type AuthDataCleaner interface {
	Clean(ctx context.Context, now time.Time) (int64, error)
}
