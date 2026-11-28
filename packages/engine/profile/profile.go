// Package profile loads OAF profiles and composes them deterministically.
//
// Composition rules (normative text: spec/05-profiles.md):
//   - The "base" profile is always applied first.
//   - Profiles are applied in the order the project lists them.
//   - "requires" is not resolved implicitly: a missing requirement is an error.
//   - Two selected profiles that declare a conflict are an error.
//   - A command defined differently by two profiles is an error unless the
//     project defines that command explicitly.
//   - A check ID defined differently by two profiles is an error; identical
//     definitions are merged.
//   - Risk rules, skills and evidence keys accumulate.
package profile

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/profiles"
)

// BaseID is the profile that is always applied.
const BaseID = "base"

// LocalPrefix is the required ID prefix for project-local profiles.
const LocalPrefix = "local/"

// Registry is a set of available profiles keyed by ID.
type Registry struct {
	profiles map[string]*types.Profile
	sources  map[string]string
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{profiles: map[string]*types.Profile{}, sources: map[string]string{}}
}

// Builtin returns a registry containing the embedded framework profiles.
func Builtin() (*Registry, error) {
	r := NewRegistry()
	if err := r.addFS(profiles.FS, ".", "builtin", ""); err != nil {
		return nil, err
	}
	return r, nil
}

// AddLocalDir loads project-local profiles from dir (for example
// .agent-framework/profiles). Their IDs MUST start with "local/" so they
// cannot shadow framework profiles.
func (r *Registry) AddLocalDir(dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	return r.addFS(os.DirFS(dir), ".", "local:"+filepath.ToSlash(dir), LocalPrefix)
}

func (r *Registry) addFS(fsys fs.FS, root, source, requiredPrefix string) error {
	var problems []config.Problem
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "profile.yaml" {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		file := source + ":" + p
		var prof types.Profile
		if err := config.Decode(config.KindProfile, file, data, &prof); err != nil {
			if ve, ok := err.(*config.ValidationError); ok {
				problems = append(problems, ve.Problems...)
				return nil
			}
			return err
		}
		wantID := path.Dir(p)
		if requiredPrefix != "" {
			wantID = requiredPrefix + wantID
		}
		if prof.Metadata.ID != wantID {
			problems = append(problems, config.Problem{File: file, Location: "/metadata/id",
				Message: fmt.Sprintf("profile id %q must equal %q (derived from its directory)", prof.Metadata.ID, wantID)})
			return nil
		}
		if _, dup := r.profiles[prof.Metadata.ID]; dup {
			problems = append(problems, config.Problem{File: file, Location: "/metadata/id",
				Message: fmt.Sprintf("duplicate profile id %q (also defined by %s)", prof.Metadata.ID, r.sources[prof.Metadata.ID])})
			return nil
		}
		p2 := prof
		r.profiles[prof.Metadata.ID] = &p2
		r.sources[prof.Metadata.ID] = file
		return nil
	})
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return &config.ValidationError{Problems: problems}
	}
	return nil
}

// Add registers a profile directly (used by tests and extensions).
func (r *Registry) Add(p *types.Profile, source string) error {
	if _, dup := r.profiles[p.Metadata.ID]; dup {
		return fmt.Errorf("duplicate profile id %q", p.Metadata.ID)
	}
	r.profiles[p.Metadata.ID] = p
	r.sources[p.Metadata.ID] = source
	return nil
}

// Get returns a profile by ID.
func (r *Registry) Get(id string) (*types.Profile, bool) {
	p, ok := r.profiles[id]
	return p, ok
}

// IDs returns all profile IDs, sorted.
func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.profiles))
	for id := range r.profiles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Source returns where a profile was loaded from.
func (r *Registry) Source(id string) string { return r.sources[id] }

// SourcedValue is a value together with the profiles that contributed it.
type SourcedValue struct {
	Value string   `json:"value"`
	From  []string `json:"from"`
}

// ResolvedCheck is a check after composition.
type ResolvedCheck struct {
	types.Check
	From  []string `json:"from"`
	Paths []string `json:"paths,omitempty"`
}

// SourcedRule is a risk rule with its origin.
type SourcedRule struct {
	types.RiskRule
	From string `json:"from"`
}

// Selected is a profile chosen for a project.
type Selected struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	Paths   []string `json:"paths,omitempty"`
}

// Resolved is the deterministic result of composing profiles.
type Resolved struct {
	Profiles  []Selected              `json:"profiles"`
	Commands  map[string]SourcedValue `json:"commands"`
	Checks    []ResolvedCheck         `json:"checks"`
	RiskRules []SourcedRule           `json:"riskRules"`
	Skills    []string                `json:"skills"`
	Evidence  []string                `json:"evidence"`
}

// Compose resolves the selected profiles for a project.
func Compose(reg *Registry, refs []types.ProfileRef, projectCommands types.Commands) (*Resolved, error) {
	var problems []config.Problem
	fail := func(loc, format string, args ...any) {
		problems = append(problems, config.Problem{Location: loc, Message: fmt.Sprintf(format, args...)})
	}

	// Build the ordered selection with base first.
	ordered := []types.ProfileRef{{ID: BaseID}}
	seen := map[string]int{BaseID: 0}
	for i, ref := range refs {
		if prev, ok := seen[ref.ID]; ok {
			if ref.ID == BaseID && len(ref.Paths) == 0 {
				continue // explicit "base" is redundant but harmless
			}
			fail(fmt.Sprintf("/profiles/%d", i), "profile %q selected more than once (first at position %d)", ref.ID, prev)
			continue
		}
		if ref.ID == BaseID && len(ref.Paths) > 0 {
			fail(fmt.Sprintf("/profiles/%d", i), "the base profile cannot be path-scoped")
			continue
		}
		seen[ref.ID] = i
		ordered = append(ordered, ref)
	}

	var sel []*types.Profile
	for i, ref := range ordered {
		p, ok := reg.Get(ref.ID)
		if !ok {
			fail(fmt.Sprintf("/profiles/%d", i-1), "unknown profile %q", ref.ID)
			continue
		}
		sel = append(sel, p)
	}
	selected := map[string]bool{}
	for _, p := range sel {
		selected[p.Metadata.ID] = true
	}
	for _, p := range sel {
		for _, req := range p.Requires {
			if !selected[req] {
				fail("/profiles", "profile %q requires %q, which is not selected", p.Metadata.ID, req)
			}
		}
		for _, c := range p.Conflicts {
			if selected[c] {
				fail("/profiles", "profile %q conflicts with selected profile %q", p.Metadata.ID, c)
			}
		}
	}

	res := &Resolved{Commands: map[string]SourcedValue{}}
	checkIdx := map[string]int{}
	skills := map[string]bool{}
	evidence := map[string]bool{}
	cmdCandidates := map[string][]SourcedValue{}
	refByID := map[string]types.ProfileRef{}
	for _, r := range ordered {
		refByID[r.ID] = r
	}

	for _, p := range sel {
		id := p.Metadata.ID
		ref := refByID[id]
		res.Profiles = append(res.Profiles, Selected{ID: id, Version: p.Metadata.Version, Paths: ref.Paths})
		for k, v := range p.Commands.AsMap() {
			cands := cmdCandidates[k]
			merged := false
			for j := range cands {
				if cands[j].Value == v {
					cands[j].From = append(cands[j].From, id)
					merged = true
				}
			}
			if !merged {
				cands = append(cands, SourcedValue{Value: v, From: []string{id}})
			}
			cmdCandidates[k] = cands
		}
		for _, c := range p.Checks {
			if j, ok := checkIdx[c.ID]; ok {
				existing := res.Checks[j]
				if !reflect.DeepEqual(existing.Check, c) {
					fail("/profiles", "check %q is defined differently by profiles %s and %q",
						c.ID, quoteList(existing.From), id)
					continue
				}
				res.Checks[j].From = append(res.Checks[j].From, id)
				res.Checks[j].Paths = mergePaths(res.Checks[j].Paths, ref.Paths)
				continue
			}
			checkIdx[c.ID] = len(res.Checks)
			res.Checks = append(res.Checks, ResolvedCheck{Check: c, From: []string{id}, Paths: ref.Paths})
		}
		for _, rr := range p.RiskRules {
			res.RiskRules = append(res.RiskRules, SourcedRule{RiskRule: rr, From: "profile:" + id})
		}
		for _, s := range p.Skills {
			skills[s] = true
		}
		for _, e := range p.Evidence {
			evidence[e] = true
		}
	}

	projCmds := projectCommands.AsMap()
	keys := make([]string, 0, len(cmdCandidates))
	for k := range cmdCandidates {
		keys = append(keys, k)
	}
	for k := range projCmds {
		if _, ok := cmdCandidates[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := projCmds[k]; ok {
			res.Commands[k] = SourcedValue{Value: v, From: []string{"project"}}
			continue
		}
		cands := cmdCandidates[k]
		if len(cands) > 1 {
			var vals []string
			for _, c := range cands {
				vals = append(vals, fmt.Sprintf("%q from %s", c.Value, quoteList(c.From)))
			}
			fail("/commands/"+k, "command %q is defined differently by multiple profiles (%s); define commands.%s in the project manifest",
				k, strings.Join(vals, ", "), k)
			continue
		}
		res.Commands[k] = cands[0]
	}

	res.Skills = sortedKeys(skills)
	res.Evidence = sortedKeys(evidence)
	if len(problems) > 0 {
		return nil, &config.ValidationError{Problems: problems}
	}
	return res, nil
}

// mergePaths combines path scopes: an unscoped selection (nil) covers everything.
func mergePaths(a, b []string) []string {
	if a == nil || b == nil {
		return nil
	}
	set := map[string]bool{}
	for _, p := range append(append([]string{}, a...), b...) {
		set[p] = true
	}
	return sortedKeys(set)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func quoteList(s []string) string {
	q := make([]string, len(s))
	for i, v := range s {
		q[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(q, "+")
}
