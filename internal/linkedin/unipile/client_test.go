package unipile

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicIdentifier(t *testing.T) {
	cases := map[string]string{
		"https://www.linkedin.com/in/satyanadella/": "satyanadella",
		"https://linkedin.com/in/foo-bar?trk=xyz":   "foo-bar",
		"http://www.linkedin.com/in/abc/details/":   "abc",
		"satyanadella":                              "satyanadella",
		"ACoAAAEkwwAB9KEc2TrQgOLEQ-vzRyZeCDyc6DQ":   "ACoAAAEkwwAB9KEc2TrQgOLEQ-vzRyZeCDyc6DQ",
		"":                                          "",
		"https://example.com/not-linkedin":          "",
	}
	for in, want := range cases {
		if got := PublicIdentifier(in); got != want {
			t.Errorf("PublicIdentifier(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClientGetProfileAndInvite(t *testing.T) {
	var inviteHit bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "test-key" {
			t.Errorf("missing API key")
		}
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/users/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider_id":       "ACoTEST123",
				"public_identifier": "testuser",
				"is_relationship":   false,
				"network_distance":  "SECOND_DEGREE",
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/users/invite"):
			inviteHit = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"object":"UserInvitationSent"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-key")
	prof, err := client.GetProfile(context.Background(), "acct-1", "testuser")
	if err != nil {
		t.Fatalf("GetProfile: %v", err)
	}
	if prof.ProviderID != "ACoTEST123" {
		t.Fatalf("provider_id = %s", prof.ProviderID)
	}
	if err := client.SendInvite(context.Background(), InviteRequest{
		ProviderID: prof.ProviderID,
		AccountID:  "acct-1",
	}); err != nil {
		t.Fatalf("SendInvite: %v", err)
	}
	if !inviteHit {
		t.Fatal("expected POST /users/invite")
	}
}
