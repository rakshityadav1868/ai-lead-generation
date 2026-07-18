package companyclass

import (
	"os"
	"testing"
)

func TestResolveClassifyBackend_DefaultsToDeepseekV4Flash(t *testing.T) {
	// Isolate from ambient classify overrides; keep real keys so backend pick is honest.
	t.Setenv("COMPANY_CLASSIFY_PROVIDER", "")
	t.Setenv("COMPANY_CLASSIFY_MODEL", "")

	backend, model := ResolveClassifyBackend()
	if !IsCheapClassifyModel(model) {
		t.Fatalf("expected deepseek-v4-flash family, got backend=%s model=%q", backend, model)
	}
	// Prefer OpenRouter when key present; else native DeepSeek; always flash model.
	if os.Getenv("OPENROUTER_API_KEY") != "" {
		if backend != BackendOpenRouter || model != ClassifyModelOpenRouter {
			t.Fatalf("with OPENROUTER_API_KEY: backend=%s model=%q", backend, model)
		}
	} else if os.Getenv("DEEPSEEK_API_KEY") != "" {
		if backend != BackendDeepSeek || model != ClassifyModelDeepSeek {
			t.Fatalf("with DEEPSEEK_API_KEY only: backend=%s model=%q", backend, model)
		}
	} else {
		if backend != BackendOpenRouter || model != ClassifyModelOpenRouter {
			t.Fatalf("no keys: backend=%s model=%q", backend, model)
		}
	}
}

func TestResolveClassifyBackend_OpenRouterOverride(t *testing.T) {
	t.Setenv("COMPANY_CLASSIFY_PROVIDER", "openrouter")
	t.Setenv("COMPANY_CLASSIFY_MODEL", "")
	backend, model := ResolveClassifyBackend()
	if backend != BackendOpenRouter {
		t.Fatalf("backend %s", backend)
	}
	if model != ClassifyModelOpenRouter {
		t.Fatalf("model %q", model)
	}
	if !IsCheapClassifyModel(model) {
		t.Fatal("openrouter route must still be cheap flash")
	}
}

func TestResolveClassifyBackend_ModelOverrideStillFlash(t *testing.T) {
	t.Setenv("COMPANY_CLASSIFY_PROVIDER", "deepseek")
	t.Setenv("COMPANY_CLASSIFY_MODEL", "deepseek-v4-flash")
	_, model := ResolveClassifyBackend()
	if model != ClassifyModelDeepSeek {
		t.Fatalf("model %q", model)
	}
}

func TestNewClassifyProvider_ReturnsCheapModel(t *testing.T) {
	t.Setenv("COMPANY_CLASSIFY_PROVIDER", "openrouter")
	t.Setenv("COMPANY_CLASSIFY_MODEL", "")
	p, model := NewClassifyProvider()
	if p == nil {
		t.Fatal("provider nil")
	}
	if !IsCheapClassifyModel(model) {
		t.Fatalf("not cheap: %q", model)
	}
	if model != ClassifyModelOpenRouter {
		t.Fatalf("want %s got %s", ClassifyModelOpenRouter, model)
	}
}

func TestIsCheapClassifyModel(t *testing.T) {
	if !IsCheapClassifyModel("deepseek-v4-flash") {
		t.Fatal("native")
	}
	if !IsCheapClassifyModel("deepseek/deepseek-v4-flash") {
		t.Fatal("openrouter")
	}
	if IsCheapClassifyModel("gpt-4o") || IsCheapClassifyModel("gemini-2.5-pro") {
		t.Fatal("frontier models must not count as cheap classify")
	}
}
