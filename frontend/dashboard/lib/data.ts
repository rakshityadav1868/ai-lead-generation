// Mock workspace data types and interfaces.
// The hardcoded lists have been cleared so that all data is derived from JSON.

export type AgentStatus = "Running" | "Paused";
export type ContactStatus =
  | "Qualified"
  | "Draft Ready"
  | "Contacted"
  | "Replied"
  | "Meeting Booked";
export type CompanyStatus = "Qualified" | "Reviewing" | "Not a fit";

export interface Agent {
  id: string;
  name: string;
  status: AgentStatus;
  icp: string;
  companiesToday: number;
  qualifiedContacts: number;
  lastActivity: string;
  healthy: boolean;
  healthNote?: string;
  // When true (and the agent is Running), the backend re-runs lead sourcing
  // (discovery) automatically on a LinkedIn-safe interval.
  leadsSourcingEnabled: boolean;
  stats: {
    companies: number;
    people: number;
    qualified: number;
    contacted: number;
    replies: number;
    meetings: number;
  };
  settings: {
    website: string;
    industries: string[];
    countries: string[];
    companySize: string;
    decisionMakers: string[];
    buyingSignals: string[];
    competitors: string[];
    qualificationRules: string;
    schedule: string;
    linkedinAccount: string;
    /** True when onboarding LinkedIn li_at / email is present. */
    linkedinConnected: boolean;
    googleAccount: string;
    googleConnected: boolean;
    /** Exclude 1st-degree LinkedIn connections from outreach. */
    excludeFirstDegree: boolean;
    campaignLanguage: string;
    /** warm_conversations | book_demos */
    campaignGoal: "warm_conversations" | "book_demos";
    /** professional | conversational | direct */
    messageTone: "professional" | "conversational" | "direct";
    llmProvider: string;
  };
}

export interface Company {
  id: string;
  name: string;
  domain: string;
  location: string;
  industry: string;
  signal: string;
  evidence: string;
  status: CompanyStatus;
  confidence: number;
  discoveredAt: string;
  agentId: string;
  profile: {
    description: string;
    products: string[];
    technologies: string[];
    signals: {
      label: string;
      detail: string;
      when: string;
    }[];
    timeline: {
      when: string;
      event: string;
    }[];
    decisionMakerIds: string[];
  };
}

export interface Contact {
  id: string;
  name: string;
  initials: string;
  tint: "leaf" | "amber" | "violet";
  /** LinkedIn profile photo URL when available; UI falls back to initials. */
  photoUrl: string;
  company: string;
  role: string;
  email: string;
  linkedin: string;
  linkedinUrl: string;
  confidence: number;
  /**
   * Concrete evidence behind `confidence`, from the LLM scorer. Empty for rows
   * scored by the legacy keyword heuristic, which has no real evidence to cite.
   */
  scoreReasons: string[];
  /** Human reason this person was found (signal + ICP / comment). */
  why: string;
  /** Clean signal label for the SIGNAL column. */
  signal: string;
  status: ContactStatus;
  agentId: string;
  foundAt: string;
  createdAt: string;
  /** Short source channel label (e.g. "Competitor post engagement"). */
  source: string;
  /**
   * Clickable LinkedIn proof link - post they commented on, or their profile
   * when found via people/title search. Never a bare keyword.
   */
  proofUrl: string;
  /** "post" | "profile" | "link" - drives the Proof button label. */
  proofKind: string;
  /** Campaign id for hide/unhide API. */
  campaignId?: string;
  /** Buyer-side classification (Phase 2+). */
  classification?: {
    sellsToType?: string;
    industries?: string[];
    buyerMarketSize?: string;
    salesMotion?: string;
    isSoftware?: boolean;
    buildsOwnTooling?: boolean;
    productCategory?: string;
    productCategoryConfidence?: number;
    confidence?: number;
    reason?: string;
  };
  /** Visibility: visible | auto_hidden | hidden | unhidden */
  visibilityState?: string;
  hideReason?: string;
  hideRule?: string;
  /** True when auto/user hidden (excluded from default list). */
  isHidden?: boolean;
  /** True when Match flagged (e.g. low conf / own tooling) but still shown. */
  classFlag?: boolean;
  /**
   * User-relative relation from product_category matrix:
   * competitor | partner | different_market | normal | unknown
   */
  relation?: string;
  classCompanyId?: string;
}

export interface Draft {
  id: string;
  contactId: string;
  subject: string;
  email: string;
  linkedinMessage: string;
  why: string;
}

export interface Conversation {
  id: string;
  contactId: string;
  channel: "Email" | "LinkedIn";
  preview: string;
  time: string;
  unread: boolean;
  messages: {
    from: "them" | "scout";
    text: string;
    time: string;
  }[];
}

export type ActivityType =
  | "discovered"
  | "signal"
  | "decision-maker"
  | "qualified"
  | "outreach"
  | "approved"
  | "reply";

export interface Activity {
  id: string;
  type: ActivityType;
  text: string;
  detail?: string;
  time: string;
  agentId: string;
}

// Cleared arrays to ensure no demo values are shown as fallback
export const agents: Agent[] = [];
export const companies: Company[] = [];
export const contacts: Contact[] = [];
export const drafts: Draft[] = [];
export const conversations: Conversation[] = [];
export const activities: Activity[] = [];

export const workspaceKpis = {
  activeAgents: 0,
  companiesDiscovered: 0,
  decisionMakers: 0,
  qualifiedContacts: 0,
  draftsReady: 0,
  replies: 0,
};

export const analytics = {
  qualificationRate: 0,
  replyRate: 0,
  meetingRate: 0,
  topSignals: [] as { label: string; count: number }[],
  topIndustries: [] as { label: string; count: number }[],
};

export function contactById(id: string) {
  return contacts.find((c) => c.id === id);
}

export function agentById(id: string) {
  return agents.find((a) => a.id === id);
}
