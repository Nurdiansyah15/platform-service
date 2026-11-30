package webhook_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/webhook/constant"
)

// Katalog webhook selaras dengan event yang ditulis domain: setiap event terdaftar, dan hanya yang
// belum ditulis yang bertanda NotEmitted.
func TestEventTypes_MatchDomainEvents(t *testing.T) {
	files, err := filepath.Glob("../../../domain/*/event/*.go")
	require.NoError(t, err)
	written := map[string]bool{}
	for _, f := range files {
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		require.NoError(t, err)
		ast.Inspect(file, func(n ast.Node) bool {
			if v, ok := n.(*ast.ValueSpec); ok && strings.HasPrefix(v.Names[0].Name, "Type") && len(v.Values) == 1 {
				s, err := strconv.Unquote(v.Values[0].(*ast.BasicLit).Value)
				require.NoError(t, err)
				written[s] = true
			}
			return true
		})
	}
	require.Greater(t, len(written), 20)
	for e := range written {
		assert.Contains(t, constant.EventTypes, e)
	}
	for _, e := range constant.EventTypes {
		assert.Equal(t, !written[e], constant.NotEmittedEventTypes[e], e)
	}
	assert.NotContains(t, constant.EventTypes, constant.EventTypeTest)
}
