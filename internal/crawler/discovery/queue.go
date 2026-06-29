package discovery

import "container/heap"

// priorityItem is a single entry in the priority queue.
type priorityItem struct {
	url      string
	priority int
	index    int // maintained by the heap.Interface implementation
}

// priorityQueue implements heap.Interface for *priorityItem.
// Higher priority values are popped first (max-heap).
type priorityQueue []*priorityItem

func (pq priorityQueue) Len() int { return len(pq) }

// Less returns true when pq[i] has HIGHER priority than pq[j], making this
// a max-heap (highest priority item is popped first).
func (pq priorityQueue) Less(i, j int) bool {
	return pq[i].priority > pq[j].priority
}

func (pq priorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}

func (pq *priorityQueue) Push(x any) {
	n := len(*pq)
	item := x.(*priorityItem)
	item.index = n
	*pq = append(*pq, item)
}

func (pq *priorityQueue) Pop() any {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil  // avoid memory leak
	item.index = -1 // mark as removed
	*pq = old[:n-1]
	return item
}

// URLQueue is a thread-safe priority queue of URLs to crawl.
// URLs with higher priority scores are dequeued first, ensuring that the
// most valuable pages (e.g., Pricing, Features) are fetched before lower-value
// pages (e.g., Blog posts) when the MaxPages limit is approached.
type URLQueue struct {
	pq   priorityQueue
	seen map[string]struct{} // normalized URLs already enqueued
}

// NewURLQueue creates an empty URLQueue.
func NewURLQueue() *URLQueue {
	q := &URLQueue{
		pq:   make(priorityQueue, 0, 64),
		seen: make(map[string]struct{}, 64),
	}
	heap.Init(&q.pq)
	return q
}

// Push adds a URL to the queue with the given priority score.
// If the URL has already been enqueued, it is silently ignored.
func (q *URLQueue) Push(url string, priority int) {
	if _, exists := q.seen[url]; exists {
		return
	}
	q.seen[url] = struct{}{}
	heap.Push(&q.pq, &priorityItem{url: url, priority: priority})
}

// Pop removes and returns the URL with the highest priority score.
// Returns ("", false) when the queue is empty.
func (q *URLQueue) Pop() (string, bool) {
	if q.pq.Len() == 0 {
		return "", false
	}
	item := heap.Pop(&q.pq).(*priorityItem)
	return item.url, true
}

// Len returns the number of URLs currently in the queue.
func (q *URLQueue) Len() int {
	return q.pq.Len()
}

// TotalEnqueued returns the total number of unique URLs that have ever been
// added to the queue, including those already popped.
func (q *URLQueue) TotalEnqueued() int {
	return len(q.seen)
}
