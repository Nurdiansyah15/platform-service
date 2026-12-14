package persistence

import (
	"context"
	"database/sql"
	"errors"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
	"platform-service/internal/domain/organization/valueobject"
)

// PostgresCompanyRepository implements repository.CompanyRepository (company = entitas tertinggi).
type PostgresCompanyRepository struct {
	db *sql.DB
}

func NewPostgresCompanyRepository(db *sql.DB) *PostgresCompanyRepository {
	return &PostgresCompanyRepository{db: db}
}

func (r *PostgresCompanyRepository) Save(ctx context.Context, c *entity.Company) error {
	const q = `
		INSERT INTO companies (id, name, slug, status, created_at, updated_at, timezone)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			slug = EXCLUDED.slug,
			status = EXCLUDED.status,
			timezone = EXCLUDED.timezone
		RETURNING created_at, updated_at`

	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q,
		c.ID, c.Name, c.Slug.Value(), c.Status.String(), c.CreatedAt, c.UpdatedAt, c.Timezone,
	).Scan(&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domainerr.New(constant.CodeCompanySlugDuplicate)
		}
		return domainerr.Wrap(constant.CodeCompanyPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresCompanyRepository) Lock(ctx context.Context, id string) error {
	var locked string
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `SELECT id FROM companies WHERE id = $1 FOR NO KEY UPDATE`, id).Scan(&locked)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainerr.New(constant.CodeCompanyNotFound)
		}
		return domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	return nil
}

func (r *PostgresCompanyRepository) SlugsWithPrefix(ctx context.Context, base string) ([]string, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		`SELECT slug FROM companies WHERE slug = $1 OR starts_with(slug, $1 || '-')`, base)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresCompanyRepository) FindByID(ctx context.Context, id string) (*entity.Company, error) {
	var (
		c            entity.Company
		slug, status string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT id, name, slug, status, created_at, updated_at, timezone FROM companies WHERE id = $1`, id,
	).Scan(&c.ID, &c.Name, &slug, &status, &c.CreatedAt, &c.UpdatedAt, &c.Timezone)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeCompanyNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	if c.Slug, err = valueobject.NewSlug(slug); err != nil {
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	if c.Status, err = valueobject.NewCompanyStatus(status); err != nil {
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	return &c, nil
}

// PostgresCompanyMemberRepository implements repository.CompanyMemberRepository.
type PostgresCompanyMemberRepository struct {
	db *sql.DB
}

func NewPostgresCompanyMemberRepository(db *sql.DB) *PostgresCompanyMemberRepository {
	return &PostgresCompanyMemberRepository{db: db}
}

func (r *PostgresCompanyMemberRepository) Save(ctx context.Context, m *entity.CompanyMember) error {
	const q = `
		INSERT INTO company_members (company_id, user_id, status, joined_at, invited_by, invited_at, invitation_expires_at, created_account)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (company_id, user_id) DO UPDATE SET
			status = EXCLUDED.status,
			joined_at = EXCLUDED.joined_at,
			invited_by = EXCLUDED.invited_by,
			invited_at = EXCLUDED.invited_at,
			invitation_expires_at = EXCLUDED.invitation_expires_at,
			created_account = EXCLUDED.created_account`

	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, q, m.CompanyID, m.UserID, m.Status.String(), m.JoinedAt,
		m.InvitedBy, m.InvitedAt, m.InvitationExpiresAt, m.CreatedAccount); err != nil {
		return domainerr.Wrap(constant.CodeCompanyPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresCompanyMemberRepository) Find(ctx context.Context, companyID, userID string) (*entity.CompanyMember, error) {
	return r.find(ctx, companyID, userID, "")
}

func (r *PostgresCompanyMemberRepository) FindForUpdate(ctx context.Context, companyID, userID string) (*entity.CompanyMember, error) {
	return r.find(ctx, companyID, userID, " FOR NO KEY UPDATE")
}

func (r *PostgresCompanyMemberRepository) find(ctx context.Context, companyID, userID, lock string) (*entity.CompanyMember, error) {
	var (
		m      entity.CompanyMember
		status string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT company_id, user_id, status, joined_at, invited_by, invited_at, invitation_expires_at, created_account
		 FROM company_members WHERE company_id = $1 AND user_id = $2`+lock,
		companyID, userID,
	).Scan(&m.CompanyID, &m.UserID, &status, &m.JoinedAt, &m.InvitedBy, &m.InvitedAt, &m.InvitationExpiresAt, &m.CreatedAccount)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeMemberNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	if m.Status, err = valueobject.NewMemberStatus(status); err != nil {
		return nil, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	return &m, nil
}

// PostgresBranchRepository implements repository.BranchRepository.
type PostgresBranchRepository struct {
	db *sql.DB
}

func NewPostgresBranchRepository(db *sql.DB) *PostgresBranchRepository {
	return &PostgresBranchRepository{db: db}
}

func (r *PostgresBranchRepository) Save(ctx context.Context, b *entity.Branch) error {
	const q = `
		INSERT INTO branches (id, company_id, name, code, status, created_at, updated_at, deleted_at, timezone)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			code = EXCLUDED.code,
			status = EXCLUDED.status,
			deleted_at = EXCLUDED.deleted_at,
			timezone = EXCLUDED.timezone
		RETURNING created_at, updated_at`

	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q,
		b.ID, b.CompanyID, b.Name, b.Code.Value(), b.Status.String(), b.CreatedAt, b.UpdatedAt, b.DeletedAt, b.Timezone,
	).Scan(&b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domainerr.New(constant.CodeBranchCodeDuplicate)
		}
		return domainerr.Wrap(constant.CodeOrgPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresBranchRepository) FindByID(ctx context.Context, id string) (*entity.Branch, error) {
	var (
		b            entity.Branch
		code, status string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT id, company_id, name, code, status, created_at, updated_at, deleted_at, timezone
		FROM branches WHERE id = $1 AND deleted_at IS NULL`, id,
	).Scan(&b.ID, &b.CompanyID, &b.Name, &code, &status, &b.CreatedAt, &b.UpdatedAt, &b.DeletedAt, &b.Timezone)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeBranchNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	if b.Code, err = valueobject.NewOrgCode(code); err != nil {
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	if b.Status, err = valueobject.NewOrgStatus(status); err != nil {
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	return &b, nil
}

func (r *PostgresBranchRepository) FindByCodes(ctx context.Context, companyID string, codes []string) (map[string]*entity.Branch, error) {
	out := map[string]*entity.Branch{}
	if len(codes) == 0 {
		return out, nil
	}
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		SELECT id, company_id, name, code, status, created_at, updated_at, deleted_at, timezone
		FROM branches WHERE company_id = $1 AND code = ANY($2) AND deleted_at IS NULL`, companyID, codes)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			b            entity.Branch
			code, status string
		)
		if err := rows.Scan(&b.ID, &b.CompanyID, &b.Name, &code, &status, &b.CreatedAt, &b.UpdatedAt, &b.DeletedAt, &b.Timezone); err != nil {
			return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
		}
		if b.Code, err = valueobject.NewOrgCode(code); err != nil {
			return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
		}
		if b.Status, err = valueobject.NewOrgStatus(status); err != nil {
			return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
		}
		out[code] = &b
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	return out, nil
}

// HasActiveAccess dipanggil di setiap request ber-cid, jadi cukup satu query.
func (r *PostgresCompanyMemberRepository) HasActiveAccess(ctx context.Context, companyID, userID string) (bool, error) {
	var ok bool
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM company_members m JOIN companies c ON c.id = m.company_id
			WHERE m.company_id = $1 AND m.user_id = $2 AND m.status = 'active' AND c.status = 'active')`,
		companyID, userID).Scan(&ok)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	return ok, nil
}

func (r *PostgresCompanyMemberRepository) HasOtherMembership(ctx context.Context, userID, companyID string) (bool, error) {
	var ok bool
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM company_members WHERE user_id = $1 AND company_id <> $2 AND status <> 'inactive'
			AND NOT (status = 'invited' AND COALESCE(invitation_expires_at < NOW(), FALSE)))`,
		userID, companyID).Scan(&ok)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeCompanyQueryFailed, err)
	}
	return ok, nil
}
