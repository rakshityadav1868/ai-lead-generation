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
//	VOYAGER_USE_ENV_COOKIES=1     load BACKUP/SYSTEM li_at pool (recommended for 50/run)
//	VOYAGER_DAILY_READS=200       per-account read budget for a long batch
//	VOYAGER_MIN_GAP_SEC=6
//	VOYAGER_MAX_GAP_SEC=12
//	VOYAGER_JOBS_PER_TICK=8
//	VOYAGER_MAX_POSTS=5
//	VOYAGER_STALE_AFTER_SEC=60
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
		poller = watcher.VoyagerPoller{Log: log, MaxPosts: maxPosts}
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

	if st != nil {
		cookies, err := st.ListUserLinkedInCookies(ctx)
		if err != nil {
			log.Warn("load onboarding li_at failed", "err", err)
		} else {
			n := 0
			for _, c := range cookies {
				n++
				add(fmt.Sprintf("onboarding_%d", n), c)
			}
			if n > 0 {
				log.Info("loaded onboarding li_at", "count", n)
			}
		}
	}

	// Backups only (BACKUP_1..3). Onboarding cookie is already loaded above.
	// Do NOT load LINKEDIN_LI_AT or SYSTEM_* — pool = onboarding + BACKUP_1..3.
	useEnv := strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_USE_ENV_COOKIES")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("VOYAGER_USE_ENV_COOKIES")), "true")
	if useEnv {
		for i := 1; i <= 3; i++ {
			add(fmt.Sprintf("backup_%d", i), os.Getenv(fmt.Sprintf("LINKEDIN_BACKUP_LI_AT_%d", i)))
		}
		log.Info("env cookies enabled", "sources", "LINKEDIN_BACKUP_LI_AT_1..3 only (+ onboarding)")
	} else {
		log.Info("env cookies disabled — only onboarding user li_at (set VOYAGER_USE_ENV_COOKIES=1 for BACKUP_1..3)")
	}

	if pool.Len() == 0 {
		log.Warn("empty pool — no leads until at least one valid li_at is available")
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
