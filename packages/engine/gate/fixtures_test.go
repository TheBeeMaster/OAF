package gate

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/policy"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

// decisionFixture is the portable format of tests/fixtures/decisions/*.json
// (spec/10-conformance.md §10.1).
type decisionFixture struct {
	Description    string          `json:"description"`
	Project        json.RawMessage `json:"project"`
	RequiredChecks []string        `json:"requiredChecks"`
	Facts          json.RawMessage `json:"facts"`
	Expect         struct {
		Eligible bool     `json:"eligible"`
		Risk     string   `json:"risk,omitempty"`
		Findings []string `json:"findings,omitempty"`
	} `json:"expect"`
}

func strictJSON(data []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(out)
}

func TestDecisionFixtures(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "tests", "fixtures", "decisions", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no decision fixtures found")
	}
	builtin, err := policy.LoadBuiltin()
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".json"), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var fx decisionFixture
			if err := strictJSON(data, &fx); err != nil {
				t.Fatalf("fixture: %v", err)
			}
			if fx.Description == "" || len(fx.RequiredChecks) == 0 {
				t.Fatal("fixture needs a description and requiredChecks")
			}
			// The project must be a valid manifest, so the fixture stays
			// meaningful to other implementations.
			var p types.Project
			if err := config.Decode(config.KindProject, file, fx.Project, &p); err != nil {
				t.Fatalf("project: %v", err)
			}
			var f Facts
			if err := strictJSON(fx.Facts, &f); err != nil {
				t.Fatalf("facts: %v", err)
			}
			e, err := policy.Resolve(builtin, &p, nil)
			if err != nil {
				t.Fatal(err)
			}
			d := Evaluate(Input{Policy: e, RequiredChecks: fx.RequiredChecks}, f)
			if d.Eligible != fx.Expect.Eligible {
				t.Fatalf("%s\neligible = %v, want %v; findings %+v", fx.Description, d.Eligible, fx.Expect.Eligible, d.Findings)
			}
			if fx.Expect.Risk != "" && d.Risk.String() != fx.Expect.Risk {
				t.Fatalf("%s\nrisk = %s, want %s", fx.Description, d.Risk, fx.Expect.Risk)
			}
			for _, code := range fx.Expect.Findings {
				if !hasFinding(d, code) {
					t.Fatalf("%s\nmissing finding %q; got %+v", fx.Description, code, d.Findings)
				}
			}
		})
	}
}
