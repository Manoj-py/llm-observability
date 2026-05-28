package llmsdk

import (
	"context"
	"sync"
	"testing"
)

type fakeProvider struct {
	name string
	resp *ChatResponse
	err  error
}

func (f fakeProvider) Name() string { return f.name }
func (f fakeProvider) Chat(_ context.Context, _ ChatRequest) (*ChatResponse, error) {
	return f.resp, f.err
}

type captureShipper struct {
	mu   sync.Mutex
	logs []InferenceLog
}

func (c *captureShipper) Ship(l InferenceLog) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs = append(c.logs, l)
}
func (c *captureShipper) Close() error { return nil }
func (c *captureShipper) last() InferenceLog {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.logs[len(c.logs)-1]
}

func baseReq() ChatRequest {
	return ChatRequest{
		Model:          "test-model",
		ConversationID: "conv-1",
		Messages: []Message{
			{Role: RoleSystem, Content: "be brief"},
			{Role: RoleUser, Content: "hello there"},
		},
	}
}

func TestChat_SuccessCapturesMetadata(t *testing.T) {
	cap := &captureShipper{}
	c := NewClient(fakeProvider{
		name: "fake",
		resp: &ChatResponse{
			Content:      "hi",
			FinishReason: "STOP",
			Usage:        Usage{PromptTokens: 3, CompletionTokens: 1, TotalTokens: 4},
		},
	}, cap)

	resp, err := c.Chat(context.Background(), baseReq())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "hi" {
		t.Fatalf("content = %q", resp.Content)
	}

	got := cap.last()
	if got.Status != StatusSuccess {
		t.Errorf("status = %q, want success", got.Status)
	}
	if got.Provider != "fake" || got.Model != "test-model" {
		t.Errorf("provider/model = %q/%q", got.Provider, got.Model)
	}
	if got.RequestID == "" {
		t.Error("request_id not generated")
	}
	if got.ConversationID != "conv-1" {
		t.Errorf("conversation_id = %q", got.ConversationID)
	}
	if got.TotalTokens != 4 || got.PromptTokens != 3 || got.CompletionTokens != 1 {
		t.Errorf("token usage wrong: %+v", got)
	}
	if got.InputPreview != "hello there" {
		t.Errorf("input_preview = %q", got.InputPreview)
	}
	if got.OutputPreview != "hi" {
		t.Errorf("output_preview = %q", got.OutputPreview)
	}
	if got.RequestTs.IsZero() || got.ResponseTs.IsZero() {
		t.Error("timestamps not set")
	}
	if got.LatencyMs < 0 {
		t.Errorf("latency = %d", got.LatencyMs)
	}
}

func TestChat_ErrorIsLogged(t *testing.T) {
	cap := &captureShipper{}
	c := NewClient(fakeProvider{name: "fake", err: context.DeadlineExceeded}, cap)

	_, err := c.Chat(context.Background(), baseReq())
	if err == nil {
		t.Fatal("expected error")
	}
	got := cap.last()
	if got.Status != StatusTimeout {
		t.Errorf("status = %q, want timeout", got.Status)
	}
	if got.ErrorMessage == "" {
		t.Error("error_message not captured")
	}
}

func TestChat_CancellationClassified(t *testing.T) {
	cap := &captureShipper{}
	c := NewClient(fakeProvider{name: "fake", err: context.Canceled}, cap)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _ = c.Chat(ctx, baseReq())

	if got := cap.last(); got.Status != StatusCancelled {
		t.Errorf("status = %q, want cancelled", got.Status)
	}
}

func TestBuildGeminiRequest_RoleMapping(t *testing.T) {
	req := ChatRequest{
		Messages: []Message{
			{Role: RoleSystem, Content: "sys"},
			{Role: RoleUser, Content: "u1"},
			{Role: RoleAssistant, Content: "a1"},
			{Role: RoleUser, Content: "u2"},
		},
	}
	out := buildGeminiRequest(req)

	if out.SystemInstruction == nil || out.SystemInstruction.Parts[0].Text != "sys" {
		t.Fatal("system message not mapped to systemInstruction")
	}
	if len(out.Contents) != 3 {
		t.Fatalf("contents len = %d, want 3", len(out.Contents))
	}
	if out.Contents[0].Role != "user" || out.Contents[1].Role != "model" || out.Contents[2].Role != "user" {
		t.Errorf("role mapping wrong: %v", out.Contents)
	}
}

func TestPreview(t *testing.T) {
	if got := preview("  hello  ", 10); got != "hello" {
		t.Errorf("preview trim = %q", got)
	}
	if got := preview("abcdef", 3); got != "abc…" {
		t.Errorf("preview truncate = %q", got)
	}
}
