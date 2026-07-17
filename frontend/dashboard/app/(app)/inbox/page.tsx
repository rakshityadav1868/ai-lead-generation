import { getConversations } from "@/lib/api/inbox";
import { getContacts } from "@/lib/api/contacts";
import { InboxView } from "@/components/InboxView";
import { PageHeader } from "@/components/ui";

export const dynamic = "force-dynamic";

export const metadata = { title: "Inbox - Scout" };

export default async function InboxPage() {
  const conversations = await getConversations();
  const contacts = await getContacts();
  return (
    <div className="space-y-8">
      <PageHeader
        title="Inbox"
        subtitle="Email and LinkedIn conversations in one place - your agents draft, you talk."
      />
      <InboxView initialConversations={conversations} initialContacts={contacts} />
    </div>
  );
}
