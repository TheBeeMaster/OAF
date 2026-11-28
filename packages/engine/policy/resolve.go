// Package policy resolves the effective governance policy for a project and
// classifies the risk of a change.
//
// Resolution order is: framework baseline, then the selected preset, then
// profiles, then project configuration. Mandatory controls combine
// monotonically: later layers MAY strengthen and MUST NOT weaken them. Any
// attempt to weaken is reported as a validation error, never silently
// ignored (spec/06-governance.md).
package policy

import (
	"fmt"
	"io/fs"
	"sort"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/profile"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/policies"
)

// DefaultPreset is used when a project does not select one.
const DefaultPreset = "baseline"

// Approval is a fully resolved approval requirement.
type Approval struct {
	MinApprovals            int  `json:"minApprovals"`
	HumanApprovals          int  `json:"humanApprovals"`
	MaintainerApproval      bool `json:"maintainerApproval"`
	SecurityApproval        bool `json:"securityApproval"`
	AllowAutomatedReviewers bool `json:"allowAutomatedReviewers"`
}

// Effective is the resolved policy a trusted evaluator enforces.
type Effective struct {
	BaselineVersion    string                  `json:"baselineVersion"`
	Preset             string                  `json:"preset"`
	DefaultRisk        types.Risk              `json:"defaultRisk"`
	BlockSeverity      types.Risk              `json:"blockSeverity"`
	RequireLinkedIssue bool                    `json:"requireLinkedIssue"`
	MandatoryChecks    []string                `json:"mandatoryChecks"`
	ProtectedPaths     []string                `json:"protectedPaths"`
	RiskRules          []profile.SourcedRule   `json:"riskRules"`
	Approvals          map[types.Risk]Approval `json:"approvals"`
	Maintainers        []string                `json:"maintainers"`
	SecurityReviewers  []string                `json:"securityReviewers"`
	Reviewers          []string                `json:"reviewers"`
	AutomatedReviewers []string                `json:"automatedReviewers"`
	TrustCollaborators bool                    `json:"trustCollaborators"`
}

// Builtin holds the embedded baseline and presets.
type Builtin struct {
	Baseline *types.Policy
	Presets  map[string]*types.Policy
}

// LoadBuiltin loads and validates the embedded baseline and presets, and
// verifies that no preset weakens the baseline.
func LoadBuiltin() (*Builtin, error) {
	b := &Builtin{Presets: map[string]*types.Policy{}}
	load := func(name string) (*types.Policy, error) {
		data, err := fs.ReadFile(policies.FS, name)
		if err != nil {
			return nil, err
		}
		var p types.Policy
		if err := config.Decode(config.KindPolicy, "builtin:policies/"+name, data, &p); err != nil {
			return nil, err
		}
		return &p, nil
	}
	var err error
	if b.Baseline, err = load("baseline.yaml"); err != nil {
		return nil, err
	}
	names, err := fs.Glob(policies.FS, "presets/*.yaml")
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		p, err := load(n)
		if err != nil {
			return nil, err
		}
		if probs := presetWeakens(b.Baseline, p); len(probs) > 0 {
			return nil, &config.ValidationError{Problems: probs}
		}
		b.Presets[p.Metadata.ID] = p
	}
	if _, ok := b.Presets[DefaultPreset]; !ok {
		return nil, fmt.Errorf("builtin preset %q missing", DefaultPreset)
	}
	return b, nil
}

func presetWeakens(base, preset *types.Policy) []config.Problem {
	file := "builtin:policies/presets/" + preset.Metadata.ID + ".yaml"
	var probs []config.Problem
	if preset.DefaultRisk < base.DefaultRisk {
		probs = append(probs, config.Problem{File: file, Location: "/defaultRisk", Message: "preset weakens baseline defaultRisk"})
	}
	if preset.BlockSeverity != nil && base.BlockSeverity != nil && *preset.BlockSeverity > *base.BlockSeverity {
		probs = append(probs, config.Problem{File: file, Location: "/blockSeverity", Message: "preset weakens baseline blockSeverity"})
	}
	for _, r := range types.AllRisks {
		bres := applyRule(Approval{}, base.Approvals.For(r))
		pres := applyRule(Approval{}, preset.Approvals.For(r))
		for _, w := range weakerFields(bres, pres) {
			probs = append(probs, config.Problem{File: file, Location: "/approvals/" + r.String() + "/" + w,
				Message: "preset weakens baseline approval requirement"})
		}
	}
	return probs
}

// Resolve computes the effective policy. prof may be nil when no profiles are composed.
func Resolve(b *Builtin, proj *types.Project, prof *profile.Resolved) (*Effective, error) {
	var probs []config.Problem
	weak := func(loc, format string, args ...any) {
		probs = append(probs, config.Problem{Location: loc, Message: fmt.Sprintf(format, args...) + " (configuration may strengthen but must not weaken the baseline)"})
	}

	presetName := proj.Governance.Preset
	if presetName == "" {
		presetName = DefaultPreset
	}
	preset, ok := b.Presets[presetName]
	if !ok {
		return nil, &config.ValidationError{Problems: []config.Problem{{Location: "/governance/preset", Message: fmt.Sprintf("unknown preset %q", presetName)}}}
	}

	e := &Effective{
		BaselineVersion:    b.Baseline.Metadata.Version,
		Preset:             presetName,
		DefaultRisk:        types.MaxRisk(b.Baseline.DefaultRisk, preset.DefaultRisk),
		BlockSeverity:      types.RiskHigh,
		RequireLinkedIssue: boolOr(b.Baseline.RequireLinkedIssue) || boolOr(preset.RequireLinkedIssue),
		Approvals:          map[types.Risk]Approval{},
		Maintainers:        sorted(proj.Governance.Maintainers),
		SecurityReviewers:  sorted(proj.Governance.SecurityReviewers),
		Reviewers:          sorted(proj.Governance.Reviewers),
		AutomatedReviewers: sorted(proj.Governance.AutomatedReviewers),
		TrustCollaborators: true,
	}
	if b.Baseline.BlockSeverity != nil {
		e.BlockSeverity = *b.Baseline.BlockSeverity
	}
	if preset.BlockSeverity != nil && *preset.BlockSeverity < e.BlockSeverity {
		e.BlockSeverity = *preset.BlockSeverity
	}
	if proj.Governance.TrustCollaborators != nil {
		e.TrustCollaborators = *proj.Governance.TrustCollaborators
	}

	// Default risk.
	if proj.Policy.DefaultRisk != nil {
		if *proj.Policy.DefaultRisk < e.DefaultRisk {
			weak("/policy/defaultRisk", "defaultRisk %s is lower than the resolved %s", *proj.Policy.DefaultRisk, e.DefaultRisk)
		} else {
			e.DefaultRisk = *proj.Policy.DefaultRisk
		}
	}
	// Block severity: lower is stricter.
	if proj.Security.BlockSeverity != nil {
		if *proj.Security.BlockSeverity > e.BlockSeverity {
			weak("/security/blockSeverity", "blockSeverity %s is less strict than the resolved %s", *proj.Security.BlockSeverity, e.BlockSeverity)
		} else {
			e.BlockSeverity = *proj.Security.BlockSeverity
		}
	}
	// Linked issue.
	if v := proj.Governance.Merge.RequireLinkedIssue; v != nil {
		if !*v && e.RequireLinkedIssue {
			weak("/governance/merge/requireLinkedIssue", "requireLinkedIssue cannot be disabled")
		} else {
			e.RequireLinkedIssue = *v
		}
	}

	// Checks: union of baseline, preset and project requirements.
	checks := map[string]bool{}
	for _, c := range b.Baseline.MandatoryChecks {
		checks[c] = true
	}
	for _, c := range preset.MandatoryChecks {
		checks[c] = true
	}
	for _, c := range proj.Policy.RequiredChecks {
		checks[c] = true
	}
	e.MandatoryChecks = keys(checks)

	// Protected paths: union.
	pp := map[string]bool{}
	for _, p := range b.Baseline.ProtectedPaths {
		pp[p] = true
	}
	for _, p := range preset.ProtectedPaths {
		pp[p] = true
	}
	for _, p := range proj.Policy.ProtectedPaths {
		pp[p] = true
	}
	e.ProtectedPaths = keys(pp)

	// Risk rules accumulate; classification takes the maximum, so additional
	// rules can never lower the risk assigned by an earlier layer.
	for _, r := range b.Baseline.RiskRules {
		e.RiskRules = append(e.RiskRules, profile.SourcedRule{RiskRule: r, From: "baseline"})
	}
	for _, r := range preset.RiskRules {
		e.RiskRules = append(e.RiskRules, profile.SourcedRule{RiskRule: r, From: "preset:" + presetName})
	}
	// Only the framework baseline may classify paths below the default risk.
	// A profile or project rule below it would lower the classification of
	// every path it matches, which is equivalent to lowering defaultRisk:
	// such profile rules are not applied and such project rules are rejected.
	if prof != nil {
		for _, r := range prof.RiskRules {
			if r.Risk < e.DefaultRisk {
				// Profiles are shared across presets; a rule below this project's
				// default can only lower risk, so it is not applied.
				continue
			}
			e.RiskRules = append(e.RiskRules, r)
		}
	}
	for i, r := range proj.Policy.RiskRules {
		if r.Risk < e.DefaultRisk {
			weak(fmt.Sprintf("/policy/riskRules/%d", i), "risk rule %q (%s) is below the resolved default risk %s", ruleLabel(r), r.Risk, e.DefaultRisk)
			continue
		}
		e.RiskRules = append(e.RiskRules, profile.SourcedRule{RiskRule: r, From: "project"})
	}

	// Approvals.
	for _, r := range types.AllRisks {
		floor := applyRule(applyRule(Approval{}, b.Baseline.Approvals.For(r)), preset.Approvals.For(r))
		override := proj.Governance.Approvals.For(r)
		if override == nil {
			e.Approvals[r] = floor
			continue
		}
		candidate := applyRule(floor, override)
		bad := weakerFields(floor, candidate)
		for _, f := range bad {
			weak("/governance/approvals/"+r.String()+"/"+f, "%s for %s risk would weaken the resolved requirement", f, r)
		}
		if len(bad) == 0 {
			e.Approvals[r] = candidate
		} else {
			e.Approvals[r] = floor
		}
	}
	// Approvals must be monotonic in risk: a higher risk never needs less.
	for i := 1; i < len(types.AllRisks); i++ {
		lo, hi := e.Approvals[types.AllRisks[i-1]], e.Approvals[types.AllRisks[i]]
		e.Approvals[types.AllRisks[i]] = strongest(lo, hi)
	}

	// Identity requirements that make the policy satisfiable.
	needMaintainer, needSecurity := false, false
	for _, a := range e.Approvals {
		needMaintainer = needMaintainer || a.MaintainerApproval
		needSecurity = needSecurity || a.SecurityApproval
	}
	if needMaintainer && len(e.Maintainers) == 0 {
		probs = append(probs, config.Problem{Location: "/governance/maintainers",
			Message: "the resolved policy requires maintainer approval but no maintainers are declared"})
	}
	if needSecurity && len(e.SecurityReviewers) == 0 {
		probs = append(probs, config.Problem{Location: "/governance/securityReviewers",
			Message: "the resolved policy requires security approval but no securityReviewers are declared"})
	}

	if len(probs) > 0 {
		return nil, &config.ValidationError{Problems: probs}
	}
	return e, nil
}

// applyRule overlays a partial rule on a resolved approval.
func applyRule(a Approval, r *types.ApprovalRule) Approval {
	if r == nil {
		return normalise(a)
	}
	if r.MinApprovals != nil {
		a.MinApprovals = *r.MinApprovals
	}
	if r.HumanApprovals != nil {
		a.HumanApprovals = *r.HumanApprovals
	}
	if r.MaintainerApproval != nil {
		a.MaintainerApproval = *r.MaintainerApproval
	}
	if r.SecurityApproval != nil {
		a.SecurityApproval = *r.SecurityApproval
	}
	if r.AllowAutomatedReviewers != nil {
		a.AllowAutomatedReviewers = *r.AllowAutomatedReviewers
	}
	return normalise(a)
}

func normalise(a Approval) Approval {
	if a.HumanApprovals > a.MinApprovals {
		a.MinApprovals = a.HumanApprovals
	}
	return a
}

// weakerFields lists fields where candidate is weaker than floor.
func weakerFields(floor, candidate Approval) []string {
	var out []string
	if candidate.MinApprovals < floor.MinApprovals {
		out = append(out, "minApprovals")
	}
	if candidate.HumanApprovals < floor.HumanApprovals {
		out = append(out, "humanApprovals")
	}
	if floor.MaintainerApproval && !candidate.MaintainerApproval {
		out = append(out, "maintainerApproval")
	}
	if floor.SecurityApproval && !candidate.SecurityApproval {
		out = append(out, "securityApproval")
	}
	if !floor.AllowAutomatedReviewers && candidate.AllowAutomatedReviewers {
		out = append(out, "allowAutomatedReviewers")
	}
	return out
}

func strongest(a, b Approval) Approval {
	return normalise(Approval{
		MinApprovals:            max(a.MinApprovals, b.MinApprovals),
		HumanApprovals:          max(a.HumanApprovals, b.HumanApprovals),
		MaintainerApproval:      a.MaintainerApproval || b.MaintainerApproval,
		SecurityApproval:        a.SecurityApproval || b.SecurityApproval,
		AllowAutomatedReviewers: a.AllowAutomatedReviewers && b.AllowAutomatedReviewers,
	})
}

func ruleLabel(r types.RiskRule) string {
	if r.ID != "" {
		return r.ID
	}
	return r.Reason
}

func boolOr(b *bool) bool { return b != nil && *b }

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sorted(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}
