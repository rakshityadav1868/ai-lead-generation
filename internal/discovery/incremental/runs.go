package incremental

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type RunMetadata struct {
	RunID          string        `json:"run_id"`
	Started        time.Time     `json:"started"`
	Finished       time.Time     `json:"finished"`
	Duration       string        `json:"duration"`
	CompaniesFound int           `json:"companies_found"`
	New            int           `json:"new"`
	Updated        int           `json:"updated"`
	Unchanged      int           `json:"unchanged"`
	Stale          int           `json:"stale"`
	Queries        int           `json:"queries"`
	Runtime        time.Duration `json:"runtime"`
	LLMCost        float64       `json:"llm_cost"`
}

// AppendRunMetadata loads the runs slice, appends a new run log, and saves it.
func AppendRunMetadata(path string, meta RunMetadata) error {
	var runs []RunMetadata

	if _, err := os.Stat(path); err == nil {
		if data, readErr := os.ReadFile(path); readErr == nil {
			_ = json.Unmarshal(data, &runs)
		}
	}

	runs = append(runs, meta)

	dir := filepath.Dir(path)
	_ = os.MkdirAll(dir, 0755)

	data, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
