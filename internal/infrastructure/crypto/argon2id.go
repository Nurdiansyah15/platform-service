package crypto

import (
	"crypto/subtle"

	"golang.org/x/crypto/argon2"

	uservo "platform-service/internal/domain/user/valueobject"
)

// verifyArgon2id memeriksa password terhadap hash Argon2id (hasil impor solution). Hash di luar batas
// parameter uservo.ParseArgon2id ditolak tanpa dihitung.
func verifyArgon2id(hash, password string) bool {
	h, err := uservo.ParseArgon2id(hash)
	if err != nil {
		return false
	}
	key := argon2.IDKey([]byte(password), h.Salt, h.Time, h.Memory, h.Threads, uint32(len(h.Key)))
	return subtle.ConstantTimeCompare(key, h.Key) == 1
}
