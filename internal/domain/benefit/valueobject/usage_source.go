package valueobject

import (
	"platform-service/internal/domain/benefit/constant"
	domainerr "platform-service/internal/domain/errors"
)

// UsageSource — asal angka pemakaian benefit.
type UsageSource string

const (
	UsageSourceReported UsageSource = "reported" // dilaporkan solution
	UsageSourceMembers  UsageSource = "platform.members"
	UsageSourceBranches UsageSource = "platform.branches"
)

// NewUsageSource — kosong → reported.
func NewUsageSource(raw string) (UsageSource, error) {
	switch s := UsageSource(raw); s {
	case "":
		return UsageSourceReported, nil
	case UsageSourceReported, UsageSourceMembers, UsageSourceBranches:
		return s, nil
	default:
		return "", domainerr.New(constant.CodeBenefitUsageSourceInvalid)
	}
}

func (s UsageSource) IsPlatform() bool { return s != UsageSourceReported && s != "" }

// Enforcement — penegakan batas benefit. report: batas hanya dilaporkan (solution yang menegakkan);
// hard: platform menolak melewati batas. hard hanya untuk platform.branches (cabang aktif per solution,
// tabel solution_branches); kursi platform.members selalu ditegakkan SeatGuard.
type Enforcement string

const (
	EnforcementReport Enforcement = "report"
	EnforcementHard   Enforcement = "hard"
)

// NewEnforcement — kosong → report. hard selain untuk platform.branches → CodeBenefitEnforcementInvalid.
func NewEnforcement(raw string, source UsageSource) (Enforcement, error) {
	switch e := Enforcement(raw); e {
	case "", EnforcementReport:
		return EnforcementReport, nil
	case EnforcementHard:
		if source != UsageSourceBranches {
			return "", domainerr.New(constant.CodeBenefitEnforcementInvalid)
		}
		return e, nil
	default:
		return "", domainerr.New(constant.CodeBenefitEnforcementInvalid)
	}
}
