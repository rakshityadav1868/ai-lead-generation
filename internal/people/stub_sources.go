package people

import "context"

// This file holds Source implementations that are wired into the default
// priority list but not yet implemented, so the pipeline shape is complete and
// each can be filled in as a drop-in later.

// linkedInSource is the highest-priority source. A real implementation needs a
// new SearchTypePeople in internal/discovery/linkedin plus a people-profile
// parser driven through the browser/collector — the ONLY cooldown-exposed
// source. It is intentionally a stub in this commit (see the plan's risk note:
// land LinkedIn as a follow-up so the deterministic HTTP core ships green). The
// engine isolates it so the HTTP sources always run regardless of a cooldown.
type linkedInSource struct{}

func newLinkedInSource() Source { return &linkedInSource{} }

func (linkedInSource) Name() string { return SourceLinkedIn }

func (linkedInSource) Find(context.Context, CompanyInput, []string) ([]Person, error) {
	// TODO(people): add SearchTypePeople + profile parser; return discovered
	// LinkedIn people here. Returning nil keeps the stage fully functional on
	// the HTTP sources alone.
	return nil, nil
}

// githubSource would surface engineering decision makers from a company's GitHub
// org (public members, top contributors). Stub for now.
type githubSource struct{}

func newGitHubSource() Source                                                       { return &githubSource{} }
func (githubSource) Name() string                                                   { return SourceGitHub }
func (githubSource) Find(context.Context, CompanyInput, []string) ([]Person, error) { return nil, nil }

// blogAuthorSource would surface authors of the company engineering/product blog.
type blogAuthorSource struct{}

func newBlogAuthorSource() Source     { return &blogAuthorSource{} }
func (blogAuthorSource) Name() string { return SourceBlog }
func (blogAuthorSource) Find(context.Context, CompanyInput, []string) ([]Person, error) {
	return nil, nil
}

// conferenceSource would surface people who spoke at conferences on behalf of
// the company.
type conferenceSource struct{}

func newConferenceSource() Source     { return &conferenceSource{} }
func (conferenceSource) Name() string { return SourceConference }
func (conferenceSource) Find(context.Context, CompanyInput, []string) ([]Person, error) {
	return nil, nil
}

// crunchbaseSource would surface founders/executives from a Crunchbase profile.
type crunchbaseSource struct{}

func newCrunchbaseSource() Source     { return &crunchbaseSource{} }
func (crunchbaseSource) Name() string { return SourceCrunchbase }
func (crunchbaseSource) Find(context.Context, CompanyInput, []string) ([]Person, error) {
	return nil, nil
}
