package schedule

import (
	"context"
	"database/sql"
	"time"
)

type grantExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// RestrictDemoFamilyAccess retires the old bulk demo grants, preserving their
// history. It never grants access, and only touches the named demo supporters.
func (s Store) RestrictDemoFamilyAccess(ctx context.Context, now time.Time) (int64, error) {
	return restrictDemoFamilyAccess(ctx, s.DB, now)
}
func restrictDemoFamilyAccess(ctx context.Context, db grantExecer, now time.Time) (int64, error) {
	result, err := db.ExecContext(ctx, `UPDATE household_access_grants g
 JOIN accounts a ON a.id=g.account_id
 JOIN households h ON h.id=g.household_id
 SET g.active=FALSE,g.revoked_at=COALESCE(g.revoked_at,?)
 WHERE a.role='supporter' AND g.active=TRUE AND (
 (a.login_name='supporter1' AND g.household_id<>2) OR
 (a.login_name='supporter2' AND g.household_id<>1) OR
 (a.login_name='metro-supporter' AND NOT (h.municipality_code='13102' AND h.label='架空・中央区・実証世帯01'))
 )`, now.UTC())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
