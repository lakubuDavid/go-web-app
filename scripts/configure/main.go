// Command configure adds a resource to an existing project: a model in
// internal/models, a service in internal/services and huma CRUD routes in
// internal/routes, following RULES.md.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

//go:embed templates/model.go.tmpl
var modelTemplate string

//go:embed templates/service.go.tmpl
var serviceTemplate string

//go:embed templates/routes.go.tmpl
var routesTemplate string

type options struct {
	root   string
	name   string
	fields string
	force  bool
}

type field struct {
	goName   string
	jsonName string
	column   string
	goType   string
	doc      string
}

type entity struct {
	goName      string
	goLower     string
	pluralGo    string
	pluralLower string
	snake       string
	pluralSnake string
	kebab       string
	pluralKebab string
	table       string
	fields      []field
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "configure:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	opts, err := parseArgs(args)
	if err != nil {
		return err
	}
	if opts.name == "" {
		return errors.New("usage: configure <entity> [--fields name:string,price:int] [--dir .] [--force]")
	}

	root, err := filepath.Abs(opts.root)
	if err != nil {
		return err
	}
	module, err := readModule(root)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "lib", "models", "querier.go")); err != nil {
		return fmt.Errorf("%s is not a go-web-app project: lib/models/querier.go not found", root)
	}

	ent, err := newEntity(opts.name, opts.fields)
	if err != nil {
		return err
	}
	files := []struct {
		rel     string
		content string
	}{
		{filepath.Join("internal", "models", ent.snake+".go"), renderModel(module, ent)},
		{filepath.Join("internal", "services", ent.snake+".go"), renderService(module, ent)},
		{filepath.Join("internal", "routes", ent.snake+".go"), renderRoutes(module, ent)},
	}

	var existing []string
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(root, f.rel)); err == nil {
			existing = append(existing, f.rel)
		}
	}
	if len(existing) > 0 && !opts.force {
		return fmt.Errorf("already exists: %s (use --force to overwrite)", strings.Join(existing, ", "))
	}

	for _, f := range files {
		content, err := format.Source([]byte(f.content))
		if err != nil {
			return fmt.Errorf("format %s: %w", f.rel, err)
		}
		path := filepath.Join(root, f.rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "created %s\n", f.rel)
	}

	fmt.Fprintf(out, "\nnext:\n")
	fmt.Fprintf(out, "  wire %sService into internal/app (New%sService(a.DB, a.Log))\n", ent.goName, ent.goName)
	fmt.Fprintf(out, "  call Register%sRoutes(a.API, a.%sService, a.Log) from cmd\n", ent.goName, ent.goName)
	fmt.Fprintf(out, "  create the %s table: mise run db:create create_%s\n", ent.table, ent.pluralSnake)
	return nil
}

func parseArgs(args []string) (options, error) {
	opts := options{root: "."}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			return options{}, errors.New("usage: configure <entity> [--fields name:string,price:int] [--dir .] [--force]")
		case arg == "--force" || arg == "-force":
			opts.force = true
		case arg == "--dir" || arg == "-dir":
			val, next, err := flagValue(args, i)
			if err != nil {
				return options{}, err
			}
			opts.root, i = val, next
		case strings.HasPrefix(arg, "--dir="):
			opts.root = strings.TrimPrefix(arg, "--dir=")
		case arg == "--fields" || arg == "-fields":
			val, next, err := flagValue(args, i)
			if err != nil {
				return options{}, err
			}
			opts.fields, i = val, next
		case strings.HasPrefix(arg, "--fields="):
			opts.fields = strings.TrimPrefix(arg, "--fields=")
		case strings.HasPrefix(arg, "-"):
			return options{}, fmt.Errorf("unknown flag %q", arg)
		default:
			if opts.name != "" {
				return options{}, fmt.Errorf("unexpected argument %q", arg)
			}
			opts.name = arg
		}
	}
	return opts, nil
}

func flagValue(args []string, i int) (string, int, error) {
	if i+1 >= len(args) {
		return "", i, fmt.Errorf("flag %q needs a value", args[i])
	}
	return args[i+1], i + 1, nil
}

func readModule(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read go.mod in %s: %w", root, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			module := strings.TrimSpace(strings.TrimPrefix(line, "module "))
			if module == "" {
				break
			}
			return module, nil
		}
	}
	return "", errors.New("go.mod has no module directive")
}

func newEntity(raw, fieldSpec string) (entity, error) {
	words, err := splitIdentifier(raw)
	if err != nil {
		return entity{}, fmt.Errorf("entity: %w", err)
	}
	last := words[len(words)-1]
	pluralWords := append(append([]string(nil), words[:len(words)-1]...), pluralize(last))
	e := entity{
		goName:      joinTitle(words),
		pluralGo:    joinTitle(pluralWords),
		pluralLower: lowerFirst(joinTitle(pluralWords)),
		snake:       strings.Join(words, "_"),
		pluralSnake: strings.Join(pluralWords, "_"),
		table:       strings.Join(pluralWords, "_"),
	}
	e.goLower = lowerFirst(e.goName)
	e.kebab = strings.ReplaceAll(e.snake, "_", "-")
	e.pluralKebab = strings.ReplaceAll(e.pluralSnake, "_", "-")

	fields, err := parseFields(fieldSpec)
	if err != nil {
		return entity{}, err
	}
	e.fields = fields
	return e, nil
}

func splitIdentifier(s string) ([]string, error) {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) == 0 {
		return nil, errors.New("name cannot be empty")
	}
	var words []string
	start := -1
	flush := func(end int) {
		if start >= 0 && end > start {
			words = append(words, strings.ToLower(string(runes[start:end])))
		}
		start = -1
	}
	for i, r := range runes {
		if r == '_' || r == '-' || unicode.IsSpace(r) {
			flush(i)
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return nil, fmt.Errorf("invalid character %q in %q", r, s)
		}
		if start < 0 {
			start = i
			continue
		}
		prev := runes[i-1]
		if unicode.IsUpper(r) {
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush(i)
				start = i
			}
		}
	}
	flush(len(runes))
	if len(words) == 0 {
		return nil, fmt.Errorf("no name words in %q", s)
	}
	if unicode.IsDigit(rune(words[0][0])) {
		return nil, fmt.Errorf("name %q cannot start with a digit", s)
	}
	return words, nil
}

func pluralize(word string) string {
	switch {
	case strings.HasSuffix(word, "s"), strings.HasSuffix(word, "x"), strings.HasSuffix(word, "z"),
		strings.HasSuffix(word, "ch"), strings.HasSuffix(word, "sh"):
		return word + "es"
	case len(word) > 1 && strings.HasSuffix(word, "y") && !strings.ContainsRune("aeiou", rune(word[len(word)-2])):
		return word[:len(word)-1] + "ies"
	default:
		return word + "s"
	}
}

func joinTitle(words []string) string {
	var b strings.Builder
	for _, w := range words {
		if w == "" {
			continue
		}
		runes := []rune(w)
		b.WriteRune(unicode.ToUpper(runes[0]))
		b.WriteString(string(runes[1:]))
	}
	return b.String()
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}

func parseFields(spec string) ([]field, error) {
	if strings.TrimSpace(spec) == "" {
		spec = "name:string"
	}
	seen := map[string]bool{}
	var fields []field
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		rawName, rawType, hasType := strings.Cut(part, ":")
		if !hasType || strings.TrimSpace(rawType) == "" {
			rawType = "string"
		}
		words, err := splitIdentifier(rawName)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", part, err)
		}
		goName := joinTitle(words)
		column := strings.Join(words, "_")
		if column == "id" || column == "created_at" || column == "updated_at" {
			return nil, fmt.Errorf("field %q is reserved (id, createdAt and updatedAt always exist)", rawName)
		}
		if seen[column] {
			return nil, fmt.Errorf("duplicate field %q", rawName)
		}
		seen[column] = true
		goType, err := fieldType(rawType)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", rawName, err)
		}
		jsonName := lowerFirst(goName)
		docParts := make([]string, len(words))
		for i, w := range words {
			docParts[i] = joinTitle([]string{w})
		}
		fields = append(fields, field{
			goName:   goName,
			jsonName: jsonName,
			column:   column,
			goType:   goType,
			doc:      strings.Join(docParts, " "),
		})
	}
	if len(fields) == 0 {
		return nil, errors.New("at least one field is required")
	}
	return fields, nil
}

func fieldType(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "string", "text":
		return "string", nil
	case "int":
		return "int", nil
	case "int64":
		return "int64", nil
	case "float", "float64":
		return "float64", nil
	case "bool":
		return "bool", nil
	case "time", "time.time", "timestamp":
		return "time.Time", nil
	default:
		return "", fmt.Errorf("unsupported type %q (use string, int, int64, float64, bool or time)", raw)
	}
}

func apply(tmpl string, e entity, pairs ...string) string {
	repl := []string{
		"{{MODULE}}", pairs[0],
		"{{Entity}}", e.goName,
		"{{entity}}", e.goLower,
		"{{PluralGo}}", e.pluralGo,
		"{{pluralLower}}", e.pluralLower,
		"{{Table}}", e.table,
		"{{kebab}}", e.kebab,
		"{{pluralKebab}}", e.pluralKebab,
	}
	repl = append(repl, pairs[1:]...)
	return strings.NewReplacer(repl...).Replace(tmpl)
}

func renderModel(module string, e entity) string {
	var structFields, createFields, scanDest, insertArgs, updateArgs strings.Builder
	columns := []string{"id"}
	placeholders := []string{"?"}
	insertArgNames := []string{"id"}
	updateSets := make([]string, 0, len(e.fields))
	updateArgNames := make([]string, 0, len(e.fields))
	scanNames := []string{"&" + e.goLower + ".ID"}

	for _, f := range e.fields {
		fmt.Fprintf(&structFields, "\t%s %s `json:%q doc:%q`\n", f.goName, f.goType, f.jsonName, f.doc)
		fmt.Fprintf(&createFields, "\t%s %s\n", f.goName, f.goType)
		columns = append(columns, f.column)
		placeholders = append(placeholders, "?")
		insertArgNames = append(insertArgNames, "in."+f.goName)
		updateSets = append(updateSets, f.column+" = ?")
		updateArgNames = append(updateArgNames, e.goLower+"."+f.goName)
		scanNames = append(scanNames, "&"+e.goLower+"."+f.goName)
	}
	columns = append(columns, "created_at", "updated_at")
	placeholders = append(placeholders, "?", "?")
	insertArgNames = append(insertArgNames, "now", "now")
	updateSets = append(updateSets, "updated_at = ?")
	updateArgNames = append(updateArgNames, "now", e.goLower+".ID")
	scanNames = append(scanNames, "&"+e.goLower+".CreatedAt", "&"+e.goLower+".UpdatedAt")

	fmt.Fprintf(&insertArgs, "%s", strings.Join(insertArgNames, ", "))
	fmt.Fprintf(&updateArgs, "%s", strings.Join(updateArgNames, ", "))
	for _, s := range scanNames {
		if scanDest.Len() > 0 {
			scanDest.WriteString(", ")
		}
		scanDest.WriteString(s)
	}

	return apply(modelTemplate, e, module,
		"{{STRUCT_FIELDS}}", structFields.String(),
		"{{CREATE_FIELDS}}", createFields.String(),
		"{{COLUMNS}}", strings.Join(columns, ", "),
		"{{PLACEHOLDERS}}", strings.Join(placeholders, ", "),
		"{{INSERT_ARGS}}", insertArgs.String(),
		"{{UPDATE_SETS}}", strings.Join(updateSets, ", "),
		"{{UPDATE_ARGS}}", updateArgs.String(),
		"{{SCAN_DEST}}", scanDest.String(),
	)
}

func renderService(module string, e entity) string {
	return apply(serviceTemplate, e, module)
}

func renderRoutes(module string, e entity) string {
	var bodyFields, createFields, updateFields strings.Builder
	timeImport := ""
	for _, f := range e.fields {
		if f.goType == "time.Time" {
			timeImport = "\t\"time\"\n"
		}
		fmt.Fprintf(&bodyFields, "\t\t%s %s `json:%q required:\"true\" doc:%q`\n", f.goName, f.goType, f.jsonName, f.doc)
		fmt.Fprintf(&createFields, "\t\t\t%s: in.Body.%s,\n", f.goName, f.goName)
		fmt.Fprintf(&updateFields, "\t\t\t%s: in.Body.%s,\n", f.goName, f.goName)
	}
	return apply(routesTemplate, e, module,
		"{{TIME_IMPORT}}", timeImport,
		"{{BODY_FIELDS}}", bodyFields.String(),
		"{{CREATE_PARAMS}}", createFields.String(),
		"{{UPDATE_FIELDS}}", updateFields.String(),
	)
}
