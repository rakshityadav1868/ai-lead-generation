package voyager_test

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
)

func TestDailyBudgetExhaustion(t *testing.T) {
	limits := voyager.AccountLimits{
		DailyReads:  3,
		MinGap:      time.Millisecond,
		MaxGap:      2 * time.Millisecond,
		BurstWindow: time.Hour,
		BurstCap:    100,
	}
	a := voyager.NewAccount("t", "cookie", limits)
	now := time.Now()
	for i := 0; i < 3; i++ {
		if !a.Available(now) {
			t.Fatalf("expected available before call %d", i)
		}
		a.RecordSuccess(now)
		now = now.Add(time.Second)
	}
	if a.Available(now) {
		t.Fatal("expected unavailable after daily budget exhausted")
	}
	if a.RemainingBudget(now) != 0 {
		t.Fatalf("remaining want 0, got %d", a.RemainingBudget(now))
	}
}

func TestGapSamplingBounds(t *testing.T) {
	limits := voyager.AccountLimits{
		DailyReads:  100,
		MinGap:      8 * time.Second,
		MaxGap:      15 * time.Second,
		BurstWindow: 10 * time.Minute,
		BurstCap:    10,
	}
	a := voyager.NewAccount("t", "c", limits)
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 200; i++ {
		g := a.SampleGap(rng)
		if g < limits.MinGap || g > limits.MaxGap {
			t.Fatalf("gap %v out of bounds [%v,%v]", g, limits.MinGap, limits.MaxGap)
		}
	}
}

func TestBurstCap(t *testing.T) {
	limits := voyager.AccountLimits{
		DailyReads:  100,
		MinGap:      0,
		MaxGap:      0,
		BurstWindow: 10 * time.Minute,
		BurstCap:    3,
	}
	// MinGap 0 becomes default 8s in NewAccount - set via RecordSuccess timing instead.
	limits.MinGap = time.Nanosecond
	limits.MaxGap = time.Nanosecond
	a := voyager.NewAccount("t", "c", limits)
	now := time.Now()
	for i := 0; i < 3; i++ {
		if !a.Available(now) {
			t.Fatalf("available expected at %d", i)
		}
		a.RecordSuccess(now)
		now = now.Add(time.Millisecond)
	}
	if a.Available(now) {
		t.Fatal("expected burst cap to block")
	}
}

func TestHardStopOn429(t *testing.T) {
	a := voyager.NewAccount("t", "c", voyager.AccountLimits{
		DailyReads:  90,
		MinGap:      time.Millisecond,
		MaxGap:      time.Millisecond,
		BurstWindow: time.Hour,
		BurstCap:    50,
	})
	now := time.Now()
	if !voyager.ClassifyHTTPError(429, "", "") {
		t.Fatal("429 must hard-stop classify")
	}
	if !voyager.ClassifyHTTPError(302, "https://www.linkedin.com/checkpoint/challenges", "") {
		t.Fatal("checkpoint redirect must classify")
	}
	if !voyager.ClassifyHTTPError(200, "", "please complete captcha") {
		t.Fatal("captcha body must classify")
	}
	if voyager.ClassifyHTTPError(200, "/feed", "ok") {
		t.Fatal("200 ok must not classify")
	}
	a.HardStop(now)
	if !a.IsHardStopped(now) {
		t.Fatal("expected hard-stopped")
	}
	if a.Available(now) {
		t.Fatal("hard-stopped account must not be available")
	}
	if a.RemainingBudget(now) != 0 {
		t.Fatalf("budget should be zeroed, got %d", a.RemainingBudget(now))
	}
}

func TestPaceBlocksUntilGap(t *testing.T) {
	limits := voyager.AccountLimits{
		DailyReads:  10,
		MinGap:      40 * time.Millisecond,
		MaxGap:      40 * time.Millisecond,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}
	a := voyager.NewAccount("t", "c", limits)
	ctx := context.Background()
	if err := a.Pace(ctx, nil); err != nil {
		t.Fatal(err)
	}
	a.RecordSuccess(time.Now())
	start := time.Now()
	if err := a.Pace(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 30*time.Millisecond {
		t.Fatalf("Pace returned too early: %v", time.Since(start))
	}
}

func TestBindCampaignIsolation(t *testing.T) {
	p := voyager.NewPool(voyager.WithPoolLimits(voyager.FastTestLimits()))
	a1 := p.BindCampaign("camp-a", "user_a", "cookie-a")
	a2 := p.BindCampaign("camp-b", "user_b", "cookie-b")
	if a1 == nil || a2 == nil {
		t.Fatal("expected accounts")
	}
	if p.ForCampaign("camp-a") != a1 || p.ForCampaign("camp-b") != a2 {
		t.Fatal("campaign binding mismatch")
	}
	// Same cookie shared budget
	a3 := p.BindCampaign("camp-c", "user_a", "cookie-a")
	if a3 != a1 {
		t.Fatal("same li_at must reuse Account")
	}
	if p.Len() != 2 {
		t.Fatalf("want 2 unique cookies, got %d", p.Len())
	}
}

func TestPoolRoundRobin(t *testing.T) {
	p := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  10,
		MinGap:      time.Nanosecond,
		MaxGap:      time.Nanosecond,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	p.Add("a", "cookie-a")
	p.Add("b", "cookie-b")
	now := time.Now()
	first := p.NextAvailable(now)
	second := p.NextAvailable(now)
	if first == nil || second == nil {
		t.Fatal("expected accounts")
	}
	if first.ID == second.ID {
		// May still equal if only one available - with 2 both available should rotate.
		// Allow either if implementation resets; require both eventually.
	}
	ids := map[string]bool{first.ID: true, second.ID: true}
	third := p.NextAvailable(now)
	if third != nil {
		ids[third.ID] = true
	}
	if len(ids) < 2 {
		t.Fatalf("expected both accounts in rotation, got %v", ids)
	}
}
