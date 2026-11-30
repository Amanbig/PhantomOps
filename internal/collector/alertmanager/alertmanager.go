// Package alertmanager turns the alerts currently firing in Prometheus
// Alertmanager into events. It only reads (GET /api/v2/alerts); it never
// creates silences or changes anything in Alertmanager.
package alertmanager

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"PhantomOps/internal/httpx"
	"PhantomOps/internal/model"
)

// subjectLabels are tried in order to name the event subject.
var subjectLabels = []string{"service", "app", "container", "name", "pod", "deployment", "job", "instance"}

// Collector implements collector.Collector for Alertmanager.
type Collector struct {
	base string
	http *http.Client
	now  func() time.Time
}

// New creates a collector for the Alertmanager at baseURL.
func New(baseURL string) *Collector { return NewVia(baseURL, nil) }

// NewVia is New with a custom transport, used to reach Alertmanager through
// an SSH tunnel. A nil transport means a direct connection.
func NewVia(baseURL string, rt http.RoundTripper) *Collector {
	hc := httpx.NewClient()
	if rt != nil {
		hc.Transport = rt
	}
	return &Collector{base: baseURL, http: hc, now: func() time.Time { return time.Now().UTC() }}
}

// Name implements collector.Collector.
func (c *Collector) Name() string { return "alertmanager" }

// Alert is the subset of Alertmanager's v2 gettableAlert that is used.
type Alert struct {
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
	Status      struct {
		State string `json:"state"` // active, suppressed, unprocessed
	} `json:"status"`
}

// Collect implements collector.Collector. Only active alerts that are
// neither silenced nor inhibited are reported: a silence is an explicit
// "we know" from the team. An alert that started before since is still
// firing and still relevant, so it is stamped at the scan time and its real
// start time is kept in the detail.
func (c *Collector) Collect(ctx context.Context, since time.Time) ([]model.Event, error) {
	var alerts []Alert
	q := url.Values{"active": {"true"}, "silenced": {"false"}, "inhibited": {"false"}, "unprocessed": {"false"}}
	if err := httpx.GetJSON(ctx, c.http, c.base, "/api/v2/alerts", q, &alerts); err != nil {
		return nil, fmt.Errorf("alertmanager: %w", err)
	}
	now := c.now()
	events := make([]model.Event, 0, len(alerts))
	for _, a := range alerts {
		if a.Status.State != "" && a.Status.State != "active" {
			continue
		}
		events = append(events, toEvent(a, since, now))
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Time.Before(events[j].Time) })
	return events, nil
}

func toEvent(a Alert, since, now time.Time) model.Event {
	name := a.Labels["alertname"]
	if name == "" {
		name = "Alert firing"
	}
	subject := "unknown"
	for _, k := range subjectLabels {
		if v := a.Labels[k]; v != "" {
			subject = v
			break
		}
	}
	t := a.StartsAt.UTC()
	if t.IsZero() || t.Before(since) || t.After(now) {
		t = now
	}
	detail := firstNonEmpty(a.Annotations["summary"], a.Annotations["description"], a.Annotations["message"])
	if detail == "" {
		detail = "Alert firing on " + subject + "."
	}
	if !a.StartsAt.IsZero() {
		if !strings.ContainsAny(detail[len(detail)-1:], ".!?") {
			detail += "."
		}
		detail += " Firing since " + a.StartsAt.UTC().Format("2006-01-02 15:04 UTC") + "."
	}
	return model.Event{
		Time: t, Source: model.SourceAlertmanager, Kind: model.KindDegraded,
		Severity: severity(a.Labels["severity"]), Subject: subject, Title: name, Detail: detail,
	}
}

// severity maps the conventional severity label. A firing alert without one
// is treated as a warning: someone wrote a rule because it matters.
func severity(label string) model.Severity {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "critical", "crit", "page", "high", "error", "emergency", "alert", "p1":
		return model.SeverityCritical
	case "info", "informational", "none", "low", "notice", "debug":
		return model.SeverityInfo
	}
	return model.SeverityWarning
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
