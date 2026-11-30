// Package audit membawa pelaku dan asal request lewat context, agar pencatatan audit tidak perlu
// meneruskannya di setiap usecase.
package audit

import (
	"context"
	"net/netip"
	"strings"
	"unicode/utf8"

	"platform-service/internal/app/principal"
	"platform-service/internal/domain/audit/constant"
)

const userAgentMaxLength = 500

// Actor adalah pelaku aksi. ID kosong untuk system / anonymous.
type Actor struct{ Type, ID string }

// Origin adalah asal request. IP kosong bila tidak diketahui.
type Origin struct{ IP, UserAgent, RequestID string }

type (
	actorKey  struct{}
	originKey struct{}
)

// WithOrigin menyimpan asal request; pelakunya anonymous sampai terautentikasi. Nilai dari klien
// dibersihkan agar tidak pernah membuat penulisan audit (dan transaksinya) gagal.
func WithOrigin(ctx context.Context, ip, userAgent, requestID string) context.Context {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		ip = ""
	} else {
		ip = addr.Unmap().WithZone("").String()
	}
	ctx = context.WithValue(ctx, originKey{}, Origin{IP: ip, UserAgent: cleanUserAgent(userAgent), RequestID: requestID})
	return WithActor(ctx, Actor{Type: constant.ActorAnonymous})
}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// WithPrincipal memakai pemanggil terautentikasi sebagai pelaku.
func WithPrincipal(ctx context.Context, p *principal.Principal) context.Context {
	if p.IsService() {
		return WithActor(ctx, Actor{Type: constant.ActorService, ID: p.ClientID})
	}
	return WithActor(ctx, UserActor(p.UserID, p.IsPlatformAdmin))
}

func UserActor(id string, platformAdmin bool) Actor {
	if platformAdmin {
		return Actor{Type: constant.ActorAdmin, ID: id}
	}
	return Actor{Type: constant.ActorUser, ID: id}
}

// ActorFrom — tanpa request (worker, seeder) pelakunya system.
func ActorFrom(ctx context.Context) Actor {
	if a, ok := ctx.Value(actorKey{}).(Actor); ok {
		return a
	}
	return Actor{Type: constant.ActorSystem}
}

func OriginFrom(ctx context.Context) Origin {
	o, _ := ctx.Value(originKey{}).(Origin)
	return o
}

func cleanUserAgent(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	if utf8.RuneCountInString(s) > userAgentMaxLength {
		s = string([]rune(s)[:userAgentMaxLength])
	}
	return s
}
