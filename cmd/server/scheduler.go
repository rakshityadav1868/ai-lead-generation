package main

import (
	"context"
	"time"
)

// sourcingInterval is how long to wait between automatic lead-sourcing runs for
// an agent whose "Leads sourcing" switch is on. Kept below LinkedIn's daily
// activity ceiling so scheduled discovery never trips account limits.
const sourcingInterval = 14 * time.Hour

// sourcingSweepEvery is how often the scheduler wakes up to look for agents that
// have come due. It only checks the DB — the actual interval a given agent runs
// on is sourcingInterval, enforced via each agent's next_run_at.
const sourcingSweepEvery = 15 * time.Minute

// startSourcingScheduler runs a background loop that, every sourcingSweepEvery,
// re-runs discovery for each running agent that has lead sourcing enabled and is
// due (next_run_at passed). Turning the switch off, or pausing the agent, stops
// the agent from being picked up. The loop exits when ctx is cancelled.
func (s *server) startSourcingScheduler(ctx context.Context) {
	// A short initial delay lets the server finish booting before the first sweep.
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.sweepSourcing(ctx)
			timer.Reset(sourcingSweepEvery)
		}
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

		jobID, err := s.startDiscoveryJob(discoveryRequest{
			UserID:     agent.UserID,
			CampaignID: agent.CampaignID,
		})
		if err != nil {
			s.logger.Error("sourcing scheduler: start discovery failed",
				"agent", agent.AgentID, "campaign", agent.CampaignID, "error", err)
			continue
		}
		s.logger.Info("sourcing scheduler: discovery scheduled",
			"agent", agent.AgentID, "campaign", agent.CampaignID,
			"job", jobID, "next_run_at", next.Format(time.RFC3339))
	}
}
