package work

import (
	"testing"
	"time"
)

var base = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func day(n int) time.Time { return base.Add(time.Duration(n) * 24 * time.Hour) }

func TestDiscoverRankingAndEligibility(t *testing.T) {
	issues := []Issue{
		{Number: 1, Title: "old feature", Labels: []string{"status:ready", "type:feature", "priority:p2"}, CreatedAt: day(1)},
		{Number: 2, Title: "p1 bug", Labels: []string{"status:ready", "type:bug", "priority:p1"}, CreatedAt: day(5)},
		{Number: 3, Title: "p0 bug", Labels: []string{"status:ready", "type:bug", "priority:p0"}, CreatedAt: day(9)},
		{Number: 4, Title: "proposed", Labels: []string{"status:proposed", "type:bug", "priority:p0"}},
		{Number: 5, Title: "claimed", Labels: []string{"status:ready", "type:bug"}, Assignees: []string{"other"}},
		{Number: 6, Title: "mine", Labels: []string{"status:ready", "type:feature", "priority:p2"}, Assignees: []string{"Me"}, CreatedAt: day(3)},
		{Number: 7, Title: "denied", Labels: []string{"status:ready", "agent:denied"}},
		{Number: 8, Title: "restricted", Labels: []string{"status:ready", "agent:restricted"}},
		{Number: 9, Title: "blocked", Labels: []string{"status:ready"}, BlockedBy: 1},
		{Number: 10, Title: "security p1", Labels: []string{"status:ready", "type:security", "priority:p1"}, CreatedAt: day(20)},
		{Number: 11, Title: "docs", Labels: []string{"status:ready", "type:docs", "priority:p0"}, CreatedAt: day(0)},
		{Number: 12, Title: "same feature newer", Labels: []string{"status:ready", "type:feature", "priority:p2"}, CreatedAt: day(2)},
	}
	pulls := []Pull{
		{Number: 20, Title: "my broken pr", Author: "me", ChecksFailing: true, CreatedAt: day(4)},
		{Number: 21, Title: "needs review", Author: "alice", CreatedAt: day(6)},
		{Number: 22, Title: "coauthored", Author: "bob", CommitAuthors: []string{"bob", "me"}},
		{Number: 23, Title: "draft", Author: "carol", Draft: true},
		{Number: 24, Title: "approved", Author: "dave", ApprovedAtHead: true},
		{Number: 25, Title: "my green pr", Author: "me"},
	}
	res := Discover(issues, pulls, []string{"ci / test"}, Options{Me: "me"})

	var got []int
	for _, it := range res.Items {
		got = append(got, it.Number)
	}
	// default-branch (0), security p1 (#10), remediation (#20), review (#21),
	// p0 bug (#3), p1 bug (#2), features p2 oldest first (#1, #12, #6), docs (#11)
	want := []int{0, 10, 20, 21, 3, 2, 1, 12, 6, 11}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	excluded := map[int]bool{}
	for _, e := range res.Excluded {
		excluded[e.Number] = true
	}
	for _, n := range []int{4, 5, 7, 8, 9, 22, 23, 24, 25} {
		if !excluded[n] {
			t.Errorf("#%d should be excluded", n)
		}
	}
}

func TestRestrictedAndHuman(t *testing.T) {
	issues := []Issue{{Number: 8, Labels: []string{"status:ready", "agent:restricted"}}, {Number: 7, Labels: []string{"status:ready", "agent:denied"}}}
	if r := Discover(issues, nil, nil, Options{Me: "me", IncludeRestricted: true}); len(r.Items) != 1 || r.Items[0].Number != 8 {
		t.Fatalf("restricted should be included when authorised: %+v", r.Items)
	}
	if r := Discover(issues, nil, nil, Options{Me: "me", Human: true}); len(r.Items) != 2 {
		t.Fatalf("agent labels do not apply to humans: %+v", r.Items)
	}
}
