package persistence

import (
	"encoding/json"
	"fmt"
)

// jsonStrings memindai kolom TEXT[] yang dipilih sebagai to_jsonb(kolom); NULL → nil. database/sql
// tidak mendukung array, dan pgtype.Map tidak aman dipakai bersama antar goroutine.
type jsonStrings struct{ dst *[]string }

func (j jsonStrings) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*j.dst = nil
		return nil
	case []byte:
		return json.Unmarshal(v, j.dst)
	case string:
		return json.Unmarshal([]byte(v), j.dst)
	default:
		return fmt.Errorf("jsonStrings: tipe %T tidak didukung", src)
	}
}
