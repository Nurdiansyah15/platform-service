package solutionimport

import (
	"context"
	"maps"
	"sort"
	"strings"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgentity "platform-service/internal/domain/organization/entity"
	orgvo "platform-service/internal/domain/organization/valueobject"
	roleconstant "platform-service/internal/domain/role/constant"
	roleentity "platform-service/internal/domain/role/entity"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	"platform-service/internal/domain/solutionimport/event"
	vo "platform-service/internal/domain/solutionimport/valueobject"
)

// Jalan ulang (docs/plan/solution-import.md bagian 5): bundle berbeda selama impor applied disamakan per
// ref. Ref baru dibuat; ref lama diperbarui per field hanya bila nilai platform masih sama dengan nilai
// impor terakhir (R7); entitas yang hilang dari bundle dipertahankan (ID5), kecuali penugasan milik
// impor yang disamakan penuh. Event hanya untuk perubahan nyata (ID8).

type roleState struct {
	role  *roleentity.Role
	perms map[string]string // code → scope_type
}

type rerunState struct {
	// owned — pemetaan milik impor ini per jenis lalu ref.
	owned         map[entity.EntityType]map[string]*entity.ExternalRef
	companyRef    *entity.ExternalRef
	companyHashes map[string]string // salinan applied_hashes company yang diperbarui run ini
	goneBranches  map[string]bool
	goneRoles     map[string]bool
	curBranches   map[string]*orgentity.Branch
	curRoles      map[string]roleState
	// matchedBranches — merge: cabang company yang code-nya sama dengan cabang bundle yang belum dipetakan.
	matchedBranches map[string]*orgentity.Branch
	// skipSubscription — langganan dari run sebelumnya sudah ada; bundle tidak lagi mengubahnya.
	skipSubscription bool
	// dirty — perubahan di luar hitungan (langganan dibuat pada jalan ulang).
	dirty bool
	// stops — perubahan status yang menghentikan akses, dijalankan sesudah owner baru diberi
	// company_admin agar pemindahan owner dalam satu run tidak tertolak EnsureNotLast.
	stops []func(context.Context) error
}

func newRerunState() rerunState {
	return rerunState{
		owned:        map[entity.EntityType]map[string]*entity.ExternalRef{},
		goneBranches: map[string]bool{}, goneRoles: map[string]bool{},
		curBranches: map[string]*orgentity.Branch{}, curRoles: map[string]roleState{},
		matchedBranches: map[string]*orgentity.Branch{},
	}
}

// mapped — pemetaan ref milik impor ini; nil pada run pertama atau ref baru.
func (a *applier) mapped(t entity.EntityType, ref string) *entity.ExternalRef {
	if a.imp == nil {
		return nil
	}
	return a.owned[t][ref]
}

// existingAccount — user ke-i memakai akun yang sudah ada sebelum impor (bukan dibuat impor).
func (a *applier) existingAccount(i int) bool {
	if r := a.mapped(entity.EntityUser, a.b.Users[i].Ref); r != nil {
		return r.Origin == entity.OriginMatched
	}
	return a.accounts[i] != nil
}

// loadMapped memuat pemetaan impor, mengunci company, lalu memeriksa identitas setiap ref (R5) dan
// entitas yang sudah dihapus di platform (R17). Role terpetakan ikut dikunci.
func (a *applier) loadMapped(ctx context.Context) error {
	a.importID = a.imp.ID
	refs, err := a.uc.deps.Refs.FindByImport(ctx, a.imp.ID)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if a.owned[r.EntityType] == nil {
			a.owned[r.EntityType] = map[string]*entity.ExternalRef{}
		}
		a.owned[r.EntityType][r.ExternalRef] = r
	}
	a.companyRef = a.owned[entity.EntityCompany][a.b.Company.Ref]
	if a.companyRef == nil {
		return domainerr.New(constant.CodeImportStatusInvalid)
	}
	a.companyHashes = maps.Clone(a.companyRef.AppliedHashes)
	if a.companyHashes == nil {
		a.companyHashes = map[string]string{}
	}

	c, err := a.uc.deps.Org.LockCompany(ctx, a.imp.CompanyID)
	switch {
	case isDomainCode(err, orgconstant.CodeCompanyNotFound):
		a.add("company", constant.RefPlatformGone)
		return nil
	case err != nil:
		return err
	}
	a.company = c
	if c.Status == orgvo.CompanyStatusClosed {
		a.add("company", constant.RefPlatformGone)
	}

	for i, br := range a.b.Branches {
		if err := a.loadBranch(ctx, index("branches", i), br); err != nil {
			return err
		}
	}
	for i, r := range a.b.Roles {
		if err := a.loadRole(ctx, index("roles", i), r); err != nil {
			return err
		}
	}
	for i, u := range a.b.Users {
		r := a.mapped(entity.EntityUser, u.Ref)
		if r == nil || !hasIdentifier(a.ids[i]) {
			continue
		}
		if r.IdentityHash != identityHash(a.ids[i]) {
			a.add(index("users", i), constant.RefIdentityChanged)
			continue
		}
		a.users[u.Ref] = r.PlatformID
	}
	return nil
}

func (a *applier) loadBranch(ctx context.Context, path string, br vo.Branch) error {
	r := a.mapped(entity.EntityBranch, br.Ref)
	if r == nil {
		return nil
	}
	if r.IdentityHash != branchIdentity(br.Code) {
		a.add(path+".code", constant.RefIdentityChanged)
		return nil
	}
	a.branches[br.Ref] = r.PlatformID
	b, err := a.uc.deps.Org.FindBranch(ctx, r.PlatformID)
	switch {
	case err == nil && b.CompanyID == a.company.ID:
		a.curBranches[br.Ref] = b
	case err == nil || isDomainCode(err, orgconstant.CodeBranchNotFound):
		a.goneBranches[br.Ref] = true
		a.warn(path, constant.RefPlatformGone)
	default:
		return err
	}
	return nil
}

func (a *applier) loadRole(ctx context.Context, path string, role vo.Role) error {
	r := a.mapped(entity.EntityRole, role.Ref)
	if r == nil {
		return nil
	}
	if r.IdentityHash != roleIdentity(role.Code) {
		a.add(path+".code", constant.RefIdentityChanged)
		return nil
	}
	a.roles[role.Ref] = r.PlatformID
	loaded, perms, err := a.uc.deps.RoleWriter.LoadCompanyRoleForImport(ctx, r.PlatformID)
	switch {
	case err == nil && loaded.CompanyID != nil && *loaded.CompanyID == a.company.ID:
		a.curRoles[role.Ref] = roleState{role: loaded, perms: perms}
	case err == nil || isDomainCode(err, roleconstant.CodeRoleNotFound):
		a.goneRoles[role.Ref] = true
		a.warn(path, constant.RefPlatformGone)
	default:
		return err
	}
	return nil
}

// ── Tahap platform (jalan ulang) ────────────────────────────────────────────

// checkSlugKept — slug ditentukan sekali di run pertama (ID4); slug eksplisit yang berubah diabaikan.
func (a *applier) checkSlugKept() {
	last, ok := a.companyHashes["slug"]
	if a.b.Company.Slug != nil && ok && vo.ValueHash(strings.ToLower(*a.b.Company.Slug)) != last {
		a.warn("company.slug", constant.WarnFieldIgnored)
	}
}

// rolePermissionsPending — permission role perlu diperiksa terhadap katalog: role baru, atau role
// terpetakan yang daftar permission-nya berubah sejak run sebelumnya.
func (a *applier) rolePermissionsPending(r vo.Role) bool {
	m := a.mapped(entity.EntityRole, r.Ref)
	if m == nil {
		return true
	}
	if a.goneRoles[r.Ref] {
		return false
	}
	return permissionsHash(r.Permissions) != m.AppliedHashes["permissions"]
}

// subscriptionKept — langganan sudah dibuat impor sebelumnya: dikelola platform, bundle tidak mengubahnya.
func (a *applier) subscriptionKept() bool {
	last := a.companyHashes["subscription"]
	if last == "" {
		return false
	}
	a.skipSubscription = true
	planCode := ""
	if a.b.Subscription != nil {
		planCode = a.b.Subscription.PlanCode
	}
	if subscriptionHash(a.b.Subscription) != last {
		a.warn("subscription", constant.WarnFieldIgnored)
		a.planSubscription(actionKeepPlatform, planCode)
		return true
	}
	a.planSubscription(actionUnchanged, planCode)
	return true
}

func (a *applier) subscriptionCreated() {
	if a.imp == nil {
		return
	}
	a.companyHashes["subscription"] = subscriptionHash(a.b.Subscription)
	a.dirty = true
}

// checkGoneRefs — penugasan baru tidak boleh menunjuk cabang / role yang sudah dihapus di platform.
func (a *applier) checkGoneRefs(context.Context) error {
	if a.imp == nil {
		return nil
	}
	for i, as := range a.b.Assignments {
		if a.mapped(entity.EntityAssignment, as.AssignmentRef()) != nil {
			continue
		}
		path := index("assignments", i)
		if as.Role.SystemCode == "" && a.goneRoles[as.Role.Ref] {
			a.add(path+".role.ref", constant.RefPlatformGone)
		}
		if v, ok := as.ScopeValues[vo.ScopeBranch]; ok && a.goneBranches[v.Ref] {
			a.add(path+".scope_values."+vo.ScopeBranch, constant.RefPlatformGone)
		}
	}
	return nil
}

// ── Penulisan (jalan ulang) ─────────────────────────────────────────────────

func (a *applier) rewrite(ctx context.Context) (*dto.ImportResponse, error) {
	ctx = port.WithEventOrigin(ctx, port.EventOrigin{Origin: port.EventOriginImport, ImportID: a.imp.ID})
	if err := a.updateCompany(ctx); err != nil {
		return nil, err
	}
	for _, step := range []func(context.Context) error{
		a.writeBranches, a.writeRoles, a.writeUsers, a.writeOwnersUnlessMerge, a.applyStops, a.writeSubscription, a.writeAssignments,
	} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	a.reportMissing()
	if !maps.Equal(a.companyHashes, a.companyRef.AppliedHashes) {
		a.touch(a.companyRef, a.companyHashes)
	}
	if err := a.imp.RecordRun(a.hash, a.b.Source.ExportedAt, a.now); err != nil {
		return nil, err
	}
	if err := a.uc.deps.Imports.Update(ctx, a.imp); err != nil {
		return nil, err
	}
	return a.finish(ctx, a.imp, a.changed())
}

// field menerapkan R7 untuk satu field: true bila nilai bundle harus ditulis (bundle berubah dan nilai
// platform masih sama dengan nilai impor terakhir). Nilai platform yang sudah diubah dipertahankan
// dengan peringatan. out menerima hash baru. Field tanpa hash tersimpan tidak pernah ditulis.
func (a *applier) field(path string, e *dto.ImportPlanEntry, applied, out map[string]string, name, want, current string) bool {
	last, ok := applied[name]
	if !ok || want == last {
		return false
	}
	switch current {
	case last:
		out[name] = want
		e.Fields = append(e.Fields, name)
		return true
	case want:
		out[name] = want
		return false
	}
	a.warn(joinPath(path, name), constant.WarnPlatformChangedKept)
	e.Kept = append(e.Kept, name)
	return false
}

// touch mencatat pemetaan dengan hash baru untuk disimpan di akhir run.
func (a *applier) touch(r *entity.ExternalRef, hashes map[string]string) {
	updated := *r
	updated.AppliedHashes, updated.ImportID, updated.UpdatedAt = hashes, a.imp.ID, a.now
	a.refs = append(a.refs, &updated)
}

func (a *applier) touchIfChanged(r *entity.ExternalRef, hashes map[string]string) {
	if !maps.Equal(hashes, r.AppliedHashes) {
		a.touch(r, hashes)
	}
}

func (a *applier) updateCompany(ctx context.Context) error {
	c, applied, out := a.company, a.companyRef.AppliedHashes, a.companyHashes
	e := planned(a.b.Company.Ref, "", c.ID)
	defer func() { a.plan(planCompany, e) }()
	nameW := a.field("company", &e, applied, out, "name", vo.ValueHash(a.b.Company.Name), vo.ValueHash(c.Name))
	tzW := a.field("company", &e, applied, out, "timezone", optionalHash(a.b.Company.Timezone), optionalHash(c.Timezone))
	if !nameW && !tzW {
		a.counts["company"]["unchanged"]++
		return nil
	}
	if nameW {
		name := a.b.Company.Name
		if err := c.Update(&name, nil, a.now); err != nil {
			return a.fail("company", err)
		}
	}
	if tzW {
		if err := c.SetTimezone(clearable(a.b.Company.Timezone), a.now); err != nil {
			return a.fail("company.timezone", err)
		}
	}
	if err := a.uc.deps.Org.UpdateCompany(ctx, c); err != nil {
		return a.fail("company", err)
	}
	a.counts["company"]["updated"]++
	return nil
}

func (a *applier) updateBranch(ctx context.Context, path string, br vo.Branch, r *entity.ExternalRef) error {
	b := a.curBranches[br.Ref]
	if b == nil { // dihapus di platform: tidak dihidupkan kembali (R17)
		a.counts["branches"]["unchanged"]++
		a.plan(planBranches, planned(br.Ref, actionPlatformGone, r.PlatformID))
		return nil
	}
	e := planned(br.Ref, "", r.PlatformID)
	defer func() { a.plan(planBranches, e) }()
	out := maps.Clone(r.AppliedHashes)
	nameW := a.field(path, &e, r.AppliedHashes, out, "name", vo.ValueHash(br.Name), vo.ValueHash(b.Name))
	statusW := a.field(path, &e, r.AppliedHashes, out, "status", vo.ValueHash(br.Status), vo.ValueHash(b.Status.String()))
	tzW := a.field(path, &e, r.AppliedHashes, out, "timezone", optionalHash(br.Timezone), optionalHash(b.Timezone))
	defer a.touchIfChanged(r, out)
	if !nameW && !statusW && !tzW {
		a.counts["branches"]["unchanged"]++
		return nil
	}
	if nameW || statusW {
		var name, status *string
		if nameW {
			name = &br.Name
		}
		if statusW {
			status = &br.Status
		}
		if err := b.Update(name, nil, status, a.now); err != nil {
			return a.fail(path, err)
		}
	}
	if tzW {
		if err := b.SetTimezone(clearable(br.Timezone), a.now); err != nil {
			return a.fail(path+".timezone", err)
		}
	}
	if err := a.uc.deps.Org.UpdateBranch(ctx, b); err != nil {
		return a.fail(path, err)
	}
	a.counts["branches"]["updated"]++
	return nil
}

func (a *applier) updateRole(ctx context.Context, path string, r vo.Role, m *entity.ExternalRef) error {
	st, ok := a.curRoles[r.Ref]
	if !ok { // dihapus di platform (R17)
		a.counts["roles"]["unchanged"]++
		a.plan(planRoles, planned(r.Ref, actionPlatformGone, m.PlatformID))
		return nil
	}
	e := planned(r.Ref, "", m.PlatformID)
	defer func() { a.plan(planRoles, e) }()
	out := maps.Clone(m.AppliedHashes)
	nameW := a.field(path, &e, m.AppliedHashes, out, "name", vo.ValueHash(r.Name), vo.ValueHash(st.role.Name))
	descW := a.field(path, &e, m.AppliedHashes, out, "description", optionalHash(r.Description), optionalHash(st.role.Description))
	permW := a.field(path, &e, m.AppliedHashes, out, "permissions", permissionsHash(r.Permissions), currentPermissionsHash(st.perms))
	defer a.touchIfChanged(m, out)
	if !nameW && !descW && !permW {
		a.counts["roles"]["unchanged"]++
		return nil
	}
	var name, desc *string
	if nameW {
		name = &r.Name
	}
	if descW {
		desc = clearable(r.Description)
	}
	var perms []roleentity.PermissionInput
	if permW {
		perms = make([]roleentity.PermissionInput, 0, len(r.Permissions))
		for _, p := range r.Permissions {
			perms = append(perms, roleentity.PermissionInput{Code: p.Code, ScopeType: p.ScopeType})
		}
	}
	if err := a.uc.deps.RoleWriter.UpdateCompanyRoleForImport(ctx, st.role, name, desc, perms); err != nil {
		return a.fail(path, err)
	}
	a.counts["roles"]["updated"]++
	return nil
}

// updateUser — akun tidak pernah diubah oleh jalan ulang (nama milik user sesudah dibuat); yang
// disamakan hanya status keanggotaan.
func (a *applier) updateUser(ctx context.Context, path string, u vo.User, r *entity.ExternalRef, status orgvo.MemberStatus) error {
	out := maps.Clone(r.AppliedHashes)
	if out == nil {
		out = map[string]string{}
	}
	if last, ok := r.AppliedHashes["name"]; ok && vo.ValueHash(u.Name) != last {
		a.warn(path+".name", constant.WarnFieldIgnored)
	}
	e := planned(u.Ref, "", r.PlatformID)
	e.MemberStatus = memberStatusPtr(string(status))
	changed, err := a.syncMembership(ctx, path, &e, r, out, status)
	if err != nil {
		return err
	}
	a.plan(planUsers, e)
	if changed {
		a.counts["users"]["updated"]++
	} else {
		a.counts["users"]["unchanged"]++
	}
	a.touchIfChanged(r, out)
	return nil
}

func (a *applier) syncMembership(ctx context.Context, path string, e *dto.ImportPlanEntry, r *entity.ExternalRef, out map[string]string, status orgvo.MemberStatus) (bool, error) {
	last, ok := r.AppliedHashes["member_status"]
	want := memberHash(status)
	if !ok || want == last {
		return false, nil
	}
	m, err := a.uc.deps.Org.MemberForUpdate(ctx, a.company.ID, r.PlatformID)
	switch {
	case isDomainCode(err, orgconstant.CodeMemberNotFound):
		m = nil
	case err != nil:
		return false, err
	}
	current := memberHash("")
	if m != nil {
		current = memberHash(m.Status)
	}
	switch current {
	case want:
		out["member_status"] = want
		return false, nil
	case last:
	default:
		a.warn(path+".member_status", constant.WarnPlatformChangedKept)
		e.Kept = append(e.Kept, "member_status")
		return false, nil
	}
	applied, err := a.applyMembership(ctx, path, r.PlatformID, m, status)
	if err != nil || !applied {
		return false, err
	}
	out["member_status"] = want
	e.Fields = append(e.Fields, "member_status")
	return true, nil
}

// applyMembership mengubah keanggotaan lewat aturan transisi biasa (tanpa override). Transisi yang butuh
// persetujuan pemilik akun (invited → active, bergabung ulang) tidak dilakukan impor.
func (a *applier) applyMembership(ctx context.Context, path, userID string, m *orgentity.CompanyMember, status orgvo.MemberStatus) (bool, error) {
	if m == nil {
		nm, err := a.newMember(userID, status)
		if err != nil {
			return false, a.fail(path+".member_status", err)
		}
		if err := a.uc.deps.Org.AddMember(ctx, nm); err != nil {
			return false, a.fail(path, err)
		}
		return true, nil
	}
	if m.IsRemoved() {
		a.warn(path+".member_status", constant.WarnFieldIgnored)
		return false, nil
	}
	target := status
	if target == "" {
		target = orgvo.MemberStatusInactive
	}
	if m.IsActive() && target != orgvo.MemberStatusActive {
		// Menghentikan akses: ditunda sampai owner diproses; company_admin aktif terakhir tidak boleh
		// hilang (R23). Transisi dari active selalu sah.
		a.stops = append(a.stops, func(ctx context.Context) error {
			if err := a.uc.deps.CompanyAdmin.EnsureNotLast(ctx, a.company.ID, userID); err != nil {
				return a.fail(path+".member_status", err)
			}
			if _, err := m.ChangeStatus(string(target), false); err != nil {
				return a.fail(path+".member_status", err)
			}
			return a.fail(path, a.uc.deps.Org.SaveMemberStatus(ctx, m, a.now))
		})
		return true, nil
	}
	changed, err := m.ChangeStatus(string(target), false)
	switch {
	case isDomainCode(err, orgconstant.CodeMemberTransitionInvalid):
		a.warn(path+".member_status", constant.WarnFieldIgnored)
		return false, nil
	case err != nil:
		return false, a.fail(path+".member_status", err)
	case !changed:
		return false, nil
	}
	if err := a.uc.deps.Org.SaveMemberStatus(ctx, m, a.now); err != nil {
		return false, a.fail(path, err)
	}
	return true, nil
}

func (a *applier) writeOwnersUnlessMerge(ctx context.Context) error {
	if a.merging() {
		return nil
	}
	return a.writeOwners(ctx)
}

func (a *applier) applyStops(ctx context.Context) error {
	for _, stop := range a.stops {
		if err := stop(ctx); err != nil {
			return err
		}
	}
	return nil
}

// revokeMissingAssignments mencabut penugasan milik impor yang tidak ada lagi di bundle (ID5) dan
// melepas pemetaannya. Penugasan yang dibuat di platform tidak disentuh.
func (a *applier) revokeMissingAssignments(ctx context.Context) error {
	if a.imp == nil {
		return nil
	}
	keep := map[string]bool{}
	for _, as := range a.b.Assignments {
		keep[as.AssignmentRef()] = true
	}
	var missing []string
	for ref := range a.owned[entity.EntityAssignment] {
		if !keep[ref] {
			missing = append(missing, ref)
		}
	}
	sort.Strings(missing) // urutan kunci member tetap
	for _, ref := range missing {
		id := a.owned[entity.EntityAssignment][ref].PlatformID
		removed, err := a.uc.deps.Assigner.RevokeForImport(ctx, a.actor, a.company.ID, id)
		if err != nil {
			return a.fail("assignments", err)
		}
		if removed {
			a.counts["assignments"]["removed"]++
		}
		a.plan(planAssignments, planned(ref, actionRemove, id))
	}
	if len(missing) == 0 {
		return nil
	}
	return a.uc.deps.Refs.Delete(ctx, a.sol.ID, a.b.Source.Instance, entity.EntityAssignment, missing)
}

// reportMissing menghitung cabang, role, dan user dari run sebelumnya yang tidak ada di bundle (ID5).
func (a *applier) reportMissing() {
	present := map[entity.EntityType]map[string]bool{
		entity.EntityBranch: {}, entity.EntityRole: {}, entity.EntityUser: {},
	}
	for _, br := range a.b.Branches {
		present[entity.EntityBranch][br.Ref] = true
	}
	for _, r := range a.b.Roles {
		present[entity.EntityRole][r.Ref] = true
	}
	for _, u := range a.b.Users {
		present[entity.EntityUser][u.Ref] = true
	}
	for _, k := range []struct {
		t   entity.EntityType
		key string
	}{{entity.EntityBranch, "branches"}, {entity.EntityRole, "roles"}, {entity.EntityUser, "users"}} {
		var missing []string
		for ref := range a.owned[k.t] {
			if !present[k.t][ref] {
				missing = append(missing, ref)
			}
		}
		sort.Strings(missing)
		for _, ref := range missing {
			a.plan(k.key, planned(ref, actionMissingKept, a.owned[k.t][ref].PlatformID))
		}
		if len(missing) > 0 {
			a.counts[k.key]["missing_kept"] = len(missing)
			a.warn(k.key, constant.WarnEntityMissingKept)
		}
	}
}

// changed — run ini mengubah data platform (event company.imported hanya untuk run seperti ini).
func (a *applier) changed() bool {
	if a.dirty {
		return true
	}
	for _, actions := range a.counts {
		for _, action := range []string{"created", "updated", "removed", "linked"} {
			if actions[action] > 0 {
				return true
			}
		}
	}
	return false
}

// finish menyimpan pemetaan dan run, menulis company.imported bila ada perubahan, lalu menyusun respons.
func (a *applier) finish(ctx context.Context, imp *entity.Import, emit bool) (*dto.ImportResponse, error) {
	if len(a.refs) > 0 {
		if err := a.uc.deps.Refs.Upsert(ctx, a.refs); err != nil {
			return nil, err
		}
	}
	run := &entity.Run{
		ImportID: imp.ID, BundleHash: a.hash, SchemaVersion: a.b.SchemaVersion, ExportedAt: a.b.Source.ExportedAt,
		Counts: a.counts, Warnings: a.warns.Sort(), Actor: a.who, CreatedAt: a.now,
	}
	if err := a.uc.deps.Imports.AppendRun(ctx, run); err != nil {
		return nil, err
	}
	if emit {
		if err := a.uc.deps.Outbox.Append(ctx, port.OutboxEvent{
			EventType: event.TypeCompanyImported, CompanyID: &imp.CompanyID, SolutionID: &a.sol.ID, OccurredAt: a.now,
			Payload: event.CompanyImportedPayload{
				ImportID: imp.ID, SolutionID: a.sol.ID, CompanyID: imp.CompanyID, SourceSystem: imp.SourceSystem,
				SourceInstance: imp.SourceInstance, CompanyRef: imp.CompanyRef, Mode: string(imp.Mode), Run: run.Run,
				Counts: a.counts, OccurredAt: a.now,
			},
		}); err != nil {
			return nil, err
		}
	}
	refs, err := a.uc.deps.Refs.FindByImport(ctx, imp.ID)
	if err != nil {
		return nil, err
	}
	resp := toImportResponse(imp, run)
	for _, r := range refs {
		addRef(&resp.Refs, r.EntityType, r.ExternalRef, r.PlatformID)
	}
	resp.Plan, resp.PlanFingerprint = a.planned, fingerprint(a.planned)
	return &resp, nil
}
