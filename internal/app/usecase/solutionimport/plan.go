package solutionimport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"platform-service/internal/app/dto"
)

// Aksi rencana per entitas (docs/domain/solution-import.md#dry-run).
const (
	actionCreate       = "create"
	actionUpdate       = "update"
	actionUnchanged    = "unchanged"
	actionLinkExisting = "link_existing"
	actionKeepPlatform = "keep_platform" // perubahan bundle tidak diterapkan: nilai platform dipertahankan
	actionMissingKept  = "missing_kept"  // ada di run sebelumnya, hilang dari bundle, tidak dihapus
	actionRemove       = "remove"        // penugasan milik impor yang dicabut
	actionPlatformGone = "platform_gone" // dihapus di platform, tidak dihidupkan kembali
	actionExists       = "exists"        // penugasan sudah ada dari jalur lain, bukan milik impor
	actionNone         = "none"          // tanpa langganan
)

// Jenis entitas di rencana (kunci JSON ImportPlan).
const (
	planCompany     = "company"
	planBranches    = "branches"
	planRoles       = "roles"
	planUsers       = "users"
	planAssignments = "assignments"
)

func newPlan() *dto.ImportPlan {
	return &dto.ImportPlan{
		Company: []dto.ImportPlanEntry{}, Branches: []dto.ImportPlanEntry{}, Roles: []dto.ImportPlanEntry{},
		Users: []dto.ImportPlanEntry{}, Assignments: []dto.ImportPlanEntry{},
	}
}

// planned — entri rencana baru; platformID "" = belum ada.
func planned(ref, action, platformID string) dto.ImportPlanEntry {
	e := dto.ImportPlanEntry{Ref: ref, Action: action}
	if platformID != "" {
		id := platformID
		e.PlatformID = &id
	}
	return e
}

// settle menentukan aksi entitas terpetakan dari field yang ditulis / dipertahankan.
func settle(e *dto.ImportPlanEntry) {
	if e.Action != "" {
		return
	}
	switch {
	case len(e.Fields) > 0:
		e.Action = actionUpdate
	case len(e.Kept) > 0:
		e.Action = actionKeepPlatform
	default:
		e.Action = actionUnchanged
	}
}

func (a *applier) plan(kind string, e dto.ImportPlanEntry) {
	settle(&e)
	p := a.planned
	switch kind {
	case planCompany:
		p.Company = append(p.Company, e)
	case planBranches:
		p.Branches = append(p.Branches, e)
	case planRoles:
		p.Roles = append(p.Roles, e)
	case planUsers:
		p.Users = append(p.Users, e)
	case planAssignments:
		p.Assignments = append(p.Assignments, e)
	}
}

func (a *applier) planSubscription(action, planCode string) {
	a.planned.Subscription = &dto.ImportPlanSubscription{Action: action, PlanCode: planCode}
}

func memberStatusPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// fingerprint — hash rencana tanpa id platform (id entitas baru berbeda antara dry run dan apply).
func fingerprint(p *dto.ImportPlan) string {
	c := dto.ImportPlan{Subscription: p.Subscription}
	strip := func(in []dto.ImportPlanEntry) []dto.ImportPlanEntry {
		out := make([]dto.ImportPlanEntry, len(in))
		for i, e := range in {
			e.PlatformID = nil
			out[i] = e
		}
		return out
	}
	c.Company, c.Branches, c.Roles = strip(p.Company), strip(p.Branches), strip(p.Roles)
	c.Users, c.Assignments = strip(p.Users), strip(p.Assignments)
	raw, err := json.Marshal(c)
	if err != nil {
		panic("solutionimport: rencana tidak dapat di-marshal: " + err.Error())
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// dryRunView menyembunyikan id dari transaksi yang di-rollback: entitas baru bernilai null, dan refs
// disusun dari rencana. Impor baru tidak punya import_id, dan company_id bila company-nya juga baru.
func dryRunView(resp *dto.ImportResponse, newImport bool) {
	resp.DryRun = true
	if resp.Plan == nil {
		return
	}
	blank := func(in []dto.ImportPlanEntry) map[string]*string {
		out := map[string]*string{}
		for i := range in {
			if in[i].Action == actionCreate {
				in[i].PlatformID = nil
			}
			out[in[i].Ref] = in[i].PlatformID
		}
		return out
	}
	p := resp.Plan
	resp.Refs = dto.ImportRefs{Company: blank(p.Company), Branches: blank(p.Branches), Roles: blank(p.Roles), Users: blank(p.Users)}
	for i := range p.Assignments {
		if p.Assignments[i].Action == actionCreate {
			p.Assignments[i].PlatformID = nil
		}
	}
	if newImport {
		resp.ImportID = ""
		if len(p.Company) > 0 && p.Company[0].Action == actionCreate {
			resp.CompanyID = "" // merge: company tujuan sudah ada
		}
	}
}
