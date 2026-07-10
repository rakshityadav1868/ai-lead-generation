package store

import (
	"context"
	"fmt"
)

// RefreshAgentStats upserts the campaign's autonomous agent row and recomputes
// its counters from the database (never from JSON). Every engine calls this
// after persisting its stage so the agent record always reflects reality.
func (s *Store) RefreshAgentStats(ctx context.Context, campaignID, name string) error {
	if name == "" {
		name = "GTM Agent"
	}
	_, err := s.pool.Exec(ctx, `
		insert into agents (campaign_id, name, status, last_run_at,
			companies_processed, contacts_found, qualified_count,
			drafts_generated, replies_count, meetings_count)
		select
			c.id,
			$2,
			'running',
			now(),
			(select count(*) from companies co where co.campaign_id = c.id),
			(select count(*) from people p where p.campaign_id = c.id),
			(select count(*) from qualifications q
				where q.campaign_id = c.id and upper(q.decision) in ('QUALIFIED', 'HOT_LEAD')),
			(select count(*) from outreach_messages o where o.campaign_id = c.id),
			(select count(*) from conversations cv
				where cv.campaign_id = c.id and cv.status in ('replied', 'meeting_booked')),
			(select count(*) from conversations cv
				where cv.campaign_id = c.id and cv.status = 'meeting_booked')
		from campaigns c
		where c.id = $1
		on conflict (campaign_id) do update set
			name                = excluded.name,
			last_run_at         = excluded.last_run_at,
			companies_processed = excluded.companies_processed,
			contacts_found      = excluded.contacts_found,
			qualified_count     = excluded.qualified_count,
			drafts_generated    = excluded.drafts_generated,
			replies_count       = excluded.replies_count,
			meetings_count      = excluded.meetings_count`,
		campaignID, name,
	)
	if err != nil {
		return fmt.Errorf("store: refresh agent stats: %w", err)
	}
	return nil
}
