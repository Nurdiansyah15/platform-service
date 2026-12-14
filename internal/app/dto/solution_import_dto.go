package dto

import "time"

// ImportFieldError — galat atau peringatan per path bundle impor. Tidak pernah memuat nilai field.
type ImportFieldError struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

// ImportRefs — pemetaan ref lokal solution → id platform per jenis entitas.
type ImportRefs struct {
	Company  map[string]string `json:"company"`
	Branches map[string]string `json:"branches"`
	Roles    map[string]string `json:"roles"`
	Users    map[string]string `json:"users"`
}

// ImportResponse — hasil POST /solutions/{sid}/imports dan detail GET /solutions/{sid}/imports/{id}.
type ImportResponse struct {
	ImportID       string                    `json:"import_id"`
	Status         string                    `json:"status"`
	CompanyID      string                    `json:"company_id"`
	Mode           string                    `json:"mode"`
	SourceSystem   string                    `json:"source_system"`
	SourceInstance string                    `json:"source_instance"`
	CompanyRef     string                    `json:"company_ref"`
	Valid          bool                      `json:"valid"`
	Run            int                       `json:"run"`
	Replay         bool                      `json:"replay"`
	BundleHash     string                    `json:"bundle_hash"`
	ExportedAt     time.Time                 `json:"exported_at"`
	Counts         map[string]map[string]int `json:"counts"`
	Warnings       []ImportFieldError        `json:"warnings"`
	Refs           ImportRefs                `json:"refs"`
	CreatedAt      time.Time                 `json:"created_at"`
	UpdatedAt      time.Time                 `json:"updated_at"`
	CompletedAt    *time.Time                `json:"completed_at"`
	RevertedAt     *time.Time                `json:"reverted_at"`
}
