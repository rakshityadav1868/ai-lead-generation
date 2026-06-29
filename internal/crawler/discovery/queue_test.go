package discovery

import (
	"testing"
)

func TestURLQueue(t *testing.T) {
	q := NewURLQueue()

	q.Push("https://example.com/blog", 40)
	q.Push("https://example.com/pricing", 100)
	q.Push("https://example.com/features", 95)
	q.Push("https://example.com/pricing", 100) // duplicate, should be ignored

	if q.Len() != 3 {
		t.Errorf("expected queue length of 3, got %d", q.Len())
	}

	if q.TotalEnqueued() != 3 {
		t.Errorf("expected total enqueued of 3, got %d", q.TotalEnqueued())
	}

	// Should pop in descending order of priority
	u, ok := q.Pop()
	if !ok || u != "https://example.com/pricing" {
		t.Errorf("expected first pop to be pricing page, got %q (ok=%v)", u, ok)
	}

	u, ok = q.Pop()
	if !ok || u != "https://example.com/features" {
		t.Errorf("expected second pop to be features page, got %q (ok=%v)", u, ok)
	}

	u, ok = q.Pop()
	if !ok || u != "https://example.com/blog" {
		t.Errorf("expected third pop to be blog page, got %q (ok=%v)", u, ok)
	}

	u, ok = q.Pop()
	if ok || u != "" {
		t.Errorf("expected fourth pop to be empty, got %q (ok=%v)", u, ok)
	}
}
