package parser

import "testing"

type fakeResolver struct{ to string }

func (f fakeResolver) Resolve(string) (string, error) { return f.to, nil }

func TestDomainOf(t *testing.T) {
	cases := map[string]string{
		"https://www.acme.io/path": "acme.io",
		"acme.io":                  "acme.io",
		"http://Acme.IO:8080/x":    "acme.io",
		"https://sub.acme.co.uk":   "sub.acme.co.uk",
		"":                         "",
		"not a url with spaces":    "",
	}
	for in, want := range cases {
		if got := DomainOf(in); got != want {
			t.Errorf("DomainOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsShortenedURL(t *testing.T) {
	if !IsShortenedURL("https://bit.ly/abc") {
		t.Error("bit.ly should be detected as shortened")
	}
	if !IsShortenedURL("https://lnkd.in/xyz") {
		t.Error("lnkd.in should be detected as shortened")
	}
	if IsShortenedURL("https://acme.io") {
		t.Error("acme.io is not a shortener")
	}
}

func TestResolveWebsiteFollowsShorteners(t *testing.T) {
	// A shortener is resolved to its destination before storage.
	final, domain := ResolveWebsite("https://bit.ly/acme?utm=x", fakeResolver{to: "https://acme.io/home"})
	if final != "https://acme.io/home" || domain != "acme.io" {
		t.Errorf("resolved short URL to %q/%q, want acme.io", final, domain)
	}

	// A normal URL passes through, UTM stripped, no resolver needed.
	final, domain = ResolveWebsite("https://beta.com/?utm_source=li", nil)
	if final != "https://beta.com" || domain != "beta.com" {
		t.Errorf("normal URL = %q/%q", final, domain)
	}

	// A shortener with no resolver falls back to the normalized original
	// rather than dropping the URL.
	final, _ = ResolveWebsite("https://bit.ly/acme", nil)
	if final == "" {
		t.Error("resolution failure should not drop the URL")
	}
}
