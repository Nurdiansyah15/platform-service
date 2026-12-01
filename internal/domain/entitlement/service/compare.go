package service

import (
	"encoding/json"

	"platform-service/internal/domain/entitlement/entity"
)

// IsReduced — hak after lebih sempit daripada before untuk benefit yang sama: limit turun, fitur mati,
// atau benefit tidak lagi diberikan. Nilai string / json yang berubah tidak dapat diurutkan, sehingga
// hanya dihitung berkurang bila benefitnya hilang.
func IsReduced(before, after entity.Entitlement) bool {
	if !before.Granted {
		return false
	}
	if before.Limit != nil || before.Unlimited {
		switch {
		case !after.Granted:
			return before.Unlimited || before.Limit.Sign() > 0
		case after.Unlimited:
			return false
		case before.Unlimited:
			return true
		default:
			return after.Limit.Cmp(before.Limit) < 0
		}
	}
	var was, is bool
	if json.Unmarshal(before.Value, &was) == nil {
		_ = json.Unmarshal(after.Value, &is)
		return was && (!after.Granted || !is)
	}
	return !after.Granted
}
