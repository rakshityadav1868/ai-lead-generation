import { Plus } from "lucide-react";
import { getAgents } from "@/lib/api/agents";
import { AgentCard } from "@/components/AgentCard";
import { PageHeader } from "@/components/ui";

export const dynamic = "force-dynamic";

export const metadata = { title: "Agents — Scout" };

export default async function AgentsPage() {
  const agents = await getAgents();
  return (
    <div className="space-y-8">
      <PageHeader
        title="Agents"
        subtitle="Each agent prospects one ICP autonomously — discovering companies, qualifying people, and drafting outreach."
        action={
          <button
            type="button"
            className="inline-flex min-h-11 items-center gap-2 rounded-full bg-leaf-600 px-5 text-[14px] font-medium text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.2)] transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
          >
            <Plus className="size-4" strokeWidth={2.2} />
            New Agent
          </button>
        }
      />
      <div className="grid gap-4 md:grid-cols-2">
        {agents.map((agent) => (
          <AgentCard key={agent.id} agent={agent} />
        ))}
      </div>
    </div>
  );
}
