package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
	"github.com/TheBeeMaster/OAF/packages/engine/workspace"
)

// GitHubActionsAppID is the integration ID of the GitHub Actions app.
const GitHubActionsAppID = 15368

type finding struct {
	Area   string `json:"area"`
	Status string `json:"status"` // ok, warn, fail, unknown
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

func cmdDoctor(env *Env, args []string) int {
	fs := newFlags(env, "doctor")
	dir := fs.String("dir", env.Dir, "repository root")
	repo := fs.String("repo", "", "owner/name (default: GITHUB_REPOSITORY or origin remote)")
	offline := fs.Bool("offline", false, "skip GitHub checks")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	var fnd []finding
	add := func(area, status, format string, a ...any) {
		fnd = append(fnd, finding{Area: area, Status: status, Detail: fmt.Sprintf(format, a...)})
	}

	w, err := workspace.Load(*dir)
	if err != nil {
		add("configuration", "fail", "%v", err)
	} else {
		add("configuration", "ok", "valid (%s preset, %d required checks)", w.Policy.Preset, len(w.RequiredChecks))
		for _, warn := range w.Warnings {
			add("configuration", "warn", "%s", warn)
		}
	}
	for _, p := range []string{"AGENTS.md", ".github/CODEOWNERS", ".github/pull_request_template.md", workspace.DefaultLockfile} {
		if _, err := os.Stat(filepath.Join(*dir, filepath.FromSlash(p))); err != nil {
			add("files", "warn", "%s is missing", p)
		}
	}
	gate := false
	for _, p := range []string{".github/workflows/oaf-gate.yml"} {
		if _, err := os.Stat(filepath.Join(*dir, filepath.FromSlash(p))); err == nil {
			gate = true
		}
	}
	if !gate {
		add("gate", "fail", "no trusted gate workflow (.github/workflows/oaf-gate.yml)")
	}

	level := "advisory"
	if !*offline {
		level = doctorGitHub(env, *dir, *repo, gate, add)
	} else {
		add("github", "unknown", "GitHub checks skipped (--offline)")
	}
	failed := false
	hintRepo, _ := resolveRepo(*dir, *repo)
	for i, f := range fnd {
		if f.Status == "fail" {
			failed = true
		}
		if f.Status == "fail" || f.Status == "warn" {
			fnd[i].Fix = doctorFix(f, hintRepo)
		}
	}
	if *asJSON {
		writeJSON(env.Stdout, map[string]any{"enforcement": level, "findings": fnd})
	} else {
		for _, f := range fnd {
			fmt.Fprintf(env.Stdout, "[%-7s] %-14s %s\n", f.Status, f.Area, f.Detail)
			if f.Fix != "" {
				fmt.Fprintf(env.Stdout, "          %-14s fix: %s\n", "", f.Fix)
			}
		}
		fmt.Fprintf(env.Stdout, "\nEnforcement level: %s\n", strings.ToUpper(level))
		switch level {
		case "enforced":
			fmt.Fprintln(env.Stdout, "Baseline enforcement is configured. Residual risks: docs/threat-model.md (notably write-access users can publish Actions-sourced statuses).")
		default:
			fmt.Fprintln(env.Stdout, "This repository MUST NOT claim policy enforcement (L3) until the failures above are fixed and verified with negative test PRs.")
		}
	}
	if failed {
		return ExitNegative
	}
	return ExitOK
}

// GateWorkflowPath is the trusted gate workflow that the Actions event policy
// must allow to run on pull_request_target.
const GateWorkflowPath = ".github/workflows/oaf-gate.yml"

// PullRequestTargetCutoff is when GitHub starts blocking pull_request_target
// in public repositories unless an Actions event policy allows it. The default
// block does not apply to private or internal repositories.
var PullRequestTargetCutoff = time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC)

// checkVulnerabilityReporting reports whether private vulnerability reporting
// is enabled, so that SECURITY.md's private channel exists. It is a disclosure
// control, not a merge control, so it never affects the enforcement mode.
func checkVulnerabilityReporting(ctx context.Context, c *gh.Client, owner, name, visibility string, add func(string, string, string, ...any)) {
	if visibility != "public" {
		add("security", "warn", "private vulnerability reporting is only available on public repositories; make sure SECURITY.md names another private channel")
		return
	}
	var pvr struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.GetJSON(ctx, fmt.Sprintf("/repos/%s/%s/private-vulnerability-reporting", owner, name), &pvr); err != nil {
		add("security", "unknown", "cannot read private vulnerability reporting: %v", err)
		return
	}
	if pvr.Enabled {
		add("security", "ok", "private vulnerability reporting: enabled")
	} else {
		add("security", "warn", "private vulnerability reporting: disabled; reporters have no private channel (SECURITY.md)")
	}
}

// checkGateEventPolicy reports whether the Actions event policy lets the gate
// run on pull_request_target. It returns true only when that is verified,
// or when the platform default still permits it. An unreadable policy list
// is not verified, so doctor does not report enforcement it cannot see.
func checkGateEventPolicy(ctx context.Context, c *gh.Client, owner, name, visibility string, now time.Time, add func(string, string, string, ...any)) bool {
	ps, err := c.ListActionsPolicies(ctx, owner, name)
	if err != nil {
		add("gate", "unknown", "cannot read Actions event policies (%v); confirm a gate run appears on a test PR", err)
		return false
	}
	verdict, detail := gh.EvaluateEventPolicies(ps, GateWorkflowPath, "pull_request_target")
	switch {
	case verdict == gh.EventAllowed:
		add("gate", "ok", "%s", detail)
		return true
	case verdict == gh.EventRestricted:
		add("gate", "fail", "%s; the gate cannot run on pull requests", detail)
		return false
	case visibility != "public":
		add("gate", "ok", "%s; not needed: the default block applies only to public repositories (this one is %s)", detail, visibility)
		return true
	case now.Before(PullRequestTargetCutoff):
		add("gate", "warn", "%s; GitHub blocks it by default from %s (docs/enforcement.md)", detail, PullRequestTargetCutoff.Format("2006-01-02"))
		return true
	default:
		add("gate", "fail", "%s; it is blocked by default since %s, so the gate cannot run (docs/enforcement.md)", detail, PullRequestTargetCutoff.Format("2006-01-02"))
		return false
	}
}

type prRuleParams struct {
	RequiredApprovingReviewCount   int  `json:"required_approving_review_count"`
	DismissStaleReviewsOnPush      bool `json:"dismiss_stale_reviews_on_push"`
	RequireCodeOwnerReview         bool `json:"require_code_owner_review"`
	RequireLastPushApproval        bool `json:"require_last_push_approval"`
	RequiredReviewThreadResolution bool `json:"required_review_thread_resolution"`
}

type statusRuleParams struct {
	RequiredStatusChecks []struct {
		Context       string `json:"context"`
		IntegrationID *int64 `json:"integration_id"`
	} `json:"required_status_checks"`
}

func doctorGitHub(env *Env, dir, repoFlag string, gate bool, add func(string, string, string, ...any)) string {
	r, err := resolveRepo(dir, repoFlag)
	if err != nil {
		add("github", "unknown", "%v", err)
		return "advisory"
	}
	owner, name, err := gh.SplitRepo(r)
	if err != nil {
		add("github", "unknown", "%v", err)
		return "advisory"
	}
	c, err := gh.NewFromEnv(true)
	if err != nil {
		add("github", "unknown", "%v", err)
		return "advisory"
	}
	ctx := context.Background()
	repo, err := c.GetRepo(ctx, owner, name)
	if err != nil {
		add("github", "unknown", "cannot read repository: %v", err)
		return "advisory"
	}
	add("github", "ok", "%s (%s, owned by %s %s)", repo.FullName, repo.Visibility, strings.ToLower(repo.Owner.Type), repo.Owner.Login)
	if repo.Owner.Type == "User" {
		add("platform", "warn", "personal-account repository: merge queue and ruleset-required workflows are unavailable; enforcement relies on the commit-status gate")
	}

	rules, err := c.BranchRules(ctx, owner, name, repo.DefaultBranch)
	if err != nil {
		add("ruleset", "unknown", "cannot read branch rules: %v", err)
		return "advisory"
	}
	has := map[string]bool{}
	ok := true
	rulesetIDs := map[int64]bool{}
	for _, rl := range rules {
		has[rl.Type] = true
		rulesetIDs[rl.RulesetID] = true
		switch rl.Type {
		case "pull_request":
			var p prRuleParams
			_ = json.Unmarshal(rl.Parameters, &p)
			check := func(cond bool, what string) {
				if cond {
					add("ruleset", "ok", "%s", what)
				} else {
					add("ruleset", "fail", "%s is not enabled", what)
					ok = false
				}
			}
			check(p.RequiredApprovingReviewCount >= 1, "at least one approving review")
			check(p.DismissStaleReviewsOnPush, "dismiss stale approvals on push")
			check(p.RequireLastPushApproval, "approval of the most recent push")
			check(p.RequireCodeOwnerReview, "code owner review")
			check(p.RequiredReviewThreadResolution, "conversation resolution")
		case "required_status_checks":
			var p statusRuleParams
			_ = json.Unmarshal(rl.Parameters, &p)
			found := false
			for _, sc := range p.RequiredStatusChecks {
				if sc.Context == StatusContext {
					found = true
					if sc.IntegrationID == nil || *sc.IntegrationID != GitHubActionsAppID {
						add("ruleset", "fail", "%s is required but not pinned to the GitHub Actions source (integration %d); any write-access token could set it", StatusContext, GitHubActionsAppID)
						ok = false
					} else {
						add("ruleset", "ok", "%s required from GitHub Actions", StatusContext)
					}
				}
			}
			if !found {
				add("ruleset", "fail", "%s is not a required status check", StatusContext)
				ok = false
			}
		}
	}
	for _, t := range []string{"pull_request", "required_status_checks", "non_fast_forward", "deletion"} {
		if !has[t] {
			add("ruleset", "fail", "default branch has no %q rule", t)
			ok = false
		}
	}
	if repo.Permissions.Admin {
		for id := range rulesetIDs {
			rs, err := c.GetRuleset(ctx, owner, name, id)
			if err != nil {
				continue
			}
			for _, b := range rs.BypassActors {
				st := "warn"
				if b.BypassMode == "always" {
					st = "fail"
					ok = false
				}
				add("bypass", st, "ruleset %q allows %s bypass by %s; projects with unrestricted bypass MUST NOT claim strict enforcement", rs.Name, b.BypassMode, b.ActorType)
			}
		}
	} else {
		add("bypass", "unknown", "bypass actors are only visible to administrators")
	}

	if wp, err := c.GetWorkflowPermissions(ctx, owner, name); err == nil {
		if wp.DefaultWorkflowPermissions != "read" {
			add("actions", "fail", "default GITHUB_TOKEN permissions are %q; set them to read-only", wp.DefaultWorkflowPermissions)
			ok = false
		} else {
			add("actions", "ok", "default GITHUB_TOKEN permissions are read-only")
		}
		if wp.CanApprovePullRequestReviews {
			add("actions", "fail", "GitHub Actions can approve pull requests; disable this so automation cannot satisfy reviews")
			ok = false
		} else {
			add("actions", "ok", "GitHub Actions cannot approve pull requests")
		}
	} else {
		add("actions", "unknown", "cannot read workflow permissions: %v", err)
	}
	var fork struct {
		ApprovalPolicy string `json:"approval_policy"`
	}
	if err := c.GetJSON(ctx, fmt.Sprintf("/repos/%s/%s/actions/permissions/fork-pr-contributor-approval", owner, name), &fork); err == nil {
		if fork.ApprovalPolicy == "all_external_contributors" {
			add("actions", "ok", "fork PR workflows require approval for all external contributors")
		} else {
			add("actions", "warn", "fork PR workflow approval policy is %q; 'all_external_contributors' is recommended", fork.ApprovalPolicy)
		}
	} else {
		add("actions", "unknown", "cannot read fork PR approval policy: %v", err)
	}
	if sa := repo.SecurityAndAnalysis; sa != nil {
		for _, k := range []string{"secret_scanning", "secret_scanning_push_protection"} {
			if s, present := sa[k]; present {
				st := "ok"
				if s.Status != "enabled" {
					st = "warn"
				}
				add("security", st, "%s: %s", k, s.Status)
			}
		}
	}
	checkVulnerabilityReporting(ctx, c, owner, name, repo.Visibility, add)
	verified := checkGateEventPolicy(ctx, c, owner, name, repo.Visibility, time.Now(), add)
	if !verified {
		ok = false
	}

	switch {
	case ok && gate:
		return "enforced"
	case has["pull_request"] || has["required_status_checks"]:
		return "partial"
	}
	return "advisory"
}
