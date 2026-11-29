package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/claims"
	"github.com/TheBeeMaster/OAF/packages/engine/gate"
	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
	"github.com/TheBeeMaster/OAF/packages/engine/workspace"
)

// reconcilerActor labels actions taken by the scheduled reconciler. It is
// never rendered as an @mention.
const reconcilerActor = "oaf:reconciler" // not a valid GitHub login

// trustedAutomation returns the identities whose lease markers are honoured.
func trustedAutomation() []string {
	if v := os.Getenv("OAF_AUTOMATION_LOGIN"); v != "" {
		return splitList(v)
	}
	return []string{"github-actions[bot]"}
}

func claimsConfig(w *workspace.Workspace) claims.Config {
	cfg := claims.Config{LeaseDuration: 2 * time.Hour, MaxTasksPerAgent: 1, AllowExternal: true}
	a := w.Project.Work.Allocation
	if a.LeaseDurationSeconds > 0 {
		cfg.LeaseDuration = time.Duration(a.LeaseDurationSeconds) * time.Second
	}
	if a.MaxTasksPerAgent > 0 {
		cfg.MaxTasksPerAgent = a.MaxTasksPerAgent
	}
	if v := w.Project.Work.Contributors.AllowExternal; v != nil {
		cfg.AllowExternal = *v
	}
	return cfg
}

func toClaimComments(cs []gh.Comment) []claims.Comment {
	out := make([]claims.Comment, len(cs))
	for i, c := range cs {
		out[i] = claims.Comment{Author: c.User.Login, Body: c.Body, CreatedAt: c.CreatedAt}
	}
	return out
}

func cmdClaims(env *Env, args []string) int {
	return subcommand(env, "claims", args, map[string]func(*Env, []string) int{
		"handle":    claimsHandle,
		"reconcile": claimsReconcile,
	})
}

// issueCommentEvent is the subset of the issue_comment webhook payload used.
type issueCommentEvent struct {
	Action  string `json:"action"`
	Comment struct {
		Body string `json:"body"`
		User struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"user"`
	} `json:"comment"`
	Issue struct {
		Number      int       `json:"number"`
		PullRequest *struct{} `json:"pull_request"`
	} `json:"issue"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func claimsHandle(env *Env, args []string) int {
	fs := newFlags(env, "claims handle")
	dir := fs.String("dir", env.Dir, "TRUSTED checkout providing configuration")
	eventPath := fs.String("event", os.Getenv("GITHUB_EVENT_PATH"), "path to the issue_comment event payload")
	dry := fs.Bool("dry-run", false, "print the decision without changing GitHub")
	targetURL := fs.String("target-url", "", "link for published statuses")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	data, err := os.ReadFile(*eventPath) // #nosec G304 G703 -- the event payload path comes from the trusted workflow (GITHUB_EVENT_PATH) or the operator's flag
	if err != nil {
		return reportErr(env, false, err)
	}
	var ev issueCommentEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return reportErr(env, false, fmt.Errorf("event payload: %w", err))
	}
	if ev.Action != "created" {
		fmt.Fprintln(env.Stdout, "ignored: only newly created comments are processed")
		return ExitOK
	}
	cmd, ok := claims.Parse(ev.Comment.Body)
	if !ok {
		fmt.Fprintln(env.Stdout, "ignored: no command")
		return ExitOK
	}
	actor := ev.Comment.User.Login
	if strings.EqualFold(ev.Comment.User.Type, "Bot") && containsFold(trustedAutomation(), actor) {
		fmt.Fprintln(env.Stdout, "ignored: comment by the automation itself")
		return ExitOK
	}
	owner, name, err := gh.SplitRepo(ev.Repository.FullName)
	if err != nil {
		return reportErr(env, false, err)
	}
	w, err := workspace.Load(*dir)
	if err != nil {
		return reportErr(env, false, err)
	}
	c, err := gh.NewFromEnv(false)
	if err != nil {
		return reportErr(env, false, err)
	}
	ctx := context.Background()
	n := ev.Issue.Number

	if cmd.Name == claims.CmdHelp {
		return reply(env, c, owner, name, n, *dry, helpText)
	}
	if cmd.Name == claims.CmdRecheck {
		if ev.Issue.PullRequest == nil {
			return reply(env, c, owner, name, n, *dry, "`/recheck` applies to pull requests.")
		}
		if *dry {
			fmt.Fprintf(env.Stdout, "dry-run: would re-evaluate #%d\n", n)
			return ExitOK
		}
		d, code := evaluateOne(env, c, gate.Input{Policy: w.Policy, RequiredChecks: w.RequiredIDs()}, w, owner, name, n, 0, 0, true, *targetURL)
		if code == ExitRuntime {
			return code
		}
		fmt.Fprintf(env.Stdout, "#%d %s\n", n, summary(d))
		return ExitOK // the published status carries the result
	}

	is, err := c.GetIssue(ctx, owner, name, n)
	if err != nil {
		return reportErr(env, false, err)
	}
	comments, err := c.ListComments(ctx, owner, name, n)
	if err != nil {
		return reportErr(env, false, err)
	}
	cur := claims.CurrentLease(toClaimComments(comments), trustedAutomation())
	perm, err := c.Permission(ctx, owner, name, actor)
	if err != nil {
		return reportErr(env, false, err)
	}
	active := 0
	if cmd.Name == claims.CmdClaim {
		claimed, err := c.ListIssuesByLabel(ctx, owner, name, "open", claims.LabelClaimed)
		if err != nil {
			return reportErr(env, false, err)
		}
		for _, ci := range claimed {
			if ci.Number == n {
				continue
			}
			for _, a := range ci.AssigneeLogins() {
				if strings.EqualFold(a, actor) {
					active++
				}
			}
		}
	}
	now := time.Now().UTC()
	d := claims.Decide(claimsConfig(w), claims.Issue{Number: n, Open: is.State == "open", IsPull: is.PullRequest != nil,
		Labels: is.LabelNames(), Assignees: is.AssigneeLogins()}, cur,
		claims.Request{Command: cmd, Actor: actor, Permission: perm, ActiveClaims: active, Now: now})
	return apply(env, c, owner, name, n, actor, cmd.Name, d, *dry)
}

func apply(env *Env, c *gh.Client, owner, name string, n int, actor, cmdName string, d claims.Decision, dry bool) int {
	ctx := context.Background()
	if dry {
		writeJSON(env.Stdout, d)
		return ExitOK
	}
	if d.Disposition == "accepted" {
		for _, l := range d.RemoveLabels {
			if err := c.RemoveLabel(ctx, owner, name, n, l); err != nil {
				return reportErr(env, false, err)
			}
		}
		if len(d.AddLabels) > 0 {
			if err := c.AddLabels(ctx, owner, name, n, d.AddLabels...); err != nil {
				return reportErr(env, false, err)
			}
		}
		if len(d.Unassign) > 0 {
			if err := c.RemoveAssignees(ctx, owner, name, n, d.Unassign...); err != nil {
				return reportErr(env, false, err)
			}
		}
		if len(d.Assign) > 0 {
			got, err := c.AddAssignees(ctx, owner, name, n, d.Assign...)
			if err != nil {
				return reportErr(env, false, err)
			}
			if !containsFold(got, d.Assign[0]) {
				// GitHub silently drops assignees it cannot assign: undo and reject.
				_ = c.RemoveLabel(ctx, owner, name, n, "status:claimed")
				_ = c.AddLabels(ctx, owner, name, n, "status:ready")
				d = claims.Decision{Disposition: "rejected", Reason: "GitHub could not assign you to this issue; ask a maintainer to assign you"}
			}
		}
	}
	who := "@" + actor
	if actor == reconcilerActor {
		who = "the lease reconciler"
	}
	body := fmt.Sprintf("**OAF `/%s` by %s: %s.** %s", cmdName, who, d.Disposition, d.Reason)
	if d.Lease != nil && d.Disposition == "accepted" {
		if d.Lease.State == "active" {
			body += fmt.Sprintf("\n\nLease `%s` (generation %d) expires **%s**. Renew with `/heartbeat` and release with `/release`.",
				d.Lease.ID, d.Lease.Generation, d.Lease.Expires.Format(time.RFC3339))
		}
		body += "\n\n" + claims.Marker(*d.Lease)
	}
	body += "\n\n<sub>A claim coordinates work; it grants no repository permissions. See the contribution guide.</sub>"
	if err := c.CreateIssueComment(ctx, owner, name, n, body); err != nil {
		return reportErr(env, false, err)
	}
	fmt.Fprintf(env.Stdout, "#%d /%s by %s: %s (%s)\n", n, cmdName, actor, d.Disposition, d.Reason)
	return ExitOK
}

func reply(env *Env, c *gh.Client, owner, name string, n int, dry bool, body string) int {
	if dry {
		fmt.Fprintln(env.Stdout, body)
		return ExitOK
	}
	if err := c.CreateIssueComment(context.Background(), owner, name, n, body); err != nil {
		return reportErr(env, false, err)
	}
	return ExitOK
}

const helpText = "**OAF commands** (first line of a comment):\n\n" +
	"- `/claim` - claim this ready issue (wait for the acknowledgement)\n" +
	"- `/heartbeat [lease-id]` - renew your lease\n" +
	"- `/release [lease-id]` - release your claim\n" +
	"- `/blocked <reason>` - release and mark blocked\n" +
	"- `/recheck` - re-evaluate merge eligibility (pull requests)\n" +
	"- `/help` - this message"

func claimsReconcile(env *Env, args []string) int {
	fs := newFlags(env, "claims reconcile")
	dir := fs.String("dir", env.Dir, "TRUSTED checkout providing configuration")
	repo := fs.String("repo", "", "owner/name")
	dry := fs.Bool("dry-run", false, "print decisions without changing GitHub")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	if _, err := workspace.Load(*dir); err != nil {
		return reportErr(env, false, err)
	}
	r, err := resolveRepo(*dir, *repo)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return ExitUsage
	}
	owner, name, err := gh.SplitRepo(r)
	if err != nil {
		return reportErr(env, false, err)
	}
	c, err := gh.NewFromEnv(false)
	if err != nil {
		return reportErr(env, false, err)
	}
	ctx := context.Background()
	claimed, err := c.ListIssuesByLabel(ctx, owner, name, "open", claims.LabelClaimed)
	if err != nil {
		return reportErr(env, false, err)
	}
	if code := completeClosed(env, c, owner, name, *dry); code != ExitOK {
		return code
	}
	prs, err := c.ListOpenPulls(ctx, owner, name)
	if err != nil {
		return reportErr(env, false, err)
	}
	linked := map[int]bool{}
	for _, p := range prs {
		issues, err := c.LinkedIssues(ctx, owner, name, p.Number)
		if err != nil {
			return reportErr(env, false, err)
		}
		for _, i := range issues {
			linked[i] = true
		}
	}
	now := time.Now().UTC()
	for _, is := range claimed {
		comments, err := c.ListComments(ctx, owner, name, is.Number)
		if err != nil {
			return reportErr(env, false, err)
		}
		cur := claims.CurrentLease(toClaimComments(comments), trustedAutomation())
		d := claims.Reconcile(claims.Issue{Number: is.Number, Open: is.State == "open", Labels: is.LabelNames(), Assignees: is.AssigneeLogins()}, cur, now, linked[is.Number])
		if d.Disposition != "accepted" {
			continue
		}
		if code := apply(env, c, owner, name, is.Number, reconcilerActor, "reconcile", d, *dry); code != ExitOK {
			return code
		}
	}
	return ExitOK
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// completeClosed applies the lifecycle completion transition to closed
// issues that still carry an active status label (spec 04 §4.5).
func completeClosed(env *Env, c *gh.Client, owner, name string, dry bool) int {
	ctx := context.Background()
	seen := map[int]bool{}
	for _, lbl := range []string{claims.LabelClaimed, claims.LabelReview, "status:in-progress", claims.LabelReady, claims.LabelBlocked, "status:proposed"} {
		issues, err := c.ListIssuesByLabel(ctx, owner, name, "closed", lbl)
		if err != nil {
			return reportErr(env, false, err)
		}
		for _, is := range issues {
			if seen[is.Number] {
				continue
			}
			seen[is.Number] = true
			comments, err := c.ListComments(ctx, owner, name, is.Number)
			if err != nil {
				return reportErr(env, false, err)
			}
			cur := claims.CurrentLease(toClaimComments(comments), trustedAutomation())
			d := claims.Complete(claims.Issue{Number: is.Number, Open: is.State == "open", StateReason: is.StateReason,
				Labels: is.LabelNames(), Assignees: is.AssigneeLogins()}, cur, time.Now().UTC())
			if d.Disposition != "accepted" {
				continue
			}
			if code := apply(env, c, owner, name, is.Number, reconcilerActor, "complete", d, dry); code != ExitOK {
				return code
			}
		}
	}
	return ExitOK
}
