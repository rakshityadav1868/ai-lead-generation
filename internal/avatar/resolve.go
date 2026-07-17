// Package avatar resolves real LinkedIn profile photos without a user LinkedIn
// cookie. Prefer media.licdn.com URLs from public meta (via Microlink); cache
// results so free-tier rate limits don't blank the Contacts UI.
package avatar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Resolver fetches and optionally disk-caches real profile photos.
type Resolver struct {
	HTTP    *http.Client
	CacheDir string
	// memory cache slug → photo URL (or "" if known miss)
	mu    sync.RWMutex
	mem   map[string]string
}

// New builds a resolver. CacheDir defaults to .cache/avatars under cwd.
func New() *Resolver {
	dir := strings.TrimSpace(os.Getenv("AVATAR_CACHE_DIR"))
	if dir == "" {
		dir = filepath.Join(".cache", "avatars")
	}
	_ = os.MkdirAll(dir, 0o755)
	return &Resolver{
		HTTP: &http.Client{
			Timeout: 18 * time.Second,
			// Don't follow redirects blindly for image download later.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("too many redirects")
				}
				return nil
			},
		},
		CacheDir: dir,
		mem:      map[string]string{},
	}
}

// LinkedInSlug extracts public id from a profile URL.
func LinkedInSlug(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	u = strings.TrimSuffix(u, "/")
	low := strings.ToLower(u)
	i := strings.Index(low, "linkedin.com/in/")
	if i < 0 {
		return ""
	}
	rest := u[i+len("linkedin.com/in/"):]
	if j := strings.IndexAny(rest, "?#/"); j >= 0 {
		rest = rest[:j]
	}
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.Contains(rest, " ") {
		return ""
	}
	return rest
}

// IsRealPhotoURL is true for LinkedIn CDN (or other real host) photos — not
// unavatar / ui-avatars placeholders or LinkedIn's generic grey ghost.
func IsRealPhotoURL(u string) bool {
	u = strings.ToLower(strings.TrimSpace(u))
	if !strings.HasPrefix(u, "http") {
		return false
	}
	if strings.Contains(u, "unavatar.io") || strings.Contains(u, "ui-avatars.com") {
		return false
	}
	// Default "no photo" silhouette LinkedIn returns via OG for private/missing faces.
	if strings.Contains(u, "static.licdn.com/aero") ||
		strings.Contains(u, "ghost") ||
		strings.Contains(u, "default-share") ||
		strings.Contains(u, "/sc/h/") {
		return false
	}
	return strings.Contains(u, "media.licdn.com") ||
		strings.Contains(u, "media.licdn") ||
		(strings.Contains(u, "licdn.com") && strings.Contains(u, "profile-displayphoto")) ||
		strings.Contains(u, "googleusercontent.com")
}

// Resolve returns a real (preferably media.licdn.com) photo URL for a LinkedIn
// profile. Does not require the end-user's LinkedIn connection.
func (r *Resolver) Resolve(ctx context.Context, linkedinURL string) (string, error) {
	if r == nil {
		r = New()
	}
	slug := LinkedInSlug(linkedinURL)
	if slug == "" {
		return "", fmt.Errorf("avatar: no linkedin slug")
	}

	r.mu.RLock()
	if v, ok := r.mem[slug]; ok {
		r.mu.RUnlock()
		if v == "" {
			return "", fmt.Errorf("avatar: known miss for %s", slug)
		}
		return v, nil
	}
	r.mu.RUnlock()

	// Disk meta cache: slug.json → {"url":"..."}
	if u := r.loadMeta(slug); u != "" {
		r.remember(slug, u)
		return u, nil
	}

	// 1) jina.ai reader — often bypasses LinkedIn guest authwall and exposes real CDN photos.
	if u, err := r.fromJina(ctx, slug); err == nil && u != "" {
		r.saveMeta(slug, u)
		r.remember(slug, u)
		return u, nil
	}

	// 2) LinkedIn public profile HTML (og:image) — real media.licdn.com, no user cookie.
	if u, err := r.fromLinkedInPublic(ctx, slug); err == nil && u != "" {
		r.saveMeta(slug, u)
		r.remember(slug, u)
		return u, nil
	}

	// 3) Microlink public meta (backup; free tier has daily limits).
	if u, err := r.fromMicrolink(ctx, slug); err == nil && u != "" {
		r.saveMeta(slug, u)
		r.remember(slug, u)
		return u, nil
	}

	// 4) unavatar (often rate-limited; try once).
	if u, err := r.fromUnavatar(ctx, slug); err == nil && u != "" {
		r.saveMeta(slug, u)
		r.remember(slug, u)
		return u, nil
	}

	r.remember(slug, "")
	return "", fmt.Errorf("avatar: no photo for %s", slug)
}

func (r *Resolver) remember(slug, url string) {
	r.mu.Lock()
	r.mem[slug] = url
	r.mu.Unlock()
}

func (r *Resolver) metaPath(slug string) string {
	safe := strings.Map(func(re rune) rune {
		if (re >= 'a' && re <= 'z') || (re >= 'A' && re <= 'Z') || (re >= '0' && re <= '9') || re == '-' || re == '_' {
			return re
		}
		return '_'
	}, slug)
	if len(safe) > 120 {
		safe = safe[:120]
	}
	return filepath.Join(r.CacheDir, safe+".json")
}

func (r *Resolver) loadMeta(slug string) string {
	b, err := os.ReadFile(r.metaPath(slug))
	if err != nil {
		return ""
	}
	var m struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	return strings.TrimSpace(m.URL)
}

func (r *Resolver) saveMeta(slug, photoURL string) {
	_ = os.MkdirAll(r.CacheDir, 0o755)
	b, _ := json.Marshal(map[string]string{"url": photoURL, "slug": slug})
	_ = os.WriteFile(r.metaPath(slug), b, 0o644)
}

func (r *Resolver) fromJina(ctx context.Context, slug string) (string, error) {
	// jina.ai fetches the page as a reader bot and returns markdown/text including image URLs.
	api := "https://r.jina.ai/http://www.linkedin.com/in/" + slug
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ScoutAvatar/1.0 (+https://localhost)")
	req.Header.Set("Accept", "text/plain,text/markdown,*/*")
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("jina status %d", resp.StatusCode)
	}
	text := string(body)
	// Prefer headshot (profile-displayphoto), not background banner.
	var candidates []string
	for _, m := range findAllSubstrings(text, "https://media.licdn.com/dms/image/") {
		if !strings.Contains(m, "profile-displayphoto") && !strings.Contains(m, "profile-displayphoto-scale") {
			// still allow profile-displayphoto-shrink etc.
			if !strings.Contains(m, "profile-displayphoto") {
				continue
			}
		}
		u := cleanPhotoURL(m)
		if IsRealPhotoURL(u) {
			candidates = append(candidates, u)
		}
	}
	if len(candidates) == 0 {
		// Broader: any media.licdn profile photo path
		for _, m := range findAllSubstrings(text, "https://media.licdn.com/dms/image/") {
			u := cleanPhotoURL(m)
			if strings.Contains(u, "profile-displayphoto") && IsRealPhotoURL(u) {
				candidates = append(candidates, u)
			}
		}
	}
	if len(candidates) == 0 {
		return "", fmt.Errorf("jina: no profile photo")
	}
	// Prefer 200x200 scale when present
	for _, u := range candidates {
		if strings.Contains(u, "200_200") || strings.Contains(u, "shrink_200") {
			return u, nil
		}
	}
	return candidates[0], nil
}

func findAllSubstrings(text, prefix string) []string {
	var out []string
	for {
		i := strings.Index(text, prefix)
		if i < 0 {
			break
		}
		rest := text[i:]
		end := len(rest)
		for j, r := range rest {
			if r == ' ' || r == '"' || r == '\'' || r == ')' || r == ']' || r == '<' || r == '>' || r == '\n' || r == '\r' || r == '\\' {
				end = j
				break
			}
		}
		out = append(out, rest[:end])
		text = rest[len(prefix):]
		if len(out) > 40 {
			break
		}
	}
	return out
}

func cleanPhotoURL(u string) string {
	u = strings.TrimSpace(u)
	u = strings.ReplaceAll(u, "&amp;", "&")
	u = strings.ReplaceAll(u, `\u0026`, "&")
	u = strings.TrimRight(u, ".,);]")
	// Strip trailing markdown artifacts
	if i := strings.Index(u, ")"); i > 0 {
		u = u[:i]
	}
	return u
}

func (r *Resolver) fromLinkedInPublic(ctx context.Context, slug string) (string, error) {
	profile := "https://www.linkedin.com/in/" + slug + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, profile, nil)
	if err != nil {
		return "", err
	}
	// Desktop browser UA — LinkedIn serves public OG tags without login for many profiles.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("linkedin public status %d", resp.StatusCode)
	}
	html := string(body)
	// og:image content="https://media.licdn.com/..."
	for _, pat := range []string{
		`property="og:image" content="`,
		`property='og:image' content='`,
		`name="og:image" content="`,
		`"og:image":"`,
	} {
		if i := strings.Index(html, pat); i >= 0 {
			rest := html[i+len(pat):]
			end := strings.IndexAny(rest, `"'`)
			if end > 0 {
				u := rest[:end]
				u = strings.ReplaceAll(u, `\u0026`, "&")
				u = strings.ReplaceAll(u, "&amp;", "&")
				u = strings.TrimSpace(u)
				if IsRealPhotoURL(u) {
					return u, nil
				}
			}
		}
	}
	// Fallback: first media.licdn.com profile-displayphoto URL in page.
	if i := strings.Index(html, "media.licdn.com/dms/image"); i >= 0 {
		rest := html[i:]
		end := strings.IndexAny(rest, `"'\s`)
		if end > 0 {
			u := "https://" + rest[:end]
			u = strings.ReplaceAll(u, `\u0026`, "&")
			u = strings.ReplaceAll(u, "&amp;", "&")
			if IsRealPhotoURL(u) {
				return u, nil
			}
		}
	}
	return "", fmt.Errorf("linkedin public: no og:image")
}

func (r *Resolver) fromMicrolink(ctx context.Context, slug string) (string, error) {
	profile := "https://www.linkedin.com/in/" + slug
	// meta=true returns image from Open Graph without needing a LinkedIn cookie.
	api := "https://api.microlink.io?url=" + url.QueryEscape(profile)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ScoutAvatar/1.0")
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("microlink status %d", resp.StatusCode)
	}
	var out struct {
		Status string `json:"status"`
		Data   struct {
			Image *struct {
				URL string `json:"url"`
			} `json:"image"`
			Logo *struct {
				URL string `json:"url"`
			} `json:"logo"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.Data.Image != nil {
		if u := strings.TrimSpace(out.Data.Image.URL); u != "" && strings.HasPrefix(u, "http") {
			if IsRealPhotoURL(u) {
				return u, nil
			}
			return "", fmt.Errorf("microlink: ghost/default avatar")
		}
	}
	if out.Data.Logo != nil {
		if u := strings.TrimSpace(out.Data.Logo.URL); u != "" && strings.HasPrefix(u, "http") && IsRealPhotoURL(u) {
			return u, nil
		}
	}
	return "", fmt.Errorf("microlink: no image")
}

func (r *Resolver) fromUnavatar(ctx context.Context, slug string) (string, error) {
	// HEAD/GET unavatar — if it redirects to a real image host, keep that final URL.
	api := "https://unavatar.io/linkedin/" + url.PathEscape(slug)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ScoutAvatar/1.0")
	// Custom client that does not auto-follow so we can inspect Location,
	// but unavatar often streams the image. Use default client with GET and
	// check Content-Type / final Request URL.
	client := &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("unavatar status %d", resp.StatusCode)
	}
	final := ""
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	// If unavatar proxied a real licdn URL in redirect chain:
	if IsRealPhotoURL(final) {
		return final, nil
	}
	// Some responses are the image itself at unavatar domain — only accept if 200 image
	// and prefer not caching unavatar as "real". Still useful for UI.
	if strings.HasPrefix(ct, "image/") && resp.StatusCode == 200 {
		// Return unavatar URL without fallback=false (works until rate limit).
		return api, nil
	}
	return "", fmt.Errorf("unavatar: no usable image")
}
