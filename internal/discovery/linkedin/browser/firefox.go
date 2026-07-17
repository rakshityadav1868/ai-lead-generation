package browser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FirefoxBrowser drives Firefox Developer Edition through geckodriver using the
// W3C WebDriver protocol. It is an alternative to ChromedpBrowser for machines
// where launching Chrome via the DevTools Protocol is unreliable.
//
// Persistence & concurrency model:
//
// A Firefox profile can only be opened by one running Firefox at a time (the
// profile's .parentlock file), and a single WebDriver session drives one window
// and is not safe for truly concurrent commands. To give the user ONE
// persistent profile that is reused across runs - while still honouring the
// engine's per-tab worker model - all FirefoxBrowser instances share a single
// Firefox process (firefoxSession) opened on a persistent profile directory.
// The root browser owns the session; NewTab() opens a real Firefox tab and
// returns a browser bound to that tab's window handle. Every operation switches
// to its window and runs under the session mutex, so concurrent workers are
// serialized onto the one shared browser.
//
// Authentication uses the persistent profile's own cookie store. If a li_at
// value is supplied (LINKEDIN_LI_AT), it is injected once into the shared
// profile on startup; all tabs share that cookie jar. Because the profile
// persists, a manual login in the profile survives across runs too.
type firefoxSession struct {
	gecko         *exec.Cmd
	baseURL       string
	sessionID     string
	client        *http.Client
	mu            sync.Mutex
	currentHandle string
}

type FirefoxBrowser struct {
	sess   *firefoxSession
	handle string
	isRoot bool
}

const w3cElementKey = "element-6066-11e4-a52e-4f735466cecf"

// NewFirefoxBrowser launches geckodriver + Firefox Developer Edition on a
// persistent profile and opens a WebDriver session. profileDir may be empty, in
// which case a default dedicated profile (~/.ai-lead-generation/firefox-profile)
// is used. If liAt is non-empty, the LinkedIn li_at cookie is injected.
func NewFirefoxBrowser(headless bool, liAt, profileDir string) (*FirefoxBrowser, error) {
	geckoPath, err := resolveGeckodriver()
	if err != nil {
		return nil, err
	}
	firefoxPath, err := resolveFirefox()
	if err != nil {
		return nil, err
	}
	profileDir, err = resolveFirefoxProfile(profileDir)
	if err != nil {
		return nil, err
	}
	// The profile is dedicated to this tool; clear any stale lock left by a
	// previous run that did not exit cleanly so launches stay reliable.
	clearFirefoxLocks(profileDir)

	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("firefox: failed to find free port: %w", err)
	}

	cmd := exec.Command(geckoPath, "--port", strconv.Itoa(port))
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("firefox: failed to start geckodriver: %w", err)
	}

	sess := &firefoxSession{
		gecko:   cmd,
		baseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		client:  &http.Client{Timeout: 120 * time.Second},
	}

	if err := sess.waitForReady(15 * time.Second); err != nil {
		sess.kill()
		return nil, err
	}

	handle, err := sess.createSession(firefoxPath, profileDir, headless)
	if err != nil {
		sess.kill()
		return nil, err
	}

	root := &FirefoxBrowser{sess: sess, handle: handle, isRoot: true}

	if liAt != "" {
		if err := root.injectLinkedInAuth(liAt); err != nil {
			root.Close()
			return nil, fmt.Errorf("firefox: failed to inject LinkedIn auth: %w", err)
		}
	}

	if os.Getenv("DEBUG_BROWSER") == "true" {
		fmt.Printf("Launching Firefox Developer Edition (geckodriver)\n")
		fmt.Printf("  Persistent profile: %s\n\n", profileDir)
	}

	return root, nil
}

func resolveGeckodriver() (string, error) {
	if p := os.Getenv("GECKODRIVER_PATH"); p != "" {
		return p, nil
	}
	if p, err := exec.LookPath("geckodriver"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("firefox: geckodriver not found in PATH (install with `brew install geckodriver` or set GECKODRIVER_PATH)")
}

func resolveFirefox() (string, error) {
	if p := os.Getenv("FIREFOX_PATH"); p != "" {
		return p, nil
	}
	candidates := []string{
		"/Applications/Firefox Developer Edition.app/Contents/MacOS/firefox",
		"/Applications/Firefox.app/Contents/MacOS/firefox",
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("firefox: Firefox Developer Edition not found (set FIREFOX_PATH)")
}

// resolveFirefoxProfile expands and ensures the persistent profile directory.
func resolveFirefoxProfile(profileDir string) (string, error) {
	if profileDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("firefox: cannot resolve home dir: %w", err)
		}
		profileDir = filepath.Join(home, ".ai-lead-generation", "firefox-profile")
	}
	if strings.HasPrefix(profileDir, "~/") {
		home, _ := os.UserHomeDir()
		profileDir = filepath.Join(home, profileDir[2:])
	} else if profileDir == "~" {
		home, _ := os.UserHomeDir()
		profileDir = home
	}
	profileDir = filepath.Clean(profileDir)
	if err := os.MkdirAll(profileDir, 0755); err != nil {
		return "", fmt.Errorf("firefox: failed to create profile dir %s: %w", profileDir, err)
	}
	return profileDir, nil
}

// clearFirefoxLocks removes stale profile lock files. Safe because the profile
// is dedicated to this tool (no human browses it concurrently).
func clearFirefoxLocks(profileDir string) {
	for _, name := range []string{".parentlock", "lock"} {
		_ = os.Remove(filepath.Join(profileDir, name))
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (s *firefoxSession) waitForReady(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := s.client.Get(s.baseURL + "/status")
		if err == nil {
			var out struct {
				Value struct {
					Ready bool `json:"ready"`
				} `json:"value"`
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if json.Unmarshal(body, &out) == nil && out.Value.Ready {
				return nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("firefox: geckodriver did not become ready within %s", timeout)
}

// createSession opens the WebDriver session and returns the initial window handle.
func (s *firefoxSession) createSession(firefoxPath, profileDir string, headless bool) (string, error) {
	args := []string{"-profile", profileDir}
	if headless {
		args = append(args, "-headless")
	}

	caps := map[string]interface{}{
		"capabilities": map[string]interface{}{
			"alwaysMatch": map[string]interface{}{
				"browserName":         "firefox",
				"acceptInsecureCerts": true,
				"pageLoadStrategy":    "normal",
				"moz:firefoxOptions": map[string]interface{}{
					"binary": firefoxPath,
					"args":   args,
				},
			},
		},
	}

	value, err := s.call("POST", "/session", caps)
	if err != nil {
		return "", fmt.Errorf("firefox: failed to create session: %w", err)
	}
	var out struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(value, &out); err != nil {
		return "", fmt.Errorf("firefox: failed to parse session response: %w", err)
	}
	if out.SessionID == "" {
		return "", fmt.Errorf("firefox: geckodriver returned empty session id")
	}
	s.sessionID = out.SessionID

	hval, err := s.call("GET", "/session/"+s.sessionID+"/window", nil)
	if err != nil {
		return "", fmt.Errorf("firefox: failed to get window handle: %w", err)
	}
	var handle string
	if err := json.Unmarshal(hval, &handle); err != nil {
		return "", fmt.Errorf("firefox: failed to parse window handle: %w", err)
	}
	s.currentHandle = handle
	return handle, nil
}

// call performs a WebDriver request and returns the raw JSON of the "value" field.
// It does not lock; callers coordinate via the session mutex.
func (s *firefoxSession) call(method, path string, body interface{}) (json.RawMessage, error) {
	var reqBody io.Reader
	if body != nil {
		j, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(j)
	}

	req, err := http.NewRequest(method, s.baseURL+path, reqBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var envelope struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("firefox: invalid WebDriver response (status %d): %s", resp.StatusCode, truncate(string(raw), 200))
	}

	if resp.StatusCode >= 400 {
		var werr struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(envelope.Value, &werr)
		if werr.Error != "" {
			return nil, fmt.Errorf("firefox: WebDriver error %q: %s", werr.Error, truncate(werr.Message, 300))
		}
		return nil, fmt.Errorf("firefox: WebDriver request failed (status %d)", resp.StatusCode)
	}

	return envelope.Value, nil
}

// switchTo focuses the given window handle (no-op if already focused). Caller
// must hold the session mutex.
func (s *firefoxSession) switchTo(handle string) error {
	if s.currentHandle == handle {
		return nil
	}
	if _, err := s.call("POST", "/session/"+s.sessionID+"/window", map[string]string{"handle": handle}); err != nil {
		return err
	}
	s.currentHandle = handle
	return nil
}

func (s *firefoxSession) kill() {
	if s.gecko != nil && s.gecko.Process != nil {
		_ = s.gecko.Process.Kill()
		_, _ = s.gecko.Process.Wait()
	}
}

func (s *firefoxSession) findElement(selector string) (string, error) {
	value, err := s.call("POST", "/session/"+s.sessionID+"/element", map[string]string{
		"using": "css selector",
		"value": selector,
	})
	if err != nil {
		return "", err
	}
	var el map[string]string
	if err := json.Unmarshal(value, &el); err != nil {
		return "", err
	}
	id, ok := el[w3cElementKey]
	if !ok || id == "" {
		return "", fmt.Errorf("firefox: element not found: %s", selector)
	}
	return id, nil
}

func (b *FirefoxBrowser) sp(suffix string) string {
	return "/session/" + b.sess.sessionID + suffix
}

// withWindow runs fn while holding the session mutex with this browser's tab
// focused, serializing access to the shared Firefox instance.
func (b *FirefoxBrowser) withWindow(fn func() error) error {
	b.sess.mu.Lock()
	defer b.sess.mu.Unlock()
	if err := b.sess.switchTo(b.handle); err != nil {
		return err
	}
	return fn()
}

func (b *FirefoxBrowser) Navigate(url string) error {
	return b.withWindow(func() error {
		if _, err := b.sess.call("POST", b.sp("/url"), map[string]string{"url": url}); err != nil {
			return fmt.Errorf("firefox: navigate to %s: %w", url, err)
		}
		return nil
	})
}

func (b *FirefoxBrowser) HTML() (string, error) {
	var html string
	err := b.withWindow(func() error {
		value, err := b.sess.call("GET", b.sp("/source"), nil)
		if err != nil {
			return err
		}
		return json.Unmarshal(value, &html)
	})
	if err != nil {
		return "", fmt.Errorf("firefox: get HTML: %w", err)
	}
	return html, nil
}

func (b *FirefoxBrowser) CurrentURL() (string, error) {
	var url string
	err := b.withWindow(func() error {
		value, err := b.sess.call("GET", b.sp("/url"), nil)
		if err != nil {
			return err
		}
		return json.Unmarshal(value, &url)
	})
	if err != nil {
		return "", fmt.Errorf("firefox: current URL: %w", err)
	}
	return url, nil
}

func (b *FirefoxBrowser) Click(selector string) error {
	err := b.withWindow(func() error {
		id, err := b.sess.findElement(selector)
		if err != nil {
			return err
		}
		_, err = b.sess.call("POST", b.sp("/element/"+id+"/click"), map[string]interface{}{})
		return err
	})
	if err != nil {
		return fmt.Errorf("firefox: click %s: %w", selector, err)
	}
	return nil
}

func (b *FirefoxBrowser) Fill(selector, value string) error {
	err := b.withWindow(func() error {
		id, err := b.sess.findElement(selector)
		if err != nil {
			return err
		}
		_, err = b.sess.call("POST", b.sp("/element/"+id+"/value"), map[string]string{"text": value})
		return err
	})
	if err != nil {
		return fmt.Errorf("firefox: fill %s: %w", selector, err)
	}
	return nil
}

func (b *FirefoxBrowser) WaitVisible(selector string) error {
	deadline := time.Now().Add(15 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		var displayed bool
		err := b.withWindow(func() error {
			id, e := b.sess.findElement(selector)
			if e != nil {
				return e
			}
			value, e := b.sess.call("GET", b.sp("/element/"+id+"/displayed"), nil)
			if e != nil {
				return e
			}
			return json.Unmarshal(value, &displayed)
		})
		if err == nil && displayed {
			return nil
		}
		lastErr = err
		time.Sleep(300 * time.Millisecond)
	}
	if lastErr != nil {
		return fmt.Errorf("firefox: wait visible %s: %w", selector, lastErr)
	}
	return fmt.Errorf("firefox: wait visible timed out for %s", selector)
}

func (b *FirefoxBrowser) Evaluate(expression string, result interface{}) error {
	// chromedp.Evaluate runs an expression; WebDriver executeScript runs a
	// function body, so wrap the expression in a return statement.
	script := "return (" + expression + ")"
	var value json.RawMessage
	err := b.withWindow(func() error {
		v, e := b.sess.call("POST", b.sp("/execute/sync"), map[string]interface{}{
			"script": script,
			"args":   []interface{}{},
		})
		value = v
		return e
	})
	if err != nil {
		return fmt.Errorf("firefox: evaluate: %w", err)
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(value, result); err != nil {
		return fmt.Errorf("firefox: decode evaluate result: %w", err)
	}
	return nil
}

func (b *FirefoxBrowser) Cookies() ([]Cookie, error) {
	var raw []struct {
		Name     string `json:"name"`
		Value    string `json:"value"`
		Domain   string `json:"domain"`
		Path     string `json:"path"`
		Secure   bool   `json:"secure"`
		HTTPOnly bool   `json:"httpOnly"`
	}
	err := b.withWindow(func() error {
		value, e := b.sess.call("GET", b.sp("/cookie"), nil)
		if e != nil {
			return e
		}
		return json.Unmarshal(value, &raw)
	})
	if err != nil {
		return nil, fmt.Errorf("firefox: get cookies: %w", err)
	}
	cookies := make([]Cookie, len(raw))
	for i, c := range raw {
		cookies[i] = Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
		}
	}
	return cookies, nil
}

func (b *FirefoxBrowser) SetCookies(cookies []Cookie) error {
	return b.withWindow(func() error {
		for _, c := range cookies {
			path := c.Path
			if path == "" {
				path = "/"
			}
			cookie := map[string]interface{}{
				"name":     c.Name,
				"value":    c.Value,
				"path":     path,
				"secure":   c.Secure,
				"httpOnly": c.HTTPOnly,
			}
			if c.Domain != "" {
				cookie["domain"] = c.Domain
			}
			if _, err := b.sess.call("POST", b.sp("/cookie"), map[string]interface{}{"cookie": cookie}); err != nil {
				return fmt.Errorf("firefox: set cookie %s: %w", c.Name, err)
			}
		}
		return nil
	})
}

func (b *FirefoxBrowser) Screenshot() ([]byte, error) {
	var b64 string
	err := b.withWindow(func() error {
		value, e := b.sess.call("GET", b.sp("/screenshot"), nil)
		if e != nil {
			return e
		}
		return json.Unmarshal(value, &b64)
	})
	if err != nil {
		return nil, fmt.Errorf("firefox: screenshot: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("firefox: decode screenshot base64: %w", err)
	}
	return data, nil
}

// NewTab opens a real Firefox tab in the shared, persistent-profile browser and
// returns a Browser bound to it. All tabs share the one profile and cookie jar.
func (b *FirefoxBrowser) NewTab() (Browser, error) {
	b.sess.mu.Lock()
	defer b.sess.mu.Unlock()
	value, err := b.sess.call("POST", b.sp("/window/new"), map[string]string{"type": "tab"})
	if err != nil {
		return nil, fmt.Errorf("firefox: new tab: %w", err)
	}
	var out struct {
		Handle string `json:"handle"`
	}
	if err := json.Unmarshal(value, &out); err != nil || out.Handle == "" {
		return nil, fmt.Errorf("firefox: new tab returned no handle")
	}
	return &FirefoxBrowser{sess: b.sess, handle: out.Handle, isRoot: false}, nil
}

// Close on the root browser tears down the whole session and Firefox; on a tab
// it closes just that tab's window.
func (b *FirefoxBrowser) Close() error {
	b.sess.mu.Lock()
	defer b.sess.mu.Unlock()

	if b.isRoot {
		if b.sess.sessionID != "" {
			_, _ = b.sess.call("DELETE", "/session/"+b.sess.sessionID, nil)
			b.sess.sessionID = ""
		}
		b.sess.kill()
		return nil
	}

	if b.sess.sessionID == "" {
		return nil // session already torn down by root
	}
	if err := b.sess.switchTo(b.handle); err != nil {
		return nil // window already gone
	}
	_, _ = b.sess.call("DELETE", b.sp("/window"), nil)
	// The closed window is no longer current; the next op switches to a live one.
	b.sess.currentHandle = ""
	return nil
}

// injectLinkedInAuth installs the li_at auth cookie into the shared profile.
func (b *FirefoxBrowser) injectLinkedInAuth(liAt string) error {
	if err := b.Navigate("https://www.linkedin.com"); err != nil {
		return err
	}
	return b.SetCookies([]Cookie{{
		Name:     "li_at",
		Value:    liAt,
		Domain:   ".linkedin.com",
		Path:     "/",
		Secure:   true,
		HTTPOnly: true,
	}})
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
