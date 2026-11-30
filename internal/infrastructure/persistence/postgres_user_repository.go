package persistence

import (
	"context"
	"database/sql"
	"errors"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/valueobject"
)

// PostgresUserRepository implements repository.UserRepository.
type PostgresUserRepository struct {
	db *sql.DB
}

func NewPostgresUserRepository(db *sql.DB) *PostgresUserRepository {
	return &PostgresUserRepository{db: db}
}

const userColumns = `id, email, name, password_hash, status, is_platform_admin, created_at, updated_at, email_verified_at, phone, username`

func (r *PostgresUserRepository) Save(ctx context.Context, u *entity.User) error {
	const q = `
		INSERT INTO users (id, email, name, password_hash, status, is_platform_admin, created_at, updated_at, email_verified_at,
			phone, username)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (id) DO UPDATE SET
			email = EXCLUDED.email,
			name = EXCLUDED.name,
			password_hash = EXCLUDED.password_hash,
			status = EXCLUDED.status,
			is_platform_admin = EXCLUDED.is_platform_admin,
			email_verified_at = EXCLUDED.email_verified_at,
			phone = EXCLUDED.phone,
			username = EXCLUDED.username
		RETURNING created_at, updated_at`

	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q,
		u.ID, u.Email.Ptr(), u.Name, u.PasswordHash, u.Status.String(), u.IsPlatformAdmin, u.CreatedAt, u.UpdatedAt, u.EmailVerifiedAt,
		u.Phone.Ptr(), u.Username.Ptr(),
	).Scan(&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			switch constraintName(err) {
			case "uq_users_phone":
				return domainerr.New(constant.CodeUserPhoneDuplicate)
			case "uq_users_username":
				return domainerr.New(constant.CodeUserUsernameDuplicate)
			}
			return domainerr.New(constant.CodeUserEmailDuplicate)
		}
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresUserRepository) FindByID(ctx context.Context, id string) (*entity.User, error) {
	return r.findOne(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
}

func (r *PostgresUserRepository) FindByIDForShare(ctx context.Context, id string) (*entity.User, error) {
	return r.findOne(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1 FOR SHARE`, id)
}

func (r *PostgresUserRepository) FindByIDForUpdate(ctx context.Context, id string) (*entity.User, error) {
	return r.findOne(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1 FOR UPDATE`, id)
}

func (r *PostgresUserRepository) FindByPhone(ctx context.Context, phone valueobject.Phone) (*entity.User, error) {
	return r.findOne(ctx, `SELECT `+userColumns+` FROM users WHERE phone = $1`, phone.Value())
}

func (r *PostgresUserRepository) FindByUsername(ctx context.Context, username valueobject.Username) (*entity.User, error) {
	return r.findOne(ctx, `SELECT `+userColumns+` FROM users WHERE username = $1`, username.Value())
}

func (r *PostgresUserRepository) FindByEmail(ctx context.Context, email string) (*entity.User, error) {
	normalized, err := valueobject.NewEmail(email)
	if err != nil {
		return nil, domainerr.New(constant.CodeUserNotFound)
	}
	return r.findOne(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, normalized.Value())
}

func (r *PostgresUserRepository) findOne(ctx context.Context, q string, args ...any) (*entity.User, error) {
	var (
		u                      entity.User
		status                 string
		email, phone, username *string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, args...).
		Scan(&u.ID, &email, &u.Name, &u.PasswordHash, &status, &u.IsPlatformAdmin, &u.CreatedAt, &u.UpdatedAt, &u.EmailVerifiedAt, &phone, &username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeUserNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	if email != nil {
		if u.Email, err = valueobject.NewEmail(*email); err != nil {
			return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
		}
	}
	if phone != nil {
		if u.Phone, err = valueobject.PhoneFromE164(*phone); err != nil {
			return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
		}
	}
	if username != nil {
		if u.Username, err = valueobject.NewUsername(*username); err != nil {
			return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
		}
	}
	if u.Status, err = valueobject.NewUserStatus(status); err != nil {
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	return &u, nil
}

func (r *PostgresUserRepository) SetLastCompany(ctx context.Context, userID, companyID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`UPDATE users SET last_company_id = $2 WHERE id = $1 AND last_company_id IS DISTINCT FROM $2::uuid`, userID, companyID); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresUserRepository) LastCompany(ctx context.Context, userID string) (*string, error) {
	var id *string
	if err := execFromContext(ctx, r.db).QueryRowContext(ctx, `SELECT last_company_id FROM users WHERE id = $1`, userID).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeUserNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	return id, nil
}
