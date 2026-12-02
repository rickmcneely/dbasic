package codegen

// Runtime helpers for the second batch of classic-BASIC features: run-time
// errors (ERR, ERL, RESUME), fixed-length strings, record files (GET, PUT,
// FIELD, SEEK, LOF, LOC), and the screen, file and system statements that
// are a helper called without brackets.
//
// As everywhere in the runtime, a helper is written into a program only if
// the program uses it. They must build on Windows and macOS as well as
// Linux, so they keep to the portable parts of the standard library.

var classicRuntimeFuncImports = map[string][]string{
	"dbTrap":     {"runtime", "strings"},
	"RaiseError": {},
	"Err":        {},
	"Erl":        {},
	"dbFix":      {"strings"},
	"dbMidSet":   {},
	"LSetStr":    {},
	"RSetStr":    {"strings"},
	"MKI":        {},
	"MKL":        {},
	"MKS":        {"math"},
	"MKD":        {"math"},
	"CVI":        {},
	"CVL":        {},
	"CVS":        {"math"},
	"CVD":        {"math"},
	"dbRecord":   {"io", "math", "reflect", "strconv", "strings", "unsafe"},
	"LOF":        {},
	"LOC":        {"io"},
	"Seek":       {"io"},
	"SeekFile":   {"io"},
	"InputChars": {"io"},
	"SleepKey":   {},
	"CsrLin":     {},
	"Pos":        {},
	"Width":      {"fmt"},
	"ViewPrint":  {"fmt"},
	"RenameFile": {"os"},
	"Kill":       {"os", "path/filepath"},
	"ChDir":      {"os"},
	"Files":      {"fmt", "path/filepath", "sort"},
	"ShellRun":   {"os", "os/exec", "runtime", "strings"},
	"SetEnvPair": {"os", "strings"},
	"Command":    {"os", "strings"},
	"Fre":        {"runtime"},
	"Chain":      {"os", "os/exec", "path/filepath", "runtime"},
	"Run":        {},
}

var classicRuntimeFuncDeps = map[string][]string{
	"dbTrap":     {"dbErr"},
	"RaiseError": {"dbErr"},
	"Err":        {"dbTrap"},
	"Erl":        {"dbTrap"},
	"dbMidSet":   {"dbErr"},
	"LSetStr":    {"dbFix"},
	"MKI":        {"dbErr"},
	"MKL":        {"dbErr"},
	"CVI":        {"dbErr"},
	"CVL":        {"dbErr"},
	"CVS":        {"dbErr"},
	"CVD":        {"dbErr"},
	"dbRecord":   {"dbOpen", "dbFix"},
	"LOF":        {"dbOpen"},
	"LOC":        {"dbOpen"},
	"Seek":       {"dbOpen"},
	"SeekFile":   {"dbOpen"},
	"InputChars": {"dbOpen", "LineInput"},
	"SleepKey":   {"LineInput"},
	"CsrLin":     {"dbCursor"},
	"Pos":        {"dbCursor"},
	"Width":      {"dbCursor"},
	"ViewPrint":  {"Locate"},
	"RenameFile": {"dbErr"},
	"Kill":       {"dbErr"},
	"ChDir":      {"dbErr"},
	"Files":      {"dbErr"},
	"ShellRun":   {"dbShell", "dbErr"},
	"Chain":      {"dbErr"},
	"Run":        {"Chain"},
}

var classicRuntimeFuncDefs = map[string]string{
	"dbErr": `// dbError is a run-time error of the classic kind: a number, which ERR
// reports, and a message.
type dbError struct {
	Code int
	Msg  string
}

func (e *dbError) Error() string { return e.Msg }

// dbFail makes the error with that number. msg, when given, says more than
// the standard text for the number does.
func dbFail(code int, msg string) *dbError {
	if msg == "" {
		msg = dbErrText(code)
	}
	return &dbError{Code: code, Msg: msg}
}

// dbErrText is the standard message for an error number.
func dbErrText(code int) string {
	switch code {
	case 3:
		return "RETURN without GOSUB"
	case 4:
		return "Out of DATA"
	case 5:
		return "Illegal function call"
	case 6:
		return "Overflow"
	case 7:
		return "Out of memory"
	case 9:
		return "Subscript out of range"
	case 11:
		return "Division by zero"
	case 13:
		return "Type mismatch"
	case 19:
		return "No RESUME"
	case 20:
		return "RESUME without error"
	case 50:
		return "FIELD overflow"
	case 51:
		return "Internal error"
	case 52:
		return "Bad file name or number"
	case 53:
		return "File not found"
	case 54:
		return "Bad file mode"
	case 55:
		return "File already open"
	case 57:
		return "Device I/O error"
	case 58:
		return "File already exists"
	case 59:
		return "Bad record length"
	case 61:
		return "Disk full"
	case 62:
		return "Input past end of file"
	case 63:
		return "Bad record number"
	case 64:
		return "Bad file name"
	case 67:
		return "Too many files"
	case 68:
		return "Device unavailable"
	case 70:
		return "Permission denied"
	case 71:
		return "Disk not ready"
	case 75:
		return "Path/File access error"
	case 76:
		return "Path not found"
	}
	return "Unprintable error"
}

// dbFromError turns an ERROR value handed back by Go into the classic error
// nearest to it: a missing file is 53, a refusal 70, and anything that has
// no number of its own 51, with Go's message.
func dbFromError(err error) *dbError {
	var own *dbError
	switch {
	case errors.As(err, &own):
		return own
	case errors.Is(err, fs.ErrNotExist):
		return dbFail(53, err.Error())
	case errors.Is(err, fs.ErrPermission):
		return dbFail(70, err.Error())
	case errors.Is(err, fs.ErrExist):
		return dbFail(58, err.Error())
	}
	return dbFail(51, err.Error())
}`,

	"dbTrap": `// Run-time error trapping: ON ERROR GOTO, RESUME, ERR and ERL.
var (
	dbErrCode int // ERR: the number of the last error trapped
	dbErrLine int // ERL: the numbered line it happened on or after
	dbLine    int // the last numbered line the program passed
)

// dbTry runs one statement. While a handler is switched on (armed), a
// run-time error inside the statement does not stop the program: it is
// recorded for ERR and ERL and reported by the result. A panic that is not
// a BASIC run-time error -- one raised by PANIC or by Go code -- is passed
// on untouched.
func dbTry(armed bool, stmt func()) (failed bool) {
	if !armed {
		stmt()
		return false
	}
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		e := dbClassify(r)
		if e == nil {
			panic(r)
		}
		dbErrCode, dbErrLine, failed = e.Code, dbLine, true
	}()
	stmt()
	return false
}

// dbClassify gives the classic error a recovered panic stands for, or nil
// if it is not one. Go's own run-time errors count: a division by zero is
// error 11 and a subscript out of range error 9.
func dbClassify(r interface{}) *dbError {
	switch v := r.(type) {
	case *dbError:
		return v
	case runtime.Error:
		msg := v.Error()
		switch {
		case strings.Contains(msg, "divide by zero"):
			return dbFail(11, "")
		case strings.Contains(msg, "out of range"):
			return dbFail(9, "")
		}
		return dbFail(51, msg)
	}
	return nil
}

// dbResume is how a handler ends: the error is over, and the number says
// where the routine carries on (0 the same statement, 1 the next, 2 and up
// a label).
func dbResume(how int) int {
	dbErrCode = 0
	return how
}

// dbResumeNext is the handler ON ERROR RESUME NEXT switches on.
func dbResumeNext() int {
	return 1
}`,

	"RaiseError": `// RaiseError is ERROR n: it raises run-time error n
func RaiseError(code int) {
	panic(dbFail(code, ""))
}`,
	"Err": `// Err is ERR: the number of the run-time error being handled (0 if none)
func Err() int {
	return dbErrCode
}`,
	"Erl": `// Erl is ERL: the last numbered line passed before the error (0 if none)
func Erl() int {
	return dbErrLine
}`,

	"dbFix": `// dbFix makes a string exactly n characters long, cutting it or padding it
// with spaces on the right. It is how a STRING * n keeps its length.
func dbFix(s string, n int) string {
	if len(s) >= n {
		return s[:n]
	}
	return s + strings.Repeat(" ", n-len(s))
}`,
	"dbMidSet": `// dbMidSet is MID$(s, start, count) = text: it writes text over the
// characters of s from start on, never changing the length of s. count
// (-1 for "as many as there are") limits how many are replaced.
func dbMidSet(s string, start, count int, text string) string {
	if start < 1 || start > len(s) {
		panic(dbFail(5, ""))
	}
	n := len(text)
	if count >= 0 && count < n {
		n = count
	}
	if room := len(s) - start + 1; n > room {
		n = room
	}
	return s[:start-1] + text[:n] + s[start-1+n:]
}`,
	"LSetStr": `// LSetStr is LSET: value, left-justified in the space target takes up
func LSetStr(target, value string) string {
	return dbFix(value, len(target))
}`,
	"RSetStr": `// RSetStr is RSET: value, right-justified in the space target takes up
func RSetStr(target, value string) string {
	if n := len(target); len(value) >= n {
		return value[:n]
	}
	return strings.Repeat(" ", len(target)-len(value)) + value
}`,

	"MKI": `// MKI is MKI$: an INTEGER as the two bytes a record holds it in
func MKI(n int) string {
	if n < -32768 || n > 32767 {
		panic(dbFail(6, ""))
	}
	return string([]byte{byte(n), byte(n >> 8)})
}`,
	"MKL": `// MKL is MKL$: a LONG as the four bytes a record holds it in
func MKL(n int64) string {
	if n < -2147483648 || n > 2147483647 {
		panic(dbFail(6, ""))
	}
	return string([]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)})
}`,
	"MKS": `// MKS is MKS$: a SINGLE as its four bytes
func MKS(f float32) string {
	b := math.Float32bits(f)
	return string([]byte{byte(b), byte(b >> 8), byte(b >> 16), byte(b >> 24)})
}`,
	"MKD": `// MKD is MKD$: a DOUBLE as its eight bytes
func MKD(f float64) string {
	b := math.Float64bits(f)
	out := make([]byte, 8)
	for i := range out {
		out[i] = byte(b >> (8 * uint(i)))
	}
	return string(out)
}`,
	"CVI": `// CVI turns the two bytes MKI$ made back into the INTEGER
func CVI(s string) int {
	if len(s) < 2 {
		panic(dbFail(5, ""))
	}
	return int(int16(uint16(s[0]) | uint16(s[1])<<8))
}`,
	"CVL": `// CVL turns the four bytes MKL$ made back into the LONG
func CVL(s string) int64 {
	if len(s) < 4 {
		panic(dbFail(5, ""))
	}
	return int64(int32(uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24))
}`,
	"CVS": `// CVS turns the four bytes MKS$ made back into the SINGLE
func CVS(s string) float32 {
	if len(s) < 4 {
		panic(dbFail(5, ""))
	}
	return math.Float32frombits(uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24)
}`,
	"CVD": `// CVD turns the eight bytes MKD$ made back into the DOUBLE
func CVD(s string) float64 {
	if len(s) < 8 {
		panic(dbFail(5, ""))
	}
	var b uint64
	for i := 0; i < 8; i++ {
		b |= uint64(s[i]) << (8 * uint(i))
	}
	return math.Float64frombits(b)
}`,

	"dbRecord": `// Records: GET and PUT on files opened FOR RANDOM or FOR BINARY, and the
// setting-up of variables that hold fixed-length strings.
//
// A value is stored the way QuickBASIC stored it, so files can be exchanged
// with programs of that time: an INTEGER takes 2 bytes and a LONG 4 (a value
// too big for that is error 6, Overflow), a SINGLE 4, a DOUBLE 8, and a
// STRING * n its n characters. A record -- a TYPE -- is its fields one after
// another, an array inside it its elements. The length of a fixed-length
// string field is carried by the field's db:"n" tag.

// dbNew makes a variable of a TYPE with every fixed-length string in it
// filled with spaces.
func dbNew[T any]() T {
	var v T
	dbBlank(reflect.ValueOf(&v).Elem(), 0)
	return v
}

// dbWritable gives a field that may be stored into even though its name,
// being lower-case, makes it private as far as Go is concerned.
func dbWritable(v reflect.Value) reflect.Value {
	if !v.CanSet() && v.CanAddr() {
		return reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem()
	}
	return v
}

func dbBlank(v reflect.Value, fixed int) {
	v = dbWritable(v)
	switch v.Kind() {
	case reflect.String:
		if fixed > 0 {
			v.SetString(strings.Repeat(" ", fixed))
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			n, _ := strconv.Atoi(v.Type().Field(i).Tag.Get("db"))
			dbBlank(v.Field(i), n)
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			dbBlank(v.Index(i), fixed)
		}
	}
}

func dbLittle(out []byte, bits uint64, size int) []byte {
	for i := 0; i < size; i++ {
		out = append(out, byte(bits>>(8*uint(i))))
	}
	return out
}

// dbPack adds the bytes of a value to out.
func dbPack(out []byte, v reflect.Value, fixed int) []byte {
	whole := func(n int64, lo, hi int64, size int) []byte {
		if n < lo || n > hi {
			panic(dbFail(6, ""))
		}
		return dbLittle(out, uint64(n), size)
	}
	switch v.Kind() {
	case reflect.Int:
		return whole(v.Int(), -32768, 32767, 2)
	case reflect.Int64:
		return whole(v.Int(), -2147483648, 2147483647, 4)
	case reflect.Int8, reflect.Int16, reflect.Int32:
		return dbLittle(out, uint64(v.Int()), int(v.Type().Size()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return dbLittle(out, v.Uint(), int(v.Type().Size()))
	case reflect.Float32:
		return dbLittle(out, uint64(math.Float32bits(float32(v.Float()))), 4)
	case reflect.Float64:
		return dbLittle(out, math.Float64bits(v.Float()), 8)
	case reflect.Bool:
		if v.Bool() {
			return append(out, 0xFF, 0xFF) // true is -1
		}
		return append(out, 0, 0)
	case reflect.String:
		s := v.String()
		if fixed > 0 {
			s = dbFix(s, fixed)
		}
		return append(out, s...)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			n, _ := strconv.Atoi(v.Type().Field(i).Tag.Get("db"))
			out = dbPack(out, v.Field(i), n)
		}
		return out
	case reflect.Array, reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			out = dbPack(out, v.Index(i), fixed)
		}
		return out
	}
	panic(dbFail(13, "a value of type "+v.Type().String()+" cannot be stored in a record"))
}

// dbUnpack fills a value from the front of data and returns what is left.
// Data that runs out reads as zeros, as the space past the end of a file
// does.
func dbUnpack(data []byte, v reflect.Value, fixed int) []byte {
	v = dbWritable(v)
	take := func(n int) []byte {
		chunk := make([]byte, n)
		data = data[copy(chunk, data):]
		return chunk
	}
	bits := func(n int) uint64 {
		var b uint64
		for i, c := range take(n) {
			b |= uint64(c) << (8 * uint(i))
		}
		return b
	}
	switch v.Kind() {
	case reflect.Int:
		v.SetInt(int64(int16(bits(2))))
	case reflect.Int64:
		v.SetInt(int64(int32(bits(4))))
	case reflect.Int8:
		v.SetInt(int64(int8(bits(1))))
	case reflect.Int16:
		v.SetInt(int64(int16(bits(2))))
	case reflect.Int32:
		v.SetInt(int64(int32(bits(4))))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(bits(int(v.Type().Size())))
	case reflect.Float32:
		v.SetFloat(float64(math.Float32frombits(uint32(bits(4)))))
	case reflect.Float64:
		v.SetFloat(math.Float64frombits(bits(8)))
	case reflect.Bool:
		v.SetBool(bits(2) != 0)
	case reflect.String:
		n := fixed
		if n <= 0 {
			n = len(v.String()) // as many characters as the variable holds now
		}
		v.SetString(string(take(n)))
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			n, _ := strconv.Atoi(v.Type().Field(i).Tag.Get("db"))
			data = dbUnpack(data, v.Field(i), n)
		}
	case reflect.Array, reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			data = dbUnpack(data, v.Index(i), fixed)
		}
	default:
		panic(dbFail(13, "a value of type "+v.Type().String()+" cannot be read from a record"))
	}
	return data
}

// dbRecordFile finds the file of a GET or PUT and moves to the position
// asked for: a record number in a RANDOM file, a byte in a BINARY one, both
// counted from 1. No position (0) means "where the last one left off".
func dbRecordFile(n int, pos int64, verb string) *dbFileEntry {
	e := dbFileEntryFor(n, verb)
	if e.mode != "RANDOM" && e.mode != "BINARY" {
		panic(dbFail(54, verb+" needs a file opened FOR RANDOM or FOR BINARY; "+e.path+" was opened FOR "+e.mode))
	}
	switch {
	case pos < 0:
		panic(dbFail(63, ""))
	case pos > 0 && e.mode == "RANDOM":
		e.pos = (pos - 1) * int64(e.reclen)
	case pos > 0:
		e.pos = pos - 1
	}
	return e
}

// dbPut is PUT #n, position, variable. With no variable it writes the
// record FIELD laid out.
func dbPut(n int, pos int64, from interface{}) {
	e := dbRecordFile(n, pos, "PUT")
	var data []byte
	if from == nil {
		for _, fv := range e.fields {
			data = append(data, dbFix(*fv.v, fv.width)...)
		}
	} else {
		data = dbPack(nil, reflect.ValueOf(from).Elem(), 0)
	}
	if e.mode == "RANDOM" {
		if len(data) > e.reclen {
			panic(dbFail(59, ""))
		}
		data = append(data, make([]byte, e.reclen-len(data))...)
	}
	if _, err := e.f.WriteAt(data, e.pos); err != nil {
		panic(dbFail(57, "PUT: "+err.Error()))
	}
	e.pos += int64(len(data))
}

// dbGet is GET #n, position, variable. With no variable it reads a record
// into the variables FIELD laid it out over.
func dbGet(n int, pos int64, into interface{}) {
	e := dbRecordFile(n, pos, "GET")
	size := e.reclen
	var target reflect.Value
	if into != nil {
		target = reflect.ValueOf(into).Elem()
		if want := len(dbPack(nil, target, 0)); e.mode == "BINARY" {
			size = want
		} else if want > e.reclen {
			panic(dbFail(59, ""))
		}
	} else if e.mode == "BINARY" {
		size = 0
		for _, fv := range e.fields {
			size += fv.width
		}
	}
	data := make([]byte, size)
	got, err := e.f.ReadAt(data, e.pos)
	if err != nil && err != io.EOF {
		panic(dbFail(57, "GET: "+err.Error()))
	}
	e.short = got < size
	e.pos += int64(size)
	if into != nil {
		dbUnpack(data, target, 0)
		return
	}
	for _, fv := range e.fields {
		chunk := make([]byte, fv.width)
		data = data[copy(chunk, data):]
		*fv.v = string(chunk)
	}
}

// dbField is FIELD #n, width AS name$, ...: the variables named become the
// parts of the file's record. Each is given its width in spaces to start
// with; LSET and RSET fill them, PUT writes them and GET reads them.
func dbField(n int, parts ...interface{}) {
	e := dbRecordFile(n, 0, "FIELD")
	e.fields = nil
	total := 0
	for i := 0; i+1 < len(parts); i += 2 {
		width, v := parts[i].(int), parts[i+1].(*string)
		if width < 0 {
			panic(dbFail(5, ""))
		}
		total += width
		*v = strings.Repeat(" ", width)
		e.fields = append(e.fields, dbFieldVar{width: width, v: v})
	}
	if e.mode == "RANDOM" && total > e.reclen {
		panic(dbFail(50, ""))
	}
}`,

	"LOF": `// LOF is the length of file #n in bytes
func LOF(n int) int64 {
	st, err := dbFileEntryFor(n, "LOF").f.Stat()
	if err != nil {
		return 0
	}
	return st.Size()
}`,
	"LOC": `// LOC says how far through file #n the program is: the number of the last
// record read or written in a RANDOM file, the last byte in a BINARY one,
// and for the others the number of 128-byte blocks, as it always was.
func LOC(n int) int64 {
	e := dbFileEntryFor(n, "LOC")
	switch e.mode {
	case "RANDOM":
		return e.pos / int64(e.reclen)
	case "BINARY":
		return e.pos
	case "INPUT":
		return e.read / 128
	}
	at, _ := e.f.Seek(0, io.SeekCurrent)
	return at / 128
}`,
	"Seek": `// Seek is SEEK(n): where the next read or write of file #n happens -- a
// record number in a RANDOM file, a byte otherwise, both counted from 1
func Seek(n int) int64 {
	e := dbFileEntryFor(n, "SEEK")
	switch e.mode {
	case "RANDOM":
		return e.pos/int64(e.reclen) + 1
	case "BINARY":
		return e.pos + 1
	case "INPUT":
		return e.read + 1
	}
	at, _ := e.f.Seek(0, io.SeekCurrent)
	return at + 1
}`,
	"SeekFile": `// SeekFile is SEEK #n, position: the next read or write of the file
// happens there
func SeekFile(n int, pos int64) {
	e := dbFileEntryFor(n, "SEEK")
	if pos < 1 {
		panic(dbFail(63, ""))
	}
	switch e.mode {
	case "RANDOM":
		e.pos = (pos - 1) * int64(e.reclen)
	case "BINARY":
		e.pos = pos - 1
	default:
		if _, err := e.f.Seek(pos-1, io.SeekStart); err != nil {
			panic(dbFail(57, "SEEK: "+err.Error()))
		}
		if e.r != nil {
			e.r.Reset(e.f)
			e.read = pos - 1
		}
	}
}`,
	"InputChars": `// InputChars is INPUT$(n) and INPUT$(n, #file): the next n characters,
// whatever they are. From the keyboard a terminal hands over a line at a
// time, so the characters come out of the lines typed (Enter is CHR$(13))
// and what is left over waits for the next INPUT$.
var dbKeys string

func InputChars(n int, file ...int) string {
	if n < 0 {
		panic(dbFail(5, ""))
	}
	if len(file) > 0 {
		e := dbFileEntryFor(file[0], "INPUT$")
		buf := make([]byte, n)
		got := 0
		switch {
		case e.r != nil:
			got, _ = io.ReadFull(e.r, buf)
			e.read += int64(got)
		case e.mode == "RANDOM" || e.mode == "BINARY":
			got, _ = e.f.ReadAt(buf, e.pos)
			e.pos += int64(got)
			e.short = got < n
		default:
			panic(dbFail(54, ""))
		}
		if got < n {
			panic(dbFail(62, ""))
		}
		return string(buf)
	}
	for len(dbKeys) < n {
		line := LineInput("")
		if _lineInputEOF {
			break
		}
		dbKeys += line + "\r"
	}
	if n > len(dbKeys) {
		n = len(dbKeys)
	}
	out := dbKeys[:n]
	dbKeys = dbKeys[n:]
	return out
}`,
	"SleepKey": `// SleepKey is SLEEP with no time: it waits for a key. A terminal hands
// over nothing until Enter is pressed, so that is the key it waits for.
func SleepKey() {
	LineInput("")
}`,

	"CsrLin": `// CsrLin is CSRLIN: the row the cursor is on, counted from 1, as far as
// the program's own PRINT, LOCATE and CLS have moved it
func CsrLin() int {
	if dbPrintRow > dbScreenRows {
		return dbScreenRows
	}
	return dbPrintRow
}`,
	"Pos": `// Pos is POS(0): the column the cursor is in, counted from 1
func Pos(interface{}) int {
	return dbPrintCol + 1
}`,
	"Width": `// Width is WIDTH columns, rows: it asks the terminal to be that size (an
// xterm request; a terminal that does not know it does nothing)
func Width(cols, rows int) {
	if rows > 0 {
		dbScreenRows = rows
	}
	if cols > 0 {
		fmt.Printf("\x1b[8;%d;%dt", dbScreenRows, cols)
	}
}`,
	"ViewPrint": `// ViewPrint is VIEW PRINT top TO bottom: text scrolls between those rows
// only. Rows of 0 give the whole screen back.
func ViewPrint(top, bottom int) {
	if top <= 0 || bottom < top {
		fmt.Print("\x1b[r")
		return
	}
	fmt.Printf("\x1b[%d;%dr", top, bottom)
	Locate(top, 1)
}`,

	"RenameFile": `// RenameFile is NAME old AS new
func RenameFile(from, to string) {
	if _, err := os.Stat(from); err != nil {
		panic(dbFail(53, "NAME "+from+": "+err.Error()))
	}
	if _, err := os.Stat(to); err == nil {
		panic(dbFail(58, "NAME: "+to+" already exists"))
	}
	if err := os.Rename(from, to); err != nil {
		panic(dbFail(75, "NAME: "+err.Error()))
	}
}`,
	"Kill": `// Kill is KILL: it deletes a file, or every file a pattern such as *.tmp
// matches. Deleting nothing is error 53, File not found.
func Kill(pattern string) {
	names, _ := filepath.Glob(pattern)
	if len(names) == 0 {
		panic(dbFail(53, "KILL "+pattern+": file not found"))
	}
	for _, name := range names {
		if err := os.Remove(name); err != nil {
			panic(dbFail(75, "KILL: "+err.Error()))
		}
	}
}`,
	"ChDir": `// ChDir is CHDIR: the program moves to another folder
func ChDir(path string) {
	if err := os.Chdir(path); err != nil {
		panic(dbFail(76, "CHDIR: "+err.Error()))
	}
}`,
	"Files": `// Files is FILES: it lists the names in the current folder, or those a
// pattern such as *.txt matches, one to a line in alphabetical order.
func Files(pattern string) {
	if pattern == "" {
		pattern = "*"
	}
	names, _ := filepath.Glob(pattern)
	if len(names) == 0 {
		panic(dbFail(53, "FILES "+pattern+": file not found"))
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Println(filepath.Base(name))
	}
}`,

	"ShellRun": `// ShellRun is the SHELL statement: it runs a command with the screen and
// keyboard the program itself has, and waits for it. With no command it
// starts the system's shell.
func ShellRun(command string) {
	var cmd *exec.Cmd
	if strings.TrimSpace(command) == "" {
		shell := os.Getenv("SHELL")
		if runtime.GOOS == "windows" {
			shell = os.Getenv("COMSPEC")
		}
		if shell == "" {
			shell = "/bin/sh"
			if runtime.GOOS == "windows" {
				shell = "cmd"
			}
		}
		cmd = exec.Command(shell)
	} else {
		cmd = dbShellCommand(command)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if _, ran := err.(*exec.ExitError); !ran {
			panic(dbFail(5, "SHELL: "+err.Error()))
		}
	}
}`,
	"SetEnvPair": `// SetEnvPair is the ENVIRON statement: ENVIRON "NAME=value"
func SetEnvPair(setting string) {
	name, value, _ := strings.Cut(setting, "=")
	os.Setenv(strings.TrimSpace(name), value)
}`,
	"Command": `// Command is COMMAND$: what was typed after the program's name
func Command() string {
	return strings.Join(os.Args[1:], " ")
}`,
	"Fre": `// Fre is FRE(x): memory the program holds and is not using, in bytes
func Fre(interface{}) int64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapIdle)
}`,
	"Chain": `// Chain is CHAIN "program": this program ends and that one runs in its
// place. The other program is one already built -- an executable file --
// since there is no interpreter here to load a source file.
func Chain(path string) {
	if _, err := os.Stat(path); err != nil && runtime.GOOS == "windows" && filepath.Ext(path) == "" {
		path += ".exe"
	}
	cmd := exec.Command(path)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ran := err.(*exec.ExitError); ran {
			os.Exit(exit.ExitCode())
		}
		panic(dbFail(53, "CHAIN "+path+": "+err.Error()))
	}
	os.Exit(0)
}`,
	"Run": `// Run is RUN "program": the same as CHAIN
func Run(path string) {
	Chain(path)
}`,
}
