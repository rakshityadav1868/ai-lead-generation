import { getContacts } from "@/lib/api/contacts";
import { ContactsView } from "@/components/ContactsView";
import { PageHeader } from "@/components/ui";

export const metadata = { title: "Contacts — Scout" };

export default async function ContactsPage() {
  const contacts = await getContacts();
  return (
    <div className="space-y-8">
      <PageHeader
        title="Contacts"
        subtitle="Every qualified decision maker your agents have found, across all campaigns."
      />
      <ContactsView initialContacts={contacts} />
    </div>
  );
}
