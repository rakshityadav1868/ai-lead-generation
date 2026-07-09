package safety

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type CheckpointState struct {
	CurrentQueryIndex   int       `json:"current_query_index"`
	CurrentQueryText    string    `json:"current_query_text"`
	CurrentPage         int       `json:"current_page"`
	DiscoveredCompanies []string  `json:"discovered_companies"`
	VisitedCompanies    []string  `json:"visited_companies"`
	RemainingRiskBudget int       `json:"remaining_risk_budget"`
	LastUpdated         time.Time `json:"last_updated"`
}

type CheckpointManager struct {
	mu  sync.Mutex
	dir string
}

func NewCheckpointManager(dir string) *CheckpointManager {
	if dir == "" {
		dir = ".discovery"
	}
	_ = os.MkdirAll(dir, 0755)
	return &CheckpointManager{dir: dir}
}

func (c *CheckpointManager) filePath() string {
	return filepath.Join(c.dir, "session_checkpoint.json")
}

func (c *CheckpointManager) Save(state CheckpointState) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	state.LastUpdated = time.Now()
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.filePath(), data, 0644)
}

func (c *CheckpointManager) Load() (*CheckpointState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	data, err := os.ReadFile(c.filePath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var state CheckpointState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func (c *CheckpointManager) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	err := os.Remove(c.filePath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
