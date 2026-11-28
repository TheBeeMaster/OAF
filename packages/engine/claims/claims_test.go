package claims

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

const bot = "github-actions[bot]"

var cfg = Config{LeaseDuration: 2 * time.Hour, MaxTasksPerAgent: 1, AllowExternal: true}

func ready() Issue {
	return Issue{Number: 42, Open: true, Labels: []string{LabelReady, "type:bug"}}
}

func req(cmd, actor string) Request {
	c, ok := Parse("/" + cmd)
	if !ok {
		panic(cmd)
	}
	return Request{Command: c, Actor: actor, Permission: "read", Now: now}
}

func TestParse(t *testing.T) {
	cases := map[string]string{
		"/claim":                  "claim",
		"  /release  ":            "release",
		"\n\n/heartbeat 42-1":     "heartbeat",
		"/blocked waiting on #12": "blocked",
	}
	for in, want := range cases {
		c, ok := Parse(in)
		if !ok || c.Name != want {
			t.Errorf("Parse(%q) = %+v %v", in, c, ok)
		}
	}
	for _, in := range []string{"please /claim", "/claimx", "/claim; rm -rf /", "`/claim`", "/CLAIM", ""} {
		if c, ok := Parse(in); ok {
			t.Errorf("Parse(%q) should not match, got %+v", in, c)
		}
	}
	// Shell metacharacters are just argument text; they are never executed.
	if c, ok := Parse("/blocked $(curl evil)"); !ok || c.Args != "$(curl evil)" {
		t.Errorf("args must be preserved verbatim as data: %+v", c)
	}
}

func TestClaimAccepted(t *testing.T) {
	d := Decide(cfg, ready(), nil, req("claim", "alice"))
	if d.Disposition != "accepted" || d.Lease == nil || d.Lease.Owner != "alice" || d.Lease.Generation != 1 {
		t.Fatalf("%+v", d)
	}
	if !d.Lease.Expires.Equal(now.Add(2 * time.Hour)) {
		t.Fatalf("expiry %v", d.Lease.Expires)
	}
}

// Concurrent claims are serialised per issue; the second sees the first's lease.
func TestConcurrentClaimRejected(t *testing.T) {
	first := Decide(cfg, ready(), nil, req("claim", "alice"))
	is := ready()
	is.Assignees = []string{"alice"}
	is.Labels = []string{LabelClaimed}
	second := Decide(cfg, is, first.Lease, req("claim", "bob"))
	if second.Disposition != "rejected" || !strings.Contains(second.Reason, "alice") {
		t.Fatalf("%+v", second)
	}
}

func TestClaimIdempotentForOwner(t *testing.T) {
	first := Decide(cfg, ready(), nil, req("claim", "alice"))
	is := ready()
	is.Assignees = []string{"alice"}
	again := Decide(cfg, is, first.Lease, req("claim", "Alice"))
	if again.Disposition != "accepted" || again.Lease.ID != first.Lease.ID {
		t.Fatalf("retry must be idempotent: %+v", again)
	}
}

func TestExpiredLeaseAllowsNewClaimWithNewGeneration(t *testing.T) {
	old := &Lease{ID: "42-1", Issue: 42, Owner: "alice", Generation: 1, Expires: now.Add(-time.Minute), State: "active"}
	is := ready()
	is.Labels = []string{LabelClaimed}
	d := Decide(cfg, is, old, req("claim", "bob"))
	if d.Disposition != "accepted" || d.Lease.Generation != 2 || d.Lease.ID != "42-2" {
		t.Fatalf("%+v", d)
	}
}

func TestStaleOwnerCannotActOnSuccessor(t *testing.T) {
	successor := &Lease{ID: "42-2", Issue: 42, Owner: "bob", Generation: 2, Expires: now.Add(time.Hour), State: "active"}
	r := req("heartbeat", "alice")
	r.Command.Args = "42-1"
	if d := Decide(cfg, ready(), successor, r); d.Disposition != "rejected" {
		t.Fatalf("stale lease heartbeat must be rejected: %+v", d)
	}
	r = req("release", "alice")
	r.Command.Args = "42-1"
	if d := Decide(cfg, ready(), successor, r); d.Disposition != "rejected" {
		t.Fatalf("stale lease release must be rejected: %+v", d)
	}
	// Without a lease id, alice is simply not the owner.
	if d := Decide(cfg, ready(), successor, req("release", "alice")); d.Disposition != "rejected" {
		t.Fatalf("non-owner release must be rejected: %+v", d)
	}
}

func TestHeartbeatRenews(t *testing.T) {
	l := &Lease{ID: "42-1", Owner: "alice", Generation: 1, Expires: now.Add(10 * time.Minute), State: "active"}
	d := Decide(cfg, ready(), l, req("heartbeat", "alice"))
	if d.Disposition != "accepted" || !d.Lease.Expires.Equal(now.Add(2*time.Hour)) || d.Lease.ID != "42-1" {
		t.Fatalf("%+v", d)
	}
	expired := &Lease{ID: "42-1", Owner: "alice", Generation: 1, Expires: now.Add(-time.Second), State: "active"}
	if d := Decide(cfg, ready(), expired, req("heartbeat", "alice")); d.Disposition != "rejected" {
		t.Fatalf("expired lease cannot be renewed: %+v", d)
	}
}

func TestClaimEligibility(t *testing.T) {
	is := ready()
	is.Labels = []string{"status:proposed"}
	if d := Decide(cfg, is, nil, req("claim", "a")); d.Disposition != "rejected" {
		t.Fatal("proposed issues cannot be claimed")
	}
	is = ready()
	is.Labels = append(is.Labels, "agent:denied")
	if d := Decide(cfg, is, nil, req("claim", "a")); d.Disposition != "rejected" {
		t.Fatal("agent:denied rejects non-maintainers")
	}
	is = ready()
	is.Assignees = []string{"maintainer-picked"}
	if d := Decide(cfg, is, nil, req("claim", "a")); d.Disposition != "rejected" {
		t.Fatal("manually assigned issues cannot be claimed by others")
	}
	r := req("claim", "a")
	r.ActiveClaims = 1
	if d := Decide(cfg, ready(), nil, r); d.Disposition != "rejected" {
		t.Fatal("maxTasksPerAgent must be enforced")
	}
	closed := ready()
	closed.Open = false
	if d := Decide(cfg, closed, nil, req("claim", "a")); d.Disposition != "rejected" {
		t.Fatal("closed issues cannot be claimed")
	}
	noExt := cfg
	noExt.AllowExternal = false
	if d := Decide(noExt, ready(), nil, req("claim", "a")); d.Disposition != "rejected" {
		t.Fatal("external contributors rejected when not allowed")
	}
}

func TestMaintainerCanRelease(t *testing.T) {
	l := &Lease{ID: "42-1", Owner: "alice", Generation: 1, Expires: now.Add(time.Hour), State: "active"}
	r := req("release", "maint")
	r.Permission = "maintain"
	d := Decide(cfg, ready(), l, r)
	if d.Disposition != "accepted" || len(d.Unassign) != 1 || d.Unassign[0] != "alice" || d.Lease.State != "released" {
		t.Fatalf("%+v", d)
	}
}

func TestForgedMarkersIgnored(t *testing.T) {
	real := Lease{ID: "42-1", Owner: "alice", Generation: 1, Expires: now.Add(time.Hour), State: "active"}
	forged := Lease{ID: "42-9", Owner: "mallory", Generation: 9, Expires: now.Add(100 * time.Hour), State: "active"}
	comments := []Comment{
		{Author: bot, Body: "accepted\n" + Marker(real), CreatedAt: now},
		{Author: "mallory", Body: "lol\n" + Marker(forged), CreatedAt: now.Add(time.Minute)},
	}
	got := CurrentLease(comments, []string{bot})
	if got == nil || got.Owner != "alice" {
		t.Fatalf("forged marker must be ignored: %+v", got)
	}
}

func TestReconcile(t *testing.T) {
	expired := &Lease{ID: "42-1", Owner: "alice", Generation: 1, Expires: now.Add(-time.Minute), State: "active"}
	d := Reconcile(ready(), expired, now, false)
	if d.Disposition != "accepted" || len(d.Unassign) != 1 || d.AddLabels[0] != LabelReady {
		t.Fatalf("%+v", d)
	}
	d = Reconcile(ready(), expired, now, true)
	if d.Disposition != "accepted" || len(d.Unassign) != 0 || d.AddLabels[0] != LabelReview {
		t.Fatalf("expired claim with open PR must not be unassigned or closed: %+v", d)
	}
	live := &Lease{ID: "42-1", Owner: "alice", Expires: now.Add(time.Minute), State: "active"}
	if d := Reconcile(ready(), live, now, false); d.Disposition != "ignored" {
		t.Fatalf("%+v", d)
	}
}

func TestComplete(t *testing.T) {
	active := &Lease{ID: "42-1", Owner: "alice", Generation: 1, Expires: now.Add(time.Hour), State: "active"}
	closed := Issue{Number: 42, Open: false, StateReason: "completed", Labels: []string{LabelClaimed, "type:bug"}, Assignees: []string{"alice"}}

	d := Complete(closed, active, now)
	if d.Disposition != "accepted" || len(d.AddLabels) != 1 || d.AddLabels[0] != LabelDone ||
		len(d.RemoveLabels) != 1 || d.RemoveLabels[0] != LabelClaimed || d.Lease == nil || d.Lease.State != "released" {
		t.Fatalf("completed close: %+v", d)
	}
	if len(d.Unassign) != 0 {
		t.Fatal("completion keeps the assignee as the record of who did the work")
	}

	np := closed
	np.StateReason = "not_planned"
	np.Labels = []string{LabelReady}
	d = Complete(np, nil, now)
	if d.Disposition != "accepted" || len(d.AddLabels) != 0 || d.RemoveLabels[0] != LabelReady || d.Lease != nil {
		t.Fatalf("not planned close: %+v", d)
	}

	done := closed
	done.Labels = []string{LabelDone}
	if d := Complete(done, nil, now); d.Disposition != "ignored" {
		t.Fatalf("already completed must be idempotent: %+v", d)
	}
	open := closed
	open.Open = true
	if d := Complete(open, active, now); d.Disposition != "ignored" {
		t.Fatalf("open issues are not completed: %+v", d)
	}
}
