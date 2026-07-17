package store

// End-to-end DB test of the outbound loop invariants against the real
// database (skipped when DATABASE_URL is unset):
//
//   * the invite queue nominates and claims at most 10 per window and never
//     more than 11 attempts per rolling 24h per account;
//   * an accepted invite schedules its message 5-10 minutes out, exactly once;
//   * only a USER-APPROVED draft is dispatchable, and it can be claimed for
//     its invite exactly once.
//
// All rows are created under a throwaway user and deleted (cascade) at the end.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
)

func openTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	LoadDotEnv("../../.env")
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set - skipping DB-backed outbound test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	st, err := OpenFromEnv(ctx)
	if err != nil || st == nil {
		t.Skipf("db unavailable: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st, ctx
}

// seedOutbound creates user → campaign → agent → company → N people with
// LinkedIn URLs, returning ids. Cleanup cascades from the user row.
func seedOutbound(t *testing.T, st *Store, ctx context.Context, people int) (userID, campaignID string, personIDs []string) {
	t.Helper()
	// public.users FKs into Supabase's auth.users (migration 004), so the
	// throwaway identity is seeded there first. Deleting the auth row cascades
	// through users → campaigns → agents/people/invites/outreach.
	email := fmt.Sprintf("outbound-test-%d@example.test", time.Now().UnixNano())
	err := st.pool.QueryRow(ctx, `
		insert into auth.users (id, email) values (gen_random_uuid(), $1) returning id::text`,
		email).Scan(&userID)
	if err != nil {
		t.Skipf("cannot seed auth.users (no service role?): %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.pool.Exec(context.Background(), `delete from auth.users where id = $1`, userID)
	})
	if _, err := st.pool.Exec(ctx, `
		insert into users (id, email, name) values ($1, $2, 'Outbound Test')`, userID, email); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	if err := st.pool.QueryRow(ctx, `
		insert into campaigns (user_id, name) values ($1, 'outbound-test') returning id::text`,
		userID).Scan(&campaignID); err != nil {
		t.Fatalf("seed campaign: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `
		insert into agents (campaign_id, name, status, linkedin_auto_invite_enabled,
			linkedin_auto_message_on_accept_enabled, linkedin_dry_run)
		values ($1, 'outbound-test-agent', 'running', true, true, false)`, campaignID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}

	var companyID string
	if err := st.pool.QueryRow(ctx, `
		insert into companies (campaign_id, graph_node_id, source_key, name, status)
		values ($1, 'outbound_test_co', 'outbound_test_co', 'Outbound Test Co', 'qualified')
		returning id::text`, campaignID).Scan(&companyID); err != nil {
		t.Fatalf("seed company: %v", err)
	}
	// ListInviteCandidates gates on the company being QUALIFIED/HOT_LEAD, so a
	// seeded company without a qualification row yields no candidates at all.
	if _, err := st.pool.Exec(ctx, `
		insert into qualifications (campaign_id, company_id, decision, overall_score)
		values ($1, $2, 'QUALIFIED', 80)`, campaignID, companyID); err != nil {
		t.Fatalf("seed qualification: %v", err)
	}
	for i := 0; i < people; i++ {
		var pid string
		if err := st.pool.QueryRow(ctx, `
			insert into people (campaign_id, company_id, person_key, name, title, linkedin_url, confidence, status)
			values ($1, $2, $3, $4, 'VP Sales', $5, $6, 'qualified')
			returning id::text`,
			campaignID, companyID,
			fmt.Sprintf("outbound_p%d", i), fmt.Sprintf("Test Person %d", i),
			fmt.Sprintf("https://www.linkedin.com/in/outbound-test-%s-%d", userID[:8], i),
			95-i).Scan(&pid); err != nil {
			t.Fatalf("seed person %d: %v", i, err)
		}
		personIDs = append(personIDs, pid)
	}
	return userID, campaignID, personIDs
}

func TestOutboundLoopInvariants(t *testing.T) {
	st, ctx := openTestStore(t)
	userID, campaignID, personIDs := seedOutbound(t, st, ctx, 15)

	// ── Nomination: rank and queue the top 10 of 15 ────────────────────────
	cands, err := st.ListInviteCandidates(ctx, campaignID, 50)
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if len(cands) != 15 {
		t.Fatalf("candidates = %d, want 15", len(cands))
	}
	now := time.Now()
	noms := make([]QueuedInvite, 0, 10)
	for i, c := range cands[:10] {
		noms = append(noms, QueuedInvite{
			PersonID: c.PersonID, LinkedInURL: c.LinkedInURL,
			Score: outbound.Score(c.QualScore, c.Confidence, c.CreatedAt, now), Rank: i + 1,
		})
	}
	if err := st.QueueInvites(ctx, campaignID, userID, noms); err != nil {
		t.Fatalf("queue: %v", err)
	}

	// ── Window 1: claims exactly 10 (window size), not 11 ──────────────────
	claimed, used, err := st.ClaimInviteBudget(ctx, userID, campaignID, outbound.InviteBudget)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if used != 0 || len(claimed) != 10 {
		t.Fatalf("window 1: used=%d claimed=%d, want 0/10", used, len(claimed))
	}

	// ── Window 2 immediately after: hard cap 10/24h - zero headroom ──────
	extra := []QueuedInvite{{
		PersonID: cands[10].PersonID, LinkedInURL: cands[10].LinkedInURL, Score: 50, Rank: 1,
	}, {
		PersonID: cands[11].PersonID, LinkedInURL: cands[11].LinkedInURL, Score: 49, Rank: 2,
	}}
	if err := st.QueueInvites(ctx, campaignID, userID, extra); err != nil {
		t.Fatalf("queue extra: %v", err)
	}
	claimed2, used2, err := st.ClaimInviteBudget(ctx, userID, campaignID, outbound.InviteBudget)
	if err != nil {
		t.Fatalf("claim 2: %v", err)
	}
	if used2 != 10 || len(claimed2) != 0 {
		t.Fatalf("window 2: used=%d claimed=%d, want 10/0 (hard cap 10, no headroom)", used2, len(claimed2))
	}

	// ── Window 3: still at cap, zero budget ──────────────────────────────────
	claimed3, used3, err := st.ClaimInviteBudget(ctx, userID, campaignID, outbound.InviteBudget)
	if err != nil {
		t.Fatalf("claim 3: %v", err)
	}
	if used3 != 10 || len(claimed3) != 0 {
		t.Fatalf("window 3: used=%d claimed=%d, want 10/0", used3, len(claimed3))
	}

	// ── Accept: 5-10 min delay stamped, duplicate accept is a no-op ─────────
	inv := claimed[0]
	ok, err := st.MarkInviteAccepted(ctx, inv.InviteID)
	if err != nil || !ok {
		t.Fatalf("accept: ok=%v err=%v", ok, err)
	}
	var delaySecs float64
	if err := st.pool.QueryRow(ctx, `
		select extract(epoch from (message_due_at - accepted_at))
		from linkedin_invites where id = $1`, inv.InviteID).Scan(&delaySecs); err != nil {
		t.Fatalf("delay read: %v", err)
	}
	if delaySecs < 300 || delaySecs > 600 {
		t.Fatalf("message delay = %.0fs, want within [300s, 600s]", delaySecs)
	}
	if again, _ := st.MarkInviteAccepted(ctx, inv.InviteID); again {
		t.Fatal("duplicate accept must be a no-op")
	}

	// ── Approved-only dispatch ──────────────────────────────────────────────
	// Force the humanized delay to have elapsed.
	if _, err := st.pool.Exec(ctx, `
		update linkedin_invites set message_due_at = now() - interval '1 minute'
		where id = $1`, inv.InviteID); err != nil {
		t.Fatalf("force due: %v", err)
	}

	// Due but NO draft at all → dispatcher sees it with an empty DraftID (hold).
	due, err := st.DueAcceptedMessages(ctx, 50)
	if err != nil {
		t.Fatalf("due: %v", err)
	}
	m := findDue(due, inv.InviteID)
	if m == nil {
		t.Fatal("accepted+due invite missing from dispatch query")
	}
	if m.DraftID != "" {
		t.Fatalf("draft should be empty before approval, got %q", m.DraftID)
	}

	// Pending draft exists → still not dispatchable.
	if err := st.SaveLinkedInDraft(ctx, campaignID, m.PersonID, "Hey - congrats on the new role!"); err != nil {
		t.Fatalf("save draft: %v", err)
	}
	due, _ = st.DueAcceptedMessages(ctx, 50)
	if m2 := findDue(due, inv.InviteID); m2 == nil || m2.DraftID != "" {
		t.Fatalf("pending_approval draft must NOT be dispatchable (got %+v)", m2)
	}

	// User approves → dispatchable exactly once.
	var draftID string
	if err := st.pool.QueryRow(ctx, `
		select id::text from outreach_messages
		where campaign_id = $1 and person_id = $2 and channel = 'linkedin'`,
		campaignID, m.PersonID).Scan(&draftID); err != nil {
		t.Fatalf("draft id: %v", err)
	}
	if ok, err := st.SetOutreachDecision(ctx, draftID, true); err != nil || !ok {
		t.Fatalf("approve: ok=%v err=%v", ok, err)
	}
	due, _ = st.DueAcceptedMessages(ctx, 50)
	m3 := findDue(due, inv.InviteID)
	if m3 == nil || m3.DraftID != draftID || m3.LinkedInMessage == "" {
		t.Fatalf("approved draft should be dispatchable, got %+v", m3)
	}

	first, err := st.ClaimDraftForInvite(ctx, draftID, inv.InviteID)
	if err != nil || !first {
		t.Fatalf("claim draft: ok=%v err=%v", first, err)
	}
	if second, _ := st.ClaimDraftForInvite(ctx, draftID, inv.InviteID); second {
		t.Fatal("second claim must fail - exactly-once anchor broken")
	}
	if err := st.MarkAutoMessageSent(ctx, draftID); err != nil {
		t.Fatalf("mark sent: %v", err)
	}

	// Claimed invite disappears from the dispatch queue.
	due, _ = st.DueAcceptedMessages(ctx, 50)
	if findDue(due, inv.InviteID) != nil {
		t.Fatal("dispatched invite must leave the due queue")
	}

	// Message counts against the rolling message cap; person is contacted.
	if n, _ := st.RollingAutoMessageCount(ctx, userID); n != 1 {
		t.Fatalf("rolling messages = %d, want 1", n)
	}
	var pstatus string
	_ = st.pool.QueryRow(ctx, `
		select p.status from people p
		join outreach_messages om on om.person_id = p.id
		where om.id = $1`, draftID).Scan(&pstatus)
	if pstatus != "contacted" {
		t.Fatalf("person status = %q, want contacted", pstatus)
	}

	// Meter agrees with the ledgers.
	meter, err := st.GetOutboundMeter(ctx, campaignID)
	if err != nil {
		t.Fatalf("meter: %v", err)
	}
	if meter.InvitesUsed24h != 10 || meter.MessagesUsed24h != 1 {
		t.Fatalf("meter = %+v, want invites 10 / messages 1", meter)
	}
	_ = personIDs
}

func findDue(due []DueMessage, inviteID string) *DueMessage {
	for i := range due {
		if due[i].InviteID == inviteID {
			return &due[i]
		}
	}
	return nil
}

// TestInviteCandidatesRespectQualificationGate pins the bug that restricted a
// live account: the automatic path (ListInviteCandidates) skipped the
// qualification join the manual path enforces, so any scraped person row with a
// /in/ URL was queued for an invite - including people at companies that were
// never a fit. Off-ICP invites destroy the accept rate, which is the signal
// LinkedIn acts on.
func TestInviteCandidatesRespectQualificationGate(t *testing.T) {
	st, ctx := openTestStore(t)
	_, campaignID, _ := seedOutbound(t, st, ctx, 2)

	// A second company that is explicitly NOT a fit, with its own person.
	var badCompanyID string
	if err := st.pool.QueryRow(ctx, `
		insert into companies (campaign_id, graph_node_id, source_key, name, status)
		values ($1, 'offricp_co', 'offricp_co', 'Off ICP Hotel', 'not_a_fit')
		returning id::text`, campaignID).Scan(&badCompanyID); err != nil {
		t.Fatalf("seed off-ICP company: %v", err)
	}
	if _, err := st.pool.Exec(ctx, `
		insert into qualifications (campaign_id, company_id, decision, overall_score)
		values ($1, $2, 'DISQUALIFIED', 10)`, campaignID, badCompanyID); err != nil {
		t.Fatalf("seed off-ICP qualification: %v", err)
	}
	// Max confidence: under the old scoring this person sorted to the very top.
	var badPersonID string
	if err := st.pool.QueryRow(ctx, `
		insert into people (campaign_id, company_id, person_key, name, title, linkedin_url, confidence, status)
		values ($1, $2, 'offricp_p', 'Catering Coordinator', 'Sales and Catering Coordinator',
		        'https://www.linkedin.com/in/off-icp-person', 100, 'discovered')
		returning id::text`, campaignID, badCompanyID).Scan(&badPersonID); err != nil {
		t.Fatalf("seed off-ICP person: %v", err)
	}

	cands, err := st.ListInviteCandidates(ctx, campaignID, 50)
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	for _, c := range cands {
		if c.PersonID == badPersonID {
			t.Fatalf("disqualified person %q (%s) reached the invite queue", c.Name, c.Title)
		}
	}
	if len(cands) != 2 {
		t.Fatalf("candidates = %d, want 2 (only the qualified company's people)", len(cands))
	}
}
