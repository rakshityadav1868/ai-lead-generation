package planner

// Config controls how the planner turns inputs into a LeadSearchPlan. The
// zero value is not valid; use DefaultConfig and override fields as needed.
type Config struct {
	// MaxCompanies is the default company budget written into the plan when the
	// campaign does not imply one. It is a hard cap for the Discovery engine.
	MaxCompanies int
	// MaxContacts is the default per-company/overall contact budget.
	MaxContacts int
	// MaxQueries caps the total number of search queries in the plan (across all
	// sources). Discovery is recall-first, so this is generous by default.
	MaxQueries int
	// MaxQueriesPerSource caps queries for any single source, so one source
	// cannot crowd out the others.
	MaxQueriesPerSource int
	// Temperature controls LLM creativity for query synthesis.
	Temperature float64
	// MaxTokens bounds the LLM response size.
	MaxTokens int
	// UseLLM enables the LLM synthesis layer. When false (or when no provider is
	// supplied), the planner produces a fully deterministic plan.
	UseLLM bool
}

// DefaultConfig returns sensible planner defaults.
func DefaultConfig() Config {
	return Config{
		MaxCompanies:        200,
		MaxContacts:         600,
		MaxQueries:          60,
		MaxQueriesPerSource: 40,
		Temperature:         0.3,
		MaxTokens:           8000,
		UseLLM:              true,
	}
}
