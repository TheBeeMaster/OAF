package profile

import (
	"strings"
	"testing"

	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

func TestBuiltinProfilesLoad(t *testing.T) {
	r, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"base", "languages/go", "languages/python", "languages/typescript", "infrastructure/terraform", "artefacts/container", "project-types/documentation"} {
		if _, ok := r.Get(id); !ok {
			t.Errorf("builtin profile %q missing", id)
		}
	}
}

func TestComposeBaseAlwaysFirst(t *testing.T) {
	r, _ := Builtin()
	res, err := Compose(r, nil, types.Commands{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Profiles) != 1 || res.Profiles[0].ID != BaseID {
		t.Fatalf("expected only base, got %+v", res.Profiles)
	}
}

func TestComposeSharedIdenticalCheckMerges(t *testing.T) {
	r, _ := Builtin()
	res, err := Compose(r, []types.ProfileRef{{ID: "languages/go"}, {ID: "languages/python"}}, types.Commands{Test: "make test", Lint: "make lint", Format: "make fmt"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range res.Checks {
		if c.ID == "dependencies" {
			found = true
			if len(c.From) != 2 {
				t.Fatalf("dependencies should be contributed by both profiles, got %v", c.From)
			}
		}
	}
	if !found {
		t.Fatal("dependencies check missing")
	}
}

func TestComposeCommandConflictIsError(t *testing.T) {
	r, _ := Builtin()
	// Go and Python both define "test" and "lint" differently.
	_, err := Compose(r, []types.ProfileRef{{ID: "languages/go"}, {ID: "languages/python"}}, types.Commands{})
	if err == nil || !strings.Contains(err.Error(), `command "test" is defined differently`) {
		t.Fatalf("expected command conflict, got %v", err)
	}
	// The project resolves the conflict explicitly.
	_, err = Compose(r, []types.ProfileRef{{ID: "languages/go"}, {ID: "languages/python"}}, types.Commands{Test: "make test", Lint: "make lint", Format: "make fmt"})
	if err != nil {
		t.Fatalf("explicit project commands should resolve conflict: %v", err)
	}
}

func TestComposeCheckDefinitionConflictIsError(t *testing.T) {
	r, _ := Builtin()
	evil := &types.Profile{APIVersion: types.APIVersion, Kind: "Profile",
		Metadata: types.Metadata{ID: "local/evil", Version: "0.1.0", Description: "redefines secrets"},
		Checks:   []types.Check{{ID: "secrets", Category: "secrets", Mandatory: false, Run: "true"}}}
	if err := r.Add(evil, "test"); err != nil {
		t.Fatal(err)
	}
	_, err := Compose(r, []types.ProfileRef{{ID: "local/evil"}}, types.Commands{})
	if err == nil || !strings.Contains(err.Error(), `check "secrets" is defined differently`) {
		t.Fatalf("a profile must not silently redefine a mandatory check, got %v", err)
	}
}

func TestComposeDeclaredConflictAndRequires(t *testing.T) {
	r := NewRegistry()
	mk := func(id string, req, conf []string) *types.Profile {
		return &types.Profile{Metadata: types.Metadata{ID: id, Version: "0.1.0", Description: id}, Requires: req, Conflicts: conf}
	}
	_ = r.Add(mk("base", nil, nil), "t")
	_ = r.Add(mk("a", nil, []string{"b"}), "t")
	_ = r.Add(mk("b", nil, nil), "t")
	_ = r.Add(mk("c", []string{"b"}, nil), "t")

	if _, err := Compose(r, []types.ProfileRef{{ID: "a"}, {ID: "b"}}, types.Commands{}); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("expected conflict error, got %v", err)
	}
	if _, err := Compose(r, []types.ProfileRef{{ID: "c"}}, types.Commands{}); err == nil || !strings.Contains(err.Error(), "requires") {
		t.Fatalf("expected requires error, got %v", err)
	}
	if _, err := Compose(r, []types.ProfileRef{{ID: "nope"}}, types.Commands{}); err == nil || !strings.Contains(err.Error(), "unknown profile") {
		t.Fatalf("expected unknown profile error, got %v", err)
	}
	if _, err := Compose(r, []types.ProfileRef{{ID: "b"}, {ID: "b", Paths: []string{"x/**"}}}, types.Commands{}); err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("expected duplicate selection error, got %v", err)
	}
}

func TestComposeDeterministic(t *testing.T) {
	r, _ := Builtin()
	refs := []types.ProfileRef{{ID: "languages/typescript"}, {ID: "artefacts/container"}}
	a, err := Compose(r, refs, types.Commands{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		b, _ := Compose(r, refs, types.Commands{})
		if len(a.Checks) != len(b.Checks) {
			t.Fatal("non-deterministic composition")
		}
		for j := range a.Checks {
			if a.Checks[j].ID != b.Checks[j].ID {
				t.Fatal("non-deterministic check order")
			}
		}
	}
}
