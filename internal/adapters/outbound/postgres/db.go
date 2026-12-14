package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// DB is the minimal database capability the PostgreSQL adapters need.
// *pgxpool.Pool satisfies it.
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}
