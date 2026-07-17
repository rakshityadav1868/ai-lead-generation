package campaign_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

func TestProductSizeBand_Ladder(t *testing.T) {
	cases := []struct {
		name    string
		sizes   []campaign.CompanySize
		wantMin int
		wantMax int
	}{
		{"smb+mid", []campaign.CompanySize{campaign.CompanySizeSMB, campaign.CompanySizeMidMarket}, 1, 500},
		{"mid only", []campaign.CompanySize{campaign.CompanySizeMidMarket}, 250, 500},
		{"smb only", []campaign.CompanySize{campaign.CompanySizeSMB}, 1, 250},
		{"enterprise only", []campaign.CompanySize{campaign.CompanySizeEnterprise}, 500, 0},
		{"empty", nil, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := campaign.ProductSizeBand(tc.sizes)
			if b.Min != tc.wantMin || b.Max != tc.wantMax {
				t.Fatalf("got {%d %d} want {%d %d}", b.Min, b.Max, tc.wantMin, tc.wantMax)
			}
		})
	}
}

func TestDiscoverySizeRanges_MidOnly(t *testing.T) {
	r := campaign.DiscoverySizeRanges([]campaign.CompanySize{campaign.CompanySizeMidMarket})
	// Mid ≈ 250–500 → only 201,500 provider band
	if len(r) != 1 || r[0] != "201,500" {
		t.Fatalf("mid-only ranges=%v want [201,500]", r)
	}
}

func TestDiscoverySizeRanges_SMBPlusMid_NoEnterprise(t *testing.T) {
	r := campaign.DiscoverySizeRanges([]campaign.CompanySize{
		campaign.CompanySizeSMB, campaign.CompanySizeMidMarket,
	})
	for _, s := range r {
		if s == "501,1000" || s == "1001,5000" || s == "10001," {
			t.Fatalf("enterprise band leaked: %v", r)
		}
	}
	if len(r) < 3 {
		t.Fatalf("expected multiple SMB/mid bands, got %v", r)
	}
}

func TestHeadcountInBand(t *testing.T) {
	sizes := []campaign.CompanySize{campaign.CompanySizeSMB, campaign.CompanySizeMidMarket}
	if ok, known := campaign.HeadcountInBand(sizes, 400); !ok || !known {
		t.Fatal("400 should pass 1-500")
	}
	if ok, known := campaign.HeadcountInBand(sizes, 800); ok || !known {
		t.Fatal("800 should fail 1-500")
	}
	if _, known := campaign.HeadcountInBand(sizes, 0); known {
		t.Fatal("0 count is unknown")
	}
}

func TestSizeFailReason_NoMega(t *testing.T) {
	r := campaign.SizeFailReason([]campaign.CompanySize{campaign.CompanySizeSMB, campaign.CompanySizeMidMarket})
	if r != "company size does not match SMB, Mid Market" {
		t.Fatalf("reason=%q", r)
	}
}
