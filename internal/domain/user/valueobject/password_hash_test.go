package valueobject_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/user/valueobject"
)

// Hash uji (bukan data nyata). Go x/crypto: Rahasia-Impor-4; PHP password_hash(PASSWORD_ARGON2ID): Rahasia-Impor-5.
const (
	goArgon  = "$argon2id$v=19$m=65536,t=3,p=2$ztt2IbgTEGh3CvzNbuZFTQ$yFY8iGc0qx7m6uZ6x7CwpQtrCNcgLObdd6JzoS5eJUI"
	phpArgon = "$argon2id$v=19$m=65536,t=4,p=1$WURDc3FJU2ZseVVJZWt3Yw$IkZUAyX7/W6mUEUjFg0CW+Lyq2ICO2Sarl9tYfhJShs"
)

func TestParseArgon2id_Valid(t *testing.T) {
	h, err := valueobject.ParseArgon2id(goArgon)
	require.NoError(t, err)
	assert.Equal(t, uint32(65536), h.Memory)
	assert.Equal(t, uint32(3), h.Time)
	assert.Equal(t, uint8(2), h.Threads)
	assert.Len(t, h.Salt, 16)
	assert.Len(t, h.Key, 32)

	_, err = valueobject.ParseArgon2id(phpArgon)
	assert.NoError(t, err)
	assert.True(t, valueobject.IsArgon2id(goArgon))
	assert.False(t, valueobject.IsArgon2id("$2y$10$abc"))
}

func TestParseArgon2id_Invalid(t *testing.T) {
	salt, key := "ztt2IbgTEGh3CvzNbuZFTQ", "yFY8iGc0qx7m6uZ6x7CwpQtrCNcgLObdd6JzoS5eJUI"
	cases := map[string]string{
		"argon2i":         "$argon2i$v=19$m=65536,t=3,p=2$" + salt + "$" + key,
		"versi lama":      "$argon2id$v=16$m=65536,t=3,p=2$" + salt + "$" + key,
		"tanpa versi":     "$argon2id$m=65536,t=3,p=2$" + salt + "$" + key,
		"memori besar":    "$argon2id$v=19$m=1048576,t=3,p=2$" + salt + "$" + key,
		"memori kecil":    "$argon2id$v=19$m=1024,t=3,p=2$" + salt + "$" + key,
		"iterasi nol":     "$argon2id$v=19$m=65536,t=0,p=2$" + salt + "$" + key,
		"iterasi banyak":  "$argon2id$v=19$m=65536,t=11,p=2$" + salt + "$" + key,
		"thread banyak":   "$argon2id$v=19$m=65536,t=3,p=17$" + salt + "$" + key,
		"urutan param":    "$argon2id$v=19$t=3,m=65536,p=2$" + salt + "$" + key,
		"nol di depan":    "$argon2id$v=19$m=065536,t=3,p=2$" + salt + "$" + key,
		"param tambahan":  "$argon2id$v=19$m=65536,t=3,p=2,x=1$" + salt + "$" + key,
		"salt padding":    "$argon2id$v=19$m=65536,t=3,p=2$" + salt + "==$" + key,
		"salt pendek":     "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$" + key,
		"key pendek":      "$argon2id$v=19$m=65536,t=3,p=2$" + salt + "$a2V5",
		"bagian kurang":   "$argon2id$v=19$m=65536,t=3,p=2$" + salt,
		"bagian tambahan": "$argon2id$v=19$m=65536,t=3,p=2$" + salt + "$" + key + "$x",
		"bukan base64":    "$argon2id$v=19$m=65536,t=3,p=2$!!!!!!!!!!!!$" + key,
	}
	for name, hash := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := valueobject.ParseArgon2id(hash)
			assert.Error(t, err)
		})
	}
}
