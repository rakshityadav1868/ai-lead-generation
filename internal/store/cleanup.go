package store

import (
	"context"
	"fmt"
)

// CleanupResult counts rows removed by orphan / full wipe helpers.
type CleanupResult struct {
	WatcherJobs int64
	People      int64
	Companies   int64
	Agents      int64
	Campaigns   int64
	Signals     int64
	Onboarding  int64
	Other       int64
}

// WipeOrphanPipelineData deletes agents/campaigns/jobs/people left behind when
// auth users were removed but cascade did not reach campaign-owned tables
// (e.g. campaign.user_id NULL, or rows created without a user).
//
// Safe rule: if public.users is empty, wipe the entire GTM pipeline.
// If users remain, only delete campaigns with missing/invalid user_id and their children.
func (s *Store) WipeOrphanPipelineData(ctx context.Context) (CleanupResult, error) {
	var userCount int
	if err := s.pool.QueryRow(ctx, `select count(*)::int from users`).Scan(&userCount); err != nil {
		return CleanupResult{}, fmt.Errorf("store: count users: %w", err)
	}
	if userCount == 0 {
		return s.WipeAllPipelineData(ctx)
	}
	// Campaigns whose owner no longer exists (or never had one).
	tag, err := s.pool.Exec(ctx, `
		delete from campaigns c
		where c.user_id is null
		   or not exists (select 1 from users u where u.id = c.user_id)`)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("store: delete orphan campaigns: %w", err)
	}
	// Orphan business profiles without a user.
	_, _ = s.pool.Exec(ctx, `
		delete from business_profiles bp
		where bp.user_id is null
		   or not exists (select 1 from users u where u.id = bp.user_id)`)
	// watcher_jobs / people cascade from campaigns; remaining jobs with bad campaign.
	_, _ = s.pool.Exec(ctx, `
		delete from watcher_jobs w
		where not exists (select 1 from campaigns c where c.id = w.campaign_id)`)
	_, _ = s.pool.Exec(ctx, `
		delete from agents a
		where not exists (select 1 from campaigns c where c.id = a.campaign_id)`)
	return CleanupResult{Campaigns: tag.RowsAffected()}, nil
}

// WipeAllPipelineData removes all discovery/agent data. Call when no app users remain.
func (s *Store) WipeAllPipelineData(ctx context.Context) (CleanupResult, error) {
	var r CleanupResult
	// Order: leaf tables first where cascade may be incomplete.
	steps := []struct {
		name string
		sql  string
		dest *int64
	}{
		{"watcher_jobs", `delete from watcher_jobs`, &r.WatcherJobs},
		{"linkedin_signals", `delete from linkedin_signals`, &r.Signals},
		{"linkedin_invites", `delete from linkedin_invites`, &r.Other},
		{"messages", `delete from messages`, &r.Other},
		{"conversations", `delete from conversations`, &r.Other},
		{"outreach_messages", `delete from outreach_messages`, &r.Other},
		{"qualifications", `delete from qualifications`, &r.Other},
		{"person_contacts", `delete from person_contacts`, &r.Other},
		{"person_evidence", `delete from person_evidence`, &r.Other},
		{"people", `delete from people`, &r.People},
		{"company_buying_signals", `delete from company_buying_signals`, &r.Other},
		{"company_evidence", `delete from company_evidence`, &r.Other},
		{"companies", `delete from companies`, &r.Companies},
		{"agents", `delete from agents`, &r.Agents},
		{"onboarding_jobs", `delete from onboarding_jobs`, &r.Other},
		{"lead_search_plans", `delete from lead_search_plans`, &r.Other},
		{"campaigns", `delete from campaigns`, &r.Campaigns},
		{"onboarding_states", `delete from onboarding_states`, &r.Onboarding},
		{"business_profiles", `delete from business_profiles`, &r.Other},
	}
	for _, st := range steps {
		tag, err := s.pool.Exec(ctx, st.sql)
		if err != nil {
			// Table may not exist in older schemas - skip soft.
			continue
		}
		*st.dest += tag.RowsAffected()
	}
	return r, nil
}
