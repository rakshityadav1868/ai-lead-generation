package companyclass

import (
	"context"
	"testing"
)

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
	// Real Clay marketing tagline.
	maince := "Maince specializes in AI-powered, data-driven road maintenance solutions."
	if !HasUsableAbout(maince) {
		t.Fatalf("should accept Maince-style tagline (%d runes)", len([]rune(maince)))
	}
	long := "Sierra builds conversational AI agents for large enterprises that handle customer service at scale across global markets."
	if !HasUsableAbout(long) {
		t.Fatal("should accept real about")
	}
	// CSS junk must never count as About.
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

func TestAcceptClayAbout_NoNetwork(t *testing.T) {
	// Clay already provided description — accept and cache.
	id := "test:clay-about-accept"
	in := &Input{
		CompanyID:   id,
		Name:        "Nooks",
		Description: "Nooks is an AI dialer platform for outbound sales teams that helps SDRs book more meetings.",
	}
	AcceptClayAbout(in)
	if !HasUsableAbout(in.Description) {
		t.Fatalf("expected clay about kept: %q", in.Description)
	}
	if _, ok := CachedAbout(id); !ok {
		t.Fatal("expected process cache store")
	}

	// Empty Clay description with no cache → stays empty (unverified).
	empty := &Input{CompanyID: "test:empty-about", Name: "UnknownCo", Description: ""}
	AcceptClayAbout(empty)
	if empty.Description != "" {
		t.Fatalf("empty clay must stay empty, got %q", empty.Description)
	}

	// EnrichAbout is clay-only (same behavior, no scrape).
	empty2 := &Input{CompanyID: "test:empty-about-2", Description: ""}
	EnrichAbout(context.Background(), empty2)
	if empty2.Description != "" {
		t.Fatalf("EnrichAbout must not invent text: %q", empty2.Description)
	}

	// Cache fill only when Clay-sourced cache exists.
	fromCache := &Input{CompanyID: id, Description: ""}
	AcceptClayAbout(fromCache)
	if !HasUsableAbout(fromCache.Description) {
		t.Fatalf("expected cache fill: %q", fromCache.Description)
	}
}

func TestClassifyAboutSource(t *testing.T) {
	if ClassifyAboutSource(true, false) != AboutSourceClay {
		t.Fatal()
	}
	if ClassifyAboutSource(false, true) != AboutSourceCache {
		t.Fatal()
	}
	if ClassifyAboutSource(false, false) != AboutSourceNone {
		t.Fatal()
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
