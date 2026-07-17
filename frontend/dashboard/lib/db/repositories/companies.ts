import { getSql } from "../client";
import type { CompanyRow, CompanySignalRow } from "../types";

export const CompanyRepository = {
  // All discovered companies with their qualification (when scored) joined in.
  // Companies created only as stubs for people-matching still appear - they are
  // real pipeline output.
  async getAll(campaignId?: string): Promise<CompanyRow[]> {
    const sql = getSql();
    return sql<CompanyRow[]>`
      select
        c.*,
        q.decision        as q_decision,
        q.confidence      as q_confidence,
        q.reasoning       as q_reasoning,
        q.buying_signals  as q_buying_signals,
        q.best_contact_id as q_best_contact_id
      from companies c
      left join qualifications q on q.company_id = c.id
      where (${campaignId ?? null}::uuid is null or c.campaign_id = ${campaignId ?? null}::uuid)
      order by c.created_at desc`;
  },

  async getSignals(campaignId?: string): Promise<CompanySignalRow[]> {
    const sql = getSql();
    return sql<CompanySignalRow[]>`
      select s.company_id, s.label, s.detail, s.source
      from company_buying_signals s
      join companies c on c.id = s.company_id
      where (${campaignId ?? null}::uuid is null or c.campaign_id = ${campaignId ?? null}::uuid)
      order by s.created_at asc`;
  },
};
