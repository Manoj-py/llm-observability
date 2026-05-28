// Package llmsdk is a lightweight wrapper around LLM provider calls. It exposes
// a single Client.Chat entrypoint that:
//
//   - delegates the actual call to a pluggable Provider (Gemini, OpenAI-compatible, …),
//   - captures inference metadata (model, provider, latency, token usage,
//     timestamps, status/error, session/conversation IDs, input/output previews),
//   - and ships that metadata to a Shipper (HTTP → ingestion, or a logger) without
//     ever blocking or failing the caller's request.
//
// The design goal is that instrumenting an LLM call costs the caller nothing
// beyond wrapping the provider once at startup.
package llmsdk

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Role is a chat message role, normalized across providers.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Terminal status of an inference, recorded on every log.
const (
	StatusSuccess   = "success"
	StatusError     = "error"
	StatusCancelled = "cancelled"
	StatusTimeout   = "timeout"
)

// DefaultGeminiModel is a current free-tier Gemini model.
const DefaultGeminiModel = "gemini-3-flash-preview"

// Message is one turn in a conversation.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// ChatRequest is a provider-agnostic chat completion request. The *ID and
// RequestID fields are logging context only and are never sent to the provider.
type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`

	SessionID      string `json:"-"`
	ConversationID string `json:"-"`
	MessageID      string `json:"-"`
	RequestID      string `json:"-"`
}

// Usage holds token accounting from the provider.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatResponse is the normalized result of a chat completion.
type ChatResponse struct {
	Content      string         `json:"content"`
	Model        string         `json:"model"`
	Provider     string         `json:"provider"`
	Usage        Usage          `json:"usage"`
	FinishReason string         `json:"finish_reason"`
	Raw          map[string]any `json:"-"`
}

// InferenceLog is the metadata record emitted for every Chat call. Its JSON
// shape is the wire contract with the ingestion service. IDs are strings (UUIDs
// or empty) to keep the SDK decoupled from any DB type.
type InferenceLog struct {
	RequestID        string         `json:"request_id"`
	SessionID        string         `json:"session_id,omitempty"`
	ConversationID   string         `json:"conversation_id,omitempty"`
	MessageID        string         `json:"message_id,omitempty"`
	Provider         string         `json:"provider"`
	Model            string         `json:"model"`
	Status           string         `json:"status"`
	ErrorMessage     string         `json:"error_message,omitempty"`
	LatencyMs        int64          `json:"latency_ms"`
	TTFTMs           int64          `json:"ttft_ms"`
	PromptTokens     int            `json:"prompt_tokens"`
	CompletionTokens int            `json:"completion_tokens"`
	TotalTokens      int            `json:"total_tokens"`
	InputPreview     string         `json:"input_preview"`
	OutputPreview    string         `json:"output_preview"`
	RequestTs        time.Time      `json:"request_ts"`
	ResponseTs       time.Time      `json:"response_ts"`
	RawMetadata      map[string]any `json:"raw_metadata,omitempty"`
}

// Provider is an LLM backend. Streaming is added in a later phase.
type Provider interface {
	// Name is the provider/vendor identifier, e.g. "gemini" or "groq".
	Name() string
	// Chat performs a (non-streaming) chat completion.
	Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error)
}

// Client wraps a Provider with metadata capture and log shipping.
type Client struct {
	provider        Provider
	shipper         Shipper
	previewMaxChars int
}

// Option configures a Client.
type Option func(*Client)

// WithPreviewMaxChars caps how many characters of the input/output are logged.
func WithPreviewMaxChars(n int) Option {
	return func(c *Client) { c.previewMaxChars = n }
}

// NewClient wraps provider; logs are sent to shipper (use NewNoopShipper to
// disable). previewMaxChars defaults to 240.
func NewClient(provider Provider, shipper Shipper, opts ...Option) *Client {
	if shipper == nil {
		shipper = NewNoopShipper()
	}
	c := &Client{provider: provider, shipper: shipper, previewMaxChars: 240}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Provider returns the wrapped provider's name.
func (c *Client) Provider() string { return c.provider.Name() }

// Chat performs a chat completion and emits an InferenceLog regardless of
// outcome (success, error, cancellation, timeout). The provider's result and
// error are returned unchanged to the caller; instrumentation never alters them.
func (c *Client) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	if req.RequestID == "" {
		req.RequestID = uuid.NewString()
	}

	start := time.Now().UTC()
	resp, err := c.provider.Chat(ctx, req)
	end := time.Now().UTC()

	log := InferenceLog{
		RequestID:      req.RequestID,
		SessionID:      req.SessionID,
		ConversationID: req.ConversationID,
		MessageID:      req.MessageID,
		Provider:       c.provider.Name(),
		Model:          req.Model,
		LatencyMs:      end.Sub(start).Milliseconds(),
		InputPreview:   preview(lastUserContent(req.Messages), c.previewMaxChars),
		RequestTs:      start,
		ResponseTs:     end,
	}

	if err != nil {
		log.Status = classifyError(ctx, err)
		log.ErrorMessage = err.Error()
	} else {
		log.Status = StatusSuccess
		log.OutputPreview = preview(resp.Content, c.previewMaxChars)
		log.PromptTokens = resp.Usage.PromptTokens
		log.CompletionTokens = resp.Usage.CompletionTokens
		log.TotalTokens = resp.Usage.TotalTokens
		raw := map[string]any{"finish_reason": resp.FinishReason}
		for k, v := range resp.Raw { // fold in provider-specific extras (e.g. thoughts_tokens)
			raw[k] = v
		}
		log.RawMetadata = raw
	}

	c.shipper.Ship(log)
	return resp, err
}

// StreamingProvider is implemented by providers that can stream tokens.
type StreamingProvider interface {
	ChatStream(ctx context.Context, req ChatRequest, onDelta func(string)) (*ChatResponse, error)
}

// ChatStream is like Chat but streams the reply: onDelta is invoked for each
// text chunk as it arrives. It additionally captures TTFT (time-to-first-token)
// and emits the inference log when the stream ends — including on cancellation,
// where status is "cancelled" and any partial output is still recorded. Falls
// back to a single Chat call if the provider can't stream.
func (c *Client) ChatStream(ctx context.Context, req ChatRequest, onDelta func(string)) (*ChatResponse, error) {
	if req.RequestID == "" {
		req.RequestID = uuid.NewString()
	}

	start := time.Now().UTC()
	var firstTokenAt time.Time
	wrapped := func(delta string) {
		if firstTokenAt.IsZero() && delta != "" {
			firstTokenAt = time.Now().UTC()
		}
		onDelta(delta)
	}

	var resp *ChatResponse
	var err error
	if sp, ok := c.provider.(StreamingProvider); ok {
		resp, err = sp.ChatStream(ctx, req, wrapped)
	} else {
		resp, err = c.provider.Chat(ctx, req)
		if err == nil && resp != nil {
			wrapped(resp.Content)
		}
	}
	end := time.Now().UTC()

	log := InferenceLog{
		RequestID:      req.RequestID,
		SessionID:      req.SessionID,
		ConversationID: req.ConversationID,
		MessageID:      req.MessageID,
		Provider:       c.provider.Name(),
		Model:          req.Model,
		LatencyMs:      end.Sub(start).Milliseconds(),
		InputPreview:   preview(lastUserContent(req.Messages), c.previewMaxChars),
		RequestTs:      start,
		ResponseTs:     end,
	}
	if !firstTokenAt.IsZero() {
		log.TTFTMs = firstTokenAt.Sub(start).Milliseconds()
	}
	if err != nil {
		log.Status = classifyError(ctx, err)
		log.ErrorMessage = err.Error()
		if resp != nil {
			log.OutputPreview = preview(resp.Content, c.previewMaxChars)
			log.CompletionTokens = resp.Usage.CompletionTokens
		}
	} else {
		log.Status = StatusSuccess
		log.OutputPreview = preview(resp.Content, c.previewMaxChars)
		log.PromptTokens = resp.Usage.PromptTokens
		log.CompletionTokens = resp.Usage.CompletionTokens
		log.TotalTokens = resp.Usage.TotalTokens
		raw := map[string]any{"finish_reason": resp.FinishReason}
		for k, v := range resp.Raw {
			raw[k] = v
		}
		log.RawMetadata = raw
	}

	c.shipper.Ship(log)
	return resp, err
}

// Close flushes the shipper. Call on shutdown.
func (c *Client) Close() error { return c.shipper.Close() }

// classifyError distinguishes user cancellation and timeouts from generic
// provider errors so dashboards can separate "the user stopped it" from "it
// broke".
func classifyError(ctx context.Context, err error) string {
	if errors.Is(err, context.Canceled) || ctx.Err() == context.Canceled {
		return StatusCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
		return StatusTimeout
	}
	return StatusError
}

// preview trims and truncates s to at most max characters (runes), appending an
// ellipsis when truncated.
func preview(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// lastUserContent returns the most recent user message (the best single-line
// summary of a prompt), falling back to the last message of any role.
func lastUserContent(msgs []Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == RoleUser {
			return msgs[i].Content
		}
	}
	if len(msgs) > 0 {
		return msgs[len(msgs)-1].Content
	}
	return ""
}
