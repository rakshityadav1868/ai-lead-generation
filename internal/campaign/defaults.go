package campaign

// DefaultConfig returns a CampaignConfig initialized with lead-ready ICP defaults
// suitable for Clay export (titles, industries, concrete geo, size band, 150d window).
func DefaultConfig() CampaignConfig {
	return CampaignConfig{
		Goal: GoalFindNewCustomers,
		IdealCustomer: IdealCustomer{
			Industries:   []string{"SaaS", "Developer Tools", "Ai Infrastructure"},
			Countries:    []string{"United States", "United Kingdom", "Canada"},
			CompanySizes: []CompanySize{CompanySizeSMB, CompanySizeMidMarket},
			EmployeeMin:  20,
			EmployeeMax:  500,
		},
		DecisionMakerRoles: []string{"CTO", "VP Engineering", "Engineering Manager", "Founder"},
		BuyingSignals: []BuyingSignal{
			SignalJobChange,
			SignalHiring,
			SignalCompetitorEngagement,
		},
		JobChangeMaxDays:   DefaultJobChangeMaxDays,
		CommunicationStyle: StyleProfessional,
		Metadata: Metadata{
			Name:    "Default Campaign",
			Version: "1.0.0",
		},
	}
}
