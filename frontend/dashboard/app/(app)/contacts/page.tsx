import { getContacts } from "@/lib/api/contacts";
import { getAgents } from "@/lib/api/agents";
import { ContactsView } from "@/components/ContactsView";
import { PageHeader } from "@/components/ui";

export const dynamic = "force-dynamic";

export const metadata = { title: "Contacts - Scout" };

export default async function ContactsPage() {
  const contacts = await getContacts();
  const agents = await getAgents();
  return (
    <div className="space-y-8">
      <PageHeader
        title="Contacts"
        subtitle="Every qualified decision maker your agents have found, across all campaigns."
      />
      <ContactsView initialContacts={contacts} initialAgents={agents} />
    </div>
  );
}
