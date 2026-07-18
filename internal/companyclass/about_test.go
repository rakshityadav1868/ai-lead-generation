package companyclass

import "testing"

func TestHasUsableAbout(t *testing.T) {
	if HasUsableAbout("") {
		t.Fatal("empty")
	}
	if HasUsableAbout("short") {
		t.Fatal("too short")
	}
	long := "Sierra builds conversational AI agents for large enterprises that handle customer service at scale across global markets."
	if !HasUsableAbout(long) {
		t.Fatal("should accept real about")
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
	if !containsFold([]string{got}, got) { // sanity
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
