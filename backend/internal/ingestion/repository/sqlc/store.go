package repository

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

// StoreI is the observability domain's data access surface.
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
