import { getSql } from "../client";
import type { BusinessProfileRow } from "../types";

export const BusinessRepository = {
  // Fetch a specific business profile by ID.
  async getById(id: string): Promise<BusinessProfileRow | null> {
    const sql = getSql();
    const rows = await sql<BusinessProfileRow[]>`
      select * from business_profiles where id = ${id}`;
    return rows[0] ?? null;
  },

  // Latest analyzed business profile (the workspace's own company).
  async getLatest(): Promise<BusinessProfileRow | null> {
    const sql = getSql();
    const rows = await sql<BusinessProfileRow[]>`
      select * from business_profiles
      order by updated_at desc
      limit 1`;
    return rows[0] ?? null;
  },
};
