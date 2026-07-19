//go:build live

package companyclass

import (
	"context"
	"testing"
	"unicode/utf8"
)

func TestLiveFetchMaince(t *testing.T) {
	in := &Input{Domain: "maince.ai", Name: "Maince"}
	EnrichAbout(context.Background(), in)
	if !HasUsableAbout(in.Description) {
		t.Fatalf("unusable: %q", in.Description)
	}
	t.Logf("len=%d about=%s", utf8.RuneCountInString(in.Description), in.Description)
}
