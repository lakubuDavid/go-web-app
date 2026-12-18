package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func testRules(level string, tags ...string) []rule {
	rules := make([]rule, 0, len(tags))
	for _, tag := range tags {
		rules = append(rules, rule{Tag: tag, Level: level, re: tagRegexp(tag)})
	}
	return rules
}

func TestGlobRegexp(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/*.go", "main.go", true},
		{"**/*.go", "internal/app/app.go", true},
		{"**/*.go", "internal/app/app.ts", false},
		{"*.go", "internal/app/app.go", false},
		{"web/node_modules/**", "web/node_modules/pkg/index.js", true},
		{"web/node_modules/**", "web/src/index.js", false},
		{"**/*_test.go", "internal/models/car_test.go", true},
	}
	for _, tt := range tests {
		re, err := globRegexp(tt.pattern)
		if err != nil {
			t.Fatalf("%s: %v", tt.pattern, err)
		}
		if got := re.MatchString(tt.path); got != tt.want {
			t.Errorf("%s against %s = %v, want %v", tt.pattern, tt.path, got, tt.want)
		}
	}
}

func TestParseTags(t *testing.T) {
	got := parseTags("TODO:error, FIXME, HACK:warn", levelWarn)
	want := []rule{
		{Tag: "TODO", Level: levelError},
		{Tag: "FIXME", Level: levelWarn},
		{Tag: "HACK", Level: levelWarn},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d rules, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Tag != want[i].Tag || got[i].Level != want[i].Level {
			t.Errorf("rule %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckFileGoCommentsOnly(t *testing.T) {
	path := writeFile(t, "car.go", "package car\n\n// TODO: wire the service\nvar s = \"TODO: not a comment\"\n")

	got, err := checkFile(path, testRules(levelWarn, "TODO"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d findings, want 1: %+v", len(got), got)
	}
	if got[0].Line != 3 {
		t.Errorf("line = %d, want 3", got[0].Line)
	}
}

func TestCheckFileGoWithoutComments(t *testing.T) {
	path := writeFile(t, "car.go", "package car\n\nvar s = \"TODO: not a comment\"\n")

	got, err := checkFile(path, testRules(levelWarn, "TODO"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v, want no findings", got)
	}
}

func TestCheckFileSuppression(t *testing.T) {
	path := writeFile(t, "car.go", `package car

// TODO: ignored on same line //commentcheck:ignore
//commentcheck:ignore-next-line
// FIXME: ignored by previous marker
// HACK: reported
`)

	got, err := checkFile(path, testRules(levelWarn, "TODO", "FIXME", "HACK"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Tag != "HACK" {
		t.Fatalf("got %+v, want only HACK", got)
	}
}

func TestCheckFileStagedFilter(t *testing.T) {
	path := writeFile(t, "car.go", `package car

// TODO: old
// TODO: new
`)

	got, err := checkFile(path, testRules(levelWarn, "TODO"), map[int]bool{4: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Line != 4 {
		t.Fatalf("got %+v, want line 4 only", got)
	}
}

func TestParseUnifiedDiff(t *testing.T) {
	diff := []byte(`diff --git a/internal/models/car.go b/internal/models/car.go
--- a/internal/models/car.go
+++ b/internal/models/car.go
@@ -1,0 +2,2 @@
+// TODO: one
+// TODO: two
`)
	got := parseUnifiedDiff(diff)
	lines := got["internal/models/car.go"]
	if !lines[2] || !lines[3] {
		t.Fatalf("added lines = %+v, want 2 and 3", lines)
	}
	if lines[4] {
		t.Fatalf("line 4 should not be added")
	}
}

func TestConfigIncludes(t *testing.T) {
	cfg := &config{
		includesRE: mustGlobs(t, "**/*.go", "**/*.ts"),
		excludesRE: mustGlobs(t, "**/*_test.go", "web/node_modules/**"),
	}
	tests := []struct {
		path string
		want bool
	}{
		{"internal/models/car.go", true},
		{"web/src/app.ts", true},
		{"internal/models/car_test.go", false},
		{"web/node_modules/x/index.js", false},
		{"README.md", false},
	}
	for _, tt := range tests {
		if got := cfg.includes(tt.path); got != tt.want {
			t.Errorf("includes(%s) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func mustGlobs(t *testing.T, patterns ...string) []*regexp.Regexp {
	t.Helper()
	out, err := compileGlobs(patterns)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
