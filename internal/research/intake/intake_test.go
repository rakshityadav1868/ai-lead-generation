package intake

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// ── helpers ─────────────────────────────────────────────────────────────────

func dossierWith(decision, website, linkedin string) research.CompanyDossier {
	return research.CompanyDossier{
		ID:                "cid_" + decision,
		Name:              "Company " + decision,
		DiscoveryDecision: decision,
		Website:           website,
		WebsiteDomain:     cleanDomain(website),
		LinkedInURL:       linkedin,
	}
}

var defaultAllowed = map[string]bool{
	"HOT_LEAD":  true,
	"QUALIFIED": true,
}

// ── AdmitWithReasons ─────────────────────────────────────────────────────────

func TestAdmitWithReasons_HotLeadAdmitted(t *testing.T) {
	d := dossierWith("HOT_LEAD", "https://acme.io", "https://linkedin.com/company/acme")
	admitted, decisions := AdmitWithReasons([]research.CompanyDossier{d}, []string{"HOT_LEAD", "QUALIFIED"})

	if len(admitted) != 1 {
		t.Fatalf("expected 1 admitted, got %d", len(admitted))
	}
	if len(decisions) != 1 {
		t.Fatalf("expected 1 decision, got %d", len(decisions))
	}
	if !decisions[0].Admitted {
		t.Errorf("HOT_LEAD should be admitted; reasons: %v", decisions[0].Reasons)
	}
}

func TestAdmitWithReasons_QualifiedAdmitted(t *testing.T) {
	d := dossierWith("QUALIFIED", "https://beta.io", "https://linkedin.com/company/beta")
	admitted, decisions := AdmitWithReasons([]research.CompanyDossier{d}, []string{"HOT_LEAD", "QUALIFIED"})
	if len(admitted) != 1 {
		t.Fatalf("expected 1 admitted, got %d", len(admitted))
	}
	if !decisions[0].Admitted {
		t.Errorf("QUALIFIED should be admitted")
	}
}

func TestAdmitWithReasons_RejectRejected(t *testing.T) {
	d := dossierWith("REJECT", "", "")
	admitted, decisions := AdmitWithReasons([]research.CompanyDossier{d}, []string{"HOT_LEAD", "QUALIFIED"})
	if len(admitted) != 0 {
		t.Fatalf("REJECT must not be admitted")
	}
	if decisions[0].Admitted {
		t.Error("decision must be Admitted=false for REJECT")
	}
}

func TestAdmitWithReasons_LowPriorityRejected(t *testing.T) {
	d := dossierWith("LOW_PRIORITY", "", "")
	_, decisions := AdmitWithReasons([]research.CompanyDossier{d}, []string{"HOT_LEAD", "QUALIFIED"})
	if decisions[0].Admitted {
		t.Error("LOW_PRIORITY must be rejected")
	}
}

func TestAdmitWithReasons_EmptyDecisionRejected(t *testing.T) {
	d := dossierWith("", "", "")
	_, decisions := AdmitWithReasons([]research.CompanyDossier{d}, []string{"HOT_LEAD", "QUALIFIED"})
	if decisions[0].Admitted {
		t.Error("empty decision must be rejected")
	}
}

// ── Invariant: every rejection has ≥ 1 reason ────────────────────────────────

func TestEveryRejectionHasAtLeastOneReason(t *testing.T) {
	dossiers := []research.CompanyDossier{
		dossierWith("REJECT", "", ""),
		dossierWith("LOW_PRIORITY", "https://x.io", ""),
		dossierWith("DISQUALIFIED", "", "https://linkedin.com/company/x"),
		dossierWith("", "", ""),
		dossierWith("SOMETHING_ELSE", "https://y.io", "https://linkedin.com/company/y"),
	}
	_, decisions := AdmitWithReasons(dossiers, []string{"HOT_LEAD", "QUALIFIED"})
	for _, dec := range decisions {
		if dec.Admitted {
			continue
		}
		if len(dec.Reasons) == 0 {
			t.Errorf("rejected candidate %q has zero reasons", dec.CandidateName)
		}
	}
}

// ── Invariant: stage is always set ────────────────────────────────────────────

func TestEveryDecisionHasStage(t *testing.T) {
	dossiers := []research.CompanyDossier{
		dossierWith("HOT_LEAD", "https://a.io", "https://linkedin.com/company/a"),
		dossierWith("REJECT", "", ""),
	}
	_, decisions := AdmitWithReasons(dossiers, []string{"HOT_LEAD", "QUALIFIED"})
	for _, dec := range decisions {
		if strings.TrimSpace(dec.Stage) == "" {
			t.Errorf("decision for %q has empty stage", dec.CandidateName)
		}
	}
}

// ── RejectionStats sums equal to rejected count ───────────────────────────────

func TestRejectionStats_SumsMatchRejected(t *testing.T) {
	dossiers := []research.CompanyDossier{
		dossierWith("HOT_LEAD", "https://a.io", "https://linkedin.com/company/a"),
		dossierWith("REJECT", "", ""),
		dossierWith("REJECT", "https://b.io", ""),
		dossierWith("LOW_PRIORITY", "", ""),
		dossierWith("", "", ""),
	}
	_, decisions := AdmitWithReasons(dossiers, []string{"HOT_LEAD", "QUALIFIED"})

	rejectedCount := 0
	for _, d := range decisions {
		if !d.Admitted {
			rejectedCount++
		}
	}

	stats := RejectionStats(decisions)

	// Primary-category counts (no "Missing:" prefix) must sum to rejected count.
	primarySum := 0
	for k, v := range stats {
		if !strings.HasPrefix(k, "Missing:") {
			primarySum += v
		}
	}
	if primarySum != rejectedCount {
		t.Errorf("primary rejection stats sum = %d, want %d (rejected); stats: %v", primarySum, rejectedCount, stats)
	}
}

// ── SaveIntakeReport writes valid JSON ─────────────────────────────────────────

func TestSaveIntakeReport_WritesValidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "intake.json")

	decisions := []AdmissionDecision{
		{CandidateID: "c1", CandidateName: "Alpha", Admitted: true, Stage: "DiscoveryDecisionGate", Reasons: []string{"HOT_LEAD"}},
		{CandidateID: "c2", CandidateName: "Beta", Admitted: false, Stage: "DiscoveryDecisionGate", Reasons: []string{"REJECT"}, Missing: []string{"website"}},
	}

	if err := SaveIntakeReport(path, decisions); err != nil {
		t.Fatalf("SaveIntakeReport error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read intake.json: %v", err)
	}

	var loaded []AdmissionDecision
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal intake.json: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("expected 2 decisions, got %d", len(loaded))
	}
	if loaded[0].CandidateID != "c1" || !loaded[0].Admitted {
		t.Errorf("first decision mismatch: %+v", loaded[0])
	}
	if loaded[1].CandidateID != "c2" || loaded[1].Admitted {
		t.Errorf("second decision mismatch: %+v", loaded[1])
	}
}

// ── SaveIntakeReport creates directory if missing ─────────────────────────────

func TestSaveIntakeReport_CreatesDir(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "nested", "dir", "intake.json")
	if err := SaveIntakeReport(path, nil); err != nil {
		t.Fatalf("SaveIntakeReport should create dirs: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("intake.json not created: %v", err)
	}
}

// ── Admitted dossiers match Admitted=true decisions ───────────────────────────

func TestAdmittedCandidatesContinueToPlanning(t *testing.T) {
	dossiers := []research.CompanyDossier{
		dossierWith("HOT_LEAD", "https://a.io", "https://linkedin.com/company/a"),
		dossierWith("QUALIFIED", "https://b.io", "https://linkedin.com/company/b"),
		dossierWith("REJECT", "", ""),
		dossierWith("LOW_PRIORITY", "", ""),
	}
	admitted, decisions := AdmitWithReasons(dossiers, []string{"HOT_LEAD", "QUALIFIED"})

	// Count decisions with Admitted=true.
	decAdmittedCount := 0
	for _, d := range decisions {
		if d.Admitted {
			decAdmittedCount++
		}
	}

	if len(admitted) != 2 {
		t.Errorf("expected 2 admitted dossiers, got %d", len(admitted))
	}
	if decAdmittedCount != 2 {
		t.Errorf("expected 2 admitted decisions, got %d", decAdmittedCount)
	}
	if len(admitted) != decAdmittedCount {
		t.Errorf("admitted dossiers (%d) != admitted decisions (%d)", len(admitted), decAdmittedCount)
	}
}

// ── MostCommonRejection ───────────────────────────────────────────────────────

func TestMostCommonRejection(t *testing.T) {
	dossiers := []research.CompanyDossier{
		dossierWith("REJECT", "", ""),
		dossierWith("REJECT", "", ""),
		dossierWith("REJECT", "", ""),
		dossierWith("LOW_PRIORITY", "", ""),
	}
	_, decisions := AdmitWithReasons(dossiers, []string{"HOT_LEAD", "QUALIFIED"})
	top := MostCommonRejection(decisions)
	if !strings.Contains(top, "REJECT") {
		t.Errorf("expected REJECT to be most common, got %q", top)
	}
}

// ── admitted=0 scenario is detectable from the decisions slice ────────────────

func TestZeroAdmittedIsDetectable(t *testing.T) {
	dossiers := []research.CompanyDossier{
		dossierWith("REJECT", "", ""),
		dossierWith("LOW_PRIORITY", "", ""),
	}
	admitted, decisions := AdmitWithReasons(dossiers, []string{"HOT_LEAD", "QUALIFIED"})

	if len(admitted) != 0 {
		t.Fatalf("expected 0 admitted, got %d", len(admitted))
	}
	// Caller code checks this condition to return a hard error.
	if len(admitted) == 0 && len(decisions) == 0 {
		t.Error("decisions must not be empty even when admitted=0")
	}
	// Ensure every decision is rejected and has a reason.
	for _, d := range decisions {
		if d.Admitted {
			t.Errorf("unexpected admitted decision: %+v", d)
		}
		if len(d.Reasons) == 0 {
			t.Errorf("rejected decision has no reasons: %+v", d)
		}
	}
}
