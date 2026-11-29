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
		c          *gh.Client
		visibility string
		now        time.Time
		verified   bool
		status     string
	}{
		"allowed":                 {policyServer(t, 200, gatePolicy), "public", after, true, "ok"},
		"none before the cutoff":  {policyServer(t, 200), "public", before, true, "warn"},
		"none after the cutoff":   {policyServer(t, 200), "public", after, false, "fail"},
		"restricted":              {policyServer(t, 200, restricted), "public", before, false, "fail"},
		"unreadable is not proof": {policyServer(t, http.StatusForbidden), "public", after, false, "unknown"},
		"private, none, before":   {policyServer(t, 200), "private", before, true, "ok"},
		"private, none, after":    {policyServer(t, 200), "private", after, true, "ok"},
		"internal, none, after":   {policyServer(t, 200), "internal", after, true, "ok"},
		"private, restricted":     {policyServer(t, 200, restricted), "private", after, false, "fail"},
	} {
		var got []finding
		add := func(area, status, format string, a ...any) {
			got = append(got, finding{Area: area, Status: status, Detail: fmt.Sprintf(format, a...)})
		}
		v := checkGateEventPolicy(context.Background(), tc.c, "o", "r", tc.visibility, tc.now, add)
		if v != tc.verified || len(got) != 1 || got[0].Status != tc.status {
			t.Errorf("%s: verified=%v findings=%+v; want verified=%v status=%s", name, v, got, tc.verified, tc.status)
		}
	}
}

func TestVulnerabilityReportingCheck(t *testing.T) {
	serve := func(status int, body string) *gh.Client {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/repos/o/r/private-vulnerability-reporting" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}))
		t.Cleanup(srv.Close)
		return &gh.Client{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()}
	}
	for name, tc := range map[string]struct {
		c          *gh.Client
		visibility string
		status     string
	}{
		"enabled":    {serve(200, `{"enabled":true}`), "public", "ok"},
		"disabled":   {serve(200, `{"enabled":false}`), "public", "warn"},
		"unreadable": {serve(403, `{"message":"Must have admin rights"}`), "public", "unknown"},
		"private":    {serve(200, `{"enabled":true}`), "private", "warn"},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			checkVulnerabilityReporting(context.Background(), tc.c, "o", "r", tc.visibility, func(_, st, _ string, _ ...any) {
				got = append(got, st)
			})
			if len(got) != 1 || got[0] != tc.status {
				t.Fatalf("statuses = %v, want [%s]", got, tc.status)
			}
		})
	}
}
