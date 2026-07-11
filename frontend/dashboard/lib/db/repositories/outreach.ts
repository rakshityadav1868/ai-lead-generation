import { getSql } from "../client";
import type { OutreachRow } from "../types";

export const OutreachRepository = {
  async getAll(campaignId?: string): Promise<OutreachRow[]> {
    const sql = getSql();
    return sql<OutreachRow[]>`
      select
        id, campaign_id, qualification_id, company_id, person_id, channel,
        subject, email_body, linkedin_message, status, generated_at, created_at
      from outreach_messages
      where (${campaignId ?? null}::uuid is null or campaign_id = ${campaignId ?? null}::uuid)
      order by created_at desc`;
  },
};
