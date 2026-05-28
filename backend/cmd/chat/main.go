package main

import (
	"github.com/Manoj-py/llm-observability/backend/config"
	"github.com/Manoj-py/llm-observability/backend/internal/chat/http/handlers"
	"github.com/Manoj-py/llm-observability/backend/internal/chat/http/routes"
	repository "github.com/Manoj-py/llm-observability/backend/internal/chat/repository/sqlc"
	"github.com/Manoj-py/llm-observability/backend/internal/chat/service"
	"github.com/Manoj-py/llm-observability/backend/pkg/environment"
	httprouters "github.com/Manoj-py/llm-observability/backend/pkg/http-router"
	"github.com/Manoj-py/llm-observability/backend/pkg/httpserver"
	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/Manoj-py/llm-observability/backend/pkg/metrics"
	"github.com/Manoj-py/llm-observability/backend/pkg/middlewares"
	sqlconnectors "github.com/Manoj-py/llm-observability/backend/pkg/sql-connectors"
)

const (
	contextWindow  = 20
	groqDefaultURL = "https://api.groq.com/openai/v1"
)

func main() {
	cfg := config.MustLoadConfig(environment.NewEnvironment())
	slogger.InitLogger(cfg.ENVIRONMENT)

	conn := sqlconnectors.NewSqlConnectors(cfg.POSTGRES_URL).CreateNewPostgresConnection()
	defer conn.Close()
	repo := repository.NewStore(conn)

	// Prometheus registry + the inference metrics recorder (itself a Shipper).
	reg := metrics.NewRegistry()
	inferenceMetrics := metrics.NewInferenceMetrics(reg)

	// Build instrumented LLM clients, one per configured provider. They share a
	// shipper so all inference logs flow to the same places (log, ingestion, metrics).
	shipper := buildShipper(cfg, inferenceMetrics)
	clients := map[string]*llmsdk.Client{}
	providerModels := map[string]string{}

	if cfg.GEMINI_API_KEY != "" {
		clients["gemini"] = llmsdk.NewClient(llmsdk.NewGeminiProvider(cfg.GEMINI_API_KEY), shipper)
		providerModels["gemini"] = llmsdk.DefaultGeminiModel
	}
	if cfg.GROQ_API_KEY != "" {
		base := cfg.GROQ_BASE_URL
		if base == "" {
			base = groqDefaultURL
		}
		clients["groq"] = llmsdk.NewClient(llmsdk.NewOpenAICompatibleProvider("groq", base, cfg.GROQ_API_KEY), shipper)
		providerModels["groq"] = llmsdk.DefaultGroqModel
	}
	if len(clients) == 0 {
		slogger.Warn("no LLM providers configured; set GEMINI_API_KEY and/or GROQ_API_KEY")
	}

	// Prefer gemini as default; otherwise any configured provider.
	defaultProvider := "gemini"
	if _, ok := clients[defaultProvider]; !ok {
		for name := range clients {
			defaultProvider = name
			break
		}
	}

	svc := service.NewService(repo, clients, defaultProvider, llmsdk.DefaultGeminiModel, providerModels, contextWindow)

	middleware := middlewares.NewMiddleware()
	router := httprouters.NewRouter(middleware).NewChiDefaultRouter()
	router.Handle("/metrics", metrics.Handler(reg))
	handler := handlers.NewHandler(svc)
	mux := routes.Routes(router, *handler)

	port := orDefault(cfg.CHAT_PORT, "8080")
	if err := httpserver.Serve(mux, port, "chat"); err != nil {
		slogger.Error(err.Error())
	}
}

// buildShipper always logs inference events locally, additionally ships them to
// the ingestion service when INGESTION_URL is set, and fans out to any extra
// shippers (e.g. the Prometheus recorder).
func buildShipper(cfg *config.Config, extra ...llmsdk.Shipper) llmsdk.Shipper {
	shippers := []llmsdk.Shipper{llmsdk.NewLoggerShipper()}
	if cfg.INGESTION_URL != "" {
		shippers = append(shippers, llmsdk.NewHTTPShipper(cfg.INGESTION_URL))
	}
	shippers = append(shippers, extra...)
	return llmsdk.NewMultiShipper(shippers...)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
