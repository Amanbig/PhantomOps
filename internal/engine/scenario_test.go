package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"PhantomOps/internal/model"
)

// scenarioSummary replays a recorded events file and describes every incident
// it produces, one line each: severity, title, root cause and the timeline.
func scenarioSummary(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var events []model.Event
	if err := json.Unmarshal(b, &events); err != nil {
		t.Fatal(err)
	}
	incs, _ := newEngine().Analyze(events)
	var lines []string
	for _, inc := range incs {
		var tl []string
		for _, e := range inc.Timeline {
			tl = append(tl, e.Subject+":"+e.Title)
		}
		lines = append(lines, fmt.Sprintf("%s | %s | %s | %s", inc.Severity, inc.Title, inc.Investigation.RootCause, strings.Join(tl, ", ")))
	}
	return strings.Join(lines, "\n")
}

// The recorded scenario has three unrelated things going on: a deployment of
// api that leaks memory (with nginx 5xx downstream), a nearly full disk on
// web-01, and Loki's own container logging errors. Loki's log lines must not be
// presented as evidence of the api failure.
func TestRecordedScenarioKeepsEachProblemSeparate(t *testing.T) {
	b, err := os.ReadFile("../../dev/scenarios/incident-0042.json")
	if err != nil {
		t.Fatal(err)
	}
	var events []model.Event
	if err := json.Unmarshal(b, &events); err != nil {
		t.Fatal(err)
	}
	incs, _ := newEngine().Analyze(events)
	if len(incs) != 3 {
		t.Fatalf("got %d incidents, want 3:\n%s", len(incs), scenarioSummary(t, "../../dev/scenarios/incident-0042.json"))
	}
	var api *model.Incident
	for i := range incs {
		if strings.Contains(incs[i].Title, "Deployment regression suspected: api") {
			api = &incs[i]
		}
	}
	if api == nil {
		t.Fatalf("no api deployment-regression incident:\n%s", scenarioSummary(t, "../../dev/scenarios/incident-0042.json"))
	}
	for _, e := range api.Timeline {
		if e.Subject == "phantom-obs-loki-1" {
			t.Errorf("Loki's own error logs are shown as evidence of the api failure: %+v", e)
		}
	}
	if !hasSubject(*api, "nginx") {
		t.Error("the nginx 5xx errors are a downstream symptom of api and must stay with it")
	}
	found := false
	for _, inc := range incs {
		if hasSubject(inc, "phantom-obs-loki-1") && !hasSubject(inc, "api") {
			found = true
		}
	}
	if !found {
		t.Error("Loki's error logs should be reported, as an incident of their own")
	}
}
