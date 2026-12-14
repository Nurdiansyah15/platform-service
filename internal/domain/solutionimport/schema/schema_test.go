package schema_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/solutionimport/schema"
)

func TestSchema_MatchesDocs(t *testing.T) {
	docs, err := os.ReadFile("../../../../docs/reference/import-bundle.v1.schema.json")
	require.NoError(t, err)
	assert.Equal(t, string(docs), string(schema.V1), "salin ulang docs/reference/import-bundle.v1.schema.json")
	assert.True(t, json.Valid(schema.V1))

	_, ok := schema.ByVersion("2")
	assert.False(t, ok)
}
