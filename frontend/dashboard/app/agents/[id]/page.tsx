import { notFound } from "next/navigation";
import { agentById, agents } from "@/lib/data";
import { AgentWorkspace } from "@/components/agent/AgentWorkspace";

export function generateStaticParams() {
  return agents.map((a) => ({ id: a.id }));
}

export default async function AgentPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const agent = agentById(id);
  if (!agent) notFound();

  return <AgentWorkspace agent={agent} />;
}
