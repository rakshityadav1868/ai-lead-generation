package adaptive

import (
	"encoding/json"
	"io/ioutil"
	"os"
)

type QueryEffectiveness struct {
	Query              string `json:"query"`
	CompaniesFound     int    `json:"companies_found"`
	QualifiedCompanies int    `json:"qualified_companies"`
	PostsFound         int    `json:"posts_found"`
}

type DiscoveryMemory struct {
	PlannerQueries      []string                      `json:"planner_queries"`
	ExpandedQueries     []string                      `json:"expanded_queries"`
	SearchedQueries     []string                      `json:"searched_queries"`
	SearchedCategories  []string                      `json:"searched_categories"`
	DiscoveredCompanies []string                      `json:"discovered_companies"`
	DiscoveredURLs      []string                      `json:"discovered_urls"`
	FailedQueries       []string                      `json:"failed_queries"`
	QueryMetrics        map[string]QueryEffectiveness `json:"query_metrics"`
	CompletedIterations int                           `json:"completed_iterations"`
}

func NewDiscoveryMemory() *DiscoveryMemory {
	return &DiscoveryMemory{
		PlannerQueries:      make([]string, 0),
		ExpandedQueries:     make([]string, 0),
		SearchedQueries:     make([]string, 0),
		SearchedCategories:  make([]string, 0),
		DiscoveredCompanies: make([]string, 0),
		DiscoveredURLs:      make([]string, 0),
		FailedQueries:       make([]string, 0),
		QueryMetrics:        make(map[string]QueryEffectiveness),
	}
}

func LoadMemoryFromFile(path string) (*DiscoveryMemory, error) {
	data, err := ioutil.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var mem DiscoveryMemory
	if err := json.Unmarshal(data, &mem); err != nil {
		return nil, err
	}
	if mem.QueryMetrics == nil {
		mem.QueryMetrics = make(map[string]QueryEffectiveness)
	}
	return &mem, nil
}

func (m *DiscoveryMemory) SaveToFile(path string) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
