"use server";

import { processGtmData } from "./helper";

export async function getConversations() {
  const data = await processGtmData();
  return data.conversations || [];
}

export async function getConversation(id: string) {
  const conversations = await getConversations();
  return conversations.find((c) => c.id === id) || null;
}
