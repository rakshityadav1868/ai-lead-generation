package clay_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestIsRealPhotoURL(t *testing.T) {
	if !clay.IsRealPhotoURL("https://media.licdn.com/dms/image/v2/profile-displayphoto-shrink_200_200/x") {
		t.Fatal("expected licdn photo real")
	}
	if clay.IsRealPhotoURL("https://unavatar.io/linkedin/jane") {
		t.Fatal("unavatar should not count as real")
	}
	if clay.IsRealPhotoURL("") {
		t.Fatal("empty not real")
	}
}

func TestPhotoClient_WebhookEnrich(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"photos": []map[string]any{
				{
					"id":           "i0",
					"linkedin_url": "https://www.linkedin.com/in/ada/",
					"photo_url":    "https://media.licdn.com/dms/image/ada.jpg",
				},
			},
		})
	}))
	defer srv.Close()

	t.Setenv("CLAY_PHOTO_FIND_URL", srv.URL)
	t.Setenv("CLAY_PHOTO_ROUTINE_ID", "")
	t.Setenv("CLAY_API_KEY", "")
	t.Setenv("CLAY_PUBLIC_API_KEY", "")

	pc := clay.NewPhotoClientFromEnv()
	if !pc.PhotoConfigured() {
		t.Fatal("expected photo configured via webhook")
	}
	leads := []clay.PersonLead{
		{Name: "Ada", LinkedInURL: "https://www.linkedin.com/in/ada/"},
		{Name: "NoLI", LinkedInURL: ""},
	}
	out, err := pc.EnrichLeads(t.Context(), leads)
	if err != nil {
		t.Fatal(err)
	}
	if out[0].PhotoURL != "https://media.licdn.com/dms/image/ada.jpg" {
		t.Fatalf("photo=%q", out[0].PhotoURL)
	}
}

func TestPhotoConfigHint_WhenMissing(t *testing.T) {
	t.Setenv("CLAY_PHOTO_FIND_URL", "")
	t.Setenv("CLAY_PHOTO_ROUTINE_ID", "")
	hint := clay.PhotoConfigHint()
	if hint == "" {
		t.Fatal("expected hint")
	}
}
