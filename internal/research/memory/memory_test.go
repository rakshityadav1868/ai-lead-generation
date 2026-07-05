package memory

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

func fixtureReport(verdict research.VerdictType, researchedAt time.Time) research.ResearchReport {
	return research.ResearchReport{
		CompanyID:   "acme",
		CompanyName: "Acme",
		ICPMatch:    map[research.Dimension]research.DimensionAssessment{},
		Verdict: research.ResearchVerdict{
			CompanyID:    "acme",
			Verdict:      verdict,
			ICPHash:      "hash_v1",
			ResearchedAt: researchedAt,
		},
	}
}

func ttls() TTLs {
	return TTLs{Rejected: 30 * 24 * time.Hour, Insufficient: 7 * 24 * time.Hour, Approved: 14 * 24 * time.Hour}
}

func TestMemorySkipRules(t *testing.T) {
	dir := t.TempDir()
	m := Load(dir)
	now := time.Now()

	if err := m.Record(fixtureReport(research.VerdictRejected, now), "fp_1"); err != nil {
		t.Fatalf("record: %v", err)
	}

	t.Run("fresh verdict is served", func(t *testing.T) {
		if _, ok := m.Lookup("acme", "fp_1", "hash_v1", ttls(), now.Add(time.Hour)); !ok {
			t.Error("fresh, unchanged company must be a memory hit")
		}
	})
	t.Run("ICP change re-opens", func(t *testing.T) {
		if _, ok := m.Lookup("acme", "fp_1", "hash_v2", ttls(), now.Add(time.Hour)); ok {
			t.Error("an ICP change must re-open the verdict")
		}
	})
	t.Run("discovery change re-opens", func(t *testing.T) {
		if _, ok := m.Lookup("acme", "fp_2", "hash_v1", ttls(), now.Add(time.Hour)); ok {
			t.Error("a changed discovery fingerprint must re-open the verdict")
		}
	})
	t.Run("TTL expiry re-opens", func(t *testing.T) {
		if _, ok := m.Lookup("acme", "fp_1", "hash_v1", ttls(), now.Add(31*24*time.Hour)); ok {
			t.Error("an expired verdict must be re-researched")
		}
	})
	t.Run("errored verdicts always retry", func(t *testing.T) {
		_ = m.Record(fixtureReport(research.VerdictErrored, now), "fp_1")
		if _, ok := m.Lookup("acme", "fp_1", "hash_v1", ttls(), now.Add(time.Minute)); ok {
			t.Error("errored verdicts must never be served from memory")
		}
	})
}

func TestMemoryPersistsAcrossLoads(t *testing.T) {
	dir := t.TempDir()
	m := Load(dir)
	now := time.Now()
	if err := m.Record(fixtureReport(research.VerdictApproved, now), "fp_1"); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := m.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded := Load(dir)
	entry, ok := reloaded.Lookup("acme", "fp_1", "hash_v1", ttls(), now.Add(time.Hour))
	if !ok {
		t.Fatal("entry must survive a reload")
	}
	report, err := reloaded.LoadReport(entry)
	if err != nil {
		t.Fatalf("load report: %v", err)
	}
	if report.CompanyName != "Acme" || report.Verdict.Verdict != research.VerdictApproved {
		t.Errorf("report did not round-trip: %+v", report.Verdict)
	}
}
