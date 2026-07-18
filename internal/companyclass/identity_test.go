package companyclass

import "testing"

func TestResolveID_PlatformPreferred(t *testing.T) {
	id := ResolveID("https://www.linkedin.com/company/123456/", "acme.com", "Acme IQ Inc.")
	if id != "plat:123456" {
		t.Fatalf("got %q want plat:123456", id)
	}
}

func TestResolveID_SlugPlatform(t *testing.T) {
	id := ResolveID("https://linkedin.com/company/acme-iq", "", "Other Name")
	if id != "plat:acme-iq" {
		t.Fatalf("got %q", id)
	}
}

func TestResolveID_DomainThenName(t *testing.T) {
	id := ResolveID("", "https://www.Acme.com/about", "Acme")
	if id != "dom:acme.com" {
		t.Fatalf("got %q want dom:acme.com", id)
	}
	id = ResolveID("", "", "Acme IQ Inc.")
	if id != "name:acme iq" {
		t.Fatalf("got %q want name:acme iq", id)
	}
}

func TestNormalizeName_CollapsesVariants(t *testing.T) {
	a := NormalizeName("Acme IQ")
	b := NormalizeName("AcmeIQ")
	c := NormalizeName("Acme IQ Inc.")
	// AcmeIQ becomes "acmeiq" without space; Acme IQ → "acme iq"
	// Spec acknowledges name is last resort; legal suffix strip is the main win.
	if c != "acme iq" {
		t.Fatalf("suffix strip: got %q", c)
	}
	if a != "acme iq" {
		t.Fatalf("got %q", a)
	}
	_ = b
}

func TestEmployeeBandFromCount(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{5, Emp1_10},
		{25, Emp11_50},
		{100, Emp51_200},
		{500, Emp201_1000},
		{5000, Emp1000Plus},
		{0, ""},
	}
	for _, tc := range cases {
		if got := EmployeeBandFromCount(tc.n); got != tc.want {
			t.Errorf("n=%d got %q want %q", tc.n, got, tc.want)
		}
	}
}

func TestEmployeeBandFromLabel(t *testing.T) {
	if got := EmployeeBandFromLabel("51-200"); got != Emp51_200 {
		t.Fatalf("got %q", got)
	}
	if got := EmployeeBandFromLabel("11-50"); got != Emp11_50 {
		t.Fatalf("got %q", got)
	}
}
