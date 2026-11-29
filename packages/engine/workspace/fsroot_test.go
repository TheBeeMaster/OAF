package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

const exceptionDoc = `apiVersion: framework/v1alpha1
kind: PolicyException
metadata:
  id: outside
finding:
  check: secrets
scope:
  paths: ["**"]
owner: someone
justification: planted outside the repository to test confinement
compensatingControls: none
approver: maintainer
expires: "2099-01-01"
`

// layout creates <tmp>/repo and <tmp>/outside/e.yaml, returning both paths.
func layout(t *testing.T) (repo, outside string) {
	t.Helper()
	tmp := t.TempDir()
	repo = filepath.Join(tmp, "repo")
	outside = filepath.Join(tmp, "outside")
	for _, d := range []string{repo, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "e.yaml"), []byte(exceptionDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo, outside
}

func TestExceptionsDirCannotEscapeRepository(t *testing.T) {
	repo, _ := layout(t)
	for _, dir := range []string{"../outside", ".agent-framework/../../outside", "/tmp"} {
		proj := &types.Project{}
		proj.Policy.ExceptionsDir = dir
		exc, err := loadExceptions(repo, proj)
		var ve *config.ValidationError
		if len(exc) != 0 || !errors.As(err, &ve) || !strings.Contains(err.Error(), "inside the repository") {
			t.Errorf("%q: expected a validation error and no exceptions, got %v, %v", dir, exc, err)
		}
	}
}

func TestExceptionsDirSymlinkCannotEscapeRepository(t *testing.T) {
	repo, outside := layout(t)
	if err := os.Symlink(outside, filepath.Join(repo, "linked")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	proj := &types.Project{}
	proj.Policy.ExceptionsDir = "linked"
	exc, err := loadExceptions(repo, proj)
	if len(exc) != 0 || err == nil {
		t.Fatalf("a symlink out of the repository must not load exceptions: %v, %v", exc, err)
	}
}

func TestExceptionsLoadInsideRepository(t *testing.T) {
	repo, outside := layout(t)
	dir := filepath.Join(repo, ".agent-framework", "exceptions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(outside, "e.yaml"))
	if err := os.WriteFile(filepath.Join(dir, "e.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	exc, err := loadExceptions(repo, &types.Project{})
	if err != nil || len(exc) != 1 {
		t.Fatalf("expected one exception from the default directory: %v, %v", exc, err)
	}
}
