package peerchat

import "sync"

// Waiting counts the users in each group room (#GPG!<id>) for server lists'
// numwaiting (docs/services/peerchat.md#group-rooms). Its own lock lets other
// runtimes read it without the peerchat runtime's lock.
type Waiting struct {
	mu sync.Mutex
	n  map[int]int
}

// NewWaiting returns an empty counter.
func NewWaiting() *Waiting { return &Waiting{n: map[int]int{}} }

// Count is how many users are in group groupID's room.
func (w *Waiting) Count(groupID int) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n[groupID]
}

func (w *Waiting) set(groupID, n int) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if n == 0 {
		delete(w.n, groupID)
		return
	}
	w.n[groupID] = n
}

// countWaiting publishes c's member count when it is a group room.
func (so *Service) countWaiting(c *channel) {
	if c.kind == roomGroup {
		so.deps.Waiting.set(c.groupID, len(c.members))
	}
}
