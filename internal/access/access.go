// Package access carries the authenticated principal into database reads.
package access

import (
	"context"
	"database/sql"
)

type key struct{}
type Principal struct {
	ID   int64
	Role string
}

func With(ctx context.Context, id int64, role string) context.Context {
	return context.WithValue(ctx, key{}, Principal{id, role})
}
func Actor(ctx context.Context) (Principal, bool) {
	a, ok := ctx.Value(key{}).(Principal)
	return a, ok
}

// Scope uses only compile-time aliases supplied by repository code.
// Unscoped contexts are reserved for CLI jobs and fixture setup, never HTTP.
func Scope(ctx context.Context, alias string) (string, []any) {
	a, ok := Actor(ctx)
	if !ok {
		return "1=1", nil
	}
	if a.Role == "supporter" {
		return "EXISTS(SELECT 1 FROM household_access_grants ag WHERE ag.household_id=" + alias + ".id AND ag.account_id=? AND ag.active=TRUE AND ag.revoked_at IS NULL)", []any{a.ID}
	}
	return "EXISTS(SELECT 1 FROM account_municipalities am WHERE am.municipality_code=" + alias + ".municipality_code AND am.account_id=? AND am.active=TRUE)", []any{a.ID}
}

type Queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func Municipality(ctx context.Context, q Queryer, actor int64, code string) error {
	var n int
	err := q.QueryRowContext(ctx, "SELECT 1 FROM account_municipalities am JOIN accounts a ON a.id=am.account_id WHERE am.account_id=? AND am.municipality_code=? AND am.active=TRUE AND a.active=TRUE AND a.role IN ('desk','field')", actor, code).Scan(&n)
	return err
}
func Resource(ctx context.Context, q Queryer, kind string, id int64) error {
	predicate, args := Scope(ctx, "h")
	join := "households h"
	where := "h.id=?"
	switch kind {
	case "visits":
		join = "visits v JOIN households h ON h.id=v.household_id"
		where = "v.id=?"
	case "suspensions":
		join = "suspensions s JOIN visits v ON v.id=s.visit_id JOIN households h ON h.id=v.household_id"
		where = "s.id=?"
	case "followup-cases":
		join = "followup_cases c JOIN visits v ON v.id=c.visit_id JOIN households h ON h.id=v.household_id"
		where = "c.id=?"
	case "plans":
		join = "support_plans p JOIN households h ON h.id=p.household_id"
		where = "p.id=?"
	case "households":
	default:
		return sql.ErrNoRows
	}
	args = append([]any{id}, args...)
	var n int
	return q.QueryRowContext(ctx, "SELECT 1 FROM "+join+" WHERE "+where+" AND "+predicate, args...).Scan(&n)
}
