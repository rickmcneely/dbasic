package codegen

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/parser"
)

// Generator generates Go code from a DBasic AST
type Generator struct {
	// events is set for a program that traps events (ON TIMER, ON KEY).
	events bool
	// embeds are the file patterns of the EMBEDDED declarations.
	embeds []string

	program      *parser.Program
	symbols      *analyzer.SymbolTable
	types        *analyzer.TypeRegistry
	currentScope *analyzer.Scope
	output       strings.Builder
	indent       int
	imports      map[string]string // path -> alias (empty string if no alias)
	runtimeFuncs map[string]bool   // Runtime functions that need to be embedded
	hasMain      bool
	labelCount   int
	debugMode    bool
	sourceFile   string
	currentFunc  string                       // Current function/sub name for error context
	currentOnErr *parser.OnErrStatement       // Active ONERR handler for the current function (nil = none). Reset at every sub/function/method entry; updated by ONERR statements.
	statics      map[string]map[string]string // funcName → varName → uniquified package-level name
	optionBase   int                          // OPTION BASE setting (0 default; if 1, indices are emitted as `idx-1`)
	testMode     bool                         // When set, emit a test-runner main() instead of calling Main()
	testNames    []string                     // Names of TestXxx subs to invoke when testMode is true

	// Loop bookkeeping, so EXIT and CONTINUE reach the right statement.
	// loopLabels holds one entry per enclosing loop ("" when the loop was
	// emitted without a label); switchDepth counts SELECT CASE nesting
	// within the innermost loop; switchDepths saves that count per loop.
	// Top-level names the program defines itself, upper-cased. A runtime
	// helper of the same name must not be written out alongside it.
	userTopLevel map[string]bool

	loopLabels   []string
	switchDepth  int
	switchDepths []int
	loopSeq      int

	// What the analyzer learned about expression types and bracketless
	// built-ins (may be nil when the generator is driven without it).
	info *analyzer.Info

	// Imports the generated code needs for itself (helpers, PRINT ...), as
	// opposed to the ones the program asked for with IMPORT.
	autoImports map[string]bool

	// Per-routine state (see generateRoutineBody).
	funcRoots      map[*analyzer.Scope]bool // scopes that start a routine or lambda
	usedLabels     map[string]bool          // labels something jumps to, upper-cased
	labelSpelling  map[string]string        // upper-cased label -> as declared
	gosubTargets   map[string]bool          // labels reached by GOSUB, upper-cased
	currentReturns []*analyzer.Type         // return types of the routine being emitted
	typeParamNames map[string]string        // generic type parameters in scope

	// DATA values of the whole program, in order, and where each label's
	// DATA begins (for RESTORE label).
	dataValues []string
	dataLabels map[string]int
	usesData   bool
	tempSeq    int
	varReads   map[string]int // how often the current routine reads each name
	resultName string         // FUNCTION whose own name is being used as its result

	// Loops that carry a label of the program's own (the label on the line
	// before the loop, used by EXIT FOR name / CONTINUE name), and the
	// labels used that way, upper-cased. continuedLabels are those some
	// CONTINUE names.
	loopUserLabel   map[parser.Statement]string
	loopLabelNames  map[string]bool
	continuedLabels map[string]bool

	// Run-time error trapping (see codegen_classic.go). trap is non-nil
	// while a routine that handles errors the classic way is generated.
	trap *trapState
	// toPrinter is set while an LPRINT is generated.
	toPrinter bool
}

// SetTestMode enables test-runner output: instead of calling Main(),
// the emitted main() iterates testNames, calling each one inside a
// recover() wrapper and printing PASS/FAIL.
func (g *Generator) SetTestMode(testNames []string) {
	g.testMode = true
	g.testNames = testNames
}

// New creates a new code generator
func New(program *parser.Program, symbols *analyzer.SymbolTable) *Generator {
	return &Generator{
		program:      program,
		symbols:      symbols,
		currentScope: symbols.GlobalScope,
		imports:      make(map[string]string),
		runtimeFuncs: make(map[string]bool),
		statics:      make(map[string]map[string]string),
		autoImports:  make(map[string]bool),
		funcRoots:    make(map[*analyzer.Scope]bool),
		dataLabels:   make(map[string]int),
	}
}

// SetInfo hands the generator the analyzer's side tables: the type of each
// expression and the built-ins written without brackets.
func (g *Generator) SetInfo(info *analyzer.Info) {
	g.info = info
}

// needImport records that the generated code itself uses a Go package.
func (g *Generator) needImport(path string) {
	g.autoImports[path] = true
}

// useRuntime records that a runtime helper is called, along with the
// packages it needs and any helpers it calls in turn.
func (g *Generator) useRuntime(name string) {
	if g.runtimeFuncs[name] {
		return
	}
	g.runtimeFuncs[name] = true
	for _, imp := range runtimeFuncImports[name] {
		g.needImport(imp)
	}
	g.useRuntimeDeps(name)
}

// SetDebugMode enables or disables debug mode
func (g *Generator) SetDebugMode(enabled bool) {
	g.debugMode = enabled
}

// SetSourceFile sets the source file name for debug comments
func (g *Generator) SetSourceFile(filename string) {
	// The name goes into //line comments in the generated Go. A file name
	// may legally contain a line break, which would end the comment and let
	// the rest of the name be read as Go source; make sure it cannot.
	g.sourceFile = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, filename)
}

// SetTypeRegistry sets the type registry for custom types
func (g *Generator) SetTypeRegistry(types *analyzer.TypeRegistry) {
	g.types = types
}

// Generate generates Go source code
func (g *Generator) Generate() string {
	// Note what the program names for itself, so a built-in helper of the
	// same name is not written out beside it and redeclared.
	g.userTopLevel = map[string]bool{}
	for _, st := range g.program.Statements {
		switch d := st.(type) {
		case *parser.SubStatement:
			if d.Name != nil {
				g.userTopLevel[strings.ToUpper(d.Name.Value)] = true
			}
		case *parser.FunctionStatement:
			if d.Name != nil {
				g.userTopLevel[strings.ToUpper(d.Name.Value)] = true
			}
		}
	}

	// A program that traps events looks for them between its statements.
	parser.Inspect(g.program, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.OnGotoStatement:
			g.events = g.events || s.Event != ""
		case *parser.EventSwitchStatement:
			g.events = true
		}
		return !g.events
	})
	if g.events {
		g.useRuntime("dbEvents")
	}

	// Apply OPTION pragmas (OPTION BASE 0|1, etc.) before any other pass.
	for _, st := range g.program.Statements {
		if op, ok := st.(*parser.OptionStatement); ok && op.Kind == "BASE" {
			g.optionBase = op.Value
		}
	}

	// Test mode needs fmt + os in the runner.
	if g.testMode {
		g.needImport("fmt")
		g.needImport("os")
	}

	// Collect imports from explicit IMPORT statements
	g.collectImports()

	// Gather the program's DATA lines before anything READs them.
	g.collectData()

	// Check for Main sub
	mainSym := g.symbols.GlobalScope.Resolve("Main")
	g.hasMain = mainSym != nil

	// The program itself is generated first, into g.output. Only once that
	// is done do we know which packages and runtime helpers it needs, so the
	// file's header -- package line, imports, helpers -- is written last and
	// put in front (see the end of this function). Finding out what is
	// needed by looking at what was actually emitted cannot miss anything;
	// the separate scan of the tree this replaces regularly did.

	// Generate type definitions (structs)
	g.generateTypeDefinitions()

	// Generate global variables
	g.generateGlobalVariables()

	// Hoist STATIC declarations from sub bodies into package-level vars,
	// and emit them before the function definitions.
	g.collectAndEmitStatics()

	// Generate functions, subs, and methods
	g.generateFunctions()

	// Generate main function. In test mode we ignore Main() and emit a
	// runner that calls each TestXxx in turn with a recover wrapper.
	if g.testMode {
		g.writeLine("")
		g.writeLine("func main() {")
		g.indent++
		g.writeLine("passed, failed := 0, 0")
		g.writeLine("tests := []struct{ name string; fn func() }{")
		g.indent++
		for _, n := range g.testNames {
			g.writeLine(fmt.Sprintf("{%q, %s},", n, n))
		}
		g.indent--
		g.writeLine("}")
		g.writeLine("for _, t := range tests {")
		g.indent++
		g.writeLine("if dbasic_runOneTest(t.name, t.fn) { passed++ } else { failed++ }")
		g.indent--
		g.writeLine("}")
		g.writeLine(`fmt.Printf("\n=== %d passed, %d failed ===\n", passed, failed)`)
		g.writeLine("if failed > 0 { os.Exit(1) }")
		g.indent--
		g.writeLine("}")
		g.writeLine("")
		g.writeLine("func dbasic_runOneTest(name string, fn func()) (ok bool) {")
		g.indent++
		g.writeLine("ok = true")
		g.writeLine("defer func() {")
		g.indent++
		g.writeLine("if r := recover(); r != nil {")
		g.indent++
		g.writeLine(`fmt.Printf("FAIL %s: %v\n", name, r)`)
		g.writeLine("ok = false")
		g.indent--
		g.writeLine("}")
		g.indent--
		g.writeLine("}()")
		g.writeLine(`fmt.Printf("RUN  %s\n", name)`)
		g.writeLine("fn()")
		g.writeLine(`fmt.Printf("PASS %s\n", name)`)
		g.writeLine("return")
		g.indent--
		g.writeLine("}")
	} else if g.hasMain {
		g.writeLine("")
		g.writeLine("func main() {")
		g.indent++
		g.output.WriteString(mainStartMark)
		g.writeLine("Main()")
		g.indent--
		g.writeLine("}")
	}

	body := g.output.String()
	// A PRINT of plain text is emitted as a bare fmt.Println. If the program
	// also prints through the column-tracking helper, those plain lines must
	// tell it the cursor is back at the left margin.
	// (And, if the program asks CSRLIN where the cursor is, that it has
	// moved down a row.)
	mark := ""
	if g.runtimeFuncs["dbPrint"] || g.runtimeFuncs["Pos"] {
		mark = "; dbPrintCol = 0"
	}
	if g.runtimeFuncs["CsrLin"] {
		mark += "; dbPrintRow++"
	}
	body = strings.ReplaceAll(body, fastPrintMark, mark)

	// A program that reads single keys leaves the terminal as it found it,
	// whether Main returns or panics (see runtime_keys.go).
	atStart := ""
	if g.runtimeFuncs["InKey"] {
		atStart = "\tdbKeyStart()\n\tdefer dbKeyRestore()\n"
	}
	body = strings.ReplaceAll(body, mainStartMark, atStart)

	// Now the header, with everything the body turned out to need.
	g.output = strings.Builder{}
	g.indent = 0
	g.writeLine("package main")
	g.writeLine("")
	g.generateImports()
	g.generateRuntimeFunctions()
	g.generateDataTable()

	return g.output.String() + body
}

func (g *Generator) collectImports() {
	// fmt is added conditionally: by scanBlockForImports for PRINT,
	// and at use-sites for Printf/Sprintf/Str and runtime helpers
	// that emit fmt.* calls. Adding it unconditionally caused
	// "fmt imported and not used" errors in programs that don't print.

	// Add user imports with their aliases
	for _, imp := range g.symbols.AllImports() {
		g.imports[imp.Path] = imp.Alias
	}
}

// runtimeFuncDefs contains the Go source for runtime functions
var runtimeFuncDefs = map[string]string{
	"ArrayLen": `// ArrayLen counts the entries in a list of any kind
func ArrayLen(arr interface{}) int {
	switch v := arr.(type) {
	case []interface{}:
		return len(v)
	case []int:
		return len(v)
	case []int32:
		return len(v)
	case []int64:
		return len(v)
	case []float32:
		return len(v)
	case []float64:
		return len(v)
	case []string:
		return len(v)
	case []bool:
		return len(v)
	}
	return 0
}`,
	"BaseName": `// BaseName is the file name at the end of a path
func BaseName(path string) string {
	return filepath.Base(path)
}`,
	"Bin": `// Bin shows a number in base 2
func Bin(val int64) string {
	return fmt.Sprintf("%b", val)
}`,
	"CopyFile": `// CopyFile copies a file, overwriting the destination
func CopyFile(src, dst string) error {
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer source.Close()
	dest, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dest.Close()
	_, err = io.Copy(dest, source)
	return err
}`,
	"DirExists": `// DirExists says whether a folder is there
func DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}`,
	"DirName": `// DirName is the folder part of a path
func DirName(path string) string {
	return filepath.Dir(path)
}`,
	"Environ": `// Environ reads an environment variable
func Environ(name string) string {
	return os.Getenv(name)
}`,
	"Exit": `// Exit stops the program with the given status code
func Exit(code int) {
	os.Exit(code)
}`,
	"GetArgs": `// GetArgs is the command line, with the program name first
func GetArgs() []string {
	return os.Args
}`,
	"GetCwd": `// GetCwd is the folder the program is running in
func GetCwd() string {
	dir, _ := os.Getwd()
	return dir
}`,
	"Hex": `// Hex shows a number in base 16
func Hex(val int64) string {
	return fmt.Sprintf("%X", val)
}`,
	"Input": `// Input shows a prompt and reads one line typed at the keyboard.
// It shares LineInput's reader; see runtimeFuncDeps for why.
func Input(prompt string) string {
	return LineInput(prompt)
}`,
	"InputFloat": `// InputFloat reads a decimal number typed at the keyboard
func InputFloat(prompt string) float64 {
	s := Input(prompt)
	val, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return val
}`,
	"InputInt": `// InputInt reads a whole number typed at the keyboard
func InputInt(prompt string) int64 {
	s := Input(prompt)
	val, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return val
}`,
	"InstrRev": `// InstrRev finds the LAST occurrence of one string inside another,
// counting from 1, or 0 if it is not there
func InstrRev(s, substr string) int {
	idx := strings.LastIndex(s, substr)
	if idx == -1 {
		return 0
	}
	return idx + 1
}`,
	"JoinPath": `// JoinPath sticks path pieces together with the right separator
func JoinPath(parts ...string) string {
	return filepath.Join(parts...)
}`,
	"ListDir": `// ListDir gives the names of everything in a folder
func ListDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}`,
	"Oct": `// Oct shows a number in base 8
func Oct(val int64) string {
	return fmt.Sprintf("%o", val)
}`,
	"Reverse": `// Reverse turns a string back to front, counting whole characters
func Reverse(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}`,
	"SetCwd": `// SetCwd moves the program to another folder
func SetCwd(path string) error {
	return os.Chdir(path)
}`,
	"SetEnviron": `// SetEnviron sets an environment variable for this program
func SetEnviron(name, value string) error {
	return os.Setenv(name, value)
}`,
	"Split": `// Split chops a string into pieces at every separator
func Split(s, delim string) []string {
	return strings.Split(s, delim)
}`,
	"Weekday": `// Weekday is the day of the week, 0 for Sunday to 6 for Saturday
func Weekday() int {
	return int(time.Now().Weekday())
}`,
	"Join": `// Join glues a list of strings together with a separator between each
func Join(parts []string, sep string) string {
	return strings.Join(parts, sep)
}`,
	"AppendFile": `// AppendFile adds text to the end of a file, creating it if needed
func AppendFile(path, content string) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	f.WriteString(content)
}`,
	"Atn": `// Atn returns the arctangent in radians
func Atn(val float64) float64 {
	return math.Atan(val)
}`,
	"Atn2": `// Atn2 returns the arctangent of y/x, using the signs to find the quadrant
func Atn2(y, x float64) float64 {
	return math.Atan2(y, x)
}`,
	"Bool": `// Bool converts a value to a boolean; zero and empty are false
func Bool(val interface{}) bool {
	switch v := val.(type) {
	case bool:
		return v
	case int:
		return v != 0
	case int32:
		return v != 0
	case int64:
		return v != 0
	case float64:
		return v != 0
	case float32:
		return v != 0
	case string:
		return v != ""
	}
	return val != nil
}`,
	"Ceil": `// Ceil rounds up
func Ceil(val float64) int64 {
	return int64(math.Ceil(val))
}`,
	"Clamp": `// Clamp holds a value between a low and a high limit
func Clamp(val, lo, hi float64) float64 {
	if val < lo {
		return lo
	}
	if val > hi {
		return hi
	}
	return val
}`,
	"Date": `// Date returns the current date as YYYY-MM-DD
func Date() string {
	return time.Now().Format("2006-01-02")
}`,
	"Day": `// Day returns the current day of the month
func Day() int {
	return time.Now().Day()
}`,
	"DeleteFile": `// DeleteFile removes a file
func DeleteFile(path string) {
	os.Remove(path)
}`,
	"Exp": `// Exp returns e raised to the given power
func Exp(val float64) float64 {
	return math.Exp(val)
}`,
	"Fix": `// Fix truncates towards zero
func Fix(val float64) int64 {
	return int64(math.Trunc(val))
}`,
	"Floor": `// Floor rounds down
func Floor(val float64) int64 {
	return int64(math.Floor(val))
}`,
	"Hour": `// Hour returns the current hour, 0 to 23
func Hour() int {
	return time.Now().Hour()
}`,
	"LTrim": `// LTrim removes leading whitespace
func LTrim(s string) string {
	return strings.TrimLeft(s, " \t\r\n")
}`,
	"Log": `// Log returns the natural logarithm
func Log(val float64) float64 {
	return math.Log(val)
}`,
	"Log10": `// Log10 returns the base-10 logarithm
func Log10(val float64) float64 {
	return math.Log10(val)
}`,
	"Max": `// Max returns the larger of two numbers
func Max(a, b float64) float64 {
	return math.Max(a, b)
}`,
	"Min": `// Min returns the smaller of two numbers
func Min(a, b float64) float64 {
	return math.Min(a, b)
}`,
	"Minute": `// Minute returns the current minute
func Minute() int {
	return time.Now().Minute()
}`,
	"MkDir": `// MkDir creates a directory, including any parents
func MkDir(path string) {
	os.MkdirAll(path, 0755)
}`,
	"Month": `// Month returns the current month, 1 to 12
func Month() int {
	return int(time.Now().Month())
}`,
	"Now": `// Now returns the current Unix time in seconds
func Now() int64 {
	return time.Now().Unix()
}`,
	"PI": `// PI returns pi
func PI() float64 {
	return math.Pi
}`,
	"Pow": `// Pow raises x to the power y
func Pow(x, y float64) float64 {
	return math.Pow(x, y)
}`,
	"RTrim": `// RTrim removes trailing whitespace
func RTrim(s string) string {
	return strings.TrimRight(s, " \t\r\n")
}`,
	"Randomize": `// Randomize seeds the random number generator
func Randomize(seed int64) {
	rand.Seed(seed)
}`,
	"Replace": `// Replace swaps every occurrence of one substring for another
func Replace(s, old, new string) string {
	return strings.ReplaceAll(s, old, new)
}`,
	"RmDir": `// RmDir removes a directory and everything in it
func RmDir(path string) {
	os.RemoveAll(path)
}`,
	"RndRange": `// RndRange returns a random integer from min to max inclusive
func RndRange(min, max int) int {
	if max <= min {
		return min
	}
	return min + rand.Intn(max-min+1)
}`,
	"Round": `// Round rounds to the nearest whole number
func Round(val float64) int64 {
	return int64(math.Round(val))
}`,
	"Second": `// Second returns the current second
func Second() int {
	return time.Now().Second()
}`,
	"Sgn": `// Sgn returns -1, 0 or 1 according to the sign
func Sgn(val float64) int {
	if val > 0 {
		return 1
	}
	if val < 0 {
		return -1
	}
	return 0
}`,
	"Space": `// Space returns a string of n spaces
func Space(n int) string {
	if n < 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}`,
	"Tan": `// Tan returns the tangent
func Tan(val float64) float64 {
	return math.Tan(val)
}`,
	"Timer": `// Timer returns seconds elapsed since midnight
func Timer() float64 {
	n := time.Now()
	return float64(n.Hour()*3600+n.Minute()*60+n.Second()) + float64(n.Nanosecond())/1e9
}`,
	"Year": `// Year returns the current year
func Year() int {
	return time.Now().Year()
}`,
	"Int": `// Int converts to a whole number. A fraction is dropped by going DOWN to
// the next whole number, as INT always has: Int(3.7) is 3, Int(-3.7) is -4.
// (Fix cuts toward zero instead.)
func Int(val interface{}) int {
	switch v := val.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case uint8:
		return int(v)
	case uint16:
		return int(v)
	case uint32:
		return int(v)
	case uint64:
		return int(v)
	case float32:
		return int(math.Floor(float64(v)))
	case float64:
		return int(math.Floor(v))
	}
	// Named types (e.g. ` + "`vt10x.Color`" + ` whose underlying type is uint32)
	// don't match the bare type cases above — fall back to reflection.
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return int(math.Floor(rv.Float()))
	}
	return 0
}`,
	"Lng": `// Lng converts to int64 (LONG)
func Lng(val interface{}) int64 {
	switch v := val.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case float32:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}`,
	"Sng": `// Sng converts to float32 (SINGLE)
func Sng(val interface{}) float32 {
	switch v := val.(type) {
	case int:
		return float32(v)
	case int32:
		return float32(v)
	case int64:
		return float32(v)
	case float32:
		return v
	case float64:
		return float32(v)
	default:
		return 0
	}
}`,
	"Dbl": `// Dbl converts to float64 (DOUBLE)
func Dbl(val interface{}) float64 {
	switch v := val.(type) {
	case int:
		return float64(v)
	case int32:
		return float64(v)
	case int64:
		return float64(v)
	case float32:
		return float64(v)
	case float64:
		return v
	default:
		return 0
	}
}`,
	"Sleep": `// Sleep pauses execution for specified milliseconds
func Sleep(ms int) {
	time.Sleep(time.Duration(ms) * time.Millisecond)
}`,
	"Sqr": `// Sqr returns the square root
func Sqr(val float64) float64 {
	return math.Sqrt(val)
}`,
	"Abs": `// Abs returns the absolute value
func Abs(val float64) float64 {
	return math.Abs(val)
}`,
	"Sin": `// Sin returns the sine
func Sin(val float64) float64 {
	return math.Sin(val)
}`,
	"Cos": `// Cos returns the cosine
func Cos(val float64) float64 {
	return math.Cos(val)
}`,
	"Len": `// Len returns the length of a string
func Len(s string) int {
	return len(s)
}`,
	"Left": `// Left returns the leftmost n characters
func Left(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if n >= len(s) {
		return s
	}
	return s[:n]
}`,
	"Right": `// Right returns the rightmost n characters
func Right(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if n >= len(s) {
		return s
	}
	return s[len(s)-n:]
}`,
	"Mid": `// Mid returns a substring starting at position start with length ln
func Mid(s string, start, ln int) string {
	if start < 1 {
		start = 1
	}
	startIdx := start - 1
	if startIdx >= len(s) {
		return ""
	}
	endIdx := startIdx + ln
	if endIdx > len(s) {
		endIdx = len(s)
	}
	return s[startIdx:endIdx]
}`,
	"Str": `// Str converts a number to string
func Str(val interface{}) string {
	return fmt.Sprintf("%v", val)
}`,
	"Val": `// Val converts a string to float64
func Val(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}`,
	"UCase": `// UCase converts to uppercase
func UCase(s string) string {
	return strings.ToUpper(s)
}`,
	"LCase": `// LCase converts to lowercase
func LCase(s string) string {
	return strings.ToLower(s)
}`,
	"Trim": `// Trim removes leading and trailing whitespace
func Trim(s string) string {
	return strings.TrimSpace(s)
}`,
	"Rnd": `// Rnd returns a random float64 between 0 and 1
func Rnd() float64 {
	return rand.Float64()
}`,
	"RndInt": `// RndInt returns a random integer between 0 and max-1
func RndInt(max int) int {
	return rand.Intn(max)
}`,
	"Instr": `// Instr finds the position of substring in string (1-based)
func Instr(s, substr string) int {
	idx := strings.Index(s, substr)
	if idx == -1 {
		return 0
	}
	return idx + 1
}`,
	"Chr": `// Chr returns the character for an ASCII code
func Chr(code int) string {
	return string(rune(code))
}`,
	"Asc": `// Asc returns the ASCII code of the first character
func Asc(s string) int {
	if len(s) == 0 {
		return 0
	}
	return int(s[0])
}`,
	"FileExists": `// FileExists checks if a file exists
func FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}`,
	"ReadFile": `// ReadFile reads entire file contents
func ReadFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}`,
	"WriteFile": `// WriteFile writes string to file
func WriteFile(path, content string) {
	os.WriteFile(path, []byte(content), 0644)
}`,
	"Shell": `// Shell executes a command via the system shell and returns output, exit code, and error
func Shell(command string) (string, int, string) {
	cmd := dbShellCommand(command)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return "", -1, err.Error()
		}
	}
	if stderr.Len() > 0 {
		return stdout.String(), exitCode, stderr.String()
	}
	return stdout.String(), exitCode, ""
}`,
	"ShellExec": `// ShellExec executes a program with space-separated arguments and returns output, exit code, and error
func ShellExec(program string, args string) (string, int, string) {
	var argList []string
	if args != "" {
		argList = strings.Fields(args)
	}
	cmd := exec.Command(program, argList...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return "", -1, err.Error()
		}
	}
	if stderr.Len() > 0 {
		return stdout.String(), exitCode, stderr.String()
	}
	return stdout.String(), exitCode, ""
}`,
	"ShellStart": `// ShellStart starts a command in the background and returns pid and error
func ShellStart(command string) (int, string) {
	cmd := dbShellCommand(command)
	err := cmd.Start()
	if err != nil {
		return 0, err.Error()
	}
	return cmd.Process.Pid, ""
}`,
	"JSONParse": `// JSONParse parses a JSON string into a map
func JSONParse(s string) map[string]interface{} {
	var result map[string]interface{}
	json.Unmarshal([]byte(s), &result)
	return result
}`,
	"JSONStringify": `// JSONStringify converts a map to JSON string
func JSONStringify(data map[string]interface{}) string {
	b, _ := json.Marshal(data)
	return string(b)
}`,
	"JSONPretty": `// JSONPretty converts a map to pretty-printed JSON string
func JSONPretty(data map[string]interface{}) string {
	b, _ := json.MarshalIndent(data, "", "  ")
	return string(b)
}`,
	"JSONGet": `// JSONGet retrieves a value from a JSON map by path
func JSONGet(data map[string]interface{}, path string) interface{} {
	parts := strings.Split(path, ".")
	var current interface{} = data
	for _, part := range parts {
		switch v := current.(type) {
		case map[string]interface{}:
			current = v[part]
		default:
			return nil
		}
	}
	return current
}`,
	"JSONSet": `// JSONSet sets a value in a JSON map by path
func JSONSet(data map[string]interface{}, path string, value interface{}) {
	parts := strings.Split(path, ".")
	current := data
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		if _, ok := current[part]; !ok {
			current[part] = make(map[string]interface{})
		}
		current = current[part].(map[string]interface{})
	}
	current[parts[len(parts)-1]] = value
}`,
	"StructToJSON": `// StructToJSON converts a struct to a JSON map
func StructToJSON(v interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	val := reflect.ValueOf(v)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return result
	}
	typ := val.Type()
	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		fieldVal := val.Field(i)
		if field.PkgPath != "" {
			continue
		}
		name := field.Tag.Get("json")
		if name == "" {
			name = field.Name
		}
		result[name] = fieldVal.Interface()
	}
	return result
}`,
	"JSONToStruct": `// JSONToStruct populates a struct from a JSON map
func JSONToStruct(data map[string]interface{}, v interface{}) interface{} {
	val := reflect.ValueOf(v)
	if val.Kind() != reflect.Ptr {
		return v
	}
	val = val.Elem()
	if val.Kind() != reflect.Struct {
		return v
	}
	typ := val.Type()
	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		fieldVal := val.Field(i)
		if field.PkgPath != "" || !fieldVal.CanSet() {
			continue
		}
		name := field.Tag.Get("json")
		if name == "" {
			name = field.Name
		}
		jsonVal, ok := data[name]
		if !ok {
			continue
		}
		if jsonVal != nil {
			setJSONFieldValue(fieldVal, jsonVal)
		}
	}
	return v
}

func setJSONFieldValue(field reflect.Value, value interface{}) {
	if value == nil {
		return
	}
	switch field.Kind() {
	case reflect.String:
		if s, ok := value.(string); ok {
			field.SetString(s)
		}
	case reflect.Int, reflect.Int32, reflect.Int64:
		switch v := value.(type) {
		case float64:
			field.SetInt(int64(v))
		case int:
			field.SetInt(int64(v))
		case int64:
			field.SetInt(v)
		}
	case reflect.Float32, reflect.Float64:
		if f, ok := value.(float64); ok {
			field.SetFloat(f)
		}
	case reflect.Bool:
		if b, ok := value.(bool); ok {
			field.SetBool(b)
		}
	}
}`,
	"NewErrorAtFunc": `// DBasicError represents a runtime error with source location
type DBasicError struct {
	Message  string
	File     string
	Line     int
	Function string
	Wrapped  error
}

func (e *DBasicError) Error() string {
	var result string
	if e.File != "" && e.Line > 0 {
		if e.Function != "" {
			result = fmt.Sprintf("%s:%d (%s): %s", e.File, e.Line, e.Function, e.Message)
		} else {
			result = fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Message)
		}
	} else {
		result = e.Message
	}
	if e.Wrapped != nil {
		if dbErr, ok := e.Wrapped.(*DBasicError); ok {
			result += "\n  caused by: " + dbErr.Error()
		} else {
			result += "\n  caused by: " + e.Wrapped.Error()
		}
	}
	return result
}

func (e *DBasicError) Unwrap() error {
	return e.Wrapped
}

// NewErrorAtFunc creates a new error with source location and function name
func NewErrorAtFunc(file string, line int, function string, message string) error {
	return &DBasicError{
		Message:  message,
		File:     file,
		Line:     line,
		Function: function,
	}
}`,
	"ErrorfFunc": `// ErrorfFunc creates a formatted error with source location and function name
func ErrorfFunc(file string, line int, function string, format string, args ...interface{}) error {
	return &DBasicError{
		Message:  fmt.Sprintf(format, args...),
		File:     file,
		Line:     line,
		Function: function,
	}
}`,
	"WrapError": `// WrapError wraps an existing error with additional context and location
func WrapError(err error, file string, line int, function string, message string) error {
	if err == nil {
		return nil
	}
	return &DBasicError{
		Message:  message,
		File:     file,
		Line:     line,
		Function: function,
		Wrapped:  err,
	}
}`,
	"LineInput": `// LineInput prints prompt (if any) and reads a full line from stdin,
// including embedded spaces. Returns the line without the trailing newline.
var (
	_lineInputScanner *bufio.Scanner
	_lineInputEOF     bool // set once the input has run out
)

func LineInput(prompt string) string {
	if prompt != "" {
		fmt.Print(prompt)
	}
	if _lineInputScanner == nil {
		_lineInputScanner = bufio.NewScanner(os.Stdin)
		_lineInputScanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	}
	if !_lineInputScanner.Scan() {
		_lineInputEOF = true
		return ""
	}
	return _lineInputScanner.Text()
}`,
	"Encode": `// Encode converts a STRING to BYTES (UTF-8 encoding).
func Encode(s string) []byte {
	return []byte(s)
}`,
	"Decode": `// Decode converts BYTES to a STRING (UTF-8 decoding).
func Decode(b []byte) string {
	return string(b)
}`,
	"MakeBytes": `// MakeBytes allocates a zero-filled byte slice of the given size.
func MakeBytes(size int) []byte {
	return make([]byte, size)
}`,
	"LenBytes": `// LenBytes returns the length of a BYTES slice.
func LenBytes(b []byte) int {
	return len(b)
}`,
	"Uint8": `// Uint8 casts any integer/float value to uint8 (delegates to Int).
func Uint8(val interface{}) uint8  { return uint8(Int(val)) }`,
	"Uint16": `// Uint16 casts any integer/float value to uint16 (delegates to Int).
func Uint16(val interface{}) uint16 { return uint16(Int(val)) }`,
	"Uint32": `// Uint32 casts any integer/float value to uint32 (delegates to Int).
func Uint32(val interface{}) uint32 { return uint32(Int(val)) }`,
	"Uint64": `// Uint64 casts any integer/float value to uint64 (delegates to Int).
func Uint64(val interface{}) uint64 { return uint64(Int(val)) }`,
	"BitAnd": `// BitAnd returns a & b. Both args flow through Int so named
// external types (vt10x.Color, etc.) work.
func BitAnd(a, b interface{}) int { return Int(a) & Int(b) }`,
	"BitOr": `// BitOr returns a | b.
func BitOr(a, b interface{}) int { return Int(a) | Int(b) }`,
	"BitXor": `// BitXor returns a ^ b.
func BitXor(a, b interface{}) int { return Int(a) ^ Int(b) }`,
	"BitNot": `// BitNot returns ^a.
func BitNot(a interface{}) int { return ^Int(a) }`,
	"BitShl": `// BitShl returns a << b.
func BitShl(a, b interface{}) int { return Int(a) << uint(Int(b)) }`,
	"BitShr": `// BitShr returns a >> b.
func BitShr(a, b interface{}) int { return Int(a) >> uint(Int(b)) }`,
	"BitAndNot": `// BitAndNot returns a with the bits of b cleared (Go's a &^ b).
func BitAndNot(a, b interface{}) int { return Int(a) &^ Int(b) }`,
}

// runtimeFuncDeps lists the other helpers a helper calls. Emitting a helper
// without these would leave the generated Go referring to functions that are
// not there.
//
// The Input family all share one reader. Each used to make its own, and a
// buffered reader swallows far more than one line -- so calling Input twice,
// or Input after LINE INPUT, quietly lost everything the first call had
// read ahead. Routing them all through LineInput's single scanner fixes it.
var runtimeFuncDeps = map[string][]string{
	"Uint8":      {"Int"},
	"Uint16":     {"Int"},
	"Uint32":     {"Int"},
	"Uint64":     {"Int"},
	"BitAnd":     {"Int"},
	"BitOr":      {"Int"},
	"BitXor":     {"Int"},
	"BitNot":     {"Int"},
	"BitShl":     {"Int"},
	"BitShr":     {"Int"},
	"BitAndNot":  {"Int"},
	"Input":      {"LineInput"},
	"InputInt":   {"Input"},
	"InputFloat": {"Input"},
}

// useRuntimeDeps marks everything the named helper needs, following the
// chain as far as it goes.
func (g *Generator) useRuntimeDeps(name string) {
	for _, dep := range runtimeFuncDeps[name] {
		if g.runtimeFuncs[dep] {
			continue
		}
		g.runtimeFuncs[dep] = true
		for _, imp := range runtimeFuncImports[dep] {
			g.needImport(imp)
		}
		g.useRuntimeDeps(dep)
	}
}

// runtimeFuncImports maps runtime functions to required imports
var runtimeFuncImports = map[string][]string{
	"BaseName":       {"path/filepath"},
	"Bin":            {"fmt"},
	"CopyFile":       {"os", "io"},
	"DirExists":      {"os"},
	"DirName":        {"path/filepath"},
	"Environ":        {"os"},
	"Exit":           {"os"},
	"GetArgs":        {"os"},
	"GetCwd":         {"os"},
	"Hex":            {"fmt"},
	"InputFloat":     {"strconv", "strings"},
	"InputInt":       {"strconv", "strings"},
	"InstrRev":       {"strings"},
	"JoinPath":       {"path/filepath"},
	"ListDir":        {"os"},
	"Oct":            {"fmt"},
	"SetCwd":         {"os"},
	"SetEnviron":     {"os"},
	"Split":          {"strings"},
	"Weekday":        {"time"},
	"Str":            {"fmt"},
	"Join":           {"strings"},
	"AppendFile":     {"os"},
	"Atn":            {"math"},
	"Atn2":           {"math"},
	"Ceil":           {"math"},
	"Date":           {"time"},
	"Day":            {"time"},
	"DeleteFile":     {"os"},
	"Exp":            {"math"},
	"Fix":            {"math"},
	"Floor":          {"math"},
	"Hour":           {"time"},
	"LTrim":          {"strings"},
	"Log":            {"math"},
	"Log10":          {"math"},
	"Max":            {"math"},
	"Min":            {"math"},
	"Minute":         {"time"},
	"MkDir":          {"os"},
	"Month":          {"time"},
	"Now":            {"time"},
	"PI":             {"math"},
	"Pow":            {"math"},
	"RTrim":          {"strings"},
	"Randomize":      {"math/rand"},
	"Replace":        {"strings"},
	"RmDir":          {"os"},
	"RndRange":       {"math/rand"},
	"Round":          {"math"},
	"Second":         {"time"},
	"Space":          {"strings"},
	"Tan":            {"math"},
	"Timer":          {"time"},
	"Year":           {"time"},
	"Sleep":          {"time"},
	"Sqr":            {"math"},
	"Abs":            {"math"},
	"Sin":            {"math"},
	"Cos":            {"math"},
	"Val":            {"strconv", "strings"},
	"UCase":          {"strings"},
	"LCase":          {"strings"},
	"Trim":           {"strings"},
	"Rnd":            {"math/rand"},
	"RndInt":         {"math/rand"},
	"Instr":          {"strings"},
	"FileExists":     {"os"},
	"ReadFile":       {"os"},
	"WriteFile":      {"os"},
	"Shell":          {"os/exec", "bytes"},
	"ShellExec":      {"os/exec", "bytes", "strings"},
	"ShellStart":     {"os/exec"},
	"JSONParse":      {"encoding/json"},
	"JSONStringify":  {"encoding/json"},
	"JSONPretty":     {"encoding/json"},
	"JSONGet":        {"strings"},
	"JSONSet":        {"strings"},
	"StructToJSON":   {"reflect"},
	"JSONToStruct":   {"reflect"},
	"NewErrorAtFunc": {"fmt"},
	"ErrorfFunc":     {"fmt"},
	"WrapError":      {"fmt"},
	"LineInput":      {"bufio", "fmt", "os"},
	"Int":            {"reflect"},
	"Uint8":          {"reflect"},
	"Uint16":         {"reflect"},
	"Uint32":         {"reflect"},
	"Uint64":         {"reflect"},
	"BitAnd":         {"reflect"},
	"BitOr":          {"reflect"},
	"BitXor":         {"reflect"},
	"BitNot":         {"reflect"},
	"BitShl":         {"reflect"},
	"BitShr":         {"reflect"},
	"BitAndNot":      {"reflect"},
}

func (g *Generator) generateRuntimeFunctions() {
	if len(g.runtimeFuncs) == 0 {
		return
	}

	g.writeLine("// Runtime helper functions")
	// Sorted, because ranging over a map is randomised and the generated
	// Go would otherwise differ from one build to the next.
	names := make([]string, 0, len(g.runtimeFuncs))
	for funcName := range g.runtimeFuncs {
		// The program's own function of this name takes precedence; writing
		// the helper too would redeclare it.
		if g.userTopLevel[strings.ToUpper(funcName)] {
			continue
		}
		names = append(names, funcName)
	}
	sort.Strings(names)
	for _, funcName := range names {
		if def, ok := runtimeFuncDefs[funcName]; ok {
			if g.runtimeFuncs["InKey"] {
				def = keyboardPatches(funcName, def)
			}
			if g.runtimeFuncs["dbEvents"] {
				def = eventPatches(funcName, def)
			}
			g.writeLine("")
			// Write each line of the function definition
			for _, line := range strings.Split(def, "\n") {
				g.output.WriteString(line)
				g.output.WriteString("\n")
			}
		}
	}
	g.writeLine("")
}

func (g *Generator) generateImports() {
	if len(g.imports) == 0 && len(g.autoImports) == 0 {
		g.generateCgoImport()
		return
	}

	// One line per import. A package the program imported under a name of
	// its own AND that the generated helpers use gets both lines -- Go
	// allows the same package twice under different names -- so the helpers
	// can say fmt.Println whatever the program chose to call it.
	lines := map[string]bool{}
	for path, alias := range g.imports {
		if !analyzer.ValidImportPath(path) {
			continue // reported by the analyzer; never written into the Go
		}
		if alias != "" {
			if alias != "_" && alias != "." {
				alias = safeGoName(alias)
			}
			lines[fmt.Sprintf(`%s "%s"`, alias, path)] = true
			if alias == path[strings.LastIndex(path, "/")+1:] {
				lines[fmt.Sprintf(`"%s"`, path)] = false // same name: one line is enough
			}
		} else {
			lines[fmt.Sprintf(`"%s"`, path)] = true
		}
	}
	for path := range g.autoImports {
		plain := fmt.Sprintf(`"%s"`, path)
		if keep, seen := lines[plain]; seen && !keep {
			continue
		}
		lines[plain] = true
	}

	// Sorted by import path: stable across builds, and the order gofmt
	// would put them in anyway.
	sorted := make([]string, 0, len(lines))
	for line, keep := range lines {
		if keep {
			sorted = append(sorted, line)
		}
	}
	sort.Slice(sorted, func(a, b int) bool {
		pa, pb := sorted[a][strings.Index(sorted[a], `"`):], sorted[b][strings.Index(sorted[b], `"`):]
		if pa != pb {
			return pa < pb
		}
		return sorted[a] < sorted[b]
	})

	// cgo: the C of the program's CGO blocks goes, as a comment, directly
	// above an import "C" of its own.
	if g.generateCgoImport() {
		kept := sorted[:0]
		for _, line := range sorted {
			if line != `"C"` {
				kept = append(kept, line)
			}
		}
		if sorted = kept; len(sorted) == 0 {
			return
		}
	}

	g.writeLine("import (")
	g.indent++
	for _, line := range sorted {
		g.writeLine(line)
	}
	g.indent--
	g.writeLine(")")
	g.writeLine("")
}

func (g *Generator) generateTypeDefinitions() {
	hasTypes := false
	for _, stmt := range g.program.Statements {
		switch ts := stmt.(type) {
		case *parser.TypeStatement:
			hasTypes = true
			g.generateTypeStatement(ts)
		case *parser.InterfaceStatement:
			hasTypes = true
			g.generateInterface(ts)
		case *parser.EnumStatement:
			hasTypes = true
			g.generateEnum(ts)
		}
	}
	if hasTypes {
		g.writeLine("")
	}
}

func (g *Generator) generateTypeStatement(stmt *parser.TypeStatement) {
	typeName := g.toGoIdent(stmt.Name.Value)

	// TYPE Celsius AS DOUBLE: a new type made from an existing one.
	if stmt.Underlying != nil {
		if stmt.Alias {
			// TYPE Real = DOUBLE: another name for the same type.
			g.writeLine(fmt.Sprintf("type %s = %s", typeName, g.typeSpecToGo(stmt.Underlying)))
		} else {
			g.writeLine(fmt.Sprintf("type %s %s", typeName, g.typeSpecToGo(stmt.Underlying)))
		}
		g.writeLine("")
		return
	}

	// TYPE Stack(OF T): the fields may use the type parameters.
	saved := g.typeParamNames
	g.typeParamNames = map[string]string{}
	for _, tp := range stmt.TypeParams {
		g.typeParamNames[strings.ToUpper(tp.Name.Value)] = tp.Name.Value
	}
	defer func() { g.typeParamNames = saved }()

	g.writeLine(fmt.Sprintf("type %s%s struct {", typeName, g.typeParamsToGo(stmt.TypeParams)))
	g.indent++

	// Generate embedded types first (anonymous embedding)
	for _, embed := range stmt.Embedded {
		if embed.Pointer {
			g.writeLine("*" + g.namedTypeToGo(embed.TypeName))
			continue
		}
		g.writeLine(g.namedTypeToGo(embed.TypeName))
	}

	// Generate named fields
	for _, field := range stmt.Fields {
		fieldName := g.toGoIdent(field.Name.Value)
		fieldType := g.typeSpecToGo(field.Type)
		if tag := g.fieldTag(field); tag != "" {
			g.writeLine(fmt.Sprintf("%s %s `%s`", fieldName, fieldType, tag))
		} else {
			g.writeLine(fmt.Sprintf("%s %s", fieldName, fieldType))
		}
	}
	g.indent--
	g.writeLine("}")
	g.writeLine("")
}

func (g *Generator) generateGlobalVariables() {
	hasGlobals := false
	open := func() {
		if !hasGlobals {
			g.writeLine("var (")
			g.indent++
			hasGlobals = true
		}
	}
	closeBlock := func() {
		if hasGlobals {
			g.indent--
			g.writeLine(")")
			hasGlobals = false
		}
	}

	for _, stmt := range g.program.Statements {
		switch s := stmt.(type) {
		case *parser.DimStatement:
			if len(s.Embed) > 0 {
				closeBlock()
				g.generateEmbedded(s)
				continue
			}
			open()
			g.generateDimStatement(s)
		case *parser.ConstStatement:
			closeBlock()
			g.generateConstStatement(s)
		case *parser.SubStatement:
			// A classic program's top-level variables: declared here for the
			// whole program, given their values where Main reaches them.
			if !s.Implicit || s.Body == nil {
				continue
			}
			for _, inner := range s.Body.Statements {
				if ds, ok := inner.(*parser.DimStatement); ok && ds.Global && ds.Type != nil {
					open()
					g.generateGlobalDecl(ds)
				}
			}
		}
	}

	closeBlock()
	g.writeLine("")
}

// dimGoType is the Go type of the variable a DIM declares: the written type,
// inside one list per array bound.
func (g *Generator) dimGoType(stmt *parser.DimStatement) string {
	return strings.Repeat("[]", len(dimExprs(stmt.Dims, stmt.ArraySize))) + g.typeSpecToGo(stmt.Type)
}

// dimSymbolType is the same thing as the analyzer sees it.
func (g *Generator) dimSymbolType(stmt *parser.DimStatement) *analyzer.Type {
	if stmt.Type == nil {
		if t := g.typeOf(stmt.Value); t != nil {
			return t
		}
		return analyzer.AnyType
	}
	t := g.typeFromTypeSpec(stmt.Type)
	for range dimExprs(stmt.Dims, stmt.ArraySize) {
		t = analyzer.NewSliceType(t)
	}
	return t
}

// generateGlobalDecl declares a program-wide variable without giving it a
// value (maps excepted: they must exist before they can be written to).
func (g *Generator) generateGlobalDecl(stmt *parser.DimStatement) {
	varName := g.toGoIdent(stmt.Name.Value)
	goType := g.dimGoType(stmt)
	if strings.HasPrefix(goType, "map[") {
		g.writeLine(fmt.Sprintf("%s = %s{}", varName, goType))
		return
	}
	if init := g.dimInit(stmt); init != "" {
		g.writeLine(fmt.Sprintf("%s %s = %s", varName, goType, init))
		return
	}
	g.writeLine(fmt.Sprintf("%s %s", varName, goType))
}

func (g *Generator) generateFunctions() {
	for _, stmt := range g.program.Statements {
		switch s := stmt.(type) {
		case *parser.SubStatement:
			g.generateSubStatement(s)
		case *parser.FunctionStatement:
			g.generateFunctionStatement(s)
		case *parser.MethodStatement:
			g.generateMethodStatement(s)
		}
	}
}

func (g *Generator) generateDimStatement(stmt *parser.DimStatement) {
	varName := g.toGoIdent(stmt.Name.Value)
	bounds := dimExprs(stmt.Dims, stmt.ArraySize)

	switch {
	case stmt.Type == nil:
		// DIM x = value, where the value's type could not be named: let Go
		// work it out.
		g.writeLine(fmt.Sprintf("%s = %s", varName, g.exprToGo(stmt.Value)))
	case len(bounds) > 0:
		g.writeLine(fmt.Sprintf("%s = %s", varName, g.dimArray(stmt)))
	case stmt.Value != nil:
		value := g.fixedTo(g.typeFromTypeSpec(stmt.Type), g.convertTo(g.typeFromTypeSpec(stmt.Type), stmt.Value, g.exprToGo(stmt.Value)))
		g.writeLine(fmt.Sprintf("%s %s = %s", varName, g.typeSpecToGo(stmt.Type), value))
	default:
		// Maps are created ready to write to, so a write does not panic on
		// a nil map (DIM ... AS MAP OF K TO V is documented as ready to use).
		g.generateGlobalDecl(stmt)
	}
}

func (g *Generator) generateConstStatement(stmt *parser.ConstStatement) {
	constName := g.toGoIdent(stmt.Name.Value)
	if analyzer.ConstKeepsType(stmt.Type) {
		// CONST Monday AS Weekday = 1: a constant of that type.
		g.writeLine(fmt.Sprintf("const %s %s = %s", constName, g.typeSpecToGo(stmt.Type), g.exprToGo(stmt.Value)))
		return
	}
	g.writeLine(fmt.Sprintf("const %s = %s", constName, g.exprToGo(stmt.Value)))
}

func (g *Generator) generateSubStatement(stmt *parser.SubStatement) {
	g.writeLine("")
	funcName := g.toGoIdent(stmt.Name.Value)
	g.withTypeParamNames(stmt.TypeParams, func() {
		params := g.generateParams(stmt.Params)
		g.writeLine(fmt.Sprintf("func %s%s(%s) {", funcName, g.typeParamsToGo(stmt.TypeParams), params))
		g.generateRoutine(stmt.Name.Value, nil, nil, stmt.Params, nil, stmt.Body)
	})
	g.writeLine("}")
}

// generateRoutine generates the inside of a SUB, FUNCTION or method: it sets
// up the routine's scope (receiver, parameters), generates the body, and
// puts everything back as it was.
func (g *Generator) generateRoutine(name string, recvName *parser.Identifier, recvType *parser.TypeSpec,
	params []*parser.Parameter, returns []*parser.TypeSpec, body *parser.BlockStatement) {
	g.indent++
	oldScope, oldFunc, oldOnErr, oldReturns := g.currentScope, g.currentFunc, g.currentOnErr, g.currentReturns
	oldLabels, oldDepth, oldDepths := g.loopLabels, g.switchDepth, g.switchDepths
	g.loopLabels, g.switchDepth, g.switchDepths = nil, 0, nil

	g.currentScope = analyzer.NewScope(name, g.symbols.GlobalScope)
	g.funcRoots[g.currentScope] = true
	g.currentFunc = name
	g.currentOnErr = nil
	g.currentReturns = nil
	for _, rt := range returns {
		g.currentReturns = append(g.currentReturns, g.typeFromTypeSpec(rt))
	}

	if recvName != nil {
		g.currentScope.Define(&analyzer.Symbol{
			Name: recvName.Value,
			Kind: analyzer.SymParameter,
			Type: g.typeFromTypeSpec(recvType),
		})
	}
	g.defineParams(params)
	if g.resultName != "" {
		g.currentScope.Define(&analyzer.Symbol{
			Name:   g.resultName,
			Kind:   analyzer.SymVariable,
			Type:   g.currentReturns[0],
			GoName: "dbResult",
		})
		g.resultName = ""
	}

	g.generateRoutineBody(body)
	g.closeFunctionBody(returns, body)

	g.currentScope, g.currentFunc, g.currentOnErr, g.currentReturns = oldScope, oldFunc, oldOnErr, oldReturns
	g.loopLabels, g.switchDepth, g.switchDepths = oldLabels, oldDepth, oldDepths
	g.indent--
}

// defineParams puts a routine's parameters in the current scope.
func (g *Generator) defineParams(params []*parser.Parameter) {
	for _, p := range params {
		paramType := g.typeFromTypeSpec(p.Type)
		if p.Variadic {
			paramType = analyzer.NewSliceType(paramType)
		}
		g.currentScope.Define(&analyzer.Symbol{
			Name:    p.Name.Value,
			Kind:    analyzer.SymParameter,
			Type:    paramType,
			IsByRef: p.ByRef,
		})
	}
}

func (g *Generator) generateFunctionStatement(stmt *parser.FunctionStatement) {
	g.writeLine("")
	funcName := g.toGoIdent(stmt.Name.Value)
	g.withTypeParamNames(stmt.TypeParams, func() {
		params := g.generateParams(stmt.Params)
		returns := g.namedResults(stmt.ReturnTypes)
		g.writeLine(fmt.Sprintf("func %s%s(%s) %s {", funcName, g.typeParamsToGo(stmt.TypeParams), params, returns))
		// The classic way to return a value: assign it to the function's
		// own name. If the body does that, the name means the result.
		if len(stmt.ReturnTypes) == 1 && assignsToName(stmt.Body, stmt.Name.Value) {
			g.resultName = stmt.Name.Value
		}
		g.generateRoutine(stmt.Name.Value, nil, nil, stmt.Params, stmt.ReturnTypes, stmt.Body)
		g.resultName = ""
	})
	g.writeLine("}")
}

func (g *Generator) generateMethodStatement(stmt *parser.MethodStatement) {
	g.writeLine("")

	// The receiver of a generic type names its type parameters:
	// (s AS POINTER TO Stack OF T). They are in scope for the whole method.
	saved := g.typeParamNames
	g.typeParamNames = map[string]string{}
	recv := stmt.ReceiverType
	if recv != nil && recv.IsPointer && recv.ElementType != nil {
		recv = recv.ElementType
	}
	if recv != nil {
		for _, ta := range recv.TypeArgs {
			if ta != nil && ta.Token.Literal != "" {
				g.typeParamNames[strings.ToUpper(ta.Token.Literal)] = ta.Token.Literal
			}
		}
	}
	defer func() { g.typeParamNames = saved }()

	receiverName := g.toGoIdent(stmt.ReceiverName.Value)
	receiverType := g.typeSpecToGo(stmt.ReceiverType)
	methodName := g.toGoIdent(stmt.Name.Value)
	params := g.generateParams(stmt.Params)
	returns := g.namedResults(stmt.ReturnTypes)

	g.writeLine(fmt.Sprintf("func (%s %s) %s(%s) %s {", receiverName, receiverType, methodName, params, returns))
	g.generateRoutine(stmt.Name.Value, stmt.ReceiverName, stmt.ReceiverType, stmt.Params, stmt.ReturnTypes, stmt.Body)
	g.writeLine("}")
}

func (g *Generator) generateParams(params []*parser.Parameter) string {
	var parts []string
	for _, p := range params {
		paramName := g.toGoIdent(p.Name.Value)
		paramType := g.typeSpecToGo(p.Type) // "...T" for a variadic parameter
		if p.ByRef {
			paramType = "*" + paramType
		}
		parts = append(parts, fmt.Sprintf("%s %s", paramName, paramType))
	}
	return strings.Join(parts, ", ")
}

func (g *Generator) generateReturnTypes(types []*parser.TypeSpec) string {
	if len(types) == 0 {
		return ""
	}
	if len(types) == 1 {
		return g.typeSpecToGo(types[0])
	}

	var parts []string
	for _, t := range types {
		parts = append(parts, g.typeSpecToGo(t))
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// namedResults renders a routine's return types as named Go results:
// (dbResult int), or (dbResult1 int, dbResult2 error).
//
// Naming them is what lets a FUNCTION behave the way BASIC expects: EXIT
// FUNCTION, a bare RETURN, and simply reaching END FUNCTION all hand back
// the result as it stands (zero or "" if nothing set it), where Go would
// otherwise refuse to compile a function that can end without a value.
func (g *Generator) namedResults(types []*parser.TypeSpec) string {
	switch len(types) {
	case 0:
		return ""
	case 1:
		return "(dbResult " + g.typeSpecToGo(types[0]) + ")"
	}
	parts := make([]string, 0, len(types))
	for i, t := range types {
		parts = append(parts, fmt.Sprintf("dbResult%d %s", i+1, g.typeSpecToGo(t)))
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// closeFunctionBody ends a value-returning routine that does not end with a
// RETURN of its own, so falling off the end returns the result.
func (g *Generator) closeFunctionBody(returns []*parser.TypeSpec, body *parser.BlockStatement) {
	if len(returns) == 0 {
		return
	}
	if body != nil && len(body.Statements) > 0 {
		if _, ok := body.Statements[len(body.Statements)-1].(*parser.ReturnStatement); ok {
			return
		}
	}
	g.writeLine("return")
}

// assignsToName reports whether a FUNCTION's body assigns to the function's
// own name (the classic way of setting its result).
func assignsToName(body *parser.BlockStatement, name string) bool {
	found := false
	parser.Inspect(body, func(n parser.Node) bool {
		if found {
			return false
		}
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false
		case *parser.AssignmentStatement:
			if id, ok := s.Left.(*parser.Identifier); ok && strings.EqualFold(id.Value, name) {
				found = true
			}
		}
		return !found
	})
	return found
}

func (g *Generator) generateBlockStatement(block *parser.BlockStatement) {
	if block == nil {
		return
	}
	for _, stmt := range block.Statements {
		g.generateStatement(stmt)
	}
	if g.events && len(block.Statements) == 0 {
		g.writeLine(eventCheck) // an empty loop still looks for events
	}
}

// stmtLine returns the source line number associated with a statement,
// or 0 if it cannot be determined.
func stmtLine(stmt parser.Statement) int {
	if b, ok := stmt.(*parser.BlockStatement); ok && (b == nil || b.Inline) {
		return 0
	}
	return parser.NodeLine(stmt)
}

func (g *Generator) generateStatement(stmt parser.Statement) {
	g.emitLineDirective(stmtLine(stmt))
	if g.events && eventCheckBefore(stmt) {
		g.writeLine(eventCheck)
	}
	if g.trap != nil && g.generateTrapped(stmt) {
		return
	}
	g.generateStatementBody(stmt)
}

// generateStatementBody generates one statement as itself.
func (g *Generator) generateStatementBody(stmt parser.Statement) {
	switch s := stmt.(type) {
	case *parser.DimStatement:
		g.generateLocalDim(s)
	case *parser.ReDimStatement:
		g.generateReDim(s)
	case *parser.LetStatement:
		g.generateLet(s)
	case *parser.AssignmentStatement:
		g.generateAssignment(s)
	case *parser.MultiAssignmentStatement:
		g.generateMultiAssignment(s)
	case *parser.PrintStatement:
		g.generatePrint(s)
	case *parser.InputStatement:
		g.generateInput(s)
	case *parser.LineInputStatement:
		g.generateLineInput(s)
	case *parser.WithStatement:
		g.generateWith(s)
	case *parser.IfStatement:
		g.generateIf(s)
	case *parser.ForStatement:
		g.generateFor(s)
	case *parser.WhileStatement:
		g.generateWhile(s)
	case *parser.DoLoopStatement:
		g.generateDoLoop(s)
	case *parser.SelectStatement:
		g.generateSelect(s)
	case *parser.ReturnStatement:
		g.generateReturn(s)
	case *parser.ExitStatement:
		g.generateExit(s)
	case *parser.ContinueStatement:
		g.generateContinue(s)
	case *parser.GotoStatement:
		g.generateGoto(s)
	case *parser.LabelStatement:
		g.generateLabel(s)
	case *parser.SpawnStatement:
		g.generateSpawn(s)
	case *parser.DeferStatement:
		g.generateDefer(s)
	case *parser.SendStatement:
		g.generateSend(s)
	case *parser.ReceiveStatement:
		g.generateReceive(s)
	case *parser.OnErrStatement:
		g.generateOnErr(s)
	case *parser.ForEachStatement:
		g.generateForEach(s)
	case *parser.ChanSelectStatement:
		g.generateChanSelect(s)
	case *parser.TypeSwitchStatement:
		g.generateTypeSwitch(s)
	case *parser.GosubStatement:
		g.generateGosub(s)
	case *parser.EventSwitchStatement:
		g.generateEventSwitch(s)
	case *parser.OnGotoStatement:
		g.generateOnGoto(s)
	case *parser.ReadStatement:
		g.generateRead(s)
	case *parser.RestoreStatement:
		g.generateRestore(s)
	case *parser.OpenStatement:
		g.generateOpen(s)
	case *parser.CloseStatement:
		g.generateClose(s)
	case *parser.ResumeStatement:
		g.generateResume(s)
	case *parser.RecordIOStatement:
		g.generateRecordIO(s)
	case *parser.FieldStatement:
		g.generateField(s)
	case *parser.FallthroughStatement:
		g.writeLine("fallthrough")
	case *parser.ConstStatement:
		// A CONST inside a routine.
		g.generateConstStatement(s)
		g.writeLine("_ = " + g.toGoIdent(s.Name.Value))
		if g.currentScope != nil {
			g.currentScope.Define(&analyzer.Symbol{Name: s.Name.Value, Kind: analyzer.SymConstant,
				Type: g.typeOf(s.Value), Node: s})
		}
	case *parser.BlockStatement:
		g.generateBlockStatement(s)
	case *parser.ExpressionStatement:
		if s.Expression != nil {
			// Special-case: APPEND(slice, ...) used as a statement is a
			// mutation form. Rewrite to `slice = append(slice, ...)` so
			// users don't have to write `slice = APPEND(slice, ...)`.
			if g.tryEmitAppendMutation(s.Expression) {
				return
			}
			// A SUB named on a line by itself is a call to it:
			//     ShowResult
			if id, ok := s.Expression.(*parser.Identifier); ok && g.currentScope != nil {
				if sym := g.currentScope.Resolve(id.Value); sym != nil && !sym.Builtin &&
					(sym.Kind == analyzer.SymSub || sym.Kind == analyzer.SymFunction) {
					g.writeLine(g.toGoIdent(id.Value) + "()")
					return
				}
			}
			g.writeLine(g.exprToGo(s.Expression))
		}
	}
}

// tryEmitAppendMutation rewrites a top-level APPEND call statement into
// `slice = append(slice, args...)`. Returns true if it emitted code.
func (g *Generator) tryEmitAppendMutation(expr parser.Expression) bool {
	call, ok := expr.(*parser.CallExpression)
	if !ok || call.Function == nil || len(call.Arguments) < 2 {
		return false
	}
	ident, ok := call.Function.(*parser.Identifier)
	if !ok || strings.ToUpper(ident.Value) != "APPEND" || g.userTopLevel["APPEND"] {
		return false
	}
	// First argument must be something that can be assigned to: a variable,
	// a field (box.Items) or an element (rows[i]).
	switch call.Arguments[0].(type) {
	case *parser.Identifier, *parser.MemberExpression, *parser.IndexExpression:
	default:
		return false
	}
	target := g.exprToGo(call.Arguments[0])
	g.writeLine(fmt.Sprintf("%s = %s", target, g.appendToGo(call)))
	return true
}

// appendToGo renders APPEND(list, values...), converting each value to the
// list's element type where both are numbers of different kinds.
func (g *Generator) appendToGo(call *parser.CallExpression) string {
	args := make([]string, 0, len(call.Arguments))
	var elem *analyzer.Type
	for i, a := range call.Arguments {
		rendered := g.exprToGo(a)
		if i == 0 {
			if t := g.typeOf(a); t != nil && (t.Kind == analyzer.TypeSlice || t.Kind == analyzer.TypeArray) {
				elem = t.ElementType
			}
		} else if elem != nil {
			if _, spread := a.(*parser.SpreadExpression); !spread {
				rendered = g.convertTo(elem, a, rendered)
			}
		}
		args = append(args, rendered)
	}
	return fmt.Sprintf("append(%s)", strings.Join(args, ", "))
}

// collectAndEmitStatics walks every sub/function/method body, gathers
// STATIC declarations, and emits them as package-level vars with
// uniquified names (`_static_<funcName>_<varName>`). The corresponding
// in-body declarations are skipped at codegen time, and identifier
// references inside the function are routed to the uniquified name via
// toGoIdent's static lookup.
func (g *Generator) collectAndEmitStatics() {
	type entry struct {
		funcName string
		uniq     string
		stmt     *parser.DimStatement
	}
	var entries []entry

	visit := func(funcName string, body *parser.BlockStatement) {
		if body == nil {
			return
		}
		// Anywhere in the body, including inside IFs and loops.
		parser.Inspect(body, func(n parser.Node) bool {
			ds, ok := n.(*parser.DimStatement)
			if !ok || !ds.IsStatic {
				return true
			}
			if g.statics[funcName] == nil {
				g.statics[funcName] = map[string]string{}
			}
			if _, dup := g.statics[funcName][ds.Name.Value]; dup {
				return true
			}
			uniq := fmt.Sprintf("_static_%s_%s", funcName, staticSafeName(ds.Name.Value))
			g.statics[funcName][ds.Name.Value] = uniq
			entries = append(entries, entry{funcName: funcName, uniq: uniq, stmt: ds})
			return true
		})
	}

	for _, st := range g.program.Statements {
		switch s := st.(type) {
		case *parser.SubStatement:
			visit(s.Name.Value, s.Body)
		case *parser.FunctionStatement:
			visit(s.Name.Value, s.Body)
		case *parser.MethodStatement:
			visit(s.Name.Value, s.Body)
		}
	}

	if len(entries) == 0 {
		return
	}

	g.writeLine("var (")
	g.indent++
	for _, e := range entries {
		if e.stmt.Type == nil {
			oldFunc := g.currentFunc
			g.currentFunc = e.funcName
			g.writeLine(fmt.Sprintf("%s = %s", e.uniq, g.exprToGo(e.stmt.Value)))
			g.currentFunc = oldFunc
			continue
		}
		typeStr := g.dimGoType(e.stmt)
		if bounds := dimExprs(e.stmt.Dims, e.stmt.ArraySize); len(bounds) > 0 {
			g.writeLine(fmt.Sprintf("%s = %s", e.uniq, g.dimArray(e.stmt)))
			continue
		}
		if e.stmt.Value != nil {
			oldFunc := g.currentFunc
			g.currentFunc = e.funcName
			val := g.fixedTo(g.typeFromTypeSpec(e.stmt.Type), g.exprToGo(e.stmt.Value))
			g.currentFunc = oldFunc
			g.writeLine(fmt.Sprintf("%s %s = %s", e.uniq, typeStr, val))
		} else if init := g.dimInit(e.stmt); init != "" {
			g.writeLine(fmt.Sprintf("%s %s = %s", e.uniq, typeStr, init))
		} else {
			g.writeLine(fmt.Sprintf("%s %s", e.uniq, typeStr))
		}
	}
	g.indent--
	g.writeLine(")")
	g.writeLine("")
}

// staticSafeName makes a variable name usable inside a Go identifier
// (a classic type suffix such as $ is not).
func staticSafeName(name string) string {
	return strings.NewReplacer("$", "_s", "%", "_i", "#", "_d", "!", "_f", "&", "_l").Replace(name)
}

// generateWith emits a WITH block. The body's `.field` shortcuts were
// already expanded at parse time into full MemberExpressions on the
// receiver, so codegen here just emits the body — no synthetic binding
// is needed. This keeps QB-compatible semantics where assignments
// through `.field` modify the original receiver, not a copy.
func (g *Generator) generateWith(stmt *parser.WithStatement) {
	g.generateBlockStatement(stmt.Body)
}

// generateReDim emits a slice resize. Without PRESERVE the new slice
// is fresh; with PRESERVE the old elements are copied into it (truncated
// or zero-padded as needed).
func (g *Generator) generateReDim(stmt *parser.ReDimStatement) {
	name := g.toGoIdent(stmt.Name.Value)
	bounds := dimExprs(stmt.Dims, stmt.ArraySize)

	// The element type: as written, or -- when REDIM leaves it off -- what
	// the list already holds.
	var elemType string
	if stmt.Type != nil {
		elemType = g.typeSpecToGo(stmt.Type)
	} else {
		var t *analyzer.Type
		if sym := g.currentScope.Resolve(stmt.Name.Value); sym != nil {
			t = sym.Type
		}
		for range bounds {
			if t != nil {
				t = t.ElementType
			}
		}
		if t == nil {
			elemType = "interface{}"
		} else {
			elemType = t.GoType()
		}
	}

	fresh := g.redimArray(stmt, elemType)
	if stmt.Preserve {
		// In a block of its own so the temporary cannot collide with
		// anything, or sit in the way of a GOTO.
		g.writeLine("{")
		g.indent++
		g.writeLine(fmt.Sprintf("dbOld := %s", name))
		g.writeLine(fmt.Sprintf("%s = %s", name, fresh))
		g.writeLine(fmt.Sprintf("copy(%s, dbOld)", name))
		g.indent--
		g.writeLine("}")
	} else {
		g.writeLine(fmt.Sprintf("%s = %s", name, fresh))
	}
}

func (g *Generator) generateLocalDim(stmt *parser.DimStatement) {
	// STATIC dims are hoisted to package-level vars in collectAndEmitStatics.
	// Skip the in-body emission entirely; identifier references are routed
	// to the uniquified package-level name via toGoIdent.
	if stmt.IsStatic {
		return
	}
	varName := g.toGoIdent(stmt.Name.Value)
	line := stmt.Token.Line

	// Rebind: if a variable of this name is already declared -- earlier in
	// this block, in a block around it, at the top of the routine (hoisted
	// because the routine jumps), or program-wide -- the DIM is an
	// assignment to it rather than a second declaration. A variable declared
	// in a block that has since ended does not count: Go has forgotten it.
	rebind := stmt.Global || g.declaredInRoutine(stmt.Name.Value)
	if !rebind && g.currentScope != nil {
		g.currentScope.Define(&analyzer.Symbol{
			Name: stmt.Name.Value,
			Kind: analyzer.SymVariable,
			Type: g.dimSymbolType(stmt),
		})
	}

	bounds := dimExprs(stmt.Dims, stmt.ArraySize)
	switch {
	case stmt.Type == nil:
		// DIM x = value: the type is whatever the value is.
		if rebind {
			g.writeLineWithSource(fmt.Sprintf("%s = %s", varName, g.exprToGo(stmt.Value)), line)
		} else {
			g.writeLineWithSource(fmt.Sprintf("var %s = %s", varName, g.exprToGo(stmt.Value)), line)
		}
	case len(bounds) > 0:
		op := ":="
		if rebind {
			op = "="
		}
		g.writeLineWithSource(fmt.Sprintf("%s %s %s", varName, op, g.dimArray(stmt)), line)
	case stmt.Value != nil:
		varType := g.typeSpecToGo(stmt.Type)
		value := g.fixedTo(g.typeFromTypeSpec(stmt.Type), g.convertTo(g.typeFromTypeSpec(stmt.Type), stmt.Value, g.exprToGo(stmt.Value)))
		if rebind {
			g.writeLineWithSource(fmt.Sprintf("%s = %s", varName, value), line)
		} else {
			g.writeLineWithSource(fmt.Sprintf("var %s %s = %s", varName, varType, value), line)
		}
	case stmt.Type.IsMap:
		op := ":="
		if rebind {
			op = "="
		}
		g.writeLineWithSource(fmt.Sprintf("%s %s make(%s)", varName, op, g.typeSpecToGo(stmt.Type)), line)
	case !rebind:
		if init := g.dimInit(stmt); init != "" {
			g.writeLineWithSource(fmt.Sprintf("var %s %s = %s", varName, g.typeSpecToGo(stmt.Type), init), line)
		} else {
			g.writeLineWithSource(fmt.Sprintf("var %s %s", varName, g.typeSpecToGo(stmt.Type)), line)
		}
	}
	// Bare `DIM x AS T` rebind with no value is a no-op (var already exists).

	// BASIC does not mind a variable that is never read; Go does.
	if !rebind {
		g.markIfUnread(stmt.Name.Value)
	}
}

func (g *Generator) generateLet(stmt *parser.LetStatement) {
	varName := g.toGoIdent(stmt.Name.Value)
	if stmt.Reassign {
		// The variable exists: LET gives it a new value.
		target := g.exprToGo(stmt.Name)
		var t *analyzer.Type
		if sym := g.currentScope.Resolve(stmt.Name.Value); sym != nil {
			t = sym.Type
		}
		g.writeLineWithSource(fmt.Sprintf("%s = %s", target, g.fixedTo(t, g.convertTo(t, stmt.Value, g.exprToGo(stmt.Value)))), stmt.Token.Line)
		return
	}
	// Use := for type inference
	g.writeLineWithSource(fmt.Sprintf("%s := %s", varName, g.exprToGo(stmt.Value)), stmt.Token.Line)
	g.markIfUnread(stmt.Name.Value)
	if g.currentScope != nil {
		t := g.typeOf(stmt.Value)
		if t == nil {
			t = analyzer.AnyType
		}
		g.currentScope.Define(&analyzer.Symbol{Name: stmt.Name.Value, Kind: analyzer.SymVariable, Type: t})
	}
}

func (g *Generator) generateAssignment(stmt *parser.AssignmentStatement) {
	if stmt.MidAssign {
		g.generateMidAssignment(stmt)
		return
	}
	left := g.exprToGo(stmt.Left)
	right := g.exprToGo(stmt.Value)
	fixed := g.typeOf(stmt.Left)
	switch stmt.Operator {
	case "":
		g.writeLine(fmt.Sprintf("%s = %s", left, g.fixedTo(fixed, g.convertTo(g.typeOf(stmt.Left), stmt.Value, right))))
	case "&":
		// s &= x joins x onto the end, whatever x is.
		if fixed != nil && fixed.FixedLen > 0 {
			g.writeLine(fmt.Sprintf("%s = %s", left, g.fixedTo(fixed, left+" + "+g.textToGo(stmt.Value, stmt.Left, right))))
			return
		}
		g.writeLine(fmt.Sprintf("%s += %s", left, g.textToGo(stmt.Value, stmt.Left, right)))
	default:
		g.writeLine(fmt.Sprintf("%s %s= %s", left, stmt.Operator, g.convertTo(g.typeOf(stmt.Left), stmt.Value, right)))
	}
}

func (g *Generator) generateMultiAssignment(stmt *parser.MultiAssignmentStatement) {
	var targets []string
	for _, t := range stmt.Targets {
		targets = append(targets, g.exprToGo(t))
	}
	if len(stmt.Values) > 0 {
		// Tuple assignment: a, b = b, a
		var values []string
		for i, v := range stmt.Values {
			rendered := g.exprToGo(v)
			if i < len(stmt.Targets) {
				rendered = g.fixedTo(g.typeOf(stmt.Targets[i]), g.convertTo(g.typeOf(stmt.Targets[i]), v, rendered))
			}
			values = append(values, rendered)
		}
		g.writeLine(fmt.Sprintf("%s = %s", strings.Join(targets, ", "), strings.Join(values, ", ")))
		return
	}
	g.writeLine(fmt.Sprintf("%s = %s", strings.Join(targets, ", "), g.exprToGo(stmt.Value)))

	// ONERR auto-check: when an ONERR handler is active and the analyzer
	// determined that the last value of this multi-assignment is of type
	// ERROR, emit the canonical Go `if err != nil { ... }` block. This is
	// purely a code-rewrite — no defer/recover, no try/catch.
	if stmt.LastTargetIsError && len(targets) > 0 {
		errVar := targets[len(targets)-1]
		switch {
		case g.trap != nil && (g.currentOnErr == nil || g.currentOnErr.Action != parser.OnErrGoFunc):
			// The routine traps errors the classic way: an ERROR handed
			// back is raised like any other while a handler is switched on.
			if !g.trap.inHandler {
				g.useRuntime("dbTrap")
				g.writeLine(fmt.Sprintf("if %s != nil && dbOnErr != nil { panic(dbFromError(%s)) }", errVar, errVar))
			}
		case g.currentOnErr != nil:
			g.emitOnErrCheck(errVar)
		}
	}
}

// emitHoistedDim emits a single hoisted `var <name> <type>` and registers
// the name in the current scope so the in-body DIM emission takes the
// rebind path (assignment-only).
func (g *Generator) emitHoistedDim(d *parser.DimStatement) {
	name := g.toGoIdent(d.Name.Value)
	if init := g.dimInit(d); init != "" {
		g.writeLine(fmt.Sprintf("var %s %s = %s", name, g.dimGoType(d), init))
	} else {
		g.writeLine(fmt.Sprintf("var %s %s", name, g.dimGoType(d)))
	}
	g.markIfUnread(d.Name.Value)
	if g.currentScope != nil {
		g.currentScope.Define(&analyzer.Symbol{
			Name: d.Name.Value,
			Kind: analyzer.SymVariable,
			Type: g.dimSymbolType(d),
		})
	}
}

// generateOnErr applies the ONERR directive to the current function's
// codegen state. It produces no Go output by itself — the effect lives
// in subsequent multi-assignments.
func (g *Generator) generateOnErr(stmt *parser.OnErrStatement) {
	if g.trap != nil {
		g.generateTrapOnErr(stmt)
		return
	}
	if stmt.Action == parser.OnErrClear {
		g.currentOnErr = nil
		return
	}
	g.currentOnErr = stmt
}

// emitOnErrCheck writes the conditional that triggers the active ONERR
// handler. errVar is the already-rendered Go identifier of the error
// value (last target of the preceding multi-assignment).
func (g *Generator) emitOnErrCheck(errVar string) {
	switch g.currentOnErr.Action {
	case parser.OnErrGoto:
		label := g.labelName(g.currentOnErr.Target.Value)
		g.writeLine(fmt.Sprintf("if %s != nil { goto %s }", errVar, label))
	case parser.OnErrGoFunc:
		handler := g.toGoIdent(g.currentOnErr.Target.Value)
		g.writeLine(fmt.Sprintf("if %s != nil { %s(%s); return }", errVar, handler, errVar))
	}
}

func (g *Generator) generateIf(stmt *parser.IfStatement) {
	g.writeLine(fmt.Sprintf("if %s {", g.condToGo(stmt.Condition)))
	g.indent++
	g.generateScopedBlock(stmt.Consequence)
	g.indent--

	for _, elseif := range stmt.ElseIfs {
		g.writeLine(fmt.Sprintf("} else if %s {", g.condToGo(elseif.Condition)))
		g.indent++
		g.generateScopedBlock(elseif.Consequence)
		g.indent--
	}

	if stmt.Alternative != nil {
		g.writeLine("} else {")
		g.indent++
		g.generateScopedBlock(stmt.Alternative)
		g.indent--
	}

	g.writeLine("}")
}

func (g *Generator) generateFor(stmt *parser.ForStatement) {
	varName := g.toGoIdent(stmt.Variable.Value)

	// Auto-declare the loop variable if it isn't already in scope.
	// This matches traditional BASIC, where `FOR i = 1 TO 10` does not
	// require a separate DIM. We emit `var i int` before the loop so the
	// outer scope can read i's final value (matching the legacy semantics
	// when the user does pre-declare).
	if g.currentScope != nil && g.currentScope.Resolve(stmt.Variable.Value) == nil {
		g.declareLoopCounter(stmt)
	}
	var counterType *analyzer.Type
	if sym := g.currentScope.Resolve(stmt.Variable.Value); sym != nil {
		counterType = sym.Type
	}
	counter := g.exprToGo(stmt.Variable)

	// The bounds and step take the counter's type, so a DOUBLE counter can
	// run between whole-number bounds and the other way about.
	start := g.convertTo(counterType, stmt.Start, g.exprToGo(stmt.Start))
	end := g.convertTo(counterType, stmt.End, g.exprToGo(stmt.End))
	step := "1"
	if stmt.Step != nil {
		step = g.convertTo(counterType, stmt.Step, g.exprToGo(stmt.Step))
	}

	// Which way the loop runs decides the test. When the step is a plain
	// number we know; when it is worked out at run time the test has to
	// allow for either.
	var cond string
	switch {
	case stmt.Step == nil || stepSign(stmt.Step) > 0:
		cond = fmt.Sprintf("%s <= %s", counter, end)
	case stepSign(stmt.Step) < 0:
		cond = fmt.Sprintf("%s >= %s", counter, end)
	default:
		cond = fmt.Sprintf("(%s >= 0 && %s <= %s) || (%s < 0 && %s >= %s)", step, counter, end, step, counter, end)
	}
	_ = varName

	g.beginLoop(stmt, stmt.Body)
	g.writeLine(fmt.Sprintf("for %s = %s; %s; %s += %s {", counter, start, cond, counter, step))
	g.indent++
	g.generateScopedBlock(stmt.Body)
	g.indent--
	g.writeLine("}")
	g.popLoop()
}

// stepSign returns +1 or -1 when a STEP expression is a number known when
// compiling, and 0 when it can only be known as the program runs.
func stepSign(step parser.Expression) int {
	if v, ok := constFoldInt(step); ok {
		switch {
		case v < 0:
			return -1
		case v > 0:
			return 1
		}
		return 1 // STEP 0 never ends either way; treat it as forward
	}
	switch n := step.(type) {
	case *parser.FloatLiteral:
		if n.Value < 0 {
			return -1
		}
		return 1
	case *parser.PrefixExpression:
		if n.Operator == "-" {
			return -stepSign(n.Right)
		}
	}
	return 0
}

// constFoldInt walks an expression tree and, if every leaf is an
// integer literal joined by +, -, *, / or unary +/-, returns the
// folded value. Returns (0, false) for anything that touches an
// identifier, function call, or non-int literal — those have to
// stay as runtime expressions in the emitted Go.
func constFoldInt(e parser.Expression) (int64, bool) {
	switch n := e.(type) {
	case *parser.IntegerLiteral:
		return n.Value, true
	case *parser.PrefixExpression:
		v, ok := constFoldInt(n.Right)
		if !ok {
			return 0, false
		}
		switch n.Operator {
		case "-":
			return -v, true
		case "+":
			return v, true
		}
		return 0, false
	case *parser.InfixExpression:
		l, lok := constFoldInt(n.Left)
		r, rok := constFoldInt(n.Right)
		if !lok || !rok {
			return 0, false
		}
		switch n.Operator {
		case "+":
			return l + r, true
		case "-":
			return l - r, true
		case "*":
			return l * r, true
		case "/":
			if r == 0 {
				return 0, false
			}
			return l / r, true
		}
	}
	return 0, false
}

func (g *Generator) generateWhile(stmt *parser.WhileStatement) {
	g.beginLoop(stmt, stmt.Body)
	g.writeLine(fmt.Sprintf("for %s {", g.condToGo(stmt.Condition)))
	g.indent++
	g.generateScopedBlock(stmt.Body)
	g.indent--
	g.writeLine("}")
	g.popLoop()
}

func (g *Generator) generateDoLoop(stmt *parser.DoLoopStatement) {
	g.beginLoop(stmt, stmt.Body)
	defer g.popLoop()

	if stmt.Condition == nil {
		// Infinite loop
		g.writeLine("for {")
		g.indent++
		g.generateScopedBlock(stmt.Body)
		g.indent--
		g.writeLine("}")
		return
	}

	if stmt.IsPreCondition {
		cond := g.condToGo(stmt.Condition)
		if !stmt.IsWhile {
			cond = "!(" + cond + ")"
		}
		g.writeLine(fmt.Sprintf("for %s {", cond))
		g.indent++
		g.generateScopedBlock(stmt.Body)
		g.indent--
		g.writeLine("}")
		return
	}

	// --- Post-condition (DO ... LOOP WHILE/UNTIL) ---
	//
	// The natural shape is a `for {}` with the test at the bottom of the
	// body. That is what we emit, and it has one virtue worth keeping: the
	// test sits inside the body's block, so a condition may refer to a
	// variable DIMmed inside the loop.
	//
	// But Go's `continue` jumps straight past the bottom of the body to the
	// top of the loop, which would skip that test and spin forever. So when
	// the body contains a CONTINUE we switch to a three-part for loop and
	// put the test in the post statement, which `continue` DOES run.
	//
	// The trade-off of that second form is the mirror of the first: the post
	// statement lives outside the body's block, so a LOOP WHILE condition
	// cannot refer to a variable declared inside the loop. Declare it just
	// before the DO if you need both.
	if bodyHasContinue(stmt.Body) || g.continuedLabels[strings.ToUpper(g.loopUserLabel[stmt])] {
		cond := g.condToGo(stmt.Condition)
		keepGoing := cond
		if !stmt.IsWhile {
			keepGoing = "!(" + cond + ")" // LOOP UNTIL x == carry on while NOT x
		}
		g.loopSeq++
		again := fmt.Sprintf("dbAgain%d", g.loopSeq)
		// Starts true so the body always runs at least once, then the post
		// statement re-tests it after every iteration -- including after a
		// CONTINUE.
		g.writeLine(fmt.Sprintf("for %s := true; %s; %s = %s {", again, again, again, keepGoing))
		g.indent++
		g.generateScopedBlock(stmt.Body)
		g.indent--
		g.writeLine("}")
		return
	}

	// The test goes inside the body's own block, so it is generated in the
	// body's scope: it may use what the body declared.
	g.writeLine("for {")
	g.indent++
	saved := g.currentScope
	g.currentScope = analyzer.NewScope("block", saved)
	g.generateBlockStatement(stmt.Body)
	cond := g.condToGo(stmt.Condition)
	g.currentScope = saved
	if stmt.IsWhile {
		g.writeLine(fmt.Sprintf("if !(%s) { break }", cond))
	} else {
		g.writeLine(fmt.Sprintf("if %s { break }", cond))
	}
	g.indent--
	g.writeLine("}")
}

func (g *Generator) generateSelect(stmt *parser.SelectStatement) {
	// CASE 1 TO 5 and CASE IS > 5 need conditions rather than values.
	if stmt.NeedsConditions() {
		g.generateSelectConditions(stmt)
		return
	}

	testExpr := g.exprToGo(stmt.TestExpr)
	// SELECT CASE becomes a Go switch, which swallows a bare `break`.
	// Track that so EXIT inside here knows to use the loop's label.
	g.switchDepth++
	defer func() { g.switchDepth-- }()
	g.writeLine(fmt.Sprintf("switch %s {", testExpr))

	for _, caseClause := range stmt.Cases {
		var vals []string
		for _, v := range caseClause.Values {
			vals = append(vals, g.exprToGo(v))
		}
		g.writeLine(fmt.Sprintf("case %s:", strings.Join(vals, ", ")))
		g.indent++
		g.generateScopedBlock(caseClause.Body)
		g.indent--
	}

	if stmt.Default != nil {
		g.writeLine("default:")
		g.indent++
		g.generateScopedBlock(stmt.Default)
		g.indent--
	}

	g.writeLine("}")
}

func (g *Generator) generateReturn(stmt *parser.ReturnStatement) {
	if g.trap != nil && g.trap.inHandler {
		g.generateHandlerReturn(stmt)
		return
	}
	if len(stmt.Values) == 0 {
		g.writeLine("return")
		return
	}

	var vals []string
	for i, v := range stmt.Values {
		rendered := g.exprToGo(v)
		// Each value takes the type the FUNCTION says it returns.
		if len(stmt.Values) == len(g.currentReturns) {
			rendered = g.convertTo(g.currentReturns[i], v, rendered)
		}
		vals = append(vals, rendered)
	}
	g.writeLine(fmt.Sprintf("return %s", strings.Join(vals, ", ")))
}

func (g *Generator) generateExit(stmt *parser.ExitStatement) {
	// EXIT FOR, EXIT WHILE, EXIT DO all become break
	// EXIT SUB, EXIT FUNCTION become return
	switch strings.ToUpper(stmt.ExitType) {
	case "FOR", "WHILE", "DO":
		// A bare `break` inside a Go switch breaks the SWITCH, not the loop.
		// SELECT CASE compiles to a switch, so when the EXIT sits inside one
		// we have to name the loop we mean. enclosingLoopLabel gives us the
		// label the loop was emitted with, or "" when a plain break is right.
		if stmt.Label != "" {
			g.writeLine("break " + g.labelName(stmt.Label))
			return
		}
		if label := g.enclosingLoopLabel(); label != "" {
			g.writeLine("break " + label)
			return
		}
		g.writeLine("break")
	case "SUB", "FUNCTION":
		if g.trap != nil && g.trap.inHandler {
			g.writeLine("return -2") // leave the routine, from inside its error handler
			return
		}
		g.writeLine("return")
	}
}

// generateContinue emits Go's `continue`.
//
// Unlike `break`, Go's `continue` only ever binds to a for loop -- switches
// and selects are invisible to it -- so this never needs a label.
func (g *Generator) generateContinue(stmt *parser.ContinueStatement) {
	if stmt.Label != "" {
		g.writeLine("continue " + g.labelName(stmt.Label))
		return
	}
	g.writeLine("continue")
}

// --- loop bookkeeping -------------------------------------------------
//
// Two things need to know how loops nest:
//
//   * EXIT inside a SELECT CASE has to say WHICH loop it is leaving, because
//     Go's bare `break` would only leave the switch. That means the loop must
//     have been emitted with a label -- and we have to know that before we
//     write the `for` line, so loopNeedsLabel scans the body first.
//   * A post-test DO loop is emitted differently when it contains a CONTINUE
//     (see generateDoLoop).

// pushLoop starts a loop context. Passing a non-empty label records that the
// loop was emitted with that label, so EXIT can refer to it.
func (g *Generator) pushLoop(label string) {
	g.loopLabels = append(g.loopLabels, label)
	g.switchDepths = append(g.switchDepths, g.switchDepth)
	g.switchDepth = 0
}

func (g *Generator) popLoop() {
	g.loopLabels = g.loopLabels[:len(g.loopLabels)-1]
	g.switchDepth = g.switchDepths[len(g.switchDepths)-1]
	g.switchDepths = g.switchDepths[:len(g.switchDepths)-1]
}

// enclosingLoopLabel returns the label of the innermost loop when a plain
// `break` would be captured by a switch, and "" when a plain break is fine.
func (g *Generator) enclosingLoopLabel() string {
	if g.switchDepth == 0 || len(g.loopLabels) == 0 {
		return ""
	}
	return g.loopLabels[len(g.loopLabels)-1]
}

// nextLoopLabel hands out a fresh, collision-proof loop label.
func (g *Generator) nextLoopLabel() string {
	g.loopSeq++
	return fmt.Sprintf("dbLoop%d", g.loopSeq)
}

// beginLoop decides whether this loop needs a label, writes the label line if
// so, and pushes the loop context. The caller must call g.popLoop() at the end.
func (g *Generator) beginLoop(loop parser.Statement, body *parser.BlockStatement) {
	label := ""
	if name := g.loopUserLabel[loop]; name != "" {
		// The program named this loop itself (for EXIT FOR name).
		label = g.labelName(name)
		g.writeLine(label + ":")
	} else if loopNeedsLabel(body, 0) {
		label = g.nextLoopLabel()
		// A Go label goes on its own line immediately before the statement.
		g.writeLine(label + ":")
	}
	g.pushLoop(label)
}

// loopNeedsLabel reports whether a loop body contains an EXIT FOR/WHILE/DO
// that sits inside a SELECT CASE, which is the only situation where a bare
// Go `break` would go to the wrong place.
//
// switchDepth counts the SELECT CASE statements we have descended into. We
// deliberately do NOT descend into nested loops: a break or continue inside
// one of those belongs to it, not to us.
func loopNeedsLabel(node parser.Node, switchDepth int) bool {
	switch n := node.(type) {
	case nil:
		return false

	case *parser.BlockStatement:
		if n == nil {
			return false
		}
		for _, st := range n.Statements {
			if loopNeedsLabel(st, switchDepth) {
				return true
			}
		}

	case *parser.ExitStatement:
		switch strings.ToUpper(n.ExitType) {
		case "FOR", "WHILE", "DO":
			// An EXIT that names its loop brings its own label.
			return switchDepth > 0 && n.Label == ""
		}

	case *parser.IfStatement:
		if loopNeedsLabel(n.Consequence, switchDepth) {
			return true
		}
		for _, elif := range n.ElseIfs {
			if loopNeedsLabel(elif.Consequence, switchDepth) {
				return true
			}
		}
		if loopNeedsLabel(n.Alternative, switchDepth) {
			return true
		}

	case *parser.SelectStatement:
		for _, c := range n.Cases {
			if loopNeedsLabel(c.Body, switchDepth+1) {
				return true
			}
		}
		if loopNeedsLabel(n.Default, switchDepth+1) {
			return true
		}

	case *parser.WithStatement:
		return loopNeedsLabel(n.Body, switchDepth)

	case *parser.ChanSelectStatement:
		// A Go select swallows `break` just as a switch does.
		for _, c := range n.Cases {
			if loopNeedsLabel(c.Body, switchDepth+1) {
				return true
			}
		}
		return loopNeedsLabel(n.Default, switchDepth+1)

	case *parser.TypeSwitchStatement:
		for _, c := range n.Cases {
			if loopNeedsLabel(c.Body, switchDepth+1) {
				return true
			}
		}
		return loopNeedsLabel(n.Default, switchDepth+1)

		// ForStatement, ForEachStatement, WhileStatement and DoLoopStatement
		// are intentionally absent: they capture break and continue themselves.
	}
	return false
}

// bodyHasContinue reports whether a loop body contains a CONTINUE belonging
// to this loop (so, again, not descending into nested loops). Switches are
// transparent to `continue`, so unlike loopNeedsLabel we descend into them
// without counting.
func bodyHasContinue(node parser.Node) bool {
	switch n := node.(type) {
	case nil:
		return false

	case *parser.BlockStatement:
		if n == nil {
			return false
		}
		for _, st := range n.Statements {
			if bodyHasContinue(st) {
				return true
			}
		}

	case *parser.ContinueStatement:
		return true

	case *parser.IfStatement:
		if bodyHasContinue(n.Consequence) {
			return true
		}
		for _, elif := range n.ElseIfs {
			if bodyHasContinue(elif.Consequence) {
				return true
			}
		}
		return bodyHasContinue(n.Alternative)

	case *parser.SelectStatement:
		for _, c := range n.Cases {
			if bodyHasContinue(c.Body) {
				return true
			}
		}
		return bodyHasContinue(n.Default)

	case *parser.WithStatement:
		return bodyHasContinue(n.Body)

	case *parser.ChanSelectStatement:
		for _, c := range n.Cases {
			if bodyHasContinue(c.Body) {
				return true
			}
		}
		return bodyHasContinue(n.Default)

	case *parser.TypeSwitchStatement:
		for _, c := range n.Cases {
			if bodyHasContinue(c.Body) {
				return true
			}
		}
		return bodyHasContinue(n.Default)
	}
	return false
}

func (g *Generator) generateGoto(stmt *parser.GotoStatement) {
	// A GOTO out of an error handler ends the handler, as RESUME label does.
	if g.trap != nil && g.trap.inHandler && !g.trap.regionLabels[strings.ToUpper(stmt.Label)] {
		g.writeLine(fmt.Sprintf("return dbResume(%d)", g.trap.targetIndex(stmt.Label)))
		return
	}
	g.writeLine(fmt.Sprintf("goto %s", g.labelName(stmt.Label)))
}

func (g *Generator) generateLabel(stmt *parser.LabelStatement) {
	// Go refuses a label that nothing jumps to, so a label that is only a
	// GOSUB entry point, a RESTORE marker or simply unused is left out.
	if g.loopLabelNames[strings.ToUpper(stmt.Name)] {
		return // written with the loop it names (see beginLoop)
	}
	numbered := g.trap != nil && stmt.Name != "" && stmt.Name[0] >= '0' && stmt.Name[0] <= '9' && len(stmt.Name) < 10
	if g.usedLabels != nil && !g.usedLabels[strings.ToUpper(stmt.Name)] {
		if numbered {
			g.writeLine("dbLine = " + lineNumberLiteral(stmt.Name))
		}
		return
	}
	// Labels need to be at column 0 in Go. The empty statement after the
	// colon lets a label stand at the very end of a routine.
	g.output.WriteString(g.labelName(stmt.Name) + ":\n")
	g.writeLine(";")
	if numbered {
		// ERL reports the last numbered line a trapping routine passed.
		g.writeLine("dbLine = " + lineNumberLiteral(stmt.Name))
	}
}

func (g *Generator) generateSpawn(stmt *parser.SpawnStatement) {
	g.writeLine(fmt.Sprintf("go %s", g.exprToGo(stmt.Call)))
}

func (g *Generator) generateDefer(stmt *parser.DeferStatement) {
	g.writeLine(fmt.Sprintf("defer %s", g.exprToGo(stmt.Call)))
}

// functionLiteralToGo emits a Go func literal for an anonymous FUNCTION/SUB.
// The body is generated into a swapped output buffer so it can be embedded
// inline as part of the surrounding expression's string.
func (g *Generator) functionLiteralToGo(lit *parser.FunctionLiteral) string {
	// Header: parameters
	paramStr := g.generateParams(lit.Params)

	// Header: return type(s)
	var returnStr string
	if !lit.IsSub && len(lit.ReturnTypes) > 0 {
		returnStr = " " + g.namedResults(lit.ReturnTypes)
	}

	// Body: swap output buffer and scope, generate, capture, restore.
	// A lambda is a routine of its own: its returns, its loops, its labels
	// and its ONERR handler are not those of the routine it is written in.
	savedOutput := g.output
	savedScope, savedReturns, savedOnErr := g.currentScope, g.currentReturns, g.currentOnErr
	savedLabels, savedDepth, savedDepths := g.loopLabels, g.switchDepth, g.switchDepths
	g.output = strings.Builder{}
	g.currentScope = analyzer.NewScope("__lambda__", g.currentScope)
	g.funcRoots[g.currentScope] = true
	g.currentOnErr = nil
	g.loopLabels, g.switchDepth, g.switchDepths = nil, 0, nil
	g.currentReturns = nil
	if !lit.IsSub {
		for _, rt := range lit.ReturnTypes {
			g.currentReturns = append(g.currentReturns, g.typeFromTypeSpec(rt))
		}
	}
	g.defineParams(lit.Params)
	g.indent++
	g.generateRoutineBody(lit.Body)
	if !lit.IsSub {
		g.closeFunctionBody(lit.ReturnTypes, lit.Body)
	}
	g.indent--
	body := g.output.String()
	g.output = savedOutput
	g.currentScope, g.currentReturns, g.currentOnErr = savedScope, savedReturns, savedOnErr
	g.loopLabels, g.switchDepth, g.switchDepths = savedLabels, savedDepth, savedDepths

	closingIndent := strings.Repeat("\t", g.indent)
	return fmt.Sprintf("func(%s)%s {\n%s%s}", paramStr, returnStr, body, closingIndent)
}

func (g *Generator) generateSend(stmt *parser.SendStatement) {
	g.writeLine(fmt.Sprintf("%s <- %s", g.exprToGo(stmt.Channel), g.exprToGo(stmt.Value)))
}

func (g *Generator) generateReceive(stmt *parser.ReceiveStatement) {
	ch := g.exprToGo(stmt.Channel)
	switch {
	case stmt.Variable == nil:
		g.writeLine("<-" + ch)
	case stmt.OkVar != nil:
		g.writeLine(fmt.Sprintf("%s, %s = <-%s", g.exprToGo(stmt.Variable), g.exprToGo(stmt.OkVar), ch))
	default:
		g.writeLine(fmt.Sprintf("%s = <-%s", g.exprToGo(stmt.Variable), ch))
	}
}

func (g *Generator) exprToGo(expr parser.Expression) string {
	if expr == nil {
		return ""
	}

	switch e := expr.(type) {
	case *parser.Identifier:
		// RND, TIMER, DATE$: a built-in that takes nothing, written without
		// brackets, is still a call.
		if g.info != nil && g.info.BuiltinValues[e] && !g.userTopLevel[strings.ToUpper(e.Value)] {
			if _, isRuntime := runtimeFuncDefs[e.Value]; isRuntime {
				g.useRuntime(e.Value)
				return e.Value + "()"
			}
		}
		name := g.toGoIdent(e.Value)
		if g.currentScope != nil {
			if sym := g.currentScope.Resolve(e.Value); sym != nil {
				// A BYREF parameter is a pointer underneath; using it means
				// using what it points at.
				if sym.IsByRef {
					return "(*" + name + ")"
				}
				// A FUNCTION's own name, standing for its result.
				if sym.GoName != "" {
					return sym.GoName
				}
			}
		}
		return name
	case *parser.ConvertExpression:
		goType := g.typeSpecToGo(e.Type)
		if e.Type != nil && (e.Type.IsPointer || e.Type.IsFunc || e.Type.IsChannel) {
			goType = "(" + goType + ")" // (*T)(p), not *T(p)
		}
		return fmt.Sprintf("%s(%s)", goType, g.exprToGo(e.Value))
	case *parser.CompositeLiteral:
		return g.compositeLiteralToGo(e)
	case *parser.IntegerLiteral:
		if lit := e.Token.Literal; len(lit) > 2 && lit[0] == '0' && (lit[1] == 'x' || lit[1] == 'b' || lit[1] == 'o') {
			return lit // keep hex, binary and octal as they were written
		}
		return fmt.Sprintf("%d", e.Value)
	case *parser.FloatLiteral:
		// Always with a decimal point (or exponent): written as a bare 7,
		// Go would take 7.0 for a whole number and 7.0 / 2 would be 3.
		lit := strconv.FormatFloat(e.Value, 'g', -1, 64)
		if !strings.ContainsAny(lit, ".eEIN") {
			lit += ".0"
		}
		return lit
	case *parser.StringLiteral:
		return fmt.Sprintf("%q", e.Value)
	case *parser.ByteStringLiteral:
		return fmt.Sprintf("[]byte(%q)", e.Value)
	case *parser.BooleanLiteral:
		if e.Value {
			return "true"
		}
		return "false"
	case *parser.NilLiteral:
		return "nil"
	case *parser.JSONLiteral:
		return g.jsonLiteralToGo(e)
	case *parser.ArrayLiteral:
		return g.arrayLiteralToGo(e)
	case *parser.StructLiteral:
		return g.structLiteralToGo(e)
	case *parser.FunctionLiteral:
		return g.functionLiteralToGo(e)
	case *parser.SliceLiteral:
		return g.sliceLiteralToGo(e)
	case *parser.PrefixExpression:
		return g.prefixExprToGo(e)
	case *parser.InfixExpression:
		return g.infixExprToGo(e)
	case *parser.CallExpression:
		return g.callExprToGo(e)
	case *parser.IndexExpression:
		if e.IsSlice {
			// Slice operation: [start:end], [start:], [:end], [:]
			start := ""
			end := ""
			if e.Index != nil {
				start = g.exprToGo(e.Index)
			}
			if e.End != nil {
				end = g.exprToGo(e.End)
			}
			if e.Max != nil {
				return fmt.Sprintf("%s[%s:%s:%s]", g.exprToGo(e.Left), start, end, g.exprToGo(e.Max))
			}
			return fmt.Sprintf("%s[%s:%s]", g.exprToGo(e.Left), start, end)
		}
		return fmt.Sprintf("%s[%s]", g.exprToGo(e.Left), g.indexToGo(g.typeOf(e.Left), e.Index))
	case *parser.MemberExpression:
		return g.memberExprToGo(e)
	case *parser.AddressOfExpression:
		return fmt.Sprintf("&%s", g.exprToGo(e.Value))
	case *parser.DereferenceExpression:
		// Wrap in parentheses to ensure correct precedence with member access
		// e.g., (*ptr).field instead of *ptr.field
		return fmt.Sprintf("(*%s)", g.exprToGo(e.Value))
	case *parser.MakeChanExpression:
		// MAKE_CHAN(INTEGER, 4) and MAKE_CHAN(CHAN OF INTEGER, 4) both make
		// a channel of INTEGER.
		elem := e.ChannelType
		if elem != nil && elem.IsChannel && elem.ElementType != nil {
			elem = elem.ElementType
		}
		chanType := g.typeSpecToGo(elem)
		if e.Size != nil {
			return fmt.Sprintf("make(chan %s, %s)", chanType, g.exprToGo(e.Size))
		}
		return fmt.Sprintf("make(chan %s)", chanType)
	case *parser.ReceiveExpression:
		return fmt.Sprintf("<-%s", g.exprToGo(e.Channel))
	case *parser.SpreadExpression:
		return g.exprToGo(e.Value) + "..."
	case *parser.TypeAssertionExpression:
		targetType := g.typeSpecToGo(e.TargetType)
		return fmt.Sprintf("%s.(%s)", g.exprToGo(e.Value), targetType)
	default:
		return "/* unknown expression */"
	}
}

// literalKeyOrder returns the keys of a literal in the order they were
// written. Older trees (or any built without the parser filling Order in)
// fall back to alphabetical order, which is at least stable -- what must
// never happen is ranging the map directly, because Go randomises that and
// the generated code would change on every build.
func literalKeyOrder(order []string, m map[string]parser.Expression) []string {
	if len(order) == len(m) {
		return order
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (g *Generator) jsonLiteralToGo(lit *parser.JSONLiteral) string {
	if len(lit.Pairs) == 0 {
		return "map[string]interface{}{}"
	}

	var pairs []string
	for _, k := range literalKeyOrder(lit.Order, lit.Pairs) {
		pairs = append(pairs, fmt.Sprintf("%q: %s", k, g.exprToGo(lit.Pairs[k])))
	}
	return fmt.Sprintf("map[string]interface{}{%s}", strings.Join(pairs, ", "))
}

func (g *Generator) arrayLiteralToGo(lit *parser.ArrayLiteral) string {
	if len(lit.Elements) == 0 {
		return "[]interface{}{}"
	}

	// Infer the element type from the first element
	elemType := g.inferElementType(lit.Elements[0])

	var elems []string
	for _, e := range lit.Elements {
		elems = append(elems, g.exprToGo(e))
	}
	return fmt.Sprintf("[]%s{%s}", elemType, strings.Join(elems, ", "))
}

// inferElementType determines the Go type from an expression
func (g *Generator) inferElementType(expr parser.Expression) string {
	switch e := expr.(type) {
	case *parser.StringLiteral:
		return "string"
	case *parser.IntegerLiteral:
		return "int"
	case *parser.FloatLiteral:
		return "float64"
	case *parser.BooleanLiteral:
		return "bool"
	case *parser.StructLiteral:
		return e.TypeName
	case *parser.SliceLiteral:
		return "[]" + e.ElementType
	case *parser.Identifier:
		// Try to look up the type in the symbol table
		if g.symbols != nil {
			if sym := g.symbols.Resolve(e.Value); sym != nil && sym.Type != nil {
				return sym.Type.GoType()
			}
		}
		return "interface{}"
	default:
		return "interface{}"
	}
}

func (g *Generator) structLiteralToGo(lit *parser.StructLiteral) string {
	typeName := lit.TypeName

	// Check if this is a user-defined type
	if g.types != nil {
		if t := g.types.Lookup(typeName); t != nil {
			typeName = t.Name
		}
	}

	if len(lit.Elements) > 0 {
		elems := make([]string, 0, len(lit.Elements))
		for _, e := range lit.Elements {
			elems = append(elems, g.exprToGo(e))
		}
		return fmt.Sprintf("%s{%s}", safeGoName(typeName), strings.Join(elems, ", "))
	}

	if len(lit.Fields) == 0 {
		return typeName + "{}"
	}

	var pairs []string
	for _, k := range literalKeyOrder(lit.Order, lit.Fields) {
		// Convert field name to Go identifier (capitalize first letter)
		goFieldName := g.toGoIdent(k)
		pairs = append(pairs, fmt.Sprintf("%s: %s", goFieldName, g.exprToGo(lit.Fields[k])))
	}
	return fmt.Sprintf("%s{%s}", typeName, strings.Join(pairs, ", "))
}

func (g *Generator) sliceLiteralToGo(lit *parser.SliceLiteral) string {
	elementType := g.mapTypeToGo(lit.ElementType)
	if lit.ElemSpec != nil {
		// []POINTER TO Node{...}, [][]INTEGER{...}: more than a name.
		elementType = g.typeSpecToGo(lit.ElemSpec)
	}

	if len(lit.Elements) == 0 {
		return "[]" + elementType + "{}"
	}

	var elements []string
	for _, e := range lit.Elements {
		elements = append(elements, g.exprToGo(e))
	}
	return fmt.Sprintf("[]%s{%s}", elementType, strings.Join(elements, ", "))
}

// mapTypeToGo converts a DBasic type name to Go type
func (g *Generator) mapTypeToGo(typeName string) string {
	// Check if this is a user-defined type
	if g.types != nil {
		if t := g.types.Lookup(typeName); t != nil {
			return t.Name
		}
	}

	// Map primitive types
	switch strings.ToUpper(typeName) {
	case "INTEGER":
		return "int"
	case "LONG":
		return "int64"
	case "SINGLE":
		return "float32"
	case "DOUBLE":
		return "float64"
	case "STRING":
		return "string"
	case "BOOLEAN":
		return "bool"
	case "JSON":
		return "map[string]interface{}"
	case "BYTES", "BSTRING":
		return "[]byte"
	case "ANY":
		return "interface{}"
	case "ERROR":
		return "error"
	default:
		// Go's own number types: BYTE, RUNE, INT64, UINT16 ...
		if t := analyzer.TypeFromName(typeName); t != nil {
			if goName := analyzer.NumGoName(t); goName != "" {
				return goName
			}
		}
		return typeName
	}
}

func (g *Generator) prefixExprToGo(expr *parser.PrefixExpression) string {
	switch expr.Operator {
	case "NOT":
		return fmt.Sprintf("!(%s)", g.condToGo(expr.Right))
	case "-", "+":
		// -(-x) must not come out as --x, which Go reads as a decrement.
		inner := g.exprToGo(expr.Right)
		if strings.HasPrefix(inner, "-") || strings.HasPrefix(inner, "+") {
			inner = "(" + inner + ")"
		}
		return expr.Operator + inner
	default:
		return fmt.Sprintf("%s%s", expr.Operator, g.exprToGo(expr.Right))
	}
}

// isProvablyNumeric returns true only when codegen can prove an
// expression is a number — used to decide whether AND/OR/XOR/NOT need
// the (x != 0) truthiness wrap. Anything we cannot positively identify
// as numeric (function calls, struct field access, external types) is
// left alone so Go's normal bool semantics still apply.
func (g *Generator) isProvablyNumeric(expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.IntegerLiteral, *parser.FloatLiteral:
		return true
	case *parser.PrefixExpression:
		return e.Operator == "-"
	case *parser.InfixExpression:
		switch e.Operator {
		case "+", "-", "*", "/", "\\", "^", "MOD":
			return true
		}
	case *parser.Identifier:
		if g.currentScope != nil {
			if sym := g.currentScope.Resolve(e.Value); sym != nil && sym.Type != nil {
				return sym.Type.IsNumeric()
			}
		}
	}
	return false
}

// toBoolGo wraps an operand as (x != 0) when we can prove it's numeric
// (so AND/OR/XOR/NOT can apply Go's `&&` / `||` / `!`). Anything we
// can't prove is numeric is passed through unchanged — preserving the
// old strict-boolean behavior for bool-returning calls / struct fields.
func (g *Generator) toBoolGo(expr parser.Expression, rendered string) string {
	if t := g.typeOf(expr); t != nil {
		if t.IsNumeric() {
			return fmt.Sprintf("(%s != 0)", rendered)
		}
		if t.Kind == analyzer.TypeBoolean {
			return rendered
		}
	}
	if g.isProvablyNumeric(expr) {
		return fmt.Sprintf("(%s != 0)", rendered)
	}
	return rendered
}

func (g *Generator) infixExprToGo(expr *parser.InfixExpression) string {
	left := g.exprToGo(expr.Left)
	right := g.exprToGo(expr.Right)

	switch expr.Operator {
	case "AND":
		return fmt.Sprintf("(%s && %s)", g.toBoolGo(expr.Left, left), g.toBoolGo(expr.Right, right))
	case "OR":
		return fmt.Sprintf("(%s || %s)", g.toBoolGo(expr.Left, left), g.toBoolGo(expr.Right, right))
	case "XOR":
		l := g.toBoolGo(expr.Left, left)
		r := g.toBoolGo(expr.Right, right)
		return fmt.Sprintf("((%s || %s) && !(%s && %s))", l, r, l, r)
	case "EQV":
		// True when both sides are true or both are false.
		return fmt.Sprintf("(%s == %s)", g.toBoolGo(expr.Left, left), g.toBoolGo(expr.Right, right))
	case "IMP":
		// "If the left then the right": false only for true IMP false.
		return fmt.Sprintf("(!%s || %s)", g.toBoolGo(expr.Left, left), g.toBoolGo(expr.Right, right))
	case "MOD":
		// A fractional operand is rounded to a whole number first, as in
		// classic BASIC.
		lt, rt := g.typeOf(expr.Left), g.typeOf(expr.Right)
		lf := lt != nil && lt.IsFloat() || g.isConstExpr(expr.Left) && g.isFloatConst(expr.Left)
		rf := rt != nil && rt.IsFloat() || g.isConstExpr(expr.Right) && g.isFloatConst(expr.Right)
		if lf || rf {
			if lf {
				left = g.roundTo("int", left)
			} else if lt != nil && lt.IsInteger() && !g.isConstExpr(expr.Left) && analyzer.NumGoName(lt) != "int" {
				left = "int(" + left + ")"
			}
			if rf {
				right = g.roundTo("int", right)
			} else if rt != nil && rt.IsInteger() && !g.isConstExpr(expr.Right) && analyzer.NumGoName(rt) != "int" {
				right = "int(" + right + ")"
			}
			return fmt.Sprintf("(%s %% %s)", left, right)
		}
	case "&":
		// String concatenation; a number or boolean on either side is
		// turned into text first.
		return fmt.Sprintf("(%s + %s)", g.textToGo(expr.Left, expr.Right, left), g.textToGo(expr.Right, expr.Left, right))
	case "^":
		g.needImport("math")
		return fmt.Sprintf("math.Pow(float64(%s), float64(%s))", left, right)
	case "<<", ">>":
		return fmt.Sprintf("(%s %s %s)", left, expr.Operator, right)
	case "\\":
		// Integer division. Fractional operands are rounded first, as in
		// classic BASIC, so the result is always a whole number.
		lt, rt := g.typeOf(expr.Left), g.typeOf(expr.Right)
		if lt != nil && lt.IsFloat() || g.isConstExpr(expr.Left) && g.hasFraction(expr.Left) {
			left = g.roundTo("int", left)
		}
		if rt != nil && rt.IsFloat() || g.isConstExpr(expr.Right) && g.hasFraction(expr.Right) {
			right = g.roundTo("int", right)
		}
		if lt != nil && rt != nil && lt.IsInteger() && rt.IsInteger() {
			left, right = g.convertPair(expr.Left, expr.Right, left, right)
		}
		return fmt.Sprintf("(%s / %s)", left, right)
	}

	// Arithmetic and comparison: numbers of different kinds are brought to
	// a common type first, which Go will not do by itself.
	if expr.Operator == "/" {
		left, right = g.fractionalDivision(expr, left, right)
	}
	left, right = g.convertPair(expr.Left, expr.Right, left, right)
	switch expr.Operator {
	case "=":
		return fmt.Sprintf("(%s == %s)", left, right)
	case "<>":
		return fmt.Sprintf("(%s != %s)", left, right)
	case "MOD":
		return fmt.Sprintf("(%s %% %s)", left, right)
	default:
		return fmt.Sprintf("(%s %s %s)", left, expr.Operator, right)
	}
}

func (g *Generator) callExprToGo(call *parser.CallExpression) string {
	// scores(3): brackets after a list variable pick an element.
	if call.IsIndex {
		return g.indexCallToGo(call)
	}

	// The name being called. A plain name is rendered as itself -- not
	// through exprToGo, which would treat a bracketless built-in as a call.
	ident, isName := call.Function.(*parser.Identifier)
	var funcName string
	if isName {
		funcName = g.toGoIdent(ident.Value)
	} else {
		funcName = g.exprToGo(call.Function)
	}

	// DOUBLE(n), UINT16(x): a conversion written as a call to a type name.
	if call.ConvertTo != "" && len(call.Arguments) == 1 {
		return fmt.Sprintf("%s(%s)", call.ConvertTo, g.exprToGo(call.Arguments[0]))
	}

	args := g.argsToGo(call)

	// A SUB or FUNCTION the program defines itself always wins over a
	// built-in of the same name.
	special := ""
	if isName && !g.userTopLevel[strings.ToUpper(ident.Value)] {
		special = strings.ToUpper(funcName)
		// A local variable holding a function is not a built-in either.
		if g.currentScope != nil {
			if sym := g.currentScope.Resolve(ident.Value); sym != nil && !sym.Builtin &&
				(sym.Kind == analyzer.SymVariable || sym.Kind == analyzer.SymParameter) {
				special = ""
			}
		}
	}

	// Handle builtin functions that map directly to Go
	switch special {
	case "UBOUND", "LBOUND":
		// The highest subscript -- the one the array was DIMmed with -- and
		// the lowest: 0, the OPTION BASE, or the bound written with TO.
		if len(args) == 1 || len(args) == 2 {
			return g.boundToGo(call, special == "UBOUND")
		}
	case "ERASE":
		// ERASE xs: every element back to zero (or an emptied map).
		if len(args) == 1 {
			if t := g.typeOf(call.Arguments[0]); t != nil && t.InRecord {
				return fmt.Sprintf("clear(%s[:])", args[0]) // an array held in a record
			}
			return fmt.Sprintf("clear(%s)", args[0])
		}
	case "IIF":
		if len(call.Arguments) == 3 {
			g.useRuntime("IIf")
			a, b := g.exprToGo(call.Arguments[1]), g.exprToGo(call.Arguments[2])
			a, b = g.convertPair(call.Arguments[1], call.Arguments[2], a, b)
			return fmt.Sprintf("IIf(%s, %s, %s)", g.condToGo(call.Arguments[0]), a, b)
		}
	case "MID":
		// MID$(s, start) with no length runs to the end of the string.
		if len(args) == 2 {
			g.useRuntime("Mid")
			return fmt.Sprintf("Mid(%s, %s, 1<<30)", args[0], args[1])
		}
	case "MIN", "MAX":
		// Both arguments must be the same kind of number for Go.
		if len(call.Arguments) == 2 {
			a, b := g.exprToGo(call.Arguments[0]), g.exprToGo(call.Arguments[1])
			args[0], args[1] = g.convertPair(call.Arguments[0], call.Arguments[1], a, b)
		}
	case "APPEND":
		// APPEND(slice, elem) -> append(slice, elem)
		return g.appendToGo(call)
	case "LEN":
		// LEN can work on strings, slices, maps, etc.
		if len(args) == 1 {
			return fmt.Sprintf("len(%s)", args[0])
		}
	case "CAP":
		// CAP for slice capacity
		if len(args) == 1 {
			return fmt.Sprintf("cap(%s)", args[0])
		}
	case "MAKE":
		// MAKE([]TYPE, len) or MAKE([]TYPE, len, cap)
		return fmt.Sprintf("make(%s)", strings.Join(args, ", "))
	case "COPY":
		// COPY(dst, src) -> copy(dst, src)
		return fmt.Sprintf("copy(%s)", strings.Join(args, ", "))
	case "DELETE":
		// DELETE(map, key) -> delete(map, key)
		return fmt.Sprintf("delete(%s)", strings.Join(args, ", "))
	case "CLOSE":
		// CLOSE(channel) -> close(channel)
		return fmt.Sprintf("close(%s)", strings.Join(args, ", "))
	case "CLEAR":
		// CLEAR(m) -> clear(m)
		if len(args) == 1 {
			return fmt.Sprintf("clear(%s)", args[0])
		}
	case "PRINTLN":
		// Println(a, b) -> Go's own println, which writes to standard error.
		return fmt.Sprintf("println(%s)", strings.Join(args, ", "))
	case "COMPLEX":
		if len(call.Arguments) == 2 {
			re := g.convertTo(analyzer.DoubleType, call.Arguments[0], args[0])
			im := g.convertTo(analyzer.DoubleType, call.Arguments[1], args[1])
			if t := g.typeOf(call); t == analyzer.Complex64Type {
				re, im = args[0], args[1]
			}
			return fmt.Sprintf("complex(%s, %s)", re, im)
		}
	case "REAL":
		if len(args) == 1 {
			return fmt.Sprintf("real(%s)", args[0])
		}
	case "IMAG":
		if len(args) == 1 {
			return fmt.Sprintf("imag(%s)", args[0])
		}
	case "PANIC":
		// PANIC(msg) -> panic(msg)
		return fmt.Sprintf("panic(%s)", strings.Join(args, ", "))
	case "RECOVER":
		// RECOVER() -> recover()
		return "recover()"
	case "NEW":
		// NEW(Type) -> new(Type)
		if len(call.Arguments) == 1 {
			if id, ok := call.Arguments[0].(*parser.Identifier); ok {
				return fmt.Sprintf("new(%s)", g.typeSpecToGo(&parser.TypeSpec{Token: id.Token, Name: id.Value}))
			}
		}
		return fmt.Sprintf("new(%s)", strings.Join(args, ", "))
	case "STRING":
		// STRING(bytes) or STRING(runes) -> string(...)
		return fmt.Sprintf("string(%s)", strings.Join(args, ", "))
	case "RUNE":
		// RUNE("a") is the character itself, Go's 'a'; RUNE(n) -> rune(n)
		if len(args) == 1 {
			if lit, ok := call.Arguments[0].(*parser.StringLiteral); ok && utf8.RuneCountInString(lit.Value) == 1 {
				r, _ := utf8.DecodeRuneInString(lit.Value)
				return strconv.QuoteRune(r)
			}
			return fmt.Sprintf("rune(%s)", args[0])
		}
	case "BYTE":
		// BYTE("a") -> byte('a'); BYTE(n) -> byte(n)
		if len(args) == 1 {
			if lit, ok := call.Arguments[0].(*parser.StringLiteral); ok && len(lit.Value) == 1 {
				return fmt.Sprintf("byte(%s)", strconv.QuoteRune(rune(lit.Value[0])))
			}
			return fmt.Sprintf("byte(%s)", args[0])
		}
	case "PRINTF":
		// Printf(format, args...) -> fmt.Printf(format, args...)
		g.needImport("fmt")
		return fmt.Sprintf("fmt.Printf(%s)", strings.Join(args, ", "))
	case "SPRINTF":
		// Sprintf(format, args...) -> fmt.Sprintf(format, args...)
		g.needImport("fmt")
		return fmt.Sprintf("fmt.Sprintf(%s)", strings.Join(args, ", "))
	case "NEWERROR":
		// NewError(message) -> dbasic.NewErrorAtFunc(file, line, func, message)
		g.useRuntime("NewErrorAtFunc")
		sourceFile := g.sourceFile
		if sourceFile == "" {
			sourceFile = "unknown"
		}
		funcName := g.currentFunc
		if funcName == "" {
			funcName = "main"
		}
		return fmt.Sprintf("NewErrorAtFunc(%q, %d, %q, %s)", sourceFile, call.Token.Line, funcName, strings.Join(args, ", "))
	case "ERRORF":
		// Errorf(format, args...) -> dbasic.ErrorfFunc(file, line, func, format, args...)
		g.useRuntime("ErrorfFunc")
		sourceFile := g.sourceFile
		if sourceFile == "" {
			sourceFile = "unknown"
		}
		funcName := g.currentFunc
		if funcName == "" {
			funcName = "main"
		}
		return fmt.Sprintf("ErrorfFunc(%q, %d, %q, %s)", sourceFile, call.Token.Line, funcName, strings.Join(args, ", "))
	case "WRAPERROR":
		// WrapError(err, message) -> dbasic.WrapError(err, file, line, func, message)
		g.useRuntime("WrapError")
		sourceFile := g.sourceFile
		if sourceFile == "" {
			sourceFile = "unknown"
		}
		funcName := g.currentFunc
		if funcName == "" {
			funcName = "main"
		}
		if len(args) >= 2 {
			return fmt.Sprintf("WrapError(%s, %q, %d, %q, %s)", args[0], sourceFile, call.Token.Line, funcName, strings.Join(args[1:], ", "))
		}
		return fmt.Sprintf("WrapError(%s)", strings.Join(args, ", "))
	}

	// A call to a runtime helper: make sure the helper is written out.
	if special != "" {
		if _, isRuntime := runtimeFuncDefs[funcName]; isRuntime {
			g.useRuntime(funcName)
		}
	}

	if len(call.TypeArgs) > 0 {
		typeArgs := make([]string, 0, len(call.TypeArgs))
		for _, ts := range call.TypeArgs {
			typeArgs = append(typeArgs, g.typeSpecToGo(ts))
		}
		return fmt.Sprintf("%s[%s](%s)", funcName, strings.Join(typeArgs, ", "), strings.Join(args, ", "))
	}

	return fmt.Sprintf("%s(%s)", funcName, strings.Join(args, ", "))
}

func (g *Generator) typeSpecToGo(spec *parser.TypeSpec) string {
	if spec == nil {
		return "interface{}"
	}

	// `...T`: a parameter that takes any number of arguments.
	if spec.Variadic {
		plain := *spec
		plain.Variadic = false
		return "..." + g.typeSpecToGo(&plain)
	}

	// FUNCTION(INTEGER) AS STRING  ->  func(int) string
	if spec.IsFunc {
		params := make([]string, 0, len(spec.FuncParams))
		for _, p := range spec.FuncParams {
			params = append(params, g.typeSpecToGo(p))
		}
		sig := "func(" + strings.Join(params, ", ") + ")"
		if rets := g.generateReturnTypes(spec.FuncReturns); rets != "" {
			sig += " " + rets
		}
		return sig
	}

	if spec.IsPointer {
		return "*" + g.typeSpecToGo(spec.ElementType)
	}

	// INTEGER OR ~DOUBLE  ->  int | ~float64
	if len(spec.Union) > 0 {
		alts := make([]string, 0, len(spec.Union))
		for _, alt := range spec.Union {
			alts = append(alts, g.typeSpecToGo(alt))
		}
		return strings.Join(alts, " | ")
	}
	if spec.Tilde {
		plain := *spec
		plain.Tilde = false
		return "~" + g.typeSpecToGo(&plain)
	}

	// TYPE{X AS INTEGER, Y AS STRING}  ->  struct{ X int; Y string }
	if spec.IsStruct {
		fields := make([]string, 0, len(spec.StructFields))
		for _, f := range spec.StructFields {
			field := g.toGoIdent(f.Name.Value) + " " + g.typeSpecToGo(f.Type)
			if f.Tag != "" && !strings.Contains(f.Tag, "`") {
				field += " `" + f.Tag + "`"
			}
			fields = append(fields, field)
		}
		if len(fields) == 0 {
			return "struct{}"
		}
		return "struct{ " + strings.Join(fields, "; ") + " }"
	}

	if spec.IsChannel {
		switch spec.ChanDir {
		case parser.ChanRecv:
			return "<-chan " + g.typeSpecToGo(spec.ElementType)
		case parser.ChanSend:
			return "chan<- " + g.typeSpecToGo(spec.ElementType)
		}
		return "chan " + g.typeSpecToGo(spec.ElementType)
	}

	if spec.IsMap {
		return fmt.Sprintf("map[%s]%s", g.typeSpecToGo(spec.KeyType), g.typeSpecToGo(spec.ElementType))
	}

	if spec.IsArray {
		if spec.AutoLen {
			return "[...]" + g.typeSpecToGo(spec.ElementType)
		}
		// Slice type (dynamic array)
		if spec.ArraySize == nil {
			return "[]" + g.typeSpecToGo(spec.ElementType)
		}
		// An array inside a TYPE, written with its bounds: scores(1 TO 5)
		if spec.BasicArray {
			lower := ""
			if spec.ArrayLower != nil {
				lower = g.exprToGo(spec.ArrayLower)
			}
			return fmt.Sprintf("[%s]%s", g.boundCount(spec.ArraySize, lower), g.typeSpecToGo(spec.ElementType))
		}
		// Fixed-size array
		return fmt.Sprintf("[%s]%s", g.exprToGo(spec.ArraySize), g.typeSpecToGo(spec.ElementType))
	}

	switch strings.ToUpper(spec.Name) {
	case "INTEGER":
		return "int"
	case "LONG":
		return "int64"
	case "SINGLE":
		return "float32"
	case "DOUBLE":
		return "float64"
	case "STRING":
		return "string"
	case "BOOLEAN":
		return "bool"
	case "JSON":
		return "map[string]interface{}"
	case "BYTES", "BSTRING":
		return "[]byte"
	case "ANY":
		return "interface{}"
	case "ERROR":
		return "error"
	default:
		name := ""
		switch {
		case g.typeParamNames[strings.ToUpper(spec.Name)] != "":
			// A type parameter of the generic routine being generated.
			name = g.typeParamNames[strings.ToUpper(spec.Name)]
		case g.types != nil && g.types.Lookup(spec.Name) != nil:
			// One of the program's own types.
			name = g.toGoIdent(g.types.Lookup(spec.Name).Name)
		default:
			// Go's own number types: BYTE, RUNE, INT64, UINT16 ...
			if t := analyzer.TypeFromName(spec.Name); t != nil && analyzer.NumGoName(t) != "" {
				name = analyzer.NumGoName(t)
			} else {
				// A Go type (pkg.Name), or a name we do not know; mangle Go
				// reserved words like `type`.
				name = g.toGoIdent(spec.Name)
			}
		}
		// Type arguments of a generic Go type: atomic.Pointer OF Config
		if len(spec.TypeArgs) > 0 {
			args := make([]string, 0, len(spec.TypeArgs))
			for _, ta := range spec.TypeArgs {
				args = append(args, g.typeSpecToGo(ta))
			}
			name += "[" + strings.Join(args, ", ") + "]"
		}
		return name
	}
}

// typeFromTypeSpec converts a parser.TypeSpec to an analyzer.Type
func (g *Generator) typeFromTypeSpec(spec *parser.TypeSpec) *analyzer.Type {
	if spec == nil {
		return analyzer.AnyType
	}

	if spec.IsFunc {
		var params, rets []*analyzer.Type
		for _, p := range spec.FuncParams {
			params = append(params, g.typeFromTypeSpec(p))
		}
		for _, r := range spec.FuncReturns {
			rets = append(rets, g.typeFromTypeSpec(r))
		}
		if len(rets) == 0 {
			return analyzer.NewSubType(params)
		}
		return analyzer.NewFunctionType(params, rets)
	}

	if spec.IsPointer {
		return analyzer.NewPointerType(g.typeFromTypeSpec(spec.ElementType))
	}

	if len(spec.Union) > 0 {
		return analyzer.AnyType
	}

	if spec.IsStruct {
		var fields []*analyzer.StructField
		for _, f := range spec.StructFields {
			fields = append(fields, &analyzer.StructField{Name: f.Name.Value, Type: g.typeFromTypeSpec(f.Type)})
		}
		return &analyzer.Type{Kind: analyzer.TypeStruct, Fields: fields}
	}

	if spec.IsChannel {
		return analyzer.NewChannelType(g.typeFromTypeSpec(spec.ElementType))
	}

	if spec.IsMap {
		return analyzer.NewMapType(g.typeFromTypeSpec(spec.KeyType), g.typeFromTypeSpec(spec.ElementType))
	}

	if spec.IsArray {
		elemType := g.typeFromTypeSpec(spec.ElementType)
		t := analyzer.NewSliceType(elemType)
		t.InRecord = spec.BasicArray
		return t
	}

	if spec.FixedLenValue > 0 {
		return &analyzer.Type{Kind: analyzer.TypeString, Name: "STRING", FixedLen: spec.FixedLenValue}
	}

	// DBasic's own type words first; then the program's types; then Go's
	// number types (which a program's own TYPE of the same name overrides).
	if analyzer.IsCoreTypeName(spec.Name) {
		return analyzer.TypeFromName(spec.Name)
	}
	if g.types != nil {
		if t := g.types.Lookup(spec.Name); t != nil {
			return t
		}
	}
	if t := analyzer.TypeFromName(spec.Name); t != nil {
		return t
	}

	return analyzer.AnyType
}

// isExprJSONType checks if an expression resolves to a JSON type
func (g *Generator) isExprJSONType(expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.Identifier:
		sym := g.currentScope.Resolve(e.Value)
		if sym != nil && sym.Type != nil {
			return sym.Type.Kind == analyzer.TypeJSON
		}
	case *parser.MemberExpression:
		// If we're accessing a member of something, check the object
		return g.isExprJSONType(e.Object)
	case *parser.IndexExpression:
		return g.isExprJSONType(e.Left)
	case *parser.JSONLiteral:
		return true
	}
	return false
}

// memberExprToGo generates Go code for a member expression, handling JSON specially
func (g *Generator) memberExprToGo(expr *parser.MemberExpression) string {
	// Account.Deposit: the method as a function. Go wants a method with a
	// pointer receiver named through the pointer type.
	if expr.MethodExpr {
		if id, ok := expr.Object.(*parser.Identifier); ok {
			typeName := g.typeSpecToGo(&parser.TypeSpec{Token: id.Token, Name: id.Value})
			if expr.PtrRecv {
				typeName = "(*" + typeName + ")"
			}
			return typeName + "." + g.toGoIdent(expr.Member.Value)
		}
	}
	if g.isExprJSONType(expr.Object) {
		// JSON access uses map bracket notation
		return fmt.Sprintf("%s[%q]", g.exprToGo(expr.Object), expr.Member.Value)
	}
	// Regular struct/package access uses dot notation
	return fmt.Sprintf("%s.%s", g.exprToGo(expr.Object), g.toGoIdent(expr.Member.Value))
}

func (g *Generator) toGoIdent(name string) string {
	// Handle reserved words and capitalization
	// For now, just use the name as-is but capitalize first letter
	// for exported functions
	if len(name) == 0 {
		return name
	}

	// STATIC variables defined in the current sub get rewritten to their
	// hoisted package-level names.
	if g.currentFunc != "" {
		if subStatics, ok := g.statics[g.currentFunc]; ok {
			if uniq, ok := subStatics[name]; ok {
				return uniq
			}
		}
	}

	// Check for Go reserved words
	reserved := map[string]string{
		"break":       "break_",
		"case":        "case_",
		"chan":        "chan_",
		"const":       "const_",
		"continue":    "continue_",
		"default":     "default_",
		"defer":       "defer_",
		"else":        "else_",
		"fallthrough": "fallthrough_",
		"for":         "for_",
		"func":        "func_",
		"go":          "go_",
		"goto":        "goto_",
		"if":          "if_",
		"import":      "import_",
		"interface":   "interface_",
		"map":         "map_",
		"package":     "package_",
		"range":       "range_",
		"return":      "return_",
		"select":      "select_",
		"struct":      "struct_",
		"switch":      "switch_",
		"type":        "type_",
		"var":         "var_",
	}

	// Case-SENSITIVE check: Go keywords are all lowercase, so only an
	// identifier written exactly as a keyword (e.g. a DBasic var named
	// `select`) needs the `_` suffix. A capitalized member that merely
	// shares a keyword's spelling — like the foreign Go methods .Select(),
	// .Type(), .Map(), .Range() — is exported and must be emitted verbatim.
	// (Lowercasing first wrongly mangled those into .select_, .type_, etc.)
	if replacement, ok := reserved[name]; ok {
		return replacement
	}

	// A classic type suffix is part of the BASIC name but cannot be part of
	// a Go one: name$ becomes name_s, count% count_i, and so on.
	switch name[len(name)-1] {
	case '$', '%', '#', '!', '&':
		name = staticSafeName(name)
	}

	return safeGoName(name)
}

// safeGoName makes sure a name written into the generated Go is only ever a
// name: letters, digits, underscores, and the dots of a qualified one
// (pkg.Type). Every name the generator emits passes through here, so no
// piece of source text -- however it got past the parser -- can smuggle
// punctuation, and with it code, into the Go that is then compiled.
func safeGoName(name string) string {
	clean := true
	for _, r := range name {
		if !(r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r)) {
			clean = false
			break
		}
	}
	if clean {
		return name
	}
	return strings.Map(func(r rune) rune {
		if r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '_'
	}, name)
}

func (g *Generator) writeLine(s string) {
	for i := 0; i < g.indent; i++ {
		g.output.WriteString("\t")
	}
	g.output.WriteString(s)
	g.output.WriteString("\n")
}

// writeLineWithSource writes a line with optional source location comment
func (g *Generator) writeLineWithSource(s string, line int) {
	if g.debugMode && line > 0 {
		for i := 0; i < g.indent; i++ {
			g.output.WriteString("\t")
		}
		g.output.WriteString(s)
		g.output.WriteString(fmt.Sprintf(" // line %d", line))
		g.output.WriteString("\n")
	} else {
		g.writeLine(s)
	}
}

// emitLineDirective writes a //line directive at column 0 so the Go compiler
// reports errors and panics against the original .dbas source, not the
// generated main.go. Must start at column 0 to be honored by Go.
func (g *Generator) emitLineDirective(line int) {
	if g.sourceFile == "" || line <= 0 {
		return
	}
	g.output.WriteString(fmt.Sprintf("//line %s:%d\n", g.sourceFile, line))
}

// writeComment writes a comment line
func (g *Generator) writeComment(s string) {
	for i := 0; i < g.indent; i++ {
		g.output.WriteString("\t")
	}
	g.output.WriteString("// ")
	g.output.WriteString(s)
	g.output.WriteString("\n")
}
