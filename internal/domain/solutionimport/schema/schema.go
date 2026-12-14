// Package schema menyajikan JSON Schema bundle impor (kontrak resmi, docs/reference/import-bundle.v1.schema.json).
package schema

import _ "embed"

// V1 — JSON Schema bundle impor versi 1. Salinan docs/reference/import-bundle.v1.schema.json; test
// memastikan keduanya sama.
//
//go:embed import-bundle.v1.schema.json
var V1 []byte

// ByVersion — skema per schema_version yang dikenal.
func ByVersion(version string) ([]byte, bool) {
	if version == "1" {
		return V1, true
	}
	return nil, false
}
