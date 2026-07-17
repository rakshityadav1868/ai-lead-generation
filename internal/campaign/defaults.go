package campaign

// DefaultConfig returns a CampaignConfig initialized with the minimal allowed defaults.
func DefaultConfig() CampaignConfig {
	return CampaignConfig{
		Goal: GoalFindNewCustomers,
		IdealCustomer: IdealCustomer{
			// Size = market labels only (SMB / Mid / Enterprise).
			CompanySizes: []CompanySize{CompanySizeSMB, CompanySizeMidMarket},
		},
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
