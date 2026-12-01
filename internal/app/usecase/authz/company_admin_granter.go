package authz

import (
	"context"
	"slices"
	"time"

	"platform-service/internal/app/port"
	"platform-service/internal/domain/authz/constant"
	"platform-service/internal/domain/authz/entity"
	"platform-service/internal/domain/authz/event"
	authzrepo "platform-service/internal/domain/authz/repository"
	authzservice "platform-service/internal/domain/authz/service"
	domainerr "platform-service/internal/domain/errors"
	orgrepo "platform-service/internal/domain/organization/repository"
	roleconstant "platform-service/internal/domain/role/constant"
	roleentity "platform-service/internal/domain/role/entity"
	rolerepo "platform-service/internal/domain/role/repository"
	subservice "platform-service/internal/domain/subscription/service"
)

// CompanyAdminGranter memberi role sistem company_admin beserta role solution yang ditandai
// grant_to_company_admin. Dipakai bersama usecase organization, authz, dan role. Semua method
// dipanggil di dalam transaksi.
//
// Baris role company_admin menjadi kunci bersama: pemberian company_admin dan sync role sistem
// berjalan bergantian, sehingga tidak ada pemegang yang terlewat saat role baru ditandai.
type CompanyAdminGranter struct {
	roles       rolerepo.RoleRepository
	assignments authzrepo.RoleAssignmentRepository
	companies   orgrepo.CompanyRepository
	console     authzservice.ConsoleSolution
	gate        *subservice.Gate
	outbox      port.EventOutbox
}

func NewCompanyAdminGranter(roles rolerepo.RoleRepository, assignments authzrepo.RoleAssignmentRepository,
	companies orgrepo.CompanyRepository, console authzservice.ConsoleSolution, gate *subservice.Gate, outbox port.EventOutbox) *CompanyAdminGranter {
	return &CompanyAdminGranter{roles: roles, assignments: assignments, companies: companies, console: console, gate: gate, outbox: outbox}
}

// GrantCompanyAdmin memberi company_admin (scope company) ke user beserta role turunannya.
func (g *CompanyAdminGranter) GrantCompanyAdmin(ctx context.Context, companyID, userID string, now time.Time) error {
	r, err := g.companyAdminRole(ctx)
	if err != nil {
		return err
	}
	if err := g.roles.Lock(ctx, r.ID); err != nil {
		return err
	}
	if err := g.create(ctx, companyID, userID, r, now); err != nil {
		return err
	}
	return g.GrantLinkedRoles(ctx, companyID, userID, now)
}

// EnsureNotLast menolak bila user adalah company_admin aktif terakhir di company. Baris company
// dikunci, sehingga dua permintaan bersamaan (mis. dua admin saling mengeluarkan) tidak lolos.
func (g *CompanyAdminGranter) EnsureNotLast(ctx context.Context, companyID, userID string) error {
	r, err := g.companyAdminRole(ctx)
	if err != nil {
		if isDomainCode(err, roleconstant.CodeRoleNotFound) {
			return nil // seeder console belum dijalankan
		}
		return err
	}
	if err := g.companies.Lock(ctx, companyID); err != nil {
		return err
	}
	last, err := g.assignments.IsLastActiveHolder(ctx, r.ID, companyID, userID)
	if err != nil {
		return err
	}
	if last {
		return domainerr.New(constant.CodeLastCompanyAdmin)
	}
	return nil
}

// IsCompanyAdminRole — role adalah company_admin milik solution console.
func (g *CompanyAdminGranter) IsCompanyAdminRole(ctx context.Context, r *roleentity.Role) (bool, error) {
	if !r.IsSystem || r.Code.Value() != constant.CompanyAdminRoleCode {
		return false, nil
	}
	consoleID, err := g.console.ConsoleSolutionID(ctx)
	if err != nil {
		return false, err
	}
	return r.SolutionID == consoleID, nil
}

// GrantLinkedRoles memberi role bertanda grant_to_company_admin dari semua solution active.
// Pemanggil sudah mengunci role company_admin.
//
// Solution yang tidak boleh dipakai company dilewati; role-nya menyusul saat company berlangganan
// (GrantForSubscription) atau solution menjadi open (BackfillSolution).
func (g *CompanyAdminGranter) GrantLinkedRoles(ctx context.Context, companyID, userID string, now time.Time) error {
	roles, err := g.roles.ListCompanyAdminGrants(ctx)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(roles))
	for _, r := range roles {
		ids = append(ids, r.SolutionID)
	}
	blocked, err := g.gate.Blocked(ctx, []string{companyID}, ids)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if slices.ContainsFunc(blocked, func(b subservice.BlockedPair) bool { return b.SolutionID == r.SolutionID }) {
			continue
		}
		if err := g.create(ctx, companyID, userID, r, now); err != nil {
			return err
		}
	}
	return nil
}

// LockCompanyAdminRole mengunci role company_admin. false bila role belum dipasang (seeder
// console belum dijalankan), sehingga belum ada pemegangnya.
func (g *CompanyAdminGranter) LockCompanyAdminRole(ctx context.Context) (bool, error) {
	r, err := g.companyAdminRole(ctx)
	if err == nil {
		err = g.roles.Lock(ctx, r.ID)
	}
	if err != nil {
		if isDomainCode(err, roleconstant.CodeRoleNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Backfill memberi role ke semua pemegang company_admin. Pemanggil sudah mengunci company_admin.
func (g *CompanyAdminGranter) Backfill(ctx context.Context, r *roleentity.Role, now time.Time) (int, error) {
	admin, err := g.companyAdminRole(ctx)
	if err != nil {
		return 0, err
	}
	holders, err := g.assignments.ListHolders(ctx, admin.ID)
	if err != nil {
		return 0, err
	}
	companyIDs := make([]string, 0, len(holders))
	for _, h := range holders {
		companyIDs = append(companyIDs, h.CompanyID)
	}
	allowed, err := g.gate.AllowedCompanies(ctx, companyIDs, r.SolutionID)
	if err != nil {
		return 0, err
	}
	granted := 0
	for _, h := range holders {
		if !allowed[h.CompanyID] {
			continue
		}
		if err := g.create(ctx, h.CompanyID, h.UserID, r, now); err != nil {
			return 0, err
		}
		granted++
	}
	return granted, nil
}

// BackfillSolution menjalankan Backfill untuk semua role bertanda grant_to_company_admin milik solution.
// Dipanggil saat solution menjadi open, setelah LockCompanyAdminRole.
func (g *CompanyAdminGranter) BackfillSolution(ctx context.Context, solutionID string, now time.Time) error {
	roles, err := g.roles.ListCompanyAdminGrants(ctx)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r.SolutionID != solutionID {
			continue
		}
		if _, err := g.Backfill(ctx, r, now); err != nil {
			return err
		}
	}
	return nil
}

// GrantForSubscription memberi role bertanda grant_to_company_admin milik solution ke semua pemegang
// company_admin di company. Dipanggil saat langganan dibuat, di dalam transaksinya, setelah
// LockCompanyAdminRole.
func (g *CompanyAdminGranter) GrantForSubscription(ctx context.Context, companyID, solutionID string, now time.Time) error {
	admin, err := g.companyAdminRole(ctx)
	if err != nil {
		if isDomainCode(err, roleconstant.CodeRoleNotFound) {
			return nil // seeder console belum dijalankan
		}
		return err
	}
	roles, err := g.roles.ListCompanyAdminGrants(ctx)
	if err != nil {
		return err
	}
	holders, err := g.assignments.ListHolders(ctx, admin.ID)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if r.SolutionID != solutionID {
			continue
		}
		for _, h := range holders {
			if h.CompanyID != companyID {
				continue
			}
			if err := g.create(ctx, h.CompanyID, h.UserID, r, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *CompanyAdminGranter) companyAdminRole(ctx context.Context) (*roleentity.Role, error) {
	consoleID, err := g.console.ConsoleSolutionID(ctx)
	if err != nil {
		return nil, err
	}
	return g.roles.FindGlobalByCode(ctx, consoleID, constant.CompanyAdminRoleCode)
}

// create — tanpa nilai scope (role hanya berisi permission ber-scope company). Sudah ada → dilewati.
func (g *CompanyAdminGranter) create(ctx context.Context, companyID, userID string, r *roleentity.Role, now time.Time) error {
	a := entity.NewRoleAssignment(companyID, userID, r.ID, nil, nil, now)
	created, err := g.assignments.CreateIfAbsent(ctx, a)
	if err != nil || !created {
		return err
	}
	a.Role = entity.AssignedRole{SolutionID: r.SolutionID, Code: r.Code.Value()}
	return g.outbox.Append(ctx, assignmentEvent(event.TypeRoleAssignmentCreated, a, now))
}

func assignmentEvent(eventType string, a *entity.RoleAssignment, now time.Time) port.OutboxEvent {
	return port.OutboxEvent{
		EventType:  eventType,
		CompanyID:  &a.CompanyID,
		SolutionID: &a.Role.SolutionID,
		Payload: event.RoleAssignmentPayload{
			ID: a.ID, CompanyID: a.CompanyID, UserID: a.UserID, RoleID: a.RoleID, RoleCode: a.Role.Code,
			SolutionID: a.Role.SolutionID, ScopeValues: a.Scopes, ScopeLabels: a.Labels, CreatedAt: a.CreatedAt,
		},
		OccurredAt: now,
	}
}
