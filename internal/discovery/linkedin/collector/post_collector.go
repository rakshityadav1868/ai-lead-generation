package collector

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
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
		return &types.RawPage{
			URL:         targetURL,
			HTML:        fmt.Sprintf("<!-- MOCK POST PAGE FOR %s -->", targetURL),
			Type:        "post",
			FetchedAt:   time.Now(),
			SourceQuery: query,
		}, nil
	}

	if err := pc.navigator.Navigate(ctx, targetURL); err != nil {
		return nil, fmt.Errorf("post collector: navigate: %w", err)
	}

	// Wait for main post/article elements to load
	_ = pc.navigator.WaitVisible(ctx, ".update-outlet, article, .feed-shared-update-v2")

	html, err := pc.navigator.GetHTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("post collector: get HTML: %w", err)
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
