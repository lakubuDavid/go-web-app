package models

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Dialect selects the SQL placeholder style. Queries in lib are written with
// ? placeholders and rewritten when the database speaks $1..$n.
type Dialect string

const (
	// DialectQuestion uses ? placeholders: sqlite3, mysql.
	DialectQuestion Dialect = "question"
	// DialectDollar uses $1..$n placeholders: postgres, pgx.
	DialectDollar Dialect = "dollar"
)

// DialectForDriver maps a database/sql driver name to its placeholder style.
func DialectForDriver(driver string) Dialect {
	switch strings.ToLower(driver) {
	case "pgx", "pgx/v5", "postgres", "postgresql", "lib/pq":
		return DialectDollar
	default:
		return DialectQuestion
	}
}

// Rebind rewrites ? placeholders for the dialect. It does not inspect string
// literals, so queries must not contain a literal question mark.
func (d Dialect) Rebind(query string) string {
	if d != DialectDollar {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	for i := 0; i < len(query); i++ {
		if query[i] != '?' {
			b.WriteByte(query[i])
			continue
		}
		n++
		b.WriteByte('$')
		b.WriteString(strconv.Itoa(n))
	}
	return b.String()
}

// WithDialect returns a Querier that rewrites placeholders before executing.
func WithDialect(q Querier, d Dialect) Querier {
	if d == "" || d == DialectQuestion {
		return q
	}
	return dialectQuerier{q: q, dialect: d}
}

type dialectQuerier struct {
	q       Querier
	dialect Dialect
}

func (d dialectQuerier) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.q.ExecContext(ctx, d.dialect.Rebind(query), args...)
}

func (d dialectQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.q.QueryContext(ctx, d.dialect.Rebind(query), args...)
}

func (d dialectQuerier) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.q.QueryRowContext(ctx, d.dialect.Rebind(query), args...)
}
