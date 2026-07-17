package outbound

import (
	"math/rand"
	"time"
)

// Score ranks an uninvited lead for the daily invite window. It reuses the
// warm-lead confidence (which already encodes signal priority: job_change 95 >
// hiring 88 > funding 84 > competitor 82 > pain 80) and adds a recency term
// that decays to zero over 30 days, so a fresh competitor engager can outrank
// a month-old job change. Range ≈ [50, 120]; higher sends first.
func Score(confidence int, discoveredAt, now time.Time) float64 {
	if confidence <= 0 {
		confidence = 50
	}
	days := now.Sub(discoveredAt).Hours() / 24
	if days < 0 {
		days = 0
	}
	recency := 25 * (1 - days/30)
	if recency < 0 {
		recency = 0
	}
	return float64(confidence) + recency
}

// Humanized wait between an invite being accepted and the first message going
// out. Sending the instant someone accepts reads as a bot; sending 5-10
// minutes later reads as a person who saw the notification.
const (
	MessageDelayMin = 5 * time.Minute
	MessageDelayMax = 10 * time.Minute
)

// MessageDueAt returns acceptedAt + a uniform 5-10 minute delay.
func MessageDueAt(acceptedAt time.Time, rng *rand.Rand) time.Time {
	span := MessageDelayMax - MessageDelayMin
	return acceptedAt.Add(MessageDelayMin + time.Duration(rng.Int63n(int64(span))))
}

// InviteBudget is the number of invitations one 24h window may send:
// never more than the window size (10), never past the rolling-24h hard cap
// (11 minus what was already attempted in the trailing 24h), never negative.
func InviteBudget(usedInWindow int) int {
	budget := InviteRolling24hCap - usedInWindow
	if budget > InviteWindowSize {
		budget = InviteWindowSize
	}
	if budget < 0 {
		budget = 0
	}
	return budget
}

// MessageBudget is the same rolling-cap arithmetic for first messages.
func MessageBudget(usedInWindow int) int {
	budget := MessageRolling24hCap - usedInWindow
	if budget < 0 {
		budget = 0
	}
	return budget
}
