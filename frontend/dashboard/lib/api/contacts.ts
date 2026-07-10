"use server";

import { processGtmData } from "./helper";

export async function getContacts() {
  const data = await processGtmData();
  return data.contacts || [];
}

export async function getContact(id: string) {
  const contacts = await getContacts();
  return contacts.find((c) => c.id === id) || null;
}
