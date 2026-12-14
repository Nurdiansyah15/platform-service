package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
)

// pgLockNotAvailable — lock_timeout tercapai saat menunggu kunci.
const pgLockNotAvailable = "55P03"

// DefaultImportLockWait — lama menunggu kunci impor company yang sama sebelum IMPORT_IN_PROGRESS.
const DefaultImportLockWait = 30 * time.Second

// PostgresImportRepository implements repository.ImportRepository.
type PostgresImportRepository struct {
	db       *sql.DB
	lockWait time.Duration
}

// NewPostgresImportRepository — lockWait <= 0 memakai DefaultImportLockWait.
func NewPostgresImportRepository(db *sql.DB, lockWait time.Duration) *PostgresImportRepository {
	if lockWait <= 0 {
		lockWait = DefaultImportLockWait
	}
	return &PostgresImportRepository{db: db, lockWait: lockWait}
}

func (r *PostgresImportRepository) Lock(ctx context.Context, solutionID, sourceInstance, companyRef string) error {
	tx := TxFromContext(ctx)
	if tx == nil {
		return domainerr.New(constant.CodeImportRequiresTx)
	}
	var prev string
	if err := tx.QueryRowContext(ctx, `SELECT current_setting('lock_timeout')`).Scan(&prev); err != nil {
		return domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('lock_timeout', $1, true)`,
		fmt.Sprintf("%dms", r.lockWait.Milliseconds())); err != nil {
		return domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	// Panjang tiap bagian dibatasi skema dan tidak memuat "|", jadi kuncinya tidak ambigu.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"solution_import:"+solutionID+"|"+sourceInstance+"|"+companyRef); err != nil {
		if pgErr, ok := pgError(err); ok && pgErr.Code == pgLockNotAvailable {
			return domainerr.Wrap(constant.CodeImportInProgress, err)
		}
		return domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	if _, err := tx.ExecContext(ctx, `SELECT set_config('lock_timeout', $1, true)`, prev); err != nil {
		return domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	return nil
}

const importColumns = `id, solution_id, source_system, source_instance, company_ref, company_id, mode, status,
	last_bundle_hash, last_exported_at, actor_client_id, actor_user_id, created_at, updated_at, completed_at, reverted_at`

func (r *PostgresImportRepository) FindLiveByKey(ctx context.Context, solutionID, sourceInstance, companyRef string) (*entity.Import, error) {
	return r.findOne(ctx, `SELECT `+importColumns+` FROM solution_imports
		WHERE solution_id = $1 AND source_instance = $2 AND company_ref = $3 AND status IN ('applied', 'completed')`,
		solutionID, sourceInstance, companyRef)
}

func (r *PostgresImportRepository) FindByID(ctx context.Context, solutionID, id string) (*entity.Import, error) {
	return r.findOne(ctx, `SELECT `+importColumns+` FROM solution_imports WHERE id = $1 AND solution_id = $2`, id, solutionID)
}

func (r *PostgresImportRepository) FindByIDForUpdate(ctx context.Context, solutionID, id string) (*entity.Import, error) {
	return r.findOne(ctx, `SELECT `+importColumns+` FROM solution_imports WHERE id = $1 AND solution_id = $2 FOR UPDATE`, id, solutionID)
}

func (r *PostgresImportRepository) findOne(ctx context.Context, q string, args ...any) (*entity.Import, error) {
	var (
		i            entity.Import
		mode, status string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, args...).Scan(&i.ID, &i.SolutionID, &i.SourceSystem,
		&i.SourceInstance, &i.CompanyRef, &i.CompanyID, &mode, &status, &i.LastBundleHash, &i.LastExportedAt,
		&i.Actor.ClientID, &i.Actor.UserID, &i.CreatedAt, &i.UpdatedAt, &i.CompletedAt, &i.RevertedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeImportNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	i.Mode, i.Status = vo.Mode(mode), entity.Status(status)
	i.LastExportedAt = i.LastExportedAt.UTC()
	return &i, nil
}

func (r *PostgresImportRepository) Save(ctx context.Context, i *entity.Import) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO solution_imports (`+importColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		i.ID, i.SolutionID, i.SourceSystem, i.SourceInstance, i.CompanyRef, i.CompanyID, string(i.Mode), string(i.Status),
		i.LastBundleHash, i.LastExportedAt, i.Actor.ClientID, i.Actor.UserID, i.CreatedAt, i.UpdatedAt, i.CompletedAt, i.RevertedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domainerr.New(constant.CodeImportCompanyTaken)
		}
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresImportRepository) Update(ctx context.Context, i *entity.Import) error {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		UPDATE solution_imports SET status = $2, last_bundle_hash = $3, last_exported_at = $4,
			updated_at = $5, completed_at = $6, reverted_at = $7
		WHERE id = $1`,
		i.ID, string(i.Status), i.LastBundleHash, i.LastExportedAt, i.UpdatedAt, i.CompletedAt, i.RevertedAt)
	if err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	} else if n == 0 {
		return domainerr.New(constant.CodeImportNotFound)
	}
	return nil
}

func (r *PostgresImportRepository) AppendRun(ctx context.Context, run *entity.Run) error {
	counts, err := json.Marshal(nonNilCounts(run.Counts))
	if err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	warnings, err := json.Marshal(nonNilWarnings(run.Warnings))
	if err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	err = execFromContext(ctx, r.db).QueryRowContext(ctx, `
		INSERT INTO solution_import_runs (import_id, run, bundle_hash, schema_version, exported_at, counts, warnings,
			actor_client_id, actor_user_id, created_at)
		SELECT $1, COALESCE(MAX(run), 0) + 1, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8, $9
		FROM solution_import_runs WHERE import_id = $1
		RETURNING run`,
		run.ImportID, run.BundleHash, run.SchemaVersion, run.ExportedAt, string(counts), string(warnings),
		run.Actor.ClientID, run.Actor.UserID, run.CreatedAt).Scan(&run.Run)
	if err != nil {
		if isForeignKeyViolation(err) {
			return domainerr.New(constant.CodeImportNotFound)
		}
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresImportRepository) LastRun(ctx context.Context, importID string) (*entity.Run, error) {
	var (
		run              entity.Run
		counts, warnings []byte
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT import_id, run, bundle_hash, schema_version, exported_at, counts, warnings, actor_client_id, actor_user_id, created_at
		FROM solution_import_runs WHERE import_id = $1 ORDER BY run DESC LIMIT 1`, importID,
	).Scan(&run.ImportID, &run.Run, &run.BundleHash, &run.SchemaVersion, &run.ExportedAt, &counts, &warnings,
		&run.Actor.ClientID, &run.Actor.UserID, &run.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeImportNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	if err := json.Unmarshal(counts, &run.Counts); err != nil {
		return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	if err := json.Unmarshal(warnings, &run.Warnings); err != nil {
		return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	run.ExportedAt = run.ExportedAt.UTC()
	return &run, nil
}

func nonNilCounts(c map[string]map[string]int) map[string]map[string]int {
	if c == nil {
		return map[string]map[string]int{}
	}
	return c
}

func nonNilWarnings(w vo.FieldErrors) vo.FieldErrors {
	if w == nil {
		return vo.FieldErrors{}
	}
	return w
}

// ── External refs ───────────────────────────────────────────────────────────

// PostgresExternalRefRepository implements repository.ExternalRefRepository.
type PostgresExternalRefRepository struct {
	db *sql.DB
}

func NewPostgresExternalRefRepository(db *sql.DB) *PostgresExternalRefRepository {
	return &PostgresExternalRefRepository{db: db}
}

const externalRefColumns = `solution_id, source_instance, entity_type, external_ref, platform_id, origin, identity_hash,
	applied_hashes, import_id, created_at, updated_at`

func (r *PostgresExternalRefRepository) FindMany(ctx context.Context, solutionID, sourceInstance string, t entity.EntityType, refs []string) (map[string]*entity.ExternalRef, error) {
	out := make(map[string]*entity.ExternalRef, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	list, err := r.query(ctx, `SELECT `+externalRefColumns+` FROM external_refs
		WHERE solution_id = $1 AND source_instance = $2 AND entity_type = $3 AND external_ref = ANY($4::text[])`,
		solutionID, sourceInstance, string(t), refs)
	if err != nil {
		return nil, err
	}
	for _, ref := range list {
		out[ref.ExternalRef] = ref
	}
	return out, nil
}

func (r *PostgresExternalRefRepository) FindByImport(ctx context.Context, importID string) ([]*entity.ExternalRef, error) {
	return r.query(ctx, `SELECT `+externalRefColumns+` FROM external_refs WHERE import_id = $1
		ORDER BY entity_type, external_ref`, importID)
}

// Upsert menulis per baris agar pelanggaran unique platform_id dapat dipetakan tepat. Jumlah baris
// dibatasi ukuran bundle; dipanggil di dalam transaksi impor.
func (r *PostgresExternalRefRepository) Upsert(ctx context.Context, refs []*entity.ExternalRef) error {
	ex := execFromContext(ctx, r.db)
	for _, ref := range refs {
		hashes, err := json.Marshal(nonNilHashes(ref.AppliedHashes))
		if err != nil {
			return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
		}
		// platform_id ref yang sudah ada tidak boleh berganti: ref lama untuk entitas lain = konflik.
		res, err := ex.ExecContext(ctx, `
			INSERT INTO external_refs (`+externalRefColumns+`)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $10)
			ON CONFLICT (solution_id, source_instance, entity_type, external_ref) DO UPDATE
				SET identity_hash = EXCLUDED.identity_hash, applied_hashes = EXCLUDED.applied_hashes,
					import_id = EXCLUDED.import_id, updated_at = EXCLUDED.updated_at
				WHERE external_refs.platform_id = EXCLUDED.platform_id`,
			ref.SolutionID, ref.SourceInstance, string(ref.EntityType), ref.ExternalRef, ref.PlatformID, string(ref.Origin),
			ref.IdentityHash, string(hashes), ref.ImportID, ref.UpdatedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return domainerr.New(constant.CodeImportRefConflict)
			}
			if isForeignKeyViolation(err) {
				return domainerr.New(constant.CodeImportNotFound)
			}
			return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
		} else if n == 0 {
			return domainerr.New(constant.CodeImportRefConflict)
		}
	}
	return nil
}

func (r *PostgresExternalRefRepository) Delete(ctx context.Context, solutionID, sourceInstance string, t entity.EntityType, refs []string) error {
	if len(refs) == 0 {
		return nil
	}
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `DELETE FROM external_refs
		WHERE solution_id = $1 AND source_instance = $2 AND entity_type = $3 AND external_ref = ANY($4::text[])`,
		solutionID, sourceInstance, string(t), refs); err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresExternalRefRepository) DeleteByImport(ctx context.Context, importID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `DELETE FROM external_refs WHERE import_id = $1`, importID); err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresExternalRefRepository) ReleaseByImport(ctx context.Context, importID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		DELETE FROM external_refs WHERE import_id = $1 AND NOT (entity_type = 'user' AND origin = 'created')`, importID); err != nil {
		return domainerr.Wrap(constant.CodeImportPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresExternalRefRepository) query(ctx context.Context, q string, args ...any) ([]*entity.ExternalRef, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	defer rows.Close()
	var out []*entity.ExternalRef
	for rows.Next() {
		var (
			ref           entity.ExternalRef
			typ, origin   string
			appliedHashes []byte
		)
		if err := rows.Scan(&ref.SolutionID, &ref.SourceInstance, &typ, &ref.ExternalRef, &ref.PlatformID, &origin,
			&ref.IdentityHash, &appliedHashes, &ref.ImportID, &ref.CreatedAt, &ref.UpdatedAt); err != nil {
			return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
		}
		if err := json.Unmarshal(appliedHashes, &ref.AppliedHashes); err != nil {
			return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
		}
		ref.EntityType, ref.Origin = entity.EntityType(typ), entity.Origin(origin)
		out = append(out, &ref)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	return out, nil
}

func nonNilHashes(h map[string]string) map[string]string {
	if h == nil {
		return map[string]string{}
	}
	return h
}

func (r *PostgresImportRepository) HasForeignEvents(ctx context.Context, companyID, importID string, since time.Time) (bool, error) {
	var ok bool
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM events WHERE company_id = $1 AND occurred_at >= $3
			AND (payload->>'import_id') IS DISTINCT FROM $2)`,
		companyID, importID, since).Scan(&ok)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeImportQueryFailed, err)
	}
	return ok, nil
}
