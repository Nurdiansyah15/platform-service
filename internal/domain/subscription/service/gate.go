package service

import (
	"context"
	"slices"
	"time"

	domainerr "platform-service/internal/domain/errors"
	orgvo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
)

// GateState adalah keadaan satu company pada satu solution yang mewajibkan langganan.
type GateState struct {
	CompanyID, SolutionID, SolutionCode string
	Company                             orgvo.CompanyStatus
	// Subscription — langganan live; hanya field yang dibaca AccessRules yang terisi. nil = tidak ada.
	Subscription *entity.Subscription
	// AutoSubscribe — plan default akan dipasang saat company membuka solution.
	AutoSubscribe bool
}

// GateReader membaca keadaan pasangan company × solution dalam satu query. Solution yang tidak
// mewajibkan langganan tidak dikembalikan.
type GateReader interface {
	GateStates(ctx context.Context, companyIDs, solutionIDs []string) ([]GateState, error)
}

// BlockedPair — company yang tidak boleh memakai solution.
type BlockedPair struct {
	CompanyID, SolutionID string
	AutoSubscribe         bool
}

// Gate adalah satu-satunya penentu apakah company boleh memakai solution. Yang ditolak hanya akses
// "none" pada solution ber-access_mode subscription; read_only tetap boleh. Solution console tidak
// pernah terkena gate, karena di sanalah company mengurus langganannya.
type Gate struct {
	reader      GateReader
	rules       AccessRules
	consoleCode string
	now         func() time.Time
}

func NewGate(reader GateReader, rules AccessRules, consoleCode string) *Gate {
	return &Gate{reader: reader, rules: rules, consoleCode: consoleCode, now: time.Now}
}

// Blocked mengembalikan pasangan company × solution yang tidak boleh dipakai.
func (g *Gate) Blocked(ctx context.Context, companyIDs, solutionIDs []string) ([]BlockedPair, error) {
	if len(companyIDs) == 0 || len(solutionIDs) == 0 {
		return nil, nil
	}
	states, err := g.reader.GateStates(ctx, companyIDs, solutionIDs)
	if err != nil {
		return nil, err
	}
	var out []BlockedPair
	for _, s := range states {
		if s.SolutionCode == g.consoleCode || g.rules.Evaluate(s.Subscription, s.Company, g.now()).Mode != AccessNone {
			continue
		}
		out = append(out, BlockedPair{CompanyID: s.CompanyID, SolutionID: s.SolutionID, AutoSubscribe: s.AutoSubscribe})
	}
	return out, nil
}

// Allowed — company boleh memakai solution.
func (g *Gate) Allowed(ctx context.Context, companyID, solutionID string) (bool, error) {
	blocked, err := g.Blocked(ctx, []string{companyID}, []string{solutionID})
	return err == nil && len(blocked) == 0, err
}

// Ensure seperti Allowed; ditolak → CodeSubscriptionRequired.
func (g *Gate) Ensure(ctx context.Context, companyID, solutionID string) error {
	ok, err := g.Allowed(ctx, companyID, solutionID)
	if err == nil && !ok {
		err = domainerr.New(constant.CodeSubscriptionRequired)
	}
	return err
}

// AllowedCompanies menyaring company yang boleh memakai solution.
func (g *Gate) AllowedCompanies(ctx context.Context, companyIDs []string, solutionID string) (map[string]bool, error) {
	blocked, err := g.Blocked(ctx, companyIDs, []string{solutionID})
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(companyIDs))
	for _, id := range companyIDs {
		out[id] = !slices.ContainsFunc(blocked, func(b BlockedPair) bool { return b.CompanyID == id })
	}
	return out, nil
}
