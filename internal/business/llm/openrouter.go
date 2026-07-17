package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// OpenRouterProvider implements the Provider interface for OpenRouter models.
type OpenRouterProvider struct {
	apiKey string
	model  string
	client *http.Client
}

// NewOpenRouterProvider creates a new OpenRouterProvider instance.
func NewOpenRouterProvider(apiKey, model string) *OpenRouterProvider {
	if apiKey == "" {
		apiKey = os.Getenv("OPENROUTER_API_KEY")
	}
	if model == "" {
		model = "deepseek/deepseek-v4-flash" // Default model on OpenRouter
	}
	return &OpenRouterProvider{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{
			Timeout: 90 * time.Second,
		},
	}
}

type openRouterMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openRouterResponseFormat struct {
	Type string `json:"type"`
}

type openRouterRequest struct {
	Model          string                    `json:"model"`
	Messages       []openRouterMessage       `json:"messages"`
	Temperature    float64                   `json:"temperature"`
	MaxTokens      int                       `json:"max_tokens,omitempty"`
	ResponseFormat *openRouterResponseFormat `json:"response_format,omitempty"`
}

type openRouterResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    any    `json:"code"`
	} `json:"error,omitempty"`
}

// Complete sends a chat completion request to the OpenRouter API.
func (o *OpenRouterProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if o.apiKey == "" {
		return nil, fmt.Errorf("openrouter provider: API key is not set. Please set the OPENROUTER_API_KEY environment variable")
	}

	messages := make([]openRouterMessage, 0)
	if req.SystemPrompt != "" {
		messages = append(messages, openRouterMessage{
			Role:    "system",
			Content: req.SystemPrompt,
		})
	}
	messages = append(messages, openRouterMessage{
		Role:    "user",
		Content: req.UserPrompt,
	})

	oReq := openRouterRequest{
		Model:       o.model,
		Messages:    messages,
		Temperature: req.Temperature,
	}
	if req.MaxTokens > 0 {
		oReq.MaxTokens = req.MaxTokens
	}
	if !strings.Contains(strings.ToLower(o.model), "anthropic") && !strings.Contains(strings.ToLower(o.model), "claude") {
		oReq.ResponseFormat = &openRouterResponseFormat{
			Type: "json_object",
		}
	}

	bodyBytes, err := json.Marshal(oReq)
	if err != nil {
		return nil, fmt.Errorf("openrouter provider: marshal request: %w", err)
	}

	start := time.Now()
	url := "https://openrouter.ai/api/v1/chat/completions"

	// Retry transient failures (429 rate limits, 5xx) with exponential backoff.
	// OpenRouter/DeepSeek rate-limits bursts, so a couple of spaced retries turns
	// most failures into successes instead of degrading the lead.
	const maxAttempts = 4
	var respBytes []byte
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 2 * time.Second // 2s, 4s, 6s
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("openrouter provider: create HTTP request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+o.apiKey)
		httpReq.Header.Set("HTTP-Referer", "https://github.com/rakshityadav1868/ai-lead-generation")
		httpReq.Header.Set("X-Title", "AI Lead Generation Platform")

		resp, err := o.client.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("openrouter provider: HTTP call failed: %w", err)
			if o.IsRetryable(lastErr) {
				continue
			}
			return nil, lastErr
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("openrouter provider: read HTTP response body: %w", readErr)
			continue
		}

		if resp.StatusCode == http.StatusOK {
			respBytes = body
			lastErr = nil
			break
		}

		var errRes openRouterResponse
		_ = json.Unmarshal(body, &errRes)
		if errRes.Error != nil {
			lastErr = fmt.Errorf("openrouter provider API error (status %s, code %v): %s", resp.Status, errRes.Error.Code, errRes.Error.Message)
		} else {
			lastErr = fmt.Errorf("openrouter provider API returned non-OK status: %d body: %s", resp.StatusCode, string(body))
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			continue // transient - retry
		}
		return nil, lastErr // non-retryable (4xx other than 429)
	}
	if lastErr != nil {
		return nil, lastErr
	}

	var oRes openRouterResponse
	if err := json.Unmarshal(respBytes, &oRes); err != nil {
		return nil, fmt.Errorf("openrouter provider: unmarshal response: %w", err)
	}

	if len(oRes.Choices) == 0 {
		return nil, fmt.Errorf("openrouter provider: returned empty choices. Response body: %s", string(respBytes))
	}

	content := oRes.Choices[0].Message.Content
	latency := time.Since(start)

	// OpenRouter pricing varies by model; estimate based on standard rates
	inputRate := 0.15 / 1_000_000.0
	outputRate := 0.60 / 1_000_000.0
	estimatedCost := float64(oRes.Usage.PromptTokens)*inputRate + float64(oRes.Usage.CompletionTokens)*outputRate

	return &CompletionResponse{
		Content: content,
		Usage: TokenUsage{
			InputTokens:   oRes.Usage.PromptTokens,
			OutputTokens:  oRes.Usage.CompletionTokens,
			Model:         o.model,
			Latency:       latency,
			EstimatedCost: estimatedCost,
		},
	}, nil
}

func (o *OpenRouterProvider) IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()
	return strings.Contains(errMsg, "429") ||
		strings.Contains(errMsg, "RESOURCE_EXHAUSTED") ||
		strings.Contains(errMsg, "500") ||
		strings.Contains(errMsg, "502") ||
		strings.Contains(errMsg, "503") ||
		strings.Contains(errMsg, "connection reset") ||
		strings.Contains(errMsg, "connection refused") ||
		strings.Contains(errMsg, "EOF")
}
