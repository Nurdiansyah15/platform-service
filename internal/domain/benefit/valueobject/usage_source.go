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
