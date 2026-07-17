// Command backend is the single entrypoint for the whole backend:
//
//  1. migrate DB
//  2. wipe orphan pipeline data (no users ⇒ no agents/jobs left to thrash)
//  3. start onboarding API server (:8090)
//  4. start voyagerwatcher -batch only when a launched agent exists
//
// Usage:
//
//	go run ./cmd/backend
//	go run ./cmd/backend -no-watcher    # API only
//	go run ./cmd/backend -force-batch   # ignore 14h batch spacing
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	noWatcher := flag.Bool("no-watcher", false, "do not start voyagerwatcher")
	forceBatch := flag.Bool("force-batch", false, "pass VOYAGER_FORCE_BATCH=1 to watcher")
	flag.Parse()

	store.LoadDotEnv(".env")
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// ── 1) DB migrate + orphan wipe ─────────────────────────────────────────
	st, err := store.OpenFromEnv(ctx)
	if err != nil || st == nil {
		log.Error("database open failed", "err", err)
		os.Exit(1)
	}
	if err := st.Migrate(ctx); err != nil {
		log.Error("migrate failed", "err", err)
		st.Close()
		os.Exit(1)
	}
	res, err := st.WipeOrphanPipelineData(ctx)
	if err != nil {
		log.Warn("orphan cleanup failed", "err", err)
	} else if res.Agents+res.Campaigns+res.WatcherJobs+res.People > 0 {
		log.Info("wiped orphan pipeline data (no live accounts)",
			"agents", res.Agents, "campaigns", res.Campaigns,
			"jobs", res.WatcherJobs, "people", res.People)
	}

	// Decide if a real launched agent exists after cleanup.
	campaignID, agentName, launchErr := st.ActiveLaunchedCampaign(ctx)
	st.Close()

	root, _ := os.Getwd()
	// Prefer module root when run from elsewhere.
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		if exe, e := os.Executable(); e == nil {
			root = filepath.Dir(exe)
		}
	}

	// ── 2) Start API server ─────────────────────────────────────────────────
	serverCmd := exec.CommandContext(ctx, "go", "run", "./cmd/server")
	serverCmd.Dir = root
	serverCmd.Stdout = os.Stdout
	serverCmd.Stderr = os.Stderr
	serverCmd.Env = os.Environ()
	if err := serverCmd.Start(); err != nil {
		log.Error("start server failed", "err", err)
		os.Exit(1)
	}
	log.Info("backend server starting", "pid", serverCmd.Process.Pid, "addr", envOr("SERVER_ADDR", ":8090"))

	// ── 3) Watcher only if there is something to run ────────────────────────
	var watchCmd *exec.Cmd
	if !*noWatcher && launchErr == nil && campaignID != "" {
		args := []string{"run", "./cmd/voyagerwatcher", "-batch"}
		watchCmd = exec.CommandContext(ctx, "go", args...)
		watchCmd.Dir = root
		watchCmd.Stdout = os.Stdout
		watchCmd.Stderr = os.Stderr
		env := os.Environ()
		if *forceBatch {
			env = append(env, "VOYAGER_FORCE_BATCH=1")
		}
		watchCmd.Env = env
		if err := watchCmd.Start(); err != nil {
			log.Error("start watcher failed", "err", err)
		} else {
			log.Info("voyagerwatcher -batch starting",
				"pid", watchCmd.Process.Pid,
				"campaign", campaignID,
				"agent", agentName,
			)
		}
	} else {
		log.Info("voyagerwatcher skipped - no launched agent / no accounts",
			"hint", "sign up, complete onboarding Launch step, then re-run: go run ./cmd/backend",
		)
	}

	// Wait until interrupt.
	<-ctx.Done()
	log.Info("shutting down backend…")
	// Give children a moment; CommandContext already sends kill on cancel.
	time.Sleep(300 * time.Millisecond)
	if serverCmd.Process != nil {
		_ = serverCmd.Wait()
	}
	if watchCmd != nil && watchCmd.Process != nil {
		_ = watchCmd.Wait()
	}
	fmt.Println("backend stopped")
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
