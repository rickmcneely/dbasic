package codegen

import (
	"sort"
	"strings"
)

// mainStartMark stands at the top of the generated main() until the body is
// finished and it is known what, if anything, has to go there.
const mainStartMark = "/*dbmain*/"

// The runtime behind INKEY$.
//
// A key can be read without Enter only if the terminal stops collecting
// lines, and that is set through the operating system: termios on Unix, the
// console mode on Windows. Neither can be reached from portable Go, so this
// one helper comes with a small file per operating system, each behind a
// build constraint (auxFiles). They use the standard library's syscall
// package and nothing else; the program needs no module downloaded.
//
// The terminal is put in "cbreak" mode -- keys arrive one at a time and are
// not echoed -- and NOT in raw mode: output is still processed (a newline
// still returns the carriage, so PRINT is untouched) and Ctrl+C still
// interrupts. Around an INPUT or LINE INPUT the terminal goes back to lines,
// so that typing is echoed and can be corrected as usual.

func init() {
	runtimeFuncDefs["InKey"] = inKeyRuntime
	runtimeFuncImports["InKey"] = []string{"io", "os", "os/signal", "sync", "syscall", "time"}
	runtimeFuncDeps["InKey"] = []string{"LineInput"}

	runtimeFuncDefs["dbEvents"] = eventsRuntime
	runtimeFuncImports["dbEvents"] = []string{"runtime", "strings", "sync", "sync/atomic", "time"}
	runtimeFuncDefs["dbKeyEvents"] = keyEventsRuntime
	runtimeFuncImports["dbKeyEvents"] = []string{}
	runtimeFuncDeps["dbKeyEvents"] = []string{"dbEvents", "InKey"}
}

// BuildFile is a file that belongs beside the generated main.go.
type BuildFile struct {
	Name    string
	Content string
}

// runtimeAuxFiles are the files a helper brings with it.
var runtimeAuxFiles = map[string][]BuildFile{
	"InKey": {
		{"dbasic_keys_linux.go", keysLinux},
		{"dbasic_keys_bsd.go", keysBSD},
		{"dbasic_keys_windows.go", keysWindows},
		{"dbasic_keys_other.go", keysOther},
	},
}

// AuxFiles returns the files to be written next to the generated Go for the
// program to build, sorted by name. It is empty for most programs. Call it
// after Generate.
func (g *Generator) AuxFiles() []BuildFile {
	var files []BuildFile
	for name, list := range runtimeAuxFiles {
		if g.runtimeFuncs[name] && !g.userTopLevel[strings.ToUpper(name)] {
			files = append(files, list...)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files
}

// eventPatches adapts the other helpers to a program that traps events: a
// SLEEP ends early when an event arrives, as it did in QuickBASIC.
func eventPatches(name, def string) string {
	if name != "Sleep" {
		return def
	}
	return strings.ReplaceAll(def, "time.Sleep(", "dbEventSleep(")
}

// eventCheck is what stands before each statement of a program that traps
// events: one load of a flag, and a call only when it is set.
const eventCheck = "if dbEvents.Load() != 0 { dbEventPoll() }"

const eventsRuntime = `// Event trapping: ON TIMER(n) GOSUB and ON KEY(n) GOSUB.
//
// QuickBASIC looked for events between statements. So does this: before
// each statement the program looks at dbEvents, and only when that is set
// does it call dbEventPoll, which runs the subroutine of whichever event is
// waiting. The clock and the keyboard are watched by goroutines of their
// own, but all those do is set the flag: a handler runs on the program's
// main goroutine, between two of its statements, and never while another
// handler is running.
type dbTrap struct {
	sub     func() // the subroutine ON ... GOSUB named
	state   int    // 0 OFF, 1 ON, 2 STOP (events are kept until ON)
	pending bool   // the event has happened and not been handled
}

var (
	dbEvents    atomic.Int32 // not 0 when there may be an event to handle
	dbEvMu      sync.Mutex   // guards the traps
	dbEvBusy    atomic.Bool  // a handler is running
	dbEvMain    = dbGoroutine()
	dbEvWake    = make(chan struct{}, 1)
	dbEvScan    func() // looks through what has been typed for trapped keys
	dbTimer     dbTrap
	dbTimerGen  int // which clock goroutine is the current one
	dbTimerSecs = 1.0
	dbKeyTraps  = map[int]*dbTrap{}
	dbKeyArmed  atomic.Int32 // how many key traps are ON or STOPped
)

// dbGoroutine names the goroutine it is called on.
func dbGoroutine() string {
	buf := make([]byte, 40)
	s := strings.TrimPrefix(string(buf[:runtime.Stack(buf, false)]), "goroutine ")
	if i := strings.IndexByte(s, ' '); i >= 0 {
		s = s[:i]
	}
	return s
}

// dbEvSignal says there is an event to handle. The caller holds dbEvMu.
func dbEvSignal() {
	dbEvents.Store(1)
	select {
	case dbEvWake <- struct{}{}:
	default:
	}
}

func dbEventPoll() {
	if dbEvBusy.Load() || dbGoroutine() != dbEvMain {
		return
	}
	if dbEvScan != nil && dbKeyArmed.Load() > 0 {
		dbEvScan()
	}
	for {
		dbEvMu.Lock()
		var trap *dbTrap
		if dbTimer.pending && dbTimer.state == 1 && dbTimer.sub != nil {
			trap = &dbTimer
		}
		for n := 1; n <= 31 && trap == nil; n++ {
			if t := dbKeyTraps[n]; t != nil && t.pending && t.state == 1 && t.sub != nil {
				trap = t
			}
		}
		if trap == nil {
			dbEvents.Store(0)
			dbEvMu.Unlock()
			return
		}
		trap.pending = false
		run := trap.sub
		dbEvMu.Unlock()
		func() {
			dbEvBusy.Store(true)
			defer dbEvBusy.Store(false)
			run()
		}()
	}
}

// dbOnTimer is ON TIMER(n) GOSUB: the subroutine to run every n seconds
// once TIMER ON has been said.
func dbOnTimer(secs float64, sub func()) {
	if secs <= 0 {
		panic("ON TIMER(n): n must be more than 0")
	}
	dbEvMu.Lock()
	defer dbEvMu.Unlock()
	dbTimerSecs, dbTimer.sub = secs, sub
	if dbTimer.state != 0 {
		dbTimerStart()
	}
}

// dbTimerStart starts the clock afresh. The caller holds dbEvMu.
func dbTimerStart() {
	dbTimerGen++
	go func(gen int, every time.Duration) {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for range tick.C {
			dbEvMu.Lock()
			if gen != dbTimerGen {
				dbEvMu.Unlock()
				return
			}
			dbTimer.pending = true
			if dbTimer.state == 1 {
				dbEvSignal()
			}
			dbEvMu.Unlock()
		}
	}(dbTimerGen, time.Duration(dbTimerSecs*float64(time.Second)))
}

// dbTimerSwitch is TIMER OFF (0), TIMER ON (1) and TIMER STOP (2).
func dbTimerSwitch(state int) {
	dbEvMu.Lock()
	defer dbEvMu.Unlock()
	switch {
	case state == 0:
		dbTimerGen++ // the clock goroutine sees this and ends
		dbTimer.pending = false
	case dbTimer.state == 0:
		dbTimerStart()
	}
	dbTimer.state = state
	if state == 1 && dbTimer.pending {
		dbEvSignal()
	}
}

// dbEventSleep is the wait of a SLEEP in a program that traps events: it
// ends early if one arrives.
func dbEventSleep(d time.Duration) {
	select {
	case <-dbEvWake: // left from an event already dealt with
	default:
	}
	if dbEvents.Load() != 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-dbEvWake:
	}
}`

const keyEventsRuntime = `// ON KEY(n) GOSUB and KEY(n) ON / OFF / STOP. The keys are F1 to F10 (1 to
// 10), the arrows (11 up, 12 left, 13 right, 14 down) and F11 and F12 (30
// and 31). A key that is trapped goes to its subroutine and is not seen by
// INKEY$.
func dbKeyTrapFor(n int) *dbTrap {
	if !((n >= 1 && n <= 14) || n == 30 || n == 31) {
		panic("KEY(n): n must be 1 to 14, 30 or 31")
	}
	t := dbKeyTraps[n]
	if t == nil {
		t = &dbTrap{}
		dbKeyTraps[n] = t
	}
	return t
}

func dbOnKey(n int, sub func()) {
	dbEvMu.Lock()
	defer dbEvMu.Unlock()
	dbKeyTrapFor(n).sub = sub
}

// dbKeySwitch is KEY(n) OFF (0), KEY(n) ON (1) and KEY(n) STOP (2).
func dbKeySwitch(n int, state int) {
	dbEvMu.Lock()
	defer dbEvMu.Unlock()
	t := dbKeyTrapFor(n)
	if (t.state == 0) != (state == 0) {
		if state == 0 {
			dbKeyArmed.Add(-1)
		} else {
			dbKeyArmed.Add(1)
		}
	}
	if t.state = state; state == 0 {
		t.pending = false
	}
	dbEvSignal() // look at what has been typed already
}

func init() {
	// The scan code of an arrow or function key, and its number in KEY(n).
	numbers := map[byte]int{72: 11, 75: 12, 77: 13, 80: 14, 133: 30, 134: 31}
	for i := 1; i <= 10; i++ {
		numbers[byte(58+i)] = i
	}
	dbKeyTrap = func(key string) bool {
		if len(key) != 2 || key[0] != 0 {
			return false
		}
		dbEvMu.Lock()
		defer dbEvMu.Unlock()
		t := dbKeyTraps[numbers[key[1]]]
		if t == nil || t.state == 0 {
			return false
		}
		t.pending = true
		if t.state == 1 {
			dbEvSignal()
		}
		return true
	}
	dbKeyTyped = func() {
		if dbKeyArmed.Load() > 0 {
			dbEvMu.Lock()
			dbEvSignal()
			dbEvMu.Unlock()
		}
	}
	dbEvScan = func() {
		dbKeyStart()
		for {
			key := dbKeyNext()
			if key == "" {
				return
			}
			if !dbKeyTrap(key) {
				dbKeyQueue = append(dbKeyQueue, key)
			}
		}
	}
}`

// keyboardPatches adapts the other helpers to a program that reads keys:
// INPUT and LINE INPUT take their lines from the same stream of typing that
// INKEY$ takes its keys from, and every way out of the program puts the
// terminal back as it was found.
func keyboardPatches(name, def string) string {
	if name == "InKey" {
		return def
	}
	def = strings.ReplaceAll(def, "bufio.NewScanner(os.Stdin)", "bufio.NewScanner(dbKeyLines{})")
	return strings.ReplaceAll(def, "os.Exit(", "dbKeyExit(")
}

const inKeyRuntime = `// InKey is INKEY$: the key that has been pressed, or "" if none has. An
// arrow or function key is CHR$(0) followed by its scan code, as it was on
// the PC: up is CHR$(0) + "H".
//
// The keyboard is read by a goroutine of its own, which does nothing but
// pass on what was typed; INKEY$ looks at what it has passed on and never
// waits. The same stream feeds INPUT and LINE INPUT (dbKeyLines).
var (
	dbKeyOnce  sync.Once
	dbKeyMu    sync.Mutex             // guards the mode of the terminal
	dbKeyCh    = make(chan byte, 4096) // typed and not yet read
	dbKeyBack  []byte                 // read and put back
	dbKeyQueue []string               // keys worked out and not yet handed over
	dbKeyTTY   bool                   // the keyboard is a terminal
	dbKeyTyped func()                 // told when something has been typed
	dbKeyTrap  func(key string) bool  // takes the keys an ON KEY traps
)

// dbKeyStart begins reading keys. The program's main calls it first thing,
// once every init has run (the event traps hook themselves in from one).
func dbKeyStart() {
	dbKeyOnce.Do(func() {
		if dbKeyTTY = dbTermSave(); dbKeyTTY {
			dbKeyMode(true)
			// Ctrl+C, or being told to stop, must not leave the terminal
			// without echo.
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			go func() {
				<-sig
				dbKeyExit(130)
			}()
		}
		go func() {
			buf := make([]byte, 256)
			for {
				n, err := os.Stdin.Read(buf)
				for _, b := range buf[:n] {
					dbKeyCh <- b
				}
				if n > 0 && dbKeyTyped != nil {
					dbKeyTyped()
				}
				if err != nil {
					close(dbKeyCh)
					return
				}
			}
		}()
	})
}

// dbKeyMode switches the terminal between keys (true) and lines (false).
func dbKeyMode(keys bool) {
	if !dbKeyTTY {
		return
	}
	dbKeyMu.Lock()
	defer dbKeyMu.Unlock()
	if keys {
		dbTermKeys()
	} else {
		dbTermLines()
	}
}

// dbKeyRestore leaves the terminal as the program found it.
func dbKeyRestore() { dbKeyMode(false) }

func dbKeyExit(code int) {
	dbKeyRestore()
	os.Exit(code)
}

// dbKeyByte takes the next byte typed, waiting no longer than wait for it.
func dbKeyByte(wait time.Duration) (byte, bool) {
	if len(dbKeyBack) > 0 {
		b := dbKeyBack[0]
		dbKeyBack = dbKeyBack[1:]
		return b, true
	}
	select {
	case b, ok := <-dbKeyCh:
		return b, ok
	default:
	}
	if wait <= 0 {
		return 0, false
	}
	select {
	case b, ok := <-dbKeyCh:
		return b, ok
	case <-time.After(wait):
		return 0, false
	}
}

// dbKeyNext works out the next key typed: "" if there is none.
func dbKeyNext() string {
	const rest = 25 * time.Millisecond // how long the rest of a key may take
	b, ok := dbKeyByte(0)
	if !ok {
		return ""
	}
	switch {
	case b == 27:
		return dbKeyEscape(rest)
	case dbKeyTTY && b == '\n':
		return "\r" // Enter
	case dbKeyTTY && b == 127:
		return "\b" // Backspace
	case b >= 0xC0:
		// The first byte of a character outside ASCII: fetch the rest of it.
		more := 1
		if b >= 0xE0 {
			more = 2
		}
		if b >= 0xF0 {
			more = 3
		}
		key := []byte{b}
		for ; more > 0; more-- {
			c, ok := dbKeyByte(rest)
			if !ok {
				break
			}
			if c < 0x80 || c >= 0xC0 {
				dbKeyBack = append([]byte{c}, dbKeyBack...)
				break
			}
			key = append(key, c)
		}
		return string(key)
	}
	return string([]byte{b})
}

// dbKeyEscape reads what follows an Esc. A terminal sends an arrow or a
// function key as Esc and a few more characters, all at once; Esc pressed
// by itself has nothing after it.
func dbKeyEscape(rest time.Duration) string {
	b, ok := dbKeyByte(rest)
	if !ok {
		return "\x1b"
	}
	if b != '[' && b != 'O' {
		dbKeyBack = append([]byte{b}, dbKeyBack...)
		return "\x1b"
	}
	seq := ""
	for len(seq) < 8 {
		c, ok := dbKeyByte(rest)
		if !ok {
			break
		}
		seq += string([]byte{c})
		if c >= '@' && c <= '~' {
			break
		}
	}
	if seq == "" {
		return "\x1b"
	}
	var code byte
	if last := seq[len(seq)-1]; last != '~' {
		code = map[byte]byte{'A': 72, 'B': 80, 'C': 77, 'D': 75, 'H': 71, 'F': 79,
			'P': 59, 'Q': 60, 'R': 61, 'S': 62}[last]
	} else {
		n := 0
		for i := 0; i < len(seq) && seq[i] >= '0' && seq[i] <= '9'; i++ {
			n = n*10 + int(seq[i]-'0')
		}
		code = map[int]byte{1: 71, 2: 82, 3: 83, 4: 79, 5: 73, 6: 81, 7: 71, 8: 79,
			11: 59, 12: 60, 13: 61, 14: 62, 15: 63, 17: 64, 18: 65, 19: 66, 20: 67, 21: 68,
			23: 133, 24: 134}[n]
	}
	if code == 0 {
		return "\x1b" // a key the PC keyboard did not have
	}
	return string([]byte{0, code})
}

func InKey() string {
	dbKeyStart()
	if len(dbKeyQueue) > 0 {
		key := dbKeyQueue[0]
		dbKeyQueue = dbKeyQueue[1:]
		return key
	}
	for {
		key := dbKeyNext()
		if key == "" || dbKeyTrap == nil || !dbKeyTrap(key) {
			return key
		}
	}
}

// dbKeyLines is where INPUT and LINE INPUT read from in a program that also
// uses INKEY$: the same typing, a line at a time. While a line is being
// typed the terminal collects and echoes it as usual.
type dbKeyLines struct{}

func (dbKeyLines) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	dbKeyStart()
	dbKeyMode(false)
	defer dbKeyMode(true)
	for n := 0; ; {
		var b byte
		if ok := true; len(dbKeyBack) > 0 {
			b, dbKeyBack = dbKeyBack[0], dbKeyBack[1:]
		} else if b, ok = <-dbKeyCh; !ok {
			if n > 0 {
				return n, nil
			}
			return 0, io.EOF
		}
		p[n] = b
		n++
		// Never past the end of the line: what follows it may be keys.
		if b == '\n' || n == len(p) {
			return n, nil
		}
	}
}
`

const keysHeader = `// Written by the DBasic compiler for a program that uses INKEY$.

`

const keysTermios = `package main

import (
	"os"
	"syscall"
	"unsafe"
)

var dbTermOrig syscall.Termios

func dbTermIoctl(request uintptr, t *syscall.Termios) bool {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), request, uintptr(unsafe.Pointer(t)))
	return errno == 0
}

// dbTermSave notes how the terminal is set, and reports whether the
// keyboard is a terminal at all.
func dbTermSave() bool { return dbTermIoctl(dbTermGet, &dbTermOrig) }

// dbTermKeys makes keys arrive one at a time, without echo. Output is left
// alone, and Ctrl+C still interrupts.
func dbTermKeys() {
	t := dbTermOrig
	t.Lflag &^= syscall.ICANON | syscall.ECHO
	t.Cc[syscall.VMIN] = 1
	t.Cc[syscall.VTIME] = 0
	dbTermIoctl(dbTermSet, &t)
}

// dbTermLines puts the terminal back as it was found.
func dbTermLines() { dbTermIoctl(dbTermSet, &dbTermOrig) }
`

const keysLinux = keysHeader + `//go:build linux

` + keysTermios + `
const (
	dbTermGet = syscall.TCGETS
	dbTermSet = syscall.TCSETS
)
`

const keysBSD = keysHeader + `//go:build darwin || freebsd || netbsd || openbsd || dragonfly

` + keysTermios + `
const (
	dbTermGet = syscall.TIOCGETA
	dbTermSet = syscall.TIOCSETA
)
`

const keysWindows = keysHeader + `//go:build windows

package main

import (
	"os"
	"syscall"
)

var (
	dbTermOrig    uint32
	dbTermSetMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
)

// dbTermSave notes how the console is set, and reports whether the keyboard
// is a console at all.
func dbTermSave() bool {
	return syscall.GetConsoleMode(syscall.Handle(os.Stdin.Fd()), &dbTermOrig) == nil
}

func dbTermMode(mode uint32) bool {
	ok, _, _ := dbTermSetMode.Call(os.Stdin.Fd(), uintptr(mode))
	return ok != 0
}

// dbTermKeys makes keys arrive one at a time, without echo, the arrow and
// function keys as the escape sequences a terminal sends. Ctrl+C still
// interrupts.
func dbTermKeys() {
	const lineInput, echoInput, vtInput = 0x0002, 0x0004, 0x0200
	mode := dbTermOrig &^ (lineInput | echoInput)
	if !dbTermMode(mode | vtInput) {
		dbTermMode(mode) // a console too old for escape sequences
	}
}

// dbTermLines puts the console back as it was found.
func dbTermLines() { dbTermMode(dbTermOrig) }
`

const keysOther = keysHeader + `//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package main

// No way is known to read single keys here: INKEY$ sees what was typed once
// Enter has been pressed.
func dbTermSave() bool { return false }
func dbTermKeys()      {}
func dbTermLines()     {}
`
