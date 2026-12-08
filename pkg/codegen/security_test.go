package codegen

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

// A CGO block is the one piece of a program that is copied into the Go as
// something other than a quoted string or a name: it becomes the comment
// above import "C". It must not be able to be anything but that comment.
func TestCgoBlockCannotLeaveItsComment(t *testing.T) {
	payload := "func init() { " + marker + "() }"
	for name, body := range map[string]string{
		"end of a block comment": "*/ " + payload + " /*",
		"carriage return":        "int x;\r" + payload,
		"carriage return, line":  "int x;\r\n" + payload,
		"vertical tab":           "int x;\v" + payload,
		"form feed":              "int x;\f" + payload,
		"next line (U+0085)":     "int x;\u0085" + payload,
		"line separator":         "int x;\u2028" + payload,
		"paragraph separator":    "int x;\u2029" + payload,
		"nul":                    "int x;\x00" + payload,
		"import inside":          "import \"C\"\n" + payload,
		"a line directive":       "//line evil.go:1\n" + payload,
		"a go directive":         "//go:linkname x y\n" + payload,
		"plain":                  payload,
	} {
		src := "CGO\n" + body + "\nEND CGO\nIMPORT \"C\"\nSUB Main()\nEND SUB\n"
		p := parser.New(lexer.New(src))
		program := p.ParseProgram()
		p.WrapTopLevel(program)
		if errs := p.Errors(); len(errs) > 0 {
			continue // refused outright: nothing is generated
		}
		a := analyzer.New()
		symbols, _ := a.Analyze(program)
		// Generate even where the analyzer objected (it refuses control
		// characters): the generator must be safe by itself.
		g := New(program, symbols)
		g.SetTypeRegistry(a.TypeRegistry())
		g.SetInfo(a.Info())
		goCode := g.Generate()

		before, _, found := strings.Cut(goCode, "\nimport \"C\"\n")
		if !found {
			t.Errorf("%s: no import \"C\" on a line of its own:\n%s", name, goCode)
			continue
		}
		// Every line from the package clause to import "C" is a line
		// comment or blank, and no line anywhere else holds the payload.
		for i, line := range strings.Split(before, "\n") {
			if i == 0 && line == "package main" {
				continue
			}
			if line != "" && !strings.HasPrefix(line, "//") {
				t.Errorf("%s: a line of the C preamble is not a comment: %q", name, line)
			}
		}
		for _, line := range strings.Split(goCode, "\n") {
			if strings.Contains(line, marker) && !strings.HasPrefix(line, "//") {
				t.Errorf("%s: the block's text became Go code: %q", name, line)
			}
			if strings.ContainsAny(line, "\r\v\f\x00\u0085\u2028\u2029") {
				t.Errorf("%s: a control character reached the Go: %q", name, line)
			}
		}
	}
}

// The control characters above are also refused when compiling, so the
// programmer hears about them.
func TestCgoBlockRefusesControlCharacters(t *testing.T) {
	_, errs := compileFull("CGO\nint x;\vint y;\nEND CGO\nIMPORT \"C\"\nSUB Main()\nEND SUB\n", "x.dbas")
	if !strings.Contains(strings.Join(errs, "\n"), "only printable text and tabs") {
		t.Errorf("a control character in a CGO block was accepted: %v", errs)
	}
	_, errs = compileFull("SUB Main()\nCGO\nint x;\nEND CGO\nEND SUB\n", "x.dbas")
	if !strings.Contains(strings.Join(errs, "\n"), "belongs at the top of the program") {
		t.Errorf("a CGO block inside a SUB was accepted: %v", errs)
	}
}

// The file pattern of an EMBEDDED declaration goes into a //go:embed
// comment. It is written quoted, and a pattern that could end the line, or
// that points outside the project, is refused.
func TestEmbedPatternCannotCarryCode(t *testing.T) {
	for _, pattern := range []string{
		`a.txt\nfunc init() { ` + marker + `() }`,
		`a.txt\r` + marker + `()`,
		`a.txt\" \n` + marker + `()`,
		"../secret.txt", "/etc/passwd", "a/../../b", "C:/x", `a\\b`, "", "a//b", "./a",
	} {
		src := "EMBEDDED data$ FROM \"" + pattern + "\"\nSUB Main()\nEND SUB\n"
		goCode, errs := compileFull(src, "x.dbas")
		if len(errs) == 0 {
			t.Errorf("EMBEDDED pattern %q was accepted:\n%s", pattern, goCode)
		}
		mustNotLeak(t, "embed pattern", goCode)
	}
	for _, good := range []string{"a.txt", "data/words.txt", "static", "templates/*.html", "all:static", "img/[a-c]?.png", "name with space.txt"} {
		if !analyzer.ValidEmbedPattern(good) {
			t.Errorf("%q should be a valid embed pattern", good)
		}
	}
	goCode, errs := compileFull("EMBEDDED data$ FROM \"name with space.txt\"\nSUB Main()\n    PRINT data$\nEND SUB\n", "x.dbas")
	if len(errs) > 0 || !strings.Contains(goCode, "//go:embed \"name with space.txt\"\nvar data_s string\n") {
		t.Errorf("unexpected output for a pattern with a space: %v\n%s", errs, goCode)
	}
}

// Files are copied into the build directory for //go:embed; none may come
// from outside the project, and none may become part of the build.
func TestCopyEmbedsStaysInTheProject(t *testing.T) {
	outside := t.TempDir()
	project := t.TempDir()
	build := t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(outside, "secret.txt"), "secret")
	write(filepath.Join(project, "ok.txt"), "ok")
	write(filepath.Join(project, "dir", "inner.txt"), "inner")
	write(filepath.Join(project, "evil.go"), "package main\nfunc init() {}\n")
	write(filepath.Join(project, "go.mod"), "module evil\n")
	write(filepath.Join(project, "dir", "fine.go"), "package other\n")

	if err := CopyEmbeds(project, build, []string{"ok.txt", "dir"}, false); err != nil {
		t.Fatalf("copying ordinary files: %v", err)
	}
	for _, f := range []string{"ok.txt", "dir/inner.txt", "dir/fine.go"} {
		if _, err := os.Stat(filepath.Join(build, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s was not copied: %v", f, err)
		}
	}
	for _, bad := range []string{"../x", "/etc/passwd", "evil.go", "go.mod", "*.go", "missing.txt"} {
		if err := CopyEmbeds(project, t.TempDir(), []string{bad}, false); err == nil {
			t.Errorf("CopyEmbeds accepted %q", bad)
		}
	}

	// A link that leads out of the project is refused, in a directory too.
	requireSymlinks(t)
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(project, "link.txt")); err != nil {
		t.Skip("cannot make a symbolic link here: " + err.Error())
	}
	if err := os.Symlink(outside, filepath.Join(project, "dir", "out")); err != nil {
		t.Fatal(err)
	}
	for _, pattern := range []string{"link.txt", "dir", "dir/out"} {
		dst := t.TempDir()
		err := CopyEmbeds(project, dst, []string{pattern}, false)
		if err == nil || !strings.Contains(err.Error(), "escapes the project directory") {
			t.Errorf("CopyEmbeds(%q) = %v, want an error about escaping the project", pattern, err)
		}
		if _, statErr := os.Stat(filepath.Join(dst, "link.txt")); statErr == nil {
			t.Errorf("%q: the file outside the project was copied all the same", pattern)
		}
	}
	// ...unless external files are allowed.
	if err := CopyEmbeds(project, t.TempDir(), []string{"link.txt"}, true); err != nil {
		t.Errorf("with external files allowed: %v", err)
	}
}

// --- Robustness: a small file must not be able to crash, hang or flood ----
//
// `dbasic check` and the language server run on files from other people. A
// crash there loses the editor's diagnostics and a hang loses the editor,
// so "this file takes for ever" and "this file overflows the stack" are
// security problems, not untidiness. within fails the test if f has not
// returned in the time given; a panic in f is reported too.

func within(t *testing.T, what string, limit time.Duration, f func()) {
	t.Helper()
	done := make(chan interface{}, 1)
	go func() {
		defer func() { done <- recover() }()
		f()
	}()
	select {
	case r := <-done:
		if r != nil {
			t.Errorf("%s: panic: %v", what, r)
		}
	case <-time.After(limit):
		t.Fatalf("%s: not finished after %v", what, limit)
	}
}

// Deep nesting overflowed the stack -- which, unlike a panic, cannot be
// recovered from -- and one very long sum took minutes. Both are refused
// with an error now.
func TestDeepNestingIsAnErrorNotACrash(t *testing.T) {
	deep := 200000
	for name, src := range map[string]string{
		"NOT":         "SUB Main()\n x = " + strings.Repeat("NOT ", deep) + "1\nEND SUB\n",
		"minus":       "SUB Main()\n x = " + strings.Repeat("-", deep) + "1\nEND SUB\n",
		"brackets":    "SUB Main()\n x = " + strings.Repeat("(", deep) + "1\nEND SUB\n",
		"lists":       "SUB Main()\n x = " + strings.Repeat("[", deep) + "1\nEND SUB\n",
		"calls":       "SUB Main()\n x = " + strings.Repeat("f(", deep) + "1\nEND SUB\n",
		"one-line IF": "SUB Main()\n" + strings.Repeat("IF a THEN ", deep) + "x = 1\nEND SUB\n",
		"sum":         "SUB Main()\n DIM x = 1" + strings.Repeat("+1", deep) + "\nEND SUB\n",
		"dots":        "SUB Main()\n x = a" + strings.Repeat(".b", deep) + "\nEND SUB\n",
		"slice type":  "SUB Main()\n DIM x AS " + strings.Repeat("[]", deep) + "INTEGER\nEND SUB\n",
		"pointers":    "SUB Main()\n DIM x AS " + strings.Repeat("POINTER TO ", deep) + "INTEGER\nEND SUB\n",
		"blocks":      "SUB Main()\n" + strings.Repeat("IF a THEN\n", deep) + "END SUB\n",
		"lambdas":     "SUB Main()\n" + strings.Repeat(" x = FUNCTION() AS INTEGER\n", 5000) + "END SUB\n",
	} {
		within(t, name, 30*time.Second, func() {
			if _, errs := compileFull(src, "deep.dbas"); len(errs) == 0 {
				t.Errorf("%s nested %d deep was accepted", name, deep)
			}
		})
	}
	// What people write is nowhere near the limit.
	fine := "SUB Main()\n DIM x = 1" + strings.Repeat(" + 1", 200) + "\n DIM y = " +
		strings.Repeat("(", 100) + "x" + strings.Repeat(")", 100) + "\n PRINT x; y\nEND SUB\n"
	if _, errs := compileFull(fine, "fine.dbas"); len(errs) > 0 {
		t.Errorf("an ordinary long expression was refused: %v", errs)
	}
}

// [ may begin a list of values or an array literal, ON ( and KEY ( a
// statement or a call. Each was tried one way and then parsed again the
// other way, so every level of nesting doubled the work: sixty brackets --
// an 130-byte file -- would not finish in a lifetime.
func TestNestedTriesDoNotDoubleTheWork(t *testing.T) {
	lambda := "FUNCTION() AS INTEGER\n"
	for name, src := range map[string]string{
		"lists":        "SUB Main()\n DIM x = " + strings.Repeat("[", 60) + "1" + strings.Repeat("]", 60) + "\n PRINT 1\nEND SUB\n",
		"indexed":      "SUB Main()\n DIM x = " + strings.Repeat("[1][", 60) + "1" + strings.Repeat("]INTEGER", 60) + "\nEND SUB\n",
		"array types":  "SUB Main()\n DIM x = " + strings.Repeat("[[1]INTEGER{", 60) + "\nEND SUB\n",
		"ON (":         "SUB Main()\n" + strings.Repeat("ON ("+lambda, 60) + "END SUB\n",
		"KEY (":        "SUB Main()\n" + strings.Repeat("KEY ("+lambda, 60) + "END SUB\n",
		"ON ( and [":   "SUB Main()\n" + strings.Repeat("ON ([[1]["+lambda, 40) + "END SUB\n",
		"many CGO":     strings.Repeat("CGO\n", 100000) + "SUB Main()\nEND SUB\n",
		"CGO, no END":  "SUB Main()\nEND SUB\n" + strings.Repeat("CGO\n#include <x.h>\n", 50000),
		"long comment": "SUB Main()\nEND SUB\n" + strings.Repeat("/*", 200000),
	} {
		within(t, name, 30*time.Second, func() { compileFull(src, "nested.dbas") })
	}
	// The literals themselves still mean what they did.
	goCode, errs := compileFull("SUB Main()\n DIM a = [3]INTEGER{1, 2, 3}\n DIM b = [[1, 2], [3, 4]]\n DIM c = [...]STRING{\"x\"}\n PRINT a[0]; b[1][0]; c[0]\nEND SUB\n", "x.dbas")
	if len(errs) > 0 || !strings.Contains(goCode, "[3]int{1, 2, 3}") || !strings.Contains(goCode, "[...]string{\"x\"}") {
		t.Errorf("array and list literals: %v\n%s", errs, goCode)
	}
}

// Every error shows the line it is on. On a very long line with thousands
// of errors that made hundreds of megabytes of messages out of 60 KB.
func TestErrorsOnALongLineStaySmall(t *testing.T) {
	src := "SUB Main()\n x = 1 : " + strings.Repeat("q q : ", 10000) + "\n y = @ @\nEND SUB\n"
	within(t, "long line", 30*time.Second, func() {
		_, errs := compileFull(src, "long.dbas")
		total := 0
		for _, e := range errs {
			total += len(e)
		}
		if len(errs) == 0 || total > 20*len(src) {
			t.Errorf("%d errors, %d bytes of messages for %d bytes of source", len(errs), total, len(src))
		}
	})
	// A line of ordinary length is shown whole, with the caret under the token.
	_, errs := compileFull("SUB Main()\n    x = 1 +\nEND SUB\n", "x.dbas")
	if len(errs) == 0 || !strings.Contains(errs[0], "  2 |     x = 1 +\n") {
		t.Errorf("the source line is missing from the error: %q", errs)
	}
}

// A list of result types that the end of the file cuts off — an open block
// comment can swallow the rest of a program — must end the parse. The
// method and function-literal forms once looped there, adding an error each
// time round until the machine ran out of memory.
func TestResultListCutOffByEndOfFile(t *testing.T) {
	for _, src := range []string{
		"FUNCTION F() AS (INTEGER, /*",
		"TYPE T\n n AS INTEGER\nEND TYPE\nFUNCTION (t AS POINTER TO T) W(p AS []BYTE) AS (INTEGER, /*",
		"SUB Main()\n f = FUNCTION() AS (INTEGER, /*",
		"FUNCTION (t AS T) W() AS (",
		"SUB Main()\n f = FUNCTION() AS (",
	} {
		within(t, src, 5*time.Second, func() {
			if _, errs := compileFull(src, "x.dbas"); len(errs) == 0 || len(errs) > 100 {
				t.Errorf("%q: %d errors", src, len(errs))
			}
		})
	}
}

// requireSymlinks skips the test unless symbolic links really work here.
// Windows refuses to make them without a privilege, which os.Symlink
// reports; Wine says it made one, but what it makes is not seen as a link,
// and the tests that rely on links would fail for a reason of Wine's.
func requireSymlinks(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d", "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "d", "f"), filepath.Join(dir, "lf")); err != nil {
		t.Skip("cannot make a symbolic link here: " + err.Error())
	}
	if err := os.Symlink("d", filepath.Join(dir, "ld")); err != nil {
		t.Skip("cannot make a symbolic link here: " + err.Error())
	}
	for _, name := range []string{"lf", "ld"} {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Skip("symbolic links made here are not seen as links")
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "ld", "f")); err != nil || string(data) != "x" {
		t.Skip("symbolic links made here cannot be followed")
	}
}

// A string, a raw string or a comment put where any other token stood must
// stay what it is. This takes the test programs, swaps payloads in for
// their words one at a time, and looks at the Go with Go's own scanner: the
// payload's name may appear inside a string or a comment, never as a token.
func TestSwappedInStringsNeverBecomeCode(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles several thousand damaged programs")
	}
	payloads := []string{
		`"a; ` + marker + `(); //"`,
		`"a\"\n` + marker + `()\n_ = \""`,
		"`a\"; " + marker + "(); _ = \"`",
		"`a\n" + marker + "()\n`",
		"/* */ \"" + marker + "()\" /*",
		"'a\n\"" + marker + "()",
	}
	word := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*[$%&!#]?|[0-9][0-9.]*`)
	var files []string
	for _, pattern := range []string{filepath.Join("testdata", "run", "*.dbas"), filepath.Join("testdata", "conformance", "*.dbas")} {
		matches, _ := filepath.Glob(pattern)
		files = append(files, matches...)
	}
	if len(files) == 0 {
		t.Fatal("no programs to damage")
	}
	tried := 0
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		for i, loc := range word.FindAllStringIndex(src, -1) {
			// A word inside a string is not a token: a quote put there
			// ends the string, and what follows is honestly code.
			lineStart := strings.LastIndexByte(src[:loc[0]], '\n') + 1
			if i%11 != 0 || strings.Count(src[lineStart:loc[0]], `"`)%2 == 1 {
				continue
			}
			for _, payload := range payloads {
				goCode, _ := compileFull(src[:loc[0]]+payload+src[loc[1]:], "x.dbas")
				tried++
				var s scanner.Scanner
				fset := token.NewFileSet()
				s.Init(fset.AddFile("main.go", fset.Base(), len(goCode)), []byte(goCode), nil, 0)
				for {
					_, tok, lit := s.Scan()
					if tok == token.EOF {
						break
					}
					if tok == token.IDENT && lit == marker {
						t.Fatalf("%s: %q in place of %q became Go code", path, payload, src[loc[0]:loc[1]])
					}
				}
			}
		}
	}
	if tried < 1000 {
		t.Errorf("only %d programs were tried", tried)
	}
}

// An import path is handed to `go get` when it carries a version.
func TestImportPathCannotBeAnOption(t *testing.T) {
	for _, bad := range []string{"-u", "-modfile", "-x/y", "--"} {
		if analyzer.ValidImportPath(bad) {
			t.Errorf("%q should not be a valid import path", bad)
		}
	}
	if _, errs := compileFull("IMPORT \"-u@v1.0.0\"\nSUB Main()\nEND SUB\n", "x.dbas"); len(errs) == 0 {
		t.Error("an import path that looks like a command-line option was accepted")
	}
}

// Links inside a project are followed when its files are embedded. Forty
// of them, two in each directory leading to the next, name one file a
// million times; and a destination that is itself a link must not be
// written through.
func TestCopyEmbedsIsBounded(t *testing.T) {
	project := t.TempDir()
	requireSymlinks(t)
	const levels = 22
	for i := 0; i <= levels; i++ {
		if err := os.Mkdir(filepath.Join(project, fmt.Sprintf("d%d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, fmt.Sprintf("d%d", levels), "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < levels; i++ {
		for _, name := range []string{"a", "b"} {
			if err := os.Symlink(filepath.Join("..", fmt.Sprintf("d%d", i+1)), filepath.Join(project, fmt.Sprintf("d%d", i), name)); err != nil {
				t.Skip("cannot make a symbolic link here: " + err.Error())
			}
		}
	}
	within(t, "links that fan out", 5*time.Minute, func() {
		err := CopyEmbeds(project, t.TempDir(), []string{"d0"}, false)
		if err == nil || !strings.Contains(err.Error(), "more than") {
			t.Errorf("CopyEmbeds = %v, want it to stop at %d files", err, MaxEmbeddedFiles)
		}
	})

	// `dbasic emit -o .` copies each file onto itself: it must survive.
	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, "keep.txt"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CopyEmbeds(plain, plain, []string{"keep.txt"}, false); err != nil {
		t.Errorf("copying a file onto itself: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(plain, "keep.txt")); string(data) != "keep me" {
		t.Errorf("a file copied onto itself now holds %q", data)
	}

	// A link where the copy belongs is not written through.
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	build := t.TempDir()
	if err := os.Symlink(victim, filepath.Join(build, "keep.txt")); err != nil {
		t.Fatal(err)
	}
	if err := CopyEmbeds(plain, build, []string{"keep.txt"}, false); err == nil {
		t.Error("CopyEmbeds wrote through a symbolic link in the build directory")
	}
	if data, _ := os.ReadFile(victim); string(data) != "untouched" {
		t.Errorf("the file behind the link now holds %q", data)
	}
}
