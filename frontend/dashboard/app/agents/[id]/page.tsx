import { notFound } from "next/navigation";
import {
  getAgent,
  getAgents,
  getAgentCompanies,
  getAgentContacts,
  getAgentDrafts,
  getAgentActivities,
} from "@/lib/api/agents";
import { AgentWorkspace } from "@/components/agent/AgentWorkspace";

export async function generateStaticParams() {
  const agents = await getAgents();
  return agents.map((a) => ({ id: a.id }));
}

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

  return (
    <AgentWorkspace
      agent={agent}
      initialCompanies={companies}
      initialContacts={contacts}
      initialDrafts={drafts}
      initialActivities={activities}
    />
  );
}
