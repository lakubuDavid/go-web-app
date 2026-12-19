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
// commentcheck:ignore
// FIXME: God only knows how we will fix this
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

func TestCheckFileStandaloneIgnoreOnlySuppressesNextLine(t *testing.T) {
	path := writeFile(t, "car.go", `package car

// FIXME: ignored //commentcheck:ignore
// TODO: reported after inline ignore
// commentcheck:ignore
// FIXME: ignored by standalone directive
// TODO: reported after standalone directive
`)
	got, err := checkFile(path, testRules(levelWarn, "TODO", "FIXME"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Tag != "TODO" || got[0].Line != 4 || got[1].Tag != "TODO" || got[1].Line != 7 {
		t.Fatalf("got %+v, want TODO on lines 4 and 7", got)
	}
}

func TestCheckFileStandaloneIgnoreWorksWithStagedFilter(t *testing.T) {
	path := writeFile(t, "car.go", `package car

// commentcheck:ignore
// FIXME: suppressed even when directive line is not staged
// TODO: reported
`)
	// Only line 5 is considered "added" (the ignore line is pre-existing).
	got, err := checkFile(path, testRules(levelWarn, "TODO", "FIXME"), map[int]bool{4: true, 5: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Line != 5 || got[0].Tag != "TODO" {
		t.Fatalf("got %+v, want line 5 TODO only", got)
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

func clearCommentEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"COMMENTCHECK_CONFIG", "COMMENTCHECK_LEVEL", "COMMENTCHECK_TAGS", "COMMENTCHECK_EXCLUDE", "COMMENTCHECK_FAIL_ON", "COMMENTCHECK_PROFILE", "COMMENTCHECK_BRANCH"} {
		t.Setenv(key, "")
	}
}

func ruleLevel(cfg *config, tag string) (string, bool) {
	for _, r := range cfg.Rules {
		if r.Tag == tag {
			return r.Level, true
		}
	}
	return "", false
}

const profilesTestConfig = `level = "warn"
fail_on = "warn"

[[rule]]
tag = "TODO"
level = "warn"

[[rule]]
tag = "FIXME"
level = "error"

[[rule]]
tag = "XXX"
level = "error"

[profiles.commit]
fail_on = "warn"

[profiles.commit-main]
fail_on = "warn"

[profiles.push]
fail_on = "error"

[[profiles.push.rule]]
tag = "FIXME"
level = "warn"

[profiles.push-main]
fail_on = "error"

[[profiles.push-main.rule]]
tag = "FIXME"
level = "error"

[profiles.push-lax]

[[profiles.push-lax.rule]]
tag = "FIXME"
level = "off"
`

func TestProfilesSelectionAndOverrides(t *testing.T) {
	clearCommentEnv(t)
	path := writeFile(t, "commentcheck.toml", profilesTestConfig)

	tests := []struct {
		name       string
		profile    string
		branch     string
		wantFailOn string
		wantFixme  string
	}{
		{"push-main", "push", "main", "error", "error"},
		{"push feature fallback", "push", "feature/foo", "error", "warn"},
		{"commit-main", "commit", "main", "warn", "error"},
		{"commit feature fallback", "commit", "feature/foo", "warn", "error"},
		{"off rule", "push-lax", "feature/foo", "warn", ""},
		{"no profile", "", "main", "warn", "error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadConfig(path, tc.profile, tc.branch)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.failOn != tc.wantFailOn {
				t.Errorf("failOn = %q, want %q", cfg.failOn, tc.wantFailOn)
			}
			got, ok := ruleLevel(cfg, "FIXME")
			if got != tc.wantFixme || ok != (tc.wantFixme != "") {
				t.Errorf("FIXME = %q, %v; want %q, present=%v", got, ok, tc.wantFixme, tc.wantFixme != "")
			}
		})
	}

	if _, err := loadConfig(path, "deploy", "main"); err == nil {
		t.Error("unknown profile accepted")
	}

	t.Setenv("COMMENTCHECK_FAIL_ON", "warn")
	t.Setenv("COMMENTCHECK_TAGS", "FIXME:error")
	cfg, err := loadConfig(path, "push", "main")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.failOn != "warn" {
		t.Errorf("env fail_on = %q, want warn", cfg.failOn)
	}
	if len(cfg.Rules) != 1 || cfg.Rules[0].Tag != "FIXME" || cfg.Rules[0].Level != "error" {
		t.Errorf("env tags did not override rules: %+v", cfg.Rules)
	}
}

func TestProfileWithoutProfilesFile(t *testing.T) {
	clearCommentEnv(t)
	path := writeFile(t, "commentcheck.toml", `level = "warn"
fail_on = "warn"
`)
	cfg, err := loadConfig(path, "commit", "main")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.failOn != "warn" {
		t.Errorf("failOn = %q", cfg.failOn)
	}
}
