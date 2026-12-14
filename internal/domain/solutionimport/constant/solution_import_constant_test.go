package constant_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/testhelper"
)

func TestCodes_TranslatedInEveryLocale(t *testing.T) {
	for _, file := range []string{"../../../../locales/en.json", "../../../../locales/id.json"} {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		var locale map[string]string
		require.NoError(t, json.Unmarshal(raw, &locale))
		for _, c := range constant.DomainCodes {
			assert.NotEmpty(t, locale[string(c)], "%s: %s", file, c)
		}
		for _, c := range constant.FieldCodes {
			assert.NotEmpty(t, locale[c.TranslationKey()], "%s: %s", file, c)
		}
	}
}

func TestFieldCodes_Unique(t *testing.T) {
	seen := map[constant.FieldCode]bool{}
	for _, c := range constant.FieldCodes {
		assert.False(t, seen[c], c)
		seen[c] = true
	}
}

func TestFieldCodes_CoverFixtureManifest(t *testing.T) {
	known := map[string]bool{"IMPORT_SCHEMA_UNSUPPORTED": true} // tingkat request
	for _, c := range constant.FieldCodes {
		known[string(c)] = true
	}
	for _, c := range testhelper.ImportManifest(t).Invalid {
		assert.True(t, known[c.Code], "%s memakai kode tak dikenal %s", c.File, c.Code)
	}
}
