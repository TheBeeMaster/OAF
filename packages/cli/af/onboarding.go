package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"regexp"
	"strings"

	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
	"github.com/TheBeeMaster/OAF/templates"
)

// refRE limits the refs af will look up: branch and tag names, never URLs or
// query strings.
var refRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

// resolveFrameworkRef returns ref unchanged when it is already a full commit
// SHA. Otherwise it asks GitHub which commit the branch or tag names now, so
// that generated files are still pinned to an immutable SHA (#58).
func resolveFrameworkRef(ctx context.Context, c *gh.Client, repo, ref string) (string, error) {
	if shaRE.MatchString(ref) {
		return ref, nil
	}
	if !refRE.MatchString(ref) || strings.Contains(ref, "..") {
		return "", fmt.Errorf("--framework-ref %q is not a commit SHA, branch or tag", ref)
	}
	owner, name, err := gh.SplitRepo(repo)
	if err != nil {
		return "", err
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	p := fmt.Sprintf("/repos/%s/%s/commits/%s", url.PathEscape(owner), url.PathEscape(name), url.PathEscape(ref))
	if err := c.GetJSON(ctx, p, &commit); err != nil {
		return "", fmt.Errorf("cannot resolve --framework-ref %q in %s: %w", ref, repo, err)
	}
	if !shaRE.MatchString(commit.SHA) {
		return "", fmt.Errorf("GitHub returned no commit SHA for --framework-ref %q in %s", ref, repo)
	}
	return commit.SHA, nil
}

// accountType returns "User" or "Organization" for a GitHub login.
func accountType(ctx context.Context, c *gh.Client, login string) (string, error) {
	var u struct {
		Type string `json:"type"`
	}
	if err := c.GetJSON(ctx, "/users/"+url.PathEscape(login), &u); err != nil {
		return "", err
	}
	return u.Type, nil
}

// enforcementSteps is the checklist printed after `af init` and by
// `af enforcement`. It only prints commands: af never changes repository
// governance settings itself (docs/enforcement.md).
func enforcementSteps(repo string) string {
	if repo == "" {
		repo = "OWNER/REPO"
	}
	r := "repos/" + repo
	return strings.Join([]string{
		"Next steps (a repository administrator runs these deliberately; af never applies them):",
		"  1. Commit the generated files in a pull request, review them and merge it.",
		"  2. Allow the trusted gate to use pull_request_target:",
		"       af enforcement event-policy | gh api --method POST " + r + "/actions/policies --input -",
		"  3. Harden Actions settings:",
		"       gh api --method PUT " + r + "/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false",
		"       gh api --method PUT " + r + "/actions/permissions/fork-pr-contributor-approval -f approval_policy=all_external_contributors",
		"  4. Create the default-branch ruleset (review it first: af enforcement ruleset):",
		"       af enforcement ruleset | gh api --method POST " + r + "/rulesets --input -",
		"     SOLO MAINTAINER: GitHub never lets you approve your own pull requests, so that ruleset",
		"     would stop you merging anything. Use --solo instead, which adds a pull-request-only",
		"     bypass for repository admins; record every use on the PR:",
		"       af enforcement ruleset --solo | gh api --method POST " + r + "/rulesets --input -",
		"  5. Verify: af doctor   (expect: Enforcement level: ENFORCED)",
		"Details and the solo-maintainer case: https://github.com/TheBeeMaster/OAF/blob/main/docs/enforcement.md",
	}, "\n")
}

func cmdEnforcement(env *Env, args []string) int {
	what := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		what, args = args[0], args[1:]
	}
	fl := newFlags(env, "enforcement")
	dir := fl.String("dir", env.Dir, "repository root")
	repo := fl.String("repo", "", "owner/name (default: GITHUB_REPOSITORY or origin remote)")
	solo := fl.Bool("solo", false, "ruleset: add a pull-request-only bypass for repository admins (sole maintainers)")
	if c := parse(fl, args); c >= 0 {
		return c
	}
	switch what {
	case "", "steps":
		r, _ := resolveRepo(*dir, *repo)
		fmt.Fprintln(env.Stdout, enforcementSteps(r))
	case "ruleset", "event-policy":
		b, err := fs.ReadFile(templates.FS, what+".json")
		if err != nil {
			return reportErr(env, false, err)
		}
		if *solo {
			if what != "ruleset" {
				fmt.Fprintln(env.Stderr, "af: --solo applies only to the ruleset")
				return ExitUsage
			}
			if b, err = soloRuleset(b); err != nil {
				return reportErr(env, false, err)
			}
		}
		_, _ = env.Stdout.Write(b)
	default:
		fmt.Fprintf(env.Stderr, "af: unknown enforcement subcommand %q (want steps, ruleset or event-policy)\n", what)
		return ExitUsage
	}
	return ExitOK
}

// soloRuleset adds the bypass a sole maintainer needs: repository admins
// (RepositoryRole 5) may bypass only through a pull request, never by pushing.
// doctor reports it as a warning, not a failure (docs/enforcement.md).
func soloRuleset(b []byte) ([]byte, error) {
	var rs map[string]any
	if err := json.Unmarshal(b, &rs); err != nil {
		return nil, err
	}
	rs["bypass_actors"] = []map[string]any{{"actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "pull_request"}}
	out, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, byte(10)), nil
}

// doctorFix returns a one-line fix for a doctor warn or fail finding.
func doctorFix(f finding, repo string) string {
	if repo == "" {
		repo = "OWNER/REPO"
	}
	r := "repos/" + repo
	d := f.Detail
	switch f.Area {
	case "configuration":
		switch {
		case f.Status == "warn":
			return "publish a CI job with exactly that check name, or remove it from the required checks"
		case strings.Contains(d, "has not adopted"):
			return "run 'af init --framework-ref main'"
		}
		return "run 'af validate' for the full error and correct .agent-framework/project.yaml"
	case "files":
		return "run 'af init' to create it"
	case "gate":
		if strings.Contains(d, "no trusted gate workflow") {
			return "run 'af init --framework-ref main' and merge the generated workflows"
		}
		if strings.Contains(d, "cannot run on pull requests") {
			// A policy exists but leaves the event out: adding another does not help.
			return "edit the active policy that covers the gate so it allows pull_request_target (list them: gh api " + r + "/actions/policies)"
		}
		return "af enforcement event-policy | gh api --method POST " + r + "/actions/policies --input -"
	case "platform":
		return "nothing to do; moving the repository to an organisation enables merge queues and ruleset-required workflows"
	case "ruleset":
		if strings.Contains(d, "default branch has no") {
			return "af enforcement ruleset | gh api --method POST " + r + "/rulesets --input -   (sole maintainer: pipe 'af enforcement ruleset --solo' instead, or you cannot merge)"
		}
		return "edit the existing default-branch ruleset to match 'af enforcement ruleset' (list rulesets: gh api " + r + "/rulesets)"
	case "bypass":
		if strings.Contains(d, " pull_request bypass") {
			return "acceptable for a solo maintainer if every use is recorded on the PR; add a second reviewer identity to remove it (docs/enforcement.md)"
		}
		return "remove the bypass actor, or set bypass_mode to pull_request and record every use on the PR (docs/enforcement.md, solo maintainers)"
	case "actions":
		if strings.Contains(d, "fork PR") {
			return "gh api --method PUT " + r + "/actions/permissions/fork-pr-contributor-approval -f approval_policy=all_external_contributors"
		}
		return "gh api --method PUT " + r + "/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false"
	case "security":
		switch {
		case strings.Contains(d, "vulnerability reporting: disabled"):
			return "gh api --method PUT " + r + "/private-vulnerability-reporting"
		case strings.Contains(d, "only available on public"):
			return "name a private reporting channel in SECURITY.md"
		}
		return "enable it in the repository's security settings"
	}
	return ""
}
