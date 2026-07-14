package signalstore_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestRejectsUILabelsAsPeople(t *testing.T) {
	bad := []struct{ name, title, url string }{
		{"Available Positions", "Technical Lead", "https://linkedin.com/in/available-positions"},
		{"Expansion Rate", "Partnerships", "https://linkedin.com/in/expansion-rate"},
		{"Technical Lead", "Technical Lead", "https://linkedin.com/in/tech-lead"},
		{"Partnerships", "", "https://linkedin.com/in/partnerships"},
		{"See All", "", "https://linkedin.com/in/see-all"},
	}
	for _, b := range bad {
		if signalstore.IsPlausibleWarmLead(b.name, b.title, b.url, "") {
			t.Errorf("should reject %q", b.name)
		}
	}
}

func TestAcceptsRealPeople(t *testing.T) {
	ok := []struct{ name, title, url string }{
		{"Shamit Monga", "Chief Product & Technology Officer", "https://www.linkedin.com/in/shamit-monga"},
		{"Alice Buyer", "VP Sales at Acme", "https://www.linkedin.com/in/alice-buyer"},
		{"Jon Fortt", "Host", "https://www.linkedin.com/in/jon-fortt"},
	}
	for _, b := range ok {
		if !signalstore.IsPlausibleWarmLead(b.name, b.title, b.url, "") {
			t.Errorf("should accept %q", b.name)
		}
	}
}
