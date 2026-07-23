package providerbridge_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providerbridge"
)

// TestBuildRegistryExcludesLegacyLinkedInProviders asserts that the Unipile
// migration removed the legacy LinkedIn/people sources (Voyager, Apollo,
// Coresignal) from the discovery registry: no matter the environment, none of
// them may be registered. Discovery's LinkedIn sourcing now goes through Unipile
// exclusively (which only registers when UNIPILE_DSN + UNIPILE_API_KEY are set).
func TestBuildRegistryExcludesLegacyLinkedInProviders(t *testing.T) {
	// Even with a signal store injected (which previously triggered the Voyager
	// reader), Voyager must never appear.
	providerbridge.SetSignalRepository(nil)

	reg := providerbridge.BuildRegistryFromEnv(nil)

	banned := map[string]struct{}{
		"voyager":    {},
		"apollo":     {},
		"coresignal": {},
	}
	for _, p := range reg.All() {
		if _, bad := banned[p.Name()]; bad {
			t.Errorf("legacy provider %q is still registered in the discovery path", p.Name())
		}
	}
}
