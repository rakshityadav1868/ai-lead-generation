# Railway deploy — exact steps (backend first, then frontend)

No Railway plugin login from this machine. Follow these steps in [railway.app](https://railway.app).

## 0) Repo push

Commit and push `ai-lead-generation` to GitHub (Railway deploys from git).

```bash
cd "ai-lead-generation"
git add -A
git status   # do NOT commit cookies.txt / .env with secrets
git commit -m "Railway Dockerfiles + PORT listen"
git push
```

## 1) New project

1. Railway → **New Project**
2. **Deploy from GitHub repo** → pick this repo
3. You will add **2 services** + optional Postgres (or reuse Supabase)

---

## 2) Backend first (`scout-api`)

1. **Add service** → GitHub repo  
2. **Settings → Root Directory** = `ai-lead-generation`  
   (if monorepo is `ai marketing/ai-lead-generation`, set that path)  
3. **Builder** = Dockerfile (uses root `Dockerfile` + `railway.toml`)  
4. **Variables** (Variables tab) — paste real values:

| Variable | Example / note |
|----------|----------------|
| `DATABASE_URL` | Same Postgres as local (Supabase connection string works) |
| `LLM_PROVIDER` | `openrouter` |
| `LLM_MODEL` | `deepseek/deepseek-v4-flash` |
| `OPENROUTER_API_KEY` | your key |
| `CLAY_API_KEY` or `CLAY_PUBLIC_API_KEY` | Clay public API key |
| `CLAY_MAX_LEADS` | `50` |
| `PROVIDER_DISABLE_BROWSER` | `true` |
| `APP_URL` | (set after frontend has URL) `https://your-dashboard.up.railway.app` |

Optional later:

| Variable | Note |
|----------|------|
| `UNIPILE_API_KEY` | only when you enable LinkedIn connect |
| `UNIPILE_DSN` | Unipile base URL |
| `UNIPILE_NOTIFY_URL` | `https://YOUR-API.up.railway.app/v1/linkedin/connect/notify` |

5. **Settings → Networking → Generate Domain**  
   Copy public URL, e.g. `https://scout-api-production-xxxx.up.railway.app`
6. Deploy → wait green
7. Open: `https://YOUR-API.up.railway.app/v1/health`  
   Expect: `{"status":"ok"}`  
   Migrations run automatically on server start.

**Do not** enable auto-outreach on a new LinkedIn account.

---

## 3) Frontend second (`scout-dashboard`)

1. **Add service** → same GitHub repo  
2. **Root Directory** = `ai-lead-generation/frontend/dashboard`  
3. Dockerfile builder (`frontend/dashboard/Dockerfile`)
4. **Variables**:

| Variable | Value |
|----------|--------|
| `DATABASE_URL` | same as backend |
| `GO_API_URL` | `https://YOUR-API.up.railway.app` (no trailing slash) |
| `NEXT_PUBLIC_GO_API_URL` | same as `GO_API_URL` |
| `NEXT_PUBLIC_SUPABASE_URL` | from Supabase |
| `NEXT_PUBLIC_SUPABASE_ANON_KEY` | from Supabase |
| `NEXT_PUBLIC_APP_URL` | set after this service gets a domain |
| `ENCRYPTION_KEY` | long random string (if you use encrypted fields) |

**Important:** `NEXT_PUBLIC_*` must be available at **build** time.  
Railway: set them as variables, then **Redeploy** so Docker build args pick them up.  
If build still misses them, Settings → Variables → mark for build, or add Docker build args in Railway UI:

- `NEXT_PUBLIC_SUPABASE_URL`
- `NEXT_PUBLIC_SUPABASE_ANON_KEY`
- `NEXT_PUBLIC_GO_API_URL`
- `NEXT_PUBLIC_APP_URL`

5. **Generate Domain** → e.g. `https://scout-dashboard-xxxx.up.railway.app`
6. Set `NEXT_PUBLIC_APP_URL` = that URL → Redeploy frontend
7. Backend: set `APP_URL` = same dashboard URL → Redeploy backend

### Supabase Auth redirect

Supabase → Authentication → URL config:

- Site URL = dashboard Railway URL  
- Redirect URLs include `https://your-dashboard.up.railway.app/**`

---

## 4) Smoke test

1. Open dashboard URL → login  
2. Open agent / contacts  
3. Backend health still OK  
4. Launch / discovery only if Clay key set  
5. **Auto outreach OFF** while warming LinkedIn  

---

## 5) Order reminder

```
Postgres (Supabase) ready
    → deploy backend + health OK
    → deploy frontend with GO_API_URL
    → fix APP_URL / Supabase redirects
```

## Troubleshooting

| Problem | Fix |
|---------|-----|
| Backend crash `DATABASE_URL` | Set var, use Supabase **pooler** or direct URI |
| Frontend build fails on env | Set `NEXT_PUBLIC_*` then **Redeploy** |
| CORS / API fail | `GO_API_URL` must be public https API URL |
| Health 404 | Root Directory wrong; must build `cmd/server` Dockerfile |
| Go version | Dockerfile uses `golang:1.26` matching `go.mod` |
