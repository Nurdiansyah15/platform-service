package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"platform-service/internal/app/audit"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
)

// ErrAuditRequiresTx dikembalikan bila Record dipanggil di luar Transactor.WithTx.
var ErrAuditRequiresTx = errors.New("audit: Record harus dipanggil di dalam transaksi")

const auditDetachedTimeout = 3 * time.Second

// PostgresAuditLog implements port.AuditLog.
type PostgresAuditLog struct {
	db     *sql.DB
	logger *slog.Logger
}

func NewPostgresAuditLog(db *sql.DB, logger *slog.Logger) *PostgresAuditLog {
	return &PostgresAuditLog{db: db, logger: logger}
}

func (l *PostgresAuditLog) Record(ctx context.Context, e port.AuditEntry) error {
	tx := TxFromContext(ctx)
	if tx == nil {
		return ErrAuditRequiresTx
	}
	return l.insert(ctx, tx, e)
}

// RecordDetached tetap menulis walau klien memutus koneksi.
func (l *PostgresAuditLog) RecordDetached(ctx context.Context, e port.AuditEntry) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditDetachedTimeout)
	defer cancel()
	if err := l.insert(ctx, l.db, e); err != nil {
		l.logger.ErrorContext(ctx, "gagal mencatat audit", slog.String("action", e.Action), slog.Any("error", err))
	}
}

func (l *PostgresAuditLog) insert(ctx context.Context, exec executor, e port.AuditEntry) error {
	meta := []byte("{}")
	if len(e.Metadata) > 0 {
		var err error
		if meta, err = json.Marshal(e.Metadata); err != nil {
			return domainerr.Wrap(constant.CodeAuditPersistenceFailed, err)
		}
	}
	a, o := audit.ActorFrom(ctx), audit.OriginFrom(ctx)
	_, err := exec.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_type, actor_id, company_id, solution_id, action, target_type, target_id, metadata, ip, user_agent, request_id)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), $8, NULLIF($9, '')::inet, NULLIF($10, ''), NULLIF($11, ''))`,
		a.Type, a.ID, nullString(e.CompanyID), nullString(e.SolutionID), e.Action, e.TargetType, e.TargetID, meta, o.IP, o.UserAgent, o.RequestID)
	if err != nil {
		return domainerr.Wrap(constant.CodeAuditPersistenceFailed, err)
	}
	return nil
}

// PostgresAuditLogQuery implements port.AuditLogQueryReadModel.
type PostgresAuditLogQuery struct{ db *sql.DB }

func NewPostgresAuditLogQuery(db *sql.DB) *PostgresAuditLogQuery {
	return &PostgresAuditLogQuery{db: db}
}

var auditSortable = map[string]string{"created_at": "a.id"}

// auditUserID — ID user dari kolom teks; nilai lain (mis. client_id) menjadi NULL.
const auditUserID = `CASE WHEN %s ~ '^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$' THEN %s::uuid END`

func (r *PostgresAuditLogQuery) List(ctx context.Context, q port.AuditLogReadQuery) ([]dto.AuditLogResponse, dto.Meta, error) {
	limit, offset, page, sortColumn, sortType := resolvePaginationParams(q.PaginationParams, 20, 100, auditSortable, "a.id", "desc")

	var w whereBuilder
	for col, v := range map[string]*string{
		"company_id": q.CompanyID, "solution_id": q.SolutionID, "actor_type": q.ActorType, "target_type": q.TargetType, "target_id": q.TargetID,
	} {
		if v != nil && *v != "" {
			w.add(`a.`+col+` = $%d`, *v)
		}
	}
	if q.ActorID != nil && *q.ActorID != "" {
		w.add(`a.actor_id = $%d`, *q.ActorID)
		if q.MaskAdmin {
			// Identitas admin disamarkan, jadi tidak boleh bisa ditebak lewat filter.
			w.add(`a.actor_type <> $%d`, constant.ActorAdmin)
		}
	}
	if q.Action != nil && *q.Action != "" {
		if strings.HasSuffix(*q.Action, ".") {
			w.add(`starts_with(a.action, $%d)`, *q.Action)
		} else {
			w.add(`a.action = $%d`, *q.Action)
		}
	}
	if q.From != nil {
		w.add(`a.created_at >= $%d`, *q.From)
	}
	if q.To != nil {
		w.add(`a.created_at < $%d`, *q.To)
	}

	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs a `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeAuditQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`
		SELECT a.id, a.action, a.actor_type, a.actor_id, COALESCE(au.name, ac.name), a.company_id, a.solution_id,
			a.target_type, a.target_id, tu.name, a.metadata, host(a.ip), a.user_agent, a.request_id, a.created_at
		FROM audit_logs a
		LEFT JOIN users au ON a.actor_type IN ('user', 'admin') AND au.id = %s
		LEFT JOIN solution_clients ac ON a.actor_type = 'service' AND ac.client_id = a.actor_id
		LEFT JOIN users tu ON a.target_type = 'user' AND tu.id = %s
		%s ORDER BY %s %s LIMIT %d OFFSET %d`,
		fmt.Sprintf(auditUserID, "a.actor_id", "a.actor_id"), fmt.Sprintf(auditUserID, "a.target_id", "a.target_id"),
		w.sql(), sortColumn, sortType, limit, offset), w.args...)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeAuditQueryFailed, err)
	}
	defer rows.Close()

	items := make([]dto.AuditLogResponse, 0, limit)
	for rows.Next() {
		var (
			it   dto.AuditLogResponse
			meta []byte
		)
		if err := rows.Scan(&it.ID, &it.Action, &it.ActorType, &it.ActorID, &it.ActorName, &it.CompanyID, &it.SolutionID,
			&it.TargetType, &it.TargetID, &it.TargetName, &meta, &it.IP, &it.UserAgent, &it.RequestID, &it.CreatedAt); err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeAuditQueryFailed, err)
		}
		it.Metadata = meta
		if q.MaskAdmin && it.ActorType == constant.ActorAdmin {
			it.ActorID, it.ActorName, it.IP, it.UserAgent, it.RequestID = nil, nil, nil, nil, nil
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeAuditQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}

const auditCleanBatch = 5000

// PostgresAuditLogCleaner implements port.AuditLogCleaner.
type PostgresAuditLogCleaner struct {
	db        *sql.DB
	retention time.Duration
}

func NewPostgresAuditLogCleaner(db *sql.DB, retention time.Duration) *PostgresAuditLogCleaner {
	return &PostgresAuditLogCleaner{db: db, retention: retention}
}

// Clean menghapus per batch agar tidak menahan kunci lama. Retensi 0 = disimpan selamanya.
func (c *PostgresAuditLogCleaner) Clean(ctx context.Context, now time.Time) (int64, error) {
	if c.retention <= 0 {
		return 0, nil
	}
	var total int64
	for {
		n, err := c.cleanBatch(ctx, now.Add(-c.retention))
		total += n
		if err != nil {
			return total, domainerr.Wrap(constant.CodeAuditPersistenceFailed, err)
		}
		if n < auditCleanBatch {
			return total, nil
		}
	}
}

func (c *PostgresAuditLogCleaner) cleanBatch(ctx context.Context, before time.Time) (int64, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SET LOCAL platform.audit_retention = 'on'`); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		DELETE FROM audit_logs WHERE id IN (
			SELECT id FROM audit_logs WHERE created_at < $1 ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)`, before, auditCleanBatch)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
