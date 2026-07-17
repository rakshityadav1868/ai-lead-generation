package classifier

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

func TestClassifyURL(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		wantKind types.PageKind
	}{
		// -----------------------------------------------------------------------
		// Company-like pages
		// -----------------------------------------------------------------------
		{
			name:     "bare company page",
			url:      "https://www.linkedin.com/company/acme",
			wantKind: types.PageKindCompany,
		},
		{
			name:     "company with trailing slash",
			url:      "https://www.linkedin.com/company/acme/",
			wantKind: types.PageKindCompany,
		},
		{
			name:     "company with trk query param",
			url:      "https://www.linkedin.com/company/acme?trk=miniCompany",
			wantKind: types.PageKindCompany,
		},
		{
			name:     "showcase page",
			url:      "https://www.linkedin.com/showcase/acme-enterprise",
			wantKind: types.PageKindShowcase,
		},
		{
			name:     "school page",
			url:      "https://www.linkedin.com/school/mit",
			wantKind: types.PageKindSchool,
		},
		// -----------------------------------------------------------------------
		// Company TABS - must NOT be classified as PageKindCompany
		// -----------------------------------------------------------------------
		{
			name:     "company posts tab - critical: must be Post not Company",
			url:      "https://www.linkedin.com/company/profit-cash-growth-podcast/posts",
			wantKind: types.PageKindPost,
		},
		{
			name:     "company jobs tab",
			url:      "https://www.linkedin.com/company/acme/jobs",
			wantKind: types.PageKindPost,
		},
		{
			name:     "company people tab",
			url:      "https://www.linkedin.com/company/acme/people",
			wantKind: types.PageKindPost,
		},
		{
			name:     "company about tab",
			url:      "https://www.linkedin.com/company/acme/about",
			wantKind: types.PageKindPost,
		},
		// -----------------------------------------------------------------------
		// Post / article pages
		// -----------------------------------------------------------------------
		{
			name:     "linkedin post activity URL",
			url:      "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192",
			wantKind: types.PageKindPost,
		},
		{
			name:     "linkedin pulse article",
			url:      "https://www.linkedin.com/pulse/why-we-switched-mem0-zep-acme",
			wantKind: types.PageKindArticle,
		},
		// -----------------------------------------------------------------------
		// Non-company pages
		// -----------------------------------------------------------------------
		{
			name:     "person profile",
			url:      "https://www.linkedin.com/in/john-doe",
			wantKind: types.PageKindPerson,
		},
		{
			name:     "event page",
			url:      "https://www.linkedin.com/events/techconf2026",
			wantKind: types.PageKindEvent,
		},
		{
			name:     "job posting",
			url:      "https://www.linkedin.com/jobs/view/1234567890",
			wantKind: types.PageKindJob,
		},
		{
			name:     "group page",
			url:      "https://www.linkedin.com/groups/4870214",
			wantKind: types.PageKindGroup,
		},
		{
			name:     "newsletter",
			url:      "https://www.linkedin.com/newsletters/ai-weekly-12345",
			wantKind: types.PageKindNewsletter,
		},
		{
			name:     "learning course",
			url:      "https://www.linkedin.com/learning/courses/go-programming",
			wantKind: types.PageKindLearning,
		},
		{
			name:     "unknown / homepage",
			url:      "https://www.linkedin.com/feed",
			wantKind: types.PageKindUnknown,
		},
		{
			name:     "empty URL",
			url:      "",
			wantKind: types.PageKindUnknown,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyURL(tc.url)
			if got != tc.wantKind {
				t.Errorf("ClassifyURL(%q) = %q; want %q", tc.url, got, tc.wantKind)
			}
		})
	}
}

func TestIsCompanyLike(t *testing.T) {
	companyLike := []types.PageKind{
		types.PageKindCompany,
		types.PageKindShowcase,
		types.PageKindSchool,
	}
	for _, k := range companyLike {
		if !IsCompanyLike(k) {
			t.Errorf("IsCompanyLike(%q) should be true", k)
		}
	}

	notCompanyLike := []types.PageKind{
		types.PageKindPost,
		types.PageKindArticle,
		types.PageKindPerson,
		types.PageKindEvent,
		types.PageKindJob,
		types.PageKindGroup,
		types.PageKindNewsletter,
		types.PageKindLearning,
		types.PageKindUnknown,
	}
	for _, k := range notCompanyLike {
		if IsCompanyLike(k) {
			t.Errorf("IsCompanyLike(%q) should be false", k)
		}
	}
}
