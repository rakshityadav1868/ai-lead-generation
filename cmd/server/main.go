// Command server is the onboarding backend: an HTTP API the Next.js dashboard
// calls to run each pipeline stage (business analysis, campaign strategy, ICP,
// lead planning, discovery, agent launch) as an asynchronous job. Every job
// writes its progress and results to PostgreSQL - the frontend only
// orchestrates and polls; the database stays the single source of truth.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providerbridge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type server struct {
	store    *store.Store
	logger   *slog.Logger
	provider llm.Provider
	model    string

	// Dedicated cheap model for company classification (deepseek-v4-flash).
	// Independent of the server-wide provider used for strategy/drafts.
	classProvider llm.Provider
	classModel    string

	// Browser/discovery settings (env-driven).
	headless       bool
	browserEngine  string
	chromeProfile  string
	firefoxProfile string

	// activeJobs tracks running job cancel functions keyed by jobID so we can
	// stop all work when the user signs out.
	activeJobs sync.Map // map[jobID]context.CancelFunc
}

func main() {
	store.LoadDotEnv(".env")

	var (
		addr         = flag.String("addr", listenAddr(), "HTTP listen address")
		providerFlag = flag.String("provider", envOr("LLM_PROVIDER", "gemini"), "LLM provider: gemini | deepseek | openrouter")
		modelFlag    = flag.String("model", envOr("LLM_MODEL", "gemini-2.5-flash"), "LLM model name")
		headless     = flag.Bool("headless", os.Getenv("BROWSER_HEADLESS") != "false", "Run discovery browser headless")
		browserFlag  = flag.String("browser", envOr("BROWSER_ENGINE", "chrome"), "Browser engine: chrome | firefox")
		chromeProf   = flag.String("chrome-profile", os.Getenv("CHROME_PROFILE"), "Chrome profile directory")
		firefoxProf  = flag.String("firefox-profile", os.Getenv("FIREFOX_PROFILE"), "Firefox profile directory")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if os.Getenv("DATABASE_URL") == "" {
		logger.Error("DATABASE_URL is not set - the onboarding server requires the database")
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	st, err := store.OpenFromEnv(ctx)
	if err != nil || st == nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		logger.Error("failed to apply migrations", "error", err)
		os.Exit(1)
	}
	// Voyager discovery path reads ICP-matched rows from the Signal Store -
	// register the Postgres adapter before any BuildRegistryFromEnv / Run call.
	providerbridge.SetSignalRepository(store.SignalStoreAdapter{S: st})
	logger.Info("database ready", "voyager_signal_store", true)

	provider, model := buildProvider(logger, *providerFlag, *modelFlag)
	// Company classification always uses cheapest capable model (deepseek-v4-flash),
	// not the server-wide default (may be Gemini for other jobs).
	classProv, classModel := companyclass.NewClassifyProvider()
	logger.Info("company classification provider",
		"model", classModel,
		"cheap", companyclass.IsCheapClassifyModel(classModel),
		"shadow", companyclass.ShadowEnabled(),
	)
	srv := &server{
		store:          st,
		logger:         logger,
		provider:       provider,
		model:          model,
		classProvider:  classProv,
		classModel:     classModel,
		headless:       *headless,
		browserEngine:  *browserFlag,
		chromeProfile:  *chromeProf,
		firefoxProfile: *firefoxProf,
	}

	// LinkedIn outbound: Unipile (preferred), mock, or chromedp fallback.
	if p, _, err := linkedin.NewFromEnv(logger); err == nil && p != nil {
		_ = p.Close()
	}

	// One-shot: unwrap double-encoded campaigns.icp so need_triggers load.
	if n, err := st.RepairDoubleEncodedICPs(ctx); err != nil {
		logger.Warn("repair double-encoded icp failed", "error", err)
	} else if n > 0 {
		logger.Info("repaired double-encoded campaign icp blobs", "campaigns", n)
	}

	// Background lead-sourcing scheduler: 8h mixed discovery batches, 24h
	// invite windows, and accept probing for agents whose switches are on.
	go srv.startSourcingScheduler(ctx)
	// Message dispatcher: sends approved drafts 5-10 min after an accept,
	// capped at 11 per rolling 24h. Single goroutine by design.
	go srv.startMessageDispatcher(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Profile photos: free unavatar.io from LinkedIn slug (+ optional webhook push).
	mux.HandleFunc("GET /v1/avatar", srv.handleAvatarResolve)
	mux.HandleFunc("POST /v1/avatar/backfill", srv.handleAvatarBackfill)
	mux.HandleFunc("POST /v1/clay/photos", srv.handleClayPhotosIngest)
	mux.HandleFunc("POST /v1/business/analyze", srv.handleBusinessAnalyze)
	mux.HandleFunc("POST /v1/campaign/suggest", srv.handleCampaignSuggest)
	mux.HandleFunc("POST /v1/campaign/strategy", srv.handleCampaignStrategy)
	mux.HandleFunc("POST /v1/icp/generate", srv.handleICPGenerate)
	mux.HandleFunc("POST /v1/plan/generate", srv.handlePlanGenerate)
	mux.HandleFunc("POST /v1/discovery/run", srv.handleDiscoveryRun)
	mux.HandleFunc("POST /v1/agent/launch", srv.handleAgentLaunch)
	mux.HandleFunc("POST /v1/linkedin/invite", srv.handleLinkedInInviteRun)
	// User connects LinkedIn in Agent Settings (Unipile Hosted Auth - keys stay on platform).
	mux.HandleFunc("POST /v1/linkedin/connect/link", srv.handleLinkedInConnectLink)
	mux.HandleFunc("POST /v1/linkedin/connect/notify", srv.handleLinkedInConnectNotify)
	mux.HandleFunc("GET /v1/linkedin/connect/status", srv.handleLinkedInConnectStatus)
	mux.HandleFunc("POST /v1/linkedin/disconnect", srv.handleLinkedInDisconnect)
	// Outbound automation loop: mixed 8h batches, daily invite window,
	// accept probing, draft approval, flags and the rolling-24h meter.
	mux.HandleFunc("POST /v1/discovery/run-mixed", srv.handleDiscoveryRunMixed)
	mux.HandleFunc("POST /v1/linkedin/invites/run-window", srv.handleInviteWindowRun)
	mux.HandleFunc("POST /v1/linkedin/accepts/check", srv.handleAcceptCheckRun)
	mux.HandleFunc("POST /v1/outreach/{id}/approve", srv.handleOutreachDecision(true))
	mux.HandleFunc("POST /v1/outreach/{id}/reject", srv.handleOutreachDecision(false))
	mux.HandleFunc("GET /v1/agent/outbound-flags", srv.handleOutboundFlags)
	mux.HandleFunc("POST /v1/agent/outbound-flags", srv.handleOutboundFlags)
	mux.HandleFunc("GET /v1/linkedin/meter", srv.handleOutboundMeter)
	// Clay: people search + ingest + optional photo push from Clay tables.
	mux.HandleFunc("POST /v1/clay/export", srv.handleClayExport)
	mux.HandleFunc("POST /v1/clay/ingest", srv.handleClayIngest)
	mux.HandleFunc("POST /v1/clay/run", srv.handleClayRun)

	// Company classification layer (Phases 2–4): summary, hide/unhide, ICP filter.
	mux.HandleFunc("GET /v1/classification/summary", srv.handleClassificationSummary)
	mux.HandleFunc("POST /v1/classification/unhide", srv.handleClassificationUnhide)
	mux.HandleFunc("POST /v1/classification/hide", srv.handleClassificationHide)
	mux.HandleFunc("POST /v1/classification/icp", srv.handleClassificationICP)
	mux.HandleFunc("POST /v1/classification/reapply", srv.handleClassificationReapply)
	mux.HandleFunc("POST /v1/classification/product-category", srv.handleSetProductCategory)
	mux.HandleFunc("POST /v1/classification/correct", srv.handleClassificationCorrect)
	// Local agent: LinkedIn Voyager runs on the USER machine; server never sees li_at.
	mux.HandleFunc("GET /v1/local-agent/campaign", srv.handleLocalAgentCampaign)
	mux.HandleFunc("GET /v1/local-agent/jobs", srv.handleLocalAgentClaimJobs)
	mux.HandleFunc("POST /v1/local-agent/findings", srv.handleLocalAgentFindings)
	mux.HandleFunc("GET /v1/jobs/{id}", srv.handleGetJob)
	mux.HandleFunc("POST /v1/jobs/{id}/cancel", srv.handleCancelJob)
	mux.HandleFunc("POST /v1/jobs/cancel-user", srv.handleCancelUserJobs)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           withCORS(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelShutdown()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	logger.Info("onboarding server listening", "addr", *addr, "provider", *providerFlag, "model", model)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}
}

func buildProvider(logger *slog.Logger, providerName, model string) (llm.Provider, string) {
	switch strings.ToLower(providerName) {
	case "gemini":
		return llm.NewGeminiProvider("", model), model
	case "deepseek", "openrouter":
		m := model
		if m == "gemini-2.5-flash" || m == "deepseek-v4-flash" {
			m = "deepseek/deepseek-v4-flash"
		}
		return llm.NewOpenRouterProvider("", m), m
	default:
		logger.Error("unsupported provider", "provider", providerName)
		os.Exit(1)
		return nil, ""
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// listenAddr prefers Railway/Heroku PORT, then SERVER_ADDR, then :8090.
func listenAddr() string {
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		if strings.HasPrefix(p, ":") {
			return p
		}
		return ":" + p
	}
	return envOr("SERVER_ADDR", ":8090")
}

// withCORS allows the local dashboard origin to call the API directly and the
// Next.js server to proxy without extra headers.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Local-Agent-Token")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, args...)})
}

func ForceLoadDotEnv(filename string) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if (strings.HasPrefix(val, `"`) && strings.HasSuffix(val, `"`)) ||
			(strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'")) {
			val = val[1 : len(val)-1]
		}
		os.Setenv(key, val)
	}
}
