package discovery

import (
	"net/url"
	"testing"
)

func TestGetRegisteredDomain(t *testing.T) {
	tests := []struct {
		host     string
		expected string
	}{
		{"usekairo.in", "usekairo.in"},
		{"app.usekairo.in", "usekairo.in"},
		{"www.usekairo.in", "usekairo.in"},
		{"stripe.com", "stripe.com"},
		{"www.stripe.com", "stripe.com"},
		{"api.stripe.com", "stripe.com"},
		{"sub.api.stripe.com", "stripe.com"},
		{"company.co.uk", "company.co.uk"},
		{"www.company.co.uk", "company.co.uk"},
		{"app.company.co.uk", "company.co.uk"},
		{"localhost", "localhost"},
		{"127.0.0.1", "127.0.0.1"},
	}

	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			got := getRegisteredDomain(tt.host)
			if got != tt.expected {
				t.Errorf("getRegisteredDomain(%q) = %q, want %q", tt.host, got, tt.expected)
			}
		})
	}
}

func TestIsSameDomain(t *testing.T) {
	tests := []struct {
		target   string
		base     string
		expected bool
	}{
		{"https://usekairo.in", "https://usekairo.in", true},
		{"https://app.usekairo.in", "https://usekairo.in", true},
		{"https://www.usekairo.in", "https://app.usekairo.in", true},
		{"https://stripe.com", "https://usekairo.in", false},
		{"https://company.co.uk", "https://www.company.co.uk", true},
	}

	for _, tt := range tests {
		t.Run(tt.target+"_vs_"+tt.base, func(t *testing.T) {
			targetURL, _ := url.Parse(tt.target)
			baseURL, _ := url.Parse(tt.base)
			got := isSameDomain(targetURL, baseURL)
			if got != tt.expected {
				t.Errorf("isSameDomain(%q, %q) = %v, want %v", tt.target, tt.base, got, tt.expected)
			}
		})
	}
}
