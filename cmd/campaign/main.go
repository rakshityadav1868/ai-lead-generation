package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// ANSI color escape codes for high quality CLI presentation
const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorBlue   = "\033[34m"
	colorDim    = "\033[2m"
)

func main() {
	var (
		profilePath    = flag.String("profile", "", "Path to business-profile.json (optional, used for UI suggestions)")
		outputPath     = flag.String("output", "campaign-config.json", "Path to save CampaignConfig output")
		nonInteractive = flag.Bool("non-interactive", false, "Use minimal defaults and skip interactive prompts")
		campaignName   = flag.String("name", "Outreach Campaign", "Name of the campaign for metadata")
	)
	flag.Parse()

	// Load default config
	cfg := campaign.DefaultConfig()
	cfg.Metadata.Name = *campaignName

	// Load profile if provided, for suggestions
	var profile *business.BusinessProfile
	if *profilePath != "" {
		prof, err := loadBusinessProfile(*profilePath)
		if err != nil {
			fmt.Printf("%sWarning: could not load BusinessProfile from %s: %v%s\n\n", colorYellow, *profilePath, err, colorReset)
		} else {
			profile = prof
			fmt.Printf("%sLoaded BusinessProfile for %s. Suggestions will be shown during onboarding.%s\n\n", colorGreen, profile.Name, colorReset)
		}
	}

	if *nonInteractive {
		fmt.Printf("Running in non-interactive mode. Generating config with minimal defaults...\n")
		if err := campaign.SaveToFile(&cfg, *outputPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving campaign config: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Saved default campaign config to %s\n", *outputPath)
		persistCampaign(&cfg)
		return
	}

	reader := bufio.NewReader(os.Stdin)

	printHeader()

	// --- Question 1: Goal ---
	cfg.Goal = askGoal(reader)

	// --- Question 2: Ideal Customer & Search Filters ---
	cfg.IdealCustomer, cfg.SearchFilters = askIdealCustomer(reader, profile)

	// --- Question 3: Decision Maker Roles ---
	cfg.DecisionMakerRoles = askDecisionMakers(reader, profile)

	// --- Question 4: Buying Signals ---
	cfg.BuyingSignals = askBuyingSignals(reader)

	// --- Question 5: Exclusions ---
	cfg.Exclusions = askExclusions(reader)

	// --- Question 6: Communication Style, References & Custom Instructions ---
	cfg.CommunicationStyle, cfg.ReferenceCompanies, cfg.CustomInstructions = askCommunicationReferencesAndInstructions(reader)

	// --- Validate & Save ---
	fmt.Printf("\n%s──────────────────────────────────────────────────────%s\n", colorDim, colorReset)
	fmt.Printf("%sValidating and saving configuration...%s\n", colorCyan, colorReset)

	if err := campaign.SaveToFile(&cfg, *outputPath); err != nil {
		fmt.Fprintf(os.Stderr, "%sError saving campaign config: %v%s\n", colorYellow, err, colorReset)
		os.Exit(1)
	}

	persistCampaign(&cfg)
	printSummary(&cfg, *outputPath)
}

// persistCampaign writes the campaign into PostgreSQL (the single source of
// truth); the JSON file remains a debug/export artifact.
func persistCampaign(cfg *campaign.CampaignConfig) {
	store.LoadDotEnv(".env")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	attempted, err := store.WithStore(ctx, func(st *store.Store) error {
		profileID, err := st.LatestBusinessProfileID(ctx)
		if err != nil {
			return err
		}
		id, err := st.UpsertCampaign(ctx, cfg, profileID)
		if err != nil {
			return err
		}
		fmt.Printf("%sCampaign persisted to database (%s)%s\n", colorDim, id, colorReset)
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%swarning: failed to persist campaign to database: %v%s\n", colorYellow, err, colorReset)
	} else if !attempted {
		fmt.Printf("%sDATABASE_URL not set - campaign saved to JSON only%s\n", colorDim, colorReset)
	}
}

func printHeader() {
	fmt.Printf("%s%s──────────────────────────────────────────────────────%s\n", colorBold, colorCyan, colorReset)
	fmt.Printf("%s%s  Campaign Onboarding Flow%s\n", colorBold, colorCyan, colorReset)
	fmt.Printf("%s  Configure your outreach goals, target list, and strategy.%s\n", colorDim, colorReset)
	fmt.Printf("%s%s──────────────────────────────────────────────────────%s\n\n", colorBold, colorCyan, colorReset)
}

func loadBusinessProfile(path string) (*business.BusinessProfile, error) {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var profile business.BusinessProfile
	if err := json.Unmarshal(bytes, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

func askGoal(reader *bufio.Reader) campaign.Goal {
	fmt.Printf("%s[Question 1/6] - Goal%s\n", colorBold, colorReset)
	fmt.Printf("What are you trying to achieve?\n\n")

	options := []campaign.Goal{
		campaign.GoalFindNewCustomers,
		campaign.GoalBookDemos,
		campaign.GoalSellProduct,
		campaign.GoalFindAgencies,
		campaign.GoalFindPartners,
		campaign.GoalOther,
	}

	for i, opt := range options {
		suffix := ""
		if opt == campaign.GoalFindNewCustomers {
			suffix = " (Default)"
		}
		fmt.Printf("  [%d] %s%s\n", i+1, campaign.GoalLabels[opt], suffix)
	}

	fmt.Printf("\nSelect goal [1-6, default: 1]: ")
	choiceStr := readLine(reader)
	if choiceStr == "" {
		return campaign.GoalFindNewCustomers
	}

	idx, err := strconv.Atoi(choiceStr)
	if err != nil || idx < 1 || idx > 6 {
		fmt.Printf("%sInvalid choice, using default: Find new customers%s\n\n", colorYellow, colorReset)
		return campaign.GoalFindNewCustomers
	}

	selected := options[idx-1]
	if selected == campaign.GoalOther {
		fmt.Printf("Enter custom goal description: ")
		customGoal := readLine(reader)
		if customGoal == "" {
			fmt.Printf("%sCustom goal cannot be empty. Reverting to default: Find new customers%s\n\n", colorYellow, colorReset)
			return campaign.GoalFindNewCustomers
		}
		return campaign.Goal("Other: " + customGoal)
	}

	fmt.Printf("%sSelected Goal: %s%s\n\n", colorGreen, campaign.GoalLabels[selected], colorReset)
	return selected
}

func askIdealCustomer(reader *bufio.Reader, profile *business.BusinessProfile) (campaign.IdealCustomer, campaign.SearchFilters) {
	fmt.Printf("%s[Question 2/6] - Ideal Customer & Search Filters%s\n", colorBold, colorReset)
	fmt.Printf("Who is your ideal customer?\n\n")

	var ic campaign.IdealCustomer
	var sf campaign.SearchFilters

	// 1. Industries
	if profile != nil && len(profile.TargetIndustries) > 0 {
		fmt.Printf("  %sSuggestions from BusinessProfile: %s%s\n", colorDim, strings.Join(profile.TargetIndustries, ", "), colorReset)
	}
	commonIndustries := []string{"SaaS", "FinTech", "Healthcare", "Ecommerce", "Manufacturing", "Education"}
	fmt.Printf("  Select Target Industries:\n")
	for i, ind := range commonIndustries {
		fmt.Printf("    [%d] %s\n", i+1, ind)
	}
	fmt.Printf("    [7] Custom Industry\n")
	fmt.Printf("  Select industries [comma-separated numbers 1-7, or enter custom names directly]: ")
	indInput := readLine(reader)
	
	if indInput != "" {
		parts := strings.Split(indInput, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if idx, err := strconv.Atoi(part); err == nil && idx >= 1 && idx <= 7 {
				if idx == 7 {
					fmt.Printf("  Enter custom industry name: ")
					customInd := readLine(reader)
					if customInd != "" {
						ic.Industries = append(ic.Industries, customInd)
					}
				} else {
					ic.Industries = append(ic.Industries, commonIndustries[idx-1])
				}
			} else {
				ic.Industries = append(ic.Industries, part)
			}
		}
	}

	// 2. Countries
	fmt.Printf("\n  Enter Target Countries / Regions (comma-separated, e.g. USA, UK, Canada, or press Enter for Global): ")
	countryInput := readLine(reader)
	if countryInput != "" {
		parts := strings.Split(countryInput, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part != "" {
				ic.Countries = append(ic.Countries, part)
			}
		}
	} else {
		ic.Countries = []string{"Global"}
	}

	// 3. Company Sizes
	if profile != nil && len(profile.TargetCompanySizes) > 0 {
		fmt.Printf("\n  %sSuggestions from BusinessProfile: %s%s\n", colorDim, strings.Join(profile.TargetCompanySizes, ", "), colorReset)
	}
	sizes := []campaign.CompanySize{
		campaign.CompanySizeStartup,
		campaign.CompanySizeSMB,
		campaign.CompanySizeMidMarket,
		campaign.CompanySizeEnterprise,
	}
	fmt.Printf("  Select Target Company Sizes:\n")
	for i, sz := range sizes {
		fmt.Printf("    [%d] %s\n", i+1, sz)
	}
	fmt.Printf("  Select company sizes [comma-separated numbers 1-4, or press Enter for all]: ")
	szInput := readLine(reader)
	if szInput != "" {
		parts := strings.Split(szInput, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if idx, err := strconv.Atoi(part); err == nil && idx >= 1 && idx <= 4 {
				ic.CompanySizes = append(ic.CompanySizes, sizes[idx-1])
			}
		}
	}
	if len(ic.CompanySizes) == 0 {
		ic.CompanySizes = sizes
	}

	// 4. Optional Search Filters
	fmt.Printf("\n  Enter Target Revenue Range (optional, e.g. $1M-$10M, or press Enter to skip): ")
	sf.RevenueRange = readLine(reader)

	fmt.Printf("  Enter Target Funding Stage (optional, e.g. Series A, Seed, or press Enter to skip): ")
	sf.FundingStage = readLine(reader)

	fmt.Printf("  Enter Target Employee Count Range (optional, e.g. 10-50, 100-500, or press Enter to skip): ")
	sf.EmployeeCount = readLine(reader)

	fmt.Printf("\n%sTarget Customer configuration completed.%s\n\n", colorGreen, colorReset)
	return ic, sf
}

func askDecisionMakers(reader *bufio.Reader, profile *business.BusinessProfile) []string {
	fmt.Printf("%s[Question 3/6] - Decision Makers%s\n", colorBold, colorReset)
	fmt.Printf("Who should we contact?\n\n")

	if profile != nil && len(profile.BuyerPersonas) > 0 {
		var titles []string
		for _, p := range profile.BuyerPersonas {
			titles = append(titles, p.Title)
		}
		fmt.Printf("  %sSuggestions from BusinessProfile buyer personas: %s%s\n", colorDim, strings.Join(titles, ", "), colorReset)
	}

	roles := []string{
		"Founder",
		"CEO",
		"CTO",
		"COO",
		"VP Engineering",
		"Engineering Manager",
		"Product Manager",
		"Head of Marketing",
		"Head of Sales",
		"Operations",
		"HR",
		"Finance",
	}

	fmt.Printf("  Select Target Roles:\n")
	for i, r := range roles {
		fmt.Printf("    [%2d] %s\n", i+1, r)
	}
	fmt.Printf("    [13] Custom Role\n")

	fmt.Printf("  Select roles [comma-separated numbers 1-13, or enter custom roles directly]: ")
	rolesInput := readLine(reader)

	var selectedRoles []string
	if rolesInput != "" {
		parts := strings.Split(rolesInput, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if idx, err := strconv.Atoi(part); err == nil && idx >= 1 && idx <= 13 {
				if idx == 13 {
					fmt.Printf("  Enter custom role name: ")
					customRole := readLine(reader)
					if customRole != "" {
						selectedRoles = append(selectedRoles, customRole)
					}
				} else {
					selectedRoles = append(selectedRoles, roles[idx-1])
				}
			} else {
				selectedRoles = append(selectedRoles, part)
			}
		}
	}

	if len(selectedRoles) == 0 {
		selectedRoles = []string{"CEO", "Founder", "CTO"}
		fmt.Printf("%sNo roles selected. Using defaults: CEO, Founder, CTO%s\n", colorYellow, colorReset)
	}

	fmt.Printf("%sSelected Roles: %s%s\n\n", colorGreen, strings.Join(selectedRoles, ", "), colorReset)
	return selectedRoles
}

func askBuyingSignals(reader *bufio.Reader) []campaign.BuyingSignal {
	fmt.Printf("%s[Question 4/6] - Buying Signals%s\n", colorBold, colorReset)
	fmt.Printf("What signals should we prioritize?\n\n")
	fmt.Printf("  %sAutomatically pre-selected:%s\n", colorGreen, colorReset)
	fmt.Printf("    [✓] Recently raised funding\n")
	fmt.Printf("    [✓] Hiring\n\n")

	signals := []campaign.BuyingSignal{
		campaign.SignalProductLaunch,
		campaign.SignalGrowingEngTeam,
		campaign.SignalGrowingSalesTeam,
		campaign.SignalHiringSDRs,
		campaign.SignalHiringCS,
		campaign.SignalAIAdoption,
		campaign.SignalLookingForAutomation,
		campaign.SignalActiveOnLinkedIn,
		campaign.SignalNewExecutiveHired,
		campaign.SignalRecentExpansion,
		campaign.SignalTechnologyMigration,
	}

	fmt.Printf("  Select additional signals to prioritize:\n")
	for i, sig := range signals {
		fmt.Printf("    [%2d] %s\n", i+1, campaign.BuyingSignalLabels[sig])
	}

	fmt.Printf("  Select additional signals [comma-separated numbers 1-11, or press Enter to skip]: ")
	sigInput := readLine(reader)

	selected := []campaign.BuyingSignal{
		campaign.SignalRecentlyRaisedFunding,
		campaign.SignalHiring,
	}

	if sigInput != "" {
		parts := strings.Split(sigInput, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if idx, err := strconv.Atoi(part); err == nil && idx >= 1 && idx <= 11 {
				selected = append(selected, signals[idx-1])
			}
		}
	}

	fmt.Printf("%sSelected Buying Signals:%s\n", colorGreen, colorReset)
	for _, sig := range selected {
		fmt.Printf("    • %s\n", campaign.BuyingSignalLabels[sig])
	}
	fmt.Println()

	return selected
}

func askExclusions(reader *bufio.Reader) campaign.Exclusions {
	fmt.Printf("%s[Question 5/6] - Exclusions%s\n", colorBold, colorReset)
	fmt.Printf("What should we exclude? (Press Enter to skip any category)\n\n")

	var ex campaign.Exclusions

	fmt.Printf("  Exclude Competitors (domains comma-separated, e.g. competitor.com): ")
	ex.Competitors = readSliceLine(reader)

	fmt.Printf("  Exclude Existing Customers (domains comma-separated): ")
	ex.ExistingCustomers = readSliceLine(reader)

	fmt.Printf("  Exclude Specific Companies (names comma-separated): ")
	ex.Companies = readSliceLine(reader)

	fmt.Printf("  Exclude Industries (comma-separated): ")
	ex.Industries = readSliceLine(reader)

	fmt.Printf("  Exclude Countries (comma-separated): ")
	ex.Countries = readSliceLine(reader)

	sizes := []campaign.CompanySize{
		campaign.CompanySizeStartup,
		campaign.CompanySizeSMB,
		campaign.CompanySizeMidMarket,
		campaign.CompanySizeEnterprise,
	}
	fmt.Printf("  Exclude Company Sizes:\n")
	for i, sz := range sizes {
		fmt.Printf("    [%d] %s\n", i+1, sz)
	}
	fmt.Printf("  Select sizes to exclude [comma-separated numbers 1-4, or press Enter to skip]: ")
	szInput := readLine(reader)
	if szInput != "" {
		parts := strings.Split(szInput, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if idx, err := strconv.Atoi(part); err == nil && idx >= 1 && idx <= 4 {
				ex.CompanySizes = append(ex.CompanySizes, sizes[idx-1])
			}
		}
	}

	fmt.Printf("  Exclude Technologies (comma-separated, e.g. WordPress, PHP): ")
	ex.Technologies = readSliceLine(reader)

	fmt.Printf("  Exclude Keywords (comma-separated, e.g. agency, consulting): ")
	ex.Keywords = readSliceLine(reader)

	fmt.Printf("\n%sExclusions configured.%s\n\n", colorGreen, colorReset)
	return ex
}

func askCommunicationReferencesAndInstructions(reader *bufio.Reader) (campaign.CommunicationStyle, []string, string) {
	fmt.Printf("%s[Question 6/6] - Communication Style & Additional Strategy%s\n", colorBold, colorReset)
	fmt.Printf("How should your outreach feel?\n\n")

	styles := []campaign.CommunicationStyle{
		campaign.StyleProfessional,
		campaign.StyleFriendly,
		campaign.StyleConsultative,
		campaign.StylePersonalized,
		campaign.StyleDirect,
		campaign.StyleAggressive,
		campaign.StyleRelationshipFirst,
	}

	for i, st := range styles {
		suffix := ""
		if st == campaign.StyleProfessional {
			suffix = " (Default)"
		}
		fmt.Printf("  [%d] %s%s\n", i+1, campaign.CommunicationStyleLabels[st], suffix)
	}

	fmt.Printf("\nSelect communication style [1-7, default: 1]: ")
	styleStr := readLine(reader)
	selectedStyle := campaign.StyleProfessional
	if styleStr != "" {
		if idx, err := strconv.Atoi(styleStr); err == nil && idx >= 1 && idx <= 7 {
			selectedStyle = styles[idx-1]
		} else {
			fmt.Printf("%sInvalid choice, using default: Professional%s\n", colorYellow, colorReset)
		}
	}

	fmt.Printf("\n  Enter Reference Ideal Companies (optional, comma-separated, e.g. Stripe, Linear, Rippling): ")
	refInput := readSliceLine(reader)

	fmt.Printf("  Enter Custom Instructions / Campaign Prompts (optional, e.g. 'Only founder-led startups'): ")
	customInstructions := readLine(reader)

	fmt.Printf("\n%sCommunication, References & Custom Instructions configured.%s\n\n", colorGreen, colorReset)
	return selectedStyle, refInput, customInstructions
}

func readLine(reader *bufio.Reader) string {
	text, _ := reader.ReadString('\n')
	return strings.TrimSpace(text)
}

func readSliceLine(reader *bufio.Reader) []string {
	line := readLine(reader)
	if line == "" {
		return nil
	}
	parts := strings.Split(line, ",")
	var result []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func printSummary(cfg *campaign.CampaignConfig, outputPath string) {
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Campaign Configuration Summary\n")
	fmt.Printf("%s\n\n", div)

	fmt.Printf("  Campaign ID:    %s\n", cfg.CampaignID)
	fmt.Printf("  Name:           %s\n", cfg.Metadata.Name)
	fmt.Printf("  Version:        %s\n", cfg.Metadata.Version)
	fmt.Printf("  Created At:     %s\n", cfg.Metadata.CreatedAt.Format("2006-01-02 15:04:05"))

	goalText := string(cfg.Goal)
	if lbl, ok := campaign.GoalLabels[cfg.Goal]; ok {
		goalText = fmt.Sprintf("%s (%s)", lbl, cfg.Goal)
	}
	fmt.Printf("  Goal:           %s\n", goalText)
	fmt.Println()

	fmt.Printf("  Ideal Customer\n")
	fmt.Printf("    Industries:   %s\n", orDash(strings.Join(cfg.IdealCustomer.Industries, ", ")))
	fmt.Printf("    Countries:    %s\n", orDash(strings.Join(cfg.IdealCustomer.Countries, ", ")))
	var sizes []string
	for _, sz := range cfg.IdealCustomer.CompanySizes {
		sizes = append(sizes, string(sz))
	}
	fmt.Printf("    Sizes:        %s\n", orDash(strings.Join(sizes, ", ")))
	fmt.Println()

	fmt.Printf("  Search Filters\n")
	fmt.Printf("    Revenue:      %s\n", orDash(cfg.SearchFilters.RevenueRange))
	fmt.Printf("    Funding:      %s\n", orDash(cfg.SearchFilters.FundingStage))
	fmt.Printf("    Employees:    %s\n", orDash(cfg.SearchFilters.EmployeeCount))
	fmt.Println()

	fmt.Printf("  Decision Makers\n")
	fmt.Printf("    Roles:        %s\n", orDash(strings.Join(cfg.DecisionMakerRoles, ", ")))
	fmt.Println()

	fmt.Printf("  Buying Signals\n")
	var signals []string
	for _, sig := range cfg.BuyingSignals {
		if lbl, ok := campaign.BuyingSignalLabels[sig]; ok {
			signals = append(signals, fmt.Sprintf("%s (%s)", lbl, sig))
		} else {
			signals = append(signals, string(sig))
		}
	}
	fmt.Printf("    Prioritized:  %s\n", orDash(strings.Join(signals, ", ")))
	fmt.Println()

	fmt.Printf("  Exclusions\n")
	fmt.Printf("    Competitors:  %s\n", orDash(strings.Join(cfg.Exclusions.Competitors, ", ")))
	fmt.Printf("    Customers:    %s\n", orDash(strings.Join(cfg.Exclusions.ExistingCustomers, ", ")))
	fmt.Printf("    Companies:    %s\n", orDash(strings.Join(cfg.Exclusions.Companies, ", ")))
	fmt.Printf("    Industries:   %s\n", orDash(strings.Join(cfg.Exclusions.Industries, ", ")))
	fmt.Printf("    Countries:    %s\n", orDash(strings.Join(cfg.Exclusions.Countries, ", ")))
	fmt.Printf("    Tech:         %s\n", orDash(strings.Join(cfg.Exclusions.Technologies, ", ")))
	fmt.Printf("    Keywords:     %s\n", orDash(strings.Join(cfg.Exclusions.Keywords, ", ")))
	fmt.Println()

	fmt.Printf("  Communication & Context\n")
	styleText := string(cfg.CommunicationStyle)
	if lbl, ok := campaign.CommunicationStyleLabels[cfg.CommunicationStyle]; ok {
		styleText = fmt.Sprintf("%s (%s)", lbl, cfg.CommunicationStyle)
	}
	fmt.Printf("    Style:        %s\n", styleText)
	fmt.Printf("    References:   %s\n", orDash(strings.Join(cfg.ReferenceCompanies, ", ")))
	fmt.Printf("    Instructions: %s\n", orDash(cfg.CustomInstructions))
	fmt.Println()

	fmt.Printf("  Output: %s\n", outputPath)
	fmt.Printf("%s\n", div)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
