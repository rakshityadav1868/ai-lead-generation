// Command reset wipes orphan / leftover pipeline data after accounts are deleted.
//
//	go run ./cmd/reset              # wipe orphans (if no users → full pipeline wipe)
//	go run ./cmd/reset -all         # force wipe all campaigns/agents/leads even if users exist
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	all := flag.Bool("all", false, "wipe entire pipeline (agents, campaigns, people, jobs) regardless of users")
	flag.Parse()
	store.LoadDotEnv(".env")
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.Background()

	st, err := store.OpenFromEnv(ctx)
	if err != nil || st == nil {
		log.Error("database open failed", "err", err)
		os.Exit(1)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		log.Error("migrate failed", "err", err)
		os.Exit(1)
	}

	var res store.CleanupResult
	if *all {
		res, err = st.WipeAllPipelineData(ctx)
	} else {
		res, err = st.WipeOrphanPipelineData(ctx)
	}
	if err != nil {
		log.Error("cleanup failed", "err", err)
		os.Exit(1)
	}
	log.Info("cleanup done",
		"agents", res.Agents,
		"campaigns", res.Campaigns,
		"people", res.People,
		"companies", res.Companies,
		"watcher_jobs", res.WatcherJobs,
		"signals", res.Signals,
		"onboarding", res.Onboarding,
	)
	fmt.Println("OK - leftover agent/campaign data removed. Sign up + complete onboarding to run leads again.")
}
