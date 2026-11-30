package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"platform-service/internal/domain/authz/constant"
	"platform-service/internal/domain/authz/entity"
	"platform-service/internal/domain/authz/valueobject"
	domainerr "platform-service/internal/domain/errors"
)

// PostgresRoleAssignmentRepository implements repository.RoleAssignmentRepository.
type PostgresRoleAssignmentRepository struct {
	db *sql.DB
}

func NewPostgresRoleAssignmentRepository(db *sql.DB) *PostgresRoleAssignmentRepository {
	return &PostgresRoleAssignmentRepository{db: db}
}

func (r *PostgresRoleAssignmentRepository) Create(ctx context.Context, a *entity.RoleAssignment) error {
	created, err := r.CreateIfAbsent(ctx, a)
	if err != nil {
		return err
	}
	if !created {
		return domainerr.New(constant.CodeAssignmentDuplicate)
	}
	return nil
}

func (r *PostgresRoleAssignmentRepository) CreateIfAbsent(ctx context.Context, a *entity.RoleAssignment) (bool, error) {
	scopes, err := jsonObject(a.Scopes)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	labels, err := jsonObject(a.Labels)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	res, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO user_role_assignments (id, company_id, user_id, role_id, scope_values, scope_labels, created_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7)
		ON CONFLICT ON CONSTRAINT uq_user_role_assignments DO NOTHING`,
		a.ID, a.CompanyID, a.UserID, a.RoleID, scopes, labels, a.CreatedAt)
	if err != nil {
		if isForeignKeyViolation(err) {
			return false, domainerr.New(constant.CodeAssignmentNotMember)
		}
		return false, domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	return n > 0, nil
}

const assignmentSelect = `
	SELECT ura.id, ura.company_id, ura.user_id, ura.role_id, ura.scope_values, ura.scope_labels, ura.created_at,
		r.solution_id, r.code
	FROM user_role_assignments ura
	JOIN roles r ON r.id = ura.role_id `

func scanAssignment(row interface{ Scan(dest ...any) error }) (*entity.RoleAssignment, error) {
	var (
		a              entity.RoleAssignment
		scopes, labels []byte
	)
	if err := row.Scan(&a.ID, &a.CompanyID, &a.UserID, &a.RoleID, &scopes, &labels, &a.CreatedAt,
		&a.Role.SolutionID, &a.Role.Code); err != nil {
		return nil, err
	}
	var err error
	if a.Scopes, err = parseJSONObject(scopes); err != nil {
		return nil, err
	}
	if a.Labels, err = parseJSONObject(labels); err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *PostgresRoleAssignmentRepository) FindByID(ctx context.Context, id string) (*entity.RoleAssignment, error) {
	a, err := scanAssignment(execFromContext(ctx, r.db).QueryRowContext(ctx, assignmentSelect+`WHERE ura.id = $1`, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeAssignmentNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return a, nil
}

func (r *PostgresRoleAssignmentRepository) ListByMember(ctx context.Context, companyID, userID, solutionID string) ([]*entity.RoleAssignment, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		assignmentSelect+`WHERE ura.company_id = $1 AND ura.user_id = $2 AND r.solution_id = $3 ORDER BY ura.role_id, ura.id`,
		companyID, userID, solutionID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	defer rows.Close()
	var out []*entity.RoleAssignment
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresRoleAssignmentRepository) ListHolders(ctx context.Context, roleID string) ([]entity.RoleHolder, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		`SELECT DISTINCT company_id, user_id FROM user_role_assignments WHERE role_id = $1 ORDER BY company_id, user_id`, roleID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	defer rows.Close()
	var out []entity.RoleHolder
	for rows.Next() {
		var h entity.RoleHolder
		if err := rows.Scan(&h.CompanyID, &h.UserID); err != nil {
			return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresRoleAssignmentRepository) IsLastActiveHolder(ctx context.Context, roleID, companyID, userID string) (bool, error) {
	var last bool
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT COALESCE(BOOL_OR(holder = $3), FALSE) AND COUNT(*) FILTER (WHERE holder <> $3) = 0
		FROM (
			SELECT DISTINCT ura.user_id AS holder
			FROM user_role_assignments ura
			JOIN company_members m ON m.company_id = ura.company_id AND m.user_id = ura.user_id AND m.status = 'active'
			JOIN users u ON u.id = ura.user_id AND u.status = 'active'
			WHERE ura.role_id = $1 AND ura.company_id = $2) h`, roleID, companyID, userID).Scan(&last)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return last, nil
}

func (r *PostgresRoleAssignmentRepository) HasAny(ctx context.Context, roleID string) (bool, error) {
	var ok bool
	if err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM user_role_assignments WHERE role_id = $1)`, roleID).Scan(&ok); err != nil {
		return false, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return ok, nil
}

func (r *PostgresRoleAssignmentRepository) Delete(ctx context.Context, id string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `DELETE FROM user_role_assignments WHERE id = $1`, id); err != nil {
		return domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresRoleAssignmentRepository) DeleteByScope(ctx context.Context, scopeType, scopeID string) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`DELETE FROM user_role_assignments WHERE scope_values @> jsonb_build_object($1::text, $2::text)`, scopeType, scopeID)
	if err != nil {
		return domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresRoleAssignmentRepository) DeleteByRole(ctx context.Context, roleID string) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `DELETE FROM user_role_assignments WHERE role_id = $1`, roleID)
	if err != nil {
		return domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresRoleAssignmentRepository) DeleteByMember(ctx context.Context, companyID, userID string) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`DELETE FROM user_role_assignments WHERE company_id = $1 AND user_id = $2`, companyID, userID)
	if err != nil {
		return domainerr.Wrap(constant.CodeAuthzPersistenceFailed, err)
	}
	return nil
}

// HasMissingScope: true bila ada assignment role tanpa nilai untuk salah satu scopeTypes.
func (r *PostgresRoleAssignmentRepository) HasMissingScope(ctx context.Context, roleID string, scopeTypes []string) (bool, error) {
	var missing bool
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM user_role_assignments WHERE role_id = $1 AND NOT (scope_values ?& $2::text[]))`,
		roleID, scopeTypes).Scan(&missing)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return missing, nil
}

// PostgresGrantReader implements repository.GrantReader.
type PostgresGrantReader struct {
	db *sql.DB
}

func NewPostgresGrantReader(db *sql.DB) *PostgresGrantReader {
	return &PostgresGrantReader{db: db}
}

// grantsSQL — sumber grant bersama Grants & PermissionGrants ($1 = company, $2 = solution).
const grantsSQL = `
	SELECT ura.user_id, r.code, p.code AS perm, rp.scope_type,
		CASE rp.scope_type WHEN 'company' THEN ura.company_id::text
			ELSE ura.scope_values ->> rp.scope_type END AS scope_id
	FROM user_role_assignments ura
	JOIN companies c ON c.id = ura.company_id AND c.status = 'active'
	JOIN roles r ON r.id = ura.role_id
	JOIN role_permissions rp ON rp.role_id = r.id
	JOIN permissions p ON p.id = rp.permission_id
	WHERE ura.company_id = $1 AND r.solution_id = $2
	  AND r.deleted_at IS NULL AND (r.company_id IS NULL OR r.company_id = ura.company_id)`

// Grants: assignment user di company → role solution (belum dihapus; global atau custom milik
// company) → permission role (termasuk deprecated yang masih terpasang). Scope grant =
// role_permissions.scope_type dengan nilai dari assignment (company = company assignment);
// permission yang nilai scope-nya tidak ada di assignment dilewati. Company yang tidak active
// tidak memberi grant apa pun (authz check maupun permission platform).
func (r *PostgresGrantReader) Grants(ctx context.Context, companyID, userID, solutionID string) ([]entity.Grant, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		SELECT code, perm, scope_type, scope_id FROM (`+grantsSQL+` AND ura.user_id = $3) g WHERE scope_id IS NOT NULL`,
		companyID, solutionID, userID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	defer rows.Close()

	var out []entity.Grant
	for rows.Next() {
		var (
			g         entity.Grant
			scopeType string
		)
		if err := rows.Scan(&g.RoleCode, &g.PermissionCode, &scopeType, &g.Scope.ID); err != nil {
			return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
		}
		g.Scope.Type = valueobject.ScopeType(scopeType)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return out, nil
}

// AssignedGrants implements repository.AssignedGrantReader.
func (r *PostgresGrantReader) AssignedGrants(ctx context.Context, companyID, userID string) ([]entity.SolutionGrant, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		SELECT solution_id, code, perm, scope_type, scope_id FROM (
			SELECT r.solution_id, r.code, p.code AS perm, rp.scope_type,
				CASE rp.scope_type WHEN 'company' THEN ura.company_id::text
					ELSE ura.scope_values ->> rp.scope_type END AS scope_id
			FROM user_role_assignments ura
			JOIN roles r ON r.id = ura.role_id AND r.deleted_at IS NULL
				AND (r.company_id IS NULL OR r.company_id = ura.company_id)
			JOIN role_permissions rp ON rp.role_id = r.id
			JOIN permissions p ON p.id = rp.permission_id
			WHERE ura.company_id = $1 AND ura.user_id = $2) g
		WHERE scope_id IS NOT NULL`, companyID, userID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	defer rows.Close()

	var out []entity.SolutionGrant
	for rows.Next() {
		var (
			g         entity.SolutionGrant
			scopeType string
		)
		if err := rows.Scan(&g.SolutionID, &g.Grant.RoleCode, &g.Grant.PermissionCode, &scopeType, &g.Grant.Scope.ID); err != nil {
			return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
		}
		g.Grant.Scope.Type = valueobject.ScopeType(scopeType)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return out, nil
}

// PermissionGrants implements repository.PermissionGrantReader.
func (r *PostgresGrantReader) PermissionGrants(ctx context.Context, companyID, solutionID, permission string) ([]entity.UserGrant, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		SELECT g.user_id, u.name, g.code, g.perm, g.scope_type, g.scope_id
		FROM (`+grantsSQL+` AND p.code = $3) g
		JOIN company_members m ON m.company_id = $1 AND m.user_id = g.user_id AND m.status = 'active'
		JOIN users u ON u.id = g.user_id
		WHERE g.scope_id IS NOT NULL
		ORDER BY u.name, g.user_id`, companyID, solutionID, permission)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	defer rows.Close()

	var out []entity.UserGrant
	for rows.Next() {
		var (
			g         entity.UserGrant
			scopeType string
		)
		if err := rows.Scan(&g.UserID, &g.UserName, &g.Grant.RoleCode, &g.Grant.PermissionCode, &scopeType, &g.Grant.Scope.ID); err != nil {
			return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
		}
		g.Grant.Scope.Type = valueobject.ScopeType(scopeType)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeAuthzQueryFailed, err)
	}
	return out, nil
}

// jsonObject meng-encode map string sebagai objek JSON ({} bila nil).
func jsonObject(m map[string]string) (string, error) {
	if m == nil {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func parseJSONObject(b []byte) (map[string]string, error) {
	out := map[string]string{}
	if len(b) == 0 {
		return out, nil
	}
	err := json.Unmarshal(b, &out)
	return out, err
}
