package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v4"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
	"github.com/TheBeeMaster/OAF/packages/engine/glob"
	"github.com/TheBeeMaster/OAF/packages/engine/profile"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/packages/engine/workspace"
	"github.com/TheBeeMaster/OAF/templates"
)

var (
	shaRE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	nameRE = regexp.MustCompile(`[^a-z0-9._-]+`)
)

const (
	agentsBegin = "<!-- oaf:begin"
	agentsEnd   = "<!-- oaf:end -->"
)

type initAction struct {
	Path   string `json:"path"`
	Action string `json:"action"` // create, update, unchanged, skip
	Note   string `json:"note,omitempty"`
	data   []byte
}

type initData struct {
	Name          string
	Profiles      []string
	Maintainers   []string
	Owners        string
	Commands      map[string]string
	FrameworkRef  string
	FrameworkRepo string
	DefaultBranch string
}

func cmdInit(env *Env, args []string) int {
	fs := newFlags(env, "init")
	dir := fs.String("dir", env.Dir, "repository root")
	name := fs.String("name", "", "project name (default: directory name)")
	profilesFlag := fs.String("profiles", "", "comma-separated profile IDs (default: auto-detect)")
	maintainers := fs.String("maintainers", "", "comma-separated maintainer logins (default: repository owner)")
	commandsFlag := fs.String("commands", "", "explicit commands, e.g. \"test=make test,lint=make lint\"")
	ref := fs.String("framework-ref", "", "framework commit SHA, or a branch or tag resolved to its current SHA, to pin workflows to (workflows are skipped without it)")
	frameworkRepo := fs.String("framework-repo", "TheBeeMaster/OAF", "framework repository")
	branch := fs.String("default-branch", "", "default branch (default: detected, else main)")
	labels := fs.Bool("labels", false, "create or update the managed labels on GitHub")
	repo := fs.String("repo", "", "owner/name for --labels")
	dry := fs.Bool("dry-run", false, "show what would change without writing")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	var notes []string
	if *ref != "" && !shaRE.MatchString(*ref) {
		// Branches and tags are mutable, so resolve them once and pin the SHA.
		c, err := gh.NewFromEnv(true)
		if err == nil {
			var sha string
			sha, err = resolveFrameworkRef(context.Background(), c, *frameworkRepo, *ref)
			if err == nil {
				notes = append(notes, fmt.Sprintf("pinned --framework-ref %s to %s", *ref, sha))
				*ref = sha
			}
		}
		if err != nil {
			fmt.Fprintf(env.Stderr, "af: %v\naf: pass a full 40-character commit SHA instead\n", err)
			return ExitUsage
		}
	}

	d := initData{Name: *name, FrameworkRef: *ref, FrameworkRepo: *frameworkRepo, DefaultBranch: *branch, Commands: map[string]string{}}
	if d.Name == "" {
		abs, _ := filepath.Abs(*dir)
		d.Name = strings.Trim(nameRE.ReplaceAllString(strings.ToLower(filepath.Base(abs)), "-"), "-._")
		if d.Name == "" {
			d.Name = "project"
		}
	}
	if d.DefaultBranch == "" {
		d.DefaultBranch = detectDefaultBranch(*dir)
	}
	for _, kv := range splitList(*commandsFlag) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			fmt.Fprintf(env.Stderr, "af: invalid --commands entry %q\n", kv)
			return ExitUsage
		}
		d.Commands[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	d.Maintainers = splitList(*maintainers)
	if len(d.Maintainers) == 0 {
		if r, err := resolveRepo(*dir, *repo); err == nil {
			owner := strings.Split(r, "/")[0]
			// CODEOWNERS needs user logins: an organisation login is not one.
			kind := ""
			if c, err := gh.NewFromEnv(true); err == nil {
				kind, _ = accountType(context.Background(), c, owner)
			}
			switch kind {
			case "Organization":
				fmt.Fprintf(env.Stderr, "af: the repository owner %s is an organisation; pass --maintainers with user logins\n", owner)
				return ExitUsage
			case "User":
			default:
				notes = append(notes, fmt.Sprintf("could not confirm that %s is a user account; check .github/CODEOWNERS", owner))
			}
			d.Maintainers = []string{owner}
		}
	}
	if len(d.Maintainers) == 0 {
		fmt.Fprintln(env.Stderr, "af: cannot determine maintainers; pass --maintainers")
		return ExitUsage
	}
	owners := make([]string, len(d.Maintainers))
	for i, m := range d.Maintainers {
		owners[i] = "@" + m
	}
	d.Owners = strings.Join(owners, " ")

	reg, err := profile.Builtin()
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	if *profilesFlag != "" {
		d.Profiles = splitList(*profilesFlag)
	} else {
		d.Profiles = detectProfiles(*dir, reg)
	}

	var actions []initAction
	add := func(a initAction) { actions = append(actions, a) }

	// Manifest: render, then validate before writing anything.
	manifest, err := render("agent-framework/project.yaml.tmpl", d)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	mpath := filepath.Join(*dir, filepath.FromSlash(workspace.ManifestPath))
	existing, readErr := os.ReadFile(mpath) // #nosec G304 -- reads the manifest under the operator's --dir
	var proj types.Project
	if readErr == nil {
		add(initAction{Path: workspace.ManifestPath, Action: "skip", Note: "exists; not modified"})
		if err := config.Decode(config.KindProject, workspace.ManifestPath, existing, &proj); err != nil {
			return reportErr(env, *asJSON, err)
		}
	} else {
		if err := config.Decode(config.KindProject, workspace.ManifestPath, manifest, &proj); err != nil {
			return reportErr(env, *asJSON, err)
		}
		add(initAction{Path: workspace.ManifestPath, Action: "create", data: manifest, Note: "profiles: " + strings.Join(d.Profiles, ", ")})
	}
	w, err := workspace.FromProject(*dir, &proj)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af: the generated configuration does not validate; adjust --profiles or --commands:")
		return reportErr(env, *asJSON, err)
	}

	// Skills lockfile.
	lock := renderLock(w)
	add(fileAction(*dir, workspace.DefaultLockfile, lock))

	// AGENTS.md: preserve existing instructions; manage only the marked section.
	section, err := render("AGENTS.md.tmpl", d)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	add(agentsActionBytes(*dir, section))

	// GitHub scaffolding.
	for _, t := range []struct{ src, dst string }{
		{"github/pull_request_template.md", ".github/pull_request_template.md"},
		{"github/ISSUE_TEMPLATE/work-item.yml", ".github/ISSUE_TEMPLATE/work-item.yml"},
		{"github/ISSUE_TEMPLATE/bug.yml", ".github/ISSUE_TEMPLATE/bug.yml"},
		{"github/ISSUE_TEMPLATE/config.yml", ".github/ISSUE_TEMPLATE/config.yml"},
		{"github/CODEOWNERS.tmpl", ".github/CODEOWNERS"},
	} {
		b, err := render(t.src, d)
		if err != nil {
			return reportErr(env, *asJSON, err)
		}
		a := fileAction(*dir, t.dst, b)
		if a.Action == "update" {
			a.Action, a.Note, a.data = "skip", "exists; not modified", nil
		}
		add(a)
	}
	for _, wf := range []string{"oaf.yml", "oaf-gate.yml", "oaf-commands.yml"} {
		dst := ".github/workflows/" + wf
		if d.FrameworkRef == "" {
			add(initAction{Path: dst, Action: "skip", Note: "pass --framework-ref main (or a commit SHA) to generate pinned workflows"})
			continue
		}
		b, err := render("github/workflows/"+wf+".tmpl", d)
		if err != nil {
			return reportErr(env, *asJSON, err)
		}
		a := fileAction(*dir, dst, b)
		if a.Action == "update" {
			a.Action, a.Note, a.data = "skip", "exists; not modified (review the template diff manually)", nil
		}
		add(a)
	}

	if !*dry {
		for _, a := range actions {
			if a.Action != "create" && a.Action != "update" {
				continue
			}
			p := filepath.Join(*dir, filepath.FromSlash(a.Path))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil { // #nosec G301 -- repository directories that are checked in; 0755 is the normal mode
				return reportErr(env, *asJSON, err)
			}
			if err := os.WriteFile(p, a.data, 0o644); err != nil { // #nosec G306 -- repository files that are checked in and read by everyone; 0644 is the normal mode
				return reportErr(env, *asJSON, err)
			}
		}
	}

	var labelResults []string
	if *labels {
		res, code := applyLabels(env, *dir, *repo, *dry)
		if code != ExitOK {
			return code
		}
		labelResults = res
	}

	if *asJSON {
		writeJSON(env.Stdout, map[string]any{"dryRun": *dry, "frameworkRef": d.FrameworkRef, "actions": actions, "labels": labelResults, "warnings": w.Warnings, "notes": notes})
		return ExitOK
	}
	for _, n := range notes {
		fmt.Fprintln(env.Stdout, "note:", n)
	}
	prefix := ""
	if *dry {
		prefix = "dry-run: "
	}
	for _, a := range actions {
		note := ""
		if a.Note != "" {
			note = " (" + a.Note + ")"
		}
		fmt.Fprintf(env.Stdout, "%s%-9s %s%s\n", prefix, a.Action, a.Path, note)
	}
	for _, l := range labelResults {
		fmt.Fprintf(env.Stdout, "%slabel     %s\n", prefix, l)
	}
	for _, warn := range w.Warnings {
		fmt.Fprintln(env.Stdout, "warning:", warn)
	}
	if d.FrameworkRef == "" {
		fmt.Fprintln(env.Stdout, "\nNo workflows were generated: rerun with --framework-ref main (or a commit SHA) to add the checks, the trusted gate and the claim handler.")
	}
	r, _ := resolveRepo(*dir, *repo)
	fmt.Fprintln(env.Stdout, "\n"+enforcementSteps(r))
	return ExitOK
}

func render(name string, d initData) ([]byte, error) {
	src, err := fs.ReadFile(templates.FS, name)
	if err != nil {
		return nil, err
	}
	t, err := template.New(path.Base(name)).Option("missingkey=error").Parse(string(src))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fileAction(root, rel string, want []byte) initAction {
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) // #nosec G304 -- reads files af itself manages under the operator's --dir
	switch {
	case err != nil:
		return initAction{Path: rel, Action: "create", data: want}
	case bytes.Equal(normaliseEOL(got), want):
		return initAction{Path: rel, Action: "unchanged"}
	default:
		return initAction{Path: rel, Action: "update", data: want}
	}
}

func normaliseEOL(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

func agentsActionBytes(root string, section []byte) initAction {
	p := filepath.Join(root, "AGENTS.md")
	got, err := os.ReadFile(p) // #nosec G304 -- reads AGENTS.md under the operator's --dir
	if err != nil {
		body := append([]byte("# Agent instructions\n\n"), section...)
		return initAction{Path: "AGENTS.md", Action: "create", data: body}
	}
	got = normaliseEOL(got)
	start := bytes.Index(got, []byte(agentsBegin))
	end := bytes.Index(got, []byte(agentsEnd))
	if start < 0 || end < start {
		out := append(bytes.TrimRight(got, "\n"), []byte("\n\n")...)
		out = append(out, section...)
		return initAction{Path: "AGENTS.md", Action: "update", data: out, Note: "appended OAF section; existing instructions preserved"}
	}
	end += len(agentsEnd)
	if end < len(got) && got[end] == '\n' {
		end++
	}
	if bytes.Equal(got[start:end], section) {
		return initAction{Path: "AGENTS.md", Action: "unchanged"}
	}
	out := append(append(append([]byte{}, got[:start]...), section...), got[end:]...)
	return initAction{Path: "AGENTS.md", Action: "update", data: out, Note: "refreshed OAF section"}
}

func renderLock(w *workspace.Workspace) []byte {
	var b strings.Builder
	b.WriteString("# Generated by `af init` / `af skills lock`. Verify with `af skills verify`.\n")
	b.WriteString("apiVersion: framework/v1alpha1\nkind: SkillsLock\nentries:\n")
	if len(w.Skills) == 0 {
		return []byte(strings.Replace(b.String(), "entries:\n", "entries: []\n", 1))
	}
	for _, s := range w.Skills {
		fmt.Fprintf(&b, "  - id: %s\n    source: %s\n    digest: %q\n", s.ID, s.Source, s.Digest)
	}
	return []byte(b.String())
}

func detectDefaultBranch(dir string) string {
	out, err := exec.Command("git", "-C", dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD").Output() // #nosec G204 -- fixed git binary with an argument list, no shell; dir is the operator's --dir
	if err == nil {
		if b := strings.TrimPrefix(strings.TrimSpace(string(out)), "origin/"); b != "" {
			return b
		}
	}
	return "main"
}

func detectProfiles(dir string, reg *profile.Registry) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor", ".venv", "venv", ".terraform", ".oaf-framework":
				return filepath.SkipDir
			}
			return nil
		}
		if rel, err := filepath.Rel(dir, p); err == nil {
			files = append(files, filepath.ToSlash(rel))
		}
		if len(files) > 50000 {
			return filepath.SkipAll
		}
		return nil
	})
	var out []string
	for _, id := range reg.IDs() {
		if id == profile.BaseID || id == "project-types/documentation" {
			continue
		}
		p, _ := reg.Get(id)
		for _, f := range files {
			if glob.MatchAny(p.AppliesWhen.AnyFile, f) {
				out = append(out, id)
				break
			}
		}
	}
	if len(out) == 0 {
		// A repository with no recognised code is treated as documentation.
		out = append(out, "project-types/documentation")
	}
	sort.Strings(out)
	return out
}

type labelDef struct {
	Name        string `yaml:"name"`
	Color       string `yaml:"color"`
	Description string `yaml:"description"`
}

func applyLabels(env *Env, dir, repoFlag string, dry bool) ([]string, int) {
	data, err := fs.ReadFile(templates.FS, "labels.yaml")
	if err != nil {
		return nil, reportErr(env, false, err)
	}
	var defs []labelDef
	if err := yaml.Unmarshal(data, &defs); err != nil {
		return nil, reportErr(env, false, err)
	}
	r, err := resolveRepo(dir, repoFlag)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return nil, ExitUsage
	}
	owner, name, err := gh.SplitRepo(r)
	if err != nil {
		return nil, reportErr(env, false, err)
	}
	if dry {
		var out []string
		for _, l := range defs {
			out = append(out, l.Name+" (would ensure)")
		}
		return out, ExitOK
	}
	c, err := gh.NewFromEnv(true)
	if err != nil {
		return nil, reportErr(env, false, err)
	}
	var out []string
	for _, l := range defs {
		res, err := c.EnsureLabel(context.Background(), owner, name, l.Name, l.Color, l.Description)
		if err != nil {
			return nil, reportErr(env, false, err)
		}
		out = append(out, l.Name+" ("+res+")")
	}
	return out, ExitOK
}
