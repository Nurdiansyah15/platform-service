package entity

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"platform-service/internal/domain/benefit/constant"
	"platform-service/internal/domain/benefit/valueobject"
	domainerr "platform-service/internal/domain/errors"
)

// UnlimitedValue — nilai benefit angka yang berarti tanpa batas (keputusan Fase 12).
// Nilai angka lain harus >= 0.
const UnlimitedValue = -1

// Benefit adalah fitur / limit yang bisa diberikan plan atau add-on (spec §2.4).
type Benefit struct {
	ID                  string
	SolutionID          string
	Code                valueobject.BenefitCode
	Name                string
	Description         *string
	ValueType           valueobject.ValueType
	AggregationStrategy valueobject.AggregationStrategy
	Unit                *string
	Metering            valueobject.Metering
	UsageReset          valueobject.UsageReset
	// UsageSource selain reported dihitung platform (hanya integer gauge).
	UsageSource valueobject.UsageSource
	// Enforcement — report (default) atau hard (hanya platform.branches: cabang aktif per solution).
	Enforcement valueobject.Enforcement
	Source      valueobject.Source
	Status      valueobject.Status
	// GroupName & SortOrder hanya untuk tampilan.
	GroupName *string
	SortOrder int
	CreatedAt time.Time
	UpdatedAt time.Time
}

type NewBenefitParams struct {
	SolutionID          string
	Code                string
	Name                string
	Description         *string
	ValueType           string
	AggregationStrategy string
	Unit                *string
	Metering            string // kosong → none
	UsageReset          string // kosong → never
	GroupName           *string
	SortOrder           int
	UsageSource         string // kosong → reported
	Enforcement         string // kosong → report
}

func NewBenefit(p NewBenefitParams, now time.Time) (*Benefit, error) {
	code, err := valueobject.NewBenefitCode(p.Code)
	if err != nil {
		return nil, err
	}
	valueType, err := valueobject.NewValueType(p.ValueType)
	if err != nil {
		return nil, err
	}
	metering, err := valueobject.NewMetering(p.Metering)
	if err != nil {
		return nil, err
	}
	// Pemakaian hanya bisa diukur terhadap limit angka.
	if metering != valueobject.MeteringNone && !valueType.IsNumeric() {
		return nil, domainerr.New(constant.CodeBenefitMeteringInvalid)
	}
	usageSource, err := valueobject.NewUsageSource(p.UsageSource)
	if err != nil {
		return nil, err
	}
	if usageSource.IsPlatform() && (valueType != valueobject.ValueTypeInteger || metering != valueobject.MeteringGauge) {
		return nil, domainerr.New(constant.CodeBenefitUsageSourceInvalid)
	}
	enforcement, err := valueobject.NewEnforcement(p.Enforcement, usageSource)
	if err != nil {
		return nil, err
	}
	now = now.UTC()
	b := &Benefit{
		UsageSource: usageSource,
		Enforcement: enforcement,
		ID:          uuid.NewString(),
		SolutionID:  p.SolutionID,
		Code:        code,
		ValueType:   valueType,
		Metering:    metering,
		Source:      valueobject.SourceManual,
		Status:      valueobject.StatusActive,
		Description: trimOptional(p.Description),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := b.setAttributes(attributes{
		name: p.Name, unit: p.Unit, aggregation: p.AggregationStrategy, reset: p.UsageReset, group: p.GroupName, sort: p.SortOrder,
	}); err != nil {
		return nil, err
	}
	return b, nil
}

// attributes adalah bagian benefit yang boleh berubah setelah dibuat.
type attributes struct {
	name, aggregation, reset string
	unit, group              *string
	sort                     int
}

func (b *Benefit) setAttributes(a attributes) error {
	name := strings.TrimSpace(a.name)
	if name == "" || utf8.RuneCountInString(name) > constant.NameMaxLength {
		return domainerr.New(constant.CodeBenefitNameInvalid)
	}
	unit := trimOptional(a.unit)
	if unit != nil && utf8.RuneCountInString(*unit) > constant.UnitMaxLength {
		return domainerr.New(constant.CodeBenefitUnitInvalid)
	}
	group := trimOptional(a.group)
	if group != nil && utf8.RuneCountInString(*group) > constant.GroupMaxLength {
		return domainerr.New(constant.CodeBenefitGroupInvalid)
	}
	aggregation, err := valueobject.NewAggregationStrategy(a.aggregation)
	if err != nil {
		return err
	}
	if !aggregation.SupportsValueType(b.ValueType) {
		return domainerr.New(constant.CodeBenefitAggregationInvalid)
	}
	reset, err := valueobject.NewUsageReset(a.reset)
	if err != nil {
		return err
	}
	// usage_reset hanya bermakna untuk counter; gauge tidak pernah di-reset (spec §2.4).
	if b.Metering != valueobject.MeteringCounter && reset != valueobject.UsageResetNever {
		return domainerr.New(constant.CodeBenefitUsageResetInvalid)
	}
	b.Name, b.Unit, b.GroupName, b.AggregationStrategy, b.UsageReset, b.SortOrder = name, unit, group, aggregation, reset, a.sort
	return nil
}

// EditBenefitParams — nil = tidak diubah. Description, Unit, GroupName "" mengosongkan.
type EditBenefitParams struct {
	Name                *string
	Description         *string
	AggregationStrategy *string
	Unit                *string
	UsageReset          *string
	GroupName           *string
	SortOrder           *int
	Status              *string
	Enforcement         *string
}

// Edit mengubah benefit manual. Code, value_type, metering, dan usage_source tidak dapat diubah karena dirujuk
// snapshot dan catatan usage. Bila gagal, b tidak boleh dipakai lagi oleh pemanggil.
func (b *Benefit) Edit(e EditBenefitParams, now time.Time) error {
	if b.Source != valueobject.SourceManual {
		return domainerr.New(constant.CodeBenefitSyncManaged)
	}
	a := attributes{name: b.Name, unit: b.Unit, aggregation: string(b.AggregationStrategy), reset: string(b.UsageReset), group: b.GroupName, sort: b.SortOrder}
	if e.Name != nil {
		a.name = *e.Name
	}
	if e.AggregationStrategy != nil {
		a.aggregation = *e.AggregationStrategy
	}
	if e.UsageReset != nil {
		a.reset = *e.UsageReset
	}
	if e.Unit != nil {
		a.unit = e.Unit
	}
	if e.GroupName != nil {
		a.group = e.GroupName
	}
	if e.SortOrder != nil {
		a.sort = *e.SortOrder
	}
	if err := b.setAttributes(a); err != nil {
		return err
	}
	if e.Description != nil {
		b.Description = trimOptional(e.Description)
	}
	if e.Enforcement != nil {
		enf, err := valueobject.NewEnforcement(*e.Enforcement, b.UsageSource)
		if err != nil {
			return err
		}
		b.Enforcement = enf
	}
	if e.Status != nil {
		st, err := valueobject.NewStatus(*e.Status)
		if err != nil {
			return err
		}
		b.Status = st
	}
	b.UpdatedAt = now.UTC()
	return nil
}

// Apply menyesuaikan benefit hasil sync dengan definisi katalog d. Beda value_type, metering, atau usage_source →
// CodeBenefitImmutable.
func (b *Benefit) Apply(d *Benefit, now time.Time) (changed, reactivated bool, err error) {
	if b.ValueType != d.ValueType || b.Metering != d.Metering || b.UsageSource != d.UsageSource {
		return false, false, domainerr.New(constant.CodeBenefitImmutable)
	}
	if b.Status == valueobject.StatusDeprecated {
		b.Status = valueobject.StatusActive
		changed, reactivated = true, true
	}
	if b.Name != d.Name || !equalOptional(b.Description, d.Description) || !equalOptional(b.Unit, d.Unit) ||
		!equalOptional(b.GroupName, d.GroupName) || b.AggregationStrategy != d.AggregationStrategy ||
		b.UsageReset != d.UsageReset || b.SortOrder != d.SortOrder || b.Enforcement != d.Enforcement {
		b.Name, b.Description, b.Unit, b.GroupName = d.Name, d.Description, d.Unit, d.GroupName
		b.AggregationStrategy, b.UsageReset, b.SortOrder, b.Enforcement = d.AggregationStrategy, d.UsageReset, d.SortOrder, d.Enforcement
		changed = true
	}
	if changed {
		b.UpdatedAt = now.UTC()
	}
	return changed, reactivated, nil
}

// Deprecate menandai benefit tidak lagi dipakai. Mengembalikan false bila sudah deprecated.
func (b *Benefit) Deprecate(now time.Time) bool {
	if b.Status == valueobject.StatusDeprecated {
		return false
	}
	b.Status = valueobject.StatusDeprecated
	b.UpdatedAt = now.UTC()
	return true
}

func (b *Benefit) IsActive() bool { return b.Status == valueobject.StatusActive }

// LimitsBranches — benefit active yang membatasi cabang aktif per solution (platform.branches + hard).
func (b *Benefit) LimitsBranches() bool {
	return b.IsActive() && b.UsageSource == valueobject.UsageSourceBranches && b.Enforcement == valueobject.EnforcementHard
}

// IsMetered — benefit yang pemakaiannya dilaporkan solution (counter / gauge).
func (b *Benefit) IsMetered() bool {
	return b.Metering != valueobject.MeteringNone
}

// ValidateValue memeriksa nilai JSON benefit (mis. di plan_benefits) sesuai value_type.
func (b *Benefit) ValidateValue(raw json.RawMessage) error {
	invalid := domainerr.New(constant.CodeBenefitValueInvalid)
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return invalid
	}

	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return invalid
	}

	switch b.ValueType {
	case valueobject.ValueTypeBoolean:
		if _, ok := v.(bool); !ok {
			return invalid
		}
	case valueobject.ValueTypeInteger:
		n, ok := v.(json.Number)
		if !ok {
			return invalid
		}
		i, err := n.Int64()
		if err != nil || (i < 0 && i != UnlimitedValue) {
			return invalid
		}
	case valueobject.ValueTypeDecimal:
		n, ok := v.(json.Number)
		if !ok {
			return invalid
		}
		f, err := n.Float64()
		if err != nil || (f < 0 && f != UnlimitedValue) {
			return invalid
		}
	case valueobject.ValueTypeString:
		if _, ok := v.(string); !ok {
			return invalid
		}
	case valueobject.ValueTypeJSON:
		switch v.(type) {
		case map[string]any, []any:
		default:
			return invalid
		}
	default:
		return invalid
	}
	return nil
}

func trimOptional(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

func equalOptional(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
