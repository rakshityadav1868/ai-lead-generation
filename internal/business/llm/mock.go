package llm

import (
	"context"
	"time"
)

// MockProvider is a configurable mock LLM provider for testing. It returns
// pre-configured responses keyed by a substring match on the system prompt,
// or a default response if no match is found.
type MockProvider struct {
	// Responses maps a system prompt substring to the response content.
	// The first matching substring is used.
	Responses map[string]string
	// DefaultResponse is returned when no substring matches.
	DefaultResponse string
	// Model is the model name reported in TokenUsage.
	Model string
	// SimulatedLatency is added to every call for realistic timing.
	SimulatedLatency time.Duration
}

// NewMockProvider creates a MockProvider with empty response map.
func NewMockProvider() *MockProvider {
	return &MockProvider{
		Responses:       make(map[string]string),
		DefaultResponse: `{"entities":[],"relationships":[]}`,
		Model:           "mock-model",
	}
}

// Complete returns the pre-configured response matching the system prompt.
func (m *MockProvider) Complete(_ context.Context, req CompletionRequest) (*CompletionResponse, error) {
	start := time.Now()

	if m.SimulatedLatency > 0 {
		time.Sleep(m.SimulatedLatency)
	}

	content := m.DefaultResponse
	for substr, resp := range m.Responses {
		if containsSubstring(req.SystemPrompt, substr) {
			content = resp
			break
		}
	}

	return &CompletionResponse{
		Content: content,
		Usage: TokenUsage{
			InputTokens:  len(req.SystemPrompt)/4 + len(req.UserPrompt)/4,
			OutputTokens: len(content) / 4,
			Model:        m.Model,
			Latency:      time.Since(start),
		},
	}, nil
}

func containsSubstring(s, substr string) bool {
	return len(substr) > 0 && len(s) >= len(substr) && findSubstring(s, substr)
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func (m *MockProvider) IsRetryable(err error) bool {
	return false
}
