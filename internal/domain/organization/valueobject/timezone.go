package valueobject

import (
	"strings"
	"time"
	_ "time/tzdata" // zona waktu tersedia walau image tidak memuat tzdata

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
)

// NewTimezone memvalidasi nama zona waktu IANA. Kosong → nil (tidak diatur).
func NewTimezone(raw string) (*string, error) {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		return nil, nil
	}
	// "Local" diterima LoadLocation, tetapi artinya bergantung pada server.
	if len(tz) > constant.TimezoneMaxLength || tz == "Local" {
		return nil, domainerr.New(constant.CodeTimezoneInvalid)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, domainerr.New(constant.CodeTimezoneInvalid)
	}
	return &tz, nil
}
