import { getSql } from "../client";
import type { QualificationRow } from "../types";

export const QualificationRepository = {
  async getAll(campaignId?: string): Promise<QualificationRow[]> {
    const sql = getSql();
    return sql<QualificationRow[]>`
      select * from qualifications
      where (${campaignId ?? null}::uuid is null or campaign_id = ${campaignId ?? null}::uuid)
      order by decided_at desc`;
  },
};
