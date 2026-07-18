package companyclass

import (
	"os"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// Cheap classification model (Spec §7 / Objective): not a frontier reasoner.
const (
	// ClassifyModelDeepSeek is the native DeepSeek API model id.
	ClassifyModelDeepSeek = "deepseek-v4-flash"
	// ClassifyModelOpenRouter is the OpenRouter route for the same model.
	ClassifyModelOpenRouter = "deepseek/deepseek-v4-flash"
)

// ClassifyBackend describes which HTTP backend NewClassifyProvider will use.
type ClassifyBackend string

const (
	BackendDeepSeek   ClassifyBackend = "deepseek"
	BackendOpenRouter ClassifyBackend = "openrouter"
)

// ResolveClassifyBackend picks backend + model for company classification only.
// Server-wide LLM (Gemini, etc.) is intentionally not used here.
//
// Order:
//  1. COMPANY_CLASSIFY_PROVIDER if set (deepseek | openrouter)
//  2. Prefer OpenRouter when OPENROUTER_API_KEY is set — same deepseek-v4-flash
//     model id, avoids native DeepSeek balance failures common in this stack
//  3. else native DeepSeek API when DEEPSEEK_API_KEY is set
//  4. else OpenRouter route (call-time key)
//
// COMPANY_CLASSIFY_MODEL overrides the model id when non-empty.
func ResolveClassifyBackend() (backend ClassifyBackend, model string) {
	overrideModel := strings.TrimSpace(os.Getenv("COMPANY_CLASSIFY_MODEL"))
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COMPANY_CLASSIFY_PROVIDER"))) {
	case "deepseek", "ds":
		backend = BackendDeepSeek
		model = ClassifyModelDeepSeek
	case "openrouter", "or":
		backend = BackendOpenRouter
		model = ClassifyModelOpenRouter
	default:
		// Prefer OpenRouter: project .env already runs LLM_PROVIDER=openrouter
		// with deepseek/deepseek-v4-flash; native DeepSeek may 402 on empty balance.
		if strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")) != "" {
			backend = BackendOpenRouter
			model = ClassifyModelOpenRouter
		} else if strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")) != "" {
			backend = BackendDeepSeek
			model = ClassifyModelDeepSeek
		} else {
			backend = BackendOpenRouter
			model = ClassifyModelOpenRouter
		}
	}
	if overrideModel != "" {
		model = overrideModel
	}
	return backend, model
}

// NewClassifyProvider returns an LLM client pinned to deepseek-v4-flash (or
// env override). The second return is the resolved model id for logging/tests.
func NewClassifyProvider() (llm.Provider, string) {
	backend, model := ResolveClassifyBackend()
	switch backend {
	case BackendDeepSeek:
		return llm.NewDeepSeekProvider("", model), model
	default:
		// Normalize bare deepseek-v4-flash to OpenRouter path when on openrouter.
		m := model
		if m == ClassifyModelDeepSeek || m == "gemini-2.5-flash" {
			m = ClassifyModelOpenRouter
		}
		return llm.NewOpenRouterProvider("", m), m
	}
}

// IsCheapClassifyModel reports whether model is the intended cheap classifier
// (or an explicit COMPANY_CLASSIFY_MODEL override still named deepseek-v4-flash).
func IsCheapClassifyModel(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return m == ClassifyModelDeepSeek ||
		m == ClassifyModelOpenRouter ||
		strings.HasSuffix(m, "/"+ClassifyModelDeepSeek) ||
		strings.Contains(m, "deepseek-v4-flash")
}
