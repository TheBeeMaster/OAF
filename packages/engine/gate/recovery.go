package gate

import (
	"errors"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/glob"
	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/packages/engine/version"
)

// RepairScope is the only path scope a configuration-repair pull request
// may touch (spec 02 §2.6).
var RepairScope = []string{".agent-framework/**"}

// ErrNotRepair means a pull request is not eligible for recovery evaluation.
var ErrNotRepair = errors.New("not a configuration-repair pull request")

// IsRepair reports whether a change touches only the framework
// configuration, judged on a complete file list including rename sources.
func IsRepair(f Facts) bool {
	if len(f.Files) == 0 || f.FilesTruncated {
		return false
	}
	for _, fc := range f.Files {
		if !glob.MatchAny(RepairScope, fc.Path) {
			return false
		}
		if fc.PreviousPath != "" && !glob.MatchAny(RepairScope, fc.PreviousPath) {
			return false
		}
	}
	return true
}

// EvaluateRecovery evaluates a configuration-repair pull request while the
// trusted configuration is invalid. The project's own configuration cannot
// be used, so the embedded framework baseline applies, the change is
// classified critical, and the only identity treated as a maintainer is
// ownerLogin: the repository owner when it is a user account. Pass an empty
// ownerLogin for organisation-owned repositories; their repair PRs then
// remain blocked (fail closed) until an administrator intervenes.
func EvaluateRecovery(f Facts, ownerLogin string) (Decision, error) {
	if !IsRepair(f) {
		return Decision{}, ErrNotRepair
	}
	b, err := policy.LoadBuiltin()
	if err != nil {
		return Decision{}, err
	}
	proj := &types.Project{APIVersion: types.APIVersion, Kind: "Project"}
	proj.Metadata.Name = "recovery"
	proj.Framework.Version = version.Framework
	off := false
	proj.Governance.TrustCollaborators = &off
	crit := types.RiskCritical
	proj.Policy.DefaultRisk = &crit
	if ownerLogin != "" {
		proj.Governance.Maintainers = []string{ownerLogin}
		proj.Governance.SecurityReviewers = []string{ownerLogin}
	} else {
		// No identity can satisfy maintainer approval: keep the policy
		// resolvable but unsatisfiable.
		proj.Governance.Maintainers = []string{"oaf-no-maintainer-available"}
	}
	eff, err := policy.Resolve(b, proj, nil)
	if err != nil {
		return Decision{}, err
	}
	d := Evaluate(Input{Policy: eff, RequiredChecks: b.Baseline.MandatoryChecks}, f)
	d.Findings = append(d.Findings, Finding{Code: "recovery-mode", Severity: Info,
		Message: "trusted configuration is invalid; evaluated as a configuration repair against the framework baseline at critical risk (" +
			strings.Join(RepairScope, ", ") + " only)"})
	return d, nil
}
