package companyclass

import (
	"strings"
	"testing"
)

func TestLooksLikeShortenerHost(t *testing.T) {
	if !looksLikeShortenerHost("plm.to") {
		t.Fatal("plm.to should be shortener")
	}
	if !looksLikeShortenerHost("hubs.ly") {
		t.Fatal("hubs.ly")
	}
	if looksLikeShortenerHost("acme.com") {
		t.Fatal("acme.com is not a shortener")
	}
	if looksLikeShortenerHost("stripe.com") {
		t.Fatal("stripe.com is not a shortener")
	}
}

func TestStoreAndCachedAbout(t *testing.T) {
	id := "test:about-cache-" + "nooks"
	StoreCachedAbout(id, "Nooks is an AI dialer platform for outbound sales teams that helps SDRs book more meetings.")
	got, ok := CachedAbout(id)
	if !ok || !HasUsableAbout(got) {
		t.Fatalf("cache miss: ok=%v got=%q", ok, got)
	}
	// Unusable must not stick.
	StoreCachedAbout(id+"-bad", "short")
	if _, ok := CachedAbout(id + "-bad"); ok {
		t.Fatal("unusable about should not cache")
	}
}

func TestBestAboutPrefersUsable(t *testing.T) {
	got := bestAbout([]string{
		"Nooks",
		"Nooks is an AI dialer platform for outbound sales teams that helps SDRs book more meetings across the US.",
	})
	if !HasUsableAbout(got) {
		t.Fatalf("got %q", got)
	}
}

func TestHasUsableAbout(t *testing.T) {
	if HasUsableAbout("") {
		t.Fatal("empty")
	}
	if HasUsableAbout("short") {
		t.Fatal("too short")
	}
	if HasUsableAbout("Acme AI Labs Corp Inc") {
		t.Fatal("short token bag without enough runes")
	}
	// Real marketing tagline under old 80-char gate (Maince og:description).
	maince := "Maince specializes in AI-powered, data-driven road maintenance solutions."
	if !HasUsableAbout(maince) {
		t.Fatalf("should accept Maince-style tagline (%d runes)", len([]rune(maince)))
	}
	long := "Sierra builds conversational AI agents for large enterprises that handle customer service at scale across global markets."
	if !HasUsableAbout(long) {
		t.Fatal("should accept real about")
	}
	// HubSpot CSS scrape (Kula → hubs.ly) must never count as About.
	cssJunk := "Abuse Prevention @ HubSpot a.cta_button{-moz-box-sizing:content-box !important;box-sizing:content-box !important}.hs-breadcrumb-menu{list-style-type:none;margin:0}"
	if HasUsableAbout(cssJunk) {
		t.Fatal("CSS junk must not be usable about")
	}
}

func TestLooksLikeDomainGuess(t *testing.T) {
	if !looksLikeDomainGuess("AI domain, likely B2B software") {
		t.Fatal()
	}
	if !looksLikeDomainGuess("Domain related to vector databases") {
		t.Fatal()
	}
	if looksLikeDomainGuess("AI agents sold to large enterprises") {
		t.Fatal("buyer reason should pass")
	}
}

func TestExtractAboutFromHTML(t *testing.T) {
	html := `<html><head>
<meta name="description" content="Nooks is an AI dialer platform for outbound sales teams that helps SDRs book more meetings.">
</head><body></body></html>`
	got := extractAboutFromHTML(html)
	if !HasUsableAbout(got) {
		t.Fatalf("got %q", got)
	}
}

func TestExtractAboutFromHTML_PrefersBodyOverShortMeta(t *testing.T) {
	// Repro: Maince Squarespace — short og:description but rich body product copy.
	html := `<html><head>
<meta property="og:description" content="Maince specializes in AI-powered, data-driven road maintenance solutions."/>
<title>Maince</title>
</head><body>
<nav>Skip to Content Home Open Menu Close Menu About us Jobs Contact</nav>
<main>
SEE TODAY SHAPE TOMORROW Smart, sustainable road maintenance starts here!
AI-powered, data-driven road maintenance Maince delivers a new category of AI-powered software solutions that is changing how road infrastructure is managed.
Maince Works is an AI-native software suite that empowers asset managers to inspect, monitor, predict, and plan road maintenance more intelligently.
</main>
</body></html>`
	got := extractAboutFromHTML(html)
	if !HasUsableAbout(got) {
		t.Fatalf("expected usable about, got %q", got)
	}
	// Body product copy must win over the thin 73-char meta.
	if len([]rune(got)) < 100 {
		t.Fatalf("expected rich body about, got short: %q", got)
	}
	low := strings.ToLower(got)
	if !strings.Contains(low, "road") {
		t.Fatalf("expected road maintenance signal in about: %q", got)
	}
	if !strings.Contains(low, "software") && !strings.Contains(low, "maince") {
		t.Fatalf("expected product signal: %q", got)
	}
}

func TestApplyThinInput_StripsDomainGuess(t *testing.T) {
	cl := applyThinInput(Input{Description: ""}, Classification{
		Reason:     "AI domain, likely B2B software",
		Confidence: 0.9,
	})
	if cl.Confidence >= 0.4 {
		t.Fatalf("conf %v", cl.Confidence)
	}
	if cl.Reason != "missing company about text" {
		t.Fatalf("reason %q", cl.Reason)
	}
}

func TestNotClassifiedPlaceholder(t *testing.T) {
	cl := NotClassifiedPlaceholder(Input{CompanyID: "dom:x.com"})
	if cl.Confidence != 0 || cl.Reason != "missing company about text" {
		t.Fatalf("%+v", cl)
	}
}
