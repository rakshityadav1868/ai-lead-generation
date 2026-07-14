package store

import (
	"context"
	"fmt"
)

// InviteContact is one UI-visible qualified contact eligible for a LinkedIn
// connection invitation: a person on a qualified company that carries a real
// personal LinkedIn profile URL.
type InviteContact struct {
	PersonID    string
	Name        string
	LinkedInURL string
}

// ContactsForInvite returns the qualified contacts shown in the dashboard's
// Contacts view that have a personal LinkedIn profile and have not yet been
// invited (any prior linkedin_invites row — sent, failed, skipped or queued —
// excludes them, so a person is never invited twice). Ordered best-first so a
// limited weekly budget is spent on the strongest leads.
func (s *Store) ContactsForInvite(ctx context.Context, campaignID string) ([]InviteContact, error) {
	rows, err := s.pool.Query(ctx, `
		select p.id::text, coalesce(p.name, ''), p.linkedin_url
		from people p
		join companies c on c.id = p.company_id
		join qualifications q on q.company_id = c.id
		where p.campaign_id = $1
		  and upper(q.decision) in ('QUALIFIED', 'HOT_LEAD')
		  and c.status <> 'not_a_fit'
		  and coalesce(p.linkedin_url, '') <> ''
		  and p.linkedin_url like '%/in/%'
		  and not exists (
		    select 1 from linkedin_invites li
		    where li.campaign_id = $1 and li.person_id = p.id
		  )
		group by p.id, p.name, p.linkedin_url
		order by max(q.overall_score) desc nulls last`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("store: contacts for invite: %w", err)
	}
	defer rows.Close()

	var out []InviteContact
	for rows.Next() {
		var c InviteContact
		if err := rows.Scan(&c.PersonID, &c.Name, &c.LinkedInURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// WeeklyInviteCount reports how many invitations were actually sent for the
// campaign within the trailing 7-day rolling window — the number enforced
// against the weekly cap.
func (s *Store) WeeklyInviteCount(ctx context.Context, campaignID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		select count(*) from linkedin_invites
		where campaign_id = $1
		  and status = 'sent'
		  and sent_at > now() - interval '7 days'`, campaignID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: weekly invite count: %w", err)
	}
	return n, nil
}

// GetInviteLimit returns the campaign owner's configured weekly invitation cap,
// defaulting to 150 when no onboarding row is present.
func (s *Store) GetInviteLimit(ctx context.Context, campaignID string) (int, error) {
	var limit int
	err := s.pool.QueryRow(ctx, `
		select coalesce(os.linkedin_weekly_invite_limit, 150)
		from campaigns cmp
		left join onboarding_states os on os.user_id = cmp.user_id
		where cmp.id = $1`, campaignID).Scan(&limit)
	if err != nil {
		return 150, fmt.Errorf("store: get invite limit: %w", err)
	}
	if limit <= 0 {
		limit = 150
	}
	// Hard ceiling: never allow >150 even if a row was corrupted (DB CHECK is 1–150).
	if limit > 150 {
		limit = 150
	}
	return limit, nil
}

// RecordInvite upserts the outcome of one invitation attempt. sent_at is stamped
// only when the invite was actually sent, so it feeds the rolling-window count.
func (s *Store) RecordInvite(ctx context.Context, campaignID, userID, personID, linkedinURL, status, errMsg string) error {
	var uid any
	if userID != "" {
		uid = userID
	}
	var errVal any
	if errMsg != "" {
		errVal = errMsg
	}
	_, err := s.pool.Exec(ctx, `
		insert into linkedin_invites (
			campaign_id, user_id, person_id, linkedin_url, status, error, sent_at
		) values ($1, $2, $3, $4, $5, $6, case when $5 = 'sent' then now() else null end)
		on conflict (campaign_id, person_id) do update set
			status  = excluded.status,
			error   = excluded.error,
			sent_at = coalesce(linkedin_invites.sent_at, excluded.sent_at),
			updated_at = now()`,
		campaignID, uid, personID, linkedinURL, status, errVal)
	if err != nil {
		return fmt.Errorf("store: record invite: %w", err)
	}
	return nil
}
