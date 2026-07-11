package provider

import (
	"context"
	"testing"
	"time"
)

// fakeProvider serves canned results for one capability so we can test routing,
// fan-out, merge and dedupe without any network.
type fakeProvider struct {
	name string
	caps []Capability
	res  FetchResult
}

func (f *fakeProvider) Name() string                 { return f.name }
func (f *fakeProvider) Capabilities() []Capability   { return f.caps }
func (f *fakeProvider) Fetch(_ context.Context, req FetchRequest) (FetchResult, error) {
	for _, c := range f.caps {
		if c == req.Capability {
			return f.res, nil
		}
	}
	return FetchResult{}, ErrUnsupported
}

func TestOrchestrator_DedupesCompaniesAndMergesPeople(t *testing.T) {
	// Two providers independently return the SAME company (by domain, one via
	// www + scheme) and overlapping people. After orchestration there must be
	// exactly one company, and the shared person must appear once with both
	// sources.
	apolloLike := &fakeProvider{
		name: "apollo",
		caps: []Capability{SearchPeople},
		res: FetchResult{People: []Person{
			{FullName: "Ada Lovelace", LinkedInURL: "https://linkedin.com/in/ada", CompanyDomain: "acme.com", CompanyName: "Acme"},
			{FullName: "Grace Hopper", Email: "grace@acme.com", CompanyDomain: "acme.com", CompanyName: "Acme"},
		}},
	}
	harvestLike := &fakeProvider{
		name: "harvestapi",
		caps: []Capability{SearchPeople},
		res: FetchResult{People: []Person{
			// Same Ada (same LinkedIn, different casing/scheme) → must merge.
			{FullName: "Ada Lovelace", LinkedInURL: "http://www.linkedin.com/in/ada/", CompanyDomain: "www.acme.com", Title: "CTO"},
		}},
	}

	reg := NewRegistry()
	reg.Register(apolloLike)
	reg.Register(harvestLike)

	got := NewOrchestrator(reg, nil).Discover(context.Background(), ICP{MaxPeople: 50})

	if len(got.Companies) != 1 {
		t.Fatalf("expected 1 deduped company, got %d", len(got.Companies))
	}
	c := got.Companies[0]
	if NormalizeDomain(c.Domain) != "acme.com" && NormalizeDomain(c.Website) != "acme.com" {
		t.Fatalf("company domain not normalized to acme.com: %+v", c)
	}
	if len(c.People) != 2 {
		t.Fatalf("expected 2 deduped people (Ada+Grace), got %d: %+v", len(c.People), c.People)
	}

	// Find Ada — she was returned by both providers, so both sources must be
	// present and her Title (only harvest had it) must have merged in.
	var ada *Person
	for i := range c.People {
		if c.People[i].FullName == "Ada Lovelace" {
			ada = &c.People[i]
		}
	}
	if ada == nil {
		t.Fatal("Ada not found after merge")
	}
	if ada.Title != "CTO" {
		t.Errorf("Ada's title should have merged from harvest, got %q", ada.Title)
	}
	if len(ada.Sources) != 2 {
		t.Errorf("Ada should carry 2 sources (apollo+harvest), got %v", ada.Sources)
	}
	if ada.Confidence < 0.8 {
		t.Errorf("two agreeing sources should lift confidence >=0.8, got %v", ada.Confidence)
	}
}

func TestOrchestrator_MergesCompanyOnLinkedInAcrossProviders(t *testing.T) {
	// Apollo returns a person with a real domain; HarvestAPI returns a different
	// person at the SAME company but knows only its LinkedIn URL. They must still
	// collapse into one company (matched on company LinkedIn), not two.
	apolloLike := &fakeProvider{
		name: "apollo",
		caps: []Capability{SearchPeople},
		res: FetchResult{People: []Person{{
			FullName: "Ada", LinkedInURL: "linkedin.com/in/ada",
			CompanyName: "Acme", CompanyDomain: "acme.com",
			CompanyLinkedIn: "https://www.linkedin.com/company/acme/",
		}}},
	}
	harvestLike := &fakeProvider{
		name: "harvestapi",
		caps: []Capability{SearchPeople},
		res: FetchResult{People: []Person{{
			FullName: "Grace", LinkedInURL: "linkedin.com/in/grace",
			CompanyName: "Acme", // no domain from HarvestAPI, only LinkedIn
			CompanyLinkedIn: "http://linkedin.com/company/acme",
		}}},
	}
	reg := NewRegistry()
	reg.Register(apolloLike)
	reg.Register(harvestLike)

	got := NewOrchestrator(reg, nil).Discover(context.Background(), ICP{MaxPeople: 50})
	if len(got.Companies) != 1 {
		t.Fatalf("expected 1 company merged on LinkedIn, got %d: %+v", len(got.Companies), got.Companies)
	}
	if len(got.Companies[0].People) != 2 {
		t.Fatalf("expected both people under the one company, got %d", len(got.Companies[0].People))
	}
}

func TestDiskCache_RoundTripAndExpiry(t *testing.T) {
	c := NewDiskCache(t.TempDir(), time.Hour)
	want := FetchResult{People: []Person{{FullName: "Ada"}}, Cost: 1.5}
	c.Set("k1", want)
	got, ok := c.Get("k1")
	if !ok || len(got.People) != 1 || got.People[0].FullName != "Ada" || got.Cost != 1.5 {
		t.Fatalf("cache round-trip failed: ok=%v got=%+v", ok, got)
	}
	if _, ok := c.Get("missing"); ok {
		t.Error("expected miss for unknown key")
	}
	// Expired entry must miss.
	expired := NewDiskCache(t.TempDir(), time.Nanosecond)
	expired.Set("k", want)
	time.Sleep(2 * time.Millisecond)
	if _, ok := expired.Get("k"); ok {
		t.Error("expected expired entry to miss")
	}
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"https://www.Acme.com/path": "acme.com",
		"http://acme.com":           "acme.com",
		"acme.com":                  "acme.com",
		"WWW.ACME.COM":              "acme.com",
	}
	for in, want := range cases {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q)=%q want %q", in, got, want)
		}
	}
}
