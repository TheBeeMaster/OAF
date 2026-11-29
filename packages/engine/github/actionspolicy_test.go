package github

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const gatePath = ".github/workflows/oaf-gate.yml"

func parsePolicy(t *testing.T, doc string) ActionsPolicy {
	t.Helper()
	var p ActionsPolicy
	if err := json.Unmarshal([]byte(doc), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

const allowGate = `{"id":1,"name":"gate","enforcement":"active",
 "conditions":{"workflow_path":{"include":[".github/workflows/oaf-gate.yml"],"exclude":[]}},
 "rules":[{"type":"restrict_action_events","parameters":{"allowed_events":["pull_request_target","schedule"]}}]}`

func TestEvaluateEventPolicies(t *testing.T) {
	for name, tc := range map[string]struct {
		policies []string
		want     EventVerdict
	}{
		"allowed":        {[]string{allowGate}, EventAllowed},
		"no policies":    {nil, EventNotAllowed},
		"disabled":       {[]string{strings.Replace(allowGate, `"active"`, `"disabled"`, 1)}, EventNotAllowed},
		"evaluate only":  {[]string{strings.Replace(allowGate, `"active"`, `"evaluate"`, 1)}, EventNotAllowed},
		"other workflow": {[]string{strings.Replace(allowGate, "oaf-gate.yml", "ci.yml", 1)}, EventNotAllowed},
		"excluded":       {[]string{strings.Replace(allowGate, `"exclude":[]`, `"exclude":[".github/workflows/*"]`, 1)}, EventNotAllowed},
		"event missing":  {[]string{strings.Replace(allowGate, `"pull_request_target",`, "", 1)}, EventRestricted},
		// A second applicable policy that omits the event restricts it away,
		// even though another policy allows it.
		"conflicting restriction": {[]string{allowGate, `{"id":2,"name":"narrow","enforcement":"active",
 "conditions":{"workflow_path":{"include":[".github/workflows/**"]}},
 "rules":[{"type":"restrict_action_events","parameters":{"allowed_events":["push"]}}]}`}, EventRestricted},
		"glob include": {[]string{strings.Replace(allowGate, ".github/workflows/oaf-gate.yml", ".github/workflows/oaf-*.yml", 1)}, EventAllowed},
	} {
		var ps []ActionsPolicy
		for _, d := range tc.policies {
			ps = append(ps, parsePolicy(t, d))
		}
		if got, detail := EvaluateEventPolicies(ps, gatePath, "pull_request_target"); got != tc.want {
			t.Errorf("%s: got %v (%s), want %v", name, got, detail, tc.want)
		}
	}
}

func TestListActionsPolicies(t *testing.T) {
	f := newFake(t)
	f.json("GET /repos/o/r/actions/policies", map[string]any{"total_count": 1, "policies": []any{map[string]any{"id": 1}}})
	f.routes["GET /repos/o/r/actions/policies/1"] = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(allowGate)) }
	ps, err := f.client().ListActionsPolicies(context.Background(), "o", "r")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := EvaluateEventPolicies(ps, gatePath, "pull_request_target"); v != EventAllowed {
		t.Fatalf("expected the fetched policy to allow the gate: %+v", ps)
	}
}

func TestListActionsPoliciesRejectsPartialList(t *testing.T) {
	f := newFake(t)
	f.json("GET /repos/o/r/actions/policies", map[string]any{"total_count": 2, "policies": []any{map[string]any{"id": 1}}})
	if _, err := f.client().ListActionsPolicies(context.Background(), "o", "r"); err == nil {
		t.Fatal("a partial policy list must be an error, not a verdict")
	}
}
