package persistence

import (
	"context"
	"database/sql"
	"time"

	domainerr "platform-service/internal/domain/errors"
	orgvo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/repository"
	"platform-service/internal/domain/subscription/service"
	"platform-service/internal/domain/subscription/valueobject"
)

// gateColumns — kolom langganan (alias x, boleh NULL) yang dibaca AccessRules.
const gateColumns = `x.id, x.status, x.current_period_end, x.auto_renew, x.cancel_at_period_end, x.pending_plan_id, x.convert_after_trial, x.paused_at`

// gateRow memetakan gateColumns.
type gateRow struct {
	id, status, pendingPlan  *string
	periodEnd, pausedAt      *time.Time
	autoRenew, cancelAt, cvt *bool
}

func (g *gateRow) dest() []any {
	return []any{&g.id, &g.status, &g.periodEnd, &g.autoRenew, &g.cancelAt, &g.pendingPlan, &g.cvt, &g.pausedAt}
}

func (g *gateRow) subscription() (*entity.Subscription, error) {
	if g.id == nil {
		return nil, nil
	}
	status, err := valueobject.NewSubscriptionStatus(*g.status)
	if err != nil {
		return nil, err
	}
	return &entity.Subscription{
		ID: *g.id, Status: status, CurrentPeriodEnd: g.periodEnd, AutoRenew: *g.autoRenew, CancelAtPeriodEnd: *g.cancelAt,
		PendingPlanID: g.pendingPlan, ConvertAfterTrial: *g.cvt, PausedAt: g.pausedAt,
	}, nil
}

// GateStates — dilayani uq_subscriptions_live_company_solution dan primary key.
func (r *PostgresSubscriptionRepository) GateStates(ctx context.Context, companyIDs, solutionIDs []string) ([]service.GateState, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		SELECT c.id, s.id, s.code, c.status,
		       s.auto_subscribe AND s.status = 'active'
		         AND EXISTS (SELECT 1 FROM plans p WHERE p.solution_id = s.id AND p.is_default)
		         AND NOT EXISTS (SELECT 1 FROM subscriptions h WHERE h.company_id = c.id AND h.solution_id = s.id),
		       `+gateColumns+`
		FROM solutions s
		JOIN companies c ON c.id = ANY($1::uuid[])
		LEFT JOIN subscriptions x ON x.company_id = c.id AND x.solution_id = s.id AND x.status IN ('trialing', 'active', 'past_due')
		WHERE s.id = ANY($2::uuid[]) AND s.access_mode = 'subscription'`, companyIDs, solutionIDs)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return scanGate(rows, func(rows *sql.Rows) (service.GateState, error) {
		var (
			st     service.GateState
			status string
			sub    gateRow
		)
		err := rows.Scan(append([]any{&st.CompanyID, &st.SolutionID, &st.SolutionCode, &status, &st.AutoSubscribe}, sub.dest()...)...)
		if err != nil {
			return st, err
		}
		st.Company = orgvo.CompanyStatus(status)
		st.Subscription, err = sub.subscription()
		return st, err
	})
}

func (r *PostgresSubscriptionRepository) SolutionUsers(ctx context.Context, solutionID string, companyID *string) ([]repository.SolutionUser, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `
		SELECT c.id, c.name, c.slug, u.role_users, u.sessions,
		       EXISTS (SELECT 1 FROM subscriptions h WHERE h.company_id = c.id AND h.solution_id = $1),
		       `+gateColumns+`
		FROM (
			SELECT company_id, SUM(role_users)::int AS role_users, SUM(sessions)::int AS sessions FROM (
				SELECT a.company_id, COUNT(DISTINCT a.user_id) AS role_users, 0 AS sessions
				FROM user_role_assignments a JOIN roles r ON r.id = a.role_id AND r.deleted_at IS NULL
				WHERE r.solution_id = $1 AND ($2::uuid IS NULL OR a.company_id = $2) GROUP BY a.company_id
				UNION ALL
				SELECT s.company_id, 0, COUNT(*) FROM auth_sessions s
				WHERE s.solution_id = $1 AND s.company_id IS NOT NULL AND ($2::uuid IS NULL OR s.company_id = $2)
				  AND s.revoked_at IS NULL AND s.expires_at > NOW() GROUP BY s.company_id
			) t GROUP BY company_id
		) u
		JOIN companies c ON c.id = u.company_id AND c.status = 'active'
		LEFT JOIN subscriptions x ON x.company_id = c.id AND x.solution_id = $1 AND x.status IN ('trialing', 'active', 'past_due')
		ORDER BY c.name, c.id`, solutionID, companyID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return scanGate(rows, func(rows *sql.Rows) (repository.SolutionUser, error) {
		var (
			u   repository.SolutionUser
			sub gateRow
		)
		err := rows.Scan(append([]any{&u.CompanyID, &u.Name, &u.Slug, &u.RoleUsers, &u.Sessions, &u.EverSubscribed}, sub.dest()...)...)
		if err != nil {
			return u, err
		}
		u.Subscription, err = sub.subscription()
		return u, err
	})
}

func scanGate[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return out, nil
}
