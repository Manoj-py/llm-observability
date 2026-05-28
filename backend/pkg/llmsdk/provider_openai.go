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

// DefaultGroqModel is a current free-tier model on Groq.
const DefaultGroqModel = "llama-3.3-70b-versatile"

// OpenAICompatibleProvider talks to any OpenAI-compatible /chat/completions API.
// One implementation covers Groq, OpenRouter, DeepSeek, Together, etc. — only
// the base URL, key, and model differ. This is the multi-provider abstraction:
// a second concrete Provider alongside the native Gemini one.
type OpenAICompatibleProvider struct {
	name       string
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

func NewOpenAICompatibleProvider(name, baseURL, apiKey string) *OpenAICompatibleProvider {
	return &OpenAICompatibleProvider{
		name:       name,
		apiKey:     apiKey,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 120 * time.Second},
	}
}

func (p *OpenAICompatibleProvider) Name() string { return p.name }

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIRequest struct {
	Model         string               `json:"model"`
	Messages      []openAIMessage      `json:"messages"`
	Stream        bool                 `json:"stream,omitempty"`
	StreamOptions *openAIStreamOptions `json:"stream_options,omitempty"`
	Temperature   float64              `json:"temperature,omitempty"`
	MaxTokens     int                  `json:"max_tokens,omitempty"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type openAIResponse struct {
	Choices []struct {
		Message      openAIMessage `json:"message"`
		Delta        openAIMessage `json:"delta"`
		FinishReason string        `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func toOpenAIMessages(msgs []Message) []openAIMessage {
	out := make([]openAIMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, openAIMessage{Role: string(m.Role), Content: m.Content})
	}
	return out
}

func (p *OpenAICompatibleProvider) newRequest(ctx context.Context, body openAIRequest) (*http.Request, error) {
	if p.apiKey == "" {
		return nil, fmt.Errorf("%s: API key not configured", p.name)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("%s: marshal request: %w", p.name, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	return req, nil
}

func (p *OpenAICompatibleProvider) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	httpReq, err := p.newRequest(ctx, openAIRequest{
		Model:       req.Model,
		Messages:    toOpenAIMessages(req.Messages),
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	})
	if err != nil {
		return nil, err
	}

	httpResp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s: request failed: %w", p.name, err)
	}
	defer httpResp.Body.Close()

	data, _ := io.ReadAll(httpResp.Body)
	var parsed openAIResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("%s: decode response (status %d): %w", p.name, httpResp.StatusCode, err)
	}
	if httpResp.StatusCode != http.StatusOK || parsed.Error != nil {
		msg := strings.TrimSpace(string(data))
		if parsed.Error != nil {
			msg = parsed.Error.Message
		}
		return nil, fmt.Errorf("%s: api error (status %d): %s", p.name, httpResp.StatusCode, msg)
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("%s: no choices returned", p.name)
	}

	resp := &ChatResponse{
		Content:      parsed.Choices[0].Message.Content,
		Model:        req.Model,
		Provider:     p.name,
		FinishReason: parsed.Choices[0].FinishReason,
		Raw:          map[string]any{"status_code": httpResp.StatusCode},
	}
	if parsed.Usage != nil {
		resp.Usage = Usage(*parsed.Usage)
	}
	return resp, nil
}

func (p *OpenAICompatibleProvider) ChatStream(ctx context.Context, req ChatRequest, onDelta func(string)) (*ChatResponse, error) {
	httpReq, err := p.newRequest(ctx, openAIRequest{
		Model:         req.Model,
		Messages:      toOpenAIMessages(req.Messages),
		Stream:        true,
		StreamOptions: &openAIStreamOptions{IncludeUsage: true},
		Temperature:   req.Temperature,
		MaxTokens:     req.MaxTokens,
	})
	if err != nil {
		return nil, err
	}

	httpResp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s: request failed: %w", p.name, err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("%s: api error (status %d): %s", p.name, httpResp.StatusCode, strings.TrimSpace(string(data)))
	}

	var full strings.Builder
	var usage Usage
	var finish string

	scanner := bufio.NewScanner(httpResp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var chunk openAIResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if len(chunk.Choices) > 0 {
			if d := chunk.Choices[0].Delta.Content; d != "" {
				full.WriteString(d)
				onDelta(d)
			}
			if chunk.Choices[0].FinishReason != "" {
				finish = chunk.Choices[0].FinishReason
			}
		}
		if chunk.Usage != nil {
			usage = Usage(*chunk.Usage)
		}
	}
	if err := scanner.Err(); err != nil {
		resp := &ChatResponse{Content: full.String(), Model: req.Model, Provider: p.name, Usage: usage, FinishReason: finish}
		if ctx.Err() != nil {
			return resp, ctx.Err()
		}
		return resp, fmt.Errorf("%s: stream read: %w", p.name, err)
	}

	return &ChatResponse{
		Content:      full.String(),
		Model:        req.Model,
		Provider:     p.name,
		Usage:        usage,
		FinishReason: finish,
		Raw:          map[string]any{"status_code": 200},
	}, nil
}
