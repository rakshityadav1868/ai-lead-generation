package main

import (
	"context"
	"time"
)

// sourcingInterval is how long to wait between automatic lead-sourcing runs for
// an agent whose "Leads sourcing" switch is on. Kept below LinkedIn's daily
// activity ceiling so scheduled discovery never trips account limits.
const sourcingInterval = 8 * time.Hour

// sourcingSweepEvery is how often the scheduler wakes up to look for agents that
// have come due. It only checks the DB - the actual interval a given agent runs
// on is sourcingInterval, enforced via each agent's next_run_at.
const sourcingSweepEvery = 15 * time.Minute

// messageDispatchEvery is how often the message dispatcher scans for accepted
// invites whose humanized 5-10 minute delay has elapsed. Every minute keeps
// the send close to the scheduled moment without hammering the DB.
const messageDispatchEvery = time.Minute

// inviteExpiryAfter is how long an unaccepted connection invitation may sit
// before the lead is soft-removed from Contacts and the Queue. Measured from
// when the invite was sent (or created, for a never-sent queued row).
const inviteExpiryAfter = 5 * 24 * time.Hour

// startSourcingScheduler runs a background loop that, every sourcingSweepEvery,
// (1) runs the 8h mixed discovery batch for each due agent with lead sourcing
// on, (2) runs the 24h invite window for each due agent with auto-invite on,
// and (3) probes pending invitations for accepts. Turning the switches off, or
// pausing the agent, stops the agent from being picked up. The loop exits when
// ctx is cancelled.
func (s *server) startSourcingScheduler(ctx context.Context) {
	// One-shot: pull next_run_at down if agents were scheduled under a longer
	// cadence (e.g. 14h) after we moved the product default to 8h.
	if n, err := s.store.ReclampDiscoveryCadence(ctx, sourcingInterval); err != nil {
		s.logger.Warn("sourcing scheduler: reclamp cadence failed", "error", err)
	} else if n > 0 {
		s.logger.Info("sourcing scheduler: reclamped discovery cadence",
			"agents", n, "interval", sourcingInterval.String())
	}

	// A short initial delay lets the server finish booting before the first sweep.
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.sweepSourcing(ctx)
			s.sweepInviteWindows(ctx)
			s.sweepAcceptChecks(ctx)
			s.sweepExpiredInvites(ctx)
			timer.Reset(sourcingSweepEvery)
		}
	}
}

// startMessageDispatcher runs the once-a-minute approved-draft sender. It is
// the only goroutine that sends first messages, so the rolling 11/24h message
// cap is checked race-free.
func (s *server) startMessageDispatcher(ctx context.Context) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.dispatchDueMessages(ctx)
			timer.Reset(messageDispatchEvery)
		}
	}
}

// sweepInviteWindows starts the daily invite window for each due agent.
// The window slot is claimed (next_invite_window_at += 24h) before the job
// starts, so a slow run can never double-fire inside one day.
func (s *server) sweepInviteWindows(ctx context.Context) {
	due, err := s.store.AgentsDueForInviteWindow(ctx)
	if err != nil {
		s.logger.Warn("invite window scheduler: query due agents failed", "error", err)
		return
	}
	for _, agent := range due {
		next := time.Now().Add(inviteWindowInterval)
		if err := s.store.MarkInviteWindow(ctx, agent.AgentID, next); err != nil {
			s.logger.Warn("invite window scheduler: mark window failed", "agent", agent.AgentID, "error", err)
			continue
		}
		jobID, err := s.startInviteWindowJob(agent.UserID, agent.CampaignID, agent.DryRun)
		if err != nil {
			s.logger.Error("invite window scheduler: start job failed",
				"agent", agent.AgentID, "campaign", agent.CampaignID, "error", err)
			continue
		}
		s.logger.Info("invite window scheduled",
			"agent", agent.AgentID, "campaign", agent.CampaignID, "job", jobID,
			"dry_run", agent.DryRun, "next_window_at", next.Format(time.RFC3339))
	}
}

// sweepAcceptChecks probes pending invitations for campaigns running the
// outbound loop. Each pending invite is re-probed at most every
// acceptRecheckAfter, so a sweep with nothing due opens no browser at all.
func (s *server) sweepAcceptChecks(ctx context.Context) {
	campaigns, err := s.store.CampaignsWithPendingAccepts(ctx)
	if err != nil {
		s.logger.Warn("accept watcher: query campaigns failed", "error", err)
		return
	}
	for _, c := range campaigns {
		accepted, checked, err := s.checkAccepts(ctx, c.UserID, c.CampaignID)
		if err != nil {
			s.logger.Warn("accept watcher: check failed", "campaign", c.CampaignID, "error", err)
			continue
		}
		if checked > 0 {
			s.logger.Info("accept watcher: sweep done",
				"campaign", c.CampaignID, "checked", checked, "accepted", accepted)
		}
	}
}

// sweepExpiredInvites soft-removes leads whose connection invitation has sat
// unaccepted past inviteExpiryAfter: the invite is marked 'expired' and the
// person is flagged 'removed', dropping them from Contacts and the Queue.
func (s *server) sweepExpiredInvites(ctx context.Context) {
	n, err := s.store.ExpireStaleInvites(ctx, inviteExpiryAfter)
	if err != nil {
		s.logger.Warn("invite expiry: sweep failed", "error", err)
		return
	}
	if n > 0 {
		s.logger.Info("invite expiry: soft-removed stale leads",
			"count", n, "after", inviteExpiryAfter.String())
	}
}

// sweepSourcing triggers one discovery run per due agent and schedules its next.
func (s *server) sweepSourcing(ctx context.Context) {
	due, err := s.store.AgentsDueForSourcing(ctx)
	if err != nil {
		s.logger.Warn("sourcing scheduler: query due agents failed", "error", err)
		return
	}
	if len(due) == 0 {
		return
	}

	for _, agent := range due {
		// Never stack a second discovery on a campaign that is already sourcing.
		active, err := s.store.HasActiveDiscoveryJob(ctx, agent.CampaignID)
		if err != nil {
			s.logger.Warn("sourcing scheduler: active-job check failed",
				"agent", agent.AgentID, "error", err)
			continue
		}
		if active {
			continue
		}

		// Claim the slot first: schedule the next run before starting this one so a
		// slow or failed run can never cause a re-fire before the interval elapses.
		next := time.Now().Add(sourcingInterval)
		if err := s.store.MarkSourcingRun(ctx, agent.AgentID, next); err != nil {
			s.logger.Warn("sourcing scheduler: mark run failed",
				"agent", agent.AgentID, "error", err)
			continue
		}

		// The scheduled 8h run is the MIXED batch: ~50 leads split across
		// job_change (Clay) / hiring / competitor / pain - not the full
		// company-discovery crawl, which stays available via the manual
		// "Run discovery" endpoint.
		jobID, err := s.startMixedDiscoveryJob(agent.UserID, agent.CampaignID)
		if err != nil {
			s.logger.Error("sourcing scheduler: start mixed batch failed",
				"agent", agent.AgentID, "campaign", agent.CampaignID, "error", err)
			continue
		}
		s.logger.Info("sourcing scheduler: mixed discovery batch scheduled",
			"agent", agent.AgentID, "campaign", agent.CampaignID,
			"job", jobID, "next_run_at", next.Format(time.RFC3339))
	}
}
