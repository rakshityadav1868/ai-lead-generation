import { getSql } from "../client";
import type { PersonRow } from "../types";

export const PeopleRepository = {
  // Every discovered decision maker, with company context joined in.
  async getAll(campaignId?: string): Promise<PersonRow[]> {
    const sql = getSql();
    return sql<PersonRow[]>`
      select
        p.id, p.campaign_id, p.company_id, p.name, p.title, p.role,
        p.linkedin_url,
        coalesce(nullif(p.photo_url, ''), '') as photo_url,
        p.email, p.confidence, p.reason_discovered,
        coalesce(p.confidence_reasons, '{}') as confidence_reasons,
        coalesce(p.sources, '{}') as sources,
        coalesce(p.signals, '[]'::jsonb) as signals,
        p.is_best_contact, p.status, p.created_at,
        c.name                 as company_name,
        c.website              as company_website,
        c.status               as company_status,
        c.qualification_status as company_qualification_status,
        coalesce(c.class_company_id, '') as class_company_id,
        coalesce(lv.state, 'visible') as visibility_state,
        coalesce(lv.reason, '') as hide_reason,
        coalesce(lv.rule, '') as hide_rule,
        cc.sells_to_type as class_sells_to_type,
        cc.sells_to_industry as class_sells_to_industry,
        cc.buyer_market_size as class_buyer_market_size,
        cc.sales_motion as class_sales_motion,
        cc.is_software as class_is_software,
        cc.builds_own_data_tooling as class_builds_own_tooling,
        coalesce(cc.product_category, '') as class_product_category,
        coalesce(cc.product_category_confidence, 0) as class_product_category_confidence,
        cc.confidence as class_confidence,
        coalesce(cc.reason, '') as class_reason,
        (
          select ls.source_url
          from linkedin_signals ls
          where ls.campaign_id = p.campaign_id
            and p.linkedin_url is not null
            and p.linkedin_url <> ''
            and ls.person_linkedin_url = p.linkedin_url
            and ls.source_url ~* '^https?://'
          order by
            case
              when ls.source_url ilike '%/feed/update/%' then 0
              when ls.source_url ilike '%activity:%' then 0
              when ls.source_url ilike '%/posts/%' then 1
              when ls.source_url ilike '%/in/%' then 2
              else 3
            end,
            ls.observed_at desc nulls last
          limit 1
        ) as proof_source_url
      from people p
      join companies c on c.id = p.company_id
      left join lead_visibility lv
        on lv.person_id = p.id and lv.campaign_id = p.campaign_id
      left join company_classification cc
        on cc.company_id = c.class_company_id
      where (${campaignId ?? null}::uuid is null or p.campaign_id = ${campaignId ?? null}::uuid)
        -- Soft-removed leads (invite expired unaccepted) drop out of Contacts.
        and coalesce(p.status, '') <> 'removed'
        -- Contacts must have a real LinkedIn profile URL (no website-only rows).
        and p.linkedin_url is not null
        and btrim(p.linkedin_url) <> ''
        and p.linkedin_url ilike '%/in/%'
      -- Best fit first: the score is now a real LLM judgement of whether this
      -- person's job needs the product, so it is the most useful ordering.
      -- created_at breaks ties so the list stays stable between loads.
      order by p.confidence desc nulls last, p.created_at desc`;
  },
};
