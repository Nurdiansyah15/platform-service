package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/usage/constant"
	"platform-service/internal/domain/usage/entity"
	"platform-service/internal/domain/usage/valueobject"
)

// PostgresUsageRecordRepository implements repository.UsageRecordRepository.
type PostgresUsageRecordRepository struct {
	db *sql.DB
}

func NewPostgresUsageRecordRepository(db *sql.DB) *PostgresUsageRecordRepository {
	return &PostgresUsageRecordRepository{db: db}
}

func (r *PostgresUsageRecordRepository) Insert(ctx context.Context, u *entity.UsageRecord) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO usage_records (id, company_id, solution_id, benefit_id, mode, quantity, idempotency_key,
			reported_by_client_id, occurred_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9, $10)`,
		u.ID, u.CompanyID, u.SolutionID, u.BenefitID, string(u.Mode), u.Quantity.String(), u.IdempotencyKey.Value(),
		u.ReportedByClientID, u.OccurredAt, u.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domainerr.New(constant.CodeUsageDuplicateKey)
		}
		return domainerr.Wrap(constant.CodeUsagePersistenceFailed, err)
	}
	return nil
}

func (r *PostgresUsageRecordRepository) FindByIdempotencyKey(ctx context.Context, solutionID, key string) (*entity.UsageRecord, error) {
	var (
		u                  entity.UsageRecord
		mode, qty, idemKey string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT id, company_id, solution_id, benefit_id, mode, quantity::text, idempotency_key, reported_by_client_id,
			occurred_at, created_at
		FROM usage_records WHERE solution_id = $1 AND idempotency_key = $2`, solutionID, key,
	).Scan(&u.ID, &u.CompanyID, &u.SolutionID, &u.BenefitID, &mode, &qty, &idemKey, &u.ReportedByClientID, &u.OccurredAt, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeUsageRecordNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	u.Mode = valueobject.Mode(mode)
	if u.Quantity, err = valueobject.NewQuantity(qty); err != nil {
		return nil, domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	if u.IdempotencyKey, err = valueobject.NewIdempotencyKey(idemKey); err != nil {
		return nil, domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	return &u, nil
}

// PostgresCompanyUsageRepository implements repository.CompanyUsageRepository.
type PostgresCompanyUsageRepository struct {
	db *sql.DB
}

func NewPostgresCompanyUsageRepository(db *sql.DB) *PostgresCompanyUsageRepository {
	return &PostgresCompanyUsageRepository{db: db}
}

const companyUsageColumns = `company_id, solution_id, benefit_id, period_start, period_end, used::text, last_occurred_at, updated_at`

func (r *PostgresCompanyUsageRepository) AddDelta(ctx context.Context, u *entity.UsageRecord, p entity.Period) (*entity.CompanyUsage, error) {
	// Upsert atomik: aman untuk laporan paralel tanpa lock eksplisit.
	return r.scan(execFromContext(ctx, r.db).QueryRowContext(ctx, `
		INSERT INTO company_usage (company_id, solution_id, benefit_id, period_start, period_end, used, last_occurred_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, NOW())
		ON CONFLICT (company_id, benefit_id, period_start) DO UPDATE SET
			used = company_usage.used + EXCLUDED.used,
			last_occurred_at = GREATEST(company_usage.last_occurred_at, EXCLUDED.last_occurred_at),
			updated_at = NOW()
		RETURNING `+companyUsageColumns+`, (used - $6::numeric)::text`,
		u.CompanyID, u.SolutionID, u.BenefitID, p.Start, p.End, u.Quantity.String(), u.OccurredAt))
}

func (r *PostgresCompanyUsageRepository) SetAbsolute(ctx context.Context, u *entity.UsageRecord, p entity.Period) (*entity.CompanyUsage, error) {
	exec := execFromContext(ctx, r.db)
	// Baris dibuat bila belum ada lalu dikunci, agar nilai sebelumnya pasti (laporan paralel berurutan).
	if _, err := exec.ExecContext(ctx, `
		INSERT INTO company_usage (company_id, solution_id, benefit_id, period_start, period_end)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, u.CompanyID, u.SolutionID, u.BenefitID, p.Start, p.End); err != nil {
		return nil, domainerr.Wrap(constant.CodeUsagePersistenceFailed, err)
	}
	prev, err := r.scan(exec.QueryRowContext(ctx, `SELECT `+companyUsageColumns+`, used::text FROM company_usage
		WHERE company_id = $1 AND benefit_id = $2 AND period_start = $3 FOR UPDATE`, u.CompanyID, u.BenefitID, p.Start))
	if err != nil {
		return nil, err
	}
	// Laporan gauge yang lebih lama dari yang sudah diterapkan diabaikan (urutan tidak dijamin).
	if prev.LastOccurredAt != nil && u.OccurredAt.Before(*prev.LastOccurredAt) {
		return prev, nil
	}
	return r.scan(exec.QueryRowContext(ctx, `
		UPDATE company_usage SET used = $4::numeric, last_occurred_at = $5, updated_at = NOW()
		WHERE company_id = $1 AND benefit_id = $2 AND period_start = $3
		RETURNING `+companyUsageColumns+`, $6::text`,
		u.CompanyID, u.BenefitID, p.Start, u.Quantity.String(), u.OccurredAt, prev.Used))
}

// Get mengembalikan (nil, nil) bila belum ada pemakaian pada periode tersebut.
func (r *PostgresCompanyUsageRepository) Get(ctx context.Context, companyID, benefitID string, periodStart time.Time) (*entity.CompanyUsage, error) {
	tu, err := r.scan(execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT `+companyUsageColumns+`, used::text FROM company_usage WHERE company_id = $1 AND benefit_id = $2 AND period_start = $3`, companyID, benefitID, periodStart))
	if err != nil && errors.Is(errors.Unwrap(err), sql.ErrNoRows) {
		return nil, nil
	}
	return tu, err
}

func (r *PostgresCompanyUsageRepository) scan(row *sql.Row) (*entity.CompanyUsage, error) {
	var tu entity.CompanyUsage
	err := row.Scan(&tu.CompanyID, &tu.SolutionID, &tu.BenefitID, &tu.Period.Start, &tu.Period.End, &tu.Used, &tu.LastOccurredAt, &tu.UpdatedAt, &tu.Previous)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	return &tu, nil
}

// PostgresPlatformUsageRepository implements repository.PlatformUsageRepository.
type PostgresPlatformUsageRepository struct {
	db *sql.DB
}

func NewPostgresPlatformUsageRepository(db *sql.DB) *PostgresPlatformUsageRepository {
	return &PostgresPlatformUsageRepository{db: db}
}

// seatHolders — user yang menempati kursi ($1 = company, $2 = solution).
const seatHolders = `
	FROM user_role_assignments a
	JOIN roles r ON r.id = a.role_id AND r.solution_id = $2 AND r.deleted_at IS NULL
	JOIN company_members m ON m.company_id = a.company_id AND m.user_id = a.user_id AND m.status <> 'inactive'
	WHERE a.company_id = $1`

func (r *PostgresPlatformUsageRepository) Members(ctx context.Context, companyID, solutionID string) (int64, error) {
	var n int64
	err := r.row(ctx, &n, `SELECT COUNT(DISTINCT a.user_id)`+seatHolders, companyID, solutionID)
	return n, err
}

func (r *PostgresPlatformUsageRepository) Branches(ctx context.Context, companyID string) (int64, error) {
	var n int64
	err := r.row(ctx, &n, `SELECT COUNT(*) FROM branches WHERE company_id = $1 AND deleted_at IS NULL`, companyID)
	return n, err
}

func (r *PostgresPlatformUsageRepository) IsCounted(ctx context.Context, companyID, solutionID, userID string) (bool, error) {
	var ok bool
	err := r.row(ctx, &ok, `SELECT EXISTS (SELECT 1`+seatHolders+` AND a.user_id = $3)`, companyID, solutionID, userID)
	return ok, err
}

func (r *PostgresPlatformUsageRepository) LockSeats(ctx context.Context, companyID, solutionID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('seats:' || $1::uuid::text || ':' || $2::uuid::text, 0))`, companyID, solutionID); err != nil {
		return domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	return nil
}

func (r *PostgresPlatformUsageRepository) SeatsEnforced(ctx context.Context, solutionID string) (bool, error) {
	var ok bool
	err := r.row(ctx, &ok, `SELECT EXISTS (SELECT 1 FROM solutions WHERE id = $1 AND access_mode = 'subscription')`, solutionID)
	return ok, err
}

func (r *PostgresPlatformUsageRepository) SolutionBranches(ctx context.Context, companyID, solutionID string) (int64, error) {
	var n int64
	err := r.row(ctx, &n, `
		SELECT CASE WHEN s.access_mode = 'subscription' THEN
			(SELECT COUNT(*) FROM solution_branches sb JOIN branches b ON b.id = sb.branch_id AND b.deleted_at IS NULL
				WHERE sb.company_id = $1 AND sb.solution_id = s.id)
		ELSE (SELECT COUNT(*) FROM branches WHERE company_id = $1 AND deleted_at IS NULL) END
		FROM solutions s WHERE s.id = $2`, companyID, solutionID)
	return n, err
}

func (r *PostgresPlatformUsageRepository) LockBranches(ctx context.Context, companyID, solutionID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended('branches:' || $1::uuid::text || ':' || $2::uuid::text, 0))`, companyID, solutionID); err != nil {
		return domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	return nil
}

// solutionLimitsBranches — solution %[1]s membatasi cabang aktif: menegakkan batas langganan dan punya
// benefit platform.branches hard yang active. Dipakai juga pemilihan cabang sesi dan daftar solution ber-batas.
var solutionLimitsBranches = `EXISTS (SELECT 1 FROM solutions lim_s JOIN benefits lim_b ON lim_b.solution_id = lim_s.id
	WHERE lim_s.id = %[1]s AND lim_s.access_mode = 'subscription'
	  AND lim_b.usage_source = 'platform.branches' AND lim_b.enforcement = 'hard' AND lim_b.status = 'active')`

func (r *PostgresPlatformUsageRepository) BranchesLimited(ctx context.Context, solutionID string) (bool, error) {
	var ok bool
	err := r.row(ctx, &ok, `SELECT `+sprintf(solutionLimitsBranches, "$1"), solutionID)
	return ok, err
}

func (r *PostgresPlatformUsageRepository) row(ctx context.Context, dst any, q string, args ...any) error {
	if err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, args...).Scan(dst); err != nil {
		return domainerr.Wrap(constant.CodeUsageQueryFailed, err)
	}
	return nil
}
