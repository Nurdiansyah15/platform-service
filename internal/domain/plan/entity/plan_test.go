package entity_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/domain/plan/constant"
	"platform-service/internal/domain/plan/entity"
	pricingconstant "platform-service/internal/domain/pricing/constant"
	"platform-service/internal/testhelper"
)

func TestNewPlan_Defaults(t *testing.T) {
	p, err := entity.NewPlan(entity.NewPlanParams{SolutionID: "s", Code: " Pro ", Name: " Pro "}, time.Now())
	require.NoError(t, err)
	assert.Equal(t, "pro", p.Code.Value())
	require.Len(t, p.Cycles, 1)
	assert.Equal(t, "0.00", p.Cycles[0].Price.String())
	assert.Equal(t, "IDR", p.Currency.String())
	assert.Equal(t, "monthly", p.Cycles[0].Code)
	assert.True(t, p.IsActive)
}

func TestNewPlan_Invalid(t *testing.T) {
	_, err := entity.NewPlan(entity.NewPlanParams{Code: "pro plan", Name: "X"}, time.Now())
	testhelper.AssertDomainError(t, err, constant.CodePlanCodeInvalid)
	_, err = entity.NewPlan(entity.NewPlanParams{Code: "pro", Name: ""}, time.Now())
	testhelper.AssertDomainError(t, err, constant.CodePlanNameInvalid)
	_, err = entity.NewPlan(entity.NewPlanParams{Code: "pro", Name: "X", Cycles: []entity.CycleParams{{Code: "monthly", Months: 1, Price: "-1"}}}, time.Now())
	testhelper.AssertDomainError(t, err, pricingconstant.CodePriceInvalid)
	_, err = entity.NewPlan(entity.NewPlanParams{Code: "pro", Name: "X", Cycles: []entity.CycleParams{{Code: "weekly", Months: 0}}}, time.Now())
	testhelper.AssertDomainError(t, err, constant.CodeCycleMonthsInvalid)
}

func TestPlan_Edit_Cycles(t *testing.T) {
	p, err := entity.NewPlan(entity.NewPlanParams{Code: "pro", Name: "Pro", Cycles: []entity.CycleParams{
		{Code: "monthly", Months: 1, Price: "10"}, {Code: "yearly", Months: 12, Price: "100"},
	}}, time.Now())
	require.NoError(t, err)
	monthlyID := p.Cycles[0].ID

	require.NoError(t, p.Edit(entity.EditPlanParams{Cycles: []entity.CycleParams{
		{Code: "quarterly", Months: 3, Price: "28"}, {Code: "monthly", Months: 1, Price: "12"},
	}}, time.Now()))
	require.Len(t, p.Cycles, 3)
	assert.Equal(t, monthlyID, p.Cycles[0].ID, "siklus yang ada dipertahankan")
	assert.Equal(t, "12.00", p.Cycles[0].Price.String())
	assert.False(t, p.Cycles[2].IsActive, "siklus yang tidak disebut dinonaktifkan")
	assert.Equal(t, "100.00", p.Cycles[2].Price.String())

	c, ok := p.ActiveCycle("")
	assert.True(t, ok)
	assert.Equal(t, "monthly", c.Code)
	_, ok = p.ActiveCycle("yearly")
	assert.False(t, ok)

	testhelper.AssertDomainError(t, p.Edit(entity.EditPlanParams{Cycles: []entity.CycleParams{{Code: "monthly", Months: 2}}}, time.Now()),
		constant.CodeCycleMonthsImmutable)
}

func TestPlan_Edit_DefaultAndUnit(t *testing.T) {
	unit, active, inactive := "benefit", true, false
	perUnit, flat := "per_unit", "flat"
	p, err := entity.NewPlan(entity.NewPlanParams{Code: "pro", Name: "Pro", IsDefault: true, PriceModel: perUnit, UnitBenefitID: &unit}, time.Now())
	require.NoError(t, err)
	testhelper.AssertDomainError(t, p.Archive(time.Now()), constant.CodePlanIsDefault)

	require.NoError(t, p.Edit(entity.EditPlanParams{PriceModel: &flat}, time.Now()))
	assert.Nil(t, p.UnitBenefitID, "meninggalkan per_unit melepas benefit unit")

	copyOf := *p
	testhelper.AssertDomainError(t, copyOf.Edit(entity.EditPlanParams{IsActive: &inactive}, time.Now()), constant.CodePlanIsDefault)
	require.NoError(t, p.Edit(entity.EditPlanParams{IsActive: &inactive, IsDefault: &inactive}, time.Now()))
	testhelper.AssertDomainError(t, p.Edit(entity.EditPlanParams{IsDefault: &active}, time.Now()), constant.CodePlanDefaultInactive)
}
