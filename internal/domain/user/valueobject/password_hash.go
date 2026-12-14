package valueobject

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Argon2idPrefix — awalan hash Argon2id format PHC.
const Argon2idPrefix = "$argon2id$"

// Batas parameter hash Argon2id yang diterima (hasil impor dari solution). Batas atas melindungi login:
// setiap verifikasi memakai memori sebesar Memory KiB, jadi hash dengan memori raksasa bisa dipakai untuk
// menghabiskan memori server lewat percobaan login.
const (
	Argon2idMinMemoryKiB = 8 * 1024
	Argon2idMaxMemoryKiB = 128 * 1024
	Argon2idMaxTime      = 10
	Argon2idMaxThreads   = 16
	Argon2idMinSaltLen   = 8
	Argon2idMaxSaltLen   = 64
	Argon2idMinKeyLen    = 16
	Argon2idMaxKeyLen    = 64
)

var errArgon2idFormat = errors.New("argon2id: format hash tidak sah")

// Argon2idHash — hash Argon2id format PHC: $argon2id$v=19$m=<KiB>,t=<iterasi>,p=<thread>$<salt>$<key>,
// salt dan key base64 standar tanpa padding (format golang.org/x/crypto/argon2 dan libsodium/PHP).
type Argon2idHash struct {
	Memory  uint32
	Time    uint32
	Threads uint8
	Salt    []byte
	Key     []byte
}

// IsArgon2id — hash berformat Argon2id (belum tentu sah).
func IsArgon2id(hash string) bool { return strings.HasPrefix(hash, Argon2idPrefix) }

// ParseArgon2id mengurai dan memeriksa hash Argon2id: hanya versi 19, parameter di dalam batas di atas.
func ParseArgon2id(hash string) (Argon2idHash, error) {
	parts := strings.Split(hash, "$")
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, key
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return Argon2idHash{}, errArgon2idFormat
	}
	var h Argon2idHash
	var threads uint32
	params := parts[3]
	if n, err := fmt.Sscanf(params, "m=%d,t=%d,p=%d", &h.Memory, &h.Time, &threads); err != nil || n != 3 ||
		params != fmt.Sprintf("m=%d,t=%d,p=%d", h.Memory, h.Time, threads) {
		return Argon2idHash{}, errArgon2idFormat
	}
	if h.Memory < Argon2idMinMemoryKiB || h.Memory > Argon2idMaxMemoryKiB || h.Time < 1 || h.Time > Argon2idMaxTime ||
		threads < 1 || threads > Argon2idMaxThreads || h.Memory < 8*threads {
		return Argon2idHash{}, errArgon2idFormat
	}
	h.Threads = uint8(threads)
	var err error
	if h.Salt, err = base64.RawStdEncoding.Strict().DecodeString(parts[4]); err != nil ||
		len(h.Salt) < Argon2idMinSaltLen || len(h.Salt) > Argon2idMaxSaltLen {
		return Argon2idHash{}, errArgon2idFormat
	}
	if h.Key, err = base64.RawStdEncoding.Strict().DecodeString(parts[5]); err != nil ||
		len(h.Key) < Argon2idMinKeyLen || len(h.Key) > Argon2idMaxKeyLen {
		return Argon2idHash{}, errArgon2idFormat
	}
	return h, nil
}
