package importclient

import (
	"encoding/json"
	"fmt"
	"time"
)

// GenOptions — bentuk bundle bangkitan. Semua ref dan identifier diturunkan dari Suffix agar unik di DB
// bersama.
type GenOptions struct {
	Suffix      string
	Instance    string
	CompanyRef  string
	ExportedAt  time.Time
	Branches    int
	Roles       int
	Users       int
	Assignments int // dibagi rata: user ke-(i mod Users), role ke-(i mod Roles), cabang berbeda per user
	// Permissions — code permission katalog solution yang dipasang ke setiap role (scope branch).
	Permissions []string
	// PasswordHash — hash bcrypt untuk semua user (nil = tanpa password).
	PasswordHash *string
	// PlanCode — langganan monthly active; kosong = tanpa langganan.
	PlanCode string
}

// Generate menyusun bundle v1 mode create yang sah. User pertama menjadi owner.
func Generate(o GenOptions) map[string]any {
	if o.ExportedAt.IsZero() {
		o.ExportedAt = time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	}
	branches := make([]any, o.Branches)
	for i := range branches {
		branches[i] = map[string]any{"ref": fmt.Sprintf("b%d", i), "code": fmt.Sprintf("B%05d", i),
			"name": fmt.Sprintf("Cabang %d", i), "status": "active"}
	}
	roles := make([]any, o.Roles)
	for i := range roles {
		perms := make([]any, len(o.Permissions))
		for j, p := range o.Permissions {
			perms[j] = map[string]any{"code": p, "scope_type": "branch"}
		}
		roles[i] = map[string]any{"ref": fmt.Sprintf("r%d", i), "code": fmt.Sprintf("role_%d", i),
			"name": fmt.Sprintf("Role %d", i), "permissions": perms}
	}
	users := make([]any, o.Users)
	for i := range users {
		var password any
		if o.PasswordHash != nil {
			password = map[string]any{"algorithm": "bcrypt", "hash": *o.PasswordHash}
		}
		users[i] = map[string]any{"ref": fmt.Sprintf("u%d", i), "name": fmt.Sprintf("User %d", i),
			"email": fmt.Sprintf("u%d.%s@impor.test", i, o.Suffix), "phone": nil, "username": nil,
			"password": password, "member_status": "active"}
	}
	assignments := make([]any, 0, o.Assignments)
	if o.Users > 0 && o.Roles > 0 && o.Branches > 0 {
		for i := 0; i < o.Assignments; i++ {
			u, round := i%o.Users, i/o.Users
			assignments = append(assignments, map[string]any{
				"user_ref": fmt.Sprintf("u%d", u),
				"role":     map[string]any{"ref": fmt.Sprintf("r%d", (u+round)%o.Roles)},
				"scope_values": map[string]any{
					"branch": map[string]any{"ref": fmt.Sprintf("b%d", (u+round*7919)%o.Branches)},
				},
			})
		}
	}
	b := map[string]any{
		"schema_version": "1",
		"source":         map[string]any{"system": "ref-client", "instance": o.Instance, "exported_at": o.ExportedAt.Format(time.RFC3339)},
		"mode":           "create",
		"company":        map[string]any{"ref": o.CompanyRef, "name": "Company " + o.Suffix},
		"branches":       branches,
		"roles":          roles,
		"users":          users,
		"owners":         []any{"u0"},
		"assignments":    assignments,
	}
	if o.PlanCode != "" {
		start := time.Date(o.ExportedAt.Year(), o.ExportedAt.Month(), 1, 0, 0, 0, 0, time.UTC)
		b["subscription"] = map[string]any{"plan_code": o.PlanCode, "cycle": "monthly", "status": "active",
			"current_period_start": start.Format(time.RFC3339), "current_period_end": start.AddDate(0, 1, 0).Format(time.RFC3339),
			"trial_ends_at": nil}
	}
	return b
}

// Encode — JSON bundle. Byte inilah yang dikirim ulang apa adanya saat retry.
func Encode(b map[string]any) []byte {
	raw, err := json.Marshal(b)
	if err != nil {
		panic(err)
	}
	return raw
}

// NextExport memajukan exported_at bundle (ekspor ulang).
func NextExport(b map[string]any, d time.Duration) {
	src := b["source"].(map[string]any)
	at, _ := time.Parse(time.RFC3339, src["exported_at"].(string))
	src["exported_at"] = at.Add(d).Format(time.RFC3339)
}
