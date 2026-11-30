package dto

import (
	"encoding/json"
	"time"
)

type ListAuditLogQuery struct {
	PaginationParams
	// Action — kode aksi, atau awalan bila diakhiri titik (mis. "auth.").
	Action     *string    `form:"action" binding:"omitempty,max=100"`
	ActorID    *string    `form:"actor_id" binding:"omitempty,max=100"`
	ActorType  *string    `form:"actor_type" binding:"omitempty,oneof=user admin service system anonymous"`
	TargetType *string    `form:"target_type" binding:"omitempty,max=50"`
	TargetID   *string    `form:"target_id" binding:"omitempty,max=100"`
	SolutionID *string    `form:"solution_id" binding:"omitempty,uuid"`
	From       *time.Time `form:"from" time_format:"2006-01-02T15:04:05Z07:00"`
	To         *time.Time `form:"to" time_format:"2006-01-02T15:04:05Z07:00"`
}

type ListAdminAuditLogQuery struct {
	ListAuditLogQuery
	CompanyID *string `form:"company_id" binding:"omitempty,uuid"`
}

// AuditLogResponse — nama diambil saat dibaca. Di log company, identitas dan alamat platform admin
// tidak ditampilkan.
type AuditLogResponse struct {
	ID         int64           `json:"id"`
	Action     string          `json:"action"`
	ActorType  string          `json:"actor_type"`
	ActorID    *string         `json:"actor_id"`
	ActorName  *string         `json:"actor_name"`
	CompanyID  *string         `json:"company_id"`
	SolutionID *string         `json:"solution_id"`
	TargetType *string         `json:"target_type"`
	TargetID   *string         `json:"target_id"`
	TargetName *string         `json:"target_name"`
	Metadata   json.RawMessage `json:"metadata" swaggertype:"object"`
	IP         *string         `json:"ip"`
	UserAgent  *string         `json:"user_agent"`
	RequestID  *string         `json:"request_id"`
	CreatedAt  time.Time       `json:"created_at"`
}
