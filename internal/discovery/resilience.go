package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	lsearch "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/collector"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/safety"
)

func (e *Engine) loadCheckpoint(ctx context.Context) (int, string, int) {
	if !e.resume {
		return 0, "", 0
	}

	chk, err := e.safetyScheduler.Checkpoint.Load()
	if err != nil || chk == nil {
		e.logger.Info("[DISCOVERY] No checkpoint found or failed to load. Starting fresh.")
		return 0, "", 0
	}

	e.logger.Info("[DISCOVERY] Resuming from query-level checkpoint",
		"query_index", chk.CurrentQueryIndex,
		"query_text", chk.CurrentQueryText,
		"page", chk.CurrentPage,
	)

	e.safetyScheduler.Budget().SetRemaining(chk.RemainingRiskBudget)

	e.globalSeenMu.Lock()
	e.processedCompanyIDs = make(map[string]bool)
	for _, id := range chk.ProcessedCompanyIDs {
		e.processedCompanyIDs[id] = true
		e.globalSeen[id] = true
	}
	e.failedCompanyIDs = make(map[string]bool)
	for _, id := range chk.FailedCompanyIDs {
		e.failedCompanyIDs[id] = true
		e.globalSeen[id] = true
	}
	e.skippedCompanyIDs = make(map[string]bool)
	for _, id := range chk.SkippedCompanyIDs {
		e.skippedCompanyIDs[id] = true
		e.globalSeen[id] = true
	}
	e.globalSeenMu.Unlock()

	e.discoveredMu.Lock()
	for _, urlStr := range chk.DiscoveredCompanies {
		e.discoveredURLs = append(e.discoveredURLs, types.DiscoveredURL{
			URL:  urlStr,
			Type: "company",
		})
	}
	e.discoveredMu.Unlock()

	e.retryQueue = make(map[string]RetryItem)
	for k, v := range chk.RetryQueue {
		e.retryQueue[k] = RetryItem{
			URL:       v.URL,
			Query:     v.Query,
			Attempts:  v.Attempts,
			NextRetry: v.NextRetry,
			LastErr:   v.LastErr,
		}
	}

	// Restore next resume time and check if we are currently rate-limited
	if chk.DiscoveryState == string(StateRateLimited) && time.Now().Before(chk.NextResumeTime) {
		waitDur := time.Until(chk.NextResumeTime)
		e.logger.Info("[DISCOVERY] Rate limit cooldown in progress, waiting...", "duration", waitDur.Round(time.Second))
		fmt.Printf("[DISCOVERY] Cooldown in progress. Waiting for %s...\n", waitDur.Round(time.Second))
		select {
		case <-ctx.Done():
			return 0, "", 0
		case <-time.After(waitDur):
		}
	}

	return chk.CurrentQueryIndex, chk.CurrentQueryText, chk.CurrentPage
}

func mapRetryQueue(queue map[string]RetryItem) map[string]safety.RetryItemState {
	m := make(map[string]safety.RetryItemState)
	for k, v := range queue {
		m[k] = safety.RetryItemState{
			URL:       v.URL,
			Query:     v.Query,
			Attempts:  v.Attempts,
			NextRetry: v.NextRetry,
			LastErr:   v.LastErr,
		}
	}
	return m
}

func (e *Engine) SaveCheckpointState(queryIdx int, queryText string, pageNum int) {
	e.SaveCheckpointDetailed(queryIdx, queryText, pageNum, 0, 0, 0)
}

func (e *Engine) SaveCheckpointDetailed(queryIdx int, queryText string, pageNum int, cursorOffset int, totalQueries int, totalPages int) {
	e.globalSeenMu.Lock()
	processed := make([]string, 0, len(e.processedCompanyIDs))
	for k := range e.processedCompanyIDs {
		processed = append(processed, k)
	}
	failed := make([]string, 0, len(e.failedCompanyIDs))
	for k := range e.failedCompanyIDs {
		failed = append(failed, k)
	}
	skipped := make([]string, 0, len(e.skippedCompanyIDs))
	for k := range e.skippedCompanyIDs {
		skipped = append(skipped, k)
	}
	e.globalSeenMu.Unlock()

	e.discoveredMu.Lock()
	var discovered []string
	for _, u := range e.discoveredURLs {
		discovered = append(discovered, u.URL)
	}
	e.discoveredMu.Unlock()

	state := safety.CheckpointState{
		CurrentQueryIndex:   queryIdx,
		CurrentQueryText:    queryText,
		CurrentPage:         pageNum,
		CursorOffset:        cursorOffset,
		TotalQueries:        totalQueries,
		TotalPages:          totalPages,
		DiscoveredCompanies: discovered,
		ProcessedCompanyIDs: processed,
		FailedCompanyIDs:    failed,
		SkippedCompanyIDs:   skipped,
		RetryQueue:          mapRetryQueue(e.retryQueue),
		DiscoveryState:      string(e.discoveryState),
		NextResumeTime:      e.nextResumeTime,
		RemainingRiskBudget: e.safetyScheduler.Budget().GetRemaining(),
	}

	e.logger.Info("[DISCOVERY] Saving checkpoint", "query_index", queryIdx, "processed", len(processed), "failed", len(failed))
	_ = e.safetyScheduler.Checkpoint.Save(state)
	e.safetyScheduler.Metrics.Save()

	// Persist the output graph incrementally as well
	e.activeGraphMu.Lock()
	if e.activeGraph != nil {
		outPath := e.cfg.OutputGraphPath
		if outPath == "" {
			outPath = "discovery-graph.json"
		}
		graphData, err := json.MarshalIndent(e.activeGraph, "", "  ")
		if err == nil {
			_ = os.WriteFile(outPath, graphData, 0644)
		}
	}
	e.activeGraphMu.Unlock()
}

func (e *Engine) isBrowserCrash(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "channel is closed") ||
		strings.Contains(errStr, "lost connection") ||
		strings.Contains(errStr, "invalid target") ||
		strings.Contains(errStr, "context canceled") ||
		strings.Contains(errStr, "connection reset")
}

func (e *Engine) handleBrowserCrash(ctx context.Context) {
	e.relaunchMu.Lock()
	defer e.relaunchMu.Unlock()

	e.discoveryState = StateRecovering
	e.logger.Warn("[DISCOVERY] Browser crash detected, recovering...")

	if err := e.browserManager.Restart(ctx); err != nil {
		e.logger.Error("[DISCOVERY] Failed to restart browser manager", "error", err)
		return
	}

	// Re-initialize tab pool
	tabCount := e.cfg.MaxBrowserTabs
	if tabCount <= 0 {
		tabCount = 5
	}
	if e.tabPool != nil {
		_ = e.tabPool.Close()
	}
	e.tabPool = NewTabPool(e.browserManager.Browser(), tabCount)
	if err := e.tabPool.Initialize(ctx); err != nil {
		e.logger.Error("[DISCOVERY] Failed to initialize new tab pool", "error", err)
	}

	// Re-initialize navigators in collectors
	nav := navigator.New(e.browserManager.Browser(), e.cfg.Search, e.safetyScheduler)
	e.navigator = nav
	e.searchEngine = lsearch.New(nav, e.cfg.DebugBrowser)
	e.companyCollector = collector.NewCompanyCollector(nav, e.cfg.DebugBrowser)
	e.postCollector = collector.NewPostCollector(nav, e.cfg.DebugBrowser)

	// Validate/prompt session
	if err := e.browserManager.ValidateSession(ctx); err != nil {
		e.discoveryState = StateWaitingForLogin
		_ = e.browserManager.WaitForManualLogin(ctx)
	}

	e.discoveryState = StateRunning
	e.logger.Info("[DISCOVERY] Browser recovered successfully")
}

func (e *Engine) handleRateLimit(ctx context.Context, queryIdx int, queryText string, pageNum int) {
	e.relaunchMu.Lock()
	defer e.relaunchMu.Unlock()

	e.discoveryState = StateRateLimited
	e.logger.Warn("[DISCOVERY] Rate limited. Stopping crawl immediately.")
	e.rlEventsCount++

	cooldown := 30 * time.Minute
	e.nextResumeTime = time.Now().Add(cooldown)

	// Save state
	e.SaveCheckpointDetailed(queryIdx, queryText, pageNum, 0, 0, e.cfg.Search.MaxPages)

	// Close browser
	_ = e.browserManager.Close()

	e.logger.Info("[DISCOVERY] Retrying after cooldown", "cooldown_end", e.nextResumeTime.Format(time.RFC3339))
	fmt.Printf("[DISCOVERY] Rate limited! Cooldown scheduled for 30 minutes. Resuming at %s\n", e.nextResumeTime.Format("15:04:05"))

	// Non-blocking check/sleep
	select {
	case <-ctx.Done():
		return
	case <-time.After(cooldown):
	}

	// Cooldown elapsed, recovering!
	e.discoveryState = StateRecovering
	e.logger.Info("[DISCOVERY] Cooldown ended, resuming discovery...")
	fmt.Println("[DISCOVERY] Cooldown ended, resuming discovery...")

	if err := e.browserManager.Launch(ctx); err != nil {
		e.logger.Error("[DISCOVERY] Failed to launch browser after cooldown", "error", err)
	}

	// Re-initialize tab pool
	tabCount := e.cfg.MaxBrowserTabs
	if tabCount <= 0 {
		tabCount = 5
	}
	if e.tabPool != nil {
		_ = e.tabPool.Close()
	}
	e.tabPool = NewTabPool(e.browserManager.Browser(), tabCount)
	if err := e.tabPool.Initialize(ctx); err != nil {
		e.logger.Error("[DISCOVERY] Failed to initialize new tab pool", "error", err)
	}

	// Re-initialize navigators in collectors
	nav := navigator.New(e.browserManager.Browser(), e.cfg.Search, e.safetyScheduler)
	e.navigator = nav
	e.searchEngine = lsearch.New(nav, e.cfg.DebugBrowser)
	e.companyCollector = collector.NewCompanyCollector(nav, e.cfg.DebugBrowser)
	e.postCollector = collector.NewPostCollector(nav, e.cfg.DebugBrowser)

	// Validate/prompt session
	if err := e.browserManager.ValidateSession(ctx); err != nil {
		e.discoveryState = StateWaitingForLogin
		_ = e.browserManager.WaitForManualLogin(ctx)
	}

	e.discoveryState = StateRunning
}

// handleBudgetExhaustion is triggered when the safety scheduler has no remaining risk budget.
// It follows the same graceful lifecycle as handleRateLimit but uses a shorter cooldown (5 min)
// because budget exhaustion does not imply a LinkedIn block, only session fatigue.
func (e *Engine) handleBudgetExhaustion(ctx context.Context, queryIdx int, queryText string, pageNum int) {
	e.relaunchMu.Lock()
	defer e.relaunchMu.Unlock()

	e.discoveryState = StateRecovering
	e.logger.Warn("[DISCOVERY] Safety scheduler budget exhausted. Triggering recovery.")

	cooldown := 5 * time.Minute
	e.nextResumeTime = time.Now().Add(cooldown)

	// Save state before closing browser
	e.SaveCheckpointDetailed(queryIdx, queryText, pageNum, 0, 0, e.cfg.Search.MaxPages)

	// Close browser
	_ = e.browserManager.Close()

	fmt.Printf("[DISCOVERY] Budget exhausted! Cooldown for %s. Resuming at %s\n",
		cooldown, e.nextResumeTime.Format("15:04:05"))

	select {
	case <-ctx.Done():
		return
	case <-time.After(cooldown):
	}

	// Reset the scheduler so the fresh session starts with a full budget
	e.safetyScheduler.Reset()
	e.logger.Info("[DISCOVERY] Safety scheduler reset after budget cooldown.")

	// Launch fresh browser
	if err := e.browserManager.Launch(ctx); err != nil {
		e.logger.Error("[DISCOVERY] Failed to launch browser after budget cooldown", "error", err)
		return
	}

	// Re-initialize tab pool
	tabCount := e.cfg.MaxBrowserTabs
	if tabCount <= 0 {
		tabCount = 5
	}
	if e.tabPool != nil {
		_ = e.tabPool.Close()
	}
	e.tabPool = NewTabPool(e.browserManager.Browser(), tabCount)
	if err := e.tabPool.Initialize(ctx); err != nil {
		e.logger.Error("[DISCOVERY] Failed to initialize new tab pool after budget cooldown", "error", err)
	}

	// Re-initialize navigators
	nav := navigator.New(e.browserManager.Browser(), e.cfg.Search, e.safetyScheduler)
	e.navigator = nav
	e.searchEngine = lsearch.New(nav, e.cfg.DebugBrowser)
	e.companyCollector = collector.NewCompanyCollector(nav, e.cfg.DebugBrowser)
	e.postCollector = collector.NewPostCollector(nav, e.cfg.DebugBrowser)

	// Validate/prompt session
	if err := e.browserManager.ValidateSession(ctx); err != nil {
		e.discoveryState = StateWaitingForLogin
		_ = e.browserManager.WaitForManualLogin(ctx)
	}

	e.discoveryState = StateRunning
	e.logger.Info("[DISCOVERY] Budget recovery complete — resuming with fresh session.")
}

// canDispatchRetries returns true only when the system is in a state where retries can
// actually be executed: budget available, not rate-limited, cooldown elapsed.
func (e *Engine) canDispatchRetries() bool {
	if e.safetyScheduler.IsBudgetExhausted() {
		return false
	}
	if e.discoveryState == StateRateLimited {
		return false
	}
	if time.Now().Before(e.nextResumeTime) {
		return false
	}
	return true
}

func (e *Engine) printLiveMonitor(currentQuery string, currentCompany string) {
	e.globalSeenMu.Lock()
	processedCount := len(e.processedCompanyIDs)
	failedCount := len(e.failedCompanyIDs)
	skippedCount := len(e.skippedCompanyIDs)
	e.globalSeenMu.Unlock()

	elapsed := time.Since(e.metricsTracker.TotalStart)
	avgTime := 15 * time.Second
	if processedCount > 0 {
		avgTime = elapsed / time.Duration(processedCount)
	}

	e.targetCompanyMu.Lock()
	totalTargetCount := len(e.targetCompanyURLs)
	e.targetCompanyMu.Unlock()

	retryCount := len(e.retryQueue)
	remaining := totalTargetCount - processedCount - failedCount - skippedCount - retryCount
	if remaining < 0 {
		remaining = 0
	}
	eta := avgTime * time.Duration(remaining+retryCount)

	// Calculate companies per minute
	cpm := 0.0
	if elapsed.Minutes() > 0 {
		cpm = float64(processedCount) / elapsed.Minutes()
	}

	// Browser state
	browserState := "Healthy"
	if e.discoveryState == StateRecovering {
		browserState = "Restarting"
	} else if e.discoveryState == StateRateLimited {
		browserState = "Closed (cooldown)"
	}

	// Scheduler state
	schedulerState := "Normal"
	if e.safetyScheduler.IsBudgetExhausted() {
		schedulerState = "Budget Exhausted"
	} else if e.discoveryState == StateRateLimited {
		schedulerState = "Rate Limited"
	}

	// Risk budget
	budgetRemaining := e.safetyScheduler.Budget().GetRemaining()
	budgetInitial := e.safetyScheduler.Budget().InitialBudget

	// Cooldown remaining
	cooldownStr := "—"
	if time.Now().Before(e.nextResumeTime) {
		cooldownStr = time.Until(e.nextResumeTime).Round(time.Second).String()
	}

	// Workers running (atomic counter updated by workers themselves)
	workersRunning := int(atomic.LoadInt32(&e.activeWorkers))

	fmt.Println()
	fmt.Println("──────────────────────────────────────────────────────────")
	fmt.Printf("[DISCOVERY] LIVE MONITOR (%s)\n", e.discoveryState)
	fmt.Printf("[DISCOVERY]   Current Query:       %q\n", currentQuery)
	fmt.Printf("[DISCOVERY]   Current Company:     %s\n", currentCompany)
	fmt.Println("[DISCOVERY]")
	fmt.Printf("[DISCOVERY]   Browser:             %s\n", browserState)
	fmt.Printf("[DISCOVERY]   Scheduler:           %s\n", schedulerState)
	fmt.Printf("[DISCOVERY]   Risk Budget:         %d / %d remaining\n", budgetRemaining, budgetInitial)
	fmt.Printf("[DISCOVERY]   Workers Running:     %d\n", workersRunning)
	fmt.Printf("[DISCOVERY]   Cooldown Remaining:  %s\n", cooldownStr)
	fmt.Println("[DISCOVERY]")
	fmt.Printf("[DISCOVERY]   Discovered URLs:     %d\n", totalTargetCount)
	fmt.Printf("[DISCOVERY]   Processed:           %d\n", processedCount)
	fmt.Printf("[DISCOVERY]   Pending:             %d\n", remaining)
	fmt.Printf("[DISCOVERY]   Retrying:            %d\n", retryCount)
	fmt.Printf("[DISCOVERY]   Permanent Failures:  %d\n", failedCount)
	fmt.Printf("[DISCOVERY]   Skipped:             %d\n", skippedCount)
	fmt.Println("[DISCOVERY]")
	fmt.Printf("[DISCOVERY]   Average Speed:       %.2f companies/min\n", cpm)
	fmt.Printf("[DISCOVERY]   Estimated Completion: %s (avg %s/company)\n", eta.Round(time.Second), avgTime.Round(time.Millisecond))
	fmt.Println("──────────────────────────────────────────────────────────")
	fmt.Println()
}


func (e *Engine) VerifyAccountingInvariant() error {
	e.globalSeenMu.Lock()
	processed := len(e.processedCompanyIDs)
	failed := len(e.failedCompanyIDs)
	skipped := len(e.skippedCompanyIDs)
	retries := len(e.retryQueue)
	e.globalSeenMu.Unlock()

	e.targetCompanyMu.Lock()
	discovered := len(e.targetCompanyURLs)

	remaining := 0
	e.globalSeenMu.Lock()
	for _, u := range e.targetCompanyURLs {
		norm := normalizer.NormalizeURL(u.URL)
		if norm == "" {
			continue
		}
		if !e.processedCompanyIDs[norm] && !e.failedCompanyIDs[norm] && !e.skippedCompanyIDs[norm] {
			if _, inRetry := e.retryQueue[norm]; !inRetry {
				remaining++
			}
		}
	}
	e.globalSeenMu.Unlock()
	e.targetCompanyMu.Unlock()

	sum := processed + failed + skipped + retries + remaining
	if sum != discovered {
		return fmt.Errorf("accounting invariant violated: processed(%d) + failed(%d) + skipped(%d) + retry_queue(%d) + remaining(%d) = %d; expected %d",
			processed, failed, skipped, retries, remaining, sum, discovered)
	}
	return nil
}
