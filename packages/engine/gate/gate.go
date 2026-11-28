// Package gate evaluates merge eligibility for a pull request.
//
// Evaluate is a pure function of trusted policy and facts collected from
// GitHub. It fails closed: anything missing, pending, skipped, cancelled,
// stale or unverifiable produces a blocking finding. Normative behaviour is
// specified in spec/07-merge-eligibility.md.
package gate

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/glob"
	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

// GateCheckName is the check this evaluator publishes. It is never itself
// treated as a required input.
const GateCheckName = "merge-eligible"

var shaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// CheckResult is a check run or commit status observed on a commit.
type CheckResult struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"` // "check-run" or "status"
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HeadSHA    string `json:"headSha"`
	App        string `json:"app,omitempty"`
}

// Review is a submitted pull request review.
type Review struct {
	Author      string    `json:"author"`
	AuthorType  string    `json:"authorType"` // "User" or "Bot"
	Association string    `json:"association"`
	State       string    `json:"state"` // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED
	CommitID    string    `json:"commitId"`
	SubmittedAt time.Time `json:"submittedAt"`
}

// Facts is everything the evaluator knows about a pull request.
type Facts struct {
	Repository          string              `json:"repository"`
	Number              int                 `json:"number"`
	Author              string              `json:"author"`
	HeadSHA             string              `json:"headSha"`
	BaseRef             string              `json:"baseRef"`
	Draft               bool                `json:"draft"`
	Files               []policy.FileChange `json:"files"`
	FilesTruncated      bool                `json:"filesTruncated"`
	CommitAuthors       []string            `json:"commitAuthors"`
	CommitsTruncated    bool                `json:"commitsTruncated"`
	UnattributedCommits int                 `json:"unattributedCommits"`
	FactsIncomplete     bool                `json:"factsIncomplete"`
	LinkedIssues        []int               `json:"linkedIssues"`
	Checks              []CheckResult       `json:"checks"`
	Reviews             []Review            `json:"reviews"`
	Body                string              `json:"body"`
	Exceptions          []types.Exception   `json:"exceptions,omitempty"`
	Now                 time.Time           `json:"now"`
}

// Severity of a finding.
type Severity string

// Finding severities.
const (
	Block Severity = "block"
	Info  Severity = "info"
)

// Finding is one reason contributing to the decision.
type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}

// CheckStatus summarises one required check.
type CheckStatus struct {
	ID      string `json:"id"`
	State   string `json:"state"` // success, missing, pending, failed, waived
	Details string `json:"details,omitempty"`
}

// ApprovalStatus summarises approvals against the requirement.
type ApprovalStatus struct {
	Required   policy.Approval `json:"required"`
	Counted    []string        `json:"counted"`
	Human      []string        `json:"human"`
	Maintainer []string        `json:"maintainer"`
	Security   []string        `json:"security"`
	Ignored    []string        `json:"ignored"`
}

// Decision is the evaluator's output.
type Decision struct {
	Eligible       bool                  `json:"eligible"`
	HeadSHA        string                `json:"headSha"`
	Risk           types.Risk            `json:"risk"`
	Classification policy.Classification `json:"classification"`
	Checks         []CheckStatus         `json:"checks"`
	Approvals      ApprovalStatus        `json:"approvals"`
	Findings       []Finding             `json:"findings"`
}

// Input bundles the trusted policy with the set of required check IDs.
type Input struct {
	Policy         *policy.Effective
	RequiredChecks []string
}

// Evaluate computes merge eligibility.
func Evaluate(in Input, f Facts) Decision {
	d := Decision{HeadSHA: f.HeadSHA}
	block := func(code, format string, args ...any) {
		d.Findings = append(d.Findings, Finding{Code: code, Severity: Block, Message: fmt.Sprintf(format, args...)})
	}
	info := func(code, format string, args ...any) {
		d.Findings = append(d.Findings, Finding{Code: code, Severity: Info, Message: fmt.Sprintf(format, args...)})
	}
	if in.Policy == nil {
		block("policy-missing", "no trusted policy available")
		return finish(d)
	}
	if !shaRE.MatchString(f.HeadSHA) {
		block("head-sha-invalid", "head SHA %q is not a full commit SHA", f.HeadSHA)
		return finish(d)
	}
	if f.Draft {
		block("draft", "pull request is a draft")
	}

	// Evidence (untrusted claim). Parse and verify; it can only raise risk.
	claimed := types.Risk(0)
	ev, evErr := ExtractEvidence(f.Body)
	switch {
	case evErr != nil:
		block("evidence-invalid", "evidence block is present but invalid: %v", evErr)
	case ev == nil:
		info("evidence-absent", "no structured evidence block supplied")
	default:
		if ev.HeadSHA != f.HeadSHA {
			block("evidence-stale", "evidence describes commit %s but the head is %s", short(ev.HeadSHA), short(f.HeadSHA))
		}
		if len(f.LinkedIssues) > 0 && !containsInt(f.LinkedIssues, ev.WorkItem) {
			block("evidence-work-item", "evidence work item #%d is not linked to this pull request", ev.WorkItem)
		}
		claimed = ev.Change.ClaimedRisk
		for _, lc := range ev.LocalChecks {
			if lc.Result == "failed" {
				info("evidence-local-failure", "contributor reported local check %q failed", lc.Name)
			}
		}
	}

	// Risk is classified by trusted policy; contributor claims can only raise it.
	d.Classification = policy.Classify(in.Policy, f.Files, f.FilesTruncated, claimed)
	d.Risk = d.Classification.Risk
	if claimed.Valid() && claimed < d.Risk {
		info("claimed-risk-ignored", "contributor claimed %s risk; trusted classification is %s", claimed, d.Risk)
	}

	// Independence can only be checked against a complete commit list.
	if f.CommitsTruncated {
		block("commits-incomplete", "commit list is incomplete; reviewer independence cannot be verified")
	}
	if f.FactsIncomplete {
		block("facts-incomplete", "review or check listings are incomplete; a blocking result could be hidden")
	}
	if f.UnattributedCommits > 0 {
		info("unattributed-commits", "%d commit(s) are not linked to a GitHub account; co-authorship checks cannot cover them", f.UnattributedCommits)
	}

	// Traceability.
	if in.Policy.RequireLinkedIssue && len(f.LinkedIssues) == 0 {
		block("linked-issue-missing", "no linked issue (use a closing keyword such as \"Closes #123\")")
	}

	// Required checks.
	exceptions := activeExceptions(in.Policy, f, &d)
	d.Checks = evaluateChecks(in.RequiredChecks, f, exceptions)
	for _, c := range d.Checks {
		switch c.State {
		case "success":
		case "waived":
			info("check-waived", "required check %q failed but is covered by exception %s", c.ID, c.Details)
		default:
			block("check-"+c.State, "required check %q is %s%s", c.ID, c.State, suffix(c.Details))
		}
	}
	if len(d.Checks) == 0 {
		// Includes the case where the only "required" check is this gate itself.
		block("no-required-checks", "policy resolved zero required checks; refusing to declare eligibility")
	}

	// Approvals.
	d.Approvals = evaluateApprovals(in.Policy, d.Risk, f, block, info)

	return finish(d)
}

func finish(d Decision) Decision {
	d.Eligible = true
	for _, fd := range d.Findings {
		if fd.Severity == Block {
			d.Eligible = false
		}
	}
	return d
}

// matchesCheck reports whether a published check name corresponds to a
// logical check ID. Reusable workflows publish "caller / job" names.
// Matrix jobs publish "job (variant)"; every variant must then pass.
func matchesCheck(name, id string) bool {
	if i := strings.LastIndex(name, " ("); i > 0 && strings.HasSuffix(name, ")") {
		name = name[:i]
	}
	return name == id || strings.HasSuffix(name, " / "+id)
}

func evaluateChecks(required []string, f Facts, exc map[string]string) []CheckStatus {
	var out []CheckStatus
	ids := append([]string{}, required...)
	sort.Strings(ids)
	for _, id := range ids {
		if id == GateCheckName {
			continue
		}
		var onHead, stale []CheckResult
		for _, c := range f.Checks {
			if !matchesCheck(c.Name, id) || matchesCheck(c.Name, GateCheckName) {
				continue
			}
			if c.HeadSHA == f.HeadSHA {
				onHead = append(onHead, c)
			} else {
				stale = append(stale, c)
			}
		}
		st := CheckStatus{ID: id}
		switch {
		case len(onHead) == 0 && len(stale) > 0:
			st.State, st.Details = "missing", "results exist only for other commits"
		case len(onHead) == 0:
			st.State = "missing"
		default:
			st.State = "success"
			// Every result with this name on the head must pass: a spoofed or
			// duplicate success cannot mask a real failure.
			for _, c := range onHead {
				if c.Status != "completed" {
					st.State, st.Details = "pending", c.Status
					break
				}
				if c.Conclusion != "success" {
					st.State, st.Details = "failed", "conclusion "+c.Conclusion
					break
				}
			}
		}
		if st.State == "failed" {
			if exID, ok := exc[id]; ok {
				st.State, st.Details = "waived", exID
			}
		}
		out = append(out, st)
	}
	return out
}

// activeExceptions returns check ID -> exception ID for exceptions that are
// unexpired, approved by an authorised identity other than the PR author,
// and whose scope covers every changed file.
func activeExceptions(e *policy.Effective, f Facts, d *Decision) map[string]string {
	out := map[string]string{}
	now := f.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, ex := range f.Exceptions {
		id := ex.Metadata.ID
		exp, err := time.Parse("2006-01-02", ex.Expires)
		if err != nil {
			d.Findings = append(d.Findings, Finding{Code: "exception-invalid", Severity: Info, Message: fmt.Sprintf("exception %s has an invalid expiry; ignored", id)})
			continue
		}
		// An exception is valid through the end of its expiry date (UTC).
		if !now.Before(exp.Add(24 * time.Hour)) {
			d.Findings = append(d.Findings, Finding{Code: "exception-expired", Severity: Info, Message: fmt.Sprintf("exception %s expired on %s; ignored", id, ex.Expires)})
			continue
		}
		if strings.EqualFold(ex.Approver, f.Author) || containsFold(f.CommitAuthors, ex.Approver) {
			d.Findings = append(d.Findings, Finding{Code: "exception-self-approved", Severity: Info, Message: fmt.Sprintf("exception %s was approved by a contributor to this change; ignored", id)})
			continue
		}
		if !containsFold(e.Maintainers, ex.Approver) && !containsFold(e.SecurityReviewers, ex.Approver) {
			d.Findings = append(d.Findings, Finding{Code: "exception-unauthorised", Severity: Info, Message: fmt.Sprintf("exception %s approver %s is not a maintainer or security reviewer; ignored", id, ex.Approver)})
			continue
		}
		covered := len(f.Files) > 0 && !f.FilesTruncated
		for _, fc := range f.Files {
			if !glob.MatchAny(ex.Scope.Paths, fc.Path) {
				covered = false
				break
			}
		}
		if !covered {
			continue
		}
		out[ex.Finding.Check] = id
	}
	return out
}

func evaluateApprovals(e *policy.Effective, risk types.Risk, f Facts, block, info func(string, string, ...any)) ApprovalStatus {
	req := e.Approvals[risk]
	st := ApprovalStatus{Required: req}

	// Latest decisive review per reviewer, in submission order.
	reviews := append([]Review{}, f.Reviews...)
	sort.SliceStable(reviews, func(i, j int) bool { return reviews[i].SubmittedAt.Before(reviews[j].SubmittedAt) })
	latest := map[string]Review{}
	var order []string
	for _, r := range reviews {
		key := strings.ToLower(r.Author)
		switch r.State {
		case "APPROVED", "CHANGES_REQUESTED", "DISMISSED":
			if _, ok := latest[key]; !ok {
				order = append(order, key)
			}
			latest[key] = r
		}
	}

	for _, key := range order {
		r := latest[key]
		switch {
		case r.State == "CHANGES_REQUESTED":
			block("changes-requested", "%s has requested changes", r.Author)
			continue
		case r.State != "APPROVED":
			continue
		}
		if strings.EqualFold(r.Author, f.Author) {
			st.Ignored = append(st.Ignored, r.Author+" (pull request author)")
			info("self-approval-ignored", "approval by the pull request author %s does not count", r.Author)
			continue
		}
		if containsFold(f.CommitAuthors, r.Author) {
			st.Ignored = append(st.Ignored, r.Author+" (commit author)")
			info("coauthor-approval-ignored", "approval by %s does not count: they authored commits in this pull request", r.Author)
			continue
		}
		if r.CommitID != f.HeadSHA {
			st.Ignored = append(st.Ignored, r.Author+" (stale)")
			info("stale-approval", "approval by %s targets %s, not the head %s", r.Author, short(r.CommitID), short(f.HeadSHA))
			continue
		}
		automated := strings.EqualFold(r.AuthorType, "Bot") || containsFold(e.AutomatedReviewers, r.Author)
		authorised := containsFold(e.Maintainers, r.Author) || containsFold(e.SecurityReviewers, r.Author) ||
			containsFold(e.Reviewers, r.Author) || containsFold(e.AutomatedReviewers, r.Author) ||
			(e.TrustCollaborators && !automated && isCollaborator(r.Association))
		if !authorised {
			st.Ignored = append(st.Ignored, r.Author+" (not authorised)")
			info("unauthorised-approval", "approval by %s does not count: not an authorised reviewer", r.Author)
			continue
		}
		if automated {
			if !req.AllowAutomatedReviewers || !containsFold(e.AutomatedReviewers, r.Author) {
				st.Ignored = append(st.Ignored, r.Author+" (automated reviewer not permitted at this risk)")
				info("automated-approval-ignored", "automated approval by %s does not count at %s risk", r.Author, risk)
				continue
			}
			st.Counted = append(st.Counted, r.Author)
			continue
		}
		st.Counted = append(st.Counted, r.Author)
		st.Human = append(st.Human, r.Author)
		if containsFold(e.Maintainers, r.Author) {
			st.Maintainer = append(st.Maintainer, r.Author)
		}
		if containsFold(e.SecurityReviewers, r.Author) {
			st.Security = append(st.Security, r.Author)
		}
	}

	if len(st.Counted) < req.MinApprovals {
		block("approvals-insufficient", "%s risk requires %d independent authorised approval(s) on the head commit; found %d", risk, req.MinApprovals, len(st.Counted))
	}
	if len(st.Human) < req.HumanApprovals {
		block("human-approvals-insufficient", "%s risk requires %d human approval(s); found %d", risk, req.HumanApprovals, len(st.Human))
	}
	if req.MaintainerApproval && len(st.Maintainer) == 0 {
		block("maintainer-approval-missing", "%s risk requires approval from a maintainer", risk)
	}
	if req.SecurityApproval && len(st.Security) == 0 {
		block("security-approval-missing", "%s risk requires approval from a security reviewer", risk)
	}
	return st
}

func isCollaborator(assoc string) bool {
	switch strings.ToUpper(assoc) {
	case "OWNER", "MEMBER", "COLLABORATOR":
		return true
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

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func suffix(s string) string {
	if s == "" {
		return ""
	}
	return " (" + s + ")"
}
