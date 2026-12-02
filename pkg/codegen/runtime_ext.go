package codegen

// Runtime helpers for the classic-BASIC statements. Like the rest of the
// runtime they are written into a program only when it uses them.
//
// Names that start with "db" are the generator's own; the others are
// built-in functions a program calls by name.

func init() {
	for name, def := range extRuntimeFuncDefs {
		runtimeFuncDefs[name] = def
	}
	for name, imports := range extRuntimeFuncImports {
		runtimeFuncImports[name] = imports
	}
	for name, deps := range extRuntimeFuncDeps {
		runtimeFuncDeps[name] = deps
	}
	for name, def := range classicRuntimeFuncDefs {
		runtimeFuncDefs[name] = def
	}
	for name, imports := range classicRuntimeFuncImports {
		runtimeFuncImports[name] = imports
	}
	for name, deps := range classicRuntimeFuncDeps {
		runtimeFuncDeps[name] = deps
	}
}

var extRuntimeFuncImports = map[string][]string{
	"dbShell":     {"os/exec", "runtime"},
	"Str":         {"fmt", "math", "strconv"},
	"Int":         {"reflect", "math"},
	"Abs":         {},
	"Min":         {},
	"Max":         {},
	"dbPrint":     {"io", "os", "strings", "sync", "unicode/utf8"},
	"dbCursor":    {},
	"dbUsing":     {"fmt", "math", "strconv", "strings"},
	"dbWrite":     {"fmt", "io", "strconv", "strings"},
	"dbInput":     {"fmt", "strconv", "strings"},
	"dbFileInput": {},
	"dbOpen":      {"bufio", "fmt", "io", "os", "sort", "strings"},
	"dbErr":       {"errors", "io/fs"},
	"dbRead":      {"fmt", "strconv"},
	"EOF":         {},
	"FreeFile":    {},
	"Cls":         {"fmt"},
	"Beep":        {"fmt"},
	"Locate":      {"fmt"},
	"Color":       {"fmt"},
	"Time":        {"time"},
	"StringOf":    {"strings"},
	"InstrFrom":   {"strings"},
	"CInt":        {"math"},
	"CLng":        {},
	"CSng":        {},
	"CDbl":        {},
	"CStr":        {},
	"CBool":       {},
	"IIf":         {},
	"Tab":         {"strings"},
	"Spc":         {"strings"},
}

var extRuntimeFuncDeps = map[string][]string{
	"Shell":       {"dbShell"},
	"ShellStart":  {"dbShell"},
	"dbPrint":     {"Str", "dbCursor"},
	"dbOpen":      {"dbErr"},
	"Cls":         {"dbCursor"},
	"Locate":      {"dbCursor"},
	"dbUsing":     {"Str"},
	"dbWrite":     {"Str"},
	"dbInput":     {"LineInput"},
	"dbFileInput": {"dbInput", "dbOpen"},
	"dbRead":      {"dbInput", "dbErr"},
	"EOF":         {"dbOpen"},
	"FreeFile":    {"dbOpen"},
	"CInt":        {"Dbl"},
	"CLng":        {"CInt"},
	"CSng":        {"Sng"},
	"CDbl":        {"Dbl"},
	"CStr":        {"Str"},
	"CBool":       {"Bool"},
	"StringOf":    {"Str"},
}

var extRuntimeFuncDefs = map[string]string{
	"dbShell": `// dbShellCommand prepares a command line for the system's own shell:
// cmd.exe on Windows, sh everywhere else.
func dbShellCommand(command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.Command("cmd", "/C", command)
	}
	return exec.Command("/bin/sh", "-c", command)
}`,

	"Str": `// Str turns any value into text. Numbers come out the way BASIC prints
// them: 1000000, not 1e+06.
func Str(val interface{}) string {
	switch v := val.(type) {
	case string:
		return v
	case float64:
		return dbFloatStr(v, 64)
	case float32:
		return dbFloatStr(float64(v), 32)
	}
	return fmt.Sprint(val)
}

func dbFloatStr(f float64, bits int) string {
	a := math.Abs(f)
	if math.IsInf(f, 0) || math.IsNaN(f) || (a != 0 && (a < 1e-5 || a >= 1e15)) {
		return strconv.FormatFloat(f, 'g', -1, bits)
	}
	return strconv.FormatFloat(f, 'f', -1, bits)
}`,

	"Abs": `// Abs returns the absolute value, as the same kind of number it was given
func Abs[T ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~float32 | ~float64](val T) T {
	if val < 0 {
		return -val
	}
	return val
}`,
	"Max": `// Max returns the larger of two numbers
func Max[T ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64](a, b T) T {
	if a > b {
		return a
	}
	return b
}`,
	"Min": `// Min returns the smaller of two numbers
func Min[T ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64](a, b T) T {
	if a < b {
		return a
	}
	return b
}`,

	"dbPrint": `// dbPrint is PRINT. It writes its items one after another with nothing
// between them, keeping count of the column so that a comma can move on to
// the next 14-character print zone and TAB(n) can reach column n.
type (
	dbZone    struct{} // a comma in a PRINT statement
	dbNewline struct{} // the end of a PRINT with no trailing separator
	dbTab     int      // TAB(n)
	dbSpc     int      // SPC(n)
)

var dbPrintMu sync.Mutex

func dbPrint(w io.Writer, items ...interface{}) {
	dbPrintMu.Lock()
	defer dbPrintMu.Unlock()

	col := 0
	if w == io.Writer(os.Stdout) {
		col = dbPrintCol
	}
	var sb strings.Builder
	emit := func(s string) {
		sb.WriteString(s)
		if i := strings.LastIndexByte(s, '\n'); i >= 0 {
			col = utf8.RuneCountInString(s[i+1:])
		} else {
			col += utf8.RuneCountInString(s)
		}
	}
	for _, item := range items {
		switch v := item.(type) {
		case dbZone:
			emit(strings.Repeat(" ", 14-col%14))
		case dbTab:
			if n := int(v) - 1 - col; n > 0 {
				emit(strings.Repeat(" ", n))
			}
		case dbSpc:
			if v > 0 {
				emit(strings.Repeat(" ", int(v)))
			}
		case dbNewline:
			emit("\n")
		default:
			emit(Str(item))
		}
	}
	io.WriteString(w, sb.String())
	if w == io.Writer(os.Stdout) {
		dbPrintCol = col
		dbPrintRow += strings.Count(sb.String(), "\n")
	}
}`,

	"dbCursor": `// Where PRINT has left the screen cursor: the column, counting from 0, and
// the row, counting from 1. LOCATE and CLS move it; POS and CSRLIN report it.
var (
	dbPrintCol   int
	dbPrintRow   = 1
	dbScreenRows = 25 // WIDTH , rows changes it; CSRLIN never reports more
)`,

	"Tab": `// Tab, outside a PRINT statement, is simply that many spaces
func Tab(n int) string {
	if n < 1 {
		return ""
	}
	return strings.Repeat(" ", n-1)
}`,
	"Spc": `// Spc returns n spaces
func Spc(n int) string {
	if n < 1 {
		return ""
	}
	return strings.Repeat(" ", n)
}`,

	"dbUsing": `// dbUsing is the formatting half of PRINT USING. The pattern is copied
// out with each field in it filled from the next value:
//
//	###.##   a number, right-aligned, to that many places
//	#,###    the same with thousands separated
//	+###     always show the sign        $$###.##  with a dollar sign
//	&        a whole string              !         its first character
//	\  \     a string cut or padded to the width of the field
//
// If there are more values than fields the pattern is used again.
func dbUsing(pattern string, values ...interface{}) string {
	var out strings.Builder
	next := 0
	p := []rune(pattern)
	used := false
	for pass := 0; pass == 0 || (next < len(values) && used); pass++ {
		used = false
		for i := 0; i < len(p); {
			c := p[i]
			take := func() (interface{}, bool) {
				if next >= len(values) {
					return nil, false
				}
				next++
				used = true
				return values[next-1], true
			}
			switch {
			case c == '_' && i+1 < len(p): // _x prints x itself
				out.WriteRune(p[i+1])
				i += 2
			case c == '&':
				if v, ok := take(); ok {
					out.WriteString(Str(v))
				}
				i++
			case c == '!':
				if v, ok := take(); ok {
					if r := []rune(Str(v)); len(r) > 0 {
						out.WriteRune(r[0])
					}
				}
				i++
			case c == '\\':
				j := i + 1
				for j < len(p) && p[j] == ' ' {
					j++
				}
				if j < len(p) && p[j] == '\\' {
					width := j - i + 1
					if v, ok := take(); ok {
						r := []rune(Str(v))
						if len(r) > width {
							r = r[:width]
						}
						out.WriteString(string(r) + strings.Repeat(" ", width-len(r)))
					}
					i = j + 1
				} else {
					out.WriteRune(c)
					i++
				}
			case c == '#' || ((c == '+' || c == '.') && i+1 < len(p) && p[i+1] == '#') ||
				(c == '$' && i+2 < len(p) && p[i+1] == '$' && (p[i+2] == '#' || p[i+2] == '.')):
				// A number field: scan its whole extent.
				j := i
				plus, dollar, commas := false, false, false
				if p[j] == '+' {
					plus = true
					j++
				}
				if j+1 < len(p) && p[j] == '$' && p[j+1] == '$' {
					dollar = true
					j += 2
				}
				whole, frac, point := 0, 0, false
				for j < len(p) {
					switch {
					case p[j] == '#':
						if point {
							frac++
						} else {
							whole++
						}
					case p[j] == ',' && !point && j+1 < len(p) && p[j+1] == '#':
						commas = true
						whole++
					case p[j] == '.' && !point && j+1 < len(p) && p[j+1] == '#':
						point = true
					default:
						goto scanned
					}
					j++
				}
			scanned:
				width := j - i
				v, ok := take()
				if !ok {
					i = j
					break
				}
				var f float64
				switch n := v.(type) {
				case float64:
					f = n
				case float32:
					f = float64(n)
				default:
					f, _ = strconv.ParseFloat(fmt.Sprint(v), 64)
				}
				text := strconv.FormatFloat(math.Abs(f), 'f', frac, 64)
				if commas {
					intPart, rest := text, ""
					if k := strings.IndexByte(text, '.'); k >= 0 {
						intPart, rest = text[:k], text[k:]
					}
					var grouped []byte
					for k := 0; k < len(intPart); k++ {
						if k > 0 && (len(intPart)-k)%3 == 0 {
							grouped = append(grouped, ',')
						}
						grouped = append(grouped, intPart[k])
					}
					text = string(grouped) + rest
				}
				if dollar {
					text = "$" + text
				}
				if f < 0 {
					text = "-" + text
				} else if plus {
					text = "+" + text
				}
				if len(text) > width {
					text = "%" + text // too big for the field, as BASIC marks it
				}
				if pad := width - len(text); pad > 0 {
					out.WriteString(strings.Repeat(" ", pad))
				}
				out.WriteString(text)
				i = j
			default:
				out.WriteRune(c)
				i++
			}
		}
	}
	return out.String()
}`,

	"dbWrite": `// dbWrite is WRITE #n: values separated by commas with strings in quotes,
// so INPUT # reads back exactly what was written.
func dbWrite(w io.Writer, values ...interface{}) {
	parts := make([]string, len(values))
	for i, v := range values {
		if s, ok := v.(string); ok {
			parts[i] = strconv.Quote(s)
		} else {
			parts[i] = Str(v)
		}
	}
	fmt.Fprintln(w, strings.Join(parts, ","))
}`,

	"dbInput": `// dbInput is INPUT. It reads one line and shares it out between the
// variables, separated by commas. If a number does not make sense it says so
// and asks again, as BASIC always has.
func dbInput(prompt string, targets ...interface{}) {
	for {
		line := LineInput(prompt)
		if dbAssign(dbSplitFields(line, len(targets)), targets) || _lineInputEOF {
			return
		}
		fmt.Println("?Redo from start")
	}
}

// dbSplitFields cuts a line at its commas (not those inside quotes). A lone
// variable takes the whole line, commas and all.
func dbSplitFields(line string, want int) []string {
	if want <= 1 {
		return []string{strings.TrimSpace(line)}
	}
	var fields []string
	var cur strings.Builder
	quoted := false
	for _, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			fields = append(fields, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	return append(fields, strings.TrimSpace(cur.String()))
}

// dbAssign stores each field in the variable it belongs to, converting to
// the variable's type. It reports false if a field would not convert.
func dbAssign(fields []string, targets []interface{}) bool {
	good := true
	for i, t := range targets {
		field := ""
		if i < len(fields) {
			field = fields[i]
		}
		if len(field) >= 2 && field[0] == '"' && field[len(field)-1] == '"' {
			if unq, err := strconv.Unquote(field); err == nil {
				field = unq
			} else {
				field = field[1 : len(field)-1]
			}
		}
		num := func() float64 {
			if field == "" {
				return 0
			}
			f, err := strconv.ParseFloat(field, 64)
			if err != nil {
				good = false
			}
			return f
		}
		switch p := t.(type) {
		case *string:
			*p = field
		case *int:
			f := num()
			if f < 0 {
				*p = int(f - 0.5)
			} else {
				*p = int(f + 0.5)
			}
		case *int64:
			f := num()
			if f < 0 {
				*p = int64(f - 0.5)
			} else {
				*p = int64(f + 0.5)
			}
		case *float64:
			*p = num()
		case *float32:
			*p = float32(num())
		case *bool:
			switch strings.ToUpper(field) {
			case "TRUE", "YES", "Y", "1", "-1":
				*p = true
			default:
				*p = false
			}
		case *interface{}:
			if f, err := strconv.ParseFloat(field, 64); err == nil {
				*p = f
			} else {
				*p = field
			}
		default:
			if _, err := fmt.Sscan(field, t); err != nil {
				good = false
			}
		}
	}
	return good
}`,

	"dbFileInput": `// dbFileInput is INPUT #n: the same sharing-out, from a line of a file.
func dbFileInput(n int, targets ...interface{}) {
	dbAssign(dbSplitFields(dbFileLine(n), len(targets)), targets)
}`,

	"dbOpen": `// Numbered files: OPEN ... AS #n, PRINT #n, INPUT #n, LINE INPUT #n, CLOSE.
type dbFileEntry struct {
	f    *os.File
	r    *bufio.Reader
	path string
	mode string // INPUT, OUTPUT, APPEND, RANDOM or BINARY

	// RANDOM and BINARY files (see GET and PUT).
	reclen int          // the length of a record of a RANDOM file
	pos    int64        // where the next GET or PUT happens, in bytes from 0
	fields []dbFieldVar // the variables FIELD laid the record out over
	// read counts the bytes taken from a sequential file so far.
	read int64
	// short is set when the last GET could not read all it asked for,
	// which is what EOF reports for a RANDOM or BINARY file.
	short bool
}

// dbFieldVar is one variable of a FIELD statement and its width.
type dbFieldVar struct {
	width int
	v     *string
}

var dbFiles = map[int]*dbFileEntry{}

// dbOpen is OPEN. A file that cannot be opened is a run-time error (53,
// File not found, and its relatives), which stops the program with a message
// saying why unless ON ERROR GOTO is there to catch it.
func dbOpen(path string, mode string, n int, reclen int) {
	// The oldest form of OPEN gives the mode as a letter.
	switch strings.ToUpper(mode) {
	case "I":
		mode = "INPUT"
	case "O":
		mode = "OUTPUT"
	case "A":
		mode = "APPEND"
	case "R":
		mode = "RANDOM"
	case "B":
		mode = "BINARY"
	}
	if _, busy := dbFiles[n]; busy {
		panic(dbFail(55, fmt.Sprintf("OPEN: file #%d is already open", n)))
	}
	var f *os.File
	var err error
	switch mode {
	case "INPUT":
		f, err = os.Open(path)
	case "APPEND":
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	case "OUTPUT":
		f, err = os.Create(path)
	case "RANDOM", "BINARY":
		f, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	default:
		panic(dbFail(54, fmt.Sprintf("OPEN %q: %q is not a file mode", path, mode)))
	}
	if err != nil {
		e := dbFromError(err)
		if e.Code == 51 {
			e.Code = 75 // Path/File access error
		}
		e.Msg = fmt.Sprintf("OPEN %q FOR %s: %v", path, mode, err)
		panic(e)
	}
	e := &dbFileEntry{f: f, path: path, mode: mode}
	switch mode {
	case "INPUT":
		e.r = bufio.NewReader(f)
	case "RANDOM":
		if e.reclen = reclen; reclen <= 0 {
			e.reclen = 128
		}
	}
	dbFiles[n] = e
}

// dbClose is CLOSE: the files named, or every open file if none are.
func dbClose(nums ...int) {
	if len(nums) == 0 {
		for n := range dbFiles {
			nums = append(nums, n)
		}
		sort.Ints(nums)
	}
	for _, n := range nums {
		if e, ok := dbFiles[n]; ok {
			e.f.Close()
			delete(dbFiles, n)
		}
	}
}

func dbFileEntryFor(n int, verb string) *dbFileEntry {
	e, ok := dbFiles[n]
	if !ok {
		panic(dbFail(52, fmt.Sprintf("%s #%d: no file is open with that number", verb, n)))
	}
	return e
}

// dbFileOut is where PRINT #n writes.
func dbFileOut(n int) io.Writer {
	e := dbFileEntryFor(n, "PRINT")
	if e.mode != "OUTPUT" && e.mode != "APPEND" {
		panic(dbFail(54, fmt.Sprintf("PRINT #%d: %s was opened FOR %s", n, e.path, e.mode)))
	}
	return e.f
}

// dbFileLine is LINE INPUT #n: the next line of the file, without its ending.
func dbFileLine(n int) string {
	e := dbFileEntryFor(n, "INPUT")
	if e.r == nil {
		panic(dbFail(54, fmt.Sprintf("INPUT #%d: %s was not opened FOR INPUT", n, e.path)))
	}
	line, _ := e.r.ReadString('\n')
	e.read += int64(len(line))
	return strings.TrimRight(line, "\r\n")
}`,

	"EOF": `// EOF reports whether file #n has been read to its end
func EOF(n int) bool {
	e := dbFileEntryFor(n, "EOF")
	if e.mode == "RANDOM" || e.mode == "BINARY" {
		return e.short // the last GET ran past the end of the file
	}
	if e.r == nil {
		return true
	}
	_, err := e.r.Peek(1)
	return err != nil
}`,
	"FreeFile": `// FreeFile returns the lowest file number not in use
func FreeFile() int {
	n := 1
	for dbFiles[n] != nil {
		n++
	}
	return n
}`,

	"dbRead": `// dbRead is READ: it takes the next DATA values in order.
var dbDataPos int

func dbRead(targets ...interface{}) {
	for _, t := range targets {
		if dbDataPos >= len(dbData) {
			panic(dbFail(4, "READ: out of DATA"))
		}
		v := dbData[dbDataPos]
		dbDataPos++
		field := fmt.Sprint(v)
		if s, ok := v.(string); ok {
			field = strconv.Quote(s)
		}
		if !dbAssign([]string{field}, []interface{}{t}) {
			panic(dbFail(13, fmt.Sprintf("READ: %v is not a number", v)))
		}
	}
}`,

	"Cls": `// Cls clears the screen and puts the cursor at the top left
func Cls() {
	fmt.Print("\x1b[2J\x1b[H")
	dbPrintCol, dbPrintRow = 0, 1
}`,
	"Beep": `// Beep sounds the terminal bell
func Beep() {
	fmt.Print("\a")
}`,
	"Locate": `// Locate moves the cursor to a row and column, both counted from 1
func Locate(row, col int) {
	fmt.Printf("\x1b[%d;%dH", row, col)
	dbPrintCol, dbPrintRow = col-1, row
}`,
	"Color": `// Color sets the text colours, using the sixteen classic colour numbers
// (0 black, 1 blue, 2 green, 3 cyan, 4 red, 5 magenta, 6 brown, 7 white,
// and 8 to 15 their bright versions). A background of -1 leaves it alone.
func Color(fg, bg int) {
	ansi := [8]int{0, 4, 2, 6, 1, 5, 3, 7} // BASIC's order to the terminal's
	if fg >= 0 {
		base := 30
		if fg&8 != 0 {
			base = 90
		}
		fmt.Printf("\x1b[%dm", base+ansi[fg&7])
	}
	if bg >= 0 {
		base := 40
		if bg&8 != 0 {
			base = 100
		}
		fmt.Printf("\x1b[%dm", base+ansi[bg&7])
	}
}`,
	"Time": `// Time returns the time of day as HH:MM:SS
func Time() string {
	return time.Now().Format("15:04:05")
}`,
	"StringOf": `// StringOf is STRING$(n, c): n copies of a character, given either as a
// string (its first character is used) or as a character code
func StringOf(n int, c interface{}) string {
	if n < 1 {
		return ""
	}
	switch v := c.(type) {
	case string:
		if r := []rune(v); len(r) > 0 {
			return strings.Repeat(string(r[0]), n)
		}
		return ""
	case int:
		return strings.Repeat(string(rune(v)), n)
	}
	return strings.Repeat(Str(c), n)
}`,
	"InstrFrom": `// InstrFrom is INSTR(start, s, find): the position of find in s, looking
// from position start onward (1-based; 0 if not found)
func InstrFrom(start int, s, find string) int {
	if start < 1 {
		start = 1
	}
	if start > len(s)+1 {
		return 0
	}
	i := strings.Index(s[start-1:], find)
	if i < 0 {
		return 0
	}
	return i + start
}`,
	"CInt": `// CInt converts to a whole number, rounding to the nearest
func CInt(val interface{}) int {
	return int(math.RoundToEven(Dbl(val)))
}`,
	"CLng": `// CLng converts to a LONG whole number, rounding to the nearest
func CLng(val interface{}) int64 {
	return int64(CInt(val))
}`,
	"CSng": `// CSng converts to SINGLE
func CSng(val interface{}) float32 {
	return Sng(val)
}`,
	"CDbl": `// CDbl converts to DOUBLE
func CDbl(val interface{}) float64 {
	return Dbl(val)
}`,
	"CStr": `// CStr converts to text
func CStr(val interface{}) string {
	return Str(val)
}`,
	"CBool": `// CBool converts to TRUE or FALSE
func CBool(val interface{}) bool {
	return Bool(val)
}`,
	"IIf": `// IIf returns whenTrue if the condition holds and whenFalse if not
func IIf[T any](condition bool, whenTrue, whenFalse T) T {
	if condition {
		return whenTrue
	}
	return whenFalse
}`,
}
