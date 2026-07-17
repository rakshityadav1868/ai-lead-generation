# Workflow

**Last updated: 2026-07-17**

## User journey

```
Sign up (Supabase)
    → Onboarding
         business (website)
         goals / strategy
         ICP (titles, regions, size, …)
         launch agent
    → Agent workspace
         Lead discovery (Clay, ~14h)
         Contacts list
         Optional: Connect LinkedIn
         Optional: Enable auto-outreach (after warmup)
    → Manual or automated LinkedIn invites / messages
```

There is **no** long “Clay progress” dead-end after launch — user lands on the agent / contacts experience.

## System workflow (happy path)

```
1. Save business + campaign + ICP → Postgres
2. Launch agent → job: Clay export filters from ICP
3. Clay Public API people search
      · job_change (role start ≤150 days)
      · hiring (open roles → ICP people + proof URL)
      · icp_match (Matches your ICP)
      · rotating majority so 30-day plans don’t exhaust one signal
4. Map → PersonLead (photo via unavatar from LI URL)
5. Ingest → people + person_contacts (dedupe by LinkedIn URL)
6. Scheduler: next discovery ~14h later (if sourcing on)
7. Outbound (if LinkedIn connected + flags on):
      nominate top ~10 → invite queue
      claim within daily cap → send invite
      accept probe → draft / send first message (capped)
```

## What the user does vs automation

| Task | Who |
|------|-----|
| Website + goals + ICP edit | User |
| People search | Scout + Clay |
| Review contacts | User |
| First messages (new LI) | User (recommended) |
| Invites/messages at cap | Optional automation |

## Agent settings (current UI)

- Agent name  
- Exclude 1st-degree connections  
- AI generation: language, goal, tone  
- LinkedIn sender connect  
- Google sender: **Coming soon**  

Removed: Review Mode, email-fallback-after-invite.

## Failure modes

| Failure | Behavior |
|---------|----------|
| Clay key missing / invalid | Discovery soft-fails with clear note; agent still exists |
| Clay returns 0 people | Widen ICP / check credits |
| Unavatar 429 | UI monogram fallback |
| LinkedIn not connected | Contacts still fill; no auto invites |
| Auto-outreach on cold account | User responsibility — docs recommend warmup first |
