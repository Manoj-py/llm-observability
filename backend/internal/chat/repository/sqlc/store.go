package repository

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

// StoreI is the chat domain's data access surface. It embeds the sqlc-generated
// Querier so handlers/services depend on an interface (mockable) rather than the
// concrete pool.
type StoreI interface {
	Querier
}

type sqlStore struct {
	*Queries
	db *pgxpool.Pool
}

func NewStore(db *pgxpool.Pool) StoreI {
	return &sqlStore{
		db:      db,
		Queries: New(db),
	}
}
