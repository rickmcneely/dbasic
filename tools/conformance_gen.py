#!/usr/bin/env python3
# Generates docs/CONFORMANCE.md from the rows below, so the counts in the
# summary are always the counts of the tables.
import sys

Y, D, N = "Yes", "Different", "No"

def P(name):
    return "`%s`" % name

# (section, feature, dbasic spelling, status, proof / what happens)
GO = []
def g(sec, feat, spell, st, note):
    GO.append((sec, feat, spell, st, note))

S = "Lexical elements"
g(S, "Line comments `//`", "`'` or `REM`", D, "Spelled the BASIC way. " + P("basic_program_structure"))
g(S, "Block comments `/* */`", "—", N, "`DIM x AS INTEGER = 5 /* c */` → `unexpected token: *`")
g(S, "Statements end at a newline; `;` separates", "newline; `:` separates; trailing `_` continues", D, "No semicolon insertion to think about. " + P("basic_program_structure"))
g(S, "Identifiers are case-sensitive", "DBasic names are case-insensitive; Go package names keep Go's case", D, "`Total` and `total` are one variable. " + P("basic_program_structure") + ", " + P("go_packages"))
g(S, "Integer literals: decimal, `0x`, `0o`, `0b`", "`42`, `0xFF`, `0o17`, `0b101` (also `&HFF`, `&O17`, `&B101`)", Y, P("go_types_basic"))
g(S, "Digit separators `1_000`", "—", N, "`undefined: _000`")
g(S, "Floating-point literals, exponents", "`3.14`, `1e3`, `2.5e-3`", Y, P("go_types_basic"))
g(S, "Hexadecimal float literals `0x1p4`", "—", N, "`undefined: p4`")
g(S, "Imaginary literals `2i`", "—", N, "No complex numbers at all (see complex types)")
g(S, "Rune literals `'a'`", "`RUNE(97)`, `RUNE(Asc(\"a\"))`", N, "`'` begins a comment: `DIM r AS RUNE = 'a'` → `unexpected token: COMMENT`")
g(S, "Interpreted string literals with `\\n \\t \\\" \\\\ \\u`", "`\"...\"` (a quote may also be doubled: `\"\"`)", Y, P("go_types_basic"))
g(S, "Raw string literals", "`` `...` ``", Y, P("go_types_basic"))

S = "Constants"
g(S, "Untyped constants, constant expressions", "`CONST Limit = 10`, `CONST MB = KB * KB`", Y, P("go_constants_operators"))
g(S, "Arbitrary-precision constant arithmetic", "`CONST Wide = 1 << 100` … `Wide >> 98`", Y, P("go_constants_operators"))
g(S, "Typed constants `const x T = v`", "`CONST x AS T = v`", D, "Accepted, but the Go constant is emitted untyped, so `CONST Monday AS Weekday = 1` then `Monday.Tomorrow()` fails: `Monday.Tomorrow undefined (type untyped int has no field or method Tomorrow)`. Assign it to a `DIM … AS Weekday` first. " + P("go_constants_operators"))
g(S, "`const ( … )` blocks and `iota`", "`ENUM Name … END ENUM`", D, "ENUM numbers from 0, each one more than the last, with explicit values allowed; there is no `iota` expression (`1 << iota`). `CONST (` → `expected IDENT, got ( instead`. " + P("go_constants_operators"))

S = "Types"
g(S, "`bool`", "`BOOLEAN`", Y, P("go_types_basic"))
g(S, "`int`, `int8`…`int64`, `uint`…`uint64`, `uintptr`, `byte`, `rune`", "`INTEGER`/`INT`, `INT8`…`INT64` (`LONG`), `UINT`…`UINT64`, `UINTPTR`, `BYTE`, `RUNE`", Y, "Including Go's wrap-around on overflow. " + P("go_types_basic"))
g(S, "`float32`, `float64`", "`SINGLE`/`FLOAT32`, `DOUBLE`/`FLOAT64`", Y, P("go_types_basic"))
g(S, "`complex64`, `complex128`", "—", N, "`unknown type: COMPLEX128`")
g(S, "`string` (immutable bytes, UTF-8)", "`STRING`", Y, "`Len` counts bytes, `s[i]` is a byte, `s[a:b]` slices bytes. " + P("go_types_basic"))
g(S, "`[]byte(s)`, `[]rune(s)`, `string(b)`, `string(r)`", "`[]BYTE(s)`, `[]RUNE(s)`, `STRING(b)`, `STRING(r)`", Y, P("go_types_basic"))
g(S, "Array types `[N]T` (values, comparable, nested)", "`[N]T`", Y, P("go_arrays_slices"))
g(S, "Slice types `[]T`", "`[]T`", Y, P("go_arrays_slices"))
g(S, "Struct types", "`TYPE Name … END TYPE`", Y, P("go_structs_pointers"))
g(S, "Anonymous struct types `struct{…}`", "—", N, "`DIM v AS STRUCT` → `unknown type: STRUCT`. Every struct type has a name.")
g(S, "Struct tags", "a backtick string after the field's type", Y, "Read by `encoding/json`. " + P("go_structs_pointers"))
g(S, "Embedded fields (struct in struct, Go type in struct)", "`EMBED T`, `EMBED pkg.T`", Y, "Fields and methods are promoted. " + P("go_structs_pointers"))
g(S, "Embedded pointer `*T`", "—", N, "`EMBED POINTER TO Inner` generates Go that does not build: `POINTER is not defined`")
g(S, "Pointer types `*T`, `**T`", "`POINTER TO T`", Y, P("go_structs_pointers"))
g(S, "Function types", "`FUNCTION(T1, T2) AS R`, `FUNCTION(T) AS (R1, R2)`, `SUB(T)`", Y, P("go_functions_closures"))
g(S, "Interface types (method sets)", "`INTERFACE … END INTERFACE`", Y, P("go_methods_interfaces"))
g(S, "Embedded interfaces", "`EMBED Other`, `EMBED io.Reader` inside an INTERFACE", Y, P("go_methods_interfaces"))
g(S, "`any` / `interface{}`", "`ANY`", Y, P("go_methods_interfaces"))
g(S, "Type-set interfaces (`~int | float64`)", "—", N, "`INTEGER | DOUBLE` in an INTERFACE → `unexpected INTEGER inside INTERFACE`. Use a Go constraint such as `cmp.Ordered`.")
g(S, "Map types", "`MAP OF K TO V`", Y, "Any comparable key, any value type. " + P("go_maps"))
g(S, "Channel types, incl. `<-chan T` and `chan<- T`", "`CHAN OF T`, `RECEIVE CHAN OF T`, `SEND CHAN OF T`", Y, P("go_concurrency"))
g(S, "Type definitions `type T U`", "`TYPE T AS U`", Y, "A new type that can carry methods. " + P("go_constants_operators") + ", " + P("go_methods_interfaces"))
g(S, "Alias declarations `type T = U`", "—", N, "`TYPE Alias = INTEGER` is mis-read rather than rejected: `invalid recursive type: Alias refers to itself` (and `no Main() sub found`)")
g(S, "Zero values", "the same", Y, P("go_types_basic"))

S = "Generics"
g(S, "Generic functions, type inference", "`FUNCTION F(OF T AS Constraint)(args) AS T`", Y, P("go_generics"))
g(S, "Several type parameters", "`(OF T, U)`", Y, P("go_generics"))
g(S, "Constraints: `any`, `comparable`, a Go constraint, a method-set interface", "`ANY`, `COMPARABLE`, `cmp.Ordered`, a DBasic `INTERFACE`", Y, P("go_generics"))
g(S, "Explicit instantiation `F[T](…)`", "`F(OF T)(…)`, `pkg.F(OF []INTEGER)(…)`", Y, P("go_generics"))
g(S, "Generic types and their methods", "`TYPE Stack(OF T)`, used as `Stack OF INTEGER`, `Pair OF (STRING, INTEGER)`", Y, P("go_generics"))
g(S, "Composite literal of a generic type `Tree[string]{…}`", "`DIM t AS Tree OF STRING`, then set the fields", N, "`@Tree OF STRING{Val: \"l\"}` → `unexpected token: OF`")
g(S, "Instantiating Go's generic types", "`atomic.Pointer OF Settings`", Y, P("go_generics"))

S = "Declarations and scope"
g(S, "`var x T`, `var x T = v`, `var x = v`, several at once", "`DIM x AS T`, `DIM x AS T = v`, `DIM x = v`, `DIM a, b AS T`", Y, "Every program in the suite")
g(S, "Short variable declaration `x := v`", "`DIM x = v` or `LET x = v`", D, "A declaration statement rather than an operator. " + P("go_functions_closures") + ", " + P("basic_program_structure"))
g(S, "Unused variables are an error", "they are allowed", D, "The compiler adds `_ = name`. An unused IMPORT is still Go's error (`\"sort\" imported and not used`). " + P("go_statements"))
g(S, "Block scope", "a `DIM` inside IF / loop / CASE ends with that block", Y, P("go_statements"))
g(S, "Shadowing an outer variable in an inner block", "—", D, "An inner `DIM x` of an existing name does not make a new variable: it assigns to the outer one, and must have the same type (`symbol already defined: inner (cannot rebind with different type)` — this applies between sibling blocks too). " + P("go_statements"))
g(S, "Blank identifier `_`", "`_`", Y, P("go_functions_closures"))
g(S, "Package-level variables initialised by expressions", "top-level `DIM x AS T = F()`", Y, P("go_functions_closures"))
g(S, "`init` functions", "`SUB init()`", Y, "Runs before Main. " + P("go_functions_closures"))
g(S, "Function declarations, multiple results", "`FUNCTION F(a AS T) AS (R1, R2)`, `SUB`", Y, P("go_functions_closures"))
g(S, "Named results", "the function's own name", D, "Every FUNCTION has one implicit named result, set with `RETURN v` or `FuncName = v`; results cannot be given names of their own, and a deferred closure cannot change the result. " + P("basic_procedures"))
g(S, "Variadic parameters, spread `xs...`", "`nums AS ...INTEGER`, `F(xs...)`", Y, P("go_functions_closures"))
g(S, "Methods with value and pointer receivers", "`FUNCTION (r AS T) M()`, `SUB (r AS POINTER TO T) M()`", Y, P("go_methods_interfaces"))
g(S, "A method named like a reserved word (`Next`, …)", "—", N, "`FUNCTION (d AS Weekday) Next()` → `expected IDENT, got NEXT instead`. *Calling* such a Go method (`rows.Next()`) is fine; *declaring* one is not, so a Go interface that requires it cannot be implemented.")
g(S, "Declaring your own packages", "`INCLUDE \"file.dbas\"`", N, "A program is always one `package main`; INCLUDE pastes source in. There is no way to write an importable package.")

S = "Expressions"
g(S, "Struct literals, keyed and positional; `&T{…}`", "`Point{X: 1, Y: 2}`, `Point{1, 2}`, `@Point{…}`", Y, P("go_structs_pointers"))
g(S, "Slice literals", "`[]INTEGER{1, 2, 3}`, `[]ANY{1, \"s\"}`, `[]POINTER TO T{…}`", Y, P("go_arrays_slices") + ", " + P("go_statements"))
g(S, "Elided inner types `[][]int{{1, 2}}`", "`[][]INTEGER{[]INTEGER{1, 2}}`", D, "The inner type must be written out; `{{1, 2}}` → `expected string key in JSON object`. " + P("go_arrays_slices"))
g(S, "Array literals `[3]int{…}`, `[...]int{…}`", "`DIM a AS [3]INTEGER`, then assign", N, "`[3]INTEGER{1, 2, 3}` is emitted as a slice literal: `cannot use []int{…} ([]int) as [3]int`")
g(S, "Map literals `map[K]V{…}`", "`DIM m AS MAP OF K TO V`, then assign; `{\"k\": v}` for a `JSON` (`map[string]any`)", N, "`MAP OF STRING TO INTEGER{\"a\": 1}` → `unexpected token: OF`; `template.FuncMap{\"k\": v}` → `expected field name in struct literal`. The JSON literal is proved by " + P("go_maps"))
g(S, "Function literals, closures capturing by reference", "`FUNCTION(…) AS T … END FUNCTION`, `SUB(…) … END SUB`", Y, P("go_functions_closures"))
g(S, "Loop variable captured per iteration (Go 1.22)", "`FOR EACH` yes; `FOR i = …` no", D, "A `FOR` counter is one variable for the whole loop, so closures made in it all see its final value (`40 40 40`); `FOR EACH` variables are per pass (`10 20 30`). " + P("go_functions_closures"))
g(S, "Selectors, automatic pointer dereference", "`p.Field`, `p.Method()`", Y, P("go_structs_pointers"))
g(S, "Method values `v.Method`", "`DIM f = v.Method`", Y, "With the type left to inference. Naming it fails for a SUB method: `DIM f AS SUB(INTEGER) = acc.Add` → `cannot assign FUNCTION(INTEGER) AS () to SUB(INTEGER)`. " + P("go_functions_closures"))
g(S, "Method expressions `T.Method`", "—", N, "`Acc.Add` → `undefined: Acc`")
g(S, "Index expressions on arrays, slices, strings, maps", "`a[i]`, `m[key]` (also `a(i)` for DIM arrays)", Y, P("go_arrays_slices") + ", " + P("go_maps"))
g(S, "Indexing through a pointer to an array `p[i]`", "`(^p)[i]`", D, "`pa[1]` → `cannot index type POINTER TO INTEGER()`. " + P("go_arrays_slices"))
g(S, "Indexing a named Go map type (`http.Header`, `template.FuncMap`)", "the type's methods, or a `MAP OF …` variable", N, "`h[\"A\"]` → `array index must be integer` / `cannot index type http.Header`")
g(S, "Comma-ok map lookup", "`v, ok = m[key]`", Y, P("go_maps"))
g(S, "Slice expressions `a[lo:hi]`, `a[:hi]`, `a[lo:]`, `a[:]`", "the same", Y, P("go_arrays_slices"))
g(S, "Full slice expressions `a[lo:hi:max]`", "—", N, "`s[1:3:4]` → `expected ], got : instead`")
g(S, "Type assertions `x.(T)`, `v, ok := x.(T)`", "`x.(T)`, `v, ok = x.(T)`, `x.(POINTER TO T)`", Y, P("go_methods_interfaces"))
g(S, "Calls; passing functions; calling a literal in place", "the same", Y, P("go_functions_closures"))
g(S, "Conversions `T(x)`", "`DOUBLE(n)`, `UINT8(x)`, `Celsius(37)`, `time.Duration(ms)`", Y, "Mixed numeric types also convert without being asked. " + P("go_types_basic"))
g(S, "Conversions to a pointer or other parenthesised type `(*T)(p)`", "—", N, "`(POINTER TO INT32)(p)` → `expected ), got TO instead`")
g(S, "Arithmetic `+ - * /`, integer division truncates", "the same", Y, P("go_constants_operators"))
g(S, "Remainder `%`", "`MOD`", Y, "Same sign rule as Go (`-17 MOD 5` is −2). " + P("go_constants_operators"))
g(S, "Unary `-`", "`-x`", Y, "But a doubled minus generates bad Go: `-(-x)` is emitted as `--x` → `syntax error: unexpected --, expected expression`. " + P("go_constants_operators"))
g(S, "Unary `+`", "—", N, "`PRINT +x` → `unexpected token: +`")
g(S, "Shifts `<< >>`", "`<<`, `>>`", Y, P("go_constants_operators"))
g(S, "Bitwise `& | ^` and unary `^`", "`BitAnd(a, b)`, `BitOr`, `BitXor`, `BitNot(a)`", D, "Functions, because `&` is string concatenation and `^` is exponentiation. " + P("go_constants_operators"))
g(S, "Bit clear `&^`", "`BitAnd(a, BitNot(b))`", D, "No operator and no `BitAndNot` (`undefined function: BitAndNot`). " + P("go_constants_operators"))
g(S, "Comparison `== != < <= > >=`", "`= <> < <= > >=`", Y, "On numbers, strings, structs, arrays, pointers, interfaces. " + P("go_constants_operators") + ", " + P("go_structs_pointers"))
g(S, "Logical `&& || !` with short-circuit", "`AND`, `OR`, `NOT` (and `XOR`)", Y, "Numbers are also accepted as operands and conditions, zero being false. " + P("go_constants_operators"))
g(S, "Address-of `&x`, dereference `*p`", "`@x`, `^p`", Y, P("go_structs_pointers"))
g(S, "Receive operator `<-ch`", "`<-ch`, or `RECEIVE v FROM ch`", Y, P("go_concurrency"))
g(S, "String concatenation `+`", "`+`, and `&` which also turns numbers into text", Y, P("go_types_basic"))
g(S, "Operator precedence", "BASIC's table", D, "The same for arithmetic and shifts. Not Go's: `^` (power) is highest, comparison ranks above equality, and `NOT` ranks below comparison. " + P("go_constants_operators") + ", " + P("basic_math"))

S = "Statements"
g(S, "Assignment, tuple assignment, swap", "`a, b = b, a`", Y, P("go_constants_operators"))
g(S, "`+= -= *= /=`", "the same, plus `&=`", Y, P("go_constants_operators"))
g(S, "`%= <<= >>= &= |= ^= &^=`", "—", N, "`x %= 4` → `unexpected token: ILLEGAL`; `x <<= 1` → `unexpected token: =`")
g(S, "`x++`, `x--`", "`x += 1`", N, "`x++` → `unexpected token: +`")
g(S, "`if` / `else if` / `else`", "`IF … THEN … ELSEIF … ELSE … ENDIF`", Y, P("go_statements"))
g(S, "`if` and `switch` with an init statement", "—", N, "No spelling; put the statement on the line before")
g(S, "`for` with init; condition; post", "`FOR i = a TO b STEP c`", D, "Counting loops only, and the bound is included; anything else is a WHILE or DO. " + P("go_statements"))
g(S, "`for cond {}`, `for {}`", "`WHILE … WEND`, `DO … LOOP`", Y, P("go_statements"))
g(S, "`for range` over a slice, array, map, channel", "`FOR EACH v IN xs`, `FOR EACH k, v IN xs`", Y, P("go_statements"))
g(S, "`for range` over an integer (Go 1.22)", "`FOR EACH i IN 3`", Y, P("go_statements"))
g(S, "`for range` over a string", "`FOR EACH i, ch IN s`", D, "`i` is the byte offset as in Go, but `ch` is a one-character STRING, not a RUNE. Range over `[]RUNE(s)` for code points. " + P("go_statements") + ", " + P("go_types_basic"))
g(S, "`for range` over a function, two values (`iter.Seq2`, Go 1.23)", "`FOR EACH k, v IN seq`", Y, "Go's iterators and ones written in DBasic. " + P("go_statements"))
g(S, "`for range` over a function, one value (`iter.Seq`) or none", "`slices.Collect(seq)`, then FOR EACH", N, "`FOR EACH v IN seq` always emits two loop variables: `range over seq (variable of type func(func(int) bool)) permits only one iteration variable`")
g(S, "`switch` on a value, case lists, `default`", "`SELECT CASE x` … `CASE 2, 3` … `CASE ELSE`", Y, "Plus ranges (`CASE 1 TO 5`) and comparisons (`CASE IS > 5`), which Go lacks. " + P("go_statements"))
g(S, "Tagless `switch { case cond: }`", "`SELECT CASE TRUE`", D, P("go_statements"))
g(S, "`fallthrough`", "—", N, "`undefined: FALLTHROUGH`")
g(S, "Type switch, with the variable narrowed per case", "`SELECT TYPE v` … `CASE INTEGER` … `CASE NIL`", Y, P("go_statements") + ", " + P("go_methods_interfaces"))
g(S, "`select` with receive, send and `default` cases", "bare `SELECT` with `CASE RECEIVE v FROM ch`, `CASE RECEIVE v, ok FROM ch`, `CASE SEND x TO ch`, `CASE ELSE`", Y, P("go_concurrency"))
g(S, "`break`, `continue`", "`EXIT FOR` / `EXIT DO` / `EXIT WHILE`, `CONTINUE`", Y, P("go_statements"))
g(S, "`break` inside a `switch` inside a loop", "`EXIT FOR` leaves the loop", D, "Go's bare `break` would leave only the switch; a CASE never needs a break. " + P("go_statements"))
g(S, "Labelled `break` / `continue`", "`GOTO label`", N, "`EXIT FOR outer` → `undefined: outer`; `CONTINUE outer` → `undefined: CONTINUE`. GOTO does the job: " + P("go_statements"))
g(S, "`goto` and labels", "`GOTO label`, `label:`", Y, "With Go's rule that it may not jump into a block. " + P("go_statements"))
g(S, "`return`", "`RETURN`, `RETURN a, b`", Y, P("go_functions_closures"))
g(S, "`defer`", "`DEFER call(…)`, `DEFER SUB() … END SUB()`", Y, "LIFO; arguments evaluated at the DEFER. " + P("go_functions_closures"))
g(S, "`go`", "`SPAWN call(…)`, `SPAWN SUB(…) … END SUB(args)`", Y, P("go_concurrency"))
g(S, "Send statement `ch <- v`", "`SEND v TO ch`", Y, P("go_concurrency"))

S = "Built-in functions"
g(S, "`len`, `cap`", "`Len`, `Cap`", Y, "Strings, arrays, slices, maps, channels. " + P("go_arrays_slices") + ", " + P("go_concurrency"))
g(S, "`append`", "`xs = APPEND(xs, …)`, or the statement `APPEND(xs, …)`", Y, P("go_arrays_slices"))
g(S, "`copy`", "`COPY(dst, src)`", Y, P("go_arrays_slices"))
g(S, "`delete`", "`DELETE(m, key)`", Y, P("go_maps"))
g(S, "`make`", "`DIM m AS MAP OF …` (ready to use); `REDIM xs(n)` or `DIM xs(n) AS T`; `MAKE_CHAN(T, n)`", D, "`MAKE([]INTEGER, 2, 10)` → `expected type name after [] for slice literal`, so a slice's capacity cannot be chosen. " + P("go_arrays_slices") + ", " + P("go_maps") + ", " + P("go_concurrency"))
g(S, "`new`", "`NEW(TypeName)`, or `@T{}`", D, "Works for a named type; `NEW(INTEGER)` emits `new(INTEGER)`: `INTEGER is not defined`. " + P("go_structs_pointers"))
g(S, "`min`, `max`", "`Min(a, b)`, `Max(a, b)`", D, "Exactly two numbers: `Min(3, 1, 2)` → `wrong number of arguments: expected 2, got 3`; strings are refused. " + P("go_constants_operators"))
g(S, "`clear`", "—", N, "`undefined function: CLEAR`")
g(S, "`close`", "`CLOSE(ch)`", Y, P("go_concurrency"))
g(S, "`complex`, `real`, `imag`", "—", N, "`undefined function: COMPLEX`")
g(S, "`panic`, `recover`", "`PANIC(v)`, `RECOVER()`", Y, "Including recovering Go's own run-time panics. " + P("go_functions_closures"))
g(S, "`print`, `println`", "`PRINT`", N, "`undefined function: PRINTLN`")

S = "Packages"
g(S, "Import with the default name", "`IMPORT \"encoding/hex\"`", Y, P("go_packages"))
g(S, "Import with an alias", "`IMPORT \"math\" AS m`", Y, P("go_packages"))
g(S, "Blank import", "`IMPORT _ \"embed\"`", Y, P("go_packages"))
g(S, "Dot import", "—", N, "`IMPORT . \"strings\"` → `expected STRING, got . instead`")
g(S, "Calling the standard library; Go types as variables, fields, parameters", "`strings.ToUpper(s)`, `DIM b AS bytes.Buffer`, `w AS POINTER TO bufio.Writer`", Y, "strings, strconv, math, bytes, bufio, fmt, os, time, regexp, sort, errors, container/list, text/template, unicode/utf8, encoding/hex, encoding/json, sync, sync/atomic, slices, maps, cmp, io. " + P("go_packages"))
g(S, "`(value, error)` results; `errors.Is`, `errors.As`, `%w`", "`n, err = strconv.Atoi(s)`", Y, P("go_packages") + ", " + P("go_methods_interfaces"))
g(S, "Go calling back into DBasic", "a FUNCTION/SUB literal or name as the argument", Y, "`sort.Slice`, `sort.Search`, `strings.Map`, `slices.SortFunc`, `sync.Once.Do`, template functions. " + P("go_packages") + ", " + P("go_generics"))
g(S, "Third-party modules", "`IMPORT \"github.com/x/y\"`, `IMPORT \"…@v1.2.3\"` to pin", Y, "Not in the suite, which must run with no network. The passing programs are `examples/DBtui`, `examples/termserve`, `examples/contacts` and the games, all built by `tools/verify.sh`; a `lipgloss` call was also built by hand with `dbasic build --offline`.")
g(S, "Implementing `fmt.Stringer`", "a `String() AS STRING` method", Y, P("go_methods_interfaces"))
g(S, "Implementing `sort.Interface`", "`Len`, `Less`, `Swap` methods on a `TYPE … AS []T`", Y, P("go_methods_interfaces"))
g(S, "Implementing `io.Reader`, `io.Writer`", "`Read(p AS []BYTE) AS (INTEGER, ERROR)`, `Write(…)`", Y, "Used by `io.ReadAll`, `io.Copy`, `fmt.Fprintf`. " + P("go_methods_interfaces"))
g(S, "Implementing `error`", "an `Error() AS STRING` method, then `DIM boxed AS ANY = @MyErr{…}` and `RETURN boxed.(ERROR)`", D, "The analyzer will not put a DBasic type into an ERROR directly: `cannot return POINTER TO MyErr as ERROR`. Through ANY it works, with `errors.As`/`Is`/`Unwrap`. " + P("go_methods_interfaces"))
g(S, "Package `unsafe`", "`unsafe.Sizeof(x)`, `unsafe.Pointer(@x)`", Y, "Converting an `unsafe.Pointer` back needs the `(*T)(p)` form, which has no spelling. " + P("go_packages"))
g(S, "cgo", "—", N, "`IMPORT \"C\"` is passed through and `C.int(5)` builds (measured by hand), but there is nowhere to write the C preamble, so no header can be included and no C function declared")
g(S, "Compiler directives (`//go:embed`, `//go:build`, `//go:generate`)", "—", N, "Comments are not carried into the generated Go")

BASIC = []
def b(sec, feat, spell, st, note):
    BASIC.append((sec, feat, spell, st, note))

S = "Program structure"
b(S, "Program starts at its first statement", "the same (or `SUB Main()`)", Y, P("basic_program_structure"))
b(S, "Line numbers", "the same", Y, P("basic_program_structure") + ", " + P("basic_jumps"))
b(S, "Alphanumeric labels `Name:`", "the same", Y, P("basic_jumps"))
b(S, "`REM` and `'` comments", "the same", Y, P("basic_program_structure"))
b(S, "`:` between statements", "the same", Y, P("basic_program_structure"))
b(S, "`_` line continuation", "the same", Y, P("basic_program_structure"))
b(S, "Names in any letter case", "the same", Y, P("basic_program_structure"))
b(S, "`END`, `STOP`, `SYSTEM`", "the same", Y, P("basic_program_structure") + ", " + P("basic_jumps") + ", " + P("basic_screen_system"))
b(S, "`$DYNAMIC` / `$STATIC` / `$INCLUDE` metacommands", "`INCLUDE \"file\"`", N, "Inside a REM they are just a comment; a bare `$DYNAMIC` → `unexpected token: ILLEGAL`")
b(S, "`CHAIN`, `RUN`", "—", N, "`undefined function: CHAIN`, `undefined: RUN`")
b(S, "`COMMON`", "—", N, "`undefined: COMMON`")
b(S, "`CLEAR`, `TRON`/`TROFF`, `FRE`", "—", N, "`undefined: CLEAR`, `undefined: TRON`, `undefined function: FRE`")

S = "Variables and types"
b(S, "Implicit variables (first use creates one)", "`DIM` or `LET` first", N, "`x = 5` → `undefined: x`. Deliberate.")
b(S, "`DIM x AS type`, several on a line", "the same; also `DIM x AS INTEGER = 5`", Y, P("basic_program_structure"))
b(S, "`LET`", "the same; `LET` also creates the variable", Y, P("basic_program_structure"))
b(S, "Type suffixes `$ % ! #`", "the same; the suffix is part of the name", Y, P("basic_program_structure"))
b(S, "Type suffix `&` (LONG)", "`AS LONG`", N, "`DIM c&` → `DIM c needs a type` (`&` is the concatenation operator)")
b(S, "Type suffixes on literals (`5#`, `3!`, `7%`, `100000&`)", "—", N, "`PRINT 5#` → `unexpected token: #`")
b(S, "`DEFINT` / `DEFSNG` / `DEFDBL` / `DEFSTR` / `DEFLNG`", "—", N, "`undefined function: DEFINT`")
b(S, "`INTEGER` (16-bit), `LONG` (32-bit)", "`INTEGER`, `LONG` — both 64-bit", D, "`32767 + 1` is 32768, not an overflow error. " + P("basic_types"))
b(S, "`SINGLE`, `DOUBLE`, `STRING`", "the same", Y, P("basic_types"))
b(S, "Mixing numeric types; a fraction stored in an INTEGER rounds to nearest (even)", "the same", Y, P("basic_types"))
b(S, "Fixed-length strings `STRING * n`", "—", N, "`DIM s AS STRING * 5` → `unexpected token: *`. As a TYPE field it is accepted and silently ignored (the field is an ordinary string).")
b(S, "`CONST`", "the same, several on a line, `$` names", Y, P("basic_program_structure"))
b(S, "`TYPE … END TYPE` records, nested, copied on assignment", "the same", Y, P("basic_types"))
b(S, "Arrays inside a TYPE", "a `[]T` or `[N]T` field", N, "`a(5) AS INTEGER` in a TYPE → `t.a undefined (type T has no field or method a)`")
b(S, "`&H` and `&O` constants", "the same (also `&B`)", Y, P("basic_types"))
b(S, "`D` exponent (`1D+2`)", "`1E+2`", N, "Mis-read, not rejected: `(d + 2) (value of type float64) is not used`")
b(S, "`SWAP`", "the same", Y, P("basic_screen_system"))

S = "Arrays"
b(S, "`DIM a(n)` with subscripts 0 to n; `a(i)`", "the same (a type is required)", Y, "`DIM a(10)` with no type → `DIM a needs a type`. " + P("basic_arrays"))
b(S, "Multi-dimensional arrays", "the same", Y, P("basic_arrays"))
b(S, "`DIM a(lo TO hi)`", "—", N, "`expected ), got TO instead`")
b(S, "`OPTION BASE 1`", "the same", Y, P("basic_option_base"))
b(S, "`LBOUND`, `UBOUND`", "the same", Y, P("basic_arrays"))
b(S, "`UBOUND(a, dimension)`", "`UBound(a(0))` for the second", N, "`wrong number of arguments: expected 1, got 2`")
b(S, "`REDIM`, `REDIM PRESERVE`", "the same, on an array already DIMmed", D, "REDIM cannot be the first declaration: `REDIM target b was not declared (use DIM b() AS T first)`. " + P("basic_arrays"))
b(S, "`ERASE`", "the same", Y, P("basic_arrays"))
b(S, "Array parameters `a() AS INTEGER`", "`a AS []INTEGER`", D, "`SUB Fill(a() AS INTEGER)` → `expected AS, got ( instead`. Elements are shared with the caller, as in BASIC. " + P("basic_arrays"))
b(S, "Arrays of records", "the same", Y, P("basic_arrays"))

S = "Control flow"
b(S, "`IF … THEN …` on one line, with `ELSE`, with `:`", "the same", Y, P("basic_control_flow"))
b(S, "Block `IF` / `ELSEIF` / `ELSE` / `END IF`", "the same (`ENDIF` too)", Y, P("basic_control_flow"))
b(S, "`IF x THEN 100`, `IF x GOTO 100`", "the same", Y, P("basic_jumps"))
b(S, "`SELECT CASE` with values, lists, `TO` ranges, `IS` comparisons, `CASE ELSE`, strings", "the same", Y, P("basic_control_flow"))
b(S, "`FOR … TO … STEP` / `NEXT [var]`, negative and fractional steps", "the same", Y, P("basic_control_flow"))
b(S, "`NEXT j, i`", "two NEXTs", N, "`unexpected token: ,`")
b(S, "The FOR counter keeps its value after the loop", "only if it was DIMmed before the loop", D, "A counter the loop created is gone afterwards (`undefined: i`), although LANGUAGE_REFERENCE.md says it stays. " + P("basic_control_flow"))
b(S, "`WHILE … WEND`", "the same", Y, P("basic_control_flow"))
b(S, "`DO WHILE`, `DO UNTIL`, `LOOP WHILE`, `LOOP UNTIL`, `DO … LOOP`", "the same", Y, P("basic_control_flow"))
b(S, "`EXIT FOR`, `EXIT DO`", "the same (plus `EXIT WHILE`, `CONTINUE`)", Y, P("basic_control_flow"))
b(S, "`GOTO`", "the same", D, "May leave a block but not jump into one (a Go rule); `GOTO` into a FOR body fails in the Go build. " + P("basic_jumps"))
b(S, "`GOSUB` / `RETURN`", "the same", D, "The label…RETURN text must be at the outer level of its routine: `GOSUB S: the subroutine's label is inside an IF or a loop`. " + P("basic_jumps"))
b(S, "`ON n GOTO`, `ON n GOSUB`", "the same", Y, P("basic_jumps"))
b(S, "`ON ERROR GOTO label`", "the same spelling", D, "Jumps when a call that returns an ERROR fails. It does not trap run-time errors such as division by zero or a missing file in `OPEN`. Deliberate. " + P("basic_jumps"))
b(S, "`RESUME`, `RESUME NEXT`, `ERR`, `ERL`, `ERROR n`", "—", N, "`ON ERROR RESUME NEXT is not supported`; `RESUME NEXT` → `NEXT without FOR`; `ERROR 5` → `undefined: ERROR`")
b(S, "Event trapping (`ON TIMER`, `ON KEY`, `KEY ON`)", "—", N, "`wrong number of arguments: expected 0, got 1`, `undefined function: KEY`")

S = "Procedures"
b(S, "`SUB name (params)` … `END SUB`, `FUNCTION` … `END FUNCTION`", "the same", Y, P("basic_procedures"))
b(S, "`SUB name` with no parameter list", "`SUB name()`", N, "`expected (, got NEWLINE instead`")
b(S, "Result by assigning to the function's name; `name%`/`name$` functions", "the same (or `RETURN value`)", Y, P("basic_procedures"))
b(S, "Calling a SUB with no brackets; `CALL`", "the same", Y, P("basic_procedures"))
b(S, "Arguments passed by reference by default", "by value unless the parameter says `BYREF`", D, "A SUB that assigns to its parameter does not change the caller's variable. " + P("basic_procedures"))
b(S, "`BYVAL`", "the same", Y, P("basic_procedures"))
b(S, "`DECLARE SUB` / `DECLARE FUNCTION`", "accepted and not needed", Y, P("basic_procedures"))
b(S, "`DEF FN` on one line", "the same", Y, P("basic_procedures"))
b(S, "Multi-line `DEF FN … END DEF`, `EXIT DEF`", "a FUNCTION", N, "`expected =, got NEWLINE instead`")
b(S, "`STATIC` variables", "the same", Y, P("basic_procedures"))
b(S, "`SUB name STATIC`", "`STATIC` on each variable", N, "`expected IDENT, got NEWLINE instead`")
b(S, "`SHARED`, `DIM SHARED`", "accepted; module-level variables are visible everywhere anyway", Y, P("basic_procedures"))
b(S, "`EXIT SUB`, `EXIT FUNCTION`", "the same", Y, P("basic_procedures"))
b(S, "Recursion", "the same", Y, P("basic_procedures"))

S = "DATA"
b(S, "`DATA`, `READ`, `RESTORE`, `RESTORE label`", "the same", Y, P("basic_data_read"))

S = "Screen output"
b(S, "`PRINT` with `;`, `,` (14-column zones), trailing separators, `?`", "the same", Y, P("basic_print"))
b(S, "Numbers print with a leading space (or `-`) and a trailing space", "numbers print bare", D, "`PRINT 1; -1` gives `1-1`, and `.5` prints as `0.5`. Comparisons print `true`/`false`, not −1/0. Deliberate. " + P("basic_print"))
b(S, "`TAB`, `SPC`", "the same", Y, P("basic_print"))
b(S, "`PRINT USING`", "`#` `.` `,` `+` `$$` `&` `!` `\\ \\` `_`", D, "Not supported: `**`, `**$`, `^^^^`, a trailing `-`. `PRINT USING \"**$##.##\"; 5.5` prints `**$ 5.50`. " + P("basic_print"))
b(S, "`WRITE` to the screen", "`WRITE #n` only", N, "`undefined function: WRITE`")
b(S, "`LPRINT`", "—", N, "`undefined function: LPRINT`")
b(S, "`CLS`, `LOCATE`, `COLOR`, `BEEP`", "the same, as ANSI escape codes", Y, P("basic_screen_system"))
b(S, "`CSRLIN`, `POS`, `WIDTH`, `VIEW PRINT`", "—", N, "`undefined: CSRLIN`, `undefined function: POS`, `undefined function: WIDTH`, `undefined: VIEW`")
b(S, "`SCREEN`, `PSET`, `LINE`, `CIRCLE`, `PAINT`, `DRAW`", "Ebitengine", N, "`undefined function: SCREEN`; `PSET (1, 1), 2` → `expected = after the list of variables`. Deliberate.")
b(S, "`SOUND`, `PLAY`", "Ebitengine audio", N, "`undefined function: SOUND`, `undefined function: PLAY`. Deliberate.")

S = "Keyboard input"
b(S, "`INPUT var`, several variables, typed variables, `?Redo from start`", "the same", Y, P("basic_input"))
b(S, "`INPUT \"prompt\"; var` adds `? `; plain `INPUT` prints `? `", "the prompt is printed as written, and nothing is added", D, "Put the `? ` in the prompt. " + P("basic_input"))
b(S, "`LINE INPUT`", "the same", Y, P("basic_input"))
b(S, "`INKEY$`", "the Charm packages", N, "`undefined: INKEY$`. Deliberate.")
b(S, "`INPUT$(n)`", "—", N, "`INPUT$(3)` is taken for the function `Input(prompt)`: `argument 1 type mismatch`")

S = "Strings"
b(S, "`LEFT$`, `RIGHT$`, `MID$(s, start[, len])`", "the same, with or without `$`", Y, P("basic_strings"))
b(S, "`MID$(s, start, len) = …` statement", "—", N, "`cannot assign to Mid(s, 1, 5) (neither addressable nor a map index expression)`")
b(S, "`LEN`, `INSTR(s, f)`, `INSTR(start, s, f)`", "the same", Y, P("basic_strings"))
b(S, "`UCASE$`, `LCASE$`, `LTRIM$`, `RTRIM$`", "the same", Y, P("basic_strings"))
b(S, "`SPACE$`, `STRING$(n, char or code)`", "the same", Y, P("basic_strings"))
b(S, "`STR$`", "the same name", D, "No leading space for a positive number: `STR$(42)` is `42`. " + P("basic_strings"))
b(S, "`VAL`", "the same name", D, "A number followed by other text gives 0 (`VAL(\"12abc\")`), and `&H` text is not read (both measured by hand); plain numbers agree. " + P("basic_strings"))
b(S, "`ASC`, `CHR$`, `HEX$`, `OCT$`", "the same", Y, P("basic_strings"))
b(S, "`+` concatenation, string comparison", "the same (and `&`)", Y, P("basic_strings"))
b(S, "`LSET`, `RSET`, `MKI$`/`CVI` and family", "—", N, "`undefined function: LSET`, `undefined function: MKI$`")

S = "Maths and operators"
b(S, "`+ - *`, `^`, unary minus", "the same", Y, P("basic_math"))
b(S, "`/` always gives a fraction", "`/` on two whole numbers gives a whole number", D, "`17 / 5` is 3. Deliberate (Go's rule). Beware: an INTEGER variable divided by a float literal with a whole value is also whole — `n / 2.0` is integer division, though `n / 2.5` is not — so write `DOUBLE(n) / 2`. " + P("basic_math"))
b(S, "`\\` integer division, `MOD`", "the same", Y, "Fractional operands of `\\` are rounded first, as in BASIC. " + P("basic_math"))
b(S, "`MOD` with fractional operands", "—", N, "`7.5 MOD 2` → `MOD requires integer operands`")
b(S, "Precedence of `\\` and `MOD` (below `*` `/`)", "they rank with `*` and `/`", D, "`7 \\ 2 * 2` is 6 here and 1 in QBasic. The rest of the table agrees (`-2 ^ 2` is −4, `NOT` below comparison, `AND` above `OR`). " + P("basic_math"))
b(S, "`ABS`, `SGN`, `INT`, `FIX`, `CINT`, `CLNG`, `CSNG`, `CDBL`", "the same", Y, P("basic_math"))
b(S, "`SQR`, `SIN`, `COS`, `TAN`, `ATN`, `EXP`, `LOG`", "the same", Y, P("basic_math"))
b(S, "`RND`, `RND(n)`, `RANDOMIZE n`, `RANDOMIZE TIMER`", "the same", Y, "Only the range is pinned; the sequence for a given seed is not QBasic's. " + P("basic_math"))
b(S, "`AND`, `OR`, `XOR`, `NOT` are bitwise", "they are logical; `BitAnd`, `BitOr`, `BitXor`, `BitNot` for bits", D, "`5 AND 3` is `true`, not 1. Deliberate. " + P("basic_math"))
b(S, "`EQV`, `IMP`", "—", N, "`undefined: EQV`, `undefined: IMP`")
b(S, "True is −1", "`TRUE`/`FALSE` are a BOOLEAN", D, "`-(a = 5)` → `cannot negate non-numeric type`. " + P("basic_math"))

S = "Files"
b(S, "`OPEN … FOR INPUT / OUTPUT / APPEND AS #n`", "the same", Y, P("basic_files"))
b(S, "`OPEN … FOR RANDOM / BINARY`, `GET`, `PUT`, `FIELD`", "`encoding/binary`, `os`", N, "`unknown file mode: RANDOM`; `GET #1, 1` → `unexpected token: #`. Deliberate.")
b(S, "Old-style `OPEN \"O\", #1, \"file\"`", "—", N, "`expected FOR, got , instead`")
b(S, "`PRINT #`, `WRITE #`", "the same", Y, P("basic_files"))
b(S, "`INPUT #`, `LINE INPUT #`, `EOF`", "the same", Y, P("basic_files"))
b(S, "`CLOSE #n`, `CLOSE n`, `CLOSE`", "the same", Y, P("basic_files"))
b(S, "`FREEFILE`", "the same", Y, P("basic_files"))
b(S, "`LOF`, `LOC`, `SEEK`", "—", N, "`undefined function: LOF`; `SEEK #1, 1` → `unexpected token: #`")
b(S, "`KILL`", "`DeleteFile(path)`", D, "`undefined function: KILL`. " + P("basic_files"))
b(S, "`NAME old AS new`", "`os.Rename`", N, "`unexpected token: AS`")
b(S, "`MKDIR`, `RMDIR`", "the same", Y, P("basic_files"))
b(S, "`CHDIR`, `FILES`", "`SetCwd(path)`, `ListDir(path)`", N, "`undefined function: CHDIR`, `undefined: FILES`")
b(S, "A failed `OPEN` raises a trappable error", "it stops the program", D, "`panic: OPEN \"missing.txt\" FOR INPUT: open missing.txt: no such file or directory` (measured by hand). Check `FileExists` first.")

S = "System"
b(S, "`TIMER`", "the same", Y, P("basic_screen_system"))
b(S, "`TIME$`", "the same (`hh:mm:ss`)", Y, P("basic_screen_system"))
b(S, "`DATE$`", "the same name", D, "`yyyy-mm-dd`, not `mm-dd-yyyy`, and it cannot be assigned to. " + P("basic_screen_system"))
b(S, "`SLEEP n`", "the same", Y, P("basic_screen_system"))
b(S, "`SLEEP` with no argument (wait for a key)", "—", N, "Generates Go that does not build: `Sleep is not defined`")
b(S, "`SHELL \"command\"`", "`out, code, errText = Shell(\"command\")`", D, "The function hands the output back instead of letting it reach the screen. The statement form compiles but shows nothing. " + P("basic_screen_system"))
b(S, "`ENVIRON$`", "the same", Y, P("basic_screen_system"))
b(S, "`COMMAND$`", "`GetArgs()`", N, "`undefined: COMMAND$`")
b(S, "`PEEK`, `POKE`, `DEF SEG`, `VARPTR`, `INP`, `OUT`", "—", N, "`undefined function: PEEK`, `undefined function: POKE`")


def count(rows):
    c = {Y: 0, D: 0, N: 0}
    for r in rows:
        c[r[3]] += 1
    return c


def table(rows, first):
    out = []
    sec = None
    for s, feat, spell, st, note in rows:
        if s != sec:
            sec = s
            out.append("")
            out.append("### " + s)
            out.append("")
            out.append("| %s | DBasic | Status | Proof, or what happens |" % first)
            out.append("|---|---|---|---|")
        esc = lambda c: c.replace("|", "\\|")
        out.append("| %s | %s | **%s** | %s |" % (esc(feat), esc(spell), st, esc(note)))
    return "\n".join(out)


gc, bc = count(GO), count(BASIC)

doc = f"""# DBasic Conformance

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
| Go | {gc[Y]} | {gc[D]} | {gc[N]} | {len(GO)} |
| Classic BASIC | {bc[Y]} | {bc[D]} | {bc[N]} | {len(BASIC)} |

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
| `RETURN @MyErr{{…}}` from a `FUNCTION … AS ERROR` | `cannot return POINTER TO MyErr as ERROR`, though the type has an `Error` method |
| `DIM f AS SUB(INTEGER) = acc.Add` (Add is a SUB method) | `cannot assign FUNCTION(INTEGER) AS () to SUB(INTEGER)` |
| `FOR EACH v IN seq` with a one-value iterator | two loop variables emitted; Go refuses |
| `[3]INTEGER{{1, 2, 3}}` | emitted as a slice literal |
| `NEW(INTEGER)` | emitted as `new(INTEGER)` |
| `EMBED POINTER TO Inner` | emitted with `POINTER` in the Go |
| `h["A"]` on an `http.Header` | `array index must be integer` |
| `Explicit v` — a SUB named `Explicit`, called without brackets | emitted as `Explicit()` followed by `v`: `too few arguments passed to Explicit` |
| `SHELL "echo hi"` as a statement | compiles, runs the command, shows nothing |
| the first two `analyzer.New()` calls made at the same moment | `fatal error: concurrent map read and map write` (the built-in name table is filled without a lock); seen running `go test -run TestConformance` alone, and worked around in the test |

## Go

Ordered as the Go specification is. "The same" in the DBasic column means
the Go spelling is used unchanged.
{table(GO, "Go")}

## Classic BASIC

Ordered by subject, covering the QBasic / QuickBASIC 4.5 statements and
functions.
{table(BASIC, "QBasic")}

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
"""

open(sys.argv[1], "w").write(doc)
print("Go", gc, len(GO))
print("BASIC", bc, len(BASIC))
