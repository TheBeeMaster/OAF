package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/gate"
	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/packages/engine/workspace"
)

// StatusContext is the commit status published by the trusted gate.
const StatusContext = "oaf/merge-eligible"

func collectFacts(env *Env, dir, repoFlag string, n int, asJSON bool) (*gate.Facts, int) {
	repo, err := resolveRepo(dir, repoFlag)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return nil, ExitUsage
	}
	owner, name, err := gh.SplitRepo(repo)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return nil, ExitUsage
	}
	c, err := gh.NewFromEnv(true)
	if err != nil {
		return nil, reportErr(env, asJSON, err)
	}
	f, err := c.CollectFacts(context.Background(), owner, name, n)
	if err != nil {
		return nil, reportErr(env, asJSON, err)
	}
	return f, ExitOK
}

func waiting(d gate.Decision) bool {
	for _, f := range d.Findings {
		if f.Code == "check-pending" || f.Code == "check-missing" {
			return true
		}
	}
	return false
}

func summary(d gate.Decision) string {
	if d.Eligible {
		return fmt.Sprintf("eligible: %s risk, %d check(s), %d approval(s)", d.Risk, len(d.Checks), len(d.Approvals.Counted))
	}
	var blocks []string
	for _, f := range d.Findings {
		if f.Severity == gate.Block {
			blocks = append(blocks, f.Code)
		}
	}
	return fmt.Sprintf("not eligible (%s risk): %s", d.Risk, strings.Join(blocks, ", "))
}

func policyEvaluate(env *Env, args []string) int {
	fs := newFlags(env, "policy evaluate")
	dir := fs.String("dir", env.Dir, "TRUSTED checkout (default branch) providing policy and exceptions")
	repo := fs.String("repo", "", "owner/name (default: GITHUB_REPOSITORY or origin remote)")
	pr := fs.Int("pr", 0, "pull request number")
	allOpen := fs.Bool("all-open", false, "evaluate every open pull request")
	factsFile := fs.String("facts", "", "evaluate offline from a facts JSON file instead of the GitHub API")
	wait := fs.Duration("wait", 0, "keep re-evaluating while required checks are pending or missing, up to this long")
	poll := fs.Duration("poll", 30*time.Second, "poll interval when waiting")
	publish := fs.Bool("publish-status", false, "publish the "+StatusContext+" commit status on the head commit")
	targetURL := fs.String("target-url", "", "link for the published status (for example the workflow run)")
	recoveryOwner := fs.String("recovery-owner", "", "with --facts and invalid configuration: the user account owning the repository")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	w, loadErr := workspace.Load(*dir)
	if *factsFile != "" {
		if loadErr != nil {
			// Offline recovery evaluation (spec 02 §2.6); --recovery-owner names
			// the user account that owns the repository, if any.
			f, code := readFacts(env, *factsFile, *asJSON)
			if f == nil {
				return code
			}
			d, err := gate.EvaluateRecovery(*f, *recoveryOwner)
			if err != nil {
				reportErr(env, *asJSON, loadErr)
				return ExitRuntime
			}
			return printDecision(env, *asJSON, d)
		}
		in := gate.Input{Policy: w.Policy, RequiredChecks: w.RequiredIDs()}
		f, code := readFacts(env, *factsFile, *asJSON)
		if f == nil {
			return code
		}
		f.Exceptions = w.Exceptions
		return printDecision(env, *asJSON, gate.Evaluate(in, *f))
	}

	repoName, err := resolveRepo(*dir, *repo)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return ExitUsage
	}
	owner, name, err := gh.SplitRepo(repoName)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return ExitUsage
	}
	c, err := gh.NewFromEnv(true)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	ctx := context.Background()

	var numbers []int
	switch {
	case *allOpen:
		prs, err := c.ListOpenPulls(ctx, owner, name)
		if err != nil {
			return reportErr(env, *asJSON, err)
		}
		for _, p := range prs {
			numbers = append(numbers, p.Number)
		}
	case *pr > 0:
		numbers = []int{*pr}
	default:
		fmt.Fprintln(env.Stderr, "usage: af policy evaluate (--pr N | --all-open | --facts file)")
		return ExitUsage
	}

	// An invalid trusted configuration must not leave earlier results in
	// place: publish "error" on every target head, and exit as a runtime
	// failure so the workflow fails visibly (spec 02 §2.6).
	if loadErr != nil {
		reportErr(env, *asJSON, loadErr)
		// Only a user account owner can act as maintainer in recovery mode.
		ownerLogin := ""
		if repo, err := c.GetRepo(ctx, owner, name); err == nil && repo.Owner.Type == "User" {
			ownerLogin = repo.Owner.Login
		}
		for _, n := range numbers {
			f, err := c.CollectFacts(ctx, owner, name, n)
			if err != nil {
				fmt.Fprintln(env.Stderr, "af:", err)
				continue
			}
			state, desc := "error", "trusted configuration on the default branch is invalid"
			if d, err := gate.EvaluateRecovery(*f, ownerLogin); err == nil {
				state, desc = "failure", "recovery mode: "+summary(d)
				if d.Eligible {
					state = "success"
				}
				fmt.Fprintf(env.Stdout, "#%d %s\n", n, desc)
			}
			if *publish {
				if err := c.SetStatus(ctx, owner, name, f.HeadSHA, state, StatusContext, desc, *targetURL); err != nil {
					fmt.Fprintln(env.Stderr, "af: publish status:", err)
				}
			}
		}
		return ExitRuntime
	}
	in := gate.Input{Policy: w.Policy, RequiredChecks: w.RequiredIDs()}

	worst := ExitOK
	var decisions []gate.Decision
	for _, n := range numbers {
		d, code := evaluateOne(env, c, in, w, owner, name, n, *wait, *poll, *publish, *targetURL)
		if code == ExitRuntime {
			return code
		}
		if code > worst {
			worst = code
		}
		decisions = append(decisions, d)
		if !*asJSON {
			fmt.Fprintf(env.Stdout, "#%d %s\n", n, summary(d))
		}
	}
	if *asJSON {
		if len(decisions) == 1 {
			writeJSON(env.Stdout, decisions[0])
		} else {
			writeJSON(env.Stdout, decisions)
		}
	} else if len(decisions) == 1 {
		printDecisionText(env, decisions[0])
	}
	return worst
}

func evaluateOne(env *Env, c *gh.Client, in gate.Input, w *workspace.Workspace, owner, name string, n int,
	wait, poll time.Duration, publish bool, targetURL string) (gate.Decision, int) {
	ctx := context.Background()
	deadline := time.Now().Add(wait)
	var d gate.Decision
	published := ""
	for {
		f, err := c.CollectFacts(ctx, owner, name, n)
		if err != nil {
			fmt.Fprintln(env.Stderr, "af:", err)
			if publish && published != "" {
				// Fail closed: replace pending with error.
				_ = c.SetStatus(ctx, owner, name, published, "error", StatusContext, "evaluation failed: "+err.Error(), targetURL)
			}
			return d, ExitRuntime
		}
		f.Exceptions = w.Exceptions
		if publish && published != f.HeadSHA {
			if err := c.SetStatus(ctx, owner, name, f.HeadSHA, "pending", StatusContext, "evaluating merge eligibility", targetURL); err != nil {
				fmt.Fprintln(env.Stderr, "af: publish pending status:", err)
				return d, ExitRuntime
			}
			published = f.HeadSHA
		}
		d = gate.Evaluate(in, *f)
		if d.Eligible || !waiting(d) || time.Now().Add(poll).After(deadline) {
			break
		}
		time.Sleep(poll)
	}
	if publish {
		state := "failure"
		if d.Eligible {
			state = "success"
		}
		if err := c.SetStatus(ctx, owner, name, d.HeadSHA, state, StatusContext, summary(d), targetURL); err != nil {
			fmt.Fprintln(env.Stderr, "af: publish status:", err)
			return d, ExitRuntime
		}
	}
	if d.Eligible {
		return d, ExitOK
	}
	return d, ExitNegative
}

func printDecision(env *Env, asJSON bool, d gate.Decision) int {
	if asJSON {
		writeJSON(env.Stdout, d)
	} else {
		fmt.Fprintln(env.Stdout, summary(d))
		printDecisionText(env, d)
	}
	if d.Eligible {
		return ExitOK
	}
	return ExitNegative
}

func printDecisionText(env *Env, d gate.Decision) {
	fmt.Fprintf(env.Stdout, "head %s, risk %s\n", d.HeadSHA, d.Risk)
	for _, c := range d.Checks {
		fmt.Fprintf(env.Stdout, "  check %-18s %s %s\n", c.ID, c.State, c.Details)
	}
	a := d.Approvals
	fmt.Fprintf(env.Stdout, "  approvals: %d counted (need %d), %d human (need %d), maintainer %v, security %v\n",
		len(a.Counted), a.Required.MinApprovals, len(a.Human), a.Required.HumanApprovals, a.Required.MaintainerApproval, a.Required.SecurityApproval)
	for _, f := range d.Findings {
		fmt.Fprintf(env.Stdout, "  [%s] %s: %s\n", f.Severity, f.Code, f.Message)
	}
}

func cmdPR(env *Env, args []string) int {
	return subcommand(env, "pr", args, map[string]func(*Env, []string) int{
		"evidence": prEvidence,
		"validate": func(env *Env, args []string) int {
			// Local, advisory evaluation of a PR using the current checkout's policy.
			return policyEvaluate(env, args)
		},
	})
}

func prEvidence(env *Env, args []string) int {
	fs := newFlags(env, "pr evidence")
	dir := fs.String("dir", env.Dir, "repository root")
	item := fs.Int("work-item", 0, "linked issue number (required)")
	summaryFlag := fs.String("summary", "", "one-line change summary (required)")
	risk := fs.String("risk", "", "claimed risk: low, medium, high, critical (required)")
	runtime := fs.String("runtime", "", "agent runtime or 'human'")
	skillsFlag := fs.String("skills", "", "comma-separated skills used")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	if *item <= 0 || *summaryFlag == "" || *risk == "" {
		fmt.Fprintln(env.Stderr, "usage: af pr evidence --work-item N --summary TEXT --risk LEVEL")
		return ExitUsage
	}
	r, err := types.ParseRisk(*risk)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return ExitUsage
	}
	out, err := exec.Command("git", "-C", *dir, "rev-parse", "HEAD").Output() // #nosec G204 -- fixed git binary with an argument list, no shell; dir is the operator's --dir
	if err != nil {
		return reportErr(env, false, fmt.Errorf("git rev-parse HEAD: %w", err))
	}
	sha := strings.TrimSpace(string(out))
	fmt.Fprintln(env.Stdout, "```oaf-evidence")
	fmt.Fprintln(env.Stdout, `schemaVersion: "0.1.0"`)
	fmt.Fprintf(env.Stdout, "workItem: %d\n", *item)
	fmt.Fprintf(env.Stdout, "headSha: %q\n", sha)
	fmt.Fprintln(env.Stdout, "change:")
	fmt.Fprintf(env.Stdout, "  summary: %q\n", *summaryFlag)
	fmt.Fprintf(env.Stdout, "  claimedRisk: %s\n", r)
	if *runtime != "" || *skillsFlag != "" {
		fmt.Fprintln(env.Stdout, "contributor:")
		if *runtime != "" {
			fmt.Fprintf(env.Stdout, "  runtime: %q\n", *runtime)
		}
		if s := splitList(*skillsFlag); len(s) > 0 {
			fmt.Fprintf(env.Stdout, "  skills: [%s]\n", strings.Join(s, ", "))
		}
	}
	fmt.Fprintln(env.Stdout, "```")
	return ExitOK
}

func readFacts(env *Env, path string, asJSON bool) (*gate.Facts, int) {
	data, err := os.ReadFile(path) // #nosec G304 -- reads the facts file the operator names with --facts
	if err != nil {
		return nil, reportErr(env, asJSON, err)
	}
	var f gate.Facts
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, reportErr(env, asJSON, fmt.Errorf("facts: %w", err))
	}
	if f.Now.IsZero() {
		f.Now = time.Now().UTC()
	}
	return &f, ExitOK
}
