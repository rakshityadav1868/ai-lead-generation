package hiring

import "testing"

func TestGroupByCompany_CollapsesAndDedupes(t *testing.T) {
	items := []map[string]any{
		{"companyName": "Acme", "companyLinkedinUrl": "https://linkedin.com/company/acme", "title": "SDR"},
		{"companyName": "Acme", "companyLinkedinUrl": "https://linkedin.com/company/acme", "title": "SDR"},        // dup role → collapsed
		{"companyName": "Acme", "companyLinkedinUrl": "https://linkedin.com/company/acme", "title": "Account Executive"},
		{"companyName": "Beta", "companyUrl": "https://linkedin.com/company/beta", "title": "BDR"},
	}
	got := groupByCompany(items)
	if len(got) != 2 {
		t.Fatalf("expected 2 companies, got %d", len(got))
	}
	byName := map[string]int{}
	for _, c := range got {
		byName[c.Name] = len(c.Signals)
	}
	if byName["Acme"] != 2 {
		t.Fatalf("Acme should have 2 deduped hiring signals, got %d", byName["Acme"])
	}
	if byName["Beta"] != 1 {
		t.Fatalf("Beta should have 1 hiring signal, got %d", byName["Beta"])
	}
}

func TestGroupByCompany_SkipsRowsWithoutIdentity(t *testing.T) {
	items := []map[string]any{
		{"title": "SDR"}, // no company name or URL → skipped
	}
	if got := groupByCompany(items); len(got) != 0 {
		t.Fatalf("expected 0 companies for identity-less rows, got %d", len(got))
	}
}
