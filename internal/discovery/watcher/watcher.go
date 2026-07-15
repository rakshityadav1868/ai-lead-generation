// Package watcher is the always-on LinkedIn signal poller.
// It claims watcher_jobs, paces work across a voyager account pool, and writes
// linkedin_signals with write-time ICP matching.
package watcher

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Finding is one raw poll result before ICP matching / persistence.
type Finding struct {
	SignalKind        string
	PersonLinkedInURL string
	PersonName        string
	PersonTitle       string
	CompanyDomain     string
	CompanyName       string
	// PersonLocation is LinkedIn secondarySubtitle (city/region) when present.
	// Used to reject cookie-local suggestions outside campaign ICP countries.
	PersonLocation string
	// ProfileURN is urn:li:fsd_profile:ACo… when known from search cards.
	// Preferred over vanity for experience/date API calls.
	ProfileURN string
	// PhotoURL is a LinkedIn CDN profile image when Voyager returns one.
	PhotoURL    string
	SourceURL   string
	TextSnippet string
	ObservedAt  time.Time
	// Evidence is machine provenance from the poll path (never forged user text).
	// e.g. signalstore.EvidenceLinkedInRecentlyChangedJobs
	Evidence []string
}

// Poller executes one job against LinkedIn (or a test double).
type Poller interface {
	Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error)
}

// DryPoller returns no network findings.
type DryPoller struct{}

func (DryPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error) {
	_ = ctx
	_ = account
	_ = job
	return nil, nil
}

// StubPoller returns fixed findings for tests.
type StubPoller struct {
	Findings       []Finding
	HardStopStatus int
	HardStopLoc    string
}

func (s StubPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error) {
	_ = ctx
	if s.HardStopStatus != 0 && account != nil {
		if voyager.ClassifyHTTPError(s.HardStopStatus, s.HardStopLoc, "") {
			account.HardStop(time.Now())
		}
	}
	out := make([]Finding, len(s.Findings))
	copy(out, s.Findings)
	for i := range out {
		if out[i].ObservedAt.IsZero() {
			out[i].ObservedAt = time.Now().UTC()
		}
		if out[i].SignalKind == "" {
			out[i].SignalKind = kindForJob(job)
		}
		// Never inject free-pass path evidence. Hiring + job_change both require
		// real language/insight text in EvaluateBuyer.
	}
	return out, nil
}

// Watcher runs poll cycles against a Repository + account Pool.
type Watcher struct {
	repo   signalstore.Repository
	pool   *voyager.Pool
	poller Poller
	log    *slog.Logger

	StaleAfter     time.Duration
	JobsPerTick    int
	IdleSleep      time.Duration
	RequireAccount bool
	// CampaignID when set scopes claim + warm-lead counting to one launched agent.
	CampaignID string
	// CookieReloader hot-swaps li_at from DB without process restart (Settings change).
	// Called at most every ~2 minutes from RunOnce.
	CookieReloader func(ctx context.Context)
	lastCookieLoad time.Time
}

// New builds a Watcher.
func New(repo signalstore.Repository, pool *voyager.Pool, poller Poller, log *slog.Logger) *Watcher {
	if poller == nil {
		poller = DryPoller{}
	}
	if log == nil {
		log = slog.Default()
	}
	if pool == nil {
		pool = voyager.NewPool()
	}
	return &Watcher{
		repo:           repo,
		pool:           pool,
		poller:         poller,
		log:            log,
		StaleAfter:     90 * time.Second,
		JobsPerTick:    12,
		IdleSleep:      1 * time.Second,
		RequireAccount: false,
	}
}

// RunOnce processes at most one poll per ready account.
//
// Invariant: NEVER claim a job unless an account is ready to poll immediately.
// That kills the claim→release→reclaim spam loop (the old "release job — no ready
// account" thrash).
func (w *Watcher) RunOnce(ctx context.Context) (processed int, written int, err error) {
	now := time.Now()

	// Hot-reload LinkedIn cookies from app settings without Ctrl+C restart.
	if w.CookieReloader != nil && (w.lastCookieLoad.IsZero() || now.Sub(w.lastCookieLoad) >= 2*time.Minute) {
		w.CookieReloader(ctx)
		w.lastCookieLoad = now
	}

	if w.RequireAccount {
		if w.pool.Len() == 0 {
			return 0, 0, nil
		}
		// Single check + optional short sleep — NEVER claim while cooling.
		// Do not loop forever here (that hung tests and delayed cancels).
		wait := w.pool.SoonestWait(now)
		if wait < 0 {
			w.log.Info("no usable LinkedIn account — idle tick")
			return 0, 0, nil
		}
		if wait > 0 {
			sleepFor := wait
			if sleepFor > 15*time.Second {
				sleepFor = 15 * time.Second
			}
			w.log.Info("account gap — sleeping (no job claim)", "wait", sleepFor.String())
			select {
			case <-ctx.Done():
				return 0, 0, ctx.Err()
			case <-time.After(sleepFor):
			}
			// One re-check after sleep. If still cooling (partial 15s cap, clock skew),
			// leave without claiming — next RunOnce will wait again. No claim/release spin.
			now = time.Now()
			wait = w.pool.SoonestWait(now)
			if wait != 0 {
				return 0, 0, nil
			}
		}
	}

	// Only claim as many jobs as we have ready accounts *right now*.
	ready := w.countReadyAccounts(now)
	if w.RequireAccount && ready == 0 {
		// Race: became unready between SoonestWait and here — do not claim.
		return 0, 0, nil
	}
	limit := w.JobsPerTick
	if ready > 0 && limit > ready {
		limit = ready
	}
	if !w.RequireAccount {
		// Dry/stub tests: allow configured batch.
		if limit < 1 {
			limit = 1
		}
	} else if limit < 1 {
		// RequireAccount + ready>=1 should never hit this; belt-and-suspenders.
		return 0, 0, nil
	}

	jobs, err := w.repo.ClaimJobs(ctx, limit, w.StaleAfter, w.CampaignID)
	if err != nil {
		return 0, 0, err
	}
	if len(jobs) == 0 {
		return 0, 0, nil
	}

	for i, job := range jobs {
		select {
		case <-ctx.Done():
			w.releaseJobs(ctx, jobs[i:])
			return processed, written, ctx.Err()
		default:
		}

		now = time.Now()
		// Multi-tenant isolation: job runs only on the campaign owner's cookie.
		// Fallback: round-robin NextAvailable (tests / single shared pool without bindings).
		var acct *voyager.Account
		if w.pool.HasCampaignBindings() {
			acct = w.pool.ForCampaignReady(job.CampaignID, now)
			if acct == nil {
				// Owner cookie cooling, exhausted, or unbound — release this job only.
				_ = w.repo.ReleaseJob(ctx, job.ID)
				if bound := w.pool.ForCampaign(job.CampaignID); bound == nil {
					w.log.Warn("no LinkedIn cookie bound for campaign — job released",
						"job", job.ID, "campaign", job.CampaignID)
				} else {
					w.log.Info("campaign cookie not ready — job released for later",
						"job", job.ID, "campaign", job.CampaignID, "account", bound.ID)
				}
				continue
			}
		} else {
			acct = w.pool.NextAvailable(now)
		}
		if acct == nil {
			if w.RequireAccount {
				// Rare after pre-wait (e.g. soft-disable mid-batch). Release ALL
				// remaining claims so they are free immediately — never leave them
				// stuck until StaleAfter, and never re-claim/release in a tight loop.
				w.releaseJobs(ctx, jobs[i:])
				w.log.Info("account not ready after claim — released remaining, ending tick",
					"job", job.ID, "kind", job.JobKind, "released", len(jobs)-i)
				return processed, written, nil
			}
			// Dry path (no LinkedIn account required)
			findings, perr := w.poller.Poll(ctx, nil, job)
			if perr != nil {
				processed++
				continue
			}
			n := w.persistFindings(ctx, job, findings)
			written += n
			processed++
			continue
		}

		w.log.Info("polling",
			"job", job.ID,
			"kind", job.JobKind,
			"account", acct.ID,
			"campaign", job.CampaignID,
			"target", firstNonEmpty(job.TargetURL, job.TargetKeyword),
		)
		findings, pollErr := w.poller.Poll(ctx, acct, job)
		// Pacing is per-HTTP inside HTTPClient.GetJSON — do NOT RecordSuccess here
		// (that double-counted and made job-level gaps while GETs still burst).
		if pollErr != nil {
			w.log.Warn("watcher poll failed", "job", job.ID, "kind", job.JobKind, "account", acct.ID, "err", pollErr)
			if voyager.IsBootstrapError(pollErr) && !acct.IsHardStopped(time.Now()) {
				acct.SoftDisable(time.Now(), 2*time.Hour)
				w.log.Info("account soft-disabled after session failure", "account", acct.ID)
			}
			processed++
			continue
		}
		if len(findings) == 0 {
			// Explicit zero-yield so ops can see why batch isn't filling (not silent 5m idle).
			w.log.Info("0 findings this job",
				"job", job.ID,
				"kind", job.JobKind,
				"account", acct.ID,
				"target", firstNonEmpty(job.TargetURL, job.TargetKeyword),
				"hint", zeroFindingsHint(job.JobKind),
			)
		}
		n := w.persistFindings(ctx, job, findings)
		written += n
		processed++
	}
	return processed, written, nil
}

// zeroFindingsHint explains common empty outcomes per signal kind (ops / user-facing logs).
func zeroFindingsHint(kind string) string {
	switch kind {
	case signalstore.JobJobChange:
		return "no ICP buyer with role start ≤150d (filter/geo/title miss or all older than window)"
	case signalstore.JobHiring:
		return "no hiring posts matched keyword / no ICP people at hiring cos"
	case signalstore.JobCompetitorPosts:
		return "no competitor posts, no comments, or only competitor staff filtered out"
	case signalstore.JobPainKeywords:
		return "no posts matching pain keyword for ICP authors"
	case signalstore.JobFunding:
		return "no posts with real funding language"
	default:
		return "poll returned empty — check cookie, geo, ICP titles, daily search budget"
	}
}

// countReadyAccounts returns how many pool accounts can take a call right now.
func (w *Watcher) countReadyAccounts(now time.Time) int {
	ready := 0
	for _, a := range w.pool.Accounts() {
		if a.Available(now) && a.WaitDuration(now, w.pool.RNG()) == 0 {
			ready++
		}
	}
	return ready
}

// releaseJobs puts claimed-but-unprocessed jobs back on the queue.
func (w *Watcher) releaseJobs(ctx context.Context, jobs []signalstore.WatcherJob) {
	for _, j := range jobs {
		_ = w.repo.ReleaseJob(ctx, j.ID)
	}
}

func (w *Watcher) persistFindings(ctx context.Context, job signalstore.WatcherJob, findings []Finding) int {
	written := 0
	for _, f := range findings {
		kind := firstNonEmpty(f.SignalKind, kindForJob(job))
		icp := signalstore.ICPCriteria{
			Titles:      job.ICPTitles,
			Seniorities: job.ICPSeniorities,
			Industries:  job.ICPIndustries,
			Sizes:       job.ICPSizes,
			Locations:   job.ICPLocations,
		}
		// Never evaluate without geo allowlist — cookie locale would slip through.
		if len(icp.Locations) == 0 {
			icp.Locations = []string{"United States", "United Kingdom", "Canada", "Australia"}
		}
		// Single quality gate for all five signal kinds (buyer vs junk/staff).
		competitorTarget := ""
		if job.JobKind == signalstore.JobCompetitorPosts || kind == signalstore.KindCompetitorEngagement {
			competitorTarget = job.TargetURL
		}
		eval := signalstore.EvaluateBuyerWithSource(
			kind,
			f.PersonName, f.PersonTitle, f.CompanyName, f.PersonLinkedInURL, "",
			f.TextSnippet,
			f.SourceURL,
			competitorTarget,
			f.PersonLocation,
			icp,
			f.Evidence...,
		)
		if !eval.Match {
			w.log.Info("skip non-buyer",
				"name", f.PersonName,
				"title", shortTitle(f.PersonTitle),
				"kind", kind,
				"reason", eval.Reason,
			)
		}

		sig := signalstore.Signal{
			CampaignID:        job.CampaignID,
			SignalKind:        kind,
			PersonLinkedInURL: f.PersonLinkedInURL,
			PersonName:        f.PersonName,
			PersonTitle:       f.PersonTitle,
			CompanyDomain:     f.CompanyDomain,
			CompanyName:       f.CompanyName,
			PhotoURL:          f.PhotoURL,
			SourceURL:         f.SourceURL,
			TextSnippet:       f.TextSnippet,
			ICPMatch:          eval.Match,
			ObservedAt:        f.ObservedAt,
		}
		if _, ierr := w.repo.InsertSignal(ctx, sig); ierr != nil {
			w.log.Warn("insert signal failed", "err", ierr)
			continue
		}
		if eval.Promote {
			isNew, perr := w.repo.PromoteWarmLead(ctx, sig)
			if perr != nil {
				w.log.Warn("promote warm lead failed", "name", sig.PersonName, "err", perr)
			} else if isNew {
				// Count UNIQUE people only (batch target = unique ICP contacts).
				written++
				w.log.Info("warm lead → contacts",
					"name", sig.PersonName,
					"signal", signalstore.SignalLabel(sig.SignalKind),
					"linkedin", sig.PersonLinkedInURL,
					"buyer_reason", eval.Reason,
					"unique", true,
				)
			} else {
				w.log.Info("warm lead already in contacts (skip duplicate count)",
					"name", sig.PersonName,
					"linkedin", sig.PersonLinkedInURL,
				)
			}
		}
	}
	return written
}

// Run loops until ctx is cancelled.
func (w *Watcher) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		n, written, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.Error("watcher tick", "err", err)
		} else if n > 0 {
			w.log.Info("watcher tick", "jobs", n, "signals_matched", written)
		}
		// Adaptive idle: if we did work, short pause; if not, slightly longer.
		sleep := w.IdleSleep
		if sleep <= 0 {
			sleep = time.Second
		}
		if n == 0 && written == 0 {
			// Avoid tight spin when idle (no jobs or still cooling).
			if sleep < 2*time.Second {
				sleep = 2 * time.Second
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(sleep):
		}
	}
}

// BatchResult is the outcome of one production batch (~1h window, then 14h rest).
type BatchResult struct {
	JobsProcessed int
	LeadsWritten  int // warm contacts promoted (ICP buyers)
	Ticks         int
	Duration      time.Duration
	HitTarget     bool
	HitDeadline   bool
}

// RunBatch polls until lead target is hit or max duration elapses (or ctx cancel).
// Designed for scheduled runs: ~1h work → stop → next window after ~14h, aiming
// for N quality leads (default 35) across five signal kinds with safe pacing.
//
// Restart-safe: seeds LeadsWritten from Contacts already in the store so Ctrl+C /
// re-run continues toward target unique people (does not reset progress to 0).
func (w *Watcher) RunBatch(ctx context.Context, targetLeads int, maxDur time.Duration) (BatchResult, error) {
	if targetLeads <= 0 {
		targetLeads = 35
	}
	if maxDur <= 0 {
		maxDur = 1 * time.Hour
	}
	start := time.Now()
	deadline := start.Add(maxDur)
	var res BatchResult

	// Resume from DB for this campaign only (not global leftover contacts).
	if n, err := w.repo.CountWarmLeads(ctx, w.CampaignID); err != nil {
		w.log.Warn("count existing warm leads failed — starting from 0", "err", err)
	} else if n > 0 {
		res.LeadsWritten = n
		w.log.Info("batch resume from existing contacts",
			"campaign", w.CampaignID,
			"already_have", n, "target", targetLeads, "still_need", max(0, targetLeads-n))
	}

	w.log.Info("batch started",
		"campaign", w.CampaignID,
		"target_leads", targetLeads,
		"leads_so_far", res.LeadsWritten,
		"max_duration", maxDur.String(),
		"jobs_per_tick", w.JobsPerTick,
		"stale_after", w.StaleAfter.String(),
	)

	for {
		if ctx.Err() != nil {
			res.Duration = time.Since(start)
			w.log.Info("batch stopped (interrupt/cancel)",
				"leads", res.LeadsWritten, "target", targetLeads, "duration", res.Duration.String(),
				"note", "contacts are saved — re-run -batch to continue from leads_so_far")
			return res, ctx.Err()
		}
		if time.Now().After(deadline) {
			res.HitDeadline = true
			res.Duration = time.Since(start)
			w.log.Info("batch deadline reached",
				"leads", res.LeadsWritten, "target", targetLeads, "ticks", res.Ticks)
			return res, nil
		}
		if res.LeadsWritten >= targetLeads {
			res.HitTarget = true
			res.Duration = time.Since(start)
			w.log.Info("batch target hit",
				"leads", res.LeadsWritten, "target", targetLeads, "ticks", res.Ticks,
				"duration", res.Duration.String())
			return res, nil
		}

		// Bound each tick by remaining time.
		tickCtx := ctx
		var cancel context.CancelFunc
		rem := time.Until(deadline)
		if rem < 30*time.Second {
			rem = 30 * time.Second
		}
		if rem > 2*time.Minute {
			rem = 2 * time.Minute
		}
		tickCtx, cancel = context.WithTimeout(ctx, rem)
		n, written, err := w.RunOnce(tickCtx)
		cancel()
		res.Ticks++
		res.JobsProcessed += n
		res.LeadsWritten += written
		if err != nil && ctx.Err() == nil && tickCtx.Err() == nil {
			w.log.Error("batch tick", "err", err)
		} else if n > 0 || written > 0 {
			w.log.Info("batch tick",
				"jobs", n, "leads_this_tick", written,
				"leads_total", res.LeadsWritten, "target", targetLeads)
		}

		sleep := w.IdleSleep
		if sleep <= 0 {
			sleep = time.Second
		}
		if n == 0 && written == 0 {
			if sleep < 2*time.Second {
				sleep = 2 * time.Second
			}
		}
		// Don't sleep past deadline.
		if time.Now().Add(sleep).After(deadline) {
			sleep = time.Until(deadline)
			if sleep < 0 {
				sleep = 0
			}
		}
		select {
		case <-ctx.Done():
			res.Duration = time.Since(start)
			return res, ctx.Err()
		case <-time.After(sleep):
		}
	}
}

func kindForJob(job signalstore.WatcherJob) string {
	switch job.JobKind {
	case signalstore.JobCompetitorPosts:
		return signalstore.KindCompetitorEngagement
	case signalstore.JobPainKeywords:
		return signalstore.KindPainPost
	case signalstore.JobHiring:
		return signalstore.KindHiring
	case signalstore.JobJobChange:
		return signalstore.KindJobChange
	case signalstore.JobFunding:
		return signalstore.KindFunding
	default:
		return signalstore.KindPainPost
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func shortTitle(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 80 {
		return s
	}
	return s[:77] + "..."
}
