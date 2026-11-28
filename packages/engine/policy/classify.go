package policy

import (
	"fmt"
	"sort"

	"github.com/TheBeeMaster/OAF/packages/engine/glob"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

// FileChange is one changed path in a pull request.
type FileChange struct {
	Path         string `json:"path"`
	PreviousPath string `json:"previousPath,omitempty"`
	Status       string `json:"status,omitempty"`
}

// FileRisk is the classification of one changed path.
type FileRisk struct {
	Path    string     `json:"path"`
	Risk    types.Risk `json:"risk"`
	Reasons []string   `json:"reasons"`
}

// Classification is the trusted risk classification of a change.
type Classification struct {
	Risk    types.Risk `json:"risk"`
	Files   []FileRisk `json:"files"`
	Reasons []string   `json:"reasons"`
}

// Classify determines the risk of a change from trusted policy.
//
// For each path (including the previous path of renames) the risk is the
// maximum over all matching rules; a path matching no rule receives the
// default risk; protected paths are critical. The change risk is the
// maximum over all paths. An incomplete file list (truncated) is
// classified critical because the evaluator cannot see the whole change.
// claimed is contributor-supplied and can only raise the result.
func Classify(e *Effective, files []FileChange, truncated bool, claimed types.Risk) Classification {
	c := Classification{Risk: types.RiskLow}
	if len(files) == 0 {
		c.Risk = e.DefaultRisk
		c.Reasons = append(c.Reasons, "no changed files reported; default risk applied")
	}
	for _, f := range files {
		paths := []string{f.Path}
		if f.PreviousPath != "" && f.PreviousPath != f.Path {
			paths = append(paths, f.PreviousPath)
		}
		for _, p := range paths {
			fr := classifyPath(e, p)
			c.Files = append(c.Files, fr)
			c.Risk = types.MaxRisk(c.Risk, fr.Risk)
		}
	}
	if truncated {
		c.Risk = types.RiskCritical
		c.Reasons = append(c.Reasons, "changed-file list is incomplete; classified critical (fail closed)")
	}
	if claimed.Valid() && claimed > c.Risk {
		c.Reasons = append(c.Reasons, fmt.Sprintf("contributor claimed %s risk; raised from %s", claimed, c.Risk))
		c.Risk = claimed
	}
	sort.SliceStable(c.Files, func(i, j int) bool {
		if c.Files[i].Risk != c.Files[j].Risk {
			return c.Files[i].Risk > c.Files[j].Risk
		}
		return c.Files[i].Path < c.Files[j].Path
	})
	return c
}

func classifyPath(e *Effective, p string) FileRisk {
	fr := FileRisk{Path: p}
	if glob.MatchAny(e.ProtectedPaths, p) {
		fr.Risk = types.RiskCritical
		fr.Reasons = append(fr.Reasons, "protected path (trust boundary)")
	}
	matched := false
	for _, r := range e.RiskRules {
		if glob.MatchAny(r.Paths, p) {
			matched = true
			if r.Risk >= fr.Risk {
				if r.Risk > fr.Risk {
					fr.Reasons = nil
				}
				fr.Risk = r.Risk
				label := r.ID
				if label == "" {
					label = r.Reason
				}
				fr.Reasons = append(fr.Reasons, fmt.Sprintf("%s (%s)", label, r.From))
			}
		}
	}
	if !matched && fr.Risk < e.DefaultRisk {
		fr.Risk = e.DefaultRisk
		fr.Reasons = []string{"no rule matched; default risk"}
	}
	return fr
}
