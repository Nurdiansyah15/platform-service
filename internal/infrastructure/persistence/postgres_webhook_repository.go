package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	domainerr "platform-service/internal/domain/errors"
	subvo "platform-service/internal/domain/subscription/valueobject"
	"platform-service/internal/domain/webhook/constant"
	"platform-service/internal/domain/webhook/entity"
	"platform-service/internal/domain/webhook/valueobject"
)

// PostgresWebhookEndpointRepository implements repository.EndpointRepository.
type PostgresWebhookEndpointRepository struct {
	db *sql.DB
}

func NewPostgresWebhookEndpointRepository(db *sql.DB) *PostgresWebhookEndpointRepository {
	return &PostgresWebhookEndpointRepository{db: db}
}

func (r *PostgresWebhookEndpointRepository) FindByID(ctx context.Context, id string) (*entity.Endpoint, error) {
	return r.findOne(ctx, webhookEndpointSelect, id)
}

func (r *PostgresWebhookEndpointRepository) FindByIDForUpdate(ctx context.Context, id string) (*entity.Endpoint, error) {
	return r.findOne(ctx, webhookEndpointSelect+` FOR UPDATE`, id)
}

const webhookEndpointSelect = `SELECT id, solution_id, url, secret_encrypted, to_jsonb(event_types), event_type_since, status, created_at, updated_at
	FROM webhook_endpoints WHERE id = $1 AND deleted_at IS NULL`

func (r *PostgresWebhookEndpointRepository) findOne(ctx context.Context, q, id string) (*entity.Endpoint, error) {
	var (
		e      entity.Endpoint
		since  []byte
		status string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, id).Scan(&e.ID, &e.SolutionID, &e.URL, &e.SecretEncrypted,
		jsonStrings{&e.EventTypes}, &since, &status, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeWebhookNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	if err := json.Unmarshal(since, &e.EventTypeSince); err != nil {
		return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	e.Status = valueobject.EndpointStatus(status)
	return &e, nil
}

func (r *PostgresWebhookEndpointRepository) Save(ctx context.Context, e *entity.Endpoint) error {
	since := []byte("{}")
	if len(e.EventTypeSince) > 0 {
		var err error
		if since, err = json.Marshal(e.EventTypeSince); err != nil {
			return domainerr.Wrap(constant.CodeWebhookPersistenceFailed, err)
		}
	}
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO webhook_endpoints (id, solution_id, url, secret_encrypted, event_types, status, created_at, updated_at,
			event_type_since, deleted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10)
		ON CONFLICT (id) DO UPDATE SET
			url = EXCLUDED.url, secret_encrypted = EXCLUDED.secret_encrypted,
			event_types = EXCLUDED.event_types, status = EXCLUDED.status,
			event_type_since = EXCLUDED.event_type_since, deleted_at = EXCLUDED.deleted_at`,
		e.ID, e.SolutionID, e.URL, e.SecretEncrypted, e.EventTypes, string(e.Status), e.CreatedAt, e.UpdatedAt,
		string(since), e.DeletedAt)
	if err != nil {
		return domainerr.Wrap(constant.CodeWebhookPersistenceFailed, err)
	}
	return nil
}

// PostgresWebhookDeliveryRepository implements repository.DeliveryRepository.
type PostgresWebhookDeliveryRepository struct {
	db *sql.DB
}

func NewPostgresWebhookDeliveryRepository(db *sql.DB) *PostgresWebhookDeliveryRepository {
	return &PostgresWebhookDeliveryRepository{db: db}
}

// eventRoutedToSolution — aturan routing spec §2.9 (e = events; %[1]s = solution id, %[2]s = status live):
//   - event milik solution tersebut;
//   - event company (solution_id NULL) dari company yang memakai solution tersebut (companyUsesSolution),
//     atau yang langganannya baru berhenti bersamaan dengan event itu (mis. company.updated → closed);
//   - event user (company & solution NULL, payload.user_id) bila user anggota aktif company yang
//     memakai solution tersebut.
var eventRoutedToSolution = `(
	e.solution_id = %[1]s
	OR (e.solution_id IS NULL AND e.company_id IS NOT NULL AND (` + companyUsesSolution("e.company_id", "%[1]s", "%[2]s") + ` OR EXISTS (
		SELECT 1 FROM subscriptions s
		WHERE s.company_id = e.company_id AND s.solution_id = %[1]s AND s.canceled_at >= e.occurred_at - INTERVAL '1 minute')))
	OR (e.solution_id IS NULL AND e.company_id IS NULL AND EXISTS (
		SELECT 1 FROM company_members tm
		WHERE tm.user_id::text = e.payload->>'user_id' AND tm.status = 'active'
		  AND ` + companyUsesSolution("tm.company_id", "%[1]s", "%[2]s") + `))
)`

// companyUsesSolution — company memakai solution: langganan live, atau, untuk solution open (tanpa
// kewajiban langganan), memegang role solution itu. Dilayani uq_subscriptions_live_company_solution dan
// idx_user_role_assignments_company_role.
func companyUsesSolution(company, solution, liveStatuses string) string {
	return `(EXISTS (SELECT 1 FROM subscriptions s
			WHERE s.company_id = ` + company + ` AND s.solution_id = ` + solution + ` AND s.status = ANY(` + liveStatuses + `::text[]))
		OR EXISTS (SELECT 1 FROM user_role_assignments ura
			JOIN roles r ON r.id = ura.role_id AND r.solution_id = ` + solution + ` AND r.deleted_at IS NULL
			JOIN solutions so ON so.id = r.solution_id AND so.access_mode = 'open'
			WHERE ura.company_id = ` + company + `))`
}

// eventAwaitingFanOut — event e harus dikirim ke endpoint w tetapi delivery-nya belum ada (%[1]s = status
// live). Dipakai fan-out dan retensi event.
var eventAwaitingFanOut = `e.event_type = ANY(w.event_types) AND e.occurred_at >= w.created_at
	AND e.occurred_at >= COALESCE((w.event_type_since ->> e.event_type)::timestamptz, w.created_at)
	AND w.status = 'active' AND w.deleted_at IS NULL
	AND ` + sprintf(eventRoutedToSolution, "w.solution_id", "%[1]s") + `
	AND NOT EXISTS (SELECT 1 FROM webhook_deliveries d WHERE d.event_id = e.id AND d.webhook_endpoint_id = w.id)`

// liveStatuses — subscription yang masih berjalan menerima event company.
var liveStatuses = subvo.LiveStatuses

func (r *PostgresWebhookDeliveryRepository) FanOut(ctx context.Context, now time.Time, limit int) (int, error) {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO webhook_deliveries (event_id, webhook_endpoint_id, status, next_attempt_at)
		SELECT e.id, w.id, 'pending', $1
		FROM webhook_endpoints w
		JOIN events e ON `+sprintf(eventAwaitingFanOut, "$2")+`
		ORDER BY e.occurred_at
		LIMIT $3
		ON CONFLICT (event_id, webhook_endpoint_id) DO NOTHING`, now.UTC(), liveStatuses, limit)
	if err != nil {
		return 0, domainerr.Wrap(constant.CodeWebhookPersistenceFailed, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, domainerr.Wrap(constant.CodeWebhookPersistenceFailed, err)
	}
	return int(n), nil
}

func (r *PostgresWebhookDeliveryRepository) ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*entity.Delivery, error) {
	// Lease: next_attempt_at dimajukan sehingga worker lain tidak mengambil delivery yang sama
	// selama pengiriman berlangsung; HTTP call dilakukan di luar transaksi.
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		WITH due AS (
			SELECT d.id FROM webhook_deliveries d
			JOIN webhook_endpoints w ON w.id = d.webhook_endpoint_id AND w.status = 'active' AND w.deleted_at IS NULL
			WHERE d.status IN ('pending', 'failed') AND d.next_attempt_at <= $1
			ORDER BY d.next_attempt_at
			LIMIT $3
			FOR UPDATE OF d SKIP LOCKED
		)
		UPDATE webhook_deliveries d SET next_attempt_at = $2
		FROM due, events e, webhook_endpoints w
		WHERE d.id = due.id AND e.id = d.event_id AND w.id = d.webhook_endpoint_id
		RETURNING d.id, d.event_id, d.webhook_endpoint_id, d.attempt_count, e.event_type, e.company_id,
			e.solution_id, e.payload, e.occurred_at, w.url, w.secret_encrypted`,
		now.UTC(), now.UTC().Add(lease), limit)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	defer rows.Close()

	var out []*entity.Delivery
	for rows.Next() {
		var d entity.Delivery
		if err := rows.Scan(&d.ID, &d.EventID, &d.EndpointID, &d.AttemptCount, &d.EventType, &d.CompanyID,
			&d.SolutionID, &d.Payload, &d.OccurredAt, &d.URL, &d.SecretEncrypted); err != nil {
			return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
		}
		out = append(out, &d)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresWebhookDeliveryRepository) FindForUpdate(ctx context.Context, id string) (*entity.DeliveryState, error) {
	var (
		d      entity.DeliveryState
		status string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT id, event_id, webhook_endpoint_id, status FROM webhook_deliveries WHERE id = $1 FOR UPDATE`, id).
		Scan(&d.ID, &d.EventID, &d.EndpointID, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeDeliveryNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeWebhookQueryFailed, err)
	}
	d.Status = valueobject.DeliveryStatus(status)
	return &d, nil
}

func (r *PostgresWebhookDeliveryRepository) Requeue(ctx context.Context, id string, now time.Time) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		UPDATE webhook_deliveries SET status = 'pending', attempt_count = 0, next_attempt_at = $2, delivered_at = NULL
		WHERE id = $1`, id, now.UTC()); err != nil {
		return domainerr.Wrap(constant.CodeWebhookPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresWebhookDeliveryRepository) SaveOutcome(ctx context.Context, id string, o entity.Outcome) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		UPDATE webhook_deliveries SET status = $2, attempt_count = $3, next_attempt_at = $4,
			last_response_code = $5, last_error = $6, delivered_at = $7
		WHERE id = $1`,
		id, string(o.Status), o.AttemptCount, o.NextAttemptAt, o.ResponseCode, o.Error, o.DeliveredAt)
	if err != nil {
		return domainerr.Wrap(constant.CodeWebhookPersistenceFailed, err)
	}
	return nil
}

// PostgresEventQuery implements port.EventQueryReadModel.
type PostgresEventQuery struct {
	db *sql.DB
}

func NewPostgresEventQuery(db *sql.DB) *PostgresEventQuery {
	return &PostgresEventQuery{db: db}
}
