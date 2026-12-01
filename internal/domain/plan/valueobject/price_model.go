package valueobject

import (
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/plan/constant"
)

// PriceModel — cara harga plan ditampilkan (informasi katalog, tidak dihitung platform).
type PriceModel string

const (
	PriceModelFlat    PriceModel = "flat"
	PriceModelPerUnit PriceModel = "per_unit" // harga dikali jumlah unit benefit
	PriceModelCustom  PriceModel = "custom"   // harga lewat kesepakatan
)

// NewPriceModel — kosong → flat.
func NewPriceModel(raw string) (PriceModel, error) {
	switch m := PriceModel(raw); m {
	case "":
		return PriceModelFlat, nil
	case PriceModelFlat, PriceModelPerUnit, PriceModelCustom:
		return m, nil
	default:
		return "", domainerr.New(constant.CodePlanPriceModelInvalid)
	}
}
