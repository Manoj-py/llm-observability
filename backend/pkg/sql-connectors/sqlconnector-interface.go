package sqlconnectors

import "github.com/jackc/pgx/v5/pgxpool"

type SqlConnectorsIface interface {
	CreateNewPostgresConnection() *pgxpool.Pool
}

func NewSqlConnectors(dsn string) SqlConnectorsIface {
	return &postgresConnector{dsn: dsn}
}
