package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
)

const gatePolicy = `{"id":7,"name":"gate","enforcement":"active",
 "conditions":{"workflow_path":{"include":[".github/workflows/oaf-gate.yml"],"exclude":[]}},
 "rules":[{"type":"restrict_action_events","parameters":{"allowed_events":["pull_request_target"]}}]}`

// policyServer serves the Actions policies API: status for the list call,
// and the given policy documents by id.
func policyServer(t *testing.T, status int, docs ...string) *gh.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"message":"Resource not accessible"}`)
			return
		}
		if r.URL.Path == "/repos/o/r/actions/policies" {
			var ids []string
			for i := range docs {
				ids = append(ids, fmt.Sprintf(`{"id":%d}`, i+1))
			}
			fmt.Fprintf(w, `{"total_count":%d,"policies":[%s]}`, len(docs), strings.Join(ids, ","))
			return
		}
		var id int
		if _, err := fmt.Sscanf(r.URL.Path, "/repos/o/r/actions/policies/%d", &id); err != nil || id < 1 || id > len(docs) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, docs[id-1])
	}))
	t.Cleanup(srv.Close)
	return &gh.Client{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()}
}

func TestGateEventPolicyCheck(t *testing.T) {
	before := PullRequestTargetCutoff.Add(-time.Hour)
	after := PullRequestTargetCutoff.Add(time.Hour)
	restricted := strings.Replace(gatePolicy, `["pull_request_target"]`, `["push"]`, 1)
	for name, tc := range map[string]struct {
		c        *gh.Client
		now      time.Time
		verified bool
		status   string
	}{
		"allowed":                 {policyServer(t, 200, gatePolicy), after, true, "ok"},
		"none before the cutoff":  {policyServer(t, 200), before, true, "warn"},
		"none after the cutoff":   {policyServer(t, 200), after, false, "fail"},
		"restricted":              {policyServer(t, 200, restricted), before, false, "fail"},
		"unreadable is not proof": {policyServer(t, http.StatusForbidden), after, false, "unknown"},
	} {
		var got []finding
		add := func(area, status, format string, a ...any) {
			got = append(got, finding{area, status, fmt.Sprintf(format, a...)})
		}
		v := checkGateEventPolicy(context.Background(), tc.c, "o", "r", tc.now, add)
		if v != tc.verified || len(got) != 1 || got[0].Status != tc.status {
			t.Errorf("%s: verified=%v findings=%+v; want verified=%v status=%s", name, v, got, tc.verified, tc.status)
		}
	}
}
