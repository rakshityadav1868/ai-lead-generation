package incremental

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

// GenerateFingerprint generates a SHA256 hash representing the current contents
// of a CandidateCompany to detect updates dynamically.
func GenerateFingerprint(c merge.CandidateCompany) string {
	var sb strings.Builder
	sb.WriteString(c.Website)
	sb.WriteString("|")
	sb.WriteString(c.LinkedInURL)
	sb.WriteString("|")
	sb.WriteString(c.Name)
	sb.WriteString("|")
	sb.WriteString(c.Industry)
	sb.WriteString("|")
	sb.WriteString(c.EmployeeCount)
	sb.WriteString("|")

	// Include sorted signals
	signals := make([]string, len(c.Signals))
	copy(signals, c.Signals)
	sortStrings(signals)
	sb.WriteString(strings.Join(signals, ","))
	sb.WriteString("|")

	// Include sorted specialties
	specialties := make([]string, len(c.Specialities))
	copy(specialties, c.Specialities)
	sortStrings(specialties)
	sb.WriteString(strings.Join(specialties, ","))
	sb.WriteString("|")

	// Include recent posts text (sorted post URLs + content snippets)
	posts := make([]string, len(c.Posts))
	for i, p := range c.Posts {
		posts[i] = p.URL + ":" + p.PostText
	}
	sortStrings(posts)
	sb.WriteString(strings.Join(posts, ","))

	hash := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(hash[:])
}

func sortStrings(arr []string) {
	for i := 0; i < len(arr); i++ {
		for j := i + 1; j < len(arr); j++ {
			if arr[i] > arr[j] {
				arr[i], arr[j] = arr[j], arr[i]
			}
		}
	}
}
