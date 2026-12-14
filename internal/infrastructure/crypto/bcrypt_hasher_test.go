package crypto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"platform-service/internal/infrastructure/crypto"
)

func TestBcryptHasher(t *testing.T) {
	h := crypto.NewBcryptHasher(bcrypt.MinCost)
	hash, err := h.Hash("Secret123")
	require.NoError(t, err)

	assert.NotEqual(t, "Secret123", hash)
	assert.True(t, h.Verify(hash, "Secret123"))
	assert.False(t, h.Verify(hash, "secret123"))
	assert.False(t, h.Verify("bukan-hash", "Secret123"))
}

func TestBcryptHasher_VerifyArgon2id(t *testing.T) {
	h := crypto.NewBcryptHasher(bcrypt.MinCost)
	// Go x/crypto (format HR) dan PHP password_hash(PASSWORD_ARGON2ID); hash uji, bukan data nyata.
	goHash := "$argon2id$v=19$m=65536,t=3,p=2$ztt2IbgTEGh3CvzNbuZFTQ$yFY8iGc0qx7m6uZ6x7CwpQtrCNcgLObdd6JzoS5eJUI"
	phpHash := "$argon2id$v=19$m=65536,t=4,p=1$WURDc3FJU2ZseVVJZWt3Yw$IkZUAyX7/W6mUEUjFg0CW+Lyq2ICO2Sarl9tYfhJShs"

	assert.True(t, h.Verify(goHash, "Rahasia-Impor-4"))
	assert.False(t, h.Verify(goHash, "Rahasia-Impor-5"))
	assert.True(t, h.Verify(phpHash, "Rahasia-Impor-5"))
	assert.False(t, h.Verify(phpHash, "rahasia-impor-5"))
	// Di luar batas parameter: ditolak tanpa dihitung.
	assert.False(t, h.Verify("$argon2id$v=19$m=4194304,t=3,p=2$ztt2IbgTEGh3CvzNbuZFTQ$yFY8iGc0qx7m6uZ6x7CwpQtrCNcgLObdd6JzoS5eJUI", "Rahasia-Impor-4"))

	// Hash baru tetap bcrypt.
	hash, err := h.Hash("Rahasia-Impor-4")
	require.NoError(t, err)
	assert.Contains(t, hash, "$2a$")
}
