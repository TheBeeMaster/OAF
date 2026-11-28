// Package claims implements the GitHub-native work claim protocol
// (spec/04-work.md §4.5, docs/adr/0005-claims-on-github.md).
//
// A claim is coordination state, not authorisation. State lives in GitHub:
// the issue assignee plus a machine-readable lease marker in an
// acknowledgement comment written by the trusted automation identity. The
// handler is serialised per issue by the caller (an Actions concurrency
// group). This package makes the decision; it performs no I/O.
//
// Guarantees and non-guarantees are documented in the ADR. In particular,
// GitHub Actions concurrency groups may cancel queued runs, so a /claim can
// be dropped; claimants MUST wait for an acknowledgement and retry.
package claims

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Command names.
const (
	CmdClaim     = "claim"
	CmdRelease   = "release"
	CmdHeartbeat = "heartbeat"
	CmdBlocked   = "blocked"
	CmdRecheck   = "recheck"
	CmdHelp      = "help"
)

// Managed labels.
const (
	LabelReady   = "status:ready"
	LabelClaimed = "status:claimed"
	LabelBlocked = "status:blocked"
	LabelReview  = "status:review"
	LabelDone    = "status:completed"
)

// activeStatusLabels are cleared when work finishes.
var activeStatusLabels = []string{"status:proposed", LabelReady, LabelClaimed, "status:in-progress", LabelBlocked, LabelReview}

var cmdRE = regexp.MustCompile(`^/(claim|release|heartbeat|blocked|recheck|help)(?:[ \t]+([^\r\n]*))?$`)

// Command is a parsed slash command. Args is untrusted free text.
type Command struct {
	Name string
	Args string
}

// Parse extracts a command from the first non-empty line of a comment.
// Commands are data: nothing in Args is ever executed.
func Parse(body string) (Command, bool) {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := cmdRE.FindStringSubmatch(line)
		if m == nil {
			return Command{}, false
		}
		args := strings.TrimSpace(m[2])
		if len(args) > 200 {
			args = args[:200]
		}
		return Command{Name: m[1], Args: args}, true
	}
	return Command{}, false
}

// Lease is the recorded state of a claim.
type Lease struct {
	ID         string    `json:"id"`
	Issue      int       `json:"issue"`
	Owner      string    `json:"owner"`
	Generation int       `json:"generation"`
	Started    time.Time `json:"started"`
	Expires    time.Time `json:"expires"`
	State      string    `json:"state"` // active, released, expired
}

// Active reports whether the lease is active at now.
func (l *Lease) Active(now time.Time) bool {
	return l != nil && l.State == "active" && now.Before(l.Expires)
}

const markerPrefix = "<!-- oaf-lease "

var markerRE = regexp.MustCompile(`<!-- oaf-lease (\{[^\n]*\}) -->`)

// Marker renders a lease marker for an acknowledgement comment.
func Marker(l Lease) string {
	b, _ := json.Marshal(l)
	return markerPrefix + string(b) + " -->"
}

// Comment is the subset of an issue comment needed to recover lease state.
type Comment struct {
	Author    string
	Body      string
	CreatedAt time.Time
}

// CurrentLease returns the most recent lease marker written by one of the
// trusted automation identities. Markers in comments by anyone else are
// ignored: they are forgeable.
func CurrentLease(comments []Comment, trusted []string) *Lease {
	var cur *Lease
	var curAt time.Time
	for _, c := range comments {
		if !containsFold(trusted, c.Author) {
			continue
		}
		for _, m := range markerRE.FindAllStringSubmatch(c.Body, -1) {
			var l Lease
			if err := json.Unmarshal([]byte(m[1]), &l); err != nil {
				continue
			}
			if cur == nil || !c.CreatedAt.Before(curAt) {
				lc := l
				cur, curAt = &lc, c.CreatedAt
			}
		}
	}
	return cur
}

// Config is the project's allocation policy.
type Config struct {
	LeaseDuration    time.Duration
	MaxTasksPerAgent int
	AllowExternal    bool
}

// Issue is the current state of the target issue.
type Issue struct {
	Number int
	Open   bool
	// StateReason is GitHub's close reason: "completed", "not_planned",
	// "duplicate" or empty.
	StateReason string
	IsPull      bool
	Labels      []string
	Assignees   []string
}

// Request is an authenticated command invocation.
type Request struct {
	Command Command
	Actor   string
	// Permission is the actor's repository permission as reported by GitHub
	// (admin, maintain, write, triage, read, none).
	Permission string
	// ActiveClaims is the number of other open issues the actor currently holds.
	ActiveClaims int
	Now          time.Time
}

// Decision is what the handler should do.
type Decision struct {
	Disposition  string   `json:"disposition"` // accepted, rejected, ignored
	Reason       string   `json:"reason"`
	Assign       []string `json:"assign,omitempty"`
	Unassign     []string `json:"unassign,omitempty"`
	AddLabels    []string `json:"addLabels,omitempty"`
	RemoveLabels []string `json:"removeLabels,omitempty"`
	Lease        *Lease   `json:"lease,omitempty"`
}

func reject(format string, args ...any) Decision {
	return Decision{Disposition: "rejected", Reason: fmt.Sprintf(format, args...)}
}

func isMaintainer(perm string) bool {
	switch perm {
	case "admin", "maintain", "write":
		return true
	}
	return false
}

// Decide computes the outcome of a claim-protocol command.
func Decide(cfg Config, is Issue, cur *Lease, req Request) Decision {
	now := req.Now
	if cfg.LeaseDuration <= 0 {
		cfg.LeaseDuration = 2 * time.Hour
	}
	if cfg.MaxTasksPerAgent <= 0 {
		cfg.MaxTasksPerAgent = 1
	}
	active := cur.Active(now)
	ownsActive := active && strings.EqualFold(cur.Owner, req.Actor)
	leaseArg := strings.Fields(req.Command.Args)

	// A command naming a lease ID must match the current lease, which
	// prevents a stale session acting on its successor's claim.
	if len(leaseArg) > 0 && (req.Command.Name == CmdHeartbeat || req.Command.Name == CmdRelease) {
		if cur == nil || leaseArg[0] != cur.ID {
			return reject("lease %q is not the current lease", leaseArg[0])
		}
	}

	switch req.Command.Name {
	case CmdClaim:
		switch {
		case is.IsPull:
			return reject("claims apply to issues, not pull requests")
		case !is.Open:
			return reject("issue is closed")
		case ownsActive:
			l := *cur
			return Decision{Disposition: "accepted", Reason: "you already hold this claim (idempotent)", Lease: &l}
		case active:
			return reject("claimed by %s until %s", cur.Owner, cur.Expires.Format(time.RFC3339))
		}
		for _, a := range is.Assignees {
			if !strings.EqualFold(a, req.Actor) {
				return reject("assigned to %s", a)
			}
		}
		if !hasLabel(is.Labels, LabelReady) && !hasLabel(is.Labels, LabelClaimed) {
			return reject("issue is not %s", LabelReady)
		}
		if hasLabel(is.Labels, "agent:denied") && !isMaintainer(req.Permission) {
			return reject("issue is agent:denied")
		}
		if !cfg.AllowExternal && !isMaintainer(req.Permission) && req.Permission != "triage" {
			return reject("this project does not accept claims from external contributors")
		}
		if req.ActiveClaims >= cfg.MaxTasksPerAgent {
			return reject("you already hold %d active claim(s); the limit is %d", req.ActiveClaims, cfg.MaxTasksPerAgent)
		}
		gen := 1
		if cur != nil {
			gen = cur.Generation + 1
		}
		l := Lease{ID: fmt.Sprintf("%d-%d", is.Number, gen), Issue: is.Number, Owner: req.Actor, Generation: gen,
			Started: now.UTC(), Expires: now.UTC().Add(cfg.LeaseDuration), State: "active"}
		return Decision{Disposition: "accepted", Reason: "claim accepted", Assign: []string{req.Actor},
			AddLabels: []string{LabelClaimed}, RemoveLabels: []string{LabelReady}, Lease: &l}

	case CmdHeartbeat:
		if !ownsActive {
			return reject("you do not hold an active claim on this issue")
		}
		l := *cur
		l.Expires = now.UTC().Add(cfg.LeaseDuration)
		return Decision{Disposition: "accepted", Reason: "lease renewed", Lease: &l}

	case CmdRelease, CmdBlocked:
		owner := cur != nil && strings.EqualFold(cur.Owner, req.Actor) && cur.State == "active"
		if !owner && !isMaintainer(req.Permission) {
			return reject("only the claim owner or a maintainer can %s this issue", req.Command.Name)
		}
		d := Decision{Disposition: "accepted", RemoveLabels: []string{LabelClaimed}}
		if cur != nil && cur.State == "active" {
			l := *cur
			l.State = "released"
			l.Expires = now.UTC()
			d.Lease = &l
			d.Unassign = []string{cur.Owner}
		}
		if req.Command.Name == CmdBlocked {
			d.Reason = "marked blocked"
			d.AddLabels = []string{LabelBlocked}
		} else {
			d.Reason = "claim released"
			d.AddLabels = []string{LabelReady}
		}
		return d
	}
	return Decision{Disposition: "ignored", Reason: "not a claim command"}
}

// Reconcile decides what to do with an issue whose claim may have expired.
// An expired claim with an open linked PR moves to review; otherwise the
// issue returns to the ready pool. PRs are never closed automatically.
func Reconcile(is Issue, cur *Lease, now time.Time, hasOpenPR bool) Decision {
	if !is.Open || cur == nil || cur.State != "active" || now.Before(cur.Expires) {
		return Decision{Disposition: "ignored", Reason: "no expired lease"}
	}
	l := *cur
	l.State = "expired"
	if hasOpenPR {
		return Decision{Disposition: "accepted", Reason: "lease expired; linked pull request remains open for maintainers to decide",
			AddLabels: []string{LabelReview}, RemoveLabels: []string{LabelClaimed}, Lease: &l}
	}
	return Decision{Disposition: "accepted", Reason: "lease expired without a heartbeat; returned to the ready pool",
		Unassign: []string{cur.Owner}, AddLabels: []string{LabelReady}, RemoveLabels: []string{LabelClaimed}, Lease: &l}
}

func hasLabel(labels []string, l string) bool {
	for _, x := range labels {
		if strings.EqualFold(x, l) {
			return true
		}
	}
	return false
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// Complete decides the lifecycle transition for a closed issue. An issue
// closed as completed is labelled status:completed; any other close reason
// only clears the active status labels. An active lease is released either
// way. Open issues and issues with no active status are ignored.
func Complete(is Issue, cur *Lease, now time.Time) Decision {
	if is.Open {
		return Decision{Disposition: "ignored", Reason: "issue is open"}
	}
	var remove []string
	for _, l := range activeStatusLabels {
		if hasLabel(is.Labels, l) {
			remove = append(remove, l)
		}
	}
	leaseActive := cur != nil && cur.State == "active"
	completed := is.StateReason == "" || is.StateReason == "completed"
	if len(remove) == 0 && !leaseActive && (!completed || hasLabel(is.Labels, LabelDone)) {
		return Decision{Disposition: "ignored", Reason: "nothing to update"}
	}
	d := Decision{Disposition: "accepted", RemoveLabels: remove}
	if completed {
		d.Reason = "issue closed as completed"
		if !hasLabel(is.Labels, LabelDone) {
			d.AddLabels = []string{LabelDone}
		}
	} else {
		d.Reason = "issue closed as " + strings.ReplaceAll(is.StateReason, "_", " ")
	}
	if leaseActive {
		l := *cur
		l.State = "released"
		l.Expires = now.UTC()
		d.Lease = &l
	}
	return d
}
