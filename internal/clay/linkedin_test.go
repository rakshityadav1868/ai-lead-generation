package clay_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestLinkedInIdentityKey_VanityRenames(t *testing.T) {
	a := "https://www.linkedin.com/in/femi-i-b48404156/"
	b := "https://www.linkedin.com/in/oluwafemi-ipinlaiye-b48404156/"
	ka := clay.LinkedInIdentityKeyForTest(a)
	kb := clay.LinkedInIdentityKeyForTest(b)
	if ka == "" || kb == "" {
		t.Fatalf("empty keys a=%q b=%q", ka, kb)
	}
	if ka != kb {
		t.Fatalf("vanity renames must share identity: %q vs %q", ka, kb)
	}
	if ka != "lid:b48404156" {
		t.Fatalf("want lid:b48404156 got %q", ka)
	}
}

func TestNormalizeLinkedInProfileURL(t *testing.T) {
	n := clay.NormalizeLinkedInProfileURLForTest("https://www.linkedin.com/in/Jane-Doe-123/")
	if n != "https://www.linkedin.com/in/jane-doe-123/" {
		t.Fatalf("got %q", n)
	}
	if clay.NormalizeLinkedInProfileURLForTest("https://www.linkedin.com/company/acme") != "" {
		t.Fatal("company URL must be rejected")
	}
	if clay.NormalizeLinkedInProfileURLForTest("") != "" {
		t.Fatal("empty must reject")
	}
	if clay.NormalizeLinkedInProfileURLForTest("not-a-url") != "" {
		t.Fatal("junk must reject")
	}
}
