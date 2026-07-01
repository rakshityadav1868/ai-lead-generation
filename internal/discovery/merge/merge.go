package merge

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type CandidateCompany struct {
	Name                string
	LinkedInURL         string
	Website             string
	About               string
	Description         string
	Industry            string
	EmployeeCount       string
	Followers           string
	Headquarters        string
	Location            string
	Founded             string
	CompanyType         string
	Specialities        []string
	WebsiteDomain       string
	ProfileCompleteness string

	Posts            []parser.PostEntity
	Evidences        []graph.Evidence
	Signals          []string
	DiscoverySources []string // "LinkedIn Company Search", "LinkedIn Post Search"
}

func Merge(companies []CandidateCompany) []CandidateCompany {
	var merged []CandidateCompany

	for _, c := range companies {
		foundIdx := -1
		for idx, m := range merged {
			if match(c, m) {
				foundIdx = idx
				break
			}
		}

		if foundIdx >= 0 {
			merged[foundIdx] = mergeTwo(merged[foundIdx], c)
		} else {
			if len(c.DiscoverySources) == 0 {
				c.DiscoverySources = []string{"LinkedIn Company Search"}
			}
			merged = append(merged, c)
		}
	}

	return merged
}

func match(a, b CandidateCompany) bool {
	if a.LinkedInURL != "" && b.LinkedInURL != "" {
		if cleanLink(a.LinkedInURL) == cleanLink(b.LinkedInURL) {
			return true
		}
	}

	if a.WebsiteDomain != "" && b.WebsiteDomain != "" {
		if a.WebsiteDomain == b.WebsiteDomain {
			return true
		}
	}

	nameA := strings.ToLower(strings.TrimSpace(a.Name))
	nameB := strings.ToLower(strings.TrimSpace(b.Name))
	if nameA != "" && nameA == nameB {
		return true
	}

	return false
}

func cleanLink(link string) string {
	link = strings.ToLower(strings.TrimSpace(link))
	link = strings.TrimPrefix(link, "http://")
	link = strings.TrimPrefix(link, "https://")
	link = strings.TrimPrefix(link, "www.")
	return strings.TrimSuffix(link, "/")
}

func mergeTwo(dest, src CandidateCompany) CandidateCompany {
	dest.Name = chooseRicher(dest.Name, src.Name)
	dest.LinkedInURL = chooseRicher(dest.LinkedInURL, src.LinkedInURL)
	dest.Website = chooseRicher(dest.Website, src.Website)
	dest.About = chooseRicher(dest.About, src.About)
	dest.Description = chooseRicher(dest.Description, src.Description)
	dest.Industry = chooseRicher(dest.Industry, src.Industry)
	dest.EmployeeCount = chooseRicher(dest.EmployeeCount, src.EmployeeCount)
	dest.Followers = chooseRicher(dest.Followers, src.Followers)
	dest.Headquarters = chooseRicher(dest.Headquarters, src.Headquarters)
	dest.Location = chooseRicher(dest.Location, src.Location)
	dest.Founded = chooseRicher(dest.Founded, src.Founded)
	dest.CompanyType = chooseRicher(dest.CompanyType, src.CompanyType)
	dest.WebsiteDomain = chooseRicher(dest.WebsiteDomain, src.WebsiteDomain)
	dest.ProfileCompleteness = chooseRicher(dest.ProfileCompleteness, src.ProfileCompleteness)

	for _, spec := range src.Specialities {
		if !contains(dest.Specialities, spec) {
			dest.Specialities = append(dest.Specialities, spec)
		}
	}

	for _, post := range src.Posts {
		postURL := strings.ToLower(strings.TrimSpace(post.URL))
		duplicate := false
		for _, existing := range dest.Posts {
			if strings.ToLower(strings.TrimSpace(existing.URL)) == postURL {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dest.Posts = append(dest.Posts, post)
		}
	}

	for _, ev := range src.Evidences {
		evURL := strings.ToLower(strings.TrimSpace(ev.PageURL))
		duplicate := false
		for _, existing := range dest.Evidences {
			if strings.ToLower(strings.TrimSpace(existing.PageURL)) == evURL {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dest.Evidences = append(dest.Evidences, ev)
		}
	}

	for _, sig := range src.Signals {
		if !contains(dest.Signals, sig) {
			dest.Signals = append(dest.Signals, sig)
		}
	}

	for _, srcName := range src.DiscoverySources {
		if !contains(dest.DiscoverySources, srcName) {
			dest.DiscoverySources = append(dest.DiscoverySources, srcName)
		}
	}

	return dest
}

func chooseRicher(a, b string) string {
	aClean := strings.ToLower(strings.TrimSpace(a))
	bClean := strings.ToLower(strings.TrimSpace(b))

	if aClean == "" || aClean == "unknown" {
		return b
	}
	if bClean == "" || bClean == "unknown" {
		return a
	}
	if len(b) > len(a) {
		return b
	}
	return a
}

func contains(arr []string, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	for _, item := range arr {
		if strings.ToLower(strings.TrimSpace(item)) == term {
			return true
		}
	}
	return false
}
