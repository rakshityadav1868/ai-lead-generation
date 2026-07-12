package provider

import (
	"log/slog"
	"testing"
)

func TestLowerBoundEmployees(t *testing.T) {
	cases := map[string]int{
		"":          0,
		"1-10":      1,
		"11-50":     11,
		"501-1000":  501,
		"1001-5000": 1001,
		"5000+":     5000,
		"12,000":    12000,
		"unknown":   0,
	}
	for in, want := range cases {
		if got := lowerBoundEmployees(in); got != want {
			t.Errorf("lowerBoundEmployees(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestDropOversizedCompanies(t *testing.T) {
	o := NewOrchestrator(NewRegistry(), slog.Default()) // default ceiling 1000
	in := []Company{
		{Name: "SmallCo", EmployeeSize: "11-50"},
		{Name: "MidCo", EmployeeSize: "501-1000"},   // lower bound 501 → kept
		{Name: "BigCo", EmployeeSize: "1001-5000"},  // lower bound 1001 → dropped
		{Name: "Oracle", EmployeeSize: "10000+"},    // dropped
		{Name: "UnknownCo", EmployeeSize: ""},        // unknown → always kept
	}
	got := o.dropOversizedCompanies(in)
	keep := map[string]bool{}
	for _, c := range got {
		keep[c.Name] = true
	}
	for _, name := range []string{"SmallCo", "MidCo", "UnknownCo"} {
		if !keep[name] {
			t.Errorf("expected %s to be kept", name)
		}
	}
	for _, name := range []string{"BigCo", "Oracle"} {
		if keep[name] {
			t.Errorf("expected %s to be dropped", name)
		}
	}
}

func TestDropOversizedCompanies_DisabledWhenZero(t *testing.T) {
	o := NewOrchestrator(NewRegistry(), slog.Default()).WithMaxEmployees(0)
	in := []Company{{Name: "Oracle", EmployeeSize: "10000+"}}
	if got := o.dropOversizedCompanies(in); len(got) != 1 {
		t.Fatalf("filter disabled should keep everything, got %d", len(got))
	}
}
