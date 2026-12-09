# Changelog

## 0.6.0

The language and compiler are unchanged from 0.5.0; this release is DBtui's.

### DBtui

- **Tools tab.** Components with no face, as VB6 had the Timer and Winsock
  controls: Dialog, FileWatcher, HttpClient, NetCfg, Process, Settings,
  TcpClient, TcpServer, Timer and UdpSocket. A tool goes on a form like a
  widget, shows on the design canvas as a stamp (`◆ Timer timer1`) to select,
  rename and set properties on, has events and helpers, and draws nothing at
  run time. Demos: `examples/tools_demo`, `examples/netcfg_demo`.
- **Extensions.** Users can add their own widgets and tools: a `.dbext`
  manifest plus a `.dbas` template, managed with
  `dbtui ext new|check|install|remove|list`. See `examples/DBtui/EXTENSIONS.md`
  and `examples/ext_demo` (a Stepper widget and a Countdown tool).
- The Widgets and Tools lists in the right pane show a vertical scrollbar
  when they hold more than fits; both scroll with the mouse wheel (the Tools
  list did not scroll at all) and with a click on the scrollbar.

## 0.5.0

The *No* rows of `docs/CONFORMANCE.md` are worked through. The Go table goes
from three to two (writing your own package, and the `//go:` directives
other than embed); the Classic BASIC table from six to three, all three
hardware (graphics, sound, `PEEK`/`POKE`).

Nothing existing changes meaning: every earlier `.out` in the test suite is
unchanged.

### Classic BASIC

- `OPTION IMPLICIT`: in a program that says so, a name first met without a
  declaration is a variable — typed by its suffix (`$ % & ! #`), else by
  `DEFINT` and its relatives, else DOUBLE — and an array used without `DIM`
  has subscripts 0 to 10. Module-level code, each SUB and each FUNCTION have
  their own variables; a name in a `SHARED`, or used by a `DEF FN`, is the
  program's. The default is unchanged: an undeclared name is an error.
  `OPTION EXPLICIT` together with `OPTION IMPLICIT` is refused.
- `INKEY$`: the key pressed, or `""`; arrows and function keys as `CHR$(0)`
  and the scan code. The terminal reads single keys without echo while the
  program runs (output and Ctrl+C untouched), returns to lines around
  `INPUT` / `LINE INPUT`, and is restored on every way out. Standard library
  only — the generated program gets one small Go file per operating system
  beside `main.go`; `dbasic emit -o DIR` writes them all.
- Event trapping: `ON TIMER(n) GOSUB label` with `TIMER ON` / `OFF` /
  `STOP`, and `ON KEY(n) GOSUB label` with `KEY(n) ON` / `OFF` / `STOP`
  (F1–F12 and the arrows). Events are looked for between statements — a
  flag read, emitted only in programs that trap — and the handler runs on
  the main goroutine. `SLEEP n` ends early on an event. `KEY ON` / `KEY OFF`
  are accepted.
- `PRINT` works out `POS(0)`, `CSRLIN` and `INKEY$` after the items before
  them have been printed: `PRINT "abc"; POS(0)` shows 4, not 1. Such a PRINT
  is now generated as more than one call; every other PRINT generates the Go
  it did. A FUNCTION of the program's own that itself prints is still called
  before its line appears.
- A subscript held in a SINGLE or DOUBLE variable is rounded to a whole
  number (it was a Go build error).

### Go

- `//go:embed`: `EMBEDDED name [AS type] FROM "path", …` declares a
  program-wide STRING, BYTES or `embed.FS` filled from files at build time.
  Paths are relative to the program and confined to its directory, as
  `INCLUDE` is (`--allow-external-includes` lifts that for symbolic links).
- cgo: `CGO … END CGO` holds C source, taken as it stands, for
  `IMPORT "C"`. Building needs a C compiler and says so when there is none;
  `--target` cross-builds of such a program are refused. `dbasic fmt` leaves
  the block alone.
- `dbasic emit -o DIR` writes the whole generated program into a directory.

### Security

- The text of a CGO block is the one piece of source that reaches the
  generated Go as other than a quoted string or a sanitised name: it becomes
  line comments above `import "C"`, and cannot be made into anything else
  (`TestCgoBlockCannotLeaveItsComment`). It is C that is compiled at build
  time; see the README's Security / Trust Model.
- `EMBEDDED` paths go into the Go quoted, and files from outside the project
  directory are refused (`TestEmbedPatternCannotCarryCode`,
  `TestCopyEmbedsStaysInTheProject`).
- A small hostile file could hang or crash `check`, `fmt` and the LSP:
  nesting a few hundred thousand levels deep overflowed the stack, and some
  bracket shapes made the parser re-read the same text an exponential number
  of times (60 brackets would never finish). Nesting deeper than 500 levels
  is now an error, the re-reading is gone, a long CGO block is found in
  linear time, and an error message shows at most 240 characters of its line
  (`TestDeepNestingIsAnErrorNotACrash`, `TestNestedTriesDoNotDoubleTheWork`,
  `TestErrorsOnALongLineStaySmall`).
- `dbasic fmt` indents at most 100 levels; unclosed blocks made output grow
  as the square of the input (`TestUnclosedBlocksDoNotBlowUpTheOutput`).
- The LSP refuses a message whose Content-Length is over 64 MB instead of
  allocating it (`TestHugeContentLengthIsRefused`).
- Diagnostics escape control characters and bidirectional overrides, so a
  file's text cannot send escape sequences to the terminal
  (`TestTermSafeDisarmsEscapes`).
- An import path that starts with `-` is refused, so a pinned
  `IMPORT "path@version"` cannot become an option to `go get`
  (`TestImportPathCannotBeAnOption`).
- Embedding stops after 100,000 files (links that fan out could name one
  file millions of times), and neither the embed copy nor `emit -o DIR`
  writes through a symbolic link (`TestCopyEmbedsIsBounded`,
  `TestWriteGeneratedRefusesLinks`).
- Temporary build directories are removed on every exit, including failed
  builds and programs that exit non-zero.
- A method or function literal whose bracketed result list is cut off by
  the end of the file (an open `/*` can swallow the rest) no longer hangs
  the parser: it went round forever adding an error each time, until the
  machine ran out of memory (`TestResultListCutOffByEndOfFile`).
- The tests that rely on symbolic links skip where links do not really work
  — Wine reports one made but makes something else.

### Still No, and why

- Writing your own package: the runtime behind PRINT, INPUT and files is
  written into each generated file and keeps its state there, so a second
  package would have a second, disagreeing copy; and the analyzer cannot yet
  see into a package's declarations. The row in `docs/CONFORMANCE.md` has
  the detail.
- `//go:build`, `//go:generate`, function pragmas; graphics, sound,
  `PEEK`/`POKE`.

## 0.4.0

The Go side of the language is filled in: of the 148 rows of the Go table in
`docs/CONFORMANCE.md`, three are left at *No* (writing a package of your
own, cgo, `//go:` directives). The classic side is filled in too: of the 131
rows of the Classic BASIC table, six are left at *No*, each by design and
each saying why and what to use (undeclared variables, `INKEY$`, graphics,
sound, event trapping, `PEEK`/`POKE`).

Nothing existing changes meaning except the things under **Changed
behaviour**. DBtui generates the same Go as before, byte for byte; the other
examples differ only in the helper behind PRINT, which now also keeps count
of the row for `CSRLIN`.

### Classic BASIC

- Run-time error trapping: `ON ERROR GOTO label` now catches the errors of
  classic BASIC — a missing file in `OPEN` (53), `READ` past the DATA (4), a
  whole-number division by zero (11), a subscript out of range (9),
  `ERROR n`, an `ERROR` handed back by a call — with `RESUME`, `RESUME
  NEXT`, `RESUME label`, `ERR`, `ERL`, `ON ERROR GOTO 0` and `ON ERROR
  RESUME NEXT`. `RESUME NEXT` works inside loops and IF blocks. Whole
  statements are guarded, not the condition of an IF or a loop; the limits
  are listed under "Run-time errors" in the language reference. `ONERR GOTO`
  and `ONERR GOFUNC` are unchanged and bring none of this in.
- Array bounds: `DIM a(1 TO 10)`, `DIM t(-5 TO 5)`, a bound for each
  subscript; `LBOUND`/`UBOUND` report them; `UBOUND(a, 2)`; `REDIM a(1 TO n)`.
- Fixed-length strings, `STRING * n`: variables, array elements and TYPE
  fields, padded or cut on every assignment.
- Arrays inside a TYPE: `scores(1 TO 5) AS INTEGER`.
- RANDOM and BINARY files: `OPEN … FOR RANDOM AS #n LEN = size`, `FOR
  BINARY`, `GET`, `PUT`, `FIELD` with `LSET`/`RSET`, `SEEK` (statement and
  function), `LOF`, `LOC`, `INPUT$(n, #f)`, `MKI$`/`MKL$`/`MKS$`/`MKD$` and
  `CVI`/`CVL`/`CVS`/`CVD`. Records use QuickBASIC's layout on disk.
- The oldest `OPEN`: `OPEN "I", #1, "file"`.
- `NAME old AS new`, `KILL` (with patterns), `CHDIR`, `FILES`.
- `DEFINT`, `DEFLNG`, `DEFSNG`, `DEFDBL`, `DEFSTR` for names declared
  without a type; `COMMON` (as `DIM SHARED`).
- The `&` (LONG) suffix on names, type suffixes on numbers (`10%`, `100&`,
  `2.5!`, `3#`), and the `D` exponent (`1D+2`).
- `SUB name` and `FUNCTION name%` with no brackets; `SUB name STATIC`;
  the long `DEF FN … END DEF` with `EXIT DEF`; `NEXT j, i`.
- `MOD` on fractional operands (rounded first); `EQV` and `IMP` (logical);
  the statement `MID$(s$, start, count) = text$`.
- `WRITE` to the screen; `LPRINT` and `LPRINT USING` (to standard error);
  `POS(0)`, `CSRLIN`, `WIDTH`, `VIEW PRINT`; `INPUT$(n)`; `SLEEP` with no
  time (waits for Enter).
- `SHELL "command"` as a statement shows what the command prints; `ENVIRON
  "NAME=value"`; `COMMAND$`; `CHAIN "program"` and `RUN "program"` (a
  program that has been built); `CLEAR`, `TRON`, `TROFF` and `FRE` are
  accepted.
- `'$INCLUDE: 'file'` is `INCLUDE "file"`, with the same confinement to the
  project directory; `'$DYNAMIC` and `'$STATIC` are accepted.
- `rec.scores(3)`: brackets after a field that is a list or an array pick an
  element, as they do after a variable.
- `dbasic fmt` keeps all of the above as written, indents `DEF FN … END DEF`,
  closes two loops at `NEXT j, i`, and leaves `'$INCLUDE: 'file'` in the
  shape the metacommand needs.

### Go notation

- Literals with a written-out type: maps (`MAP OF STRING TO INTEGER{"a": 1}`),
  fixed-size arrays (`[3]INTEGER{1, 2, 3}`, `[...]STRING{"a", "b"}`,
  `[5]INTEGER{1: 10}`), generic types (`Pair OF (STRING, INTEGER){Key: "k",
  Value: 1}`), and named map types with any keys (`url.Values{"q": xs}`,
  `template.FuncMap{"up": f}`). They may run over several lines and end with
  a comma, as a `[]T{...}` literal now may too.
- Structs with no name: `TYPE{X AS INTEGER, Y AS STRING}` as a type, and
  with a second pair of braces as a literal.
- `TYPE A = B` declares an alias (another name for the same type).
- `EMBED POINTER TO T`; an embedded type can be named in a literal and
  reached as a field (`Car{Engine: e}`, `car.Engine`).
- Type sets: `INTEGER OR ~DOUBLE` on a line of an INTERFACE, or after `AS`
  in a type parameter.
- Complex numbers: `COMPLEX64`, `COMPLEX128`, `Complex(re, im)`, `Real(z)`,
  `Imag(z)`.
- Method expressions: `Account.Deposit` is the method as a function taking
  the receiver first.
- A method may be named after any reserved word (`Next`, `Select`, `Print`,
  `End` ...), as Go interfaces often require.
- Full slice expressions `a[lo:hi:max]`; conversion to a pointer type
  `(POINTER TO T)(p)`; unary `+`.
- `x MOD= n` (also `x %= n`), `x <<= n`, `x >>= n`, `x++`, `x--`;
  `BitAndNot(a, b)`.
- `EXIT FOR label`, `EXIT WHILE label`, `EXIT DO label`, `CONTINUE label`:
  the label on the line before a loop names it.
- `FALLTHROUGH` at the end of a CASE.
- `FOR EACH v IN seq` over a one-value iterator (Go's `iter.Seq`): a DBasic
  function type, a value declared `iter.Seq OF T`, or one of the standard
  library's iterator functions called in place.
- `CLEAR(m)` (Go's `clear`); `Println(...)` (Go's `println`).
- Block comments `/* ... */`; digit separators (`1_000_000`); hexadecimal
  floats (`0x1p4`); character literals `RUNE("a")` and `BYTE("a")`.
- `IMPORT . "pkg"` (dot import); several blank imports no longer displace
  one another.
- Go's named map types can be indexed: `h["Accept"]` on an `http.Header`.
- `NEW(INTEGER)` and the other built-in type names.

### Fixed

- `-(-x)` was emitted as `--x`, which Go refuses.
- A FOR counter that the loop created was unknown after `NEXT`; it now stays,
  as the reference always said.
- A type with an `Error() AS STRING` method was not accepted where an ERROR
  is wanted (`RETURN @MyErr{...}`, `DIM e AS ERROR = ...`).
- `DIM f AS SUB(INTEGER) = obj.Method` was refused for a SUB method.
- Two analyzers created at the same moment raced on the table of built-in
  names (`fatal error: concurrent map read and map write`).
- A line number in front of the line that closes a block (`30 NEXT`,
  `40 WEND`, `70 END IF`, `180 CASE ELSE`, `90 END SUB`) was refused as
  "NEXT without FOR". Such a line is now a label like any other, so
  `GOTO 30` jumps to the end of the loop's body.
- An `INCLUDE` line inside a block comment is not expanded.
- `SLEEP` with no argument generated Go that did not build.
- `d = 1D+2` was read as `d + 2` and then refused by Go.
- `STRING * 4` in a TYPE was accepted and ignored.
- A SUB named after a soft keyword and called without brackets (`Explicit
  v`) lost its argument.
- A FOR counter the loop created inside an IF or another loop passed the
  analyzer and was then unknown to Go after the block ended.
- `dbasic fmt`: a line of a literal that runs over several lines is indented;
  `FOR EACH v IN []T{...}`, a field named after a type word (`bytes AS
  INTEGER`), a method named after a reserved word, and a function type
  inside a function type (`FUNCTION(FUNCTION(T) AS BOOLEAN)`) are left as
  written.

### Changed behaviour

- `n / 2.0`, with `n` a whole-number variable, is now a division of
  fractions (3.5 for n = 7), as the reference says: a fraction written on
  either side of `/` gives a fraction. It used to divide whole numbers.
  `n / 2` is unchanged.
- `CONST name AS T = value` now makes a constant *of type T* when T is a
  type of your own, a Go type, or a sized type such as `BYTE` or `UINT16`.
  (With `INTEGER`, `LONG`, `SINGLE`, `DOUBLE`, `STRING` and `BOOLEAN` it
  is as before.) A typed constant has its type's methods; it no longer
  silently becomes another number type where Go would object.

- `ON ERROR GOTO label` (that spelling) is no longer just another way to
  write `ONERR GOTO`: it traps run-time errors, and its handler is lifted
  out of the routine the way a GOSUB subroutine is. A handler that ends
  without a `RESUME` still ends the routine, so programs that used it as
  `ONERR GOTO` behave as before — but the handler's label must be at the
  outer level of its routine, and a `GOTO` from outside to a label *inside*
  the handler no longer builds. Write `ONERR GOTO` for the old, plain form.
- `SHELL "command"` as a statement now shows the command's output. It used
  to be a call of the `Shell` function with the result thrown away, so
  nothing was seen. `Shell("command")`, with brackets, is still the function.
- A failed `OPEN`, a `READ` past the DATA and the other classic run-time
  errors stop the program with the same messages as before, but are now
  errors with numbers that `ON ERROR GOTO` can catch.
- `a& + b` is now the LONG variable `a&` plus `b`; it used to join `a` to
  `+b`. `a & b`, `a&b` and `a&"text"` still join.
- New built-in names: `Err`, `Erl`, `Pos`, `CsrLin`, `LOF`, `LOC`, `Seek`,
  `Kill`, `ChDir`, `Files`, `Chain`, `Run`, `Command`, `Fre`, `Width`,
  `MKI`/`CVI` and family, and a few behind statements (`RenameFile`,
  `SeekFile`, `ShellRun`, `ViewPrint`, `SleepKey`, `SetEnvPair`,
  `RaiseError`, `InputChars`, `LSetStr`, `RSetStr`). As always, a variable,
  SUB or FUNCTION of your own with one of these names is used instead.

## 0.3.0

The compiler now runs classic BASIC as it was written and reaches the parts
of Go it could not before. Existing programs build unchanged except where
noted under **Changed behaviour** — read that list before upgrading.

### Classic BASIC

- A program may simply start at the top; `SUB Main` is no longer required.
  Variables declared at that level are visible to every routine.
- Line numbers, `GOTO`, `GOSUB`…`RETURN`, `ON n GOTO/GOSUB`, `IF x THEN 100`,
  `IF x GOTO label`, `END`/`STOP`/`SYSTEM`.
- Colons between statements; `?` for `PRINT`.
- `PRINT` separators (`;` and `,`), `TAB`, `SPC`, `PRINT USING`.
- `INPUT` of several values into typed variables, with `?Redo from start`.
- `DATA`, `READ`, `RESTORE`.
- `OPEN`, `PRINT #`, `WRITE #`, `INPUT #`, `LINE INPUT #`, `EOF`, `CLOSE`,
  `FreeFile`.
- `DIM a(10)`, grids (`DIM b(7, 7)`), `a(i)` subscripts, `UBOUND`/`LBOUND`,
  `ERASE`, `REDIM` without repeating the type.
- `name$`, `count%`, `total#`, `ratio!` suffixes; `LEFT$`, `MID$`, `CHR$`,
  `STRING$`, `DATE$`, `TIME$` and the rest; `RND` and `TIMER` without brackets.
- `DEF FN`, `SWAP`, `RANDOMIZE`, `CLS`, `LOCATE`, `COLOR`, `BEEP`, `SLEEP`.
- A FUNCTION's result may be set by assigning to its name; a SUB may be
  called without brackets; `BYREF` works, before the name or after the type.
- `DIM a, b AS INTEGER`; `DIM total = 0`; `CONST A = 1, B = 2`.
- `SELECT CASE` ranges (`CASE 1 TO 5`) and comparisons (`CASE IS > 9`).
- `x += 1`, `-=`, `*=`, `/=`, `&=`; `a, b = b, a`.
- Names are no longer case-sensitive.
- Most reserved words can be used as names (`step`, `type`, `base`,
  `json.Marshal`, …).

### Go

- `INTERFACE … END INTERFACE`, `ENUM … END ENUM`.
- Function types (`FUNCTION(INTEGER) AS STRING`), variadic parameters
  (`xs AS ...INTEGER`), generic routines (`FUNCTION Largest(OF T)(…)`),
  generic types (`TYPE Stack(OF T)`), named types (`TYPE Celsius AS DOUBLE`).
- `FOR EACH` over lists, maps, strings, channels and counts.
- `SELECT TYPE` (type switch) and a channel `SELECT`.
- `v, ok = m[key]`; `<<` and `>>`; hex, octal and binary literals.
- Go's sized number types (`BYTE`, `RUNE`, `UINT16`, `INT64`, …), fixed
  arrays `[N]T`, conversions `[]BYTE(s)`, `DOUBLE(n)`.
- Struct tags; fields written `Name AS STRING`; embedding of your own types.
- `IMPORT "path@version"` pins a module version.

### Fewer surprises

- Numbers of different types mix: `n * 1.5`, an INTEGER stored in a DOUBLE,
  an INTEGER argument for a DOUBLE parameter. `&` turns numbers into text.
- A condition may be a number. A variable that is never used is not an error.
- `EXIT FUNCTION` and reaching `END FUNCTION` without a `RETURN` are valid.
- A second `DIM` of the same name in a different block works.
- Methods of your own types are type-checked like functions.
- Clearer messages for unclosed blocks (`expected NEXT before END SUB`,
  `NEXT without FOR`), unknown labels and misplaced statements.

### Tools

- `dbasic` accepts flags before or after the file name.
- `dbasic run prog.dbas -- args` passes arguments to the program, and the
  program now runs in your current directory (it used to run in a temporary
  one, so files it opened by relative name were not found).
- `Shell` and `ShellStart` use `cmd /C` on Windows.
- `dbasic fmt`: handles all new syntax, keeps indentation inside comments,
  keeps `[]INTEGER{…}` and `Point{…}` tight, indents lambda bodies, no
  longer upper-cases names such as `json` in `json.Marshal`.
- `dbasic doc` documents interfaces and enums.
- `dbasic-lsp`: outline entries and go-to-definition point at the right
  column; a clean file publishes an empty diagnostics list rather than
  `null`; analysis no longer crashes on half-typed code; interfaces and
  enums appear in the outline.

### Security

- An `IMPORT` path must look like a Go package path, every name written into
  the generated Go is restricted to name characters, and a type name must be
  a name — source text cannot become Go code.
- `INCLUDE` confinement follows symbolic links.
- The source file name is sanitised before it is written into `//line`
  comments.

### Changed behaviour

- **`PRINT a; b` prints the two with nothing between them**, and `,` moves
  to the next 14-column zone. Both used to insert one space. Put the spaces
  in your strings: `PRINT "Total: "; n`.
- **`DIM a(10)` has eleven elements**, subscripts 0 to 10 (ten, 1 to 10,
  under `OPTION BASE 1`). It used to have ten. `REDIM` follows the same rule.
- `Int(x)` rounds down (`Int(-3.5)` is −4); `Fix` truncates.
- `NOT a = b` is `NOT (a = b)`; `-2 ^ 2` is −4; `&` binds looser than `+`.
- `LET x = …` on a variable that already exists assigns to it instead of
  creating a second one.
- A statement outside every routine, in a program that has `SUB Main`, is
  now an error; it used to be silently ignored.
- `docs/language_reference.md` is now `docs/QUICK_REFERENCE.md` (the two
  reference files differed only by case and collided on Windows and macOS).
