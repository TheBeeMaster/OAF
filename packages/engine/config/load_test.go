package config

import (
	"strings"
	"testing"
)

func TestParseYAMLStrictness(t *testing.T) {
	// A billion-laughs document: nine levels of nine-fold alias expansion.
	var bomb strings.Builder
	bomb.WriteString("a: &a [\"lol\",\"lol\",\"lol\",\"lol\",\"lol\",\"lol\",\"lol\",\"lol\",\"lol\"]\n")
	for c := 'b'; c <= 'i'; c++ {
		p := string(c - 1)
		bomb.WriteString(string(c) + ": &" + string(c) + " [*" + p + ",*" + p + ",*" + p + ",*" + p + ",*" + p + ",*" + p + ",*" + p + ",*" + p + ",*" + p + "]\n")
	}
	for name, tc := range map[string]struct{ doc, want string }{
		"duplicate key":   {"a: 1\na: 2\n", "already defined"},
		"multi-document":  {"a: 1\n---\nb: 2\n", "multiple YAML documents"},
		"empty":           {"", "empty"},
		"integer key":     {"1: x\n", "mapping keys must be strings"},
		"sequence key":    {"? [a]\n: y\n", "map key"},
		"alias expansion": {bomb.String(), "excessive aliasing"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseYAML([]byte(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
	if v, err := ParseYAML([]byte("a: &x [1]\nb: *x\n")); err != nil || len(v.(map[string]any)) != 2 {
		t.Fatalf("ordinary aliases must still work: %v %v", v, err)
	}
}
