package codegen

import (
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

// The generated Go is compiled and run, so nothing in a .dbas file may reach
// it except as what it claims to be: a string stays inside its quotes, a
// name stays a name. These tests try to break out each way a piece of source
// text is copied into the Go.

const marker = "INJECTED_BY_SOURCE"

// mustNotLeak fails if the marker shows up in the Go as anything but the
// inside of a quoted string or a sanitised name.
func mustNotLeak(t *testing.T, what, goCode string) {
	t.Helper()
	for _, line := range strings.Split(goCode, "\n") {
		if !strings.Contains(line, marker) {
			continue
		}
		// As code, the payload would appear as a call.
		if strings.Contains(line, marker+"()") && !strings.Contains(line, `"`) {
			t.Errorf("%s: source text became Go code:\n%s", what, line)
		}
	}
}

func TestImportPathCannotCarryCode(t *testing.T) {
	src := "IMPORT \"fmt\\\"\\nfunc init() { " + marker + "() }\\nvar _ = \\\"\"\nSUB Main()\nEND SUB\n"
	goCode, errs := compileFull(src, "x.dbas")
	if len(errs) == 0 {
		t.Errorf("an import path containing quotes and line breaks was accepted:\n%s", goCode)
	}
	mustNotLeak(t, "import path", goCode)

	for _, good := range []string{"fmt", "encoding/json", "github.com/charmbracelet/bubbletea", "charm.land/lipgloss/v2", "gopkg.in/yaml.v3"} {
		if !analyzer.ValidImportPath(good) {
			t.Errorf("%q should be a valid import path", good)
		}
	}
	for _, bad := range []string{"", "fmt\"", "a b", "a\nb", "../x", "/abs", "x/", "a;b", "a`b"} {
		if analyzer.ValidImportPath(bad) {
			t.Errorf("%q should not be a valid import path", bad)
		}
	}
}

func TestTypeNameCannotCarryCode(t *testing.T) {
	// A string where a type name belongs, bare and after a package dot.
	for _, src := range []string{
		"SUB Main()\n    DIM x AS \"int = 0; " + marker + "(); var y int\"\nEND SUB\n",
		"IMPORT \"os\"\nSUB Main()\n    DIM x AS os.\"File; func init() { " + marker + "() }; var _ int\"\nEND SUB\n",
		"TYPE T IMPLEMENTS \"x; " + marker + "()\"\nEND TYPE\nSUB Main()\nEND SUB\n",
		"TYPE T\n    EMBED os.\"x; " + marker + "()\"\nEND TYPE\nSUB Main()\nEND SUB\n",
	} {
		goCode, errs := compileFull(src, "x.dbas")
		if len(errs) == 0 {
			t.Errorf("a string was accepted where a type name belongs:\n%s", src)
		}
		mustNotLeak(t, "type name", goCode)
	}
}

func TestSourceFileNameCannotCarryCode(t *testing.T) {
	src := "SUB Main()\n    PRINT \"hi\"\nEND SUB\n"
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	a := analyzer.New()
	symbols, _ := a.Analyze(program)
	g := New(program, symbols)
	g.SetInfo(a.Info())
	g.SetSourceFile("evil.dbas\nfunc init() { " + marker + "() }\n//")
	goCode := g.Generate()
	for _, line := range strings.Split(goCode, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "func init()") {
			t.Fatalf("a line break in the source file name started a new line of Go:\n%s", line)
		}
	}
}

func TestEmittedNamesAreOnlyNames(t *testing.T) {
	for in, want := range map[string]string{
		"total":          "total",
		"pkg.Type":       "pkg.Type",
		"name$":          "name_s",
		"x; os.Exit(1)":  "x__os.Exit_1_",
		"a\nb":           "a_b",
		"größe":          "größe",
		"count%":         "count_i",
		"evil`tick":      "evil_tick",
		"quote\"mark":    "quote_mark",
		"brace{}":        "brace__",
		"slash/*comment": "slash__comment",
	} {
		g := &Generator{statics: map[string]map[string]string{}}
		if got := g.toGoIdent(in); got != want {
			t.Errorf("toGoIdent(%q) = %q, want %q", in, got, want)
		}
	}
}

// IMPORT "path@version" pins a module. The version is handed to `go get`,
// so it must be nothing but a version; and it must never reach the Go source.
func TestImportVersionPin(t *testing.T) {
	src := "IMPORT \"github.com/google/uuid@v1.6.0\" AS uuid\nSUB Main()\n    PRINT uuid.NewString()\nEND SUB\n"
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	imp, ok := program.Statements[0].(*parser.ImportStatement)
	if !ok || imp.Package != "github.com/google/uuid" || imp.Version != "v1.6.0" {
		t.Fatalf("path and version were not separated: %+v", program.Statements[0])
	}
	goCode, errs := compileFull(src, "x.dbas")
	if len(errs) > 0 {
		t.Fatalf("a pinned import should compile: %v", errs)
	}
	if !strings.Contains(goCode, `uuid "github.com/google/uuid"`) || strings.Contains(goCode, "@v1.6.0") {
		t.Errorf("the version must not appear in the generated import:\n%s", goCode)
	}

	for _, good := range []string{"v1.6.0", "v0.0.0-20250128164007-98fd5ae11894", "v2.0.0-beta.1", "latest", "main"} {
		if !analyzer.ValidModuleVersion(good) {
			t.Errorf("%q should be a valid version", good)
		}
	}
	for _, bad := range []string{"", "-u", "v1 -exec=x", "v1;rm", "v1\n", "v1$(x)", "../x"} {
		if analyzer.ValidModuleVersion(bad) {
			t.Errorf("%q should not be a valid version", bad)
		}
	}
	if _, errs := compileFull("IMPORT \"fmt@-modfile=x\"\nSUB Main()\nEND SUB\n", "x.dbas"); len(errs) == 0 {
		t.Error("a version that looks like a command-line option was accepted")
	}
}
