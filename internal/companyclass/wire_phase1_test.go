package companyclass_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
)

// TestPhase1ShadowWire_Structural proves shipped server paths call shadow
// classification and do not apply Match hide results to drop leads.
func TestPhase1ShadowWire_Structural(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	// internal/companyclass → repo root
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))

	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	shadow := read("cmd/server/company_class_shadow.go")
	if !strings.Contains(shadow, "companyclass.RunShadow") {
		t.Fatal("shadow helper must call companyclass.RunShadow")
	}
	if !strings.Contains(shadow, "NewClassifyProvider") && !strings.Contains(shadow, "classifyProvider") {
		t.Fatal("shadow must use dedicated classify provider (deepseek-v4-flash path)")
	}
	// Phase 3: visibility applied after classify (hide-with-reason, never delete leads).
	if !strings.Contains(shadow, "ApplyClassificationVisibility") {
		t.Fatal("must apply classification visibility after classify")
	}
	// Must not drop the leads slice inside classify helper (hide is DB visibility).
	if strings.Contains(shadow, "FilterQualified") {
		t.Fatal("classify helper must not run company-fit FilterQualified")
	}

	launch := read("cmd/server/launch_job.go")
	if !strings.Contains(launch, "shadowClassifyCompaniesForCampaign") {
		t.Fatal("agent launch must call shadowClassifyCompaniesForCampaign")
	}
	// Ingest first (writes class_company_id), then classify + visibility.
	// Discovery ingests inside runUnipileDiscovery via its lead sink, so that
	// call is what must precede classification.
	idxShadow := strings.Index(launch, "shadowClassifyCompaniesForCampaign")
	idxIngest := strings.Index(launch, "runUnipileDiscovery")
	if idxShadow < 0 || idxIngest < 0 || idxIngest > idxShadow {
		t.Fatal("launch must ingest then classify/visibility")
	}

	// The recurring 8h batch must classify too: when only launch did it, a
	// failed lookup left competitors untagged on every later run.
	batch := read("cmd/server/outbound_discovery_job.go")
	if !strings.Contains(batch, "shadowClassifyCompaniesForCampaign") {
		t.Fatal("recurring discovery batch must classify+visibility")
	}
	idxBatchShadow := strings.Index(batch, "shadowClassifyCompaniesForCampaign")
	idxBatchIngest := strings.Index(batch, "runUnipileDiscovery")
	if idxBatchIngest < 0 || idxBatchIngest > idxBatchShadow {
		t.Fatal("recurring batch must ingest then classify/visibility")
	}

	mainRoutes := read("cmd/server/main.go")
	for _, route := range []string{
		"/v1/classification/summary",
		"/v1/classification/unhide",
		"/v1/classification/hide",
	} {
		if !strings.Contains(mainRoutes, route) {
			t.Fatalf("missing route %s", route)
		}
	}

	main := read("cmd/server/main.go")
	if !strings.Contains(main, "NewClassifyProvider") {
		t.Fatal("server main must construct dedicated classify provider")
	}
	if !strings.Contains(main, "classProvider") {
		t.Fatal("server must store classProvider separate from general LLM")
	}

	// Provider selection resolves to cheap flash model.
	_, model := companyclass.NewClassifyProvider()
	if !companyclass.IsCheapClassifyModel(model) {
		t.Fatalf("classify model must be deepseek-v4-flash family, got %q", model)
	}

	// Disable switch exists.
	if !strings.Contains(read("internal/companyclass/shadow.go"), "COMPANY_CLASSIFY_SHADOW") {
		t.Fatal("must honor COMPANY_CLASSIFY_SHADOW disable env")
	}
}

func TestShadowEnabled_DisableSwitch(t *testing.T) {
	t.Setenv("COMPANY_CLASSIFY_SHADOW", "0")
	if companyclass.ShadowEnabled() {
		t.Fatal("COMPANY_CLASSIFY_SHADOW=0 must disable")
	}
	t.Setenv("COMPANY_CLASSIFY_SHADOW", "false")
	if companyclass.ShadowEnabled() {
		t.Fatal("false must disable")
	}
	t.Setenv("COMPANY_CLASSIFY_SHADOW", "")
	if !companyclass.ShadowEnabled() {
		t.Fatal("default on")
	}
}
