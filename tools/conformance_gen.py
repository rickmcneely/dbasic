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
g(S, "Declaring your own packages", "`INCLUDE \"file.dbas\"`", N, "A program is always one `package main`; INCLUDE pastes source in. Investigated, and left out because a second package cannot be made *sound* yet, for two reasons that are both about the compiler's own design. (1) The runtime behind PRINT, INPUT, files, DATA and ERR is written into each generated file and keeps state there — the cursor column, the one reader on the keyboard, the table of open files. A second package would get a second copy, and `PRINT a, b` or `INPUT` on either side of the package line would silently disagree (two readers on one keyboard lose lines). The runtime has to become one shared, importable package first. (2) To the analyzer an imported package is Go it cannot see into, so a DBasic package imported by a DBasic program would lose, at its boundary, exactly what makes it DBasic: names in any case, numbers that mix, `BYREF`, array bounds. The compiler would have to read the package's declarations. What is settled is the export rule, which is not the obstacle: a name declared with a capital first letter is exported, spelled as declared. Until then a program of many files is many `INCLUDE`s in one package (`examples/DBtui` is 20,000 lines that way), and code for others to share is a Go package, which DBasic imports.")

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
g(S, "cgo", "`CGO` … `END CGO`, then `IMPORT \"C\"`", Y, "The lines between `CGO` and `END CGO` are C, taken as they stand (an apostrophe there is a character constant, not a comment), and become the comment above `import \"C\"`; `C.name` then reaches C functions, types, structs and `#define`s. `CGO` is not a reserved word: it begins a block only alone on its line with an `END CGO` below. Building needs a C compiler and `CGO_ENABLED=1`, and says so plainly when either is missing (`this program uses cgo … and no C compiler was found`); `--target` cross-builds are refused (`cannot be cross-compiled with --target`), since they are made with cgo off. `check`, `emit`, `fmt` and `doc` never compile the C. " + P("go_cgo") + " (skipped where there is no C compiler)")
g(S, "`//go:embed`", "`EMBEDDED name AS type FROM \"path\"`", Y, "A program-wide variable holding the contents of files, put in when the program is built: `EMBEDDED banner$ FROM \"banner.txt\"` (a STRING; also the type with no AS), `AS BYTES`, or `AS embed.FS FROM \"static\", \"templates/*.html\"` for several files and directories. The word is EMBEDDED because `EMBED` already places a type inside a TYPE. Paths are relative to the program and confined to its directory as INCLUDE is: `\"../x\"` → `is not a file the program can embed`; a link that leads outside → `escapes the project directory` (unless `--allow-external-includes`). " + P("go_embed"))
g(S, "Other compiler directives (`//go:build`, `//go:generate`, `//go:noinline` …)", "`dbasic build --target os/arch` for `//go:build`", N, "A program is one generated file, so there is nothing for a build constraint to choose between: `--target` picks the system instead, and `runtime.GOOS` can be tested when running. `//go:generate` is a development-time tool run by `go generate`, not part of a program, and has no meaning for a file that is itself generated. The function pragmas (`//go:noinline`, `//go:nosplit`, `//go:linkname`) steer the Go compiler and have not been given a spelling: comments are not carried into the generated Go.")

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
b(S, "`'$DYNAMIC` / `'$STATIC` / `'$INCLUDE: 'file'` metacommands", "the same", Y, "`'$DYNAMIC` and `'$STATIC` are read and change nothing: every array can be REDIMmed. `'$INCLUDE: 'file'` is `INCLUDE \"file\"`, confined to the project directory in the same way. " + P("basic_devices") + "; the include by `TestMetacommandInclude` in `pkg/preprocessor`")
b(S, "`CHAIN`, `RUN \"file\"`", "the same words, given a program that has been built", D, "There is no interpreter at run time to load a source file, so the file named is an executable: this program ends and that one runs with the same screen and keyboard. `COMMON` variables are not handed over. `RUN` with no name, or a line number, is refused: `RUN with no program name is not supported`. " + P("basic_chain"))
b(S, "`COMMON`", "the same, as `DIM SHARED`", D, "One program is the whole of it, so a COMMON variable is a variable every SUB can see; nothing passes to a CHAINed program. " + P("basic_classic_forms"))
b(S, "`CLEAR`, `TRON`/`TROFF`, `FRE`", "accepted", D, "`CLEAR` sets nothing aside and leaves variables as they are; `TRON` and `TROFF` trace nothing (use Delve: `break file.dbas:42`); `FRE(x)` is the memory the Go runtime holds and is not using. " + P("basic_devices"))

S = "Variables and types"
b(S, "Implicit variables (first use creates one)", "the same, in a program that says `OPTION IMPLICIT`", D, "Off unless asked for: without the option `x = 5` is still `undefined: x`, because \"a misspelt name is an error, not a new variable holding zero\". With `OPTION IMPLICIT` a name first met without a declaration is a variable: of the type its suffix gives (`a$`, `n%`, `big&`, `x!`, `d#`), else what a `DEFINT`-family statement above says for its first letter, else DOUBLE. Module-level code has its own variables and each SUB and FUNCTION its own; a name in a `SHARED` (and any name a `DEF FN` uses) is the whole program's. An array used without DIM has subscripts 0 to 10 in each direction. `LET` and the counter of a `FOR` follow the same rule there. `OPTION EXPLICIT` with `OPTION IMPLICIT` → `OPTION EXPLICIT and OPTION IMPLICIT cannot both be given`. " + P("basic_implicit") + " (reads `basic_implicit.in`)")
b(S, "`DIM x AS type`, several on a line", "the same; also `DIM x AS INTEGER = 5`", Y, P("basic_program_structure"))
b(S, "`LET`", "the same; `LET` also creates the variable", Y, P("basic_program_structure"))
b(S, "Type suffixes `$ % ! #`", "the same; the suffix is part of the name", Y, P("basic_program_structure"))
b(S, "Type suffix `&` (LONG)", "the same", Y, "`&` also joins strings, so it is the suffix where nothing that could be joined on follows it (`c& = 5`, `c& + 1`, `f&(x)` once `f&` is declared) and the operator otherwise (`a&b`, `n&\"x\"`). " + P("basic_classic_forms"))
b(S, "Type suffixes on numbers (`5#`, `3!`, `7%`, `100000&`)", "the same", Y, "`!` and `#` make the number a fraction (`7# / 2` is 3.5). " + P("basic_classic_forms"))
b(S, "`DEFINT` / `DEFSNG` / `DEFDBL` / `DEFSTR` / `DEFLNG`", "the same", Y, "They give a type to names that are declared without one -- `DIM n`, a parameter, a FUNCTION's result -- from the statement on. A name no DEF covers still needs a type (there is no default of SINGLE). " + P("basic_classic_forms"))
b(S, "`INTEGER` (16-bit), `LONG` (32-bit)", "`INTEGER`, `LONG` — both 64-bit", D, "`32767 + 1` is 32768, not an overflow error. " + P("basic_types"))
b(S, "`SINGLE`, `DOUBLE`, `STRING`", "the same", Y, P("basic_types"))
b(S, "Mixing numeric types; a fraction stored in an INTEGER rounds to nearest (even)", "the same", Y, P("basic_types"))
b(S, "Fixed-length strings `STRING * n`", "the same", Y, "Padded with spaces or cut on every assignment; as a variable, an array element or a TYPE field; `n` a number or a CONST. It starts out as n spaces and its length is counted in bytes. " + P("basic_records"))
b(S, "`CONST`", "the same, several on a line, `$` names", Y, P("basic_program_structure"))
b(S, "`TYPE … END TYPE` records, nested, copied on assignment", "the same", Y, P("basic_types"))
b(S, "Arrays inside a TYPE", "the same: `scores(1 TO 5) AS INTEGER`", Y, "Stored in the record and copied with it; the bounds are numbers or CONSTs. (A `[]T` field is a Go slice, which the record only refers to.) " + P("basic_records"))
b(S, "`&H` and `&O` constants", "the same (also `&B`)", Y, P("basic_types"))
b(S, "`D` exponent (`1D+2`)", "the same", Y, P("basic_classic_forms"))
b(S, "`SWAP`", "the same", Y, P("basic_screen_system"))

S = "Arrays"
b(S, "`DIM a(n)` with subscripts 0 to n; `a(i)`", "the same (a type is required)", Y, "`DIM a(10)` with no type → `DIM a needs a type`. " + P("basic_arrays"))
b(S, "Multi-dimensional arrays", "the same", Y, P("basic_arrays"))
b(S, "`DIM a(lo TO hi)`", "the same", Y, "Negative bounds too, and each subscript its own. The lower bound must be known when compiling (a number or a CONST: `the lower bound of a must be known when compiling`); the upper one may be anything. " + P("basic_bounds"))
b(S, "`OPTION BASE 1`", "the same", Y, P("basic_option_base"))
b(S, "`LBOUND`, `UBOUND`", "the same", Y, "They report the bounds written with TO. " + P("basic_arrays") + ", " + P("basic_bounds"))
b(S, "`UBOUND(a, dimension)`", "the same", Y, P("basic_bounds"))
b(S, "`REDIM`, `REDIM PRESERVE`", "the same, on an array already DIMmed", D, "REDIM cannot be the first declaration: `REDIM target b was not declared (use DIM b() AS T first)`. `REDIM a(1 TO n)` works; an array keeps the lower bound it was first given (`REDIM cannot move the lower bound of a`). " + P("basic_arrays") + ", " + P("basic_bounds"))
b(S, "`ERASE`", "the same", Y, P("basic_arrays"))
b(S, "Array parameters `a() AS INTEGER`", "`a AS []INTEGER`", D, "`SUB Fill(a() AS INTEGER)` → `expected AS, got ( instead`. Elements are shared with the caller, as in BASIC. A lower bound written with TO belongs to the variable it was declared for: inside the SUB the same array counts from 0 (or the OPTION BASE). " + P("basic_arrays"))
b(S, "Arrays of records", "the same", Y, P("basic_arrays"))

S = "Control flow"
b(S, "`IF … THEN …` on one line, with `ELSE`, with `:`", "the same", Y, P("basic_control_flow"))
b(S, "Block `IF` / `ELSEIF` / `ELSE` / `END IF`", "the same (`ENDIF` too)", Y, P("basic_control_flow"))
b(S, "`IF x THEN 100`, `IF x GOTO 100`", "the same", Y, P("basic_jumps"))
b(S, "`SELECT CASE` with values, lists, `TO` ranges, `IS` comparisons, `CASE ELSE`, strings", "the same", Y, P("basic_control_flow"))
b(S, "`FOR … TO … STEP` / `NEXT [var]`, negative and fractional steps", "the same", Y, P("basic_control_flow"))
b(S, "`NEXT j, i`", "the same", Y, P("basic_bounds"))
b(S, "The FOR counter keeps its value after the loop", "the same", Y, "Whether it was DIMmed first or the loop created it, and also when the loop sits inside an IF or another loop. " + P("basic_control_flow") + ", " + P("basic_bounds"))
b(S, "`WHILE … WEND`", "the same", Y, P("basic_control_flow"))
b(S, "`DO WHILE`, `DO UNTIL`, `LOOP WHILE`, `LOOP UNTIL`, `DO … LOOP`", "the same", Y, P("basic_control_flow"))
b(S, "`EXIT FOR`, `EXIT DO`", "the same (plus `EXIT WHILE`, `CONTINUE`)", Y, P("basic_control_flow"))
b(S, "`GOTO`", "the same", D, "May leave a block but not jump into one (a Go rule); `GOTO` into a FOR body fails in the Go build. " + P("basic_jumps"))
b(S, "`GOSUB` / `RETURN`", "the same", D, "The label…RETURN text must be at the outer level of its routine: `GOSUB S: the subroutine's label is inside an IF or a loop`. " + P("basic_jumps"))
b(S, "`ON n GOTO`, `ON n GOSUB`", "the same", Y, P("basic_jumps"))
b(S, "`ON ERROR GOTO label` traps run-time errors", "the same", D, "Trapped: every error the classic statements raise (a missing file in `OPEN`, `READ` past the DATA, `ERROR n` …), a whole-number division by zero, a subscript out of range, an ERROR value handed back by a call, and any of these inside a SUB the statement calls. Not trapped: an error in the condition of an IF or a loop, the bounds of a FOR or the value of a SELECT CASE (only whole statements are guarded), or in a `LET` / `DIM x = value` that creates its variable; a fractional division by zero (the result is infinity, as in Go) and overflow (Go wraps round). The handler's label must be at the outer level of its routine, and the handler is entered only by an error or from its top. " + P("basic_errors") + ", " + P("basic_jumps"))
b(S, "`RESUME`, `RESUME NEXT`, `RESUME label`, `ERR`, `ERL`, `ERROR n`, `ON ERROR GOTO 0`", "the same", Y, "`RESUME NEXT` works inside loops and IF blocks. `ERL` is the last numbered line passed, as it was. `ON ERROR RESUME NEXT` is there too. " + P("basic_errors"))
b(S, "Event trapping (`ON TIMER`, `ON KEY`, `KEY ON`)", "`ON TIMER(n) GOSUB label`, `TIMER ON/OFF/STOP`; `ON KEY(n) GOSUB label`, `KEY(n) ON/OFF/STOP`", D, "The program looks for events between its statements, as QuickBASIC did — one flag is read before each statement, and only in a program that traps events — and the subroutine runs there, on the main goroutine, never inside another handler; the clock and the keyboard are watched by goroutines that only set the flag. `STOP` holds one event back until `ON`; `OFF` forgets it. `SLEEP n` ends early when an event arrives. Different: `n` in `ON TIMER(n)` may be a fraction of a second; the keys are F1–F10 (1–10), the arrows (11–14) and F11/F12 (30, 31), not the user-defined 15–25; an event waits while the program is inside `INPUT` or a call into Go; a handler's label sits at the outer level of its routine, like any GOSUB target; `KEY ON` / `KEY OFF` (the function-key line) are accepted and do nothing. `ON PEN`, `ON STRIG`, `ON COM`, `ON PLAY` → `ON PEN (event trapping) is not supported`. " + P("basic_events") + " (reads `basic_events.in`)")

S = "Procedures"
b(S, "`SUB name (params)` … `END SUB`, `FUNCTION` … `END FUNCTION`", "the same", Y, P("basic_procedures"))
b(S, "`SUB name` with no parameter list", "the same", Y, "`FUNCTION name%` and `DECLARE SUB name` likewise (a FUNCTION is still called with brackets: `name%()`). " + P("basic_classic_forms"))
b(S, "Result by assigning to the function's name; `name%`/`name$` functions", "the same (or `RETURN value`)", Y, P("basic_procedures"))
b(S, "Calling a SUB with no brackets; `CALL`", "the same", Y, "Also for a SUB named after a reserved word that begins no statement (`Explicit v`). " + P("basic_procedures") + ", " + P("basic_classic_forms"))
b(S, "Arguments passed by reference by default", "by value unless the parameter says `BYREF`", D, "A SUB that assigns to its parameter does not change the caller's variable. " + P("basic_procedures"))
b(S, "`BYVAL`", "the same", Y, P("basic_procedures"))
b(S, "`DECLARE SUB` / `DECLARE FUNCTION`", "accepted and not needed", Y, P("basic_procedures"))
b(S, "`DEF FN` on one line", "the same", Y, P("basic_procedures"))
b(S, "Multi-line `DEF FN … END DEF`, `EXIT DEF`", "the same", Y, P("basic_classic_forms"))
b(S, "`STATIC` variables", "the same", Y, P("basic_procedures"))
b(S, "`SUB name STATIC`", "the same", Y, "Every variable the routine DIMs keeps its value between calls. (One whose size or starting value is worked out when the routine runs stays an ordinary local.) " + P("basic_classic_forms"))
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
b(S, "`WRITE` to the screen", "the same", Y, P("basic_devices"))
b(S, "`LPRINT`, `LPRINT USING`", "the same words, to standard error", D, "There is no printer to send to. LPRINT writes to standard error, which keeps it apart from what PRINT shows and lets `program 2> listing.txt` (or `2> /dev/lp0`) collect it. " + P("basic_devices"))
b(S, "`CLS`, `LOCATE`, `COLOR`, `BEEP`", "the same, as ANSI escape codes", Y, P("basic_screen_system"))
b(S, "`CSRLIN`, `POS(0)`, `WIDTH`, `VIEW PRINT`", "the same words", D, "`CSRLIN` and `POS(0)` report where the program's own PRINT, LOCATE and CLS have left the cursor (the terminal is not asked, and rows are counted up to the height WIDTH gave, 25 to start with). `WIDTH columns, rows` sends the xterm request to resize, which a terminal may ignore; `WIDTH LPRINT n` and `WIDTH #n, w` are read and do nothing. `VIEW PRINT top TO bottom` sets the ANSI scroll region. In a PRINT they see what that same PRINT has already put on the line — `PRINT \"abc\"; POS(0)` shows 4 — as each item is worked out after the one before it is printed (a FUNCTION of the program's own that itself prints is still called before its line appears). " + P("basic_devices") + ", " + P("basic_print_order"))
b(S, "`SCREEN`, `PSET`, `LINE`, `CIRCLE`, `PAINT`, `DRAW`", "Ebitengine", N, "`undefined function: SCREEN`; `PSET (1, 1), 2` → `expected = after the list of variables`. By design: a terminal has no pixels, and a graphics window is a library's business, not the language's. Use Ebitengine (`github.com/hajimehoshi/ebiten/v2`), as `examples/games/` do; for full-screen text, the Charm packages.")
b(S, "`SOUND`, `PLAY`", "Ebitengine audio", N, "`undefined function: SOUND`, `undefined function: PLAY`. By design, with graphics: there is no PC speaker to drive. `BEEP` rings the terminal bell; for tones and music use Ebitengine's `audio` package (`examples/games/pacman`).")

S = "Keyboard input"
b(S, "`INPUT var`, several variables, typed variables, `?Redo from start`", "the same", Y, P("basic_input"))
b(S, "`INPUT \"prompt\"; var` adds `? `; plain `INPUT` prints `? `", "the prompt is printed as written, and nothing is added", D, "Put the `? ` in the prompt. " + P("basic_input"))
b(S, "`LINE INPUT`", "the same", Y, P("basic_input"))
b(S, "`INKEY$`", "the same", Y, "`\"\"` when no key is waiting, else the key; an arrow or function key is `CHR$(0)` and its scan code (up is `CHR$(0) + \"H\"`), Enter is `CHR$(13)`, Backspace `CHR$(8)`. A program that uses it runs with the terminal reading single keys without echo (output and Ctrl+C are untouched), goes back to lines around `INPUT` and `LINE INPUT`, and restores the terminal however it ends — `END`, `SYSTEM`, `STOP`, running off the end, a panic, Ctrl+C. It needs no package: termios on Linux, macOS and the BSDs and the console mode on Windows, through the standard library. When input is not a terminal the keys are its bytes. A key sent as an escape sequence the PC keyboard had no code for arrives as `CHR$(27)`. " + P("basic_inkey") + " (reads `basic_inkey.in`); the terminal modes were checked by hand under a pty")
b(S, "`INPUT$(n)`", "the same", D, "A terminal hands over a line at a time, so the n characters come once Enter is pressed (Enter itself is `CHR$(13)`); what is left of the line waits for the next `INPUT$`. " + P("basic_devices"))

S = "Strings"
b(S, "`LEFT$`, `RIGHT$`, `MID$(s, start[, len])`", "the same, with or without `$`", Y, P("basic_strings"))
b(S, "`MID$(s, start, len) = …` statement", "the same", Y, P("basic_classic_forms"))
b(S, "`LEN`, `INSTR(s, f)`, `INSTR(start, s, f)`", "the same", Y, P("basic_strings"))
b(S, "`UCASE$`, `LCASE$`, `LTRIM$`, `RTRIM$`", "the same", Y, P("basic_strings"))
b(S, "`SPACE$`, `STRING$(n, char or code)`", "the same", Y, P("basic_strings"))
b(S, "`STR$`", "the same name", D, "No leading space for a positive number: `STR$(42)` is `42`. " + P("basic_strings"))
b(S, "`VAL`", "the same name", D, "A number followed by other text gives 0 (`VAL(\"12abc\")`), and `&H` text is not read (both measured by hand); plain numbers agree. " + P("basic_strings"))
b(S, "`ASC`, `CHR$`, `HEX$`, `OCT$`", "the same", Y, P("basic_strings"))
b(S, "`+` concatenation, string comparison", "the same (and `&`)", Y, P("basic_strings"))
b(S, "`LSET`, `RSET`", "the same", Y, P("basic_classic_forms") + ", " + P("basic_records"))
b(S, "`MKI$`, `MKL$`, `MKS$`, `MKD$`, `CVI`, `CVL`, `CVS`, `CVD`", "the same", Y, "2, 4, 4 and 8 bytes, low byte first, IEEE for the fractions -- QuickBASIC 4.5's own layout. A number too big for its bytes is error 6, Overflow. " + P("basic_records"))

S = "Maths and operators"
b(S, "`+ - *`, `^`, unary minus", "the same", Y, P("basic_math"))
b(S, "`/` always gives a fraction", "`/` on two whole numbers gives a whole number", D, "`17 / 5` is 3. Deliberate (Go's rule). A fraction written on either side gives a fraction — `n / 2.0`, `34.0 / n`, `DOUBLE(n) / 2`. " + P("basic_math"))
b(S, "`\\` integer division, `MOD`", "the same", Y, "Fractional operands of `\\` are rounded first, as in BASIC. " + P("basic_math"))
b(S, "`MOD` with fractional operands", "the same", Y, "Rounded to whole numbers first: `7.5 MOD 2` is 0. " + P("basic_classic_forms"))
b(S, "Precedence of `\\` and `MOD` (below `*` `/`)", "they rank with `*` and `/`", D, "`7 \\ 2 * 2` is 6 here and 1 in QBasic. The rest of the table agrees (`-2 ^ 2` is −4, `NOT` below comparison, `AND` above `OR`). " + P("basic_math"))
b(S, "`ABS`, `SGN`, `INT`, `FIX`, `CINT`, `CLNG`, `CSNG`, `CDBL`", "the same", Y, P("basic_math"))
b(S, "`SQR`, `SIN`, `COS`, `TAN`, `ATN`, `EXP`, `LOG`", "the same", Y, P("basic_math"))
b(S, "`RND`, `RND(n)`, `RANDOMIZE n`, `RANDOMIZE TIMER`", "the same", Y, "Only the range is pinned; the sequence for a given seed is not QBasic's. " + P("basic_math"))
b(S, "`AND`, `OR`, `XOR`, `NOT` are bitwise", "they are logical; `BitAnd`, `BitOr`, `BitXor`, `BitNot` for bits", D, "`5 AND 3` is `true`, not 1. By design: a condition should read as one, and Go keeps the two apart. For bits use `BitAnd(a, b)`, `BitOr`, `BitXor`, `BitNot`, `BitShl`, `BitShr` (and `<<` `>>`). " + P("basic_math"))
b(S, "`EQV`, `IMP`", "the same words, logical like `AND` and `OR`", D, "`a EQV b` is true when both are true or both false; `a IMP b` is false only for true IMP false. They bind looser than `OR`, IMP loosest. " + P("basic_classic_forms"))
b(S, "True is −1", "`TRUE`/`FALSE` are a BOOLEAN", D, "`-(a = 5)` → `cannot negate non-numeric type`. " + P("basic_math"))

S = "Files"
b(S, "`OPEN … FOR INPUT / OUTPUT / APPEND AS #n`", "the same", Y, P("basic_files"))
b(S, "`OPEN … FOR RANDOM / BINARY`, `LEN =`, `GET`, `PUT`", "the same", Y, "Records are laid out as QuickBASIC laid them out -- INTEGER 2 bytes, LONG 4, SINGLE 4, DOUBLE 8, `STRING * n` n -- so its files can be read. A value too big for its bytes is error 6, Overflow. `ACCESS` and `LOCK` clauses are read and passed over. " + P("basic_records"))
b(S, "`FIELD`", "the same", Y, "With `LSET`, `RSET`, `PUT #n, r` and `GET #n, r`. " + P("basic_records"))
b(S, "Old-style `OPEN \"O\", #1, \"file\"`", "the same", Y, P("basic_devices") + ", " + P("basic_records"))
b(S, "`PRINT #`, `WRITE #`", "the same", Y, P("basic_files"))
b(S, "`INPUT #`, `LINE INPUT #`, `EOF`", "the same", Y, P("basic_files"))
b(S, "`INPUT$(n, #f)`", "the same", Y, P("basic_records"))
b(S, "`CLOSE #n`, `CLOSE n`, `CLOSE`", "the same", Y, P("basic_files"))
b(S, "`FREEFILE`", "the same", Y, P("basic_files"))
b(S, "`LOF`, `LOC`, `SEEK` (function and statement)", "the same", Y, P("basic_records"))
b(S, "`KILL`", "the same", Y, "With `*` and `?` patterns. " + P("basic_devices") + ", " + P("basic_records"))
b(S, "`NAME old AS new`", "the same", Y, P("basic_devices"))
b(S, "`MKDIR`, `RMDIR`, `CHDIR`", "the same", Y, P("basic_files") + ", " + P("basic_devices"))
b(S, "`FILES`", "the same word", D, "One name to a line, in alphabetical order; no heading and no count of free space. " + P("basic_devices"))
b(S, "A failed `OPEN` raises a trappable error", "the same", Y, "Error 53 (70 for a refusal, 75 otherwise) under `ON ERROR GOTO`; with no handler it stops the program with the reason: `panic: OPEN \"missing.txt\" FOR INPUT: open missing.txt: no such file or directory`. " + P("basic_errors"))

S = "System"
b(S, "`TIMER`", "the same", Y, P("basic_screen_system"))
b(S, "`TIME$`", "the same (`hh:mm:ss`)", Y, P("basic_screen_system"))
b(S, "`DATE$`", "the same name", D, "`yyyy-mm-dd`, not `mm-dd-yyyy`, and it cannot be assigned to. " + P("basic_screen_system"))
b(S, "`SLEEP n`", "the same", Y, P("basic_screen_system"))
b(S, "`SLEEP` with no argument (wait for a key)", "the same word; the key is Enter", D, "A terminal hands over nothing until Enter is pressed. At the end of the input it returns at once. " + P("basic_devices"))
b(S, "`SHELL \"command\"`", "the same", Y, "The command has the program's screen and keyboard; `SHELL` alone starts the system's shell. With brackets it is the function: `out, code, errText = Shell(\"command\")` hands the output back instead. " + P("basic_devices") + ", " + P("basic_screen_system"))
b(S, "`ENVIRON$`, `ENVIRON \"NAME=value\"`", "the same", Y, P("basic_screen_system") + ", " + P("basic_devices"))
b(S, "`COMMAND$`", "the same", D, "As typed: it is not turned to capitals. `GetArgs()` gives the arguments one by one. " + P("basic_devices"))
b(S, "`PEEK`, `POKE`, `DEF SEG`, `VARPTR`, `CALL ABSOLUTE`, `INP`, `OUT`", "—", N, "`undefined function: PEEK`, `undefined function: POKE`. A Go program has no flat memory to address and no ports: its memory belongs to the garbage collector, which moves and frees it. For bytes use `BYTES` and `[]BYTE`; for hardware, a Go package (`examples/RaspberryPi`); `@x` and `POINTER TO` give real pointers.")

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

Measured against the compiler for version 0.5.0, with Go 1.24.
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
"""

open(sys.argv[1], "w").write(doc)
print("Go", gc, len(GO))
print("BASIC", bc, len(BASIC))
