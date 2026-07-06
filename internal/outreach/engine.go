package outreach

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// Pair is one planned generation unit: an approved company's research report
// plus one verified contact.
type Pair struct {
	Report  research.ResearchReport
	Contact contacts.Contact
}

// Engine is the Outreach Engine.
type Engine struct {
	cfg    Config
	logger *slog.Logger
	store  *Store

	llmCalls atomic.Int64
}

// NewEngine creates a production engine.
func NewEngine(cfg Config, logger *slog.Logger) (*Engine, error) {
	if logger == nil {
		logger = slog.Default()
	}
	store, err := NewStore(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	return &Engine{cfg: cfg, logger: logger, store: store}, nil
}

// Store exposes the draft store (used by the CLI for list/review modes).
func (e *Engine) Store() *Store { return e.store }

// PlanPairs joins approved research reports with discovered contacts. The
// approval guard is absolute: a company whose latest verdict is not APPROVED
// never reaches generation, regardless of what contacts exist for it.
func PlanPairs(
	reports []research.ResearchReport,
	contactsResult *contacts.Result,
	contactsPerCompany int,
) ([]Pair, []Rejection) {
	byCompany := make(map[string]research.ResearchReport, len(reports))
	for _, r := range reports {
		byCompany[r.CompanyID] = r
	}

	var pairs []Pair
	var rejections []Rejection
	if contactsResult == nil {
		return nil, nil
	}
	for _, cc := range contactsResult.Companies {
		report, ok := byCompany[cc.CompanyID]
		if !ok {
			rejections = append(rejections, Rejection{
				CompanyID: cc.CompanyID,
				Reason:    "no research report found for company",
			})
			continue
		}
		if report.Verdict.Verdict != research.VerdictApproved {
			rejections = append(rejections, Rejection{
				CompanyID: cc.CompanyID,
				Reason:    fmt.Sprintf("research verdict is %s — outreach requires APPROVED", report.Verdict.Verdict),
			})
			continue
		}
		n := contactsPerCompany
		if n <= 0 || n > len(cc.Contacts) {
			n = len(cc.Contacts)
		}
		for _, c := range cc.Contacts[:n] { // contacts are pre-sorted: decision makers first
			pairs = append(pairs, Pair{Report: report, Contact: c})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].Report.CompanyID != pairs[j].Report.CompanyID {
			return pairs[i].Report.CompanyID < pairs[j].Report.CompanyID
		}
		return pairs[i].Contact.Name < pairs[j].Contact.Name
	})
	return pairs, rejections
}

// Run generates drafts for all planned pairs. Existing drafts are kept unless
// Force is set — generation is idempotent per (company, contact).
func (e *Engine) Run(ctx context.Context, pairs []Pair, planRejections []Rejection) (*Result, error) {
	start := time.Now()
	metrics := &Metrics{PairsPlanned: len(pairs)}
	companies := make(map[string]bool)
	for _, p := range pairs {
		companies[p.Report.CompanyID] = true
	}
	metrics.CompaniesIn = len(companies)

	drafts := make([]Draft, len(pairs))
	rejections := append([]Rejection{}, planRejections...)
	var rejectionsMu sync.Mutex

	var toGenerate []int
	for i, p := range pairs {
		id := DraftID(p.Report.CompanyID, p.Contact.Name)
		if !e.cfg.Force && e.store.Exists(id) {
			if existing, err := e.store.Get(id); err == nil {
				drafts[i] = existing
				metrics.AlreadyDrafted++
				continue
			}
		}
		toGenerate = append(toGenerate, i)
	}
	e.logger.Info("outreach_workload",
		"pairs", len(pairs), "already_drafted", metrics.AlreadyDrafted, "to_generate", len(toGenerate))

	workers := e.cfg.Workers
	if workers <= 0 {
		workers = 1
	}
	jobs := make(chan int, len(toGenerate))
	var wg sync.WaitGroup
	var metricsMu sync.Mutex

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				p := pairs[idx]
				draft, rejection := e.generateOne(ctx, p)

				metricsMu.Lock()
				if rejection != nil {
					metrics.DraftsRejected++
					if rejection.Reason == "llm generation failed" {
						metrics.Errored++
					}
				} else {
					metrics.DraftsGenerated++
				}
				metricsMu.Unlock()

				if rejection != nil {
					rejectionsMu.Lock()
					rejections = append(rejections, *rejection)
					rejectionsMu.Unlock()
					e.logger.Warn("outreach_draft_rejected",
						"company", p.Report.CompanyName, "contact", p.Contact.Name, "reason", rejection.Reason)
					continue
				}

				drafts[idx] = *draft
				if err := e.store.Put(*draft); err != nil {
					e.logger.Error("outreach_draft_save_failed", "draft", draft.ID, "error", err)
				}
				e.logger.Info("outreach_draft_generated",
					"company", p.Report.CompanyName, "contact", p.Contact.Name,
					"citations", len(draft.Evidence), "status", draft.Status)
			}
		}()
	}
	for _, idx := range toGenerate {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	metrics.LLMCalls = int(e.llmCalls.Load())
	metrics.Duration = time.Since(start)

	final := make([]Draft, 0, len(drafts))
	for _, d := range drafts {
		if d.ID != "" {
			final = append(final, d)
		}
	}

	return &Result{
		Drafts:      final,
		Rejections:  rejections,
		Metrics:     metrics,
		GeneratedAt: time.Now().UTC(),
	}, nil
}

// generateOne runs generation + deterministic verification for a single pair.
func (e *Engine) generateOne(ctx context.Context, p Pair) (*Draft, *Rejection) {
	reject := func(reason string) *Rejection {
		return &Rejection{CompanyID: p.Report.CompanyID, ContactName: p.Contact.Name, Reason: reason}
	}

	if len(p.Report.Evidence) == 0 {
		return nil, reject("research report has no evidence to ground outreach")
	}
	if e.cfg.MaxLLMCalls > 0 && e.llmCalls.Add(1) > int64(e.cfg.MaxLLMCalls) {
		e.llmCalls.Add(-1)
		return nil, reject("llm budget exhausted")
	}

	raw, _, err := generateDraft(ctx, e.cfg.LLMProvider, e.cfg.VendorSummary, p.Report, p.Contact)
	if err != nil {
		e.logger.Error("outreach_generation_failed",
			"company", p.Report.CompanyName, "contact", p.Contact.Name, "error", err)
		return nil, reject("llm generation failed")
	}

	refs, failReason := verifyDraft(raw, p.Report)
	if failReason != "" {
		return nil, reject(failReason)
	}

	return &Draft{
		ID:                   DraftID(p.Report.CompanyID, p.Contact.Name),
		CompanyID:            p.Report.CompanyID,
		CompanyName:          p.Report.CompanyName,
		ContactID:            p.Contact.ID,
		ContactName:          p.Contact.Name,
		ContactRole:          p.Contact.Role,
		ColdEmail:            ColdEmail{Subject: raw.Subject, Body: raw.EmailBody},
		LinkedInMessage:      raw.LinkedInMessage,
		FollowUps:            raw.FollowUps,
		PersonalizationNotes: raw.PersonalizationNotes,
		TalkingPoints:        raw.TalkingPoints,
		Evidence:             refs,
		Status:               StatusPendingApproval,
		GeneratedAt:          time.Now().UTC(),
		Model:                e.cfg.ModelName,
	}, nil
}

// Save persists the run result as a JSON artifact.
func Save(path string, result *Result) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("outreach: marshaling result: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}
