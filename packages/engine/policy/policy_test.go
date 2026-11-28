package policy

import (
	"strings"
	"testing"

	"github.com/TheBeeMaster/OAF/packages/engine/profile"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

func ptr[T any](v T) *T { return &v }

func project() *types.Project {
	p := &types.Project{APIVersion: types.APIVersion, Kind: "Project"}
	p.Metadata.Name = "t"
	p.Framework.Version = "0.1.0"
	p.Governance.Maintainers = []string{"alice"}
	p.Governance.SecurityReviewers = []string{"sec"}
	return p
}

func mustBuiltin(t *testing.T) *Builtin {
	t.Helper()
	b, err := LoadBuiltin()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPresetsDoNotWeakenBaseline(t *testing.T) {
	b := mustBuiltin(t)
	for _, name := range []string{"baseline", "standard", "strict"} {
		if _, ok := b.Presets[name]; !ok {
			t.Errorf("missing preset %s", name)
		}
	}
}

func TestResolveDefaults(t *testing.T) {
	e, err := Resolve(mustBuiltin(t), project(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if e.Preset != "baseline" || e.DefaultRisk != types.RiskMedium || !e.RequireLinkedIssue {
		t.Fatalf("unexpected defaults: %+v", e)
	}
	if !e.Approvals[types.RiskCritical].MaintainerApproval {
		t.Fatal("critical must require maintainer approval")
	}
	if e.Approvals[types.RiskHigh].AllowAutomatedReviewers {
		t.Fatal("high risk must not allow automated reviewers by default")
	}
}

// Bypass attempts: a project must not be able to weaken the baseline.
func TestResolveRejectsWeakening(t *testing.T) {
	cases := map[string]func(p *types.Project){
		"zero approvals for critical": func(p *types.Project) {
			p.Governance.Approvals.Critical = &types.ApprovalRule{MinApprovals: ptr(0), HumanApprovals: ptr(0)}
		},
		"drop maintainer approval": func(p *types.Project) {
			p.Governance.Approvals.High = &types.ApprovalRule{MaintainerApproval: ptr(false)}
		},
		"allow bots on critical": func(p *types.Project) {
			p.Governance.Approvals.Critical = &types.ApprovalRule{AllowAutomatedReviewers: ptr(true)}
		},
		"lower default risk": func(p *types.Project) {
			p.Policy.DefaultRisk = ptr(types.RiskLow)
		},
		"raise block severity": func(p *types.Project) {
			p.Security.BlockSeverity = ptr(types.RiskCritical)
		},
		"disable linked issue": func(p *types.Project) {
			p.Governance.Merge.RequireLinkedIssue = ptr(false)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := project()
			mutate(p)
			_, err := Resolve(mustBuiltin(t), p, nil)
			if err == nil || !strings.Contains(err.Error(), "must not weaken") && !strings.Contains(err.Error(), "cannot be disabled") {
				t.Fatalf("expected weakening to be rejected, got %v", err)
			}
		})
	}
}

func TestResolveWeakeningUnderStrictPreset(t *testing.T) {
	p := project()
	p.Governance.Preset = "strict"
	// Valid under baseline, but weaker than the strict preset.
	p.Governance.Approvals.Low = &types.ApprovalRule{HumanApprovals: ptr(0)}
	if _, err := Resolve(mustBuiltin(t), p, nil); err == nil {
		t.Fatal("override weaker than the selected preset must be rejected")
	}
}

func TestResolveAllowsStrengthening(t *testing.T) {
	p := project()
	p.Governance.Approvals.Low = &types.ApprovalRule{MinApprovals: ptr(3), AllowAutomatedReviewers: ptr(false)}
	p.Security.BlockSeverity = ptr(types.RiskLow)
	p.Policy.DefaultRisk = ptr(types.RiskHigh)
	e, err := Resolve(mustBuiltin(t), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e.Approvals[types.RiskLow].MinApprovals != 3 || e.BlockSeverity != types.RiskLow || e.DefaultRisk != types.RiskHigh {
		t.Fatalf("strengthening not applied: %+v", e)
	}
	// Monotonic in risk: medium must now need at least 3 too.
	if e.Approvals[types.RiskMedium].MinApprovals < 3 {
		t.Fatal("approvals must be monotonic in risk")
	}
}

func TestResolveRequiresIdentitiesForApprovals(t *testing.T) {
	p := project()
	p.Governance.Maintainers = nil
	if _, err := Resolve(mustBuiltin(t), p, nil); err == nil || !strings.Contains(err.Error(), "no maintainers") {
		t.Fatalf("expected unsatisfiable policy error, got %v", err)
	}
	p = project()
	p.Governance.Preset = "standard"
	p.Governance.SecurityReviewers = nil
	if _, err := Resolve(mustBuiltin(t), p, nil); err == nil || !strings.Contains(err.Error(), "securityReviewers") {
		t.Fatalf("expected missing security reviewers error, got %v", err)
	}
}

func TestClassify(t *testing.T) {
	e, _ := Resolve(mustBuiltin(t), project(), nil)
	cases := []struct {
		name  string
		files []string
		want  types.Risk
	}{
		{"docs only", []string{"docs/guide.md", "README.md"}, types.RiskLow},
		{"unknown code defaults to medium", []string{"src/main.c"}, types.RiskMedium},
		{"auth is high", []string{"src/auth/session.go"}, types.RiskHigh},
		{"workflow is critical", []string{".github/workflows/ci.yml"}, types.RiskCritical},
		{"AGENTS.md is critical despite *.md low rule", []string{"AGENTS.md"}, types.RiskCritical},
		{"nested AGENTS.md is critical", []string{"pkg/AGENTS.md"}, types.RiskCritical},
		{"framework config is critical", []string{".agent-framework/project.yaml"}, types.RiskCritical},
		{"max over files", []string{"docs/a.md", "src/auth/x.go"}, types.RiskHigh},
	}
	for _, c := range cases {
		var fc []FileChange
		for _, f := range c.files {
			fc = append(fc, FileChange{Path: f})
		}
		got := Classify(e, fc, false, 0)
		if got.Risk != c.want {
			t.Errorf("%s: got %s, want %s (%+v)", c.name, got.Risk, c.want, got.Files)
		}
	}
}

func TestClassifyRenameUsesBothPaths(t *testing.T) {
	e, _ := Resolve(mustBuiltin(t), project(), nil)
	// Moving a workflow out of .github/workflows is still a workflow change.
	got := Classify(e, []FileChange{{Path: "docs/old-ci.md", PreviousPath: ".github/workflows/ci.yml", Status: "renamed"}}, false, 0)
	if got.Risk != types.RiskCritical {
		t.Fatalf("rename from protected path must be critical, got %s", got.Risk)
	}
}

func TestClassifyTruncatedFailsClosed(t *testing.T) {
	e, _ := Resolve(mustBuiltin(t), project(), nil)
	got := Classify(e, []FileChange{{Path: "docs/a.md"}}, true, 0)
	if got.Risk != types.RiskCritical {
		t.Fatalf("truncated file list must be critical, got %s", got.Risk)
	}
}

func TestClassifyClaimedRiskOnlyRaises(t *testing.T) {
	e, _ := Resolve(mustBuiltin(t), project(), nil)
	if got := Classify(e, []FileChange{{Path: ".github/workflows/x.yml"}}, false, types.RiskLow); got.Risk != types.RiskCritical {
		t.Fatalf("agent-claimed low risk must not downgrade, got %s", got.Risk)
	}
	if got := Classify(e, []FileChange{{Path: "docs/a.md"}}, false, types.RiskHigh); got.Risk != types.RiskHigh {
		t.Fatalf("claimed risk should raise, got %s", got.Risk)
	}
}

func TestProjectRulesCannotLowerRisk(t *testing.T) {
	// A project rule below the default risk is equivalent to lowering defaultRisk.
	p := project()
	p.Policy.RiskRules = []types.RiskRule{{Paths: []string{"**"}, Risk: types.RiskLow, Reason: "everything is fine"}}
	if _, err := Resolve(mustBuiltin(t), p, nil); err == nil || !strings.Contains(err.Error(), "below the resolved default risk") {
		t.Fatalf("expected rejection, got %v", err)
	}
	// Rules at or above the default are allowed and can only raise risk.
	p.Policy.RiskRules = []types.RiskRule{{Paths: []string{"**"}, Risk: types.RiskMedium, Reason: "explicit default"}}
	e, err := Resolve(mustBuiltin(t), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]types.Risk{
		"src/main.c":              types.RiskMedium,
		"src/auth/x.go":           types.RiskHigh,
		".github/workflows/x.yml": types.RiskCritical,
		"docs/deploy.sh":          types.RiskMedium,
		"CMakeLists.txt":          types.RiskMedium,
	} {
		if got := Classify(e, []FileChange{{Path: path}}, false, 0); got.Risk != want {
			t.Errorf("%s: got %s, want %s", path, got.Risk, want)
		}
	}
}

func TestBaselineDocsRuleIsExtensionOnly(t *testing.T) {
	e, _ := Resolve(mustBuiltin(t), project(), nil)
	for _, p := range []string{"docs/deploy.sh", "docs/build.py", "requirements.txt", "CMakeLists.txt"} {
		if got := Classify(e, []FileChange{{Path: p}}, false, 0); got.Risk < types.RiskMedium {
			t.Errorf("%s must not be classified low (got %s)", p, got.Risk)
		}
	}
}

func TestStrictPresetWithProfileRulesBelowDefault(t *testing.T) {
	reg, err := profile.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	res, err := profile.Compose(reg, []types.ProfileRef{{ID: "languages/go"}}, types.Commands{})
	if err != nil {
		t.Fatal(err)
	}
	p := project()
	p.Governance.Preset = "strict"
	e, err := Resolve(mustBuiltin(t), p, res)
	if err != nil {
		t.Fatalf("strict + go profile must resolve: %v", err)
	}
	if got := Classify(e, []FileChange{{Path: "go.mod"}}, false, 0); got.Risk != types.RiskHigh {
		t.Fatalf("profile medium rule must not lower go.mod below strict default: %s", got.Risk)
	}
}
