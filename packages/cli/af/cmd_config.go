package main

import (
	"fmt"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/profile"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
	"github.com/TheBeeMaster/OAF/packages/engine/workspace"
)

func cmdValidate(env *Env, args []string) int {
	fs := newFlags(env, "validate")
	dir := fs.String("dir", env.Dir, "repository root")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	w, err := workspace.Load(*dir)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	if *asJSON {
		writeJSON(env.Stdout, map[string]any{"valid": true, "warnings": w.Warnings, "requiredChecks": w.RequiredIDs()})
		return ExitOK
	}
	fmt.Fprintf(env.Stdout, "configuration is valid: %s (preset %s, %d profile(s), %d required check(s))\n",
		w.Project.Metadata.Name, w.Policy.Preset, len(w.Profiles.Profiles), len(w.RequiredChecks))
	for _, warn := range w.Warnings {
		fmt.Fprintln(env.Stdout, "warning:", warn)
	}
	return ExitOK
}

func cmdProfiles(env *Env, args []string) int {
	return subcommand(env, "profiles", args, map[string]func(*Env, []string) int{
		"list": func(env *Env, args []string) int {
			fs := newFlags(env, "profiles list")
			asJSON := fs.Bool("json", false, "machine-readable output")
			if c := parse(fs, args); c >= 0 {
				return c
			}
			reg, err := profile.Builtin()
			if err != nil {
				return reportErr(env, *asJSON, err)
			}
			type row struct {
				ID, Version, Description, Source string
			}
			var rows []row
			for _, id := range reg.IDs() {
				p, _ := reg.Get(id)
				rows = append(rows, row{id, p.Metadata.Version, p.Metadata.Description, reg.Source(id)})
			}
			if *asJSON {
				writeJSON(env.Stdout, rows)
				return ExitOK
			}
			for _, r := range rows {
				fmt.Fprintf(env.Stdout, "%-30s %-7s %s\n", r.ID, r.Version, r.Description)
			}
			return ExitOK
		},
		"show": func(env *Env, args []string) int {
			fs := newFlags(env, "profiles show")
			if c := parse(fs, args); c >= 0 {
				return c
			}
			if fs.NArg() != 1 {
				fmt.Fprintln(env.Stderr, "usage: af profiles show <id>")
				return ExitUsage
			}
			reg, err := profile.Builtin()
			if err != nil {
				return reportErr(env, true, err)
			}
			p, ok := reg.Get(fs.Arg(0))
			if !ok {
				fmt.Fprintf(env.Stderr, "unknown profile %q\n", fs.Arg(0))
				return ExitNegative
			}
			writeJSON(env.Stdout, p)
			return ExitOK
		},
		"validate": func(env *Env, args []string) int {
			fs := newFlags(env, "profiles validate")
			dir := fs.String("dir", env.Dir, "repository root")
			asJSON := fs.Bool("json", false, "machine-readable output")
			if c := parse(fs, args); c >= 0 {
				return c
			}
			w, err := workspace.Load(*dir)
			if err != nil {
				return reportErr(env, *asJSON, err)
			}
			if *asJSON {
				writeJSON(env.Stdout, w.Profiles)
				return ExitOK
			}
			for _, s := range w.Profiles.Profiles {
				scope := "all paths"
				if len(s.Paths) > 0 {
					scope = strings.Join(s.Paths, ", ")
				}
				fmt.Fprintf(env.Stdout, "%-30s %-7s %s\n", s.ID, s.Version, scope)
			}
			fmt.Fprintln(env.Stdout, "profiles compose without conflicts")
			return ExitOK
		},
	})
}

func cmdPolicy(env *Env, args []string) int {
	return subcommand(env, "policy", args, map[string]func(*Env, []string) int{
		"requirements": policyRequirements,
		"classify":     policyClassify,
		"evaluate":     policyEvaluate,
	})
}

func policyRequirements(env *Env, args []string) int {
	fs := newFlags(env, "policy requirements")
	dir := fs.String("dir", env.Dir, "repository root")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	w, err := workspace.Load(*dir)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	cmds := map[string]string{}
	for k, v := range w.Profiles.Commands {
		cmds[k] = v.Value
	}
	if *asJSON {
		writeJSON(env.Stdout, map[string]any{
			"preset": w.Policy.Preset, "requiredChecks": w.RequiredChecks, "commands": cmds,
			"approvals": w.Policy.Approvals, "protectedPaths": w.Policy.ProtectedPaths,
			"defaultRisk": w.Policy.DefaultRisk, "blockSeverity": w.Policy.BlockSeverity,
			"requireLinkedIssue": w.Policy.RequireLinkedIssue, "maintainers": w.Policy.Maintainers,
			"securityReviewers": w.Policy.SecurityReviewers, "skills": w.Skills, "evidence": w.Profiles.Evidence,
		})
		return ExitOK
	}
	fmt.Fprintf(env.Stdout, "Preset: %s   Default risk: %s   Block severity: >= %s   Linked issue: %v\n\n",
		w.Policy.Preset, w.Policy.DefaultRisk, w.Policy.BlockSeverity, w.Policy.RequireLinkedIssue)
	fmt.Fprintln(env.Stdout, "Commands:")
	for _, k := range sortedMapKeys(cmds) {
		fmt.Fprintf(env.Stdout, "  %-10s %s\n", k, cmds[k])
	}
	fmt.Fprintln(env.Stdout, "\nRequired checks (must succeed on the evaluated commit):")
	for _, c := range w.RequiredChecks {
		fmt.Fprintf(env.Stdout, "  %-18s %-14s %s\n", c.ID, c.Category, c.Run)
	}
	fmt.Fprintln(env.Stdout, "\nApprovals by risk:")
	for _, r := range types.AllRisks {
		a := w.Policy.Approvals[r]
		fmt.Fprintf(env.Stdout, "  %-9s min %d, human %d, maintainer %v, security %v, automated reviewers %v\n",
			r, a.MinApprovals, a.HumanApprovals, a.MaintainerApproval, a.SecurityApproval, a.AllowAutomatedReviewers)
	}
	fmt.Fprintln(env.Stdout, "\nProtected paths (critical risk):")
	for _, p := range w.Policy.ProtectedPaths {
		fmt.Fprintln(env.Stdout, "  "+p)
	}
	return ExitOK
}

func policyClassify(env *Env, args []string) int {
	fs := newFlags(env, "policy classify")
	dir := fs.String("dir", env.Dir, "repository root (trusted configuration)")
	files := fs.String("files", "", "comma-separated changed paths")
	pr := fs.Int("pr", 0, "classify a pull request's changed files (requires GitHub access)")
	repo := fs.String("repo", "", "owner/name (default: GITHUB_REPOSITORY or origin remote)")
	claimed := fs.String("claimed-risk", "", "contributor-claimed risk (can only raise)")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	w, err := workspace.Load(*dir)
	if err != nil {
		return reportErr(env, *asJSON, err)
	}
	var changes []policy.FileChange
	truncated := false
	switch {
	case *pr > 0:
		facts, code := collectFacts(env, *dir, *repo, *pr, *asJSON)
		if facts == nil {
			return code
		}
		changes, truncated = facts.Files, facts.FilesTruncated
	case *files != "":
		for _, f := range splitList(*files) {
			changes = append(changes, policy.FileChange{Path: f})
		}
	default:
		fmt.Fprintln(env.Stderr, "usage: af policy classify (--files a,b | --pr N)")
		return ExitUsage
	}
	var cr types.Risk
	if *claimed != "" {
		if cr, err = types.ParseRisk(*claimed); err != nil {
			fmt.Fprintln(env.Stderr, err)
			return ExitUsage
		}
	}
	c := policy.Classify(w.Policy, changes, truncated, cr)
	if *asJSON {
		writeJSON(env.Stdout, c)
		return ExitOK
	}
	fmt.Fprintf(env.Stdout, "risk: %s\n", c.Risk)
	for _, r := range c.Reasons {
		fmt.Fprintln(env.Stdout, "  note:", r)
	}
	for _, f := range c.Files {
		fmt.Fprintf(env.Stdout, "  %-9s %s  [%s]\n", f.Risk, f.Path, strings.Join(f.Reasons, "; "))
	}
	return ExitOK
}
