package clay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Photo enrichment is Clay-credit only (no LinkedIn HTML scrape / jina / microlink).
//
// Configure ONE of:
//
//	CLAY_PHOTO_ROUTINE_ID=function:t_xxx   # Clay UI → Functions → enable API → copy id
//	CLAY_PHOTO_FIND_URL=https://hooks...   # webhook: POST {items:[{id,linkedin_url}]} → {photos|results|data:[{id,photo_url}]}
//
// Optional:
//
//	CLAY_PHOTO_MAX_PER_RUN=40   # credit guard (default 40)
//	CLAY_PHOTO_POLL_MS=1500     # routine poll interval
//	CLAY_PHOTO_TIMEOUT_SEC=90   # total wait for one batch

// PhotoClient resolves profile photos via Clay routines or a Clay webhook.
type PhotoClient struct {
	APIKey    string
	RoutineID string
	FindURL   string
	Base      string
	HTTP      *http.Client
	MaxPerRun int
	PollEvery time.Duration
	Timeout   time.Duration
}

// NewPhotoClientFromEnv builds a client from CLAY_PHOTO_* / CLAY_API_KEY env.
func NewPhotoClientFromEnv() *PhotoClient {
	key := strings.TrimSpace(os.Getenv("CLAY_PUBLIC_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("CLAY_API_KEY"))
	}
	max := envInt("CLAY_PHOTO_MAX_PER_RUN", 40)
	if max <= 0 {
		max = 40
	}
	if max > 100 {
		max = 100
	}
	pollMS := envInt("CLAY_PHOTO_POLL_MS", 1500)
	if pollMS < 400 {
		pollMS = 400
	}
	timeoutSec := envInt("CLAY_PHOTO_TIMEOUT_SEC", 90)
	if timeoutSec < 15 {
		timeoutSec = 15
	}
	base := strings.TrimSpace(os.Getenv("CLAY_API_BASE"))
	if base == "" {
		base = publicAPIBase
	}
	return &PhotoClient{
		APIKey:    key,
		RoutineID: strings.TrimSpace(os.Getenv("CLAY_PHOTO_ROUTINE_ID")),
		FindURL:   strings.TrimSpace(os.Getenv("CLAY_PHOTO_FIND_URL")),
		Base:      strings.TrimRight(base, "/"),
		HTTP:      &http.Client{Timeout: 60 * time.Second},
		MaxPerRun: max,
		PollEvery: time.Duration(pollMS) * time.Millisecond,
		Timeout:   time.Duration(timeoutSec) * time.Second,
	}
}

// PhotoConfigured is true when Clay photo enrichment can run.
func (c *PhotoClient) PhotoConfigured() bool {
	if c == nil {
		return false
	}
	if c.FindURL != "" {
		return true
	}
	return c.APIKey != "" && c.RoutineID != ""
}

// PhotoConfigHint explains how to enable Clay photos (ops / logs).
func PhotoConfigHint() string {
	c := NewPhotoClientFromEnv()
	if c.PhotoConfigured() {
		if c.RoutineID != "" {
			return "Clay photo routine configured (" + c.RoutineID + ")"
		}
		return "Clay photo webhook configured"
	}
	return "Set CLAY_PHOTO_ROUTINE_ID=function:t_… (Clay → Functions → enable API) " +
		"or CLAY_PHOTO_FIND_URL webhook that returns photo_url for each linkedin_url"
}

// IsRealPhotoURL reports whether u looks like a real headshot CDN URL
// (not unavatar / ui-avatars placeholders).
func IsRealPhotoURL(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	if !strings.HasPrefix(u, "http") {
		return false
	}
	if strings.Contains(u, "unavatar.io") || strings.Contains(u, "ui-avatars.com") {
		return false
	}
	if strings.Contains(u, "static.licdn.com/aero") ||
		strings.Contains(u, "ghost") ||
		strings.Contains(u, "default-share") ||
		strings.Contains(u, "/sc/h/") {
		return false
	}
	return strings.Contains(u, "media.licdn.com") ||
		strings.Contains(u, "media.licdn") ||
		(strings.Contains(u, "licdn.com") && strings.Contains(u, "profile-displayphoto")) ||
		strings.Contains(u, "googleusercontent.com") ||
		strings.Contains(u, "cloudfront.net") ||
		strings.Contains(u, "clearbit.com") ||
		strings.Contains(u, "apollo.io") ||
		strings.Contains(u, "imgix.net") ||
		// Generic https image hosts Clay providers sometimes return
		(strings.HasPrefix(u, "https://") && (strings.Contains(u, "/image") || strings.Contains(u, "photo") || strings.Contains(u, "avatar") || strings.Contains(u, ".jpg") || strings.Contains(u, ".png") || strings.Contains(u, ".jpeg") || strings.Contains(u, "cdn")))
}

// EnrichLeads fills PhotoURL on leads that lack a real photo, using Clay only.
// Mutates and returns the same slice. Cap = MaxPerRun to protect credits.
func (c *PhotoClient) EnrichLeads(ctx context.Context, leads []PersonLead) ([]PersonLead, error) {
	if c == nil || !c.PhotoConfigured() || len(leads) == 0 {
		return leads, nil
	}
	type need struct {
		idx int
		li  string
	}
	var todo []need
	for i := range leads {
		if IsRealPhotoURL(leads[i].PhotoURL) {
			continue
		}
		li := strings.TrimSpace(leads[i].LinkedInURL)
		if li == "" {
			continue
		}
		todo = append(todo, need{idx: i, li: li})
		if len(todo) >= c.MaxPerRun {
			break
		}
	}
	if len(todo) == 0 {
		return leads, nil
	}

	items := make([]photoItem, 0, len(todo))
	for _, t := range todo {
		items = append(items, photoItem{
			ID:          fmt.Sprintf("i%d", t.idx),
			LinkedInURL: t.li,
		})
	}

	photos, err := c.resolveBatch(ctx, items)
	if err != nil {
		return leads, err
	}
	for _, t := range todo {
		id := fmt.Sprintf("i%d", t.idx)
		if u := photos[id]; IsRealPhotoURL(u) {
			leads[t.idx].PhotoURL = u
			continue
		}
		// Also match by linkedin URL key
		if u := photos[strings.ToLower(t.li)]; IsRealPhotoURL(u) {
			leads[t.idx].PhotoURL = u
		}
	}
	return leads, nil
}

// ResolveOne fetches a single profile photo via Clay.
func (c *PhotoClient) ResolveOne(ctx context.Context, linkedinURL string) (string, error) {
	if c == nil || !c.PhotoConfigured() {
		return "", fmt.Errorf("clay photos: not configured — %s", PhotoConfigHint())
	}
	li := strings.TrimSpace(linkedinURL)
	if li == "" {
		return "", fmt.Errorf("clay photos: linkedin url required")
	}
	photos, err := c.resolveBatch(ctx, []photoItem{{ID: "1", LinkedInURL: li}})
	if err != nil {
		return "", err
	}
	if u := photos["1"]; IsRealPhotoURL(u) {
		return u, nil
	}
	if u := photos[strings.ToLower(li)]; IsRealPhotoURL(u) {
		return u, nil
	}
	return "", fmt.Errorf("clay photos: no photo for %s", li)
}

type photoItem struct {
	ID          string
	LinkedInURL string
}

func (c *PhotoClient) resolveBatch(ctx context.Context, items []photoItem) (map[string]string, error) {
	if len(items) == 0 {
		return map[string]string{}, nil
	}
	if c.FindURL != "" {
		return c.viaWebhook(ctx, items)
	}
	return c.viaRoutine(ctx, items)
}

func (c *PhotoClient) viaWebhook(ctx context.Context, items []photoItem) (map[string]string, error) {
	payload := map[string]any{
		"mode":  "profile_photos",
		"limit": len(items),
		"items": itemsForWire(items),
		// Also send flat arrays some Clay/Make recipes expect.
		"linkedin_urls": linkedInURLs(items),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.FindURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("clay-api-key", c.APIKey)
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("clay photos webhook: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("clay photos webhook status %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	return parsePhotoResponse(raw, items), nil
}

func (c *PhotoClient) viaRoutine(ctx context.Context, items []photoItem) (map[string]string, error) {
	if c.APIKey == "" || c.RoutineID == "" {
		return nil, fmt.Errorf("clay photos: routine id and api key required")
	}
	runBody := map[string]any{
		"items": itemsForRoutine(items),
	}
	body, err := json.Marshal(runBody)
	if err != nil {
		return nil, err
	}
	url := c.Base + "/routines/" + c.RoutineID + "/run"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("clay-api-key", c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("clay photos routine run: %w", err)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("clay photos routine status %d: %s", resp.StatusCode, truncate(string(raw), 240))
	}
	var start struct {
		RoutineRunID string `json:"routine_run_id"`
		Status       string `json:"status"`
	}
	if err := json.Unmarshal(raw, &start); err != nil {
		return nil, fmt.Errorf("clay photos routine parse: %w", err)
	}
	if start.RoutineRunID == "" {
		return nil, fmt.Errorf("clay photos: empty routine_run_id")
	}
	return c.pollRoutine(ctx, start.RoutineRunID, items)
}

func (c *PhotoClient) pollRoutine(ctx context.Context, runID string, items []photoItem) (map[string]string, error) {
	deadline := time.Now().Add(c.Timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	out := map[string]string{}
	for {
		if time.Now().After(deadline) {
			if len(out) > 0 {
				return out, nil
			}
			return out, fmt.Errorf("clay photos: routine %s timed out", runID)
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		default:
		}
		url := c.Base + "/routines/run/" + runID + "/results?limit=100"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return out, err
		}
		req.Header.Set("clay-api-key", c.APIKey)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return out, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()

		// 202 = still running
		if resp.StatusCode == http.StatusAccepted {
			time.Sleep(c.PollEvery)
			continue
		}
		if resp.StatusCode >= 300 {
			return out, fmt.Errorf("clay photos results status %d: %s", resp.StatusCode, truncate(string(raw), 200))
		}

		var page struct {
			Status string `json:"status"`
			Data   []struct {
				ID     string         `json:"id"`
				Status string         `json:"status"`
				Result map[string]any `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return out, err
		}
		for _, row := range page.Data {
			if row.Status != "complete" || row.Result == nil {
				continue
			}
			if u := extractPhotoFromAny(row.Result); IsRealPhotoURL(u) {
				out[row.ID] = u
			}
		}
		if page.Status == "complete" || page.Status == "failed" || page.Status == "cancelled" {
			// Map any leftover by index if ids match
			_ = items
			return out, nil
		}
		time.Sleep(c.PollEvery)
	}
}

func itemsForWire(items []photoItem) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]any{
			"id":           it.ID,
			"linkedin_url": it.LinkedInURL,
			"url":          it.LinkedInURL,
		})
	}
	return out
}

func itemsForRoutine(items []photoItem) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		// Common Clay function input names for person/photo enrichments.
		out = append(out, map[string]any{
			"id": it.ID,
			"inputs": map[string]any{
				"linkedin_url": it.LinkedInURL,
				"url":          it.LinkedInURL,
				"profile_url":  it.LinkedInURL,
				"linkedin":     it.LinkedInURL,
			},
		})
	}
	return out
}

func linkedInURLs(items []photoItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.LinkedInURL)
	}
	return out
}

func parsePhotoResponse(raw []byte, items []photoItem) map[string]string {
	out := map[string]string{}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return out
	}

	// Array of objects
	if raw[0] == '[' {
		var arr []map[string]any
		if json.Unmarshal(raw, &arr) == nil {
			for i, row := range arr {
				u := extractPhotoFromAny(row)
				if !IsRealPhotoURL(u) {
					continue
				}
				if id, _ := row["id"].(string); id != "" {
					out[id] = u
				} else if i < len(items) {
					out[items[i].ID] = u
				}
				if li := strings.ToLower(photoStrAny(row, "linkedin_url", "url", "linkedin")); li != "" {
					out[li] = u
				}
			}
		}
		return out
	}

	var wrap map[string]any
	if json.Unmarshal(raw, &wrap) != nil {
		return out
	}
	// Nested lists
	for _, key := range []string{"photos", "results", "data", "leads", "items"} {
		if arr, ok := wrap[key].([]any); ok {
			for i, el := range arr {
				row, ok := el.(map[string]any)
				if !ok {
					continue
				}
				u := extractPhotoFromAny(row)
				if !IsRealPhotoURL(u) {
					continue
				}
				if id, _ := row["id"].(string); id != "" {
					out[id] = u
				} else if i < len(items) {
					out[items[i].ID] = u
				}
				if li := strings.ToLower(photoStrAny(row, "linkedin_url", "url", "linkedin")); li != "" {
					out[li] = u
				}
			}
		}
	}
	// Single photo
	if u := extractPhotoFromAny(wrap); IsRealPhotoURL(u) && len(items) == 1 {
		out[items[0].ID] = u
	}
	return out
}

// extractPhotoFromAny walks a Clay result object for a profile image URL.
func extractPhotoFromAny(m map[string]any) string {
	if m == nil {
		return ""
	}
	// Direct keys first
	if u := firstHTTPPhoto(m); u != "" && IsRealPhotoURL(u) {
		return u
	}
	// Clay often nests under outputs / data / person / profile / result
	for _, nest := range []string{
		"outputs", "output", "data", "person", "profile", "result", "enrichment",
		"photo", "image", "avatar", "fields",
	} {
		if nested, ok := m[nest].(map[string]any); ok {
			if u := extractPhotoFromAny(nested); u != "" {
				return u
			}
		}
	}
	// Array outputs
	for _, nest := range []string{"outputs", "data", "results"} {
		if arr, ok := m[nest].([]any); ok {
			for _, el := range arr {
				if nested, ok := el.(map[string]any); ok {
					if u := extractPhotoFromAny(nested); u != "" {
						return u
					}
				}
			}
		}
	}
	// Deep walk limited
	return walkPhoto(m, 0)
}

func walkPhoto(v any, depth int) string {
	if depth > 5 || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if IsRealPhotoURL(s) {
			return s
		}
	case map[string]any:
		// Prefer photo-ish keys
		for k, val := range t {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "photo") || strings.Contains(lk, "image") ||
				strings.Contains(lk, "avatar") || strings.Contains(lk, "picture") ||
				strings.Contains(lk, "headshot") || strings.Contains(lk, "profile_pic") {
				if s, ok := val.(string); ok && IsRealPhotoURL(s) {
					return s
				}
			}
		}
		for _, val := range t {
			if u := walkPhoto(val, depth+1); u != "" {
				return u
			}
		}
	case []any:
		for _, el := range t {
			if u := walkPhoto(el, depth+1); u != "" {
				return u
			}
		}
	}
	return ""
}

func photoStrAny(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch t := v.(type) {
			case string:
				if s := strings.TrimSpace(t); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// EnrichPersonLeads is a package helper used by discovery/ingest.
func EnrichPersonLeads(ctx context.Context, leads []PersonLead) []PersonLead {
	c := NewPhotoClientFromEnv()
	if !c.PhotoConfigured() {
		return leads
	}
	out, err := c.EnrichLeads(ctx, leads)
	if err != nil {
		// Soft-fail: keep leads without photos rather than blocking discovery.
		return leads
	}
	return out
}
