import { getSql } from "../client";
import type { CampaignRow } from "../types";

export const CampaignRepository = {
  async getAll(campaignId?: string): Promise<CampaignRow[]> {
    const sql = getSql();
    return sql<CampaignRow[]>`
      select * from campaigns
      where (${campaignId ?? null}::uuid is null or id = ${campaignId ?? null}::uuid)
      order by created_at desc`;
  },

  async getById(id: string): Promise<CampaignRow | null> {
    const sql = getSql();
    const rows = await sql<CampaignRow[]>`
      select * from campaigns where id = ${id}`;
    return rows[0] ?? null;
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
