package config

import (
	"github.com/Manoj-py/llm-observability/backend/pkg/environment"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
)

// Config holds configuration shared by all three binaries (chat, ingestion-api,
// ingestion-worker). A single struct is intentional: each binary reads only the
// fields it needs, and the env loader skips variables that are unset for a given
// binary, so an unused key (e.g. GEMINI_API_KEY in the worker) is harmless.
type Config struct {
	ENVIRONMENT string `env:"ENVIRONMENT"`

	// Service ports
	CHAT_PORT           string `env:"CHAT_PORT"`
	INGESTION_API_PORT  string `env:"INGESTION_API_PORT"`
	WORKER_METRICS_PORT string `env:"WORKER_METRICS_PORT"`

	// Infrastructure
	POSTGRES_URL  string `env:"POSTGRES_URL"`
	KAFKA_BROKERS string `env:"KAFKA_BROKERS"`

	// Where the SDK ships inference logs (the ingestion-api intake endpoint).
	INGESTION_URL string `env:"INGESTION_URL"`

	// Provider credentials (free tiers).
	GEMINI_API_KEY string `env:"GEMINI_API_KEY"`
	GROQ_API_KEY   string `env:"GROQ_API_KEY"`
	GROQ_BASE_URL  string `env:"GROQ_BASE_URL"` // optional; defaults to Groq's API
}

func MustLoadConfig(env environment.EnvironmentI) *Config {
	config := Config{}
	if err := env.LoadEnv(&config); err != nil {
		slogger.Error("couldn't load config: " + err.Error())
	}
	return &config
}
