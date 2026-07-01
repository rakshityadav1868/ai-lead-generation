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

type CompanyCollector struct {
	navigator    *navigator.Navigator
	mock         bool
	debugBrowser bool
	collectCount int
}

func NewCompanyCollector(nav *navigator.Navigator, debugBrowser bool) *CompanyCollector {
	mockEnv := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	return &CompanyCollector{
		navigator:    nav,
		mock:         mockEnv,
		debugBrowser: debugBrowser,
	}
}

func (cc *CompanyCollector) Collect(ctx context.Context, targetURL, query string) (*types.RawPage, error) {
	if cc.mock {
		return &types.RawPage{
			URL:         targetURL,
			HTML:        fmt.Sprintf("<!-- MOCK COMPANY PAGE FOR %s -->", targetURL),
			Type:        "company",
			FetchedAt:   time.Now(),
			SourceQuery: query,
		}, nil
	}

	if err := cc.navigator.Navigate(ctx, targetURL); err != nil {
		return nil, fmt.Errorf("company collector: navigate: %w", err)
	}

	// Wait for org-top-card or main company elements to load
	_ = cc.navigator.WaitVisible(ctx, ".org-top-card")

	html, err := cc.navigator.GetHTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("company collector: get HTML: %w", err)
	}

	if cc.debugBrowser {
		cc.collectCount++
		_ = os.MkdirAll("debug", 0755)
		filename := fmt.Sprintf("debug/company-collect-%d.html", cc.collectCount)
		_ = os.WriteFile(filename, []byte(html), 0644)

		var title string
		_ = cc.navigator.Browser().Evaluate("document.title", &title)

		fmt.Println("Browser Debug Mode (Company Collector)")
		fmt.Printf("  Current URL:       %s\n", targetURL)
		fmt.Printf("  Page Title:        %s\n", title)
		fmt.Printf("  HTML Size:         %.1f KB\n", float64(len(html))/1024.0)
		fmt.Println()
	}

	return &types.RawPage{
		URL:         targetURL,
		HTML:        html,
		Type:        "company",
		FetchedAt:   time.Now(),
		SourceQuery: query,
	}, nil
}
