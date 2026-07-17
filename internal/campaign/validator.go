package campaign

import (
	"errors"
	"fmt"
	"strings"
)

// Validate normalizes and checks the campaign configuration for consistency, limits, and completeness.
// Lead-ready / Clay-ready ICP requires non-empty buyer titles, industries, concrete regions
// (not Global-only), company size or employee band, and a job-change window (default 150).
func (c *CampaignConfig) Validate() error {
	// First, normalize inputs (trim space, deduplicate, normalize capitalization)
	c.Normalize()

	// 1. Goal validation
	if c.Goal == "" {
		return errors.New("goal is required")
	}
	switch c.Goal {
	case GoalFindNewCustomers, GoalBookDemos, GoalSellProduct, GoalFindAgencies, GoalFindPartners:
		// Valid options
	default:
		if !strings.HasPrefix(string(c.Goal), "Other:") && c.Goal != GoalOther {
			return fmt.Errorf("invalid goal: %q", c.Goal)
		}
		trimmed := strings.TrimSpace(strings.TrimPrefix(string(c.Goal), "Other:"))
		if trimmed == "" {
			return errors.New("custom goal description cannot be empty")
		}
	}

	// 2. Ideal Customer - required for Clay / lead export
	if len(c.IdealCustomer.Industries) == 0 {
		return errors.New("ideal customer: at least one industry is required")
	}
	if len(c.IdealCustomer.Industries) > 10 {
		return fmt.Errorf("number of target industries exceeds limit of 10 (got %d)", len(c.IdealCustomer.Industries))
	}
	for _, ind := range c.IdealCustomer.Industries {
		if strings.TrimSpace(ind) == "" {
			return errors.New("ideal customer industry list cannot contain empty values")
		}
	}

	if len(c.IdealCustomer.Countries) == 0 {
		return errors.New("ideal customer: at least one concrete region/country is required (not empty)")
	}
	if len(c.IdealCustomer.Countries) > 20 {
		return fmt.Errorf("number of target countries exceeds limit of 20 (got %d)", len(c.IdealCustomer.Countries))
	}
	for _, country := range c.IdealCustomer.Countries {
		if strings.TrimSpace(country) == "" {
			return errors.New("ideal customer country list cannot contain empty values")
		}
	}
	if onlyVagueRegions(c.IdealCustomer.Countries) {
		return errors.New("ideal customer: regions must be concrete countries (e.g. United States), not only Global/Worldwide")
	}

	for _, size := range c.IdealCustomer.CompanySizes {
		if err := validateCompanySize(size); err != nil {
			return fmt.Errorf("ideal customer: %w", err)
		}
	}
	if err := validateEmployeeBand(c.IdealCustomer.EmployeeMin, c.IdealCustomer.EmployeeMax); err != nil {
		return fmt.Errorf("ideal customer: %w", err)
	}
	if len(c.IdealCustomer.CompanySizes) == 0 && c.IdealCustomer.EmployeeMin == 0 && c.IdealCustomer.EmployeeMax == 0 {
		return errors.New("ideal customer: company size labels or employee_min/employee_max band is required")
	}

	// 3. Decision Maker Roles (buyer titles) - required for job-change people search
	if len(c.DecisionMakerRoles) == 0 {
		return errors.New("at least one decision maker / buyer job title is required")
	}
	if len(c.DecisionMakerRoles) > 10 {
		return fmt.Errorf("number of decision maker roles exceeds limit of 10 (got %d)", len(c.DecisionMakerRoles))
	}
	for _, role := range c.DecisionMakerRoles {
		if strings.TrimSpace(role) == "" {
			return errors.New("decision maker roles list cannot contain empty values")
		}
	}

	// 4. Buying Signals validation & limits
	if len(c.BuyingSignals) > 10 {
		return fmt.Errorf("number of buying signals exceeds limit of 10 (got %d)", len(c.BuyingSignals))
	}
	for _, sig := range c.BuyingSignals {
		if err := validateBuyingSignal(sig); err != nil {
			return err
		}
	}

	// 5. Exclusions validation
	for _, cmp := range c.Exclusions.Competitors {
		if strings.TrimSpace(cmp) == "" {
			return errors.New("excluded competitors list cannot contain empty values")
		}
	}
	for _, cust := range c.Exclusions.ExistingCustomers {
		if strings.TrimSpace(cust) == "" {
			return errors.New("excluded existing customers list cannot contain empty values")
		}
	}
	for _, comp := range c.Exclusions.Companies {
		if strings.TrimSpace(comp) == "" {
			return errors.New("excluded companies list cannot contain empty values")
		}
	}
	for _, ind := range c.Exclusions.Industries {
		if strings.TrimSpace(ind) == "" {
			return errors.New("excluded industries list cannot contain empty values")
		}
	}
	for _, country := range c.Exclusions.Countries {
		if strings.TrimSpace(country) == "" {
			return errors.New("excluded countries list cannot contain empty values")
		}
	}
	for _, size := range c.Exclusions.CompanySizes {
		if err := validateCompanySize(size); err != nil {
			return fmt.Errorf("exclusions: %w", err)
		}
	}
	for _, tech := range c.Exclusions.Technologies {
		if strings.TrimSpace(tech) == "" {
			return errors.New("excluded technologies list cannot contain empty values")
		}
	}
	for _, kw := range c.Exclusions.Keywords {
		if strings.TrimSpace(kw) == "" {
			return errors.New("excluded keywords list cannot contain empty values")
		}
	}

	// 6. Communication Style validation
	if c.CommunicationStyle == "" {
		return errors.New("communication style is required")
	}
	switch c.CommunicationStyle {
	case StyleProfessional, StyleFriendly, StyleConsultative, StylePersonalized, StyleDirect, StyleAggressive, StyleRelationshipFirst:
		// Valid options
	default:
		return fmt.Errorf("invalid communication style: %q", c.CommunicationStyle)
	}

	// 7. Reference Companies validation & limits
	if len(c.ReferenceCompanies) > 20 {
		return fmt.Errorf("number of reference companies exceeds limit of 20 (got %d)", len(c.ReferenceCompanies))
	}
	for _, ref := range c.ReferenceCompanies {
		if strings.TrimSpace(ref) == "" {
			return errors.New("reference companies list cannot contain empty values")
		}
	}

	// 8. Job-change window
	if c.JobChangeMaxDays < 1 || c.JobChangeMaxDays > 365 {
		return fmt.Errorf("job_change_max_days must be between 1 and 365 (got %d)", c.JobChangeMaxDays)
	}

	return nil
}

// ValidateForClay is an alias that makes intent explicit: same rules as Validate
// after Normalize (required ICP for Clay export).
func (c *CampaignConfig) ValidateForClay() error {
	return c.Validate()
}

func validateCompanySize(size CompanySize) error {
	switch size {
	case CompanySizeStartup, CompanySizeSMB, CompanySizeMidMarket, CompanySizeEnterprise:
		return nil
	default:
		return fmt.Errorf("invalid company size: %q", size)
	}
}

func validateBuyingSignal(sig BuyingSignal) error {
	switch sig {
	case SignalJobChange, SignalRecentlyRaisedFunding, SignalHiring, SignalICPMatch, SignalProductLaunch, SignalGrowingEngTeam,
		SignalGrowingSalesTeam, SignalHiringSDRs, SignalHiringCS, SignalAIAdoption,
		SignalLookingForAutomation, SignalActiveOnLinkedIn, SignalNewExecutiveHired,
		SignalRecentExpansion, SignalTechnologyMigration, SignalCompetitorEngagement:
		return nil
	default:
		return fmt.Errorf("invalid buying signal: %q", sig)
	}
}

func validateEmployeeBand(min, max int) error {
	if min < 0 || max < 0 {
		return errors.New("employee_min and employee_max cannot be negative")
	}
	if min > 0 && max > 0 && min > max {
		return fmt.Errorf("employee_min (%d) cannot exceed employee_max (%d)", min, max)
	}
	return nil
}

// onlyVagueRegions is true when every region is Global/Worldwide/Anywhere (or empty).
func onlyVagueRegions(countries []string) bool {
	if len(countries) == 0 {
		return true
	}
	for _, c := range countries {
		if !isVagueRegion(c) {
			return false
		}
	}
	return true
}

func isVagueRegion(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "global", "worldwide", "anywhere", "all", "world", "international":
		return true
	default:
		return false
	}
}
