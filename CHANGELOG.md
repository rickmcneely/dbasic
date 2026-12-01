# Changelog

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
