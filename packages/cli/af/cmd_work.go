package main

import (
	"context"
	"fmt"
	"strconv"

	gh "github.com/TheBeeMaster/OAF/packages/engine/github"
	"github.com/TheBeeMaster/OAF/packages/engine/work"
)

type workFlags struct {
	dir, repo, me     string
	restricted, human bool
	asJSON            bool
}

func discover(env *Env, wf workFlags) (*work.Result, int) {
	repo, err := resolveRepo(wf.dir, wf.repo)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return nil, ExitUsage
	}
	owner, name, err := gh.SplitRepo(repo)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return nil, ExitUsage
	}
	c, err := gh.NewFromEnv(true)
	if err != nil {
		return nil, reportErr(env, wf.asJSON, err)
	}
	ctx := context.Background()
	me := wf.me
	if me == "" {
		if me, err = c.Viewer(ctx); err != nil {
			return nil, reportErr(env, wf.asJSON, fmt.Errorf("determine identity (pass --me): %w", err))
		}
	}
	issues, err := c.DiscoveryIssues(ctx, owner, name)
	if err != nil {
		return nil, reportErr(env, wf.asJSON, err)
	}
	pulls, err := c.DiscoveryPulls(ctx, owner, name, me)
	if err != nil {
		return nil, reportErr(env, wf.asJSON, err)
	}
	broken, err := c.DefaultBranchFailures(ctx, owner, name)
	if err != nil {
		return nil, reportErr(env, wf.asJSON, err)
	}
	res := work.Discover(issues, pulls, broken, work.Options{Me: me, IncludeRestricted: wf.restricted, Human: wf.human})
	return &res, ExitOK
}

func addWorkFlags(env *Env, name string) (*workFlags, func([]string) int) {
	fs := newFlags(env, name)
	wf := &workFlags{}
	fs.StringVar(&wf.dir, "dir", env.Dir, "repository root")
	fs.StringVar(&wf.repo, "repo", "", "owner/name (default: GITHUB_REPOSITORY or origin remote)")
	fs.StringVar(&wf.me, "me", "", "your GitHub login (default: the authenticated user)")
	fs.BoolVar(&wf.restricted, "include-restricted", false, "include agent:restricted items (only when a maintainer authorised you)")
	fs.BoolVar(&wf.human, "human", false, "you are a human contributor; agent:* restrictions do not apply")
	fs.BoolVar(&wf.asJSON, "json", false, "machine-readable output")
	return wf, func(args []string) int { return parse(fs, args) }
}

func printItems(env *Env, items []work.Item) {
	for _, it := range items {
		ref := ""
		if it.Number > 0 {
			ref = "#" + strconv.Itoa(it.Number)
		}
		fmt.Fprintf(env.Stdout, "%-12s %-6s %-14s %s\n", it.TierName, ref, it.Kind, it.Title)
	}
}

func cmdWork(env *Env, args []string) int {
	return subcommand(env, "work", args, map[string]func(*Env, []string) int{
		"list": func(env *Env, args []string) int {
			wf, p := addWorkFlags(env, "work list")
			if c := p(args); c >= 0 {
				return c
			}
			res, code := discover(env, *wf)
			if res == nil {
				return code
			}
			if wf.asJSON {
				writeJSON(env.Stdout, res)
			} else {
				printItems(env, res.Items)
				fmt.Fprintf(env.Stdout, "\n%d eligible, %d excluded (use --json for reasons)\n", len(res.Items), len(res.Excluded))
			}
			if len(res.Items) == 0 {
				return ExitNegative
			}
			return ExitOK
		},
		"next": func(env *Env, args []string) int { return workNext(env, args, "") },
		"claim": func(env *Env, args []string) int {
			return postCommand(env, "work claim", "/claim", args)
		},
		"release": func(env *Env, args []string) int {
			return postCommand(env, "work release", "/release", args)
		},
		"heartbeat": func(env *Env, args []string) int {
			return postCommand(env, "work heartbeat", "/heartbeat", args)
		},
	})
}

func cmdReview(env *Env, args []string) int {
	return subcommand(env, "review", args, map[string]func(*Env, []string) int{
		"next": func(env *Env, args []string) int { return workNext(env, args, "review") },
	})
}

func workNext(env *Env, args []string, kind string) int {
	wf, p := addWorkFlags(env, "work next")
	if c := p(args); c >= 0 {
		return c
	}
	res, code := discover(env, *wf)
	if res == nil {
		return code
	}
	for _, it := range res.Items {
		if kind != "" && it.Kind != kind {
			continue
		}
		if wf.asJSON {
			writeJSON(env.Stdout, it)
		} else {
			printItems(env, []work.Item{it})
		}
		return ExitOK
	}
	if wf.asJSON {
		writeJSON(env.Stdout, nil)
	} else {
		fmt.Fprintln(env.Stdout, "no eligible work")
	}
	return ExitNegative
}

// postCommand posts a claim-protocol command comment. The trusted
// automation processes it and replies with an acknowledgement.
func postCommand(env *Env, name, command string, args []string) int {
	fs := newFlags(env, name)
	dir := fs.String("dir", env.Dir, "repository root")
	repo := fs.String("repo", "", "owner/name")
	dry := fs.Bool("dry-run", false, "print the action without posting")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	if fs.NArg() < 1 {
		fmt.Fprintf(env.Stderr, "usage: af %s <issue-number> [lease-id]\n", name)
		return ExitUsage
	}
	n, err := strconv.Atoi(fs.Arg(0))
	if err != nil || n <= 0 {
		fmt.Fprintln(env.Stderr, "issue number must be a positive integer")
		return ExitUsage
	}
	body := command
	if fs.NArg() > 1 {
		body += " " + fs.Arg(1)
	}
	r, err := resolveRepo(*dir, *repo)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return ExitUsage
	}
	if *dry {
		fmt.Fprintf(env.Stdout, "dry-run: would comment %q on %s#%d\n", body, r, n)
		return ExitOK
	}
	owner, nm, err := gh.SplitRepo(r)
	if err != nil {
		fmt.Fprintln(env.Stderr, "af:", err)
		return ExitUsage
	}
	c, err := gh.NewFromEnv(true)
	if err != nil {
		return reportErr(env, false, err)
	}
	if err := c.CreateIssueComment(context.Background(), owner, nm, n, body); err != nil {
		return reportErr(env, false, err)
	}
	fmt.Fprintf(env.Stdout, "posted %q on %s#%d; wait for the acknowledgement comment before starting work\n", body, r, n)
	return ExitOK
}
