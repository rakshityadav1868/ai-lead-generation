package outbound

import (
	"math/rand"
	"os"
	"testing"
	"time"
)

func TestHumanInviteGapRange(t *testing.T) {
	_ = os.Unsetenv("LINKEDIN_INVITE_INTERVAL_SECONDS")
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 50; i++ {
		d := HumanInviteGap(rng)
		if d < InviteGapMinSec*time.Second/2 || d > InviteGapMaxSec*2*time.Second {
			t.Fatalf("gap out of sane range: %v", d)
		}
	}
}

func TestHumanBreakAfter(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	breaks := 0
	for i := 1; i <= 20; i++ {
		if HumanBreakAfter(i, rng) > 0 {
			breaks++
		}
	}
	if breaks < 2 {
		t.Fatalf("expected several micro-breaks, got %d", breaks)
	}
}

func TestInWorkHoursSkip(t *testing.T) {
	t.Setenv("OUTBOUND_SKIP_WORK_HOURS", "true")
	if !InWorkHours(time.Date(2026, 7, 18, 3, 0, 0, 0, time.UTC), "America/New_York") {
		t.Fatal("skip should allow any time")
	}
}

func TestInWorkHoursPerUserTZ(t *testing.T) {
	t.Setenv("OUTBOUND_SKIP_WORK_HOURS", "")
	// 14:00 UTC = 19:30 IST → outside 9-18 in Asia/Kolkata, inside 9-18 UTC.
	now := time.Date(2026, 7, 15, 14, 0, 0, 0, time.UTC) // Wednesday
	if !InWorkHours(now, "UTC") {
		t.Fatal("14:00 UTC should be work hours for UTC user")
	}
	if InWorkHours(now, "Asia/Kolkata") {
		t.Fatal("14:00 UTC is 19:30 IST - outside work hours for Kolkata user")
	}
	// 04:00 UTC = 09:30 IST → work hours only for Kolkata user.
	morning := time.Date(2026, 7, 15, 4, 0, 0, 0, time.UTC)
	if InWorkHours(morning, "UTC") {
		t.Fatal("04:00 UTC is outside UTC work hours")
	}
	if !InWorkHours(morning, "Asia/Kolkata") {
		t.Fatal("04:00 UTC is 09:30 IST - work hours for Kolkata user")
	}
}

func TestLocationForUserNeutralFallback(t *testing.T) {
	if LocationForUser("").String() != "UTC" {
		t.Fatal("empty must be UTC, not a regional default")
	}
	if LocationForUser("Not/AZone").String() != "UTC" {
		t.Fatal("invalid must be UTC")
	}
}
