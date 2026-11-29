// Package workspace loads and validates the complete OAF configuration of a
// repository checkout.
package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/glob"
	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/profile"
	"github.com/TheBeeMaster/OAF/packages/engine/skills"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/packages/engine/version"
	builtinSkills "github.com/TheBeeMaster/OAF/skills"
)

// Conventional locations within a consuming repository.
const (
	Dir             = ".agent-framework"
	ManifestPath    = Dir + "/project.yaml"
	LocalProfiles   = Dir + "/profiles"
	DefaultLockfile = Dir + "/skills.lock.yaml"
	DefaultExcDir   = Dir + "/exceptions"
)

// maxFiles bounds repository walking for applicability detection.
const maxFiles = 200000

// ErrNoManifest is returned when the repository has not adopted OAF.
var ErrNoManifest = errors.New("no " + ManifestPath + " found; the repository has not adopted OAF (run 'af init')")

// Workspace is a fully validated configuration.
type Workspace struct {
	Root           string            `json:"root"`
	Project        *types.Project    `json:"project"`
	Profiles       *profile.Resolved `json:"profiles"`
	Policy         *policy.Effective `json:"policy"`
	RequiredChecks []RequiredCheck   `json:"requiredChecks"`
	Skills         []SkillRef        `json:"skills"`
	Exceptions     []types.Exception `json:"exceptions"`
	Warnings       []string          `json:"warnings"`
	Registry       *profile.Registry `json:"-"`
	Builtin        *policy.Builtin   `json:"-"`
}

// RequiredCheck is a check that must succeed for merge eligibility.
type RequiredCheck struct {
	ID       string   `json:"id"`
	Source   []string `json:"source"`
	Category string   `json:"category,omitempty"`
	Run      string   `json:"run,omitempty"`
}

// SkillRef is a resolved skill.
type SkillRef struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Digest string `json:"digest"`
}

// RequiredIDs returns the IDs of the required checks.
func (w *Workspace) RequiredIDs() []string {
	out := make([]string, len(w.RequiredChecks))
	for i, c := range w.RequiredChecks {
		out[i] = c.ID
	}
	return out
}

// Load reads and validates the configuration rooted at root. All problems
// across all documents are aggregated into a single *config.ValidationError.
func Load(root string) (*Workspace, error) {
	r, err := openRepo(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := readRepoFile(r, ManifestPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoManifest
	}
	if err != nil {
		return nil, err
	}
	var proj types.Project
	if err := config.Decode(config.KindProject, ManifestPath, data, &proj); err != nil {
		return nil, err
	}
	return FromProject(root, &proj)
}

// FromProject validates an already-decoded project manifest against root.
func FromProject(root string, proj *types.Project) (*Workspace, error) {
	w := &Workspace{Root: root, Project: proj}
	var probs []config.Problem
	add := func(err error) {
		var ve *config.ValidationError
		if errors.As(err, &ve) {
			probs = append(probs, ve.Problems...)
		} else if err != nil {
			probs = append(probs, config.Problem{Message: err.Error()})
		}
	}

	ok, err := version.Satisfies(version.Framework, proj.Framework.Version)
	switch {
	case err != nil:
		add(&config.ValidationError{Problems: []config.Problem{{File: ManifestPath, Location: "/framework/version", Message: err.Error()}}})
	case !ok:
		add(&config.ValidationError{Problems: []config.Problem{{File: ManifestPath, Location: "/framework/version",
			Message: fmt.Sprintf("this tool implements framework %s, which does not satisfy %q", version.Framework, proj.Framework.Version)}}})
	}

	reg, err := profile.Builtin()
	if err != nil {
		return nil, fmt.Errorf("builtin profiles are invalid: %w", err)
	}
	w.Registry = reg
	add(reg.AddLocalDir(filepath.Join(root, filepath.FromSlash(LocalProfiles))))

	resolved, err := profile.Compose(reg, proj.Profiles, proj.Commands)
	add(tagFile(err, ManifestPath))
	w.Profiles = resolved

	b, err := policy.LoadBuiltin()
	if err != nil {
		return nil, fmt.Errorf("builtin policy is invalid: %w", err)
	}
	w.Builtin = b
	eff, err := policy.Resolve(b, proj, resolved)
	add(tagFile(err, ManifestPath))
	w.Policy = eff

	for _, rr := range proj.Policy.RiskRules {
		for _, p := range rr.Paths {
			if err := glob.Validate(p); err != nil {
				add(&config.ValidationError{Problems: []config.Problem{{File: ManifestPath, Location: "/policy/riskRules", Message: fmt.Sprintf("invalid pattern %q: %v", p, err)}}})
			}
		}
	}

	var files []string
	if resolved != nil {
		files, err = listFiles(root)
		if err != nil {
			add(err)
		}
		for _, sel := range resolved.Profiles {
			if sel.ID == profile.BaseID {
				continue
			}
			p, _ := reg.Get(sel.ID)
			if p != nil && len(p.AppliesWhen.AnyFile) > 0 && !anyMatch(files, p.AppliesWhen.AnyFile, sel.Paths) {
				w.Warnings = append(w.Warnings, fmt.Sprintf("profile %q is selected but no files match its appliesWhen patterns", sel.ID))
			}
		}
	}

	if eff != nil && resolved != nil {
		w.RequiredChecks = requiredChecks(eff, resolved, files)
		known := map[string]bool{}
		for _, c := range resolved.Checks {
			known[c.ID] = true
		}
		for _, id := range eff.MandatoryChecks {
			if !known[id] {
				w.Warnings = append(w.Warnings, fmt.Sprintf("required check %q is not defined by any selected profile; CI must publish a check with this name", id))
			}
		}
	}

	if resolved != nil {
		sk, err := resolveSkills(root, proj, resolved)
		add(err)
		w.Skills = sk
	}

	exc, err := loadExceptions(root, proj)
	add(err)
	w.Exceptions = exc

	if len(probs) > 0 {
		return w, &config.ValidationError{Problems: probs}
	}
	return w, nil
}

func tagFile(err error, file string) error {
	var ve *config.ValidationError
	if errors.As(err, &ve) {
		for i := range ve.Problems {
			if ve.Problems[i].File == "" {
				ve.Problems[i].File = file
			}
		}
	}
	return err
}

func requiredChecks(eff *policy.Effective, resolved *profile.Resolved, files []string) []RequiredCheck {
	byID := map[string]*RequiredCheck{}
	for _, id := range eff.MandatoryChecks {
		byID[id] = &RequiredCheck{ID: id, Source: []string{"policy"}}
	}
	for _, c := range resolved.Checks {
		if !c.Mandatory {
			continue
		}
		if c.AppliesWhen != nil && !c.AppliesWhen.Always && len(c.AppliesWhen.AnyFile) > 0 &&
			!anyMatch(files, c.AppliesWhen.AnyFile, c.Paths) {
			continue
		}
		rc, ok := byID[c.ID]
		if !ok {
			rc = &RequiredCheck{ID: c.ID}
			byID[c.ID] = rc
		}
		for _, f := range c.From {
			rc.Source = append(rc.Source, "profile:"+f)
		}
		rc.Category, rc.Run = c.Category, c.Run
	}
	out := make([]RequiredCheck, 0, len(byID))
	for _, v := range byID {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func anyMatch(files, patterns, scope []string) bool {
	for _, f := range files {
		if len(scope) > 0 && !glob.MatchAny(scope, f) {
			continue
		}
		if glob.MatchAny(patterns, f) {
			return true
		}
	}
	return false
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, "vendor": true, ".venv": true, "venv": true, "__pycache__": true, ".terraform": true, "dist": true, "build": true, "target": true}

func listFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		if len(out) > maxFiles {
			return fmt.Errorf("repository has more than %d files; applicability detection aborted", maxFiles)
		}
		return nil
	})
	return out, err
}

func resolveSkills(root string, proj *types.Project, resolved *profile.Resolved) ([]SkillRef, error) {
	var probs []config.Problem
	available := map[string]SkillRef{}
	builtin, bprobs, err := skills.LoadAll(builtinSkills.FS, ".", true)
	if err != nil {
		return nil, err
	}
	for id, p := range bprobs {
		probs = append(probs, config.Problem{File: "builtin:skills/" + id, Message: strings.Join(p, "; ")})
	}
	for _, s := range builtin {
		available[s.ID] = SkillRef{ID: s.ID, Source: "builtin", Digest: s.Digest}
	}
	var repo *os.Root
	if len(proj.Skills.Local) > 0 {
		r, err := openRepo(root)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		repo = r
	}
	for _, dir := range proj.Skills.Local {
		clean, err := repoRel(dir)
		if err != nil {
			probs = append(probs, config.Problem{File: ManifestPath, Location: "/skills/local", Message: err.Error()})
			continue
		}
		if _, err := repo.Stat(filepath.FromSlash(clean)); err != nil {
			msg := fmt.Sprintf("local skills directory %q does not exist", dir)
			if !errors.Is(err, fs.ErrNotExist) {
				msg = fmt.Sprintf("local skills directory %q cannot be read: %v", dir, err)
			}
			probs = append(probs, config.Problem{File: ManifestPath, Location: "/skills/local", Message: msg})
			continue
		}
		sub, err := subFS(repo, clean)
		if err != nil {
			probs = append(probs, config.Problem{File: dir, Message: err.Error()})
			continue
		}
		local, lprobs, err := skills.LoadAll(sub, ".", false)
		if err != nil {
			probs = append(probs, config.Problem{File: dir, Message: err.Error()})
			continue
		}
		for id, p := range lprobs {
			probs = append(probs, config.Problem{File: path.Join(dir, id, "SKILL.md"), Message: strings.Join(p, "; ")})
		}
		for _, s := range local {
			lid := "local/" + s.ID
			available[lid] = SkillRef{ID: lid, Source: "local:" + path.Join(dir, s.ID), Digest: s.Digest}
		}
	}
	want := map[string]bool{}
	inherit := proj.Skills.InheritFromProfiles == nil || *proj.Skills.InheritFromProfiles
	if inherit {
		for _, s := range resolved.Skills {
			want[s] = true
		}
	}
	for _, s := range proj.Skills.Include {
		want[s] = true
	}
	for id := range available {
		if strings.HasPrefix(id, "local/") {
			want[id] = true
		}
	}
	var out []SkillRef
	for id := range want {
		ref, ok := available[id]
		if !ok {
			probs = append(probs, config.Problem{File: ManifestPath, Location: "/skills", Message: fmt.Sprintf("skill %q is not available (remote skills must be pinned in %s)", id, DefaultLockfile)})
			continue
		}
		out = append(out, ref)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(probs) > 0 {
		return out, &config.ValidationError{Problems: probs}
	}
	return out, nil
}

func loadExceptions(root string, proj *types.Project) ([]types.Exception, error) {
	dir := proj.Policy.ExceptionsDir
	if dir == "" {
		dir = DefaultExcDir
	}
	clean, err := repoRel(dir)
	if err != nil {
		return nil, &config.ValidationError{Problems: []config.Problem{{File: ManifestPath, Location: "/policy/exceptionsDir", Message: err.Error()}}}
	}
	repo, err := openRepo(root)
	if err != nil {
		return nil, err
	}
	defer repo.Close()
	entries, err := fs.ReadDir(repo.FS(), clean)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []types.Exception
	var probs []config.Problem
	ids := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !(strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml")) {
			continue
		}
		rel := path.Join(dir, e.Name())
		data, err := readRepoFile(repo, path.Join(clean, e.Name()))
		if err != nil {
			return nil, err
		}
		var ex types.Exception
		if err := config.Decode(config.KindException, rel, data, &ex); err != nil {
			var ve *config.ValidationError
			if errors.As(err, &ve) {
				probs = append(probs, ve.Problems...)
				continue
			}
			return nil, err
		}
		if ids[ex.Metadata.ID] {
			probs = append(probs, config.Problem{File: rel, Location: "/metadata/id", Message: "duplicate exception id " + ex.Metadata.ID})
			continue
		}
		ids[ex.Metadata.ID] = true
		if strings.EqualFold(ex.Owner, ex.Approver) {
			probs = append(probs, config.Problem{File: rel, Location: "/approver", Message: "an exception must be approved by someone other than its owner"})
			continue
		}
		out = append(out, ex)
	}
	if len(probs) > 0 {
		return out, &config.ValidationError{Problems: probs}
	}
	return out, nil
}
