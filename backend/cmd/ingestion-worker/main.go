package main

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Manoj-py/llm-observability/backend/config"
	repository "github.com/Manoj-py/llm-observability/backend/internal/ingestion/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/worker"
	"github.com/Manoj-py/llm-observability/backend/pkg/environment"
	"github.com/Manoj-py/llm-observability/backend/pkg/httpserver"
	"github.com/Manoj-py/llm-observability/backend/pkg/kafka"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/metrics"
	sqlconnectors "github.com/Manoj-py/llm-observability/backend/pkg/sql-connectors"
	"github.com/Manoj-py/llm-observability/backend/pkg/util"
)

func main() {
	cfg := config.MustLoadConfig(environment.NewEnvironment())
	slogger.InitLogger(cfg.ENVIRONMENT)

	conn := sqlconnectors.NewSqlConnectors(cfg.POSTGRES_URL).CreateNewPostgresConnection()
	defer conn.Close()
	repo := repository.NewStore(conn)

	reg := metrics.NewRegistry()
	workerMetrics := metrics.NewWorkerMetrics(reg)

	brokers := strings.Split(cfg.KAFKA_BROKERS, ",")
	dlq := kafka.NewProducer(brokers)
	defer dlq.Close()
	processor := worker.NewProcessor(repo, dlq, workerMetrics)

	consumer := kafka.NewConsumer(brokers, kafka.DefaultConsumerGroup, kafka.TopicInferenceLogsRaw)
	defer consumer.Close()

	// Consume in the background; the HTTP server (health + /metrics) is the
	// blocking main and owns signal handling + graceful shutdown.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		slogger.Info("ingestion-worker consuming from " + kafka.TopicInferenceLogsRaw)
		if err := consumer.Run(ctx, processor.Handle); err != nil && !errors.Is(err, context.Canceled) {
			slogger.Error("consumer stopped: " + err.Error())
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		util.WriteJson(w, http.StatusOK, map[string]string{"service": "ingestion-worker", "status": "ok"})
	})
	mux.Handle("/metrics", metrics.Handler(reg))

	port := orDefault(cfg.WORKER_METRICS_PORT, "8082")
	if err := httpserver.Serve(mux, port, "ingestion-worker"); err != nil {
		slogger.Error(err.Error())
	}
	cancel() // stop the consumer once the HTTP server has drained
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
