// Package skills validates Agent Skills packages and computes content
// digests used to pin them in lockfiles.
//
// Validation follows the Agent Skills specification (https://agentskills.io/specification):
// SKILL.md must start with YAML frontmatter containing "name" (1-64 chars,
// lowercase alphanumerics and single hyphens, equal to the parent directory
// name) and "description" (1-1024 chars). OAF additionally requires the
// body to contain the sections listed in RequiredSections.
package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v4"
)

var nameRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// RequiredSections are the headings every OAF core skill must contain.
var RequiredSections = []string{
	"Purpose",
	"When to activate",
	"Preconditions",
	"Required capabilities",
	"Procedure",
	"Security restrictions",
	"Expected outputs",
	"Completion criteria",
	"Failure and escalation",
}

// Skill is a parsed skill.
type Skill struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	License     string            `json:"license,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Digest      string            `json:"digest"`
}

type frontmatter struct {
	Name          string            `yaml:"name"`
	Description   string            `yaml:"description"`
	License       string            `yaml:"license"`
	Compatibility string            `yaml:"compatibility"`
	Metadata      map[string]string `yaml:"metadata"`
	AllowedTools  string            `yaml:"allowed-tools"`
}

// Parse validates SKILL.md content for a skill whose directory is dir.
// If strict is true, OAF section requirements also apply.
func Parse(id, dir string, content []byte, strict bool) (*Skill, []string) {
	var problems []string
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(content, []byte("---\n")) {
		return nil, []string{"SKILL.md must begin with YAML frontmatter ('---')"}
	}
	rest := content[4:]
	end := bytes.Index(rest, []byte("\n---\n"))
	if end < 0 {
		return nil, []string{"unterminated YAML frontmatter"}
	}
	fmBytes, body := rest[:end], rest[end+5:]
	var fm frontmatter
	dec := yaml.NewDecoder(bytes.NewReader(fmBytes))
	dec.KnownFields(true)
	if err := dec.Decode(&fm); err != nil {
		return nil, []string{"invalid frontmatter: " + err.Error()}
	}
	if fm.Name == "" || len(fm.Name) > 64 || !nameRE.MatchString(fm.Name) {
		problems = append(problems, fmt.Sprintf("name %q must be 1-64 lowercase alphanumerics separated by single hyphens", fm.Name))
	}
	if base := path.Base(dir); fm.Name != base {
		problems = append(problems, fmt.Sprintf("name %q must match its directory name %q", fm.Name, base))
	}
	if n := len([]rune(fm.Description)); n < 1 || n > 1024 {
		problems = append(problems, fmt.Sprintf("description must be 1-1024 characters (got %d)", n))
	}
	if len([]rune(fm.Compatibility)) > 500 {
		problems = append(problems, "compatibility must be at most 500 characters")
	}
	if strict {
		for _, s := range RequiredSections {
			if !bytes.Contains(body, []byte("\n## "+s+"\n")) && !bytes.HasPrefix(body, []byte("## "+s+"\n")) {
				problems = append(problems, fmt.Sprintf("missing required section %q", s))
			}
		}
		if lines := bytes.Count(body, []byte("\n")); lines > 500 {
			problems = append(problems, fmt.Sprintf("SKILL.md body should stay under 500 lines (has %d)", lines))
		}
	}
	return &Skill{ID: id, Name: fm.Name, Description: fm.Description, License: fm.License, Metadata: fm.Metadata}, problems
}

// Digest computes a deterministic sha256 digest over every regular file in
// the skill directory: sorted relative paths, each followed by its content
// length and bytes. Line endings are normalised to LF for text stability
// across platforms. Symlinks are rejected.
func Digest(fsys fs.FS, dir string) (string, error) {
	type entry struct {
		rel  string
		data []byte
	}
	var entries []entry
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s: symlinks are not permitted in skills", p)
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: only regular files are permitted in skills", p)
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, dir), "/")
		entries = append(entries, entry{rel: rel, data: bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))})
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(entries) == 0 {
		return "", errors.New("skill directory is empty")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })
	h := sha256.New()
	for _, e := range entries {
		fmt.Fprintf(h, "%s\x00%d\x00", e.rel, len(e.data))
		h.Write(e.data)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// LoadAll parses every skill under root in fsys, where each skill lives at
// <root>/<group>/<name>/SKILL.md and its ID is "<group>/<name>".
func LoadAll(fsys fs.FS, root string, strict bool) ([]*Skill, map[string][]string, error) {
	var out []*Skill
	problems := map[string][]string{}
	err := fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "SKILL.md" {
			return nil
		}
		dir := path.Dir(p)
		id := strings.TrimPrefix(strings.TrimPrefix(dir, root), "/")
		if root == "." {
			id = dir
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		s, probs := Parse(id, dir, b, strict)
		if len(probs) > 0 {
			problems[id] = probs
		}
		if s != nil {
			dg, err := Digest(fsys, dir)
			if err != nil {
				problems[id] = append(problems[id], err.Error())
			}
			s.Digest = dg
			out = append(out, s)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, problems, err
}
