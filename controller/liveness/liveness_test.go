package liveness

import (
	"reflect"
	"testing"
	"time"
)

func newTestRegistry() (*Registry, *time.Time) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	r := NewRegistry()
	r.now = func() time.Time { return now }
	return r, &now
}

func TestStalledAfterAllowance(t *testing.T) {
	r, now := newTestRegistry()
	r.Watch("tc-1", 10*time.Second)

	*now = now.Add(MissedBeats*10*time.Second + Grace)
	if s := r.Stalled(); len(s) != 0 {
		t.Fatalf("loop at its allowance must not be stalled, got %v", s)
	}
	*now = now.Add(time.Second)
	if s := r.Stalled(); !reflect.DeepEqual(s, []string{"tc-1"}) {
		t.Fatalf("expected tc-1 stalled, got %v", s)
	}
}

func TestBeatResetsAllowance(t *testing.T) {
	r, now := newTestRegistry()
	l := r.Watch("tc-1", 10*time.Second)
	*now = now.Add(time.Minute)
	l.Beat()
	*now = now.Add(time.Minute)
	if s := r.Stalled(); len(s) != 0 {
		t.Fatalf("expected no stalled loop, got %v", s)
	}
}

func TestStopStopsWatching(t *testing.T) {
	r, now := newTestRegistry()
	r.Watch("tc-1", time.Second).Stop()
	*now = now.Add(time.Hour)
	if s := r.Stalled(); len(s) != 0 {
		t.Fatalf("stopped loop must not be stalled, got %v", s)
	}
	if l := r.Loops(); len(l) != 0 {
		t.Fatalf("expected no watched loops, got %v", l)
	}
}

func TestNonPositivePeriodIgnored(t *testing.T) {
	r, _ := newTestRegistry()
	r.Watch("tc-1", 0).Beat()
	r.Watch("tc-2", -time.Second).Beat()
	if l := r.Loops(); len(l) != 0 {
		t.Fatalf("expected no watched loops, got %v", l)
	}
}

// Update restarts a loop under the same id. The old run may exit after the
// new one started; its Stop must not stop watching the new run.
func TestLateStopOfReplacedRunKeepsNewRun(t *testing.T) {
	r, now := newTestRegistry()
	old := r.Watch("tc-1", time.Second)
	current := r.Watch("tc-1", time.Second)
	old.Beat() // ignored: the id belongs to the new run
	old.Stop()
	if l := r.Loops(); !reflect.DeepEqual(l, []string{"tc-1"}) {
		t.Fatalf("expected the new run to stay watched, got %v", l)
	}
	*now = now.Add(time.Hour)
	if s := r.Stalled(); !reflect.DeepEqual(s, []string{"tc-1"}) {
		t.Fatalf("expected the silent new run to be stalled, got %v", s)
	}
	current.Beat()
	if s := r.Stalled(); len(s) != 0 {
		t.Fatalf("expected no stalled loop after the new run beats, got %v", s)
	}
}

// A one-shot run can share its id with a running loop. When it ends, the
// loop's next beat must take the id back.
func TestBeatRetakesIDAfterOtherRunStops(t *testing.T) {
	r, now := newTestRegistry()
	loop := r.Watch("tc-1", time.Second)
	r.Watch("tc-1", time.Second).Stop()
	if l := r.Loops(); len(l) != 0 {
		t.Fatalf("expected no watched loops, got %v", l)
	}
	loop.Beat()
	*now = now.Add(time.Hour)
	if s := r.Stalled(); !reflect.DeepEqual(s, []string{"tc-1"}) {
		t.Fatalf("expected the loop to be watched again, got %v", s)
	}
}

func TestStalledSorted(t *testing.T) {
	r, now := newTestRegistry()
	r.Watch("b", time.Second)
	r.Watch("a", time.Second)
	r.Watch("c", time.Hour)
	*now = now.Add(time.Hour)
	if s := r.Stalled(); !reflect.DeepEqual(s, []string{"a", "b"}) {
		t.Fatalf("expected [a b], got %v", s)
	}
	if l := r.Loops(); !reflect.DeepEqual(l, []string{"a", "b", "c"}) {
		t.Fatalf("expected [a b c], got %v", l)
	}
}
