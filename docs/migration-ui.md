# Dashboard UI migration (scope B)

The dashboard is a Next.js 16 / React 19 app under `src/app`. It replaces the
old Supabase dashboard that lived at `frontend/dashboard`, which is deleted.
The marketing landing page under `frontend/` is a separate app and is untouched.

Server data, auth, billing and API route handlers are scope A (`src/lib/**`,
`src/app/api/**`). This document lists what the UI renders and exactly which
of those symbols it depends on.

## App shell

| File | Role |
| --- | --- |
| `src/app/layout.tsx` | Root HTML. Fonts (Google Sans, Roboto, Geist Mono), dark-only theme, Material Symbols preload, sidebar early-fetch script, `ClerkProvider` (skipped in local mode), `PostHogProvider`, `ToastProvider`, `NavigationFeedback`. Brand metadata is defined inline — the public-site SEO module is not part of this repo. |
| `src/app/globals.css` | Tailwind v4 entry plus the full Material 3 dark token system, component classes (`m3-btn`, `m3-card`, `app-x`, skeleton/transition keyframes). |
| `src/app/icon-font.css`, `icon-font-url.ts` | Self-hosted Material Symbols Outlined subset. The woff2 lives at `public/fonts/material-symbols-outlined.woff2`. |
| `src/app/error.tsx`, `global-error.tsx`, `not-found.tsx` | Error and 404 boundaries. |
| `src/app/sidebar.tsx` | Collapsible primary navigation: Dashboard, Actions, AI Agents, Messages, Leads, plus My Product / API / Settings / Contact. Persists collapse state in `localStorage` under `scout-sidebar-collapsed`; mobile drawer with body scroll lock. |
| `src/app/sidebar-early-fetch.ts` | Inline script that starts the current route's `/api/app/sidebar-data` request during HTML parse, before hydration. |
| `src/app/use-sidebar-resource.ts` | Session-wide cache and React hook over `/api/app/sidebar-data?resource=…`. |
| `src/app/app-page-transition.tsx`, `app-skeletons.tsx` | M3 fade-through between routes; `Skeleton`, `ContentReveal`, `LeadsTableSkeleton`, `OutreachListSkeleton`, `ApiKeyRowsSkeleton`, `LinkedInAccountsSkeleton`. |
| `src/app/toast.tsx`, `navigation-feedback.tsx`, `ai-loading-overlay.tsx` | Toast provider, top-of-page navigation progress bar, blocking overlay for AI calls. |
| `src/app/mobile-header-portal.tsx`, `use-body-scroll-lock.ts`, `use-hydrated.ts` | Mobile app-bar slot and shared hooks. |
| `src/app/workspace-time-zone.tsx` | `WorkspaceTimeZoneProvider` / `useWorkspaceTimeZone`; falls back to the browser zone when the workspace read fails. |
| `src/app/posthog-provider.tsx` | Analytics, dormant unless `NEXT_PUBLIC_POSTHOG_KEY` is set. |
| `src/app/actions.ts` | Every server action the screens call (see table below). |
| `src/app/brand-marks.tsx`, `logo-mark.tsx`, `linkedin-wordmark.tsx`, `agent-brand-icons.tsx` | SVG marks. |
| `src/app/ui/select.tsx`, `ui/text-field.tsx` | M3 form primitives (`Select`, `TextField`, `TextAreaField`). |

## Screens

All routes live in the `(app)` group. `(app)/layout.tsx` gates on Clerk auth
(`auth.protect({ unauthenticatedUrl: "/login" })`), mounts the sidebar, the time
zone provider and the page transition; `(app)/template.tsx` remounts per
navigation for the entrance animation; `(app)/app-data-prefetch.tsx` warms every
sidebar-data resource once per session. Every screen also redirects to
`/upgrade` when `hasActiveSubscription(workspace)` is false.

| Route | Renders | `@/lib` symbols | API routes |
| --- | --- | --- | --- |
| `/dashboard` | Workspace overview: greeting, setup checklist, KPI tiles for leads / agents / campaigns / conversations, LinkedIn inbox summary, average-ticket-size prompt. | `auth`, `getProductProfile`, `listAgents`, `listCampaigns`, `listLinkedInAccounts`, `getWorkspace`, `hasActiveSubscription`, `isLocalMode`, `sumAgentLeadTotals`, types | `/api/app/sidebar-data` |
| `/leads` | Lead table grouped by discovery group: fit score, company, title, filters, search, CSV import, group delete, per-lead detail drawer. | `auth`, `getWorkspace`, `hasActiveSubscription`, `zonedDayKey`, types (`Group`, `LeadPreview`) | `/api/app/sidebar-data` |
| `/agents` | Agent list with status, lead totals, plan limit banner, pause/resume/delete, "New agent" entry point. | `auth`, `getWorkspace`, `listLinkedInAccounts`, `hasActiveSubscription`, `planLimits`, `formatPlanLimit`, `isAtPlanLimit`, `formatZonedDate`, types | `/api/app/sidebar-data` |
| `/agents/new` | Multi-step agent setup wizard: ICP, market signals, competitor URLs, outreach sequence, send window, AI-drafted defaults. | `auth`, `getAgent`, `getWorkspace`, `listLinkedInAccounts`, `hasActiveSubscription`, `planLimits`, types | `/api/website-analysis`, `/api/app/sidebar-data` |
| `/agents/[id]` | Scheduled actions for one agent, rendered through the shared actions dashboard. | `auth`, `getWorkspace`, `listScheduledActions`, `hasActiveSubscription`, types | — |
| `/actions` | Every scheduled action across the workspace: past / today / future grouping, run-now. | `auth`, `getWorkspace`, `listScheduledActions`, `hasActiveSubscription`, `ScheduledAction` | — |
| `/activity` | Permanent redirect to `/actions`. | — | — |
| `/messages` | Unified inbox: conversation list, LinkedIn thread view, reply composer, sender-account switcher. Redirects to `/connect` when no LinkedIn account is linked. | `auth`, `getWorkspace`, `listLinkedInAccounts`, `hasActiveSubscription`, `formatZonedDate`, `formatZonedDateTime`, `zonedDayKey`, types | `/api/app/sidebar-data` |
| `/campaigns`, `/campaigns/new`, `/campaigns/[id]`, `/campaigns/[id]/edit` | Legacy aliases; redirect to the agent equivalents. | — | — |
| `/my-product` | Product profile editor (name, site, value proposition, ICP) with website analysis to prefill it. | `auth`, `getProductProfile`, `getWorkspace`, `hasActiveSubscription`, `ProductProfile` | `/api/website-analysis` |
| `/settings` | Workspace settings: profile, notification email, time zone, daily sending limits, connected LinkedIn accounts, sign-out. | `auth`, `getWorkspace`, `hasActiveSubscription`, `isLocalMode`, `formatZonedDate`, types | `/api/app/sidebar-data`, `/api/local-auth/logout` |
| `/api-keys` | Agent API keys (create / revoke / copy) and the connect guide for MCP clients, autonomous agents and plain REST. | `auth`, `getWorkspace`, `hasActiveSubscription`, `formatZonedDate`, `AgentApiKey` | `/api/agent/v1/mcp`, `/api/agent/v1`, `/api/agent/v1/openapi.json`, `/api/app/sidebar-data` |
| `/contact` | In-app contact form plus operator-configured channels. Local mode shows a self-hosted support note instead. | `auth`, `currentUser`, `getWorkspace`, `hasActiveSubscription`, `isLocalMode` | — |

### sidebar-data resources

`app-data-prefetch.tsx` warms these resource names, and the views read the same
ones through `useSidebarResource`:

`groups,leadPreviews` · `agents,enrollmentPreviews` · `conversations` ·
`linkedinInbox` · `linkedinConnected` · `linkedinAccounts` · `agentApiKeys`

## Server actions

`src/app/actions.ts` is scope B but calls straight into scope A. It exports:

`analyzeWebsiteAction`, `completeOnboardingQuestionsAction`,
`completeSelfHostedOnboardingAction`, `continueWithProductProfileAction`,
`createAgentAndDiscoverLeadsAction`, `createAgentApiKeyAction`,
`createAgentForSetupAction`, `createCampaignAction`, `deleteAgentAction`,
`deleteGroupAction`, `disconnectLinkedInAccountAction`,
`draftAgentSetupAction`, `getSetupProductProfileAction`,
`importLinkedInCsvLeadsAction`, `pauseAgentAction`, `resumeAgentAction`,
`revokeAgentApiKeyAction`, `runScheduledActionNowAction`,
`saveProductProfileAction`, `saveSettingsAction`,
`saveWorkspaceTimeZoneAction`, `sendLinkedInChatMessageAction`,
`setAverageTicketSizeAction`, `submitContactFormAction`, `updateAgentAction`,
`updateAgentForSetupAction`.

It imports from `@/lib/server/auth`, `@/lib/server/data`,
`@/lib/server/subscription`, `@/lib/server/gemini`, `@/lib/server/unipile`,
`@/lib/server/automation`, `@/lib/server/campaign-sequence`,
`@/lib/server/firebase`, `@/lib/server/email`, `@/lib/server/scheduled-actions`,
`@/lib/linkedin-csv` and `@/lib/time-zone`.

## Deliberate deviations from the reference

- **Public-site SEO module.** `src/app/seo.ts` is a marketing-surface file and
  was not copied. `src/app/(app)/page-metadata.ts` provides the neutral
  `createPageMetadata`, `noIndexRobots`, `indexRobots` and `siteUrl` the
  dashboard needs; root metadata is inlined in `src/app/layout.tsx`.
- **Contact identity.** `src/lib/hosted-identity.ts` is excluded. The contact
  screen reads `src/app/(app)/contact/contact-identity.ts` instead, which is
  entirely env-driven — no address, handle or profile URL is hardcoded, and
  unconfigured channels simply do not render.
- **`ask-ai-menu.tsx`** was not copied: its only consumers are landing-page
  files that this repo excludes, and its content is marketing copy.
- Product-name strings all read **Scout**.

## Environment variables read by the UI

| Variable | Used by | Effect when unset |
| --- | --- | --- |
| `NEXT_PUBLIC_SITE_URL` | root metadata, `/api-keys` examples | falls back to `http://localhost:3000` |
| `NEXT_PUBLIC_POSTHOG_KEY`, `NEXT_PUBLIC_POSTHOG_HOST` | `posthog-provider.tsx` | analytics stays off |
| `NEXT_PUBLIC_SUPPORT_EMAIL` / `HOSTED_SUPPORT_EMAIL` | `/contact` | Feedback button hidden |
| `NEXT_PUBLIC_CONTACT_EMAIL` / `HOSTED_CONTACT_EMAIL` | `/contact` | email channel hidden |
| `NEXT_PUBLIC_CONTACT_LINKEDIN_URL` | `/contact` | LinkedIn channel hidden |
| `NEXT_PUBLIC_CONTACT_X_URL` | `/contact` | X channel hidden |
| `NEXT_PUBLIC_CONTACT_TELEGRAM_URL` | `/contact` | Telegram channel hidden |
| `NEXT_PUBLIC_CONTACT_WHOP_URL` | `/contact` | Whop channel hidden |

The `NEXT_PUBLIC_CONTACT_*` variables are new in this repo and should be added
to `.env.example`.
