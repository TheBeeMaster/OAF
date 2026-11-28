package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// EnsureLabel creates a label or updates its colour/description. It returns
// "created", "updated" or "unchanged". Existing labels are never deleted.
func (c *Client) EnsureLabel(ctx context.Context, owner, repo, name, color, description string) (string, error) {
	var cur struct {
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/labels/%s", owner, repo, url.PathEscape(name)), nil, &cur)
	switch {
	case IsNotFound(err):
		_, err = c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/labels", owner, repo),
			map[string]string{"name": name, "color": color, "description": description}, nil)
		return "created", err
	case err != nil:
		return "", err
	case cur.Color == color && cur.Description == description:
		return "unchanged", nil
	}
	_, err = c.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/%s/labels/%s", owner, repo, url.PathEscape(name)),
		map[string]string{"color": color, "description": description}, nil)
	return "updated", err
}

// Repo is repository metadata used by doctor.
type Repo struct {
	FullName      string `json:"full_name"`
	Private       bool   `json:"private"`
	Visibility    string `json:"visibility"`
	DefaultBranch string `json:"default_branch"`
	Owner         struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"owner"`
	Permissions struct {
		Admin bool `json:"admin"`
	} `json:"permissions"`
	SecurityAndAnalysis map[string]struct {
		Status string `json:"status"`
	} `json:"security_and_analysis"`
}

// GetRepo fetches repository metadata.
func (c *Client) GetRepo(ctx context.Context, owner, repo string) (*Repo, error) {
	var r Repo
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s", owner, repo), nil, &r)
	return &r, err
}

// Rule is an applied branch rule.
type Rule struct {
	Type              string          `json:"type"`
	RulesetID         int64           `json:"ruleset_id"`
	RulesetSourceType string          `json:"ruleset_source_type"`
	Parameters        json.RawMessage `json:"parameters"`
}

// BranchRules returns the rules that apply to a branch from all rulesets.
func (c *Client) BranchRules(ctx context.Context, owner, repo, branch string) ([]Rule, error) {
	var rules []Rule
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/rules/branches/%s?per_page=100", owner, repo, url.PathEscape(branch)), nil, &rules)
	return rules, err
}

// Ruleset is a repository ruleset (bypass actors visible to admins only).
type Ruleset struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Enforcement  string `json:"enforcement"`
	BypassActors []struct {
		ActorID    *int64 `json:"actor_id"`
		ActorType  string `json:"actor_type"`
		BypassMode string `json:"bypass_mode"`
	} `json:"bypass_actors"`
}

// GetRuleset fetches a ruleset.
func (c *Client) GetRuleset(ctx context.Context, owner, repo string, id int64) (*Ruleset, error) {
	var r Ruleset
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/rulesets/%d", owner, repo, id), nil, &r)
	return &r, err
}

// WorkflowPermissions are the repository's default GITHUB_TOKEN settings.
type WorkflowPermissions struct {
	DefaultWorkflowPermissions   string `json:"default_workflow_permissions"`
	CanApprovePullRequestReviews bool   `json:"can_approve_pull_request_reviews"`
}

// GetWorkflowPermissions fetches default workflow permissions.
func (c *Client) GetWorkflowPermissions(ctx context.Context, owner, repo string) (*WorkflowPermissions, error) {
	var p WorkflowPermissions
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/permissions/workflow", owner, repo), nil, &p)
	return &p, err
}

// GetJSON fetches an arbitrary API path into out (used for optional probes).
func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	_, err := c.do(ctx, http.MethodGet, path, nil, out)
	return err
}
