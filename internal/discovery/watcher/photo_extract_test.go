package watcher

import (
	"strings"
	"testing"
)

func TestExtractProfilePhotoURLFromVectorImage(t *testing.T) {
	m := map[string]any{
		"image": map[string]any{
			"attributes": []any{
				map[string]any{
					"detailData": map[string]any{
						"nonEntityProfilePicture": map[string]any{
							"vectorImage": map[string]any{
								"rootUrl": "https://media.licdn.com/dms/image/v2/C4E03AQ/profile-displayphoto-shrink_",
								"artifacts": []any{
									map[string]any{
										"width":                            float64(100),
										"height":                           float64(100),
										"fileIdentifyingUrlPathSegment":    "100_100/0/1?e=1",
									},
									map[string]any{
										"width":                            float64(200),
										"height":                           float64(200),
										"fileIdentifyingUrlPathSegment":    "200_200/0/1?e=1",
									},
								},
							},
						},
					},
				},
			},
		},
	}
	u := extractProfilePhotoURL(m)
	if u == "" {
		t.Fatal("expected photo URL")
	}
	if !strings.Contains(u, "media.licdn.com") {
		t.Fatalf("want linkedin media CDN, got %q", u)
	}
	if !strings.Contains(u, "200_200") {
		t.Fatalf("want largest artifact (200), got %q", u)
	}
}

func TestExtractProfilePhotoURLEmpty(t *testing.T) {
	if extractProfilePhotoURL(map[string]any{"name": "No Photo"}) != "" {
		t.Fatal("expected empty")
	}
}

// Dash people-search cards often ship rootUrl="" and a full https URL in the
// artifact segment - this is what production LinkedIn returns (hiring flood).
func TestExtractProfilePhotoURLAbsoluteArtifactSegment(t *testing.T) {
	full := "https://media.licdn.com/dms/image/v2/D5603AQEJtest/profile-displayphoto-scale_100_100/0/1?e=1"
	m := map[string]any{
		"image": map[string]any{
			"attributes": []any{
				map[string]any{
					"detailDataUnion": map[string]any{
						"nonEntityProfilePicture": map[string]any{
							"vectorImage": map[string]any{
								"rootUrl": "",
								"artifacts": []any{
									map[string]any{
										"width":                         float64(100),
										"height":                        float64(100),
										"fileIdentifyingUrlPathSegment": full,
									},
								},
							},
						},
					},
				},
			},
		},
	}
	u := extractProfilePhotoURL(m)
	if u != full {
		t.Fatalf("want absolute artifact URL, got %q", u)
	}
}
