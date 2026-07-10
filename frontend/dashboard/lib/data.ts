// Mock workspace data. Every page reads from here so the product feels
// coherent — the same agents, companies, and people show up everywhere.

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
    llmProvider: string;
  };
}

export const agents: Agent[] = [
  {
    id: "eu-saas",
    name: "EU SaaS Expansion",
    status: "Running",
    icp: "B2B SaaS, 11–50 people, raised seed or Series A, EU + UK",
    companiesToday: 14,
    qualifiedContacts: 38,
    lastActivity: "2 min ago",
    healthy: true,
    stats: {
      companies: 412,
      people: 296,
      qualified: 118,
      contacted: 64,
      replies: 21,
      meetings: 6,
    },
    settings: {
      website: "https://scout.ai",
      industries: ["B2B SaaS", "Developer tools", "Data infrastructure"],
      countries: ["Germany", "France", "Netherlands", "United Kingdom"],
      companySize: "11–50 employees",
      decisionMakers: ["Head of Sales", "VP Growth", "Founder / CEO"],
      buyingSignals: ["Raised funding", "Hiring SDRs", "New product launch"],
      competitors: ["Clay", "Apollo", "Cognism"],
      qualificationRules:
        "Must sell B2B, have an outbound motion or be hiring for one, and show a growth signal in the last 90 days.",
      schedule: "Continuous — pause on weekends",
      linkedinAccount: "maya@scout.ai",
      llmProvider: "Claude (Anthropic)",
    },
  },
  {
    id: "us-fintech",
    name: "US Fintech Outbound",
    status: "Running",
    icp: "Fintech & payments, 50–200 people, US, hiring compliance roles",
    companiesToday: 9,
    qualifiedContacts: 22,
    lastActivity: "11 min ago",
    healthy: false,
    healthNote: "LinkedIn session expired",
    stats: {
      companies: 268,
      people: 187,
      qualified: 74,
      contacted: 41,
      replies: 12,
      meetings: 3,
    },
    settings: {
      website: "https://scout.ai",
      industries: ["Fintech", "Payments", "Lending"],
      countries: ["United States", "Canada"],
      companySize: "50–200 employees",
      decisionMakers: ["Head of Compliance", "VP Operations", "CFO"],
      buyingSignals: ["Hiring compliance", "New market entry", "Series B+"],
      competitors: ["Apollo", "ZoomInfo"],
      qualificationRules:
        "Regulated fintech with a live product. Skip crypto-only companies and agencies.",
      schedule: "Weekdays, 8am–8pm ET",
      linkedinAccount: "maya@scout.ai",
      llmProvider: "Claude (Anthropic)",
    },
  },
  {
    id: "dach-manufacturing",
    name: "DACH Manufacturing",
    status: "Paused",
    icp: "Industrial manufacturers, 200+ people, DACH, digitizing ops",
    companiesToday: 0,
    qualifiedContacts: 9,
    lastActivity: "3 days ago",
    healthy: true,
    stats: {
      companies: 96,
      people: 54,
      qualified: 19,
      contacted: 8,
      replies: 2,
      meetings: 1,
    },
    settings: {
      website: "https://scout.ai",
      industries: ["Manufacturing", "Industrial automation"],
      countries: ["Germany", "Austria", "Switzerland"],
      companySize: "200+ employees",
      decisionMakers: ["Head of Digital", "COO", "Plant Manager"],
      buyingSignals: ["ERP migration", "Digitization initiative", "New plant"],
      competitors: ["Cognism"],
      qualificationRules:
        "Physical-goods manufacturers only. Must show an active digitization or automation initiative.",
      schedule: "Paused",
      linkedinAccount: "maya@scout.ai",
      llmProvider: "Claude (Anthropic)",
    },
  },
];

export interface Contact {
  id: string;
  name: string;
  initials: string;
  tint: "leaf" | "amber" | "violet";
  company: string;
  role: string;
  email: string;
  linkedin: string;
  confidence: number;
  why: string;
  status: ContactStatus;
  agentId: string;
  foundAt: string;
}

export const contacts: Contact[] = [
  {
    id: "c1",
    name: "Maya Lindqvist",
    initials: "ML",
    tint: "leaf",
    company: "Northwind Labs",
    role: "VP Growth",
    email: "maya@northwind.io",
    linkedin: "linkedin.com/in/mayalindqvist",
    confidence: 94,
    why: "Owns outbound at a Series A B2B SaaS that just raised $12M and is hiring SDRs.",
    status: "Draft Ready",
    agentId: "eu-saas",
    foundAt: "18 min ago",
  },
  {
    id: "c2",
    name: "Tomás Ferreira",
    initials: "TF",
    tint: "amber",
    company: "Corely",
    role: "Head of Sales",
    email: "tomas@corely.com",
    linkedin: "linkedin.com/in/tomasferreira",
    confidence: 91,
    why: "Building a 4-person SDR team right now — active buying window for prospecting tools.",
    status: "Contacted",
    agentId: "eu-saas",
    foundAt: "1 h ago",
  },
  {
    id: "c3",
    name: "Priya Raman",
    initials: "PR",
    tint: "violet",
    company: "Quantel",
    role: "Founder & CEO",
    email: "priya@quantel.ai",
    linkedin: "linkedin.com/in/priyaraman",
    confidence: 90,
    why: "Founder-led sales at a 20-person AI startup migrating infra — matches ICP exactly.",
    status: "Replied",
    agentId: "eu-saas",
    foundAt: "3 h ago",
  },
  {
    id: "c4",
    name: "Jonas Weber",
    initials: "JW",
    tint: "leaf",
    company: "Driftstack",
    role: "VP Revenue",
    email: "jonas@driftstack.dev",
    linkedin: "linkedin.com/in/jonasweber",
    confidence: 88,
    why: "New revenue leader (joined 6 weeks ago) — typically rebuilds the outbound stack.",
    status: "Qualified",
    agentId: "eu-saas",
    foundAt: "5 h ago",
  },
  {
    id: "c5",
    name: "Alice Nguyen",
    initials: "AN",
    tint: "amber",
    company: "Fernhill Systems",
    role: "Head of Marketing",
    email: "alice@fernhill.co",
    linkedin: "linkedin.com/in/alicenguyen",
    confidence: 86,
    why: "Launched a new product last week and is under pressure to build pipeline for it.",
    status: "Meeting Booked",
    agentId: "eu-saas",
    foundAt: "Yesterday",
  },
  {
    id: "c6",
    name: "Derek Ross",
    initials: "DR",
    tint: "violet",
    company: "Ledgerline",
    role: "Head of Compliance",
    email: "derek@ledgerline.com",
    linkedin: "linkedin.com/in/derekross",
    confidence: 89,
    why: "Hiring three compliance analysts — the exact signal this agent watches for.",
    status: "Draft Ready",
    agentId: "us-fintech",
    foundAt: "2 h ago",
  },
  {
    id: "c7",
    name: "Sofia Marino",
    initials: "SM",
    tint: "leaf",
    company: "Paylark",
    role: "VP Operations",
    email: "sofia@paylark.com",
    linkedin: "linkedin.com/in/sofiamarino",
    confidence: 84,
    why: "Paylark entered the EU market last month; ops leadership owns vendor selection.",
    status: "Contacted",
    agentId: "us-fintech",
    foundAt: "Yesterday",
  },
  {
    id: "c8",
    name: "Karl Fischer",
    initials: "KF",
    tint: "amber",
    company: "Hexawerk",
    role: "Head of Digital",
    email: "k.fischer@hexawerk.de",
    linkedin: "linkedin.com/in/karlfischer",
    confidence: 82,
    why: "Leading Hexawerk's plant digitization program announced in their annual report.",
    status: "Qualified",
    agentId: "dach-manufacturing",
    foundAt: "3 days ago",
  },
];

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
    signals: { label: string; detail: string; when: string }[];
    timeline: { when: string; event: string }[];
    decisionMakerIds: string[];
  };
}

export const companies: Company[] = [
  {
    id: "northwind",
    name: "Northwind Labs",
    domain: "northwind.io",
    location: "Berlin, DE",
    industry: "B2B SaaS",
    signal: "Raised $12M Series A",
    evidence: "TechCrunch coverage + funding announcement on LinkedIn",
    status: "Qualified",
    confidence: 94,
    discoveredAt: "Today, 09:12",
    agentId: "eu-saas",
    profile: {
      description:
        "Northwind Labs builds a collaboration platform for distributed engineering teams. ~45 people, engineering-led, scaling go-to-market after their Series A.",
      products: ["Northwind Sync", "Northwind Reviews"],
      technologies: ["React", "PostgreSQL", "AWS", "Segment"],
      signals: [
        {
          label: "Raised $12M Series A",
          detail: "Led by Point Nine; press release names GTM expansion as the goal.",
          when: "3 weeks ago",
        },
        {
          label: "Hiring first SDRs",
          detail: "Two SDR roles opened on their careers page.",
          when: "6 days ago",
        },
      ],
      timeline: [
        { when: "09:12", event: "Company discovered via funding signal" },
        { when: "09:14", event: "Website and careers page analyzed" },
        { when: "09:17", event: "Qualified — matches ICP with 94% confidence" },
        { when: "09:21", event: "Decision maker found: Maya Lindqvist, VP Growth" },
        { when: "09:26", event: "Outreach draft generated for review" },
      ],
      decisionMakerIds: ["c1"],
    },
  },
  {
    id: "corely",
    name: "Corely",
    domain: "corely.com",
    location: "Austin, US",
    industry: "Developer tools",
    signal: "Hiring 4 SDRs",
    evidence: "Job postings on LinkedIn + careers page",
    status: "Qualified",
    confidence: 91,
    discoveredAt: "Today, 08:47",
    agentId: "eu-saas",
    profile: {
      description:
        "Corely ships an API observability suite for platform teams. ~30 people, product-led so far, now standing up its first outbound team.",
      products: ["Corely Trace", "Corely Alerts"],
      technologies: ["Go", "ClickHouse", "GCP"],
      signals: [
        {
          label: "Hiring 4 SDRs",
          detail: "Four SDR openings posted within two weeks — new outbound motion.",
          when: "2 weeks ago",
        },
      ],
      timeline: [
        { when: "08:47", event: "Company discovered via hiring signal" },
        { when: "08:52", event: "Qualified — matches ICP with 91% confidence" },
        { when: "09:03", event: "Decision maker found: Tomás Ferreira, Head of Sales" },
      ],
      decisionMakerIds: ["c2"],
    },
  },
  {
    id: "quantel",
    name: "Quantel",
    domain: "quantel.ai",
    location: "Paris, FR",
    industry: "AI infrastructure",
    signal: "Migrating to AWS",
    evidence: "Engineering blog post about infrastructure migration",
    status: "Qualified",
    confidence: 90,
    discoveredAt: "Today, 08:02",
    agentId: "eu-saas",
    profile: {
      description:
        "Quantel provides fine-tuning infrastructure for enterprise ML teams. ~20 people, founder-led sales, growing fast in the EU.",
      products: ["Quantel Tune"],
      technologies: ["Python", "Kubernetes", "AWS"],
      signals: [
        {
          label: "Migrating to AWS",
          detail: "Public engineering post describes replatforming — budget in motion.",
          when: "1 week ago",
        },
      ],
      timeline: [
        { when: "08:02", event: "Company discovered via technology signal" },
        { when: "08:09", event: "Qualified — matches ICP with 90% confidence" },
        { when: "08:15", event: "Decision maker found: Priya Raman, Founder & CEO" },
      ],
      decisionMakerIds: ["c3"],
    },
  },
  {
    id: "driftstack",
    name: "Driftstack",
    domain: "driftstack.dev",
    location: "London, UK",
    industry: "Data infrastructure",
    signal: "Adopted Snowflake",
    evidence: "Snowflake partner directory + tech stack change detected",
    status: "Qualified",
    confidence: 88,
    discoveredAt: "Yesterday, 17:40",
    agentId: "eu-saas",
    profile: {
      description:
        "Driftstack sells reverse-ETL pipelines for revenue teams. ~40 people, recently hired a new VP Revenue.",
      products: ["Driftstack Sync"],
      technologies: ["TypeScript", "Snowflake", "dbt"],
      signals: [
        {
          label: "Adopted Snowflake",
          detail: "Joined the Snowflake partner network — expanding data GTM.",
          when: "2 weeks ago",
        },
        {
          label: "New VP Revenue",
          detail: "Jonas Weber joined from Segment 6 weeks ago.",
          when: "6 weeks ago",
        },
      ],
      timeline: [
        { when: "Yesterday", event: "Company discovered via partner directory" },
        { when: "Yesterday", event: "Qualified — matches ICP with 88% confidence" },
        { when: "Yesterday", event: "Decision maker found: Jonas Weber, VP Revenue" },
      ],
      decisionMakerIds: ["c4"],
    },
  },
  {
    id: "fernhill",
    name: "Fernhill Systems",
    domain: "fernhill.co",
    location: "Toronto, CA",
    industry: "B2B SaaS",
    signal: "Launched new product",
    evidence: "Product Hunt launch + homepage change detected",
    status: "Qualified",
    confidence: 86,
    discoveredAt: "Yesterday, 14:18",
    agentId: "eu-saas",
    profile: {
      description:
        "Fernhill Systems makes procurement software for mid-market companies. ~55 people, launched a new analytics module last week.",
      products: ["Fernhill Procure", "Fernhill Insights"],
      technologies: ["Vue", "MySQL", "Azure"],
      signals: [
        {
          label: "Launched new product",
          detail: "Fernhill Insights launched on Product Hunt — pipeline pressure follows launches.",
          when: "1 week ago",
        },
      ],
      timeline: [
        { when: "Yesterday", event: "Company discovered via launch signal" },
        { when: "Yesterday", event: "Qualified — matches ICP with 86% confidence" },
        { when: "Yesterday", event: "Decision maker found: Alice Nguyen, Head of Marketing" },
      ],
      decisionMakerIds: ["c5"],
    },
  },
  {
    id: "veltra",
    name: "Veltra",
    domain: "veltra.io",
    location: "Stockholm, SE",
    industry: "HR tech",
    signal: "Hiring Head of Sales",
    evidence: "LinkedIn job posting",
    status: "Reviewing",
    confidence: 71,
    discoveredAt: "Today, 10:05",
    agentId: "eu-saas",
    profile: {
      description:
        "Veltra builds onboarding software for hourly workforces. ~25 people. Signal is promising but the ICP match is still being verified.",
      products: ["Veltra Onboard"],
      technologies: ["Rails", "PostgreSQL", "Heroku"],
      signals: [
        {
          label: "Hiring Head of Sales",
          detail: "First sales leadership hire — outbound motion likely follows.",
          when: "4 days ago",
        },
      ],
      timeline: [
        { when: "10:05", event: "Company discovered via hiring signal" },
        { when: "10:07", event: "Under review — verifying B2B motion" },
      ],
      decisionMakerIds: [],
    },
  },
  {
    id: "opsloop",
    name: "Opsloop",
    domain: "opsloop.com",
    location: "Dublin, IE",
    industry: "Agency",
    signal: "Raised seed round",
    evidence: "Crunchbase entry",
    status: "Not a fit",
    confidence: 34,
    discoveredAt: "Today, 07:30",
    agentId: "eu-saas",
    profile: {
      description:
        "Opsloop is a services agency, not a product company — excluded by qualification rules.",
      products: ["Consulting services"],
      technologies: ["WordPress"],
      signals: [
        {
          label: "Raised seed round",
          detail: "Small seed round, but the business is services-based.",
          when: "1 month ago",
        },
      ],
      timeline: [
        { when: "07:30", event: "Company discovered via funding signal" },
        { when: "07:33", event: "Rejected — services agency, fails qualification rules" },
      ],
      decisionMakerIds: [],
    },
  },
];

export interface Draft {
  id: string;
  contactId: string;
  subject: string;
  email: string;
  linkedinMessage: string;
  why: string;
}

export const drafts: Draft[] = [
  {
    id: "d1",
    contactId: "c1",
    subject: "Scaling outbound after the Series A",
    email:
      "Hi Maya,\n\nSaw Northwind just raised its Series A and opened two SDR roles — congrats. Most teams at that stage hit the same wall: the new SDRs spend 70% of their time researching accounts instead of talking to them.\n\nScout runs that research continuously. It found Northwind the same way it would find your prospects — a funding signal, then the right person. Worth a look before the new hires start?\n\n— Alex",
    linkedinMessage:
      "Hi Maya — congrats on the Series A. Noticed you're hiring SDRs; we help new outbound teams skip the account-research grind. Open to a quick look?",
    why:
      "Series A + SDR hiring means outbound is being built right now. The email leads with their timing, not our features, and references the exact signals Scout detected.",
  },
  {
    id: "d2",
    contactId: "c6",
    subject: "Compliance hiring at Ledgerline",
    email:
      "Hi Derek,\n\nThree compliance analyst openings in one month usually means volume is outpacing process. Teams we work with in payments hit this exact point around your size.\n\nScout monitors regulated fintechs for these moments and found Ledgerline through your hiring page. Happy to share what similar teams did next — useful either way.\n\n— Alex",
    linkedinMessage:
      "Hi Derek — saw the compliance analyst roles at Ledgerline. We work with payments teams at exactly this stage; happy to share notes.",
    why:
      "Hiring three compliance analysts is this agent's primary buying signal. The draft names the signal plainly and offers value without a hard pitch.",
  },
  {
    id: "d3",
    contactId: "c4",
    subject: "New revenue stack at Driftstack?",
    email:
      "Hi Jonas,\n\nNew VP Revenue six weeks in usually means the outbound stack is under review. Before you commit to the usual database-plus-sequencer setup, worth seeing what a fully autonomous prospecting layer looks like.\n\nScout found Driftstack through your Snowflake partnership — the same signal-based discovery it would run for you.\n\n— Alex",
    linkedinMessage:
      "Hi Jonas — congrats on the new role at Driftstack. If the outbound stack is under review, I'd love to show you a different approach to prospecting.",
    why:
      "New revenue leaders rebuild tooling in their first quarter. The draft times the message to his tenure and cites the discovery signal as proof of the product.",
  },
];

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

export const activities: Activity[] = [
  {
    id: "a1",
    type: "reply",
    text: "Priya Raman (Quantel) replied",
    detail: "“Interesting timing — can you do Thursday?”",
    time: "2 min ago",
    agentId: "eu-saas",
  },
  {
    id: "a2",
    type: "outreach",
    text: "Outreach drafted for Maya Lindqvist",
    detail: "Northwind Labs · VP Growth",
    time: "9 min ago",
    agentId: "eu-saas",
  },
  {
    id: "a3",
    type: "decision-maker",
    text: "Decision maker found at Ledgerline",
    detail: "Derek Ross · Head of Compliance",
    time: "24 min ago",
    agentId: "us-fintech",
  },
  {
    id: "a4",
    type: "qualified",
    text: "Northwind Labs qualified",
    detail: "94% confidence · matches EU SaaS ICP",
    time: "41 min ago",
    agentId: "eu-saas",
  },
  {
    id: "a5",
    type: "signal",
    text: "Buying signal at Corely",
    detail: "Hiring 4 SDRs — new outbound motion",
    time: "1 h ago",
    agentId: "eu-saas",
  },
  {
    id: "a6",
    type: "discovered",
    text: "Veltra discovered",
    detail: "Stockholm, SE · HR tech",
    time: "1 h ago",
    agentId: "eu-saas",
  },
  {
    id: "a7",
    type: "approved",
    text: "Email approved and sent",
    detail: "Sofia Marino · Paylark",
    time: "2 h ago",
    agentId: "us-fintech",
  },
  {
    id: "a8",
    type: "signal",
    text: "Buying signal at Quantel",
    detail: "Infrastructure migration to AWS",
    time: "3 h ago",
    agentId: "eu-saas",
  },
  {
    id: "a9",
    type: "discovered",
    text: "Opsloop discovered",
    detail: "Rejected — services agency",
    time: "4 h ago",
    agentId: "eu-saas",
  },
  {
    id: "a10",
    type: "qualified",
    text: "Fernhill Systems qualified",
    detail: "86% confidence · product launch signal",
    time: "Yesterday",
    agentId: "eu-saas",
  },
];

export interface Conversation {
  id: string;
  contactId: string;
  channel: "Email" | "LinkedIn";
  preview: string;
  time: string;
  unread: boolean;
  messages: { from: "them" | "scout"; text: string; time: string }[];
}

export const conversations: Conversation[] = [
  {
    id: "m1",
    contactId: "c3",
    channel: "Email",
    preview: "Interesting timing — can you do Thursday?",
    time: "2 min ago",
    unread: true,
    messages: [
      {
        from: "scout",
        text: "Hi Priya — saw the Quantel team is mid-migration to AWS. Most infra teams at your stage end up rebuilding their prospecting stack next. Worth a quick look at how Scout automates it?",
        time: "Yesterday, 16:02",
      },
      {
        from: "them",
        text: "Interesting timing — can you do Thursday?",
        time: "2 min ago",
      },
    ],
  },
  {
    id: "m2",
    contactId: "c5",
    channel: "LinkedIn",
    preview: "Booked a slot for Tuesday, thanks!",
    time: "Yesterday",
    unread: false,
    messages: [
      {
        from: "scout",
        text: "Hi Alice — congrats on the Fernhill Insights launch. Launches usually come with pipeline targets; happy to show how Scout keeps the top of funnel full automatically.",
        time: "2 days ago",
      },
      { from: "them", text: "Booked a slot for Tuesday, thanks!", time: "Yesterday" },
    ],
  },
  {
    id: "m3",
    contactId: "c2",
    channel: "Email",
    preview: "You: Following up on the SDR ramp question…",
    time: "2 days ago",
    unread: false,
    messages: [
      {
        from: "scout",
        text: "Hi Tomás — four SDR openings in two weeks is a serious ramp. Scout can hand your new team qualified accounts from day one instead of week six.",
        time: "4 days ago",
      },
      {
        from: "scout",
        text: "Following up on the SDR ramp question — happy to share the playbook two similar teams used.",
        time: "2 days ago",
      },
    ],
  },
  {
    id: "m4",
    contactId: "c7",
    channel: "LinkedIn",
    preview: "Thanks — forwarding to our ops lead.",
    time: "3 days ago",
    unread: false,
    messages: [
      {
        from: "scout",
        text: "Hi Sofia — saw Paylark's EU expansion announcement. Vendor evaluations usually follow; Scout can map the compliance tooling landscape for you automatically.",
        time: "4 days ago",
      },
      { from: "them", text: "Thanks — forwarding to our ops lead.", time: "3 days ago" },
    ],
  },
];

export const workspaceKpis = {
  activeAgents: agents.filter((a) => a.status === "Running").length,
  companiesDiscovered: agents.reduce((n, a) => n + a.stats.companies, 0),
  decisionMakers: agents.reduce((n, a) => n + a.stats.people, 0),
  qualifiedContacts: agents.reduce((n, a) => n + a.stats.qualified, 0),
  draftsReady: drafts.length,
  replies: agents.reduce((n, a) => n + a.stats.replies, 0),
};

export const analytics = {
  qualificationRate: 34,
  replyRate: 31,
  meetingRate: 9,
  topSignals: [
    { label: "Hiring for sales roles", count: 128 },
    { label: "Raised funding", count: 96 },
    { label: "New product launch", count: 74 },
    { label: "Technology change", count: 58 },
    { label: "Leadership change", count: 41 },
  ],
  topIndustries: [
    { label: "B2B SaaS", count: 212 },
    { label: "Fintech", count: 143 },
    { label: "Developer tools", count: 98 },
    { label: "Data infrastructure", count: 71 },
    { label: "Manufacturing", count: 52 },
  ],
};

export function contactById(id: string) {
  return contacts.find((c) => c.id === id);
}

export function agentById(id: string) {
  return agents.find((a) => a.id === id);
}
