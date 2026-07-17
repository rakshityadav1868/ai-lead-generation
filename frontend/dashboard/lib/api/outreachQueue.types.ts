// Types + pure helpers for the Queue / Outreach surfaces. Kept out of the
// "use server" module (outreachQueue.ts) because that file may only export
// async server actions — synchronous helpers and types live here instead.

export type QueueStep = "to_send" | "pending";

export type QueueItem = {
  inviteId: string;
  personId: string;
  name: string;
  role: string;
  company: string;
  linkedinUrl: string;
  photoUrl: string;
  confidence: number;
  signal: string;
  rank: number | null;
  step: QueueStep;
  /** Human label for the current step. */
  stepLabel: string;
  /** Next action the loop will take. */
  nextStep: string;
  sentAt: string | null;
};

export type OutreachMessageStatus =
  | "generating"
  | "pending_approval"
  | "approved"
  | "sent"
  | "failed";

export type OutreachItem = {
  inviteId: string;
  personId: string;
  name: string;
  role: string;
  company: string;
  linkedinUrl: string;
  photoUrl: string;
  confidence: number;
  /** true once they accepted the connection; false while the invite is still pending. */
  connectionAccepted: boolean;
  acceptedAt: string | null;
  messageId: string | null;
  message: string;
  status: OutreachMessageStatus;
  sendError: string | null;
  sentAt: string | null;
};

// tint is deterministic per person so a row keeps its color across refreshes.
export type AvatarTint = "leaf" | "amber" | "violet";

export function tintFor(seed: string): AvatarTint {
  const tints: AvatarTint[] = ["leaf", "amber", "violet"];
  let h = 0;
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) >>> 0;
  return tints[h % tints.length];
}

export function initialsFor(name: string): string {
  const parts = (name || "").trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}
