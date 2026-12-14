package dto

import "time"

// ImportFieldError — galat atau peringatan per path bundle impor. Tidak pernah memuat nilai field.
type ImportFieldError struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

// ImportRefs — pemetaan ref lokal solution → id platform per jenis entitas. Pada dry run, entitas yang
// baru akan dibuat bernilai null.
type ImportRefs struct {
	Company  map[string]*string `json:"company"`
	Branches map[string]*string `json:"branches"`
	Roles    map[string]*string `json:"roles"`
	Users    map[string]*string `json:"users"`
}

// ImportPlanEntry — rencana satu entitas. Fields = field yang ditulis, Kept = field yang nilai
// platform-nya dipertahankan (R7); nama field saja, tanpa nilai.
type ImportPlanEntry struct {
	Ref          string   `json:"ref"`
	Action       string   `json:"action"`
	PlatformID   *string  `json:"platform_id"`
	Fields       []string `json:"fields,omitempty"`
	Kept         []string `json:"kept,omitempty"`
	MemberStatus *string  `json:"member_status,omitempty"`
}

// ImportPlanSubscription — rencana langganan.
type ImportPlanSubscription struct {
	Action   string `json:"action"`
	PlanCode string `json:"plan_code,omitempty"`
}

// ImportPlan — rencana per entitas sebuah run (dry run maupun apply).
type ImportPlan struct {
	Company      []ImportPlanEntry       `json:"company"`
	Branches     []ImportPlanEntry       `json:"branches"`
	Roles        []ImportPlanEntry       `json:"roles"`
	Users        []ImportPlanEntry       `json:"users"`
	Assignments  []ImportPlanEntry       `json:"assignments"`
	Subscription *ImportPlanSubscription `json:"subscription"`
}

// ImportPlanChanged — isi errors pada 409 IMPORT_PLAN_CHANGED: rencana yang dihitung ulang.
type ImportPlanChanged struct {
	PlanFingerprint string      `json:"plan_fingerprint"`
	Plan            *ImportPlan `json:"plan"`
}

// ImportResponse — hasil POST /solutions/{sid}/imports (dan /dry-run) serta detail
// GET /solutions/{sid}/imports/{id}. Plan dan PlanFingerprint hanya ada pada run yang dihitung (bukan
// replay maupun detail).
type ImportResponse struct {
	DryRun          bool               `json:"dry_run"`
	PlanFingerprint string             `json:"plan_fingerprint,omitempty"`
	Plan            *ImportPlan        `json:"plan,omitempty"`
	ErrorCode       string             `json:"error_code,omitempty"`
	Errors          []ImportFieldError `json:"errors,omitempty"`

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
	// RevertCounts — hanya pada respons revert yang membatalkan: jumlah per akibat, mis.
	// {"members_removed": 3, "company_closed": 1}.
	RevertCounts map[string]int `json:"revert_counts,omitempty"`
}

// ListImportQuery — GET /solutions/{sid}/imports.
type ListImportQuery struct {
	Status    *string `form:"status" binding:"omitempty,oneof=applied completed reverted"`
	CompanyID *string `form:"company_id" binding:"omitempty,uuid"`
	PaginationParams
}

// ImportListItem — ringkasan impor di riwayat (tanpa jumlah, peringatan, dan ref).
type ImportListItem struct {
	ImportID       string     `json:"import_id"`
	Status         string     `json:"status"`
	CompanyID      string     `json:"company_id"`
	Mode           string     `json:"mode"`
	SourceSystem   string     `json:"source_system"`
	SourceInstance string     `json:"source_instance"`
	CompanyRef     string     `json:"company_ref"`
	Run            int        `json:"run"`
	BundleHash     string     `json:"bundle_hash"`
	ExportedAt     time.Time  `json:"exported_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	RevertedAt     *time.Time `json:"reverted_at"`
}

// ListImportRefQuery — GET /solutions/{sid}/imports/{id}/refs.
type ListImportRefQuery struct {
	EntityType *string `form:"entity_type" binding:"omitempty,oneof=company branch role user assignment"`
	PaginationParams
}

// ImportRefItem — satu pemetaan ref lokal → entitas platform. Origin: created (dibuat impor) atau
// matched (sudah ada, ditautkan mode merge). Hash identitas dan field tidak ditampilkan.
type ImportRefItem struct {
	EntityType  string    `json:"entity_type"`
	ExternalRef string    `json:"external_ref"`
	PlatformID  string    `json:"platform_id"`
	Origin      string    `json:"origin"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
