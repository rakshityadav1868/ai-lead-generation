package outbound

import (
	"math/rand"
	"time"
)

// Score ranks an uninvited lead for the daily invite window; higher sends first.
//
// qualScore (0-100) is the company's qualification overall_score - the only
// input that says whether this lead matches the ICP, so it dominates.
//
// confidence is people.confidence, which measures how sure we are the person
// exists and holds that title (source agreement), NOT whether they are a fit.
// It was previously the primary term, which is how a confidently-scraped
// catering coordinator outranked an on-ICP Head of Engineering. It is now a
// tiebreak only.
//
// recency decays to zero over 30 days so a fresh lead edges out a stale one of
// equal fit, without ever overtaking a better-fitting lead.
func Score(qualScore, confidence int, discoveredAt, now time.Time) float64 {
	if confidence <= 0 {
		confidence = 50
	}
	if confidence > 100 {
		confidence = 100
	}
	if qualScore < 0 {
		qualScore = 0
	}
	if qualScore > 100 {
		qualScore = 100
	}
	days := now.Sub(discoveredAt).Hours() / 24
	if days < 0 {
		days = 0
	}
	recency := 15 * (1 - days/30)
	if recency < 0 {
		recency = 0
	}
	// Fit is worth up to 200, extraction confidence up to 25, recency up to 15:
	// no combination of confidence + recency can outrank a materially better fit.
	return 2*float64(qualScore) + 0.25*float64(confidence) + recency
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
