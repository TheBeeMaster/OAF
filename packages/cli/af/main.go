// Command af is the Open Agent Framework reference CLI.
//
// It is optional: every protocol operation is also possible with git, the
// GitHub web UI or the gh CLI. Exit codes are stable (see docs/cli.md):
//
//	0  success / eligible / valid
//	1  negative result: validation failed, not eligible, nothing found
//	2  usage error
//	3  environment or runtime error (I/O, network, authentication)
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/version"
)

// Exit codes.
const (
	ExitOK       = 0
	ExitNegative = 1
	ExitUsage    = 2
	ExitRuntime  = 3
)

type command struct {
	name    string
	summary string
	run     func(env *Env, args []string) int
}

// Env carries process I/O so commands are testable.
type Env struct {
	Stdout io.Writer
	Stderr io.Writer
	Dir    string
}

var commands []command

func init() {
	commands = []command{
		{"version", "Print tool and specification versions", cmdVersion},
		{"validate", "Validate .agent-framework configuration", cmdValidate},
		{"init", "Adopt the framework in a repository (idempotent; --dry-run)", cmdInit},
		{"doctor", "Check local configuration and GitHub enforcement settings", cmdDoctor},
		{"enforcement", "Print enforcement setup steps and JSON (steps, ruleset, event-policy); never applies them", cmdEnforcement},
		{"profiles", "List or show profiles (list, show <id>)", cmdProfiles},
		{"policy", "Resolve policy (requirements, classify, evaluate)", cmdPolicy},
		{"pr", "Pull request helpers (evidence, validate)", cmdPR},
		{"work", "Discover and claim work (list, next, claim, release)", cmdWork},
		{"review", "Find review work (next)", cmdReview},
		{"skills", "List and verify skills (list, verify)", cmdSkills},
		{"claims", "Trusted automation: handle commands and reconcile leases", cmdClaims},
	}
}

func main() {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "af:", err)
		os.Exit(ExitRuntime)
	}
	os.Exit(Run(&Env{Stdout: os.Stdout, Stderr: os.Stderr, Dir: wd}, os.Args[1:]))
}

// Run executes the CLI.
func Run(env *Env, args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(env.Stdout)
		if len(args) == 0 {
			return ExitUsage
		}
		return ExitOK
	}
	for _, c := range commands {
		if c.name == args[0] {
			return c.run(env, args[1:])
		}
	}
	fmt.Fprintf(env.Stderr, "af: unknown command %q\n\n", args[0])
	usage(env.Stderr)
	return ExitUsage
}

func usage(w io.Writer) {
	fmt.Fprintf(w, "af - Open Agent Framework reference CLI (spec %s)\n\nUsage: af <command> [flags]\n\nCommands:\n", version.Framework)
	for _, c := range commands {
		fmt.Fprintf(w, "  %-10s %s\n", c.name, c.summary)
	}
	fmt.Fprintln(w, "\nRun 'af <command> -h' for command flags. Exit codes: 0 ok, 1 negative result, 2 usage, 3 runtime error.")
}

func newFlags(env *Env, name string) *flag.FlagSet {
	fs := flag.NewFlagSet("af "+name, flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	return fs
}

// parse parses flags, mapping errors to exit codes. It returns -1 to continue.
func parse(fs *flag.FlagSet, args []string) int {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}
	return -1
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// reportErr prints an error and maps it to an exit code.
func reportErr(env *Env, asJSON bool, err error) int {
	var ve *config.ValidationError
	if errors.As(err, &ve) {
		if asJSON {
			writeJSON(env.Stdout, map[string]any{"valid": false, "problems": ve.Problems})
		} else {
			fmt.Fprintf(env.Stderr, "configuration is invalid (%d problem(s)):\n", len(ve.Problems))
			for _, p := range ve.Problems {
				fmt.Fprintln(env.Stderr, "  -", p.String())
			}
		}
		return ExitNegative
	}
	if asJSON {
		writeJSON(env.Stdout, map[string]any{"error": err.Error()})
	} else {
		fmt.Fprintln(env.Stderr, "af:", err)
	}
	return ExitRuntime
}

func cmdVersion(env *Env, args []string) int {
	fs := newFlags(env, "version")
	asJSON := fs.Bool("json", false, "machine-readable output")
	if c := parse(fs, args); c >= 0 {
		return c
	}
	if *asJSON {
		writeJSON(env.Stdout, map[string]string{"tool": version.Tool, "specification": version.Framework, "apiVersion": "framework/v1alpha1"})
	} else {
		fmt.Fprintf(env.Stdout, "af %s (specification %s, framework/v1alpha1)\n", version.Tool, version.Framework)
	}
	return ExitOK
}

var remoteRE = regexp.MustCompile(`github\.com[:/]([A-Za-z0-9-]+)/([A-Za-z0-9._-]+?)(?:\.git)?$`)

// resolveRepo returns owner/name from the flag, GITHUB_REPOSITORY, or the origin remote.
func resolveRepo(dir, flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	if r := os.Getenv("GITHUB_REPOSITORY"); r != "" {
		return r, nil
	}
	cmd := exec.Command("git", "-C", dir, "remote", "get-url", "origin") // #nosec G204 -- fixed git binary with an argument list, no shell; dir is the operator's --dir
	out, err := cmd.Output()
	if err == nil {
		if m := remoteRE.FindStringSubmatch(strings.TrimSpace(string(out))); m != nil {
			return m[1] + "/" + m[2], nil
		}
	}
	return "", errors.New("cannot determine repository: pass --repo owner/name")
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func subcommand(env *Env, group string, args []string, subs map[string]func(*Env, []string) int) int {
	if len(args) == 0 || subs[args[0]] == nil {
		fmt.Fprintf(env.Stderr, "usage: af %s <%s>\n", group, strings.Join(sortedMapKeys(subs), "|"))
		return ExitUsage
	}
	return subs[args[0]](env, args[1:])
}
