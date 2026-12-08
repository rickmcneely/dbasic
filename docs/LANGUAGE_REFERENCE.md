# DBasic Language Reference

**Version 0.5.0**

DBasic is a modern BASIC dialect that compiles to Go. It combines familiar BASIC syntax with Go's powerful type system, concurrency features, and package ecosystem.

---

## Table of Contents

1. [Program Structure](#program-structure)
2. [Comments](#comments)
3. [Data Types](#data-types)
4. [Variables and Constants](#variables-and-constants) — DIM, REDIM, STATIC, SHARED, OPTION, type suffixes, names and letter case
5. [Operators](#operators) — arithmetic, mixing number types, `&`, shifts, `+=`, `MOD=`, `x++`
6. [Control Flow](#control-flow) — IF/SELECT CASE (FALLTHROUGH)/SELECT TYPE/FOR/FOR EACH (lists, maps, iterators)/WHILE/DO, EXIT/CONTINUE and loop labels, GOTO/GOSUB/ON, WITH
7. [Functions and Subroutines](#functions-and-subroutines) — SUB, FUNCTION, BYREF, DEF FN, variadic and generic routines, function types, lambdas
8. [User-Defined Types](#user-defined-types) — TYPE, methods and method expressions, aliases, generic types, embedding, structs with no name, INTERFACE and type sets, ENUM
9. [Arrays and Slices](#arrays-and-slices) — DIM a(n), grids, UBOUND, ERASE, array literals, `a[lo:hi:max]`
10. [Maps](#maps) — and map literals
    - [Screen and Keyboard](#screen-and-keyboard) — PRINT, PRINT USING, INPUT, CLS/LOCATE/COLOR
    - [Files](#files) — OPEN, PRINT #, INPUT #, LINE INPUT #, CLOSE
    - [Record Files](#record-files) — RANDOM and BINARY, GET, PUT, FIELD, SEEK, LOF, LOC; NAME, KILL, CHDIR, FILES
    - [Classic Declarations](#classic-declarations) — DEFINT, COMMON, `STRING * n`, `DIM a(1 TO 10)`, the `&` suffix, SUB … STATIC, DEF FN … END DEF
    - [Run-time Errors](#run-time-errors-on-error-goto-and-resume) — ON ERROR GOTO, RESUME, ERR, ERL, ERROR
    - [DATA, READ and RESTORE](#data-read-and-restore)
    - [Coming from Classic BASIC](#coming-from-classic-basic) — what carries over and what differs
11. [Deferred Calls](#deferred-calls)
12. [Pointers](#pointers)
13. [Error Handling](#error-handling) — explicit checks; `ONERR GOTO`/`GOFUNC` sugar (no try/catch); classic `ON ERROR GOTO` … `RESUME`
14. [Concurrency](#concurrency)
15. [Go Package Integration](#go-package-integration) — IMPORT (alias, blank, dot, pinned), generic instantiation
16. [Built-in Functions](#built-in-functions)
17. [HTTP Functions](#http-functions)
18. [Shell Functions](#shell-functions)
19. [Keywords Reference](#keywords-reference)
20. [Compiler Usage](#compiler-usage) — build, run, fmt, doc, test, cross-compile, LSP

---

## Program Structure

There are two ways to lay a program out, and you can use whichever suits it.

**The classic way: just start.** A program with no `SUB Main` begins at its
first statement and runs downward, as BASIC programs always have. Variables
`DIM`med at this top level belong to the whole program — every `SUB` and
`FUNCTION` can use them.

```basic
DIM total AS INTEGER

PRINT "Adding up..."
FOR i = 1 TO 10
    total = total + i
NEXT
ShowResult
END

SUB ShowResult()
    PRINT "The total is "; total
END SUB
```

**The structured way: `SUB Main()`.** Larger programs put everything in
routines and name the starting one `Main`:

1. Import statements
2. Type definitions
3. Global variable/constant declarations
4. Function and subroutine definitions
5. A `Main()` subroutine as the entry point

```basic
' Import statements
IMPORT "fmt" AS fmt
IMPORT "os" AS os

' Type definitions
TYPE Person
    Name AS STRING
    Age AS INTEGER
END TYPE

' Global constants
CONST MAX_SIZE = 100

' Entry point
SUB Main()
    PRINT "Hello, World!"
END SUB
```

A program is one or the other. If it has a `SUB Main()`, a statement left
outside every routine is an error rather than something silently never run.

Several statements may share a line, separated by colons, and a long
statement may continue on the next line after a trailing underscore:

```basic
x = 1 : y = 2 : PRINT x + y

total = firstPart + secondPart + _
        thirdPart
```

**Letter case does not matter** for anything declared in DBasic: `Total`,
`total` and `TOTAL` are one variable, and `print`, `Print` and `PRINT` one
keyword. The exception is names that come from Go packages — `strings.ToUpper`
must be spelled the way Go spells it.

---

## Comments

DBasic accepts two comment styles that run to the end of the line:

```basic
' This is an apostrophe comment
DIM x AS INTEGER  ' Inline comment

REM This is a REM comment (classic BASIC)
REM REM is recognized when followed by whitespace or end of line
```

`REM` only acts as a comment when it appears at statement-start position. Identifiers like `remainder` are unaffected.

A **block comment** runs from `/*` to the next `*/`, wherever those are — in
the middle of a line or many lines apart:

```basic
total = price /* before tax */ * quantity

/* Nothing in here is read:
   PRINT "not printed"
*/
```

A block comment that runs past the end of a line counts as the end of that
line. Block comments do not nest.

---

## Data Types

### Primitive Types

| Type | Description | Go Equivalent |
|------|-------------|---------------|
| `INTEGER` | Whole number (64-bit on today's machines) | `int` |
| `LONG` | 64-bit whole number | `int64` |
| `SINGLE` | 32-bit floating point | `float32` |
| `DOUBLE` | 64-bit floating point | `float64` |
| `STRING` | Unicode text string | `string` |
| `BOOLEAN` | `TRUE` or `FALSE` | `bool` |

Go's other number types are available under their Go names, for when a Go
package asks for one:

| Type | Go Equivalent | | Type | Go Equivalent |
|------|---------------|-|------|---------------|
| `BYTE`, `UINT8` | `byte` | | `INT8` | `int8` |
| `RUNE`, `INT32` | `rune` | | `INT16` | `int16` |
| `UINT` | `uint` | | `UINT16` | `uint16` |
| `UINT32` | `uint32` | | `UINT64` | `uint64` |
| `INT`, `INT64` | `int`, `int64` | | `FLOAT32`, `FLOAT64` | `float32`, `float64` |

`COMPLEX128` and `COMPLEX64` are Go's complex numbers (two `DOUBLE`s, or
two `SINGLE`s): see [Complex Numbers](#complex-numbers).

**Numbers mix freely.** You may add an `INTEGER` to a `DOUBLE`, store a
`DOUBLE` in an `INTEGER`, or pass an `INTEGER` where a `DOUBLE` is wanted;
the compiler writes the conversion for you. Storing a fraction in a
whole-number variable rounds to the nearest whole number (halves go to the
even one, as `CINT` always did): `DIM n AS INTEGER = 7.6` makes `n` 8.

### Complex Types

| Type | Description | Go Equivalent |
|------|-------------|---------------|
| `BYTES` | Byte array | `[]byte` |
| `JSON` | JSON object | `map[string]interface{}` |
| `ANY` | Any type | `interface{}` |
| `ERROR` | Error type | `error` |
| `POINTER TO T` | Pointer to type T | `*T` |
| `CHAN OF T` | Channel of type T | `chan T` |
| `RECEIVE CHAN OF T` | Receive-only channel | `<-chan T` |
| `SEND CHAN OF T` | Send-only channel | `chan<- T` |
| `[]T` | Slice/dynamic array | `[]T` |
| `[N]T` | Fixed-size Go array of N elements | `[N]T` |
| `MAP OF K TO V` | Lookup table from key K to value V | `map[K]V` |
| `FUNCTION(T1, T2) AS R` | A function taking T1, T2 and returning R | `func(T1, T2) R` |
| `SUB(T1)` | A routine taking T1 and returning nothing | `func(T1)` |
| `pkg.Type OF T` | A generic Go type with its type argument | `pkg.Type[T]` |
| `TYPE{X AS INTEGER, Y AS STRING}` | A struct with no name ([see below](#structs-with-no-name)) | `struct{ X int; Y string }` |

### Type Literals

```basic
' Integer -- decimal, hexadecimal, octal or binary
DIM i AS INTEGER = 42
DIM mask AS INTEGER = &HFF        ' classic hex; 0xFF works too
DIM bits AS INTEGER = &B1010      ' binary; 0b1010 works too
DIM perms AS INTEGER = &O755      ' octal; 0o755 works too

' Float
DIM f AS DOUBLE = 3.14159
DIM big AS DOUBLE = 6.02e23

' Underscores may separate the digits of any number
DIM million AS INTEGER = 1_000_000
DIM word AS INTEGER = 0xFF_FF
DIM price AS DOUBLE = 1_299.95

' Hexadecimal floating point, as in Go: digits, then p and a power of two
DIM sixteen AS DOUBLE = 0x1p4     ' 1 x 2^4
DIM three AS DOUBLE = 0x1.8p1     ' 1.5 x 2

' One character, as a number: RUNE("a") is what Go writes 'a'
DIM letter AS RUNE = RUNE("a")    ' 97
DIM newline AS RUNE = RUNE("\n")  ' 10
DIM zero AS BYTE = BYTE("0")      ' 48

' String. A quote inside a string is written twice, or with a backslash.
DIM s AS STRING = "Hello"
DIM q AS STRING = "She said ""hi"""
DIM e AS STRING = "line one\nline two"

' Raw string: backticks, nothing inside is special
DIM pattern AS STRING = `C:\temp\*.txt`

' Byte string
DIM b AS BYTES = B"raw bytes"

' Boolean
DIM flag AS BOOLEAN = TRUE

' Nil/null
DIM ptr AS POINTER TO INTEGER = NIL
```

`RUNE("a")` and `BYTE("a")` take exactly one character (one byte, for
`BYTE`) written as a string, and are constants: they can be used in a
`CONST`, a `CASE`, or arithmetic such as `ch - RUNE("0")`. The apostrophe
Go uses for this begins a comment in BASIC. With a number, `RUNE(97)` is
the ordinary conversion.

Lists, maps and structs have literals too — `[]INTEGER{1, 2, 3}`,
`[3]INTEGER{1, 2, 3}`, `MAP OF STRING TO INTEGER{"a": 1}`,
`Point{X: 1, Y: 2}` — described with each type below.

---

## Variables and Constants

### Variable Declaration

```basic
' Basic declaration
DIM name AS STRING

' Declaration with initialization
DIM count AS INTEGER = 0

' The type can be taken from the starting value
DIM total = 0              ' INTEGER
DIM title = "Report"       ' STRING
DIM items = strings.Fields(text)   ' whatever the Go function returns

' Several at once. A type covers the names to its left that have none.
DIM x, y, z AS INTEGER
DIM first AS STRING, age AS INTEGER, ratio AS DOUBLE = 0.5

' Classic type suffixes say the type without AS
DIM name$, count%, total#, ratio!    ' STRING, INTEGER, DOUBLE, SINGLE

' LET creates a variable from a value, or gives an existing one a new value
LET message = "Hello"
LET message = "Goodbye"
```

A variable must be declared before it is used — there are no variables
conjured up by a misspelling. A variable that is declared and then never
used is fine.

A suffix is part of the name: `name$` and `name` are different variables.

### Constants

```basic
CONST PI AS DOUBLE = 3.14159
CONST MAX_USERS = 100                 ' type taken from the value
CONST APP_NAME = "MyApp", VERSION = 3 ' several on one line
```

For a run of related whole-number constants see [ENUM](#enum).

A constant declared with one of BASIC's own type words — `INTEGER`, `LONG`,
`SINGLE`, `DOUBLE`, `STRING`, `BOOLEAN` — is a plain number or text of that
kind, and goes on mixing with every number type the way a number written in
place would: `CONST Width AS INTEGER = 80` can be handed to a Go function
that wants a `float32`. A constant declared with any other type — one of
your own, a Go type, or a sized type such as `BYTE` — *has* that type:

```basic
TYPE Weekday AS INTEGER
CONST Monday AS Weekday = 1           ' Monday.Tomorrow() works
CONST Timeout AS time.Duration = 30 * time.Second
CONST Top AS BYTE = 250               ' Top + 10 is an error: it does not fit a BYTE
```

### STATIC Variables

`STATIC` declares a variable inside a SUB or FUNCTION whose value persists across calls. The compiler hoists it to a uniquified package-level variable.

```basic
SUB Counter()
    STATIC count AS INTEGER = 0
    count = count + 1
    PRINT "called "; count; " time(s)"
END SUB
```

### SHARED Declarations

`SHARED name1, name2, ...` inside a sub declares that the listed module-level names are visible. DBasic already resolves identifiers up the scope chain, so `SHARED` is parsed and accepted without changing semantics — useful for QB-style code.

```basic
DIM gCounter AS INTEGER = 0

SUB Bump()
    SHARED gCounter AS INTEGER
    gCounter = gCounter + 1
END SUB
```

### Reserved Words as Names

Most of DBasic's reserved words can also be used as ordinary names — for a
variable, a field, a routine, or the short name of a Go package — wherever
the two uses can be told apart. So `DIM step AS INTEGER`, a field called
`From` or `To`, a type called `Base`, and `json.Marshal(...)` all work.

```basic
DIM step AS INTEGER = 2        ' a variable named STEP
DIM type AS STRING = "report"
FOR i = 1 TO 10 STEP step      ' the keyword, then the variable
```

The words that can never be names are the ones that shape a statement:
`DIM`, `AS`, `LET`, `CONST`, `IF`, `THEN`, `ELSE`, `ELSEIF`, `END`, `ENDIF`,
`FOR`, `NEXT`, `WHILE`, `WEND`, `DO`, `LOOP`, `SELECT`, `CASE`, `GOTO`,
`GOSUB`, `RETURN`, `SUB`, `FUNCTION`, `BYREF`, `BYVAL`, `OF`, `AND`, `OR`,
`NOT`, `XOR`, `MOD`, `TRUE`, `FALSE`, `NIL`, `PRINT`, `IMPORT`.

The classic statement words — `SWAP`, `DATA`, `READ`, `OPEN`, `CLOSE`,
`CLS`, `LOCATE`, `COLOR`, `SLEEP`, `EACH`, `IN`, `USING`, `INTERFACE`,
`ENUM` and the like — are not reserved at all. They are recognised only
where they begin a statement, so a program that already has a variable
called `data` or a `SUB Swap` keeps working.

### REDIM

`REDIM x(N) AS T` resizes a slice. With `PRESERVE`, existing elements are copied into the new slice (truncated or zero-padded as needed).

```basic
DIM xs AS []INTEGER
REDIM xs(5) AS INTEGER         ' fresh slice of length 5
REDIM PRESERVE xs(8) AS INTEGER ' grow to 8, keep first 5 values
```

### Scope

- Variables declared at module level are global
- Variables declared in functions/subs are local
- A variable `DIM`med inside an `IF`, a loop or a `CASE` lasts until the end
  of that block. Declare it before the block if you need it afterwards.
- A `FOR` loop creates its counter if no variable of that name exists yet;
  the counter is then still there, holding its final value, after the loop.
- `STATIC` variables are local in name but persistent across calls
- In a routine that uses `GOTO` or `GOSUB` every variable belongs to the
  whole routine, wherever it is `DIM`med (see [GOTO](#goto-gosub-and-line-numbers)).

### OPTION Pragmas

| Pragma | Effect |
|--------|--------|
| `OPTION EXPLICIT` | Require DIM before use. This is the default; the pragma is accepted for QB compatibility. |
| `OPTION IMPLICIT` | A name first met without a declaration is a new variable. See [Undeclared variables](#undeclared-variables-option-implicit). Cannot be combined with `OPTION EXPLICIT`. |
| `OPTION BASE 0` | Default; arrays/slices are 0-indexed. |
| `OPTION BASE 1` | Rewrites every `xs[i]` access to `xs[i-1]` so user code can be 1-indexed. Don't combine with map-style indexing under OPTION BASE 1. |

---

## Operators

### Arithmetic Operators

| Operator | Description | Example |
|----------|-------------|---------|
| `+` | Addition | `a + b` |
| `-` | Subtraction | `a - b` |
| `*` | Multiplication | `a * b` |
| `/` | Division | `a / b` |
| `\` | Integer division | `a \ b` |
| `^` | Exponentiation (the result is a `DOUBLE`) | `a ^ b` |
| `MOD` | Remainder. A fractional operand is rounded to a whole number first, as in classic BASIC: `7.5 MOD 2` is 0. | `a MOD b` |
| `<<` `>>` | Shift bits left / right | `flags << 2` |

**Division.** `/` between two whole numbers gives a whole number, as in Go:
`7 / 2` is 3. If either side has a fraction so has the result: `7 / 2.0` is
3.5, and so is `DOUBLE(n) / 2`. That holds for a variable beside a number
written as a fraction, too: with `n` an `INTEGER` holding 7, `n / 2.0` is
3.5 (and `n / 2` is 3). `\` always gives a whole number, rounding
fractional operands first: `7.5 \ 2` is 4.

**Signs.** `-x` negates; `+x` is `x`. They may be repeated: `-(-x)` and
`- -x` are both `x`.

**Mixing types.** The two sides of an operator may be different kinds of
number; the lesser is raised to the greater (`INTEGER` + `DOUBLE` is a
`DOUBLE`, `INTEGER` + `LONG` a `LONG`).

**Assignment shorthand.** Each of these changes the variable on the left:

| Statement | Means |
|-----------|-------|
| `x += n`, `x -= n`, `x *= n`, `x /= n` | `x = x + n`, and so on |
| `x MOD= n` | `x = x MOD n` (Go's `x %= n`, which is accepted too) |
| `x <<= n`, `x >>= n` | `x = x << n`, `x = x >> n` |
| `s &= text` | joins `text` onto the STRING `s` |
| `x++`, `x--` | `x = x + 1`, `x = x - 1` |

`x++` and `x--` are statements, not values, exactly as in Go. They are
recognised at the end of a statement — the end of the line, before a `:`,
or before the `ELSE` of a one-line `IF` — on a variable, a field or an
element (`count++`, `box.Size--`, `tally[i]++`). Anywhere else two signs in
a row are still arithmetic: `5--3` is 8. `%=` needs a space in front of it,
because `x%` is a name (a variable with the integer suffix).

**Bit operations** on whole numbers are functions: `BitAnd(a, b)`,
`BitOr(a, b)`, `BitXor(a, b)`, `BitNot(a)`, `BitAndNot(a, b)` (plus the
`<<` and `>>` operators). `AND`, `OR`, `XOR` and `NOT` are the *logical*
operators. There is no `&=`-style shorthand for them — `&=` joins text — so
Go's `flags |= bit` is written `flags = BitOr(flags, bit)`.

### Comparison Operators

| Operator | Description | Example |
|----------|-------------|---------|
| `=` | Equal | `a = b` |
| `<>` | Not equal | `a <> b` |
| `<` | Less than | `a < b` |
| `>` | Greater than | `a > b` |
| `<=` | Less or equal | `a <= b` |
| `>=` | Greater or equal | `a >= b` |

### Logical Operators

| Operator | Description | Example |
|----------|-------------|---------|
| `AND` | Logical AND | `a AND b` |
| `OR` | Logical OR | `a OR b` |
| `XOR` | Logical XOR | `a XOR b` |
| `NOT` | Logical NOT | `NOT a` |
| `EQV` | True when both sides are true or both are false | `a EQV b` |
| `IMP` | "If a then b": false only for true `IMP` false | `a IMP b` |

`AND`, `OR`, `XOR`, `EQV`, `IMP` and `NOT` accept booleans (canonical) or numeric
operands. With numeric operands, `0` is false and any non-zero value is
true:

```basic
DIM x AS INTEGER = 5
DIM y AS INTEGER = 0
IF x AND y THEN ...     ' false (y is 0)
IF x OR y THEN ...      ' true  (x is non-zero)
IF NOT y THEN ...       ' true  (y is 0)
```

Function calls and struct field access are not auto-wrapped — Go's
strict bool semantics still apply there. Use a comparison
(`foo() = TRUE` or `foo() <> 0`) when you need to be explicit.

### String Operators

| Operator | Description | Example |
|----------|-------------|---------|
| `&` | Concatenation | `"Hello" & " World"` |
| `+` | Concatenation of two strings | `first$ + last$` |

`&` joins anything onto text, turning numbers and booleans into text as it
goes: `"Total: " & 42 & " items"`. It is done after the arithmetic around
it, so `"Next: " & n + 1` shows n + 1.

### Pointer Operators

| Operator | Description | Example |
|----------|-------------|---------|
| `@` | Address-of | `@variable` |
| `^` | Dereference | `^pointer` |

### Operator Precedence (Highest to Lowest)

1. Function calls, indexing `()`, `[]`
2. Member access `.`
3. `@`, `^` (address-of, dereference)
4. Exponentiation `^`
5. Negation `-` (and unary `+`)  — so `-2 ^ 2` is −4
6. Multiplication `*`, `/`, `\`, `MOD`, `<<`, `>>`
7. Addition `+`, `-`
8. String concatenation `&`
9. Comparison `<`, `>`, `<=`, `>=`
10. Equality `=`, `<>`
11. `NOT`  — so `NOT a = b` is `NOT (a = b)`
12. `AND`
13. `OR`, `XOR`
14. `EQV`
15. `IMP`

---

## Control Flow

### IF Statement

```basic
' Single line (no ELSE)
IF condition THEN statement

' Single line with ELSE
IF condition THEN x = 1 ELSE x = 2

' Block form
IF condition THEN
    ' statements
ENDIF

' With ELSE
IF condition THEN
    ' true branch
ELSE
    ' false branch
ENDIF

' With ELSEIF
IF condition1 THEN
    ' branch 1
ELSEIF condition2 THEN
    ' branch 2
ELSEIF condition3 THEN
    ' branch 3
ELSE
    ' default branch
ENDIF
```

A condition may be a `BOOLEAN` or a number: zero is false, anything else is
true, so `IF count THEN ...` and `WHILE remaining` work as they always have.
`AND`, `OR`, `XOR`, and `NOT` likewise accept boolean or numeric operands.

A single-line `IF` may hold several statements separated by colons, on
either side of the `ELSE`; a bare line number after `THEN` or `ELSE` means
`GOTO` that line; and `IF x GOTO label` is accepted:

```basic
IF lives = 0 THEN PRINT "Game over" : playing = FALSE ELSE lives = lives - 1
IF n > 9 THEN 200
```

`END IF` and `ENDIF` are the same thing.

Go's `if x := f(); x > 0` has no one-line form here: a statement that
prepares for an `IF` (or a `SELECT CASE`) goes on the line before it.

### FOR Loop

```basic
' Basic FOR loop
FOR i = 1 TO 10
    PRINT i
NEXT

' With STEP
FOR i = 10 TO 0 STEP -1
    PRINT i
NEXT

' Iterating arrays
FOR i = 0 TO Len(array) - 1
    PRINT array[i]
NEXT

' Exit early
FOR i = 1 TO 100
    IF condition THEN
        EXIT FOR
    ENDIF
NEXT

' Skip to the next iteration
FOR i = 1 TO 100
    IF i MOD 2 = 0 THEN
        CONTINUE FOR
    ENDIF
    PRINT i          ' odd numbers only
NEXT

' Counting in fractions: the counter is a DOUBLE
FOR x = 0 TO 1 STEP 0.25
    PRINT x
NEXT
```

The counter need not be declared: the loop creates it (a whole number, or a
`DOUBLE` if a bound or the step has a fraction), and it is then still there
after `NEXT`, holding the value that ended the loop — the first one past the
bound, or wherever `EXIT FOR` left it. `NEXT` may name the counter
(`NEXT i`) or not.

### FOR EACH

`FOR EACH` walks through a collection without an index.

```basic
' A list: each element in turn
FOR EACH name IN names
    PRINT name
NEXT

' ... with its position
FOR EACH i, name IN names
    PRINT i; ": "; name
NEXT

' A map: each key, or each key with its value
FOR EACH key IN ages
    PRINT key
NEXT
FOR EACH key, age IN ages
    PRINT key; " is "; age
NEXT

' A string: one character at a time
FOR EACH ch IN "hello"
    PRINT ch
NEXT

' A channel: every value sent, until the channel is closed
FOR EACH job IN jobs
    Process(job)
NEXT

' A number n: 0, 1, ... n-1
FOR EACH i IN 3
    PRINT i
NEXT
```

The loop variables are created by the loop and exist only inside it.
(A map is walked in no particular order; sort the keys first if the order
matters.)

**Iterators.** `FOR EACH` also walks a Go *iterator*: a function that hands
its values, one at a time, to a function it is given (Go's `iter.Seq` and
`iter.Seq2`; they need Go 1.23). One written in DBasic looks like this:

```basic
FUNCTION Countdown(top AS INTEGER) AS FUNCTION(FUNCTION(INTEGER) AS BOOLEAN)
    RETURN SUB(yield AS FUNCTION(INTEGER) AS BOOLEAN)
        DIM n AS INTEGER = top
        WHILE n > 0
            IF NOT yield(n) THEN RETURN    ' the loop said EXIT FOR
            n -= 1
        WEND
    END SUB
END FUNCTION

FOR EACH n IN Countdown(3)            ' 3 2 1
    PRINT n
NEXT
FOR EACH name IN maps.Keys(ages)      ' Go's own iterators
    PRINT name
NEXT
FOR EACH i, word IN slices.All(words) ' two values per pass
    PRINT i; word
NEXT
```

Go has to be told whether an iterator gives one value per pass or two, and
the compiler can only tell it what it can see: the type of a DBasic function,
a variable (or field, or result) declared `iter.Seq OF T` or
`iter.Seq2 OF (K, V)`, and the standard library's one-value iterator
functions called right there in the `FOR EACH` (`slices.Values`,
`slices.Chunk`, `maps.Keys`, `maps.Values`, `strings.Lines`,
`strings.SplitSeq`, `strings.FieldsSeq` and their `bytes` twins). For a
one-value iterator from any other Go function, put it in a variable first:

```basic
DIM items AS iter.Seq OF Item = inventory.All()
FOR EACH item IN items
```

### WHILE Loop

```basic
WHILE condition
    ' statements
WEND

' Exit early
WHILE TRUE
    IF done THEN
        EXIT WHILE
    ENDIF
WEND

' Skip to the next iteration. Take care that whatever moves the loop
' along happens BEFORE the CONTINUE, or the condition never changes.
WHILE i < 10
    i = i + 1
    IF skip(i) THEN
        CONTINUE WHILE
    ENDIF
    PRINT i
WEND
```

### DO Loop

```basic
' Infinite loop
DO
    ' statements
    IF done THEN EXIT DO
LOOP

' Pre-test WHILE
DO WHILE condition
    ' statements
LOOP

' Pre-test UNTIL
DO UNTIL condition
    ' statements
LOOP

' Post-test WHILE
DO
    ' statements
LOOP WHILE condition

' Post-test UNTIL
DO
    ' statements
LOOP UNTIL condition
```

### SELECT CASE

```basic
SELECT CASE expression
    CASE value1
        ' statements
    CASE value2, value3
        ' statements for multiple values
    CASE 10 TO 20
        ' a range, ends included
    CASE IS >= 100
        ' a comparison
    CASE 1, 3, 5 TO 9, IS > 50
        ' any mixture
    CASE ELSE
        ' default case
END SELECT
```

The first matching `CASE` runs and the rest are skipped. Ranges and `IS`
comparisons work on strings too (`CASE "a" TO "m"`).

`FALLTHROUGH`, as the last statement of a `CASE`, carries on into the
statements of the next `CASE` (or `CASE ELSE`) without testing it — Go's
`fallthrough`:

```basic
SELECT CASE level
    CASE 3
        PRINT "unlocks the vault"
        FALLTHROUGH
    CASE 2
        PRINT "unlocks the office"
        FALLTHROUGH
    CASE ELSE
        PRINT "unlocks the front door"
END SELECT
```

It is a contextual word: it means this only when it stands alone on its
line, and only there is it allowed.

### SELECT TYPE

`SELECT TYPE` branches on what is actually inside an `ANY` value (or behind
an interface). Inside each `CASE` the variable has that `CASE`'s type.

```basic
FUNCTION Describe(v AS ANY) AS STRING
    SELECT TYPE v
        CASE INTEGER
            RETURN "the number " & v + 1     ' v is an INTEGER here
        CASE STRING, BYTES
            RETURN "some text"
        CASE Shape
            RETURN "a shape of area " & v.Area()
        CASE NIL
            RETURN "nothing at all"
        CASE ELSE
            RETURN "something else"
    END SELECT
END FUNCTION
```

Write `SELECT TYPE n = expression` to give the narrowed value a name of its
own when the thing being tested is not a plain variable.

### EXIT and CONTINUE

Both act on the **innermost** enclosing loop. Naming the loop kind
(`FOR` / `WHILE` / `DO`) is optional and purely documentation — `CONTINUE`
on its own means exactly the same as `CONTINUE FOR` inside a FOR loop.

| Statement | Effect |
|-----------|--------|
| `EXIT FOR` / `EXIT WHILE` / `EXIT DO` | Leave the loop altogether |
| `CONTINUE` / `CONTINUE FOR` / `CONTINUE WHILE` / `CONTINUE DO` | Abandon the rest of this pass and start the next one |
| `EXIT SUB` / `EXIT FUNCTION` | Return from the routine |

```basic
FOR i = 1 TO 100
    IF i MOD 3 = 0 THEN
        CONTINUE FOR       ' skip multiples of three
    ENDIF
    IF i > 50 THEN
        EXIT FOR           ' and stop altogether past fifty
    ENDIF
    PRINT i
NEXT
```

Both work inside `SELECT CASE`:

```basic
FOR i = 1 TO 10
    SELECT CASE grade(i)
        CASE 0
            CONTINUE FOR
        CASE 9
            EXIT FOR
        CASE ELSE
            PRINT i
    END SELECT
NEXT
```

`CONTINUE` is only legal inside a loop. Writing it anywhere else — including
in a lambda that happens to sit inside a loop, since the lambda is its own
routine — is reported as an error:

```
semantic error at line 12: CONTINUE is only allowed inside a FOR, WHILE or DO loop
```

**One thing to watch in a post-test loop.** `DO ... LOOP WHILE` normally lets
its condition refer to a variable declared inside the loop body. A body
containing `CONTINUE` is compiled differently so that the test still runs
after a `CONTINUE`, and in that form the condition is evaluated outside the
body. Declare the variable before the `DO` if you need both:

```basic
DIM line AS STRING            ' declared outside, so LOOP WHILE can see it
DO
    line = nextLine()
    IF line = "" THEN
        CONTINUE DO
    ENDIF
    process(line)
LOOP WHILE line <> "EOF"
```

`CONTINUE` is a **contextual** keyword: it only has this meaning at the start
of a statement, standing alone or followed by `FOR`, `WHILE`, `DO` or a
label. A program that already uses `CONTINUE` as a variable or field name
keeps working.

**Naming the loop.** `EXIT` and `CONTINUE` act on the innermost loop. To
reach a loop further out, put a label on the line before that loop and name
it:

```basic
rows:
FOR r = 1 TO 10
    FOR c = 1 TO 10
        IF grid[r][c] = 0 THEN CONTINUE rows      ' on to the next r
        IF grid[r][c] < 0 THEN EXIT FOR rows      ' out of both loops
        total += grid[r][c]
    NEXT
NEXT
```

`EXIT FOR label`, `EXIT WHILE label`, `EXIT DO label`, `CONTINUE label` (or
`CONTINUE FOR label` …) are Go's labelled `break` and `continue`. The label
must be the one directly before a loop that the statement is inside (a line
number will do: `CONTINUE 100`); the loop kind written after `EXIT` is, as
ever, documentation.

### GOTO, GOSUB and line numbers

A label is a name followed by a colon. A line may instead begin with a line
number, which is a label too.

```basic
GOTO Finish

Finish:
    PRINT "done"

10 PRINT "Hello"
20 GOTO 10
```

Every line of a numbered program may carry its number, the lines that close
a block included (`130 NEXT`, `160 END IF`, `250 END SELECT`). A jump to
such a line lands at the end of the block's body, so `GOTO 130` inside the
loop is the classic way of saying "next pass".

`GOSUB label` runs the subroutine that starts at the label and comes back at
its `RETURN`. The subroutine shares the variables of the routine it is in.

```basic
FOR i = 1 TO 3
    n = i
    GOSUB ShowSquare
NEXT
END

ShowSquare:
    PRINT n; " squared is "; n * n
    RETURN
```

`ON n GOTO a, b, c` jumps to the first, second or third label according to
`n` (and carries straight on if `n` matches none); `ON n GOSUB a, b, c` calls
one the same way.

`END` (also `STOP` or `SYSTEM`) on its own stops the program.

Some rules, which come from the Go underneath:

- A `GOSUB` subroutine — its label through to its `RETURN` — must sit at the
  outer level of its routine, not inside an `IF` or a loop. (Calling it
  *from* inside one is fine.)
- `GOTO` may leave a block but may not jump into the middle of one.
- Labels belong to the routine they are written in.

For new code a `SUB` is nearly always the better subroutine: it has a name,
it takes arguments, and it can be called from anywhere.

### WITH

`WITH expr ... END WITH` introduces a block where `.field` is shorthand for `expr.field`. Useful for property-heavy types. The receiver expression is re-evaluated per `.field` access (so it should normally be a simple lvalue). Nested WITHs are supported.

```basic
DIM p AS Point
WITH p
    .X = 3.0
    .Y = 4.0
    .Label = "origin"
END WITH

' Nested
WITH config.window
    .Title = "Hello"
    WITH .Position
        .X = 100
        .Y = 50
    END WITH
END WITH
```

---

## Functions and Subroutines

### Subroutines (No Return Value)

```basic
SUB SayHello()
    PRINT "Hello!"
END SUB

SUB Greet(name AS STRING)
    PRINT "Hello, " & name & "!"
END SUB

' Calling
SayHello()
Greet("World")
```

### Functions (With Return Value)

```basic
FUNCTION Add(a AS INTEGER, b AS INTEGER) AS INTEGER
    RETURN a + b
END FUNCTION

FUNCTION GetMessage() AS STRING
    RETURN "Hello"
END FUNCTION

' Calling
DIM sum AS INTEGER = Add(5, 3)
DIM msg AS STRING = GetMessage()
```

### Multiple Return Values

```basic
FUNCTION Divide(a AS INTEGER, b AS INTEGER) AS (INTEGER, INTEGER)
    DIM quotient AS INTEGER = a \ b
    DIM remainder AS INTEGER = a MOD b
    RETURN quotient, remainder
END FUNCTION

' Calling
DIM q AS INTEGER
DIM r AS INTEGER
q, r = Divide(17, 5)
```

Several values can be assigned at once from several expressions, too, which
is the easy way to exchange two variables (`SWAP a, b` says the same):

```basic
a, b = b, a
x, y, z = 1, 2, 3
```

### Parameter Passing

```basic
' By value (default) - changes don't affect original
SUB ModifyValue(x AS INTEGER)
    x = x + 1  ' Only modifies local copy
END SUB

' By reference - changes affect original. BYREF goes before the name or
' after the type, as you prefer.
SUB ModifyRef(x AS INTEGER BYREF)
    x = x + 1  ' Modifies original variable
END SUB

SUB Swap2(BYREF a AS STRING, BYREF b AS STRING)
    SWAP a, b
END SUB

DIM num AS INTEGER = 10
ModifyValue(num)  ' num is still 10
ModifyRef(num)    ' num is now 11
```

A `SUB` may also be called the classic way, with its arguments after the
name and no brackets: `ModifyRef num`, `Greet "World", 3`.

**Any number of arguments.** Put `...` before the type of the last
parameter and it takes however many are given, arriving as a list:

```basic
FUNCTION Total(nums AS ...INTEGER) AS INTEGER
    DIM sum AS INTEGER
    FOR EACH n IN nums
        sum += n
    NEXT
    RETURN sum
END FUNCTION

PRINT Total(1, 2, 3)        ' 6
PRINT Total(scores...)      ' spread a list out into the arguments
```

**Type suffixes** can stand in for `AS`: `FUNCTION Initial$(name$)` takes a
`STRING` and returns one.

### Returning a Value

`RETURN value` hands the value back at once. The classic way also works:
assign to the function's own name, and that is the result when the function
ends (or reaches `EXIT FUNCTION`).

```basic
FUNCTION Largest(a AS INTEGER, b AS INTEGER) AS INTEGER
    Largest = a
    IF b > a THEN Largest = b
END FUNCTION
```

A function that reaches its end without returning anything gives back zero
(or `""`, `FALSE`, `NIL`, according to its type).

### Early Exit

```basic
SUB Process()
    IF error THEN
        EXIT SUB
    ENDIF
    ' Continue processing
END SUB

FUNCTION Calculate() AS INTEGER
    IF invalid THEN
        EXIT FUNCTION  ' Returns the result so far (zero if not set)
    ENDIF
    RETURN result
END FUNCTION
```

### DEF FN

The classic one-line function. Parameters and result are `DOUBLE` unless a
type suffix (or `AS type`) says otherwise.

```basic
DEF FNarea(w, h) = w * h
DEF FNshout$(s$) = UCASE$(s$) + "!"

PRINT FNarea(3, 4); " "; FNshout$("hello")
```

### Function Types

A function is a value. Its type is written like its heading, without the
names:

```basic
TYPE Button
    Label AS STRING
    OnClick AS SUB(STRING)                      ' a routine taking a STRING
END TYPE

FUNCTION Apply(f AS FUNCTION(INTEGER) AS INTEGER, x AS INTEGER) AS INTEGER
    RETURN f(x)
END FUNCTION

FUNCTION MakeAdder(n AS INTEGER) AS FUNCTION(INTEGER) AS INTEGER
    RETURN FUNCTION(x AS INTEGER) AS INTEGER
        RETURN x + n
    END FUNCTION
END FUNCTION

DIM add5 AS FUNCTION(INTEGER) AS INTEGER = MakeAdder(5)
PRINT Apply(add5, 10)      ' 15
```

### Generic Routines

A routine can be written once for many types. Its type parameters go in a
first pair of brackets after `OF`, each with an optional constraint saying
what the type must be able to do:

```basic
IMPORT "cmp"

FUNCTION Largest(OF T AS cmp.Ordered)(items AS ...T) AS T
    DIM best AS T = items[0]
    FOR EACH item IN items
        IF item > best THEN best = item
    NEXT
    RETURN best
END FUNCTION

PRINT Largest(3, 9, 4)          ' 9
PRINT Largest("pear", "apple")  ' pear
```

With no constraint (`OF T`) the type may be anything; `AS COMPARABLE` allows
`=` and `<>`; a Go constraint such as `cmp.Ordered` allows `<` and `>`.

A constraint may also be a **type set** — a list of the types allowed,
joined by `OR` (Go writes `|`). A `~` in front of a type means "this type or
any type made from it" (`TYPE Meters AS DOUBLE` is made from `DOUBLE`):

```basic
FUNCTION Twice(OF T AS ~INTEGER OR ~DOUBLE)(x AS T) AS T
    RETURN x + x
END FUNCTION
```

A type set that is used more than once is better given a name, as an
[INTERFACE](#interface).

### Anonymous Functions (Lambdas)

A `FUNCTION(...) AS T ... END FUNCTION` or `SUB(...) ... END SUB`
expression evaluates to a function value. Use this when a Go API
expects a callback. The body can read variables from the enclosing
scope (closure capture).

```basic
IMPORT "sort" AS sort

SUB Main()
    DIM nums AS []INTEGER = []INTEGER{3, 1, 4, 1, 5, 9, 2, 6}

    ' Pass an inline comparator to sort.Slice. The lambda captures
    ' `nums` from the surrounding scope.
    sort.Slice(nums, FUNCTION(i AS INTEGER, j AS INTEGER) AS BOOLEAN
        RETURN nums[i] < nums[j]
    END FUNCTION)

    PRINT nums
END SUB
```

Use `SUB(...)` instead of `FUNCTION(...)` when the callback returns
nothing — for example, an `http.HandleFunc` handler:

```basic
IMPORT "net/http" AS http
IMPORT "fmt" AS fmt

SUB Main()
    http.HandleFunc("/hello",
        SUB(w AS http.ResponseWriter, r AS POINTER TO http.Request)
            fmt.Fprintln(w, "hello from a DBasic lambda")
        END SUB)
    http.ListenAndServe(":8080", NIL)
END SUB
```

Anonymous `FUNCTION` literals require an explicit return type after the
parameter list (same syntax as named functions). Anonymous `SUB`
literals omit the return-type clause.

### Variadic Spread (`xs...`)

Follow a slice argument with `...` to spread its elements into a variadic
parameter — the same as Go's `f(xs...)`. It may only appear on the final
argument of a call, and the spread value must be a slice whose element type
matches the variadic parameter.

```basic
IMPORT "fmt"

SUB Main()
    DIM parts AS []ANY
    parts = APPEND(parts, "score")
    parts = APPEND(parts, 42)

    fmt.Println(parts...)             ' -> fmt.Println(parts...)
    fmt.Println("result:", parts...)  ' prefix args are fine before the spread
END SUB
```

This is what lets you build an argument list at runtime (conditionally
`APPEND`-ing options, say) and then hand the whole slice to a variadic Go
function.

### DECLARE (Forward References)

`DECLARE SUB Name(params)` and `DECLARE FUNCTION Name(params) AS T` are accepted as no-ops. DBasic auto-resolves forward references, so the syntax is supported only for QB compatibility.

```basic
DECLARE SUB Hello(name AS STRING)
DECLARE FUNCTION Twice(x AS INTEGER) AS INTEGER

SUB Main()
    Hello("Rick")
    PRINT Twice(7)
END SUB
```

### CALL

`CALL` is an optional prefix on a sub call. The compiler strips it and parses the rest as an ordinary call expression.

```basic
CALL Hello("Rick")    ' equivalent to: Hello("Rick")
```

---

## User-Defined Types

### Basic Type Definition

```basic
TYPE Person
    Name AS STRING
    Age AS INTEGER
    Email AS STRING
END TYPE

' Creating instance
DIM p AS Person
p.Name = "John"
p.Age = 30

' Struct literal
DIM p2 AS Person = Person{Name: "Jane", Age: 25}
```

Each field is `name AS type`. Several names may share a type
(`X, Y AS DOUBLE`), and a `DIM` in front of a field is allowed but not
needed.

A field may carry a Go struct tag, in backticks after its type — this is how
you control the names `encoding/json` and similar packages use:

```basic
TYPE Account
    Owner AS STRING `json:"owner"`
    Balance AS DOUBLE `json:"balance,omitempty"`
    secret AS STRING `json:"-"`
END TYPE
```

### Methods

```basic
TYPE Rectangle
    DIM Width AS DOUBLE
    DIM Height AS DOUBLE
END TYPE

' Method definition
FUNCTION (r AS Rectangle) Area() AS DOUBLE
    RETURN r.Width * r.Height
END FUNCTION

SUB (r AS Rectangle) Print()
    PRINT "Width: " & Str(r.Width) & ", Height: " & Str(r.Height)
END SUB

' Using methods
DIM rect AS Rectangle
rect.Width = 10
rect.Height = 5
PRINT rect.Area()  ' Outputs: 50
rect.Print()
```

**Any name will do.** After the receiver a method can only be a name, so it
may be called anything a Go interface might ask for — `Next`, `Select`,
`Type`, `End`, `Print` — reserved word or not, and is called the usual way
(`rows.Next()`).

**A method as a value.** `rect.Area` with no brackets is the method bound
to that `rect`: `DIM f = rect.Area`, then `f()`. Named through the type
instead — `Rectangle.Area` — it is the method as an ordinary function whose
first argument is the receiver (Go's *method expression*):

```basic
DIM area = Rectangle.Area      ' FUNCTION(Rectangle) AS DOUBLE
PRINT area(rect)

DIM grow = Rectangle.Scale     ' Scale has a POINTER TO Rectangle receiver,
grow(@rect, 2)                 ' so the function takes a pointer
```

### Implementing Go Interfaces

```basic
IMPORT "github.com/charmbracelet/bubbletea" AS tea

TYPE MyModel IMPLEMENTS tea.Model
    DIM Count AS INTEGER
END TYPE

FUNCTION (m AS MyModel) Init() AS tea.Cmd
    RETURN NIL
END FUNCTION

FUNCTION (m AS MyModel) Update(msg AS tea.Msg) AS (tea.Model, tea.Cmd)
    RETURN m, NIL
END FUNCTION

FUNCTION (m AS MyModel) View() AS STRING
    RETURN "Count: " & Str(m.Count)
END FUNCTION
```

### A New Type from an Existing One

`TYPE Name AS type`, on one line, makes a new type out of an existing one.
It behaves like the type it is made from, but it is a type in its own right
and can have methods.

```basic
TYPE Celsius AS DOUBLE
TYPE Names AS []STRING

FUNCTION (c AS Celsius) Fahrenheit() AS DOUBLE
    RETURN c * 9 / 5 + 32
END FUNCTION

FUNCTION (n AS Names) Longest() AS STRING
    DIM best AS STRING
    FOR EACH name IN n
        IF Len(name) > Len(best) THEN best = name
    NEXT
    RETURN best
END FUNCTION

DIM temp AS Celsius = 21.5
PRINT temp.Fahrenheit()
DIM crew AS Names = Names{"Ann", "Roberto", "Li"}
PRINT crew.Longest()
PRINT Celsius(100).Fahrenheit()      ' the type's name converts to it
```

This is how to give a list the methods a Go package asks for — the three
methods of `sort.Interface`, say.

**Another name for the same type.** `TYPE T AS U` makes a *new* type. With
`=` in place of `AS` it makes an *alias*: a second name for the very same
type, with the same methods and no conversion between the two.

```basic
TYPE Float = DOUBLE            ' a Float IS a DOUBLE
TYPE Handler = FUNCTION(STRING) AS ERROR
TYPE Temp = Celsius            ' has Celsius's methods

DIM x AS Float = 2.5
DIM y AS DOUBLE = x            ' nothing to convert
```

### Generic Types

A type can be written once for many kinds of content. Its type parameters
go in brackets after `OF`; a method names them again on its receiver.

```basic
TYPE Stack(OF T)
    items AS []T
END TYPE

SUB (s AS POINTER TO Stack OF T) Push(item AS T)
    APPEND(s.items, item)
END SUB

FUNCTION (s AS POINTER TO Stack OF T) Pop() AS T
    DIM top AS T = s.items[Len(s.items) - 1]
    s.items = s.items[:Len(s.items) - 1]
    RETURN top
END FUNCTION

DIM numbers AS Stack OF INTEGER
numbers.Push(1)
numbers.Push(2)
PRINT numbers.Pop()                 ' 2

DIM pair AS Pair OF (STRING, INTEGER)   ' two type arguments go in brackets
```

A literal of a generic type has the type arguments before the braces:

```basic
DIM p = Pair OF (STRING, INTEGER){Key: "answer", Value: 42}
DIM s = Stack OF STRING{items: []STRING{"a", "b"}}
DIM node = @Tree OF INTEGER{Val: 1}
```

A type parameter may have a constraint, as in a generic routine:
`TYPE Pair(OF K AS COMPARABLE, V)`.

### Embedding Types

`EMBED` puts one type inside another so that its fields and methods can be
used directly. It works with the program's own types and with Go's.

```basic
TYPE Base
    ID AS INTEGER
END TYPE

SUB (b AS POINTER TO Base) SetID(n AS INTEGER)
    b.ID = n
END SUB

TYPE Customer
    EMBED Base
    Name AS STRING
END TYPE

DIM c AS Customer
c.SetID(7)        ' Base's method
PRINT c.ID        ' Base's field

TYPE MyWidget
    EMBED externalpackage.Widget
    CustomField AS STRING
END TYPE
```

`EMBED POINTER TO T` embeds a pointer instead of a copy, so several values
can share one `T`. In a literal an embedded type is named by its type:

```basic
TYPE Car
    EMBED POINTER TO Engine
    Name AS STRING
END TYPE

DIM engine AS POINTER TO Engine = @Engine{Power: 100}
DIM a AS Car = Car{Engine: engine, Name: "a"}
DIM b AS Car = Car{Engine: engine, Name: "b"}
a.Tune(50)                     ' Engine's method...
PRINT b.Power                  ' ...and b sees it: 150
```

### Structs With No Name

A struct that is used in one place need not be declared with a `TYPE`
block. Its type is written `TYPE{...}`, each field as `name AS type`, and
can be used wherever a type can — and, followed by a second pair of braces,
as a literal:

```basic
DIM pt AS TYPE{X AS INTEGER, Y AS INTEGER}
pt.X = 3

DIM origin = TYPE{X AS INTEGER, Y AS INTEGER}{0, 0}
DIM opts = TYPE{Name AS STRING, Verbose AS BOOLEAN}{Name: "run", Verbose: TRUE}

DIM cases = []TYPE{In AS INTEGER, Want AS STRING}{
    TYPE{In AS INTEGER, Want AS STRING}{1, "one"},
    TYPE{In AS INTEGER, Want AS STRING}{2, "two"},
}
```

Two such types with the same fields in the same order are the same type,
and a value converts to a named `TYPE` of that shape (`Point(pt)`). A field
may carry a tag in backticks, as in a `TYPE` block.

### INTERFACE

An interface names a set of methods. Any type that has those methods can be
used where the interface is asked for — there is nothing to declare on the
type itself.

```basic
INTERFACE Shape
    FUNCTION Area() AS DOUBLE
    FUNCTION Name() AS STRING
END INTERFACE

TYPE Circle
    R AS DOUBLE
END TYPE

FUNCTION (c AS Circle) Area() AS DOUBLE
    RETURN 3.14159 * c.R * c.R
END FUNCTION

FUNCTION (c AS Circle) Name() AS STRING
    RETURN "circle"
END FUNCTION

SUB Describe(s AS Shape)
    PRINT s.Name(); " with area "; s.Area()
END SUB

DIM c AS Circle
c.R = 2
Describe(c)
```

An interface may `EMBED` another (`EMBED io.Reader`) to include its methods.
Interfaces declared here and Go's own (`io.Writer`, `fmt.Stringer`,
`error`) are the same kind of thing and mix freely.

A method of an interface, like any method, may have a reserved word for its
name (`FUNCTION Next() AS BOOLEAN`).

**Type sets.** A line of an INTERFACE that lists types rather than a method
makes it a *constraint* for generic routines — the set of types a type
parameter may be. `OR` separates the alternatives; `~T` takes in every type
made from `T`:

```basic
INTERFACE Number
    ~INTEGER OR ~INT64 OR ~DOUBLE
END INTERFACE

FUNCTION SumOf(OF T AS Number)(xs AS ...T) AS T
    DIM total AS T
    FOR EACH x IN xs
        total += x
    NEXT
    RETURN total
END FUNCTION

PRINT SumOf(1, 2, 3); SumOf(1.5, 2.25)
```

Such an interface can only be used as a constraint, not as the type of a
variable. It may list methods as well, which the type must then have too.

### ENUM

A run of whole-number constants. Each member is one more than the one
before, starting from 0, unless given a value.

```basic
ENUM Color
    Red          ' 0
    Green        ' 1
    Blue = 10    ' 10
    Violet       ' 11
END ENUM

DIM c AS Color = Green
IF c = Green THEN PRINT "go"
```

The enum's name is another name for `INTEGER`, so members work anywhere a
whole number does.

---

## Arrays and Slices

### Dynamic Arrays (Slices)

```basic
' Declaration
DIM numbers AS []INTEGER

' Literal initialization
DIM primes AS []INTEGER = []INTEGER{2, 3, 5, 7, 11}

' Append (expression form: returns the new slice)
numbers = APPEND(numbers, 1)
numbers = APPEND(numbers, 2, 3, 4)

' Append (statement form: mutates in place)
APPEND(numbers, 5)
APPEND(numbers, 6, 7)

' Access elements (0-indexed)
DIM first AS INTEGER = numbers[0]
numbers[1] = 100

' Length
DIM length AS INTEGER = Len(numbers)

' Iteration
FOR i = 0 TO Len(numbers) - 1
    PRINT numbers[i]
NEXT
```

### Array Slicing

```basic
DIM arr AS []INTEGER = []INTEGER{1, 2, 3, 4, 5}

DIM sub1 AS []INTEGER = arr[1:3]   ' Elements 1, 2 (indices 1 to 2)
DIM sub2 AS []INTEGER = arr[:3]    ' Elements 0, 1, 2
DIM sub3 AS []INTEGER = arr[2:]    ' Elements from index 2 to end
DIM copy AS []INTEGER = arr[:]     ' Full copy
```

A third number limits how far the result can grow before it must move
somewhere of its own — Go's *full slice expression*. `arr[1:3:3]` has two
elements and room for no more, so an `APPEND` to it cannot overwrite
`arr[3]`:

```basic
DIM head AS []INTEGER = arr[0:2:2]
head = APPEND(head, 99)            ' arr is untouched
```

### Arrays with DIM

`DIM name(n)` makes an array whose subscripts run from 0 to n — the classic
rule, so both the count-from-zero and the count-from-one habit work.

```basic
DIM scores(10) AS INTEGER      ' scores(0) ... scores(10)
DIM names(3) AS STRING

FOR i = 1 TO 10
    scores(i) = i * i          ' round brackets or square: scores[i]
NEXT

PRINT UBound(scores)           ' 10 -- the highest subscript
PRINT LBound(scores)           ' 0  -- the lowest
```

Several bounds make a grid (or a cube, and so on):

```basic
DIM board(7, 7) AS INTEGER
board(3, 4) = 1                ' also board[3][4] or board[3, 4]
```

`REDIM` gives an array new bounds; `REDIM PRESERVE` keeps what was in it.
The element type may be left off.

```basic
REDIM scores(20)               ' a fresh array, all zero
REDIM PRESERVE names(5)        ' longer, contents kept
```

`ERASE scores` sets every element back to zero (or `""`).

An array made this way is an ordinary list underneath: `Len`, `APPEND`,
`FOR EACH` and slicing all work on it, and it can be passed to anything
that takes a `[]INTEGER`. (`Len(scores)` above is 11.)

With `OPTION BASE 1`, `DIM a(10)` has subscripts 1 to 10 and every index
anywhere in the program counts from 1.

An array can also be given its bounds outright, whatever the OPTION BASE:

```basic
DIM month(1 TO 12) AS STRING       ' subscripts 1 to 12
DIM offset(-5 TO 5) AS DOUBLE      ' eleven elements around zero
DIM grid(1 TO 3, 0 TO 4) AS INTEGER
PRINT LBOUND(month); UBOUND(month)         ' 1 and 12
PRINT LBOUND(grid, 2); UBOUND(grid, 2)     ' 0 and 4: the second subscript
REDIM month(1 TO 24)
```

The lower bound is a number or a CONST; the upper one may be anything. See
[Classic Declarations](#classic-declarations) for the rules.

### Fixed-Size Go Arrays

`[N]T` is Go's fixed-size array type, for the Go APIs that need one. It has
exactly N elements, numbered from 0.

```basic
DIM hash AS [32]BYTE
DIM primes AS [4]INTEGER = [4]INTEGER{2, 3, 5, 7}
DIM days = [...]STRING{"Sat", "Sun"}       ' ... counts the elements for you
DIM sparse = [5]INTEGER{1: 10, 3: 30}      ' by index; the rest are zero
```

An array is a value: assigning it copies every element, and two arrays of
the same type compare with `=`.

### Converting Between Text and Lists

```basic
DIM raw AS BYTES = []BYTE("héllo")      ' the bytes of the text (6 of them)
DIM chars AS []RUNE = []RUNE("héllo")   ' its characters (5 of them)
DIM back AS STRING = STRING(raw)
```

---

## Maps

A `MAP OF K TO V` is a lookup table from keys of type `K` to values of
type `V`. It corresponds directly to Go's `map[K]V`.

### Declaration and Use

```basic
' Declare an empty map (initialized automatically — no need for MAKE)
DIM phoneBook AS MAP OF STRING TO STRING

' Write
phoneBook["Alice"] = "555-0100"
phoneBook["Bob"]   = "555-0102"

' Read
PRINT phoneBook["Alice"]

' Read, and find out whether the key was there at all
DIM number AS STRING, found AS BOOLEAN
number, found = phoneBook["Carol"]
IF NOT found THEN PRINT "no entry for Carol"

' Remove
DELETE(phoneBook, "Bob")

' Number of entries
PRINT Len(phoneBook)

' Every entry
FOR EACH who, number IN phoneBook
    PRINT who; ": "; number
NEXT

' Remove every entry
CLEAR(phoneBook)
```

A map can be written out in full — its type, then `key: value` pairs in
braces. Keys and values may be any expressions, and a long one may run
over several lines:

```basic
DIM stock AS MAP OF STRING TO INTEGER = MAP OF STRING TO INTEGER{"apples": 3, "pears": 5}

DIM capitals = MAP OF STRING TO STRING{
    "France": "Paris",
    "Japan": "Tokyo",
}

TYPE Ages AS MAP OF STRING TO INTEGER
DIM ages AS Ages = Ages{"ann": 30, "bob": 41}      ' a named map type

DIM q AS url.Values = url.Values{"q": []STRING{"basic"}}    ' one of Go's
```

### Map of Structs

```basic
TYPE Contact
    DIM Email AS STRING
    DIM Phone AS STRING
END TYPE

DIM contacts AS MAP OF STRING TO Contact
contacts["Alice"] = Contact{Email: "alice@example.com", Phone: "555-0100"}
PRINT contacts["Alice"].Email
```

A map declared with `DIM m AS MAP OF K TO V` is initialized to an empty
(but writable) map automatically — you do not need a separate `MAKE`
call before assigning to it.

---

## Deferred Calls

`DEFER FuncName(args)` schedules a function call to run when the
enclosing `SUB` or `FUNCTION` returns — by any path: explicit `RETURN`,
falling off the end, or panic. Multiple deferred calls run in
last-in-first-out (LIFO) order.

This corresponds directly to Go's `defer` statement and is the
canonical way to clean up resources without forgetting cleanup at every
return path.

```basic
SUB ProcessFile(path AS STRING)
    DIM f AS POINTER TO os.File
    DIM err AS ERROR
    f, err = os.Open(path)
    IF err <> NIL THEN RETURN
    DEFER f.Close()                ' guaranteed to run on every return

    ' ... read from f ...
END SUB
```

`DEFER` requires a function call as its operand (not a statement).
Wrap inline cleanup logic in a small helper if needed:

```basic
SUB Cleanup(label AS STRING)
    PRINT "cleaning up:"; label
END SUB

SUB Demo()
    DEFER Cleanup("C")            ' runs THIRD
    DEFER Cleanup("B")            ' runs SECOND
    DEFER Cleanup("A")            ' runs FIRST (LIFO)
    PRINT "doing real work..."
END SUB
```

---

## Pointers

### Creating Pointers

```basic
DIM x AS INTEGER = 42
DIM ptr AS POINTER TO INTEGER = @x  ' Get address

' Or use New() for heap allocation
DIM heapPtr AS POINTER TO INTEGER = New(INTEGER)
```

### Dereferencing

```basic
DIM x AS INTEGER = 42
DIM ptr AS POINTER TO INTEGER = @x

' Read value
DIM value AS INTEGER = ^ptr  ' value = 42

' Write value
^ptr = 100  ' x is now 100

' Or use parentheses for clarity
(^ptr) = 100
```

### Pointer to Struct

```basic
TYPE Data
    DIM Value AS INTEGER
END TYPE

DIM d AS Data
DIM ptr AS POINTER TO Data = @d

' Access fields through pointer
(^ptr).Value = 42
```

### Converting to a Pointer Type

`(POINTER TO T)(value)` converts to a pointer type — Go's `(*T)(p)`. Its
one common use is turning an `unsafe.Pointer` back into a pointer:

```basic
DIM f AS FLOAT32 = 1.5
DIM bits AS POINTER TO UINT32 = (POINTER TO UINT32)(unsafe.Pointer(@f))
PRINT Hex(^bits)               ' 3FC00000
```

---

## Error Handling

DBasic does **not** have `TRY`/`CATCH`/`FINALLY` and does not throw
exceptions. Errors are values of type `ERROR` (Go's `error` interface),
returned alongside other values from a function. The two acceptable
patterns are the canonical Go-style explicit check, and the `ONERR`
sugar that auto-emits the same boilerplate.

Programs written for classic BASIC have a third thing to lean on: the
run-time errors of the classic statements, trapped with `ON ERROR GOTO` and
left with `RESUME` — see [Run-time Errors](#run-time-errors-on-error-goto-and-resume).
It is there so that those programs run, not as a way to write new ones.

### The Error Type

```basic
DIM err AS ERROR

' Check for error
IF err <> NIL THEN
    PRINT "Error occurred"
ENDIF
```

### Creating Errors

```basic
' Simple error
DIM err AS ERROR = NewError("Something went wrong")

' Formatted error
DIM err AS ERROR = Errorf("Failed to open file: %s", filename)
```

**An error type of your own.** Any type with an `Error() AS STRING` method
is an `ERROR`: a value of it can be returned from a `FUNCTION ... AS
ERROR`, assigned to an `ERROR` variable, and picked out again with
`errors.As`.

```basic
TYPE NotFound
    Name AS STRING
END TYPE

FUNCTION (e AS POINTER TO NotFound) Error() AS STRING
    RETURN e.Name & " was not found"
END FUNCTION

FUNCTION Lookup(name AS STRING) AS ERROR
    RETURN @NotFound{Name: name}
END FUNCTION
```

### Functions Returning Errors

```basic
FUNCTION ReadData(path AS STRING) AS (STRING, ERROR)
    IF NOT FileExists(path) THEN
        RETURN "", NewError("File not found")
    ENDIF
    DIM content AS STRING = ReadFile(path)
    RETURN content, NIL
END FUNCTION

' Calling — canonical Go-idiomatic pattern.
DIM data AS STRING
DIM err AS ERROR
data, err = ReadData("config.txt")
IF err <> NIL THEN
    PRINT "Error: " & fmt.Sprintf("%v", err)
ENDIF
```

### ONERR — automatic err-checks

`ONERR` is a per-function compile-time directive that asks the compiler
to emit `if err != nil { ... }` after each multi-return assignment whose
final value is of type `ERROR`. There is no runtime mechanism — no
`defer`/`recover`, no exceptions, no hidden control flow. The generated
Go is exactly what a Go programmer would have written by hand.

Three forms:

| Form | Effect after each error-returning call |
|---|---|
| `ONERR GOTO Label`    | `if err != nil { goto Label }` |
| `ONERR GOFUNC Func`   | `if err != nil { Func(err); return }` |
| `ONERR GOTO 0`        | clear handler — back to manual checks |

`ONERR` is **lexical** and **per-function**. It does not cross
sub/function/method boundaries. Setting `ONERR` updates a per-function
slot in the codegen; `ONERR GOTO 0` clears it. Each new function starts
with no handler.

#### `ONERR GOTO`

```basic
IMPORT "os"

SUB Demo()
    ONERR GOTO Bad
    DIM data AS BYTES
    DIM err AS ERROR
    data, err = os.ReadFile("config.toml")     ' auto: if err != nil { goto Bad }

    DIM more AS STRING = "after the read"      ' DIMs after the protected
    DIM count AS INTEGER = 7                   ' call are fine — codegen
    PRINT more, count, " | bytes=", LEN(data)  ' hoists them to the top.
    RETURN
Bad:
    PRINT "read failed: ", err.Error()
END SUB
```

When a function contains `ONERR GOTO`, the compiler **automatically
hoists every non-`STATIC` `DIM`** in the function body to the function
top (with zero-value declarations) and rewrites the in-body `DIM`s as
plain assignments. This sidesteps Go's "goto cannot jump over a
declaration" rule transparently — you can write `DIM`s anywhere in the
body.

#### `ONERR GOFUNC`

```basic
SUB ReportErr(e AS ERROR)
    PRINT "[handler] failed: ", e.Error()
END SUB

SUB Demo()
    ONERR GOFUNC ReportErr
    DIM data AS BYTES
    DIM err AS ERROR
    data, err = os.ReadFile("nonexistent.txt") ' auto: if err != nil { ReportErr(err); return }
    PRINT "read ", LEN(data), " bytes"         ' only reached on success
END SUB
```

`ONERR GOFUNC` emits a bare `return` after the handler call — fine in
SUBs and in FUNCTIONs whose signature accepts a bare return. For
FUNCTIONs that must return concrete values, prefer `ONERR GOTO`.

#### `ONERR GOTO 0` — clear

```basic
SUB Demo()
    ONERR GOTO Bad
    DIM data AS BYTES
    DIM err AS ERROR
    data, err = os.ReadFile("a.txt")           ' guarded
    ONERR GOTO 0
    data, err = os.ReadFile("b.txt")           ' NOT auto-checked
    IF err <> NIL THEN
        PRINT "manual check caught: ", err.Error()
    END IF
    RETURN
Bad:
    PRINT "guarded read failed: ", err.Error()
END SUB
```

#### How ONERR detects "this is an error return"

The analyzer marks a multi-assignment as ONERR-eligible when its final
target resolves to type `ERROR`. For DBasic-defined functions this is
read directly from the function signature; for external Go calls
(`os.ReadFile`, etc.), the marker is set when the last target was
pre-declared with `DIM err AS ERROR` (or any `ERROR`-typed name). The
canonical pattern of pre-DIMing the err variable is therefore both
correct *and* what unlocks ONERR:

```basic
DIM data AS BYTES
DIM err AS ERROR
data, err = os.ReadFile("x")
```

A full demo lives at `examples/onerr.dbas`.

### Run-time errors: ON ERROR GOTO and RESUME

Classic BASIC has run-time errors with numbers — 11 for a division by zero,
53 for a file that is not there — and a way to catch them:

```basic
10 ON ERROR GOTO Handler
20 OPEN "settings.txt" FOR INPUT AS #1      ' error 53 if it is missing
30 PRINT "carried on at the statement after"
40 PRINT 10 \ zero                           ' error 11
50 END

Handler:
    PRINT "error"; ERR; "at line"; ERL
    RESUME NEXT
```

| Statement | Effect |
|-----------|--------|
| `ON ERROR GOTO label` | From here on, a run-time error runs the handler at that label |
| `ON ERROR GOTO 0` | Switch trapping off: an error stops the program again |
| `ON ERROR RESUME NEXT` | From here on, carry on after any statement that fails (`ERR` says what went wrong) |
| `RESUME` | End the handler and run the statement that failed again |
| `RESUME NEXT` | End the handler and carry on with the statement after it |
| `RESUME label` | End the handler and carry on from a label or line number |
| `ERR` | The number of the error being handled (0 once a `RESUME` has ended it) |
| `ERL` | The last numbered line the program passed before the error (0 if the routine has no line numbers) |
| `ERROR n` | Raise error n yourself |

What is trapped:

- every error the classic statements raise: `OPEN` (53 File not found, 70
  Permission denied, 55 File already open), `READ` with no DATA left (4),
  `KILL`, `NAME`, `CHDIR`, `GET` and `PUT`, `MID$ =`, `ERROR n`, and the rest;
- a whole-number division by zero (11) and a subscript out of range (9);
- an `ERROR` value handed back by a call — the same calls `ONERR` checks.
  A missing file is 53 and a refusal 70; anything else is 51;
- any of these inside a SUB or FUNCTION the statement calls, if that
  routine has no handler of its own. `RESUME NEXT` then carries on after the
  call.

The handler runs where the statement stands, so `RESUME NEXT` works inside
a loop or an IF block: the loop goes on round.

The limits, which come from how this is built — each *statement* of a
routine that uses `ON ERROR GOTO` is run under guard, and the handler is
lifted out of the routine as a GOSUB subroutine is:

- Only whole statements are guarded: assignments, `PRINT`, `INPUT`, calls,
  the file statements, `RETURN value` and the like. An error in the
  *condition* of an `IF`, `WHILE` or `DO`, in the bounds of a `FOR` or in
  the value of a `SELECT CASE` stops the program as if there were no
  handler. Work the value out in a statement of its own first. The same
  goes for a statement that creates a variable from its value (`LET x = …`
  for a new `x`, `DIM x = …`): declare the variable with its type first.
- A fractional division by zero is not an error: the result is infinity, as
  in Go. Nor is overflow: whole numbers wrap round.
- The handler's label must be at the outer level of its routine, not inside
  an IF or a loop. The handler runs from its label to the first `RESUME` at
  that level (or, with none, to the end of the routine or the next handler
  or GOSUB subroutine). A handler that ends without a `RESUME` ends the
  routine.
- A handler is entered by an error, or from its top (by falling into it or
  a `GOTO` to its label, when it runs as ordinary code — a `RESUME` reached
  that way is error 20). A `GOTO` to a label *inside* a handler from outside
  it does not work. A `GOTO` out of a handler ends it, as `RESUME label` does.
- `RESUME label` cannot leave a GOSUB subroutine.
- An error inside a handler is not trapped by that handler.
- A panic that is not a BASIC error — one raised with `PANIC(...)` or by Go
  code — is not trapped. There is still no TRY/CATCH.
- `ERR` and `ERL` belong to the program, not to each goroutine.

`ONERR GOTO` (above) is unchanged and involves none of this: it is a test and
a jump after a call, written out for you. A routine becomes one that traps
only by spelling it `ON ERROR GOTO` (or `ON ERROR RESUME NEXT`), or by using
`RESUME`; in such a routine `ONERR GOTO label` is treated the same way.

---

## Concurrency

### Goroutines with SPAWN

```basic
SUB Worker(id AS INTEGER)
    PRINT "Worker " & Str(id) & " running"
END SUB

SUB Main()
    ' Launch goroutines
    SPAWN Worker(1)
    SPAWN Worker(2)
    SPAWN Worker(3)

    ' Wait for goroutines (simple delay)
    Sleep(1000)
END SUB
```

### Channels

```basic
' Create channel
DIM ch AS CHAN OF INTEGER = MAKE_CHAN(CHAN OF INTEGER, 10)

' Send to channel
SEND 42 TO ch

' Receive from channel
DIM value AS INTEGER
RECEIVE value FROM ch

' Receive with a comma-ok flag: ok is FALSE once the channel is closed
' and drained. Use this to loop until a producer closes the channel.
DIM ok AS BOOLEAN
RECEIVE value, ok FROM ch

' The `<-ch` operator is the expression form of a receive. It works
' anywhere an expression is allowed, and supports the comma-ok pattern
' in a multiple assignment:
value = <-ch
value, ok = <-ch
DIM doubled AS INTEGER = (<-ch) * 2

' Close channel
Close(ch)
```

> Lexing note: `<-` is read as the receive operator whenever the `<` and `-`
> are adjacent (as in Go), so comparing against a negative literal needs a
> space: write `x < -5`, not `x<-5`.

#### Directional channels

`CHAN OF T` is bidirectional. Prefix it with `RECEIVE` or `SEND` to get a
receive-only (`<-chan T`) or send-only (`chan<- T`) channel. This matters for
interop with Go APIs that hand back a directional channel — a bidirectional
`CHAN OF T` value is *not* assignable to a `<-chan T` slot, so you must name the
direction to capture such a return.

```basic
' Consumer takes a receive-only channel; producer takes a send-only one.
SUB Consume(ch AS RECEIVE CHAN OF INTEGER)
    DIM v AS INTEGER
    DIM ok AS BOOLEAN = TRUE
    WHILE ok
        RECEIVE v, ok FROM ch
        IF ok THEN PRINT v
    WEND
END SUB

SUB Produce(ch AS SEND CHAN OF INTEGER)
    SEND 1 TO ch
    Close(ch)
END SUB
```

### Waiting on Several Channels

A `SELECT` with no `CASE` expression after it waits until one of its
channels is ready, then runs that `CASE`. `CASE ELSE` runs at once if none
is ready.

```basic
SELECT
    CASE RECEIVE job FROM jobs          ' creates `job` for this CASE
        Process(job)
    CASE RECEIVE msg, ok FROM control   ' ok is FALSE once it is closed
        IF NOT ok THEN EXIT DO
    CASE SEND result TO results
        PRINT "sent"
    CASE RECEIVE FROM timeout           ' wait for it, ignore the value
        PRINT "gave up"
    CASE ELSE
        PRINT "nothing ready"
END SELECT
```

A `CASE RECEIVE` variable that does not exist yet is created by the `CASE`
and lasts for that `CASE` only. `FOR EACH value IN channel` reads everything
sent until the channel is closed.

### Channel Example

```basic
IMPORT "fmt" AS fmt

SUB Producer(ch AS CHAN OF INTEGER)
    FOR i = 1 TO 5
        SEND i TO ch
    NEXT
    Close(ch)
END SUB

SUB Main()
    DIM ch AS CHAN OF INTEGER = MAKE_CHAN(CHAN OF INTEGER, 0)

    SPAWN Producer(ch)

    ' Receive until channel closed
    DIM value AS INTEGER
    DIM ok AS BOOLEAN = TRUE
    WHILE ok
        RECEIVE value, ok FROM ch
        IF ok THEN
            fmt.Printf("Received: %d\n", value)
        ENDIF
    WEND
END SUB
```

---

## Go Package Integration

### Importing Packages

```basic
' Standard library
IMPORT "fmt" AS fmt
IMPORT "os" AS os
IMPORT "strings" AS strings

' Third-party packages
IMPORT "github.com/charmbracelet/lipgloss" AS lipgloss

' Blank import (for side effects)
IMPORT _ "image/png"

' Dot import: the package's names are used with no prefix
IMPORT . "path"

' A particular version of a third-party package
IMPORT "github.com/google/uuid@v1.6.0" AS uuid
```

The short name defaults to the last part of the path (`"encoding/json"` is
`json`); give one with `AS` when you want a different name or the path's
last part is not a usable name.

**Dot imports.** After `IMPORT . "path"`, `Base(p)` and `Ext(p)` mean
`path.Base(p)` and `path.Ext(p)`. The names keep Go's letter case. Two
things to know. In a program with a dot import the compiler cannot tell a
misspelt name from one of the package's, so that mistake is reported by the
Go build instead. And DBasic's built-ins keep their names: `Join(parts,
sep)` is still the built-in, not `path.Join` — and if the program *uses* a
built-in whose name the package also has, Go refuses the pair (`Join
already declared through dot-import of package path`). A package that
shares many names with the built-ins, as `math` does (`Abs`, `Sin`, `Floor`
...), is better imported the ordinary way.

**Versions.** A build fetches the newest version of each third-party
package unless told otherwise, so the same program can build differently
next month. Writing `@version` after the path pins it: a release
(`@v1.6.0`), or any other version `go get` understands. Pin a package when
a build must be repeatable or a newer release has broken something.

### Using Go Types and Functions

```basic
IMPORT "net/http" AS http
IMPORT "io" AS io

' Using Go types
DIM client AS http.Client
DIM req AS POINTER TO http.Request
DIM resp AS POINTER TO http.Response

' Calling Go functions
req, _ = http.NewRequest("GET", "https://example.com", NIL)
resp, _ = client.Do(req)

' Type assertions
DIM keyMsg AS tea.KeyMsg
DIM ok AS BOOLEAN
keyMsg, ok = msg.(tea.KeyMsg)
IF ok THEN
    ' Handle key message
ENDIF

' Go's named map types are indexed and written like any map
DIM h AS http.Header = http.Header{"Accept": []STRING{"text/plain"}}
h["X-Trace"] = []STRING{"1"}
DIM vals AS []STRING, present AS BOOLEAN
vals, present = h["Accept"]
```

### Interface-Typed Parameters

DBasic accepts Go interface types like `io.Reader` and `io.Writer`
directly as parameter and variable types. Any concrete value satisfying
the interface — `*strings.Reader`, `*os.File`, `*bytes.Buffer`, etc. —
can be passed in. The DBasic compiler does not type-check interface
satisfaction itself; that check happens at `go build` time, where any
mismatch is reported against the `.dbas` source line via `//line`
directives.

```basic
IMPORT "io" AS io
IMPORT "strings" AS strings
IMPORT "os" AS os

' Take any io.Writer / io.Reader, forward to io.Copy.
SUB CopyInterface(dst AS io.Writer, src AS io.Reader)
    io.Copy(dst, src)
END SUB

SUB Main()
    DIM r AS POINTER TO strings.Reader = strings.NewReader("hello via io.Reader")
    CopyInterface(os.Stdout, r)
END SUB
```

### Calling Generic Go Functions

Go's generic functions (e.g. `slices.Sort`, `slices.Contains`) work
through type inference. DBasic does not require explicit type-parameter
syntax — Go infers the type from the argument:

```basic
IMPORT "slices" AS slices

SUB Main()
    DIM nums AS []INTEGER = []INTEGER{3, 1, 4, 1, 5}
    slices.Sort(nums)            ' [int] inferred from nums
    PRINT nums
END SUB
```

Explicit type-parameter syntax (`Sort[int]`) is rarely needed in
practice and is not currently part of the DBasic surface.

---

## Built-in Functions

### String Functions

| Function | Description |
|----------|-------------|
| `Len(s)` | Length of string |
| `Left(s, n)` | First n characters |
| `Right(s, n)` | Last n characters |
| `Mid(s, start, len)` | Substring (1-indexed) |
| `Instr(s, find)` | Find substring (1-indexed, 0 if not found) |
| `UCase(s)` | Convert to uppercase |
| `LCase(s)` | Convert to lowercase |
| `Trim(s)` | Remove leading/trailing whitespace |
| `LTrim(s)` | Remove leading whitespace |
| `RTrim(s)` | Remove trailing whitespace |
| `Replace(s, old, new)` | Replace all occurrences |
| `Space(n)` | Create string of n spaces |
| `Chr(code)` | Character from ASCII code |
| `Asc(s)` | ASCII code of first character |
| `Str(value)` | Convert to string |

### Math Functions

| Function | Description |
|----------|-------------|
| `Abs(x)` | Absolute value (of a whole number, a whole number) |
| `Sqr(x)` | Square root |
| `Sin(x)` | Sine (radians) |
| `Cos(x)` | Cosine (radians) |
| `Tan(x)` | Tangent (radians) |
| `Atn(x)` | Arctangent |
| `Atn2(y, x)` | Arctangent of y/x |
| `Log(x)` | Natural logarithm |
| `Log10(x)` | Base-10 logarithm |
| `Exp(x)` | e^x |
| `Pow(x, y)` | x^y |
| `Sgn(x)` | Sign (-1, 0, or 1) |
| `Fix(x)` | Truncate toward zero |
| `Floor(x)` | Floor (round down) |
| `Ceil(x)` | Ceiling (round up) |
| `Round(x)` | Round to nearest |
| `Min(a, b)` | Minimum (of whole numbers, a whole number) |
| `Max(a, b)` | Maximum (likewise) |
| `IIf(cond, a, b)` | `a` if the condition is true, otherwise `b` |
| `UBound(xs)` / `LBound(xs)` | Highest / lowest subscript of an array; `UBound(grid, 2)` for its second subscript |
| `Clamp(x, min, max)` | Clamp to range |
| `PI()` | Value of pi |

### Random Functions

| Function | Description |
|----------|-------------|
| `Rnd()` | Random float 0.0 to 1.0 |
| `RndInt(max)` | Random integer 0 to max-1 |
| `RndRange(min, max)` | Random integer in range |
| `Randomize(seed)` | Seed generator |

### Type Conversion

| Function | Description |
|----------|-------------|
| `Int(x)` | Whole number, rounding **down**: `Int(3.7)` is 3, `Int(-3.7)` is −4 |
| `Fix(x)` | Whole number, cutting the fraction off: `Fix(-3.7)` is −3 |
| `CInt(x)`, `CLng(x)` | Whole number, rounding to the nearest |
| `Lng(x)` | Convert to LONG |
| `Sng(x)`, `CSng(x)` | Convert to SINGLE |
| `Dbl(x)`, `CDbl(x)` | Convert to DOUBLE |
| `Bool(x)`, `CBool(x)` | Convert to BOOLEAN |
| `Str(x)`, `CStr(x)` | Convert to STRING |
| `Val(s)` | Parse string to number |

A type's name used as a function converts to exactly that type, which is how
to produce a particular Go number type: `DOUBLE(n)`, `INTEGER(x)`,
`UINT16(port)`, `BYTE(65)`, `time.Duration(ms)`. (Converting to a
whole-number type this way cuts the fraction off, as Go does.)

Most of the time no conversion needs writing at all — see
[Primitive Types](#primitive-types).

### Complex Numbers

`COMPLEX128` (and the smaller `COMPLEX64`) are Go's complex numbers.

| Function | Description |
|----------|-------------|
| `Complex(re, im)` | The complex number `re + im·i` |
| `Real(z)` | Its real part, a `DOUBLE` |
| `Imag(z)` | Its imaginary part, a `DOUBLE` |

```basic
IMPORT "math/cmplx"

DIM z AS COMPLEX128 = Complex(3, 4)
PRINT z; " "; Real(z); " "; Imag(z); " "; cmplx.Abs(z)     ' (3+4i) 3 4 5
PRINT z * Complex(0, 1)                                     ' (-4+3i)
```

`+ - * /`, `=` and `<>` work between complex numbers and with numbers
written in place (`z * 2`). There is no `2i` literal: the imaginary unit is
`Complex(0, 1)`. A complex number does not mix with an `INTEGER` or `DOUBLE`
*variable* — write `z * Complex(n, 0)` — and for powers, roots and the rest
use Go's `math/cmplx`.

### Byte Functions

| Function | Description |
|----------|-------------|
| `Encode(s)` | String to BYTES |
| `Decode(b)` | BYTES to string |
| `MakeBytes(n)` | Create n-byte array |
| `LenBytes(b)` | Length of BYTES |

### Date/Time Functions

| Function | Description |
|----------|-------------|
| `Timer()` | Seconds since midnight |
| `Now()` | Unix timestamp |
| `Date()` | Current date (YYYY-MM-DD) |
| `Year()` | Current year |
| `Month()` | Current month (1-12) |
| `Day()` | Current day of month |
| `Hour()` | Current hour (0-23) |
| `Minute()` | Current minute |
| `Second()` | Current second |
| `Sleep(ms)` | Pause execution |

### File Functions

| Function | Description |
|----------|-------------|
| `FileExists(path)` | Check if file exists |
| `ReadFile(path)` | Read entire file |
| `WriteFile(path, content)` | Write file |
| `AppendFile(path, content)` | Append to file |
| `DeleteFile(path)` | Delete file |
| `MkDir(path)` | Create directory |
| `RmDir(path)` | Remove directory |

### JSON Functions

| Function | Description |
|----------|-------------|
| `JSONParse(s)` | Parse JSON string |
| `JSONStringify(j)` | Convert to JSON string |
| `JSONPretty(j)` | Pretty-print JSON |
| `JSONGet(j, path)` | Get value by path |
| `JSONSet(j, path, val)` | Set value by path |
| `StructToJSON(v)` | Struct to JSON |
| `JSONToStruct(j, v)` | JSON to struct |

### Array/Slice Functions

| Function | Description |
|----------|-------------|
| `Len(arr)` | Length of array |
| `Cap(arr)` | Capacity of array |
| `APPEND(arr, items...)` | Append to slice |
| `Copy(dst, src)` | Copy between slices |
| `Make(type, len, cap)` | Create slice |
| `CLEAR(x)` | Empty a map; set every element of a list to zero (Go's `clear`) |

### I/O Functions

| Function | Description |
|----------|-------------|
| `PRINT ...` | Print to the screen — see [Screen and Keyboard](#screen-and-keyboard) |
| `INPUT var, ...` | Read values typed at the keyboard |
| `LINE INPUT [prompt$,] var$` | Read a whole line exactly as typed |
| `Printf(fmt, args...)` | Formatted print (Go's format verbs) |
| `Sprintf(fmt, args...)` | Formatted string |

`Input`, `InputInt`, `InputFloat`, the `INPUT` statement and `LINE INPUT`
all read through one shared reader, so they can be mixed freely.

### More built-ins

These wrap what the runtime already provided. The ones that can fail hand
back an `ERROR`, so they work with `ONERR`.

| Function | Result |
|----------|--------|
| `BitAndNot(a, b)` | `INTEGER` — `a` with the bits of `b` cleared (Go's `a &^ b`) |
| `Println(a, b, ...)` | Go's own `println`: the values, unformatted, on standard error — a debugging aid; `PRINT` is the statement for output |
| `Split(s, delim)` | `[]STRING` — chop a string at every separator |
| `Join(parts, sep)` | `STRING` — glue a list back together |
| `Reverse(s)` | `STRING` — back to front, counting whole characters |
| `InstrRev(s, sub)` | `INTEGER` — position of the LAST occurrence, or 0 |
| `Hex(n)` / `Oct(n)` / `Bin(n)` | `STRING` — base 16, 8 and 2 |
| `ArrayLen(xs)` | `INTEGER` — length of a list of any kind |
| `Input(prompt)` | `STRING` |
| `InputInt(prompt)` | `LONG` |
| `InputFloat(prompt)` | `DOUBLE` |
| `DirExists(path)` | `BOOLEAN` |
| `CopyFile(src, dst)` | `ERROR` |
| `ListDir(path)` | `([]STRING, ERROR)` |
| `GetCwd()` | `STRING` |
| `SetCwd(path)` | `ERROR` |
| `BaseName(path)` / `DirName(path)` | `STRING` |
| `JoinPath(parts...)` | `STRING` — variadic |
| `Environ(name)` | `STRING` |
| `SetEnviron(name, value)` | `ERROR` |
| `GetArgs()` | `[]STRING` — command line, program name first |
| `Exit(code)` | stops the program |
| `Weekday()` | `INTEGER` — 0 for Sunday to 6 for Saturday |

The classic statements are built on functions of their own, which may be
called by name like any other. They raise a run-time error when they fail
(see [Run-time Errors](#run-time-errors-on-error-goto-and-resume)) rather
than handing back an `ERROR`.

| Function | What it is |
|----------|------------|
| `Err`, `Erl` | `ERR`, `ERL` |
| `RaiseError(n)` | `ERROR n` |
| `LOF(n)`, `LOC(n)`, `Seek(n)` | the length of file #n, and where the program is in it |
| `SeekFile(n, position)` | `SEEK #n, position` |
| `InputChars(count)`, `InputChars(count, n)` | `INPUT$(count)`, `INPUT$(count, #n)` |
| `MKI(n)` `MKL(n)` `MKS(x)` `MKD(x)`, `CVI(s)` `CVL(s)` `CVS(s)` `CVD(s)` | `MKI$` … `CVD` |
| `LSetStr(target, text)`, `RSetStr(target, text)` | what `LSET` and `RSET` assign |
| `Kill(pattern)`, `RenameFile(old, new)`, `ChDir(path)`, `Files(pattern)` | `KILL`, `NAME … AS`, `CHDIR`, `FILES` |
| `ShellRun(command)`, `SetEnvPair("NAME=value")`, `Command`, `Fre(x)` | `SHELL`, `ENVIRON`, `COMMAND$`, `FRE` |
| `Chain(program)`, `Run(program)` | `CHAIN`, `RUN "program"` |
| `Pos(x)`, `CsrLin`, `Width(columns, rows)`, `ViewPrint(top, bottom)`, `SleepKey()` | `POS(0)`, `CSRLIN`, `WIDTH`, `VIEW PRINT`, `SLEEP` alone |

```basic
DIM names AS []STRING
DIM err AS ERROR
names, err = ListDir(JoinPath(GetCwd(), "data"))
IF err <> NIL THEN
    PRINT "cannot read that folder"
    Exit(1)
ENDIF
PRINT Join(names, ", ")
```

### Classic names

Every string function also answers to its classic name with a dollar sign,
and a function that takes nothing may be written without brackets:

| Classic | Same as | | Classic | Same as |
|---------|---------|-|---------|---------|
| `LEFT$`, `RIGHT$`, `MID$` | `Left`, `Right`, `Mid` | | `STR$`, `CHR$` | `Str`, `Chr` |
| `UCASE$`, `LCASE$` | `UCase`, `LCase` | | `LTRIM$`, `RTRIM$` | `LTrim`, `RTrim` |
| `HEX$`, `OCT$` | `Hex`, `Oct` | | `SPACE$(n)` | `Space(n)` |
| `STRING$(n, c)` | n copies of a character | | `DATE$`, `TIME$` | today's date, the time now |
| `TIMER` | seconds since midnight | | `RND` | a random number, 0 up to 1 |
| `INSTR(start, s, find)` | search from a position | | `MID$(s, start)` | from there to the end |

**Your own definitions win.** A program may define a function with the same
name as any built-in, and its own is used — so adding built-ins cannot break
an existing program that happened to use one of these names.

`Input` and `Exit` are also statement keywords. They are told apart by the
bracket: `INPUT name` is the statement, `Input("Name? ")` is the function;
`EXIT FOR` is the statement, `Exit(1)` is the function.

---

## Screen and Keyboard

### PRINT

```basic
PRINT "Hello"                 ' text, then a new line
PRINT                         ' just a new line
PRINT "Total: "; total        ' ; joins with nothing in between
PRINT name, age, city         ' , moves on to the next print zone
PRINT "Enter a number: ";     ' ending with ; (or ,) stays on the line
? "shorthand"                 ' ? means PRINT
```

A semicolon puts the next item directly after the last one; put a space
inside the quotes where you want one. A comma moves to the next *print
zone* — zones are 14 characters wide — which lines values up in columns.

`TAB(n)` moves to column n and `SPC(n)` prints n spaces:

```basic
PRINT "Name"; TAB(20); "Score"
PRINT "A"; SPC(5); "B"
```

Numbers print the way you would write them: `1000000`, not `1e+06`.

### PRINT USING

`PRINT USING` lays values out according to a picture:

```basic
PRINT USING "Total: #,###.## units"; 1234.5     ' Total: 1,234.50 units
PRINT USING "###"; 7                            ' "  7"
PRINT USING "+##.#"; 3.14159                    ' " +3.1"
PRINT USING "$$###.##"; 42.5                    ' "  $42.50"
PRINT USING "[\    \] [&] [!]"; "abcdefgh"; "xyz"; "Q"   ' [abcdef] [xyz] [Q]
```

| In the picture | Means |
|----------------|-------|
| `#` | a digit position; the number is right-aligned in the field |
| `.` | where the decimal point goes |
| `,` (before the point) | separate the thousands |
| `+` (in front) | always show the sign |
| `$$` (in front) | a dollar sign right before the number |
| `&` | a whole string |
| `!` | the first character of a string |
| `\  \` | a string cut or padded to the width of the field, backslashes included |
| `_x` | the character `x` itself |

Anything else is printed as it stands. A number too big for its field is
shown in full with a `%` in front. If there are more values than fields the
picture is used again.

### INPUT

```basic
DIM name AS STRING
DIM age AS INTEGER
DIM x, y AS DOUBLE

INPUT name                          ' read a line into name
INPUT "How old are you? "; age      ' prompt, then read a number
INPUT "Point (x, y): "; x, y        ' several values, typed with commas between

LINE INPUT "Address: ", address$    ' the whole line, commas and all
```

`INPUT` converts what is typed to the type of each variable. If a number
does not make sense it says `?Redo from start` and asks again.

### The screen

| Statement | Effect |
|-----------|--------|
| `CLS` | Clear the screen |
| `LOCATE row, col` | Move the cursor (both count from 1) |
| `COLOR fg[, bg]` | Text colours 0–15: 0 black, 1 blue, 2 green, 3 cyan, 4 red, 5 magenta, 6 brown, 7 white; 8–15 are the bright versions |
| `BEEP` | Sound the terminal bell |
| `SLEEP n` | Pause for n seconds (the *function* `Sleep(ms)` takes milliseconds) |
| `SLEEP` | Wait for a key. A terminal hands over nothing until Enter is pressed, so Enter is the key. |
| `RANDOMIZE [seed]` | Seed the random numbers; `RANDOMIZE TIMER` is the usual form |
| `WRITE a, b, ...` | Print values separated by commas, strings in quotes (as `WRITE #n` writes them to a file) |
| `LPRINT ...`, `LPRINT USING ...` | As `PRINT`, to standard error. There is no printer; `program 2> listing.txt` collects what LPRINT wrote, apart from what PRINT showed. |
| `POS(0)`, `CSRLIN` | The column and row of the cursor, counted from 1 — as the program's own `PRINT`, `LOCATE` and `CLS` have left it. The terminal is not asked, so anything else that moves the cursor is not seen; rows stop counting at the screen height (25, or what `WIDTH` set). Inside a `PRINT`, they report where the cursor was before that `PRINT` began. |
| `WIDTH columns[, rows]` | Ask the terminal to be that size (the xterm request; a terminal that does not know it does nothing). `WIDTH LPRINT n` and `WIDTH #n, w` are read and do nothing: lines are never wrapped. |
| `VIEW PRINT top TO bottom` | Text scrolls between those rows only; `VIEW PRINT` alone gives the whole screen back |
| `INPUT$(n)` | The next n characters typed, without waiting for anything else — except that a terminal sends a line at a time, so they arrive when Enter is pressed (Enter itself is `CHR$(13)`); the rest of the line waits for the next `INPUT$` |
| `SHELL "command"` | Run a command, on the program's own screen and keyboard, and wait for it. `SHELL` alone starts the system's shell. (With brackets it is the function `Shell(...)`, which hands the output back instead of showing it.) |
| `ENVIRON "NAME=value"` | Set an environment variable; `ENVIRON$("NAME")` reads one |
| `COMMAND$` | What was typed after the program's name, as typed |
| `CHAIN "program"`, `RUN "program"` | End this program and run another in its place. The other is a program that has been built — an executable file — since there is no interpreter to load a source file. `COMMON` variables are not handed over. |
| `CLEAR`, `TRON`, `TROFF` | Accepted, and do nothing: there are no memory areas to set aside (and variables keep their values), and no trace (use Delve — see [Debugging](#debugging)). `FRE(x)` gives the memory the Go runtime holds and is not using. |

These work in any terminal that understands ANSI escape codes, which today
is nearly all of them. For full-screen programs with windows, menus and
mouse support, use the Charm packages — see `examples/DBtui`.

---

## Files

The classic numbered-file statements read and write text files.

```basic
' Write
OPEN "scores.txt" FOR OUTPUT AS #1
PRINT #1, "High scores"
PRINT #1, name; ","; score
WRITE #1, name, score, 98.6        ' quoted and comma-separated, for INPUT #
CLOSE #1

' Add to the end
OPEN "log.txt" FOR APPEND AS #2
PRINT #2, "another line"
CLOSE #2

' Read
OPEN "scores.txt" FOR INPUT AS #1
LINE INPUT #1, heading$             ' a whole line
WHILE NOT EOF(1)
    INPUT #1, name$, score          ' comma-separated values
    PRINT name$; ": "; score
WEND
CLOSE #1
```

| Statement | Effect |
|-----------|--------|
| `OPEN path FOR INPUT AS #n` | Open an existing file for reading |
| `OPEN path FOR OUTPUT AS #n` | Create the file (or empty it) for writing |
| `OPEN path FOR APPEND AS #n` | Open for writing at the end, creating it if need be |
| `PRINT #n, ...` | Write, with all the rules of `PRINT` |
| `WRITE #n, a, b, ...` | Write values separated by commas, strings in quotes |
| `INPUT #n, a, b, ...` | Read comma-separated values from the next line |
| `LINE INPUT #n, s$` | Read the next whole line |
| `EOF(n)` | `TRUE` when there is nothing left to read |
| `CLOSE #n, ...` | Close those files; `CLOSE` alone closes them all |
| `FreeFile` | The lowest file number not in use |

`OPEN` on a file that cannot be opened is run-time error 53 (File not
found; 70 if permission was refused). With no handler that stops the program
with a message saying why, as it does in classic BASIC; `ON ERROR GOTO`
catches it (see [Run-time Errors](#run-time-errors-on-error-goto-and-resume)).
Or check `FileExists(path)` first, or use the [File Functions](#file-functions)
or Go's `os` package, which hand back an `ERROR` you can test.

The oldest form of `OPEN` is accepted too: `OPEN "I", #1, "scores.txt"`,
with the mode as a letter — `"I"` input, `"O"` output, `"A"` append, `"R"`
random, `"B"` binary — and, for a RANDOM file, the record length as a fourth
value.

### Record Files

A file opened `FOR RANDOM` is a row of records, all the same length, any of
which can be read or written by its number. A file opened `FOR BINARY` is
simply its bytes.

```basic
TYPE Account
    id AS INTEGER
    owner AS STRING * 8          ' always 8 characters
    balance AS DOUBLE
    marks(1 TO 3) AS INTEGER     ' an array inside the record
END TYPE
DIM acct AS Account

OPEN "accounts.dat" FOR RANDOM AS #1 LEN = 24
acct.id = 10 : acct.owner = "Ada" : acct.balance = 99.5
PUT #1, 3, acct                  ' write record 3
GET #1, 3, acct                  ' read it back
GET #1, , acct                   ' the next record (4)
PRINT LOF(1) \ 24; " records"
CLOSE #1
```

| Statement | Effect |
|-----------|--------|
| `OPEN path FOR RANDOM AS #n LEN = length` | Open (creating if need be) for reading and writing records of that length; 128 if `LEN` is left off. `OPEN path AS #n` means the same. |
| `OPEN path FOR BINARY AS #n` | Open (creating if need be) for reading and writing bytes anywhere |
| `PUT #n, position, variable` | Write the variable. The position is a record number (RANDOM) or a byte number (BINARY), counted from 1; left out (`PUT #n, , v`), it is wherever the last GET or PUT stopped. |
| `GET #n, position, variable` | Read into the variable. Past the end of the file it reads zeros, and `EOF(n)` then says `TRUE`. |
| `FIELD #n, 20 AS name$, 4 AS amt$` | The oldest way: lay the record out over STRING variables. `LSET name$ = ...` / `RSET` fill them, `PUT #n, r` writes them and `GET #n, r` reads them. |
| `SEEK #n, position` | Move to a record (RANDOM) or byte (the others) |
| `SEEK(n)` | Where the next read or write will be |
| `LOC(n)` | The last record read or written (RANDOM), the last byte (BINARY), or the number of 128-byte blocks passed (the others) |
| `LOF(n)` | The length of the file in bytes |
| `INPUT$(count, #n)` | The next count characters of the file, whatever they are |
| `MKI$ MKL$ MKS$ MKD$` | A number as the 2, 4, 4 or 8 bytes a record holds it in; `CVI CVL CVS CVD` turn them back |

**How a record is laid out.** As QuickBASIC laid it out, so that its files
can be read and written: an `INTEGER` takes 2 bytes and a `LONG` 4, low byte
first; a `SINGLE` 4 and a `DOUBLE` 8 (IEEE); a `STRING * n` its n bytes; a
`BOOLEAN` 2 (−1 or 0); a TYPE its fields one after another; an array inside
a TYPE its elements. DBasic's own INTEGER and LONG are 64-bit, so a value
that does not fit in its 2 or 4 bytes is run-time error 6 (Overflow) rather
than being cut short — use a `DOUBLE` field for bigger numbers. A plain
`STRING` variable writes just its characters and reads back as many as it
holds at the time, as in a BINARY file. `ACCESS` and `LOCK` clauses on
`OPEN` are read and passed over.

Files and folders by name:

| Statement | Effect |
|-----------|--------|
| `NAME old$ AS new$` | Rename (or move) a file. Error 53 if it is not there, 58 if the new name is taken. |
| `KILL pattern$` | Delete a file, or every file a pattern such as `"*.tmp"` matches. Error 53 if nothing matches. |
| `MKDIR path$`, `RMDIR path$` | Make a folder (and any above it); remove one and all that is in it |
| `CHDIR path$` | Move to another folder. Error 76 if it is not there. |
| `FILES [pattern$]` | List the names in the folder, or those the pattern matches, one to a line in alphabetical order |

---

## DATA, READ and RESTORE

`DATA` lines hold values inside the program; `READ` takes them in order.

```basic
DIM planet AS STRING
DIM moons AS INTEGER

FOR i = 1 TO 3
    READ planet, moons
    PRINT planet; " has "; moons; " moons"
NEXT

DATA Earth, 1
DATA Mars, 2, "Jupiter", 95

RESTORE            ' start again from the first DATA value
RESTORE Outer      ' or from the first DATA after a label
Outer:
DATA Saturn, 146
```

`DATA` may appear anywhere in the program — it is never "executed" — and
all the `DATA` in the program forms one list. Text does not need quotes
unless it contains a comma. `READ` converts each value to the type of the
variable it is filling, and stops the program with `out of DATA` if it runs
past the end.

---

## HTTP Functions

DBasic provides built-in HTTP helper functions for making web requests. These are automatically generated when using the Curl widget in VDBTerm projects, or can be manually implemented.

### CurlFetch

Performs an HTTP request and returns the response body, status code, and any error.

```basic
FUNCTION CurlFetch(url AS STRING, method AS STRING, body AS STRING) AS (STRING, INTEGER, STRING)
```

**Parameters:**
- `url` - The URL to request
- `method` - HTTP method (GET, POST, PUT, DELETE, etc.)
- `body` - Request body (use "" for empty)

**Returns:**
- Response body as STRING
- HTTP status code as INTEGER
- Error message as STRING (empty if successful)

**Example:**
```basic
DIM response AS STRING
DIM statusCode AS INTEGER
DIM errStr AS STRING

response, statusCode, errStr = CurlFetch("https://api.example.com/data", "POST", "{\"key\":\"value\"}")

IF errStr <> "" THEN
    PRINT "Error: " & errStr
ELSEIF statusCode = 200 THEN
    PRINT "Success: " & response
ENDIF
```

### CurlGet

Convenience function for GET requests.

```basic
FUNCTION CurlGet(url AS STRING) AS (STRING, INTEGER, STRING)
```

**Example:**
```basic
DIM data AS STRING
DIM code AS INTEGER
DIM err AS STRING

data, code, err = CurlGet("https://httpbin.org/get")
IF err = "" THEN
    PRINT "Response: " & data
ENDIF
```

### CurlPost

Convenience function for POST requests.

```basic
FUNCTION CurlPost(url AS STRING, body AS STRING) AS (STRING, INTEGER, STRING)
```

**Example:**
```basic
DIM result AS STRING
DIM status AS INTEGER
DIM errMsg AS STRING

result, status, errMsg = CurlPost("https://httpbin.org/post", "{\"name\":\"test\"}")
```

### Required Imports for HTTP

When implementing HTTP functionality manually, include these imports:

```basic
IMPORT "net/http" AS http
IMPORT "io" AS io
IMPORT "bytes" AS bytebuf
IMPORT "fmt" AS fmt
```

**Note:** The `bytes` package must be aliased (e.g., `bytebuf`) since `bytes` is a reserved word in DBasic.

---

## Shell Functions

DBasic provides built-in functions for executing external programs and shell commands, similar to Go's `os/exec` package.

### Shell

Executes a command via the system shell (`/bin/sh -c`) and returns the output, exit code, and any error message.

```basic
FUNCTION Shell(command AS STRING) AS (STRING, INTEGER, STRING)
```

**Parameters:**
- `command` - The shell command to execute

**Returns:**
- Standard output as STRING
- Exit code as INTEGER (0 for success, -1 for execution failure)
- Error/stderr output as STRING (empty if successful)

**Example:**
```basic
DIM output AS STRING
DIM exitCode AS INTEGER
DIM errMsg AS STRING

' Run a simple command
output, exitCode, errMsg = Shell("echo Hello World")
PRINT output  ' Output: Hello World

' Run multiple commands
output, exitCode, errMsg = Shell("cd /tmp && ls -la")

' Check for errors
IF exitCode <> 0 THEN
    PRINT "Command failed with exit code: " & Str(exitCode)
    PRINT "Error: " & errMsg
ENDIF
```

### ShellExec

Executes a specific program with arguments (without using a shell).

```basic
FUNCTION ShellExec(program AS STRING, args AS STRING) AS (STRING, INTEGER, STRING)
```

**Parameters:**
- `program` - The program/executable to run
- `args` - Space-separated arguments

**Returns:**
- Standard output as STRING
- Exit code as INTEGER
- Error/stderr output as STRING

**Example:**
```basic
DIM output AS STRING
DIM code AS INTEGER
DIM err AS STRING

' Run ls with arguments
output, code, err = ShellExec("ls", "-la /home")

' Run git command
output, code, err = ShellExec("git", "status --short")

' Compile a program
output, code, err = ShellExec("go", "build -o myapp main.go")
IF code = 0 THEN
    PRINT "Build successful!"
ELSE
    PRINT "Build failed: " & err
ENDIF
```

### ShellStart

Starts a command in the background and returns immediately with the process ID.

```basic
FUNCTION ShellStart(command AS STRING) AS (INTEGER, STRING)
```

**Parameters:**
- `command` - The shell command to run in background

**Returns:**
- Process ID (PID) as INTEGER
- Error message as STRING (empty if successful)

**Example:**
```basic
DIM pid AS INTEGER
DIM err AS STRING

' Start a long-running process
pid, err = ShellStart("sleep 60")
IF err = "" THEN
    PRINT "Started background process with PID: " & Str(pid)
ENDIF

' Start a server in background
pid, err = ShellStart("python -m http.server 8080")
```

---

## Keywords Reference

### Declaration Keywords
`DIM`, `LET`, `CONST`, `TYPE`, `AS`, `EMBED`, `IMPLEMENTS`, `REDIM`, `PRESERVE`, `STATIC`, `SHARED`, `OPTION`, `EXPLICIT`, `BASE`; and, not reserved, `IMPLICIT` (after `OPTION`), `EMBEDDED`, `CGO`, `INTERFACE`\*, `ENUM`\*, `DEF`\*

### Data Type Keywords
`INTEGER`, `LONG`, `SINGLE`, `DOUBLE`, `STRING`, `BOOLEAN`, `BYTES`, `BSTRING`, `JSON`, `POINTER`, `CHAN`, `MAP`, `ANY`, `ERROR`, and Go's `BYTE`, `RUNE`, `INT8`…`INT64`, `UINT`…`UINT64`, `FLOAT32`, `FLOAT64`, `COMPLEX64`, `COMPLEX128`

### Control Flow Keywords
`IF`, `THEN`, `ELSE`, `ELSEIF`, `ENDIF`, `FOR`, `EACH`\*, `IN`\*, `TO`, `STEP`, `NEXT`, `WHILE`, `WEND`, `DO`, `LOOP`, `UNTIL`, `EXIT`, `CONTINUE`, `SELECT`, `CASE`, `IS`\*, `FALLTHROUGH`\*, `END`, `GOTO`, `GOSUB`, `ON`\*, `RETURN`, `DEFER`, `WITH`, `STOP`\*, `SYSTEM`\*

### Function Keywords
`SUB`, `FUNCTION`, `BYREF`, `BYVAL`, `DECLARE`, `CALL`

### Error-Handling Keywords
`ONERR`, `GOFUNC` — see [Error Handling → ONERR](#onerr--automatic-err-checks). `ON ERROR GOTO label`, `ON ERROR RESUME NEXT`, `RESUME`, `ERR`, `ERL` and `ERROR n` are the classic run-time error trap — see [Run-time Errors](#run-time-errors-on-error-goto-and-resume); their words are not reserved. DBasic has no `TRY`/`CATCH`/`FINALLY`.

### Logical Keywords
`AND`, `OR`, `NOT`, `XOR`, `MOD`

### Value Keywords
`TRUE`, `FALSE`, `NIL`

### I/O Keywords
`PRINT`, `?`, `USING`\*, `INPUT`, `LINE INPUT`, `OPEN`\*, `CLOSE`\*, `WRITE`\*, `DATA`\*, `READ`\*, `RESTORE`\*, `CLS`\*, `LOCATE`\*, `COLOR`\*, `BEEP`\*, `SLEEP`\*, `RANDOMIZE`\*, `SWAP`\*, `ERASE`\*, `REM`

### Go Integration Keywords
`IMPORT`, `SPAWN`, `SEND`, `RECEIVE`, `FROM`, `MAKE_CHAN`, `OF`, `INCLUDE`

\* Recognised only where it begins a statement (or in its one fixed place),
and otherwise free to use as a name. See
[Reserved Words as Names](#reserved-words-as-names).

---

## Undeclared Variables (OPTION IMPLICIT)

By default every variable is declared, and a misspelt name is an error. A
listing from the days when nobody declared anything says so at the top:

```basic
OPTION IMPLICIT
10 INPUT "HOW MANY"; N
20 FOR I = 1 TO N
30 INPUT "NAME, MARK"; N$(I), M(I)
40 T = T + M(I)
50 NEXT I
60 PRINT "AVERAGE: "; T / N
```

From then on a name first met without a declaration is a variable:

- **Its type** is what its suffix says — `A$` a STRING, `N%` an INTEGER,
  `B&` a LONG, `X!` a SINGLE, `D#` a DOUBLE; failing that, what a `DEFINT` /
  `DEFSTR` … statement above its first use says for its first letter;
  failing both, DOUBLE, the type DBasic gives every classic number without a
  suffix (so `F = 7 : PRINT F / 2` shows 3.5). It starts at zero, or empty.
- **An array** used without `DIM` — `M(I) = 5` — has subscripts 0 to 10 in
  each direction (1 to 10 under `OPTION BASE 1`), as in QBasic.
- **Scope** is QBasic's: the main program has its variables and each SUB and
  FUNCTION its own, new on every call. A name listed in a `SHARED`
  statement is the whole program's, and so is any name a `DEF FN` uses that
  is not one of its parameters.
- `LET X = 5` and the counter of `FOR I = …` create their variables by the
  same rule (without the option, `LET` and `FOR` take the type from the
  value).
- A subscript held in a fractional variable is rounded to a whole number.

What is given up is the check that makes the default worth having: under
`OPTION IMPLICIT`, `TOTAL = TOTL + 1` compiles, and adds one to a new
variable. Brackets after an unknown name make it an array, so a call to a
function that does not exist is reported only when it has no arguments.
Parameters of a SUB or FUNCTION still need their types.

---

## Keys and Events

### INKEY$

`INKEY$` gives the key that has been pressed, or `""` when none has. It
never waits.

```basic
DO
    k$ = INKEY$
LOOP WHILE k$ = ""
IF k$ = CHR$(0) + "H" THEN PRINT "up"
```

- An ordinary key is its character; Enter is `CHR$(13)`, Backspace
  `CHR$(8)`, Esc `CHR$(27)`.
- An arrow or function key is two characters, `CHR$(0)` and then the scan
  code it had on the PC: up `"H"` (72), down `"P"` (80), left `"K"` (75),
  right `"M"` (77), Home 71, End 79, PgUp 73, PgDn 81, Ins 82, Del 83, F1 to
  F10 59 to 68, F11 133, F12 134.
- A program that uses `INKEY$` runs with the terminal handing over single
  keys, unechoed. Output is not affected, and Ctrl+C still stops the
  program. Around `INPUT` and `LINE INPUT` the terminal goes back to lines,
  with echo and editing. However the program ends — `END`, `SYSTEM`,
  `STOP`, `Exit(n)`, running off the end, a panic, Ctrl+C — the terminal is
  put back as it was found. (A program that calls Go's `os.Exit` itself
  skips that; use `END` or `Exit(n)`.)
- Nothing is downloaded for it: the terminal is set through the standard
  library (termios on Linux, macOS and the BSDs; the console mode on
  Windows). The generated program has a small extra Go file per system for
  this, which `dbasic build` and `dbasic run` write for you;
  `dbasic emit -o DIR` writes them beside `main.go`.
- When input is not a terminal — a pipe, a file — the keys are its bytes.

### ON TIMER and ON KEY

```basic
ON TIMER(1) GOSUB Tick        ' every second
ON KEY(1) GOSUB Help          ' F1
TIMER ON
KEY(1) ON
DO
    ' ... the program gets on with its work ...
LOOP UNTIL INKEY$ = "q"
END

Tick:
    LOCATE 1, 70 : PRINT TIME$
    RETURN
Help:
    PRINT "Press q to quit"
    RETURN
```

`ON TIMER(n) GOSUB label` names the subroutine to run every `n` seconds and
`ON KEY(n) GOSUB label` the one for a key: 1 to 10 are F1 to F10; 11, 12, 13
and 14 the up, left, right and down arrows; 30 and 31 F11 and F12. Nothing
happens until the trap is switched on:

| Statement | Effect |
|-----------|--------|
| `TIMER ON`, `KEY(n) ON` | Events run their subroutine. |
| `TIMER STOP`, `KEY(n) STOP` | Events are held back — one is remembered — and delivered at the next `ON`. |
| `TIMER OFF`, `KEY(n) OFF` | Events are forgotten. A key goes to `INKEY$` again. |

As in QuickBASIC the program looks for events **between its statements**:
the subroutine runs there, in the middle of whatever was going on, and
`RETURN` goes back to it. It runs on the program's main goroutine, and
never while another handler is running. The cost is one flag read before
each statement, and only programs that trap events pay it.

- `n` in `ON TIMER(n)` may be a fraction (`ON TIMER(0.1)`).
- `SLEEP n` ends early when an event arrives.
- An event waits while the program is inside `INPUT`, or inside one long
  call into a Go package: there are no statements to look between.
- The label is at the outer level of its routine, as for any `GOSUB`.
- A trapped key does not reach `INKEY$`.
- `KEY ON` and `KEY OFF`, which showed the function-key line, do nothing.
- The events of hardware a terminal lacks — `ON PEN`, `ON STRIG`, `ON COM`,
  `ON PLAY` — are refused.

---

## Classic Declarations

The ways classic BASIC declared things, which DBasic reads alongside its own.

**Suffixes.** A name may end in a character that says its type: `name$` a
STRING, `count%` an INTEGER, `total&` a LONG, `ratio!` a SINGLE, `sum#` a
DOUBLE. The suffix is part of the name. Numbers take them too — `10%`,
`100000&`, `2.5!`, `3#` — and `!` or `#` makes the number a fraction, so
`7# / 2` is 3.5. A DOUBLE may be written with a `D` exponent: `1D+2`.

`&` also joins strings. It is the suffix where nothing that could be joined
on follows it — `c& = 5`, `c& + 1`, `f(c&)` — and the operator where
something does: `a&b`, `n&"x"`. Once a name has been declared with the
suffix (`DIM c&`, `FUNCTION Big&(...)`) it is that name wherever it is met.

**DEFINT and its relatives** give a type to names that are declared without
one, by their first letter, from that statement on:

```basic
DEFINT I-N              ' also DEFLNG, DEFSNG, DEFDBL, DEFSTR
DEFSTR S, T-V
DIM i, n, s             ' two INTEGERs and a STRING
SUB Show(k, text$)      ' k is an INTEGER
```

They cover `DIM` (and `STATIC`, `COMMON`), parameters, the result of a
`FUNCTION` or `DEF FN`, and arrays in a TYPE. A variable must still be
declared; and a name no DEF statement covers still needs its type written,
since there is no default of SINGLE.

**COMMON** declares variables shared with every SUB — which is what
`DIM SHARED` does, one program being the whole of it here:
`COMMON SHARED total AS INTEGER, title$`.

**Fixed-length strings.** `DIM code AS STRING * 5` is a string that always
holds exactly five characters: assigning to it pads with spaces or cuts.
The length is a number or a CONST and is counted in bytes. It works as a
variable, as the element type of an array, and as a field of a TYPE, where
it gives the record a fixed layout (see [Record Files](#record-files)). It
starts out as that many spaces. (A field given its value inside a struct
literal — `Rec{nm: "ab"}` — is taken as written; assign to it to have it
padded.)

**Array bounds.** `DIM a(1 TO 10)` has subscripts 1 to 10; `DIM t(-5 TO 5)`
eleven of them around zero; `DIM g(1 TO 3, 0 TO 4)` gives each subscript its
own. `LBOUND(a)` and `UBOUND(a)` report them, and `UBOUND(g, 2)` the bound
of the second subscript. The lower bound must be known when compiling (a
number or a CONST); the upper one may be worked out. `REDIM a(1 TO n)`
resizes, and an array keeps the lower bound it was first given. The bounds
belong to the variable: handed to a SUB as `a AS []INTEGER`, the same
elements count from 0 (or the OPTION BASE) there.

**Arrays in a TYPE.** `scores(1 TO 5) AS INTEGER` inside a `TYPE` is an
array stored in the record and copied with it; its bounds are numbers or
CONSTs. (A field written `scores AS []INTEGER` is a Go slice, which the
record only refers to.)

**SUB and FUNCTION.** `SUB Banner` with no brackets takes no parameters;
so does `FUNCTION Answer%` (called as `Answer%()`). `SUB Counter STATIC`
makes every variable the routine DIMs keep its value from one call to the
next — except one whose size or starting value is worked out when the
routine runs, which stays an ordinary local.

**DEF FN** has a long form, for a function that does not fit on a line. It
sets its result by assigning to its name and may leave early with
`EXIT DEF`:

```basic
DEF FNclamp (v, lo, hi)
    IF v < lo THEN
        FNclamp = lo
        EXIT DEF
    END IF
    IF v > hi THEN FNclamp = hi ELSE FNclamp = v
END DEF
```

**Statements on strings.** `MID$(s$, start, count) = text$` writes text over
part of a string without changing its length. `LSET s$ = text$` and
`RSET s$ = text$` put text at the left or the right of the space the string
already takes up.

**Metacommands.** `'$INCLUDE: 'file'` (or `REM $INCLUDE: 'file'`) is
[`INCLUDE "file"`](#program-structure), confined to the project directory in
the same way. `'$DYNAMIC` and `'$STATIC` are read and change nothing: every
array can be REDIMmed.

## Coming from Classic BASIC

Programs written for QBasic, GW-BASIC and their relatives mostly read as
DBasic already. What carries over:

- A program that just starts at the top, with no `SUB Main`
- Line numbers, `GOTO`, `GOSUB`…`RETURN`, `ON n GOTO/GOSUB`, `IF x THEN 100`
- Colons between statements; `?` for `PRINT`; `REM`
- `PRINT` with `;` and `,`, `TAB`, `SPC`, `PRINT USING`
- `INPUT` of several values, `LINE INPUT`
- `DATA`, `READ`, `RESTORE`
- `DIM a(10)` with subscripts 0 to 10, `DIM a(1 TO 10)`, grids, `REDIM`, `ERASE`, `LBOUND`/`UBOUND` (of any subscript)
- `OPEN`/`PRINT #`/`INPUT #`/`LINE INPUT #`/`EOF`/`CLOSE`, and the old `OPEN "I", #1, name$`
- RANDOM and BINARY files: `GET`, `PUT`, `FIELD`, `LSET`/`RSET`, `MKI$`/`CVI` and family, `SEEK`, `LOF`, `LOC`, `INPUT$(n, #f)`
- `NAME`, `KILL`, `MKDIR`, `RMDIR`, `CHDIR`, `FILES`
- `name$`, `count%`, `total&`, `ratio!`, `sum#` type suffixes, on names and on numbers; `1D+2`; `LEFT$`, `MID$`, `CHR$` and friends
- `DEFINT` / `DEFLNG` / `DEFSNG` / `DEFDBL` / `DEFSTR`, `COMMON`, `STRING * n`, arrays inside a `TYPE`
- `DEF FN` on one line or up to `END DEF`, `SWAP`, `RANDOMIZE TIMER`, `RND`, `TIMER`, `CLS`, `LOCATE`, `COLOR`, `BEEP`, `SLEEP`
- `WRITE`, `LPRINT`, `POS(0)`, `CSRLIN`, `WIDTH`, `VIEW PRINT`, `INPUT$(n)`
- `ON ERROR GOTO`, `RESUME`, `RESUME NEXT`, `RESUME label`, `ERR`, `ERL`, `ERROR n`
- `INKEY$`; `ON TIMER(n) GOSUB`, `TIMER ON/OFF/STOP`; `ON KEY(n) GOSUB`, `KEY(n) ON/OFF/STOP`
- Variables that are never declared, in a program that begins `OPTION IMPLICIT`
- `MOD` on fractions, `EQV`, `IMP`, the `MID$(...) =` statement, `NEXT j, i`
- `SHELL`, `ENVIRON`, `COMMAND$`, `CHAIN`; `CLEAR`, `TRON`, `TROFF` and `FRE` (accepted)
- `'$INCLUDE: 'file'`, `'$DYNAMIC`, `'$STATIC`
- Returning a value by assigning to the function's name
- Calling a `SUB` without brackets; `SUB name` and `SUB name STATIC`; `CALL`; `DECLARE`
- Names in any mixture of upper and lower case

The measured, feature-by-feature account is [CONFORMANCE.md](CONFORMANCE.md).

What is different, and why:

| Classic BASIC | DBasic |
|---------------|--------|
| A variable springs into being when first mentioned | Only in a program that says `OPTION IMPLICIT` (see [Undeclared Variables](#undeclared-variables-option-implicit)). Otherwise every variable is declared with `DIM` (or `LET`): a misspelt name is an error, not a new variable holding zero. |
| `/` always gives a fraction | `/` between two whole numbers gives a whole number (`7 / 2` is 3). Write a fraction on either side — `7 / 2.0`, `n / 2.0` — or `DOUBLE(a) / b`. |
| `AND`, `OR`, `NOT`, `EQV`, `IMP` work bit by bit on numbers | They are logical: a number counts as true if it is not zero. For bits use `BitAnd`, `BitOr`, `BitXor`, `BitNot`, `BitAndNot`. |
| `PRINT 5` shows ` 5 ` with spaces around it | Numbers print with no padding; put the spaces in your strings. |
| `GOSUB` routines can sit anywhere | A subroutine's label must be at the outer level of its routine (see [GOTO, GOSUB and line numbers](#goto-gosub-and-line-numbers)). |
| `GOTO` can jump into a loop | `GOTO` can leave a block but not enter one. |
| `ON ERROR GOTO` traps any run-time error | It traps the errors of whole statements — a missing file, a division by zero, a subscript out of range, `ERROR n` — but not one in the condition of an IF or a loop; and the handler's label sits at the outer level of its routine. See [Run-time Errors](#run-time-errors-on-error-goto-and-resume). New code checks the `ERROR` a call hands back instead. |
| `SCREEN`, `PSET`, `LINE`, `CIRCLE`, `SOUND`, `PLAY` | Not built in: a terminal has no pixels and no speaker. For graphics and sound use Ebitengine (`examples/games`); for full-screen text, the Charm packages (`examples/DBtui`). |
| `ON PEN`, `ON STRIG`, `ON COM`, `ON PLAY` | Not supported. The clock and the keyboard can be trapped: see [ON TIMER and ON KEY](#on-timer-and-on-key). |
| `PRINT` shows each item before working out the next | So it does for `POS(0)`, `CSRLIN` and `INKEY$`: `PRINT "abc"; POS(0)` shows 4. A FUNCTION of your own that prints is still called before the line it is in appears. |
| `PEEK`, `POKE`, `DEF SEG`, `VARPTR`, `CALL ABSOLUTE` | Not supported: a Go program has no flat memory to address. Use `BYTES` for bytes and `@x` / `POINTER TO` for pointers. |
| `LPRINT` prints on the printer | It writes to standard error. |
| `SLEEP` and `INPUT$(1)` take a single keypress | They wait for Enter, since a terminal sends a line at a time. |
| `INTEGER` is 16 bits and `LONG` 32 | Both are 64-bit. In a record file they are still written as 2 and 4 bytes, and a value that does not fit is error 6. |
| An array handed to a SUB keeps its bounds | `DIM a(1 TO 10)` counts from 1 where it is declared; inside a SUB that receives it as `a AS []INTEGER` it counts from 0 (or the OPTION BASE). |
| `CHAIN "PROG.BAS"` loads and runs a source file | `CHAIN` runs a program that has been built. `RUN` on its own is refused. |

---

### Declaration Keywords
`DIM`, `LET`, `CONST`, `TYPE`, `AS`, `EMBED`, `IMPLEMENTS`, `REDIM`, `PRESERVE`, `STATIC`, `SHARED`, `OPTION`, `EXPLICIT`, `BASE`

### Data Type Keywords
`INTEGER`, `LONG`, `SINGLE`, `DOUBLE`, `STRING`, `BOOLEAN`, `BYTES`, `BSTRING`, `JSON`, `POINTER`, `CHAN`, `MAP`, `ANY`, `ERROR`

### Control Flow Keywords
`IF`, `THEN`, `ELSE`, `ELSEIF`, `ENDIF`, `FOR`, `TO`, `STEP`, `NEXT`, `WHILE`, `WEND`, `DO`, `LOOP`, `UNTIL`, `EXIT`, `CONTINUE`, `SELECT`, `CASE`, `END`, `GOTO`, `RETURN`, `DEFER`, `WITH`

### Function Keywords
`SUB`, `FUNCTION`, `BYREF`, `BYVAL`, `DECLARE`, `CALL`

### Error-Handling Keywords
`ONERR`, `GOFUNC` — see [Error Handling → ONERR](#onerr--automatic-err-checks). DBasic has no `TRY`/`CATCH`/`FINALLY`.

### Logical Keywords
`AND`, `OR`, `NOT`, `XOR`, `MOD`

### Value Keywords
`TRUE`, `FALSE`, `NIL`

### I/O Keywords
`PRINT`, `INPUT`, `LINE INPUT`, `REM`

### Go Integration Keywords
`IMPORT`, `SPAWN`, `SEND`, `RECEIVE`, `FROM`, `MAKE_CHAN`, `OF`, `INCLUDE`

---

## Compiler Usage

```bash
# Compile to executable
dbasic build program.dbas -o program

# Compile and run
dbasic run program.dbas
dbasic run program.dbas -- notes.txt --verbose   # arguments for the program go after --

# Output generated Go code
dbasic emit program.dbas
dbasic emit -o outdir program.dbas   # main.go and any files it needs beside it, into outdir

# Check for errors only
dbasic check program.dbas

# Reformat source (token-stream, comment-preserving, idempotent)
dbasic fmt program.dbas              # print to stdout
dbasic fmt -w program.dbas           # write back in place
dbasic fmt -l examples/*.dbas        # list files needing formatting

# Generate Markdown API docs from a .dbas file (top-level decls + leading ' comments)
dbasic doc program.dbas              # print Markdown to stdout
dbasic doc -o api.md program.dbas    # write to api.md

# Run *_test.dbas files; subs named Test* are invoked in a recover() wrapper
dbasic test                          # current dir, recursive
dbasic test ./tests
dbasic test mypkg_test.dbas          # single file

# Cross-compile (auto-disables CGO; .exe added for windows targets)
dbasic build program.dbas --target windows/amd64
dbasic build program.dbas --target linux/arm64
dbasic build program.dbas --target darwin/arm64

# Build using only cached Go modules (when proxy.golang.org is unreachable)
dbasic build program.dbas --offline

# Show version
dbasic version

# Show help
dbasic help
```

Limits the compiler sets so that a damaged or hostile file cannot hang or
crash it: an expression, type or block nested more than 500 levels deep is
an error; an error message shows at most 240 characters of its source line;
`dbasic fmt` indents at most 100 levels; an `EMBEDDED` pattern may name at
most 100,000 files and directories. No real program comes near any of them.

### Embedding Files (`EMBEDDED`)

`EMBEDDED` declares a program-wide variable whose value is the contents of
files, put into the program when it is built. It is Go's `//go:embed`; the
files are not needed when the program runs.

```basic
IMPORT "embed"

EMBEDDED banner$ FROM "banner.txt"                           ' a STRING
EMBEDDED logo AS BYTES FROM "img/logo.png"                   ' the bytes
EMBEDDED site AS embed.FS FROM "static", "templates/*.html"  ' files and directories

SUB Main()
    PRINT banner$
    DIM page AS BYTES, err AS ERROR
    page, err = site.ReadFile("static/index.html")
END SUB
```

- With no `AS` the variable is a STRING. A STRING or BYTES holds exactly one
  file. An `embed.FS` (which needs `IMPORT "embed"`) holds any number: each
  path names a file, a directory with everything under it, or a pattern
  with `*`, `?` and `[ ]`. Inside the `embed.FS` a file keeps its path.
- It is written at the top level, outside any SUB or FUNCTION.
- **Paths are relative to the program** — the `.dbas` file given to
  `dbasic` — with `/` between the parts, and are **confined to its
  directory**, as `INCLUDE` is: no absolute path, no `..`, and a symbolic
  link that leads outside is refused (`escapes the project directory`)
  unless `--allow-external-includes` is given. A `.go` file or a `go.mod`
  in the project's top directory cannot be embedded, since copied beside the
  generated Go it would be built into the program; keep such files in a
  subdirectory.
- The word is `EMBEDDED` because `EMBED` already means something else:
  placing a type inside a `TYPE`. It is not reserved.

The other `//go:` directives have no spelling. `//go:build` is not needed —
a program is one file, and `dbasic build --target os/arch` picks the system;
`//go:generate` belongs to `go generate`, not to a program.

### Calling C (`CGO`)

C source goes between `CGO` and `END CGO`, and `IMPORT "C"` makes it visible
as `C.name`, exactly as in Go:

```basic
CGO
#include <stdlib.h>
#include <string.h>
static int add(int a, int b) { return a + b; }
END CGO
IMPORT "C"
IMPORT "unsafe"

SUB Main()
    PRINT INTEGER(C.add(2, 3))
    DIM cs = C.CString("hello")
    DEFER C.free(unsafe.Pointer(cs))
    PRINT INTEGER(C.strlen(cs)); " "; C.GoString(cs)
END SUB
```

- The lines of the block are C, not BASIC, and are taken exactly as they
  stand: an apostrophe there is a character constant, not a comment, and
  `dbasic fmt` leaves them alone. `#cgo` lines (`#cgo LDFLAGS: -lm`) work as
  they do in Go.
- `CGO` is not a reserved word. It begins a block only when it stands alone
  on its line and a line reading `END CGO` follows; the block is written at
  the top level. Several blocks are joined in order.
- C's types are Go's `C.int`, `C.double`, `C.point` …; convert at the
  boundary (`INTEGER(C.add(2, 3))`, `C.int(n)`). DBasic does not look into
  C, so nothing is converted for you.
- **Building needs a C compiler** (gcc or clang) and cgo switched on. Where
  either is missing `dbasic build` says so: `this program uses cgo … and no
  C compiler was found`. A cross-build with `--target` is refused, since
  those are made with cgo off.
- **Trust.** The C is compiled when the program is built, and `#cgo` lines
  pass flags to the C compiler: building a program with a CGO block runs
  what the block says at build time, not only at run time. `dbasic check`,
  `emit`, `fmt` and `doc` never compile it. In the generated Go the block is
  a comment and cannot be anything else (see the README's Security / Trust
  Model).

### Explicit Generic Instantiation

When Go's type inference can't pin the type parameters, use the `(OF T1, T2, ...)` form to specify them explicitly:

```basic
IMPORT "slices"

SUB Main()
    DIM nums AS []INTEGER = [3, 1, 4, 1, 5, 9, 2, 6]
    slices.Sort(OF []INTEGER)(nums)   ' emits: slices.Sort[[]int](nums)
END SUB
```

`go build` errors and runtime panics are reported against your `.dbas`
source file and line number, not the temporary `main.go` — DBasic emits
`//line` directives during transpilation that the Go compiler honors
natively.

### Debugging

Because of those `//line` directives, the standard Go debugger
[Delve](https://github.com/go-delve/delve) sees DBasic source files
directly. Build with debug symbols (the default), then run dlv
against the resulting binary and set breakpoints in `.dbas` files:

```bash
dbasic build hello.dbas -o hello
dlv exec ./hello
(dlv) break hello.dbas:23
(dlv) continue
(dlv) print myVar
```

Delve resolves `.dbas:line` directly to the matching machine
instruction. Run `dlv` from the directory containing the `.dbas`
source so it can find the file by its `//line`-recorded relative
path.

### Editor Support (LSP)

`dbasic-lsp` is a Language Server Protocol implementation for any LSP-aware editor (VS Code, Neovim, Helix, Emacs, JetBrains). It runs over stdio and provides:

| Capability | What it does |
|-----------|--------------|
| Diagnostics | Live parse + analyze errors as you type |
| Document symbols | File outline (TYPEs, SUBs, FUNCTIONs, fields) |
| Hover | Signature info for top-level identifiers |
| Go-to-definition | Jump to top-level decl |
| Find references | Locate every use, scope-aware (locals stay in their sub) |
| Rename | Rename a symbol with the same scope rules |
| Completions | Keywords + top-level idents; type-narrowed members after `.` |
| Signature help | Parameter info inside a `(...)` call |

Install with `go install ./cmd/dbasic-lsp`. The VS Code package at `tools/vscode-dbasic/` bundles it for VS Code; for Neovim, point your LSP client at the `dbasic-lsp` binary for `*.dbas` files.

### Go-Build Errors Are DBasic-Flavored

When the Go compiler reports an error against generated code, DBasic strips the `# dbasic_program` package header and rewrites common Go phrasings into BASIC-flavored ones. For example, `cannot use X (variable of type T1) as T2 value in argument to F` becomes `type mismatch: X is T1 but F expects T2`. The file:line in the error always points to your `.dbas` source via `//line`.

---

## Example Program

```basic
' Complete example demonstrating DBasic features

IMPORT "fmt" AS fmt
IMPORT "strings" AS strings

' Type definition
TYPE Task
    DIM ID AS INTEGER
    DIM Title AS STRING
    DIM Done AS BOOLEAN
END TYPE

' Method on Task
FUNCTION (t AS Task) String() AS STRING
    DIM status AS STRING
    IF t.Done THEN
        status = "[X]"
    ELSE
        status = "[ ]"
    ENDIF
    RETURN fmt.Sprintf("%s %d: %s", status, t.ID, t.Title)
END FUNCTION

' Global task list
DIM tasks AS []Task

' Add a task
SUB AddTask(title AS STRING)
    DIM t AS Task
    t.ID = Len(tasks) + 1
    t.Title = title
    t.Done = FALSE
    tasks = APPEND(tasks, t)
END SUB

' Mark task as done
SUB CompleteTask(id AS INTEGER)
    FOR i = 0 TO Len(tasks) - 1
        IF tasks[i].ID = id THEN
            tasks[i].Done = TRUE
            RETURN
        ENDIF
    NEXT
END SUB

' List all tasks
SUB ListTasks()
    IF Len(tasks) = 0 THEN
        PRINT "No tasks."
        RETURN
    ENDIF

    PRINT "Tasks:"
    PRINT strings.Repeat("-", 40)
    FOR i = 0 TO Len(tasks) - 1
        PRINT tasks[i].String()
    NEXT
END SUB

' Entry point
SUB Main()
    PRINT "Task Manager Demo"
    PRINT ""

    AddTask("Learn DBasic")
    AddTask("Build an app")
    AddTask("Deploy to production")

    ListTasks()

    PRINT ""
    PRINT "Completing task 1..."
    CompleteTask(1)

    PRINT ""
    ListTasks()
END SUB
```

---

*DBasic - A Modern BASIC for the Go Era*
