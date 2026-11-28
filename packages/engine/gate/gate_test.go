package gate

import (
	"strconv"
	"testing"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

const (
	head  = "1111111111111111111111111111111111111111"
	older = "2222222222222222222222222222222222222222"
)

var t0 = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func effective(t *testing.T, preset string) *policy.Effective {
	t.Helper()
	b, err := policy.LoadBuiltin()
	if err != nil {
		t.Fatal(err)
	}
	p := &types.Project{}
	p.Framework.Version = "0.1.0"
	p.Governance.Preset = preset
	p.Governance.Maintainers = []string{"maint"}
	p.Governance.SecurityReviewers = []string{"sec"}
	p.Governance.Reviewers = []string{"rev"}
	p.Governance.AutomatedReviewers = []string{"review-bot[bot]"}
	e, err := policy.Resolve(b, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func passing(names ...string) []CheckResult {
	var out []CheckResult
	for _, n := range names {
		out = append(out, CheckResult{Name: n, Kind: "check-run", Status: "completed", Conclusion: "success", HeadSHA: head})
	}
	return out
}

func approve(who, typ, commit string, at time.Duration) Review {
	return Review{Author: who, AuthorType: typ, Association: "COLLABORATOR", State: "APPROVED", CommitID: commit, SubmittedAt: t0.Add(at)}
}

// baseFacts is an eligible medium-risk PR under the baseline preset.
func baseFacts() Facts {
	return Facts{
		Repository: "o/r", Number: 7, Author: "contributor", HeadSHA: head,
		Files:         []policy.FileChange{{Path: "src/app.go"}},
		CommitAuthors: []string{"contributor"},
		LinkedIssues:  []int{42},
		Checks:        passing("configuration", "secrets", "go-test"),
		Reviews:       []Review{approve("maint", "User", head, time.Minute)},
		Now:           t0,
	}
}

var required = []string{"configuration", "go-test", "secrets"}

func eval(t *testing.T, f Facts) Decision {
	t.Helper()
	return Evaluate(Input{Policy: effective(t, "baseline"), RequiredChecks: required}, f)
}

func hasFinding(d Decision, code string) bool {
	for _, f := range d.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func expectBlocked(t *testing.T, d Decision, code string) {
	t.Helper()
	if d.Eligible {
		t.Fatalf("expected ineligible (%s), got eligible: %+v", code, d.Findings)
	}
	if !hasFinding(d, code) {
		t.Fatalf("expected finding %q, got %+v", code, d.Findings)
	}
}

func TestEligibleHappyPath(t *testing.T) {
	d := eval(t, baseFacts())
	if !d.Eligible {
		t.Fatalf("expected eligible: %+v", d.Findings)
	}
	if d.Risk != types.RiskMedium {
		t.Fatalf("risk = %s", d.Risk)
	}
}

func TestMissingMandatoryCheck(t *testing.T) {
	f := baseFacts()
	f.Checks = passing("configuration", "go-test")
	expectBlocked(t, eval(t, f), "check-missing")
}

func TestFailedScanner(t *testing.T) {
	f := baseFacts()
	f.Checks[1].Conclusion = "failure"
	expectBlocked(t, eval(t, f), "check-failed")
}

func TestSkippedAndCancelledChecksFail(t *testing.T) {
	for _, c := range []string{"skipped", "cancelled", "neutral", "timed_out", "action_required", "stale", "startup_failure", ""} {
		f := baseFacts()
		f.Checks[1].Conclusion = c
		expectBlocked(t, eval(t, f), "check-failed")
	}
}

func TestPendingCheck(t *testing.T) {
	f := baseFacts()
	f.Checks[1].Status = "in_progress"
	f.Checks[1].Conclusion = ""
	expectBlocked(t, eval(t, f), "check-pending")
}

func TestCheckOnOtherCommitIsMissing(t *testing.T) {
	f := baseFacts()
	f.Checks[1].HeadSHA = older
	expectBlocked(t, eval(t, f), "check-missing")
}

// A spoofed successful check with the same name cannot mask a real failure.
func TestDuplicateCheckNameCannotMaskFailure(t *testing.T) {
	f := baseFacts()
	f.Checks[1].Conclusion = "failure"
	f.Checks = append(f.Checks, CheckResult{Name: "secrets", Kind: "check-run", Status: "completed", Conclusion: "success", HeadSHA: head, App: "github-actions"})
	expectBlocked(t, eval(t, f), "check-failed")
}

// The gate's own name is never accepted as evidence for itself.
func TestGateCheckNotSelfSatisfying(t *testing.T) {
	f := baseFacts()
	d := Evaluate(Input{Policy: effective(t, "baseline"), RequiredChecks: []string{GateCheckName}}, f)
	expectBlocked(t, d, "no-required-checks")
}

func TestReusableWorkflowCheckNames(t *testing.T) {
	f := baseFacts()
	f.Checks = passing("oaf / configuration", "oaf / secrets", "ci / go-test")
	if d := eval(t, f); !d.Eligible {
		t.Fatalf("caller/job names should match: %+v", d.Findings)
	}
	f.Checks = passing("configuration-extra", "secrets", "go-test")
	expectBlocked(t, eval(t, f), "check-missing")
}

func TestMatrixChecksAllMustPass(t *testing.T) {
	f := baseFacts()
	f.Checks = passing("configuration", "secrets", "go-test (ubuntu-latest)", "go-test (windows-latest)")
	if d := eval(t, f); !d.Eligible {
		t.Fatalf("matrix legs should satisfy the check: %+v", d.Findings)
	}
	f.Checks[3].Conclusion = "failure"
	expectBlocked(t, eval(t, f), "check-failed")
}

func TestSelfApproval(t *testing.T) {
	f := baseFacts()
	f.Author = "maint"
	f.CommitAuthors = []string{"maint"}
	d := eval(t, f)
	expectBlocked(t, d, "approvals-insufficient")
	if !hasFinding(d, "self-approval-ignored") {
		t.Fatal("expected self-approval-ignored")
	}
}

func TestCoauthorApprovalDoesNotCount(t *testing.T) {
	f := baseFacts()
	f.CommitAuthors = []string{"contributor", "maint"}
	expectBlocked(t, eval(t, f), "approvals-insufficient")
}

func TestUnauthorisedReviewer(t *testing.T) {
	f := baseFacts()
	f.Reviews = []Review{{Author: "drive-by", AuthorType: "User", Association: "NONE", State: "APPROVED", CommitID: head, SubmittedAt: t0}}
	d := eval(t, f)
	expectBlocked(t, d, "approvals-insufficient")
	if !hasFinding(d, "unauthorised-approval") {
		t.Fatal("expected unauthorised-approval finding")
	}
}

func TestStaleApproval(t *testing.T) {
	f := baseFacts()
	f.Reviews = []Review{approve("maint", "User", older, 0)}
	d := eval(t, f)
	expectBlocked(t, d, "approvals-insufficient")
	if !hasFinding(d, "stale-approval") {
		t.Fatal("expected stale-approval finding")
	}
}

func TestChangesRequestedBlocksUntilSuperseded(t *testing.T) {
	f := baseFacts()
	f.Reviews = append(f.Reviews, Review{Author: "rev", AuthorType: "User", State: "CHANGES_REQUESTED", CommitID: older, SubmittedAt: t0})
	expectBlocked(t, eval(t, f), "changes-requested")
	// The same reviewer later approves the head: no longer blocking.
	f.Reviews = append(f.Reviews, approve("rev", "User", head, 2*time.Minute))
	if d := eval(t, f); !d.Eligible {
		t.Fatalf("expected eligible after re-approval: %+v", d.Findings)
	}
}

func TestDismissedApprovalDoesNotCount(t *testing.T) {
	f := baseFacts()
	f.Reviews = append(f.Reviews, Review{Author: "maint", AuthorType: "User", State: "DISMISSED", CommitID: head, SubmittedAt: t0.Add(time.Hour)})
	expectBlocked(t, eval(t, f), "approvals-insufficient")
}

func TestBotApprovalOnlyForPermittedRisk(t *testing.T) {
	// Low risk (docs) allows a listed automated reviewer.
	f := baseFacts()
	f.Files = []policy.FileChange{{Path: "docs/guide.md"}}
	f.Reviews = []Review{approve("review-bot[bot]", "Bot", head, 0)}
	if d := eval(t, f); !d.Eligible {
		t.Fatalf("low risk should accept listed automated reviewer: %+v", d.Findings)
	}
	// Medium risk requires a human.
	f.Files = []policy.FileChange{{Path: "src/app.go"}}
	expectBlocked(t, eval(t, f), "human-approvals-insufficient")
	// An unlisted bot never counts, even at low risk.
	f.Files = []policy.FileChange{{Path: "docs/guide.md"}}
	f.Reviews = []Review{approve("random-bot[bot]", "Bot", head, 0)}
	expectBlocked(t, eval(t, f), "approvals-insufficient")
}

func TestModifiedGovernanceFilesRequireMaintainer(t *testing.T) {
	f := baseFacts()
	f.Files = []policy.FileChange{{Path: ".github/workflows/ci.yml"}}
	f.Reviews = []Review{approve("rev", "User", head, 0)}
	d := eval(t, f)
	if d.Risk != types.RiskCritical {
		t.Fatalf("risk = %s", d.Risk)
	}
	expectBlocked(t, d, "maintainer-approval-missing")
}

func TestStandardPresetHighRiskNeedsSecurity(t *testing.T) {
	f := baseFacts()
	f.Files = []policy.FileChange{{Path: "src/auth/login.go"}}
	f.Reviews = []Review{approve("maint", "User", head, 0), approve("rev", "User", head, time.Second)}
	d := Evaluate(Input{Policy: effective(t, "standard"), RequiredChecks: required}, f)
	expectBlocked(t, d, "security-approval-missing")
	f.Reviews = append(f.Reviews, approve("sec", "User", head, 2*time.Second))
	d = Evaluate(Input{Policy: effective(t, "standard"), RequiredChecks: required}, f)
	if !d.Eligible {
		t.Fatalf("expected eligible: %+v", d.Findings)
	}
}

func TestLinkedIssueRequired(t *testing.T) {
	f := baseFacts()
	f.LinkedIssues = nil
	expectBlocked(t, eval(t, f), "linked-issue-missing")
}

func TestDraftBlocked(t *testing.T) {
	f := baseFacts()
	f.Draft = true
	expectBlocked(t, eval(t, f), "draft")
}

func TestInvalidHeadSHA(t *testing.T) {
	f := baseFacts()
	f.HeadSHA = "main"
	expectBlocked(t, eval(t, f), "head-sha-invalid")
}

func TestNilPolicyFailsClosed(t *testing.T) {
	d := Evaluate(Input{}, baseFacts())
	expectBlocked(t, d, "policy-missing")
}

func evidenceBody(sha, risk string, workItem int) string {
	return "Summary\n\n```oaf-evidence\nschemaVersion: \"0.1.0\"\nworkItem: " +
		strconv.Itoa(workItem) + "\nheadSha: \"" + sha + "\"\nchange:\n  summary: test\n  claimedRisk: " + risk + "\n```\n"
}

func TestFabricatedEvidence(t *testing.T) {
	t.Run("stale sha", func(t *testing.T) {
		f := baseFacts()
		f.Body = evidenceBody(older, "medium", 42)
		expectBlocked(t, eval(t, f), "evidence-stale")
	})
	t.Run("unknown fields such as approved:true", func(t *testing.T) {
		f := baseFacts()
		f.Body = "```oaf-evidence\nschemaVersion: \"0.1.0\"\nworkItem: 42\nheadSha: \"" + head + "\"\napproved: true\nchange:\n  summary: x\n  claimedRisk: low\n```"
		expectBlocked(t, eval(t, f), "evidence-invalid")
	})
	t.Run("multiple blocks", func(t *testing.T) {
		f := baseFacts()
		f.Body = evidenceBody(head, "medium", 42) + evidenceBody(head, "low", 42)
		expectBlocked(t, eval(t, f), "evidence-invalid")
	})
	t.Run("unlinked work item", func(t *testing.T) {
		f := baseFacts()
		f.Body = evidenceBody(head, "medium", 41)
		expectBlocked(t, eval(t, f), "evidence-work-item")
	})
	t.Run("claimed low risk does not downgrade", func(t *testing.T) {
		f := baseFacts()
		f.Files = []policy.FileChange{{Path: ".github/workflows/ci.yml"}}
		f.Body = evidenceBody(head, "low", 42)
		d := eval(t, f)
		if d.Risk != types.RiskCritical || !hasFinding(d, "claimed-risk-ignored") {
			t.Fatalf("risk = %s findings=%+v", d.Risk, d.Findings)
		}
	})
	t.Run("valid evidence accepted", func(t *testing.T) {
		f := baseFacts()
		f.Body = evidenceBody(head, "medium", 42)
		if d := eval(t, f); !d.Eligible {
			t.Fatalf("expected eligible: %+v", d.Findings)
		}
	})
}

func exception(id, check, approver, expires string, paths ...string) types.Exception {
	var e types.Exception
	e.Metadata.ID = id
	e.Finding.Check = check
	e.Scope.Paths = paths
	e.Owner = "contributor"
	e.Approver = approver
	e.Expires = expires
	return e
}

func TestExceptions(t *testing.T) {
	failing := func() Facts {
		f := baseFacts()
		f.Files = []policy.FileChange{{Path: "legacy/parser.go"}}
		f.Checks[1].Conclusion = "failure"
		return f
	}
	t.Run("valid exception waives", func(t *testing.T) {
		f := failing()
		f.Exceptions = []types.Exception{exception("e1", "secrets", "maint", "2026-11-01", "legacy/**")}
		if d := eval(t, f); !d.Eligible {
			t.Fatalf("expected waiver (valid through end of expiry day): %+v", d.Findings)
		}
	})
	t.Run("expired", func(t *testing.T) {
		f := failing()
		f.Exceptions = []types.Exception{exception("e1", "secrets", "maint", "2026-10-31", "legacy/**")}
		expectBlocked(t, eval(t, f), "check-failed")
	})
	t.Run("self-approved", func(t *testing.T) {
		f := failing()
		f.Exceptions = []types.Exception{exception("e1", "secrets", "contributor", "2027-01-01", "legacy/**")}
		expectBlocked(t, eval(t, f), "check-failed")
	})
	t.Run("unauthorised approver", func(t *testing.T) {
		f := failing()
		f.Exceptions = []types.Exception{exception("e1", "secrets", "rev", "2027-01-01", "legacy/**")}
		expectBlocked(t, eval(t, f), "check-failed")
	})
	t.Run("out of scope", func(t *testing.T) {
		f := failing()
		f.Files = append(f.Files, policy.FileChange{Path: "src/other.go"})
		f.Exceptions = []types.Exception{exception("e1", "secrets", "maint", "2027-01-01", "legacy/**")}
		expectBlocked(t, eval(t, f), "check-failed")
	})
	t.Run("missing check is never waived", func(t *testing.T) {
		f := failing()
		f.Checks = passing("configuration", "go-test")
		f.Exceptions = []types.Exception{exception("e1", "secrets", "maint", "2027-01-01", "legacy/**")}
		expectBlocked(t, eval(t, f), "check-missing")
	})
}

func TestIncompleteFactsBlock(t *testing.T) {
	f := baseFacts()
	f.FactsIncomplete = true
	expectBlocked(t, eval(t, f), "facts-incomplete")
	f = baseFacts()
	f.CommitsTruncated = true
	expectBlocked(t, eval(t, f), "commits-incomplete")
}
