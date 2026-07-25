package linkedin

import (
	"context"
	"log/slog"
	"sync"
)

// MockProvider records calls and always succeeds. Used when MOCK_LINKEDIN=true
// so the full invite → accept → message loop is testable without LinkedIn.
type MockProvider struct {
	logger *slog.Logger

	mu       sync.Mutex
	Invites  []string
	Messages []struct {
		URL  string
		Body string
	}
}

func NewMock(logger *slog.Logger) *MockProvider {
	if logger == nil {
		logger = slog.Default()
	}
	return &MockProvider{logger: logger}
}

func (m *MockProvider) Name() string { return "mock" }

func (m *MockProvider) SendInvite(_ context.Context, _ Account, profileURL, _, _ string) (InviteOutcome, error) {
	m.mu.Lock()
	m.Invites = append(m.Invites, profileURL)
	m.mu.Unlock()
	m.logger.Info("linkedin mock: invite sent", "profile", profileURL)
	return InviteSent, nil
}

func (m *MockProvider) SendMessage(_ context.Context, _ Account, profileURL, body, _ string) (MessageOutcome, error) {
	m.mu.Lock()
	m.Messages = append(m.Messages, struct {
		URL  string
		Body string
	}{profileURL, body})
	m.mu.Unlock()
	m.logger.Info("linkedin mock: message sent", "profile", profileURL)
	return MessageSent, nil
}

func (m *MockProvider) CheckConnection(_ context.Context, _ Account, profileURL string) (ConnectionStatus, error) {
	m.logger.Info("linkedin mock: connection check (reports connected)", "profile", profileURL)
	return Connected, nil
}

func (m *MockProvider) Health(_ context.Context, _ Account) (HealthStatus, error) {
	return HealthOK, nil
}

func (m *MockProvider) Close() error { return nil }
