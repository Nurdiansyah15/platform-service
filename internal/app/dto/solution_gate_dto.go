package dto

// SetAccessModeRequest — confirm wajib true bila masih ada company yang akan kehilangan akses.
type SetAccessModeRequest struct {
	AccessMode string `json:"access_mode" binding:"required,oneof=open subscription"`
	Confirm    bool   `json:"confirm"`
}

// GateCompanyResponse — company yang memakai solution.
type GateCompanyResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	// RoleUsers — jumlah user yang punya role solution; Sessions — sesi aktif di solution.
	RoleUsers int `json:"role_users"`
	Sessions  int `json:"sessions"`
	// EverSubscribed — pernah berlangganan, sehingga tidak ikut pendaftaran massal.
	EverSubscribed bool `json:"ever_subscribed"`
}

// GatePreviewResponse — company yang tidak akan bisa memakai solution selama mode akses "subscription".
type GatePreviewResponse struct {
	AccessMode     string  `json:"access_mode"`
	DefaultPlanID  *string `json:"default_plan_id"`
	CompaniesTotal int     `json:"companies_total"`
	BlockedTotal   int     `json:"blocked_total"`
	// Blocked dibatasi 200 company pertama.
	Blocked []GateCompanyResponse `json:"blocked"`
}

type EnrollRequest struct {
	PlanID string `json:"plan_id" binding:"required,uuid"`
	DryRun bool   `json:"dry_run"`
}

type EnrollFailure struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	ErrorCode   string `json:"error_code"`
}

// EnrollResponse — company yang didaftarkan (atau akan, saat dry_run).
type EnrollResponse struct {
	DryRun   bool `json:"dry_run"`
	Enrolled int  `json:"enrolled"`
	// Companies dibatasi 200 company pertama.
	Companies []GateCompanyResponse `json:"companies"`
	Failed    []EnrollFailure       `json:"failed"`
}
