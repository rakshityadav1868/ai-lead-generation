package store

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
)

func TestExtractProductCategoryJSON(t *testing.T) {
	if got := extractProductCategoryJSON([]byte(`{"product_category":"payments_billing"}`)); got != "payments_billing" {
		t.Fatalf("got %q", got)
	}
	// Double-encoded jsonb string.
	if got := extractProductCategoryJSON([]byte(`"{\"product_category\":\"lead_generation\"}"`)); got != "lead_generation" {
		t.Fatalf("double-encoded got %q", got)
	}
	if got := extractProductCategoryJSON([]byte(`{}`)); got != "" {
		t.Fatalf("empty object got %q", got)
	}
	if got := extractProductCategoryJSON(nil); got != "" {
		t.Fatalf("nil got %q", got)
	}
}

func TestFinalizeClassificationICP_EmptyUsesDefault(t *testing.T) {
	icp := finalizeClassificationICP([]byte(`{}`), true, "payments_billing", []string{"B2B SaaS", "Technology"})
	if companyclass.ICPFilterIsEmpty(icp) {
		t.Fatal("expected DefaultScoutFilter dimensions when stored filter empty")
	}
	if icp.UserProductCategory != "payments_billing" {
		t.Fatalf("product cat %q", icp.UserProductCategory)
	}
	if len(icp.UserBuyerIndustries) == 0 {
		t.Fatal("expected mapped buyer industries from campaign industries")
	}
}

func TestFinalizeClassificationICP_EmptyProductCatUnset(t *testing.T) {
	icp := finalizeClassificationICP([]byte(`{}`), true, "", nil)
	if icp.UserProductCategory != "" {
		t.Fatalf("empty product_category should leave UserProductCategory unset, got %q", icp.UserProductCategory)
	}
}
