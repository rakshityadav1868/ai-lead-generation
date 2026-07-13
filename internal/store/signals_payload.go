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
}

func payloadJSON(j signalstore.WatcherJob) string {
	b, _ := json.Marshal(jobPayload{
		ICPTitles:      j.ICPTitles,
		ICPSeniorities: j.ICPSeniorities,
		ICPIndustries:  j.ICPIndustries,
		ICPSizes:       j.ICPSizes,
	})
	if len(b) == 0 {
		return "{}"
	}
	return string(b)
}

func applyPayload(j *signalstore.WatcherJob, raw []byte) {
	if len(raw) == 0 {
		return
	}
	var p jobPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	j.ICPTitles = p.ICPTitles
	j.ICPSeniorities = p.ICPSeniorities
	j.ICPIndustries = p.ICPIndustries
	j.ICPSizes = p.ICPSizes
}
