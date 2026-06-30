// Package prompts manages versioned prompt templates for all extractors and
// the reasoning pipeline. Prompts are defined as Go constants and loaded by
// name through the Manager. No prompt string should ever appear inline in
// extractor code.
package prompts

import "fmt"

const (
	// Version is the current prompt template version. It is recorded in
	// TraceInfo on every extracted entity for reproducibility.
	Version = "1.0.0"
)

// Manager provides access to prompt templates by name and tracks their version.
type Manager struct {
	version   string
	templates map[string]string
}

// NewManager creates a Manager loaded with all built-in prompt templates.
func NewManager() *Manager {
	m := &Manager{
		version:   Version,
		templates: make(map[string]string),
	}
	m.templates["identity"] = IdentityPrompt
	m.templates["product"] = ProductPrompt
	m.templates["feature"] = FeaturePrompt
	m.templates["pricing"] = PricingPrompt
	m.templates["business_model"] = BusinessModelPrompt
	m.templates["customer"] = CustomerPrompt
	m.templates["persona"] = PersonaPrompt
	m.templates["usecase"] = UseCasePrompt
	m.templates["integration"] = IntegrationPrompt
	m.templates["competitor"] = CompetitorPrompt
	m.templates["technology"] = TechnologyPrompt
	m.templates["reasoner"] = ReasonerPrompt
	return m
}

// Load returns the prompt template with the given name. Returns an error if
// the name is not recognized.
func (m *Manager) Load(name string) (string, error) {
	tmpl, ok := m.templates[name]
	if !ok {
		return "", fmt.Errorf("prompts: unknown template %q", name)
	}
	return tmpl, nil
}

// Version returns the current prompt template version string.
func (m *Manager) PromptVersion() string {
	return m.version
}

// Names returns all registered template names.
func (m *Manager) Names() []string {
	names := make([]string, 0, len(m.templates))
	for k := range m.templates {
		names = append(names, k)
	}
	return names
}
