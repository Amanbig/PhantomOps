package alertmanager

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"PhantomOps/internal/model"
)

// payload mimics GET /api/v2/alerts from Alertmanager 0.27.
const payload = `[
 {"labels":{"alertname":"HighErrorRate","severity":"critical","service":"api","instance":"10.0.0.5:8080"},
  "annotations":{"summary":"api returns 12% 5xx"},
  "startsAt":"2026-11-30T11:50:00Z","endsAt":"2026-11-30T12:30:00Z","fingerprint":"a1",
  "status":{"state":"active","silencedBy":[],"inhibitedBy":[]}},
 {"labels":{"alertname":"DiskFilling","job":"node","instance":"db-01:9100"},
  "annotations":{"description":"disk 91% full"},
  "startsAt":"2026-11-27T08:00:00Z","fingerprint":"b2",
  "status":{"state":"active","silencedBy":[],"inhibitedBy":[]}},
 {"labels":{"alertname":"Silenced","severity":"critical","service":"web"},
  "annotations":{},"startsAt":"2026-11-30T11:55:00Z","fingerprint":"c3",
  "status":{"state":"suppressed","silencedBy":["s1"],"inhibitedBy":[]}}
]`

func serve(t *testing.T, body string, status int) (string, *atomic.Value) {
	t.Helper()
	var query atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v2/alerts" {
			t.Errorf("unexpected request %s %s (the collector must only read alerts)", r.Method, r.URL.Path)
		}
		query.Store(r.URL.RawQuery)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &query
}

func TestCollectMapsFiringAlertsToEvents(t *testing.T) {
	base, query := serve(t, payload, http.StatusOK)
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	c := New(base)
	c.now = func() time.Time { return now }

	evs, err := c.Collect(context.Background(), now.Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := query.Load().(string)
	for _, want := range []string{"active=true", "silenced=false", "inhibited=false"} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q is missing %s", q, want)
		}
	}
	if len(evs) != 2 {
		t.Fatalf("got %d events, want 2 (the suppressed alert must be skipped): %+v", len(evs), evs)
	}

	// Oldest first: the recent alert keeps its start time, the old one is stamped now.
	hi, disk := evs[0], evs[1]
	if hi.Title != "HighErrorRate" || hi.Subject != "api" || hi.Severity != model.SeverityCritical ||
		hi.Source != model.SourceAlertmanager || hi.Kind != model.KindDegraded {
		t.Errorf("unexpected first event: %+v", hi)
	}
	if !hi.Time.Equal(time.Date(2026, 11, 30, 11, 50, 0, 0, time.UTC)) {
		t.Errorf("an alert that started inside the window keeps its start time, got %s", hi.Time)
	}
	if !strings.HasPrefix(hi.Detail, "api returns 12% 5xx. Firing since 2026-11-30 11:50 UTC.") {
		t.Errorf("detail should use the summary annotation, got %q", hi.Detail)
	}

	if disk.Title != "DiskFilling" || disk.Subject != "node" || disk.Severity != model.SeverityWarning {
		t.Errorf("unexpected second event: %+v", disk)
	}
	if !disk.Time.Equal(now) {
		t.Errorf("an alert older than the window is stamped at scan time, got %s", disk.Time)
	}
	if !strings.Contains(disk.Detail, "disk 91% full") || !strings.Contains(disk.Detail, "Firing since 2026-11-27 08:00 UTC") {
		t.Errorf("detail should keep the description and the real start time, got %q", disk.Detail)
	}
}

func TestCollectFailsWhenAlertmanagerIsUnreachable(t *testing.T) {
	base, _ := serve(t, "boom", http.StatusInternalServerError)
	if _, err := New(base).Collect(context.Background(), time.Now().Add(-time.Hour)); err == nil {
		t.Fatal("a failing Alertmanager must be an error, not an empty (healthy-looking) result")
	}
}

func TestSeverityLabel(t *testing.T) {
	cases := map[string]model.Severity{
		"critical": model.SeverityCritical, "Page": model.SeverityCritical,
		"warning": model.SeverityWarning, "": model.SeverityWarning, "odd": model.SeverityWarning,
		"info": model.SeverityInfo, "none": model.SeverityInfo,
	}
	for in, want := range cases {
		if got := severity(in); got != want {
			t.Errorf("severity(%q) = %s, want %s", in, got, want)
		}
	}
}

type spyTransport struct {
	used atomic.Int32
	next http.RoundTripper
}

func (s *spyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.used.Add(1)
	return s.next.RoundTrip(r)
}

func TestNewViaSendsEveryRequestThroughTheGivenTransport(t *testing.T) {
	base, _ := serve(t, "[]", http.StatusOK)
	rt := &spyTransport{next: http.DefaultTransport}
	if _, err := NewVia(base, rt).Collect(context.Background(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if rt.used.Load() == 0 {
		t.Fatal("the collector bypassed the tunnel")
	}
}
