// Package config loads and validates OAF configuration documents.
//
// Every document is (1) parsed as a single YAML document with duplicate
// keys rejected, (2) validated against the embedded, versioned JSON Schema
// for its kind, and (3) decoded into typed structures with unknown fields
// rejected. Any failure is reported; nothing is silently ignored.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/TheBeeMaster/OAF/schemas"
)

// Kind identifies a configuration contract.
type Kind string

// Supported contracts.
const (
	KindProject   Kind = "project"
	KindProfile   Kind = "profile"
	KindPolicy    Kind = "policy"
	KindEvidence  Kind = "evidence"
	KindLock      Kind = "lock"
	KindException Kind = "exception"
)

const schemaBase = "https://github.com/TheBeeMaster/OAF/schemas/v1alpha1/"

var (
	compileOnce sync.Once
	compiled    map[Kind]*jsonschema.Schema
	compileErr  error
)

func compileSchemas() (map[Kind]*jsonschema.Schema, error) {
	compileOnce.Do(func() {
		c := jsonschema.NewCompiler()
		c.DefaultDraft(jsonschema.Draft2020)
		c.AssertFormat()
		// Never fetch schemas from the network: only embedded resources resolve.
		c.UseLoader(denyLoader{})
		entries, err := fs.Glob(schemas.FS, "v1alpha1/*.schema.json")
		if err != nil {
			compileErr = err
			return
		}
		for _, name := range entries {
			b, err := fs.ReadFile(schemas.FS, name)
			if err != nil {
				compileErr = err
				return
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
			if err != nil {
				compileErr = fmt.Errorf("schema %s: %w", name, err)
				return
			}
			url := schemaBase + strings.TrimPrefix(name, "v1alpha1/")
			if err := c.AddResource(url, doc); err != nil {
				compileErr = fmt.Errorf("schema %s: %w", name, err)
				return
			}
		}
		out := map[Kind]*jsonschema.Schema{}
		for _, k := range []Kind{KindProject, KindProfile, KindPolicy, KindEvidence, KindLock, KindException} {
			s, err := c.Compile(schemaBase + string(k) + ".schema.json")
			if err != nil {
				compileErr = fmt.Errorf("compile %s schema: %w", k, err)
				return
			}
			out[k] = s
		}
		compiled = out
	})
	return compiled, compileErr
}

type denyLoader struct{}

func (denyLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("refusing to load non-embedded schema %q", url)
}

// Problem is a single validation problem at a location in a document.
type Problem struct {
	File     string `json:"file,omitempty"`
	Location string `json:"location"`
	Message  string `json:"message"`
}

func (p Problem) String() string {
	loc := p.Location
	if loc == "" {
		loc = "/"
	}
	if p.File != "" {
		return fmt.Sprintf("%s: %s: %s", p.File, loc, p.Message)
	}
	return fmt.Sprintf("%s: %s", loc, p.Message)
}

// ValidationError aggregates problems found in one or more documents.
type ValidationError struct {
	Problems []Problem
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		parts = append(parts, p.String())
	}
	return strings.Join(parts, "; ")
}

// ValidateValue validates a JSON-compatible value against the schema for kind.
func ValidateValue(kind Kind, file string, v any) error {
	schemas, err := compileSchemas()
	if err != nil {
		return err
	}
	s, ok := schemas[kind]
	if !ok {
		return fmt.Errorf("unknown configuration kind %q", kind)
	}
	// Round-trip through JSON so the validator sees canonical JSON types.
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return err
	}
	err = s.Validate(inst)
	if err == nil {
		return nil
	}
	ve, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return err
	}
	var problems []Problem
	seen := map[string]bool{}
	var walk func(u jsonschema.OutputUnit)
	walk = func(u jsonschema.OutputUnit) {
		if u.Error != nil {
			msg := u.Error.String()
			key := u.InstanceLocation + "\x00" + msg
			// Skip structural summary messages that only say a subschema failed.
			if !seen[key] && !strings.HasPrefix(msg, "validation failed") {
				seen[key] = true
				// The schema keyword location is included because the validator
				// reports unreliable instance locations for propertyNames failures.
				if u.KeywordLocation != "" {
					msg += " (schema " + u.KeywordLocation + ")"
				}
				problems = append(problems, Problem{File: file, Location: u.InstanceLocation, Message: msg})
			}
		}
		for _, c := range u.Errors {
			walk(c)
		}
	}
	walk(*ve.BasicOutput())
	if len(problems) == 0 {
		problems = append(problems, Problem{File: file, Message: ve.Error()})
	}
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].Location < problems[j].Location })
	return &ValidationError{Problems: problems}
}
