package linkedin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin/unipile"
)

func TestUnipileProviderSendInvite(t *testing.T) {
	var inviteHit bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/users/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"provider_id":      "ACoTEST123",
				"is_relationship":  false,
				"network_distance": "SECOND_DEGREE",
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/users/invite"):
			inviteHit = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewUnipile(unipile.NewClient(srv.URL, "k"), "acct-1", nil)
	out, err := p.SendInvite(context.Background(), Account{}, "https://www.linkedin.com/in/testuser/", "", "key-1")
	if err != nil {
		t.Fatalf("SendInvite: %v", err)
	}
	if out != InviteSent {
		t.Fatalf("outcome = %s", out)
	}
	if !inviteHit {
		t.Fatal("expected invite")
	}
}

func TestUnipileProviderAlreadyConnected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"provider_id":      "ACo",
			"is_relationship":  true,
			"network_distance": "FIRST_DEGREE",
		})
	}))
	defer srv.Close()

	p := NewUnipile(unipile.NewClient(srv.URL, "k"), "acct", nil)
	out, err := p.SendInvite(context.Background(), Account{}, "https://linkedin.com/in/x", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if out != InviteAlreadyConnected {
		t.Fatalf("got %s", out)
	}
}
