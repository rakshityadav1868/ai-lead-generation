// Row types for the GTM pipeline tables (see internal/store/migrations).
// These mirror the database schema; UI-facing shapes live in lib/data.ts and
// are produced by lib/api from these rows.

export interface BusinessProfileRow {
  id: string;
  name: string;
  tagline: string | null;
  description: string | null;
  website_url: string;
  products: unknown[];
  features: unknown[];
  business_model: Record<string, unknown> | null;
  buyer_personas: unknown[];
  target_industries: string[];
  target_company_sizes: string[];
  competitors: string[];
  pain_points: string[];
  use_cases: string[];
  keywords: string[];
  created_at: string;
  updated_at: string;
}

export interface CampaignRow {
  id: string;
  business_profile_id: string | null;
  name: string;
  goal: string;
  industries: string[];
  countries: string[];
  company_sizes: string[];
  decision_maker_roles: string[];
  buying_signals: string[];
  search_filters: Record<string, unknown>;
  exclusions: Record<string, unknown>;
  communication_style: string | null;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface LeadSearchPlanRow {
  id: string;
  campaign_id: string;
  strategy: string | null;
  generator: string | null;
  search_sources: string[];
  target_industries: string[];
  target_company_sizes: string[];
  decision_maker_roles: { title: string; priority?: string }[];
  buying_signals: { id?: string; label: string; weight?: number }[];
  search_queries: unknown[];
  prioritization_rules: unknown[];
  qualification_hints: { attribute?: string; direction?: string; rationale?: string }[];
  max_companies: number | null;
  max_contacts: number | null;
  created_at: string;
}

export interface CompanyRow {
  id: string;
  campaign_id: string;
  graph_node_id: string;
  source_key: string | null;
  name: string;
  website: string | null;
  linkedin_url: string | null;
  description: string | null;
  about: string | null;
  industry: string | null;
  employee_count: string | null;
  headquarters: string | null;
  country: string | null;
  specialities: string | null;
  technologies: string[];
  products: string | null;
  confidence: number | null;
  status: string;
  qualification_status: string;
  discovered_at: string | null;
  created_at: string;
  updated_at: string;
  // joined from qualifications (nullable)
  q_decision: string | null;
  q_confidence: number | null;
  q_reasoning: string | null;
  q_buying_signals: string[] | null;
  q_best_contact_id: string | null;
}

export interface CompanySignalRow {
  company_id: string;
  label: string;
  detail: string | null;
  source: string | null;
}

export interface PersonRow {
  id: string;
  campaign_id: string;
  company_id: string;
  name: string;
  title: string | null;
  role: string | null;
  linkedin_url: string | null;
  photo_url?: string | null;
  email: string | null;
  confidence: number | null;
  /**
   * Concrete reasons behind `confidence`. For Unipile-discovered leads these
   * are the LLM scorer's evidence; for older heuristic leads it is the single
   * "why found" line.
   */
  confidence_reasons: string[] | null;
  /** people.sources labels, e.g. ["unipile"] or ["clay"]. */
  sources: string[] | null;
  reason_discovered: string | null;
  signals: { Kind?: string; Text?: string; url?: string; why?: string; proof?: string; photo?: string }[];
  is_best_contact: boolean;
  status: string;
  created_at: string;
  // joined
  company_name: string;
  company_website: string | null;
  company_status: string;
  company_qualification_status: string;
  /**
   * Best http(s) proof from linkedin_signals for this person (post permalink preferred).
   * Backfills older contacts that only stored a keyword as signal url.
   */
  proof_source_url?: string | null;
  /** Global companyclass id (plat:/dom:/name:). */
  class_company_id?: string | null;
  /** lead_visibility.state: visible | auto_hidden | hidden | unhidden */
  visibility_state?: string | null;
  hide_reason?: string | null;
  hide_rule?: string | null;
  class_sells_to_type?: string | null;
  class_sells_to_industry?: string[] | null;
  class_buyer_market_size?: string | null;
  class_sales_motion?: string | null;
  class_is_software?: boolean | null;
  class_builds_own_tooling?: boolean | null;
  class_product_category?: string | null;
  class_product_category_confidence?: number | null;
  class_confidence?: number | null;
  class_reason?: string | null;
}

export interface QualificationRow {
  id: string;
  campaign_id: string;
  company_id: string;
  best_contact_id: string | null;
  decision: string;
  confidence: number | null;
  company_score: number | null;
  people_score: number | null;
  overall_score: number | null;
  buying_signals: string[];
  negative_signals: string[];
  risk_factors: string[];
  missing_information: string[];
  reasoning: string | null;
  outreach_context: string | null;
  ai_summary: string | null;
  explanation: {
    why_company_qualifies?: string;
    why_person_selected?: string;
    suggested_outreach_angle?: string;
    best_contact?: string;
  } | null;
  decided_at: string;
}

export interface OutreachRow {
  id: string;
  campaign_id: string;
  qualification_id: string | null;
  company_id: string | null;
  person_id: string | null;
  channel: string;
  subject: string | null;
  email_body: string | null;
  linkedin_message: string | null;
  status: string;
  generated_at: string | null;
  created_at: string;
}

export interface AgentRow {
  id: string;
  campaign_id: string;
  name: string;
  status: string;
  healthy: boolean;
  health_note: string | null;
  last_run_at: string | null;
  leads_sourcing_enabled: boolean;
  companies_processed: number;
  contacts_found: number;
  qualified_count: number;
  drafts_generated: number;
  replies_count: number;
  meetings_count: number;
  // joined from campaigns
  campaign_name: string;
  industries: string[];
  countries: string[];
  company_sizes: string[];
  decision_maker_roles: string[];
  buying_signals: string[];
  exclusions: Record<string, unknown>;
  // live aggregates
  companies_today: number;
  contacted_count: number;
}

export interface ConversationRow {
  id: string;
  campaign_id: string;
  person_id: string | null;
  channel: string;
  subject: string | null;
  status: string;
  last_message_at: string | null;
  created_at: string;
  messages: {
    direction: "outbound" | "inbound";
    body: string | null;
    sent_at: string;
  }[];
}
