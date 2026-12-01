package entity

import (
	"time"

	"github.com/google/uuid"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/subscription/constant"
)

type PlanRequestStatus string

const (
	PlanRequestPending  PlanRequestStatus = "pending"
	PlanRequestApproved PlanRequestStatus = "approved"
	PlanRequestRejected PlanRequestStatus = "rejected"
	PlanRequestCanceled PlanRequestStatus = "canceled"
)

// PlanRequest adalah pengajuan company atas plan yang tidak dapat dipilih sendiri.
type PlanRequest struct {
	ID           string
	CompanyID    string
	SolutionID   string
	PlanID       string
	CycleID      string
	Status       PlanRequestStatus
	Note         *string
	RequestedBy  string
	DecidedBy    *string
	DecisionNote *string
	DecidedAt    *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func NewPlanRequest(companyID string, plan PlanTerms, note *string, requestedBy string, now time.Time) *PlanRequest {
	now = now.UTC()
	return &PlanRequest{
		ID: uuid.NewString(), CompanyID: companyID, SolutionID: plan.SolutionID, PlanID: plan.PlanID, CycleID: plan.CycleID,
		Status: PlanRequestPending, Note: trimOptional(note), RequestedBy: requestedBy, CreatedAt: now, UpdatedAt: now,
	}
}

// Approve dan Reject memutuskan pengajuan yang masih menunggu; Cancel menariknya. Reject wajib beralasan.
func (r *PlanRequest) Approve(by string, note *string, now time.Time) error {
	return r.decide(PlanRequestApproved, by, note, now)
}

func (r *PlanRequest) Reject(by string, reason *string, now time.Time) error {
	if trimOptional(reason) == nil {
		return domainerr.New(constant.CodePlanRequestReasonRequired)
	}
	return r.decide(PlanRequestRejected, by, reason, now)
}

func (r *PlanRequest) Cancel(by string, now time.Time) error {
	return r.decide(PlanRequestCanceled, by, nil, now)
}

func (r *PlanRequest) decide(status PlanRequestStatus, by string, note *string, now time.Time) error {
	if r.Status != PlanRequestPending {
		return domainerr.New(constant.CodePlanRequestDecided)
	}
	now = now.UTC()
	r.Status, r.DecidedBy, r.DecisionNote, r.DecidedAt, r.UpdatedAt = status, &by, trimOptional(note), &now, now
	return nil
}
