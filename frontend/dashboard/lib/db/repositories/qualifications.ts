import { getSql } from "../client";
import type { QualificationRow } from "../types";

export const QualificationRepository = {
  async getAll(): Promise<QualificationRow[]> {
    const sql = getSql();
    return sql<QualificationRow[]>`
      select * from qualifications
      order by decided_at desc`;
  },
};
