import { getSql } from "../client";
import type { CampaignRow } from "../types";

export const CampaignRepository = {
  async getAll(): Promise<CampaignRow[]> {
    const sql = getSql();
    return sql<CampaignRow[]>`
      select * from campaigns
      order by created_at desc`;
  },

  async getLatest(): Promise<CampaignRow | null> {
    const sql = getSql();
    const rows = await sql<CampaignRow[]>`
      select * from campaigns
      order by updated_at desc
      limit 1`;
    return rows[0] ?? null;
  },
};
