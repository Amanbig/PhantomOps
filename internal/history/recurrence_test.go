package history

import (
	"path/filepath"
	"testing"
	"time"

	"PhantomOps/internal/model"
)

// clock lets a test move the store's time forward.
type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func openAt(t *testing.T, c *clock) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.now = c.now
	return s
}

// resolve runs complete scans without the incident until it resolves.
func resolve(t *testing.T, s *Store, c *clock) {
	t.Helper()
	for i := 0; i < missesToResolve; i++ {
		c.add(time.Minute)
		if _, _, err := s.Observe(nil, true); err != nil {
			t.Fatal(err)
		}
	}
}

func observe(t *testing.T, s *Store, inc model.Incident) (model.Incident, []Change) {
	t.Helper()
	out, changes, err := s.Observe([]model.Incident{inc}, true)
	if err != nil {
		t.Fatal(err)
	}
	return out[0], changes
}

func TestIncidentThatKeepsComingBackCountsOccurrences(t *testing.T) {
	c := &clock{time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)}
	s := openAt(t, c)
	crash := model.Incident{ID: "x", Title: "Crash loop: api", Environment: "prod", Severity: model.SeverityCritical}
	other := model.Incident{ID: "y", Title: "Disk full: db", Environment: "prod", Severity: model.SeverityWarning}

	got, _ := observe(t, s, crash)
	if got.Occurrences != 1 {
		t.Fatalf("first sighting: occurrences = %d, want 1", got.Occurrences)
	}
	resolve(t, s, c)

	// Back within the reopen window: same record, counted as a comeback.
	c.add(10 * time.Minute)
	got, changes := observe(t, s, crash)
	if len(changes) != 1 || changes[0].Kind != "reopened" || changes[0].Record.Occurrences != 2 || got.Occurrences != 2 {
		t.Fatalf("reopen: incident %d, changes %+v", got.Occurrences, changes)
	}
	resolve(t, s, c)

	// Back days later: a new record, but the history still knows it is the third time.
	c.add(3 * 24 * time.Hour)
	got, changes = observe(t, s, crash)
	if len(changes) != 1 || changes[0].Kind != "new" || changes[0].Record.Occurrences != 3 || got.Occurrences != 3 {
		t.Fatalf("recurrence after days: incident %d, changes %+v", got.Occurrences, changes)
	}

	// A different incident is not affected.
	if got, _ := observe(t, s, other); got.Occurrences != 1 {
		t.Errorf("unrelated incident: occurrences = %d, want 1", got.Occurrences)
	}

	// List reports the count on every record with that key.
	n := 0
	for _, r := range s.List() {
		if r.Key == Key(crash) {
			n++
			if r.Occurrences != 3 {
				t.Errorf("listed record %s: occurrences = %d, want 3", r.ID, r.Occurrences)
			}
		}
	}
	if n != 2 {
		t.Errorf("records for the key = %d, want 2", n)
	}
}

func TestOccurrencesAreNotStored(t *testing.T) {
	c := &clock{time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)}
	s := openAt(t, c)
	observe(t, s, model.Incident{ID: "x", Title: "api down", Environment: "prod", Severity: model.SeverityCritical})
	for _, r := range s.records {
		if r.Occurrences != 0 || r.Latest.Occurrences != 0 {
			t.Errorf("stored record carries a computed count: %+v", r)
		}
	}
}

func TestOccurrencesForgetHistoryPastRetention(t *testing.T) {
	c := &clock{time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)}
	s := openAt(t, c)
	inc := model.Incident{ID: "x", Title: "api down", Environment: "prod", Severity: model.SeverityCritical}
	observe(t, s, inc)
	resolve(t, s, c)

	c.add(retention + time.Hour)
	if _, _, err := s.Observe(nil, true); err != nil { // prunes the old record
		t.Fatal(err)
	}
	if got, _ := observe(t, s, inc); got.Occurrences != 1 {
		t.Errorf("after the retention window: occurrences = %d, want 1", got.Occurrences)
	}
}
