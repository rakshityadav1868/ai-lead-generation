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

// DeepSeekProvider implements the Provider interface for DeepSeek models.
type DeepSeekProvider struct {
	apiKey string
	model  string
	client *http.Client
}

// NewDeepSeekProvider creates a new DeepSeekProvider instance.
func NewDeepSeekProvider(apiKey, model string) *DeepSeekProvider {
	if apiKey == "" {
		apiKey = os.Getenv("DEEPSEEK_API_KEY")
	}
	if model == "" {
		model = "deepseek-v4-flash"
	}
	return &DeepSeekProvider{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{
			Timeout: 90 * time.Second,
		},
	}
}

type deepSeekMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type deepSeekResponseFormat struct {
	Type string `json:"type"`
}

type deepSeekRequest struct {
	Model          string                  `json:"model"`
	Messages       []deepSeekMessage       `json:"messages"`
	Temperature    float64                 `json:"temperature"`
	MaxTokens      int                     `json:"max_tokens,omitempty"`
	ResponseFormat *deepSeekResponseFormat `json:"response_format,omitempty"`
}

type deepSeekResponse struct {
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

// Complete sends a chat completion request to the DeepSeek API.
func (d *DeepSeekProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if d.apiKey == "" {
		return nil, fmt.Errorf("deepseek provider: API key is not set. Please set the DEEPSEEK_API_KEY environment variable")
	}

	messages := make([]deepSeekMessage, 0)
	if req.SystemPrompt != "" {
		messages = append(messages, deepSeekMessage{
			Role:    "system",
			Content: req.SystemPrompt,
		})
	}
	messages = append(messages, deepSeekMessage{
		Role:    "user",
		Content: req.UserPrompt,
	})

	dReq := deepSeekRequest{
		Model:       d.model,
		Messages:    messages,
		Temperature: req.Temperature,
	}
	if req.MaxTokens > 0 {
		dReq.MaxTokens = req.MaxTokens
	}
	// DeepSeek supports JSON output mode
	dReq.ResponseFormat = &deepSeekResponseFormat{
		Type: "json_object",
	}

	bodyBytes, err := json.Marshal(dReq)
	if err != nil {
		return nil, fmt.Errorf("deepseek provider: marshal request: %w", err)
	}

	start := time.Now()
	url := "https://api.deepseek.com/chat/completions"

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("deepseek provider: create HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+d.apiKey)

	resp, err := d.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("deepseek provider: HTTP call failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("deepseek provider: read HTTP response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var errRes deepSeekResponse
		_ = json.Unmarshal(respBytes, &errRes)
		if errRes.Error != nil {
			return nil, fmt.Errorf("deepseek provider API error (status %s, code %v): %s", resp.Status, errRes.Error.Code, errRes.Error.Message)
		}
		return nil, fmt.Errorf("deepseek provider API returned non-OK status: %d body: %s", resp.StatusCode, string(respBytes))
	}

	var dRes deepSeekResponse
	if err := json.Unmarshal(respBytes, &dRes); err != nil {
		return nil, fmt.Errorf("deepseek provider: unmarshal response: %w", err)
	}

	if len(dRes.Choices) == 0 {
		return nil, fmt.Errorf("deepseek provider: returned empty choices. Response body: %s", string(respBytes))
	}

	content := dRes.Choices[0].Message.Content
	latency := time.Since(start)

	// Calculate cost
	// DeepSeek V4 Flash (deepseek-v4-flash):
	// Input: $0.14 / 1M tokens ($0.00000014 / token)
	// Output: $0.28 / 1M tokens ($0.00000028 / token)
	inputRate := 0.14 / 1_000_000.0
	outputRate := 0.28 / 1_000_000.0

	// DeepSeek R1 (deepseek-reasoner):
	// Input: $0.55 / 1M tokens ($0.00000055 / token)
	// Output: $2.19 / 1M tokens ($0.00000219 / token)
	if strings.Contains(strings.ToLower(d.model), "reasoner") {
		inputRate = 0.55 / 1_000_000.0
		outputRate = 2.19 / 1_000_000.0
	}

	estimatedCost := float64(dRes.Usage.PromptTokens)*inputRate + float64(dRes.Usage.CompletionTokens)*outputRate

	return &CompletionResponse{
		Content: content,
		Usage: TokenUsage{
			InputTokens:   dRes.Usage.PromptTokens,
			OutputTokens:  dRes.Usage.CompletionTokens,
			Model:         d.model,
			Latency:       latency,
			EstimatedCost: estimatedCost,
		},
	}, nil
}

// IsRetryable reports transient DeepSeek API / network failures.
func (d *DeepSeekProvider) IsRetryable(err error) bool {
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
		strings.Contains(errMsg, "EOF") ||
		strings.Contains(errMsg, "timeout")
}
