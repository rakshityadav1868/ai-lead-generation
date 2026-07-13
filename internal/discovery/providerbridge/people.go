package providerbridge

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// PeopleFallback is any people source used when the provider layer surfaced no
// people for a company — e.g. the existing HTTP team-page/website people engine.
// It matches the pipeline's PeopleDiscoverer shape.
type PeopleFallback interface {
	Run(ctx context.Context, inputs []people.CompanyInput) (*people.PeopleResult, error)
}

// People returns a PeopleDiscoverer backed by the provider-found people, falling
// back to `fallback` (the HTTP website/team-page engine) for any company the
// providers returned without people. This keeps the website as a real people
// source while preferring richer provider data — no LinkedIn account or browser
// is required for either path. AI Qualification downstream is unchanged.
func (b *Bridge) People(fallback PeopleFallback) *ProviderPeople {
	return &ProviderPeople{byCompany: b.peopleByCompany, fallback: fallback}
}

// ProviderPeople implements the pipeline's PeopleDiscoverer interface
// (Run(ctx, []people.CompanyInput) (*people.PeopleResult, error)) over data the
// provider layer already produced, with an optional fallback source.
type ProviderPeople struct {
	byCompany map[string][]people.Person
	fallback  PeopleFallback
}

// Run returns provider-found people per company (matched on CompanyInput.CompanyID
// == the stamped CandidateCompany.LinkedInURL). Companies with no provider people
// are delegated to the fallback in one batched call, so the website/team-page
// source still contributes.
func (pp *ProviderPeople) Run(ctx context.Context, inputs []people.CompanyInput) (*people.PeopleResult, error) {
	res := &people.PeopleResult{GeneratedAt: time.Now()}
	var needFallback []people.CompanyInput

	for _, in := range inputs {
		if ppl := pp.byCompany[in.CompanyID]; len(ppl) > 0 {
			res.Companies = append(res.Companies, people.CompanyPeople{
				CompanyID:    in.CompanyID,
				CompanyName:  in.CompanyName,
				Website:      in.Website,
				Status:       "ok",
				People:       ppl,
				SourcesTried: []string{"provider-layer"},
				DiscoveredAt: time.Now(),
			})
			continue
		}
		needFallback = append(needFallback, in)
	}

	if len(needFallback) > 0 && pp.fallback != nil {
		if fb, err := pp.fallback.Run(ctx, needFallback); err == nil && fb != nil {
			res.Companies = append(res.Companies, fb.Companies...)
		} else {
			// Fallback failed/absent — still emit no_people rows so the pipeline
			// sees a result for every requested company.
			for _, in := range needFallback {
				res.Companies = append(res.Companies, emptyCompanyPeople(in))
			}
		}
	} else {
		for _, in := range needFallback {
			res.Companies = append(res.Companies, emptyCompanyPeople(in))
		}
	}
	return res, nil
}

func emptyCompanyPeople(in people.CompanyInput) people.CompanyPeople {
	return people.CompanyPeople{
		CompanyID:    in.CompanyID,
		CompanyName:  in.CompanyName,
		Website:      in.Website,
		Status:       "no_people",
		SourcesTried: []string{"provider-layer"},
		DiscoveredAt: time.Now(),
	}
}

// toInternalPeople converts a canonical company's people into internal
// people.Person values, stamping the shared companyID and a synthetic evidence
// entry (the internal model's invariant is that every person is explainable back
// to a source).
func toInternalPeople(companyID string, c provider.Company) []people.Person {
	out := make([]people.Person, 0, len(c.People))
	now := time.Now()
	for _, cp := range c.People {
		src := "provider"
		if len(cp.Sources) > 0 {
			src = cp.Sources[0]
		}
		// Intent signals (job change, hiring, funding…) become the headline reason
		// when present — a real trigger beats generic ICP fit. Fall back to the ICP
		// match only when there is no intent signal to lead with.
		sigs := toPeopleSignals(cp.Signals)
		reason := "Matched ICP via " + src
		if lead := leadSignalLabel(cp.Signals); lead != "" {
			reason = lead
		}
		p := people.Person{
			ID:               personID(cp),
			CompanyID:        companyID,
			Name:             cp.FullName,
			Title:            cp.Title,
			LinkedIn:         cp.LinkedInURL,
			ReasonDiscovered: reason,
			Signals:          sigs,
			Sources:          cp.Sources,
			Confidence:       int(cp.Confidence * 100),
			Evidence: []people.PersonEvidence{{
				Source:        src,
				Type:          "Provider",
				URL:           cp.LinkedInURL,
				MatchedText:   cp.Title,
				Confidence:    int(cp.Confidence * 100),
				ParserVersion: "provider-bridge-v1",
				ExtractedAt:   now,
			}},
			CreatedAt: now,
			UpdatedAt: now,
			Enrichment: &people.PersonEnrichment{
				Headline:       cp.Headline,
				Role:           cp.Title,
				CurrentCompany: cp.CompanyName,
				LinkedInURL:    cp.LinkedInURL,
				Location:       cp.Location,
				Confidence:     int(cp.Confidence * 100),
			},
		}
		// Attach the best contact method (email/linkedin) so downstream contact
		// completeness scoring sees it.
		p.Contacts = contactMethods(cp)
		out = append(out, p)
	}
	return out
}

func contactMethods(cp provider.Person) []people.ContactMethod {
	var cms []people.ContactMethod
	if cp.Email != "" {
		status := people.ContactInferred
		if cp.EmailStatus == "verified" {
			status = people.ContactVerified
		}
		cms = append(cms, people.ContactMethod{
			Type:       people.ContactEmail,
			Value:      cp.Email,
			Status:     status,
			Confidence: int(cp.Confidence * 100),
			Sources:    cp.Sources,
		})
	}
	if cp.LinkedInURL != "" {
		cms = append(cms, people.ContactMethod{
			Type:       people.ContactLinkedIn,
			Value:      cp.LinkedInURL,
			Status:     people.ContactVerified,
			Confidence: int(cp.Confidence * 100),
			Sources:    cp.Sources,
		})
	}
	return cms
}

// toPeopleSignals maps canonical provider signals into the internal people.Signal
// shape, keeping only the intent-bearing kinds (a LinkedIn post is context, not a
// buying trigger, so it is not surfaced as a signal node).
func toPeopleSignals(sigs []provider.Signal) []people.Signal {
	out := make([]people.Signal, 0, len(sigs))
	for _, s := range sigs {
		kind, ok := peopleSignalKind(s.Kind)
		if !ok || s.Text == "" {
			continue
		}
		out = append(out, people.Signal{Kind: kind, Label: s.Text, Source: s.Source})
	}
	return out
}

// leadSignalLabel returns the label of the strongest intent signal to headline as
// the discovery reason, or "" when the person carries only ICP-fit context. Job
// change (a buyer just changed seats) outranks hiring, which outranks the rest.
func leadSignalLabel(sigs []provider.Signal) string {
	rank := func(k provider.SignalKind) int {
		switch k {
		case provider.SignalJobChange:
			return 3
		case provider.SignalHiring, provider.SignalFunding:
			return 2
		case provider.SignalBuying, provider.SignalExpansion:
			return 1
		default:
			return 0
		}
	}
	best, bestRank := "", 0
	for _, s := range sigs {
		if r := rank(s.Kind); r > bestRank && s.Text != "" {
			best, bestRank = s.Text, r
		}
	}
	return best
}

// peopleSignalKind maps a provider signal kind onto the internal vocabulary.
func peopleSignalKind(k provider.SignalKind) (people.SignalKind, bool) {
	switch k {
	case provider.SignalJobChange:
		return people.SignalJobChange, true
	case provider.SignalFunding:
		return people.SignalFunding, true
	case provider.SignalPost:
		return people.SignalPost, true
	case provider.SignalBuying:
		return people.SignalBuying, true
	case provider.SignalHiring:
		return people.SignalHiring, true
	case provider.SignalExpansion:
		return people.SignalExpansion, true
	case provider.SignalTechnology:
		return people.SignalTechnology, true
	case provider.SignalNews:
		return people.SignalNews, true
	default:
		return "", false
	}
}

var slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func personID(cp provider.Person) string {
	if cp.LinkedInURL != "" {
		return "provider://person/" + slug(cp.LinkedInURL)
	}
	if cp.Email != "" {
		return "provider://person/" + slug(cp.Email)
	}
	return "provider://person/" + slug(cp.FullName)
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugNonAlnum.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}
