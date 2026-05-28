package llmsdk

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// GeminiProvider calls Google's Generative Language API directly over REST.
// It is intentionally dependency-free (net/http + encoding/json) to keep the
// SDK lightweight.
type GeminiProvider struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// GeminiOption configures a GeminiProvider.
type GeminiOption func(*GeminiProvider)

// WithGeminiBaseURL overrides the API base URL (useful for tests/proxies).
func WithGeminiBaseURL(u string) GeminiOption {
	return func(g *GeminiProvider) { g.baseURL = strings.TrimRight(u, "/") }
}

// WithGeminiHTTPClient overrides the HTTP client.
func WithGeminiHTTPClient(c *http.Client) GeminiOption {
	return func(g *GeminiProvider) { g.httpClient = c }
}

func NewGeminiProvider(apiKey string, opts ...GeminiOption) *GeminiProvider {
	g := &GeminiProvider{
		apiKey:     apiKey,
		baseURL:    "https://generativelanguage.googleapis.com/v1beta",
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
	for _, o := range opts {
		o(g)
	}
	return g
}

func (g *GeminiProvider) Name() string { return "gemini" }

// --- wire types ---

type geminiPart struct {
	Text string `json:"text"`
	// Thought marks an internal reasoning part on "thinking" models (Gemini 3).
	// We skip these when assembling the visible answer.
	Thought bool `json:"thought,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"` // "user" | "model"
	Parts []geminiPart `json:"parts"`
}

type geminiGenerationConfig struct {
	Temperature     *float64 `json:"temperature,omitempty"`
	MaxOutputTokens int      `json:"maxOutputTokens,omitempty"`
}

type geminiRequest struct {
	Contents          []geminiContent         `json:"contents"`
	SystemInstruction *geminiContent          `json:"systemInstruction,omitempty"`
	GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
		ThoughtsTokenCount   int `json:"thoughtsTokenCount"` // reasoning tokens on thinking models
	} `json:"usageMetadata"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

func (g *GeminiProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	if g.apiKey == "" {
		return nil, fmt.Errorf("gemini: API key not configured")
	}

	body := buildGeminiRequest(req)
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("gemini: marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/models/%s:generateContent", g.baseURL, req.Model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("gemini: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey) // header keeps the key out of URLs/logs

	httpResp, err := g.httpClient.Do(httpReq)
	if err != nil {
		// Surface context cancellation/timeout unwrapped so the client can classify it.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("gemini: request failed: %w", err)
	}
	defer httpResp.Body.Close()

	data, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("gemini: read response: %w", err)
	}

	var parsed geminiResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("gemini: decode response (status %d): %w", httpResp.StatusCode, err)
	}

	if httpResp.StatusCode != http.StatusOK || parsed.Error != nil {
		msg := strings.TrimSpace(string(data))
		if parsed.Error != nil {
			msg = parsed.Error.Message
		}
		return nil, fmt.Errorf("gemini: api error (status %d): %s", httpResp.StatusCode, msg)
	}

	if len(parsed.Candidates) == 0 {
		reason := "no candidates returned"
		if parsed.PromptFeedback != nil && parsed.PromptFeedback.BlockReason != "" {
			reason = "blocked: " + parsed.PromptFeedback.BlockReason
		}
		return nil, fmt.Errorf("gemini: %s", reason)
	}

	var sb strings.Builder
	for _, p := range parsed.Candidates[0].Content.Parts {
		if p.Thought {
			continue // skip internal reasoning parts; keep only the visible answer
		}
		sb.WriteString(p.Text)
	}

	return &ChatResponse{
		Content:      sb.String(),
		Model:        req.Model,
		Provider:     g.Name(),
		FinishReason: parsed.Candidates[0].FinishReason,
		Usage: Usage{
			PromptTokens:     parsed.UsageMetadata.PromptTokenCount,
			CompletionTokens: parsed.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      parsed.UsageMetadata.TotalTokenCount,
		},
		Raw: map[string]any{
			"status_code":    httpResp.StatusCode,
			"thoughts_tokens": parsed.UsageMetadata.ThoughtsTokenCount,
		},
	}, nil
}

// ChatStream implements StreamingProvider using Gemini's SSE streaming endpoint
// (streamGenerateContent?alt=sse). It accumulates the visible text (skipping
// "thought" parts) and returns it even on error/cancellation so the caller can
// persist partial output.
func (g *GeminiProvider) ChatStream(ctx context.Context, req ChatRequest, onDelta func(string)) (*ChatResponse, error) {
	if g.apiKey == "" {
		return nil, fmt.Errorf("gemini: API key not configured")
	}

	raw, err := json.Marshal(buildGeminiRequest(req))
	if err != nil {
		return nil, fmt.Errorf("gemini: marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/models/%s:streamGenerateContent?alt=sse", g.baseURL, req.Model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("gemini: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)

	httpResp, err := g.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("gemini: request failed: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("gemini: api error (status %d): %s", httpResp.StatusCode, strings.TrimSpace(string(data)))
	}

	var full strings.Builder
	var usage Usage
	var finish string
	var thoughts int

	scanner := bufio.NewScanner(httpResp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024) // allow large SSE lines
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		var chunk geminiResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil {
			return g.streamResult(req, full.String(), usage, finish, thoughts), fmt.Errorf("gemini: %s", chunk.Error.Message)
		}
		if len(chunk.Candidates) > 0 {
			for _, p := range chunk.Candidates[0].Content.Parts {
				if p.Thought || p.Text == "" {
					continue
				}
				full.WriteString(p.Text)
				onDelta(p.Text)
			}
			if chunk.Candidates[0].FinishReason != "" {
				finish = chunk.Candidates[0].FinishReason
			}
		}
		if chunk.UsageMetadata.TotalTokenCount > 0 {
			usage = Usage{
				PromptTokens:     chunk.UsageMetadata.PromptTokenCount,
				CompletionTokens: chunk.UsageMetadata.CandidatesTokenCount,
				TotalTokens:      chunk.UsageMetadata.TotalTokenCount,
			}
			thoughts = chunk.UsageMetadata.ThoughtsTokenCount
		}
	}
	if err := scanner.Err(); err != nil {
		resp := g.streamResult(req, full.String(), usage, finish, thoughts)
		if ctx.Err() != nil {
			return resp, ctx.Err() // cancellation: return partial output + cancel error
		}
		return resp, fmt.Errorf("gemini: stream read: %w", err)
	}

	return g.streamResult(req, full.String(), usage, finish, thoughts), nil
}

func (g *GeminiProvider) streamResult(req ChatRequest, content string, usage Usage, finish string, thoughts int) *ChatResponse {
	return &ChatResponse{
		Content:      content,
		Model:        req.Model,
		Provider:     g.Name(),
		Usage:        usage,
		FinishReason: finish,
		Raw:          map[string]any{"status_code": 200, "thoughts_tokens": thoughts},
	}
}

// buildGeminiRequest maps our normalized messages onto Gemini's schema:
// system messages collapse into systemInstruction; user → "user"; assistant →
// "model".
func buildGeminiRequest(req ChatRequest) geminiRequest {
	out := geminiRequest{}

	var systemParts []geminiPart
	for _, m := range req.Messages {
		switch m.Role {
		case RoleSystem:
			systemParts = append(systemParts, geminiPart{Text: m.Content})
		case RoleAssistant:
			out.Contents = append(out.Contents, geminiContent{Role: "model", Parts: []geminiPart{{Text: m.Content}}})
		default: // user
			out.Contents = append(out.Contents, geminiContent{Role: "user", Parts: []geminiPart{{Text: m.Content}}})
		}
	}
	if len(systemParts) > 0 {
		out.SystemInstruction = &geminiContent{Parts: systemParts}
	}

	if req.Temperature > 0 || req.MaxTokens > 0 {
		cfg := &geminiGenerationConfig{MaxOutputTokens: req.MaxTokens}
		if req.Temperature > 0 {
			t := req.Temperature
			cfg.Temperature = &t
		}
		out.GenerationConfig = cfg
	}
	return out
}
