package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

// GET /v1/avatar?linkedin=https://www.linkedin.com/in/slug
// Returns free unavatar.io URL for the LinkedIn public profile slug.
func (s *server) handleAvatarResolve(w http.ResponseWriter, r *http.Request) {
	li := strings.TrimSpace(r.URL.Query().Get("linkedin"))
	if li == "" {
		li = strings.TrimSpace(r.URL.Query().Get("url"))
	}
	if li == "" {
		writeError(w, http.StatusBadRequest, "linkedin query param required")
		return
	}
	u := clay.PhotoURLFromLinkedInForTest(li, nil)
	if u == "" {
		if r.URL.Query().Get("redirect") == "1" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"photo_url": "",
			"ok":        false,
			"error":     "no linkedin slug",
			"source":    "unavatar",
		})
		return
	}
	if r.URL.Query().Get("redirect") == "1" {
		http.Redirect(w, r, u, http.StatusFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"photo_url": u,
		"ok":        true,
		"source":    "unavatar",
	})
}

// POST /v1/avatar/backfill {"campaign_id":"...","limit":100}
// Sets photo_url = unavatar.io/linkedin/{slug} for people missing a photo.
func (s *server) handleAvatarBackfill(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CampaignID string `json:"campaign_id"`
		Limit      int    `json:"limit"`
	}
	if err := jsonDecode(r, &body); err != nil || strings.TrimSpace(body.CampaignID) == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}
	if body.Limit <= 0 {
		body.Limit = 100
	}
	if body.Limit > 500 {
		body.Limit = 500
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	rows, err := s.store.ListPeopleNeedingPhotos(ctx, body.CampaignID, body.Limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list people: %v", err)
		return
	}

	updated, failed := 0, 0
	for _, p := range rows {
		u := clay.PhotoURLFromLinkedInForTest(p.LinkedInURL, nil)
		if u == "" {
			failed++
			continue
		}
		if err := s.store.UpdatePersonPhotoURL(ctx, p.ID, u); err != nil {
			failed++
			continue
		}
		updated++
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"campaign_id": body.CampaignID,
		"scanned":     len(rows),
		"updated":     updated,
		"failed":      failed,
		"source":      "unavatar",
	})
}

// POST /v1/clay/photos — optional Clay/webhook push of photo URLs (still supported).
func (s *server) handleClayPhotosIngest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CampaignID string `json:"campaign_id"`
		Photos     []struct {
			PersonID    string `json:"person_id"`
			LinkedInURL string `json:"linkedin_url"`
			URL         string `json:"url"`
			PhotoURL    string `json:"photo_url"`
			ImageURL    string `json:"image_url"`
			ProfileURL  string `json:"profile_image_url"`
		} `json:"photos"`
		Leads []struct {
			PersonID    string `json:"person_id"`
			LinkedInURL string `json:"linkedin_url"`
			PhotoURL    string `json:"photo_url"`
		} `json:"leads"`
		Results []struct {
			PersonID    string `json:"person_id"`
			LinkedInURL string `json:"linkedin_url"`
			PhotoURL    string `json:"photo_url"`
		} `json:"results"`
	}
	if err := jsonDecode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: %v", err)
		return
	}

	type row struct {
		PersonID    string
		LinkedInURL string
		PhotoURL    string
	}
	var rows []row
	appendPhoto := func(personID, li, photo string) {
		p := strings.TrimSpace(photo)
		if p == "" || !strings.HasPrefix(strings.ToLower(p), "http") {
			return
		}
		rows = append(rows, row{
			PersonID:    strings.TrimSpace(personID),
			LinkedInURL: strings.TrimSpace(li),
			PhotoURL:    p,
		})
	}
	for _, p := range body.Photos {
		photo := firstNonEmpty(p.PhotoURL, p.ImageURL, p.ProfileURL)
		li := firstNonEmpty(p.LinkedInURL, p.URL)
		appendPhoto(p.PersonID, li, photo)
	}
	for _, p := range body.Leads {
		appendPhoto(p.PersonID, p.LinkedInURL, p.PhotoURL)
	}
	for _, p := range body.Results {
		appendPhoto(p.PersonID, p.LinkedInURL, p.PhotoURL)
	}
	if len(rows) == 0 {
		writeError(w, http.StatusBadRequest, "photos required (photo_url + person_id or linkedin_url)")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	updated, failed := 0, 0
	for _, row := range rows {
		if row.PersonID != "" {
			if err := s.store.UpdatePersonPhotoURL(ctx, row.PersonID, row.PhotoURL); err != nil {
				failed++
				continue
			}
			updated++
			continue
		}
		if row.LinkedInURL == "" || body.CampaignID == "" {
			failed++
			continue
		}
		id, err := s.store.FindPersonIDByLinkedIn(ctx, body.CampaignID, row.LinkedInURL)
		if err != nil || id == "" {
			failed++
			continue
		}
		if err := s.store.UpdatePersonPhotoURL(ctx, id, row.PhotoURL); err != nil {
			failed++
			continue
		}
		updated++
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"updated": updated,
		"failed":  failed,
		"source":  "webhook",
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func jsonDecode(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}
