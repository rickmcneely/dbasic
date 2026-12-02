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
g(S, "Block comments `/* */`", "the same", Y, "On one line or over several; one that runs past a line end counts as the end of that line, as in Go. " + P("go_types_basic"))
g(S, "Statements end at a newline; `;` separates", "newline; `:` separates; trailing `_` continues", D, "No semicolon insertion to think about. " + P("basic_program_structure"))
g(S, "Identifiers are case-sensitive", "DBasic names are case-insensitive; Go package names keep Go's case", D, "`Total` and `total` are one variable. " + P("basic_program_structure") + ", " + P("go_packages"))
g(S, "Integer literals: decimal, `0x`, `0o`, `0b`", "`42`, `0xFF`, `0o17`, `0b101` (also `&HFF`, `&O17`, `&B101`)", Y, P("go_types_basic"))
g(S, "Digit separators `1_000`", "the same: `1_000_000`, `0xFF_FF`, `0b1010_1010`, `1_0.2_5`", Y, P("go_types_basic"))
g(S, "Floating-point literals, exponents", "`3.14`, `1e3`, `2.5e-3`", Y, P("go_types_basic"))
g(S, "Hexadecimal float literals `0x1p4`", "the same: `0x1p4`, `0x1.8p1`, `0xAp-2`", Y, P("go_types_basic"))
g(S, "Imaginary literals `2i`", "`Complex(0, 2)`", D, "There is no `i` suffix (`2i` reads as the number 2 followed by a name); the imaginary part is the second argument of `Complex`. " + P("go_types_basic"))
g(S, "Rune literals `'a'`", "`RUNE(\"a\")`; also `BYTE(\"a\")`", Y, "`'` begins a comment, so the character is written as a one-character string inside `RUNE( )`. It is a constant, emitted as Go's `'a'`, and takes the string escapes (`RUNE(\"\\n\")`). `RUNE(\"ab\")` → `RUNE(\"ab\") needs exactly one character`. " + P("go_types_basic"))
g(S, "Interpreted string literals with `\\n \\t \\\" \\\\ \\u`", "`\"...\"` (a quote may also be doubled: `\"\"`)", Y, P("go_types_basic"))
g(S, "Raw string literals", "`` `...` ``", Y, P("go_types_basic"))

S = "Constants"
g(S, "Untyped constants, constant expressions", "`CONST Limit = 10`, `CONST MB = KB * KB`", Y, P("go_constants_operators"))
g(S, "Arbitrary-precision constant arithmetic", "`CONST Wide = 1 << 100` … `Wide >> 98`", Y, P("go_constants_operators"))
g(S, "Typed constants `const x T = v`", "`CONST x AS T = v`", Y, "A constant of a named type, a Go type or a sized type (`BYTE`, `UINT16` …) is typed in the Go: `CONST Monday AS Weekday = 1` has Weekday's methods, and `CONST Top AS BYTE = 250` then `Top + 10` is refused by Go (`Top + 10 (constant 260 of type byte) overflows byte`). With BASIC's own words — INTEGER, LONG, SINGLE, DOUBLE, STRING, BOOLEAN — the Go constant stays untyped, so it goes on mixing with every number type as a number written in place does. " + P("go_constants_operators"))
g(S, "`const ( … )` blocks and `iota`", "`ENUM Name … END ENUM`", D, "ENUM numbers from 0, each one more than the last, with explicit values allowed; there is no `iota` expression (`1 << iota`). `CONST (` → `expected IDENT, got ( instead`. " + P("go_constants_operators"))

S = "Types"
g(S, "`bool`", "`BOOLEAN`", Y, P("go_types_basic"))
g(S, "`int`, `int8`…`int64`, `uint`…`uint64`, `uintptr`, `byte`, `rune`", "`INTEGER`/`INT`, `INT8`…`INT64` (`LONG`), `UINT`…`UINT64`, `UINTPTR`, `BYTE`, `RUNE`", Y, "Including Go's wrap-around on overflow. " + P("go_types_basic"))
g(S, "`float32`, `float64`", "`SINGLE`/`FLOAT32`, `DOUBLE`/`FLOAT64`", Y, P("go_types_basic"))
g(S, "`complex64`, `complex128`", "`COMPLEX64`, `COMPLEX128`", Y, "Arithmetic, comparison, conversion between the two, `math/cmplx`. To the compiler they are opaque, like a type from a Go package, so mixing one with an INTEGER variable is Go's error (`cannot combine z * n — types complex128 and int do not match`): write `z * Complex(n, 0)`. " + P("go_types_basic"))
g(S, "`string` (immutable bytes, UTF-8)", "`STRING`", Y, "`Len` counts bytes, `s[i]` is a byte, `s[a:b]` slices bytes. " + P("go_types_basic"))
g(S, "`[]byte(s)`, `[]rune(s)`, `string(b)`, `string(r)`", "`[]BYTE(s)`, `[]RUNE(s)`, `STRING(b)`, `STRING(r)`", Y, P("go_types_basic"))
g(S, "Array types `[N]T` (values, comparable, nested)", "`[N]T`", Y, P("go_arrays_slices"))
g(S, "Slice types `[]T`", "`[]T`", Y, P("go_arrays_slices"))
g(S, "Struct types", "`TYPE Name … END TYPE`", Y, P("go_structs_pointers"))
g(S, "Anonymous struct types `struct{…}`", "`TYPE{X AS INTEGER, Y AS STRING}`", Y, "As the type of a variable, field, parameter or list element, and as a literal: `TYPE{X AS INTEGER, Y AS INTEGER}{1, 2}`. Each field is written `name AS type`, with a tag in backticks if wanted. " + P("go_structs_pointers"))
g(S, "Struct tags", "a backtick string after the field's type", Y, "Read by `encoding/json`. " + P("go_structs_pointers"))
g(S, "Embedded fields (struct in struct, Go type in struct)", "`EMBED T`, `EMBED pkg.T`", Y, "Fields and methods are promoted. " + P("go_structs_pointers"))
g(S, "Embedded pointer `*T`", "`EMBED POINTER TO T`", Y, "Fields and methods are promoted through the pointer; the literal names it by the type, `Car{Engine: @Engine{…}}`. " + P("go_structs_pointers"))
g(S, "Pointer types `*T`, `**T`", "`POINTER TO T`", Y, P("go_structs_pointers"))
g(S, "Function types", "`FUNCTION(T1, T2) AS R`, `FUNCTION(T) AS (R1, R2)`, `SUB(T)`", Y, P("go_functions_closures"))
g(S, "Interface types (method sets)", "`INTERFACE … END INTERFACE`", Y, P("go_methods_interfaces"))
g(S, "Embedded interfaces", "`EMBED Other`, `EMBED io.Reader` inside an INTERFACE", Y, P("go_methods_interfaces"))
g(S, "`any` / `interface{}`", "`ANY`", Y, P("go_methods_interfaces"))
g(S, "Type-set interfaces (`~int | float64`)", "`INTEGER OR ~DOUBLE` on a line of an INTERFACE, or after AS in a type parameter", Y, "`OR` is Go's `|` and `~T` means any type made from T. A type set may share an INTERFACE with methods. " + P("go_generics"))
g(S, "Map types", "`MAP OF K TO V`", Y, "Any comparable key, any value type. " + P("go_maps"))
g(S, "Channel types, incl. `<-chan T` and `chan<- T`", "`CHAN OF T`, `RECEIVE CHAN OF T`, `SEND CHAN OF T`", Y, P("go_concurrency"))
g(S, "Type definitions `type T U`", "`TYPE T AS U`", Y, "A new type that can carry methods. " + P("go_constants_operators") + ", " + P("go_methods_interfaces"))
g(S, "Alias declarations `type T = U`", "`TYPE T = U`", Y, "Another name for the same type (no conversion needed, and it has U's methods), where `TYPE T AS U` makes a new one. " + P("go_types_basic"))
g(S, "Zero values", "the same", Y, P("go_types_basic"))

S = "Generics"
g(S, "Generic functions, type inference", "`FUNCTION F(OF T AS Constraint)(args) AS T`", Y, P("go_generics"))
g(S, "Several type parameters", "`(OF T, U)`", Y, P("go_generics"))
g(S, "Constraints: `any`, `comparable`, a Go constraint, a method-set interface", "`ANY`, `COMPARABLE`, `cmp.Ordered`, a DBasic `INTERFACE`", Y, P("go_generics"))
g(S, "Explicit instantiation `F[T](…)`", "`F(OF T)(…)`, `pkg.F(OF []INTEGER)(…)`", Y, P("go_generics"))
g(S, "Generic types and their methods", "`TYPE Stack(OF T)`, used as `Stack OF INTEGER`, `Pair OF (STRING, INTEGER)`", Y, P("go_generics"))
g(S, "Composite literal of a generic type `Tree[string]{…}`", "`Tree OF STRING{Val: \"l\"}`, `Pair OF (STRING, INTEGER){\"k\", 1}`, `@Tree OF STRING{…}`", Y, P("go_generics"))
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
g(S, "A method named like a reserved word (`Next`, …)", "`FUNCTION (r AS T) Next() AS BOOLEAN`", Y, "After the receiver, and in an INTERFACE, a method may have any name: Next, Select, Type, End, Print, If, Loop are all exercised, declared and called. " + P("go_methods_interfaces"))
g(S, "Declaring your own packages", "`INCLUDE \"file.dbas\"`", N, "A program is always one `package main`; INCLUDE pastes source in. An importable package needs a module of its own, a package clause, and Go's rule that only capitalised names are exported — which case-insensitive names cannot honour. Not attempted.")

S = "Expressions"
g(S, "Struct literals, keyed and positional; `&T{…}`", "`Point{X: 1, Y: 2}`, `Point{1, 2}`, `@Point{…}`", Y, P("go_structs_pointers"))
g(S, "Slice literals", "`[]INTEGER{1, 2, 3}`, `[]ANY{1, \"s\"}`, `[]POINTER TO T{…}`", Y, P("go_arrays_slices") + ", " + P("go_statements"))
g(S, "Elided inner types `[][]int{{1, 2}}`", "`[][]INTEGER{[]INTEGER{1, 2}}`", D, "The inner type must be written out; `{{1, 2}}` → `expected string key in JSON object`. " + P("go_arrays_slices"))
g(S, "Array literals `[3]int{…}`, `[...]int{…}`", "`[3]INTEGER{1, 2, 3}`, `[...]STRING{\"a\", \"b\"}`, `[5]INTEGER{1: 10, 3: 30}`", Y, P("go_arrays_slices"))
g(S, "Map literals `map[K]V{…}`", "`MAP OF STRING TO INTEGER{\"a\": 1, \"b\": 2}`; `Ages{\"ann\": 30}` and `url.Values{\"q\": xs}` for a named map type", Y, "Keys and values are any expressions; the literal may run over several lines and end with a comma. (`{\"k\": v}` with no type is still a `JSON`, Go's `map[string]any`.) " + P("go_maps") + ", " + P("go_packages"))
g(S, "Function literals, closures capturing by reference", "`FUNCTION(…) AS T … END FUNCTION`, `SUB(…) … END SUB`", Y, P("go_functions_closures"))
g(S, "Loop variable captured per iteration (Go 1.22)", "`FOR EACH` yes; `FOR i = …` no", D, "A `FOR` counter is one variable for the whole loop, so closures made in it all see its final value (`40 40 40`); `FOR EACH` variables are per pass (`10 20 30`). " + P("go_functions_closures"))
g(S, "Selectors, automatic pointer dereference", "`p.Field`, `p.Method()`", Y, P("go_structs_pointers"))
g(S, "Method values `v.Method`", "`DIM f = v.Method`, `DIM f AS SUB(INTEGER) = v.Method`", Y, P("go_functions_closures"))
g(S, "Method expressions `T.Method`", "`Acc.Add`", Y, "The method as a function that takes the receiver first. For a method with a pointer receiver the compiler writes Go's `(*Acc).Add` and the first argument is a pointer. That is for the program's own types. A Go type's method is written as in Go when its receiver is a value (`time.Duration.String`); for a pointer receiver there is no spelling (`strings.Builder.Len` → `needs pointer receiver (*strings.Builder).Len`). " + P("go_functions_closures"))
g(S, "Index expressions on arrays, slices, strings, maps", "`a[i]`, `m[key]` (also `a(i)` for DIM arrays)", Y, P("go_arrays_slices") + ", " + P("go_maps"))
g(S, "Indexing through a pointer to an array `p[i]`", "`(^p)[i]`", D, "`pa[1]` → `cannot index type POINTER TO INTEGER()`. " + P("go_arrays_slices"))
g(S, "Indexing a named Go map type (`http.Header`, `url.Values`)", "`h[\"Accept\"]`, `v, ok = h[key]`, `h[key] = xs`", Y, P("go_packages"))
g(S, "Comma-ok map lookup", "`v, ok = m[key]`", Y, P("go_maps"))
g(S, "Slice expressions `a[lo:hi]`, `a[:hi]`, `a[lo:]`, `a[:]`", "the same", Y, P("go_arrays_slices"))
g(S, "Full slice expressions `a[lo:hi:max]`", "the same", Y, P("go_arrays_slices"))
g(S, "Type assertions `x.(T)`, `v, ok := x.(T)`", "`x.(T)`, `v, ok = x.(T)`, `x.(POINTER TO T)`", Y, P("go_methods_interfaces"))
g(S, "Calls; passing functions; calling a literal in place", "the same", Y, P("go_functions_closures"))
g(S, "Conversions `T(x)`", "`DOUBLE(n)`, `UINT8(x)`, `Celsius(37)`, `time.Duration(ms)`", Y, "Mixed numeric types also convert without being asked. " + P("go_types_basic"))
g(S, "Conversions to a pointer type `(*T)(p)`", "`(POINTER TO T)(p)`", Y, "Which is what turns an `unsafe.Pointer` back into a pointer. " + P("go_structs_pointers"))
g(S, "Arithmetic `+ - * /`, integer division truncates", "the same", Y, P("go_constants_operators"))
g(S, "Remainder `%`", "`MOD`", Y, "Same sign rule as Go (`-17 MOD 5` is −2). " + P("go_constants_operators"))
g(S, "Unary `-`", "`-x`", Y, "`-(-x)` and `- -x` included. " + P("go_constants_operators"))
g(S, "Unary `+`", "`+x`", Y, P("go_constants_operators"))
g(S, "Shifts `<< >>`", "`<<`, `>>`", Y, P("go_constants_operators"))
g(S, "Bitwise `& | ^` and unary `^`", "`BitAnd(a, b)`, `BitOr`, `BitXor`, `BitNot(a)`", D, "Functions, because `&` is string concatenation and `^` is exponentiation. " + P("go_constants_operators"))
g(S, "Bit clear `&^`", "`BitAndNot(a, b)`", D, "A function, like the other bit operators. " + P("go_constants_operators"))
g(S, "Comparison `== != < <= > >=`", "`= <> < <= > >=`", Y, "On numbers, strings, structs, arrays, pointers, interfaces. " + P("go_constants_operators") + ", " + P("go_structs_pointers"))
g(S, "Logical `&& || !` with short-circuit", "`AND`, `OR`, `NOT` (and `XOR`)", Y, "Numbers are also accepted as operands and conditions, zero being false. " + P("go_constants_operators"))
g(S, "Address-of `&x`, dereference `*p`", "`@x`, `^p`", Y, P("go_structs_pointers"))
g(S, "Receive operator `<-ch`", "`<-ch`, or `RECEIVE v FROM ch`", Y, P("go_concurrency"))
g(S, "String concatenation `+`", "`+`, and `&` which also turns numbers into text", Y, P("go_types_basic"))
g(S, "Operator precedence", "BASIC's table", D, "The same for arithmetic and shifts. Not Go's: `^` (power) is highest, comparison ranks above equality, and `NOT` ranks below comparison. " + P("go_constants_operators") + ", " + P("basic_math"))

S = "Statements"
g(S, "Assignment, tuple assignment, swap", "`a, b = b, a`", Y, P("go_constants_operators"))
g(S, "`+= -= *= /=`", "the same, plus `&=`", Y, P("go_constants_operators"))
g(S, "`%= <<= >>=`", "`x MOD= n` (or `x %= n`), `x <<= n`, `x >>= n`", Y, "`%=` needs the space before it: `x%= 4` assigns to a variable called `x%`. " + P("go_constants_operators"))
g(S, "`&= |= ^= &^=`", "`x = BitAnd(x, m)`, `BitOr`, `BitXor`, `BitAndNot`", D, "`&=` is taken (it joins text onto a STRING), and bit operations are functions throughout, so these are written out. " + P("go_constants_operators"))
g(S, "`x++`, `x--`", "the same", Y, "A statement, as in Go: on a variable, a field or an element, at the end of a line, before a `:` or before the ELSE of a one-line IF. Anywhere else two signs are still arithmetic (`5--3` is 8). " + P("go_constants_operators"))
g(S, "`if` / `else if` / `else`", "`IF … THEN … ELSEIF … ELSE … ENDIF`", Y, P("go_statements"))
g(S, "`if` and `switch` with an init statement", "the statement on the line before", D, "No one-line spelling was added: BASIC has nothing that reads as \"first do this, then test that\" inside an IF. The two-line form does the same work, except that the variable lives on after the IF. " + P("go_statements"))
g(S, "`for` with init; condition; post", "`FOR i = a TO b STEP c`", D, "Counting loops only, and the bound is included; anything else is a WHILE or DO. " + P("go_statements"))
g(S, "`for cond {}`, `for {}`", "`WHILE … WEND`, `DO … LOOP`", Y, P("go_statements"))
g(S, "`for range` over a slice, array, map, channel", "`FOR EACH v IN xs`, `FOR EACH k, v IN xs`", Y, P("go_statements"))
g(S, "`for range` over an integer (Go 1.22)", "`FOR EACH i IN 3`", Y, P("go_statements"))
g(S, "`for range` over a string", "`FOR EACH i, ch IN s`", D, "`i` is the byte offset as in Go, but `ch` is a one-character STRING, not a RUNE. Range over `[]RUNE(s)` for code points. " + P("go_statements") + ", " + P("go_types_basic"))
g(S, "`for range` over a function, two values (`iter.Seq2`, Go 1.23)", "`FOR EACH k, v IN seq`", Y, "Go's iterators and ones written in DBasic. " + P("go_statements"))
g(S, "`for range` over a function, one value (`iter.Seq`)", "`FOR EACH v IN seq`", Y, "Go must be told how many variables to bind, so the compiler has to know the collection is a one-value iterator. It does for a DBasic function type, for anything declared `iter.Seq OF T`, and for the standard library's iterator functions called in place (`slices.Values`, `slices.Chunk`, `maps.Keys`, `maps.Values`, `strings.Lines`, `strings.SplitSeq` …). The result of any other Go function goes into a variable declared `AS iter.Seq OF T` first; ranged directly it is taken for a list (`range over … permits only one iteration variable`). " + P("go_statements"))
g(S, "`switch` on a value, case lists, `default`", "`SELECT CASE x` … `CASE 2, 3` … `CASE ELSE`", Y, "Plus ranges (`CASE 1 TO 5`) and comparisons (`CASE IS > 5`), which Go lacks. " + P("go_statements"))
g(S, "Tagless `switch { case cond: }`", "`SELECT CASE TRUE`", D, P("go_statements"))
g(S, "`fallthrough`", "`FALLTHROUGH`", Y, "The last statement of a CASE; also with `CASE 1 TO 5` and `CASE IS > 5`. Anywhere else: `FALLTHROUGH must be the last statement of a CASE that has another CASE after it`. " + P("go_statements"))
g(S, "Type switch, with the variable narrowed per case", "`SELECT TYPE v` … `CASE INTEGER` … `CASE NIL`", Y, P("go_statements") + ", " + P("go_methods_interfaces"))
g(S, "`select` with receive, send and `default` cases", "bare `SELECT` with `CASE RECEIVE v FROM ch`, `CASE RECEIVE v, ok FROM ch`, `CASE SEND x TO ch`, `CASE ELSE`", Y, P("go_concurrency"))
g(S, "`break`, `continue`", "`EXIT FOR` / `EXIT DO` / `EXIT WHILE`, `CONTINUE`", Y, P("go_statements"))
g(S, "`break` inside a `switch` inside a loop", "`EXIT FOR` leaves the loop", D, "Go's bare `break` would leave only the switch; a CASE never needs a break. " + P("go_statements"))
g(S, "Labelled `break` / `continue`", "`EXIT FOR label`, `EXIT WHILE label`, `EXIT DO label`, `CONTINUE label`", Y, "The label goes on the line before the loop it names. `EXIT FOR nowhere` → `no loop around this statement is labelled nowhere`. " + P("go_statements"))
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
g(S, "`new`", "`NEW(TypeName)`, or `@T{}`", D, "The argument is the name of a type — `NEW(Point)`, `NEW(INTEGER)` — not a type expression: `NEW(POINTER TO T)` and `NEW([]T)` do not parse. " + P("go_structs_pointers"))
g(S, "`min`, `max`", "`Min(a, b)`, `Max(a, b)`", D, "Exactly two numbers: `Min(3, 1, 2)` → `wrong number of arguments: expected 2, got 3`; strings are refused. " + P("go_constants_operators"))
g(S, "`clear`", "`CLEAR(m)`, `CLEAR(xs)`", Y, P("go_maps"))
g(S, "`close`", "`CLOSE(ch)`", Y, P("go_concurrency"))
g(S, "`complex`, `real`, `imag`", "`Complex(re, im)`, `Real(z)`, `Imag(z)`", Y, "Whole-number arguments to `Complex` are converted for you. " + P("go_types_basic"))
g(S, "`panic`, `recover`", "`PANIC(v)`, `RECOVER()`", Y, "Including recovering Go's own run-time panics. " + P("go_functions_closures"))
g(S, "`print`, `println`", "`Println(a, b)`; `PRINT` for everyday output", D, "`Println(…)` is Go's `println` (unformatted, to standard error). Go's `print` has no spelling of its own, PRINT being the statement that writes to standard output. " + P("go_functions_closures"))

S = "Packages"
g(S, "Import with the default name", "`IMPORT \"encoding/hex\"`", Y, P("go_packages"))
g(S, "Import with an alias", "`IMPORT \"math\" AS m`", Y, P("go_packages"))
g(S, "Blank import", "`IMPORT _ \"embed\"`", Y, P("go_packages"))
g(S, "Dot import", "`IMPORT . \"path\"`", Y, "The package's names are then used bare, in Go's letter case. In a program with a dot import the compiler cannot tell a misspelt name from one of the package's, so that check passes to Go; and DBasic's built-ins keep their names (`Join` is the built-in, not `path.Join`), so a program cannot use a built-in and dot-import a package that has the same name: `Abs already declared through dot-import of package math`. " + P("go_packages"))
g(S, "Calling the standard library; Go types as variables, fields, parameters", "`strings.ToUpper(s)`, `DIM b AS bytes.Buffer`, `w AS POINTER TO bufio.Writer`", Y, "strings, strconv, math, bytes, bufio, fmt, os, time, regexp, sort, errors, container/list, text/template, unicode/utf8, encoding/hex, encoding/json, sync, sync/atomic, slices, maps, cmp, io. " + P("go_packages"))
g(S, "`(value, error)` results; `errors.Is`, `errors.As`, `%w`", "`n, err = strconv.Atoi(s)`", Y, P("go_packages") + ", " + P("go_methods_interfaces"))
g(S, "Go calling back into DBasic", "a FUNCTION/SUB literal or name as the argument", Y, "`sort.Slice`, `sort.Search`, `strings.Map`, `slices.SortFunc`, `sync.Once.Do`, template functions. " + P("go_packages") + ", " + P("go_generics"))
g(S, "Third-party modules", "`IMPORT \"github.com/x/y\"`, `IMPORT \"…@v1.2.3\"` to pin", Y, "Not in the suite, which must run with no network. The passing programs are `examples/DBtui`, `examples/termserve`, `examples/contacts` and the games, all built by `tools/verify.sh`; a `lipgloss` call was also built by hand with `dbasic build --offline`.")
g(S, "Implementing `fmt.Stringer`", "a `String() AS STRING` method", Y, P("go_methods_interfaces"))
g(S, "Implementing `sort.Interface`", "`Len`, `Less`, `Swap` methods on a `TYPE … AS []T`", Y, P("go_methods_interfaces"))
g(S, "Implementing `io.Reader`, `io.Writer`", "`Read(p AS []BYTE) AS (INTEGER, ERROR)`, `Write(…)`", Y, "Used by `io.ReadAll`, `io.Copy`, `fmt.Fprintf`. " + P("go_methods_interfaces"))
g(S, "Implementing `error`", "an `Error() AS STRING` method", Y, "A value of the type (or a pointer to one, whichever has the method) can then be returned as, assigned to and passed as an ERROR, and works with `errors.As`/`Is`/`Unwrap`. " + P("go_methods_interfaces"))
g(S, "Package `unsafe`", "`unsafe.Sizeof(x)`, `unsafe.Pointer(@x)`, `(POINTER TO T)(p)`", Y, P("go_packages") + ", " + P("go_structs_pointers"))
g(S, "cgo", "—", N, "`IMPORT \"C\"` is passed through and `C.int(5)` builds (measured by hand), but there is nowhere to write the C preamble: it is a comment directly above the import, and comments are not carried into the generated Go. The builds are also made with a fresh `go.mod` in a temporary directory, with CGO switched off when cross-compiling.")
g(S, "Compiler directives (`//go:embed`, `//go:build`, `//go:generate`)", "—", N, "Comments are not carried into the generated Go, and the generated file is built in a temporary directory, away from the files an embed would name. `//go:build` has `dbasic build --target os/arch` in its place.")

BASIC = []
def b(sec, feat, spell, st, note):
    BASIC.append((sec, feat, spell, st, note))

S = "Program structure"
b(S, "Program starts at its first statement", "the same (or `SUB Main()`)", Y, P("basic_program_structure"))
b(S, "Line numbers", "the same", Y, "On every line, including the ones that close a block (`130 NEXT`, `160 END IF`), which `GOTO` can then aim at. " + P("basic_program_structure") + ", " + P("basic_jumps"))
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
b(S, "The FOR counter keeps its value after the loop", "the same", Y, "Whether it was DIMmed first or the loop created it. " + P("basic_control_flow"))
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
b(S, "`/` always gives a fraction", "`/` on two whole numbers gives a whole number", D, "`17 / 5` is 3. Deliberate (Go's rule). A fraction written on either side gives a fraction — `n / 2.0`, `34.0 / n`, `DOUBLE(n) / 2`. " + P("basic_math"))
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

**Go.** The language is there: every type, methods, interfaces (method
sets and type sets), embedding, generics, closures, defer / panic / recover,
goroutines, channels and select, every kind of literal, every statement,
and the standard library called directly with DBasic code passed in as
callbacks and DBasic types satisfying Go interfaces. Where a row says
*Different* the thing is done through a spelling of DBasic's own: bit
operations are functions because `&` and `^` belong to BASIC, an ENUM does
the work of `iota`, a FUNCTION has one implicit named result. What is not
available is everything about the build rather than the language: writing a
package for other programs to import, cgo, and `//go:` directives.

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
getting it wrong. They are recorded in the tables above and collected here.

| What was written | What happens |
|---|---|
| `SLEEP` with no argument | `Sleep is not defined` from the Go build |
| `DIM d AS DOUBLE : d = 1D+2` | not rejected: `(d + 2) (value of type float64) is not used` |
| `nm AS STRING * 4` in a TYPE | accepted and ignored |
| `Explicit v` — a SUB named `Explicit`, called without brackets | emitted as `Explicit()` followed by `v`: `too few arguments passed to Explicit` |
| `SHELL "echo hi"` as a statement | compiles, runs the command, shows nothing |

The first measurement found thirteen more, since fixed, each now held by a
program in the suite or a unit test: `-(-x)` emitted as `--x`; `n / 2.0`
dividing whole numbers; a FOR counter the loop created being gone after
NEXT; `CONST Monday AS Weekday` losing its type; a type with an `Error`
method not being accepted as an ERROR; `DIM f AS SUB(INTEGER) = acc.Add`;
a one-value iterator in FOR EACH; `[3]INTEGER{{…}}` emitted as a slice
literal; `NEW(INTEGER)`; `EMBED POINTER TO T`; `TYPE A = B`; indexing an
`http.Header`; and a data race between the first two `analyzer.New()` calls
(`go test -race ./pkg/codegen -run TestConformance` now passes, and the
test no longer makes a first call on its own to dodge it). One more turned
up on the way and went with them: a line number in front of the line that
closes a block (`30 NEXT`, `70 END IF`) was refused as `NEXT without FOR`.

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

To add a row: put the construct in the program for its area (or add a
`go_*.dbas` / `basic_*.dbas`), run the test with `-update`, read the new
`.out`, and add the line to the table.
"""

open(sys.argv[1], "w").write(doc)
print("Go", gc, len(GO))
print("BASIC", bc, len(BASIC))
