package valueobject

import (
	"sort"
	"strconv"
	"strings"

	"platform-service/internal/domain/solutionimport/constant"
)

// FieldError — satu galat di bundle: path JSON (titik untuk field, [n] untuk indeks) dan kodenya.
// Tidak pernah memuat nilai field.
type FieldError struct {
	Path string             `json:"path"`
	Code constant.FieldCode `json:"code"`
}

// FieldErrors — kumpulan galat, diurutkan path secara alami lewat Sort.
type FieldErrors []FieldError

func (e *FieldErrors) add(path string, code constant.FieldCode) {
	*e = append(*e, FieldError{Path: path, Code: code})
}

// Sort mengurutkan galat menurut path (indeks dibandingkan sebagai angka), lalu kode;
// galat yang sama persis hanya disimpan sekali.
func (e FieldErrors) Sort() FieldErrors {
	out := append(FieldErrors(nil), e...)
	sort.SliceStable(out, func(i, j int) bool {
		if c := comparePath(out[i].Path, out[j].Path); c != 0 {
			return c < 0
		}
		return out[i].Code < out[j].Code
	})
	uniq := out[:0]
	for i, fe := range out {
		if i == 0 || fe != out[i-1] {
			uniq = append(uniq, fe)
		}
	}
	return uniq
}

// child menyusun path field anak; key kosong untuk root.
func child(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// index menyusun path elemen array.
func index(path string, i int) string {
	return path + "[" + strconv.Itoa(i) + "]"
}

// comparePath membandingkan path per segmen; segmen indeks dibandingkan sebagai angka.
func comparePath(a, b string) int {
	as, bs := splitPath(a), splitPath(b)
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		ai, aerr := strconv.Atoi(as[i])
		bi, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			if ai < bi {
				return -1
			}
			return 1
		}
		return strings.Compare(as[i], bs[i])
	}
	return len(as) - len(bs)
}

func splitPath(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '.' || r == '[' || r == ']' })
}
