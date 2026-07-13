// Command voyagerwatcher is the always-on LinkedIn intent signal poller.
//
// Usage:
//
//	DATABASE_URL=... LINKEDIN_BACKUP_LI_AT_1=... go run ./cmd/voyagerwatcher
//
// Dry / no-network mode:
//
//	VOYAGER_DRY_RUN=1 go run ./cmd/voyagerwatcher -once
//	go run ./cmd/voyagerwatcher -once -dry
//
// Flags:
//
//	-once   run a single claim/poll tick then exit (ops / CI)
//	-dry    force DryPoller even if cookies are present
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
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
	dry := flag.Bool("dry", false, "force dry poller (no LinkedIn HTTP)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	store.LoadDotEnv(".env")

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var (
		repo signalstore.Repository
		st   *store.Store
	)
	var openErr error
	st, openErr = store.OpenFromEnv(ctx)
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
		// Wire signal store for any in-process providerbridge use.
		// (Server process also does this; watcher is the writer.)
		log.Info("using postgres signal store")
	} else {
		repo = signalstore.NewMemory()
		log.Info("DATABASE_URL unset — using in-memory signal store")
	}

	pool := buildAccountPool(ctx, st, log)
	log.Info("account pool", "accounts", pool.Len())

	forceDry := *dry ||
		strings.EqualFold(os.Getenv("VOYAGER_DRY_RUN"), "true") ||
		strings.EqualFold(os.Getenv("VOYAGER_DRY_RUN"), "1")

	var poller watcher.Poller
	requireAccount := false
	switch {
	case forceDry:
		log.Info("dry poller active (VOYAGER_DRY_RUN or -dry)")
		poller = watcher.DryPoller{}
	case pool.Len() == 0:
		log.Warn("no LinkedIn cookies configured (user onboarding li_at or LINKEDIN_BACKUP_LI_AT_* / LINKEDIN_LI_AT) — dry poller")
		poller = watcher.DryPoller{}
	default:
		// Live path: real Voyager HTTP client. Endpoints are best-effort;
		// hard-stop on 429/checkpoint is enforced in voyager.HTTPClient.
		log.Info("voyager HTTP poller active")
		poller = watcher.VoyagerPoller{Log: log}
		requireAccount = true
	}

	w := watcher.New(repo, pool, poller, log)
	w.IdleSleep = 3 * time.Second
	w.RequireAccount = requireAccount

	if *once {
		n, written, err := w.RunOnce(ctx)
		if err != nil {
			log.Error("run once failed", "err", err)
			os.Exit(1)
		}
		log.Info("run once complete", "jobs", n, "matched_signals", written, "poller", fmt.Sprintf("%T", poller))
		return
	}

	log.Info("voyagerwatcher started")
	if err := w.Run(ctx); err != nil && ctx.Err() == nil {
		log.Error("watcher stopped", "err", err)
		os.Exit(1)
	}
	log.Info("voyagerwatcher stopped")
}

// buildAccountPool loads: (1) every distinct onboarding user li_at from DB,
// (2) env LINKEDIN_LI_AT + LINKEDIN_BACKUP_LI_AT_1..3.
func buildAccountPool(ctx context.Context, st *store.Store, log *slog.Logger) *voyager.Pool {
	pool := voyager.NewPool()

	// Env backups + optional process primary first.
	envPool := voyager.PoolFromEnv("")
	for i, a := range envPool.Accounts() {
		pool.Add(a.ID, a.LiAt)
		_ = i
	}

	if st == nil {
		return pool
	}
	cookies, err := st.ListUserLinkedInCookies(ctx)
	if err != nil {
		log.Warn("could not load user linkedin cookies", "err", err)
		return pool
	}
	// Dedup against cookies already in pool.
	seen := map[string]struct{}{}
	for _, a := range pool.Accounts() {
		seen[a.LiAt] = struct{}{}
	}
	n := 0
	for _, c := range cookies {
		if _, ok := seen[c]; ok {
			continue
		}
		n++
		pool.Add(fmt.Sprintf("user_%d", n), c)
		seen[c] = struct{}{}
	}
	if n > 0 {
		log.Info("loaded user li_at cookies from onboarding_states", "count", n)
	}
	return pool
}
