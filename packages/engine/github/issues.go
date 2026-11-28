package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/work"
)

// Issue is the REST view of an issue.
type Issue struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	State       string    `json:"state"`
	StateReason string    `json:"state_reason"`
	HTMLURL     string    `json:"html_url"`
	User        user      `json:"user"`
	Assignees   []user    `json:"assignees"`
	CreatedAt   time.Time `json:"created_at"`
	Labels      []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest       *struct{} `json:"pull_request"`
	AuthorAssociation string    `json:"author_association"`
}

// LabelNames returns lower-cased label names.
func (i *Issue) LabelNames() []string {
	out := make([]string, len(i.Labels))
	for j, l := range i.Labels {
		out[j] = strings.ToLower(l.Name)
	}
	return out
}

// AssigneeLogins returns assignee logins.
func (i *Issue) AssigneeLogins() []string {
	out := make([]string, len(i.Assignees))
	for j, a := range i.Assignees {
		out[j] = a.Login
	}
	return out
}

// GetIssue fetches an issue.
func (c *Client) GetIssue(ctx context.Context, owner, repo string, n int) (*Issue, error) {
	var is Issue
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/issues/%d", owner, repo, n), nil, &is)
	return &is, err
}

// ListIssuesByLabel lists issues (not PRs) with a label in the given state
// ("open", "closed" or "all").
func (c *Client) ListIssuesByLabel(ctx context.Context, owner, repo, state, lbl string) ([]Issue, error) {
	all, _, err := paginate[Issue](ctx, c, fmt.Sprintf("/repos/%s/%s/issues?state=%s&per_page=100&labels=%s", owner, repo, url.QueryEscape(state), url.QueryEscape(lbl)), 10)
	if err != nil {
		return nil, err
	}
	var out []Issue
	for _, i := range all {
		if i.PullRequest == nil {
			out = append(out, i)
		}
	}
	return out, nil
}

// AddAssignees assigns users and returns the resulting assignees.
// GitHub silently drops assignees it cannot assign, so callers MUST check
// the returned list.
func (c *Client) AddAssignees(ctx context.Context, owner, repo string, n int, logins ...string) ([]string, error) {
	var is Issue
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/assignees", owner, repo, n), map[string]any{"assignees": logins}, &is)
	if err != nil {
		return nil, err
	}
	return is.AssigneeLogins(), nil
}

// RemoveAssignees unassigns users.
func (c *Client) RemoveAssignees(ctx context.Context, owner, repo string, n int, logins ...string) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/%s/issues/%d/assignees", owner, repo, n), map[string]any{"assignees": logins}, nil)
	return err
}

// AddLabels adds labels.
func (c *Client) AddLabels(ctx context.Context, owner, repo string, n int, labels ...string) error {
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/labels", owner, repo, n), map[string]any{"labels": labels}, nil)
	return err
}

// RemoveLabel removes a label; a missing label is not an error.
func (c *Client) RemoveLabel(ctx context.Context, owner, repo string, n int, lbl string) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/repos/%s/%s/issues/%d/labels/%s", owner, repo, n, url.PathEscape(lbl)), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// Comment is an issue comment.
type Comment struct {
	ID                int64     `json:"id"`
	Body              string    `json:"body"`
	User              user      `json:"user"`
	CreatedAt         time.Time `json:"created_at"`
	AuthorAssociation string    `json:"author_association"`
}

// ListComments lists issue comments (up to 1000).
func (c *Client) ListComments(ctx context.Context, owner, repo string, n int) ([]Comment, error) {
	cs, _, err := paginate[Comment](ctx, c, fmt.Sprintf("/repos/%s/%s/issues/%d/comments?per_page=100", owner, repo, n), 10)
	return cs, err
}

// Permission returns the actor's repository permission (admin, maintain, write, triage, read, none).
func (c *Client) Permission(ctx context.Context, owner, repo, login string) (string, error) {
	var p struct {
		Permission string `json:"permission"`
		RoleName   string `json:"role_name"`
	}
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/collaborators/%s/permission", owner, repo, url.PathEscape(login)), nil, &p)
	if IsNotFound(err) {
		return "none", nil
	}
	return p.Permission, err
}

// Viewer returns the authenticated login.
func (c *Client) Viewer(ctx context.Context) (string, error) {
	var u user
	_, err := c.do(ctx, http.MethodGet, "/user", nil, &u)
	return u.Login, err
}

// DiscoveryIssues lists open issues with dependency summaries via GraphQL.
func (c *Client) DiscoveryIssues(ctx context.Context, owner, repo string) ([]work.Issue, error) {
	const q = `query($o:String!,$r:String!,$c:String){repository(owner:$o,name:$r){issues(states:OPEN,first:100,after:$c,orderBy:{field:CREATED_AT,direction:ASC}){
pageInfo{hasNextPage endCursor} nodes{number title url createdAt labels(first:50){nodes{name}} assignees(first:10){nodes{login}} issueDependenciesSummary{blockedBy}}}}}`
	var out []work.Issue
	var cursor any
	for page := 0; page < 20; page++ {
		var resp struct {
			Repository struct {
				Issues struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []struct {
						Number    int       `json:"number"`
						Title     string    `json:"title"`
						URL       string    `json:"url"`
						CreatedAt time.Time `json:"createdAt"`
						Labels    struct {
							Nodes []struct{ Name string } `json:"nodes"`
						} `json:"labels"`
						Assignees struct {
							Nodes []struct{ Login string } `json:"nodes"`
						} `json:"assignees"`
						Deps struct {
							BlockedBy int `json:"blockedBy"`
						} `json:"issueDependenciesSummary"`
					} `json:"nodes"`
				} `json:"issues"`
			} `json:"repository"`
		}
		if err := c.GraphQL(ctx, q, map[string]any{"o": owner, "r": repo, "c": cursor}, &resp); err != nil {
			return nil, err
		}
		for _, n := range resp.Repository.Issues.Nodes {
			wi := work.Issue{Number: n.Number, Title: n.Title, URL: n.URL, CreatedAt: n.CreatedAt, BlockedBy: n.Deps.BlockedBy}
			for _, l := range n.Labels.Nodes {
				wi.Labels = append(wi.Labels, strings.ToLower(l.Name))
			}
			for _, a := range n.Assignees.Nodes {
				wi.Assignees = append(wi.Assignees, a.Login)
			}
			out = append(out, wi)
		}
		if !resp.Repository.Issues.PageInfo.HasNextPage {
			break
		}
		cursor = resp.Repository.Issues.PageInfo.EndCursor
	}
	return out, nil
}

// DiscoveryPulls builds discovery views of open PRs for the given identity.
func (c *Client) DiscoveryPulls(ctx context.Context, owner, repo, me string) ([]work.Pull, error) {
	prs, err := c.ListOpenPulls(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	var out []work.Pull
	for _, pr := range prs {
		p := work.Pull{Number: pr.Number, Title: pr.Title, URL: pr.HTMLURL, Author: pr.User.Login, Draft: pr.Draft, Labels: pr.LabelNames(), CreatedAt: pr.CreatedAt}
		if pr.Draft {
			out = append(out, p)
			continue
		}
		facts, err := c.CollectFacts(ctx, owner, repo, pr.Number)
		if err != nil {
			return nil, err
		}
		p.CommitAuthors = facts.CommitAuthors
		latest := map[string]string{}
		for _, r := range facts.Reviews {
			if r.State == "APPROVED" || r.State == "CHANGES_REQUESTED" || r.State == "DISMISSED" {
				latest[strings.ToLower(r.Author)] = r.State + "@" + r.CommitID
			}
			if me != "" && strings.EqualFold(r.Author, me) && r.CommitID == facts.HeadSHA && r.State != "DISMISSED" {
				p.ReviewedByMe = true
			}
		}
		for _, v := range latest {
			if strings.HasPrefix(v, "CHANGES_REQUESTED@") {
				p.ChangesRequested = true
			}
			if v == "APPROVED@"+facts.HeadSHA {
				p.ApprovedAtHead = true
			}
		}
		for _, ch := range facts.Checks {
			if ch.Status == "completed" && ch.Conclusion != "success" && ch.Conclusion != "skipped" && ch.Conclusion != "neutral" {
				p.ChecksFailing = true
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// DefaultBranchFailures returns names of failing checks on the default branch head.
func (c *Client) DefaultBranchFailures(ctx context.Context, owner, repo string) ([]string, error) {
	var r struct {
		DefaultBranch string `json:"default_branch"`
	}
	if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s", owner, repo), nil, &r); err != nil {
		return nil, err
	}
	var br struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/branches/%s", owner, repo, url.PathEscape(r.DefaultBranch)), nil, &br); err != nil {
		return nil, err
	}
	checks, _, err := c.ChecksForSHA(ctx, owner, repo, br.Commit.SHA)
	if err != nil {
		return nil, err
	}
	var failing []string
	for _, ch := range checks {
		if ch.Status == "completed" && (ch.Conclusion == "failure" || ch.Conclusion == "timed_out" || ch.Conclusion == "error" || ch.Conclusion == "startup_failure") {
			failing = append(failing, ch.Name)
		}
	}
	return failing, nil
}
