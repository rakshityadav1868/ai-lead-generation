package companyclass

import (
	"encoding/json"
	"strings"
)

// ICPFilterJSON is the wire/DB shape for campaigns.classification_icp.
type ICPFilterJSON struct {
	TargetSellsToType       []string `json:"target_sells_to_type,omitempty"`
	TargetIndustries        []string `json:"target_industries,omitempty"`
	MinBuyerMarketSize      string   `json:"min_buyer_market_size,omitempty"`
	ExcludeSalesMotion      []string `json:"exclude_sales_motion,omitempty"`
	ExcludeBuildsOwnTooling bool     `json:"exclude_builds_own_tooling,omitempty"`
	MinConfidence           float64  `json:"min_confidence,omitempty"`
	HideLowConfidence       bool     `json:"hide_low_confidence,omitempty"`
}

// ICPFilterFromJSON parses stored jsonb into ICPFilter.
func ICPFilterFromJSON(raw []byte) (ICPFilter, error) {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return ICPFilter{}, nil
	}
	var j ICPFilterJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		return ICPFilter{}, err
	}
	return ICPFilter{
		TargetSellsToType:       j.TargetSellsToType,
		TargetIndustries:        j.TargetIndustries,
		MinBuyerMarketSize:      j.MinBuyerMarketSize,
		ExcludeSalesMotion:      j.ExcludeSalesMotion,
		ExcludeBuildsOwnTooling: j.ExcludeBuildsOwnTooling,
		MinConfidence:           j.MinConfidence,
		HideLowConfidence:       j.HideLowConfidence,
	}, nil
}

// ICPFilterIsEmpty reports whether no dimension is set (use defaults).
func ICPFilterIsEmpty(icp ICPFilter) bool {
	return len(icp.TargetSellsToType) == 0 &&
		len(icp.TargetIndustries) == 0 &&
		icp.MinBuyerMarketSize == "" &&
		len(icp.ExcludeSalesMotion) == 0 &&
		!icp.ExcludeBuildsOwnTooling &&
		icp.MinConfidence == 0 &&
		!icp.HideLowConfidence
}

// RelaxICPFilter loosens one Match rule that users unhide too often (Phase 4).
// Returns true if icp was modified.
func RelaxICPFilter(icp *ICPFilter, rule string) bool {
	if icp == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(rule)) {
	case "sells_to_type":
		if len(icp.TargetSellsToType) == 0 {
			return false
		}
		icp.TargetSellsToType = nil
		return true
	case "sells_to_industry":
		if len(icp.TargetIndustries) == 0 {
			return false
		}
		icp.TargetIndustries = nil
		return true
	case "buyer_market_size":
		if icp.MinBuyerMarketSize == "" {
			return false
		}
		switch icp.MinBuyerMarketSize {
		case MarketOver100k:
			icp.MinBuyerMarketSize = Market10kTo100k
		case Market10kTo100k:
			icp.MinBuyerMarketSize = Market1kTo10k
		default:
			icp.MinBuyerMarketSize = ""
		}
		return true
	case "sales_motion":
		if len(icp.ExcludeSalesMotion) == 0 {
			return false
		}
		icp.ExcludeSalesMotion = nil
		return true
	case "builds_own_data_tooling":
		if !icp.ExcludeBuildsOwnTooling {
			return false
		}
		icp.ExcludeBuildsOwnTooling = false
		return true
	case "low_confidence":
		if !icp.HideLowConfidence && icp.MinConfidence == 0 {
			return false
		}
		icp.HideLowConfidence = false
		icp.MinConfidence = 0
		return true
	default:
		return false
	}
}
