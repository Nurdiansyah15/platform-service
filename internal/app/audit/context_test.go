package audit_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"platform-service/internal/app/audit"
	"platform-service/internal/app/principal"
)

func TestOrigin_Cleaned(t *testing.T) {
	for in, want := range map[string]string{"10.0.0.1": "10.0.0.1", "::ffff:10.0.0.1": "10.0.0.1", "fe80::1%eth0": "fe80::1", "": "", "bukan-ip": ""} {
		assert.Equal(t, want, audit.OriginFrom(audit.WithOrigin(context.Background(), in, "", "")).IP, in)
	}
	for in, want := range map[string]string{"a\x00b": "ab", "a\xffb": "ab", strings.Repeat("é", 600): strings.Repeat("é", 500)} {
		assert.Equal(t, want, audit.OriginFrom(audit.WithOrigin(context.Background(), "", in, "")).UserAgent)
	}
}

func TestActor(t *testing.T) {
	ctx := context.Background()
	assert.Equal(t, audit.Actor{Type: "system"}, audit.ActorFrom(ctx))
	ctx = audit.WithOrigin(ctx, "", "", "")
	assert.Equal(t, audit.Actor{Type: "anonymous"}, audit.ActorFrom(ctx))
	for _, tt := range []struct {
		p    principal.Principal
		want audit.Actor
	}{
		{principal.Principal{Kind: principal.KindUser, UserID: "u"}, audit.Actor{Type: "user", ID: "u"}},
		{principal.Principal{Kind: principal.KindUser, UserID: "u", IsPlatformAdmin: true}, audit.Actor{Type: "admin", ID: "u"}},
		{principal.Principal{Kind: principal.KindService, ClientID: "c"}, audit.Actor{Type: "service", ID: "c"}},
	} {
		assert.Equal(t, tt.want, audit.ActorFrom(audit.WithPrincipal(ctx, &tt.p)))
	}
}
