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

Measured against the compiler for version 0.5.0, with Go 1.24.
Two Go rows depend on the Go toolchain that does the build rather than on
DBasic: ranging over an integer needs Go 1.22 and ranging over a function
needs Go 1.23 (an older toolchain reports `cannot iterate over seq`). The
test gives each program a `go.mod` naming the toolchain it is running under,
which is what `dbasic build` gets from `go mod init`.

## Summary

| | Yes | Different | No | Rows |
|---|---|---|---|---|
| Go | 122 | 25 | 2 | 149 |
| Classic BASIC | 99 | 29 | 3 | 131 |

**Go.** The language is there: every type, methods, interfaces (method
sets and type sets), embedding, generics, closures, defer / panic / recover,
goroutines, channels and select, every kind of literal, every statement,
and the standard library called directly with DBasic code passed in as
callbacks and DBasic types satisfying Go interfaces. Where a row says
*Different* the thing is done through a spelling of DBasic's own: bit
operations are functions because `&` and `^` belong to BASIC, an ENUM does
the work of `iota`, a FUNCTION has one implicit named result. cgo and
`//go:embed` are there too, as `CGO … END CGO` and `EMBEDDED`. What is not
available is two things about the build rather than the language: writing a
package for other programs to import, and the remaining `//go:` directives.

**Classic BASIC.** Structured programs and plain line-numbered ones both
carry over: declarations and the type suffixes, DEFINT and its relatives,
arrays with any bounds, records with fixed-length strings and arrays in
them, every form of IF / SELECT CASE / FOR / WHILE / DO, GOTO and GOSUB,
SUB / FUNCTION / DEF FN, DATA, PRINT and PRINT USING, INPUT, the string and
maths functions, sequential, RANDOM and BINARY files, and run-time error
trapping with ON ERROR GOTO and RESUME, INKEY$, and event trapping with ON
TIMER and ON KEY. A listing that never declares its variables runs under
OPTION IMPLICIT. What does not carry over is what was tied to the hardware
of the PC: graphics, sound and PEEK/POKE. Each of those rows says why, and
what to use.

### Deliberate departures

These are design decisions, not gaps. Where `LANGUAGE_REFERENCE.md` ("Coming
from Classic BASIC") gives the reason, it is quoted.

| Departure | Reason given |
|---|---|
| Variables must be declared, unless the program says `OPTION IMPLICIT` | "A misspelt name is an error, not a new variable holding zero." |
| `/` on two whole numbers gives a whole number | "as in Go" — `7 / 2` is 3; write `7 / 2.0` or `DOUBLE(a) / b` |
| `AND` `OR` `XOR` `NOT` `EQV` `IMP` are logical, not bitwise | "a number counts as true if it is not zero. For bits use `BitAnd`, `BitOr`, `BitXor`, `BitNot`." |
| Numbers print with no padding | "put the spaces in your strings" |
| A GOSUB subroutine or an error handler sits at the outer level of its routine; GOTO cannot enter a block | "rules, which come from the Go underneath" |
| `ON ERROR GOTO` guards whole statements, not the condition of an IF or a loop; no TRY/CATCH | "Errors are values handed back by the call that failed"; the classic trap is there for classic programs |
| No `SCREEN`, `PSET`, `LINE`, `PLAY` | "Not built in. For full-screen text use the Charm packages; for graphics and sound, Ebitengine." |
| No `PEEK` / `POKE` | no flat memory |
| `LPRINT` writes to standard error | there is no printer |
| A record on disk uses QuickBASIC's sizes (INTEGER 2 bytes, LONG 4) though the variables are 64-bit | so that its files can be read; a value that does not fit is error 6 |
| Names are case-insensitive (Go's are not) | BASIC's rule; names from Go packages keep Go's case |
| `&` joins strings and `^` raises to a power, so Go's bit operators are functions | BASIC's operators come first |
| Parameters are passed by value unless marked `BYREF` | none given; it is Go's rule |
| INTEGER is 64-bit | it is Go's `int` |

### Defects found while measuring

Not design: each of these was the compiler accepting something and then
getting it wrong. All are fixed, and each is now held by a program in the
suite or a unit test.

The second measurement found six: `SLEEP` with no argument generated Go
that did not build; `d = 1D+2` was mis-read as `d + 2`; `STRING * 4` in a
TYPE was accepted and ignored; `Explicit v` -- a SUB named after a soft
keyword, called without brackets -- lost its argument; `SHELL "echo hi"` as
a statement ran the command and showed nothing; and a FOR counter the loop
created inside an IF block passed the analyzer and then was unknown to Go
after `END IF`.

The first measurement found thirteen more: `-(-x)` emitted as `--x`; `n / 2.0`
dividing whole numbers; a FOR counter the loop created being gone after
NEXT; `CONST Monday AS Weekday` losing its type; a type with an `Error`
method not being accepted as an ERROR; `DIM f AS SUB(INTEGER) = acc.Add`;
a one-value iterator in FOR EACH; `[3]INTEGER{…}` emitted as a slice
literal; `NEW(INTEGER)`; `EMBED POINTER TO T`; `TYPE A = B`; indexing an
`http.Header`; and a data race between the first two `analyzer.New()` calls
(`go test -race ./pkg/codegen -run TestConformance` now passes, and the
test no longer makes a first call on its own to dodge it). One more turned
up on the way and went with them: a line number in front of the line that
closes a block (`30 NEXT`, `70 END IF`) was refused as `NEXT without FOR`.

## Go

Ordered as the Go specification is. "The same" in the DBasic column means
the Go spelling is used unchanged.

### Lexical elements

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Line comments `//` | `'` or `REM` | **Different** | Spelled the BASIC way. `basic_program_structure` |
| Block comments `/* */` | the same | **Yes** | On one line or over several; one that runs past a line end counts as the end of that line, as in Go. `go_types_basic` |
| Statements end at a newline; `;` separates | newline; `:` separates; trailing `_` continues | **Different** | No semicolon insertion to think about. `basic_program_structure` |
| Identifiers are case-sensitive | DBasic names are case-insensitive; Go package names keep Go's case | **Different** | `Total` and `total` are one variable. `basic_program_structure`, `go_packages` |
| Integer literals: decimal, `0x`, `0o`, `0b` | `42`, `0xFF`, `0o17`, `0b101` (also `&HFF`, `&O17`, `&B101`) | **Yes** | `go_types_basic` |
| Digit separators `1_000` | the same: `1_000_000`, `0xFF_FF`, `0b1010_1010`, `1_0.2_5` | **Yes** | `go_types_basic` |
| Floating-point literals, exponents | `3.14`, `1e3`, `2.5e-3` | **Yes** | `go_types_basic` |
| Hexadecimal float literals `0x1p4` | the same: `0x1p4`, `0x1.8p1`, `0xAp-2` | **Yes** | `go_types_basic` |
| Imaginary literals `2i` | `Complex(0, 2)` | **Different** | There is no `i` suffix (`2i` reads as the number 2 followed by a name); the imaginary part is the second argument of `Complex`. `go_types_basic` |
| Rune literals `'a'` | `RUNE("a")`; also `BYTE("a")` | **Yes** | `'` begins a comment, so the character is written as a one-character string inside `RUNE( )`. It is a constant, emitted as Go's `'a'`, and takes the string escapes (`RUNE("\n")`). `RUNE("ab")` → `RUNE("ab") needs exactly one character`. `go_types_basic` |
| Interpreted string literals with `\n \t \" \\ \u` | `"..."` (a quote may also be doubled: `""`) | **Yes** | `go_types_basic` |
| Raw string literals | `` `...` `` | **Yes** | `go_types_basic` |

### Constants

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Untyped constants, constant expressions | `CONST Limit = 10`, `CONST MB = KB * KB` | **Yes** | `go_constants_operators` |
| Arbitrary-precision constant arithmetic | `CONST Wide = 1 << 100` … `Wide >> 98` | **Yes** | `go_constants_operators` |
| Typed constants `const x T = v` | `CONST x AS T = v` | **Yes** | A constant of a named type, a Go type or a sized type (`BYTE`, `UINT16` …) is typed in the Go: `CONST Monday AS Weekday = 1` has Weekday's methods, and `CONST Top AS BYTE = 250` then `Top + 10` is refused by Go (`Top + 10 (constant 260 of type byte) overflows byte`). With BASIC's own words — INTEGER, LONG, SINGLE, DOUBLE, STRING, BOOLEAN — the Go constant stays untyped, so it goes on mixing with every number type as a number written in place does. `go_constants_operators` |
| `const ( … )` blocks and `iota` | `ENUM Name … END ENUM` | **Different** | ENUM numbers from 0, each one more than the last, with explicit values allowed; there is no `iota` expression (`1 << iota`). `CONST (` → `expected IDENT, got ( instead`. `go_constants_operators` |

### Types

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `bool` | `BOOLEAN` | **Yes** | `go_types_basic` |
| `int`, `int8`…`int64`, `uint`…`uint64`, `uintptr`, `byte`, `rune` | `INTEGER`/`INT`, `INT8`…`INT64` (`LONG`), `UINT`…`UINT64`, `UINTPTR`, `BYTE`, `RUNE` | **Yes** | Including Go's wrap-around on overflow. `go_types_basic` |
| `float32`, `float64` | `SINGLE`/`FLOAT32`, `DOUBLE`/`FLOAT64` | **Yes** | `go_types_basic` |
| `complex64`, `complex128` | `COMPLEX64`, `COMPLEX128` | **Yes** | Arithmetic, comparison, conversion between the two, `math/cmplx`. To the compiler they are opaque, like a type from a Go package, so mixing one with an INTEGER variable is Go's error (`cannot combine z * n — types complex128 and int do not match`): write `z * Complex(n, 0)`. `go_types_basic` |
| `string` (immutable bytes, UTF-8) | `STRING` | **Yes** | `Len` counts bytes, `s[i]` is a byte, `s[a:b]` slices bytes. `go_types_basic` |
| `[]byte(s)`, `[]rune(s)`, `string(b)`, `string(r)` | `[]BYTE(s)`, `[]RUNE(s)`, `STRING(b)`, `STRING(r)` | **Yes** | `go_types_basic` |
| Array types `[N]T` (values, comparable, nested) | `[N]T` | **Yes** | `go_arrays_slices` |
| Slice types `[]T` | `[]T` | **Yes** | `go_arrays_slices` |
| Struct types | `TYPE Name … END TYPE` | **Yes** | `go_structs_pointers` |
| Anonymous struct types `struct{…}` | `TYPE{X AS INTEGER, Y AS STRING}` | **Yes** | As the type of a variable, field, parameter or list element, and as a literal: `TYPE{X AS INTEGER, Y AS INTEGER}{1, 2}`. Each field is written `name AS type`, with a tag in backticks if wanted. `go_structs_pointers` |
| Struct tags | a backtick string after the field's type | **Yes** | Read by `encoding/json`. `go_structs_pointers` |
| Embedded fields (struct in struct, Go type in struct) | `EMBED T`, `EMBED pkg.T` | **Yes** | Fields and methods are promoted. `go_structs_pointers` |
| Embedded pointer `*T` | `EMBED POINTER TO T` | **Yes** | Fields and methods are promoted through the pointer; the literal names it by the type, `Car{Engine: @Engine{…}}`. `go_structs_pointers` |
| Pointer types `*T`, `**T` | `POINTER TO T` | **Yes** | `go_structs_pointers` |
| Function types | `FUNCTION(T1, T2) AS R`, `FUNCTION(T) AS (R1, R2)`, `SUB(T)` | **Yes** | `go_functions_closures` |
| Interface types (method sets) | `INTERFACE … END INTERFACE` | **Yes** | `go_methods_interfaces` |
| Embedded interfaces | `EMBED Other`, `EMBED io.Reader` inside an INTERFACE | **Yes** | `go_methods_interfaces` |
| `any` / `interface{}` | `ANY` | **Yes** | `go_methods_interfaces` |
| Type-set interfaces (`~int \| float64`) | `INTEGER OR ~DOUBLE` on a line of an INTERFACE, or after AS in a type parameter | **Yes** | `OR` is Go's `\|` and `~T` means any type made from T. A type set may share an INTERFACE with methods. `go_generics` |
| Map types | `MAP OF K TO V` | **Yes** | Any comparable key, any value type. `go_maps` |
| Channel types, incl. `<-chan T` and `chan<- T` | `CHAN OF T`, `RECEIVE CHAN OF T`, `SEND CHAN OF T` | **Yes** | `go_concurrency` |
| Type definitions `type T U` | `TYPE T AS U` | **Yes** | A new type that can carry methods. `go_constants_operators`, `go_methods_interfaces` |
| Alias declarations `type T = U` | `TYPE T = U` | **Yes** | Another name for the same type (no conversion needed, and it has U's methods), where `TYPE T AS U` makes a new one. `go_types_basic` |
| Zero values | the same | **Yes** | `go_types_basic` |

### Generics

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Generic functions, type inference | `FUNCTION F(OF T AS Constraint)(args) AS T` | **Yes** | `go_generics` |
| Several type parameters | `(OF T, U)` | **Yes** | `go_generics` |
| Constraints: `any`, `comparable`, a Go constraint, a method-set interface | `ANY`, `COMPARABLE`, `cmp.Ordered`, a DBasic `INTERFACE` | **Yes** | `go_generics` |
| Explicit instantiation `F[T](…)` | `F(OF T)(…)`, `pkg.F(OF []INTEGER)(…)` | **Yes** | `go_generics` |
| Generic types and their methods | `TYPE Stack(OF T)`, used as `Stack OF INTEGER`, `Pair OF (STRING, INTEGER)` | **Yes** | `go_generics` |
| Composite literal of a generic type `Tree[string]{…}` | `Tree OF STRING{Val: "l"}`, `Pair OF (STRING, INTEGER){"k", 1}`, `@Tree OF STRING{…}` | **Yes** | `go_generics` |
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
| A method named like a reserved word (`Next`, …) | `FUNCTION (r AS T) Next() AS BOOLEAN` | **Yes** | After the receiver, and in an INTERFACE, a method may have any name: Next, Select, Type, End, Print, If, Loop are all exercised, declared and called. `go_methods_interfaces` |
| Declaring your own packages | `INCLUDE "file.dbas"` | **No** | A program is always one `package main`; INCLUDE pastes source in. Investigated, and left out because a second package cannot be made *sound* yet, for two reasons that are both about the compiler's own design. (1) The runtime behind PRINT, INPUT, files, DATA and ERR is written into each generated file and keeps state there — the cursor column, the one reader on the keyboard, the table of open files. A second package would get a second copy, and `PRINT a, b` or `INPUT` on either side of the package line would silently disagree (two readers on one keyboard lose lines). The runtime has to become one shared, importable package first. (2) To the analyzer an imported package is Go it cannot see into, so a DBasic package imported by a DBasic program would lose, at its boundary, exactly what makes it DBasic: names in any case, numbers that mix, `BYREF`, array bounds. The compiler would have to read the package's declarations. What is settled is the export rule, which is not the obstacle: a name declared with a capital first letter is exported, spelled as declared. Until then a program of many files is many `INCLUDE`s in one package (`examples/DBtui` is 20,000 lines that way), and code for others to share is a Go package, which DBasic imports. |

### Expressions

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Struct literals, keyed and positional; `&T{…}` | `Point{X: 1, Y: 2}`, `Point{1, 2}`, `@Point{…}` | **Yes** | `go_structs_pointers` |
| Slice literals | `[]INTEGER{1, 2, 3}`, `[]ANY{1, "s"}`, `[]POINTER TO T{…}` | **Yes** | `go_arrays_slices`, `go_statements` |
| Elided inner types `[][]int{{1, 2}}` | `[][]INTEGER{[]INTEGER{1, 2}}` | **Different** | The inner type must be written out; `{{1, 2}}` → `expected string key in JSON object`. `go_arrays_slices` |
| Array literals `[3]int{…}`, `[...]int{…}` | `[3]INTEGER{1, 2, 3}`, `[...]STRING{"a", "b"}`, `[5]INTEGER{1: 10, 3: 30}` | **Yes** | `go_arrays_slices` |
| Map literals `map[K]V{…}` | `MAP OF STRING TO INTEGER{"a": 1, "b": 2}`; `Ages{"ann": 30}` and `url.Values{"q": xs}` for a named map type | **Yes** | Keys and values are any expressions; the literal may run over several lines and end with a comma. (`{"k": v}` with no type is still a `JSON`, Go's `map[string]any`.) `go_maps`, `go_packages` |
| Function literals, closures capturing by reference | `FUNCTION(…) AS T … END FUNCTION`, `SUB(…) … END SUB` | **Yes** | `go_functions_closures` |
| Loop variable captured per iteration (Go 1.22) | `FOR EACH` yes; `FOR i = …` no | **Different** | A `FOR` counter is one variable for the whole loop, so closures made in it all see its final value (`40 40 40`); `FOR EACH` variables are per pass (`10 20 30`). `go_functions_closures` |
| Selectors, automatic pointer dereference | `p.Field`, `p.Method()` | **Yes** | `go_structs_pointers` |
| Method values `v.Method` | `DIM f = v.Method`, `DIM f AS SUB(INTEGER) = v.Method` | **Yes** | `go_functions_closures` |
| Method expressions `T.Method` | `Acc.Add` | **Yes** | The method as a function that takes the receiver first. For a method with a pointer receiver the compiler writes Go's `(*Acc).Add` and the first argument is a pointer. That is for the program's own types. A Go type's method is written as in Go when its receiver is a value (`time.Duration.String`); for a pointer receiver there is no spelling (`strings.Builder.Len` → `needs pointer receiver (*strings.Builder).Len`). `go_functions_closures` |
| Index expressions on arrays, slices, strings, maps | `a[i]`, `m[key]` (also `a(i)` for DIM arrays) | **Yes** | `go_arrays_slices`, `go_maps` |
| Indexing through a pointer to an array `p[i]` | `(^p)[i]` | **Different** | `pa[1]` → `cannot index type POINTER TO INTEGER()`. `go_arrays_slices` |
| Indexing a named Go map type (`http.Header`, `url.Values`) | `h["Accept"]`, `v, ok = h[key]`, `h[key] = xs` | **Yes** | `go_packages` |
| Comma-ok map lookup | `v, ok = m[key]` | **Yes** | `go_maps` |
| Slice expressions `a[lo:hi]`, `a[:hi]`, `a[lo:]`, `a[:]` | the same | **Yes** | `go_arrays_slices` |
| Full slice expressions `a[lo:hi:max]` | the same | **Yes** | `go_arrays_slices` |
| Type assertions `x.(T)`, `v, ok := x.(T)` | `x.(T)`, `v, ok = x.(T)`, `x.(POINTER TO T)` | **Yes** | `go_methods_interfaces` |
| Calls; passing functions; calling a literal in place | the same | **Yes** | `go_functions_closures` |
| Conversions `T(x)` | `DOUBLE(n)`, `UINT8(x)`, `Celsius(37)`, `time.Duration(ms)` | **Yes** | Mixed numeric types also convert without being asked. `go_types_basic` |
| Conversions to a pointer type `(*T)(p)` | `(POINTER TO T)(p)` | **Yes** | Which is what turns an `unsafe.Pointer` back into a pointer. `go_structs_pointers` |
| Arithmetic `+ - * /`, integer division truncates | the same | **Yes** | `go_constants_operators` |
| Remainder `%` | `MOD` | **Yes** | Same sign rule as Go (`-17 MOD 5` is −2). `go_constants_operators` |
| Unary `-` | `-x` | **Yes** | `-(-x)` and `- -x` included. `go_constants_operators` |
| Unary `+` | `+x` | **Yes** | `go_constants_operators` |
| Shifts `<< >>` | `<<`, `>>` | **Yes** | `go_constants_operators` |
| Bitwise `& \| ^` and unary `^` | `BitAnd(a, b)`, `BitOr`, `BitXor`, `BitNot(a)` | **Different** | Functions, because `&` is string concatenation and `^` is exponentiation. `go_constants_operators` |
| Bit clear `&^` | `BitAndNot(a, b)` | **Different** | A function, like the other bit operators. `go_constants_operators` |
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
| `%= <<= >>=` | `x MOD= n` (or `x %= n`), `x <<= n`, `x >>= n` | **Yes** | `%=` needs the space before it: `x%= 4` assigns to a variable called `x%`. `go_constants_operators` |
| `&= \|= ^= &^=` | `x = BitAnd(x, m)`, `BitOr`, `BitXor`, `BitAndNot` | **Different** | `&=` is taken (it joins text onto a STRING), and bit operations are functions throughout, so these are written out. `go_constants_operators` |
| `x++`, `x--` | the same | **Yes** | A statement, as in Go: on a variable, a field or an element, at the end of a line, before a `:` or before the ELSE of a one-line IF. Anywhere else two signs are still arithmetic (`5--3` is 8). `go_constants_operators` |
| `if` / `else if` / `else` | `IF … THEN … ELSEIF … ELSE … ENDIF` | **Yes** | `go_statements` |
| `if` and `switch` with an init statement | the statement on the line before | **Different** | No one-line spelling was added: BASIC has nothing that reads as "first do this, then test that" inside an IF. The two-line form does the same work, except that the variable lives on after the IF. `go_statements` |
| `for` with init; condition; post | `FOR i = a TO b STEP c` | **Different** | Counting loops only, and the bound is included; anything else is a WHILE or DO. `go_statements` |
| `for cond {}`, `for {}` | `WHILE … WEND`, `DO … LOOP` | **Yes** | `go_statements` |
| `for range` over a slice, array, map, channel | `FOR EACH v IN xs`, `FOR EACH k, v IN xs` | **Yes** | `go_statements` |
| `for range` over an integer (Go 1.22) | `FOR EACH i IN 3` | **Yes** | `go_statements` |
| `for range` over a string | `FOR EACH i, ch IN s` | **Different** | `i` is the byte offset as in Go, but `ch` is a one-character STRING, not a RUNE. Range over `[]RUNE(s)` for code points. `go_statements`, `go_types_basic` |
| `for range` over a function, two values (`iter.Seq2`, Go 1.23) | `FOR EACH k, v IN seq` | **Yes** | Go's iterators and ones written in DBasic. `go_statements` |
| `for range` over a function, one value (`iter.Seq`) | `FOR EACH v IN seq` | **Yes** | Go must be told how many variables to bind, so the compiler has to know the collection is a one-value iterator. It does for a DBasic function type, for anything declared `iter.Seq OF T`, and for the standard library's iterator functions called in place (`slices.Values`, `slices.Chunk`, `maps.Keys`, `maps.Values`, `strings.Lines`, `strings.SplitSeq` …). The result of any other Go function goes into a variable declared `AS iter.Seq OF T` first; ranged directly it is taken for a list (`range over … permits only one iteration variable`). `go_statements` |
| `switch` on a value, case lists, `default` | `SELECT CASE x` … `CASE 2, 3` … `CASE ELSE` | **Yes** | Plus ranges (`CASE 1 TO 5`) and comparisons (`CASE IS > 5`), which Go lacks. `go_statements` |
| Tagless `switch { case cond: }` | `SELECT CASE TRUE` | **Different** | `go_statements` |
| `fallthrough` | `FALLTHROUGH` | **Yes** | The last statement of a CASE; also with `CASE 1 TO 5` and `CASE IS > 5`. Anywhere else: `FALLTHROUGH must be the last statement of a CASE that has another CASE after it`. `go_statements` |
| Type switch, with the variable narrowed per case | `SELECT TYPE v` … `CASE INTEGER` … `CASE NIL` | **Yes** | `go_statements`, `go_methods_interfaces` |
| `select` with receive, send and `default` cases | bare `SELECT` with `CASE RECEIVE v FROM ch`, `CASE RECEIVE v, ok FROM ch`, `CASE SEND x TO ch`, `CASE ELSE` | **Yes** | `go_concurrency` |
| `break`, `continue` | `EXIT FOR` / `EXIT DO` / `EXIT WHILE`, `CONTINUE` | **Yes** | `go_statements` |
| `break` inside a `switch` inside a loop | `EXIT FOR` leaves the loop | **Different** | Go's bare `break` would leave only the switch; a CASE never needs a break. `go_statements` |
| Labelled `break` / `continue` | `EXIT FOR label`, `EXIT WHILE label`, `EXIT DO label`, `CONTINUE label` | **Yes** | The label goes on the line before the loop it names. `EXIT FOR nowhere` → `no loop around this statement is labelled nowhere`. `go_statements` |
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
| `new` | `NEW(TypeName)`, or `@T{}` | **Different** | The argument is the name of a type — `NEW(Point)`, `NEW(INTEGER)` — not a type expression: `NEW(POINTER TO T)` and `NEW([]T)` do not parse. `go_structs_pointers` |
| `min`, `max` | `Min(a, b)`, `Max(a, b)` | **Different** | Exactly two numbers: `Min(3, 1, 2)` → `wrong number of arguments: expected 2, got 3`; strings are refused. `go_constants_operators` |
| `clear` | `CLEAR(m)`, `CLEAR(xs)` | **Yes** | `go_maps` |
| `close` | `CLOSE(ch)` | **Yes** | `go_concurrency` |
| `complex`, `real`, `imag` | `Complex(re, im)`, `Real(z)`, `Imag(z)` | **Yes** | Whole-number arguments to `Complex` are converted for you. `go_types_basic` |
| `panic`, `recover` | `PANIC(v)`, `RECOVER()` | **Yes** | Including recovering Go's own run-time panics. `go_functions_closures` |
| `print`, `println` | `Println(a, b)`; `PRINT` for everyday output | **Different** | `Println(…)` is Go's `println` (unformatted, to standard error). Go's `print` has no spelling of its own, PRINT being the statement that writes to standard output. `go_functions_closures` |

### Packages

| Go | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Import with the default name | `IMPORT "encoding/hex"` | **Yes** | `go_packages` |
| Import with an alias | `IMPORT "math" AS m` | **Yes** | `go_packages` |
| Blank import | `IMPORT _ "embed"` | **Yes** | `go_packages` |
| Dot import | `IMPORT . "path"` | **Yes** | The package's names are then used bare, in Go's letter case. In a program with a dot import the compiler cannot tell a misspelt name from one of the package's, so that check passes to Go; and DBasic's built-ins keep their names (`Join` is the built-in, not `path.Join`), so a program cannot use a built-in and dot-import a package that has the same name: `Abs already declared through dot-import of package math`. `go_packages` |
| Calling the standard library; Go types as variables, fields, parameters | `strings.ToUpper(s)`, `DIM b AS bytes.Buffer`, `w AS POINTER TO bufio.Writer` | **Yes** | strings, strconv, math, bytes, bufio, fmt, os, time, regexp, sort, errors, container/list, text/template, unicode/utf8, encoding/hex, encoding/json, sync, sync/atomic, slices, maps, cmp, io. `go_packages` |
| `(value, error)` results; `errors.Is`, `errors.As`, `%w` | `n, err = strconv.Atoi(s)` | **Yes** | `go_packages`, `go_methods_interfaces` |
| Go calling back into DBasic | a FUNCTION/SUB literal or name as the argument | **Yes** | `sort.Slice`, `sort.Search`, `strings.Map`, `slices.SortFunc`, `sync.Once.Do`, template functions. `go_packages`, `go_generics` |
| Third-party modules | `IMPORT "github.com/x/y"`, `IMPORT "…@v1.2.3"` to pin | **Yes** | Not in the suite, which must run with no network. The passing programs are `examples/DBtui`, `examples/termserve`, `examples/contacts` and the games, all built by `tools/verify.sh`; a `lipgloss` call was also built by hand with `dbasic build --offline`. |
| Implementing `fmt.Stringer` | a `String() AS STRING` method | **Yes** | `go_methods_interfaces` |
| Implementing `sort.Interface` | `Len`, `Less`, `Swap` methods on a `TYPE … AS []T` | **Yes** | `go_methods_interfaces` |
| Implementing `io.Reader`, `io.Writer` | `Read(p AS []BYTE) AS (INTEGER, ERROR)`, `Write(…)` | **Yes** | Used by `io.ReadAll`, `io.Copy`, `fmt.Fprintf`. `go_methods_interfaces` |
| Implementing `error` | an `Error() AS STRING` method | **Yes** | A value of the type (or a pointer to one, whichever has the method) can then be returned as, assigned to and passed as an ERROR, and works with `errors.As`/`Is`/`Unwrap`. `go_methods_interfaces` |
| Package `unsafe` | `unsafe.Sizeof(x)`, `unsafe.Pointer(@x)`, `(POINTER TO T)(p)` | **Yes** | `go_packages`, `go_structs_pointers` |
| cgo | `CGO` … `END CGO`, then `IMPORT "C"` | **Yes** | The lines between `CGO` and `END CGO` are C, taken as they stand (an apostrophe there is a character constant, not a comment), and become the comment above `import "C"`; `C.name` then reaches C functions, types, structs and `#define`s. `CGO` is not a reserved word: it begins a block only alone on its line with an `END CGO` below. Building needs a C compiler and `CGO_ENABLED=1`, and says so plainly when either is missing (`this program uses cgo … and no C compiler was found`); `--target` cross-builds are refused (`cannot be cross-compiled with --target`), since they are made with cgo off. `check`, `emit`, `fmt` and `doc` never compile the C. `go_cgo` (skipped where there is no C compiler) |
| `//go:embed` | `EMBEDDED name AS type FROM "path"` | **Yes** | A program-wide variable holding the contents of files, put in when the program is built: `EMBEDDED banner$ FROM "banner.txt"` (a STRING; also the type with no AS), `AS BYTES`, or `AS embed.FS FROM "static", "templates/*.html"` for several files and directories. The word is EMBEDDED because `EMBED` already places a type inside a TYPE. Paths are relative to the program and confined to its directory as INCLUDE is: `"../x"` → `is not a file the program can embed`; a link that leads outside → `escapes the project directory` (unless `--allow-external-includes`). `go_embed` |
| Other compiler directives (`//go:build`, `//go:generate`, `//go:noinline` …) | `dbasic build --target os/arch` for `//go:build` | **No** | A program is one generated file, so there is nothing for a build constraint to choose between: `--target` picks the system instead, and `runtime.GOOS` can be tested when running. `//go:generate` is a development-time tool run by `go generate`, not part of a program, and has no meaning for a file that is itself generated. The function pragmas (`//go:noinline`, `//go:nosplit`, `//go:linkname`) steer the Go compiler and have not been given a spelling: comments are not carried into the generated Go. |

## Classic BASIC

Ordered by subject, covering the QBasic / QuickBASIC 4.5 statements and
functions.

### Program structure

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Program starts at its first statement | the same (or `SUB Main()`) | **Yes** | `basic_program_structure` |
| Line numbers | the same | **Yes** | On every line, including the ones that close a block (`130 NEXT`, `160 END IF`), which `GOTO` can then aim at. `basic_program_structure`, `basic_jumps` |
| Alphanumeric labels `Name:` | the same | **Yes** | `basic_jumps` |
| `REM` and `'` comments | the same | **Yes** | `basic_program_structure` |
| `:` between statements | the same | **Yes** | `basic_program_structure` |
| `_` line continuation | the same | **Yes** | `basic_program_structure` |
| Names in any letter case | the same | **Yes** | `basic_program_structure` |
| `END`, `STOP`, `SYSTEM` | the same | **Yes** | `basic_program_structure`, `basic_jumps`, `basic_screen_system` |
| `'$DYNAMIC` / `'$STATIC` / `'$INCLUDE: 'file'` metacommands | the same | **Yes** | `'$DYNAMIC` and `'$STATIC` are read and change nothing: every array can be REDIMmed. `'$INCLUDE: 'file'` is `INCLUDE "file"`, confined to the project directory in the same way. `basic_devices`; the include by `TestMetacommandInclude` in `pkg/preprocessor` |
| `CHAIN`, `RUN "file"` | the same words, given a program that has been built | **Different** | There is no interpreter at run time to load a source file, so the file named is an executable: this program ends and that one runs with the same screen and keyboard. `COMMON` variables are not handed over. `RUN` with no name, or a line number, is refused: `RUN with no program name is not supported`. `basic_chain` |
| `COMMON` | the same, as `DIM SHARED` | **Different** | One program is the whole of it, so a COMMON variable is a variable every SUB can see; nothing passes to a CHAINed program. `basic_classic_forms` |
| `CLEAR`, `TRON`/`TROFF`, `FRE` | accepted | **Different** | `CLEAR` sets nothing aside and leaves variables as they are; `TRON` and `TROFF` trace nothing (use Delve: `break file.dbas:42`); `FRE(x)` is the memory the Go runtime holds and is not using. `basic_devices` |

### Variables and types

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| Implicit variables (first use creates one) | the same, in a program that says `OPTION IMPLICIT` | **Different** | Off unless asked for: without the option `x = 5` is still `undefined: x`, because "a misspelt name is an error, not a new variable holding zero". With `OPTION IMPLICIT` a name first met without a declaration is a variable: of the type its suffix gives (`a$`, `n%`, `big&`, `x!`, `d#`), else what a `DEFINT`-family statement above says for its first letter, else DOUBLE. Module-level code has its own variables and each SUB and FUNCTION its own; a name in a `SHARED` (and any name a `DEF FN` uses) is the whole program's. An array used without DIM has subscripts 0 to 10 in each direction. `LET` and the counter of a `FOR` follow the same rule there. `OPTION EXPLICIT` with `OPTION IMPLICIT` → `OPTION EXPLICIT and OPTION IMPLICIT cannot both be given`. `basic_implicit` (reads `basic_implicit.in`) |
| `DIM x AS type`, several on a line | the same; also `DIM x AS INTEGER = 5` | **Yes** | `basic_program_structure` |
| `LET` | the same; `LET` also creates the variable | **Yes** | `basic_program_structure` |
| Type suffixes `$ % ! #` | the same; the suffix is part of the name | **Yes** | `basic_program_structure` |
| Type suffix `&` (LONG) | the same | **Yes** | `&` also joins strings, so it is the suffix where nothing that could be joined on follows it (`c& = 5`, `c& + 1`, `f&(x)` once `f&` is declared) and the operator otherwise (`a&b`, `n&"x"`). `basic_classic_forms` |
| Type suffixes on numbers (`5#`, `3!`, `7%`, `100000&`) | the same | **Yes** | `!` and `#` make the number a fraction (`7# / 2` is 3.5). `basic_classic_forms` |
| `DEFINT` / `DEFSNG` / `DEFDBL` / `DEFSTR` / `DEFLNG` | the same | **Yes** | They give a type to names that are declared without one -- `DIM n`, a parameter, a FUNCTION's result -- from the statement on. A name no DEF covers still needs a type (there is no default of SINGLE). `basic_classic_forms` |
| `INTEGER` (16-bit), `LONG` (32-bit) | `INTEGER`, `LONG` — both 64-bit | **Different** | `32767 + 1` is 32768, not an overflow error. `basic_types` |
| `SINGLE`, `DOUBLE`, `STRING` | the same | **Yes** | `basic_types` |
| Mixing numeric types; a fraction stored in an INTEGER rounds to nearest (even) | the same | **Yes** | `basic_types` |
| Fixed-length strings `STRING * n` | the same | **Yes** | Padded with spaces or cut on every assignment; as a variable, an array element or a TYPE field; `n` a number or a CONST. It starts out as n spaces and its length is counted in bytes. `basic_records` |
| `CONST` | the same, several on a line, `$` names | **Yes** | `basic_program_structure` |
| `TYPE … END TYPE` records, nested, copied on assignment | the same | **Yes** | `basic_types` |
| Arrays inside a TYPE | the same: `scores(1 TO 5) AS INTEGER` | **Yes** | Stored in the record and copied with it; the bounds are numbers or CONSTs. (A `[]T` field is a Go slice, which the record only refers to.) `basic_records` |
| `&H` and `&O` constants | the same (also `&B`) | **Yes** | `basic_types` |
| `D` exponent (`1D+2`) | the same | **Yes** | `basic_classic_forms` |
| `SWAP` | the same | **Yes** | `basic_screen_system` |

### Arrays

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `DIM a(n)` with subscripts 0 to n; `a(i)` | the same (a type is required) | **Yes** | `DIM a(10)` with no type → `DIM a needs a type`. `basic_arrays` |
| Multi-dimensional arrays | the same | **Yes** | `basic_arrays` |
| `DIM a(lo TO hi)` | the same | **Yes** | Negative bounds too, and each subscript its own. The lower bound must be known when compiling (a number or a CONST: `the lower bound of a must be known when compiling`); the upper one may be anything. `basic_bounds` |
| `OPTION BASE 1` | the same | **Yes** | `basic_option_base` |
| `LBOUND`, `UBOUND` | the same | **Yes** | They report the bounds written with TO. `basic_arrays`, `basic_bounds` |
| `UBOUND(a, dimension)` | the same | **Yes** | `basic_bounds` |
| `REDIM`, `REDIM PRESERVE` | the same, on an array already DIMmed | **Different** | REDIM cannot be the first declaration: `REDIM target b was not declared (use DIM b() AS T first)`. `REDIM a(1 TO n)` works; an array keeps the lower bound it was first given (`REDIM cannot move the lower bound of a`). `basic_arrays`, `basic_bounds` |
| `ERASE` | the same | **Yes** | `basic_arrays` |
| Array parameters `a() AS INTEGER` | `a AS []INTEGER` | **Different** | `SUB Fill(a() AS INTEGER)` → `expected AS, got ( instead`. Elements are shared with the caller, as in BASIC. A lower bound written with TO belongs to the variable it was declared for: inside the SUB the same array counts from 0 (or the OPTION BASE). `basic_arrays` |
| Arrays of records | the same | **Yes** | `basic_arrays` |

### Control flow

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `IF … THEN …` on one line, with `ELSE`, with `:` | the same | **Yes** | `basic_control_flow` |
| Block `IF` / `ELSEIF` / `ELSE` / `END IF` | the same (`ENDIF` too) | **Yes** | `basic_control_flow` |
| `IF x THEN 100`, `IF x GOTO 100` | the same | **Yes** | `basic_jumps` |
| `SELECT CASE` with values, lists, `TO` ranges, `IS` comparisons, `CASE ELSE`, strings | the same | **Yes** | `basic_control_flow` |
| `FOR … TO … STEP` / `NEXT [var]`, negative and fractional steps | the same | **Yes** | `basic_control_flow` |
| `NEXT j, i` | the same | **Yes** | `basic_bounds` |
| The FOR counter keeps its value after the loop | the same | **Yes** | Whether it was DIMmed first or the loop created it, and also when the loop sits inside an IF or another loop. `basic_control_flow`, `basic_bounds` |
| `WHILE … WEND` | the same | **Yes** | `basic_control_flow` |
| `DO WHILE`, `DO UNTIL`, `LOOP WHILE`, `LOOP UNTIL`, `DO … LOOP` | the same | **Yes** | `basic_control_flow` |
| `EXIT FOR`, `EXIT DO` | the same (plus `EXIT WHILE`, `CONTINUE`) | **Yes** | `basic_control_flow` |
| `GOTO` | the same | **Different** | May leave a block but not jump into one (a Go rule); `GOTO` into a FOR body fails in the Go build. `basic_jumps` |
| `GOSUB` / `RETURN` | the same | **Different** | The label…RETURN text must be at the outer level of its routine: `GOSUB S: the subroutine's label is inside an IF or a loop`. `basic_jumps` |
| `ON n GOTO`, `ON n GOSUB` | the same | **Yes** | `basic_jumps` |
| `ON ERROR GOTO label` traps run-time errors | the same | **Different** | Trapped: every error the classic statements raise (a missing file in `OPEN`, `READ` past the DATA, `ERROR n` …), a whole-number division by zero, a subscript out of range, an ERROR value handed back by a call, and any of these inside a SUB the statement calls. Not trapped: an error in the condition of an IF or a loop, the bounds of a FOR or the value of a SELECT CASE (only whole statements are guarded), or in a `LET` / `DIM x = value` that creates its variable; a fractional division by zero (the result is infinity, as in Go) and overflow (Go wraps round). The handler's label must be at the outer level of its routine, and the handler is entered only by an error or from its top. `basic_errors`, `basic_jumps` |
| `RESUME`, `RESUME NEXT`, `RESUME label`, `ERR`, `ERL`, `ERROR n`, `ON ERROR GOTO 0` | the same | **Yes** | `RESUME NEXT` works inside loops and IF blocks. `ERL` is the last numbered line passed, as it was. `ON ERROR RESUME NEXT` is there too. `basic_errors` |
| Event trapping (`ON TIMER`, `ON KEY`, `KEY ON`) | `ON TIMER(n) GOSUB label`, `TIMER ON/OFF/STOP`; `ON KEY(n) GOSUB label`, `KEY(n) ON/OFF/STOP` | **Different** | The program looks for events between its statements, as QuickBASIC did — one flag is read before each statement, and only in a program that traps events — and the subroutine runs there, on the main goroutine, never inside another handler; the clock and the keyboard are watched by goroutines that only set the flag. `STOP` holds one event back until `ON`; `OFF` forgets it. `SLEEP n` ends early when an event arrives. Different: `n` in `ON TIMER(n)` may be a fraction of a second; the keys are F1–F10 (1–10), the arrows (11–14) and F11/F12 (30, 31), not the user-defined 15–25; an event waits while the program is inside `INPUT` or a call into Go; a handler's label sits at the outer level of its routine, like any GOSUB target; `KEY ON` / `KEY OFF` (the function-key line) are accepted and do nothing. `ON PEN`, `ON STRIG`, `ON COM`, `ON PLAY` → `ON PEN (event trapping) is not supported`. `basic_events` (reads `basic_events.in`) |

### Procedures

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `SUB name (params)` … `END SUB`, `FUNCTION` … `END FUNCTION` | the same | **Yes** | `basic_procedures` |
| `SUB name` with no parameter list | the same | **Yes** | `FUNCTION name%` and `DECLARE SUB name` likewise (a FUNCTION is still called with brackets: `name%()`). `basic_classic_forms` |
| Result by assigning to the function's name; `name%`/`name$` functions | the same (or `RETURN value`) | **Yes** | `basic_procedures` |
| Calling a SUB with no brackets; `CALL` | the same | **Yes** | Also for a SUB named after a reserved word that begins no statement (`Explicit v`). `basic_procedures`, `basic_classic_forms` |
| Arguments passed by reference by default | by value unless the parameter says `BYREF` | **Different** | A SUB that assigns to its parameter does not change the caller's variable. `basic_procedures` |
| `BYVAL` | the same | **Yes** | `basic_procedures` |
| `DECLARE SUB` / `DECLARE FUNCTION` | accepted and not needed | **Yes** | `basic_procedures` |
| `DEF FN` on one line | the same | **Yes** | `basic_procedures` |
| Multi-line `DEF FN … END DEF`, `EXIT DEF` | the same | **Yes** | `basic_classic_forms` |
| `STATIC` variables | the same | **Yes** | `basic_procedures` |
| `SUB name STATIC` | the same | **Yes** | Every variable the routine DIMs keeps its value between calls. (One whose size or starting value is worked out when the routine runs stays an ordinary local.) `basic_classic_forms` |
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
| `WRITE` to the screen | the same | **Yes** | `basic_devices` |
| `LPRINT`, `LPRINT USING` | the same words, to standard error | **Different** | There is no printer to send to. LPRINT writes to standard error, which keeps it apart from what PRINT shows and lets `program 2> listing.txt` (or `2> /dev/lp0`) collect it. `basic_devices` |
| `CLS`, `LOCATE`, `COLOR`, `BEEP` | the same, as ANSI escape codes | **Yes** | `basic_screen_system` |
| `CSRLIN`, `POS(0)`, `WIDTH`, `VIEW PRINT` | the same words | **Different** | `CSRLIN` and `POS(0)` report where the program's own PRINT, LOCATE and CLS have left the cursor (the terminal is not asked, and rows are counted up to the height WIDTH gave, 25 to start with). `WIDTH columns, rows` sends the xterm request to resize, which a terminal may ignore; `WIDTH LPRINT n` and `WIDTH #n, w` are read and do nothing. `VIEW PRINT top TO bottom` sets the ANSI scroll region. In a PRINT they see what that same PRINT has already put on the line — `PRINT "abc"; POS(0)` shows 4 — as each item is worked out after the one before it is printed (a FUNCTION of the program's own that itself prints is still called before its line appears). `basic_devices`, `basic_print_order` |
| `SCREEN`, `PSET`, `LINE`, `CIRCLE`, `PAINT`, `DRAW` | Ebitengine | **No** | `undefined function: SCREEN`; `PSET (1, 1), 2` → `expected = after the list of variables`. By design: a terminal has no pixels, and a graphics window is a library's business, not the language's. Use Ebitengine (`github.com/hajimehoshi/ebiten/v2`), as `examples/games/` do; for full-screen text, the Charm packages. |
| `SOUND`, `PLAY` | Ebitengine audio | **No** | `undefined function: SOUND`, `undefined function: PLAY`. By design, with graphics: there is no PC speaker to drive. `BEEP` rings the terminal bell; for tones and music use Ebitengine's `audio` package (`examples/games/pacman`). |

### Keyboard input

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `INPUT var`, several variables, typed variables, `?Redo from start` | the same | **Yes** | `basic_input` |
| `INPUT "prompt"; var` adds `? `; plain `INPUT` prints `? ` | the prompt is printed as written, and nothing is added | **Different** | Put the `? ` in the prompt. `basic_input` |
| `LINE INPUT` | the same | **Yes** | `basic_input` |
| `INKEY$` | the same | **Yes** | `""` when no key is waiting, else the key; an arrow or function key is `CHR$(0)` and its scan code (up is `CHR$(0) + "H"`), Enter is `CHR$(13)`, Backspace `CHR$(8)`. A program that uses it runs with the terminal reading single keys without echo (output and Ctrl+C are untouched), goes back to lines around `INPUT` and `LINE INPUT`, and restores the terminal however it ends — `END`, `SYSTEM`, `STOP`, running off the end, a panic, Ctrl+C. It needs no package: termios on Linux, macOS and the BSDs and the console mode on Windows, through the standard library. When input is not a terminal the keys are its bytes. A key sent as an escape sequence the PC keyboard had no code for arrives as `CHR$(27)`. `basic_inkey` (reads `basic_inkey.in`); the terminal modes were checked by hand under a pty |
| `INPUT$(n)` | the same | **Different** | A terminal hands over a line at a time, so the n characters come once Enter is pressed (Enter itself is `CHR$(13)`); what is left of the line waits for the next `INPUT$`. `basic_devices` |

### Strings

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `LEFT$`, `RIGHT$`, `MID$(s, start[, len])` | the same, with or without `$` | **Yes** | `basic_strings` |
| `MID$(s, start, len) = …` statement | the same | **Yes** | `basic_classic_forms` |
| `LEN`, `INSTR(s, f)`, `INSTR(start, s, f)` | the same | **Yes** | `basic_strings` |
| `UCASE$`, `LCASE$`, `LTRIM$`, `RTRIM$` | the same | **Yes** | `basic_strings` |
| `SPACE$`, `STRING$(n, char or code)` | the same | **Yes** | `basic_strings` |
| `STR$` | the same name | **Different** | No leading space for a positive number: `STR$(42)` is `42`. `basic_strings` |
| `VAL` | the same name | **Different** | A number followed by other text gives 0 (`VAL("12abc")`), and `&H` text is not read (both measured by hand); plain numbers agree. `basic_strings` |
| `ASC`, `CHR$`, `HEX$`, `OCT$` | the same | **Yes** | `basic_strings` |
| `+` concatenation, string comparison | the same (and `&`) | **Yes** | `basic_strings` |
| `LSET`, `RSET` | the same | **Yes** | `basic_classic_forms`, `basic_records` |
| `MKI$`, `MKL$`, `MKS$`, `MKD$`, `CVI`, `CVL`, `CVS`, `CVD` | the same | **Yes** | 2, 4, 4 and 8 bytes, low byte first, IEEE for the fractions -- QuickBASIC 4.5's own layout. A number too big for its bytes is error 6, Overflow. `basic_records` |

### Maths and operators

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `+ - *`, `^`, unary minus | the same | **Yes** | `basic_math` |
| `/` always gives a fraction | `/` on two whole numbers gives a whole number | **Different** | `17 / 5` is 3. Deliberate (Go's rule). A fraction written on either side gives a fraction — `n / 2.0`, `34.0 / n`, `DOUBLE(n) / 2`. `basic_math` |
| `\` integer division, `MOD` | the same | **Yes** | Fractional operands of `\` are rounded first, as in BASIC. `basic_math` |
| `MOD` with fractional operands | the same | **Yes** | Rounded to whole numbers first: `7.5 MOD 2` is 0. `basic_classic_forms` |
| Precedence of `\` and `MOD` (below `*` `/`) | they rank with `*` and `/` | **Different** | `7 \ 2 * 2` is 6 here and 1 in QBasic. The rest of the table agrees (`-2 ^ 2` is −4, `NOT` below comparison, `AND` above `OR`). `basic_math` |
| `ABS`, `SGN`, `INT`, `FIX`, `CINT`, `CLNG`, `CSNG`, `CDBL` | the same | **Yes** | `basic_math` |
| `SQR`, `SIN`, `COS`, `TAN`, `ATN`, `EXP`, `LOG` | the same | **Yes** | `basic_math` |
| `RND`, `RND(n)`, `RANDOMIZE n`, `RANDOMIZE TIMER` | the same | **Yes** | Only the range is pinned; the sequence for a given seed is not QBasic's. `basic_math` |
| `AND`, `OR`, `XOR`, `NOT` are bitwise | they are logical; `BitAnd`, `BitOr`, `BitXor`, `BitNot` for bits | **Different** | `5 AND 3` is `true`, not 1. By design: a condition should read as one, and Go keeps the two apart. For bits use `BitAnd(a, b)`, `BitOr`, `BitXor`, `BitNot`, `BitShl`, `BitShr` (and `<<` `>>`). `basic_math` |
| `EQV`, `IMP` | the same words, logical like `AND` and `OR` | **Different** | `a EQV b` is true when both are true or both false; `a IMP b` is false only for true IMP false. They bind looser than `OR`, IMP loosest. `basic_classic_forms` |
| True is −1 | `TRUE`/`FALSE` are a BOOLEAN | **Different** | `-(a = 5)` → `cannot negate non-numeric type`. `basic_math` |

### Files

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `OPEN … FOR INPUT / OUTPUT / APPEND AS #n` | the same | **Yes** | `basic_files` |
| `OPEN … FOR RANDOM / BINARY`, `LEN =`, `GET`, `PUT` | the same | **Yes** | Records are laid out as QuickBASIC laid them out -- INTEGER 2 bytes, LONG 4, SINGLE 4, DOUBLE 8, `STRING * n` n -- so its files can be read. A value too big for its bytes is error 6, Overflow. `ACCESS` and `LOCK` clauses are read and passed over. `basic_records` |
| `FIELD` | the same | **Yes** | With `LSET`, `RSET`, `PUT #n, r` and `GET #n, r`. `basic_records` |
| Old-style `OPEN "O", #1, "file"` | the same | **Yes** | `basic_devices`, `basic_records` |
| `PRINT #`, `WRITE #` | the same | **Yes** | `basic_files` |
| `INPUT #`, `LINE INPUT #`, `EOF` | the same | **Yes** | `basic_files` |
| `INPUT$(n, #f)` | the same | **Yes** | `basic_records` |
| `CLOSE #n`, `CLOSE n`, `CLOSE` | the same | **Yes** | `basic_files` |
| `FREEFILE` | the same | **Yes** | `basic_files` |
| `LOF`, `LOC`, `SEEK` (function and statement) | the same | **Yes** | `basic_records` |
| `KILL` | the same | **Yes** | With `*` and `?` patterns. `basic_devices`, `basic_records` |
| `NAME old AS new` | the same | **Yes** | `basic_devices` |
| `MKDIR`, `RMDIR`, `CHDIR` | the same | **Yes** | `basic_files`, `basic_devices` |
| `FILES` | the same word | **Different** | One name to a line, in alphabetical order; no heading and no count of free space. `basic_devices` |
| A failed `OPEN` raises a trappable error | the same | **Yes** | Error 53 (70 for a refusal, 75 otherwise) under `ON ERROR GOTO`; with no handler it stops the program with the reason: `panic: OPEN "missing.txt" FOR INPUT: open missing.txt: no such file or directory`. `basic_errors` |

### System

| QBasic | DBasic | Status | Proof, or what happens |
|---|---|---|---|
| `TIMER` | the same | **Yes** | `basic_screen_system` |
| `TIME$` | the same (`hh:mm:ss`) | **Yes** | `basic_screen_system` |
| `DATE$` | the same name | **Different** | `yyyy-mm-dd`, not `mm-dd-yyyy`, and it cannot be assigned to. `basic_screen_system` |
| `SLEEP n` | the same | **Yes** | `basic_screen_system` |
| `SLEEP` with no argument (wait for a key) | the same word; the key is Enter | **Different** | A terminal hands over nothing until Enter is pressed. At the end of the input it returns at once. `basic_devices` |
| `SHELL "command"` | the same | **Yes** | The command has the program's screen and keyboard; `SHELL` alone starts the system's shell. With brackets it is the function: `out, code, errText = Shell("command")` hands the output back instead. `basic_devices`, `basic_screen_system` |
| `ENVIRON$`, `ENVIRON "NAME=value"` | the same | **Yes** | `basic_screen_system`, `basic_devices` |
| `COMMAND$` | the same | **Different** | As typed: it is not turned to capitals. `GetArgs()` gives the arguments one by one. `basic_devices` |
| `PEEK`, `POKE`, `DEF SEG`, `VARPTR`, `CALL ABSOLUTE`, `INP`, `OUT` | — | **No** | `undefined function: PEEK`, `undefined function: POKE`. A Go program has no flat memory to address and no ports: its memory belongs to the garbage collector, which moves and frees it. For bytes use `BYTES` and `[]BYTE`; for hardware, a Go package (`examples/RaspberryPi`); `@x` and `POINTER TO` give real pointers. |

## The programs

| Program | Covers |
|---|---|
| `go_types_basic` | numeric types and overflow, literals (digit separators, hex floats, runes), block comments, conversions, strings, UTF-8, complex numbers, aliases, zero values |
| `go_arrays_slices` | arrays, slices, array and slice literals, slice and full slice expressions, append, copy, len, cap |
| `go_maps` | maps, map literals, comma-ok, delete, clear, range, key and value types, JSON literal |
| `go_structs_pointers` | struct literals, pointers, tags, embedding (also of a pointer), structs with no name, pointer conversion, comparison |
| `go_functions_closures` | results, variadics, closures, method values and expressions, defer, panic, recover, init, println |
| `go_methods_interfaces` | receivers, interfaces, assertions, type switch, methods named after reserved words, Stringer, sort.Interface, io.Reader, io.Writer, error |
| `go_generics` | generic functions and types, constraints, type sets, instantiation, literals of generic types, Go's generic APIs |
| `go_constants_operators` | constants (typed and untyped), ENUM, named types, every operator, assignment forms, increment and decrement |
| `go_statements` | if, for, range over each kind (iterators included), switch, fallthrough, type switch, break and continue (plain and labelled), goto, scope |
| `go_concurrency` | SPAWN, channels, directions, close, select, sync, atomic |
| `go_packages` | imports (also blank and dot), the standard library, Go types, Go's named map types, callbacks, errors, unsafe |
| `go_embed` | EMBEDDED into a STRING, BYTES and an embed.FS, by file, pattern and directory (embeds `embed_data/`) |
| `go_cgo` | CGO … END CGO and IMPORT "C": C functions, types, strings, structs, #define (needs a C compiler; skipped without one) |
| `basic_program_structure` | top-level start, line numbers (also on the lines that close blocks), labels, comments, colons, continuation, LET, CONST, DIM forms, suffixes |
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
| `basic_bounds` | DIM a(lo TO hi), LBOUND/UBOUND of each subscript, REDIM with TO, NEXT j, i, a FOR counter after its block |
| `basic_classic_forms` | DEFINT and relatives, COMMON, the & suffix, number suffixes, D exponent, SUB with no brackets, SUB … STATIC, DEF FN … END DEF, MOD on fractions, EQV, IMP, the MID$ statement, LSET, RSET |
| `basic_records` | STRING * n, arrays in a TYPE, RANDOM and BINARY files, GET, PUT, FIELD, MKI$/CVI and family, LOF, LOC, SEEK, INPUT$(n, #f) |
| `basic_errors` | ON ERROR GOTO, RESUME, RESUME NEXT, RESUME label, ERR, ERL, ERROR n, ON ERROR RESUME NEXT, ON ERROR GOTO 0 |
| `basic_devices` | WRITE, LPRINT, POS, CSRLIN, WIDTH, VIEW PRINT, INPUT$(n), SLEEP, SHELL, ENVIRON, COMMAND$, FRE, CLEAR, TRON, old-style OPEN, NAME, KILL, CHDIR, FILES, metacommands (reads `basic_devices.in`) |
| `basic_chain` | CHAIN |
| `basic_implicit` | OPTION IMPLICIT: undeclared variables and arrays in a line-numbered listing, their types, DEFINT, scope, SHARED (reads `basic_implicit.in`) |
| `basic_print_order` | POS(0) and CSRLIN inside the PRINT that moves them |
| `basic_inkey` | INKEY$: keys, extended keys, alongside INPUT and LINE INPUT (reads `basic_inkey.in`) |
| `basic_events` | ON TIMER, TIMER ON/OFF/STOP, ON KEY, KEY(n) ON/OFF, SLEEP cut short (reads `basic_events.in`) |

To add a row: put the construct in the program for its area (or add a
`go_*.dbas` / `basic_*.dbas`), run the test with `-update`, read the new
`.out`, and add the line to the table.
