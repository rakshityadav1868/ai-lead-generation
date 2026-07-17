// Human-like pacing for LinkedIn automation (Unipile or browser).
// Caps stay hard (10/window, 11/24h invites, 11/24h messages); this layer only
// makes the *rhythm* look like a person: irregular gaps, work hours, micro-breaks.
//
// Work hours are ALWAYS evaluated in the *user's* IANA timezone (from their
// browser at LinkedIn connect) - never a global OUTBOUND_TZ like Asia/Kolkata
// for every tenant. One shared TZ + one shared exit IP is exactly how LinkedIn
// clusters and flags automation.
package outbound

import (
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"
)

// Invite gap between two connection requests (seconds). Fixed 30s bursts get flagged.
const (
	InviteGapMinSec = 75
	InviteGapMaxSec = 240
	// Message gap between first DMs.
	MessageGapMinSec = 90
	MessageGapMaxSec = 300
	// Extra "coffee break" every few successful sends.
	BreakEveryMin = 3
	BreakEveryMax = 5
	BreakMinSec   = 4 * 60
	BreakMaxSec   = 12 * 60
)

// Default work window in the user's local timezone.
const (
	WorkHourStart = 9  // inclusive
	WorkHourEnd   = 18 // exclusive
)

// HumanInviteGap returns a randomized pause before the next invite.
// LINKEDIN_INVITE_INTERVAL_SECONDS overrides with a fixed value (tests).
func HumanInviteGap(rng *rand.Rand) time.Duration {
	if d, ok := fixedIntervalEnv(); ok {
		return d
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	span := InviteGapMaxSec - InviteGapMinSec
	sec := InviteGapMinSec + rng.Intn(span+1)
	// ±15% jitter so successive gaps are never identical.
	j := sec / 7
	if j > 0 {
		sec += rng.Intn(2*j+1) - j
	}
	if sec < InviteGapMinSec {
		sec = InviteGapMinSec
	}
	return time.Duration(sec) * time.Second
}

// HumanMessageGap is the same idea for DMs after accept.
func HumanMessageGap(rng *rand.Rand) time.Duration {
	if d, ok := fixedIntervalEnv(); ok {
		return d
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	span := MessageGapMaxSec - MessageGapMinSec
	sec := MessageGapMinSec + rng.Intn(span+1)
	return time.Duration(sec) * time.Second
}

// HumanBreakAfter returns an extra pause every 3-5 successful sends, or 0.
// sendIndex is 1-based count of successful sends in this window.
func HumanBreakAfter(sendIndex int, rng *rand.Rand) time.Duration {
	if sendIndex <= 0 {
		return 0
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	every := BreakEveryMin + rng.Intn(BreakEveryMax-BreakEveryMin+1)
	if sendIndex%every != 0 {
		return 0
	}
	span := BreakMaxSec - BreakMinSec
	sec := BreakMinSec + rng.Intn(span+1)
	return time.Duration(sec) * time.Second
}

// InWorkHours reports whether now is a safe outbound window for a user.
// userTZ is an IANA name from the user's browser (e.g. "America/New_York").
// Empty / invalid → UTC (not a hard-coded regional default for all users).
// Weekends always false unless OUTBOUND_ALLOW_WEEKENDS=true.
// OUTBOUND_SKIP_WORK_HOURS=true disables the gate (dev / always-on only).
func InWorkHours(now time.Time, userTZ string) bool {
	if strings.EqualFold(os.Getenv("OUTBOUND_SKIP_WORK_HOURS"), "true") {
		return true
	}
	loc := LocationForUser(userTZ)
	local := now.In(loc)
	if !strings.EqualFold(os.Getenv("OUTBOUND_ALLOW_WEEKENDS"), "true") {
		wd := local.Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			return false
		}
	}
	h := local.Hour()
	return h >= WorkHourStart && h < WorkHourEnd
}

// NextWorkInstant returns now if inside the user's window, else next weekday start.
func NextWorkInstant(now time.Time, userTZ string) time.Time {
	if InWorkHours(now, userTZ) {
		return now
	}
	loc := LocationForUser(userTZ)
	local := now.In(loc)
	for i := 0; i < 8; i++ {
		day := local
		if i > 0 || local.Hour() >= WorkHourEnd {
			if i == 0 {
				day = local.AddDate(0, 0, 1)
			} else {
				day = local.AddDate(0, 0, i)
			}
		}
		candidate := time.Date(day.Year(), day.Month(), day.Day(), WorkHourStart, 0, 0, 0, loc)
		if candidate.Before(now) {
			candidate = candidate.AddDate(0, 0, 1)
		}
		if !strings.EqualFold(os.Getenv("OUTBOUND_ALLOW_WEEKENDS"), "true") {
			wd := candidate.Weekday()
			if wd == time.Saturday || wd == time.Sunday {
				continue
			}
		}
		if !candidate.Before(now) {
			return candidate
		}
	}
	return now.Add(12 * time.Hour)
}

// WindowJitter returns ±0-30 minutes so daily invite windows don't fire at a fixed clock.
func WindowJitter(rng *rand.Rand) time.Duration {
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	mins := rng.Intn(61) - 30
	return time.Duration(mins) * time.Minute
}

// LocationForUser loads the user's IANA timezone. Never falls back to a product
// region (e.g. Asia/Kolkata) for everyone - invalid/empty uses UTC only as a
// neutral math default.
func LocationForUser(userTZ string) *time.Location {
	name := strings.TrimSpace(userTZ)
	if name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

func fixedIntervalEnv() (time.Duration, bool) {
	v := strings.TrimSpace(os.Getenv("LINKEDIN_INVITE_INTERVAL_SECONDS"))
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, false
	}
	return time.Duration(n) * time.Second, true
}
