package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/service"
	"platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/testhelper"
)

type fakeMembers map[string]*entity.CompanyMember

func (f fakeMembers) Save(context.Context, *entity.CompanyMember) error { return nil }
func (f fakeMembers) Find(_ context.Context, companyID, userID string) (*entity.CompanyMember, error) {
	if m, ok := f[companyID+"/"+userID]; ok {
		return m, nil
	}
	return nil, domainerr.New(constant.CodeMemberNotFound)
}

func (f fakeMembers) FindForUpdate(ctx context.Context, companyID, userID string) (*entity.CompanyMember, error) {
	return f.Find(ctx, companyID, userID)
}
func (f fakeMembers) HasOtherMembership(context.Context, string, string) (bool, error) {
	return false, nil
}
func (f fakeMembers) HasActiveAccess(context.Context, string, string) (bool, error) {
	return false, nil
}

type fakeCompanies map[string]valueobject.CompanyStatus

func (f fakeCompanies) Lock(context.Context, string) error                        { return nil }
func (f fakeCompanies) Save(context.Context, *entity.Company) error               { return nil }
func (f fakeCompanies) SlugsWithPrefix(context.Context, string) ([]string, error) { return nil, nil }
func (f fakeCompanies) FindByID(_ context.Context, id string) (*entity.Company, error) {
	if s, ok := f[id]; ok {
		return &entity.Company{ID: id, Status: s}, nil
	}
	return nil, domainerr.New(constant.CodeCompanyNotFound)
}

type fakeGate map[string]bool

func (f fakeGate) Allowed(_ context.Context, companyID, solutionID string) (bool, error) {
	return f[companyID+"/"+solutionID], nil
}

func TestAccessPolicy(t *testing.T) {
	members := fakeMembers{
		"c1/active":   {CompanyID: "c1", UserID: "active", Status: valueobject.MemberStatusActive, JoinedAt: time.Now()},
		"c1/invited":  {CompanyID: "c1", UserID: "invited", Status: valueobject.MemberStatusInvited, JoinedAt: time.Now()},
		"c1/inactive": {CompanyID: "c1", UserID: "inactive", Status: valueobject.MemberStatusInactive, JoinedAt: time.Now()},
	}
	policy := service.NewAccessPolicy(members, fakeCompanies{"c1": valueobject.CompanyStatusActive}, fakeGate{"c1/sol-a": true})

	tests := []struct {
		name string
		a    service.Accessor
		want domainerr.Code // kosong = boleh
	}{
		{"platform admin tanpa cid", service.Accessor{UserID: "x", IsPlatformAdmin: true}, ""},
		{"member active dengan cid cocok", service.Accessor{UserID: "active", ActiveCompanyID: "c1"}, ""},
		{"cid kosong", service.Accessor{UserID: "active"}, constant.CodeCompanyNotSelected},
		{"cid company lain", service.Accessor{UserID: "active", ActiveCompanyID: "c2"}, constant.CodeCompanyAccessDenied},
		{"member invited", service.Accessor{UserID: "invited", ActiveCompanyID: "c1"}, constant.CodeCompanyAccessDenied},
		{"member inactive", service.Accessor{UserID: "inactive", ActiveCompanyID: "c1"}, constant.CodeCompanyAccessDenied},
		{"bukan member", service.Accessor{UserID: "stranger", ActiveCompanyID: "c1"}, constant.CodeCompanyAccessDenied},
		{"service, company subscribe solution", service.Accessor{ServiceSolutionID: "sol-a"}, ""},
		{"service, company tidak punya akses", service.Accessor{ServiceSolutionID: "sol-b"}, constant.CodeCompanyAccessDenied},
		{"service, gate dilewati", service.Accessor{ServiceSolutionID: "sol-b"}.WithoutGate(), ""},
		{"user tidak terpengaruh WithoutGate", service.Accessor{UserID: "stranger", ActiveCompanyID: "c1"}.WithoutGate(), constant.CodeCompanyAccessDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := policy.EnsureCanAccess(context.Background(), tt.a, "c1")
			if tt.want == "" {
				assert.NoError(t, err)
				return
			}
			testhelper.AssertDomainError(t, err, tt.want)
		})
	}
}

func TestAccessPolicy_CompanyNotActive(t *testing.T) {
	members := fakeMembers{"c1/active": {CompanyID: "c1", UserID: "active", Status: valueobject.MemberStatusActive}}
	for _, st := range []valueobject.CompanyStatus{valueobject.CompanyStatusSuspended, valueobject.CompanyStatusClosed} {
		policy := service.NewAccessPolicy(members, fakeCompanies{"c1": st}, fakeGate{"c1/sol": true})
		ensure := func(a service.Accessor) error { return policy.EnsureCanAccess(context.Background(), a, "c1") }

		testhelper.AssertDomainError(t, ensure(service.Accessor{UserID: "active", ActiveCompanyID: "c1"}), constant.CodeCompanyNotActive)
		testhelper.AssertDomainError(t, ensure(service.Accessor{UserID: "x", ActiveCompanyID: "c1"}), constant.CodeCompanyAccessDenied)
		assert.NoError(t, ensure(service.Accessor{UserID: "x", IsPlatformAdmin: true}))
		assert.NoError(t, ensure(service.Accessor{ServiceSolutionID: "sol"}))
	}
}
