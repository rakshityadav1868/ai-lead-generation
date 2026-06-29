package storage

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// NoOpStore is a Store implementation that discards all data.
// It is used when no database URL is provided (e.g., during development
// or when only the in-memory session output is needed).
type NoOpStore struct{}

// NewNoOpStore creates a new NoOpStore.
func NewNoOpStore() *NoOpStore {
	return &NoOpStore{}
}

func (s *NoOpStore) SaveSession(_ context.Context, session *types.CrawlSession) (string, error) {
	return "noop-session", nil
}

func (s *NoOpStore) UpdateSession(_ context.Context, _ string, _ *types.CrawlSession) error {
	return nil
}

func (s *NoOpStore) SavePage(_ context.Context, _ string, _ *types.CrawlResult) error {
	return nil
}

func (s *NoOpStore) GetSession(_ context.Context, _ string) (*types.CrawlSession, error) {
	return nil, nil
}

func (s *NoOpStore) GetPageByURL(_ context.Context, _, _ string) (*types.CrawlResult, error) {
	return nil, nil
}

func (s *NoOpStore) GetPagesByType(_ context.Context, _ string, _ types.PageType) ([]types.CrawlResult, error) {
	return nil, nil
}

func (s *NoOpStore) ListSessionsByURL(_ context.Context, _ string) ([]types.CrawlSession, error) {
	return nil, nil
}

func (s *NoOpStore) Close() {}
