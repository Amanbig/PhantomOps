package history

import (
	"path/filepath"
	"testing"
	"time"

	"PhantomOps/internal/model"
)

func resolvedCount(changes []Change) int {
	n := 0
	for _, c := range changes {
		if c.Kind == "resolved" {
			n++
		}
	}
	return n
}

func TestClearedIncidentEmitsResolvedAndFailedScanDoesNot(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	inc := model.Incident{ID: "a", Title: "api crash", Severity: model.SeverityCritical, DetectedAt: time.Now()}
	if _, _, err := s.Observe([]model.Incident{inc}, true); err != nil {
		t.Fatal(err)
	}

	// Scans with failed sources (complete=false) never resolve anything.
	for i := 0; i < missesToResolve+2; i++ {
		_, changes, err := s.Observe(nil, false)
		if err != nil {
			t.Fatal(err)
		}
		if resolvedCount(changes) != 0 {
			t.Fatalf("incomplete scan %d resolved an incident: %+v", i, changes)
		}
	}

	// Complete scans that no longer see it resolve it, exactly once.
	total := 0
	var rec Record
	for i := 0; i < missesToResolve+2; i++ {
		_, changes, err := s.Observe(nil, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range changes {
			if c.Kind == "resolved" {
				rec = c.Record
			}
		}
		total += resolvedCount(changes)
	}
	if total != 1 {
		t.Fatalf("resolved changes = %d, want 1", total)
	}
	if rec.Status != StatusResolved || rec.ResolvedAt == nil || rec.Title != "api crash" {
		t.Errorf("resolved record = %+v", rec)
	}
}
