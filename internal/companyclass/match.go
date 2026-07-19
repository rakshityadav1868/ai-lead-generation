package companyclass

import "strings"

// Match evaluates stored classification against an optional ICP filter.
// Empty ICP dimensions are ignored (permissive defaults).
func Match(c Classification, icp ICPFilter) MatchResult {
	if c.CompanyID == "" {
		return MatchResult{Surface: true, Flag: true, Reason: "unclassified company", Rule: "missing_classification"}
	}

	// Never hide when we have no real buyer classification (missing About / failed parse).
	// Hiding on "other" + conf 0 was worse than the original problem — invisible quality loss.
	if c.Confidence <= 0 || c.Reason == "missing company about text" ||
		c.Reason == "classification failed: review manually" {
		return MatchResult{
			Surface: true,
			Flag:    true,
			Reason:  "not classified yet — need company about text",
			Rule:    "unclassified",
		}
	}

	// Optional: hide low confidence
	if icp.MinConfidence > 0 && c.Confidence > 0 && c.Confidence < icp.MinConfidence {
		if icp.HideLowConfidence {
			return MatchResult{
				Surface: false,
				Reason:  "low confidence classification, review",
				Rule:    "low_confidence",
			}
		}
		// Flag but still surface unless another rule hides.
	}

	if len(icp.TargetSellsToType) > 0 {
		if !containsFold(icp.TargetSellsToType, c.SellsToType) {
			return MatchResult{
				Surface: false,
				Reason:  "sells to " + c.SellsToType + ", you target " + strings.Join(icp.TargetSellsToType, "/"),
				Rule:    "sells_to_type",
			}
		}
	}

	if len(icp.TargetIndustries) > 0 {
		if !overlap(c.SellsToIndustry, icp.TargetIndustries) {
			got := strings.Join(c.SellsToIndustry, ", ")
			if got == "" {
				got = "unknown"
			}
			return MatchResult{
				Surface: false,
				Reason:  "sells to " + got + ", outside your target verticals",
				Rule:    "sells_to_industry",
			}
		}
	}

	// Strict ICP dimension hides require high confidence. Wrong/low-conf
	// classifications must not silently bury accepted leads (Connor @ Kula).
	// Low conf + small market → surface + flag "verify", never hide.
	var pendingFlag bool
	var pendingReason, pendingRule string

	if icp.MinBuyerMarketSize != "" {
		if marketSizeRank(c.BuyerMarketSize) > 0 &&
			marketSizeRank(c.BuyerMarketSize) < marketSizeRank(icp.MinBuyerMarketSize) {
			if c.Confidence >= HideMinConfidence {
				return MatchResult{
					Surface: false,
					Reason:  "small addressable market, likely named-account sales",
					Rule:    "buyer_market_size",
				}
			}
			// Uncertain classification: keep visible, ask human to verify.
			pendingFlag = true
			pendingReason = "verify market size — classification uncertain"
			pendingRule = "buyer_market_size_verify"
		}
	}

	if len(icp.ExcludeSalesMotion) > 0 && containsFold(icp.ExcludeSalesMotion, c.SalesMotion) {
		if c.Confidence >= HideMinConfidence {
			return MatchResult{
				Surface: false,
				Reason:  "buys via " + c.SalesMotion,
				Rule:    "sales_motion",
			}
		}
		if !pendingFlag {
			pendingFlag = true
			pendingReason = "verify sales motion — classification uncertain"
			pendingRule = "sales_motion_verify"
		}
	}

	flag := pendingFlag
	reason := pendingReason
	rule := pendingRule
	relation := RelationOf(c, icp.UserProductCategory, icp.UserBuyerIndustries)

	// Competitor / partner / adjacent: FLAG only — never hide.
	// Normal → no relation badge (Relation empty of meaning for UI).
	switch relation {
	case RelationCompetitor:
		flag = true
		reason = RelationLabel(relation)
		rule = "competitor"
	case RelationDifferentMarket:
		flag = true
		reason = RelationLabel(relation)
		rule = "different_market"
	case RelationPartner:
		flag = true
		reason = RelationLabel(relation)
		rule = "partner"
	case RelationNormal, RelationUnknown:
		relation = relation // keep for analytics; UI shows no badge for normal
	}

	if icp.ExcludeBuildsOwnTooling && c.BuildsOwnDataTooling {
		flag = true
		if rule == "" {
			reason = "operates its own data infrastructure"
			rule = "builds_own_data_tooling"
		}
	}

	if c.Confidence > 0 && c.Confidence < 0.5 {
		flag = true
		if rule == "" {
			reason = "low confidence classification, review"
			rule = "low_confidence"
		}
	}
	// Borderline product category: flag, never hide.
	if c.ProductCategoryConfidence > 0 && c.ProductCategoryConfidence < 0.5 &&
		relation != RelationUnknown {
		flag = true
		if rule == "" {
			reason = "product category uncertain, review"
			rule = "product_category_low_conf"
		}
	}

	if icp.MinConfidence > 0 && c.Confidence > 0 && c.Confidence < icp.MinConfidence && !icp.HideLowConfidence {
		flag = true
		if rule == "" {
			reason = "low confidence classification, review"
			rule = "low_confidence"
		}
	}

	if reason == "" {
		reason = c.Reason
		if reason == "" {
			reason = "matches ICP"
		}
	}
	return MatchResult{Surface: true, Flag: flag, Reason: reason, Rule: rule, Relation: relation}
}

// DefaultScoutFilter is a permissive starter for B2B SaaS GTM tools:
// prefer B2B software sellers with a non-tiny market; never hide on empty ICP.
// Users who leave ICP empty get Match with zero filter (always surface).
func DefaultScoutFilter() ICPFilter {
	return ICPFilter{
		TargetSellsToType:       []string{SellsToB2B, SellsToMixed},
		TargetIndustries:        []string{"software_tech", "developers", "agencies_services", "finance_banking", "hr_recruiting", "enterprise"},
		MinBuyerMarketSize:      Market10kTo100k,
		ExcludeSalesMotion:      []string{MotionProcurement},
		ExcludeBuildsOwnTooling: true,
		MinConfidence:           0, // flag via confidence < 0.5 in Match, do not hide
	}
}

func containsFold(list []string, v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	for _, x := range list {
		if strings.ToLower(strings.TrimSpace(x)) == v {
			return true
		}
	}
	return false
}

func overlap(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	set := make(map[string]bool, len(b))
	for _, x := range b {
		set[strings.ToLower(strings.TrimSpace(x))] = true
	}
	for _, x := range a {
		if set[strings.ToLower(strings.TrimSpace(x))] {
			return true
		}
	}
	return false
}
