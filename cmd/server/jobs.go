package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// runJob creates an onboarding_jobs row and executes fn in the background.
// Progress and results are persisted through the job's store methods so the
// frontend can poll the same row across page refreshes. Panics become job
// failures rather than crashing the server.
func (s *server) runJob(userID, campaignID, kind string, stages []store.JobStage,
	timeout time.Duration, fn func(ctx context.Context, jobID string) (any, error)) (string, error) {

	ctx := context.Background()
	jobID, err := s.store.CreateJob(ctx, userID, campaignID, kind, stages)
	if err != nil {
		return "", err
	}

	go func() {
		jobCtx, cancel := context.WithTimeout(context.Background(), timeout)
		// Register so sign-out can cancel this job immediately.
		s.activeJobs.Store(jobID, cancel)
		defer func() {
			s.activeJobs.Delete(jobID)
			cancel()
		}()
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("job panic", "job", jobID, "kind", kind, "panic", r,
					"stack", string(debug.Stack()))
				_ = s.store.FailJob(context.Background(), jobID,
					fmt.Sprintf("internal error: %v", r))
			}
		}()

		result, err := fn(jobCtx, jobID)
		// Persist the outcome with a fresh context — jobCtx may have expired.
		doneCtx, cancelDone := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelDone()
		if err != nil {
			s.logger.Error("job failed", "job", jobID, "kind", kind, "error", err)
			_ = s.store.FailJob(doneCtx, jobID, err.Error())
			return
		}
		if err := s.store.FinishJob(doneCtx, jobID, result); err != nil {
			s.logger.Error("job finish persist failed", "job", jobID, "error", err)
		}
		s.logger.Info("job done", "job", jobID, "kind", kind)
	}()

	return jobID, nil
}

// stage updates the job's checklist position, ignoring persistence errors so a
// blip in progress reporting never kills the underlying work.
func (s *server) stage(jobID, key, label string, progress int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.store.SetJobStage(ctx, jobID, key, label, progress); err != nil {
		s.logger.Warn("failed to persist job stage", "job", jobID, "stage", key, "error", err)
	}
}

// stageLabel updates only the live progress line (e.g. rising counters).
func (s *server) stageLabel(jobID, label string, progress int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = s.store.SetJobStageLabel(ctx, jobID, label, progress)
}

func (s *server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetJob(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// handleCancelUserJobs cancels every in-progress job for the given user.
// Called by the Next.js signOut server action before clearing the session so
// no Apify / LLM work continues running after the user leaves.
func (s *server) handleCancelUserJobs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.UserID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	// Find all running jobs for this user from the DB and cancel their contexts.
	jobs, err := s.store.GetRunningJobsByUser(r.Context(), body.UserID)
	if err != nil {
		s.logger.Warn("cancel-user: could not list jobs", "user", body.UserID, "error", err)
		writeJSON(w, http.StatusOK, map[string]int{"cancelled": 0})
		return
	}

	cancelled := 0
	for _, jobID := range jobs {
		if v, ok := s.activeJobs.Load(jobID); ok {
			v.(context.CancelFunc)()
			s.activeJobs.Delete(jobID)
			_ = s.store.FailJob(r.Context(), jobID, "cancelled: user signed out")
			s.logger.Info("job cancelled by sign-out", "job", jobID, "user", body.UserID)
			cancelled++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"cancelled": cancelled})
}

// handleCancelJob cancels a specific job by ID.
func (s *server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("id")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}

	if v, ok := s.activeJobs.Load(jobID); ok {
		v.(context.CancelFunc)()
		s.activeJobs.Delete(jobID)
		_ = s.store.FailJob(r.Context(), jobID, "cancelled: stopped by user")
		s.logger.Info("job cancelled by user request", "job", jobID)
		writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
		return
	}

	// Fallback: check if the job is still marked running in the DB and fail it.
	job, err := s.store.GetJob(r.Context(), jobID)
	if err == nil && job.Status == "running" {
		_ = s.store.FailJob(r.Context(), jobID, "cancelled: stopped by user")
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "not_running_or_already_finished"})
}

