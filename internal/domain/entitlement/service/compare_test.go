package service_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	benefitentity "platform-service/internal/domain/benefit/entity"
	"platform-service/internal/domain/entitlement/entity"
	"platform-service/internal/domain/entitlement/service"
)

func TestIsReduced(t *testing.T) {
	for _, tt := range []struct {
		name, valueType, strategy string
		before, after             string // "" = tidak diberikan
		want                      bool
	}{
		{"angka turun", "integer", "sum", "10", "9", true},
		{"angka naik", "integer", "sum", "9", "10", false},
		{"angka tetap beda tulisan", "decimal", "max", "1.50", "1.5", false},
		{"angka lepas", "integer", "sum", "1", "", true},
		{"nol lepas", "integer", "sum", "0", "", false},
		{"tak terbatas menjadi angka", "integer", "sum", "-1", "1000000", true},
		{"tak terbatas lepas", "integer", "sum", "-1", "", true},
		{"angka menjadi tak terbatas", "integer", "sum", "5", "-1", false},
		{"tak terbatas tetap", "integer", "sum", "-1", "-1", false},
		{"fitur mati", "boolean", "any_true", "true", "false", true},
		{"fitur lepas", "boolean", "any_true", "true", "", true},
		{"fitur mati sejak awal", "boolean", "any_true", "false", "", false},
		{"fitur hidup", "boolean", "any_true", "false", "true", false},
		{"fitur override mati", "boolean", "override", "true", "false", true},
		{"teks berubah", "string", "override", `"a"`, `"b"`, false},
		{"teks lepas", "string", "override", `"a"`, "", true},
		{"objek berubah", "json", "override", `{"a":1}`, `{}`, false},
		{"objek lepas", "json", "override", `{"a":1}`, "", true},
		{"baru diberikan", "integer", "sum", "", "0", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, err := benefitentity.NewBenefit(benefitentity.NewBenefitParams{Code: "x", Name: "X", ValueType: tt.valueType, AggregationStrategy: tt.strategy}, time.Now())
			require.NoError(t, err)
			calc := func(v string) entity.Entitlement {
				if v == "" {
					return service.Calculate(b, nil)
				}
				return service.Calculate(b, []entity.SnapshotValue{{Value: json.RawMessage(v), Quantity: 1}})
			}
			assert.Equal(t, tt.want, service.IsReduced(calc(tt.before), calc(tt.after)))
		})
	}
}
