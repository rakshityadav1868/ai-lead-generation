package providerbridge_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providerbridge"
)

// TestBuildRegistryExcludesLegacyLinkedInProviders asserts that the Unipile
// migration removed every legacy LinkedIn/people source from the discovery
// registry — the cookie/li_at Voyager reader, the Apollo/Coresignal databases,
// AND the Apify LinkedIn scrapers (HarvestAPI, hiring-jobs, post-engagement).
// No matter the environment, none may be registered: discovery's LinkedIn
// sourcing goes through Unipile exclusively (which only registers when
// UNIPILE_DSN + UNIPILE_API_KEY are set).
func TestBuildRegistryExcludesLegacyLinkedInProviders(t *testing.T) {
	// Even with a signal store injected (which previously triggered the Voyager
	// reader), Voyager must never appear.
	providerbridge.SetSignalRepository(nil)
	// Set an Apify token so the (now-removed) scrapers would register if the code
	// still tried to.
	t.Setenv("APIFY_TOKEN", "test-token")

	reg := providerbridge.BuildRegistryFromEnv(nil)

	banned := map[string]struct{}{
		"voyager":        {},
		"apollo":         {},
		"coresignal":     {},
		"harvestapi":     {},
		"hiring-jobs":    {},
		"linkedin-posts": {},
	}
	for _, p := range reg.All() {
		if _, bad := banned[p.Name()]; bad {
			t.Errorf("legacy provider %q is still registered in the discovery path", p.Name())
		}
	}
}
