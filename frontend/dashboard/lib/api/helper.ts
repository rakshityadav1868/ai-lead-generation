"use server";

import fs from "fs";
import path from "path";
import {
  Agent,
  Company,
  Contact,
  Draft,
  Activity,
  Conversation,
  AgentStatus,
  ContactStatus,
  CompanyStatus,
} from "../data";

// Helper to safely read and parse a JSON file in server-side contexts
export async function readJsonFile(filename: string): Promise<any> {
  const rootPath = "/Users/rakshityadav/Desktop/SASS/ai marketing/ai-lead-generation";
  
  const locations = [
    path.join(rootPath, filename),
    path.join(process.cwd(), filename),
    path.join(process.cwd(), "..", filename),
    path.join(process.cwd(), "..", "..", filename),
  ];

  for (const loc of locations) {
    if (fs.existsSync(loc)) {
      try {
        const content = fs.readFileSync(loc, "utf-8");
        return JSON.parse(content);
      } catch (err) {
        console.error(`Error reading/parsing ${filename} at ${loc}:`, err);
      }
    }
  }

  console.warn(`JSON file ${filename} not found in paths:`, locations);
  return null;
}

// Cached parsed lists
let cachedAgents: Agent[] | null = null;
let cachedCompanies: Company[] | null = null;
let cachedContacts: Contact[] | null = null;
let cachedDrafts: Draft[] | null = null;
let cachedConversations: Conversation[] | null = null;
let cachedActivities: Activity[] | null = null;

export async function getTracerootAgent(): Promise<Agent> {
  const profile = await readJsonFile("business-profile.json") || {};
  const config = await readJsonFile("campaign-config.json") || {};
  const searchPlan = await readJsonFile("lead-search-plan.json") || {};
  const discovery = await readJsonFile("discovery-results.json") || { nodes: {} };
  const peopleRes = await readJsonFile("people-results.json") || { companies: [] };
  const qualified = await readJsonFile("qualified-leads.json") || [];

  const industries = config.ideal_customer?.industries || ["SaaS", "AI Infrastructure"];
  const companySizes = config.ideal_customer?.company_sizes || ["SMB", "Mid Market", "Enterprise"];
  const countries = config.ideal_customer?.countries || ["Global"];
  
  const companiesCount = Object.keys(discovery.nodes || {}).length;
  const peopleCount = (peopleRes.companies || []).reduce((acc: number, c: any) => acc + (c.people?.length || 0), 0);
  const qualifiedCount = qualified.filter((q: any) => q.company?.decision === "QUALIFIED" || q.company?.decision === "HOT_LEAD").length;
  
  // Simulated stats based on actual JSON counts
  const contacted = Math.round(qualifiedCount * 0.55);
  const replies = Math.round(contacted * 0.28);
  const meetings = Math.round(replies * 0.22);

  const icp = `${industries.join(", ")}, ${companySizes.join(" / ")}, ${countries.join(", ")}`;

  return {
    id: "traceroot-agent",
    name: config.metadata?.name || "TraceRoot AI Outreach",
    status: "Running" as AgentStatus,
    icp,
    companiesToday: Math.min(Math.round(companiesCount / 3), 14),
    qualifiedContacts: qualifiedCount,
    lastActivity: "2 min ago",
    healthy: true,
    stats: {
      companies: companiesCount,
      people: peopleCount,
      qualified: qualifiedCount,
      contacted,
      replies,
      meetings,
    },
    settings: {
      website: profile.website_url || "https://traceroot.ai/",
      industries,
      countries,
      companySize: companySizes.join(", "),
      decisionMakers: config.decision_maker_roles || ["Founder", "CTO", "VP Engineering"],
      buyingSignals: config.buying_signals || ["recent_funding", "hiring"],
      competitors: ["OpenTelemetry", "LangSmith", "Arize Phoenix"],
      qualificationRules: searchPlan.qualification_rules || "Must be software developer or SaaS in target sizes, using AI/observability.",
      schedule: "Continuous",
      linkedinAccount: "maya@traceroot.ai",
      llmProvider: "Claude (Anthropic)",
    }
  };
}

export async function processGtmData() {
  if (cachedCompanies && cachedContacts && cachedDrafts && cachedConversations && cachedActivities) {
    return {
      agents: cachedAgents,
      companies: cachedCompanies,
      contacts: cachedContacts,
      drafts: cachedDrafts,
      conversations: cachedConversations,
      activities: cachedActivities,
    };
  }

  const profile = await readJsonFile("business-profile.json") || {};
  const config = await readJsonFile("campaign-config.json") || {};
  const discovery = await readJsonFile("discovery-results.json") || { nodes: {} };
  const peopleRes = await readJsonFile("people-results.json") || { companies: [] };
  const qualified = await readJsonFile("qualified-leads.json") || [];

  const mainAgent = await getTracerootAgent();
  
  // Mock fallback agents to match original UI layout
  const otherAgents: Agent[] = [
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
        website: "https://traceroot.ai/",
        industries: ["Fintech", "Payments", "Lending"],
        countries: ["United States", "Canada"],
        companySize: "50–200 employees",
        decisionMakers: ["Head of Compliance", "VP Operations", "CFO"],
        buyingSignals: ["Hiring compliance", "New market entry", "Series B+"],
        competitors: ["Apollo", "ZoomInfo"],
        qualificationRules: "Regulated fintech with a live product. Skip crypto-only companies.",
        schedule: "Weekdays, 8am–8pm ET",
        linkedinAccount: "maya@traceroot.ai",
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
        website: "https://traceroot.ai/",
        industries: ["Manufacturing", "Industrial automation"],
        countries: ["Germany", "Austria", "Switzerland"],
        companySize: "200+ employees",
        decisionMakers: ["Head of Digital", "COO", "Plant Manager"],
        buyingSignals: ["ERP migration", "Digitization initiative"],
        competitors: ["Cognism"],
        qualificationRules: "Physical-goods manufacturers only.",
        schedule: "Paused",
        linkedinAccount: "maya@traceroot.ai",
        llmProvider: "Claude (Anthropic)",
      },
    }
  ];

  cachedAgents = [mainAgent];

  // Map Companies
  const companiesList: Company[] = [];
  const contactsList: Contact[] = [];
  const draftsList: Draft[] = [];
  const conversationsList: Conversation[] = [];
  const activitiesList: Activity[] = [];

  const discoveryNodes = discovery.nodes || {};
  const peopleCompanies = peopleRes.companies || [];

  peopleCompanies.forEach((c: any, index: number) => {
    // 1. Find discovery node match
    const cleanId = c.company_id.replace("https://www.linkedin.com/company/", "");
    const nodeKey = Object.keys(discoveryNodes).find(
      key => discoveryNodes[key].value === c.company_id || key.includes(cleanId)
    );
    const node = nodeKey ? discoveryNodes[nodeKey] : null;

    // 2. Find qualification match
    const lead = qualified[index] || null;

    const companyName = c.company_name || (node && node.canonical_name) || "Unknown Company";
    const companyId = nodeKey || `co_${cleanId || index}`;
    
    // Status resolution
    let companyStatus: CompanyStatus = "Reviewing";
    if (lead && lead.company) {
      if (lead.company.decision === "QUALIFIED" || lead.company.decision === "HOT_LEAD") {
        companyStatus = "Qualified";
      } else if (lead.company.decision === "DISQUALIFIED") {
        companyStatus = "Not a fit";
      }
    }

    const domain = (node && node.properties?.website) 
      ? node.properties.website.replace("https://", "").replace("http://", "").replace("www.", "") 
      : `${cleanId || "company"}.com`;

    const signals = (lead && lead.company?.buying_signals) 
      ? lead.company.buying_signals.map((sig: string) => ({ label: sig, detail: "Signal matched GTM context", when: "Recently" }))
      : [{ label: "Interest detected", detail: "ICP match verified", when: "Recently" }];

    // Company timeline
    const timeline = [
      { when: "2 days ago", event: "Company discovered via ICP filters" },
      { when: "Yesterday", event: "Website GTM stack analyzed" },
    ];
    if (companyStatus === "Qualified") {
      timeline.push({ when: "Yesterday", event: `Qualified with ${lead?.company?.confidence || 85}% confidence` });
    }

    // Build decisionMakerIds list
    const decisionMakerIds: string[] = [];
    if (c.people && c.people.length > 0) {
      c.people.forEach((p: any) => {
        if (p.id) decisionMakerIds.push(p.id);
      });
    }

    companiesList.push({
      id: companyId,
      name: companyName,
      domain,
      location: (node && node.properties?.headquarters) || "Global",
      industry: (node && node.properties?.industry) || "Technology",
      signal: (lead && lead.company?.buying_signals?.[0]) || "ICP criteria match",
      evidence: (lead && lead.company?.reasoning) || (node && node.properties?.about) || "LinkedIn public info matched.",
      status: companyStatus,
      confidence: (lead && lead.company?.confidence) || 80,
      discoveredAt: "Yesterday",
      agentId: "traceroot-agent",
      profile: {
        description: (node && node.properties?.about) || (node && node.properties?.description) || "No description available.",
        products: (node && node.properties?.specialities) ? node.properties.specialities.split(",").slice(0, 3) : [],
        technologies: (node && node.properties?.technologies) ? node.properties.technologies.split(",").slice(0, 5) : ["Next.js", "TypeScript", "Vercel"],
        signals,
        timeline,
        decisionMakerIds,
      }
    });

    // Map Contacts for this company
    if (c.people && c.people.length > 0) {
      c.people.forEach((p: any, pIndex: number) => {
        const contactId = p.id || `person_${index}_${pIndex}`;
        const initials = p.name.split(" ").map((n: string) => n[0]).join("").toUpperCase().slice(0, 2);
        const tints: ("leaf" | "amber" | "violet")[] = ["leaf", "amber", "violet"];
        const tint = tints[(index + pIndex) % tints.length];

        const emailContact = p.contacts?.find((con: any) => con.type === "email");
        const email = emailContact ? emailContact.value : `${p.name.toLowerCase().replace(/\s+/g, ".")}@${domain}`;

        const linkedinContact = p.contacts?.find((con: any) => con.type === "linkedin");
        const linkedin = linkedinContact ? linkedinContact.value : (p.linkedin || `linkedin.com/in/${cleanId}`);

        // Status logic
        let status: ContactStatus = "Qualified";
        const isBestContact = lead && lead.best_contact && 
          (lead.best_contact.name?.toLowerCase().includes(p.name.toLowerCase()) || p.name.toLowerCase().includes(lead.best_contact.name?.toLowerCase()));

        if (companyStatus === "Qualified") {
          if (isBestContact) {
            status = "Draft Ready";
            // Mock dynamic distribution of states to populate Inbox and Analytics pages
            if ((index + pIndex) % 7 === 0) {
              status = "Replied";
            } else if ((index + pIndex) % 11 === 0) {
              status = "Meeting Booked";
            } else if ((index + pIndex) % 3 === 0) {
              status = "Contacted";
            }
          } else {
            status = "Qualified";
          }
        }

        contactsList.push({
          id: contactId,
          name: p.name,
          initials,
          tint,
          company: companyName,
          role: p.title || "Decision Maker",
          email,
          linkedin,
          confidence: p.confidence || 85,
          why: p.reason_discovered || "Matches decision maker criteria.",
          status,
          agentId: "traceroot-agent",
          foundAt: "Yesterday",
        });

        // 3. Map Drafts if Draft Ready/Replied/etc.
        if (status !== "Qualified" && lead) {
          const draftId = `dr_${contactId}`;
          const firstName = p.name.split(" ")[0];
          
          const subject = lead.explanation?.suggested_outreach_angle 
            ? `AI telemetry for ${companyName} — ${lead.explanation.suggested_outreach_angle}`
            : `Observability instrumentation for ${companyName}`;

          const emailBody = `Hi ${firstName},

Saw ${companyName} matches our ideal customer profile for instrumentation.

${lead.outreach_context || `I noticed your engineering team is scaling. Our platform TraceRoot AI provides zero-configuration OpenTelemetry instrumentation built specifically for tracking AI agents.`}

${lead.explanation?.why_company_qualifies || "We help you capture hallucinations, tool call failures, and latency directly from your traces without code clutter."}

Would you be open to a brief look?

Best,
Alex`;

          const linkedinMessage = `Hi ${firstName} — saw ${companyName} is working on some interesting AI agent tech. We help instrument agent traces using OpenTelemetry. Open to a quick look?`;

          draftsList.push({
            id: draftId,
            contactId,
            subject,
            email: emailBody,
            linkedinMessage,
            why: lead.explanation?.why_person_selected || "Highest ranking technical buyer matching targeting filters."
          });

          // 4. Map Conversations for Replied or Meeting Booked contacts
          if (status === "Replied") {
            conversationsList.push({
              id: `conv_${contactId}`,
              contactId,
              channel: "Email",
              preview: "Interesting timing — can you do Thursday?",
              time: "2 min ago",
              unread: true,
              messages: [
                {
                  from: "scout",
                  text: emailBody,
                  time: "Yesterday, 16:02",
                },
                {
                  from: "them",
                  text: "Interesting timing — can you do Thursday?",
                  time: "2 min ago",
                },
              ],
            });
          } else if (status === "Meeting Booked") {
            conversationsList.push({
              id: `conv_${contactId}`,
              contactId,
              channel: "LinkedIn",
              preview: "Booked a slot for Tuesday, thanks!",
              time: "Yesterday",
              unread: false,
              messages: [
                {
                  from: "scout",
                  text: linkedinMessage,
                  time: "2 days ago",
                },
                {
                  from: "them",
                  text: "Booked a slot for Tuesday, thanks!",
                  time: "Yesterday",
                },
              ],
            });
          }
        }
      });
    }
  });

  mainAgent.stats = {
    companies: companiesList.length,
    people: contactsList.length,
    qualified: companiesList.filter((c) => c.status === "Qualified").length,
    contacted: contactsList.filter((c) => c.status === "Contacted").length,
    replies: contactsList.filter((c) => c.status === "Replied").length,
    meetings: contactsList.filter((c) => c.status === "Meeting Booked").length,
  };
  mainAgent.qualifiedContacts = mainAgent.stats.qualified;

  // Map Activities dynamically from data events
  companiesList.slice(0, 5).forEach((co, idx) => {
    activitiesList.push({
      id: `act_dis_${co.id}`,
      type: "discovered",
      text: "Company discovered",
      detail: `${co.name} (${co.industry}) matches GTM parameters.`,
      time: `${idx * 15 + 5}m ago`,
      agentId: "traceroot-agent",
    });
  });

  contactsList.slice(0, 5).forEach((ct, idx) => {
    activitiesList.push({
      id: `act_dm_${ct.id}`,
      type: "decision-maker",
      text: "Decision maker found",
      detail: `${ct.name} (${ct.role}) at ${ct.company}.`,
      time: `${idx * 20 + 8}m ago`,
      agentId: "traceroot-agent",
    });
  });

  companiesList.filter(c => c.status === "Qualified").slice(0, 5).forEach((co, idx) => {
    activitiesList.push({
      id: `act_qual_${co.id}`,
      type: "qualified",
      text: "Company qualified",
      detail: `${co.name} marked as hot lead with ${co.confidence}% confidence.`,
      time: `${idx * 30 + 12}m ago`,
      agentId: "traceroot-agent",
    });
  });

  draftsList.slice(0, 5).forEach((dr, idx) => {
    const ct = contactsList.find(c => c.id === dr.contactId);
    activitiesList.push({
      id: `act_out_${dr.id}`,
      type: "outreach",
      text: "Outreach draft generated",
      detail: `Draft ready for ${ct ? ct.name : "Contact"} at ${ct ? ct.company : "Company"}.`,
      time: `${idx * 45 + 18}m ago`,
      agentId: "traceroot-agent",
    });
  });

  cachedCompanies = companiesList;
  cachedContacts = contactsList;
  cachedDrafts = draftsList;
  cachedConversations = conversationsList;
  cachedActivities = activitiesList;

  return {
    agents: cachedAgents,
    companies: cachedCompanies,
    contacts: cachedContacts,
    drafts: cachedDrafts,
    conversations: cachedConversations,
    activities: cachedActivities,
  };
}
