package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/solutionimport/constant"
)

// PostgresImportQuery implements port.ImportQueryReadModel.
type PostgresImportQuery struct {
	db *sql.DB
}

func NewPostgresImportQuery(db *sql.DB) *PostgresImportQuery { return &PostgresImportQuery{db: db} }

var (
	importSortable    = map[string]string{"created_at": "i.created_at", "updated_at": "i.updated_at"}
	importRefSortable = map[string]string{"entity_type": "entity_type", "external_ref": "external_ref", "created_at": "created_at"}
)

func (r *PostgresImportQuery) List(ctx context.Context, q port.ImportListReadQuery) ([]dto.ImportListItem, dto.Meta, error) {
	limit, offset, page, sortColumn, sortType := resolvePaginationParams(q.PaginationParams, 20, 100, importSortable, "i.created_at", "desc")
	var w whereBuilder
	w.add(`i.solution_id = $%d`, q.SolutionID)
	if q.Status != nil {
		w.add(`i.status = $%d`, *q.Status)
	}
	if q.CompanyID != nil {
		w.add(`i.company_id = $%d`, *q.CompanyID)
	}
	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*) FROM solution_imports i `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`
		SELECT i.id, i.status, i.company_id, i.mode, i.source_system, i.source_instance, i.company_ref,
			COALESCE((SELECT MAX(run) FROM solution_import_runs WHERE import_id = i.id), 0),
			i.last_bundle_hash, i.last_exported_at, i.created_at, i.updated_at, i.completed_at, i.reverted_at
		FROM solution_imports i %s ORDER BY %s %s, i.id LIMIT %d OFFSET %d`, w.sql(), sortColumn, sortType, limit, offset), w.args...)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	defer rows.Close()
	items := make([]dto.ImportListItem, 0, limit)
	for rows.Next() {
		var it dto.ImportListItem
		if err := rows.Scan(&it.ImportID, &it.Status, &it.CompanyID, &it.Mode, &it.SourceSystem, &it.SourceInstance, &it.CompanyRef,
			&it.Run, &it.BundleHash, &it.ExportedAt, &it.CreatedAt, &it.UpdatedAt, &it.CompletedAt, &it.RevertedAt); err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
		}
		it.ExportedAt = it.ExportedAt.UTC()
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}

func (r *PostgresImportQuery) ListRefs(ctx context.Context, q port.ImportRefListReadQuery) ([]dto.ImportRefItem, dto.Meta, error) {
	limit, offset, page, sortColumn, sortType := resolvePaginationParams(q.PaginationParams, 50, 500, importRefSortable, "entity_type", "asc")
	var w whereBuilder
	w.add(`import_id = $%d`, q.ImportID)
	if q.EntityType != nil {
		w.add(`entity_type = $%d`, *q.EntityType)
	}
	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*) FROM external_refs `+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`
		SELECT entity_type, external_ref, platform_id, origin, created_at, updated_at
		FROM external_refs %s ORDER BY %s %s, entity_type, external_ref LIMIT %d OFFSET %d`, w.sql(), sortColumn, sortType, limit, offset), w.args...)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	defer rows.Close()
	items := make([]dto.ImportRefItem, 0, limit)
	for rows.Next() {
		var it dto.ImportRefItem
		if err := rows.Scan(&it.EntityType, &it.ExternalRef, &it.PlatformID, &it.Origin, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}
