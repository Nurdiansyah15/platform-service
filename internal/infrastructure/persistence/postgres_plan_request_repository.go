package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
)

// PostgresPlanRequestRepository implements repository.PlanRequestRepository dan port.PlanRequestQueryReadModel.
type PostgresPlanRequestRepository struct {
	db *sql.DB
}

func NewPostgresPlanRequestRepository(db *sql.DB) *PostgresPlanRequestRepository {
	return &PostgresPlanRequestRepository{db: db}
}

const planRequestColumns = `id, company_id, solution_id, plan_id, plan_cycle_id, status, note, requested_by, decided_by,
	decision_note, decided_at, created_at, updated_at`

func (r *PostgresPlanRequestRepository) Save(ctx context.Context, p *entity.PlanRequest) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO plan_requests (`+planRequestColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (id) DO UPDATE SET
			status = EXCLUDED.status, decided_by = EXCLUDED.decided_by, decision_note = EXCLUDED.decision_note, decided_at = EXCLUDED.decided_at`,
		p.ID, p.CompanyID, p.SolutionID, p.PlanID, p.CycleID, string(p.Status), p.Note, p.RequestedBy, p.DecidedBy,
		p.DecisionNote, p.DecidedAt, p.CreatedAt, p.UpdatedAt)
	if isUniqueViolation(err) {
		return domainerr.New(constant.CodePlanRequestPending)
	}
	if err != nil {
		return domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresPlanRequestRepository) FindByID(ctx context.Context, id string) (*entity.PlanRequest, error) {
	return r.find(ctx, id, "")
}

func (r *PostgresPlanRequestRepository) FindByIDForUpdate(ctx context.Context, id string) (*entity.PlanRequest, error) {
	return r.find(ctx, id, " FOR UPDATE")
}

func (r *PostgresPlanRequestRepository) find(ctx context.Context, id, lock string) (*entity.PlanRequest, error) {
	var p entity.PlanRequest
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `SELECT `+planRequestColumns+` FROM plan_requests WHERE id = $1`+lock, id).
		Scan(&p.ID, &p.CompanyID, &p.SolutionID, &p.PlanID, &p.CycleID, &p.Status, &p.Note, &p.RequestedBy, &p.DecidedBy,
			&p.DecisionNote, &p.DecidedAt, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domainerr.New(constant.CodePlanRequestNotFound)
	}
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return &p, nil
}

func (r *PostgresPlanRequestRepository) ListPlanRequests(ctx context.Context, q port.PlanRequestListReadQuery) ([]dto.PlanRequestResponse, dto.Meta, error) {
	limit, offset, page, sortColumn, sortType := resolvePaginationParams(q.PaginationParams, 20, 100,
		map[string]string{"created_at": "r.created_at"}, "r.created_at", "desc")
	var w whereBuilder
	if q.ID != nil {
		w.add(`r.id = $%d`, *q.ID)
	}
	if q.CompanyID != nil {
		w.add(`r.company_id = $%d`, *q.CompanyID)
	}
	if q.SolutionID != nil {
		w.add(`r.solution_id = $%d`, *q.SolutionID)
	}
	if q.Status != nil {
		w.add(`r.status = $%d`, *q.Status)
	}
	if q.Search != nil && strings.TrimSpace(*q.Search) != "" {
		w.add(`c.name ILIKE $%d`, likePattern(*q.Search))
	}
	const from = `
		FROM plan_requests r
		JOIN companies c ON c.id = r.company_id
		JOIN solutions s ON s.id = r.solution_id
		JOIN plans p ON p.id = r.plan_id
		JOIN plan_cycles pc ON pc.id = r.plan_cycle_id
		JOIN users u ON u.id = r.requested_by `
	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*)`+from+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`
		SELECT r.id, r.company_id, c.name, r.solution_id, s.name, r.plan_id, p.name, pc.code, pc.months, pc.price::text, p.currency,
			r.status, r.note, u.name, r.decision_note, r.decided_at, r.created_at
		%s %s ORDER BY %s %s, r.id LIMIT %d OFFSET %d`, from, w.sql(), sortColumn, sortType, limit, offset), w.args...)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	defer rows.Close()
	items := make([]dto.PlanRequestResponse, 0, limit)
	for rows.Next() {
		var it dto.PlanRequestResponse
		if err := rows.Scan(&it.ID, &it.CompanyID, &it.CompanyName, &it.SolutionID, &it.SolutionName, &it.PlanID, &it.PlanName, &it.Cycle,
			&it.Months, &it.Price, &it.Currency, &it.Status, &it.Note, &it.RequestedByName, &it.DecisionNote, &it.DecidedAt, &it.CreatedAt); err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}
