import { getSql } from "../client";
import type { ConversationRow } from "../types";

export const InboxRepository = {
  // Conversations with their messages aggregated newest-last.
  async getAll(): Promise<ConversationRow[]> {
    const sql = getSql();
    return sql<ConversationRow[]>`
      select
        cv.id, cv.campaign_id, cv.person_id, cv.channel, cv.subject,
        cv.status, cv.last_message_at, cv.created_at,
        coalesce(
          (select json_agg(json_build_object(
              'direction', m.direction,
              'body', m.body,
              'sent_at', m.sent_at
            ) order by m.sent_at asc)
           from conversation_messages m
           where m.conversation_id = cv.id),
          '[]'::json
        ) as messages
      from conversations cv
      order by coalesce(cv.last_message_at, cv.created_at) desc`;
  },
};
