"use server";

// Live invite-lifecycle Queue + post-accept Outreach approval, read straight
// from the outbound ledger (linkedin_invites) and the draft store
// (outreach_messages). Two parallel surfaces that mirror the backend loop:
//
//   Queue    - connection invitations moving through queued → sent.
//              queued = "Connection request to be sent"
//              sent   = "Invitation pending"
//   Outreach - accepted invitations only. The first-message draft surfaces
//              here for approval; approving it hands the send to the message
//              dispatcher (≤10 messages / 24h). A lead that never accepts is
//              soft-removed after 5 days by the backend expiry sweep, so it
//              silently drops out of both lists.

import { revalidatePath } from "next/cache";
import { getSql } from "@/lib/db/client";
import { getOnboardingContext } from "@/lib/onboarding/state";
import type { QueueItem, QueueStep, OutreachItem, OutreachMessageStatus } from "./outreachQueue.types";

// ── Queue: connection invitations in flight ──────────────────────────────────

export async function getInviteQueue(agentId: string): Promise<QueueItem[]> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return [];
  const sql = getSql();
  try {
    const rows = await sql<
      {
        invite_id: string;
        status: string;
        rank: number | null;
        confidence: number | null;
        sent_at: string | null;
        person_id: string | null;
        name: string | null;
        title: string | null;
        role: string | null;
        linkedin_url: string | null;
        photo_url: string | null;
        reason_discovered: string | null;
        company_name: string | null;
      }[]
    >`
      select
        li.id::text        as invite_id,
        li.status,
        li.rank,
        coalesce(li.score, p.confidence) as confidence,
        li.sent_at,
        p.id::text         as person_id,
        p.name,
        p.title,
        p.role,
        p.linkedin_url,
        coalesce(nullif(p.photo_url, ''), '') as photo_url,
        p.reason_discovered,
        c.name             as company_name
      from linkedin_invites li
      join agents a       on a.campaign_id = li.campaign_id
      join campaigns camp on camp.id = li.campaign_id
      left join people p    on p.id = li.person_id
      left join companies c on c.id = p.company_id
      where a.id = ${agentId}::uuid
        and camp.user_id = ${ctx.dbUserId}::uuid
        and li.status in ('queued', 'sent')
      order by
        case li.status when 'sent' then 0 else 1 end,
        li.rank asc nulls last,
        li.score desc nulls last,
        li.created_at asc`;

    return rows.map((r) => {
      const step: QueueStep = r.status === "sent" ? "pending" : "to_send";
      return {
        inviteId: r.invite_id,
        personId: r.person_id ?? "",
        name: r.name ?? "Lead",
        role: r.title || r.role || "",
        company: r.company_name ?? "",
        linkedinUrl: r.linkedin_url ?? "",
        photoUrl: r.photo_url ?? "",
        confidence: Number(r.confidence ?? 0),
        signal: r.reason_discovered ?? "",
        rank: r.rank,
        step,
        stepLabel: step === "pending" ? "Invitation pending" : "Connection request to be sent",
        nextStep:
          step === "pending"
            ? "Waiting for them to accept"
            : "Invite sends in the next 24h window",
        sentAt: r.sent_at,
      };
    });
  } catch (err) {
    console.error("[outreachQueue] getInviteQueue failed", err);
    return [];
  }
}

// ── Outreach: post-accept first-message approval ─────────────────────────────

export async function getOutreachApprovals(agentId: string): Promise<OutreachItem[]> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return [];
  const sql = getSql();
  try {
    const rows = await sql<
      {
        invite_id: string;
        invite_status: string;
        accepted_at: string | null;
        person_id: string | null;
        name: string | null;
        title: string | null;
        role: string | null;
        linkedin_url: string | null;
        photo_url: string | null;
        confidence: number | null;
        company_name: string | null;
        message_id: string | null;
        linkedin_message: string | null;
        message_status: string | null;
        send_error: string | null;
        sent_at: string | null;
      }[]
    >`
      select
        li.id::text        as invite_id,
        li.status          as invite_status,
        li.accepted_at,
        p.id::text         as person_id,
        p.name,
        p.title,
        p.role,
        p.linkedin_url,
        coalesce(nullif(p.photo_url, ''), '') as photo_url,
        p.confidence,
        c.name             as company_name,
        om.id::text        as message_id,
        om.linkedin_message,
        om.status          as message_status,
        om.send_error,
        om.sent_at
      from linkedin_invites li
      join agents a       on a.campaign_id = li.campaign_id
      join campaigns camp on camp.id = li.campaign_id
      left join people p    on p.id = li.person_id
      left join companies c on c.id = p.company_id
      left join lateral (
        select m.id, m.linkedin_message, m.status, m.send_error, m.sent_at
        from outreach_messages m
        where m.campaign_id = li.campaign_id
          and m.person_id = li.person_id
          and coalesce(m.linkedin_message, '') <> ''
        order by
          case m.status
            when 'pending_approval' then 0
            when 'approved' then 1
            when 'sent' then 2
            else 3
          end,
          m.created_at desc
        limit 1
      ) om on true
      where a.id = ${agentId}::uuid
        and camp.user_id = ${ctx.dbUserId}::uuid
        and li.status in ('sent', 'accepted')
        -- Sent-but-not-accepted rows only surface once their draft exists, so
        -- the user can pre-approve; accepted rows always surface.
        and (li.status = 'accepted' or coalesce(om.linkedin_message, '') <> '')
      order by
        case li.status when 'accepted' then 0 else 1 end,
        li.accepted_at desc nulls last,
        li.sent_at desc nulls last`;

    return rows.map((r) => {
      let status: OutreachMessageStatus;
      if (!r.message_id || !(r.linkedin_message ?? "").trim()) status = "generating";
      else if (r.send_error) status = "failed";
      else if (r.message_status === "sent") status = "sent";
      else if (r.message_status === "approved") status = "approved";
      else status = "pending_approval";
      return {
        inviteId: r.invite_id,
        personId: r.person_id ?? "",
        name: r.name ?? "Lead",
        role: r.title || r.role || "",
        company: r.company_name ?? "",
        linkedinUrl: r.linkedin_url ?? "",
        photoUrl: r.photo_url ?? "",
        confidence: Number(r.confidence ?? 0),
        connectionAccepted: r.invite_status === "accepted",
        acceptedAt: r.accepted_at,
        messageId: r.message_id,
        message: r.linkedin_message ?? "",
        status,
        sendError: r.send_error,
        sentAt: r.sent_at,
      };
    });
  } catch (err) {
    console.error("[outreachQueue] getOutreachApprovals failed", err);
    return [];
  }
}

// ── Actions ───────────────────────────────────────────────────────────────────

// approveOutreachMessage moves a first-message draft pending_approval → approved.
// The message dispatcher then sends it (≤10 / 24h, exactly once). Scoped to the
// signed-in user's own campaigns so one user can never approve another's draft.
export async function approveOutreachMessage(
  messageId: string
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };
  const sql = getSql();
  try {
    const rows = await sql`
      update outreach_messages m
      set status = 'approved', approved_at = now(), updated_at = now()
      from campaigns camp
      where m.id = ${messageId}::uuid
        and camp.id = m.campaign_id
        and camp.user_id = ${ctx.dbUserId}::uuid
        and m.status = 'pending_approval'
      returning m.id`;
    if (rows.length !== 1) {
      return { ok: false, error: "Draft is no longer pending approval." };
    }
    revalidatePath("/agents/[id]", "page");
    return { ok: true };
  } catch (err) {
    console.error("[outreachQueue] approveOutreachMessage failed", err);
    return { ok: false, error: "Could not approve the message." };
  }
}

// editOutreachMessage rewrites a still-pending first-message draft in place.
export async function editOutreachMessage(
  messageId: string,
  message: string
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };
  const text = (message ?? "").trim();
  if (!text) return { ok: false, error: "Message can't be empty." };
  const sql = getSql();
  try {
    const rows = await sql`
      update outreach_messages m
      set linkedin_message = ${text}, updated_at = now()
      from campaigns camp
      where m.id = ${messageId}::uuid
        and camp.id = m.campaign_id
        and camp.user_id = ${ctx.dbUserId}::uuid
        and m.status = 'pending_approval'
      returning m.id`;
    if (rows.length !== 1) {
      return { ok: false, error: "Draft can't be edited once approved." };
    }
    revalidatePath("/agents/[id]", "page");
    return { ok: true };
  } catch (err) {
    console.error("[outreachQueue] editOutreachMessage failed", err);
    return { ok: false, error: "Could not save the message." };
  }
}
