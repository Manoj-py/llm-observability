package main

import (
	"strings"

	"github.com/Manoj-py/llm-observability/backend/config"
	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/http/handlers"
	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/http/routes"
	"github.com/Manoj-py/llm-observability/backend/internal/ingestion/service"
	"github.com/Manoj-py/llm-observability/backend/pkg/environment"
	httprouters "github.com/Manoj-py/llm-observability/backend/pkg/http-router"
	"github.com/Manoj-py/llm-observability/backend/pkg/httpserver"
	"github.com/Manoj-py/llm-observability/backend/pkg/kafka"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/metrics"
	"github.com/Manoj-py/llm-observability/backend/pkg/middlewares"
)

func main() {
	cfg := config.MustLoadConfig(environment.NewEnvironment())
	slogger.InitLogger(cfg.ENVIRONMENT)

	producer := kafka.NewProducer(strings.Split(cfg.KAFKA_BROKERS, ","))
	defer producer.Close()

	svc := service.NewService(producer, kafka.TopicInferenceLogsRaw)

	reg := metrics.NewRegistry()
	middleware := middlewares.NewMiddleware()
	router := httprouters.NewRouter(middleware).NewChiDefaultRouter()
	router.Handle("/metrics", metrics.Handler(reg))
	handler := handlers.NewHandler(svc)
	mux := routes.Routes(router, *handler)

	port := orDefault(cfg.INGESTION_API_PORT, "8081")
	if err := httpserver.Serve(mux, port, "ingestion-api"); err != nil {
		slogger.Error(err.Error())
	}
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
