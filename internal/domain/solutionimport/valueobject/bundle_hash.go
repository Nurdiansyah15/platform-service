package valueobject

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// Hash — sidik bundle untuk replay: "sha256:<hex>" dari bentuk kanonik. Bentuk kanonik = Bundle
// hasil DecodeBundle (teks ter-trim + NFC, waktu UTC, default terisi) dengan owners dan
// active_branches diurutkan karena urutannya tidak bermakna. Urutan kunci JSON dan spasi di
// bundle asal tidak memengaruhi hash; urutan array lain dipertahankan.
func (b Bundle) Hash() string {
	c := b
	c.Owners = sortedCopy(b.Owners)
	if b.ActiveBranches != nil {
		c.ActiveBranches = sortedCopy(b.ActiveBranches)
	}
	raw, err := json.Marshal(c) // map diurutkan kuncinya oleh encoding/json
	if err != nil {
		panic("solutionimport: bundle tidak dapat di-marshal: " + err.Error())
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func sortedCopy(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}

// AssignmentRef — ref turunan penugasan: "<user_ref>|r:<role ref>|<scope>" atau
// "<user_ref>|s:<system_code>|<scope>", dengan scope = "kunci=nilai" terurut kunci, dipisah koma.
// Nilai cabang = ref cabang; nilai scope custom di-escape agar "|", "," dan "=" tidak ambigu.
// Label tidak ikut: mengganti label bukan penugasan baru.
func (a Assignment) AssignmentRef() string {
	role := "r:" + a.Role.Ref
	if a.Role.SystemCode != "" {
		role = "s:" + a.Role.SystemCode
	}
	keys := make([]string, 0, len(a.ScopeValues))
	for k := range a.ScopeValues {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := a.ScopeValues[k]
		val := v.Ref
		if k != ScopeBranch {
			val = url.QueryEscape(v.Value)
		}
		parts = append(parts, k+"="+val)
	}
	return a.UserRef + "|" + role + "|" + strings.Join(parts, ",")
}

// ValueHash — "sha256:<hex>" dari satu nilai. Dipakai untuk identity_hash dan applied_hashes di
// external_refs agar identifier dan nilai field tidak tersalin ke tabel pemetaan.
func ValueHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return "sha256:" + hex.EncodeToString(sum[:])
}
