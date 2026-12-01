# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Goals - THESE ARE ABSOLUTES!!!

1. DBasic is a Cross-Platform BASIC language transpiler, written entirely in Go.
2. DBasic maintains the simplicity of BASIC with the versatility and speed of Go.
3. DBasic is able to use ALL Go Packages.
4. VDBTerm is a clone of Visual Basic DOS Pro.
5. VDBTerm is written entirely in DBasic using github.com/charmbracelet packages for the TUI implementation.
6. VDBTerm will be able to write Cross-Platform TUI programs that are programmed in DBasic and have all of the benefits of DBasic.

## Build Commands

```bash
# Build the DBasic compiler itself (from repo root)
go build -o dbasic ./cmd/dbasic
go install ./cmd/dbasic

# Build the LSP server (for editor diagnostics)
go build -o dbasic-lsp ./cmd/dbasic-lsp
go install ./cmd/dbasic-lsp

# Check DBasic source for errors (no compilation)
dbasic check myfile.dbas

# Format DBasic source (prints to stdout; -w writes back, -l lists files needing formatting)
dbasic fmt myfile.dbas
dbasic fmt -w examples/*.dbas

# Generate Markdown API docs from a .dbas file (top-level decls + leading ' comments)
dbasic doc myfile.dbas              # prints Markdown to stdout
dbasic doc -o api.md myfile.dbas    # writes to api.md

# Run *_test.dbas files (subs named Test*); each runs in a recover() wrapper
dbasic test                          # current dir, recursive
dbasic test ./tests
dbasic test mypkg_test.dbas          # single file

# Build a DBasic program to executable
dbasic build myfile.dbas -o myprogram

# Compile and run immediately
dbasic run myfile.dbas

# View generated Go code (useful for debugging transpilation)
dbasic emit myfile.dbas

# Cross-compile (auto-disables CGO; .exe added for windows targets)
dbasic build myfile.dbas --target windows/amd64
dbasic build myfile.dbas --target linux/arm64

# Build using only cached Go modules (when proxy.golang.org is unreachable)
dbasic build myfile.dbas --offline

# Run compiler tests (GOWORK=off: a go.work above the repo otherwise hijacks ./...)
GOWORK=off go test ./pkg/... ./cmd/...
GOWORK=off go test -short ./pkg/...      # skip the tests that build and run real programs

# Everything at once: tests, all examples, cross-builds, Windows runs under Wine, the DBtui suites
tools/verify.sh                          # --no-dbtui / --no-wine to skip the slow parts

# Rewrite the expected output of the end-to-end programs after an intended change
GOWORK=off go test ./pkg/codegen -run TestProgramsRun -update
```

## Compilation Chain

```
.dbas source → DBasic Compiler (lexer → parser → analyzer → codegen) → Go source → go build → native binary
```

The DBasic compiler transpiles `.dbas` files to Go, writes a temporary `main.go`, runs `go build`, and produces a native executable. A program either has a `SUB Main()` entry point or, classic-style, simply starts at its first statement (the parser's `WrapTopLevel` turns the loose top-level statements into Main; every pipeline — `compile`, `dbasic test`, the LSP's diagnostics — must call it after `ParseProgram`).

## Compiler Architecture (pkg/)

- **lexer/** - Tokenizes `.dbas` source into tokens. `token.go` defines all token types (keywords, operators, literals) and `SoftKeywords`, the reserved words that may also be used as names.
- **parser/** - Parses tokens into an AST. `ast.go`/`ast_ext.go` define the node types; `parser.go` holds the core grammar and `parser_ext.go` the classic-BASIC statements (GOSUB, DATA/READ, OPEN, PRINT USING ...) and Go-facing constructs (INTERFACE, ENUM, FOR EACH, channel SELECT, SELECT TYPE). `walk.go` has `Inspect`, the one generic tree walk — use it rather than hand-writing another recursive descent over statements.
- **analyzer/** - Semantic analysis: type checking, symbol resolution, scope validation (`analyzer.go`, `analyzer_ext.go`). It also (a) respells every resolved name the way it was declared, which is what makes DBasic case-insensitive, and (b) records the type of every expression in `Info.ExprTypes` for the code generator.
- **preprocessor/** - Handles `INCLUDE` directives by inlining referenced files before parsing.
- **codegen/** - Generates Go source from the AST (`codegen.go`, `codegen_ext.go`). Injects runtime helpers (Mid, Sng, RndInt, etc.; the classic-BASIC ones are in `runtime_ext.go`) into the output. Each DBasic type maps to a Go type (INTEGER→int, DOUBLE→float64, BYTES→[]byte, etc.). The program body is generated FIRST and the header (imports, helpers) last, so an emitter says what it needs with `g.needImport(...)` / `g.useRuntime(...)` at the point it emits — there is no separate pre-scan to keep in step.
- **runtime/** - Runtime helper functions injected into generated code.
- **errors/** - Error reporting with source location tracking.

## DBasic Language Pitfalls

These are non-obvious behaviors that cause build failures. Always follow these rules when writing `.dbas` code:

1. **AND/OR/XOR/NOT accept boolean OR numeric operands**, and so do IF/WHILE/DO conditions. Booleans are canonical; numeric operands use truthiness (`0` is false, non-zero is true). The wrap `(x != 0)` is applied wherever the analyzer knows the operand is a number — variables, literals, arithmetic, calls to DBasic functions and built-ins, fields of DBasic types. A value from a Go package has no known type and is passed through as-is, so there Go's strict bool rules still apply (`IF goThing.Count() <> 0 THEN`). They are *logical* operators; bitwise work is `BitAnd`/`BitOr`/`BitXor`/`BitNot` and `<<`/`>>`.

2. **Most reserved words can be used as names** (`step`, `type`, `base`, `from`, `to`, `json.Marshal`, a TYPE called `Base`) — see `lexer.SoftKeywords`. The hard ones that never can: DIM, AS, LET, CONST, IF, THEN, ELSE, ELSEIF, END, ENDIF, FOR, NEXT, WHILE, WEND, DO, LOOP, SELECT, CASE, GOTO, GOSUB, RETURN, SUB, FUNCTION, BYREF, BYVAL, OF, AND, OR, NOT, XOR, MOD, TRUE, FALSE, NIL, PRINT, IMPORT. Any keyword is allowed as a member name after a dot (`obj.String()`, `err.Error()`).

3. **DIM rebind is allowed only with the same type.** `DIM x AS INTEGER` then later `DIM x AS INTEGER = 5` is fine — it compiles to an assignment. Type-changing rebinds (`DIM x AS INTEGER` then `DIM x AS STRING`) still error. The code generator mirrors Go's block scopes (`generateScopedBlock`), so a second `DIM visW` in a *sibling* block is a fresh declaration, not a broken assignment to a variable Go has already forgotten.

4. **Sng() required for float32 arguments.** All Ebitengine `vector.DrawFilledRect`/`DrawFilledCircle` calls need `Sng()` wrapping for integer→float32 conversion.

5. **Unused variables are fine.** Go refuses a variable that is declared and never read; BASIC has no such rule, so codegen emits `_ = name` after a DIM/LET whose variable the routine never reads (`countReads`/`markIfUnread`).

6. **Mid() is 1-based.** `Mid(layout[y], x + 1, 1)` gets the character at 0-based position `x`.

7. **APPEND has two forms.** As an expression: `names = APPEND(names, "Alice")`. As a statement: `APPEND(names, "Alice")` — mutates in place, and the target may be a variable, a field (`box.Items`) or an element.

8. **`DEFER` requires a function call**, not a statement. Wrap inline cleanup in a small helper sub if needed (`SUB Cleanup(label) ... END SUB`, then `DEFER Cleanup("...")`).

9. **`MAP OF K TO V` is auto-initialized.** `DIM m AS MAP OF STRING TO INTEGER` produces a writable empty map — no explicit `MAKE` call needed.

10. **`FOR i = 1 TO 10` auto-declares `i`** if it is not already in scope (as a DOUBLE when a bound or the STEP is fractional). Pre-declaring with `DIM i AS INTEGER` is still allowed. `FOR EACH v IN xs` / `FOR EACH k, v IN xs` walks lists, maps, strings, channels and counts; its variables exist only inside the loop.

11. **Cross-compiling: use `dbasic build --target os/arch`.** Auto-disables CGO and appends `.exe` for windows targets. Examples: `--target windows/amd64`, `--target linux/arm64`, `--target darwin/arm64`. The legacy `dbasic emit` + manual `go build` path still works.

12. **Build offline: use `dbasic build --offline`** when proxy.golang.org is unreachable but you have the modules cached in `$GOMODCACHE`. Pins each non-stdlib import to the latest cached version compatible with the project's Go directive, then runs `go mod tidy` and `go build` with `GOPROXY=off GOSUMDB=off`.

13. **Go-build error messages reference your `.dbas` source.** Codegen emits `//line` directives, so `cannot use X as Y` and similar Go errors point to the original `.dbas:line`, not a temp `main.go`. Line and column numbers are both exact: line numbers hold for tokens that end a line (a bare `RETURN`, `CONTINUE`, `WEND`, `ENDIF`), and every token — names, numbers and strings included — reports the column it *starts* at, so the error caret lands on the token rather than just past it.

14. **Delve sees `.dbas` source directly.** Because of the `//line` directives, the standard Go debugger picks up DBasic source. Build, then `dlv exec ./prog` and set breakpoints with `break foo.dbas:42`. Run dlv from the directory containing the `.dbas` source.

15. **23 runtime functions are now callable**, having existed in `pkg/runtime` but never been registered: `Split`, `Join`, `Reverse`, `InstrRev`, `Hex`/`Oct`/`Bin`, `ArrayLen`, `Input`/`InputInt`/`InputFloat`, `DirExists`, `CopyFile`, `ListDir`, `GetCwd`/`SetCwd`, `BaseName`/`DirName`/`JoinPath`, `Environ`/`SetEnviron`, `GetArgs`, `Exit`, `Weekday`. The ones that can fail return `ERROR` so they work with ONERR. Two notes: (a) **a program's own function shadows a built-in of the same name** — the analyzer allows the redefinition and codegen suppresses its helper, so adding built-ins cannot break existing code (DBtui's own `joinPath`/`baseName`/`dirName` would otherwise have broken); (b) `Input` and `Exit` double as statement keywords and are told apart by the bracket — `INPUT name` vs `Input("? ")`, `EXIT FOR` vs `Exit(1)`. All input paths (`INPUT`, `LINE INPUT`, `Input()`) now share one reader; they used to make one each, and mixing them silently skipped lines.

16. **Builtins are checked against the code generator by a test.** Every name the analyzer accepts must have an entry in `runtimeFuncDefs` (or be listed in `emittedInline` in `TestEveryBuiltinCanBeEmitted` if codegen rewrites it, as it does for `NewError`/`Errorf`/`Printf`/`Sprintf`/`UBound`/`LBound`/`Erase`), and any helper using a package must list it in `runtimeFuncImports`; a helper that calls another lists it in `runtimeFuncDeps`. Adding a builtin means adding all the halves; the tests in `pkg/codegen/codegen_test.go` will tell you if you forget. A package alias beats a builtin of the same name (`time.Now()` vs the builtin `Time`, `color.RGBA` vs `Color`) — see `isPackageName`.

17. **`dbasic emit` output is deterministic.** The same `.dbas` always produces byte-identical Go, so `emit` output can be diffed or used as a golden file. Getting there meant sorting the two maps that have no natural order (imports — which also matches gofmt — and injected runtime helpers) and recording source order for the two that do (`StructLiteral.Order`, `JSONLiteral.Order`), since struct and JSON literal fields are stored in maps. Emit struct/JSON literal fields via `literalKeyOrder`, never by ranging the map: Go randomises map iteration and the generated code would change on every build.

18. **`dbasic-lsp` provides editor language support.** The LSP binary at `cmd/dbasic-lsp` runs over stdio and publishes: parse + analyze diagnostics; document symbols (file outline); hover (signature for top-level identifiers); go-to-definition; completions (keywords + top-level idents, member completions after `.`); find-references; rename. Wire it up in any LSP-aware editor (VS Code, Neovim, Helix, etc.). Note: rename and find-references are document-wide and do not honor scope — a local variable and a top-level symbol with the same name are treated as the same. Workable for top-level symbols (subs, functions, types, constants).

19. **Statement words that are not reserved at all.** `SWAP`, `DATA`, `READ`, `RESTORE`, `ON`, `OPEN`, `CLOSE`, `WRITE`, `RANDOMIZE`, `CLS`, `BEEP`, `LOCATE`, `COLOR`, `SLEEP`, `ERASE`, `DEF`, `INTERFACE`, `ENUM`, `EACH`, `IN`, `IS`, `USING`, `STOP`, `SYSTEM` are plain identifiers to the lexer. `parseClassicStatement` recognises them only at the start of a statement and only when what follows could not make the word a variable or a call (`data = 5`, `open(x)`, a `SUB Swap` all keep working). Add new classic statements the same way rather than reserving more words.

20. **Explicit Go generic instantiation:** use `pkg.Func(OF T1, T2)(args)` when type inference can't resolve the type parameters. Example: `slices.Sort(OF []INTEGER)(nums)` emits `slices.Sort[[]int](nums)`.

21. **`dbasic fmt` is a token-stream formatter.** Comment-preserving, idempotent. Default prints to stdout; `-w` writes back; `-l` lists files whose formatting differs from the formatter's output.

22. **Classic-BASIC statements supported.** A program may start at the top with no `SUB Main`; line numbers; `GOTO`, `GOSUB`…`RETURN`, `ON n GOTO/GOSUB`; `DATA`/`READ`/`RESTORE`; `PRINT` with `;` (tight) and `,` (14-column zones), `TAB`, `SPC`, `PRINT USING`, `?`; `INPUT a, b` into typed variables; `OPEN`/`PRINT #`/`WRITE #`/`INPUT #`/`LINE INPUT #`/`EOF`/`CLOSE`; `DEF FN`; `SWAP`; colons between statements; `name$`/`n%`/`x#`/`y!` suffixes and `LEFT$`-style function names; a SUB called without brackets; a FUNCTION's result set by assigning to its name; REM, REDIM [PRESERVE], STATIC, SHARED, OPTION EXPLICIT/BASE, DECLARE, CALL, LINE INPUT. **`DIM a(10)` has subscripts 0 to 10** (eleven elements, as in QBasic; under OPTION BASE 1 it is 1 to 10) and `a(i)` indexes it. GOSUB subroutines become local closures (`generateWithGosubs`), so the label…RETURN text must sit at the outer level of its routine. Deliberately NOT supported: implicit (undeclared) variables, bitwise AND/OR, `/` as always-fractional division (`7 / 2` is 3), `INKEY$`, graphics. The full list is "Coming from Classic BASIC" in `docs/LANGUAGE_REFERENCE.md`.

23. **`WITH obj ... END WITH`** allows `.field` shorthand inside the block. Parser pushes the receiver expression onto a WITH stack; `.field` parses as `receiver.field` directly (QB-style — no synthetic copy, so assignments through `.field` reach the original). Nested WITHs are supported via stack push/pop. Single-line `IF .. THEN x ELSE y` also parses now.

24. **`dbasic test [path]`** runs `*_test.dbas` files. Any `SUB Test*` is invoked in a `recover()` wrapper; failures (panics, including those raised by `PANIC()`) are caught and reported as FAIL with the panic message. Exits non-zero if any test fails.

25. **VS Code extension** lives at `vscode-dbasic/`. Provides syntax highlighting, snippets, and LSP integration. Build with `cd vscode-dbasic && npm install && npx vsce package`. Requires `dbasic-lsp` on PATH (or set `dbasic.lspPath` in settings; set `dbasic.lspEnabled` to `false` for grammar-only mode).

26. **Error handling is Go-idiomatic; there is NO try/catch.** The default pattern is multi-return + explicit check: `data, err = os.ReadFile("x"); IF err <> NIL THEN ...`. As sugar, `ONERR GOTO Label` / `ONERR GOFUNC Handler` instructs the compiler to *automatically* emit `if err != nil { goto Label }` / `if err != nil { Handler(err); return }` after every multi-assignment whose final value is of type ERROR. `ONERR GOTO 0` clears the active handler. ONERR is per-function and lexical — no defer/recover, no exceptions. When a function uses `ONERR GOTO`, codegen automatically hoists every non-`STATIC` `DIM` to the function top so Go's "goto cannot jump over a declaration" rule never bites — you can write DIMs anywhere in the body. `ONERR GOFUNC` emits a bare `return` after the handler; in a FUNCTION that returns the result as it stands (zero if nothing set it), so use ONERR GOTO when the function must hand back particular values. `ON ERROR GOTO label` is accepted as another spelling of `ONERR GOTO label`. The full demo lives at `examples/onerr.dbas`; the formal language reference is in `docs/LANGUAGE_REFERENCE.md`.

27. **`INCLUDE` is confined to the project directory.** The preprocessor (`pkg/preprocessor`) rejects INCLUDE targets that escape the directory of the top-level `.dbas` file — absolute paths and `../` traversal both fail with "escapes the project directory". This is a path-traversal guard so `check`/`fmt`/`doc`/`emit` on an untrusted file can't read arbitrary files. All in-tree examples (DBtui, `examples/include`) use only in-project relative includes, so they're unaffected. The `--allow-external-includes` build/check flag (wired via `pp.SetAllowExternal`) opts out. The security posture of the whole toolchain is documented in the README's "Security / Trust Model" section.

28. **Directional channels, `<-ch` operator, and comma-ok RECEIVE.** `CHAN OF T` is bidirectional (`chan T`); prefix with `RECEIVE`/`SEND` for `RECEIVE CHAN OF T` (`<-chan T`) and `SEND CHAN OF T` (`chan<- T`). Naming the direction is required to capture a Go API that returns a directional channel — a bidirectional `CHAN OF T` variable is *not* assignable from a `<-chan T` (Go rejects it), and multi-assign emits `=` (no `:=` inference), so the receiving variable must be pre-declared with the right direction: `DIM winCh AS RECEIVE CHAN OF ssh.Window`. Receiving has two spellings: the `RECEIVE v FROM ch` / `RECEIVE v, ok FROM ch` statements, and the `<-ch` operator expression (`v = <-ch`, `v, ok = <-ch`, `foo(<-ch)`, `(<-ch) + 1`). The comma-ok flag goes FALSE once the channel is closed and drained. Lexer note: `<-` is tokenized whenever the `<` and `-` are adjacent (as in Go), so a comparison against a negative needs a space — write `x < -5`, not `x<-5`. See `examples/termserve/termserve.dbas` (`watchResize`) for real interop use.

29. **`CONTINUE` skips to the next loop pass.** `CONTINUE`, `CONTINUE FOR`, `CONTINUE WHILE` and `CONTINUE DO` all mean the same thing — naming the loop kind is documentation only, and like `EXIT` it acts on the innermost enclosing loop. It is a *contextual* keyword (same machinery as pitfall 19), so `CONTINUE` still works as a variable or field name; it is only a statement when it starts one and is followed by `FOR`/`WHILE`/`DO`/end-of-line. The analyzer rejects it outside a loop, including inside a lambda that sits in one. Two codegen notes: (a) `EXIT FOR/WHILE/DO` inside a `SELECT CASE` now emits a **labelled** `break` — a bare Go `break` binds to the switch, so `EXIT FOR` in a `SELECT` used to leave only the CASE and silently keep looping; loops get a `dbLoopN:` label only when they need one. (b) A post-test `DO ... LOOP WHILE/UNTIL` whose body contains `CONTINUE` is emitted as `for again := true; again; again = cond` instead of the usual bottom-of-body `break`, because Go's `continue` would skip that test and spin forever. The trade-off is that in *that* form the condition is evaluated outside the body block, so it cannot refer to a variable DIMmed inside the loop — declare it before the `DO`.

30. **Variadic spread `xs...`.** Follow the final argument of a call with `...` to spread a slice into a variadic parameter, exactly like Go: `fmt.Println(xs...)`, `wish.NewServer(opts...)`. Only the last argument may be spread. This is the way to forward a runtime-built argument list (e.g. conditionally `APPEND`-ed options) to a variadic Go function. Note: `[]ANY{...}` composite literals are *not* accepted (the `ANY` keyword isn't a valid slice-literal element type) — build `[]ANY` slices with `DIM xs AS []ANY` + `APPEND` instead.

31. **Numbers of different types mix.** `n * 1.5`, `DIM d AS DOUBLE = n`, `DIM n AS INTEGER = 7.6` (rounds to 8), INTEGER + LONG, a BYTE from `s[i]` with an INTEGER, an INTEGER argument for a DOUBLE parameter all compile: codegen inserts the conversion (`convertTo`, `convertPair`) using the analyzer's expression types. It only acts where both types are known and differ — exactly where Go would have refused to compile — so it cannot change code that built before. Calls into Go packages have unknown parameter types, so there you still convert by hand (pitfall 4). `&` turns numbers into text (`"n=" & n`) and binds looser than `+`.

32. **Names are case-insensitive.** The analyzer rewrites each identifier, field, method and builtin call to its declared spelling (`resolveName`, with an exact-case match in any enclosing scope winning, so Go-style code that relies on `view` vs `View` is undisturbed). Names from Go packages keep Go's case.

33. **Every FUNCTION is emitted with named results** (`(dbResult int)`). That is what makes `EXIT FUNCTION`, a bare `RETURN`, falling off `END FUNCTION` and the classic `FuncName = value` all valid Go.

34. **Go-facing constructs.** `INTERFACE ... END INTERFACE`; `ENUM ... END ENUM`; function types `FUNCTION(INTEGER) AS STRING` / `SUB(STRING)`; variadic parameters `xs AS ...INTEGER`; generic routines `FUNCTION Largest(OF T AS cmp.Ordered)(xs AS ...T) AS T`; generic types `TYPE Stack(OF T)` with methods on `POINTER TO Stack OF T`, used as `Stack OF INTEGER` (the same `OF` instantiates generic Go types: `atomic.Pointer OF Config`); one-line named types `TYPE Celsius AS DOUBLE` / `TYPE Names AS []STRING`, which can carry methods and be written `Names{"a", "b"}`; `SELECT TYPE v` (type switch, `v` narrowed per CASE); a bare `SELECT` with `CASE RECEIVE v FROM ch` / `CASE SEND x TO ch` (channel select); `v, ok = m[key]`; `a, b = b, a`; `+=`-style assignment; `<<`/`>>`; Go's sized types (BYTE, RUNE, UINT16, INT64 ...); `[N]T` arrays; `[]BYTE(s)`/`[]RUNE(s)`/`DOUBLE(n)` conversions; struct tags in backticks after a field's type; fields written `Name AS STRING` (DIM optional); BYREF parameters really are by reference.

35. **Tests that run real programs.** `pkg/codegen/testdata/run/*.dbas` are compiled, built and run by `TestProgramsRun`, and their output compared with the `.out` beside them — add one for any new statement. `TestConformance` does the same for `pkg/codegen/testdata/conformance/` (`go_*.dbas`, `basic_*.dbas`), the programs that back every row of `docs/CONFORMANCE.md`; a change to what the language accepts means updating both. `TestBrokenInputNeverCrashes` feeds damaged versions of them through the compiler: a bad program must produce errors, never a panic or a hang (the analyzer runs each top-level statement under `guarded`, because the LSP analyses half-typed files). `security_test.go` holds the code-injection cases: nothing in a `.dbas` file may reach the generated Go except as a quoted string or a sanitised name (`safeGoName`, `ValidImportPath`).

36. **Pinning a Go module version: `IMPORT "path@version"`.** Each build runs `go mod tidy` in a fresh temp module and so takes the newest version of every third-party package. `IMPORT "github.com/x/y@v1.2.3" AS y` makes the build `go get` exactly that first (`applyModulePins` in `cmd/dbasic/main.go`, used by build, run and test). `examples/termserve` needs it: upstream moved `charmbracelet/ssh` to `charm.land/ssh`, and the unpinned import stopped resolving.

## VDBTerm (examples/vdbterm/)

> **Where it lives now:** the IDE is `examples/DBtui/` ("DBtui"); `examples/vdbterm/` no longer exists. The file list below describes the original layout — DBtui's is `dbtui.dbas` + `internal/*.dbas` + `internal/widgets/*.dbas`, with its roadmap in `examples/DBtui/SELFHOSTING.md` and its regression suites in `examples/DBtui/test/` (`codegen_golden.sh`, `smoke_widgets.sh`).

The IDE itself, written in DBasic. Multi-file project using INCLUDE directives:

- `vdbterm.dbas` - Main entry point, Bubble Tea model
- `vdbterm_const.dbas` - Constants (control types, dialog modes)
- `vdbterm_types.dbas` - Type definitions (VDBProject, VDBForm, VDBControl)
- `vdbterm_codegen.dbas` - Code generation: transforms .vdbp projects to .dbas
- `vdbterm_project.dbas` - Project loading/saving
- `vdbterm_input.dbas` - Keyboard and mouse input handling
- `vdbterm_render.dbas` - UI rendering
- `vdbterm_helpers.dbas` - Utility functions
- `vdbterm_plugins.dbas` - Plugin system for custom widgets

```bash
# Build vdbterm
cd examples/vdbterm && dbasic build vdbterm.dbas -o vdbterm

# Run with a project
./vdbterm examples/file_dialog.vdbp
```

### VDBTerm Code Generation

`TransformEventCode()` in `vdbterm_codegen.dbas` transforms user event handler code, adding `m.` prefixes to control references. Each control type has specific property mappings. **Order of transformations matters** — some can corrupt others (e.g., `.Selected` matching within `.SelectedFile`).

## Example Programs (examples/)

All examples are commented for beginning BASIC programmers. Tutorial progression:

1. `hello.dbas` - Hello World, PRINT, INPUT
2. `variables.dbas` - All data types and operators
3. `control_flow.dbas` - IF, FOR, WHILE, DO-LOOP, SELECT CASE
4. `functions.dbas` - Functions, multiple return values, recursion
5. `arrays.dbas` - Array declaration, iteration, algorithms
6. `structs.dbas` - TYPE definitions, methods, pointer receivers
7. `pointers.dbas` - Address-of (@), dereference (^)
8. `bytes.dbas` - BYTES type, binary data
9. `errors.dbas` - Error handling, WrapError
10. `json.dbas` / `json_advanced.dbas` - JSON operations
11. `goroutines.dbas` - SPAWN, channels, SEND/RECEIVE
12. `channels.dbas` - Channels ELI5: SEND/RECEIVE + `<-` operator, directional channels, pipeline & worker-pool
13. `new_features.dbas` - Slices, APPEND, struct literals
14. `classic.dbas` - BASIC as written in 1985: no SUB Main, GOSUB, ON..GOSUB, DATA/READ, PRINT USING, INPUT, DEF FN, `name$` suffixes (its output is pinned by `TestProgramsRun`)
15. `go_power.dbas` - The Go-facing constructs: INTERFACE, ENUM, named and generic types, generic/variadic routines, FOR EACH, SELECT TYPE, function values (output pinned too)

Project examples: `contacts/` (SQLite app), `edit/` (DOS editor clone), `curl_example/` (HTTP client), `termserve/` (**TermApp** host — serves any DBasic TUI over authenticated SSH, written in DBasic; see `docs/REMOTE_SERVING.md`)

Games all live under `examples/games/`: `bombsquad/` (BombSquad — a Minesweeper-style game; Ebitengine, mouse/menus/dialogs/high scores/sound), `gagala/` (Gagala — a Galaga-style arcade shooter; Ebitengine, flight paths/formation/tractor beam), `pacman/` (Ebitengine game with audio/multiplayer), `gorillas/` (terminal game), `tictactoe/` (web server).

## Ebitengine Game Pattern

Games using `github.com/hajimehoshi/ebiten/v2` follow this pattern:

```basic
TYPE Game
    ' ... game state fields ...
END TYPE

FUNCTION (g AS POINTER TO Game) Update() AS ERROR
    ' game logic (called 60x/sec via SetTPS)
    RETURN NIL
END FUNCTION

SUB (g AS POINTER TO Game) Draw(screen AS POINTER TO ebiten.Image)
    ' rendering
END SUB

FUNCTION (g AS POINTER TO Game) Layout(ow AS INTEGER, oh AS INTEGER) AS (INTEGER, INTEGER)
    RETURN screenWidth, screenHeight
END FUNCTION

SUB Main()
    ebiten.SetTPS(60)
    DIM g AS Game = NewGame()
    ebiten.RunGame(@g)
END SUB
```

**Performance:** Pre-render static elements to offscreen `ebiten.NewImage()` to avoid redrawing every frame. Use `FALSE` for antialiasing on WSL/software renderers.

**Audio:** Use `audio.NewContext(44100)` (only ONE per program). Generate PCM data as strings via `Chr()`, feed to `audio.NewPlayer` through `strings.NewReader`. Cannot call `.Bytes()` or `.String()` due to keyword conflicts.

**Cross-platform speed:** Use accumulator-based movement (add speed% per tick, move when >=100) rather than frame-dependent speeds. Lock tick rate with `ebiten.SetTPS(60)`.

## Dependencies

- **Compiler:** Pure Go, no external dependencies beyond Go stdlib
- **VDBTerm:** github.com/charmbracelet/bubbletea, lipgloss, bubbles; github.com/atotto/clipboard
- **Games (mines, pacman):** github.com/hajimehoshi/ebiten/v2 (requires system libs: libxrandr-dev, libgl1-mesa-dev, libasound2-dev on Linux)
