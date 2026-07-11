package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// completeJSON runs one LLM completion and unmarshals the response into out,
// tolerating markdown code fences around the JSON. Retries once on retryable
// provider errors.
func (s *server) completeJSON(ctx context.Context, system, user string, out any) error {
	req := llm.CompletionRequest{
		SystemPrompt: system,
		UserPrompt:   user,
		MaxTokens:    8192,
		Temperature:  0.2,
	}
	resp, err := s.provider.Complete(ctx, req)
	if err != nil && s.provider.IsRetryable(err) {
		resp, err = s.provider.Complete(ctx, req)
	}
	if err != nil {
		return fmt.Errorf("llm completion: %w", err)
	}
	content := stripFences(resp.Content)
	if err := json.Unmarshal([]byte(content), out); err != nil {
		// Some models wrap JSON in prose; try to slice the outermost object.
		if start, end := strings.Index(content, "{"), strings.LastIndex(content, "}"); start >= 0 && end > start {
			if err2 := json.Unmarshal([]byte(content[start:end+1]), out); err2 == nil {
				return nil
			}
		}
		return fmt.Errorf("llm returned invalid JSON: %w", err)
	}
	return nil
}

func stripFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}
