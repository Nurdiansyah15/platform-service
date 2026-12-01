package entity

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/plan/constant"
	planvo "platform-service/internal/domain/plan/valueobject"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
)

// Plan adalah paket langganan satu solution. Harga hanya informasi katalog (tanpa penagihan).
type Plan struct {
	ID          string
	SolutionID  string
	Code        planvo.PlanCode
	Name        string
	Description *string
	Currency    pricingvo.Currency
	PriceModel  planvo.PriceModel
	// UnitBenefitID — benefit angka dasar harga per unit; terisi hanya untuk PriceModelPerUnit.
	UnitBenefitID *string
	TrialDays     int
	IsActive      bool
	IsPublic      bool
	SelfService   bool
	IsDefault     bool
	IsFeatured    bool
	SortOrder     int
	// Cycles urut months lalu code; memuat siklus nonaktif.
	Cycles    []Cycle
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// Cycle adalah satu pilihan masa langganan plan beserta harganya.
type Cycle struct {
	ID       string
	Code     string
	Months   int
	Price    pricingvo.Price
	IsActive bool
}

// CycleParams — siklus dari input. Price kosong → 0, IsActive nil → true.
type CycleParams struct {
	Code     string
	Months   int
	Price    string
	IsActive *bool
}

type NewPlanParams struct {
	SolutionID    string
	Code          string
	Name          string
	Description   *string
	Currency      string        // kosong → IDR
	Cycles        []CycleParams // kosong → satu siklus monthly seharga 0
	PriceModel    string        // kosong → flat
	UnitBenefitID *string
	TrialDays     int
	IsActive      *bool // nil → true
	IsPublic      *bool // nil → true
	SelfService   bool
	IsDefault     bool
	IsFeatured    bool
	SortOrder     int
}

func NewPlan(p NewPlanParams, now time.Time) (*Plan, error) {
	code, err := planvo.NewPlanCode(p.Code)
	if err != nil {
		return nil, err
	}
	currency, err := pricingvo.NewCurrency(p.Currency)
	if err != nil {
		return nil, err
	}
	model, err := planvo.NewPriceModel(p.PriceModel)
	if err != nil {
		return nil, err
	}
	now = now.UTC()
	out := &Plan{
		ID: uuid.NewString(), SolutionID: p.SolutionID, Code: code, Name: strings.TrimSpace(p.Name),
		Description: trimOptional(p.Description), Currency: currency, PriceModel: model, UnitBenefitID: p.UnitBenefitID,
		TrialDays: p.TrialDays, IsActive: p.IsActive == nil || *p.IsActive, IsPublic: p.IsPublic == nil || *p.IsPublic,
		SelfService: p.SelfService, IsDefault: p.IsDefault, IsFeatured: p.IsFeatured, SortOrder: p.SortOrder,
		CreatedAt: now, UpdatedAt: now,
	}
	cycles := p.Cycles
	if len(cycles) == 0 {
		cycles = []CycleParams{{Code: "monthly", Months: 1}}
	}
	if err := out.setCycles(cycles); err != nil {
		return nil, err
	}
	if err := out.validate(); err != nil {
		return nil, err
	}
	return out, nil
}

// EditPlanParams — nil = tidak diubah. Description "" mengosongkan.
type EditPlanParams struct {
	Name          *string
	Description   *string
	Currency      *string
	Cycles        []CycleParams // nil = tidak diubah
	PriceModel    *string
	UnitBenefitID *string
	TrialDays     *int
	IsActive      *bool
	IsPublic      *bool
	SelfService   *bool
	IsDefault     *bool
	IsFeatured    *bool
	SortOrder     *int
}

// Edit mengubah plan (code tetap). Siklus yang tidak disebut di Cycles dinonaktifkan. Bila gagal, p
// tidak boleh dipakai lagi oleh pemanggil.
func (p *Plan) Edit(e EditPlanParams, now time.Time) error {
	var err error
	wasDefault := p.IsDefault
	if e.Name != nil {
		p.Name = strings.TrimSpace(*e.Name)
	}
	if e.Description != nil {
		p.Description = trimOptional(e.Description)
	}
	if e.Currency != nil {
		if p.Currency, err = pricingvo.NewCurrency(*e.Currency); err != nil {
			return err
		}
	}
	if e.PriceModel != nil {
		if p.PriceModel, err = planvo.NewPriceModel(*e.PriceModel); err != nil {
			return err
		}
	}
	if e.UnitBenefitID != nil {
		p.UnitBenefitID = e.UnitBenefitID
	} else if p.PriceModel != planvo.PriceModelPerUnit {
		p.UnitBenefitID = nil
	}
	set(&p.TrialDays, e.TrialDays)
	set(&p.IsActive, e.IsActive)
	set(&p.IsPublic, e.IsPublic)
	set(&p.SelfService, e.SelfService)
	set(&p.IsDefault, e.IsDefault)
	set(&p.IsFeatured, e.IsFeatured)
	set(&p.SortOrder, e.SortOrder)
	if e.Cycles != nil {
		if err := p.setCycles(e.Cycles); err != nil {
			return err
		}
	}
	if wasDefault && p.IsDefault && !p.IsActive {
		return domainerr.New(constant.CodePlanIsDefault)
	}
	p.UpdatedAt = now.UTC()
	return p.validate()
}

// Archive mengarsipkan plan. Plan default harus dipindah dulu.
func (p *Plan) Archive(now time.Time) error {
	if p.IsDefault {
		return domainerr.New(constant.CodePlanIsDefault)
	}
	now = now.UTC()
	p.IsActive, p.DeletedAt, p.UpdatedAt = false, &now, now
	return nil
}

// ActiveCycle mencari siklus aktif ber-code code. code kosong → siklus aktif terpendek.
func (p *Plan) ActiveCycle(code string) (Cycle, bool) {
	for _, c := range p.Cycles {
		if c.IsActive && (code == "" || c.Code == code) {
			return c, true
		}
	}
	return Cycle{}, false
}

// CycleByID mencari siklus termasuk yang nonaktif (masih dirujuk subscription berjalan).
func (p *Plan) CycleByID(id string) (Cycle, bool) {
	for _, c := range p.Cycles {
		if c.ID == id {
			return c, true
		}
	}
	return Cycle{}, false
}

func (p *Plan) validate() error {
	if p.Name == "" || utf8.RuneCountInString(p.Name) > constant.NameMaxLength {
		return domainerr.New(constant.CodePlanNameInvalid)
	}
	if (p.PriceModel == planvo.PriceModelPerUnit) != (p.UnitBenefitID != nil) {
		return domainerr.New(constant.CodePlanUnitBenefitInvalid)
	}
	if p.TrialDays < 0 || p.TrialDays > constant.TrialMaxDays {
		return domainerr.New(constant.CodePlanTrialDaysInvalid)
	}
	if p.SelfService && !p.IsPublic {
		return domainerr.New(constant.CodePlanSelfServiceInvalid)
	}
	if p.IsDefault && !p.IsActive {
		return domainerr.New(constant.CodePlanDefaultInactive)
	}
	if _, ok := p.ActiveCycle(""); !ok {
		return domainerr.New(constant.CodeCycleRequired)
	}
	return nil
}

var cycleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// setCycles mengganti daftar siklus. Masa siklus yang sudah ada tidak dapat diubah, karena periode
// subscription dihitung darinya; buat siklus baru sebagai gantinya.
func (p *Plan) setCycles(items []CycleParams) error {
	existing := make(map[string]Cycle, len(p.Cycles))
	for _, c := range p.Cycles {
		c.IsActive = false
		existing[c.Code] = c
	}
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		code := strings.TrimSpace(it.Code)
		if len(code) > constant.CycleCodeMaxLength || !cycleCodePattern.MatchString(code) {
			return domainerr.New(constant.CodeCycleCodeInvalid)
		}
		if seen[code] {
			return domainerr.New(constant.CodeCycleDuplicate)
		}
		seen[code] = true
		if it.Months < 1 || it.Months > constant.CycleMaxMonths {
			return domainerr.New(constant.CodeCycleMonthsInvalid)
		}
		price := pricingvo.ZeroPrice()
		if strings.TrimSpace(it.Price) != "" {
			var err error
			if price, err = pricingvo.NewPrice(it.Price); err != nil {
				return err
			}
		}
		c, ok := existing[code]
		if !ok {
			c = Cycle{ID: uuid.NewString(), Code: code, Months: it.Months}
		} else if c.Months != it.Months {
			return domainerr.New(constant.CodeCycleMonthsImmutable)
		}
		c.Price, c.IsActive = price, it.IsActive == nil || *it.IsActive
		existing[code] = c
	}
	p.Cycles = make([]Cycle, 0, len(existing))
	for _, c := range existing {
		p.Cycles = append(p.Cycles, c)
	}
	sort.Slice(p.Cycles, func(i, j int) bool {
		a, b := p.Cycles[i], p.Cycles[j]
		if a.Months != b.Months {
			return a.Months < b.Months
		}
		return a.Code < b.Code
	})
	return nil
}

// PlanBenefit adalah nilai satu benefit pada plan.
type PlanBenefit struct {
	PlanID     string
	BenefitID  string
	SolutionID string
	Value      json.RawMessage
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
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
