package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/valueobject"
)

// PostgresEmailRegistrationRepository implements repository.EmailRegistrationRepository.
type PostgresEmailRegistrationRepository struct {
	db *sql.DB
}

func NewPostgresEmailRegistrationRepository(db *sql.DB) *PostgresEmailRegistrationRepository {
	return &PostgresEmailRegistrationRepository{db: db}
}

const emailRegistrationColumns = `id, email, token_hash, solution_id, expires_at, created_at`

func (r *PostgresEmailRegistrationRepository) Create(ctx context.Context, e *entity.EmailRegistration) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`INSERT INTO email_registrations (`+emailRegistrationColumns+`) VALUES ($1, $2, $3, $4, $5, $6)`,
		e.ID, e.Email.Value(), e.TokenHash, e.SolutionID, e.ExpiresAt, e.CreatedAt); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresEmailRegistrationRepository) FindValid(ctx context.Context, hash string, now time.Time) (*entity.EmailRegistration, error) {
	return r.one(ctx, `SELECT `+emailRegistrationColumns+` FROM email_registrations
		WHERE token_hash = $1 AND expires_at > $2`, hash, now.UTC())
}

func (r *PostgresEmailRegistrationRepository) Consume(ctx context.Context, hash string, now time.Time) (*entity.EmailRegistration, error) {
	e, err := r.one(ctx, `DELETE FROM email_registrations
		WHERE token_hash = $1 AND expires_at > $2 RETURNING `+emailRegistrationColumns, hash, now.UTC())
	if err != nil {
		return nil, err
	}
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`DELETE FROM email_registrations WHERE email = $1`, e.Email.Value()); err != nil {
		return nil, domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return e, nil
}

func (r *PostgresEmailRegistrationRepository) one(ctx context.Context, q string, args ...any) (*entity.EmailRegistration, error) {
	var (
		e     entity.EmailRegistration
		email string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, args...).Scan(&e.ID, &email, &e.TokenHash, &e.SolutionID, &e.ExpiresAt, &e.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeUserTokenInvalid)
		}
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	if e.Email, err = valueobject.NewEmail(email); err != nil {
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	return &e, nil
}
