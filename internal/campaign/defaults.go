package campaign

// DefaultConfig returns a CampaignConfig initialized with the minimal allowed defaults.
func DefaultConfig() CampaignConfig {
	return CampaignConfig{
		Goal: GoalFindNewCustomers,
		BuyingSignals: []BuyingSignal{
			SignalRecentlyRaisedFunding,
			SignalHiring,
		},
		CommunicationStyle: StyleProfessional,
		Metadata: Metadata{
			Name:    "Default Campaign",
			Version: "1.0.0",
		},
	}
}
