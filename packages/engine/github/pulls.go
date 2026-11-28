package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/gate"
	"github.com/TheBeeMaster/OAF/packages/engine/policy"
)

// GitHub caps the pull request files listing at 3000 entries and the commits
// listing at 250; the evaluator fails closed beyond those limits.
const (
	maxFilePages   = 30
	maxCommitPages = 3
)

type user struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

// PullRequest is the subset of PR fields the framework uses.
type PullRequest struct {
	Number       int       `json:"number"`
	State        string    `json:"state"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	Draft        bool      `json:"draft"`
	HTMLURL      string    `json:"html_url"`
	User         user      `json:"user"`
	ChangedFiles int       `json:"changed_files"`
	Commits      int       `json:"commits"`
	CreatedAt    time.Time `json:"created_at"`
	Labels       []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Head struct {
		SHA  string `json:"sha"`
		Ref  string `json:"ref"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	RequestedReviewers []user `json:"requested_reviewers"`
}

// GetPull fetches a pull request.
func (c *Client) GetPull(ctx context.Context, owner, repo string, n int) (*PullRequest, error) {
	var pr PullRequest
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, n), nil, &pr)
	return &pr, err
}

// ListOpenPulls lists open pull requests (up to 500).
func (c *Client) ListOpenPulls(ctx context.Context, owner, repo string) ([]PullRequest, error) {
	prs, _, err := paginate[PullRequest](ctx, c, fmt.Sprintf("/repos/%s/%s/pulls?state=open&per_page=100", owner, repo), 5)
	return prs, err
}

// CollectFacts gathers everything the gate needs about a pull request.
// Exceptions are not collected here: they MUST come from the trusted base checkout.
func (c *Client) CollectFacts(ctx context.Context, owner, repo string, n int) (*gate.Facts, error) {
	pr, err := c.GetPull(ctx, owner, repo, n)
	if err != nil {
		return nil, err
	}
	f := &gate.Facts{
		Repository: owner + "/" + repo, Number: n, Author: pr.User.Login, HeadSHA: pr.Head.SHA,
		BaseRef: pr.Base.Ref, Draft: pr.Draft, Body: pr.Body, Now: time.Now().UTC(),
	}

	type file struct {
		Filename         string `json:"filename"`
		PreviousFilename string `json:"previous_filename"`
		Status           string `json:"status"`
	}
	files, truncated, err := paginate[file](ctx, c, fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=100", owner, repo, n), maxFilePages)
	if err != nil {
		return nil, err
	}
	for _, fl := range files {
		f.Files = append(f.Files, policy.FileChange{Path: fl.Filename, PreviousPath: fl.PreviousFilename, Status: fl.Status})
	}
	f.FilesTruncated = truncated || len(files) < pr.ChangedFiles

	type commit struct {
		Author    *user `json:"author"`
		Committer *user `json:"committer"`
		Commit    struct {
			Author struct {
				Email string `json:"email"`
			} `json:"author"`
		} `json:"commit"`
	}
	commits, ctrunc, err := paginate[commit](ctx, c, fmt.Sprintf("/repos/%s/%s/pulls/%d/commits?per_page=100", owner, repo, n), maxCommitPages)
	if err != nil {
		return nil, err
	}
	f.CommitsTruncated = ctrunc || len(commits) < pr.Commits
	authors := map[string]bool{}
	for _, cm := range commits {
		for _, u := range []*user{cm.Author, cm.Committer} {
			// "web-flow" is GitHub's own committer identity for web/API commits.
			if u != nil && u.Login != "" && u.Login != "web-flow" {
				authors[u.Login] = true
			}
		}
		if cm.Author == nil {
			f.UnattributedCommits++
		}
	}
	for a := range authors {
		f.CommitAuthors = append(f.CommitAuthors, a)
	}

	type review struct {
		User              user      `json:"user"`
		State             string    `json:"state"`
		CommitID          string    `json:"commit_id"`
		SubmittedAt       time.Time `json:"submitted_at"`
		AuthorAssociation string    `json:"author_association"`
	}
	reviews, rtrunc, err := paginate[review](ctx, c, fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews?per_page=100", owner, repo, n), 10)
	if err != nil {
		return nil, err
	}
	for _, r := range reviews {
		f.Reviews = append(f.Reviews, gate.Review{Author: r.User.Login, AuthorType: r.User.Type, Association: r.AuthorAssociation,
			State: r.State, CommitID: r.CommitID, SubmittedAt: r.SubmittedAt})
	}

	checks, ctrunc2, err := c.ChecksForSHA(ctx, owner, repo, pr.Head.SHA)
	if err != nil {
		return nil, err
	}
	f.Checks = checks
	// An incomplete review or check listing could hide a blocking result.
	f.FactsIncomplete = rtrunc || ctrunc2

	f.LinkedIssues, err = c.LinkedIssues(ctx, owner, repo, n)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// ChecksForSHA returns check runs (latest per name) and commit statuses for a
// commit, and whether either listing was truncated.
func (c *Client) ChecksForSHA(ctx context.Context, owner, repo, sha string) ([]gate.CheckResult, bool, error) {
	var out []gate.CheckResult
	type run struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HeadSHA    string `json:"head_sha"`
		App        *struct {
			Slug string `json:"slug"`
		} `json:"app"`
	}
	truncated := false
	next := fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs?per_page=100&filter=latest", owner, repo, sha)
	for page := 0; next != ""; page++ {
		if page >= 10 {
			truncated = true
			break
		}
		var resp struct {
			CheckRuns []run `json:"check_runs"`
		}
		h, err := c.do(ctx, http.MethodGet, next, nil, &resp)
		if err != nil {
			return nil, false, err
		}
		for _, r := range resp.CheckRuns {
			cr := gate.CheckResult{Name: r.Name, Kind: "check-run", Status: r.Status, Conclusion: r.Conclusion, HeadSHA: r.HeadSHA}
			if r.App != nil {
				cr.App = r.App.Slug
			}
			out = append(out, cr)
		}
		next = ""
		if m := nextRE.FindStringSubmatch(h.Get("Link")); m != nil {
			next = m[1]
		}
	}
	var combined struct {
		TotalCount int `json:"total_count"`
		Statuses   []struct {
			Context string `json:"context"`
			State   string `json:"state"`
			Creator *user  `json:"creator"`
		} `json:"statuses"`
	}
	if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/commits/%s/status?per_page=100", owner, repo, sha), nil, &combined); err != nil {
		return nil, false, err
	}
	if combined.TotalCount > len(combined.Statuses) {
		truncated = true
	}
	for _, s := range combined.Statuses {
		cr := gate.CheckResult{Name: s.Context, Kind: "status", HeadSHA: sha}
		switch s.State {
		case "pending":
			cr.Status = "in_progress"
		default:
			cr.Status = "completed"
			cr.Conclusion = s.State // success, failure, error
		}
		if s.Creator != nil {
			cr.App = s.Creator.Login
		}
		out = append(out, cr)
	}
	return out, truncated, nil
}

// LinkedIssues returns the issues a pull request will close.
func (c *Client) LinkedIssues(ctx context.Context, owner, repo string, n int) ([]int, error) {
	var q struct {
		Repository struct {
			PullRequest struct {
				ClosingIssuesReferences struct {
					Nodes []struct {
						Number int `json:"number"`
					} `json:"nodes"`
				} `json:"closingIssuesReferences"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	err := c.GraphQL(ctx, `query($o:String!,$r:String!,$n:Int!){repository(owner:$o,name:$r){pullRequest(number:$n){closingIssuesReferences(first:20){nodes{number}}}}}`,
		map[string]any{"o": owner, "r": repo, "n": n}, &q)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, i := range q.Repository.PullRequest.ClosingIssuesReferences.Nodes {
		out = append(out, i.Number)
	}
	return out, nil
}

// SetStatus publishes a commit status.
func (c *Client) SetStatus(ctx context.Context, owner, repo, sha, state, statusContext, description, targetURL string) error {
	if len(description) > 140 {
		description = description[:137] + "..."
	}
	body := map[string]string{"state": state, "context": statusContext, "description": description}
	if targetURL != "" {
		body["target_url"] = targetURL
	}
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/statuses/%s", owner, repo, sha), body, nil)
	return err
}

// CreateIssueComment posts a comment.
func (c *Client) CreateIssueComment(ctx context.Context, owner, repo string, n int, body string) error {
	_, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/%s/issues/%d/comments", owner, repo, n), map[string]string{"body": body}, nil)
	return err
}

// IsNotFound reports whether err is a 404.
func IsNotFound(err error) bool {
	var ae *APIError
	if e, ok := err.(*APIError); ok {
		ae = e
	}
	return ae != nil && ae.Status == http.StatusNotFound
}

// Labels flattens PR labels.
func (p *PullRequest) LabelNames() []string {
	out := make([]string, len(p.Labels))
	for i, l := range p.Labels {
		out[i] = strings.ToLower(l.Name)
	}
	return out
}
