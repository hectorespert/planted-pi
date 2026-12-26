// Package liveness records whether reef-pi's control loops still make
// progress. A loop beats after each iteration. The systemd watchdog pings
// only while no loop has stalled, so a loop stuck on a deadlock or a hung
// driver read gets reef-pi restarted.
package liveness

import (
	"sort"
	"sync"
	"time"
)

// Grace is added to each loop's allowance, so a slow sensor read or a busy
// board does not count as a stall.
const Grace = 30 * time.Second

// MissedBeats is how many periods a loop may miss before it counts as
// stalled.
const MissedBeats = 3

type entry struct {
	owner *Loop
	last  time.Time
}

type Registry struct {
	mu      sync.Mutex
	entries map[string]entry
	now     func() time.Time
}

func NewRegistry() *Registry {
	return &Registry{
		entries: make(map[string]entry),
		now:     time.Now,
	}
}

// Loop is one run of a watched loop. A restarted loop reuses its id, so
// each run gets its own Loop: an old run that exits late must not stop
// watching the new one.
type Loop struct {
	r      *Registry
	id     string
	period time.Duration
}

// Watch starts watching a loop that beats every period. It counts as a
// first beat, so a loop that hangs in its first iteration is caught too. A
// non-positive period returns a Loop that does nothing, because such a loop
// never ticks.
func (r *Registry) Watch(id string, period time.Duration) *Loop {
	l := &Loop{r: r, id: id, period: period}
	if period <= 0 {
		return l
	}
	r.mu.Lock()
	r.entries[id] = entry{owner: l, last: r.now()}
	r.mu.Unlock()
	return l
}

// Beat marks that the loop finished an iteration. The loop then has
// MissedBeats periods plus Grace to beat again. A run whose id another run
// took over is ignored; once that run stops, the next beat takes the id back.
func (l *Loop) Beat() {
	if l.period <= 0 {
		return
	}
	l.r.mu.Lock()
	defer l.r.mu.Unlock()
	if e, ok := l.r.entries[l.id]; ok && e.owner != l {
		return
	}
	l.r.entries[l.id] = entry{owner: l, last: l.r.now()}
}

// Stop stops watching the loop, unless another run has taken over its id.
// Loops call it when they exit.
func (l *Loop) Stop() {
	l.r.mu.Lock()
	defer l.r.mu.Unlock()
	if e, ok := l.r.entries[l.id]; ok && e.owner == l {
		delete(l.r.entries, l.id)
	}
}

// Stalled returns, sorted, the loops that missed their allowance.
func (r *Registry) Stalled() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var stalled []string
	for id, e := range r.entries {
		if now.Sub(e.last) > MissedBeats*e.owner.period+Grace {
			stalled = append(stalled, id)
		}
	}
	sort.Strings(stalled)
	return stalled
}

// Loops returns, sorted, the loops being watched.
func (r *Registry) Loops() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.entries))
	for id := range r.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Default is the registry the control loops beat and the daemon watches.
var Default = NewRegistry()

// Watch starts watching a loop in the Default registry.
func Watch(id string, period time.Duration) *Loop { return Default.Watch(id, period) }
