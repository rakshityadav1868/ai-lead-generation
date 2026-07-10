import { getSql } from "../client";
import type { LeadSearchPlanRow } from "../types";

export const PlannerRepository = {
  // Latest plan for a campaign (or overall when no campaign is given).
  async getLatest(campaignId?: string): Promise<LeadSearchPlanRow | null> {
    const sql = getSql();
    const rows = campaignId
      ? await sql<LeadSearchPlanRow[]>`
          select * from lead_search_plans
          where campaign_id = ${campaignId}
          order by updated_at desc
          limit 1`
      : await sql<LeadSearchPlanRow[]>`
          select * from lead_search_plans
          order by updated_at desc
          limit 1`;
    return rows[0] ?? null;
  },
};
