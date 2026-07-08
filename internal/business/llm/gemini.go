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

// GeminiProvider implements the Provider interface for Google's Gemini models.
type GeminiProvider struct {
	apiKey string
	model  string
	client *http.Client
}

// NewGeminiProvider creates a new GeminiProvider instance.
// If apiKey is empty, it falls back to the GEMINI_API_KEY environment variable.
func NewGeminiProvider(apiKey, model string) *GeminiProvider {
	if apiKey == "" {
		apiKey = os.Getenv("GEMINI_API_KEY")
	}
	if model == "" {
		model = "gemini-2.5-flash"
	}
	return &GeminiProvider{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{
			Timeout: 90 * time.Second,
		},
	}
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiInstruction struct {
	Parts []geminiPart `json:"parts"`
}

type generationConfig struct {
	Temperature      float64 `json:"temperature,omitempty"`
	MaxOutputTokens  int     `json:"maxOutputTokens,omitempty"`
	ResponseMimeType string  `json:"responseMimeType,omitempty"`
}

type geminiRequest struct {
	Contents          []geminiContent    `json:"contents"`
	SystemInstruction *geminiInstruction `json:"systemInstruction,omitempty"`
	GenerationConfig  *generationConfig  `json:"generationConfig,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		TotalTokenCount      int `json:"totalTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error,omitempty"`
}

// Complete sends a completion request to the Gemini API.
func (g *GeminiProvider) Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error) {
	if g.apiKey == "" {
		return nil, fmt.Errorf("gemini provider: API key is not set. Please set the GEMINI_API_KEY environment variable")
	}

	start := time.Now()

	// Build the JSON payload.
	gReq := geminiRequest{
		Contents: []geminiContent{
			{
				Parts: []geminiPart{
					{Text: req.UserPrompt},
				},
			},
		},
		GenerationConfig: &generationConfig{
			Temperature:      req.Temperature,
			MaxOutputTokens:  req.MaxTokens,
			ResponseMimeType: "application/json",
		},
	}

	if req.SystemPrompt != "" {
		gReq.SystemInstruction = &geminiInstruction{
			Parts: []geminiPart{
				{Text: req.SystemPrompt},
			},
		}
	}

	bodyBytes, err := json.Marshal(gReq)
	if err != nil {
		return nil, fmt.Errorf("gemini provider: marshal request: %w", err)
	}

	// Prepare URL.
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", g.model, g.apiKey)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("gemini provider: create HTTP request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("gemini provider: HTTP call failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gemini provider: read HTTP response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var errRes geminiResponse
		_ = json.Unmarshal(respBytes, &errRes)
		if errRes.Error != nil {
			return nil, fmt.Errorf("gemini provider API error (status %s, code %d): %s", errRes.Error.Status, errRes.Error.Code, errRes.Error.Message)
		}
		return nil, fmt.Errorf("gemini provider API returned non-OK status: %d body: %s", resp.StatusCode, string(respBytes))
	}

	var gRes geminiResponse
	if err := json.Unmarshal(respBytes, &gRes); err != nil {
		return nil, fmt.Errorf("gemini provider: unmarshal response: %w", err)
	}

	if len(gRes.Candidates) == 0 || len(gRes.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("gemini provider: returned empty candidates or parts. Response body: %s", string(respBytes))
	}

	var sb strings.Builder
	for _, part := range gRes.Candidates[0].Content.Parts {
		sb.WriteString(part.Text)
	}
	content := sb.String()
	latency := time.Since(start)

	// Calculate cost
	// Default Flash rates (Gemini 2.5 Flash / 1.5 Flash):
	// Input: $0.075 / 1M tokens ($0.000000075 / token)
	// Output: $0.30 / 1M tokens ($0.0000003 / token)
	inputRate := 0.075 / 1_000_000.0
	outputRate := 0.30 / 1_000_000.0

	// Gemini Pro rates:
	// Input: $1.25 / 1M tokens ($0.00000125 / token)
	// Output: $5.00 / 1M tokens ($0.000005 / token)
	if strings.Contains(strings.ToLower(g.model), "pro") {
		inputRate = 1.25 / 1_000_000.0
		outputRate = 5.00 / 1_000_000.0
	}

	estimatedCost := float64(gRes.UsageMetadata.PromptTokenCount)*inputRate + float64(gRes.UsageMetadata.CandidatesTokenCount)*outputRate

	return &CompletionResponse{
		Content: content,
		Usage: TokenUsage{
			InputTokens:   gRes.UsageMetadata.PromptTokenCount,
			OutputTokens:  gRes.UsageMetadata.CandidatesTokenCount,
			Model:         g.model,
			Latency:       latency,
			EstimatedCost: estimatedCost,
		},
	}, nil
}

func (g *GeminiProvider) IsRetryable(err error) bool {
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
