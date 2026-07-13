import { getSql } from "../client";
import type { AgentRow } from "../types";

export const AgentRepository = {
  // Agents with campaign targeting and live counters. Counters that need to be
  // fresh (companies today, contacted) are computed here, never stored.
  async getAll(campaignId?: string): Promise<AgentRow[]> {
    const sql = getSql();
    return sql<AgentRow[]>`
      select
        a.id, a.campaign_id, a.name, a.status, a.healthy, a.health_note,
        a.last_run_at, a.leads_sourcing_enabled, a.companies_processed, a.contacts_found,
        a.qualified_count, a.drafts_generated, a.replies_count, a.meetings_count,
        cp.name                 as campaign_name,
        cp.industries,
        cp.countries,
        cp.company_sizes,
        cp.decision_maker_roles,
        cp.buying_signals,
        cp.exclusions,
        (select count(*) from companies c
          where c.campaign_id = a.campaign_id
            and c.created_at >= date_trunc('day', now()))::int as companies_today,
        (select count(*) from outreach_messages o
          where o.campaign_id = a.campaign_id
            and o.status in ('sent', 'replied'))::int as contacted_count
      from agents a
      join campaigns cp on cp.id = a.campaign_id
      where (${campaignId ?? null}::uuid is null or a.campaign_id = ${campaignId ?? null}::uuid)
      order by a.created_at asc`;
  },
};
