package glob

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"**/*.md", "README.md", true},
		{"**/*.md", "docs/a/b.md", true},
		{"**/*.md", "docs/a/b.mdx", false},
		{"docs/**", "docs/a/b.md", true},
		{"docs/**", "docs", true},
		{"docs/**", "documentation/a", false},
		{".github/workflows/**", ".github/workflows/ci.yml", true},
		{".github/workflows/**", ".github/workflowsx/ci.yml", false},
		{"**/auth/**", "src/auth/token.go", true},
		{"**/auth/**", "auth/token.go", true},
		{"**/auth/**", "src/author/token.go", false},
		{"AGENTS.md", "AGENTS.md", true},
		{"AGENTS.md", "sub/AGENTS.md", false},
		{"**/AGENTS.md", "sub/AGENTS.md", true},
		{"**/**/x", "a/b/x", true},
		{"*.tf", "main.tf", true},
		{"*.tf", "mod/main.tf", false},
		{"**/*.tf", "mod/main.tf", true},
		{"./src/*.go", "src/a.go", true},
		{"src/*.go", "./src/a.go", true},
		{"src\\*.go", "src/a.go", true},
		{"[", "[", false},
		{"**/requirements*.txt", "requirements-dev.txt", true},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	if err := Validate("src/[a-"); err == nil {
		t.Fatal("expected malformed pattern error")
	}
	if err := Validate("**/x/*.go"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
