package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/app/usecase/audit"
	sessionevent "platform-service/internal/domain/authsession/event"
	authzevent "platform-service/internal/domain/authz/event"
	orgevent "platform-service/internal/domain/organization/event"
	roleevent "platform-service/internal/domain/role/event"
	importevent "platform-service/internal/domain/solutionimport/event"
	subevent "platform-service/internal/domain/subscription/event"
	userevent "platform-service/internal/domain/user/event"
)

type fakeLog struct {
	entries []port.AuditEntry
	err     error
}

func (f *fakeLog) Record(_ context.Context, e port.AuditEntry) error {
	f.entries = append(f.entries, e)
	return f.err
}
func (f *fakeLog) RecordDetached(context.Context, port.AuditEntry) {}

type fakeOutbox struct{ err error }

func (f fakeOutbox) Append(context.Context, ...port.OutboxEvent) error { return f.err }

// Setiap event di domain wajib punya pemetaan (target terisi) atau sengaja dilewati.
func TestOutbox_EveryEventMapped(t *testing.T) {
	email := "rahasia@example.com"
	payloads := map[string]any{
		"user.sessions_revoked": sessionevent.SessionsRevokedPayload{UserID: "x"},
		"user.":                 userevent.UserPayload{UserID: "x", Email: &email},
		"role_assignment.":      authzevent.RoleAssignmentPayload{UserID: "x"},
		"role.":                 roleevent.RolePayload{ID: "x"},
		"company.":              orgevent.CompanyPayload{ID: "x"},
		"company.imported":      importevent.CompanyImportedPayload{CompanyID: "x"},
		"branch.":               orgevent.BranchPayload{ID: "x"},
		"solution_branch.":      orgevent.SolutionBranchPayload{BranchID: "x"},
		"company_member.":       orgevent.CompanyMemberPayload{UserID: "x"},
		"subscription.":         subevent.SubscriptionPayload{ID: "x"},
		"subscription_addon.":   subevent.SubscriptionAddonPayload{SubscriptionID: "x"},
	}
	skipped := map[string]bool{"user.updated": true, "usage.limit_reached": true, "entitlement.changed": true}
	types := eventTypes(t)
	require.Greater(t, len(types), 20)
	for _, et := range types {
		payload, ok := payloads[et]
		if !ok {
			payload = payloads[et[:strings.Index(et, ".")+1]]
		}
		log := &fakeLog{}
		require.NoError(t, audit.NewOutbox(fakeOutbox{}, log).Append(context.Background(), port.OutboxEvent{EventType: et, Payload: payload}))
		if skipped[et] {
			assert.Empty(t, log.entries, et)
			continue
		}
		require.Len(t, log.entries, 1, et)
		assert.Equal(t, et, log.entries[0].Action)
		assert.NotEmpty(t, log.entries[0].TargetType, "event baru wajib dipetakan: %s", et)
		assert.Equal(t, "x", log.entries[0].TargetID, et)
		raw, err := json.Marshal(log.entries[0].Metadata)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), email, et)
	}
}

func TestOutbox_FailuresPropagate(t *testing.T) {
	boom := errors.New("boom")
	ev := port.OutboxEvent{EventType: "branch.created", Payload: orgevent.BranchPayload{ID: "x"}}
	log := &fakeLog{}
	assert.ErrorIs(t, audit.NewOutbox(fakeOutbox{boom}, log).Append(context.Background(), ev), boom)
	assert.Empty(t, log.entries)
	assert.ErrorIs(t, audit.NewOutbox(fakeOutbox{}, &fakeLog{err: boom}).Append(context.Background(), ev), boom,
		"perubahan tanpa audit tidak boleh tersimpan")
}

func eventTypes(t *testing.T) (out []string) {
	t.Helper()
	files, err := filepath.Glob("../../../domain/*/event/*.go")
	require.NoError(t, err)
	for _, f := range files {
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		require.NoError(t, err)
		ast.Inspect(file, func(n ast.Node) bool {
			v, ok := n.(*ast.ValueSpec)
			if ok && strings.HasPrefix(v.Names[0].Name, "Type") && len(v.Values) == 1 {
				s, err := strconv.Unquote(v.Values[0].(*ast.BasicLit).Value)
				require.NoError(t, err)
				out = append(out, s)
			}
			return true
		})
	}
	return out
}
