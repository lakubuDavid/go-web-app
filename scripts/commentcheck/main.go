// Command commentcheck reports task markers in source comments.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

const (
	levelWarn    = "warn"
	levelError   = "error"
	levelOff     = "off"
	ignoreMarker = "commentcheck:ignore"
	nextMarker   = "commentcheck:ignore-next-line"
)

type rule struct {
	Tag   string `toml:"tag"`
	Level string `toml:"level"`

	re *regexp.Regexp
}

type filesConfig struct {
	Include []string `toml:"include"`
	Exclude []string `toml:"exclude"`
}

type profileConfig struct {
	Level  string `toml:"level"`
	FailOn string `toml:"fail_on"`
	Rules  []rule `toml:"rule"`
}

type config struct {
	Level    string                   `toml:"level"`
	FailOn   string                   `toml:"fail_on"`
	Rules    []rule                   `toml:"rule"`
	Files    filesConfig              `toml:"files"`
	Profiles map[string]profileConfig `toml:"profiles"`

	failOn     string
	includesRE []*regexp.Regexp
	excludesRE []*regexp.Regexp
}

type finding struct {
	Path  string
	Line  int
	Tag   string
	Level string
	Text  string
}

type options struct {
	staged  bool
	all     bool
	config  string
	profile string
	branch  string
	failOn  string
	format  string
	quiet   bool
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	var opt options
	fs := flag.NewFlagSet("commentcheck", flag.ContinueOnError)
	fs.BoolVar(&opt.staged, "staged", false, "only report added lines in the staged diff")
	fs.BoolVar(&opt.all, "all", false, "scan all tracked files, ignoring file arguments")
	fs.StringVar(&opt.config, "config", "", "config file (default $COMMENTCHECK_CONFIG or commentcheck.toml)")
	fs.StringVar(&opt.profile, "profile", "", "profile name (default $COMMENTCHECK_PROFILE)")
	fs.StringVar(&opt.branch, "branch", "", "branch for <profile>-<branch> selection (default current git branch)")
	fs.StringVar(&opt.failOn, "fail-on", "", "fail level: warn or error")
	fs.StringVar(&opt.format, "format", "text", "output format: text or github")
	fs.BoolVar(&opt.quiet, "quiet", false, "print errors only")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}

	profile := opt.profile
	if profile == "" {
		profile = os.Getenv("COMMENTCHECK_PROFILE")
	}
	branch := opt.branch
	if branch == "" {
		branch = os.Getenv("COMMENTCHECK_BRANCH")
	}
	if branch == "" && profile != "" {
		branch = detectBranch()
	}
	cfg, err := loadConfig(opt.config, profile, branch)
	if err != nil {
		fmt.Fprintf(os.Stderr, "commentcheck: %v\n", err)
		return 2
	}
	failOn := cfg.failOn
	if opt.failOn != "" {
		failOn = opt.failOn
	}
	if !validLevel(failOn) {
		fmt.Fprintf(os.Stderr, "commentcheck: invalid fail-on %q\n", failOn)
		return 2
	}
	if opt.format != "text" && opt.format != "github" {
		fmt.Fprintf(os.Stderr, "commentcheck: invalid format %q\n", opt.format)
		return 2
	}

	files := fs.Args()
	if opt.all {
		files = nil
	}

	var added map[string]map[int]bool
	if opt.staged {
		added, err = stagedLines(files)
		if err != nil {
			fmt.Fprintf(os.Stderr, "commentcheck: %v\n", err)
			return 2
		}
		if len(files) == 0 {
			for path := range added {
				files = append(files, path)
			}
		}
	} else if len(files) == 0 {
		files, err = trackedFiles()
		if err != nil {
			fmt.Fprintf(os.Stderr, "commentcheck: %v\n", err)
			return 2
		}
	}

	var findings []finding
	for _, path := range files {
		if !cfg.includes(path) {
			continue
		}
		var only map[int]bool
		if opt.staged {
			only = added[normalizePath(path)]
			if only == nil {
				continue
			}
		}
		found, err := checkFile(path, cfg.Rules, only)
		if err != nil {
			fmt.Fprintf(os.Stderr, "commentcheck: %v\n", err)
			return 2
		}
		findings = append(findings, found...)
	}

	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Path != findings[j].Path {
			return findings[i].Path < findings[j].Path
		}
		return findings[i].Line < findings[j].Line
	})

	errs, warns := printFindings(findings, opt.format, opt.quiet)
	if opt.format == "text" {
		fmt.Printf("%d finding(s) (%d error, %d warning)\n", errs+warns, errs, warns)
	}
	if errs > 0 || (failOn == levelWarn && warns > 0) {
		return 1
	}
	return 0
}

func loadConfig(path, profile, branch string) (*config, error) {
	if path == "" {
		path = os.Getenv("COMMENTCHECK_CONFIG")
	}
	if path == "" {
		path = "commentcheck.toml"
	}

	cfg := &config{}
	if _, err := toml.DecodeFile(path, cfg); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	baseLevel := cfg.Level
	if baseLevel == "" {
		baseLevel = levelWarn
	}
	if v := os.Getenv("COMMENTCHECK_LEVEL"); v != "" {
		baseLevel = v
	}
	if !validLevel(baseLevel) {
		return nil, fmt.Errorf("invalid level %q", baseLevel)
	}

	rules := cfg.Rules
	if len(rules) == 0 {
		rules = defaultRules(baseLevel)
	}
	var err error
	if rules, err = resolveRules(rules, baseLevel); err != nil {
		return nil, err
	}

	failOn := levelError
	if cfg.FailOn != "" {
		failOn = cfg.FailOn
	}
	name, prof, ok, err := pickProfile(cfg.Profiles, profile, branch)
	if err != nil {
		return nil, err
	}
	if ok {
		_ = name
		profileLevel := baseLevel
		if prof.Level != "" {
			if !validLevel(prof.Level) {
				return nil, fmt.Errorf("profile %q: invalid level %q", name, prof.Level)
			}
			profileLevel = prof.Level
		}
		for _, r := range prof.Rules {
			tag := strings.TrimSpace(r.Tag)
			if tag == "" {
				return nil, fmt.Errorf("profile %q: rule with empty tag", name)
			}
			level := strings.TrimSpace(r.Level)
			if level == "" {
				level = profileLevel
			}
			if !validRuleLevel(level) {
				return nil, fmt.Errorf("profile %q: rule %q: invalid level %q", name, tag, level)
			}
			rules = setRuleLevel(rules, tag, level)
		}
		if prof.FailOn != "" {
			failOn = prof.FailOn
		}
	}

	if v := os.Getenv("COMMENTCHECK_TAGS"); v != "" {
		rules = parseTags(v, baseLevel)
	}
	if rules, err = resolveRules(rules, baseLevel); err != nil {
		return nil, err
	}

	if v := os.Getenv("COMMENTCHECK_FAIL_ON"); v != "" {
		failOn = v
	}
	if !validLevel(failOn) {
		return nil, fmt.Errorf("invalid fail-on %q", failOn)
	}

	if v := os.Getenv("COMMENTCHECK_EXCLUDE"); v != "" {
		cfg.Files.Exclude = append(cfg.Files.Exclude, splitCSV(v)...)
	}

	cfg.Level = baseLevel
	cfg.failOn = failOn
	cfg.Rules = rules
	if cfg.includesRE, err = compileGlobs(cfg.Files.Include); err != nil {
		return nil, err
	}
	if cfg.excludesRE, err = compileGlobs(cfg.Files.Exclude); err != nil {
		return nil, err
	}
	return cfg, nil
}

func resolveRules(rules []rule, defaultLevel string) ([]rule, error) {
	out := make([]rule, 0, len(rules))
	for _, r := range rules {
		tag := strings.TrimSpace(r.Tag)
		if tag == "" {
			return nil, errors.New("rule with empty tag")
		}
		level := strings.TrimSpace(r.Level)
		if level == "" {
			level = defaultLevel
		}
		if !validRuleLevel(level) {
			return nil, fmt.Errorf("rule %q: invalid level %q", tag, level)
		}
		if level == levelOff {
			continue
		}
		out = append(out, rule{Tag: tag, Level: level, re: tagRegexp(tag)})
	}
	return out, nil
}

func setRuleLevel(rules []rule, tag, level string) []rule {
	for i := range rules {
		if rules[i].Tag == tag {
			rules[i].Level = level
			return rules
		}
	}
	return append(rules, rule{Tag: tag, Level: level})
}

func pickProfile(profiles map[string]profileConfig, base, branch string) (string, profileConfig, bool, error) {
	base = strings.TrimSpace(base)
	if base == "" || len(profiles) == 0 {
		return "", profileConfig{}, false, nil
	}
	if branch = strings.TrimSpace(branch); branch != "" {
		name := base + "-" + branch
		if prof, ok := profiles[name]; ok {
			return name, prof, true, nil
		}
	}
	if prof, ok := profiles[base]; ok {
		return base, prof, true, nil
	}
	return "", profileConfig{}, false, fmt.Errorf("unknown profile %q", base)
}

func detectBranch() string {
	out, err := exec.Command("git", "symbolic-ref", "--quiet", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func defaultRules(level string) []rule {
	return []rule{
		{Tag: "TODO", Level: level},
		{Tag: "FIXME", Level: levelError},
		{Tag: "HACK", Level: level},
		{Tag: "XXX", Level: levelError},
	}
}

func parseTags(value, level string) []rule {
	var rules []rule
	for _, part := range splitCSV(value) {
		tag, lvl, ok := strings.Cut(part, ":")
		if !ok || lvl == "" {
			lvl = level
		}
		rules = append(rules, rule{Tag: strings.TrimSpace(tag), Level: strings.TrimSpace(lvl)})
	}
	return rules
}

func splitCSV(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func validLevel(level string) bool {
	return level == levelWarn || level == levelError
}

func validRuleLevel(level string) bool {
	return validLevel(level) || level == levelOff
}

func tagRegexp(tag string) *regexp.Regexp {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(tag) + `\b`)
}

func (c *config) includes(path string) bool {
	path = normalizePath(path)
	if len(c.includesRE) > 0 && !matchAny(c.includesRE, path) {
		return false
	}
	return !matchAny(c.excludesRE, path)
}

func matchAny(patterns []*regexp.Regexp, path string) bool {
	for _, re := range patterns {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

func compileGlobs(patterns []string) ([]*regexp.Regexp, error) {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		re, err := globRegexp(pattern)
		if err != nil {
			return nil, fmt.Errorf("glob %q: %w", pattern, err)
		}
		out = append(out, re)
	}
	return out, nil
}

func globRegexp(pattern string) (*regexp.Regexp, error) {
	pattern = normalizePath(pattern)
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					b.WriteString("(.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(pattern[i])))
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

func normalizePath(path string) string {
	return strings.TrimPrefix(filepath.ToSlash(path), "./")
}

func checkFile(path string, rules []rule, only map[int]bool) ([]finding, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if isBinary(data) {
		return nil, nil
	}

	lines := strings.Split(string(data), "\n")
	goFile := strings.HasSuffix(path, ".go")
	commentLines := map[int]bool{}
	if goFile {
		commentLines, goFile = goCommentLines(path, data)
	}

	var findings []finding
	for i, line := range lines {
		number := i + 1
		ignored := strings.Contains(line, ignoreMarker)
		if i > 0 {
			prev := lines[i-1]
			prevLineNumber := i
			prevIsComment := !goFile || commentLines[prevLineNumber]
			if prevIsComment && (strings.Contains(prev, nextMarker) || standaloneIgnore(prev)) {
				ignored = true
			}
		}
		if goFile && !commentLines[number] {
			continue
		}
		if only != nil && !only[number] {
			continue
		}
		if ignored {
			continue
		}
		for _, r := range rules {
			if r.re.MatchString(line) {
				findings = append(findings, finding{
					Path:  path,
					Line:  number,
					Tag:   r.Tag,
					Level: r.Level,
					Text:  strings.TrimSpace(line),
				})
			}
		}
	}
	return findings, nil
}

// standaloneIgnore reports whether line is only an ignore directive comment
// (for example `// commentcheck:ignore`), which suppresses the next line too.
func standaloneIgnore(line string) bool {
	if !strings.Contains(line, ignoreMarker) {
		return false
	}
	rest := strings.ReplaceAll(line, ignoreMarker, "")
	for _, r := range rest {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func goCommentLines(path string, data []byte) (map[int]bool, bool) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, data, parser.ParseComments)
	if err != nil {
		return nil, false
	}
	lines := map[int]bool{}
	for _, group := range file.Comments {
		for _, comment := range group.List {
			start := fset.Position(comment.Pos()).Line
			end := fset.Position(comment.End()).Line
			for line := start; line <= end; line++ {
				lines[line] = true
			}
		}
	}
	return lines, true
}

func isBinary(data []byte) bool {
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	return bytes.IndexByte(data[:limit], 0) >= 0
}

func printFindings(findings []finding, format string, quiet bool) (errs, warns int) {
	for _, f := range findings {
		if f.Level == levelError {
			errs++
		} else {
			warns++
		}
		if quiet && f.Level != levelError {
			continue
		}
		if format == "github" {
			kind := "warning"
			if f.Level == levelError {
				kind = "error"
			}
			fmt.Printf("::%s file=%s,line=%d::%s: %s\n", kind, f.Path, f.Line, f.Tag, f.Text)
			continue
		}
		fmt.Printf("%s:%d: %s [%s] %s\n", f.Path, f.Line, f.Tag, f.Level, f.Text)
	}
	return errs, warns
}

func trackedFiles() ([]string, error) {
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var files []string
	for _, part := range bytes.Split(out, []byte{0}) {
		if len(part) > 0 {
			files = append(files, string(part))
		}
	}
	return files, nil
}

var hunkRe = regexp.MustCompile(`^@@ -[0-9]+(,[0-9]+)? \+([0-9]+)(,[0-9]+)? @@`)

func stagedLines(files []string) (map[string]map[int]bool, error) {
	args := []string{"diff", "--cached", "--unified=0", "--no-color", "--no-ext-diff", "--"}
	args = append(args, files...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --cached: %w", err)
	}
	return parseUnifiedDiff(out), nil
}

func parseUnifiedDiff(data []byte) map[string]map[int]bool {
	added := map[string]map[int]bool{}
	current := ""
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "+++ "):
			current = ""
			path := strings.TrimPrefix(line, "+++ ")
			if path == "/dev/null" {
				continue
			}
			current = normalizePath(strings.TrimPrefix(path, "b/"))
			if added[current] == nil {
				added[current] = map[int]bool{}
			}
		case strings.HasPrefix(line, "@@"):
			m := hunkRe.FindStringSubmatch(line)
			if m == nil || current == "" {
				continue
			}
			start, _ := strconv.Atoi(m[2])
			count := 1
			if m[3] != "" {
				count, _ = strconv.Atoi(strings.TrimPrefix(m[3], ","))
			}
			for l := start; l < start+count; l++ {
				added[current][l] = true
			}
		}
	}
	return added
}
