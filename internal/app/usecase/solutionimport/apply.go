package solutionimport

import (
	"context"
	"strings"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/authz"
	"platform-service/internal/app/usecase/subscription"
	orgentity "platform-service/internal/domain/organization/entity"
	orgvo "platform-service/internal/domain/organization/valueobject"
	permentity "platform-service/internal/domain/permission/entity"
	planconstant "platform-service/internal/domain/plan/constant"
	roleconstant "platform-service/internal/domain/role/constant"
	roleentity "platform-service/internal/domain/role/entity"
	roleservice "platform-service/internal/domain/role/service"
	solutionentity "platform-service/internal/domain/solution/entity"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	subconstant "platform-service/internal/domain/subscription/constant"
	userentity "platform-service/internal/domain/user/entity"
	userservice "platform-service/internal/domain/user/service"
)

// applier menjalankan satu run impor mode create di dalam transaksi impor: run pertama (imp == nil) atau
// jalan ulang yang menyamakan data per ref (rerun.go). Tahap platform (keadaan DB) memeriksa seluruh
// bundle dulu dan mengumpulkan semua galat; penulisan baru dimulai bila tidak ada galat. Galat saat
// menulis menghentikan impor di galat pertama (transaksi di-rollback).
type applier struct {
	uc     *ImportUseCase
	actor  *principal.Principal
	who    entity.Actor
	sol    *solutionentity.Solution
	b      vo.Bundle
	hash   string
	now    time.Time
	errs   vo.FieldErrors
	warns  vo.FieldErrors
	counts map[string]map[string]int

	// imp — impor yang sudah ada (jalan ulang); nil = run pertama.
	imp *entity.Import

	// Hasil tahap platform.
	ids         []userentity.Identifiers // identifier ternormalisasi per user bundle
	slug        string
	systemRoles map[int]string // indeks assignment → id role sistem/global
	accounts    []*userentity.User
	// reclaimed — akun yang dibuat impor ter-revert dengan kunci sumber dan ref yang sama: dipakai kembali
	// seperti akun yang dibuat impor ini. releasedRefs — pemetaan user impor ter-revert yang tidak dipakai
	// kembali (dilepas sebelum ditulis).
	reclaimed    []*userentity.User
	releasedRefs []string
	planID       string
	limited      bool

	// Hasil penulisan: ref → id platform.
	importID string
	company  *orgentity.Company
	branches map[string]string
	roles    map[string]string
	users    map[string]string
	status   map[string]orgvo.MemberStatus // ref user → status member akhir ("" = tanpa keanggotaan)
	refs     []*entity.ExternalRef
	planned  *dto.ImportPlan

	rerunState
}

// newApplier — imp nil untuk run pertama, impor applied untuk jalan ulang.
func newApplier(uc *ImportUseCase, actor *principal.Principal, who entity.Actor, sol *solutionentity.Solution, b vo.Bundle, imp *entity.Import) *applier {
	counts := map[string]map[string]int{
		"branches":    {"created": 0},
		"roles":       {"created": 0},
		"users":       {"created": 0, "linked": 0},
		"assignments": {"created": 0},
	}
	if imp == nil && b.Mode == vo.ModeMerge {
		counts["branches"]["matched"] = 0
	}
	if imp != nil {
		counts = map[string]map[string]int{
			"company":     {"updated": 0, "unchanged": 0},
			"branches":    {"created": 0, "updated": 0, "unchanged": 0, "missing_kept": 0},
			"roles":       {"created": 0, "updated": 0, "unchanged": 0, "missing_kept": 0},
			"users":       {"created": 0, "linked": 0, "updated": 0, "unchanged": 0, "missing_kept": 0},
			"assignments": {"created": 0, "removed": 0, "unchanged": 0},
		}
		if b.Mode == vo.ModeMerge {
			counts["branches"]["matched"] = 0
		}
	}
	return &applier{
		uc: uc, actor: actor, who: who, sol: sol, b: b, hash: b.Hash(), now: uc.now().UTC(), imp: imp,
		counts:      counts,
		systemRoles: map[int]string{},
		branches:    map[string]string{}, roles: map[string]string{}, users: map[string]string{},
		status:     map[string]orgvo.MemberStatus{},
		planned:    newPlan(),
		rerunState: newRerunState(),
	}
}

func (a *applier) add(path string, code constant.FieldCode) {
	a.errs = append(a.errs, vo.FieldError{Path: path, Code: code})
}

func (a *applier) warn(path string, code constant.FieldCode) {
	a.warns = append(a.warns, vo.FieldError{Path: path, Code: code})
}

func (a *applier) run(ctx context.Context) (*dto.ImportResponse, error) {
	// Urutan kunci: impor (sudah) → katalog solution (share) → role company_admin → company baru → plan.
	if err := a.uc.deps.Solutions.ShareCatalog(ctx, a.sol.ID); err != nil {
		return nil, err
	}
	if _, err := a.uc.deps.CompanyAdmin.LockCompanyAdminRole(ctx); err != nil {
		return nil, err
	}
	a.buildIdentifiers()
	switch {
	case a.imp != nil:
		// Jalan ulang: kunci company, pemetaan ref, identitas (R5), entitas yang hilang di platform (R17).
		if err := a.loadMapped(ctx); err != nil {
			return nil, err
		}
	case a.merging():
		if err := a.loadTarget(ctx, *a.b.TargetCompanyID); err != nil {
			return nil, err
		}
	}
	if err := a.check(ctx); err != nil {
		return nil, err
	}
	if len(a.errs) > 0 {
		return nil, invalid(a.errs)
	}
	switch {
	case a.imp != nil:
		return a.rewrite(ctx)
	case a.merging():
		return a.writeMerge(ctx)
	}
	return a.write(ctx)
}

// buildIdentifiers menormalisasi identifier setiap user bundle (dipakai pencocokan akun dan identitas ref).
func (a *applier) buildIdentifiers() {
	a.ids = make([]userentity.Identifiers, len(a.b.Users))
	for i, u := range a.b.Users {
		built, err := a.uc.identifiers.Build(userservice.Change{Email: u.Email, Phone: u.Phone, Username: u.Username})
		if err != nil {
			a.add(index("users", i), constant.IdentifierInvalid)
			continue
		}
		a.ids[i] = built
	}
}

// ── Tahap platform ──────────────────────────────────────────────────────────

func (a *applier) check(ctx context.Context) error {
	for _, step := range []func(context.Context) error{
		a.checkMergeTarget, a.checkSlug, a.checkMergeBranches, a.checkRoles, a.checkAssignments, a.checkUsers,
		a.checkSubscription, a.checkGoneRefs,
	} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}

// checkSlug — slug eksplisit yang sudah dipakai = galat; tanpa slug diturunkan dari nama dengan akhiran
// bila bentrok.
func (a *applier) checkSlug(ctx context.Context) error {
	if a.merging() {
		return nil // merge: company yang ada tidak diubah
	}
	if a.imp != nil {
		a.checkSlugKept()
		return nil
	}
	base := deriveSlug(a.b.Company.Name)
	if a.b.Company.Slug != nil {
		base = strings.ToLower(*a.b.Company.Slug)
	}
	taken, err := a.uc.deps.Companies.SlugsWithPrefix(ctx, base)
	if err != nil {
		return err
	}
	if a.b.Company.Slug != nil {
		if contains(taken, base) {
			a.add("company.slug", constant.SlugTaken)
		}
		a.slug = base
		return nil
	}
	a.slug = freeSlug(base, taken)
	return nil
}

// checkRoles memeriksa setiap permission role terhadap katalog solution (ResolvePermissions per item agar
// galat menunjuk path yang tepat).
func (a *applier) checkRoles(ctx context.Context) error {
	if len(a.b.Roles) == 0 {
		return nil
	}
	catalog, err := a.uc.deps.Permissions.ListBySolution(ctx, a.sol.ID)
	if err != nil {
		return err
	}
	scopeTypes, err := a.uc.deps.ScopeTypes.ListBySolution(ctx, a.sol.ID)
	if err != nil {
		return err
	}
	for i, r := range a.b.Roles {
		if !a.rolePermissionsPending(r) {
			continue // jalan ulang: permission tidak berubah sejak run sebelumnya, atau role sudah dihapus
		}
		for j, p := range r.Permissions {
			path := index(index("roles", i)+".permissions", j)
			if code, ok := permissionProblem(p, catalog, scopeTypes); !ok {
				a.add(path, code)
			}
		}
	}
	return nil
}

func permissionProblem(p vo.RolePermission, catalog []*permentity.Permission, scopeTypes []*permentity.ScopeType) (constant.FieldCode, bool) {
	_, err := roleservice.ResolvePermissions([]roleentity.PermissionInput{{Code: p.Code, ScopeType: p.ScopeType}}, catalog, scopeTypes, nil)
	if err == nil {
		return "", true
	}
	switch {
	case isDomainCode(err, roleconstant.CodeRolePermissionUnknown):
		return constant.PermissionUnknown, false
	case isDomainCode(err, roleconstant.CodeRolePermissionDeprecated):
		return constant.PermissionDeprecated, false
	default:
		return constant.ScopeNotAllowed, false
	}
}

// checkAssignments menyelesaikan role sistem/global (system_code) milik solution ini.
func (a *applier) checkAssignments(ctx context.Context) error {
	found := map[string]string{}
	for i, as := range a.b.Assignments {
		code := as.Role.SystemCode
		if code == "" {
			continue
		}
		if id, ok := found[code]; ok {
			a.systemRoles[i] = id
			continue
		}
		r, err := a.uc.deps.Roles.FindGlobalByCode(ctx, a.sol.ID, code)
		if err != nil {
			if !isDomainCode(err, roleconstant.CodeRoleNotFound) {
				return err
			}
			a.add(index("assignments", i)+".role.system_code", constant.RoleForeign)
			continue
		}
		found[code] = r.ID
		a.systemRoles[i] = r.ID
	}
	return nil
}

// checkUsers mencocokkan identifier bundle dengan akun platform (satu query). Satu user bundle yang cocok
// dengan dua akun, atau dua user bundle yang cocok dengan akun yang sama, ditolak.
// Jalan ulang: user yang sudah dipetakan tidak dicocokkan ulang, dan akunnya tidak boleh diklaim user
// bundle lain.
func (a *applier) checkUsers(ctx context.Context) error {
	ids := a.ids
	var emails, phones, usernames []string
	for i, u := range a.b.Users {
		if a.mapped(entity.EntityUser, u.Ref) != nil {
			continue
		}
		emails = appendNonEmpty(emails, ids[i].Email.Value())
		phones = appendNonEmpty(phones, ids[i].Phone.Value())
		usernames = appendNonEmpty(usernames, ids[i].Username.Value())
	}
	var existing []*userentity.User
	if len(emails)+len(phones)+len(usernames) > 0 {
		var err error
		if existing, err = a.uc.deps.Users.FindByIdentifiers(ctx, emails, phones, usernames); err != nil {
			return err
		}
	}
	a.accounts = make([]*userentity.User, len(a.b.Users))
	claimed := map[string]bool{}
	for _, r := range a.owned[entity.EntityUser] {
		claimed[r.PlatformID] = true
	}
	for i, u := range a.b.Users {
		if a.mapped(entity.EntityUser, u.Ref) != nil {
			continue
		}
		var match *userentity.User
		conflict := false
		for _, acc := range existing {
			if !sharesIdentifier(ids[i], acc.Identifiers) {
				continue
			}
			if match != nil && match.ID != acc.ID {
				conflict = true
			}
			match = acc
		}
		switch {
		case conflict:
			a.add(index("users", i), constant.IdentifierAccountConflict)
		case match == nil:
		case claimed[match.ID]:
			a.add(index("users", i), constant.IdentifierDuplicate)
		default:
			claimed[match.ID] = true
			a.accounts[i] = match
		}
	}

	if err := a.checkReleased(ctx); err != nil {
		return err
	}

	// Minimal satu owner berakhir active: akun yang sudah ada masuk sebagai invited kecuali activate.
	// Merge: owner tidak dipakai (company tujuan sudah punya admin).
	if a.merging() {
		return nil
	}
	activeOwner := false
	byRef := map[string]int{}
	for i, u := range a.b.Users {
		byRef[u.Ref] = i
	}
	for _, ref := range a.b.Owners {
		if i, ok := byRef[ref]; ok && a.memberStatus(i) == orgvo.MemberStatusActive {
			activeOwner = true
		}
	}
	if !activeOwner {
		a.add("owners", constant.OwnerNotActive)
	}
	return nil
}

// memberStatus — status keanggotaan akhir user ke-i ("" = akun yang ada tidak dijadikan member).
func (a *applier) memberStatus(i int) orgvo.MemberStatus {
	want := orgvo.MemberStatus(a.b.Users[i].MemberStatus)
	existing := a.existingAccount(i)
	if !existing || a.b.ExistingAccounts == vo.ExistingAccountsActivate {
		if existing && want == orgvo.MemberStatusInactive {
			return ""
		}
		return want
	}
	if want == orgvo.MemberStatusInactive {
		return ""
	}
	return orgvo.MemberStatusInvited
}

// checkSubscription — langganan wajib untuk solution ber-access_mode subscription; plan dan siklus harus
// aktif. Plan ditahan FOR SHARE sampai transaksi selesai.
func (a *applier) checkSubscription(ctx context.Context) error {
	limited, err := a.uc.deps.SolutionBranches.Limited(ctx, a.sol.ID)
	if err != nil {
		return err
	}
	a.limited = limited
	if a.b.ActiveBranches != nil && !limited {
		a.warn("active_branches", constant.WarnFieldIgnored)
	}
	if a.imp != nil && a.subscriptionKept() {
		return nil
	}
	s := a.b.Subscription
	if s == nil {
		if a.imp != nil || a.merging() {
			return nil // jalan ulang / merge: langganan dikelola platform
		}
		if a.sol.RequiresSubscription() {
			a.add("subscription", constant.SubscriptionRequired)
		}
		return nil
	}
	p, err := a.uc.deps.Plans.FindByCodeForShare(ctx, a.sol.ID, s.PlanCode)
	if err != nil {
		if !isDomainCode(err, planconstant.CodePlanNotFound) {
			return err
		}
		a.add("subscription.plan_code", constant.PlanUnknown)
		return nil
	}
	if !p.IsActive {
		a.add("subscription.plan_code", constant.PlanUnknown)
		return nil
	}
	if _, ok := p.ActiveCycle(s.Cycle); !ok {
		a.add("subscription.cycle", constant.CycleUnknown)
		return nil
	}
	a.planID = p.ID
	return nil
}

// ── Penulisan ───────────────────────────────────────────────────────────────

func (a *applier) write(ctx context.Context) (*dto.ImportResponse, error) {
	c, err := orgentity.NewCompany(a.b.Company.Name, a.slug, a.now)
	if err != nil {
		return nil, a.fail("company", err)
	}
	if err := c.SetTimezone(a.b.Company.Timezone, a.now); err != nil {
		return nil, a.fail("company.timezone", err)
	}
	a.company = c
	imp, err := entity.NewImport(entity.NewImportParams{
		SolutionID: a.sol.ID, CompanyID: c.ID, Bundle: a.b, BundleHash: a.hash, Actor: a.who,
	}, a.now)
	if err != nil {
		return nil, err
	}
	a.importID = imp.ID
	// Semua event yang ditulis sesudah ini membawa origin "import" dan import_id (K12).
	ctx = port.WithEventOrigin(ctx, port.EventOrigin{Origin: port.EventOriginImport, ImportID: imp.ID})

	if err := a.uc.deps.Org.CreateCompany(ctx, c); err != nil {
		return nil, a.fail("company", err)
	}
	if err := a.uc.deps.Imports.Save(ctx, imp); err != nil {
		return nil, err
	}
	a.plan(planCompany, planned(a.b.Company.Ref, actionCreate, c.ID))
	a.ref(entity.EntityCompany, a.b.Company.Ref, c.ID, companyIdentity(a.b.Company.Ref), map[string]string{
		"name": vo.ValueHash(c.Name), "slug": vo.ValueHash(c.Slug.Value()), "timezone": optionalHash(c.Timezone),
		"subscription": subscriptionHash(a.b.Subscription),
	})

	for _, step := range []func(context.Context) error{
		a.writeBranches, a.writeRoles, a.writeUsers, a.writeOwners, a.writeSubscription, a.writeAssignments,
	} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}

	return a.finish(ctx, imp, true)
}

func (a *applier) writeBranches(ctx context.Context) error {
	for i, br := range a.b.Branches {
		path := index("branches", i)
		if r := a.mapped(entity.EntityBranch, br.Ref); r != nil {
			if err := a.updateBranch(ctx, path, br, r); err != nil {
				return err
			}
			continue
		}
		if b := a.matchedBranches[br.Ref]; b != nil {
			a.linkBranch(path, br, b)
			continue
		}
		b, err := orgentity.NewBranch(a.company.ID, orgentity.OrgUnitParams{Name: br.Name, Code: br.Code, Status: br.Status}, a.now)
		if err != nil {
			return a.fail(path, err)
		}
		if err := b.SetTimezone(br.Timezone, a.now); err != nil {
			return a.fail(path+".timezone", err)
		}
		if err := a.uc.deps.Org.CreateBranch(ctx, b); err != nil {
			return a.fail(path, err)
		}
		a.branches[br.Ref] = b.ID
		a.counts["branches"]["created"]++
		a.plan(planBranches, planned(br.Ref, actionCreate, b.ID))
		a.ref(entity.EntityBranch, br.Ref, b.ID, branchIdentity(br.Code), map[string]string{
			"name": vo.ValueHash(b.Name), "status": vo.ValueHash(b.Status.String()), "timezone": optionalHash(b.Timezone),
		})
	}
	return nil
}

func (a *applier) writeRoles(ctx context.Context) error {
	for i, r := range a.b.Roles {
		if m := a.mapped(entity.EntityRole, r.Ref); m != nil {
			if err := a.updateRole(ctx, index("roles", i), r, m); err != nil {
				return err
			}
			continue
		}
		perms := make([]roleentity.PermissionInput, 0, len(r.Permissions))
		for _, p := range r.Permissions {
			perms = append(perms, roleentity.PermissionInput{Code: p.Code, ScopeType: p.ScopeType})
		}
		companyID := a.company.ID
		role, err := a.uc.deps.RoleWriter.CreateCompanyRoleForImport(ctx, roleentity.NewRoleParams{
			SolutionID: a.sol.ID, CompanyID: &companyID, Code: r.Code, Name: r.Name, Description: r.Description,
		}, perms)
		if err != nil {
			return a.fail(index("roles", i), err)
		}
		a.roles[r.Ref] = role.ID
		a.counts["roles"]["created"]++
		a.plan(planRoles, planned(r.Ref, actionCreate, role.ID))
		a.ref(entity.EntityRole, r.Ref, role.ID, roleIdentity(r.Code), map[string]string{
			"name": vo.ValueHash(role.Name), "description": optionalHash(role.Description), "permissions": permissionsHash(r.Permissions),
		})
	}
	return nil
}

func (a *applier) writeUsers(ctx context.Context) error {
	if len(a.releasedRefs) > 0 {
		if err := a.uc.deps.Refs.Delete(ctx, a.sol.ID, a.b.Source.Instance, entity.EntityUser, a.releasedRefs); err != nil {
			return err
		}
	}
	for i, u := range a.b.Users {
		path := index("users", i)
		status := a.memberStatus(i)
		a.status[u.Ref] = status
		if r := a.mapped(entity.EntityUser, u.Ref); r != nil {
			if err := a.updateUser(ctx, path, u, r, status); err != nil {
				return err
			}
			continue
		}
		if acc := a.reclaimedAccount(i); acc != nil {
			if err := a.reclaim(ctx, i, acc, status); err != nil {
				return err
			}
			continue
		}
		if acc := a.accounts[i]; acc != nil {
			member, err := a.existingMember(ctx, acc.ID)
			if err != nil {
				return err
			}
			if member != nil {
				// Merge: sudah member company tujuan; ditautkan tanpa mengubah keanggotaannya.
				a.users[u.Ref] = acc.ID
				a.counts["users"]["linked"]++
				e := planned(u.Ref, actionLinkExisting, acc.ID)
				e.MemberStatus = memberStatusPtr(member.Status.String())
				a.plan(planUsers, e)
				a.ref(entity.EntityUser, u.Ref, acc.ID, identityHash(a.ids[i]), nil)
				a.refs[len(a.refs)-1].Origin = entity.OriginMatched
				continue
			}
			if err := a.linkAccount(ctx, path, acc, status); err != nil {
				return err
			}
			a.users[u.Ref] = acc.ID
			a.counts["users"]["linked"]++
			e := planned(u.Ref, actionLinkExisting, acc.ID)
			e.MemberStatus = memberStatusPtr(string(status))
			a.plan(planUsers, e)
			a.ref(entity.EntityUser, u.Ref, acc.ID, identityHash(a.ids[i]), map[string]string{
				"member_status": memberHash(status),
			})
			a.refs[len(a.refs)-1].Origin = entity.OriginMatched
			continue
		}
		created, err := a.createAccount(ctx, path, a.ids[i], u, status)
		if err != nil {
			return err
		}
		a.users[u.Ref] = created.ID
		a.counts["users"]["created"]++
		e := planned(u.Ref, actionCreate, created.ID)
		e.MemberStatus = memberStatusPtr(string(status))
		a.plan(planUsers, e)
		a.ref(entity.EntityUser, u.Ref, created.ID, identityHash(a.ids[i]), map[string]string{
			"name": vo.ValueHash(created.Name), "member_status": memberHash(status),
		})
	}
	return nil
}

// linkAccount menautkan akun yang sudah ada tanpa mengubahnya (K9): invited (harus menerima undangan),
// atau status bundle bila existing_accounts = activate (platform admin).
func (a *applier) linkAccount(ctx context.Context, path string, acc *userentity.User, status orgvo.MemberStatus) error {
	if status == "" {
		return nil
	}
	if status == orgvo.MemberStatusInvited && a.b.ExistingAccounts != vo.ExistingAccountsActivate {
		a.warn(path, constant.WarnUserExistingInvited)
	}
	m, err := a.newMember(acc.ID, status)
	if err != nil {
		return a.fail(path+".member_status", err)
	}
	if err := a.uc.deps.Org.AddMember(ctx, m); err != nil {
		return a.fail(path, err)
	}
	return nil
}

// createAccount membuat akun baru dengan hash password dari bundle (atau tanpa password).
func (a *applier) createAccount(ctx context.Context, path string, ids userentity.Identifiers, u vo.User, status orgvo.MemberStatus) (*userentity.User, error) {
	var hash *string
	if u.Password != nil {
		h := u.Password.Hash
		hash = &h
	}
	created, err := userentity.NewUser(userentity.NewUserParams{Identifiers: ids, Name: u.Name, PasswordHash: hash}, a.now)
	if err != nil {
		return nil, a.fail(path, err)
	}
	m, err := a.newMember(created.ID, status)
	if err != nil {
		return nil, a.fail(path+".member_status", err)
	}
	m.CreatedAccount = status != orgvo.MemberStatusInactive
	if err := a.uc.deps.Org.CreateAccountMember(ctx, created, m); err != nil {
		return nil, a.fail(path, err)
	}
	return created, nil
}

// newMember — keanggotaan dengan status akhir; suspended / inactive lewat transisi dari active.
func (a *applier) newMember(userID string, status orgvo.MemberStatus) (*orgentity.CompanyMember, error) {
	initial := status
	if status != orgvo.MemberStatusActive && status != orgvo.MemberStatusInvited {
		initial = orgvo.MemberStatusActive
	}
	m, err := orgentity.NewCompanyMember(a.company.ID, userID, string(initial), a.now)
	if err != nil {
		return nil, err
	}
	if initial != status {
		if _, err := m.ChangeStatus(string(status), false); err != nil {
			return nil, err
		}
	}
	if m.IsInvited() {
		if err := m.Invite(inviterOf(a.actor), a.uc.deps.InvitationTTL, a.now); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// writeOwners memberi company_admin (beserta role turunannya) ke setiap owner. Dijalankan sebelum
// langganan agar role grant_to_company_admin solution ini ikut diberikan saat langganan dibuat.
func (a *applier) writeOwners(ctx context.Context) error {
	for i, ref := range a.b.Owners {
		if err := a.uc.deps.CompanyAdmin.GrantCompanyAdmin(ctx, a.company.ID, a.users[ref], a.now); err != nil {
			return a.fail(index("owners", i), err)
		}
	}
	return nil
}

func (a *applier) writeSubscription(ctx context.Context) error {
	s := a.b.Subscription
	if s == nil && !a.skipSubscription {
		a.planSubscription(actionNone, "")
	}
	if s != nil && !a.skipSubscription {
		_, err := a.uc.deps.Subscriptions.CreateForImport(ctx, subscription.ImportSubscriptionParams{
			CompanyID: a.company.ID, PlanID: a.planID, Cycle: s.Cycle, Status: s.Status, PeriodStart: s.CurrentPeriodStart,
			PeriodEnd: s.CurrentPeriodEnd, TrialEndsAt: s.TrialEndsAt, FillBranches: a.b.ActiveBranches == nil,
		}, a.now)
		switch {
		case err == nil:
			a.subscriptionCreated()
			a.planSubscription(actionCreate, s.PlanCode)
		case a.imp != nil && isDomainCode(err, subconstant.CodeSubscriptionAlreadyLive):
			// Jalan ulang: company sudah berlangganan lewat platform sesudah run pertama.
			a.warn("subscription", constant.WarnPlatformChangedKept)
			a.planSubscription(actionKeepPlatform, s.PlanCode)
		default:
			return a.fail("subscription", err)
		}
	}
	if a.b.ActiveBranches == nil || !a.limited {
		return nil
	}
	for i, ref := range a.b.ActiveBranches {
		if a.goneBranches[ref] {
			a.warn(index("active_branches", i), constant.RefPlatformGone)
			continue
		}
		if err := a.uc.deps.SolutionBranches.Activate(ctx, a.company.ID, a.sol.ID, a.branches[ref], nil); err != nil {
			return a.fail(index("active_branches", i), err)
		}
	}
	return nil
}

func (a *applier) writeAssignments(ctx context.Context) error {
	// Jalan ulang: penugasan milik impor yang hilang dari bundle dicabut lebih dulu (kursi kembali).
	if err := a.revokeMissingAssignments(ctx); err != nil {
		return err
	}
	st := authz.NewImportAssignState()
	for i, as := range a.b.Assignments {
		path := index("assignments", i)
		if r := a.mapped(entity.EntityAssignment, as.AssignmentRef()); r != nil {
			a.counts["assignments"]["unchanged"]++
			a.plan(planAssignments, planned(r.ExternalRef, actionUnchanged, r.PlatformID))
			continue
		}
		roleID := a.roles[as.Role.Ref]
		if as.Role.SystemCode != "" {
			roleID = a.systemRoles[i]
		}
		values, labels := map[string]string{}, map[string]string{}
		for scope, v := range as.ScopeValues {
			if scope == vo.ScopeBranch {
				values[scope] = a.branches[v.Ref]
				continue
			}
			values[scope] = v.Value
			if v.Label != nil {
				labels[scope] = *v.Label
			}
		}
		id, created, err := a.uc.deps.Assigner.AssignForImport(ctx, st, a.actor, a.company.ID, a.users[as.UserRef], roleID, values, labels)
		if err != nil {
			return a.fail(path, err)
		}
		ref := as.AssignmentRef()
		if !created {
			a.plan(planAssignments, planned(ref, actionExists, ""))
			continue // sudah ada (role turunan company_admin owner): bukan milik impor
		}
		a.counts["assignments"]["created"]++
		a.plan(planAssignments, planned(ref, actionCreate, id))
		a.ref(entity.EntityAssignment, ref, id, assignmentIdentity(ref), nil)
	}
	return nil
}

func (a *applier) ref(t entity.EntityType, ref, platformID, identity string, hashes map[string]string) {
	a.refs = append(a.refs, &entity.ExternalRef{
		SolutionID: a.sol.ID, SourceInstance: a.b.Source.Instance, EntityType: t, ExternalRef: ref, PlatformID: platformID,
		Origin: entity.OriginCreated, IdentityHash: identity, AppliedHashes: hashes, ImportID: a.importID, UpdatedAt: a.now,
	})
}

// fail memetakan galat penulisan ke galat per path bila dikenal; selain itu galat apa adanya (500).
func (a *applier) fail(path string, err error) error {
	if code, sub, ok := fieldCodeOf(err); ok {
		return invalid(vo.FieldErrors{{Path: joinPath(path, sub), Code: code}})
	}
	return err
}
