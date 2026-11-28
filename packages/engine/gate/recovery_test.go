package gate

import (
	"testing"
	"time"

	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

func repairFacts() Facts {
	f := baseFacts()
	f.Author = "contributor"
	f.Files = []policy.FileChange{{Path: ".agent-framework/project.yaml"}}
	f.Checks = passing("configuration", "secrets")
	f.Reviews = []Review{approve("owner", "User", head, time.Minute)}
	return f
}

func TestRecoveryEligibleWithOwnerApproval(t *testing.T) {
	d, err := EvaluateRecovery(repairFacts(), "owner")
	if err != nil {
		t.Fatal(err)
	}
	if !d.Eligible || d.Risk != types.RiskCritical || !hasFinding(d, "recovery-mode") {
		t.Fatalf("repair PR approved by the owner should be eligible at critical risk: %+v", d)
	}
}

func TestRecoveryRejectsNonRepairChanges(t *testing.T) {
	for name, files := range map[string][]policy.FileChange{
		"code alongside config": {{Path: ".agent-framework/project.yaml"}, {Path: "src/app.go"}},
		"rename out of scope":   {{Path: ".agent-framework/x.yaml", PreviousPath: ".github/workflows/ci.yml"}},
		"workflow only":         {{Path: ".github/workflows/ci.yml"}},
		"empty":                 nil,
	} {
		f := repairFacts()
		f.Files = files
		if _, err := EvaluateRecovery(f, "owner"); err != ErrNotRepair {
			t.Errorf("%s: expected ErrNotRepair, got %v", name, err)
		}
	}
	f := repairFacts()
	f.FilesTruncated = true
	if _, err := EvaluateRecovery(f, "owner"); err != ErrNotRepair {
		t.Errorf("truncated file list must not qualify: %v", err)
	}
}

func TestRecoveryStillFailsClosed(t *testing.T) {
	// Collaborator approval does not count: only the owner is a maintainer.
	f := repairFacts()
	f.Reviews = []Review{approve("helper", "User", head, 0)}
	d, _ := EvaluateRecovery(f, "owner")
	expectBlocked(t, d, "maintainer-approval-missing")

	// The repair must still pass the baseline checks, including configuration.
	f = repairFacts()
	f.Checks = passing("secrets")
	d, _ = EvaluateRecovery(f, "owner")
	expectBlocked(t, d, "check-missing")

	// The owner cannot self-approve their own repair.
	f = repairFacts()
	f.Author = "owner"
	f.CommitAuthors = []string{"owner"}
	d, _ = EvaluateRecovery(f, "owner")
	expectBlocked(t, d, "approvals-insufficient")

	// Organisation-owned: no maintainer identity is available.
	d, err := EvaluateRecovery(repairFacts(), "")
	if err != nil {
		t.Fatal(err)
	}
	expectBlocked(t, d, "maintainer-approval-missing")
}
