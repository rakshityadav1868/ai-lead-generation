package planner_test

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/planner"
)

type mockProvider struct {
	response string
	err      error
}

func (m *mockProvider) Complete(_ context.Context, _ llm.CompletionRequest) (*llm.CompletionResponse, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &llm.CompletionResponse{Content: m.response}, nil
}

func (m *mockProvider) IsRetryable(err error) bool {
	return false
}

func TestPlanner_ValidResearchTasks(t *testing.T) {
	mock := &mockProvider{
		response: `{
  "research_tasks": [
    {
      "name": "Competitor Intelligence",
      "goal": "Understand how competitors position",
      "queries": ["Parallel AI alternatives 2024", "Harvey AI vs Parallel AI"]
    },
    {
      "name": "ICP Discovery",
      "goal": "Find who buys this product",
      "queries": ["law firms using AI research tools"]
    }
  ]
}`,
	}

	p := planner.New(mock)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	g := &graph.KnowledgeGraph{
		Nodes: map[string]*graph.Node{
			"c1": {ID: "c1", Type: graph.NodeTypeCompany, Value: "Parallel AI"},
		},
		Metadata: graph.GraphMetadata{RootURL: "https://parallel.ai"},
	}
	g.Relationships = []*graph.Relationship{}

	plan, err := p.Plan(ctx, g, 5)
	if err != nil {
		t.Fatalf("Plan failed: %v", err)
	}

	if len(plan.ResearchTasks) == 0 {
		t.Error("expected at least one research task")
	}

	allQueries := plan.AllQueries()
	if len(allQueries) == 0 {
		t.Error("expected at least one query from AllQueries()")
	}

	// Verify task structure.
	for _, task := range plan.ResearchTasks {
		if task.Name == "" {
			t.Error("task has empty Name")
		}
		if task.Goal == "" {
			t.Error("task has empty Goal")
		}
		if len(task.Queries) == 0 {
			t.Errorf("task %q has no queries", task.Name)
		}
	}
}

func TestPlanner_BudgetEnforcement(t *testing.T) {
	// Return 10 queries across 3 tasks, but budget is 4.
	mock := &mockProvider{
		response: `{
  "research_tasks": [
    {"name":"A","goal":"goal A","queries":["q1","q2","q3","q4"]},
    {"name":"B","goal":"goal B","queries":["q5","q6","q7"]},
    {"name":"C","goal":"goal C","queries":["q8","q9","q10"]}
  ]
}`,
	}

	p := planner.New(mock)
	ctx := context.Background()
	g := &graph.KnowledgeGraph{
		Nodes: map[string]*graph.Node{
			"c1": {ID: "c1", Type: graph.NodeTypeCompany, Value: "Test Co"},
		},
	}
	g.Relationships = []*graph.Relationship{}

	plan, err := p.Plan(ctx, g, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	total := len(plan.AllQueries())
	if total > 4 {
		t.Errorf("expected at most 4 total queries, got %d", total)
	}
}

func TestPlanner_MalformedJSON(t *testing.T) {
	mock := &mockProvider{
		response: "Sure! Here is your plan:\n\nNo JSON today.",
	}
	p := planner.New(mock)
	ctx := context.Background()
	g := &graph.KnowledgeGraph{Nodes: map[string]*graph.Node{}}
	g.Relationships = []*graph.Relationship{}

	_, err := p.Plan(ctx, g, 3)
	if err == nil {
		t.Error("expected error for malformed response")
	}
}

func TestPlanner_EmptyTasks(t *testing.T) {
	// Returns valid JSON but no tasks → should error.
	mock := &mockProvider{
		response: `{"research_tasks": []}`,
	}
	p := planner.New(mock)
	ctx := context.Background()
	g := &graph.KnowledgeGraph{Nodes: map[string]*graph.Node{}}
	g.Relationships = []*graph.Relationship{}

	_, err := p.Plan(ctx, g, 3)
	if err == nil {
		t.Error("expected error when planner returns no queries")
	}
}
