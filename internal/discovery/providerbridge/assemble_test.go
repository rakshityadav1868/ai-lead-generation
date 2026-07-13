package providerbridge_test

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providerbridge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestBuildRegistryRegistersVoyagerWhenStoreSet(t *testing.T) {
	mem := signalstore.NewMemory()
	ctx := context.Background()
	_, _ = mem.InsertSignal(ctx, signalstore.Signal{
		CampaignID: "c1", SignalKind: signalstore.KindCompetitorEngagement,
		PersonLinkedInURL: "https://linkedin.com/in/a", PersonName: "A",
		ICPMatch: true,
	})

	providerbridge.SetSignalRepository(mem)
	t.Cleanup(func() { providerbridge.SetSignalRepository(nil) })

	// Avoid pulling every env-keyed provider: only assert voyager is present.
	reg := provider.NewRegistry()
	// Re-use the same wiring path: call BuildRegistryFromEnv which registers voyager.
	// Env may add more providers; we only care that voyager appears.
	reg = providerbridge.BuildRegistryFromEnv(nil)

	found := false
	for _, p := range reg.Providers(provider.FindLinkedInSignals) {
		if p.Name() == "voyager" {
			found = true
			res, err := p.Fetch(ctx, provider.FetchRequest{
				Capability: provider.FindLinkedInSignals,
				ICP:        provider.ICP{},
			})
			if err != nil {
				t.Fatal(err)
			}
			// Without campaign filter, store returns the seeded match.
			if len(res.People) < 1 {
				t.Fatalf("voyager reader returned no people: %+v", res)
			}
			break
		}
	}
	if !found {
		t.Fatal("expected voyager provider registered when signal store is set")
	}
}
