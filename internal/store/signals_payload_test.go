package store

import (
	"encoding/json"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestPayloadJSONIsObjectNotString(t *testing.T) {
	raw := payloadJSON(signalstore.WatcherJob{
		ICPTitles: []string{"VP Sales", "CRO"},
	})
	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	m, ok := probe.(map[string]any)
	if !ok {
		t.Fatalf("payload must be JSON object, got %T %s", probe, raw)
	}
	titles, ok := m["icp_titles"].([]any)
	if !ok || len(titles) != 2 {
		t.Fatalf("icp_titles missing: %v", m)
	}
}

func TestApplyPayloadDoubleEncodedString(t *testing.T) {
	// Simulate the production bug: jsonb holding a JSON string of the object.
	inner := `{"icp_titles":["VP Sales","Head of Sales"],"icp_seniorities":["vp"]}`
	double, _ := json.Marshal(inner) // quotes + escapes → what pg sent back as bytes sometimes
	// Also the form pgx returns for jsonb string values:
	asDB := []byte(`"{\"icp_titles\":[\"VP Sales\",\"Head of Sales\"],\"icp_seniorities\":[\"vp\"]}"`)

	for _, raw := range [][]byte{double, asDB, []byte(inner)} {
		var j signalstore.WatcherJob
		applyPayload(&j, raw)
		if len(j.ICPTitles) != 2 {
			t.Fatalf("titles not loaded from %s → %v", raw, j.ICPTitles)
		}
		if j.ICPTitles[0] != "VP Sales" {
			t.Fatalf("got %v", j.ICPTitles)
		}
	}
}
