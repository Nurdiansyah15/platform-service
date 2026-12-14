package valueobject_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"platform-service/internal/domain/solutionimport/constant"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	"platform-service/internal/testhelper"
)

func decode(t *testing.T, raw []byte) (vo.Bundle, vo.FieldErrors) {
	t.Helper()
	b, errs, err := vo.DecodeBundle(raw)
	require.NoError(t, err)
	return b, errs
}

// mutate memuat fixture sebagai map, mengubahnya, lalu mengembalikan JSON-nya.
func mutate(t *testing.T, name string, fn func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(testhelper.ImportFixture(t, name), &m))
	fn(m)
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	return raw
}

func users(m map[string]any) []any { return m["users"].([]any) }

func TestDecodeBundle_ValidFixtures(t *testing.T) {
	for _, name := range testhelper.ImportManifest(t).Valid {
		t.Run(name, func(t *testing.T) {
			b, errs := decode(t, testhelper.ImportFixture(t, name))
			assert.Empty(t, errs)
			assert.Equal(t, constant.SchemaVersion1, b.SchemaVersion)
		})
	}
}

func TestDecodeBundle_InvalidFixtures(t *testing.T) {
	for _, c := range testhelper.ImportManifest(t).Invalid {
		t.Run(c.File, func(t *testing.T) {
			_, errs, err := vo.DecodeBundle(testhelper.ImportFixture(t, c.File))
			switch {
			case c.Code == "IMPORT_SCHEMA_UNSUPPORTED":
				testhelper.AssertDomainError(t, err, constant.CodeImportSchemaUnsupported)
			case c.Stage == "validator":
				require.NoError(t, err)
				assert.Empty(t, errs, "fixture tahap validator harus lolos decoder")
			default:
				require.NoError(t, err)
				assert.Equal(t, vo.FieldErrors{{Path: c.Path, Code: constant.FieldCode(c.Code)}}, errs)
			}
		})
	}
}

func TestDecodeBundle_Normalization(t *testing.T) {
	raw := mutate(t, "valid/full.json", func(m map[string]any) {
		m["company"].(map[string]any)["name"] = "  Café Maju  " // e + combining acute
		delete(m, "existing_accounts")
		delete(m, "active_branches")
		u := users(m)[0].(map[string]any)
		u["email"] = "  Budi@Example.com "
	})
	b, errs := decode(t, raw)
	require.Empty(t, errs)
	assert.Equal(t, "Café Maju", b.Company.Name, "trim + NFC")
	assert.Equal(t, vo.ExistingAccountsInvite, b.ExistingAccounts, "default")
	assert.Nil(t, b.ActiveBranches, "tidak dikirim = aturan otomatis")
	assert.Equal(t, "Budi@Example.com", *b.Users[0].Email, "di-trim; huruf diserahkan ke validator")
	assert.Equal(t, time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC), b.Source.ExportedAt, "+07:00 → UTC")
	assert.Equal(t, time.UTC, b.Source.ExportedAt.Location())

	b, errs = decode(t, mutate(t, "valid/full.json", func(m map[string]any) { m["active_branches"] = []any{} }))
	require.Empty(t, errs)
	assert.NotNil(t, b.ActiveBranches, "[] berbeda dari tidak dikirim")
	assert.Empty(t, b.ActiveBranches)

	b, errs = decode(t, testhelper.ImportFixture(t, "valid/full.json"))
	require.Empty(t, errs)
	assert.Equal(t, vo.RoleRef{SystemCode: "acme_admin"}, b.Assignments[0].Role)
	assert.Equal(t, vo.ScopeValue{Value: "WH-1", Label: ptr("Gudang Utama")}, b.Assignments[3].ScopeValues["warehouse"])
	assert.Equal(t, "$2y$10$GfTi7kfP7v2l0788NAeFHeeC.KSzGaJMFs73kHU6H2334mk2ux3v.", b.Users[0].Password.Hash)
	assert.Nil(t, b.Users[3].Password)
}

func ptr(s string) *string { return &s }

func TestDecodeBundle_CollectsAllErrorsSorted(t *testing.T) {
	raw := mutate(t, "valid/full.json", func(m map[string]any) {
		list := users(m)
		for i := 0; i < 11; i++ { // users[5]..users[15]
			list = append(list, map[string]any{"ref": fmt.Sprintf("u%d", i), "name": "X",
				"email": nil, "phone": nil, "username": nil, "password": nil, "member_status": "active"})
		}
		m["users"] = list
		m["mode"] = "replace"
		m["company"].(map[string]any)["name"] = 42
	})
	_, errs := decode(t, raw)
	require.Len(t, errs, 13)
	assert.Equal(t, vo.FieldError{Path: "company.name", Code: constant.FieldInvalid}, errs[0])
	assert.Equal(t, vo.FieldError{Path: "mode", Code: constant.FieldInvalid}, errs[1])
	assert.Equal(t, "users[5]", errs[2].Path)
	assert.Equal(t, "users[9]", errs[6].Path)
	assert.Equal(t, "users[10]", errs[7].Path, "indeks diurutkan sebagai angka")
	assert.Equal(t, "users[15]", errs[12].Path)
}

func TestDecodeBundle_RequestLevelErrors(t *testing.T) {
	for name, raw := range map[string][]byte{
		"sintaks":            []byte(`{"schema_version": "1",`),
		"data setelah objek": []byte(`{} {}`),
		"kosong":             []byte(``),
		"terlalu dalam":      []byte(strings.Repeat("[", 40) + strings.Repeat("]", 40)),
	} {
		_, _, err := vo.DecodeBundle(raw)
		testhelper.AssertDomainError(t, err, constant.CodeImportMalformed)
		_ = name
	}

	_, _, err := vo.DecodeBundle(mutate(t, "valid/minimal.json", func(m map[string]any) { m["schema_version"] = 1 }))
	testhelper.AssertDomainError(t, err, constant.CodeImportSchemaUnsupported) // angka bukan versi

	_, _, err = vo.DecodeBundle(bytes.Repeat([]byte(" "), constant.MaxBodyBytes+1))
	testhelper.AssertDomainError(t, err, constant.CodeImportTooLarge)

	_, _, err = vo.DecodeBundle(mutate(t, "valid/minimal.json", func(m map[string]any) {
		branches := make([]any, constant.MaxBranches+1)
		for i := range branches {
			branches[i] = map[string]any{"ref": fmt.Sprint(i), "code": fmt.Sprintf("B%d", i), "name": "C", "status": "active"}
		}
		m["branches"] = branches
	}))
	testhelper.AssertDomainError(t, err, constant.CodeImportTooLarge)
}

func TestDecodeBundle_FieldLevelEdgeCases(t *testing.T) {
	_, errs := decode(t, []byte(`[]`))
	assert.Equal(t, vo.FieldErrors{{Path: "", Code: constant.FieldInvalid}}, errs, "root bukan objek")

	_, errs = decode(t, []byte("{\"schema_version\":\"1\",\"x\":\"\xff\"}"))
	assert.Equal(t, vo.FieldErrors{{Path: "", Code: constant.TextInvalid}}, errs, "UTF-8 tidak sah")

	_, errs = decode(t, mutate(t, "valid/minimal.json", func(m map[string]any) {
		m["owners"] = make([]any, constant.MaxOwners+1)
	}))
	assert.Equal(t, vo.FieldErrors{{Path: "owners", Code: constant.TooManyItems}}, errs)

	_, errs = decode(t, mutate(t, "valid/minimal.json", func(m map[string]any) { m["owners"] = []any{"1", "1"} }))
	assert.Equal(t, vo.FieldErrors{{Path: "owners[1]", Code: constant.RefDuplicate}}, errs)

	_, errs = decode(t, mutate(t, "valid/full.json", func(m map[string]any) {
		m["source"].(map[string]any)["exported_at"] = "2026-13-40T03:00:00Z"
	}))
	assert.Equal(t, vo.FieldErrors{{Path: "source.exported_at", Code: constant.TimeInvalid}}, errs, "tanggal mustahil")

	_, errs = decode(t, mutate(t, "valid/full.json", func(m map[string]any) {
		m["assignments"].([]any)[0].(map[string]any)["role"] = map[string]any{}
	}))
	assert.Equal(t, vo.FieldErrors{{Path: "assignments[0].role", Code: constant.FieldInvalid}}, errs, "role tanpa ref/system_code")

	_, errs = decode(t, mutate(t, "valid/full.json", func(m map[string]any) {
		u := users(m)[0].(map[string]any)
		delete(u, "phone")
	}))
	assert.Equal(t, vo.FieldErrors{{Path: "users[0].phone", Code: constant.FieldRequired}}, errs, "kunci identifier wajib ada")

	_, errs = decode(t, mutate(t, "valid/full.json", func(m map[string]any) {
		m["subscription"].(map[string]any)["current_period_end"] = nil
	}))
	assert.Equal(t, vo.FieldErrors{{Path: "subscription.current_period_end", Code: constant.FieldRequired}}, errs)
}

func TestBundleHash_Canonical(t *testing.T) {
	original, errs := decode(t, testhelper.ImportFixture(t, "valid/full.json"))
	require.Empty(t, errs)
	h := original.Hash()
	assert.True(t, strings.HasPrefix(h, "sha256:"))

	// Urutan kunci (encoding/json mengurutkan kunci map) dan spasi berbeda dari fixture.
	compact := mutate(t, "valid/full.json", func(map[string]any) {})
	reordered, errs := decode(t, compact)
	require.Empty(t, errs)
	assert.Equal(t, h, reordered.Hash(), "urutan kunci dan spasi tidak berpengaruh")

	padded, errs := decode(t, mutate(t, "valid/full.json", func(m map[string]any) {
		m["company"].(map[string]any)["name"] = "  Toko Maju "
		m["active_branches"] = []any{"32", "31"}
		m["source"].(map[string]any)["exported_at"] = "2026-12-14T03:00:00Z" // waktu yang sama dalam UTC
	}))
	require.Empty(t, errs)
	assert.Equal(t, h, padded.Hash(), "trim, urutan active_branches, dan zona waktu tidak berpengaruh")

	changed, errs := decode(t, mutate(t, "valid/full.json", func(m map[string]any) {
		m["branches"].([]any)[1].(map[string]any)["name"] = "Bandung Baru"
	}))
	require.Empty(t, errs)
	assert.NotEqual(t, h, changed.Hash())

	explicitDefault, errs := decode(t, mutate(t, "valid/minimal.json", func(m map[string]any) { m["existing_accounts"] = "invite" }))
	require.Empty(t, errs)
	implicitDefault, errs := decode(t, testhelper.ImportFixture(t, "valid/minimal.json"))
	require.Empty(t, errs)
	assert.Equal(t, implicitDefault.Hash(), explicitDefault.Hash(), "default eksplisit = tidak dikirim")
}

func TestAssignmentRef(t *testing.T) {
	a := vo.Assignment{UserRef: "102", Role: vo.RoleRef{Ref: "7"},
		ScopeValues: map[string]vo.ScopeValue{"branch": {Ref: "31"}, "warehouse": {Value: "WH 1|a=b,c", Label: ptr("x")}}}
	assert.Equal(t, "102|r:7|branch=31,warehouse=WH+1%7Ca%3Db%2Cc", a.AssignmentRef())

	relabeled := a
	relabeled.ScopeValues = map[string]vo.ScopeValue{"warehouse": {Value: "WH 1|a=b,c", Label: ptr("lain")}, "branch": {Ref: "31"}}
	assert.Equal(t, a.AssignmentRef(), relabeled.AssignmentRef(), "label dan urutan map tidak berpengaruh")

	sys := vo.Assignment{UserRef: "101", Role: vo.RoleRef{SystemCode: "acme_admin"}, ScopeValues: map[string]vo.ScopeValue{}}
	assert.Equal(t, "101|s:acme_admin|", sys.AssignmentRef())
}

// Hash dari PHP (Laravel memakai $2y$) harus dibaca bcrypt Go: dasar keputusan K8.
func TestFixtureHashes_ReadableByGoBcrypt(t *testing.T) {
	require.Len(t, testhelper.ImportFixturePasswords, 3)
	for hash, password := range testhelper.ImportFixturePasswords {
		assert.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)), hash[:4])
		assert.Error(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte(password+"x")), hash[:4])
	}
}
