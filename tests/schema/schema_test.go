// Package schema_test verifies the v1alpha1 configuration contracts using
// the shared fixtures in tests/fixtures. Third-party implementations can use
// the same fixtures: every file under valid/ MUST be accepted and every file
// under invalid/ MUST be rejected.
package schema_test

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

func fixtures(t *testing.T, dir string) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join("..", "fixtures", dir, "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m) == 0 {
		t.Fatalf("no fixtures in %s", dir)
	}
	return m
}

func expectation(t *testing.T, data []byte) string {
	t.Helper()
	sc := bufio.NewScanner(bytes.NewReader(data))
	if sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "# expect: ") {
			return strings.TrimPrefix(line, "# expect: ")
		}
	}
	t.Fatal("invalid fixture must start with '# expect: <substring>'")
	return ""
}

func TestProjectFixtures(t *testing.T) {
	for _, f := range fixtures(t, "project/valid") {
		t.Run("valid/"+filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var p types.Project
			if err := config.Decode(config.KindProject, f, data, &p); err != nil {
				t.Fatalf("expected valid, got: %v", err)
			}
		})
	}
	for _, f := range fixtures(t, "project/invalid") {
		t.Run("invalid/"+filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want := expectation(t, data)
			var p types.Project
			err = config.Decode(config.KindProject, f, data, &p)
			if err == nil {
				t.Fatal("expected rejection, got success")
			}
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q does not mention %q", err, want)
			}
		})
	}
}

func TestEvidenceFixtures(t *testing.T) {
	runKind(t, config.KindEvidence, "evidence")
}

func TestExceptionFixtures(t *testing.T) {
	runKind(t, config.KindException, "exception")
}

// runKind treats files named valid-*.yaml as valid and invalid-*.yaml as invalid.
func runKind(t *testing.T, kind config.Kind, dir string) {
	for _, f := range fixtures(t, dir) {
		base := filepath.Base(f)
		t.Run(base, func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var out map[string]any
			err = config.Decode(kind, f, data, &out)
			switch {
			case strings.HasPrefix(base, "valid-"):
				if err != nil {
					t.Fatalf("expected valid, got: %v", err)
				}
			case strings.HasPrefix(base, "invalid-"):
				want := expectation(t, data)
				if err == nil {
					t.Fatal("expected rejection")
				}
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not mention %q", err, want)
				}
			default:
				t.Fatalf("fixture name must start with valid- or invalid-")
			}
		})
	}
}

// TestSchemasAreStrict guards against accidental loosening of the contracts:
// every object schema in the project schema must forbid unknown properties,
// except the namespaced extension map.
func TestSchemasAreStrict(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "schemas", "v1alpha1", "project.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	objects := bytes.Count(data, []byte(`"type": "object"`))
	strict := bytes.Count(data, []byte(`"additionalProperties": false`))
	// One object (extensions) and one per-extension value are intentionally open.
	if strict < objects-2 {
		t.Fatalf("project schema has %d object types but only %d forbid additional properties", objects, strict)
	}
}
