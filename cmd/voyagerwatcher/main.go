// Command voyagerwatcher is the LinkedIn intent signal poller.
//
// Production model (user-cookie isolation):
//   - Each campaign runs only on its owner's onboarding li_at
//   - Per-HTTP pacing (default 45-90s) + daily GET budget (default 80)
//   - Scale = more users with their own sessions, never zero gap on one login
//   - Platform BACKUP cookies are opt-in only (VOYAGER_USE_ENV_COOKIES=1)
//
// Usage:
//
//	# Continuous (daemon)
//	go run ./cmd/voyagerwatcher
//
//	# One production batch (cron-friendly)
//	go run ./cmd/voyagerwatcher -batch
//
//	# One tick only
//	go run ./cmd/voyagerwatcher -once
//
// Env (safe defaults):
//
//	VOYAGER_BATCH_TARGET_LEADS=35
//	VOYAGER_BATCH_MAX_HOURS=1
//	VOYAGER_BATCH_INTERVAL_HOURS=8
//	VOYAGER_FORCE_BATCH=1
//	VOYAGER_DAILY_READS=120
//	VOYAGER_DAILY_SEARCHES=10
//	VOYAGER_MONTHLY_SEARCHES=240
//	VOYAGER_MIN_GAP_SEC=20
//	VOYAGER_MAX_GAP_SEC=35
//	VOYAGER_BURST_CAP=24
//	VOYAGER_JOBS_PER_TICK=2
//	VOYAGER_MAX_POSTS=2
//	VOYAGER_USE_ENV_COOKIES=0
//	VOYAGER_JOB_CHANGE_MAX_DAYS=150
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	once := flag.Bool("once", false, "run one tick and exit")
	batch := flag.Bool("batch", false, "run one production batch (target leads or max hours) then exit")
	dry := flag.Bool("dry", false, "force dry poller (no LinkedIn HTTP)")
	targetLeads := flag.Int("target-leads", 0, "batch: stop after this many ICP warm leads (0=env/default 35)")
	maxHours := flag.Float64("max-hours", 0, "batch: max hours of work then stop (0=env/default 1); next run after 8h")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	store.LoadDotEnv(".env")

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var (
		repo signalstore.Repository
		st   *store.Store
	)
	st, openErr := store.OpenFromEnv(ctx)
	if openErr != nil {
		log.Error("database open failed", "err", openErr)
		os.Exit(1)
	}
	if st != nil {
		defer st.Close()
		if err := st.Migrate(ctx); err != nil {
			log.Error("migrate failed", "err", err)
			os.Exit(1)
		}
		// After account deletion, leftover agents/jobs must not keep thrashing LinkedIn.
		if res, cerr := st.WipeOrphanPipelineData(ctx); cerr != nil {
			log.Warn("orphan cleanup failed", "err", cerr)
		} else if res.Agents+res.Campaigns+res.WatcherJobs > 0 {
			log.Info("wiped orphan data (no live accounts)",
				"agents", res.Agents, "campaigns", res.Campaigns, "jobs", res.WatcherJobs, "people", res.People)
		}
		repo = store.SignalStoreAdapter{S: st}
		log.Info("using postgres signal store")
	} else {
		repo = signalstore.NewMemory()
		log.Info("DATABASE_URL unset - using in-memory signal store")
	}

	// Batch profile: slightly higher budget, still human-like gaps.
	if *batch {
		applyBatchEnvDefaults()
	}

	limits := voyager.LimitsFromEnv()
	pool := buildAccountPool(ctx, st, log, limits)
	log.Info("account pool ready",
		"accounts", pool.Len(),
		"campaign_bindings", pool.HasCampaignBindings(),
		"daily_http_gets_per_account", limits.DailyReads,
		"gap_sec", fmt.Sprintf("%v-%v", limits.MinGap, limits.MaxGap),
		"note", "user-cookie isolation: each campaign uses only its owner li_at; pace is per HTTP GET",
	)

	forceDry := *dry ||
		strings.EqualFold(os.Getenv("VOYAGER_DRY_RUN"), "true") ||
		strings.EqualFold(os.Getenv("VOYAGER_DRY_RUN"), "1")

	var poller watcher.Poller
	requireAccount := false
	switch {
	case forceDry:
		log.Info("dry poller active")
		poller = watcher.DryPoller{}
	case pool.Len() == 0:
		log.Warn("no LinkedIn cookies - connect LinkedIn in onboarding")
		poller = watcher.DryPoller{}
	default:
		log.Info("voyager HTTP poller active")
		maxPosts := intEnv("VOYAGER_MAX_POSTS", 2)
		if maxPosts > 4 {
			maxPosts = 4 // hard cap - more posts = more GETs = more ban risk
		}
		// Skip already-in-Contacts profiles during people-title fallback so we
		// page for new faces instead of re-logging Vishnu/Vikrant forever.
		poller = watcher.VoyagerPoller{
			Log:      log,
			MaxPosts: maxPosts,
			KnownWarmURLs: func(campaignID string) map[string]struct{} {
				if campaignID == "" {
					return nil
				}
				m, err := repo.KnownWarmLinkedInURLs(ctx, campaignID)
				if err != nil {
					log.Warn("known warm urls load failed", "err", err)
					return nil
				}
				return m
			},
		}
		requireAccount = true
	}

	w := watcher.New(repo, pool, poller, log)
	w.RequireAccount = requireAccount
	w.StaleAfter = durationEnvSec("VOYAGER_STALE_AFTER_SEC", 90)
	w.JobsPerTick = intEnv("VOYAGER_JOBS_PER_TICK", 2)
	w.IdleSleep = durationEnvSec("VOYAGER_IDLE_SLEEP_SEC", 2)
	// Settings → change LinkedIn cookie: pick up within ~2 min, no process restart.
	if st != nil {
		w.CookieReloader = func(ctx context.Context) {
			sessions, err := st.ListCampaignLinkedInSessions(ctx)
			if err != nil {
				log.Warn("cookie hot-reload list failed", "err", err)
				return
			}
			for _, s := range sessions {
				id := "user_" + shortID(s.UserID)
				if pool.RefreshCampaignCookie(s.CampaignID, id, s.LiAt) {
					log.Info("hot-reloaded LinkedIn cookie (no restart needed)",
						"campaign", s.CampaignID, "account", id)
				}
			}
		}
	}

	log.Info("watcher pacing",
		"stale_after", w.StaleAfter.String(),
		"jobs_per_tick", w.JobsPerTick,
		"idle_sleep", w.IdleSleep.String(),
	)

	// Continuous / -once: seed job_change (strategic window) + other kinds so claim order can
	// prioritize strategic window. -batch has its own prepareBatchJobs path.
	if st != nil && !*batch {
		if n, cerr := ensureContinuousJobs(ctx, st, log); cerr != nil {
			log.Warn("ensure continuous watcher jobs failed", "err", cerr)
		} else if n > 0 {
			log.Info("seeded missing watcher jobs (job_change first)", "new_jobs", n)
		}
	}

	if *once {
		n, written, err := w.RunOnce(ctx)
		if err != nil {
			log.Error("run once failed", "err", err)
			os.Exit(1)
		}
		log.Info("run once complete", "jobs", n, "matched_signals", written, "poller", fmt.Sprintf("%T", poller))
		return
	}

	if *batch {
		var campaignID string
		if st != nil {
			var prepErr error
			campaignID, prepErr = prepareBatchJobs(ctx, st, log)
			if prepErr != nil {
				log.Error("batch not started", "err", prepErr)
				os.Exit(1)
			}
		}
		// Scope lead counting + claims to this campaign only.
		w.CampaignID = campaignID

		tgt := *targetLeads
		if tgt <= 0 {
			tgt = intEnv("VOYAGER_BATCH_TARGET_LEADS", 35)
		}
		hours := *maxHours
		if hours <= 0 {
			hours = floatEnv("VOYAGER_BATCH_MAX_HOURS", 1)
		}
		maxDur := time.Duration(hours * float64(time.Hour))
		// Capacity warning
		capEst := estimateBatchCapacity(pool.Len(), limits, maxDur)
		log.Info("batch capacity estimate",
			"accounts", pool.Len(),
			"est_http_gets", capEst,
			"target_leads", tgt,
			"campaign", campaignID,
			"max_hours", hours,
			"note", "safe pace is slow by design; UI streams matches 1-by-1",
		)
		if pool.Len() < 1 && !forceDry {
			log.Warn("no user LinkedIn cookies - connect LinkedIn in onboarding")
		}

		res, err := w.RunBatch(ctx, tgt, maxDur)
		// Always clear the UI "Searching leads" flag when the batch ends
		// (success, under-target, interrupt, or hard error).
		if st != nil && campaignID != "" {
			if ferr := st.MarkBatchFinished(ctx, campaignID); ferr != nil {
				log.Warn("mark batch finished failed", "err", ferr)
			}
		}
		if err != nil && ctx.Err() == nil {
			log.Error("batch failed", "err", err)
			os.Exit(1)
		}
		// Ctrl+C / SIGTERM: contacts are already in DB - exit 0 and re-run later.
		if ctx.Err() != nil {
			log.Info("batch interrupted - contacts saved; re-run the same command to continue",
				"leads_in_contacts", res.LeadsWritten,
				"target", tgt,
				"still_need", max(0, tgt-res.LeadsWritten),
				"duration", res.Duration.String(),
			)
			return
		}
		log.Info("batch complete",
			"leads", res.LeadsWritten,
			"target", tgt,
			"jobs", res.JobsProcessed,
			"ticks", res.Ticks,
			"duration", res.Duration.String(),
			"hit_target", res.HitTarget,
			"hit_deadline", res.HitDeadline,
		)
		if !res.HitTarget {
			if res.LeadsWritten == 0 {
				log.Warn("batch finished with 0 leads - check logs for '0 findings this job' + poll failures",
					"leads", 0, "target", tgt, "jobs", res.JobsProcessed, "ticks", res.Ticks,
					"priority", "job_change(≤150d) → hiring → competitor → pain → funding",
					"common_causes", "expired li_at (302), search budget exhausted, geo/title mismatch, no jobs seeded",
					"next", "refresh LinkedIn cookie in Settings if 302s; re-run next 8h window or VOYAGER_FORCE_BATCH=1",
				)
			} else {
				log.Warn("batch finished under target - continue next 8h window (progress kept in Contacts)",
					"leads", res.LeadsWritten, "target", tgt)
			}
			os.Exit(2) // non-zero so cron can alert
		}
		return
	}

	log.Info("voyagerwatcher started (continuous); production: use -batch for 35 leads / ~1h then 8h wait")
	if err := w.Run(ctx); err != nil && ctx.Err() == nil {
		log.Error("watcher stopped", "err", err)
		os.Exit(1)
	}
	log.Info("voyagerwatcher stopped")
}

// ensureContinuousJobs seeds the launched campaign's watcher jobs (idempotent),
// especially job_change per ICP title for the strategic window (default 150d).
func ensureContinuousJobs(ctx context.Context, st *store.Store, log *slog.Logger) (int, error) {
	campaignID, agentName, err := st.ActiveLaunchedCampaign(ctx)
	if err != nil {
		// No launched agent yet - nothing to seed.
		log.Info("no launched campaign - skip job seed", "err", err)
		return 0, nil
	}
	if n, perr := st.PauseWatcherJobsExcept(ctx, campaignID); perr != nil {
		log.Warn("pause other campaigns failed", "err", perr)
	} else if n > 0 {
		log.Info("paused watcher jobs on other campaigns", "count", n)
	}
	titles, _ := st.CampaignBuyerTitles(ctx, campaignID)
	if len(titles) == 0 {
		log.Warn("campaign has no decision_maker_roles - using default sales buyer titles for job_change")
		titles = signalstore.DefaultSalesBuyerTitles()
	} else {
		log.Info("continuous seed ICP titles", "agent", agentName, "titles", titles, "count", len(titles))
	}
	n, err := st.EnsureBatchWatcherJobs(ctx, campaignID, titles, nil, nil)
	if err != nil {
		return 0, err
	}
	if _, uerr := st.UnlockAllWatcherJobs(ctx, campaignID); uerr != nil {
		log.Warn("unlock jobs failed", "err", uerr)
	}
	return n, nil
}

// prepareBatchJobs selects the launched agent campaign (not leftover job piles),
// loads ICP buyer titles from onboarding, enforces 8h spacing, and pauses other campaigns.
func prepareBatchJobs(ctx context.Context, st *store.Store, log *slog.Logger) (campaignID string, err error) {
	campaignID, agentName, err := st.ActiveLaunchedCampaign(ctx)
	if err != nil {
		return "", fmt.Errorf("%w - complete onboarding Launch Agent (sourcing on)", err)
	}
	log.Info("batch campaign selected",
		"campaign", campaignID,
		"agent", agentName,
		"note", "only this launched agent; other campaigns' jobs are paused",
	)

	// 8h minimum between batches unless VOYAGER_FORCE_BATCH=1.
	force := strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_FORCE_BATCH")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_FORCE_BATCH")), "true")
	due, nextRun, _ := st.BatchDue(ctx, campaignID, force)
	if !due {
		when := "unknown"
		if nextRun != nil {
			when = nextRun.Local().Format(time.RFC3339)
		}
		return "", fmt.Errorf("batch not due until %s (8h spacing) - set VOYAGER_FORCE_BATCH=1 to override", when)
	}

	// Never keep thrashing deleted/old campaigns.
	if n, perr := st.PauseWatcherJobsExcept(ctx, campaignID); perr != nil {
		log.Warn("pause other campaigns failed", "err", perr)
	} else if n > 0 {
		log.Info("paused watcher jobs on other campaigns", "count", n)
	}

	// ICP titles from campaign decision_maker_roles (user onboarding) - not always VP Sales.
	titles, _ := st.CampaignBuyerTitles(ctx, campaignID)
	if len(titles) == 0 {
		log.Warn("campaign has no decision_maker_roles - falling back to default sales buyer titles")
		titles = signalstore.DefaultSalesBuyerTitles()
	} else {
		log.Info("using onboarding ICP buyer titles", "titles", titles, "count", len(titles))
	}

	n, err := st.EnsureBatchWatcherJobs(ctx, campaignID, titles, nil, nil)
	if err != nil {
		return campaignID, fmt.Errorf("batch seed jobs: %w", err)
	}
	log.Info("batch jobs ensured", "campaign", campaignID, "new_jobs", n)

	unlocked, err := st.UnlockAllWatcherJobs(ctx, campaignID)
	if err != nil {
		log.Warn("unlock jobs failed", "err", err)
	} else {
		log.Info("jobs unlocked for batch claim", "count", unlocked, "campaign", campaignID)
	}

	// Schedule next allowed window from this run (always last_run+interval).
	// Env can only shorten or keep the product default — never stretch past 8h
	// unless explicitly raised (cap 24h for safety).
	hours := floatEnv("VOYAGER_BATCH_INTERVAL_HOURS", 8)
	if hours <= 0 {
		hours = 8
	}
	if hours > 24 {
		hours = 24
	}
	interval := time.Duration(hours * float64(time.Hour))
	if merr := st.MarkBatchStarted(ctx, campaignID, interval); merr != nil {
		log.Warn("mark batch started failed", "err", merr)
	} else {
		log.Info("next batch window scheduled", "interval", interval.String())
	}
	return campaignID, nil
}

// applyBatchEnvDefaults fills env-style knobs only when unset.
// Tuned for user-cookie isolation + ~99% safe HTTP pacing (not shared backup thrash).
func applyBatchEnvDefaults() {
	setDefault := func(k, v string) {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			_ = os.Setenv(k, v)
		}
	}
	setDefault("VOYAGER_USE_ENV_COOKIES", "0") // production: user cookies only
	setDefault("VOYAGER_BATCH_TARGET_LEADS", "35")
	// One focused window (~1h), then stop until next 8h slot.
	setDefault("VOYAGER_BATCH_MAX_HOURS", "1")
	setDefault("VOYAGER_BATCH_INTERVAL_HOURS", "8")
	setDefault("VOYAGER_DAILY_READS", "120")
	setDefault("VOYAGER_DAILY_SEARCHES", "10")
	setDefault("VOYAGER_MONTHLY_SEARCHES", "240")
	setDefault("VOYAGER_MIN_GAP_SEC", "20")
	setDefault("VOYAGER_MAX_GAP_SEC", "35")
	setDefault("VOYAGER_BURST_CAP", "24")
	setDefault("VOYAGER_JOBS_PER_TICK", "2")
	setDefault("VOYAGER_MAX_POSTS", "2")
	setDefault("VOYAGER_STALE_AFTER_SEC", "90")
	setDefault("VOYAGER_IDLE_SLEEP_SEC", "2")
	setDefault("VOYAGER_JOB_CHANGE_MAX_DAYS", "150")
}

func estimateBatchCapacity(accounts int, limits voyager.AccountLimits, maxDur time.Duration) int {
	if accounts < 1 {
		return 0
	}
	gap := limits.MinGap
	if gap <= 0 {
		gap = 8 * time.Second
	}
	// Conservative: one call per gap per account, capped by daily reads.
	byTime := int(maxDur / gap)
	if byTime > limits.DailyReads && limits.DailyReads > 0 {
		byTime = limits.DailyReads
	}
	return byTime * accounts
}

func buildAccountPool(ctx context.Context, st *store.Store, log *slog.Logger, limits voyager.AccountLimits) *voyager.Pool {
	// Production: bind each campaign to its owner's onboarding li_at only.
	// Optional BACKUP cookies (VOYAGER_USE_ENV_COOKIES=1) are ops escape hatches - not multi-tenant capacity.
	pool := voyager.NewPool(voyager.WithPoolLimits(limits))

	nBound := 0
	if st != nil {
		sessions, err := st.ListCampaignLinkedInSessions(ctx)
		if err != nil {
			log.Warn("load campaign LinkedIn sessions failed", "err", err)
		} else {
			for _, s := range sessions {
				id := "user_" + shortID(s.UserID)
				if a := pool.BindCampaign(s.CampaignID, id, s.LiAt); a != nil {
					nBound++
				}
			}
			log.Info("user-cookie campaign bindings loaded",
				"campaigns", nBound,
				"unique_accounts", pool.Len(),
				"model", "job runs only on owner li_at",
			)
		}
	}

	// Escape hatch: load BACKUP_1..3 only when explicitly enabled (never default).
	useEnvRaw := strings.TrimSpace(os.Getenv("VOYAGER_USE_ENV_COOKIES"))
	useEnv := strings.EqualFold(useEnvRaw, "1") || strings.EqualFold(useEnvRaw, "true")
	if useEnv {
		nBackup := 0
		for i := 1; i <= 3; i++ {
			before := pool.Len()
			key := fmt.Sprintf("LINKEDIN_BACKUP_LI_AT_%d", i)
			li := strings.TrimSpace(os.Getenv(key))
			if li == "" {
				continue
			}
			pool.Add(fmt.Sprintf("backup_%d", i), li)
			if pool.Len() > before {
				nBackup++
			}
		}
		log.Warn("VOYAGER_USE_ENV_COOKIES=1 - BACKUP cookies in pool (not campaign-isolated)",
			"backups_loaded", nBackup,
			"note", "prefer user cookies for multi-tenant; backups share work via NextAvailable only when unbound",
		)
	}

	// Single-tenant dev: LINKEDIN_LI_AT if still empty.
	if pool.Len() == 0 {
		if li := strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT")); li != "" {
			pool.Add("env_user", li)
			log.Info("loaded LINKEDIN_LI_AT as sole account (no campaign bindings)")
		}
	}

	if pool.Len() == 0 {
		log.Warn("empty pool - connect LinkedIn in onboarding (onboarding_states.linkedin_li_at)")
	}
	return pool
}

func shortID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func intEnv(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

func floatEnv(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return def
	}
	return f
}

func durationEnvSec(key string, defSec int) time.Duration {
	return time.Duration(intEnv(key, defSec)) * time.Second
}
