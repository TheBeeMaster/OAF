package types

// APIVersion is the only configuration API version supported by this release.
const APIVersion = "framework/v1alpha1"

// Metadata is common resource metadata.
type Metadata struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
}

// Commands are the development commands a project or profile declares.
type Commands struct {
	Setup     string `json:"setup,omitempty"`
	Build     string `json:"build,omitempty"`
	Test      string `json:"test,omitempty"`
	Lint      string `json:"lint,omitempty"`
	Format    string `json:"format,omitempty"`
	Typecheck string `json:"typecheck,omitempty"`
	Docs      string `json:"docs,omitempty"`
}

// AsMap returns the non-empty commands keyed by name.
func (c Commands) AsMap() map[string]string {
	m := map[string]string{}
	add := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	add("setup", c.Setup)
	add("build", c.Build)
	add("test", c.Test)
	add("lint", c.Lint)
	add("format", c.Format)
	add("typecheck", c.Typecheck)
	add("docs", c.Docs)
	return m
}

// RiskRule maps path patterns to a minimum risk level.
type RiskRule struct {
	ID     string   `json:"id,omitempty"`
	Paths  []string `json:"paths"`
	Risk   Risk     `json:"risk"`
	Reason string   `json:"reason"`
}

// Applicability describes when a profile or check applies.
type Applicability struct {
	Always  bool     `json:"always,omitempty"`
	AnyFile []string `json:"anyFile,omitempty"`
}

// ApprovalRule is a (possibly partial) approval requirement. Nil fields are unset.
type ApprovalRule struct {
	MinApprovals            *int  `json:"minApprovals,omitempty"`
	HumanApprovals          *int  `json:"humanApprovals,omitempty"`
	MaintainerApproval      *bool `json:"maintainerApproval,omitempty"`
	SecurityApproval        *bool `json:"securityApproval,omitempty"`
	AllowAutomatedReviewers *bool `json:"allowAutomatedReviewers,omitempty"`
}

// ApprovalTable holds approval rules per risk level.
type ApprovalTable struct {
	Low      *ApprovalRule `json:"low,omitempty"`
	Medium   *ApprovalRule `json:"medium,omitempty"`
	High     *ApprovalRule `json:"high,omitempty"`
	Critical *ApprovalRule `json:"critical,omitempty"`
}

// For returns the rule for a risk level, or nil.
func (t ApprovalTable) For(r Risk) *ApprovalRule {
	switch r {
	case RiskLow:
		return t.Low
	case RiskMedium:
		return t.Medium
	case RiskHigh:
		return t.High
	case RiskCritical:
		return t.Critical
	}
	return nil
}

// Project is the .agent-framework/project.yaml manifest.
type Project struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
	} `json:"metadata"`
	Framework struct {
		Version string `json:"version"`
	} `json:"framework"`
	Profiles   []ProfileRef   `json:"profiles,omitempty"`
	Work       Work           `json:"work,omitempty"`
	Skills     SkillsConfig   `json:"skills,omitempty"`
	Commands   Commands       `json:"commands,omitempty"`
	Governance Governance     `json:"governance,omitempty"`
	Policy     ProjectPolicy  `json:"policy,omitempty"`
	Security   Security       `json:"security,omitempty"`
	Extensions map[string]any `json:"extensions,omitempty"`
}

// ProfileRef selects a profile, optionally scoped to paths.
type ProfileRef struct {
	ID    string   `json:"id"`
	Paths []string `json:"paths,omitempty"`
}

// Work configures work discovery and allocation.
type Work struct {
	Sources    []string `json:"sources,omitempty"`
	Allocation struct {
		Strategy             string `json:"strategy,omitempty"`
		RequireClaim         *bool  `json:"requireClaim,omitempty"`
		LeaseDurationSeconds int    `json:"leaseDurationSeconds,omitempty"`
		MaxTasksPerAgent     int    `json:"maxTasksPerAgent,omitempty"`
	} `json:"allocation,omitempty"`
	Contributors struct {
		AllowExternal *bool `json:"allowExternal,omitempty"`
		RequireFork   *bool `json:"requireFork,omitempty"`
	} `json:"contributors,omitempty"`
}

// SkillsConfig selects skills.
type SkillsConfig struct {
	InheritFromProfiles *bool    `json:"inheritFromProfiles,omitempty"`
	Include             []string `json:"include,omitempty"`
	Local               []string `json:"local,omitempty"`
	Lockfile            string   `json:"lockfile,omitempty"`
}

// Governance holds identities and approval overrides.
type Governance struct {
	Preset             string   `json:"preset,omitempty"`
	Maintainers        []string `json:"maintainers,omitempty"`
	SecurityReviewers  []string `json:"securityReviewers,omitempty"`
	Reviewers          []string `json:"reviewers,omitempty"`
	AutomatedReviewers []string `json:"automatedReviewers,omitempty"`
	TrustCollaborators *bool    `json:"trustCollaborators,omitempty"`
	Merge              struct {
		Strategy           string `json:"strategy,omitempty"`
		RequireLinkedIssue *bool  `json:"requireLinkedIssue,omitempty"`
	} `json:"merge,omitempty"`
	Approvals ApprovalTable `json:"approvals,omitempty"`
}

// ProjectPolicy holds project-specific policy additions.
type ProjectPolicy struct {
	DefaultRisk    *Risk      `json:"defaultRisk,omitempty"`
	RiskRules      []RiskRule `json:"riskRules,omitempty"`
	RequiredChecks []string   `json:"requiredChecks,omitempty"`
	ProtectedPaths []string   `json:"protectedPaths,omitempty"`
	ExceptionsDir  string     `json:"exceptionsDir,omitempty"`
}

// Security holds security thresholds.
type Security struct {
	BlockSeverity *Risk `json:"blockSeverity,omitempty"`
}

// Profile is a composable profile definition.
type Profile struct {
	APIVersion  string        `json:"apiVersion"`
	Kind        string        `json:"kind"`
	Metadata    Metadata      `json:"metadata"`
	AppliesWhen Applicability `json:"appliesWhen,omitempty"`
	Requires    []string      `json:"requires,omitempty"`
	Conflicts   []string      `json:"conflicts,omitempty"`
	Commands    Commands      `json:"commands,omitempty"`
	Checks      []Check       `json:"checks,omitempty"`
	RiskRules   []RiskRule    `json:"riskRules,omitempty"`
	Skills      []string      `json:"skills,omitempty"`
	Evidence    []string      `json:"evidence,omitempty"`
}

// Check is a validator contributed by a profile.
type Check struct {
	ID          string            `json:"id"`
	Category    string            `json:"category"`
	Mandatory   bool              `json:"mandatory"`
	Description string            `json:"description,omitempty"`
	Run         string            `json:"run,omitempty"`
	AppliesWhen *Applicability    `json:"appliesWhen,omitempty"`
	Tool        *Tool             `json:"tool,omitempty"`
	Permissions map[string]string `json:"permissions,omitempty"`
}

// Tool identifies the tool implementing a check.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Licence string `json:"licence"`
	Source  string `json:"source,omitempty"`
}

// Policy is a baseline or preset governance policy.
type Policy struct {
	APIVersion         string        `json:"apiVersion"`
	Kind               string        `json:"kind"`
	Metadata           Metadata      `json:"metadata"`
	DefaultRisk        Risk          `json:"defaultRisk"`
	BlockSeverity      *Risk         `json:"blockSeverity,omitempty"`
	RequireLinkedIssue *bool         `json:"requireLinkedIssue,omitempty"`
	MandatoryChecks    []string      `json:"mandatoryChecks"`
	ProtectedPaths     []string      `json:"protectedPaths,omitempty"`
	RiskRules          []RiskRule    `json:"riskRules,omitempty"`
	Approvals          ApprovalTable `json:"approvals"`
}

// Evidence is contributor-supplied PR evidence. It is a claim, not proof.
type Evidence struct {
	SchemaVersion string `json:"schemaVersion"`
	WorkItem      int    `json:"workItem"`
	HeadSHA       string `json:"headSha"`
	Change        struct {
		Summary     string `json:"summary"`
		ClaimedRisk Risk   `json:"claimedRisk"`
	} `json:"change"`
	Contributor *struct {
		Runtime string   `json:"runtime,omitempty"`
		Model   string   `json:"model,omitempty"`
		Skills  []string `json:"skills,omitempty"`
	} `json:"contributor,omitempty"`
	AcceptanceCriteria []struct {
		ID       string `json:"id"`
		Result   string `json:"result"`
		Evidence string `json:"evidence,omitempty"`
	} `json:"acceptanceCriteria,omitempty"`
	LocalChecks []struct {
		Name    string `json:"name"`
		Result  string `json:"result"`
		Command string `json:"command,omitempty"`
	} `json:"localChecks,omitempty"`
	KnownLimitations []string `json:"knownLimitations,omitempty"`
}

// Exception is a time-limited policy exception.
type Exception struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		ID string `json:"id"`
	} `json:"metadata"`
	Finding struct {
		Check       string `json:"check"`
		Fingerprint string `json:"fingerprint,omitempty"`
		Rule        string `json:"rule,omitempty"`
	} `json:"finding"`
	Scope struct {
		Paths []string `json:"paths"`
	} `json:"scope"`
	Owner                string `json:"owner"`
	Justification        string `json:"justification"`
	CompensatingControls string `json:"compensatingControls"`
	Approver             string `json:"approver"`
	Expires              string `json:"expires"`
}

// Lock is a skills or profiles lockfile.
type Lock struct {
	APIVersion string      `json:"apiVersion"`
	Kind       string      `json:"kind"`
	Entries    []LockEntry `json:"entries"`
}

// LockEntry pins one dependency.
type LockEntry struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	Commit     string `json:"commit,omitempty"`
	Digest     string `json:"digest"`
	ApprovedBy string `json:"approvedBy,omitempty"`
}
