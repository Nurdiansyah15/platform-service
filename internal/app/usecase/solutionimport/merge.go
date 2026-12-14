package solutionimport

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgentity "platform-service/internal/domain/organization/entity"
	orgservice "platform-service/internal/domain/organization/service"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
)

// Mode merge (docs/domain/solution-import.md#mode-merge): data solution masuk ke company platform yang
// sudah ada. Cabang dicocokkan lewat code, user lewat identifier; yang cocok ditautkan tanpa diubah.
// Company tidak diubah dan owner tidak diberi company_admin (company sudah punya admin sendiri).

func (a *applier) merging() bool { return a.b.Mode == vo.ModeMerge }

// loadTarget mengunci company tujuan lalu memeriksa company active dan boleh diakses pelaku (token
// service: AccessPolicy, termasuk gate langganan solution). Semua penolakan memakai satu kode.
func (a *applier) loadTarget(ctx context.Context, id string) error {
	c, err := a.uc.deps.Org.LockCompany(ctx, id)
	switch {
	case isDomainCode(err, orgconstant.CodeCompanyNotFound):
		a.add("target_company_id", constant.TargetCompanyUnavailable)
		return nil
	case err != nil:
		return err
	}
	ok, err := a.canAccess(ctx, c.ID)
	if err != nil {
		return err
	}
	if !ok || !c.IsActive() {
		a.add("target_company_id", constant.TargetCompanyUnavailable)
		return nil
	}
	a.company = c
	a.warn("company", constant.WarnFieldIgnored)
	a.warn("owners", constant.WarnFieldIgnored)
	return nil
}

func (a *applier) canAccess(ctx context.Context, companyID string) (bool, error) {
	accessor := orgservice.Accessor{IsPlatformAdmin: isPlatformAdmin(a.actor)}
	if a.actor.IsService() {
		accessor.ServiceSolutionID = a.sol.ID
	}
	err := a.uc.deps.Access.EnsureCanAccess(ctx, accessor, companyID)
	switch {
	case err == nil:
		return true, nil
	case isDomainCode(err, orgconstant.CodeCompanyAccessDenied), isDomainCode(err, orgconstant.CodeCompanyNotActive):
		return false, nil
	default:
		return false, err
	}
}

// checkMergeTarget — jalan ulang impor merge: bundle tetap menunjuk company yang sama dan pelaku masih
// boleh mengaksesnya. Mode tidak boleh berganti antar-run.
func (a *applier) checkMergeTarget(ctx context.Context) error {
	if a.imp == nil || a.company == nil {
		return nil
	}
	if a.b.Mode != a.imp.Mode {
		a.add("mode", constant.FieldInvalid)
		return nil
	}
	if !a.merging() {
		return nil
	}
	if a.b.TargetCompanyID == nil || *a.b.TargetCompanyID != a.imp.CompanyID {
		a.add("target_company_id", constant.FieldInvalid)
		return nil
	}
	ok, err := a.canAccess(ctx, a.company.ID)
	if err != nil {
		return err
	}
	if !ok {
		a.add("target_company_id", constant.TargetCompanyUnavailable)
		return nil
	}
	a.warn("company", constant.WarnFieldIgnored)
	a.warn("owners", constant.WarnFieldIgnored)
	return nil
}

// checkMergeBranches mencocokkan cabang bundle yang belum dipetakan dengan cabang company lewat code.
func (a *applier) checkMergeBranches(ctx context.Context) error {
	if !a.merging() || a.company == nil {
		return nil
	}
	var codes []string
	for _, br := range a.b.Branches {
		if a.mapped(entity.EntityBranch, br.Ref) == nil {
			codes = append(codes, br.Code)
		}
	}
	found, err := a.uc.deps.Org.BranchesByCode(ctx, a.company.ID, codes)
	if err != nil {
		return err
	}
	for _, br := range a.b.Branches {
		if b, ok := found[br.Code]; ok && a.mapped(entity.EntityBranch, br.Ref) == nil {
			a.matchedBranches[br.Ref] = b
		}
	}
	return nil
}

// writeMerge — run pertama mode merge: company yang ada ditautkan, bukan dibuat.
func (a *applier) writeMerge(ctx context.Context) (*dto.ImportResponse, error) {
	c := a.company
	imp, err := entity.NewImport(entity.NewImportParams{
		SolutionID: a.sol.ID, CompanyID: c.ID, Bundle: a.b, BundleHash: a.hash, Actor: a.who,
	}, a.now)
	if err != nil {
		return nil, err
	}
	a.importID = imp.ID
	ctx = port.WithEventOrigin(ctx, port.EventOrigin{Origin: port.EventOriginImport, ImportID: imp.ID})
	// Impor live lain untuk company ini di solution yang sama → CodeImportCompanyTaken (409).
	if err := a.uc.deps.Imports.Save(ctx, imp); err != nil {
		return nil, err
	}
	a.plan(planCompany, planned(a.b.Company.Ref, actionLinkExisting, c.ID))
	a.ref(entity.EntityCompany, a.b.Company.Ref, c.ID, companyIdentity(a.b.Company.Ref), map[string]string{
		"subscription": subscriptionHash(a.b.Subscription),
	})
	a.refs[len(a.refs)-1].Origin = entity.OriginMatched

	for _, step := range []func(context.Context) error{
		a.writeBranches, a.writeRoles, a.writeUsers, a.writeSubscription, a.writeAssignments,
	} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	return a.finish(ctx, imp, true)
}

// linkBranch menautkan cabang company yang code-nya sama (tidak diubah; jalan ulang juga tidak
// mengubahnya karena tidak ada hash field).
func (a *applier) linkBranch(path string, br vo.Branch, b *orgentity.Branch) {
	a.branches[br.Ref] = b.ID
	a.counts["branches"]["matched"]++
	a.warn(path, constant.WarnBranchMatched)
	a.plan(planBranches, planned(br.Ref, actionLinkExisting, b.ID))
	a.ref(entity.EntityBranch, br.Ref, b.ID, branchIdentity(br.Code), nil)
	a.refs[len(a.refs)-1].Origin = entity.OriginMatched
}

// existingMember — merge: keanggotaan akun di company tujuan yang masih berlaku (bukan dikeluarkan).
// Keanggotaan seperti itu ditautkan tanpa diubah.
func (a *applier) existingMember(ctx context.Context, userID string) (*orgentity.CompanyMember, error) {
	if !a.merging() {
		return nil, nil
	}
	m, err := a.uc.deps.Org.MemberForUpdate(ctx, a.company.ID, userID)
	switch {
	case isDomainCode(err, orgconstant.CodeMemberNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case m.IsRemoved():
		return nil, nil // keanggotaan baru menimpa baris lama (upsert), seperti bergabung ulang
	}
	return m, nil
}
