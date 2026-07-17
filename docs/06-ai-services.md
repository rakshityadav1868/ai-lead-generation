# AI / LLM services

**Last updated: 2026-07-17**

## Where LLM is used (live)

| Step | Purpose |
|------|---------|
| Business analyze | Website → business profile |
| Campaign strategy / suggest | Positioning / angles |
| ICP generate | Titles, industries, geo, size hints |
| Outreach drafts | Personalized message text (when generation runs) |

Provider selected by `LLM_PROVIDER` + `LLM_MODEL` (OpenRouter, Gemini, DeepSeek). Interface: `internal/business/llm`.

## Where LLM is not used

- Clay people search ranking (Clay’s index + our filters)  
- Invite send / accept (LinkedIn provider)  
- Photo resolution (unavatar)  

## Keys

Never commit keys. `.env` / Railway variables only. See `.env.example`.

## Related

- Onboarding jobs in `cmd/server/*_job.go`  
- [02-workflow.md](02-workflow.md)  
