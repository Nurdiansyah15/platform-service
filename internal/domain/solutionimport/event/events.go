// Package event mendefinisikan event outbox impor solution.
package event

import "time"

// TypeCompanyImported — ringkasan satu run impor yang menulis. Hanya dikirim ke solution pengimpor
// (solution_id terisi). Event per entitas (company.created, branch.created, ...) ditulis seperti jalur
// biasa, dengan origin "import" dan import_id di payload.
const TypeCompanyImported = "company.imported"

// CompanyImportedPayload — tanpa nilai identifier; Counts sama dengan respons impor.
type CompanyImportedPayload struct {
	ImportID       string                    `json:"import_id"`
	SolutionID     string                    `json:"solution_id"`
	CompanyID      string                    `json:"company_id"`
	SourceSystem   string                    `json:"source_system"`
	SourceInstance string                    `json:"source_instance"`
	CompanyRef     string                    `json:"company_ref"`
	Mode           string                    `json:"mode"`
	Run            int                       `json:"run"`
	Counts         map[string]map[string]int `json:"counts"`
	OccurredAt     time.Time                 `json:"occurred_at"`
}
