package store

// Outbound automation persistence: the 14h mixed discovery batch ledger, the
// 24h invite window (10 per window, hard cap 10 attempts per rolling 24h per
// account), accept tracking with a humanized 5-10 minute message delay, and
// the approved-only auto-message path (a draft the user has not approved is
// never sent).
//
// Budget rule: an invite consumes rolling-24h budget the moment it is CLAIMED
// (status flips to sent and sent_at is stamped before the browser acts), so a
// crash mid-send wastes one slot but can never overshoot the cap. Failed and
// skipped attempts keep their sent_at for the same reason.

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// jsonMap renders a slot-count map as jsonb input.
func jsonMap(m map[string]int) string {
	if m == nil {
		m = map[string]int{}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// ── Agent flags & schedules ─────────────────────────────────────────────────

// OutboundFlags are the per-agent automation switches.
type OutboundFlags struct {
	AutoInviteEnabled  bool       `json:"linkedin_auto_invite_enabled"`
	AutoMessageEnabled bool       `json:"linkedin_auto_message_on_accept_enabled"`
	DryRun             bool       `json:"linkedin_dry_run"`
	NextInviteWindowAt *time.Time `json:"next_invite_window_at,omitempty"`
}

// GetOutboundFlags loads the campaign agent's automation switches.
func (s *Store) GetOutboundFlags(ctx context.Context, campaignID string) (OutboundFlags, error) {
	var f OutboundFlags
	err := s.pool.QueryRow(ctx, `
		select linkedin_auto_invite_enabled, linkedin_auto_message_on_accept_enabled,
		       linkedin_dry_run, next_invite_window_at
		from agents where campaign_id = $1`, campaignID).
		Scan(&f.AutoInviteEnabled, &f.AutoMessageEnabled, &f.DryRun, &f.NextInviteWindowAt)
	if err != nil {
		return f, fmt.Errorf("store: get outbound flags: %w", err)
	}
	return f, nil
}

// SetOutboundFlags updates only the switches that are non-nil. Enabling
// auto-invite for the first time also arms the 24h window so the first send
// happens on the next scheduler sweep rather than a day later.
func (s *Store) SetOutboundFlags(ctx context.Context, campaignID string, autoInvite, autoMessage, dryRun *bool) error {
	_, err := s.pool.Exec(ctx, `
		update agents set
			linkedin_auto_invite_enabled = coalesce($2, linkedin_auto_invite_enabled),
			linkedin_auto_message_on_accept_enabled = coalesce($3, linkedin_auto_message_on_accept_enabled),
			linkedin_dry_run = coalesce($4, linkedin_dry_run),
			next_invite_window_at = case
				when coalesce($2, false) and next_invite_window_at is null then now()
				else next_invite_window_at
			end,
			updated_at = now()
		where campaign_id = $1`, campaignID, autoInvite, autoMessage, dryRun)
	if err != nil {
		return fmt.Errorf("store: set outbound flags: %w", err)
	}
	return nil
}

// InviteWindowAgent is one agent due for its daily invite window.
type InviteWindowAgent struct {
	AgentID    string
	CampaignID string
	UserID     string
	DryRun     bool
}

// EnableAutoOutreachForUser turns the full outbound loop on for every agent this
// user owns: auto-invite, auto-message-on-accept, real sends (dry-run off), and
// the invite window marked due now. It is the "connect LinkedIn → start
// automatically" hook. Returns the RUNNING agents that were switched on so the
// caller can fire their first invite window immediately (paused agents get the
// flags too, but only resume sending once running). Idempotent: reconnecting
// just re-asserts the same on state.
func (s *Store) EnableAutoOutreachForUser(ctx context.Context, userID string) ([]InviteWindowAgent, error) {
	rows, err := s.pool.Query(ctx, `
		update agents a
		set linkedin_auto_invite_enabled = true,
		    linkedin_auto_message_on_accept_enabled = true,
		    linkedin_dry_run = false,
		    next_invite_window_at = now(),
		    updated_at = now()
		from campaigns c
		where c.id = a.campaign_id
		  and c.user_id = $1
		returning a.id::text, a.campaign_id::text, c.user_id::text, a.status`, userID)
	if err != nil {
		return nil, fmt.Errorf("store: enable auto outreach for user: %w", err)
	}
	defer rows.Close()
	var running []InviteWindowAgent
	for rows.Next() {
		var a InviteWindowAgent
		var status string
		if err := rows.Scan(&a.AgentID, &a.CampaignID, &a.UserID, &status); err != nil {
			return nil, err
		}
		// Real sends: dry-run was just switched off for every agent.
		a.DryRun = false
		if status == "running" {
			running = append(running, a)
		}
	}
	return running, rows.Err()
}

// AgentsDueForInviteWindow returns running agents with auto-invite enabled
// whose 24h invite window has come due.
func (s *Store) AgentsDueForInviteWindow(ctx context.Context) ([]InviteWindowAgent, error) {
	rows, err := s.pool.Query(ctx, `
		select a.id, a.campaign_id, c.user_id, a.linkedin_dry_run
		from agents a
		join campaigns c on c.id = a.campaign_id
		where a.status = 'running'
		  and a.linkedin_auto_invite_enabled = true
		  and c.user_id is not null
		  and (a.next_invite_window_at is null or a.next_invite_window_at <= now())`)
	if err != nil {
		return nil, fmt.Errorf("store: agents due for invite window: %w", err)
	}
	defer rows.Close()
	var out []InviteWindowAgent
	for rows.Next() {
		var a InviteWindowAgent
		if err := rows.Scan(&a.AgentID, &a.CampaignID, &a.UserID, &a.DryRun); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkInviteWindow claims the window slot before sending starts, so a slow or
// crashed run can never cause a second window inside 24 hours.
func (s *Store) MarkInviteWindow(ctx context.Context, agentID string, next time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update agents set next_invite_window_at = $2, updated_at = now()
		where id = $1`, agentID, next)
	if err != nil {
		return fmt.Errorf("store: mark invite window: %w", err)
	}
	return nil
}

// ── Discovery batch ledger ──────────────────────────────────────────────────

// CountDiscoveryBatches returns how many discovery batches this campaign has
// started (used to rotate job_change-majority vs hiring-majority runs).
func (s *Store) CountDiscoveryBatches(ctx context.Context, campaignID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		select count(*)::int from discovery_batches where campaign_id = $1`,
		campaignID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: count discovery batches: %w", err)
	}
	return n, nil
}

// CreateDiscoveryBatch opens the ledger row for one 14h mixed run.
func (s *Store) CreateDiscoveryBatch(ctx context.Context, campaignID string, targets map[string]int) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		insert into discovery_batches (campaign_id, slot_targets)
		values ($1, $2) returning id`, campaignID, jsonMap(targets)).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: create discovery batch: %w", err)
	}
	return id, nil
}

// FinishDiscoveryBatch records the outcome (per-slot actuals, total, status).
func (s *Store) FinishDiscoveryBatch(ctx context.Context, batchID, status string, actuals map[string]int, leads int, errMsg string) error {
	var errVal any
	if errMsg != "" {
		errVal = errMsg
	}
	_, err := s.pool.Exec(ctx, `
		update discovery_batches
		set status = $2, slot_actuals = $3, leads_created = $4, error = $5, finished_at = now()
		where id = $1`, batchID, status, jsonMap(actuals), leads, errVal)
	if err != nil {
		return fmt.Errorf("store: finish discovery batch: %w", err)
	}
	return nil
}

// UnpromotedSignals returns ICP-matched Watcher signals of one kind whose
// person is not yet a warm contact for the campaign - the pool the mixed batch
// promotes hiring / pain / competitor slots from.
func (s *Store) UnpromotedSignals(ctx context.Context, campaignID, kind string, limit int) ([]signalstore.Signal, error) {
	rows, err := s.pool.Query(ctx, `
		select id, campaign_id, signal_kind, person_linkedin_url, person_name, person_title,
		       company_domain, company_name, source_url, text_snippet, icp_match, observed_at, created_at
		from linkedin_signals ls
		where ls.campaign_id = $1
		  and ls.signal_kind = $2
		  and ls.icp_match = true
		  and ls.person_linkedin_url <> ''
		  and not exists (
		    select 1 from people p
		    where p.campaign_id = ls.campaign_id
		      and lower(p.linkedin_url) = lower(ls.person_linkedin_url)
		  )
		order by ls.observed_at desc
		limit $3`, campaignID, kind, limit)
	if err != nil {
		return nil, fmt.Errorf("store: unpromoted signals: %w", err)
	}
	defer rows.Close()
	var out []signalstore.Signal
	for rows.Next() {
		var sig signalstore.Signal
		if err := rows.Scan(
			&sig.ID, &sig.CampaignID, &sig.SignalKind, &sig.PersonLinkedInURL, &sig.PersonName, &sig.PersonTitle,
			&sig.CompanyDomain, &sig.CompanyName, &sig.SourceURL, &sig.TextSnippet, &sig.ICPMatch,
			&sig.ObservedAt, &sig.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
	return out, rows.Err()
}

// ── Invite queue & rolling 24h budget ───────────────────────────────────────

// InviteCandidate is one uninvited warm contact eligible for ranking.
type InviteCandidate struct {
	PersonID    string
	Name        string
	Title       string
	LinkedInURL string
	Confidence  int
	CreatedAt   time.Time
	// QualScore is the company's best qualification overall_score (ICP fit).
	// Confidence measures how sure we are the person exists; only this says
	// whether they are worth inviting.
	QualScore int
}

// ListInviteCandidates returns the campaign's warm contacts that carry a
// personal LinkedIn profile and have never been invited - by this campaign OR
// by any other campaign of the same owner (one human is never invited twice
// from one account, regardless of which campaign found them).
//
// Candidates MUST clear the same qualification gate as the manual invite path
// (ContactsForInvite): the company is QUALIFIED/HOT_LEAD and not marked
// not_a_fit. Without this join the automatic path invited any scraped person
// row with a /in/ URL - off-ICP invites crater the accept rate, which is what
// gets an account restricted.
func (s *Store) ListInviteCandidates(ctx context.Context, campaignID string, limit int) ([]InviteCandidate, error) {
	rows, err := s.pool.Query(ctx, `
		select p.id::text, coalesce(p.name, ''), coalesce(p.title, ''), p.linkedin_url,
		       coalesce(p.confidence, 50), p.created_at,
		       coalesce(max(q.overall_score), 0) as qual_score
		from people p
		join companies c      on c.id = p.company_id
		join qualifications q on q.company_id = c.id
		where p.campaign_id = $1
		  and upper(q.decision) in ('QUALIFIED', 'HOT_LEAD')
		  and c.status <> 'not_a_fit'
		  and coalesce(p.linkedin_url, '') like '%/in/%'
		  and p.status not in ('contacted', 'replied', 'meeting_booked')
		  and not exists (
		    select 1
		    from linkedin_invites li
		    join campaigns lc on lc.id = li.campaign_id
		    where lower(li.linkedin_url) = lower(p.linkedin_url)
		      and lc.user_id = (select user_id from campaigns where id = $1)
		  )
		group by p.id, p.name, p.title, p.linkedin_url, p.confidence, p.created_at
		order by qual_score desc, coalesce(p.confidence, 50) desc, p.created_at desc
		limit $2`, campaignID, limit)
	if err != nil {
		return nil, fmt.Errorf("store: list invite candidates: %w", err)
	}
	defer rows.Close()
	var out []InviteCandidate
	for rows.Next() {
		var c InviteCandidate
		if err := rows.Scan(&c.PersonID, &c.Name, &c.Title, &c.LinkedInURL, &c.Confidence, &c.CreatedAt, &c.QualScore); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// QueuedInvite is one nomination written into the invite queue.
type QueuedInvite struct {
	PersonID    string
	LinkedInURL string
	Score       float64
	Rank        int
}

// QueueInvites upserts the ranked top-N as queued invites. Rows that are still
// queued get re-scored (the queue is a standing "current top 10", not FIFO);
// rows already sent/accepted/failed are left untouched.
func (s *Store) QueueInvites(ctx context.Context, campaignID, userID string, nominations []QueuedInvite) error {
	var uid any
	if userID != "" {
		uid = userID
	}
	for _, n := range nominations {
		_, err := s.pool.Exec(ctx, `
			insert into linkedin_invites (campaign_id, user_id, person_id, linkedin_url, status, score, rank)
			values ($1, $2, $3, $4, 'queued', $5, $6)
			on conflict (campaign_id, person_id) do update set
				score = excluded.score, rank = excluded.rank, updated_at = now()
			where linkedin_invites.status = 'queued'`,
			campaignID, uid, n.PersonID, n.LinkedInURL, n.Score, n.Rank)
		if err != nil {
			return fmt.Errorf("store: queue invite %s: %w", n.PersonID, err)
		}
	}
	return nil
}

// RollingInviteAttempts counts invite attempts across ALL of the user's
// campaigns in the trailing 24h - the number the hard cap of 11 gates on.
// Every claimed attempt counts (sent, accepted, failed, skipped): a failed
// browser send may still have acted on LinkedIn, so it is never refunded.
func (s *Store) RollingInviteAttempts(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from linkedin_invites li
		join campaigns c on c.id = li.campaign_id
		where c.user_id = $1
		  and li.sent_at is not null
		  and li.sent_at > now() - interval '24 hours'`, userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: rolling invite attempts: %w", err)
	}
	return n, nil
}

// ClaimedInvite is one invite the window claimed and must now send.
type ClaimedInvite struct {
	InviteID    string
	PersonID    string
	Name        string
	LinkedInURL string
}

// ClaimInviteBudget atomically claims up to `budget` queued invites for the
// campaign, best score first, flipping them to sent with sent_at stamped NOW -
// before the browser acts. Serialized per account via a transaction-scoped
// advisory lock, so concurrent windows (or a manual trigger racing the
// scheduler) can never leak past the rolling cap: the budget is recomputed
// inside the lock.
func (s *Store) ClaimInviteBudget(ctx context.Context, userID, campaignID string, budgetFn func(usedInWindow int) int) ([]ClaimedInvite, int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("store: claim invites begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('li_invites:' || $1::text))`, userID); err != nil {
		return nil, 0, fmt.Errorf("store: claim invites lock: %w", err)
	}
	var used int
	if err := tx.QueryRow(ctx, `
		select count(*)
		from linkedin_invites li
		join campaigns c on c.id = li.campaign_id
		where c.user_id = $1
		  and li.sent_at is not null
		  and li.sent_at > now() - interval '24 hours'`, userID).Scan(&used); err != nil {
		return nil, used, fmt.Errorf("store: claim invites count: %w", err)
	}
	budget := budgetFn(used)
	if budget <= 0 {
		return nil, used, tx.Commit(ctx)
	}

	rows, err := tx.Query(ctx, `
		update linkedin_invites set status = 'sent', sent_at = now(), updated_at = now()
		where id in (
			select li.id from linkedin_invites li
			where li.campaign_id = $1 and li.status = 'queued'
			order by li.score desc nulls last, li.created_at asc
			limit $2
			for update skip locked
		)
		returning id::text, coalesce(person_id::text, ''), linkedin_url`,
		campaignID, budget)
	if err != nil {
		return nil, used, fmt.Errorf("store: claim invites: %w", err)
	}
	var claimed []ClaimedInvite
	for rows.Next() {
		var c ClaimedInvite
		if err := rows.Scan(&c.InviteID, &c.PersonID, &c.LinkedInURL); err != nil {
			rows.Close()
			return nil, used, err
		}
		claimed = append(claimed, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, used, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, used, fmt.Errorf("store: claim invites commit: %w", err)
	}

	// Names are cosmetic (progress labels) - fetched outside the claim txn.
	for i := range claimed {
		if claimed[i].PersonID != "" {
			_ = s.pool.QueryRow(ctx, `select coalesce(name,'') from people where id = $1`,
				claimed[i].PersonID).Scan(&claimed[i].Name)
		}
	}
	return claimed, used, nil
}

// PeekQueuedInvites lists the queued top-N without claiming - the dry-run path.
func (s *Store) PeekQueuedInvites(ctx context.Context, campaignID string, limit int) ([]ClaimedInvite, error) {
	rows, err := s.pool.Query(ctx, `
		select li.id::text, coalesce(li.person_id::text, ''), coalesce(p.name, ''), li.linkedin_url
		from linkedin_invites li
		left join people p on p.id = li.person_id
		where li.campaign_id = $1 and li.status = 'queued'
		order by li.score desc nulls last, li.created_at asc
		limit $2`, campaignID, limit)
	if err != nil {
		return nil, fmt.Errorf("store: peek queued invites: %w", err)
	}
	defer rows.Close()
	var out []ClaimedInvite
	for rows.Next() {
		var c ClaimedInvite
		if err := rows.Scan(&c.InviteID, &c.PersonID, &c.Name, &c.LinkedInURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// FinalizeInvite records the browser outcome for a claimed invite. sent_at is
// deliberately kept on failures/skips - the budget slot stays consumed.
func (s *Store) FinalizeInvite(ctx context.Context, inviteID, status, errMsg string) error {
	var errVal any
	if errMsg != "" {
		errVal = errMsg
	}
	_, err := s.pool.Exec(ctx, `
		update linkedin_invites set status = $2, error = $3, updated_at = now()
		where id = $1`, inviteID, status, errVal)
	if err != nil {
		return fmt.Errorf("store: finalize invite: %w", err)
	}
	return nil
}

// ── Accept detection & the humanized message delay ──────────────────────────

// AcceptCheckInvite is one sent invite due for a connection-status probe.
type AcceptCheckInvite struct {
	InviteID    string
	PersonID    string
	LinkedInURL string
}

// SentInvitesToCheck returns sent invites worth probing for an accept:
// sent within the last 30 days and not probed in the last recheckAfter.
// Oldest-probe-first so every pending invite gets its turn.
func (s *Store) SentInvitesToCheck(ctx context.Context, campaignID string, limit int, recheckAfter time.Duration) ([]AcceptCheckInvite, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, coalesce(person_id::text, ''), linkedin_url
		from linkedin_invites
		where campaign_id = $1
		  and status = 'sent'
		  and sent_at > now() - interval '30 days'
		  and (accept_checked_at is null or accept_checked_at < now() - make_interval(secs => $2))
		order by accept_checked_at asc nulls first
		limit $3`, campaignID, recheckAfter.Seconds(), limit)
	if err != nil {
		return nil, fmt.Errorf("store: sent invites to check: %w", err)
	}
	defer rows.Close()
	var out []AcceptCheckInvite
	for rows.Next() {
		var a AcceptCheckInvite
		if err := rows.Scan(&a.InviteID, &a.PersonID, &a.LinkedInURL); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// PendingAcceptCampaign is one campaign with sent invites worth probing.
type PendingAcceptCampaign struct {
	CampaignID string
	UserID     string
}

// CampaignsWithPendingAccepts returns campaigns running the outbound loop
// (auto-invite on, agent running) that have at least one sent invite due for
// an accept probe - so idle campaigns cost the sweep nothing.
func (s *Store) CampaignsWithPendingAccepts(ctx context.Context) ([]PendingAcceptCampaign, error) {
	rows, err := s.pool.Query(ctx, `
		select distinct a.campaign_id::text, c.user_id::text
		from agents a
		join campaigns c on c.id = a.campaign_id
		where a.status = 'running'
		  and a.linkedin_auto_invite_enabled = true
		  and c.user_id is not null
		  and exists (
		    select 1 from linkedin_invites li
		    where li.campaign_id = a.campaign_id
		      and li.status = 'sent'
		      and li.sent_at > now() - interval '30 days'
		      and (li.accept_checked_at is null or li.accept_checked_at < now() - interval '3 hours')
		  )`)
	if err != nil {
		return nil, fmt.Errorf("store: campaigns with pending accepts: %w", err)
	}
	defer rows.Close()
	var out []PendingAcceptCampaign
	for rows.Next() {
		var c PendingAcceptCampaign
		if err := rows.Scan(&c.CampaignID, &c.UserID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TouchAcceptCheck stamps a probe that found no accept yet.
func (s *Store) TouchAcceptCheck(ctx context.Context, inviteID string) error {
	_, err := s.pool.Exec(ctx, `
		update linkedin_invites set accept_checked_at = now(), updated_at = now()
		where id = $1`, inviteID)
	return err
}

// MarkInviteAccepted flips a sent invite to accepted and schedules the first
// message a humanized 5-10 minutes out (uniform jitter in SQL). The
// status = 'sent' guard makes duplicate detections no-ops, so the same accept
// can never arm two sends.
func (s *Store) MarkInviteAccepted(ctx context.Context, inviteID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update linkedin_invites
		set status = 'accepted',
		    accepted_at = now(),
		    accept_checked_at = now(),
		    message_due_at = now() + make_interval(secs => 300 + floor(random() * 300)),
		    updated_at = now()
		where id = $1 and status = 'sent'`, inviteID)
	if err != nil {
		return false, fmt.Errorf("store: mark invite accepted: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ── Approved-only auto-message dispatch ─────────────────────────────────────

// DueMessage is one accepted invite whose 5-10 minute wait has elapsed,
// joined with its newest APPROVED LinkedIn draft (empty DraftID when the user
// has not approved one yet - the dispatcher then holds and alerts, never sends).
type DueMessage struct {
	InviteID        string
	CampaignID      string
	UserID          string
	PersonID        string
	PersonName      string
	LinkedInURL     string
	DryRun          bool
	DraftID         string
	LinkedInMessage string
}

// DueAcceptedMessages returns accepted invites past message_due_at for agents
// with auto-message enabled, that have not had their first message claimed.
func (s *Store) DueAcceptedMessages(ctx context.Context, limit int) ([]DueMessage, error) {
	rows, err := s.pool.Query(ctx, `
		select distinct on (li.id)
		       li.id::text, li.campaign_id::text, c.user_id::text,
		       coalesce(li.person_id::text, ''), coalesce(p.name, ''), li.linkedin_url,
		       a.linkedin_dry_run,
		       coalesce(om.id::text, ''), coalesce(om.linkedin_message, '')
		from linkedin_invites li
		join campaigns c on c.id = li.campaign_id
		join agents a on a.campaign_id = li.campaign_id
		left join people p on p.id = li.person_id
		left join outreach_messages om
		  on om.campaign_id = li.campaign_id
		 and om.person_id = li.person_id
		 and om.status = 'approved'
		 and coalesce(om.linkedin_message, '') <> ''
		 and om.invite_id is null
		where li.status = 'accepted'
		  and li.message_due_at is not null
		  and li.message_due_at <= now()
		  and a.linkedin_auto_message_on_accept_enabled = true
		  and c.user_id is not null
		  and not exists (
		    select 1 from outreach_messages claimed where claimed.invite_id = li.id
		  )
		order by li.id, om.approved_at desc nulls last
		limit $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: due accepted messages: %w", err)
	}
	defer rows.Close()
	var out []DueMessage
	for rows.Next() {
		var m DueMessage
		if err := rows.Scan(&m.InviteID, &m.CampaignID, &m.UserID, &m.PersonID, &m.PersonName,
			&m.LinkedInURL, &m.DryRun, &m.DraftID, &m.LinkedInMessage); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RollingAutoMessageCount counts auto-sent first messages across the user's
// campaigns in the trailing 24h (each message is a distinct recipient by the
// one-message-per-invite unique index).
func (s *Store) RollingAutoMessageCount(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from outreach_messages om
		join campaigns c on c.id = om.campaign_id
		where c.user_id = $1
		  and om.auto_sent = true
		  and om.sent_at is not null
		  and om.sent_at > now() - interval '24 hours'`, userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: rolling auto message count: %w", err)
	}
	return n, nil
}

// ClaimDraftForInvite links the approved draft to the accepted invite. The
// partial unique index on invite_id plus the invite_id IS NULL guard make this
// the exactly-once anchor: only one caller can ever claim a message for one
// invite, and a claimed draft is never re-dispatched.
func (s *Store) ClaimDraftForInvite(ctx context.Context, draftID, inviteID string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update outreach_messages set invite_id = $2, updated_at = now()
		where id = $1 and invite_id is null and status = 'approved'`,
		draftID, inviteID)
	if err != nil {
		return false, fmt.Errorf("store: claim draft for invite: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// MarkAutoMessageSent finalizes a delivered first message and moves the person
// to contacted.
func (s *Store) MarkAutoMessageSent(ctx context.Context, draftID string) error {
	_, err := s.pool.Exec(ctx, `
		update outreach_messages
		set status = 'sent', sent_at = now(), auto_sent = true, send_error = null, updated_at = now()
		where id = $1`, draftID)
	if err != nil {
		return fmt.Errorf("store: mark auto message sent: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		update people set status = 'contacted', updated_at = now()
		where id = (select person_id from outreach_messages where id = $1)`, draftID)
	if err != nil {
		return fmt.Errorf("store: mark person contacted: %w", err)
	}
	return nil
}

// MarkAutoMessageFailed records a send failure. The draft keeps its claim
// (invite_id stays set) so it is never auto-retried - biased against a double
// DM; the error surfaces in the Outreach UI for a manual decision.
func (s *Store) MarkAutoMessageFailed(ctx context.Context, draftID, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		update outreach_messages set send_error = $2, updated_at = now()
		where id = $1`, draftID, errMsg)
	if err != nil {
		return fmt.Errorf("store: mark auto message failed: %w", err)
	}
	return nil
}

// ── Draft pre-generation & user approval ────────────────────────────────────

// HasLinkedInDraft reports whether the person already has any LinkedIn-channel
// draft (any status), so nomination only generates one once.
func (s *Store) HasLinkedInDraft(ctx context.Context, campaignID, personID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		select exists(
			select 1 from outreach_messages
			where campaign_id = $1 and person_id = $2
			  and coalesce(linkedin_message, '') <> '')`,
		campaignID, personID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: has linkedin draft: %w", err)
	}
	return exists, nil
}

// SaveLinkedInDraft stores a generated first LinkedIn message as
// pending_approval - the user must approve it before it can ever send.
// draft_key li_auto_<person> makes regeneration idempotent.
func (s *Store) SaveLinkedInDraft(ctx context.Context, campaignID, personID, message string) error {
	_, err := s.pool.Exec(ctx, `
		insert into outreach_messages (
			campaign_id, company_id, person_id, draft_key, channel,
			linkedin_message, status, generated_at
		)
		select p.campaign_id, p.company_id, p.id, 'li_auto_' || p.id::text, 'linkedin',
		       $3, 'pending_approval', now()
		from people p
		where p.id = $2 and p.campaign_id = $1
		on conflict (campaign_id, draft_key) where draft_key is not null do nothing`,
		campaignID, personID, message)
	if err != nil {
		return fmt.Errorf("store: save linkedin draft: %w", err)
	}
	return nil
}

// PersonContext is the signal context a first-message draft is written from.
type PersonContext struct {
	Name        string
	Title       string
	CompanyName string
	Reason      string
}

// PersonOutreachContext loads the lead's name/title/company and the "why we
// found them" line recorded at discovery time.
func (s *Store) PersonOutreachContext(ctx context.Context, personID string) (PersonContext, error) {
	var p PersonContext
	err := s.pool.QueryRow(ctx, `
		select coalesce(p.name, ''), coalesce(p.title, ''), coalesce(c.name, ''),
		       coalesce(p.reason_discovered, '')
		from people p
		left join companies c on c.id = p.company_id
		where p.id = $1`, personID).Scan(&p.Name, &p.Title, &p.CompanyName, &p.Reason)
	if err != nil {
		return p, fmt.Errorf("store: person outreach context: %w", err)
	}
	return p, nil
}

// SetOutreachDecision applies the user's review: pending_approval → approved
// or rejected. Any other transition is refused (a sent message can't be
// un-sent, an approved one is re-reviewed only through the UI regenerating).
func (s *Store) SetOutreachDecision(ctx context.Context, messageID string, approve bool) (bool, error) {
	status := "rejected"
	if approve {
		status = "approved"
	}
	tag, err := s.pool.Exec(ctx, `
		update outreach_messages
		set status = $2, approved_at = case when $2 = 'approved' then now() else approved_at end,
		    updated_at = now()
		where id = $1 and status = 'pending_approval'`, messageID, status)
	if err != nil {
		return false, fmt.Errorf("store: set outreach decision: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ── Meter ───────────────────────────────────────────────────────────────────

// OutboundMeter is the dashboard counter pair: attempts used in each rolling
// 24h window against the hard caps (10 invites / 10 messages per account).
type OutboundMeter struct {
	InvitesUsed24h  int `json:"invites_used_24h"`
	InviteCap       int `json:"invite_cap"`
	MessagesUsed24h int `json:"messages_used_24h"`
	MessageCap      int `json:"message_cap"`
	QueueDepth      int `json:"queue_depth"`
}

// GetOutboundMeter reads the rolling windows for the campaign owner.
func (s *Store) GetOutboundMeter(ctx context.Context, campaignID string) (OutboundMeter, error) {
	var m OutboundMeter
	m.InviteCap = 10
	m.MessageCap = 10
	var userID string
	if err := s.pool.QueryRow(ctx, `select user_id::text from campaigns where id = $1`, campaignID).Scan(&userID); err != nil {
		return m, fmt.Errorf("store: meter campaign owner: %w", err)
	}
	var err error
	if m.InvitesUsed24h, err = s.RollingInviteAttempts(ctx, userID); err != nil {
		return m, err
	}
	if m.MessagesUsed24h, err = s.RollingAutoMessageCount(ctx, userID); err != nil {
		return m, err
	}
	if err = s.pool.QueryRow(ctx, `
		select count(*) from linkedin_invites
		where campaign_id = $1 and status = 'queued'`, campaignID).Scan(&m.QueueDepth); err != nil {
		return m, fmt.Errorf("store: meter queue depth: %w", err)
	}
	return m, nil
}

// ExpireStaleInvites soft-removes leads whose connection invitation was never
// accepted within the expiry window. A still-open invite (queued or sent, never
// accepted) whose age past coalesce(sent_at, created_at) exceeds `after` is
// flipped to 'expired', and its person is flagged status='removed' so the lead
// drops out of both Contacts and the Queue. This is a SOFT delete: the ledger
// rows stay for audit and the unique(campaign_id, person_id) invite row keeps
// discovery from re-surfacing the same person. Returns the number of leads
// removed. Runs on the scheduler sweep, so it is safe to call with nothing due.
func (s *Store) ExpireStaleInvites(ctx context.Context, after time.Duration) (int, error) {
	rows, err := s.pool.Query(ctx, `
		with stale as (
			update linkedin_invites li
			set status = 'expired', updated_at = now()
			where li.status in ('queued', 'sent')
			  and li.accepted_at is null
			  and coalesce(li.sent_at, li.created_at) < now() - make_interval(secs => $1)
			returning li.person_id
		)
		update people p
		set status = 'removed', updated_at = now()
		from stale
		where p.id = stale.person_id
		  and stale.person_id is not null
		returning p.id`, after.Seconds())
	if err != nil {
		return 0, fmt.Errorf("store: expire stale invites: %w", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n, rows.Err()
}
