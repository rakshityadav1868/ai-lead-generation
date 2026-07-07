package collector

import "testing"

func TestAboutURL(t *testing.T) {
	cases := map[string]string{
		"https://www.linkedin.com/company/acme":        "https://www.linkedin.com/company/acme/about/",
		"https://www.linkedin.com/company/acme/":       "https://www.linkedin.com/company/acme/about/",
		"https://www.linkedin.com/company/acme/about":  "https://www.linkedin.com/company/acme/about/",
		"https://www.linkedin.com/company/acme/about/": "https://www.linkedin.com/company/acme/about/",
	}
	for in, want := range cases {
		if got := aboutURL(in); got != want {
			t.Errorf("aboutURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseProbe(t *testing.T) {
	p := parseProbe(`{"blocked":"","rendered":true,"name":"Acme"}`)
	if !p.Rendered || p.Blocked != "" || p.Name != "Acme" {
		t.Errorf("rendered probe parsed wrong: %+v", p)
	}

	p = parseProbe(`{"blocked":"1015","rendered":false,"name":""}`)
	if p.Blocked != "1015" || p.Rendered {
		t.Errorf("blocked probe parsed wrong: %+v", p)
	}

	// Defensive: malformed / empty JS results never panic.
	if p := parseProbe(""); p.Rendered || p.Blocked != "" {
		t.Errorf("empty probe should be zero value, got %+v", p)
	}
	if p := parseProbe("undefined"); p.Rendered {
		t.Errorf("malformed probe should be zero value, got %+v", p)
	}
}
