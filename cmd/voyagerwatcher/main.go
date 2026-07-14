// Command voyagerwatcher is the LinkedIn intent signal poller.
//
// Production target (user intent):
//   - Run every ~12–14 hours
//   - Each batch aims for ≥50 quality ICP leads across all 5 signals
//   - Speed = more LinkedIn accounts in parallel, never zero gap on one login
//
// Usage:
//
//	# Continuous (daemon)
//	go run ./cmd/voyagerwatcher
//
//	# One 12–14h production batch (cron-friendly)
//	go run ./cmd/voyagerwatcher -batch
//
//	# One tick only
//	go run ./cmd/voyagerwatcher -once
//
// Env (batch-oriented defaults shown):
//
//	VOYAGER_BATCH_TARGET_LEADS=50
//	VOYAGER_BATCH_MAX_HOURS=14
//	VOYAGER_USE_ENV_COOKIES=1        load BACKUP_1..3 (default on for -batch; heavy work only)
//	VOYAGER_INCLUDE_USER_COOKIE=0    never put onboarding/user li_at in watcher pool (default)
//	VOYAGER_DAILY_READS=200          per-account read budget for a long batch
//	VOYAGER_MIN_GAP_SEC=6
//	VOYAGER_MAX_GAP_SEC=12
//	VOYAGER_JOBS_PER_TICK=8
//	VOYAGER_MAX_POSTS=5
//	VOYAGER_STALE_AFTER_SEC=60
//
// Cookie split (user request):
//   - Heavy discovery/watcher/batch → LINKEDIN_BACKUP_LI_AT_1..3 only
//   - Outreach / invites / basic user → onboarding_states.linkedin_li_at (user cookie)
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
	targetLeads := flag.Int("target-leads", 0, "batch: stop after this many ICP warm leads (0=env/default 50)")
	maxHours := flag.Float64("max-hours", 0, "batch: max hours (0=env/default 14)")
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
		repo = store.SignalStoreAdapter{S: st}
		log.Info("using postgres signal store")
	} else {
		repo = signalstore.NewMemory()
		log.Info("DATABASE_URL unset — using in-memory signal store")
	}

	// Batch profile: slightly higher budget, still human-like gaps.
	if *batch {
		applyBatchEnvDefaults()
	}

	limits := voyager.LimitsFromEnv()
	pool := buildAccountPool(ctx, st, log, limits)
	log.Info("account pool ready",
		"accounts", pool.Len(),
		"daily_reads_per_account", limits.DailyReads,
		"gap_sec", fmt.Sprintf("%v-%v", limits.MinGap, limits.MaxGap),
		"note", "50 leads / 14h needs ~3–5 LinkedIn accounts; one cookie cannot safely hit that alone",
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
		log.Warn("no LinkedIn cookies — connect in app and/or set BACKUP li_at in .env")
		poller = watcher.DryPoller{}
	default:
		log.Info("voyager HTTP poller active")
		maxPosts := intEnv("VOYAGER_MAX_POSTS", 5)
		if maxPosts > 8 {
			maxPosts = 8 // hard cap per tick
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
	w.StaleAfter = durationEnvSec("VOYAGER_STALE_AFTER_SEC", 60)
	w.JobsPerTick = intEnv("VOYAGER_JOBS_PER_TICK", 8)
	w.IdleSleep = durationEnvSec("VOYAGER_IDLE_SLEEP_SEC", 1)

	log.Info("watcher pacing",
		"stale_after", w.StaleAfter.String(),
		"jobs_per_tick", w.JobsPerTick,
		"idle_sleep", w.IdleSleep.String(),
	)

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
		if st != nil {
			prepareBatchJobs(ctx, st, log)
		}
		tgt := *targetLeads
		if tgt <= 0 {
			tgt = intEnv("VOYAGER_BATCH_TARGET_LEADS", 50)
		}
		hours := *maxHours
		if hours <= 0 {
			hours = floatEnv("VOYAGER_BATCH_MAX_HOURS", 14)
		}
		maxDur := time.Duration(hours * float64(time.Hour))
		// Capacity warning
		capEst := estimateBatchCapacity(pool.Len(), limits, maxDur)
		log.Info("batch capacity estimate",
			"accounts", pool.Len(),
			"est_api_calls", capEst,
			"target_leads", tgt,
			"note", "if est_api_calls < target*4, add more LinkedIn accounts (VOYAGER_USE_ENV_COOKIES=1 + BACKUP li_at)",
		)
		if pool.Len() < 2 && !forceDry {
			log.Warn("single LinkedIn account — 50 quality leads / 14h is unlikely; add 2–4 backup cookies")
		}

		res, err := w.RunBatch(ctx, tgt, maxDur)
		if err != nil && ctx.Err() == nil {
			log.Error("batch failed", "err", err)
			os.Exit(1)
		}
		// Ctrl+C / SIGTERM: contacts are already in DB — exit 0 and re-run later.
		if ctx.Err() != nil {
			log.Info("batch interrupted — contacts saved; re-run the same command to continue",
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
			log.Warn("batch finished under target — add accounts, competitors, or re-run next window",
				"leads", res.LeadsWritten, "target", tgt)
			os.Exit(2) // non-zero so cron can alert
		}
		return
	}

	log.Info("voyagerwatcher started (continuous); for 50-lead batches use -batch on a 12–14h cron")
	if err := w.Run(ctx); err != nil && ctx.Err() == nil {
		log.Error("watcher stopped", "err", err)
		os.Exit(1)
	}
	log.Info("voyagerwatcher stopped")
}

func prepareBatchJobs(ctx context.Context, st *store.Store, log *slog.Logger) {
	// Prefer active AI outreach campaign; else any campaign that already has jobs.
	var campaignID string
	_ = st.Pool().QueryRow(ctx, `
		select campaign_id from watcher_jobs
		group by campaign_id order by count(*) desc limit 1`).Scan(&campaignID)
	if campaignID == "" {
		_ = st.Pool().QueryRow(ctx, `select id from campaigns order by created_at desc nulls last limit 1`).Scan(&campaignID)
	}
	if campaignID == "" {
		log.Warn("no campaign for batch seed — skipping EnsureBatchWatcherJobs")
		return
	}
	n, err := st.EnsureBatchWatcherJobs(ctx, campaignID, signalstore.DefaultSalesBuyerTitles(), nil, nil)
	if err != nil {
		log.Warn("batch seed jobs failed", "err", err)
	} else {
		log.Info("batch jobs ensured", "campaign", campaignID, "new_jobs", n)
	}
	unlocked, err := st.UnlockAllWatcherJobs(ctx, campaignID)
	if err != nil {
		log.Warn("unlock jobs failed", "err", err)
	} else {
		log.Info("jobs unlocked for batch claim", "count", unlocked)
	}
}

// applyBatchEnvDefaults fills env-style knobs only when unset.
// Tuned for ~4 accounts → 50 quality leads without thrashing (human-like gaps).
func applyBatchEnvDefaults() {
	setDefault := func(k, v string) {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			_ = os.Setenv(k, v)
		}
	}
	setDefault("VOYAGER_USE_ENV_COOKIES", "1") // need backups for 50-lead floor
	setDefault("VOYAGER_BATCH_TARGET_LEADS", "50")
	// 4 accounts × ~180 reads ≈ 720 calls; 8–10h is enough when yield is healthy.
	setDefault("VOYAGER_BATCH_MAX_HOURS", "8")
	setDefault("VOYAGER_DAILY_READS", "180")
	setDefault("VOYAGER_MIN_GAP_SEC", "7")
	setDefault("VOYAGER_MAX_GAP_SEC", "12")
	setDefault("VOYAGER_JOBS_PER_TICK", "4") // ≈ one job per account / tick
	setDefault("VOYAGER_MAX_POSTS", "4")
	setDefault("VOYAGER_STALE_AFTER_SEC", "45")
	setDefault("VOYAGER_IDLE_SLEEP_SEC", "1")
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
	// Heavy work pool = BACKUP cookies only.
	// User / onboarding li_at is reserved for outreach + basic app use (invite job).
	_ = ctx
	_ = st

	pool := voyager.NewPool(voyager.WithPoolLimits(limits))
	seen := map[string]struct{}{}
	add := func(id, liAt string) {
		liAt = strings.TrimSpace(liAt)
		if liAt == "" {
			return
		}
		if _, ok := seen[liAt]; ok {
			return
		}
		seen[liAt] = struct{}{}
		pool.Add(id, liAt)
	}

	// Opt-in only: put the SINGLE primary user cookie in watcher (not all onboardings).
	// Default off — primary is for outreach/basic only.
	includeUser := strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_INCLUDE_USER_COOKIE")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_INCLUDE_USER_COOKIE")), "true")
	if includeUser && st != nil {
		// Exactly one onboarding account — never every user in the DB.
		c, err := st.PrimaryUserLinkedInCookie(ctx)
		if err != nil {
			log.Warn("load primary onboarding li_at failed", "err", err)
		} else if c != "" {
			add("onboarding_primary", c)
			log.Warn("primary user cookie IN watcher pool (one account only) — riskier for primary",
				"accounts", 1)
		}
	} else {
		log.Info("user cookie excluded from watcher (outreach/basic only — one onboarding account)",
			"note", "set VOYAGER_INCLUDE_USER_COOKIE=1 only if you intentionally want primary on heavy work")
	}

	// Heavy discovery: BACKUP_1..3 only (never SYSTEM thrash / never primary by default).
	// Default ON unless explicitly disabled (VOYAGER_USE_ENV_COOKIES=0).
	useEnvRaw := strings.TrimSpace(os.Getenv("VOYAGER_USE_ENV_COOKIES"))
	useEnv := useEnvRaw == "" ||
		strings.EqualFold(useEnvRaw, "1") ||
		strings.EqualFold(useEnvRaw, "true")
	if strings.EqualFold(useEnvRaw, "0") || strings.EqualFold(useEnvRaw, "false") {
		useEnv = false
	}
	if useEnv {
		nBackup := 0
		for i := 1; i <= 3; i++ {
			before := pool.Len()
			add(fmt.Sprintf("backup_%d", i), os.Getenv(fmt.Sprintf("LINKEDIN_BACKUP_LI_AT_%d", i)))
			if pool.Len() > before {
				nBackup++
			}
		}
		log.Info("heavy work pool = BACKUP cookies only",
			"backups_loaded", nBackup,
			"sources", "LINKEDIN_BACKUP_LI_AT_1..3",
			"user_cookie", "excluded (outreach/invites only)",
		)
	} else {
		log.Warn("VOYAGER_USE_ENV_COOKIES disabled — no BACKUP pool; heavy work will idle without cookies")
	}

	if pool.Len() == 0 {
		log.Warn("empty pool — set LINKEDIN_BACKUP_LI_AT_1..3 in .env for heavy discovery")
	}
	return pool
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
