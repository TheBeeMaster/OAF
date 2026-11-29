package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/TheBeeMaster/OAF/templates"
)

const pinned = "0123456789abcdef0123456789abcdef01234567"

// fakeGitHub serves the few endpoints `af init` reads, and points af at it.
// It records every path requested.
func fakeGitHub(t *testing.T, users map[string]string) *[]string {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path)
		switch {
		case r.URL.Path == "/repos/TheBeeMaster/OAF/commits/main":
			fmt.Fprintf(w, `{"sha":%q}`, pinned)
		case r.URL.Path == "/repos/TheBeeMaster/OAF/commits/bogus-sha":
			fmt.Fprint(w, `{"sha":"main"}`)
		case strings.HasPrefix(r.URL.Path, "/users/"):
			kind, ok := users[strings.TrimPrefix(r.URL.Path, "/users/")]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fmt.Fprintf(w, `{"type":%q}`, kind)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("GITHUB_API_URL", srv.URL)
	t.Setenv("GITHUB_TOKEN", "t")
	t.Setenv("GITHUB_REPOSITORY", "")
	return &seen
}

func TestInitResolvesFrameworkRef(t *testing.T) {
	fakeGitHub(t, nil)
	dir := t.TempDir()
	code, out, errs := run(t, dir, "init", "--maintainers", "alice", "--framework-ref", "main")
	if code != ExitOK {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	if !strings.Contains(out, "pinned --framework-ref main to "+pinned) {
		t.Errorf("init must report the SHA it pinned:\n%s", out)
	}
	for _, wf := range []string{"oaf.yml", "oaf-gate.yml", "oaf-commands.yml"} {
		b, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", wf))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), pinned) || strings.Contains(string(b), "@main") {
			t.Errorf("%s must be pinned to the resolved SHA:\n%s", wf, b)
		}
	}
}

func TestInitRefusesUnresolvableFrameworkRef(t *testing.T) {
	seen := fakeGitHub(t, nil)
	for name, ref := range map[string]string{
		"unknown branch":       "no-such-branch",
		"not a commit SHA":     "bogus-sha",
		"query string":         "main?x=1",
		"path traversal":       "a/../b",
		"short SHA is a ref":   "0123456",
		"leading dash":         "-main",
		"url":                  "https://example.com",
		"whitespace":           "main branch",
		"empty path component": "a//b/../c",
	} {
		dir := t.TempDir()
		code, out, _ := run(t, dir, "init", "--maintainers", "alice", "--framework-ref", ref)
		if code != ExitUsage {
			t.Errorf("%s: --framework-ref %q must fail closed, got %d %s", name, ref, code, out)
		}
		if _, err := os.Stat(filepath.Join(dir, ".agent-framework")); err == nil {
			t.Errorf("%s: nothing may be written when the ref cannot be resolved", name)
		}
	}
	for _, p := range *seen {
		if strings.Contains(p, "..") || strings.Contains(p, "example.com") {
			t.Errorf("unsafe ref reached the API: %s", p)
		}
	}
}

func TestInitRefusesOrganisationAsMaintainer(t *testing.T) {
	fakeGitHub(t, map[string]string{"acme": "Organization", "alice": "User"})
	dir := t.TempDir()
	code, _, errs := run(t, dir, "init", "--repo", "acme/app")
	if code != ExitUsage || !strings.Contains(errs, "organisation") {
		t.Fatalf("an organisation owner must not become a CODEOWNERS user: %d %s", code, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, ".github", "CODEOWNERS")); err == nil {
		t.Fatal("CODEOWNERS must not be written")
	}

	dir = t.TempDir()
	if code, out, errs := run(t, dir, "init", "--repo", "alice/app"); code != ExitOK || strings.Contains(out, "could not confirm") {
		t.Fatalf("a user owner is the default maintainer: %d %s %s", code, out, errs)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".github", "CODEOWNERS"))
	if !strings.Contains(string(b), "@alice") {
		t.Fatalf("CODEOWNERS = %s", b)
	}

	// When the account type cannot be read, init proceeds but says so.
	dir = t.TempDir()
	if code, out, _ := run(t, dir, "init", "--repo", "unknown/app"); code != ExitOK || !strings.Contains(out, "could not confirm that unknown is a user") {
		t.Fatalf("unverified owner must be reported: %d %s", code, out)
	}
}

func TestInitPrintsFilledInEnforcementSteps(t *testing.T) {
	fakeGitHub(t, nil)
	code, out, _ := run(t, t.TempDir(), "init", "--maintainers", "alice", "--repo", "o/r")
	if code != ExitOK {
		t.Fatal(out)
	}
	for _, want := range []string{
		"No workflows were generated: rerun with --framework-ref main",
		"af enforcement event-policy | gh api --method POST repos/o/r/actions/policies --input -",
		"af enforcement ruleset | gh api --method POST repos/o/r/rulesets --input -",
		"repos/o/r/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false",
		"repos/o/r/actions/permissions/fork-pr-contributor-approval -f approval_policy=all_external_contributors",
		"af never applies them",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("init output lacks %q:\n%s", want, out)
		}
	}
}

func TestEnforcementPrintsTemplates(t *testing.T) {
	for _, what := range []string{"ruleset", "event-policy"} {
		code, out, errs := run(t, t.TempDir(), "enforcement", what)
		if code != ExitOK {
			t.Fatalf("%s: %d %s", what, code, errs)
		}
		want, _ := fs.ReadFile(templates.FS, what+".json")
		if out != string(want) {
			t.Errorf("%s output differs from the template", what)
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			t.Errorf("%s is not JSON: %v", what, err)
		}
	}
	var ep struct {
		Conditions struct {
			WorkflowPath struct {
				Include []string `json:"include"`
			} `json:"workflow_path"`
		} `json:"conditions"`
	}
	_, out, _ := run(t, t.TempDir(), "enforcement", "event-policy")
	_ = json.Unmarshal([]byte(out), &ep)
	if len(ep.Conditions.WorkflowPath.Include) != 1 || ep.Conditions.WorkflowPath.Include[0] != GateWorkflowPath {
		t.Errorf("the event policy must cover only the gate workflow: %+v", ep)
	}
	if code, _, _ := run(t, t.TempDir(), "enforcement", "apply"); code != ExitUsage {
		t.Error("unknown subcommands must be rejected")
	}
}

// Every area that doctor can report as warn or fail has a fix hint.
func TestDoctorFixCoversEveryArea(t *testing.T) {
	src, err := os.ReadFile("cmd_doctor.go")
	if err != nil {
		t.Fatal(err)
	}
	areas := map[string]bool{}
	for _, m := range regexp.MustCompile(`add\("([a-z]+)", ("[a-z]+"|st)`).FindAllStringSubmatch(string(src), -1) {
		if m[2] == `"ok"` || m[2] == `"unknown"` {
			continue
		}
		areas[m[1]] = true
	}
	if len(areas) < 6 {
		t.Fatalf("found too few areas (%v); the pattern no longer matches cmd_doctor.go", areas)
	}
	for area := range areas {
		for _, st := range []string{"warn", "fail"} {
			if doctorFix(finding{Area: area, Status: st}, "o/r") == "" {
				t.Errorf("area %q (%s) has no fix hint", area, st)
			}
		}
	}
}

func TestDoctorPrintsFixHints(t *testing.T) {
	dir := t.TempDir()
	if code, _, errs := run(t, dir, "init", "--maintainers", "alice"); code != ExitOK {
		t.Fatal(errs)
	}
	code, out, _ := run(t, dir, "doctor", "--offline", "--repo", "o/r")
	if code != ExitNegative {
		t.Fatalf("doctor without a gate must fail: %d %s", code, out)
	}
	if !strings.Contains(out, "fix: run 'af init --framework-ref main'") {
		t.Errorf("the missing gate needs a fix hint:\n%s", out)
	}
	_, js, _ := run(t, dir, "doctor", "--offline", "--repo", "o/r", "--json")
	var res struct {
		Findings []finding `json:"findings"`
	}
	if err := json.Unmarshal([]byte(js), &res); err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Findings {
		if (f.Status == "warn" || f.Status == "fail") && f.Fix == "" {
			t.Errorf("finding without a fix: %+v", f)
		}
	}
}
