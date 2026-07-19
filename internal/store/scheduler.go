package store

import (
	"context"
	"fmt"
	"time"
)

// DueAgent is a running agent whose lead-sourcing schedule has come due.
type DueAgent struct {
	AgentID    string
	CampaignID string
	UserID     string
}

// AgentsDueForSourcing returns every running agent that has lead sourcing turned
// on and is due for a run (no next_run_at yet, or next_run_at already passed).
// The campaign's owner is joined in so the scheduler can start a discovery job.
func (s *Store) AgentsDueForSourcing(ctx context.Context) ([]DueAgent, error) {
	rows, err := s.pool.Query(ctx, `
		select a.id, a.campaign_id, c.user_id
		from agents a
		join campaigns c on c.id = a.campaign_id
		where a.status = 'running'
		  and a.leads_sourcing_enabled = true
		  and c.user_id is not null
		  and (a.next_run_at is null or a.next_run_at <= now())`)
	if err != nil {
		return nil, fmt.Errorf("store: query due agents: %w", err)
	}
	defer rows.Close()

	var out []DueAgent
	for rows.Next() {
		var d DueAgent
		if err := rows.Scan(&d.AgentID, &d.CampaignID, &d.UserID); err != nil {
			return nil, fmt.Errorf("store: scan due agent: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// MarkSourcingRun records that a sourcing run just fired and schedules the next
// one. Called as soon as a run is triggered (not when it finishes) so a slow or
// failed run never causes the scheduler to re-fire before the interval elapses.
func (s *Store) MarkSourcingRun(ctx context.Context, agentID string, next time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update agents set last_run_at = now(), next_run_at = $2, updated_at = now()
		where id = $1`, agentID, next)
	if err != nil {
		return fmt.Errorf("store: mark sourcing run: %w", err)
	}
	return nil
}

// DefaultDiscoveryInterval is the product cadence between automatic discovery batches.
const DefaultDiscoveryInterval = 8 * time.Hour

// ReclampDiscoveryCadence shortens next_run_at when it was scheduled under an
// older longer interval (e.g. 14h → 8h). next = min(next, last_run + interval).
// Agents with no last_run are left alone. Returns rows updated.
func (s *Store) ReclampDiscoveryCadence(ctx context.Context, interval time.Duration) (int64, error) {
	if interval <= 0 {
		interval = DefaultDiscoveryInterval
	}
	secs := int64(interval.Seconds())
	if secs < 60 {
		secs = 60
	}
	tag, err := s.pool.Exec(ctx, `
		update agents
		set next_run_at = last_run_at + make_interval(secs => $1::int),
		    updated_at = now()
		where last_run_at is not null
		  and (
		    next_run_at is null
		    or next_run_at > last_run_at + make_interval(secs => $1::int) + interval '1 minute'
		  )`, secs)
	if err != nil {
		return 0, fmt.Errorf("store: reclamp discovery cadence: %w", err)
	}
	return tag.RowsAffected(), nil
}

// HasActiveDiscoveryJob reports whether a full discovery job is already running
// for the campaign, so the scheduler never stacks a second run on top.
func (s *Store) HasActiveDiscoveryJob(ctx context.Context, campaignID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists(
			select 1 from onboarding_jobs
			where campaign_id = $1 and kind = 'discovery' and status = 'running')`,
		campaignID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: check active discovery: %w", err)
	}
	return exists, nil
}
