import { InboxView } from "@/components/InboxView";
import { PageHeader } from "@/components/ui";

export const metadata = { title: "Inbox — Scout" };

export default function InboxPage() {
  return (
    <div className="space-y-8">
      <PageHeader
        title="Inbox"
        subtitle="Email and LinkedIn conversations in one place — your agents draft, you talk."
      />
      <InboxView />
    </div>
  );
}
