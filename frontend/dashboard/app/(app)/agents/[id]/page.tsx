import { notFound } from "next/navigation";
import {
  getAgent,
  getAgentCompanies,
  getAgentContacts,
  getAgentDrafts,
  getAgentActivities,
} from "@/lib/api/agents";
import { AgentWorkspace } from "@/components/agent/AgentWorkspace";

// Agent IDs live in the database, so this page must render on demand — a
// build-time static params list would go stale as campaigns are created.
export const dynamic = "force-dynamic";

export default async function AgentPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const agent = await getAgent(id);
  if (!agent) notFound();

  const companies = await getAgentCompanies(id);
  const contacts = await getAgentContacts(id);
  const drafts = await getAgentDrafts(id);
  const activities = await getAgentActivities(id);

  // Live intent-signal flood removed — user only wants Contacts (unique people).
  // Raw signals stay in linkedin_signals for backend/audit; UI shows Contacts tab.
  return (
    <div className="space-y-6">
      <AgentWorkspace
        agent={agent}
        initialCompanies={companies}
        initialContacts={contacts}
        initialDrafts={drafts}
        initialActivities={activities}
      />
    </div>
  );
}
