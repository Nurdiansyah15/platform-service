package persistence

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJSONStrings(t *testing.T) {
	got := []string{"lama"}
	require.NoError(t, jsonStrings{&got}.Scan(nil))
	assert.Nil(t, got)
	require.NoError(t, jsonStrings{&got}.Scan([]byte(`["a","b, \"c\""]`)))
	assert.Equal(t, []string{"a", `b, "c"`}, got)
	require.NoError(t, jsonStrings{&got}.Scan(`[]`))
	assert.Equal(t, []string{}, got)
	assert.Error(t, jsonStrings{&got}.Scan(42))
	assert.Error(t, jsonStrings{&got}.Scan(`{a,b}`))
}
