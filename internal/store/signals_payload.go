package store

import (
	"encoding/json"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

type jobPayload struct {
	ICPTitles      []string `json:"icp_titles,omitempty"`
	ICPSeniorities []string `json:"icp_seniorities,omitempty"`
	ICPIndustries  []string `json:"icp_industries,omitempty"`
	ICPSizes       []string `json:"icp_sizes,omitempty"`
	ICPLocations   []string `json:"icp_locations,omitempty"`
}

// payloadJSON returns a JSON *object* as bytes for jsonb columns.
// Returning a Go string caused double-encoding: jsonb_typeof(payload)='string'
// and ICP titles never loaded → every commenter was treated as ICP match.
func payloadJSON(j signalstore.WatcherJob) []byte {
	b, err := json.Marshal(jobPayload{
		ICPTitles:      j.ICPTitles,
		ICPSeniorities: j.ICPSeniorities,
		ICPIndustries:  j.ICPIndustries,
		ICPSizes:       j.ICPSizes,
		ICPLocations:   j.ICPLocations,
	})
	if err != nil || len(b) == 0 {
		return []byte("{}")
	}
	return b
}

func applyPayload(j *signalstore.WatcherJob, raw []byte) {
	if len(raw) == 0 {
		return
	}
	raw = unwrapJSONObject(raw)
	var p jobPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	j.ICPTitles = p.ICPTitles
	j.ICPSeniorities = p.ICPSeniorities
	j.ICPIndustries = p.ICPIndustries
	j.ICPSizes = p.ICPSizes
	j.ICPLocations = p.ICPLocations
}

// unwrapJSONObject fixes accidental double-encoding where the jsonb column
// holds a JSON string whose content is the real object.
func unwrapJSONObject(raw []byte) []byte {
	raw = bytesTrimSpace(raw)
	if len(raw) == 0 {
		return raw
	}
	// Already an object.
	if raw[0] == '{' {
		return raw
	}
	// JSON string → peel once (or twice if triple-encoded).
	for i := 0; i < 2; i++ {
		var asString string
		if err := json.Unmarshal(raw, &asString); err != nil || asString == "" {
			break
		}
		raw = []byte(asString)
		raw = bytesTrimSpace(raw)
		if len(raw) > 0 && raw[0] == '{' {
			return raw
		}
	}
	return raw
}

func bytesTrimSpace(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\n' || b[i] == '\t' || b[i] == '\r') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\n' || b[j-1] == '\t' || b[j-1] == '\r') {
		j--
	}
	return b[i:j]
}
