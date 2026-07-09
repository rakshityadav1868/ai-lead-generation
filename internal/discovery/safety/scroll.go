package safety

import (
	"context"
	"fmt"
	"math/rand"
	"time"
)

type BrowserEvaluator interface {
	Evaluate(expression string, result interface{}) error
}

func HumanScroll(ctx context.Context, browser BrowserEvaluator, count int) error {
	if browser == nil {
		return nil
	}

	if count <= 0 {
		count = 3
	}

	for i := 0; i < count; i++ {
		steps := 3 + rand.Intn(3)
		for s := 0; s < steps; s++ {
			dist := 200 + rand.Intn(400)
			expr := fmt.Sprintf("window.scrollBy(0, %d)", dist)
			var scrollHeight int
			_ = browser.Evaluate(expr, &scrollHeight)

			stepDelay := time.Duration(200+rand.Intn(600)) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(stepDelay):
			}
		}

		// Occasional longer reading pause
		if rand.Float64() < 0.15 {
			pauseDuration := time.Duration(3+rand.Intn(5)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pauseDuration):
			}
		} else {
			// Normal pause after scroll count
			pauseDuration := time.Duration(500+rand.Intn(1500)) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pauseDuration):
			}
		}
	}
	return nil
}
