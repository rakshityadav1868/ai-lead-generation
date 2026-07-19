import { processGtmData } from "@/lib/api/helper";
import { ContactsView } from "@/components/ContactsView";
import { PageHeader } from "@/components/ui";

export const dynamic = "force-dynamic";

export const metadata = { title: "Contacts - Scout" };

export default async function ContactsPage() {
  // One load — previously getContacts() + getAgents() each ran full processGtmData.
  const data = await processGtmData();
  return (
    <div className="space-y-8">
      <PageHeader
        title="Contacts"
        subtitle="Every qualified decision maker your agents have found, across all campaigns."
      />
      <ContactsView
        initialContacts={data.contacts || []}
        initialAgents={data.agents || []}
      />
    </div>
  );
}
