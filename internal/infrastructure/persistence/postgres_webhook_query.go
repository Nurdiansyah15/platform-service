package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/webhook/constant"
)

// PostgresWebhookQuery implements port.WebhookQueryReadModel.
type PostgresWebhookQuery struct {
	db *sql.DB
}

func NewPostgresWebhookQuery(db *sql.DB) *PostgresWebhookQuery { return &PostgresWebhookQuery{db: db} }

var (
	webhookSortable         = map[string]string{"created_at": "created_at", "url": "url"}
	webhookDeliverySortable = map[string]string{"created_at": "d.created_at"}
)

func (r *PostgresWebhookQuery) List(ctx context.Context, q port.WebhookListReadQuery) ([]dto.WebhookResponse, dto.Meta, error) {
	limit, offset, page, sortColumn, sortType := resolvePaginationParams(q.PaginationParams, 20, 100, webhookSortable, "created_at", "desc")
	var w whereBuilder
	w.conds = append(w.conds, `deleted_at IS NULL`)
	w.add(`solution_id = $%d`, q.SolutionID)
	if q.Status != nil {
		w.add(`status = $%d`, *q.Status)
	}
	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*) FROM webhook_endpoints `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`
		SELECT id, solution_id, url, to_jsonb(event_types), status, created_at, updated_at
		FROM webhook_endpoints %s ORDER BY %s %s, id LIMIT %d OFFSET %d`, w.sql(), sortColumn, sortType, limit, offset), w.args...)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	defer rows.Close()
	items := make([]dto.WebhookResponse, 0, limit)
	for rows.Next() {
		var it dto.WebhookResponse
		if err := rows.Scan(&it.ID, &it.SolutionID, &it.URL, jsonStrings{&it.EventTypes}, &it.Status, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}

const (
	webhookDeliveryColumns = `d.id, d.webhook_endpoint_id, d.event_id, e.event_type, e.company_id, d.status, d.attempt_count,
		d.next_attempt_at, d.last_response_code, d.last_error, d.delivered_at, e.occurred_at, d.created_at`
	webhookDeliveryFrom = ` FROM webhook_deliveries d JOIN events e ON e.id = d.event_id `
)

func scanWebhookDelivery(row interface{ Scan(dest ...any) error }) (dto.WebhookDeliveryResponse, error) {
	var it dto.WebhookDeliveryResponse
	err := row.Scan(&it.ID, &it.WebhookID, &it.EventID, &it.EventType, &it.CompanyID, &it.Status, &it.AttemptCount,
		&it.NextAttemptAt, &it.LastResponseCode, &it.LastError, &it.DeliveredAt, &it.OccurredAt, &it.CreatedAt)
	return it, err
}

func (r *PostgresWebhookQuery) ListDeliveries(ctx context.Context, q port.WebhookDeliveryListReadQuery) ([]dto.WebhookDeliveryResponse, dto.Meta, error) {
	limit, offset, page, sortColumn, sortType := resolvePaginationParams(q.PaginationParams, 20, 100, webhookDeliverySortable, "d.created_at", "desc")
	var w whereBuilder
	w.add(`d.webhook_endpoint_id = $%d`, q.WebhookID)
	if q.Status != nil {
		w.add(`d.status = $%d`, *q.Status)
	}
	if q.EventType != nil {
		w.add(`e.event_type = $%d`, *q.EventType)
	}
	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*)`+webhookDeliveryFrom+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`SELECT %s %s %s ORDER BY %s %s, d.id LIMIT %d OFFSET %d`,
		webhookDeliveryColumns, webhookDeliveryFrom, w.sql(), sortColumn, sortType, limit, offset), w.args...)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	defer rows.Close()
	items := make([]dto.WebhookDeliveryResponse, 0, limit)
	for rows.Next() {
		it, err := scanWebhookDelivery(rows)
		if err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}

func (r *PostgresWebhookQuery) FindDelivery(ctx context.Context, id string) (*dto.WebhookDeliveryResponse, error) {
	it, err := scanWebhookDelivery(execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT `+webhookDeliveryColumns+webhookDeliveryFrom+`WHERE d.id = $1`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeDeliveryNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	return &it, nil
}
