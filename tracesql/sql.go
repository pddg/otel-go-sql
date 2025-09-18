package tracesql

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

func ExecContext(ctx context.Context, tx *sqlx.Tx, query string, args ...*QueryParam) (sql.Result, error) {
	queryCtx, params := ContextWithQueryParams(ctx, args...)
	return tx.ExecContext(queryCtx, query, params...)
}

func QueryContext(ctx context.Context, tx *sqlx.Tx, query string, args ...*QueryParam) (*sql.Rows, error) {
	queryCtx, params := ContextWithQueryParams(ctx, args...)
	return tx.QueryContext(queryCtx, query, params...)
}

func GetContext[T any](ctx context.Context, tx *sqlx.DB, query string, args ...*QueryParam) (T, error) {
	queryCtx, params := ContextWithQueryParams(ctx, args...)
	var dest T
	if err := tx.GetContext(queryCtx, &dest, query, params...); err != nil {
		return dest, err
	}
	return dest, nil
}

func SelectContext[T any](ctx context.Context, tx *sqlx.DB, query string, args ...*QueryParam) ([]T, error) {
	queryCtx, params := ContextWithQueryParams(ctx, args...)
	var dest []T
	if err := tx.SelectContext(queryCtx, &dest, query, params...); err != nil {
		return nil, err
	}
	return dest, nil
}
