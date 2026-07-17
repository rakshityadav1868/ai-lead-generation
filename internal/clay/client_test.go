package clay_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestParseLeadsJSON_ArrayAndWrap(t *testing.T) {
	leads, err := clay.ParseLeadsJSON([]byte(`[
	  {"signal_kind":"job_change","name":"A","title":"CTO","company_name":"X","linkedin_url":"https://www.linkedin.com/in/a","email":"a@x.com"}
	]`))
	if err != nil || len(leads) != 1 {
		t.Fatalf("array: %v %#v", err, leads)
	}
	leads, err = clay.ParseLeadsJSON([]byte(`{"leads":[{"signal_kind":"hiring","name":"B","title":"VP","company_name":"Y"}]}`))
	if err != nil || len(leads) != 1 || leads[0].Name != "B" {
		t.Fatalf("wrap: %v %#v", err, leads)
	}
}

func TestEnvClient_KeyMeansPublicAPIConfigured(t *testing.T) {
	// Key alone means Public API path is configured (real search, not fake URL).
	t.Setenv("CLAY_API_KEY", "fake-key")
	t.Setenv("CLAY_PUBLIC_API_KEY", "")
	t.Setenv("CLAY_FIND_URL", "")
	t.Setenv("CLAY_LEADS_FILE", "")
	c := clay.NewEnvClient()
	if !c.LiveConfigured() {
		t.Fatal("key alone should count as live configured (Public API)")
	}
	hint := clay.ConfigHint()
	if hint == "" {
		t.Fatal("empty hint")
	}
}

func TestEnvClient_LeadsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "leads.json")
	if err := os.WriteFile(path, []byte(`{"leads":[{"signal_kind":"job_change","name":"File Person","title":"CTO","company_name":"Co","email":"f@co.com","linkedin_url":"https://www.linkedin.com/in/file"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAY_API_KEY", "")
	t.Setenv("CLAY_FIND_URL", "")
	t.Setenv("CLAY_LEADS_FILE", path)
	c := clay.NewEnvClient()
	leads, err := c.FindLeads(t.Context(), &clay.ExportRequest{MaxLeads: 12})
	if err != nil {
		t.Fatal(err)
	}
	if len(leads) != 1 || leads[0].Name != "File Person" {
		t.Fatalf("%+v", leads)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(len(s) > 0 && (func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		})()))
}
