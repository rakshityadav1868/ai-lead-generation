package discovery

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// queryResumeQueue persists unfulfilled search queries to disk so that the next
// run (or the next circuit-breaker recovery) can continue exactly where the
// crawler stopped.
//
// Lifecycle per run:
//  1. Load() — read leftover queries from the previous run into memory.
//  2. Drain() — return the in-memory list and clear it (they'll be added back
//     on failure, so the file effectively becomes empty unless new failures occur).
//  3. Add() — called whenever a query is rate-limited during this run.
//  4. Save() — write the current in-memory list (the new failures) to disk.
//
// Deleting the file starts the queue fresh on the next run.
type queryResumeQueue struct {
	mu      sync.Mutex
	pending map[string][]types.QueryStrategy // searchType → pending queries
	dir     string
}

type resumeQueueFile struct {
	Pending map[string][]types.QueryStrategy `json:"pending"`
}

func newQueryResumeQueue(dir string) *queryResumeQueue {
	if dir == "" {
		dir = ".discovery"
	}
	_ = os.MkdirAll(dir, 0755)
	return &queryResumeQueue{
		dir:     dir,
		pending: make(map[string][]types.QueryStrategy),
	}
}

func (q *queryResumeQueue) filePath() string {
	return filepath.Join(q.dir, "resume_queue.json")
}

// Load reads the persisted queue from disk into memory.
// It is safe to call if no file exists (returns nil, nil).
func (q *queryResumeQueue) Load() error {
	data, err := os.ReadFile(q.filePath())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var f resumeQueueFile
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if f.Pending != nil {
		q.pending = f.Pending
	}
	return nil
}

// Drain returns and removes all pending queries for the given searchType.
// The caller should re-Add any that still fail during this run.
func (q *queryResumeQueue) Drain(searchType string) []types.QueryStrategy {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := q.pending[searchType]
	delete(q.pending, searchType)
	return list
}

// Add enqueues a failed query for persistence and resumption.
func (q *queryResumeQueue) Add(searchType string, query types.QueryStrategy) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending[searchType] = append(q.pending[searchType], query)
}

// Save writes the current in-memory queue to disk.
// If the queue is empty, the file is removed.
func (q *queryResumeQueue) Save() {
	q.mu.Lock()
	defer q.mu.Unlock()

	// Count non-empty types.
	total := 0
	for _, list := range q.pending {
		total += len(list)
	}
	if total == 0 {
		_ = os.Remove(q.filePath())
		return
	}

	data, err := json.MarshalIndent(resumeQueueFile{Pending: q.pending}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(q.filePath(), data, 0644)
}

// Len returns the number of pending queries across all search types.
func (q *queryResumeQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, list := range q.pending {
		n += len(list)
	}
	return n
}
