package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func run(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(&Env{Stdout: &out, Stderr: &errb, Dir: dir}, args)
	return code, out.String(), errb.String()
}

func copyDir(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestExitCodes(t *testing.T) {
	if code, _, _ := run(t, t.TempDir()); code != ExitUsage {
		t.Errorf("no args: %d", code)
	}
	if code, _, _ := run(t, t.TempDir(), "bogus"); code != ExitUsage {
		t.Errorf("unknown command: %d", code)
	}
	if code, _, _ := run(t, t.TempDir(), "validate", "--nope"); code != ExitUsage {
		t.Errorf("bad flag: %d", code)
	}
	if code, out, _ := run(t, t.TempDir(), "version", "--json"); code != ExitOK || !strings.Contains(out, `"specification"`) {
		t.Errorf("version: %d %s", code, out)
	}
	// No manifest: not adopted is a runtime/environment condition.
	if code, _, errs := run(t, t.TempDir(), "validate"); code != ExitRuntime || !strings.Contains(errs, "has not adopted") {
		t.Errorf("validate without manifest: %d %s", code, errs)
	}
}

func TestInitIsIdempotentAndPreservesAgentsMD(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	existing := "# Project rules\n\nAlways run make check.\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)

	code, out, errs := run(t, dir, "init", "--maintainers", "alice", "--framework-ref", sha, "--dry-run")
	if code != ExitOK || !strings.Contains(out, "dry-run: create") {
		t.Fatalf("dry-run: %d %s %s", code, out, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agent-framework")); !os.IsNotExist(err) {
		t.Fatal("dry-run must not write files")
	}

	if code, out, errs := run(t, dir, "init", "--maintainers", "alice", "--framework-ref", sha); code != ExitOK {
		t.Fatalf("init: %d %s %s", code, out, errs)
	}
	agents, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if !strings.HasPrefix(string(agents), existing) || !strings.Contains(string(agents), "<!-- oaf:begin") {
		t.Fatalf("AGENTS.md must preserve existing content and append the OAF section:\n%s", agents)
	}
	gate, _ := os.ReadFile(filepath.Join(dir, ".github", "workflows", "oaf-gate.yml"))
	if !strings.Contains(string(gate), "ref: "+sha) || !strings.Contains(string(gate), "${{ github.event.pull_request.number") {
		t.Fatalf("gate workflow not rendered correctly:\n%s", gate)
	}

	code, out, _ = run(t, dir, "init", "--maintainers", "alice", "--framework-ref", sha)
	if code != ExitOK {
		t.Fatal(code)
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.HasPrefix(line, "create") || strings.HasPrefix(line, "update") {
			t.Fatalf("second init must not change anything: %q", line)
		}
	}
	if code, out, errs := run(t, dir, "validate"); code != ExitOK {
		t.Fatalf("validate after init: %d %s %s", code, out, errs)
	}
	if code, out, errs := run(t, dir, "skills", "verify"); code != ExitOK {
		t.Fatalf("skills verify after init: %d %s %s", code, out, errs)
	}
}

func TestInitRejectsMutableFrameworkRef(t *testing.T) {
	if code, _, _ := run(t, t.TempDir(), "init", "--maintainers", "a", "--framework-ref", "main"); code != ExitUsage {
		t.Fatalf("branch names must be rejected, got %d", code)
	}
}

func TestSkillsVerifyDetectsTampering(t *testing.T) {
	dir := t.TempDir()
	if code, _, errs := run(t, dir, "init", "--maintainers", "alice"); code != ExitOK {
		t.Fatal(errs)
	}
	lock := filepath.Join(dir, ".agent-framework", "skills.lock.yaml")
	b, _ := os.ReadFile(lock)
	// Replace the first digest with a different, well-formed digest.
	i := strings.Index(string(b), "sha256:")
	tampered := string(b[:i]) + "sha256:" + strings.Repeat("0", 64) + string(b[i+7+64:])
	if err := os.WriteFile(lock, []byte(tampered), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := run(t, dir, "skills", "verify"); code != ExitNegative || !strings.Contains(errs, "does not match locked") {
		t.Fatalf("tampered lockfile must fail verification: %d %s", code, errs)
	}
}

func TestValidateRejectsWeakeningConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".agent-framework"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `apiVersion: framework/v1alpha1
kind: Project
metadata: {name: weak}
framework: {version: "0.1.0"}
governance:
  maintainers: [alice]
  approvals:
    critical: {minApprovals: 0, humanApprovals: 0}
`
	if err := os.WriteFile(filepath.Join(dir, ".agent-framework", "project.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, dir, "validate", "--json")
	if code != ExitNegative || !strings.Contains(out, "must not weaken") {
		t.Fatalf("weakening must be rejected: %d %s", code, out)
	}
}

// TestExamples is the end-to-end adoption test: every example must validate
// and resolve the expected, project-appropriate required checks.
func TestExamples(t *testing.T) {
	want := map[string][]string{
		"docs-site":        {"configuration", "docs-lint", "secrets"},
		"python-app":       {"configuration", "dependencies", "python-lint", "python-sast", "python-test", "secrets"},
		"go-service":       {"configuration", "dependencies", "go-build", "go-lint", "go-sast", "go-test", "go-vuln", "secrets"},
		"typescript-app":   {"configuration", "dependencies", "secrets", "ts-lint", "ts-test", "ts-typecheck"},
		"terraform-module": {"configuration", "iac-scan", "secrets", "tf-format", "tf-lint", "tf-validate"},
		"container-app":    {"configuration", "container-config", "container-image", "secrets"},
	}
	for name, checks := range want {
		t.Run(name, func(t *testing.T) {
			dir := copyDir(t, filepath.Join("..", "..", "..", "examples", name))
			code, out, errs := run(t, dir, "policy", "requirements", "--json")
			if code != ExitOK {
				t.Fatalf("%d %s %s", code, out, errs)
			}
			var req struct {
				RequiredChecks []struct {
					ID string `json:"id"`
				} `json:"requiredChecks"`
			}
			if err := json.Unmarshal([]byte(out), &req); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, c := range req.RequiredChecks {
				got = append(got, c.ID)
			}
			if !reflect.DeepEqual(got, checks) {
				t.Fatalf("required checks = %v, want %v", got, checks)
			}
			if code, _, errs := run(t, dir, "skills", "verify"); code != ExitOK {
				t.Fatalf("skills verify: %s", errs)
			}
			// Re-running init on an adopted example changes nothing.
			code, out, _ = run(t, dir, "init", "--maintainers", "example-maintainer", "--name", name)
			if code != ExitOK || strings.Contains(out, "\ncreate") || strings.HasPrefix(out, "create") || strings.Contains(out, "update ") {
				t.Fatalf("init on adopted example must be a no-op: %s", out)
			}
		})
	}
}

func TestPolicyEvaluateOfflineFacts(t *testing.T) {
	dir := copyDir(t, filepath.Join("..", "..", "..", "examples", "docs-site"))
	head := strings.Repeat("1", 40)
	facts := map[string]any{
		"repository": "o/r", "number": 1, "author": "contributor", "headSha": head,
		"files":        []map[string]string{{"path": "docs/guide.md"}},
		"linkedIssues": []int{5},
		"checks": []map[string]string{
			{"name": "oaf / configuration", "status": "completed", "conclusion": "success", "headSha": head},
			{"name": "oaf / secrets", "status": "completed", "conclusion": "success", "headSha": head},
			{"name": "docs-lint", "status": "completed", "conclusion": "success", "headSha": head},
		},
		"reviews": []map[string]string{{"author": "example-maintainer", "authorType": "User", "association": "MEMBER",
			"state": "APPROVED", "commitId": head, "submittedAt": "2026-11-01T00:00:00Z"}},
	}
	write := func(v any) string {
		p := filepath.Join(t.TempDir(), "facts.json")
		b, _ := json.Marshal(v)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if code, out, errs := run(t, dir, "policy", "evaluate", "--facts", write(facts)); code != ExitOK {
		t.Fatalf("expected eligible: %d %s %s", code, out, errs)
	}
	// Cancel the secrets scan: must be ineligible with exit code 1.
	facts["checks"].([]map[string]string)[1]["conclusion"] = "cancelled"
	code, out, _ := run(t, dir, "policy", "evaluate", "--facts", write(facts), "--json")
	if code != ExitNegative || !strings.Contains(out, `"eligible": false`) {
		t.Fatalf("cancelled scanner must block: %d %s", code, out)
	}
}

func TestPREvidenceIsSchemaValid(t *testing.T) {
	code, out, errs := run(t, filepath.Join("..", "..", ".."), "pr", "evidence", "--work-item", "7", "--summary", `quote " test`, "--risk", "medium", "--skills", "engineering/fix-bug")
	if code != ExitOK {
		t.Fatalf("%d %s", code, errs)
	}
	if !strings.HasPrefix(out, "```oaf-evidence\n") || !strings.Contains(out, "claimedRisk: medium") {
		t.Fatalf("unexpected evidence:\n%s", out)
	}
}

func TestPolicyEvaluateRecoveryOffline(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".agent-framework"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Broken trusted configuration.
	if err := os.WriteFile(filepath.Join(dir, ".agent-framework", "project.yaml"), []byte("apiVersion: nope\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	head := strings.Repeat("2", 40)
	facts := map[string]any{
		"repository": "owner/r", "number": 3, "author": "contributor", "headSha": head,
		"files": []map[string]string{{"path": ".agent-framework/project.yaml"}}, "linkedIssues": []int{1},
		"checks": []map[string]string{
			{"name": "oaf / configuration", "status": "completed", "conclusion": "success", "headSha": head},
			{"name": "oaf / secrets", "status": "completed", "conclusion": "success", "headSha": head},
		},
		"reviews": []map[string]string{{"author": "owner", "authorType": "User", "association": "OWNER",
			"state": "APPROVED", "commitId": head, "submittedAt": "2026-11-01T00:00:00Z"}},
	}
	p := filepath.Join(t.TempDir(), "facts.json")
	b, _ := json.Marshal(facts)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := run(t, dir, "policy", "evaluate", "--facts", p, "--recovery-owner", "owner"); code != ExitOK || !strings.Contains(out, "recovery-mode") {
		t.Fatalf("repair PR should be eligible in recovery mode: %d %s %s", code, out, errs)
	}
	// A non-repair change with broken configuration is a runtime error.
	facts["files"] = []map[string]string{{"path": "src/app.go"}}
	b, _ = json.Marshal(facts)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := run(t, dir, "policy", "evaluate", "--facts", p, "--recovery-owner", "owner"); code != ExitRuntime {
		t.Fatalf("non-repair PR with invalid trusted config must fail with exit 3, got %d", code)
	}
}
