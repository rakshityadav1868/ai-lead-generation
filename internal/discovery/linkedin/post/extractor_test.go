package post

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

func TestPostExtractor(t *testing.T) {
	t.Run("Level 1 — Embedded Company Anchors", func(t *testing.T) {
		html := `
			<html>
				<body>
					<div class="post-content">
						Checkout our update on <a href="https://www.linkedin.com/company/acme-corp">Acme Corp</a> page.
						Also look at <a href="/company/stripe">Stripe</a>.
					</div>
				</body>
			</html>
		`
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) == 0 {
			t.Fatal("expected resolved candidates, got 0")
		}

		var acmeFound, stripeFound bool
		for _, c := range res.Candidates {
			if strings.Contains(c.LinkedInURL, "acme-corp") {
				acmeFound = true
				if c.Method != types.ResolvedByCompanyURL || c.Confidence != 100 {
					t.Errorf("expected acme-corp to be resolved by company_url (100), got %s (%d)", c.Method, c.Confidence)
				}
			}
			if strings.Contains(c.LinkedInURL, "stripe") {
				stripeFound = true
				if c.Method != types.ResolvedByCompanyURL || c.Confidence != 100 {
					t.Errorf("expected stripe to be resolved by company_url (100), got %s (%d)", c.Method, c.Confidence)
				}
			}
		}

		if !acmeFound {
			t.Error("acme-corp was not extracted")
		}
		if !stripeFound {
			t.Error("stripe was not extracted")
		}
	})

	t.Run("Level 2 — Author Company URL", func(t *testing.T) {
		html := `
			<html>
				<head>
					<script>
						var data = {
							"actorNavigationUrl": "https://www.linkedin.com/company/google"
						};
					</script>
				</head>
			</html>
		`
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) == 0 {
			t.Fatal("expected resolved candidates, got 0")
		}
		c := res.Candidates[0]
		if c.LinkedInURL != "https://www.linkedin.com/company/google" {
			t.Errorf("expected google URL, got %q", c.LinkedInURL)
		}
		if c.Method != types.ResolvedByAuthorCompany || c.Confidence != 100 {
			t.Errorf("expected ResolvedByAuthorCompany (100), got %s (%d)", c.Method, c.Confidence)
		}
	})

	t.Run("Level 3 — Organization URN", func(t *testing.T) {
		html := `
			<html>
				<body>
					<code>{"urn":"urn:li:fsd_company:12345"}</code>
				</body>
			</html>
		`
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) == 0 {
			t.Fatal("expected resolved candidates, got 0")
		}
		c := res.Candidates[0]
		if c.LinkedInURL != "https://www.linkedin.com/company/12345" {
			t.Errorf("expected numeric company URL, got %q", c.LinkedInURL)
		}
		if c.Method != types.ResolvedByOrgURN || c.Confidence != 95 {
			t.Errorf("expected ResolvedByOrgURN (95), got %s (%d)", c.Method, c.Confidence)
		}
	})

	t.Run("Level 4 — Tagged Company Mention", func(t *testing.T) {
		html := `
			<html>
				<body>
					We worked with <a href="/company/microsoft">@Microsoft</a> on this project.
				</body>
			</html>
		`
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) == 0 {
			t.Fatal("expected resolved candidates, got 0")
		}
		c := res.Candidates[0]
		if c.LinkedInURL != "https://www.linkedin.com/company/microsoft" {
			t.Errorf("expected microsoft URL, got %q", c.LinkedInURL)
		}
		if c.CompanyName != "Microsoft" {
			t.Errorf("expected CompanyName Microsoft, got %q", c.CompanyName)
		}
		if c.Method != types.ResolvedByCompanyURL || c.Confidence != 100 {
			t.Errorf("expected ResolvedByCompanyURL (100), got %s (%d)", c.Method, c.Confidence)
		}
	})

	t.Run("Level 5 — Plain-text Company Mention (Requires Search)", func(t *testing.T) {
		html := `
			<meta name="description" content="We visited Acme Inc and were impressed. Also talked with Stripe Systems.">
		`
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) == 0 {
			t.Fatal("expected resolved candidates, got 0")
		}

		var acmeFound, stripeFound bool
		for _, c := range res.Candidates {
			if c.CompanyName == "Acme Inc" {
				acmeFound = true
				if c.LinkedInURL != "" {
					t.Errorf("expected plain-text mention to have empty URL, got %q", c.LinkedInURL)
				}
				if c.Method != types.ResolvedByCompanyMention || c.Confidence != 70 {
					t.Errorf("expected ResolvedByCompanyMention (70), got %s (%d)", c.Method, c.Confidence)
				}
			}
			if c.CompanyName == "Stripe Systems" {
				stripeFound = true
				if c.LinkedInURL != "" {
					t.Errorf("expected plain-text mention to have empty URL, got %q", c.LinkedInURL)
				}
				if c.Method != types.ResolvedByCompanyMention || c.Confidence != 70 {
					t.Errorf("expected ResolvedByCompanyMention (70), got %s (%d)", c.Method, c.Confidence)
				}
			}
		}

		if !acmeFound {
			t.Error("Acme Inc mention not extracted")
		}
		if !stripeFound {
			t.Error("Stripe Systems mention not extracted")
		}
	})

	t.Run("Level 6 — External Website Domain (Requires Search)", func(t *testing.T) {
		html := `
			<html>
				<body>
					Read more details on <a href="https://clerk.com/blog/design-migration">clerk.com</a> blog.
				</body>
			</html>
		`
		// Resolve should fallback to website domain ONLY when no higher confidence signal is found.
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) == 0 {
			t.Fatal("expected resolved candidates, got 0")
		}
		c := res.Candidates[0]
		if c.CompanyName != "clerk.com" {
			t.Errorf("expected company name to be clerk.com, got %q", c.CompanyName)
		}
		if c.LinkedInURL != "" {
			t.Errorf("expected empty URL, got %q", c.LinkedInURL)
		}
		if c.Method != types.ResolvedByWebsite || c.Confidence != 60 {
			t.Errorf("expected ResolvedByWebsite (60), got %s (%d)", c.Method, c.Confidence)
		}
	})

	t.Run("Level 7 — Nothing / Rejected", func(t *testing.T) {
		html := `
			<html>
				<body>
					Just a post without any company links, mentions, or domains.
				</body>
			</html>
		`
		res := Resolve("https://linkedin.com/posts/test", html)
		if len(res.Candidates) != 0 {
			t.Fatalf("expected 0 candidates, got %d", len(res.Candidates))
		}
		if res.RejectedReason == "" {
			t.Error("expected RejectedReason to be set")
		}
	})
}
