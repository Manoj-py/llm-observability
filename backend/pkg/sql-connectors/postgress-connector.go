package sqlconnectors

import (
	"context"
	"fmt"
	"time"

	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/jackc/pgx/v5/pgxpool"
)

type postgresConnector struct {
	dsn string
}

// CreateNewPostgresConnection dials Postgres, retrying every 5s until it
// succeeds. The retry loop is what lets a service container start before
// Postgres is ready under docker-compose without a hard dependency on
// healthcheck ordering.
func (p *postgresConnector) CreateNewPostgresConnection() *pgxpool.Pool {
	var lastErr error

	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

		db, err := pgxpool.New(ctx, p.dsn)
		if err != nil {
			lastErr = err
			cancel()
		} else {
			if err := db.Ping(ctx); err != nil {
				lastErr = err
				db.Close()
				cancel()
			} else {
				cancel()
				slogger.Info("connected to postgres!")
				return db
			}
		}

		cancel()
		slogger.Error(fmt.Sprintf("failed to connect: %v", lastErr))
		slogger.Info("retrying in 5 seconds...")
		time.Sleep(5 * time.Second)
	}
}
