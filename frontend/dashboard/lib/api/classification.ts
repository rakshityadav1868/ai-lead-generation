"use server";

import { revalidatePath } from "next/cache";
import { getOnboardingContext } from "../onboarding/state";

const GO_API_URL = (
  process.env.GO_API_URL ||
  process.env.NEXT_PUBLIC_GO_API_URL ||
  "http://127.0.0.1:8090"
).replace(/\/$/, "");

async function goJSON(url: string, init?: RequestInit) {
  const res = await fetch(`${GO_API_URL}${url}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers || {}),
    },
    cache: "no-store",
  });
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new Error(text || `HTTP ${res.status}`);
  }
  return res.json();
}

export type HideSummary = {
  total: number;
  by_rule: Record<string, number>;
  lines: string[];
};

/** Banner data: how many leads are hidden and why. */
export async function getClassificationSummary(campaignId?: string): Promise<{
  hidden: HideSummary;
  filter_enabled: boolean;
} | null> {
  try {
    const ctx = await getOnboardingContext();
    const id = campaignId || ctx?.campaignId;
    if (!id) return null;
    return await goJSON(`/v1/classification/summary?campaign_id=${encodeURIComponent(id)}`);
  } catch {
    return null;
  }
}

export async function unhideContact(personId: string, campaignId?: string) {
  const ctx = await getOnboardingContext();
  if (!ctx) throw new Error("No onboarding context found");
  const id = campaignId || ctx.campaignId;
  if (!id || !personId) throw new Error("missing campaign or person");
  await goJSON("/v1/classification/unhide", {
    method: "POST",
    body: JSON.stringify({
      user_id: ctx.dbUserId,
      campaign_id: id,
      person_id: personId,
    }),
  });
  revalidatePath("/contacts");
  revalidatePath("/agents");
  return { ok: true as const };
}

export async function hideContact(personId: string, reason?: string, campaignId?: string) {
  const ctx = await getOnboardingContext();
  if (!ctx) throw new Error("No onboarding context found");
  const id = campaignId || ctx.campaignId;
  if (!id || !personId) throw new Error("missing campaign or person");
  await goJSON("/v1/classification/hide", {
    method: "POST",
    body: JSON.stringify({
      user_id: ctx.dbUserId,
      campaign_id: id,
      person_id: personId,
      reason: reason || "manually hidden by user",
    }),
  });
  revalidatePath("/contacts");
  revalidatePath("/agents");
  return { ok: true as const };
}

export async function reapplyClassification(campaignId?: string) {
  const ctx = await getOnboardingContext();
  const id = campaignId || ctx?.campaignId;
  if (!id) throw new Error("missing campaign");
  const out = await goJSON("/v1/classification/reapply", {
    method: "POST",
    body: JSON.stringify({ campaign_id: id }),
  });
  revalidatePath("/contacts");
  return out as { hidden: number; surfaced: number };
}

export async function setProductCategory(productCategory: string, campaignId?: string) {
  const ctx = await getOnboardingContext();
  const id = campaignId || ctx?.campaignId;
  if (!id) throw new Error("missing campaign");
  await goJSON("/v1/classification/product-category", {
    method: "POST",
    body: JSON.stringify({ campaign_id: id, product_category: productCategory }),
  });
  revalidatePath("/contacts");
  revalidatePath("/agents");
  revalidatePath("/onboarding/goals");
  return { ok: true as const };
}

/** label: competitor | not_competitor | partner */
export async function correctRelation(
  personId: string,
  label: "competitor" | "not_competitor" | "partner",
  campaignId?: string,
) {
  const ctx = await getOnboardingContext();
  if (!ctx) throw new Error("No onboarding context found");
  const id = campaignId || ctx.campaignId;
  if (!id || !personId) throw new Error("missing campaign or person");
  await goJSON("/v1/classification/correct", {
    method: "POST",
    body: JSON.stringify({
      user_id: ctx.dbUserId,
      campaign_id: id,
      person_id: personId,
      label,
    }),
  });
  revalidatePath("/contacts");
  return { ok: true as const };
}

export const PRODUCT_CATEGORY_OPTIONS = [
  { value: "lead_generation", label: "Lead generation / prospecting" },
  { value: "sales_engagement", label: "Sales engagement / dialer / sequences" },
  { value: "data_enrichment", label: "Data enrichment / contact data" },
  { value: "crm", label: "CRM" },
  { value: "sales_intelligence", label: "Sales intelligence / intent" },
  { value: "marketing_automation", label: "Marketing automation" },
  { value: "customer_support", label: "Customer support / success" },
  { value: "recruiting_ats", label: "Recruiting / ATS" },
  { value: "analytics_bi", label: "Analytics / BI" },
  { value: "payments_billing", label: "Payments / billing" },
  { value: "project_management", label: "Project management" },
  { value: "security_compliance", label: "Security / compliance" },
  { value: "devtools", label: "Developer tools" },
  { value: "vertical_saas", label: "Vertical SaaS (industry-specific)" },
  { value: "services_agency", label: "Services / agency" },
  { value: "other", label: "Other" },
] as const;
