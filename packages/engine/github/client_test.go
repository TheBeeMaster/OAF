package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const head = "1111111111111111111111111111111111111111"

// fakeGitHub is an in-memory GitHub API. Handlers are keyed by
// "METHOD /path" (without query string); unknown routes return 404.
type fakeGitHub struct {
	t        *testing.T
	srv      *httptest.Server
	routes   map[string]func(w http.ResponseWriter, r *http.Request)
	requests []*http.Request
	bodies   map[string]string
}

func newFake(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{t: t, routes: map[string]func(http.ResponseWriter, *http.Request){}, bodies: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests = append(f.requests, r)
		b, _ := io.ReadAll(r.Body)
		f.bodies[r.Method+" "+r.URL.Path] = string(b)
		h, ok := f.routes[r.Method+" "+r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
			return
		}
		h(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) client() *Client {
	return &Client{BaseURL: f.srv.URL, Token: "test-token", HTTP: f.srv.Client()}
}

func (f *fakeGitHub) json(route string, v any) {
	f.routes[route] = func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// pages serves items in pages of size n, emitting RFC 5988 Link headers.
func (f *fakeGitHub) pages(route string, items []any, n int) {
	f.routes[route] = func(w http.ResponseWriter, r *http.Request) {
		page := 1
		fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
		start, end := (page-1)*n, page*n
		if start > len(items) {
			start = len(items)
		}
		if end > len(items) {
			end = len(items)
		}
		if end < len(items) {
			path := strings.SplitN(route, " ", 2)[1]
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?page=%d>; rel="next"`, f.srv.URL, path, page+1))
		}
		_ = json.NewEncoder(w).Encode(items[start:end])
	}
}

func anyList[T any](xs ...T) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func filesN(n int) []any {
	var out []any
	for i := 0; i < n; i++ {
		out = append(out, map[string]string{"filename": fmt.Sprintf("f%d.go", i), "status": "modified"})
	}
	return out
}

// standardPR wires every endpoint CollectFacts uses for PR #1.
func standardPR(f *fakeGitHub, changedFiles, commits int) {
	f.json("GET /repos/o/r/pulls/1", map[string]any{
		"number": 1, "state": "open", "body": "Closes #9", "draft": false,
		"user":          map[string]string{"login": "author", "type": "User"},
		"changed_files": changedFiles, "commits": commits,
		"head": map[string]any{"sha": head, "ref": "feature"}, "base": map[string]any{"ref": "main"},
	})
	f.pages("GET /repos/o/r/pulls/1/files", append(filesN(2),
		map[string]string{"filename": "new/name.yml", "previous_filename": ".github/workflows/ci.yml", "status": "renamed"}), 2)
	f.pages("GET /repos/o/r/pulls/1/commits", anyList(
		map[string]any{"author": map[string]string{"login": "author"}, "committer": map[string]string{"login": "web-flow"}},
		map[string]any{"author": nil, "committer": map[string]string{"login": "helper"}},
	), 100)
	f.pages("GET /repos/o/r/pulls/1/reviews", anyList(
		map[string]any{"user": map[string]string{"login": "rev", "type": "User"}, "state": "APPROVED", "commit_id": head,
			"submitted_at": "2026-11-01T00:00:00Z", "author_association": "COLLABORATOR"},
	), 100)
	f.json("GET /repos/o/r/commits/"+head+"/check-runs", map[string]any{"check_runs": []any{
		map[string]any{"name": "ci / go-test", "status": "completed", "conclusion": "success", "head_sha": head, "app": map[string]string{"slug": "github-actions"}},
	}})
	f.json("GET /repos/o/r/commits/"+head+"/status", map[string]any{"total_count": 2, "statuses": []any{
		map[string]any{"context": "oaf/merge-eligible", "state": "pending", "creator": map[string]string{"login": "github-actions[bot]"}},
		map[string]any{"context": "external", "state": "failure"},
	}})
	f.json("POST /graphql", map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"closingIssuesReferences": map[string]any{"nodes": []any{map[string]int{"number": 9}}}}}}})
}

func TestCollectFacts(t *testing.T) {
	f := newFake(t)
	standardPR(f, 3, 2)
	facts, err := f.client().CollectFacts(context.Background(), "o", "r", 1)
	if err != nil {
		t.Fatal(err)
	}
	if facts.HeadSHA != head || facts.Author != "author" || facts.BaseRef != "main" {
		t.Fatalf("pr fields: %+v", facts)
	}
	if len(facts.Files) != 3 || facts.FilesTruncated {
		t.Fatalf("files across pages: %d truncated=%v", len(facts.Files), facts.FilesTruncated)
	}
	if facts.Files[2].PreviousPath != ".github/workflows/ci.yml" {
		t.Fatalf("rename previous path lost: %+v", facts.Files[2])
	}
	authors := strings.Join(facts.CommitAuthors, ",")
	if strings.Contains(authors, "web-flow") || !strings.Contains(authors, "author") || !strings.Contains(authors, "helper") {
		t.Fatalf("commit authors: %v", facts.CommitAuthors)
	}
	if facts.UnattributedCommits != 1 || facts.CommitsTruncated {
		t.Fatalf("commits: unattributed=%d truncated=%v", facts.UnattributedCommits, facts.CommitsTruncated)
	}
	if len(facts.Reviews) != 1 || facts.Reviews[0].Association != "COLLABORATOR" || facts.Reviews[0].CommitID != head {
		t.Fatalf("reviews: %+v", facts.Reviews)
	}
	if len(facts.LinkedIssues) != 1 || facts.LinkedIssues[0] != 9 {
		t.Fatalf("linked issues: %v", facts.LinkedIssues)
	}
	if facts.FactsIncomplete {
		t.Fatal("facts should be complete")
	}
	kinds := map[string]string{}
	for _, c := range facts.Checks {
		kinds[c.Name] = c.Kind + ":" + c.Status + ":" + c.Conclusion
	}
	want := map[string]string{
		"ci / go-test":       "check-run:completed:success",
		"oaf/merge-eligible": "status:in_progress:",
		"external":           "status:completed:failure",
	}
	for k, v := range want {
		if kinds[k] != v {
			t.Errorf("check %q = %q, want %q", k, kinds[k], v)
		}
	}
}

func TestCollectFactsDetectsIncompleteListings(t *testing.T) {
	t.Run("files", func(t *testing.T) {
		f := newFake(t)
		standardPR(f, 50, 2) // PR claims 50 changed files, API lists 3
		facts, err := f.client().CollectFacts(context.Background(), "o", "r", 1)
		if err != nil {
			t.Fatal(err)
		}
		if !facts.FilesTruncated {
			t.Fatal("files must be marked truncated")
		}
	})
	t.Run("commits", func(t *testing.T) {
		f := newFake(t)
		standardPR(f, 3, 300)
		facts, err := f.client().CollectFacts(context.Background(), "o", "r", 1)
		if err != nil {
			t.Fatal(err)
		}
		if !facts.CommitsTruncated {
			t.Fatal("commits must be marked truncated")
		}
	})
	t.Run("statuses", func(t *testing.T) {
		f := newFake(t)
		standardPR(f, 3, 2)
		f.json("GET /repos/o/r/commits/"+head+"/status", map[string]any{"total_count": 150, "statuses": []any{}})
		facts, err := f.client().CollectFacts(context.Background(), "o", "r", 1)
		if err != nil {
			t.Fatal(err)
		}
		if !facts.FactsIncomplete {
			t.Fatal("status listing shorter than total_count must be incomplete")
		}
	})
	t.Run("reviews beyond page limit", func(t *testing.T) {
		f := newFake(t)
		standardPR(f, 3, 2)
		var many []any
		for i := 0; i < 11; i++ {
			many = append(many, map[string]any{"user": map[string]string{"login": fmt.Sprint("r", i)}, "state": "COMMENTED"})
		}
		f.pages("GET /repos/o/r/pulls/1/reviews", many, 1) // 11 pages > limit of 10
		facts, err := f.client().CollectFacts(context.Background(), "o", "r", 1)
		if err != nil {
			t.Fatal(err)
		}
		if !facts.FactsIncomplete {
			t.Fatal("reviews beyond the page limit must be incomplete")
		}
	})
}

func TestCollectFactsPropagatesErrors(t *testing.T) {
	f := newFake(t)
	standardPR(f, 3, 2)
	f.routes["GET /repos/o/r/pulls/1/reviews"] = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"message":"boom"}`)
	}
	if _, err := f.client().CollectFacts(context.Background(), "o", "r", 1); err == nil || !strings.Contains(err.Error(), "500 boom") {
		t.Fatalf("server errors must fail evaluation, got %v", err)
	}
}

func TestRequestHeaders(t *testing.T) {
	f := newFake(t)
	f.json("GET /user", map[string]string{"login": "me"})
	login, err := f.client().Viewer(context.Background())
	if err != nil || login != "me" {
		t.Fatalf("%q %v", login, err)
	}
	r := f.requests[0]
	if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("X-GitHub-Api-Version") == "" || r.Header.Get("Accept") != "application/vnd.github+json" {
		t.Fatalf("headers: %v", r.Header)
	}
}

func TestAPIErrorsAndNotFound(t *testing.T) {
	f := newFake(t)
	_, err := f.client().GetIssue(context.Background(), "o", "r", 404)
	if !IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
	if strings.Contains(err.Error(), "token") {
		t.Fatal("errors must not leak credentials")
	}
	// Removing a label that is already gone is not an error.
	if err := f.client().RemoveLabel(context.Background(), "o", "r", 1, "status:ready"); err != nil {
		t.Fatalf("missing label removal: %v", err)
	}
}

func TestRedactStripsQuery(t *testing.T) {
	if got := redact("https://api.github.com/x?access_token=secret&a=b"); strings.Contains(got, "secret") {
		t.Fatalf("query not redacted: %s", got)
	}
}

func TestAddAssigneesReportsSilentDrop(t *testing.T) {
	f := newFake(t)
	f.json("POST /repos/o/r/issues/3/assignees", map[string]any{"number": 3, "assignees": []any{}})
	got, err := f.client().AddAssignees(context.Background(), "o", "r", 3, "outsider")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected the resulting (empty) assignee list, got %v", got)
	}
	if !strings.Contains(f.bodies["POST /repos/o/r/issues/3/assignees"], `"outsider"`) {
		t.Fatal("request body must name the assignee")
	}
}

func TestGraphQLErrors(t *testing.T) {
	f := newFake(t)
	f.json("POST /graphql", map[string]any{"errors": []any{map[string]string{"message": "Could not resolve"}}})
	if _, err := f.client().LinkedIssues(context.Background(), "o", "r", 1); err == nil || !strings.Contains(err.Error(), "Could not resolve") {
		t.Fatalf("GraphQL errors must surface, got %v", err)
	}
}

func TestEnsureLabel(t *testing.T) {
	f := newFake(t)
	f.routes["POST /repos/o/r/labels"] = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(201); fmt.Fprint(w, `{}`) }
	if res, err := f.client().EnsureLabel(context.Background(), "o", "r", "type:bug", "d73a4a", "Broken"); err != nil || res != "created" {
		t.Fatalf("%s %v", res, err)
	}
	f.json("GET /repos/o/r/labels/type:bug", map[string]string{"color": "d73a4a", "description": "Broken"})
	if res, err := f.client().EnsureLabel(context.Background(), "o", "r", "type:bug", "d73a4a", "Broken"); err != nil || res != "unchanged" {
		t.Fatalf("%s %v", res, err)
	}
	f.json("PATCH /repos/o/r/labels/type:bug", map[string]string{})
	if res, err := f.client().EnsureLabel(context.Background(), "o", "r", "type:bug", "ffffff", "Broken"); err != nil || res != "updated" {
		t.Fatalf("%s %v", res, err)
	}
}

func TestSetStatusTruncatesDescription(t *testing.T) {
	f := newFake(t)
	f.json("POST /repos/o/r/statuses/"+head, map[string]string{})
	if err := f.client().SetStatus(context.Background(), "o", "r", head, "failure", "oaf/merge-eligible", strings.Repeat("x", 300), ""); err != nil {
		t.Fatal(err)
	}
	var body map[string]string
	_ = json.Unmarshal([]byte(f.bodies["POST /repos/o/r/statuses/"+head]), &body)
	if len(body["description"]) > 140 || body["state"] != "failure" || body["context"] != "oaf/merge-eligible" {
		t.Fatalf("status body: %+v", body)
	}
}

func TestSplitRepo(t *testing.T) {
	if o, n, err := SplitRepo("a/b"); err != nil || o != "a" || n != "b" {
		t.Fatal("valid repo rejected")
	}
	for _, bad := range []string{"", "a", "a/", "/b", "a/b/c"} {
		if _, _, err := SplitRepo(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}
