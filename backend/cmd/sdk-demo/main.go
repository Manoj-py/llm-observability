// Command sdk-demo exercises the llmsdk against the live Gemini API and prints
// both the model's answer and the captured InferenceLog (via the logger
// shipper). It is a Phase-2 verification tool: run it once GEMINI_API_KEY is set.
//
//	go -C backend run ./cmd/sdk-demo
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/Manoj-py/llm-observability/backend/config"
	"github.com/Manoj-py/llm-observability/backend/pkg/environment"
	"github.com/Manoj-py/llm-observability/backend/pkg/llmsdk"
	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
	"github.com/google/uuid"
)

func main() {
	cfg := config.MustLoadConfig(environment.NewEnvironment())
	slogger.InitLogger(cfg.ENVIRONMENT)

	if cfg.GEMINI_API_KEY == "" {
		fmt.Println("GEMINI_API_KEY is not set.")
		fmt.Println("Create a .env (copy .env.example) at the repo root or backend/ and add your key:")
		fmt.Println("  GEMINI_API_KEY=...   (https://aistudio.google.com/apikey)")
		os.Exit(1)
	}

	provider := llmsdk.NewGeminiProvider(cfg.GEMINI_API_KEY)
	client := llmsdk.NewClient(provider, llmsdk.NewLoggerShipper())
	defer client.Close()

	// A multi-turn request: the final question ("its population") only makes
	// sense with the prior turns in context.
	req := llmsdk.ChatRequest{
		Model:          llmsdk.DefaultGeminiModel,
		SessionID:      uuid.NewString(),
		ConversationID: uuid.NewString(),
		Messages: []llmsdk.Message{
			{Role: llmsdk.RoleSystem, Content: "You are a concise assistant. Answer in one sentence."},
			{Role: llmsdk.RoleUser, Content: "What is the capital of France?"},
			{Role: llmsdk.RoleAssistant, Content: "Paris."},
			{Role: llmsdk.RoleUser, Content: "Roughly what is its population?"},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fmt.Printf("→ model=%s provider=%s\n", req.Model, provider.Name())
	resp, err := client.Chat(ctx, req)
	if err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}

	fmt.Println("\nAssistant:", resp.Content)
	fmt.Printf("Tokens: prompt=%d completion=%d total=%d | finish=%s\n",
		resp.Usage.PromptTokens, resp.Usage.CompletionTokens, resp.Usage.TotalTokens, resp.FinishReason)
	fmt.Println("\n(The inference_log line above on stderr is what the SDK ships to ingestion.)")
}
