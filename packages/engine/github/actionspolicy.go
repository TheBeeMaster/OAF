package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/glob"
)

// ActionsPolicy is a repository Actions event policy (GET
// /repos/{o}/{r}/actions/policies/{id}).
type ActionsPolicy struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Enforcement string `json:"enforcement"`
	Conditions  struct {
		WorkflowPath struct {
			Include []string `json:"include"`
			Exclude []string `json:"exclude"`
		} `json:"workflow_path"`
	} `json:"conditions"`
	Rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			AllowedEvents []string `json:"allowed_events"`
		} `json:"parameters"`
	} `json:"rules"`
}

// ListActionsPolicies returns the repository's Actions event policies with
// their conditions and rules. The list endpoint omits those, so each policy
// is fetched individually.
func (c *Client) ListActionsPolicies(ctx context.Context, owner, repo string) ([]ActionsPolicy, error) {
	var list struct {
		TotalCount int `json:"total_count"`
		Policies   []struct {
			ID int64 `json:"id"`
		} `json:"policies"`
	}
	if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/policies?per_page=100", owner, repo), nil, &list); err != nil {
		return nil, err
	}
	if list.TotalCount > len(list.Policies) {
		return nil, fmt.Errorf("listed %d of %d Actions policies; cannot evaluate a partial list", len(list.Policies), list.TotalCount)
	}
	out := make([]ActionsPolicy, 0, len(list.Policies))
	for _, p := range list.Policies {
		var full ActionsPolicy
		if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/policies/%d", owner, repo, p.ID), nil, &full); err != nil {
			return nil, err
		}
		out = append(out, full)
	}
	return out, nil
}

// EventVerdict is the outcome of evaluating event policies for a workflow.
type EventVerdict int

const (
	// EventNotAllowed: no active policy explicitly allows the event.
	EventNotAllowed EventVerdict = iota
	// EventAllowed: an active policy allows the event and none restricts it away.
	EventAllowed
	// EventRestricted: an active policy that applies to the workflow
	// restricts events and does not include this one.
	EventRestricted
)

// EvaluateEventPolicies decides whether event may trigger the workflow at
// workflowPath. Only active policies count. Every active policy whose
// workflow_path condition matches must allow the event (restrictions
// intersect), and at least one must allow it explicitly. The detail names
// the deciding policy.
func EvaluateEventPolicies(policies []ActionsPolicy, workflowPath, event string) (EventVerdict, string) {
	allowedBy := ""
	for _, p := range policies {
		if p.Enforcement != "active" {
			continue
		}
		wp := p.Conditions.WorkflowPath
		if len(wp.Include) > 0 && !glob.MatchAny(wp.Include, workflowPath) {
			continue
		}
		if glob.MatchAny(wp.Exclude, workflowPath) {
			continue
		}
		for _, r := range p.Rules {
			if r.Type != "restrict_action_events" {
				continue
			}
			if !contains(r.Parameters.AllowedEvents, event) {
				return EventRestricted, fmt.Sprintf("policy %q (id %d) restricts %s to [%s]", p.Name, p.ID, workflowPath, strings.Join(r.Parameters.AllowedEvents, ", "))
			}
			if allowedBy == "" {
				allowedBy = fmt.Sprintf("policy %q (id %d)", p.Name, p.ID)
			}
		}
	}
	if allowedBy == "" {
		return EventNotAllowed, "no active Actions event policy allows " + event + " for " + workflowPath
	}
	return EventAllowed, allowedBy + " allows " + event + " for " + workflowPath
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
