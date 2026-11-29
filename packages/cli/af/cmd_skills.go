package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/skills"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/packages/engine/workspace"
	builtinSkills "github.com/TheBeeMaster/OAF/skills"
)

func cmdSkills(env *Env, args []string) int {
	return subcommand(env, "skills", args, map[string]func(*Env, []string) int{
		"list":   skillsList,
		"verify": skillsVerify,
		"lock":   skillsLock,
	})
}

func skillsList(env *Env, args []string) int {
	fs := newFlags(env, "skills list")
	dir := fs.String("dir", env.Dir, "repository root")
	all := fs.Bool("builtin", false, "list all built-in skills instead of the project's resolved skills")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	builtin, probs, err := skills.LoadAll(builtinSkills.FS, ".", true)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	if len(probs) > 0 {
		return reportErr(env, *asJSON, skillProblems(probs, "builtin:skills/"))
	}
	desc := map[string]string{}
	for _, s := range builtin {
		desc[s.ID] = s.Description
	}
	var refs []workspace.SkillRef
	if *all {
		for _, s := range builtin {
			refs = append(refs, workspace.SkillRef{ID: s.ID, Source: "builtin", Digest: s.Digest})
		}
	} else {
		w, err := workspace.Load(*dir)
		if err != nil {
			return reportErr(env, *asJSON, err)
		}
		refs = w.Skills
	}
	if *asJSON {
		type row struct {
			workspace.SkillRef
			Description string `json:"description,omitempty"`
		}
		var rows []row
		for _, r := range refs {
			rows = append(rows, row{r, desc[r.ID]})
		}
		writeJSON(env.Stdout, rows)
		return ExitOK
	}
	for _, r := range refs {
		d := desc[r.ID]
		if i := strings.Index(d, ". "); i > 0 {
			d = d[:i+1]
		}
		fmt.Fprintf(env.Stdout, "%-36s %-8s %s\n", r.ID, strings.SplitN(r.Source, ":", 2)[0], d)
	}
	return ExitOK
}

func skillProblems(probs map[string][]string, prefix string) error {
	var ps []config.Problem
	for _, id := range sortedMapKeys(probs) {
		ps = append(ps, config.Problem{File: prefix + id + "/SKILL.md", Message: strings.Join(probs[id], "; ")})
	}
	return &config.ValidationError{Problems: ps}
}

// skillsVerify checks the lockfile against the resolved skills. Every
// resolved skill MUST be locked with a matching digest, and every locked
// entry MUST still resolve. Remote entries cannot yet be fetched by the
// reference CLI, so they fail verification (fail closed).
func skillsVerify(env *Env, args []string) int {
	fs := newFlags(env, "skills verify")
	dir := fs.String("dir", env.Dir, "repository root")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	w, err := workspace.Load(*dir)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	lockPath := w.Project.Skills.Lockfile
	if lockPath == "" {
		lockPath = workspace.DefaultLockfile
	}
	data, err := os.ReadFile(filepath.Join(*dir, filepath.FromSlash(lockPath)))
	if errors.Is(err, os.ErrNotExist) {
		return reportErr(env, *asJSON, &config.ValidationError{Problems: []config.Problem{{File: lockPath, Message: "lockfile missing; run 'af skills lock'"}}})
	}
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	var lock types.Lock
	if err := config.Decode(config.KindLock, lockPath, data, &lock); err != nil {
		return reportErr(env, *asJSON, err)
	}
	resolved := map[string]workspace.SkillRef{}
	for _, s := range w.Skills {
		resolved[s.ID] = s
	}
	var probs []config.Problem
	locked := map[string]bool{}
	for _, e := range lock.Entries {
		locked[e.ID] = true
		if strings.HasPrefix(e.Source, "github:") {
			probs = append(probs, config.Problem{File: lockPath, Message: fmt.Sprintf("%s: remote skill verification is not implemented in this release; refusing to trust it", e.ID)})
			continue
		}
		r, ok := resolved[e.ID]
		switch {
		case !ok:
			probs = append(probs, config.Problem{File: lockPath, Message: fmt.Sprintf("%s: locked but no longer resolved", e.ID)})
		case r.Source != e.Source:
			probs = append(probs, config.Problem{File: lockPath, Message: fmt.Sprintf("%s: source %s does not match locked %s", e.ID, r.Source, e.Source)})
		case r.Digest != e.Digest:
			probs = append(probs, config.Problem{File: lockPath, Message: fmt.Sprintf("%s: content digest %s does not match locked %s", e.ID, r.Digest, e.Digest)})
		}
	}
	for _, s := range w.Skills {
		if !locked[s.ID] {
			probs = append(probs, config.Problem{File: lockPath, Message: fmt.Sprintf("%s: resolved but not locked", s.ID)})
		}
	}
	if len(probs) > 0 {
		return reportErr(env, *asJSON, &config.ValidationError{Problems: probs})
	}
	if *asJSON {
		writeJSON(env.Stdout, map[string]any{"verified": true, "entries": len(lock.Entries)})
	} else {
		fmt.Fprintf(env.Stdout, "%d skill(s) verified against %s\n", len(lock.Entries), lockPath)
	}
	return ExitOK
}

func skillsLock(env *Env, args []string) int {
	fs := newFlags(env, "skills lock")
	dir := fs.String("dir", env.Dir, "repository root")
	dry := fs.Bool("dry-run", false, "print the lockfile without writing")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	w, err := workspace.Load(*dir)
	if err != nil {
		return reportErr(env, false, err)
	}
	b := renderLock(w)
	if *dry {
		_, _ = env.Stdout.Write(b)
		return ExitOK
	}
	p := filepath.Join(*dir, filepath.FromSlash(workspace.DefaultLockfile))
	if err := os.WriteFile(p, b, 0o644); err != nil { // #nosec G306 -- the lockfile is checked in and read by everyone; 0644 is the normal mode
		return reportErr(env, false, err)
	}
	fmt.Fprintf(env.Stdout, "wrote %s (%d skills)\n", workspace.DefaultLockfile, len(w.Skills))
	return ExitOK
}
