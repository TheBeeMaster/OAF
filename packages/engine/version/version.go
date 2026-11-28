// Package version holds the framework version and semantic-version
// constraint matching.
package version

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Framework is the specification version implemented by this build.
const Framework = "0.1.0"

// Tool is overridden at build time via -ldflags.
var Tool = "0.1.0-dev"

var semverRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z.-]+))?$`)

// Version is a parsed semantic version (build metadata unsupported).
type Version struct {
	Major, Minor, Patch int
	Pre                 string
}

// Parse parses a semantic version.
func Parse(s string) (Version, error) {
	m := semverRE.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("invalid semantic version %q", s)
	}
	atoi := func(x string) int { n, _ := strconv.Atoi(x); return n }
	return Version{atoi(m[1]), atoi(m[2]), atoi(m[3]), m[4]}, nil
}

// Compare returns -1, 0 or 1. Pre-release versions sort before releases;
// pre-release identifiers are compared lexically (sufficient for 0.x alphas).
func Compare(a, b Version) int {
	for _, d := range [][2]int{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if d[0] != d[1] {
			if d[0] < d[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case a.Pre == b.Pre:
		return 0
	case a.Pre == "":
		return 1
	case b.Pre == "":
		return -1
	case a.Pre < b.Pre:
		return -1
	}
	return 1
}

// Satisfies reports whether v satisfies a space-separated list of
// comparators (">=0.1.0 <0.2.0", "=0.1.0", "0.1.0"). All must hold.
func Satisfies(v string, constraint string) (bool, error) {
	pv, err := Parse(v)
	if err != nil {
		return false, err
	}
	fields := strings.Fields(constraint)
	if len(fields) == 0 {
		return false, fmt.Errorf("empty version constraint")
	}
	for _, f := range fields {
		op := ""
		for _, candidate := range []string{">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(f, candidate) {
				op = candidate
				break
			}
		}
		cv, err := Parse(strings.TrimPrefix(f, op))
		if err != nil {
			return false, err
		}
		c := Compare(pv, cv)
		ok := false
		switch op {
		case "", "=":
			ok = c == 0
		case ">=":
			ok = c >= 0
		case "<=":
			ok = c <= 0
		case ">":
			ok = c > 0
		case "<":
			ok = c < 0
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}
