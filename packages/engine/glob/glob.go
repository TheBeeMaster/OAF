// Package glob implements the path pattern semantics used by OAF policy,
// profile and exception scopes.
//
// Patterns are matched against slash-separated, repository-relative paths.
// Each segment is matched with path.Match semantics (*, ?, [class]); a
// segment consisting solely of "**" matches zero or more whole segments.
// Matching is case-sensitive. A leading "./" or "/" in either argument is
// ignored.
package glob

import (
	"path"
	"strings"
)

// Match reports whether name matches pattern. A malformed pattern never
// matches; use Validate to detect malformed patterns up front.
func Match(pattern, name string) bool {
	ps := split(pattern)
	ns := split(name)
	return match(ps, ns)
}

// MatchAny reports whether name matches at least one of the patterns.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Match(p, name) {
			return true
		}
	}
	return false
}

// Validate returns an error if pattern contains a malformed segment.
func Validate(pattern string) error {
	for _, seg := range split(pattern) {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return err
		}
	}
	return nil
}

func split(s string) []string {
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimPrefix(s, "./")
	s = strings.Trim(s, "/")
	if s == "" {
		return nil
	}
	return strings.Split(s, "/")
}

func match(ps, ns []string) bool {
	for len(ps) > 0 {
		if ps[0] == "**" {
			// Collapse consecutive ** segments.
			for len(ps) > 1 && ps[1] == "**" {
				ps = ps[1:]
			}
			if len(ps) == 1 {
				return true
			}
			for i := 0; i <= len(ns); i++ {
				if match(ps[1:], ns[i:]) {
					return true
				}
			}
			return false
		}
		if len(ns) == 0 {
			return false
		}
		ok, err := path.Match(ps[0], ns[0])
		if err != nil || !ok {
			return false
		}
		ps, ns = ps[1:], ns[1:]
	}
	return len(ns) == 0
}
