// Package work implements work discovery: eligibility filtering and
// deterministic ranking of issues and pull requests (spec/04-work.md).
//
// Labels use the managed "namespace:value" form, for example "status:ready".
// Labels are projections of trusted state, not credentials: discovery uses
// them to filter, but nothing here grants permission to do anything.
package work

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Tiers in ranking order (lower is more urgent).
const (
	TierCritical    = 0 // critical security work and a broken default branch
	TierRemediation = 1 // the requester's own PRs that need fixes
	TierReview      = 2 // other contributors' PRs awaiting review
	TierBug         = 3
	TierFeature     = 4
	TierOther       = 5 // debt, docs, investigations, unlabelled
)

// TierName returns a stable name for a tier.
func TierName(t int) string {
	return [...]string{"critical", "remediation", "review", "bug", "feature", "other"}[t]
}

// Issue is the discovery view of a GitHub issue.
type Issue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Labels    []string  `json:"labels"`
	Assignees []string  `json:"assignees"`
	CreatedAt time.Time `json:"createdAt"`
	BlockedBy int       `json:"blockedBy"` // open blocking issues
}

// Pull is the discovery view of a pull request.
type Pull struct {
	Number           int       `json:"number"`
	Title            string    `json:"title"`
	URL              string    `json:"url"`
	Author           string    `json:"author"`
	Draft            bool      `json:"draft"`
	Labels           []string  `json:"labels"`
	CreatedAt        time.Time `json:"createdAt"`
	ChecksFailing    bool      `json:"checksFailing"`
	ChangesRequested bool      `json:"changesRequested"`
	ApprovedAtHead   bool      `json:"approvedAtHead"`
	ReviewedByMe     bool      `json:"reviewedByMeAtHead"`
	CommitAuthors    []string  `json:"commitAuthors"`
}

// Item is a ranked unit of work.
type Item struct {
	Kind      string    `json:"kind"` // issue, review, remediation, default-branch
	Number    int       `json:"number,omitempty"`
	Title     string    `json:"title"`
	URL       string    `json:"url,omitempty"`
	Tier      int       `json:"tier"`
	TierName  string    `json:"tierName"`
	Priority  int       `json:"priority"`
	CreatedAt time.Time `json:"createdAt"`
	Reasons   []string  `json:"reasons,omitempty"`
}

// Exclusion records why an item was not eligible.
type Exclusion struct {
	Kind   string `json:"kind"`
	Number int    `json:"number"`
	Reason string `json:"reason"`
}

// Options control eligibility.
type Options struct {
	// Me is the requesting identity's login. Required for claim and
	// independence checks.
	Me string
	// IncludeRestricted includes agent:restricted items; set only when a
	// maintainer has explicitly authorised the requester.
	IncludeRestricted bool
	// Human marks the requester as a human contributor; agent:* labels
	// then do not apply.
	Human bool
}

// Result is the output of discovery.
type Result struct {
	Items    []Item      `json:"items"`
	Excluded []Exclusion `json:"excluded"`
}

func label(labels []string, ns string) (string, bool) {
	for _, l := range labels {
		l = strings.ToLower(strings.TrimSpace(l))
		if strings.HasPrefix(l, ns+":") {
			return strings.TrimPrefix(l, ns+":"), true
		}
	}
	return "", false
}

func priority(labels []string) int {
	if v, ok := label(labels, "priority"); ok && len(v) == 2 && v[0] == 'p' && v[1] >= '0' && v[1] <= '3' {
		return int(v[1] - '0')
	}
	return 4 // unprioritised sorts last
}

// Discover filters and ranks issues and pull requests. defaultBranchBroken
// adds a top-tier remediation item when the default branch has failing checks.
func Discover(issues []Issue, pulls []Pull, defaultBranchBroken []string, opt Options) Result {
	var res Result
	exclude := func(kind string, n int, format string, args ...any) {
		res.Excluded = append(res.Excluded, Exclusion{Kind: kind, Number: n, Reason: fmt.Sprintf(format, args...)})
	}

	if len(defaultBranchBroken) > 0 {
		sort.Strings(defaultBranchBroken)
		res.Items = append(res.Items, Item{Kind: "default-branch", Title: "Default branch has failing checks: " + strings.Join(defaultBranchBroken, ", "),
			Tier: TierCritical, TierName: TierName(TierCritical), Priority: 0})
	}

	for _, is := range issues {
		status, _ := label(is.Labels, "status")
		switch {
		case status != "ready":
			if status == "" {
				status = "unlabelled"
			}
			exclude("issue", is.Number, "status is %s, not ready", status)
			continue
		case is.BlockedBy > 0:
			exclude("issue", is.Number, "blocked by %d open issue(s)", is.BlockedBy)
			continue
		}
		if !opt.Human {
			switch a, _ := label(is.Labels, "agent"); a {
			case "denied":
				exclude("issue", is.Number, "agent:denied")
				continue
			case "restricted":
				if !opt.IncludeRestricted {
					exclude("issue", is.Number, "agent:restricted requires maintainer authorisation")
					continue
				}
			}
		}
		mine := false
		if len(is.Assignees) > 0 {
			for _, a := range is.Assignees {
				if opt.Me != "" && strings.EqualFold(a, opt.Me) {
					mine = true
				}
			}
			if !mine {
				exclude("issue", is.Number, "claimed by %s", strings.Join(is.Assignees, ", "))
				continue
			}
		}
		typ, _ := label(is.Labels, "type")
		pr := priority(is.Labels)
		tier := TierOther
		switch typ {
		case "security":
			tier = TierBug
			if pr <= 1 {
				tier = TierCritical
			}
		case "bug":
			tier = TierBug
		case "feature":
			tier = TierFeature
		}
		it := Item{Kind: "issue", Number: is.Number, Title: is.Title, URL: is.URL, Tier: tier, TierName: TierName(tier), Priority: pr, CreatedAt: is.CreatedAt}
		if mine {
			it.Reasons = append(it.Reasons, "already claimed by you")
		}
		res.Items = append(res.Items, it)
	}

	for _, p := range pulls {
		if p.Draft {
			exclude("pull", p.Number, "draft")
			continue
		}
		isMine := opt.Me != "" && strings.EqualFold(p.Author, opt.Me)
		if isMine {
			if p.ChecksFailing || p.ChangesRequested {
				var why []string
				if p.ChecksFailing {
					why = append(why, "checks failing")
				}
				if p.ChangesRequested {
					why = append(why, "changes requested")
				}
				res.Items = append(res.Items, Item{Kind: "remediation", Number: p.Number, Title: p.Title, URL: p.URL,
					Tier: TierRemediation, TierName: TierName(TierRemediation), Priority: priority(p.Labels), CreatedAt: p.CreatedAt, Reasons: why})
			} else {
				exclude("pull", p.Number, "your own pull request; nothing to remediate")
			}
			continue
		}
		coauthor := false
		for _, a := range p.CommitAuthors {
			if opt.Me != "" && strings.EqualFold(a, opt.Me) {
				coauthor = true
			}
		}
		switch {
		case coauthor:
			exclude("pull", p.Number, "you authored commits in this pull request; you cannot review it independently")
		case p.ReviewedByMe:
			exclude("pull", p.Number, "you already reviewed the current head")
		case p.ApprovedAtHead && !p.ChangesRequested:
			exclude("pull", p.Number, "already approved at head")
		default:
			res.Items = append(res.Items, Item{Kind: "review", Number: p.Number, Title: p.Title, URL: p.URL,
				Tier: TierReview, TierName: TierName(TierReview), Priority: priority(p.Labels), CreatedAt: p.CreatedAt})
		}
	}

	sort.SliceStable(res.Items, func(i, j int) bool {
		a, b := res.Items[i], res.Items[j]
		if a.Tier != b.Tier {
			return a.Tier < b.Tier
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.Number < b.Number
	})
	sort.SliceStable(res.Excluded, func(i, j int) bool { return res.Excluded[i].Number < res.Excluded[j].Number })
	return res
}
