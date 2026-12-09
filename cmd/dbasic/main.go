package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/codegen"
	"github.com/zditech/dbasic/pkg/formatter"
	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
	"github.com/zditech/dbasic/pkg/preprocessor"
)

const version = "0.6.0"

var (
	programArgs           []string // arguments for the program `dbasic run` starts
	debugMode             bool
	verboseMode           bool
	outputFile            string
	targetSpec            string
	offlineMode           bool
	fmtWrite              bool
	fmtList               bool
	allowExternalIncludes bool
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		exit(1)
	}

	command := os.Args[1]

	// Handle flags after command
	flagSet := flag.NewFlagSet(command, flag.ExitOnError)
	flagSet.BoolVar(&debugMode, "debug", false, "Enable debug mode (include source line comments)")
	flagSet.BoolVar(&verboseMode, "v", false, "Verbose output")
	flagSet.StringVar(&outputFile, "o", "", "Output file name")
	flagSet.StringVar(&targetSpec, "target", "", "Cross-compile target as os/arch (e.g. windows/amd64, linux/arm64, darwin/arm64)")
	flagSet.BoolVar(&offlineMode, "offline", false, "Build using only cached Go modules (sets GOPROXY=off and pins to the latest cached versions; useful when proxy.golang.org is unreachable)")
	flagSet.BoolVar(&fmtWrite, "w", false, "Write formatted output back to source file (fmt only)")
	flagSet.BoolVar(&fmtList, "l", false, "List files whose formatting differs from the formatter's output (fmt only)")
	flagSet.BoolVar(&allowExternalIncludes, "allow-external-includes", false, "Permit INCLUDE of files outside the project directory (absolute paths or ../ traversal). Off by default for safety.")

	// Flags and file names may come in either order: `dbasic fmt -w a.dbas`
	// and `dbasic fmt a.dbas -w` mean the same.
	// Everything after a lone `--` belongs to the program being run:
	//     dbasic run notes.dbas -- todo.txt --verbose
	cmdArgs := os.Args[2:]
	for i, a := range cmdArgs {
		if a == "--" {
			programArgs = cmdArgs[i+1:]
			cmdArgs = cmdArgs[:i]
			break
		}
	}
	flags, files := splitArgs(flagSet, cmdArgs)
	needFile := func(usage string) string {
		flagSet.Parse(flags)
		if len(files) == 0 {
			errorf("no input file specified")
			fmt.Fprintln(os.Stderr, "Usage: "+usage)
			exit(1)
		}
		return files[0]
	}

	switch command {
	case "build":
		build(needFile("dbasic build [-o output] [-debug] [--target os/arch] [--offline] <file.dbas>"), outputFile)
	case "run":
		run(needFile("dbasic run [-debug] <file.dbas> [-- program arguments]"))
	case "emit":
		emit(needFile("dbasic emit [-debug] [-o directory] <file.dbas>"))
	case "check":
		check(needFile("dbasic check <file.dbas>"))
	case "fmt", "format":
		needFile("dbasic fmt [-w] [-l] <file.dbas>...")
		formatFiles(files)
	case "doc":
		docFile(needFile("dbasic doc [-o output.md] <file.dbas>"), outputFile)
	case "test":
		flagSet.Parse(flags)
		path := "."
		if len(files) > 0 {
			path = files[0]
		}
		testCommand(path)
	case "version", "-version", "--version":
		fmt.Printf("DBasic Compiler v%s\n", version)
	case "help", "-help", "--help", "-h":
		printUsage()
	default:
		// Treat as file if it ends with .dbas
		if strings.HasSuffix(command, ".dbas") {
			programArgs = os.Args[2:]
			run(command)
		} else {
			errorf("unknown command: %s", command)
			printUsage()
			exit(1)
		}
	}
}

// splitArgs separates a command's flags from its file names, so that they
// can be given in any order. A flag that takes a value (-o out, --target
// os/arch) keeps the argument that follows it.
func splitArgs(fs *flag.FlagSet, args []string) (flags, files []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if len(arg) < 2 || arg[0] != '-' {
			files = append(files, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") {
			continue // -o=out carries its own value
		}
		f := fs.Lookup(name)
		if f == nil {
			continue // unknown: flag.Parse reports it
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return flags, files
}

// tempDirs are the build directories made so far. A deferred RemoveAll does
// not run when the command ends through os.Exit -- which is how every
// failed build, and every program that returns a non-zero status, ends it
// -- so exit removes them: nothing of a program is left behind in /tmp.
var tempDirs []string

func exit(code int) {
	for _, dir := range tempDirs {
		os.RemoveAll(dir)
	}
	os.Exit(code)
}

// errorf prints an error message to stderr
func errorf(format string, args ...interface{}) {
	fmt.Fprint(os.Stderr, termSafe(fmt.Sprintf("error: "+format+"\n", args...)))
}

// termSafe makes a diagnostic fit to print on a terminal. An error message
// quotes the source it is about -- the offending line, a name, a file name
// -- and `dbasic check` is run on files from other people. A file must not
// be able to drive the terminal through its own error messages (clear the
// screen, hide text, change the window title), so every control character
// but the newline and the tab is shown as \xNN instead of being sent.
func termSafe(s string) string {
	clean := true
	for i := 0; i < len(s) && clean; i++ {
		c := s[i]
		clean = (c >= 0x20 && c < 0x7f) || c == '\n' || c == '\t'
	}
	if clean {
		return s
	}
	var sb strings.Builder
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		switch {
		case r == '\n' || r == '\t':
			sb.WriteRune(r)
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&sb, "\\x%02x", s[0])
		case r < 0x20 || (r >= 0x7f && r < 0xa0):
			// C0 controls, DEL, and the C1 controls (U+009B is a
			// one-character ESC [ to many terminals).
			fmt.Fprintf(&sb, "\\x%02x", r)
		case r == 0x2028 || r == 0x2029 || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069):
			// Line separators and the bidirectional overrides, which
			// reorder what is shown.
			fmt.Fprintf(&sb, "\\u%04x", r)
		default:
			sb.WriteString(s[:size])
		}
		s = s[size:]
	}
	return sb.String()
}

// goToolFilter strips noise from `go build` / `go mod tidy` stderr so the
// user sees DBasic-flavored diagnostics. Drops the `# dbasic_program` and
// `# command-line-arguments` package-header lines and rewrites Go-side path
// hints when they reference the temp file `main.go` or `dbasic_program`.
type goToolFilter struct {
	out io.Writer
	buf bytes.Buffer
}

func (f *goToolFilter) Write(p []byte) (int, error) {
	f.buf.Write(p)
	for {
		idx := bytes.IndexByte(f.buf.Bytes(), '\n')
		if idx < 0 {
			break
		}
		line := f.buf.Next(idx + 1)
		clean := cleanGoToolLine(string(line))
		if clean == "" {
			continue
		}
		if _, err := io.WriteString(f.out, clean); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (f *goToolFilter) Flush() {
	if f.buf.Len() == 0 {
		return
	}
	clean := cleanGoToolLine(f.buf.String())
	if clean != "" {
		io.WriteString(f.out, clean)
	}
	f.buf.Reset()
}

func cleanGoToolLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "# dbasic_program") ||
		strings.HasPrefix(trimmed, "# command-line-arguments") {
		return ""
	}
	// Strip the temp `main.go` / `dbasic_program` references that occasionally
	// surface in dependency errors. Leave file:line references that already
	// point to .dbas alone (handled by //line directives).
	if strings.Contains(line, "/dbasic-") && strings.Contains(line, "/main.go") {
		// Pattern: /tmp/dbasic-XXXX/main.go:LINE: msg → main.go:LINE: msg
		if i := strings.Index(line, "/main.go"); i >= 0 {
			j := strings.LastIndex(line[:i], "/")
			if j >= 0 {
				line = line[j+1:]
			}
		}
	}
	line = rewriteGoErrorPhrasing(line)
	return cleanGoToolMultilineHints(line)
}

// rewriteGoErrorPhrasing translates common Go compiler diagnostic wordings
// into BASIC-flavored phrasing so users aren't reading Go-isms in errors
// that originated from their .dbas source. The transforms are line-based;
// each rule is tried in order, and the first match wins.
func rewriteGoErrorPhrasing(line string) string {
	// Preserve trailing newline so the caller's line buffering still works.
	suffix := ""
	if strings.HasSuffix(line, "\n") {
		suffix = "\n"
		line = strings.TrimRight(line, "\n")
	}
	for _, r := range goErrorRewrites {
		if m := r.re.FindStringSubmatch(line); m != nil {
			return r.fn(m) + suffix
		}
	}
	return line + suffix
}

// simplifyGoTypeDesc reduces Go's wordy in-paren type descriptions to a bare
// type name when possible. Examples:
//
//	"variable of type int"          → "int"
//	"untyped int constant"          → "int"
//	"untyped string constant"       → "string"
//	"constant 5 of type int"        → "int"
//	"value of type (int, error)"    → "(int, error)"
//	anything else                   → returned unchanged
func simplifyGoTypeDesc(desc string) string {
	if i := strings.Index(desc, " of type "); i >= 0 {
		return strings.TrimSpace(desc[i+len(" of type "):])
	}
	if strings.HasPrefix(desc, "untyped ") && strings.HasSuffix(desc, " constant") {
		return strings.TrimSuffix(strings.TrimPrefix(desc, "untyped "), " constant")
	}
	return desc
}

var goErrorRewrites = []struct {
	re *regexp.Regexp
	fn func([]string) string
}{
	// cannot use X (DESC) as T2 value in argument to F
	// DESC is "variable of type T", "untyped int constant", "constant 5 of type int", etc.
	{
		regexp.MustCompile(`^(.*?):\s*cannot use (.+?) \(([^)]+)\) as (\S+?) (?:value )?in argument to (\S+)`),
		func(m []string) string {
			callee := strings.TrimRight(m[5], ":,;")
			return fmt.Sprintf("%s: type mismatch: %s is %s but %s expects %s",
				m[1], m[2], simplifyGoTypeDesc(m[3]), callee, m[4])
		},
	},
	// cannot use X (DESC) as T2 value in <context>
	{
		regexp.MustCompile(`^(.*?):\s*cannot use (.+?) \(([^)]+)\) as (\S+?) (?:value )?in (\S+)`),
		func(m []string) string {
			return fmt.Sprintf("%s: type mismatch: cannot use %s (%s) as %s",
				m[1], m[2], simplifyGoTypeDesc(m[3]), m[4])
		},
	},
	// multiple-value F(...) (value of type (T1, T2)) in single-value context
	{
		regexp.MustCompile(`^(.*?):\s*multiple-value (.+?) \([^)]*type \(([^)]+)\)\) in single-value context`),
		func(m []string) string {
			return fmt.Sprintf("%s: %s returns multiple values (%s); assign all of them or discard with _", m[1], m[2], m[3])
		},
	},
	// undefined: X
	{
		regexp.MustCompile(`^(.*?):\s*undefined: (.+)$`),
		func(m []string) string {
			return fmt.Sprintf("%s: %s is not defined", m[1], m[2])
		},
	},
	// X (variable of type T) is not used  /  declared and not used
	{
		regexp.MustCompile(`^(.*?):\s*(\S+?) \([^)]*?of type (.+?)\) (?:is |declared and )(?:not used|declared but not used)`),
		func(m []string) string {
			return fmt.Sprintf("%s: variable %s (%s) is declared but never used", m[1], m[2], m[3])
		},
	},
	// declared and not used: X (older Go phrasing)
	{
		regexp.MustCompile(`^(.*?):\s*(\S+) declared and not used$`),
		func(m []string) string {
			return fmt.Sprintf("%s: variable %s is declared but never used", m[1], m[2])
		},
	},
	// X redeclared in this block
	{
		regexp.MustCompile(`^(.*?):\s*(\S+?) redeclared in this block`),
		func(m []string) string {
			return fmt.Sprintf("%s: %s is already declared in this scope", m[1], m[2])
		},
	},
	// not enough arguments in call to F
	{
		regexp.MustCompile(`^(.*?):\s*not enough arguments in call to (\S+)`),
		func(m []string) string {
			return fmt.Sprintf("%s: too few arguments passed to %s", m[1], m[2])
		},
	},
	// too many arguments in call to F
	{
		regexp.MustCompile(`^(.*?):\s*too many arguments in call to (\S+)`),
		func(m []string) string {
			return fmt.Sprintf("%s: too many arguments passed to %s", m[1], m[2])
		},
	},
	// assignment mismatch: N variables but M values
	{
		regexp.MustCompile(`^(.*?):\s*assignment mismatch: (\d+) variables? but (\d+) values?`),
		func(m []string) string {
			return fmt.Sprintf("%s: assignment mismatch: %s names on the left, %s values on the right", m[1], m[2], m[3])
		},
	},
	// invalid operation: X (mismatched types T1 and T2)
	{
		regexp.MustCompile(`^(.*?):\s*invalid operation: (.+?) \(mismatched types (.+?) and (.+?)\)`),
		func(m []string) string {
			return fmt.Sprintf("%s: cannot combine %s — types %s and %s do not match", m[1], m[2], m[3], m[4])
		},
	},
	// X does not implement Y (missing Z method)
	{
		regexp.MustCompile(`^(.*?):\s*(\S+) does not implement (\S+) \(missing (?:method )?(\S+) method\)`),
		func(m []string) string {
			return fmt.Sprintf("%s: %s does not satisfy interface %s — missing method %s", m[1], m[2], m[3], m[4])
		},
	},
	// X does not implement Y (M method has pointer receiver)
	{
		regexp.MustCompile(`^(.*?):\s*(\S+) does not implement (\S+) \((\S+) method has pointer receiver\)`),
		func(m []string) string {
			return fmt.Sprintf("%s: %s does not satisfy %s — method %s needs a POINTER TO receiver; pass @%s instead", m[1], m[2], m[3], m[4], m[2])
		},
	},
	// cannot send on receive-only channel
	{
		regexp.MustCompile(`^(.*?):\s*cannot send on receive-only channel`),
		func(m []string) string {
			return fmt.Sprintf("%s: cannot SEND on a receive-only channel", m[1])
		},
	},
	// cannot receive from send-only channel
	{
		regexp.MustCompile(`^(.*?):\s*(?:cannot receive from send-only channel|receive from send-only channel)`),
		func(m []string) string {
			return fmt.Sprintf("%s: cannot RECEIVE from a send-only channel", m[1])
		},
	},
	// X (untyped int constant N) overflows T
	{
		regexp.MustCompile(`^(.*?):\s*(.+?) \(untyped (\S+) constant (.+?)\) overflows (\S+)`),
		func(m []string) string {
			return fmt.Sprintf("%s: literal %s does not fit in %s", m[1], m[4], m[5])
		},
	},
	// non-name X on left side of :=
	{
		regexp.MustCompile(`^(.*?):\s*non-name (.+?) on left side of :=`),
		func(m []string) string {
			return fmt.Sprintf("%s: %s cannot appear on the left of an assignment — use a variable name", m[1], m[2])
		},
	},
	// cannot range over X (...)
	{
		regexp.MustCompile(`^(.*?):\s*cannot range over (.+?) \(.*?\)`),
		func(m []string) string {
			return fmt.Sprintf("%s: cannot iterate over %s — needs to be a slice, array, map, or channel", m[1], m[2])
		},
	},
	// missing return at end of function
	{
		regexp.MustCompile(`^(.*?):\s*missing return(?:\b| at end of function)`),
		func(m []string) string {
			return fmt.Sprintf("%s: function reached its end without RETURN", m[1])
		},
	},
}

// cleanGoToolMultilineHints rewrites tab-indented continuation lines that
// Go emits after certain errors (have/want blocks). These come on lines
// after the main error and use Go-flavored phrasing.
func cleanGoToolMultilineHints(line string) string {
	if strings.HasPrefix(line, "\thave ") {
		return "\tgot:      " + strings.TrimPrefix(line, "\thave ")
	}
	if strings.HasPrefix(line, "\twant ") {
		return "\texpected: " + strings.TrimPrefix(line, "\twant ")
	}
	return line
}

// warnf prints a warning message to stderr
func warnf(format string, args ...interface{}) {
	fmt.Fprint(os.Stderr, termSafe(fmt.Sprintf("warning: "+format+"\n", args...)))
}

// infof prints an info message to stderr (only in verbose mode)
func infof(format string, args ...interface{}) {
	if verboseMode {
		fmt.Fprintf(os.Stderr, "info: "+format+"\n", args...)
	}
}

func printUsage() {
	fmt.Println("DBasic Compiler - A BASIC to Go transpiler")
	fmt.Printf("Version %s\n\n", version)
	fmt.Println("Usage: dbasic <command> [options] [arguments]")
	fmt.Println("")
	fmt.Println("Commands:")
	fmt.Println("  build <file.dbas>     Compile to executable")
	fmt.Println("  run <file.dbas>       Compile and run")
	fmt.Println("  emit <file.dbas>      Output generated Go code")
	fmt.Println("  check <file.dbas>     Check for errors without compiling")
	fmt.Println("  fmt <file.dbas>...    Reformat source (use -w to write, -l to list)")
	fmt.Println("  doc <file.dbas>       Emit Markdown API docs (use -o to write to file)")
	fmt.Println("  test [path]           Run *_test.dbas files (subs named Test*)")
	fmt.Println("  version               Print version")
	fmt.Println("  help                  Print this help")
	fmt.Println("")
	fmt.Println("Options:")
	fmt.Println("  -o <file>             Output file name (for build)")
	fmt.Println("  -debug                Include source line comments in output")
	fmt.Println("  -v                    Verbose output")
	fmt.Println("  --target os/arch      Cross-compile (e.g. windows/amd64, linux/arm64)")
	fmt.Println("  --offline             Build using only cached Go modules")
	fmt.Println("  --allow-external-includes")
	fmt.Println("                        Permit INCLUDE outside the project dir (off by default)")
	fmt.Println("")
	fmt.Println("Examples:")
	fmt.Println("  dbasic build hello.dbas           # Creates hello executable")
	fmt.Println("  dbasic build -o myapp hello.dbas  # Creates myapp executable")
	fmt.Println("  dbasic run hello.dbas             # Compile and run")
	fmt.Println("  dbasic run notes.dbas -- a.txt    # ...passing arguments to the program")
	fmt.Println("  dbasic emit hello.dbas            # Print Go code to stdout")
	fmt.Println("  dbasic check hello.dbas           # Syntax/semantic check only")
}

// CompileResult holds the result of compilation
type CompileResult struct {
	GoCode     string
	SourceFile string
	Errors     []CompileError
	Warnings   []CompileError
	// Pins are the module versions the program asked for by writing
	// IMPORT "path@version", in source order ("path@version" each).
	Pins []string
	// Aux are the files that go beside main.go: the per-system halves of a
	// runtime helper (INKEY$).
	Aux []codegen.BuildFile
	// Embeds are the file patterns of the EMBEDDED declarations; the files
	// are copied beside main.go for //go:embed to find.
	Embeds []string
	// Cgo is set for a program with a CGO block or IMPORT "C": building it
	// needs cgo and a C compiler.
	Cgo bool
}

// checkCgo makes sure a program that uses cgo can be built here, and says
// plainly why not when it cannot. goos and goarch are the --target, empty
// for a build for this machine.
func checkCgo(result *CompileResult, goos, goarch string) error {
	if !result.Cgo {
		return nil
	}
	const what = "this program uses cgo (a CGO block or IMPORT \"C\")"
	if (goos != "" && goos != runtime.GOOS) || (goarch != "" && goarch != runtime.GOARCH) {
		return fmt.Errorf("%s and cannot be cross-compiled with --target: a cross-build is made with cgo switched off, "+
			"since it would need a C compiler for %s/%s. Build it on the machine it is for", what, goos, goarch)
	}
	goEnv := func(name string) string {
		out, err := exec.Command("go", "env", name).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	cc := goEnv("CC")
	if fields := strings.Fields(cc); len(fields) > 0 {
		cc = fields[0]
	}
	if _, err := exec.LookPath(cc); cc == "" || err != nil {
		return fmt.Errorf("%s, and no C compiler was found (looked for %q). Install gcc or clang, or set CC", what, cc)
	}
	if goEnv("CGO_ENABLED") != "1" {
		return fmt.Errorf("%s, and cgo is switched off (CGO_ENABLED=0). Set CGO_ENABLED=1", what)
	}
	return nil
}

// writeBuildFiles puts the generated program into dir: main.go and whatever
// has to stand beside it.
func writeBuildFiles(dir string, result *CompileResult) error {
	if err := writeGenerated(filepath.Join(dir, "main.go"), result.GoCode); err != nil {
		return err
	}
	for _, f := range result.Aux {
		if err := writeGenerated(filepath.Join(dir, f.Name), f.Content); err != nil {
			return err
		}
	}
	// EMBEDDED files are named relative to the program, and confined to
	// its directory just as INCLUDE is.
	return codegen.CopyEmbeds(filepath.Dir(result.SourceFile), dir, result.Embeds, allowExternalIncludes)
}

// writeGenerated writes one generated file. `dbasic emit -o DIR` may be
// pointed at the directory of a project that came from somewhere else, and
// such a project can hold a symbolic link called main.go that leads to any
// file the user can write. Writing through it would overwrite that file, so
// a link where a generated file belongs is refused.
func writeGenerated(path, content string) error {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s is in the way: it is %s, not an ordinary file; remove it first",
			path, describeMode(info.Mode()))
	}
	return os.WriteFile(path, []byte(content), 0644)
}

func describeMode(mode os.FileMode) string {
	switch {
	case mode&os.ModeSymlink != 0:
		return "a symbolic link"
	case mode.IsDir():
		return "a directory"
	}
	return "a special file"
}

// modulePins collects the IMPORT "path@version" requests of a program.
func modulePins(program *parser.Program) []string {
	var pins []string
	for _, st := range program.Statements {
		if imp, ok := st.(*parser.ImportStatement); ok && imp != nil && imp.Version != "" {
			pins = append(pins, imp.Package+"@"+imp.Version)
		}
	}
	return pins
}

// applyModulePins makes the temporary Go module use exactly the versions
// the program pinned. It runs before `go mod tidy`, which then keeps them
// (tidy adds what is missing; it does not move what is already required).
// Without a pin a build takes whatever version is newest that day.
func applyModulePins(dir string, pins []string, env []string) error {
	for _, pin := range pins {
		// After "--" nothing is an option, whatever it begins with.
		get := exec.Command("go", "get", "--", pin)
		get.Dir = dir
		get.Env = env
		filter := &goToolFilter{out: os.Stderr}
		get.Stderr = filter
		if err := get.Run(); err != nil {
			filter.Flush()
			return fmt.Errorf("pinning %s: %v", pin, err)
		}
	}
	return nil
}

// CompileError represents a compilation error with location
type CompileError struct {
	File    string
	Line    int
	Column  int
	Message string
	Phase   string // "lexer", "parser", "analyzer", "codegen"
}

func (e CompileError) String() string {
	if e.Line > 0 {
		if e.Column > 0 {
			return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Line, e.Column, e.Message)
		}
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.File, e.Message)
}

func compile(filename string) (*CompileResult, error) {
	result := &CompileResult{
		SourceFile: filename,
	}

	// Preprocess (handle INCLUDE directives)
	pp := preprocessor.New(filepath.Dir(filename))
	pp.SetAllowExternal(allowExternalIncludes)
	ppResult, err := pp.Process(filename)
	if err != nil {
		return nil, err
	}

	source := ppResult.Source

	if len(ppResult.IncludedFiles) > 1 {
		infof("preprocessing complete: %d files included", len(ppResult.IncludedFiles)-1)
	}

	infof("compiling %s (%d bytes)", filename, len(source))

	// Tokenize
	l := lexer.New(source)

	// Parse
	p := parser.New(l)
	program := p.ParseProgram()
	p.WrapTopLevel(program)

	if len(p.Errors()) > 0 {
		for _, e := range p.Errors() {
			result.Errors = append(result.Errors, CompileError{
				File:    filename,
				Message: e,
				Phase:   "parser",
			})
		}
		return result, fmt.Errorf("parsing failed with %d error(s)", len(p.Errors()))
	}

	infof("parsed %d statements", len(program.Statements))

	// Analyze
	a := analyzer.New()
	a.SetSource(string(source)) // Set source for error context
	symbols, errors := a.Analyze(program)

	if len(errors) > 0 {
		for _, e := range errors {
			result.Errors = append(result.Errors, CompileError{
				File:    filename,
				Message: e,
				Phase:   "analyzer",
			})
		}
		return result, fmt.Errorf("analysis failed with %d error(s)", len(errors))
	}

	// Check for Main sub
	if !a.HasMain() {
		result.Warnings = append(result.Warnings, CompileError{
			File:    filename,
			Message: "no Main() sub found - program may not execute",
			Phase:   "analyzer",
		})
	}

	infof("analysis complete, %d symbols defined", len(symbols.GlobalScope.AllSymbols()))

	// Generate Go code
	g := codegen.New(program, symbols)
	g.SetDebugMode(debugMode)
	g.SetTypeRegistry(a.TypeRegistry())
	g.SetInfo(a.Info())
	g.SetSourceFile(filepath.Base(filename)) // Set source file for error messages
	result.GoCode = g.Generate()
	result.Aux = g.AuxFiles()
	result.Embeds = g.EmbedPatterns()
	result.Cgo = g.UsesCgo()
	result.Pins = modulePins(program)

	infof("generated %d bytes of Go code", len(result.GoCode))

	return result, nil
}

func printErrors(result *CompileResult) {
	if result == nil {
		return
	}
	for _, e := range result.Errors {
		// If the message already contains formatting (newlines), print as-is
		if strings.Contains(e.Message, "\n") {
			fmt.Fprint(os.Stderr, termSafe(e.Message))
		} else {
			fmt.Fprintln(os.Stderr, termSafe(e.String()))
		}
	}
	for _, w := range result.Warnings {
		if strings.Contains(w.Message, "\n") {
			fmt.Fprint(os.Stderr, termSafe(w.Message))
		} else {
			fmt.Fprint(os.Stderr, termSafe(fmt.Sprintf("warning: %s\n", w.String())))
		}
	}
}

func check(filename string) {
	result, err := compile(filename)
	if err != nil {
		printErrors(result)
		errorf("%v", err)
		exit(1)
	}

	for _, w := range result.Warnings {
		warnf("%s", w.String())
	}

	fmt.Printf("%s: OK\n", filename)
}

// testCommand finds *_test.dbas files under path (or just path if it's
// a single file) and runs each one in test-runner mode: every SUB whose
// name starts with "Test" is invoked inside a recover() wrapper, and
// PASS/FAIL is reported. Exits non-zero if any test fails.
func testCommand(path string) {
	files, err := findTestFiles(path)
	if err != nil {
		errorf("scanning %s: %v", path, err)
		exit(1)
	}
	if len(files) == 0 {
		errorf("no *_test.dbas files found under %s", path)
		exit(1)
	}
	totalPassed, totalFailed := 0, 0
	for _, f := range files {
		fmt.Fprintf(os.Stderr, "--- %s ---\n", f)
		passed, failed, err := runTestFile(f)
		if err != nil {
			errorf("%s: %v", f, err)
			totalFailed++
			continue
		}
		totalPassed += passed
		totalFailed += failed
	}
	fmt.Fprintf(os.Stderr, "\n=== TOTAL: %d passed, %d failed across %d file(s) ===\n",
		totalPassed, totalFailed, len(files))
	if totalFailed > 0 {
		exit(1)
	}
}

func findTestFiles(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		if strings.HasSuffix(path, "_test.dbas") {
			return []string{path}, nil
		}
		return nil, fmt.Errorf("%s is not a *_test.dbas file", path)
	}
	var files []string
	err = filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if strings.HasSuffix(p, "_test.dbas") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

func runTestFile(filename string) (passed, failed int, err error) {
	pp := preprocessor.New(filepath.Dir(filename))
	ppResult, perr := pp.Process(filename)
	if perr != nil {
		return 0, 0, perr
	}
	source := ppResult.Source
	l := lexer.New(source)
	p := parser.New(l)
	program := p.ParseProgram()
	p.WrapTopLevel(program)
	if len(p.Errors()) > 0 {
		return 0, 0, fmt.Errorf("parse errors: %v", p.Errors())
	}

	// Find Test* SUBs.
	var testNames []string
	for _, st := range program.Statements {
		if ss, ok := st.(*parser.SubStatement); ok {
			if strings.HasPrefix(ss.Name.Value, "Test") {
				testNames = append(testNames, ss.Name.Value)
			}
		}
	}
	if len(testNames) == 0 {
		fmt.Fprintf(os.Stderr, "  (no Test* subs)\n")
		return 0, 0, nil
	}

	a := analyzer.New()
	a.SetSource(source)
	symbols, errs := a.Analyze(program)
	if len(errs) > 0 {
		return 0, 0, fmt.Errorf("analyze errors: %v", errs)
	}

	g := codegen.New(program, symbols)
	g.SetTypeRegistry(a.TypeRegistry())
	g.SetInfo(a.Info())
	g.SetSourceFile(filepath.Base(filename))
	g.SetTestMode(testNames)
	goCode := g.Generate()
	if err := checkCgo(&CompileResult{Cgo: g.UsesCgo()}, "", ""); err != nil {
		return 0, 0, err
	}

	tempDir, err := os.MkdirTemp("", "dbasic-test-*")
	if err != nil {
		return 0, 0, err
	}
	defer os.RemoveAll(tempDir)
	if err := writeBuildFiles(tempDir, &CompileResult{GoCode: goCode, SourceFile: filename, Aux: g.AuxFiles(), Embeds: g.EmbedPatterns()}); err != nil {
		return 0, 0, err
	}
	cmdInit := exec.Command("go", "mod", "init", "dbasic_test")
	cmdInit.Dir = tempDir
	if err := cmdInit.Run(); err != nil {
		return 0, 0, err
	}
	if err := applyModulePins(tempDir, modulePins(program), os.Environ()); err != nil {
		return 0, 0, err
	}
	cmdTidy := exec.Command("go", "mod", "tidy")
	cmdTidy.Dir = tempDir
	cmdTidy.Stderr = &goToolFilter{out: os.Stderr}
	_ = cmdTidy.Run()

	cmdRun := exec.Command("go", "run", ".")
	cmdRun.Dir = tempDir
	out, runErr := cmdRun.CombinedOutput()
	os.Stdout.Write(out)

	// Parse the summary line "=== N passed, M failed ==="
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "=== ") {
			var p, f int
			if _, scanErr := fmt.Sscanf(line, "=== %d passed, %d failed ===", &p, &f); scanErr == nil {
				passed, failed = p, f
			}
		}
	}
	if runErr != nil && failed == 0 {
		// non-zero exit but we couldn't parse a summary — treat as one fail
		failed = 1
	}
	return passed, failed, nil
}

// docFile emits Markdown API documentation for a single .dbas source.
// Walks top-level TYPE/SUB/FUNCTION/CONST/method declarations and
// renders each with its signature and any preceding `'` comments as the
// description. Writes to stdout by default; if outFile is non-empty,
// writes to that path.
func docFile(filename, outFile string) {
	src, err := os.ReadFile(filename)
	if err != nil {
		errorf("reading %s: %v", filename, err)
		exit(1)
	}
	l := lexer.New(string(src))
	tokens := l.Tokenize()
	// Build a map of comment-line → text so we can attach leading
	// comment blocks to declarations by line number.
	commentByLine := make(map[int]string)
	for _, t := range tokens {
		if t.Type == lexer.TOKEN_COMMENT {
			commentByLine[t.Line] = t.Literal
		}
	}
	// Re-parse for the AST.
	p := parser.New(lexer.New(string(src)))
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		errorf("could not parse %s — fix errors first:", filename)
		for _, e := range p.Errors() {
			fmt.Fprintln(os.Stderr, e)
		}
		exit(1)
	}

	var sb strings.Builder
	title := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	sb.WriteString("# " + title + "\n\n")
	sb.WriteString("Generated from `" + filepath.Base(filename) + "` by `dbasic doc`.\n\n")

	for _, st := range prog.Statements {
		emitDocFor(&sb, st, commentByLine)
	}

	out := sb.String()
	if outFile == "" {
		fmt.Print(out)
		return
	}
	if err := os.WriteFile(outFile, []byte(out), 0644); err != nil {
		errorf("writing %s: %v", outFile, err)
		exit(1)
	}
	fmt.Fprintf(os.Stderr, "Wrote: %s\n", outFile)
}

func emitDocFor(sb *strings.Builder, st parser.Statement, comments map[int]string) {
	var heading, sig string
	var line int
	switch s := st.(type) {
	case *parser.TypeStatement:
		heading = "type " + s.Name.Value
		line = s.Token.Line
		if s.Underlying != nil {
			// A one-line type: TYPE Celsius AS DOUBLE, or the alias
			// TYPE Float = DOUBLE.
			word := " AS "
			if s.Alias {
				word = " = "
			}
			sig = "TYPE " + s.Name.Value + word + typeSpecStr(s.Underlying)
			break
		}
		sig = "TYPE " + s.Name.Value + "\n"
		for _, e := range s.Embedded {
			if e.Pointer {
				sig += "    EMBED POINTER TO " + e.TypeName + "\n"
				continue
			}
			sig += "    EMBED " + e.TypeName + "\n"
		}
		for _, f := range s.Fields {
			sig += "    " + f.Name.Value + " AS " + typeSpecStr(f.Type) + "\n"
		}
		sig += "END TYPE"
	case *parser.InterfaceStatement:
		heading = "interface " + s.Name.Value
		line = s.Token.Line
		sig = "INTERFACE " + s.Name.Value + "\n"
		for _, e := range s.Embedded {
			sig += "    EMBED " + e + "\n"
		}
		for _, set := range s.TypeSets {
			sig += "    " + typeSpecStr(set) + "\n"
		}
		for _, m := range s.Methods {
			word := "FUNCTION "
			if len(m.ReturnTypes) == 0 {
				word = "SUB "
			}
			sig += "    " + word + m.Name.Value + paramSigDoc(m.Params) + retSigDoc(m.ReturnTypes) + "\n"
		}
		sig += "END INTERFACE"
	case *parser.EnumStatement:
		heading = "enum " + s.Name.Value
		line = s.Token.Line
		sig = "ENUM " + s.Name.Value + "\n"
		for _, m := range s.Members {
			sig += "    " + m.Name.Value
			if m.Value != nil {
				sig += " = " + m.Value.String()
			}
			sig += "\n"
		}
		sig += "END ENUM"
	case *parser.SubStatement:
		heading = "sub " + s.Name.Value
		line = s.Token.Line
		sig = "SUB " + s.Name.Value + paramSigDoc(s.Params)
	case *parser.FunctionStatement:
		heading = "function " + s.Name.Value
		line = s.Token.Line
		sig = "FUNCTION " + s.Name.Value + paramSigDoc(s.Params) + retSigDoc(s.ReturnTypes)
	case *parser.MethodStatement:
		recv := typeSpecStr(s.ReceiverType)
		recvName := ""
		if s.ReceiverName != nil {
			recvName = s.ReceiverName.Value
		}
		heading = recv + "." + s.Name.Value
		line = s.Token.Line
		sig = "FUNCTION (" + recvName + " AS " + recv + ") " + s.Name.Value + paramSigDoc(s.Params) + retSigDoc(s.ReturnTypes)
	case *parser.ConstStatement:
		heading = "const " + s.Name.Value
		line = s.Token.Line
		sig = "CONST " + s.Name.Value
		if s.Type != nil {
			sig += " AS " + typeSpecStr(s.Type)
		} else if s.Value != nil {
			sig += " = " + s.Value.String()
		}
	case *parser.DimStatement:
		heading = "var " + s.Name.Value
		line = s.Token.Line
		sig = "DIM " + s.Name.Value
		if s.Type != nil {
			sig += " AS " + typeSpecStr(s.Type)
		} else if s.Value != nil {
			sig += " = " + s.Value.String()
		}
	default:
		return
	}

	sb.WriteString("## " + heading + "\n\n")
	if doc := gatherLeadingComments(comments, line); doc != "" {
		sb.WriteString(doc + "\n\n")
	}
	sb.WriteString("```dbasic\n")
	sb.WriteString(sig)
	sb.WriteString("\n```\n\n")
}

// gatherLeadingComments collects consecutive `'` comment lines immediately
// preceding `line` and joins them as a single Markdown paragraph.
func gatherLeadingComments(comments map[int]string, line int) string {
	var lines []string
	for l := line - 1; l > 0; l-- {
		c, ok := comments[l]
		if !ok {
			break
		}
		lines = append([]string{c}, lines...)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func paramSigDoc(params []*parser.Parameter) string {
	parts := make([]string, 0, len(params))
	for _, p := range params {
		s := p.Name.Value + " AS " + typeSpecStr(p.Type)
		if p.ByRef {
			s = "BYREF " + s
		}
		parts = append(parts, s)
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func retSigDoc(rets []*parser.TypeSpec) string {
	if len(rets) == 0 {
		return ""
	}
	if len(rets) == 1 {
		return " AS " + typeSpecStr(rets[0])
	}
	parts := make([]string, len(rets))
	for i, r := range rets {
		parts[i] = typeSpecStr(r)
	}
	return " AS (" + strings.Join(parts, ", ") + ")"
}

func typeSpecStr(ts *parser.TypeSpec) string {
	if ts == nil {
		return ""
	}
	return ts.String()
}

func formatFiles(filenames []string) {
	exitCode := 0
	for _, fn := range filenames {
		src, err := os.ReadFile(fn)
		if err != nil {
			errorf("reading %s: %v", fn, err)
			exitCode = 1
			continue
		}
		out, err := formatter.Format(string(src))
		if err != nil {
			errorf("formatting %s: %v", fn, err)
			exitCode = 1
			continue
		}
		switch {
		case fmtList:
			if string(src) != out {
				fmt.Println(fn)
			}
		case fmtWrite:
			if string(src) == out {
				continue
			}
			if err := os.WriteFile(fn, []byte(out), 0644); err != nil {
				errorf("writing %s: %v", fn, err)
				exitCode = 1
			}
		default:
			fmt.Print(out)
		}
	}
	if exitCode != 0 {
		exit(exitCode)
	}
}

func emit(filename string) {
	result, err := compile(filename)
	if err != nil {
		printErrors(result)
		errorf("%v", err)
		exit(1)
	}

	for _, w := range result.Warnings {
		warnf("%s", w.String())
	}

	// -o names a directory to write the whole program into: main.go and
	// any files that belong beside it.
	if outputFile != "" {
		err := os.MkdirAll(outputFile, 0755)
		if err == nil {
			err = writeBuildFiles(outputFile, result)
		}
		if err != nil {
			errorf("writing %s: %v", outputFile, err)
			exit(1)
		}
		return
	}
	fmt.Print(result.GoCode)
	if n := len(result.Aux) + len(result.Embeds); n > 0 {
		fmt.Fprintf(os.Stderr, "note: to build, this program needs %d more file(s) beside main.go; `dbasic emit -o DIR` writes them all\n", n)
	}
}

func build(filename, outputName string) {
	result, err := compile(filename)
	if err != nil {
		printErrors(result)
		errorf("%v", err)
		exit(1)
	}

	for _, w := range result.Warnings {
		warnf("%s", w.String())
	}

	// Parse cross-compile target
	goos, goarch, err := parseTarget(targetSpec)
	if err != nil {
		errorf("%v", err)
		exit(1)
	}

	if err := checkCgo(result, goos, goarch); err != nil {
		errorf("%v", err)
		exit(1)
	}

	// Determine output name (auto-append .exe for windows targets)
	if outputName == "" {
		base := filepath.Base(filename)
		outputName = strings.TrimSuffix(base, filepath.Ext(base))
		if goos == "windows" && !strings.HasSuffix(outputName, ".exe") {
			outputName += ".exe"
		}
	}

	// Create temp directory for Go files
	tempDir, err := os.MkdirTemp("", "dbasic-*")
	if err != nil {
		errorf("creating temp directory: %v", err)
		exit(1)
	}
	defer os.RemoveAll(tempDir)
	tempDirs = append(tempDirs, tempDir)

	// Write the Go source
	if err = writeBuildFiles(tempDir, result); err != nil {
		errorf("preparing the build: %v", err)
		exit(1)
	}

	// Initialize Go module in temp directory
	modInit := exec.Command("go", "mod", "init", "dbasic_program")
	modInit.Dir = tempDir
	modInit.Stdout = nil
	modInit.Stderr = nil
	if err := modInit.Run(); err != nil {
		errorf("initializing Go module: %v", err)
		exit(1)
	}

	// Offline mode: scan the user's module cache for the modules this
	// program imports, append them as require lines to go.mod, and force
	// `go mod tidy` to use only cached entries (no proxy, no checksum DB).
	tidyEnv := os.Environ()
	if offlineMode {
		projectGo := readGoDirective(filepath.Join(tempDir, "go.mod"))
		requires := findRequiresForOffline(result.GoCode, projectGo)
		if len(requires) > 0 {
			if err := appendRequires(filepath.Join(tempDir, "go.mod"), requires); err != nil {
				errorf("writing offline requires: %v", err)
				exit(1)
			}
			infof("offline: pinned %d cached module(s)", len(requires))
		}
		tidyEnv = append(tidyEnv, "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=-mod=mod")
	}

	// Versions the program pinned with IMPORT "path@version" go in first.
	if err := applyModulePins(tempDir, result.Pins, tidyEnv); err != nil {
		errorf("%v", err)
		exit(1)
	}

	// Run go mod tidy to fetch dependencies
	modTidy := exec.Command("go", "mod", "tidy")
	modTidy.Dir = tempDir
	modTidy.Stdout = nil
	tidyFilter := &goToolFilter{out: os.Stderr}
	modTidy.Stderr = tidyFilter
	modTidy.Env = tidyEnv
	if err := modTidy.Run(); err != nil {
		tidyFilter.Flush()
		if !offlineMode {
			fmt.Fprintln(os.Stderr, "hint: if proxy.golang.org is unreachable but you have the modules cached locally, retry with --offline")
		}
		errorf("fetching dependencies: %v", err)
		exit(1)
	}

	// Determine output path
	var outputPath string
	if filepath.IsAbs(outputName) {
		// Absolute path - use as-is
		outputPath = outputName
	} else {
		// Relative path - join with current working directory
		cwd, err := os.Getwd()
		if err != nil {
			errorf("getting current directory: %v", err)
			exit(1)
		}
		outputPath = filepath.Join(cwd, outputName)
	}

	// Build executable
	infof("building %s", outputPath)
	cmd := exec.Command("go", "build", "-o", outputPath, ".")
	cmd.Dir = tempDir
	buildFilter := &goToolFilter{out: os.Stderr}
	cmd.Stderr = buildFilter
	buildEnv := os.Environ()
	if offlineMode {
		buildEnv = append(buildEnv, "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=-mod=mod")
	}
	if goos != "" || goarch != "" {
		// Cross-compiling: disable CGO (target toolchain typically unavailable)
		// and set the target via env vars.
		if !result.Cgo {
			buildEnv = append(buildEnv, "CGO_ENABLED=0")
		}
		if goos != "" {
			buildEnv = append(buildEnv, "GOOS="+goos)
		}
		if goarch != "" {
			buildEnv = append(buildEnv, "GOARCH="+goarch)
		}
		infof("cross-compiling for %s/%s (CGO disabled)", goos, goarch)
	}
	if offlineMode || goos != "" || goarch != "" {
		cmd.Env = buildEnv
	}

	if err := cmd.Run(); err != nil {
		buildFilter.Flush()
		errorf("building executable: %v", err)
		exit(1)
	}
	buildFilter.Flush()

	fmt.Fprintf(os.Stderr, "Built: %s\n", outputPath)
}

// --- offline-mode helpers ----------------------------------------------------
//
// These let `dbasic build --offline` use cached Go modules instead of
// reaching out to proxy.golang.org. Strategy: scan $GOMODCACHE for each
// non-stdlib import in the generated code, pick the latest cached version
// whose own `go` directive is compatible with the project, and pin those
// versions in go.mod. Then go mod tidy / go build run with GOPROXY=off.

var goImportRE = regexp.MustCompile(`(?m)^\s*(?:[A-Za-z_][A-Za-z0-9_]*\s+)?"([^"]+)"`)

// extractGoImports returns the unique set of import paths in goSrc.
func extractGoImports(goSrc string) []string {
	// Find the import block; falls back to single-line imports.
	seen := map[string]bool{}
	var paths []string
	// Match `import "path"` and import (...) blocks.
	importBlockRE := regexp.MustCompile(`(?s)import\s*\(([^)]*)\)`)
	if m := importBlockRE.FindStringSubmatch(goSrc); m != nil {
		for _, sub := range goImportRE.FindAllStringSubmatch(m[1], -1) {
			p := sub[1]
			if !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
	}
	importLineRE := regexp.MustCompile(`(?m)^import\s+(?:[A-Za-z_][A-Za-z0-9_]*\s+)?"([^"]+)"`)
	for _, sub := range importLineRE.FindAllStringSubmatch(goSrc, -1) {
		p := sub[1]
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// isThirdPartyImport returns true for module paths that need a require
// entry — anything whose first segment contains a dot (typically a host).
func isThirdPartyImport(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.Contains(first, ".")
}

// goModCacheDir returns $GOMODCACHE, falling back to $GOPATH/pkg/mod.
func goModCacheDir() string {
	if c := os.Getenv("GOMODCACHE"); c != "" {
		return c
	}
	gp := os.Getenv("GOPATH")
	if gp == "" {
		if home, err := os.UserHomeDir(); err == nil {
			gp = filepath.Join(home, "go")
		}
	}
	return filepath.Join(gp, "pkg", "mod")
}

// semverLess compares two version strings like "v1.2.10" / "v1.10.0".
// Pre-release suffixes are ignored beyond the first three numeric parts.
func semverLess(a, b string) bool {
	aa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	bb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(aa) && i < len(bb); i++ {
		ai, _ := strconv.Atoi(strings.SplitN(aa[i], "-", 2)[0])
		bi, _ := strconv.Atoi(strings.SplitN(bb[i], "-", 2)[0])
		if ai != bi {
			return ai < bi
		}
	}
	return len(aa) < len(bb)
}

// readGoDirective returns the version after the "go " directive in a go.mod.
func readGoDirective(modPath string) string {
	data, err := os.ReadFile(modPath)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "go ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "go "))
		}
	}
	return ""
}

// findCachedVersions lists the cached versions of a module path under cacheDir.
// Walks back up the import path until it finds a directory with @-versioned
// entries, so it works with both `host/owner/repo` and `host/owner/repo/v2`
// (the cache encodes the major version into the directory name).
func findCachedVersions(cacheDir, importPath string) (modPath string, versions []string) {
	parts := strings.Split(importPath, "/")
	for i := len(parts); i >= 1; i-- {
		candidate := strings.Join(parts[:i], "/")
		base := filepath.Base(candidate)
		parent := filepath.Join(cacheDir, filepath.Dir(candidate))
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		var found []string
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, base+"@") {
				found = append(found, strings.TrimPrefix(name, base+"@"))
			}
		}
		if len(found) > 0 {
			return candidate, found
		}
	}
	return "", nil
}

// pickBestCachedVersion returns the highest cached version whose own go.mod
// declares a `go` directive ≤ projectGoVersion. Falls back to the highest
// version overall if nothing is found within constraint.
func pickBestCachedVersion(cacheDir, modPath string, versions []string, projectGoVersion string) string {
	sort.Slice(versions, func(i, j int) bool { return semverLess(versions[i], versions[j]) })
	if projectGoVersion != "" {
		for i := len(versions) - 1; i >= 0; i-- {
			v := versions[i]
			req := readGoDirective(filepath.Join(cacheDir, modPath+"@"+v, "go.mod"))
			if req == "" || !semverLess(projectGoVersion, req) {
				return v
			}
		}
	}
	return versions[len(versions)-1]
}

// findRequiresForOffline returns require lines (e.g. "github.com/foo v1.2.3")
// for each third-party import in goSrc, pinned to the latest cached version
// compatible with projectGoVersion.
func findRequiresForOffline(goSrc, projectGoVersion string) []string {
	cache := goModCacheDir()
	seen := map[string]bool{}
	var requires []string
	for _, imp := range extractGoImports(goSrc) {
		if !isThirdPartyImport(imp) {
			continue
		}
		modPath, versions := findCachedVersions(cache, imp)
		if modPath == "" || seen[modPath] {
			continue
		}
		seen[modPath] = true
		v := pickBestCachedVersion(cache, modPath, versions, projectGoVersion)
		requires = append(requires, modPath+" "+v)
	}
	return requires
}

// appendRequires writes a `require (...)` block with the given pinned
// modules to an existing go.mod.
func appendRequires(modPath string, requires []string) error {
	f, err := os.OpenFile(modPath, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteString("\nrequire (\n"); err != nil {
		return err
	}
	for _, r := range requires {
		if _, err := f.WriteString("\t" + r + "\n"); err != nil {
			return err
		}
	}
	if _, err := f.WriteString(")\n"); err != nil {
		return err
	}
	return nil
}

// parseTarget splits a "os/arch" string into separate GOOS / GOARCH values.
// An empty string means "use the host platform" — both returned values empty.
func parseTarget(spec string) (string, string, error) {
	if spec == "" {
		return "", "", nil
	}
	parts := strings.SplitN(spec, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid --target %q: expected os/arch (e.g. windows/amd64)", spec)
	}
	return parts[0], parts[1], nil
}

func run(filename string) {
	result, err := compile(filename)
	if err != nil {
		printErrors(result)
		errorf("%v", err)
		exit(1)
	}

	for _, w := range result.Warnings {
		warnf("%s", w.String())
	}

	if err := checkCgo(result, "", ""); err != nil {
		errorf("%v", err)
		exit(1)
	}

	// Create temp directory
	tempDir, err := os.MkdirTemp("", "dbasic-*")
	if err != nil {
		errorf("creating temp directory: %v", err)
		exit(1)
	}
	defer os.RemoveAll(tempDir)
	tempDirs = append(tempDirs, tempDir)

	// Write the Go source
	if err = writeBuildFiles(tempDir, result); err != nil {
		errorf("preparing the build: %v", err)
		exit(1)
	}

	// Initialize Go module
	modInit := exec.Command("go", "mod", "init", "dbasic_program")
	modInit.Dir = tempDir
	modInit.Stdout = nil
	modInit.Stderr = nil
	if err := modInit.Run(); err != nil {
		errorf("initializing Go module: %v", err)
		exit(1)
	}

	// Versions the program pinned with IMPORT "path@version" go in first.
	if err := applyModulePins(tempDir, result.Pins, os.Environ()); err != nil {
		errorf("%v", err)
		exit(1)
	}

	// Run go mod tidy to fetch dependencies
	modTidy := exec.Command("go", "mod", "tidy")
	modTidy.Dir = tempDir
	modTidy.Stdout = nil
	tidyFilter := &goToolFilter{out: os.Stderr}
	modTidy.Stderr = tidyFilter
	if err := modTidy.Run(); err != nil {
		tidyFilter.Flush()
		errorf("fetching dependencies: %v", err)
		exit(1)
	}
	tidyFilter.Flush()

	// Run the program
	// Build, then run the program from the directory the user is in (so the
	// files it opens are found where they expect) with their arguments.
	binary := filepath.Join(tempDir, "program")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	buildCmd := exec.Command("go", "build", "-o", binary, ".")
	buildCmd.Dir = tempDir
	buildFilter := &goToolFilter{out: os.Stderr}
	buildCmd.Stderr = buildFilter
	if err := buildCmd.Run(); err != nil {
		buildFilter.Flush()
		errorf("building: %v", err)
		exit(1)
	}
	buildFilter.Flush()

	cmd := exec.Command(binary, programArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exit(exitErr.ExitCode())
		}
		errorf("running program: %v", err)
		exit(1)
	}
}
