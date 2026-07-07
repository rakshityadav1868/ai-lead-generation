package collector

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type PostCollector struct {
	navigator    *navigator.Navigator
	mock         bool
	debugBrowser bool
	collectCount int
}

func NewPostCollector(nav *navigator.Navigator, debugBrowser bool) *PostCollector {
	mockEnv := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	return &PostCollector{
		navigator:    nav,
		mock:         mockEnv,
		debugBrowser: debugBrowser,
	}
}

func (pc *PostCollector) Collect(ctx context.Context, targetURL, query string) (*types.RawPage, error) {
	if pc.mock {
		html := `<!DOCTYPE html>
<html>
<head>
<title>Post | LinkedIn</title>
</head>
<body>
<article class="feed-shared-update-v2">
  <div class="update-components">
    Mock post text body content for resolution.
  </div>
</article>
</body>
</html>`
		return &types.RawPage{
			URL:         targetURL,
			HTML:        html,
			Type:        "post",
			FetchedAt:   time.Now(),
			SourceQuery: query,
		}, nil
	}

	if err := pc.navigator.Navigate(ctx, targetURL); err != nil {
		return nil, fmt.Errorf("post collector: navigate: %w", err)
	}

	// Poll until the post content renders (incorporates fallback strategy elements)
	const postRenderedExpr = `(function() {
		var sel = '.update-outlet, article, .feed-shared-update-v2, [data-view-name="feed-update-v2"], [class*="feed-shared-update"], [class*="update-components"], .feed-shared-update';
		var el = document.querySelector(sel);
		if (el && el.innerText.trim().length > 0) return true;
		var bodyText = (document.body && document.body.innerText) || '';
		if (bodyText.length > 1000 && document.title && document.title.indexOf('LinkedIn') !== -1) {
			return true;
		}
		return false;
	})()`

	if _, err := guardPage(ctx, pc.navigator, targetURL, "post", postRenderedExpr); err != nil {
		return nil, err
	}

	html, err := pc.navigator.GetHTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("post collector: get HTML: %w", err)
	}

	// Shared HTML validation check
	class := parser.ValidateLinkedInHTML(html)
	if class == parser.Captcha || class == parser.LoginWall || class == parser.NotFound {
		navigator.ReportBlocked(targetURL, string(class), html)
		return nil, fmt.Errorf("post collector: invalid HTML page (%s) at %s", class, targetURL)
	}

	if pc.debugBrowser {
		pc.collectCount++
		_ = os.MkdirAll("debug", 0755)
		filename := fmt.Sprintf("debug/post-collect-%d.html", pc.collectCount)
		_ = os.WriteFile(filename, []byte(html), 0644)

		var title string
		_ = pc.navigator.Browser().Evaluate("document.title", &title)

		fmt.Println("Browser Debug Mode (Post Collector)")
		fmt.Printf("  Current URL:       %s\n", targetURL)
		fmt.Printf("  Page Title:        %s\n", title)
		fmt.Printf("  HTML Size:         %.1f KB\n", float64(len(html))/1024.0)
		fmt.Println()
	}

	return &types.RawPage{
		URL:         targetURL,
		HTML:        html,
		Type:        "post",
		FetchedAt:   time.Now(),
		SourceQuery: query,
	}, nil
}
