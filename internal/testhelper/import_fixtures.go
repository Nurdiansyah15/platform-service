package testhelper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// ImportFixtureCase — satu fixture tidak sah di fixtures/import/manifest.json.
type ImportFixtureCase struct {
	File  string `json:"file"`
	Stage string `json:"stage"` // schema | decoder | validator
	Path  string `json:"path"`
	Code  string `json:"code"`
}

// ImportFixtureManifest — isi fixtures/import/manifest.json.
type ImportFixtureManifest struct {
	Valid   []string            `json:"valid"`
	Invalid []ImportFixtureCase `json:"invalid"`
}

func importFixturesDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "fixtures", "import")
}

// ImportFixture membaca satu fixture bundle impor, mis. "valid/full.json".
func ImportFixture(t testing.TB, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(importFixturesDir(), name))
	require.NoError(t, err)
	return raw
}

// ImportManifest membaca manifest fixture bundle impor.
func ImportManifest(t testing.TB) ImportFixtureManifest {
	t.Helper()
	var m ImportFixtureManifest
	require.NoError(t, json.Unmarshal(ImportFixture(t, "manifest.json"), &m))
	require.NotEmpty(t, m.Valid)
	require.NotEmpty(t, m.Invalid)
	return m
}

// ImportFixturePasswords — password asli dari hash di fixture (hanya untuk test).
var ImportFixturePasswords = map[string]string{
	"$2y$10$GfTi7kfP7v2l0788NAeFHeeC.KSzGaJMFs73kHU6H2334mk2ux3v.": "Rahasia-Impor-1",
	"$2a$10$V0MNTZwyxfDkuQCZd0I30O2H3jtlskj/hJtPNKM6OGiO5bWeaum5O": "Rahasia-Impor-2",
	"$2b$04$5KHQmteN.f2we5Gdq34zCus9im0i18PO/tWdOEx2Z9NN/L846GGoe": "Rahasia-Impor-3",
}
