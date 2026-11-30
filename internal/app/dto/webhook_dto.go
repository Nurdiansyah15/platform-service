package dto

import (
	"encoding/json"
	"time"
)

type CreateWebhookRequest struct {
	URL string `json:"url" binding:"required,max=2048" example:"https://hr.example.com/hooks/platform"`
	// EventTypes — subset katalog event (spec §2.9).
	EventTypes []string `json:"event_types" binding:"required,min=1,max=50,dive,required,max=100"`
}

type WebhookResponse struct {
	ID         string    `json:"id"`
	SolutionID string    `json:"solution_id"`
	URL        string    `json:"url"`
	EventTypes []string  `json:"event_types"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// WebhookWithSecretResponse — secret hanya ditampilkan sekali saat create.
type WebhookWithSecretResponse struct {
	WebhookResponse
	// Secret — kunci HMAC-SHA256 untuk memverifikasi X-Platform-Signature.
	Secret string `json:"secret"`
}

// ListEventsQuery — GET /events. Cursor diambil dari meta.next_cursor halaman sebelumnya.
type ListEventsQuery struct {
	Since     *time.Time `form:"since" time_format:"2006-01-02T15:04:05Z07:00"`
	EventType *string    `form:"event_type" binding:"omitempty,max=100"`
	CompanyID *string    `form:"company_id" binding:"omitempty,uuid"`
	Cursor    *string    `form:"cursor" binding:"omitempty,max=200"`
	Limit     *int       `form:"limit" binding:"omitempty,min=1,max=200"`
}

// EventItem — bentuk event yang sama dengan body webhook.
type EventItem struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	CompanyID  *string         `json:"company_id"`
	SolutionID *string         `json:"solution_id"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data" swaggertype:"object"`
}

// CursorMeta — pagination berbasis cursor. NextCursor nil = tidak ada halaman berikutnya.
type CursorMeta struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"next_cursor"`
}

type WebhookIDParam struct {
	WebhookID string `uri:"webhookId" binding:"required,uuid"`
}

type WebhookDeliveryIDParam struct {
	DeliveryID string `uri:"deliveryId" binding:"required,uuid"`
}

type ListWebhookQuery struct {
	Status *string `form:"status" binding:"omitempty,oneof=active disabled"`
	PaginationParams
}

// UpdateWebhookRequest — field nil tidak diubah.
type UpdateWebhookRequest struct {
	URL *string `json:"url" binding:"omitempty,max=2048"`
	// EventTypes — jenis yang baru dipilih hanya menerima event sejak perubahan ini.
	EventTypes *[]string `json:"event_types" binding:"omitempty,min=1,max=50,dive,required,max=100"`
	// Status — disabled menghentikan pengiriman; event selama dimatikan tidak dikirim setelah aktif lagi.
	Status *string `json:"status" binding:"omitempty,oneof=active disabled"`
}

type WebhookTestResponse struct {
	Success    bool    `json:"success"`
	StatusCode *int    `json:"status_code"`
	Error      *string `json:"error"`
	DurationMS int64   `json:"duration_ms"`
}

type ListWebhookDeliveryQuery struct {
	Status    *string `form:"status" binding:"omitempty,oneof=pending success failed dead"`
	EventType *string `form:"event_type" binding:"omitempty,max=100"`
	PaginationParams
}

type WebhookDeliveryResponse struct {
	ID               string     `json:"id"`
	WebhookID        string     `json:"webhook_id"`
	EventID          string     `json:"event_id"`
	EventType        string     `json:"event_type"`
	CompanyID        *string    `json:"company_id"`
	Status           string     `json:"status"`
	AttemptCount     int        `json:"attempt_count"`
	NextAttemptAt    *time.Time `json:"next_attempt_at"`
	LastResponseCode *int       `json:"last_response_code"`
	LastError        *string    `json:"last_error"`
	DeliveredAt      *time.Time `json:"delivered_at"`
	OccurredAt       time.Time  `json:"occurred_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

type EventTypeResponse struct {
	Type string `json:"type"`
	// Emitted — false bila terdaftar di katalog tetapi belum pernah ditulis platform.
	Emitted bool `json:"emitted"`
}
