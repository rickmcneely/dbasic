# DBtui self-hosting — what exists and why

Goal: DBtui (the visual TUI IDE, written in DBasic) can recreate itself. The
blockers were five capability gaps between "form-based app generator" and
"arbitrary TUI app." This doc records how each was closed, the surface a
generated program has, and the one thing deliberately left out. The user
guide is `README.md`.

## Status

**Foundation done — #1 (custom-draw surface) + #3 (raw input).** Commit
`1e38611`. These were the real framework blockers; #2/#4/#5 are now buildable
*on* this foundation rather than being separate frameworks.

**#5 done — Editor on a Canvas.** `examples/editor_demo/` is a complete
multi-line text editor built on ONE Canvas + `Form_Key`/`cv_Click`: a
line-number gutter, reverse-video cursor, insert/move (arrows/home/end/pgup/
pgdn), Enter-split / Backspace-join / Delete-pull-up, vertical + horizontal
scroll that keeps the cursor in view, click-to-place, and a Ctrl+S status
bar. In both regression suites (smoke: 5 editor cases). This proves
the IDE's own editor (`internal/pad.dbas`) is reproducible in generated code.
Harness fix: `test/vtdrive.py` gained home/end/delete/pgup/pgdown +
Ctrl+<letter> keys and disables pty XON/XOFF so Ctrl+S reaches the program.

**#2(a) done — split-pane layout on a Canvas.** `examples/splitpane_demo/` is
an IDE shell (sidebar | editor / output) drawn on ONE full-form Canvas, with a
vertical + a horizontal splitter dragged through the raw `Form_Mouse` hook.
Because the hooks deliver click + motion but no release, dragging uses a
grab/move/drop model: click a bar to grab, slide with motion (or click the new
spot) to move, click to drop. This is exactly how the IDE's own splitters
work. Verified: both axes drag + clamp on a real terminal (tmux). NOTE: pyte
(the smoke harness's VT emulator) cannot emulate bubbletea's region-shrink
repaint — it leaves stale cells a real terminal clears — so the smoke suite
asserts the vbar drag (which grows/clips rather than blanks) via both click and
motion; the hbar shares that code path and is tmux-verified.

- **Canvas widget** (`internal/widgets/canvas.dbas` + wiring in `internal/form.dbas`):
  a `W×H` rectangle the program draws via `FUNCTION <Name>_Render(w, h) AS STRING`
  (every frame, ANSI passed through, size-pinned + stretch-aware). Stateless.
  Raw left-clicks → `SUB <Name>_Click(localX, localY)` (canvas-local cells).
- **Raw hooks** (emitted only when a form has a Canvas → existing goldens
  byte-identical): `SUB Form_Key(key)` (every key, before built-ins; it may
  call `ConsumeKey()` to stop ctrl+c/esc quitting and tab cycling for that
  key) and
  `SUB Form_Mouse(kind, button, x, y)` (kind = `click` (the button press) |
  `release` | `motion` (button = the one held, `""` when just hovering) |
  `wheel`). A Canvas `_Click` / `Form_Mouse` may call `RequestQuit()`.
- **Optional hooks** (wired in only when the user section declares them, on
  any form): `SUB Form_Paste(text)` (bracketed paste);
  `FUNCTION Form_QueryClose(mode) AS BOOLEAN` (return FALSE to veto a quit —
  mode = `close` title-bar ✕ | `key` built-in ctrl+c/esc | `quit` anything
  else, caught by a `tea.WithFilter` program filter; `RequestQuit()` is never
  queried); `FUNCTION Form_StartSize(cols, rows) AS (INTEGER, INTEGER)` (window
  size for the Windows-Terminal relaunch, which also forwards argv + cwd).
- **Testable Windows-Terminal relaunch**: the generated code keeps the decision
  and the command line in two pure functions — `_dbtuiRelaunchWanted(goos,
  wtSession, guard, wt, exe)` and `_dbtuiRelaunchArgv(wt, size, title, cwd,
  exe, args)` (which also escapes `;`, wt's command separator) — and
  `_dbtuiRelaunchInTerminal` only gathers their inputs and starts the result.
  `DBTUI_RELAUNCH_DRYRUN=1` prints the decision + argv and exits before the UI
  (`DBTUI_RELAUNCH_GOOS` / `DBTUI_RELAUNCH_WT` override the OS and the wt.exe
  lookup, only in a dry run), so `test/smoke_widgets.sh` asserts the exact
  command line on Linux. Fixture: `examples/startsize_demo/`.
- **Compiler fix** (`pkg/codegen/codegen.go`): package-level `MAP` globals now
  auto-init (were nil → panicked on first write).
- **Reference demo**: `examples/canvas_demo/` (hand-drawn paint grid; arrows move
  a cursor, space/click toggle dots; resizes via stretch anchoring). In the
  golden suite.

## Generated-program surface: events, runtime helpers, live Panel children

Three things every generated form can do, all **opt-in by use** — a form that
uses none of them generates byte-identical code to before (codegen lives in
`internal/live.dbas`; the event list in `internal/events.dbas`; fixture
`examples/events_demo/`, in both suites).

- **Every event the designer's right-click popup lists fires.** A kind's
  primary event is always dispatched (Button `_Click`; `_Change` for Checkbox /
  RadioButton / ComboBox / ListBox / ScrollBar / TabStrip / Tree / PropGrid;
  ListBox `_DblClick`; TextInput `_Enter`; Dialog `_Close`; Canvas `_Render` /
  `_Click(x, y)`). Every other one is wired in **only when the user section
  defines its SUB**:
  `_GotFocus()` / `_LostFocus()` (Tab, Shift+Tab, a click, `<Name>_SetFocus()`;
  a Dialog: shown / dismissed) · `_KeyDown(key)` (any key, the key name) /
  `_KeyPress(key)` (keys that type, the text) — both run before every built-in
  key and may call `ConsumeKey()` · `_KeyUp(key)` (a key released; only on a
  terminal with the kitty keyboard protocol, which the program then asks for
  — `KeyUpSupported()` tells) · `_MouseDown` / `_MouseUp` /
  `_MouseMove(button, x, y)` in widget-local cells (an up goes to the widget
  the button went down on) · `_Click()` on any kind (left press, after the
  built-in handling) · `_DblClick()` (second click within 500 ms) ·
  `_Change()` for a TextInput / TextArea (text altered) and a Label (caption
  set by `_SetText`). Focus changes go through one generated
  `_dbtuiSetFocus`. The widget focused at startup gets its `GotFocus` once,
  right after `Form_Load` (unless `Form_Load` moved the focus itself).
  **Not offered: `KeyUp`** — terminals report key presses; releases need the
  kitty keyboard protocol, which bubbletea v2 can request but most terminals
  don't implement, so the handler would silently never run.
- **Runtime helpers for every kind**, generated **only when the user section
  calls them**: Label / Button `_SetText` `_Text` · ProgressBar / ScrollBar
  `_SetValue` `_Value` · Checkbox / RadioButton `_SetChecked` `_Checked` ·
  TextArea `_SetText` `_Text` · ScrollPanel `_SetContent` · TabStrip / Tree
  `_SetSelected` `_Selected` (+ Tree `_SelectedText`) · ListBox / ComboBox
  `_SetSelectedIndex` · PropGrid `_SetItems("key=value"...)` `_SetValue(key, v)`
  `_Value(key)` `_SelectedKey` · Tree `_SetItems` (one string per node, a
  leading `-` per level, as the designer stores them) · any kind `_SetVisible` `_Visible` (hidden: not drawn, not a
  Tab stop, not hit), `_SetEnabled` `_Enabled` (disabled: drawn faint, takes no
  input), `_SetFocus`. (Always generated, as before: ListBox / ComboBox
  `_SetItems` `_SelectedIndex` `_SelectedText`, TextInput `_Text` `_SetText`,
  StatusBar `_SetText`, Dialog `Show<Name>`.) When any of the new ones is used,
  the helpers also work inside `Form_Load`. Setters do not fire `_Change`
  (Label `_SetText` excepted).
- **Widgets inside a Panel are live** (Parent = the Panel's name; any kind,
  nested Panels included): in the Model, the Tab order, key and mouse
  dispatch, with their events and helpers. They are positioned against the
  Panel (moving with an anchored one), shifted by its scroll offset, and
  clipped to its interior for both drawing (`_pnClip`) and hit-testing.
  A child's anchors are relative to its Panel (`widgetGrow` /
  `liveBasePos`): pinned to the right / bottom edge only it follows that edge
  as the Panel stretches, pinned to both edges of an axis it stretches (the
  kinds that can). Tab / Shift+Tab / `_SetFocus` to a scrolled-out child
  scrolls its Panel(s) to show it (`_dbtuiReveal`); the wheel over a Panel
  scrolls it. An open ComboBox / Menubar popup of a child stays an overlay
  (drawn over the Panel border, not clipped), hung off the child's scrolled
  position.
- **TabStrip pages are containers too** (fixture `examples/tabs_demo/`, in
  all three suites). A widget whose Parent is a TabStrip is on the page its
  `Page` field names (0-based tab; one past the last tab counts as the last).
  Nothing parallel was written for it: `liveParentIdx` accepts both container
  kinds, `liveInsets` says where a container's interior starts (a Panel's
  border; a TabStrip's tab row + rule, plus a frame), and the Panel machinery
  — `liveBox` / `liveClip` / `liveHitOrder` / `_dbtuiCanFocus` /
  `_dbtuiSetFocus` / `_pnClip`, through the shared `liveEmitChildLayers` —
  does the rest. A page that is not showing is one more "hidden" term in
  `liveStateExpr` (`m.<Tabs>_Val <> <page>`), which is what keeps its widgets
  out of the Tab order and the hit-tests; in the View their layers are
  dropped. A page scrolls and a TabStrip stretches by the Panel's own code
  (`<Name>_Scroll`, `panelScrollMax` / `_pnReveal`, `widgetGrow`); the one
  difference is that the rows of content depend on the tab showing
  (`<Name>_pgRows`, fixture `examples/pages_demo/`). A TabStrip with no child
  generates exactly the code it always did (one placeholder row).
- **A Dialog can be a file picker** (`DialogKind` "file"; fixture
  `examples/filedlg_demo/`, in all three suites; code in the second half of
  `internal/widgets/dialog.dbas`). It is the bubbles `filepicker` component
  in the dialog frame the confirm / input kinds use, plus a bubbles
  `textinput` for the name in Save mode (the picker cannot take a new name).
  Two things the component does not do are added around it, not inside it:
  the mouse (a click becomes the Up / Down / Enter presses the picker
  understands, the clicked row found from its View — `_fdRows` / `_fdMove` /
  `_fdAccept`), and loading without a command (the picker reads a directory
  through a `tea.Cmd`; `Show<Name>()` runs in a no-argument handler that has
  none to return, so `_fdStep` runs the command at once and feeds the result
  back). `<Name>_Close(button, path)` follows the input kind's
  `Close(button, text)`.
- **The file dialog shows hidden files, makes folders and gives every
  entry's size and date.** The `DialogHidden` property (Hidden, off unless set) is the
  picker's `ShowHidden` at the start and Alt+H turns it over at run time
  (`_fdHidden`: flip it, read the directory again, put the highlight back
  where it was — `_fdReload` / `_fdSeek`). In Save mode Ctrl+N asks for a
  folder name in a second bubbles `textinput`, in the name field's row;
  `_fdMkdir` makes it in the directory being shown and goes into it by
  pressing Enter on its row, so the picker's own "back" still works, and
  reports an empty name, a path, an existing name or a failed `os.Mkdir`
  (with the system's reason) on the dialog's last row — the hint line, which
  otherwise names the two keys. Every row has a size and a date column
  (`_fdList`): the picker has no date column and puts its size column
  before the names, so the dialog takes the rows of the picker's View as
  they are — mark and styles included — cuts or pads each name to 25
  characters, and appends what `os.Stat` says of the entry (`_fdStat`); the
  highlighted row is tinted in the selection colour from edge to edge. The
  row under the list gives a highlighted name whole when its row had to cut
  it (`_fdInfo`). The smoke suite asserts the columns' text and the
  colours of the rows, the hint line and the error line cell by cell. `_fdStep` also puts the
  highlight back on the first row whenever a listing comes back shorter
  than the highlight's position, where the picker would index past its
  entries on Enter.
- **`test/vtdrive.py` can drag** (`drag:C1.R1-C2.R2`: press, motion with the
  button held, release), and `test/smoke_ide.sh` uses it for the designer's
  container drags, next to cases for Parent validation, Run > Clear Output
  and the Menu Editor.
- **A project with several forms is one program** (fixture
  `examples/multiform_demo/`, in all three suites; code in
  `internal/multiform.dbas`). A single-form project is untouched — it never
  enters that file, and its output is byte-identical. For two or more forms:
  - *Each form is generated by the ordinary single-form generator*, then put
    in a namespace. Widget names are prefixed `<Form>_` before generation
    (`nsForm`), so every name derived from them comes out prefixed; the
    remaining top-level names of the generated half (`Model`,
    `_currentModel`, `dispatchClick`, ...) and the hooks (`Form_Load`, ...)
    are prefixed afterwards by renaming identifier tokens (`nsRename`, which
    skips strings and comments and leaves `pkg.Name` members alone). The
    user section goes through the same renaming — that is also what carries
    a single-form project's handlers over when a second form is added.
  - *The generator itself differs in three places* for one form of several
    (`genNS`): no `Main` (its body becomes `_dbtuiFormNew` / `_dbtuiBind` /
    `_dbtuiFormLoad`), leaving the form calls `Close<Form>()` instead of
    quitting (`emitQuit`), and dialogs are `<Form>_Show<Name>`.
  - *The program file* (`<stem>.dbas`, `generateProjectProgram`) INCLUDEs
    the form files and holds a stack of open forms. Its root bubbletea model
    hands each message to the form on top (a resize to every open form, a
    wake message to the form that sent it) through that form's own generated
    `Update`, and draws the top form's `View`. A form's Model lives in a
    package variable while the form is open, and the form's `_currentModel`
    points at it between messages — which is why one form's handler can
    drive another form's widgets.
  - *Replacing by default, overlaying on request* (fixture
    `examples/overlay_demo/`). A generated View is a full-screen frame, so
    the top form simply is the screen. A form with `Overlay` set is instead
    composited by the root model: the topmost full-screen form's frame, then
    each overlay above it as a lipgloss layer cut to its size
    (`formTermSize`: constant Width/Height, else the widget bounding box)
    and centred. The form itself needs no change — the root tells it that
    its "terminal" is that size (`_dbtuiSizeMsg`) and moves mouse messages
    into its cells (`_dbtuiOvMouse`, which drops clicks outside it); the one
    difference in its generated half is that the "size not known yet"
    fallback is taken at 0 rather than under 60x20 (`ovUnclamp`). A project
    with no overlay form generates none of this.
  - *Forms can be removed and renamed in the IDE* (`removeFormFromProject`,
    `renameFormInProject`; cases in `test/smoke_ide.sh`). A rename is a
    token rename over every file of the project (`formRefRename`). Removing
    down to one form runs the namespacing backwards (`collapseToOneForm`:
    `nsRename` with `strip`), which returns a project to the byte-identical
    one-file output it had before a second form was added. What cannot be
    repaired — code that still uses a removed form — is listed with
    file:line (`linesUsing`), and the IDE then offers to comment those
    lines out (`removeFormFixAsk` / `commentOutRefs`): each becomes its
    indentation, `' DBTUI:REMOVED(<form>) ` and the line as it was, below
    the marker only; a line that opens or closes a block is left and said
    so. Declining changes nothing.
  - *A form's own top-level names are private to it* (fixture
    `examples/namespace_demo/`, in all three suites). `nsPrivatize` runs
    before the forms are generated: `formOwnNames` collects what a form's
    user section declares at top level without the prefix (`topDeclNames`;
    hooks and widget-derived names are `nsRename`'s), and `nsUserRename`
    gives each the prefix through that section — a token rename that skips
    strings, comments, members, TYPE fields, `{key: ...}` literal keys and
    method names. The user's file is rewritten (as handlers always were),
    which makes it idempotent: a prefixed name is not a candidate again.
    A plain use in another file is carried along only on that first sight,
    and only when one form declares the name and neither the shared
    section nor the using file (`declaresName`) has one; an ambiguous use
    is reported. `collapseToOneForm` strips the prefix again unless the
    shared section declares the bare name. The shared section is never
    renamed.
  - *What can still clash is checked.* `projectNameClashes` lists every
    top-level name declared twice across the project's files when a user
    section is involved (the same file, the shared section against a
    generated or prefixed name); F5, F8 and `dbtui gen` report it, with
    the advice to rename one, instead of leaving it to the Go build.
  - *User sections are per form* (handlers stay with their form: stubs, the
    event popup, F7 and widget renames keep working one form at a time, and
    two forms cannot collide), plus a shared section in the program file
    for what belongs to no one form.
- **Every kind stretches** (fixture `examples/stretch_demo/`; "Stretching"
  in `internal/live.dbas`). Canvas, Panel, TabStrip and ListBox (and a
  StatusBar's width) size themselves from the live form in their own
  emitters, as before. Every other kind keeps its run-time size in the
  Model — `<Name>_W` / `<Name>_H`, one field per axis that stretches — so
  that View, Update and the helpers read one number: `rtW(wv, base)` /
  `rtH(wv, base)` give an emitter "the literal, or the field less the same
  margin". `_dbtuiStretch` sets the fields and sizes the bubbles component
  behind the widget (textinput / textarea / viewport / progress / table /
  the ComboBox's list) on a resize and when a chromed form is maximised;
  `_dbtuiFit` then pins each stretched layer to that box, which is also the
  hit box (`anchorHitSize`). A widget that does not stretch has no field and
  generates the constants it always did.
- **A scrolling container has a real scrollbar** (fixture
  `examples/scroll_demo/`; "Container scrollbars" in `internal/live.dbas`).
  The bar is the ScrollBar widget's, moved into a shared runtime
  (`scrollBarEmitRuntime`: `_sbThumb` places the thumb, and `_sbVView`,
  `_sbPart` and `_sbDragPos` draw, hit-test and drag by it). A Panel or
  TabStrip page draws it in its last interior column while its scroll range
  is above zero; a click on it is taken ahead of the widget hit-tests
  (`sbEmitClickPriority`), and a held thumb follows the pointer
  (`sbEmitMotion`, the `_sbDrag` / `_sbGrab` Model fields) until the button
  is released. The vertical ScrollBar widget draws, hit-tests and drags
  through the same functions.
- **Designed colours are drawn.** A widget's FgColor / BgColor (else the
  form's) tint its layer (`_dbtuiTint`), and the form's fill its background;
  emitted only for a form that sets a colour. The designer previews them.
- **PropGrid** is a bubbles table with in-place value editing through a
  bubbles textinput (Enter / F2 / click the selected row; Enter commits and
  fires `_Change`, Esc cancels). **ComboBox** popups with more items than
  rows show the position and ▲ / ▼ on their bottom border. **Tree** scrolls
  with its cursor.

## What was built for #2, #4, #5 — and what was not

- **#5 Editor on a Canvas — built.** `examples/editor_demo/`.
- **#2(a) Split panes on a Canvas — built.** `examples/splitpane_demo/`.
- **#2(b) A first-class `SplitPane` / `Dock` container widget — not built.**
  It would host design-time-placed child widgets in resizable regions (child
  re-layout at run time). Split panes are drawn on a Canvas instead; a Panel
  or a TabStrip page hosts children but is not resizable by the user.
- **#4 Creating widgets at run time — built** (`internal/dynamic.dbas`;
  fixtures `examples/dynamic_demo/` and, for a form of a multi-form program,
  `examples/dynforms_demo/`, both in the golden and smoke suites). The
  designed widgets stay plain generated code; beside them the program gets
  a slice of widget records (`_dynW`) and the functions that draw, hit-test
  and feed keys to whatever is in it: `AddButton` / `AddLabel` /
  `AddTextInput` / `AddCheckbox` / `AddListBox`, `RemoveWidget(name)`, the
  by-name helpers `Widget_SetText` / `_Text` / `_SetChecked` / `_SetItems` /
  `_SetVisible` / `_SetEnabled` / `_SetFocus` / ..., and one event handler,
  `SUB Form_DynamicEvent(name, ev)`. A record's focus index is the number of
  designed widgets plus its position, so it joins the existing machinery
  instead of copying it: `_dbtuiCanFocus` / `_dbtuiNextFocus` count past the
  designed widgets (Tab order), `_dbtuiSetFocus` reports the move
  (`_dynFocusMoved`: GotFocus / LostFocus, the textinput cursor), and
  `m.Hover` highlights. The generator calls in at seven points of
  `generateFormPrelude` and three of `liveEmitRuntime` (the `dynEmit...Hook`
  functions), each of which returns "" unless the user section calls an
  `Add...` function — so every other form generates the code it always did.
  In a multi-form project the names are prefixed by the ordinary
  `nsDeclared` / `nsRename` pass, and `_dbtuiFormNew` empties the slice.
  Kinds offered: the five above (a TextInput is a bubbles `textinput`, a
  ListBox a bubbles `list`); the container and popup kinds are not.

#2(b) is not needed to self-host: the IDE draws its own panels, editor and
splitters by custom render, which is exactly what a Canvas plus `Form_Key` /
`Form_Mouse` reproduces. The reasoning is in "Decision" below.

## Build / test / drive (commands)

```bash
# Rebuild the DBasic compiler (system go is 1.22; repo needs 1.25 at /usr/local/go)
cd ~/DBasic && GOWORK=off /usr/local/go/bin/go build -o /tmp/dbasic_new ./cmd/dbasic \
  && cp /tmp/dbasic_new ~/.local/bin/dbasic
GOWORK=off /usr/local/go/bin/go test ./pkg/...          # compiler tests

# Rebuild DBtui + regen a project + run a built program
cd ~/DBasic/examples/DBtui
dbasic build dbtui.dbas -o /tmp/dbtui_gen
/tmp/dbtui_gen gen examples/<proj>/<proj>.dbproj         # writes <proj>.dbas (preserves user section)
dbasic build examples/<proj>/<proj>.dbas -o /tmp/<proj>

# Regression suites
bash test/codegen_golden.sh      # .dbproj -> .dbas round-trip, byte-identical (24 projects)
bash test/smoke_widgets.sh       # pty+pyte runtime asserts on 21 generated programs
bash test/smoke_ide.sh           # pty+pyte asserts on the IDE itself (scratch HOME + cwd)

# Drive a TUI headlessly at a chosen size
cp test/vtdrive.py /tmp/v.py; sed -i 's/^COLS, ROWS = .*/COLS, ROWS = 80, 24/' /tmp/v.py
timeout 12 python3 /tmp/v.py /tmp/<proj> "hold:2,right,space,hold:1"   # tokens: keys, lclick:C.R, hold:N
```

## Adding a new widget kind — the ~10 touch points (all in `internal/form.dbas` unless noted)
`formKindByIdx` + `formPaletteKinds` (alphabetical) · `defaultWidget` ·
the `hasX` scan loop · `widgetVisibleText` + `widgetVisibleLines` (design
preview) · `widgetEmitLayer` dispatch · the per-kind emit module under
`internal/widgets/` · `INCLUDE` it in `dbtui.dbas` · `generateUserStubs`
(stubs; `declDefined` matches FUNCTION stubs) · Update hit-test loop (mouse) /
key dispatch. Stateless kinds (like Canvas) skip the Model-field loop.

## Decision on #2(b) — not built (Canvas covers it)
With #5 and #2(a) shipped, the two surfaces that were the actual blockers — a
multi-line editor and a resizable multi-pane shell — are both reproducible in
generated DBasic *on the Canvas foundation alone*, with no new framework. That
covers what self-hosting needs: the IDE already draws its panels, editor, and
splitters via custom render, and a Canvas + `Form_Key`/`Form_Mouse` reproduces
exactly that pattern.

So **#2(b)** (a first-class `SplitPane`/`Dock` widget kind) is **not
built**. It is a convenience, not a blocker: it only matters if we want
splitters to host *design-time-placed child widgets* (vs. custom-drawn
content). Revisit only when a concrete app surfaces a need that Canvas
genuinely can't express — the `StarWord` app (WordStar 7.0 clone,
`examples/StarWord/`) is a good forcing function. (#4, runtime widget
creation, was built later for UIs whose widget set isn't known until run
time — see above.)
