# DBasic Conformance

DBasic says it is compatible with Go and compatible with classic BASIC. This
document is the measurement of that claim, feature by feature. It walks the
Go language specification and the QBasic / QuickBASIC 4.5 statement and
function list, and for each item gives the DBasic spelling, a status, and
the evidence.

The evidence is executable. Every program named in the tables lives in
`pkg/codegen/testdata/conformance/` with its expected output beside it, and
`TestConformance` (`pkg/codegen/conformance_test.go`) compiles each one to a
native binary, runs it and compares what it prints:

```bash
GOWORK=off go test ./pkg/codegen -run TestConformance
```

- **Yes** — there is a direct spelling and it behaves as the original does.
  A program in the suite exercises it.
- **Different** — it works, but through another construct or with different
  behaviour. The row says how, and a program exercises the DBasic form.
- **No** — not available. The row gives the error the compiler (or the Go
  build behind it) reports. A construct that fails cannot be in a suite that
  has to pass, so these were measured by hand with `dbasic run`.

A handful of rows rest on a measurement outside the suite — because it needs
the network, or is itself a failure — and each one says so.

Measured against the compiler on branch `dbasic-0.3.0`, with Go 1.24.
Two Go rows depend on the Go toolchain that does the build rather than on
DBasic: ranging over an integer needs Go 1.22 and ranging over a function
needs Go 1.23 (an older toolchain reports `cannot iterate over seq`). The
test gives each program a `go.mod` naming the toolchain it is running under,
which is what `dbasic build` gets from `go mod init`.

## Summary

| | Yes | Different | No | Rows |
|---|---|---|---|---|
| Go | 92 | 23 | 32 | 147 |
| Classic BASIC | 69 | 21 | 38 | 128 |

**Go.** The core of the language is there: every type except complex
numbers and anonymous structs, methods, interfaces, embedding, generics,
closures, defer / panic / recover, goroutines, channels and select, and the
standard library called directly with DBasic code passed in as callbacks and
DBasic types satisfying Go interfaces. What is missing is mostly notation —
literals for maps and arrays, `iota`, three-index slices, labelled break,
`fallthrough`, `x++`, the compound operators beyond `+= -= *= /=`, type
aliases, dot imports — plus cgo and the ability to write a package of your
own. "Uses all Go packages" holds for calling them; it does not hold for the
corners listed under *No* (indexing a named Go map type, a one-value
iterator in `FOR EACH`, an interface whose method is named like a reserved
word).

**Classic BASIC.** Structured programs and plain line-numbered ones both
carry over: declarations, arrays, records, every form of IF / SELECT CASE /
FOR / WHILE / DO, GOTO and GOSUB, SUB / FUNCTION / DEF FN, DATA, PRINT and
PRINT USING, INPUT, the string and maths functions, and sequential files.
What does not carry over is everything tied to the PC of the time — graphics,
sound, INKEY$, PEEK/POKE, random-access files, event trapping — and the
run-time error model (`RESUME`, `ERR`).

### Deliberate departures

These are design decisions, not gaps. Where `LANGUAGE_REFERENCE.md` ("Coming
from Classic BASIC") gives the reason, it is quoted.

| Departure | Reason given |
|---|---|
| Variables must be declared | "A misspelt name is an error, not a new variable holding zero." |
| `/` on two whole numbers gives a whole number | "as in Go" — `7 / 2` is 3; write `7 / 2.0` or `DOUBLE(a) / b` |
| `AND` `OR` `XOR` `NOT` are logical, not bitwise | "a number counts as true if it is not zero. For bits use `BitAnd`, `BitOr`, `BitXor`, `BitNot`." |
| Numbers print with no padding | "put the spaces in your strings" |
| A GOSUB subroutine sits at the outer level of its routine; GOTO cannot enter a block | "rules, which come from the Go underneath" |
| `ON ERROR GOTO` does not trap run-time errors; no `RESUME`; no TRY/CATCH | "Errors are values handed back by the call that failed." |
| No `INKEY$`, `SCREEN`, `PSET`, `LINE`, `PLAY` | "Not built in. For single keypresses and full-screen text use the Charm packages; for graphics and sound, Ebitengine." |
| No `DIM a(1 TO 10)` | none given — "use `DIM a(10)` or `OPTION BASE 1`" |
| No fixed-length strings or random-access files | "use `encoding/json`, `encoding/binary` or a database package" |
| Names are case-insensitive (Go's are not) | BASIC's rule; names from Go packages keep Go's case |
| `&` joins strings and `^` raises to a power, so Go's bit operators are functions | BASIC's operators come first |
| Parameters are passed by value unless marked `BYREF` | none given; it is Go's rule |
| INTEGER is 64-bit | it is Go's `int` |

### Defects found while measuring

Not design: each of these is the compiler accepting something and then
getting it wrong, or contradicting its own reference. They are recorded in
the tables above and collected here because each looks like a small fix.

| What was written | What happened |
|---|---|
| `PRINT -(-x)` | emitted as `--x`: `syntax error: unexpected --, expected expression` |
| `n / 2.0` with `n` an INTEGER variable | integer division (3 for n = 7); LANGUAGE_REFERENCE.md says a fraction on either side gives a fraction |
| `FOR i = 1 TO 3 … NEXT` then `PRINT i`, `i` not DIMmed | `undefined: i`; LANGUAGE_REFERENCE.md says the counter "is then still there" |
| `SLEEP` with no argument | `Sleep is not defined` from the Go build |
| `TYPE Alias = INTEGER` | not rejected: `invalid recursive type: Alias refers to itself` |
| `CONST Monday AS Weekday = 1` | the type is dropped; the Go constant is untyped |
| `DIM d AS DOUBLE : d = 1D+2` | not rejected: `(d + 2) (value of type float64) is not used` |
| `nm AS STRING * 4` in a TYPE | accepted and ignored |
| `RETURN @MyErr{…}` from a `FUNCTION … AS ERROR` | `cannot return POINTER TO MyErr as ERROR`, though the type has an `Error` method |
| `DIM f AS SUB(INTEGER) = acc.Add` (Add is a SUB method) | `cannot assign FUNCTION(INTEGER) AS () to SUB(INTEGER)` |
| `FOR EACH v IN seq` with a one-value iterator | two loop variables emitted; Go refuses |
| `[3]INTEGER{1, 2, 3}` | emitted as a slice literal |
| `NEW(INTEGER)` | emitted as `new(INTEGER)` |
| `EMBED POINTER TO Inner` | emitted with `POINTER` in the Go |
| `h["A"]` on an `http.Header` | `array index must be integer` |
| `Explicit v` — a SUB named `Explicit`, called without brackets | emitted as `Explicit()` followed by `v`: `too few arguments passed to Explicit` |
| `SHELL "echo hi"` as a statement | compiles, runs the command, shows nothing |
| the first two `analyzer.New()` calls made at the same moment | `fatal error: concurrent map read and map write` (the built-in name table is filled without a lock); seen running `go test -run TestConformance` alone, and worked around in the test |

## Go

Ordered as the Go specification is. "The same" in the DBasic column means
the Go spelling is used unchanged.

### Lexical elements

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Line comments `//` | `'` or `REM` | **Different** | Spelled the BASIC way. `basic_program_structure` |
| Block comments `/* */` | — | **No** | `DIM x AS INTEGER = 5 /* c */` → `unexpected token: *` |
| Statements end at a newline; `;` separates | newline; `:` separates; trailing `_` continues | **Different** | No semicolon insertion to think about. `basic_program_structure` |
| Identifiers are case-sensitive | DBasic names are case-insensitive; Go package names keep Go's case | **Different** | `Total` and `total` are one variable. `basic_program_structure`, `go_packages` |
| Integer literals: decimal, `0x`, `0o`, `0b` | `42`, `0xFF`, `0o17`, `0b101` (also `&HFF`, `&O17`, `&B101`) | **Yes** | `go_types_basic` |
| Digit separators `1_000` | — | **No** | `undefined: _000` |
| Floating-point literals, exponents | `3.14`, `1e3`, `2.5e-3` | **Yes** | `go_types_basic` |
| Hexadecimal float literals `0x1p4` | — | **No** | `undefined: p4` |
| Imaginary literals `2i` | — | **No** | No complex numbers at all (see complex types) |
| Rune literals `'a'` | `RUNE(97)`, `RUNE(Asc("a"))` | **No** | `'` begins a comment: `DIM r AS RUNE = 'a'` → `unexpected token: COMMENT` |
| Interpreted string literals with `\n \t \" \\ \u` | `"..."` (a quote may also be doubled: `""`) | **Yes** | `go_types_basic` |
| Raw string literals | `` `...` `` | **Yes** | `go_types_basic` |

### Constants

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Untyped constants, constant expressions | `CONST Limit = 10`, `CONST MB = KB * KB` | **Yes** | `go_constants_operators` |
| Arbitrary-precision constant arithmetic | `CONST Wide = 1 << 100` … `Wide >> 98` | **Yes** | `go_constants_operators` |
| Typed constants `const x T = v` | `CONST x AS T = v` | **Different** | Accepted, but the Go constant is emitted untyped, so `CONST Monday AS Weekday = 1` then `Monday.Tomorrow()` fails: `Monday.Tomorrow undefined (type untyped int has no field or method Tomorrow)`. Assign it to a `DIM … AS Weekday` first. `go_constants_operators` |
| `const ( … )` blocks and `iota` | `ENUM Name … END ENUM` | **Different** | ENUM numbers from 0, each one more than the last, with explicit values allowed; there is no `iota` expression (`1 << iota`). `CONST (` → `expected IDENT, got ( instead`. `go_constants_operators` |

### Types

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `bool` | `BOOLEAN` | **Yes** | `go_types_basic` |
| `int`, `int8`…`int64`, `uint`…`uint64`, `uintptr`, `byte`, `rune` | `INTEGER`/`INT`, `INT8`…`INT64` (`LONG`), `UINT`…`UINT64`, `UINTPTR`, `BYTE`, `RUNE` | **Yes** | Including Go's wrap-around on overflow. `go_types_basic` |
| `float32`, `float64` | `SINGLE`/`FLOAT32`, `DOUBLE`/`FLOAT64` | **Yes** | `go_types_basic` |
| `complex64`, `complex128` | — | **No** | `unknown type: COMPLEX128` |
| `string` (immutable bytes, UTF-8) | `STRING` | **Yes** | `Len` counts bytes, `s[i]` is a byte, `s[a:b]` slices bytes. `go_types_basic` |
| `[]byte(s)`, `[]rune(s)`, `string(b)`, `string(r)` | `[]BYTE(s)`, `[]RUNE(s)`, `STRING(b)`, `STRING(r)` | **Yes** | `go_types_basic` |
| Array types `[N]T` (values, comparable, nested) | `[N]T` | **Yes** | `go_arrays_slices` |
| Slice types `[]T` | `[]T` | **Yes** | `go_arrays_slices` |
| Struct types | `TYPE Name … END TYPE` | **Yes** | `go_structs_pointers` |
| Anonymous struct types `struct{…}` | — | **No** | `DIM v AS STRUCT` → `unknown type: STRUCT`. Every struct type has a name. |
| Struct tags | a backtick string after the field's type | **Yes** | Read by `encoding/json`. `go_structs_pointers` |
| Embedded fields (struct in struct, Go type in struct) | `EMBED T`, `EMBED pkg.T` | **Yes** | Fields and methods are promoted. `go_structs_pointers` |
| Embedded pointer `*T` | — | **No** | `EMBED POINTER TO Inner` generates Go that does not build: `POINTER is not defined` |
| Pointer types `*T`, `**T` | `POINTER TO T` | **Yes** | `go_structs_pointers` |
| Function types | `FUNCTION(T1, T2) AS R`, `FUNCTION(T) AS (R1, R2)`, `SUB(T)` | **Yes** | `go_functions_closures` |
| Interface types (method sets) | `INTERFACE … END INTERFACE` | **Yes** | `go_methods_interfaces` |
| Embedded interfaces | `EMBED Other`, `EMBED io.Reader` inside an INTERFACE | **Yes** | `go_methods_interfaces` |
| `any` / `interface{}` | `ANY` | **Yes** | `go_methods_interfaces` |
| Type-set interfaces (`~int \| float64`) | — | **No** | `INTEGER \| DOUBLE` in an INTERFACE → `unexpected INTEGER inside INTERFACE`. Use a Go constraint such as `cmp.Ordered`. |
| Map types | `MAP OF K TO V` | **Yes** | Any comparable key, any value type. `go_maps` |
| Channel types, incl. `<-chan T` and `chan<- T` | `CHAN OF T`, `RECEIVE CHAN OF T`, `SEND CHAN OF T` | **Yes** | `go_concurrency` |
| Type definitions `type T U` | `TYPE T AS U` | **Yes** | A new type that can carry methods. `go_constants_operators`, `go_methods_interfaces` |
| Alias declarations `type T = U` | — | **No** | `TYPE Alias = INTEGER` is mis-read rather than rejected: `invalid recursive type: Alias refers to itself` (and `no Main() sub found`) |
| Zero values | the same | **Yes** | `go_types_basic` |

### Generics

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Generic functions, type inference | `FUNCTION F(OF T AS Constraint)(args) AS T` | **Yes** | `go_generics` |
| Several type parameters | `(OF T, U)` | **Yes** | `go_generics` |
| Constraints: `any`, `comparable`, a Go constraint, a method-set interface | `ANY`, `COMPARABLE`, `cmp.Ordered`, a DBasic `INTERFACE` | **Yes** | `go_generics` |
| Explicit instantiation `F[T](…)` | `F(OF T)(…)`, `pkg.F(OF []INTEGER)(…)` | **Yes** | `go_generics` |
| Generic types and their methods | `TYPE Stack(OF T)`, used as `Stack OF INTEGER`, `Pair OF (STRING, INTEGER)` | **Yes** | `go_generics` |
| Composite literal of a generic type `Tree[string]{…}` | `DIM t AS Tree OF STRING`, then set the fields | **No** | `@Tree OF STRING{Val: "l"}` → `unexpected token: OF` |
| Instantiating Go's generic types | `atomic.Pointer OF Settings` | **Yes** | `go_generics` |

### Declarations and scope

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `var x T`, `var x T = v`, `var x = v`, several at once | `DIM x AS T`, `DIM x AS T = v`, `DIM x = v`, `DIM a, b AS T` | **Yes** | Every program in the suite |
| Short variable declaration `x := v` | `DIM x = v` or `LET x = v` | **Different** | A declaration statement rather than an operator. `go_functions_closures`, `basic_program_structure` |
| Unused variables are an error | they are allowed | **Different** | The compiler adds `_ = name`. An unused IMPORT is still Go's error (`"sort" imported and not used`). `go_statements` |
| Block scope | a `DIM` inside IF / loop / CASE ends with that block | **Yes** | `go_statements` |
| Shadowing an outer variable in an inner block | — | **Different** | An inner `DIM x` of an existing name does not make a new variable: it assigns to the outer one, and must have the same type (`symbol already defined: inner (cannot rebind with different type)` — this applies between sibling blocks too). `go_statements` |
| Blank identifier `_` | `_` | **Yes** | `go_functions_closures` |
| Package-level variables initialised by expressions | top-level `DIM x AS T = F()` | **Yes** | `go_functions_closures` |
| `init` functions | `SUB init()` | **Yes** | Runs before Main. `go_functions_closures` |
| Function declarations, multiple results | `FUNCTION F(a AS T) AS (R1, R2)`, `SUB` | **Yes** | `go_functions_closures` |
| Named results | the function's own name | **Different** | Every FUNCTION has one implicit named result, set with `RETURN v` or `FuncName = v`; results cannot be given names of their own, and a deferred closure cannot change the result. `basic_procedures` |
| Variadic parameters, spread `xs...` | `nums AS ...INTEGER`, `F(xs...)` | **Yes** | `go_functions_closures` |
| Methods with value and pointer receivers | `FUNCTION (r AS T) M()`, `SUB (r AS POINTER TO T) M()` | **Yes** | `go_methods_interfaces` |
| A method named like a reserved word (`Next`, …) | — | **No** | `FUNCTION (d AS Weekday) Next()` → `expected IDENT, got NEXT instead`. *Calling* such a Go method (`rows.Next()`) is fine; *declaring* one is not, so a Go interface that requires it cannot be implemented. |
| Declaring your own packages | `INCLUDE "file.dbas"` | **No** | A program is always one `package main`; INCLUDE pastes source in. There is no way to write an importable package. |

### Expressions

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Struct literals, keyed and positional; `&T{…}` | `Point{X: 1, Y: 2}`, `Point{1, 2}`, `@Point{…}` | **Yes** | `go_structs_pointers` |
| Slice literals | `[]INTEGER{1, 2, 3}`, `[]ANY{1, "s"}`, `[]POINTER TO T{…}` | **Yes** | `go_arrays_slices`, `go_statements` |
| Elided inner types `[][]int{{1, 2}}` | `[][]INTEGER{[]INTEGER{1, 2}}` | **Different** | The inner type must be written out; `{{1, 2}}` → `expected string key in JSON object`. `go_arrays_slices` |
| Array literals `[3]int{…}`, `[...]int{…}` | `DIM a AS [3]INTEGER`, then assign | **No** | `[3]INTEGER{1, 2, 3}` is emitted as a slice literal: `cannot use []int{…} ([]int) as [3]int` |
| Map literals `map[K]V{…}` | `DIM m AS MAP OF K TO V`, then assign; `{"k": v}` for a `JSON` (`map[string]any`) | **No** | `MAP OF STRING TO INTEGER{"a": 1}` → `unexpected token: OF`; `template.FuncMap{"k": v}` → `expected field name in struct literal`. The JSON literal is proved by `go_maps` |
| Function literals, closures capturing by reference | `FUNCTION(…) AS T … END FUNCTION`, `SUB(…) … END SUB` | **Yes** | `go_functions_closures` |
| Loop variable captured per iteration (Go 1.22) | `FOR EACH` yes; `FOR i = …` no | **Different** | A `FOR` counter is one variable for the whole loop, so closures made in it all see its final value (`40 40 40`); `FOR EACH` variables are per pass (`10 20 30`). `go_functions_closures` |
| Selectors, automatic pointer dereference | `p.Field`, `p.Method()` | **Yes** | `go_structs_pointers` |
| Method values `v.Method` | `DIM f = v.Method` | **Yes** | With the type left to inference. Naming it fails for a SUB method: `DIM f AS SUB(INTEGER) = acc.Add` → `cannot assign FUNCTION(INTEGER) AS () to SUB(INTEGER)`. `go_functions_closures` |
| Method expressions `T.Method` | — | **No** | `Acc.Add` → `undefined: Acc` |
| Index expressions on arrays, slices, strings, maps | `a[i]`, `m[key]` (also `a(i)` for DIM arrays) | **Yes** | `go_arrays_slices`, `go_maps` |
| Indexing through a pointer to an array `p[i]` | `(^p)[i]` | **Different** | `pa[1]` → `cannot index type POINTER TO INTEGER()`. `go_arrays_slices` |
| Indexing a named Go map type (`http.Header`, `template.FuncMap`) | the type's methods, or a `MAP OF …` variable | **No** | `h["A"]` → `array index must be integer` / `cannot index type http.Header` |
| Comma-ok map lookup | `v, ok = m[key]` | **Yes** | `go_maps` |
| Slice expressions `a[lo:hi]`, `a[:hi]`, `a[lo:]`, `a[:]` | the same | **Yes** | `go_arrays_slices` |
| Full slice expressions `a[lo:hi:max]` | — | **No** | `s[1:3:4]` → `expected ], got : instead` |
| Type assertions `x.(T)`, `v, ok := x.(T)` | `x.(T)`, `v, ok = x.(T)`, `x.(POINTER TO T)` | **Yes** | `go_methods_interfaces` |
| Calls; passing functions; calling a literal in place | the same | **Yes** | `go_functions_closures` |
| Conversions `T(x)` | `DOUBLE(n)`, `UINT8(x)`, `Celsius(37)`, `time.Duration(ms)` | **Yes** | Mixed numeric types also convert without being asked. `go_types_basic` |
| Conversions to a pointer or other parenthesised type `(*T)(p)` | — | **No** | `(POINTER TO INT32)(p)` → `expected ), got TO instead` |
| Arithmetic `+ - * /`, integer division truncates | the same | **Yes** | `go_constants_operators` |
| Remainder `%` | `MOD` | **Yes** | Same sign rule as Go (`-17 MOD 5` is −2). `go_constants_operators` |
| Unary `-` | `-x` | **Yes** | But a doubled minus generates bad Go: `-(-x)` is emitted as `--x` → `syntax error: unexpected --, expected expression`. `go_constants_operators` |
| Unary `+` | — | **No** | `PRINT +x` → `unexpected token: +` |
| Shifts `<< >>` | `<<`, `>>` | **Yes** | `go_constants_operators` |
| Bitwise `& \| ^` and unary `^` | `BitAnd(a, b)`, `BitOr`, `BitXor`, `BitNot(a)` | **Different** | Functions, because `&` is string concatenation and `^` is exponentiation. `go_constants_operators` |
| Bit clear `&^` | `BitAnd(a, BitNot(b))` | **Different** | No operator and no `BitAndNot` (`undefined function: BitAndNot`). `go_constants_operators` |
| Comparison `== != < <= > >=` | `= <> < <= > >=` | **Yes** | On numbers, strings, structs, arrays, pointers, interfaces. `go_constants_operators`, `go_structs_pointers` |
| Logical `&& \|\| !` with short-circuit | `AND`, `OR`, `NOT` (and `XOR`) | **Yes** | Numbers are also accepted as operands and conditions, zero being false. `go_constants_operators` |
| Address-of `&x`, dereference `*p` | `@x`, `^p` | **Yes** | `go_structs_pointers` |
| Receive operator `<-ch` | `<-ch`, or `RECEIVE v FROM ch` | **Yes** | `go_concurrency` |
| String concatenation `+` | `+`, and `&` which also turns numbers into text | **Yes** | `go_types_basic` |
| Operator precedence | BASIC's table | **Different** | The same for arithmetic and shifts. Not Go's: `^` (power) is highest, comparison ranks above equality, and `NOT` ranks below comparison. `go_constants_operators`, `basic_math` |

### Statements

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Assignment, tuple assignment, swap | `a, b = b, a` | **Yes** | `go_constants_operators` |
| `+= -= *= /=` | the same, plus `&=` | **Yes** | `go_constants_operators` |
| `%= <<= >>= &= \|= ^= &^=` | — | **No** | `x %= 4` → `unexpected token: ILLEGAL`; `x <<= 1` → `unexpected token: =` |
| `x++`, `x--` | `x += 1` | **No** | `x++` → `unexpected token: +` |
| `if` / `else if` / `else` | `IF … THEN … ELSEIF … ELSE … ENDIF` | **Yes** | `go_statements` |
| `if` and `switch` with an init statement | — | **No** | No spelling; put the statement on the line before |
| `for` with init; condition; post | `FOR i = a TO b STEP c` | **Different** | Counting loops only, and the bound is included; anything else is a WHILE or DO. `go_statements` |
| `for cond {}`, `for {}` | `WHILE … WEND`, `DO … LOOP` | **Yes** | `go_statements` |
| `for range` over a slice, array, map, channel | `FOR EACH v IN xs`, `FOR EACH k, v IN xs` | **Yes** | `go_statements` |
| `for range` over an integer (Go 1.22) | `FOR EACH i IN 3` | **Yes** | `go_statements` |
| `for range` over a string | `FOR EACH i, ch IN s` | **Different** | `i` is the byte offset as in Go, but `ch` is a one-character STRING, not a RUNE. Range over `[]RUNE(s)` for code points. `go_statements`, `go_types_basic` |
| `for range` over a function, two values (`iter.Seq2`, Go 1.23) | `FOR EACH k, v IN seq` | **Yes** | Go's iterators and ones written in DBasic. `go_statements` |
| `for range` over a function, one value (`iter.Seq`) or none | `slices.Collect(seq)`, then FOR EACH | **No** | `FOR EACH v IN seq` always emits two loop variables: `range over seq (variable of type func(func(int) bool)) permits only one iteration variable` |
| `switch` on a value, case lists, `default` | `SELECT CASE x` … `CASE 2, 3` … `CASE ELSE` | **Yes** | Plus ranges (`CASE 1 TO 5`) and comparisons (`CASE IS > 5`), which Go lacks. `go_statements` |
| Tagless `switch { case cond: }` | `SELECT CASE TRUE` | **Different** | `go_statements` |
| `fallthrough` | — | **No** | `undefined: FALLTHROUGH` |
| Type switch, with the variable narrowed per case | `SELECT TYPE v` … `CASE INTEGER` … `CASE NIL` | **Yes** | `go_statements`, `go_methods_interfaces` |
| `select` with receive, send and `default` cases | bare `SELECT` with `CASE RECEIVE v FROM ch`, `CASE RECEIVE v, ok FROM ch`, `CASE SEND x TO ch`, `CASE ELSE` | **Yes** | `go_concurrency` |
| `break`, `continue` | `EXIT FOR` / `EXIT DO` / `EXIT WHILE`, `CONTINUE` | **Yes** | `go_statements` |
| `break` inside a `switch` inside a loop | `EXIT FOR` leaves the loop | **Different** | Go's bare `break` would leave only the switch; a CASE never needs a break. `go_statements` |
| Labelled `break` / `continue` | `GOTO label` | **No** | `EXIT FOR outer` → `undefined: outer`; `CONTINUE outer` → `undefined: CONTINUE`. GOTO does the job: `go_statements` |
| `goto` and labels | `GOTO label`, `label:` | **Yes** | With Go's rule that it may not jump into a block. `go_statements` |
| `return` | `RETURN`, `RETURN a, b` | **Yes** | `go_functions_closures` |
| `defer` | `DEFER call(…)`, `DEFER SUB() … END SUB()` | **Yes** | LIFO; arguments evaluated at the DEFER. `go_functions_closures` |
| `go` | `SPAWN call(…)`, `SPAWN SUB(…) … END SUB(args)` | **Yes** | `go_concurrency` |
| Send statement `ch <- v` | `SEND v TO ch` | **Yes** | `go_concurrency` |

### Built-in functions

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `len`, `cap` | `Len`, `Cap` | **Yes** | Strings, arrays, slices, maps, channels. `go_arrays_slices`, `go_concurrency` |
| `append` | `xs = APPEND(xs, …)`, or the statement `APPEND(xs, …)` | **Yes** | `go_arrays_slices` |
| `copy` | `COPY(dst, src)` | **Yes** | `go_arrays_slices` |
| `delete` | `DELETE(m, key)` | **Yes** | `go_maps` |
| `make` | `DIM m AS MAP OF …` (ready to use); `REDIM xs(n)` or `DIM xs(n) AS T`; `MAKE_CHAN(T, n)` | **Different** | `MAKE([]INTEGER, 2, 10)` → `expected type name after [] for slice literal`, so a slice's capacity cannot be chosen. `go_arrays_slices`, `go_maps`, `go_concurrency` |
| `new` | `NEW(TypeName)`, or `@T{}` | **Different** | Works for a named type; `NEW(INTEGER)` emits `new(INTEGER)`: `INTEGER is not defined`. `go_structs_pointers` |
| `min`, `max` | `Min(a, b)`, `Max(a, b)` | **Different** | Exactly two numbers: `Min(3, 1, 2)` → `wrong number of arguments: expected 2, got 3`; strings are refused. `go_constants_operators` |
| `clear` | — | **No** | `undefined function: CLEAR` |
| `close` | `CLOSE(ch)` | **Yes** | `go_concurrency` |
| `complex`, `real`, `imag` | — | **No** | `undefined function: COMPLEX` |
| `panic`, `recover` | `PANIC(v)`, `RECOVER()` | **Yes** | Including recovering Go's own run-time panics. `go_functions_closures` |
| `print`, `println` | `PRINT` | **No** | `undefined function: PRINTLN` |

### Packages

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Import with the default name | `IMPORT "encoding/hex"` | **Yes** | `go_packages` |
| Import with an alias | `IMPORT "math" AS m` | **Yes** | `go_packages` |
| Blank import | `IMPORT _ "embed"` | **Yes** | `go_packages` |
| Dot import | — | **No** | `IMPORT . "strings"` → `expected STRING, got . instead` |
| Calling the standard library; Go types as variables, fields, parameters | `strings.ToUpper(s)`, `DIM b AS bytes.Buffer`, `w AS POINTER TO bufio.Writer` | **Yes** | strings, strconv, math, bytes, bufio, fmt, os, time, regexp, sort, errors, container/list, text/template, unicode/utf8, encoding/hex, encoding/json, sync, sync/atomic, slices, maps, cmp, io. `go_packages` |
| `(value, error)` results; `errors.Is`, `errors.As`, `%w` | `n, err = strconv.Atoi(s)` | **Yes** | `go_packages`, `go_methods_interfaces` |
| Go calling back into DBasic | a FUNCTION/SUB literal or name as the argument | **Yes** | `sort.Slice`, `sort.Search`, `strings.Map`, `slices.SortFunc`, `sync.Once.Do`, template functions. `go_packages`, `go_generics` |
| Third-party modules | `IMPORT "github.com/x/y"`, `IMPORT "…@v1.2.3"` to pin | **Yes** | Not in the suite, which must run with no network. The passing programs are `examples/DBtui`, `examples/termserve`, `examples/contacts` and the games, all built by `tools/verify.sh`; a `lipgloss` call was also built by hand with `dbasic build --offline`. |
| Implementing `fmt.Stringer` | a `String() AS STRING` method | **Yes** | `go_methods_interfaces` |
| Implementing `sort.Interface` | `Len`, `Less`, `Swap` methods on a `TYPE … AS []T` | **Yes** | `go_methods_interfaces` |
| Implementing `io.Reader`, `io.Writer` | `Read(p AS []BYTE) AS (INTEGER, ERROR)`, `Write(…)` | **Yes** | Used by `io.ReadAll`, `io.Copy`, `fmt.Fprintf`. `go_methods_interfaces` |
| Implementing `error` | an `Error() AS STRING` method, then `DIM boxed AS ANY = @MyErr{…}` and `RETURN boxed.(ERROR)` | **Different** | The analyzer will not put a DBasic type into an ERROR directly: `cannot return POINTER TO MyErr as ERROR`. Through ANY it works, with `errors.As`/`Is`/`Unwrap`. `go_methods_interfaces` |
| Package `unsafe` | `unsafe.Sizeof(x)`, `unsafe.Pointer(@x)` | **Yes** | Converting an `unsafe.Pointer` back needs the `(*T)(p)` form, which has no spelling. `go_packages` |
| cgo | — | **No** | `IMPORT "C"` is passed through and `C.int(5)` builds (measured by hand), but there is nowhere to write the C preamble, so no header can be included and no C function declared |
| Compiler directives (`//go:embed`, `//go:build`, `//go:generate`) | — | **No** | Comments are not carried into the generated Go |

## Classic BASIC

Ordered by subject, covering the QBasic / QuickBASIC 4.5 statements and
functions.

### Program structure

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Program starts at its first statement | the same (or `SUB Main()`) | **Yes** | `basic_program_structure` |
| Line numbers | the same | **Yes** | `basic_program_structure`, `basic_jumps` |
| Alphanumeric labels `Name:` | the same | **Yes** | `basic_jumps` |
| `REM` and `'` comments | the same | **Yes** | `basic_program_structure` |
| `:` between statements | the same | **Yes** | `basic_program_structure` |
| `_` line continuation | the same | **Yes** | `basic_program_structure` |
| Names in any letter case | the same | **Yes** | `basic_program_structure` |
| `END`, `STOP`, `SYSTEM` | the same | **Yes** | `basic_program_structure`, `basic_jumps`, `basic_screen_system` |
| `$DYNAMIC` / `$STATIC` / `$INCLUDE` metacommands | `INCLUDE "file"` | **No** | Inside a REM they are just a comment; a bare `$DYNAMIC` → `unexpected token: ILLEGAL` |
| `CHAIN`, `RUN` | — | **No** | `undefined function: CHAIN`, `undefined: RUN` |
| `COMMON` | — | **No** | `undefined: COMMON` |
| `CLEAR`, `TRON`/`TROFF`, `FRE` | — | **No** | `undefined: CLEAR`, `undefined: TRON`, `undefined function: FRE` |

### Variables and types

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Implicit variables (first use creates one) | `DIM` or `LET` first | **No** | `x = 5` → `undefined: x`. Deliberate. |
| `DIM x AS type`, several on a line | the same; also `DIM x AS INTEGER = 5` | **Yes** | `basic_program_structure` |
| `LET` | the same; `LET` also creates the variable | **Yes** | `basic_program_structure` |
| Type suffixes `$ % ! #` | the same; the suffix is part of the name | **Yes** | `basic_program_structure` |
| Type suffix `&` (LONG) | `AS LONG` | **No** | `DIM c&` → `DIM c needs a type` (`&` is the concatenation operator) |
| Type suffixes on literals (`5#`, `3!`, `7%`, `100000&`) | — | **No** | `PRINT 5#` → `unexpected token: #` |
| `DEFINT` / `DEFSNG` / `DEFDBL` / `DEFSTR` / `DEFLNG` | — | **No** | `undefined function: DEFINT` |
| `INTEGER` (16-bit), `LONG` (32-bit) | `INTEGER`, `LONG` — both 64-bit | **Different** | `32767 + 1` is 32768, not an overflow error. `basic_types` |
| `SINGLE`, `DOUBLE`, `STRING` | the same | **Yes** | `basic_types` |
| Mixing numeric types; a fraction stored in an INTEGER rounds to nearest (even) | the same | **Yes** | `basic_types` |
| Fixed-length strings `STRING * n` | — | **No** | `DIM s AS STRING * 5` → `unexpected token: *`. As a TYPE field it is accepted and silently ignored (the field is an ordinary string). |
| `CONST` | the same, several on a line, `$` names | **Yes** | `basic_program_structure` |
| `TYPE … END TYPE` records, nested, copied on assignment | the same | **Yes** | `basic_types` |
| Arrays inside a TYPE | a `[]T` or `[N]T` field | **No** | `a(5) AS INTEGER` in a TYPE → `t.a undefined (type T has no field or method a)` |
| `&H` and `&O` constants | the same (also `&B`) | **Yes** | `basic_types` |
| `D` exponent (`1D+2`) | `1E+2` | **No** | Mis-read, not rejected: `(d + 2) (value of type float64) is not used` |
| `SWAP` | the same | **Yes** | `basic_screen_system` |

### Arrays

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `DIM a(n)` with subscripts 0 to n; `a(i)` | the same (a type is required) | **Yes** | `DIM a(10)` with no type → `DIM a needs a type`. `basic_arrays` |
| Multi-dimensional arrays | the same | **Yes** | `basic_arrays` |
| `DIM a(lo TO hi)` | — | **No** | `expected ), got TO instead` |
| `OPTION BASE 1` | the same | **Yes** | `basic_option_base` |
| `LBOUND`, `UBOUND` | the same | **Yes** | `basic_arrays` |
| `UBOUND(a, dimension)` | `UBound(a(0))` for the second | **No** | `wrong number of arguments: expected 1, got 2` |
| `REDIM`, `REDIM PRESERVE` | the same, on an array already DIMmed | **Different** | REDIM cannot be the first declaration: `REDIM target b was not declared (use DIM b() AS T first)`. `basic_arrays` |
| `ERASE` | the same | **Yes** | `basic_arrays` |
| Array parameters `a() AS INTEGER` | `a AS []INTEGER` | **Different** | `SUB Fill(a() AS INTEGER)` → `expected AS, got ( instead`. Elements are shared with the caller, as in BASIC. `basic_arrays` |
| Arrays of records | the same | **Yes** | `basic_arrays` |

### Control flow

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `IF … THEN …` on one line, with `ELSE`, with `:` | the same | **Yes** | `basic_control_flow` |
| Block `IF` / `ELSEIF` / `ELSE` / `END IF` | the same (`ENDIF` too) | **Yes** | `basic_control_flow` |
| `IF x THEN 100`, `IF x GOTO 100` | the same | **Yes** | `basic_jumps` |
| `SELECT CASE` with values, lists, `TO` ranges, `IS` comparisons, `CASE ELSE`, strings | the same | **Yes** | `basic_control_flow` |
| `FOR … TO … STEP` / `NEXT [var]`, negative and fractional steps | the same | **Yes** | `basic_control_flow` |
| `NEXT j, i` | two NEXTs | **No** | `unexpected token: ,` |
| The FOR counter keeps its value after the loop | only if it was DIMmed before the loop | **Different** | A counter the loop created is gone afterwards (`undefined: i`), although LANGUAGE_REFERENCE.md says it stays. `basic_control_flow` |
| `WHILE … WEND` | the same | **Yes** | `basic_control_flow` |
| `DO WHILE`, `DO UNTIL`, `LOOP WHILE`, `LOOP UNTIL`, `DO … LOOP` | the same | **Yes** | `basic_control_flow` |
| `EXIT FOR`, `EXIT DO` | the same (plus `EXIT WHILE`, `CONTINUE`) | **Yes** | `basic_control_flow` |
| `GOTO` | the same | **Different** | May leave a block but not jump into one (a Go rule); `GOTO` into a FOR body fails in the Go build. `basic_jumps` |
| `GOSUB` / `RETURN` | the same | **Different** | The label…RETURN text must be at the outer level of its routine: `GOSUB S: the subroutine's label is inside an IF or a loop`. `basic_jumps` |
| `ON n GOTO`, `ON n GOSUB` | the same | **Yes** | `basic_jumps` |
| `ON ERROR GOTO label` | the same spelling | **Different** | Jumps when a call that returns an ERROR fails. It does not trap run-time errors such as division by zero or a missing file in `OPEN`. Deliberate. `basic_jumps` |
| `RESUME`, `RESUME NEXT`, `ERR`, `ERL`, `ERROR n` | — | **No** | `ON ERROR RESUME NEXT is not supported`; `RESUME NEXT` → `NEXT without FOR`; `ERROR 5` → `undefined: ERROR` |
| Event trapping (`ON TIMER`, `ON KEY`, `KEY ON`) | — | **No** | `wrong number of arguments: expected 0, got 1`, `undefined function: KEY` |

### Procedures

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `SUB name (params)` … `END SUB`, `FUNCTION` … `END FUNCTION` | the same | **Yes** | `basic_procedures` |
| `SUB name` with no parameter list | `SUB name()` | **No** | `expected (, got NEWLINE instead` |
| Result by assigning to the function's name; `name%`/`name$` functions | the same (or `RETURN value`) | **Yes** | `basic_procedures` |
| Calling a SUB with no brackets; `CALL` | the same | **Yes** | `basic_procedures` |
| Arguments passed by reference by default | by value unless the parameter says `BYREF` | **Different** | A SUB that assigns to its parameter does not change the caller's variable. `basic_procedures` |
| `BYVAL` | the same | **Yes** | `basic_procedures` |
| `DECLARE SUB` / `DECLARE FUNCTION` | accepted and not needed | **Yes** | `basic_procedures` |
| `DEF FN` on one line | the same | **Yes** | `basic_procedures` |
| Multi-line `DEF FN … END DEF`, `EXIT DEF` | a FUNCTION | **No** | `expected =, got NEWLINE instead` |
| `STATIC` variables | the same | **Yes** | `basic_procedures` |
| `SUB name STATIC` | `STATIC` on each variable | **No** | `expected IDENT, got NEWLINE instead` |
| `SHARED`, `DIM SHARED` | accepted; module-level variables are visible everywhere anyway | **Yes** | `basic_procedures` |
| `EXIT SUB`, `EXIT FUNCTION` | the same | **Yes** | `basic_procedures` |
| Recursion | the same | **Yes** | `basic_procedures` |

### DATA

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `DATA`, `READ`, `RESTORE`, `RESTORE label` | the same | **Yes** | `basic_data_read` |

### Screen output

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `PRINT` with `;`, `,` (14-column zones), trailing separators, `?` | the same | **Yes** | `basic_print` |
| Numbers print with a leading space (or `-`) and a trailing space | numbers print bare | **Different** | `PRINT 1; -1` gives `1-1`, and `.5` prints as `0.5`. Comparisons print `true`/`false`, not −1/0. Deliberate. `basic_print` |
| `TAB`, `SPC` | the same | **Yes** | `basic_print` |
| `PRINT USING` | `#` `.` `,` `+` `$$` `&` `!` `\ \` `_` | **Different** | Not supported: `**`, `**$`, `^^^^`, a trailing `-`. `PRINT USING "**$##.##"; 5.5` prints `**$ 5.50`. `basic_print` |
| `WRITE` to the screen | `WRITE #n` only | **No** | `undefined function: WRITE` |
| `LPRINT` | — | **No** | `undefined function: LPRINT` |
| `CLS`, `LOCATE`, `COLOR`, `BEEP` | the same, as ANSI escape codes | **Yes** | `basic_screen_system` |
| `CSRLIN`, `POS`, `WIDTH`, `VIEW PRINT` | — | **No** | `undefined: CSRLIN`, `undefined function: POS`, `undefined function: WIDTH`, `undefined: VIEW` |
| `SCREEN`, `PSET`, `LINE`, `CIRCLE`, `PAINT`, `DRAW` | Ebitengine | **No** | `undefined function: SCREEN`; `PSET (1, 1), 2` → `expected = after the list of variables`. Deliberate. |
| `SOUND`, `PLAY` | Ebitengine audio | **No** | `undefined function: SOUND`, `undefined function: PLAY`. Deliberate. |

### Keyboard input

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `INPUT var`, several variables, typed variables, `?Redo from start` | the same | **Yes** | `basic_input` |
| `INPUT "prompt"; var` adds `? `; plain `INPUT` prints `? ` | the prompt is printed as written, and nothing is added | **Different** | Put the `? ` in the prompt. `basic_input` |
| `LINE INPUT` | the same | **Yes** | `basic_input` |
| `INKEY$` | the Charm packages | **No** | `undefined: INKEY$`. Deliberate. |
| `INPUT$(n)` | — | **No** | `INPUT$(3)` is taken for the function `Input(prompt)`: `argument 1 type mismatch` |

### Strings

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `LEFT$`, `RIGHT$`, `MID$(s, start[, len])` | the same, with or without `$` | **Yes** | `basic_strings` |
| `MID$(s, start, len) = …` statement | — | **No** | `cannot assign to Mid(s, 1, 5) (neither addressable nor a map index expression)` |
| `LEN`, `INSTR(s, f)`, `INSTR(start, s, f)` | the same | **Yes** | `basic_strings` |
| `UCASE$`, `LCASE$`, `LTRIM$`, `RTRIM$` | the same | **Yes** | `basic_strings` |
| `SPACE$`, `STRING$(n, char or code)` | the same | **Yes** | `basic_strings` |
| `STR$` | the same name | **Different** | No leading space for a positive number: `STR$(42)` is `42`. `basic_strings` |
| `VAL` | the same name | **Different** | A number followed by other text gives 0 (`VAL("12abc")`), and `&H` text is not read (both measured by hand); plain numbers agree. `basic_strings` |
| `ASC`, `CHR$`, `HEX$`, `OCT$` | the same | **Yes** | `basic_strings` |
| `+` concatenation, string comparison | the same (and `&`) | **Yes** | `basic_strings` |
| `LSET`, `RSET`, `MKI$`/`CVI` and family | — | **No** | `undefined function: LSET`, `undefined function: MKI$` |

### Maths and operators

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `+ - *`, `^`, unary minus | the same | **Yes** | `basic_math` |
| `/` always gives a fraction | `/` on two whole numbers gives a whole number | **Different** | `17 / 5` is 3. Deliberate (Go's rule). Beware: an INTEGER variable divided by a float literal with a whole value is also whole — `n / 2.0` is integer division, though `n / 2.5` is not — so write `DOUBLE(n) / 2`. `basic_math` |
| `\` integer division, `MOD` | the same | **Yes** | Fractional operands of `\` are rounded first, as in BASIC. `basic_math` |
| `MOD` with fractional operands | — | **No** | `7.5 MOD 2` → `MOD requires integer operands` |
| Precedence of `\` and `MOD` (below `*` `/`) | they rank with `*` and `/` | **Different** | `7 \ 2 * 2` is 6 here and 1 in QBasic. The rest of the table agrees (`-2 ^ 2` is −4, `NOT` below comparison, `AND` above `OR`). `basic_math` |
| `ABS`, `SGN`, `INT`, `FIX`, `CINT`, `CLNG`, `CSNG`, `CDBL` | the same | **Yes** | `basic_math` |
| `SQR`, `SIN`, `COS`, `TAN`, `ATN`, `EXP`, `LOG` | the same | **Yes** | `basic_math` |
| `RND`, `RND(n)`, `RANDOMIZE n`, `RANDOMIZE TIMER` | the same | **Yes** | Only the range is pinned; the sequence for a given seed is not QBasic's. `basic_math` |
| `AND`, `OR`, `XOR`, `NOT` are bitwise | they are logical; `BitAnd`, `BitOr`, `BitXor`, `BitNot` for bits | **Different** | `5 AND 3` is `true`, not 1. Deliberate. `basic_math` |
| `EQV`, `IMP` | — | **No** | `undefined: EQV`, `undefined: IMP` |
| True is −1 | `TRUE`/`FALSE` are a BOOLEAN | **Different** | `-(a = 5)` → `cannot negate non-numeric type`. `basic_math` |

### Files

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `OPEN … FOR INPUT / OUTPUT / APPEND AS #n` | the same | **Yes** | `basic_files` |
| `OPEN … FOR RANDOM / BINARY`, `GET`, `PUT`, `FIELD` | `encoding/binary`, `os` | **No** | `unknown file mode: RANDOM`; `GET #1, 1` → `unexpected token: #`. Deliberate. |
| Old-style `OPEN "O", #1, "file"` | — | **No** | `expected FOR, got , instead` |
| `PRINT #`, `WRITE #` | the same | **Yes** | `basic_files` |
| `INPUT #`, `LINE INPUT #`, `EOF` | the same | **Yes** | `basic_files` |
| `CLOSE #n`, `CLOSE n`, `CLOSE` | the same | **Yes** | `basic_files` |
| `FREEFILE` | the same | **Yes** | `basic_files` |
| `LOF`, `LOC`, `SEEK` | — | **No** | `undefined function: LOF`; `SEEK #1, 1` → `unexpected token: #` |
| `KILL` | `DeleteFile(path)` | **Different** | `undefined function: KILL`. `basic_files` |
| `NAME old AS new` | `os.Rename` | **No** | `unexpected token: AS` |
| `MKDIR`, `RMDIR` | the same | **Yes** | `basic_files` |
| `CHDIR`, `FILES` | `SetCwd(path)`, `ListDir(path)` | **No** | `undefined function: CHDIR`, `undefined: FILES` |
| A failed `OPEN` raises a trappable error | it stops the program | **Different** | `panic: OPEN "missing.txt" FOR INPUT: open missing.txt: no such file or directory` (measured by hand). Check `FileExists` first. |

### System

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `TIMER` | the same | **Yes** | `basic_screen_system` |
| `TIME$` | the same (`hh:mm:ss`) | **Yes** | `basic_screen_system` |
| `DATE$` | the same name | **Different** | `yyyy-mm-dd`, not `mm-dd-yyyy`, and it cannot be assigned to. `basic_screen_system` |
| `SLEEP n` | the same | **Yes** | `basic_screen_system` |
| `SLEEP` with no argument (wait for a key) | — | **No** | Generates Go that does not build: `Sleep is not defined` |
| `SHELL "command"` | `out, code, errText = Shell("command")` | **Different** | The function hands the output back instead of letting it reach the screen. The statement form compiles but shows nothing. `basic_screen_system` |
| `ENVIRON$` | the same | **Yes** | `basic_screen_system` |
| `COMMAND$` | `GetArgs()` | **No** | `undefined: COMMAND$` |
| `PEEK`, `POKE`, `DEF SEG`, `VARPTR`, `INP`, `OUT` | — | **No** | `undefined function: PEEK`, `undefined function: POKE` |

## The programs

| Program | Covers |
|---|---|
| `go_types_basic` | numeric types and overflow, literals, conversions, strings, runes, UTF-8, zero values |
| `go_arrays_slices` | arrays, slices, slice expressions, append, copy, len, cap |
| `go_maps` | maps, comma-ok, delete, range, key and value types, JSON literal |
| `go_structs_pointers` | struct literals, pointers, tags, embedding, comparison |
| `go_functions_closures` | results, variadics, closures, method values, defer, panic, recover, init |
| `go_methods_interfaces` | receivers, interfaces, assertions, type switch, Stringer, sort.Interface, io.Reader, io.Writer, error |
| `go_generics` | generic functions and types, constraints, instantiation, Go's generic APIs |
| `go_constants_operators` | constants, ENUM, named types, every operator, assignment forms |
| `go_statements` | if, for, range over each kind, switch, type switch, break, continue, goto, scope |
| `go_concurrency` | SPAWN, channels, directions, close, select, sync, atomic |
| `go_packages` | imports, the standard library, Go types, callbacks, errors, unsafe |
| `basic_program_structure` | top-level start, line numbers, labels, comments, colons, continuation, LET, CONST, DIM forms, suffixes |
| `basic_arrays` | DIM, grids, LBOUND/UBOUND, REDIM, ERASE, arrays of records |
| `basic_option_base` | OPTION BASE 1 |
| `basic_types` | number types, mixing and rounding, TYPE records, &H / &O |
| `basic_control_flow` | IF, SELECT CASE, FOR, WHILE, DO, EXIT |
| `basic_jumps` | GOTO, GOSUB, ON … GOTO/GOSUB, IF … THEN line, ON ERROR GOTO, STOP |
| `basic_procedures` | SUB, FUNCTION, DEF FN, DECLARE, CALL, BYREF/BYVAL, STATIC, SHARED, recursion |
| `basic_data_read` | DATA, READ, RESTORE |
| `basic_print` | PRINT forms, TAB, SPC, PRINT USING |
| `basic_input` | INPUT forms, LINE INPUT (reads `basic_input.in`) |
| `basic_strings` | the string functions |
| `basic_math` | operators, precedence, numeric functions, logical operators, RND |
| `basic_files` | OPEN, PRINT #, WRITE #, INPUT #, LINE INPUT #, EOF, CLOSE, FREEFILE, MKDIR, RMDIR |
| `basic_screen_system` | SWAP, TIMER, DATE$, TIME$, SLEEP, ENVIRON$, Shell, CLS, LOCATE, COLOR, BEEP, SYSTEM |

To add a row: put the construct in the program for its area (or add a
`go_*.dbas` / `basic_*.dbas`), run the test with `-update`, read the new
`.out`, and add the line to the table.
