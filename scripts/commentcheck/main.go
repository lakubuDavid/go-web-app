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

	"github.com/BurntSushi/toml"
)

const (
	levelWarn    = "warn"
	levelError   = "error"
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

type config struct {
	Level string      `toml:"level"`
	Rules []rule      `toml:"rule"`
	Files filesConfig `toml:"files"`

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
	staged bool
	all    bool
	config string
	failOn string
	format string
	quiet  bool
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
	fs.StringVar(&opt.failOn, "fail-on", "", "fail level: warn or error")
	fs.StringVar(&opt.format, "format", "text", "output format: text or github")
	fs.BoolVar(&opt.quiet, "quiet", false, "print errors only")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := loadConfig(opt.config)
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

func loadConfig(path string) (*config, error) {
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

	if cfg.Level == "" {
		cfg.Level = levelWarn
	}
	if v := os.Getenv("COMMENTCHECK_LEVEL"); v != "" {
		cfg.Level = v
	}
	if !validLevel(cfg.Level) {
		return nil, fmt.Errorf("invalid level %q", cfg.Level)
	}

	if v := os.Getenv("COMMENTCHECK_TAGS"); v != "" {
		cfg.Rules = parseTags(v, cfg.Level)
	}
	for i := range cfg.Rules {
		if cfg.Rules[i].Level == "" {
			cfg.Rules[i].Level = cfg.Level
		}
		if cfg.Rules[i].Tag == "" {
			return nil, errors.New("rule with empty tag")
		}
		if !validLevel(cfg.Rules[i].Level) {
			return nil, fmt.Errorf("rule %q: invalid level %q", cfg.Rules[i].Tag, cfg.Rules[i].Level)
		}
	}
	if len(cfg.Rules) == 0 {
		cfg.Rules = defaultRules(cfg.Level)
	}

	if v := os.Getenv("COMMENTCHECK_EXCLUDE"); v != "" {
		cfg.Files.Exclude = append(cfg.Files.Exclude, splitCSV(v)...)
	}

	cfg.failOn = levelError
	if v := os.Getenv("COMMENTCHECK_FAIL_ON"); v != "" {
		cfg.failOn = v
	}

	for i := range cfg.Rules {
		cfg.Rules[i].re = tagRegexp(cfg.Rules[i].Tag)
	}
	var err error
	if cfg.includesRE, err = compileGlobs(cfg.Files.Include); err != nil {
		return nil, err
	}
	if cfg.excludesRE, err = compileGlobs(cfg.Files.Exclude); err != nil {
		return nil, err
	}
	return cfg, nil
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
		if only != nil && !only[number] {
			continue
		}
		if goFile && !commentLines[number] {
			continue
		}
		if strings.Contains(line, ignoreMarker) {
			continue
		}
		if i > 0 && strings.Contains(lines[i-1], nextMarker) {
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
