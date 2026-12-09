# DBtui

DBtui is a visual form designer and IDE for terminal programs, in the spirit of
Visual Basic for DOS. You draw a form out of widgets, wire up its events, press
F5, and DBtui generates a DBasic program that runs the form. The generated
program is built on the Charm libraries (Bubble Tea, Bubbles, Lip Gloss v2) and
compiles, through DBasic, to a single native executable.

DBtui is itself written entirely in DBasic: `dbtui.dbas` plus the files under
`internal/`.

Contents: [Build and start](#build-and-start) · [The window](#the-window) ·
[Designing a form](#designing-a-form) · [Generated code and your code](#generated-code-and-your-code) ·
[Several forms in one project](#several-forms-in-one-project) ·
[Widget reference](#widget-reference) ·
[Widgets created at run time](#widgets-created-at-run-time) · [Form-level hooks](#form-level-hooks) ·
[Keys in a generated program](#keys-in-a-generated-program) ·
[Tests](#tests) · [Known limitations](#known-limitations)

## Build and start

You need the `dbasic` compiler on your PATH (build it from the repository root
with `go install ./cmd/dbasic`) and a Go toolchain. The Charm v2 modules are
downloaded on the first build; they need a recent Go (1.26 at the time of
writing), which the `go` command fetches by itself when toolchain downloads
are allowed.

```bash
cd examples/DBtui
dbasic build dbtui.dbas -o dbtui       # build the IDE
./dbtui                                # start it in the current directory
```

DBtui works on the directory it is started in: the project tree on the left
shows that directory, and "Open" / "Save" dialogs start there. It remembers the
session (open tabs, pane sizes) in `~/.dbtui-state.json`.

Without the UI, `dbtui gen <project>.dbproj` regenerates a project's `.dbas`
(all of its files, for a project with several forms) exactly as F5 does, and
then exits. That is what the test suite uses. `dbtui ext …` manages the
widgets and tools you write yourself (see [EXTENSIONS.md](EXTENSIONS.md)).

```bash
./dbtui gen examples/quit_demo/quit_demo.dbproj
dbasic run examples/quit_demo/quit_demo.dbas
```

## The window

| Area | What it holds |
|---|---|
| Menu bar (top) | File, Edit, View, Run, Window, Help. F10 or Alt+letter opens a menu. |
| Left pane | The project tree. A click on a folder's `▸` / `▾` marker opens or closes it at once. A click on a name selects the row, and a second click (or Enter) opens the file or toggles the folder — select, then open, as in a file manager, so a file can be picked out without opening a tab. |
| Middle pane | The form designer or the code editor, one tab per open file. F7 switches between a form and its code. |
| Right pane, top | A list with two tabs. The first is **Widgets** (the palette) while a form is showing and **Outline** while code is showing: the file's top-level declarations (`S` SUB, `F` FUNCTION, `T` TYPE, `V` a DIM, `C` a CONST) and, indented under the routine or TYPE the cursor is in, the names it declares (`p` parameter, `l` local, `f` field). Click a row to go to its line. The second, **Tools**, lists the components a program can use that have no face on screen: Timer, TcpClient, TcpServer, UdpSocket, HttpClient, NetCfg, Process, FileWatcher, Settings, and the Dialog box (see [Tools](#tools-components-with-no-face)), then any tools you installed yourself (see [extensions](#your-own-widgets-and-tools-extensions)). Click one to add it to the form showing. The shortcuts it used to hold (Menu Editor, Command Palette, Quick Open and the rest) are in the menus. |
| Right pane, bottom | Properties of the selected widget, or of the form when nothing is selected. |
| Output pane (F12) | Compiler output and Find in Files results. Click a `file:line` row to jump there. Run > Clear Output empties it. |
| Status bar | The last message, the cursor position, and key hints. A long message takes the room it needs: hints are dropped from the right to fit it. |

F1 (or Help > Keys) lists every keybinding. Help > About shows the version of
the compiler DBtui found on your PATH. Ctrl+Shift+P opens the command palette,
which lists every menu action; Ctrl+P is a quick file switcher.

The editor's Replace (Ctrl+H or F4) asks for the text to find and its
replacement, then asks how: **One by one** walks the matches, selecting each in
turn — Enter replaces it, N skips it, A replaces it and all the rest, Esc
stops; the status bar shows these keys while the walk is on — or **Replace
All**. The walk runs once, from the top of the file to its end.

**Find options.** The Find, Replace and Find in Files prompts show three
switches under the label — `[x] Case F6  [ ] Word F7  [ ] Regex F8` — and
the key beside each flips it while you type (Alt+C, Alt+W and Alt+R do the
same where the terminal passes Alt on). *Case* matches upper and lower case
exactly; it starts on in the editor and off in Find in Files. *Word* matches
whole words only (`cat` but not `concat`). *Regex* reads the text as a
regular expression in Go's `regexp` syntax (RE2: no back-references in the
pattern), with `^` and `$` matching at line ends; the replacement may then
use `$1`, `${1}` or `${name}` for the groups, and `$$` for a dollar sign.
Without Regex both texts are taken literally. A pattern that does not
compile is reported on the status bar and the prompt comes back with it.
The switches are remembered until DBtui exits.

**Rename Symbol** (F2, or Edit > Rename Symbol) renames the name under the
editor's cursor by scope. A name the surrounding SUB or FUNCTION declares —
a parameter, a method's receiver, a `DIM`, `STATIC`, `CONST` or `FOR`
variable — is renamed inside that routine only. Any other name is renamed
through the whole file, except inside a routine (or TYPE) that declares a
name spelled the same, which is a different variable. Text in strings and
comments, and members written after a dot (`obj.total`), are left alone.
The prompt says which of the two it will be before you type; the status bar
then gives the count and the scope. A new name that is already in use in
that scope is refused, and Ctrl+Z undoes the whole rename. It works on the
file in front: a top-level name used from another file of the project has
to be renamed there too (Find in Files lists the places).

## Designing a form

1. **Create a project.** File > New Project asks where to save the `.dbproj`
   file. Give each project its own directory: the generated `.dbas` is written
   beside it. A project starts with one form; see
   [Several forms in one project](#several-forms-in-one-project) for more.
2. **Place widgets.** With a form showing, click a kind in the Widgets list.
   The widget appears on the form, selected. Drag it to move it; drag the `◢`
   handle at its bottom-right corner to resize it. Ctrl+click adds a widget to
   the selection so several move together. Delete removes the selection.
3. **Set properties.** Click a row in the Properties panel to edit that
   property. A yes/no row toggles on a double-click or with Space; a row with
   a fixed set of values offers them as a list; a colour row opens a
   256-colour picker.
4. **Wire events.** Right-click a widget for its event list and pick one.
   The form must already be saved (Ctrl+S). DBtui writes the handler stub into
   the form's `.dbas` and opens it with the cursor in the new SUB.
5. **Edit menus.** Select a Menubar and press Ctrl+E (or click its Menus
   property, or use View > Menu Editor). In the editor: `a` adds an item, `x`
   deletes one, `.` and `,` indent and outdent it (indenting makes a submenu),
   `[` and `]` move it up and down, `s` makes it a separator, `c` checks it,
   `g` greys it out, Tab edits its caption, name and shortcut label, Enter
   saves, Esc cancels.
6. **Fill TabStrip pages.** Select a TabStrip (or a widget already on one
   of its pages) and click a kind in the Widgets list: the new widget lands
   on the page the TabStrip is showing. Click a tab on the canvas to turn to
   another page; the designer shows one page at a time, the one named by
   the TabStrip's *Active* property, which is also the page the program
   starts on. An existing widget joins a page when you set its Parent to the
   TabStrip's name (and, to move it, its Page). Dragging a Panel or a
   TabStrip moves everything inside it.
7. **Run.** F5 saves the form, regenerates its `.dbas`, compiles it, and hands
   the terminal to the program. Compile errors go to the Output pane instead.
   F8 only checks the code.

A Tool (from the Tools tab) is placed and wired the same way, but it has no
size and is never drawn: the designer shows it as a `◆ Kind name` stamp you
can drag out of the way, and its properties are its own (below).

### Properties every widget has

| Property | Meaning |
|---|---|
| Name | The identifier used in code: handlers are `<Name>_<Event>`, helpers `<Name>_<Helper>`. Renaming a widget renames those references in the user code too: every `<Name>_...` identifier, matched by that pattern (not inside strings), since those are exactly the names that must change. |
| Text | The caption or initial text. |
| Pos, Size | X, Y and W, H in character cells. |
| Parent | The name of the Panel or TabStrip the widget is inside (blank for none). It must name a Panel or TabStrip on the form; DBtui refuses anything else. |
| Page | Shown only when Parent is a TabStrip: the tab whose page the widget is on, as a 0-based index (typing the tab's caption works too). |
| Anchor | Which edges of its container the widget is pinned to. Pinned to the right or bottom edge only, it follows that edge when the container grows; pinned to both edges of an axis, it stretches along it. Every kind stretches, on both axes — see [Stretching](#stretching). The container is the form, or for a widget inside a Panel or on a TabStrip page, that Panel or TabStrip. |
| Fg, Bg | Foreground and background colour (a 256-colour index). Blank inherits the form's colour. The designer previews them. |

### Stretching

A widget anchored to both edges of an axis keeps its distance to both, so its
box grows and shrinks with its container — the form, or the Panel or TabStrip
it is in, when that stretches itself. Its box is what is drawn, what the
mouse hits and what `MouseDown(x, y)` is relative to. What each kind does
with the room:

| Kind | Wider | Taller |
|---|---|---|
| Button | The brackets move apart; the caption stays centred between them (the designer shows it that way too). | Blank rows below. |
| Label, Checkbox, RadioButton | The box widens; text that no longer fits a narrower box is cut. | Blank rows below. |
| TextInput | The field shows more text before it scrolls. | Blank rows below. |
| TextArea, ScrollPanel | The text area / viewport widens, inside its frame and scrollbars if it has them. | It shows more rows; a framed one's scrollbar follows the bottom edge and its thumb is sized again. |
| ListBox | Rows widen. | More rows. |
| Tree | The box widens. | More nodes before it scrolls. |
| PropGrid | Both columns widen equally; so does the value editor. | More rows. |
| ProgressBar | The bar lengthens. | Blank rows below. |
| ScrollBar | A horizontal bar lengthens its track. | A vertical bar lengthens its track. |
| ComboBox | The face and its popup widen. | Blank rows below (the popup still opens under the face). |
| Menubar, StatusBar | The bar spans the width, in its colours. | Blank rows below. |
| Canvas | `Render(w, h)` is given the new size. | The same. |
| Panel, TabStrip | The interior / page area grows; the widgets inside follow by their own anchors. | The same, and a scrolling one shows more rows. |

All of this is worked out again whenever the form changes size: when the
terminal is resized or maximised, and when the form's own maximise glyph is
clicked. A ScrollPanel or TextArea that was scrolled to its end and is given
more rows moves its text down to fill them.

A form smaller than it was designed makes them narrower or shorter the same
way, down to **the smallest form**: the size at which some stretched widget
has reached the least its kind can be drawn at (a framed TextArea needs room
for its frame, its scrollbar's arrows and a little text; a Button for its
brackets), or a widget that follows the right or bottom edge has reached its
container's left or top one. On a terminal smaller than that the form keeps
that size and the terminal shows its top-left part, as it does for a form
with no anchors at all. `examples/stretch_demo` has every kind anchored this
way; `examples/resize_demo` is a bordered form to resize, maximise and
shrink.

The form itself has a Caption, Width and Height (a number, or blank to fill the
terminal), a border style and corner style, the three title-bar buttons
(minimise, maximise, close), colours, and a window title used when the program
relaunches itself in Windows Terminal.

## Generated code and your code

A form's `.dbas` has two halves separated by one marker line:

```basic
' === GENERATED BY DBtui — rewritten on every F5 (do not edit above the marker) ===
...the Model, Update, View and Main of the program...

' ===== DBTUI:USER ===== DO NOT EDIT OR DELETE THIS LINE =====
' Your code below — DBtui preserves everything here on F5.
SUB btnGo_Click()
    lblCount_SetText("clicked")
END SUB
```

Everything above the marker is regenerated from the form each time. Everything
below it is yours and is kept. DBtui adds a stub below the marker for each new
handler a form needs and never removes or rewrites one you have filled in. Put
your own SUBs, FUNCTIONs, globals and extra `IMPORT` lines below the marker
too.

What gets generated depends on what your half uses:

- **Events.** Each kind has primary events that are always dispatched (listed
  first in the table below, in bold). Every other event is wired in only when
  your code defines its SUB, so defining `btnGo_GotFocus()` is all it takes.
- **Helpers.** A helper such as `pbLoad_SetValue` is generated only when your
  code calls it. The ones marked "always" below exist on every form that has
  the widget.

A form that uses none of the optional parts gets none of their code.

## Several forms in one project

File > New Form adds a form to the saved project of the form in front. DBtui
says what that changes and asks first. Opening the project afterwards opens a
tab for each form (the Window menu names them `<project>.dbproj:<form>`).

A project with one form is one file, `<project>.dbas`, as described above. A
project with two or more forms is still **one program**, in several files:

| File | What it holds |
|---|---|
| `<project>_<form>.dbas` | One per form: that form's generated half, the marker line, and below it that form's handlers. F7 pairs a form with this file. |
| `<project>.dbas` | The program. Above the marker it joins the form files and adds the functions below; below the marker is a shared section for code that belongs to no one form (globals, helper SUBs, extra `IMPORT` lines). F5 and `dbtui gen` rewrite all of these files together. |

**Names.** So that two forms can both have a `btnOK`, every name a form
generates starts with the form's name and an underscore:

| One form | Form `frmEdit` of several |
|---|---|
| `SUB btnGo_Click()` | `SUB frmEdit_btnGo_Click()` |
| `lblCount_SetText(s)` | `frmEdit_lblCount_SetText(s)` |
| `ShowdlgAsk()` | `frmEdit_ShowdlgAsk()` |
| `SUB Form_Load()`, `Form_Close()`, `Terminal_Resize(w, h)`, `Form_Wake()`, ... | `SUB frmEdit_Form_Load()`, `frmEdit_Form_Close()`, `frmEdit_Terminal_Resize(w, h)`, `frmEdit_Form_Wake()`, ... |
| `ConsumeKey()`, `RequestQuit()`, `_dbtuiWake()` | `frmEdit_ConsumeKey()`, `frmEdit_RequestQuit()`, `frmEdit__dbtuiWake()` |

DBtui writes the stubs under these names, and the event popup does too. When
a second form is added, the first form's code is copied to its per-form file
and its names are changed on the next F5. Inside a form's own file, a name of
that form written without the prefix is given it on the next F5.

**Your own names.** What you declare at top level in a form's file — a SUB,
FUNCTION, TYPE, DIM or CONST below its marker — belongs to that form, and
is treated the same way: on the next F5 (or `dbtui gen`) it is given the
form's prefix, the declaration and every use of it in that file. So two
forms can both declare a `count` or a `helper()`; they are different things.

| You type, in `frmEdit`'s file | The file then reads |
|---|---|
| `DIM count AS INTEGER` | `DIM frmEdit_count AS INTEGER` |
| `SUB helper()` ... `helper()` | `SUB frmEdit_helper()` ... `frmEdit_helper()` |
| `TYPE Row` ... `DIM r AS Row` | `TYPE frmEdit_Row` ... `DIM r AS frmEdit_Row` |

- *The file is rewritten, once.* The name in the file is the name in the
  program — the one compiler messages, the debugger and the other forms use.
  A name that already starts with the form's prefix is left alone, so
  generating again changes nothing, and you may type the prefix yourself.
- *From another form* a form's name is written in full:
  `frmEdit_count`, `frmEdit_helper()`.
- *Shared code is global.* What the shared section of `<project>.dbas`
  declares is not renamed, and every form uses it by its plain name. If a
  form declares the same name, the form's own one is what its file means.
- *What is not renamed:* a member (`row.count`, `pkg.count`), a field
  declared inside a `TYPE`, a `count:` key in a `{ ... }` literal, a
  method's name, and anything in a string or a comment. A local variable or
  parameter spelled like one of the form's top-level names is renamed along
  with it; it still shadows it as before.
- *Code written before a name was private.* The first time DBtui meets a
  declaration without the prefix it also looks at the other files: a plain
  use of that name in a file that has no `count` of its own is given the
  declaring form's prefix, provided exactly one form declares it and the
  shared section does not. If two forms declare it the use could mean
  either; it is left as written and reported (`[names] ... uses count, which
  frmA and frmB each declare for themselves`).
- *Going back to one form* (see Removing a form) takes the prefix off again,
  except from a name the shared section also declares.

A name can still be declared twice — in one file, in the shared section
and by a generated name (`SUB frmEdit_helper()` in the shared section beside
`frmEdit`'s own `helper`), or twice in the shared section. DBtui checks
whenever it generates the project: each such name is reported with the file
and line of every declaration and the advice to rename one — in the Output
pane on F5 and F8, and by `dbtui gen`, which then exits with an error. The
files are still written; the program is not built until one is renamed.
`examples/namespace_demo` is two forms that declare the same five names.

**Opening and closing forms.** The program file generates, for each form:

| Function | Does |
|---|---|
| `Show<Form>()` | Opens the form on top of the one showing. A form that is not open starts from its designed state and its `<Form>_Form_Load` runs — every time it is opened. One that is already open is brought to the top as it is. |
| `Close<Form>()` | Closes the form: its `<Form>_Form_Close` runs and the form below is back, exactly as it was left. Closing the last open form ends the program. |
| `IsOpen<Form>()` | TRUE while the form is open. |
| `QuitProgram()` | Closes every open form, the top one first, and ends the program. |

The forms are a stack. The form opened last takes the whole screen and all
keys and mouse events; the forms under it are not drawn but keep their state,
still learn of terminal resizes, and still get their own `Form_Wake`. The
program starts by showing the project's start form (its first form).

**Overlay forms.** A form whose **Overlay** property is *yes* (the last row
of the form's Properties, shown when no widget is selected) does not replace
the form below it: `Show<Form>()` draws it as a window centred on top, and
the forms below stay on screen. They are not live — every key goes to the
overlay, a click or wheel turn outside it does nothing, and the mouse is
reported to the overlay in its own cells, so its widgets and its `Form_Mouse`
work as on any form. Closing it shows the form below exactly as it was.

- *Size and place.* A whole-number Width and Height are the overlay's
  size; an axis without one is as large as the form's widgets need. It is
  never larger than the terminal. It is centred, and centred again when the
  terminal is resized; it is not moved with the mouse.
- *Looks.* An overlay is drawn as designed and no more: give it a Border
  (and a Caption, a Close glyph) or form colours so that it reads as a
  window.
- *Its own terminal.* An overlay is told its own size, not the terminal's:
  that is what `Terminal_Resize(w, h)` reports and what anchors and
  `MAX_WIDTH` / `MAX_HEIGHT` refer to.
- Overlays stack: an overlay may open another, and each is drawn over the
  ones below down to the topmost full-screen form.

Overlay is *no* by default and means nothing in a one-form project.

Esc, Ctrl+C and the title-bar close glyph close the form on top, so on the
start form with nothing else open they end the program as before. A Canvas
form's `RequestQuit()` closes that form. `Form_QueryClose` is asked before a
key or the glyph closes its form; `Close<Form>()` and `QuitProgram()` do not
ask.

A handler may use another open form's helpers, which is how a form reports
back: `frmMain_lblResult_SetText("saved")` from a handler of `frmEdit`. A
helper is generated when any file of the project calls it. The helpers of a
form that is not open change nothing that lasts.

`examples/multiform_demo` is a three-form program that does all of this;
`examples/overlay_demo` adds overlays, a Canvas form, `Form_QueryClose` and
`Form_Wake` in a program with several forms.

**Renaming a form.** Click the form's name (the first row of its
Properties) or use File > Rename Form. A name is letters and digits,
starting with a letter, and no other form of the project may have it; any
other name is refused with the reason. In a project with several forms the
rename is carried through: `<project>_<old>.dbas` becomes
`<project>_<new>.dbas`, and in every file of the project — the other forms'
and the shared section too — `Show<old>()`, `Close<old>()`, `IsOpen<old>()`
and every `<old>_...` name change to the new name (in code and in comments;
never inside a string). In a one-form project no code carries the form's
name, so only the `.dbproj` changes.

**Removing a form.** File > Remove Form removes the form in front, after a
confirmation that says what will happen:

- The form leaves the `.dbproj` and its tab closes. Its file is not
  deleted: it is kept as `<project>_<form>.dbas.bak`.
- If it was the start form, the next form in the project becomes the start
  form.
- The rest of the project is regenerated. Code that still uses the removed
  form (`Show<form>()`, `Close<form>()`, `IsOpen<form>()`, a `<form>_...`
  name) is listed in the Output pane with its file and line; the program
  does not build until those lines are changed.
- **DBtui then offers to comment those lines out.** A second dialog shows
  them (the first seven when there are more than eight) with *Comment Out*
  and *Leave*. *Comment Out* turns each line into a comment that keeps the
  line, behind a marker you can search for:

  ```basic
      ' DBTUI:REMOVED(frmEdit) ShowfrmEdit()
  ```

  Nothing is deleted — take the marker away and the line is back. Only your
  code (below a marker line) is touched. A line that opens, closes or
  divides a block (`IF ... THEN` with nothing after `THEN`, `ELSE`, `FOR`,
  `SUB`, ...) is not commented out, since the rest of its block would be
  left hanging: those are listed again as left for you. A one-line
  `IF IsOpenfrmEdit() THEN ClosefrmEdit()` goes as a whole. Commenting a
  line out does not promise a program that builds — a variable may now be
  unused — but what is left is the compiler's to point at. *Leave* (or Esc)
  changes nothing; the list stays in the Output pane.
- When **one form is left**, the project goes back to the one-file shape:
  `<project>.dbas` is the whole program again. The remaining form's code
  moves there, followed by the shared section, and its names lose the
  prefix (`frmMain_btnGo_Click` becomes `btnGo_Click`). Its per-form file is
  kept as `.bak`. A one-form program has no `Show<Form>()`, `Close<Form>()`,
  `IsOpen<Form>()` or `QuitProgram()`; lines that call them are listed too,
  and are part of the same offer.

Removing and renaming rewrite the project's files, so both refuse to start
while one of those files has unsaved changes in the editor. DBtui does not
guess what a line that used a removed form should call instead: it comments
out or leaves, as you choose.

**Renaming a widget** of one form also follows through the project: the
other forms' files and the shared section are searched for
`<form>_<old>_...` names, not only the form's own file.

**F7 and F8** work from any file of the project: with `<project>_<form>.dbas`
in front F7 goes to that form's designer, and F8 checks the whole program
(a form's file has no `Main` of its own). F8 with a form in front checks the
code generated from it.

## Widget reference

There are 19 kinds; eighteen are on the Widgets tab and the Dialog is on the Tools tab. Handler signatures: `KeyDown(key AS STRING)` gets the key's
name (`"a"`, `"enter"`, `"ctrl+s"`); `KeyPress(key AS STRING)` gets the typed
text and fires only for keys that type something; `KeyUp(key AS STRING)` gets
the name of a key that was released (on terminals that report releases — see
the notes below); `MouseDown`, `MouseUp` and
`MouseMove` take `(button AS STRING, x AS INTEGER, y AS INTEGER)` with the
position in the widget's own cells; all other handlers take no arguments unless
the table says so. A key handler may call `ConsumeKey()` to stop the built-in
handling of that key.

"Common" in the Events column means GotFocus, LostFocus, KeyDown, KeyPress,
KeyUp, MouseDown, MouseMove, MouseUp.

| Kind | Its own properties | Events | Helpers |
|---|---|---|---|
| Button | OnClick Dialog (a Dialog to show when clicked) | **Click** (click, Enter, Space), DblClick, common | `_SetText(s)`, `_Text()` |
| Canvas | — | **Render(w, h) AS STRING** (a FUNCTION: return what to draw), **Click(x, y)**, DblClick, common | — |
| Checkbox | Checked | **Change**, Click, common | `_SetChecked(b)`, `_Checked()` |
| ComboBox | Items, Selected | **Change** (a different item was chosen), Click, common | always: `_SetItems(list)`, `_SelectedIndex()`, `_SelectedText()`; `_SetSelectedIndex(i)` |
| Dialog | Kind (confirm, input or file); Message and Buttons, or Prompt and Default, or Mode, Start Dir, Filter, Hidden and Default Name | **Close(button)** — for an input dialog **Close(button, text)**, for a file dialog **Close(button, path)**; GotFocus (shown), LostFocus (dismissed) | always: `Show<Name>()` |
| Label | — | Click, DblClick, Change (its caption was set), MouseDown, MouseMove, MouseUp | `_SetText(s)`, `_Text()` |
| ListBox | Items, Selected | **Change**, **DblClick** (Enter or a double-click on a row), Click, common | always: `_SetItems(list)`, `_SelectedIndex()`, `_SelectedText()`; `_SetSelectedIndex(i)` |
| Menubar | Menus (the Menu Editor) | each item fires its own **`<ItemName>_Click()`** | — |
| Panel | — (its children name it as their Parent) | Click, DblClick, common | — |
| ProgressBar | Min, Max, Value | Click, DblClick, MouseDown, MouseMove, MouseUp | `_SetValue(n)`, `_Value()` |
| PropGrid | Rows (`key=value`), Cursor | **Change** (the selected row moved, or an edited value was committed), Click, common | `_SetItems(list of "key=value")`, `_SetValue(key, v)`, `_Value(key)`, `_SelectedKey()` |
| RadioButton | Checked, Group | **Change**, Click, common | `_SetChecked(b)`, `_Checked()` |
| ScrollBar | Min, Max, Value, Orient (h or v) | **Change**, Click, common | `_SetValue(n)`, `_Value()` |
| ScrollPanel | Content (lines); Border, Corners, Caption, Caption Justify, V Scrollbar, H Scrollbar | Click, DblClick, common | `_SetContent(text)` |
| StatusBar | Segments | Click, DblClick, MouseDown, MouseMove, MouseUp | always: `_SetText(s)` (empty restores the segments) |
| TabStrip | Tabs, Active; Border, Corners, Caption, Caption Justify (its pages' widgets name it as their Parent and a tab as their Page) | **Change** (another tab was selected), Click, common | `_SetSelected(i)`, `_Selected()` |
| TextArea | Border, Corners, Caption, Caption Justify, V Scrollbar, H Scrollbar | Change (the text changed), Click, DblClick, common | `_SetText(s)`, `_Text()` |
| TextInput | — | **Enter** (the Enter key), Change (the text changed), Click, DblClick, common | always: `_Text()`, `_SetText(s)` |
| Tree | Nodes (a leading `-` per level of depth), Cursor | **Change**, Click, common | `_SetSelected(i)`, `_Selected()`, `_SelectedText()`, `_SetItems(list)` |

Every kind also has `_SetVisible(b)` / `_Visible()` (a hidden widget is not
drawn, not a Tab stop and cannot be clicked), `_SetEnabled(b)` / `_Enabled()`
(a disabled widget is drawn faint and takes no input) and `_SetFocus()`.
Hiding or disabling a Panel or a TabStrip does the same to everything inside
it.

Notes on behaviour:

- Setters do not fire `Change`, with one exception: a Label's `_SetText`.
- **KeyUp.** `<Name>_KeyUp(key)` runs when a key is released while the widget
  has the focus, and `Form_KeyUp(key)` for every release. A terminal reports
  releases only if it implements the kitty keyboard protocol; a program that
  defines either handler (or calls `KeyUpSupported()`) asks the terminal for
  them, and no other program does. `KeyUpSupported()` returns TRUE once the
  terminal has agreed — it answers just after the first frame, so ask when
  you need to know, not in `Form_Load`. Where it stays FALSE no KeyUp ever
  fires and everything else works as usual. `examples/keyup_demo` shows it;
  see [Known limitations](#known-limitations) for which terminals do.
- **Focus.** `GotFocus` and `LostFocus` fire on Tab, Shift+Tab, a click and
  `_SetFocus()`. The widget that has the focus when the program starts gets
  its `GotFocus` once, right after `Form_Load`.
- **ComboBox.** Enter, Space, Down or a click opens the list; Up and Down
  move; Enter or a click picks; Esc or a click elsewhere cancels. The list
  shows six rows. When there are more items, its bottom border shows the
  position (`7/12`) and `▲` / `▼` for items above and below.
- **PropGrid.** Up, Down, PgUp, PgDn, Home, End and the wheel move the
  selected row; a click selects a row. Enter or F2, or a click on the row
  already selected, edits its value in place; Enter commits (Tab or a click
  elsewhere also commits), Esc cancels. The selected row is highlighted
  whether or not the grid has the focus; the focus shows on the header row,
  which is drawn reversed.
- **Tree.** Enter or a click on a node with children collapses or expands it.
  A tree with more visible nodes than rows scrolls to keep the selected node
  in view. `_SetItems` takes the same strings the designer stores:
  `"src"`, `"-main.dbas"`, `"--notes"`.
- **Panel.** A widget whose Parent is a Panel is a live control: it takes
  focus, clicks and typing and fires its events. It is drawn inside the
  Panel's border and clipped to it. A Panel whose content is taller than its
  interior scrolls: Up, Down, PgUp, PgDn, Home and End when the Panel has the
  focus, the mouse wheel over it, a click on its first or last interior
  row, and its scrollbar. Tabbing to a child that is scrolled out of view
  scrolls the Panel to show it. A Panel may be inside another Panel.
- **The wheel, and what it scrolls.** The wheel goes to the innermost thing
  under the pointer that scrolls: a ListBox, ComboBox, Tree, PropGrid,
  ScrollPanel or ScrollBar, else the Panel or TabStrip page around it. When
  that is already at its end in the wheel's direction — a ListBox on its
  last row, a ScrollPanel at its last line — the turn is passed on to the
  container around it, and from a container at its end to the one around
  that: the way a web page scrolls on when a list inside it has run out.
  Turned the other way the innermost one moves first again. A turn nothing
  can use does nothing. `examples/scroll_demo` has a ListBox inside a
  scrolling Panel.
- **A container's scrollbar.** A Panel, or a TabStrip page, with more
  content than rows draws a vertical scrollbar in the last column of its
  interior — only then, so a container whose content fits gives up no
  column (and one that stretches until it fits loses the bar again). It is
  the ScrollBar widget's bar: `▲` and `▼` scroll a row, a click on the
  track above or below the thumb scrolls a page, and the thumb, which is as
  long as the share of the content in view, can be dragged. The bar is
  drawn over whatever a child puts in that column, and takes the clicks
  there. A vertical ScrollBar widget's thumb drags the same way (firing
  `Change`). `examples/scroll_demo` shows both.
- **A framed ScrollPanel's or TextArea's scrollbar** (its *V Scrollbar* /
  *H Scrollbar* properties) is that bar too, in a gutter inside the frame:
  the arrows scroll a row (a column), the track pages, and the thumb — as
  long as the share of the text in view — can be dragged. A ScrollPanel's
  horizontal bar scrolls it sideways, as far as the end of the longest line
  of the text it has now: `_SetContent` sets the bar's range anew, and text
  narrower than the column the panel was scrolled to brings it back to its
  end. A TextArea wraps its lines, so its horizontal bar has nothing to
  scroll, and its vertical bar counts the rows shown — a line wrapped onto
  three rows is three; and since a TextArea shows what its cursor is on,
  scrolling one with its bar moves the cursor into view.
- **TabStrip.** Each tab is a page. A widget whose Parent is the TabStrip
  is on the page its Page property names, and is a live control like a
  Panel's child. Only the selected tab's widgets are drawn, are Tab stops
  and can be clicked; they are clipped to the page area, which is the
  TabStrip's box below its tab row and rule (and inside its border, if it
  has one). Left and Right on the focused TabStrip, or a click on a tab,
  turn the page and fire `Change`; `_SetSelected(i)` turns it from code
  without firing `Change`, and moves the focus on if it was on the page that
  went away. A page whose widgets reach below the page area scrolls, the
  way a Panel does: the mouse wheel over it; Up, Down, PgUp, PgDn, Home and
  End when the TabStrip has the focus; and Tab to a widget that is out of
  view scrolls the page to show it; a page with more content than rows has
  a scrollbar, as a Panel does. A page turned to starts at its top. A
  TabStrip anchored to both edges of an axis stretches with its container,
  and its pages' widgets follow its right and bottom edges by their own
  anchors, as a Panel's children do. A page can hold a Panel, and a Panel a
  TabStrip. A TabStrip that hosts no widget draws one row naming the active
  tab instead of a page. `examples/tabs_demo` shows pages;
  `examples/pages_demo` shows them scrolling, stretching and nested.
- **Dialog.** A Dialog is not drawn on the form; `Show<Name>()` pops it over
  the form and it takes the keyboard until dismissed. `button` is the caption
  of the button chosen, or `""` for Esc or the close glyph.
- **File dialog.** A Dialog whose Kind is *file* is a file picker, built on
  the Bubbles `filepicker` component. Its properties: Text (the title);
  *Mode*, `open` or `save`; *Start Dir*, the directory it first lists (blank
  is the directory the program runs in; a relative path is relative to it);
  *Filter*, the extensions offered, such as `.txt, .md` (blank is every
  file — files of other types are listed but cannot be chosen); *Hidden*,
  `no` or `yes`, whether hidden files are listed when it opens; and for
  save, *Default Name*. `<Name>_Close(button, path)` gets the result: `path`
  is the absolute path chosen and `button` is `"Open"` or `"Save"`; when the
  dialog was cancelled `path` is `""` and `button` is `"Cancel"`, or `""` for
  Esc or the close glyph. An Open dialog only reports a file that exists. A
  Save dialog adds a name field (a Bubbles `textinput`) and reports the
  directory being shown plus the name typed, giving the name the first
  extension of the Filter when it has none; it writes nothing itself.
  Keys: Up, Down, PgUp and PgDn move; Enter or Right opens a directory;
  Left or Backspace goes up one; Enter on a file chooses it (in a Save
  dialog, puts its name in the field); Tab and Shift+Tab move between the
  list, the name field and the buttons; Esc cancels. Alt+H turns the
  hidden files on and off. In a Save dialog Ctrl+N makes a new folder: it
  asks for the name in place of the name field (another `textinput`), Enter
  creates the folder in the directory being shown and goes into it, and Esc
  goes back to the dialog; a name that is empty, is a path, already exists
  or cannot be created is refused with the reason on the dialog's last
  row, and the prompt stays. That last row is the hint line: it names these
  two keys and says whether hidden files are on. Every row of the list
  has three columns: the name, the size (`folder` for a directory) and the
  date and time the entry was last modified. The columns are added around
  the rows the `filepicker` draws, so its highlight mark and styles stay;
  the highlighted row is drawn on the selection colour across all three. A
  name longer than its column (25 characters) is cut and ends in `…`; the
  row under the list shows such a name whole while its row is highlighted,
  and is empty otherwise. Mouse: a click
  highlights a row, a click on the highlighted row opens or chooses it, the
  wheel moves the highlight, and the buttons and close glyph take clicks.
  `examples/filedlg_demo` shows all of it.
- **Canvas.** Your `Render` function returns the text to draw (ANSI styling
  is passed through). A form with a Canvas also gets the raw `Form_Key` and
  `Form_Mouse` hooks below. `examples/editor_demo` and
  `examples/splitpane_demo` show what can be built this way.

## Tools: components with no face

The Tools tab holds what Visual Basic kept in the same box beside the
controls: components that do a job for the program without being drawn — a
timer, a socket. Each one placed on a form brings ready-made code into the
generated `.dbas`: helpers named after it, and events that arrive in your
code on the UI thread exactly like a button's Click (a background goroutine
does the waiting, and hands each event to the program to run between
redraws, so a handler may set widgets freely). Tools start when the program
starts and stop when it ends; in a project of several forms, a form's tools
run whether or not the form is open.

The first event in each list is the one DBtui writes a stub for; the others
are called only if your code has a SUB of that name (right-click the stamp
to add one). `name` stands for the tool's name.

| Tool | Properties | Helpers | Events |
|------|------------|---------|--------|
| **Timer** | Interval (ms), Enabled | `name_Enabled()`, `name_SetEnabled(b)`, `name_Interval()`, `name_SetInterval(ms)` | `Timer()` |
| **TcpClient** | Host, Port, Lines (LineMode) | `name_Connect()`, `name_Close()`, `name_Send(text)`, `name_IsConnected()`, `name_Host/SetHost`, `name_Port/SetPort` | `DataArrival(data)`, `Connected()`, `Closed()`, `Error(message)` |
| **TcpServer** | Port (0 = any free one), Lines, Listen | `name_Listen()`, `name_Stop()`, `name_Send(conn, text)`, `name_Broadcast(text)`, `name_Disconnect(conn)`, `name_Clients()`, `name_Listening()`, `name_Address()`, `name_Port/SetPort` | `DataArrival(conn, data)`, `ClientConnected(conn, address)`, `ClientClosed(conn)`, `Error(message)` |
| **UdpSocket** | LocalPort (Port; 0 = any free one), RemoteHost (Host), RemotePort (ToPort), AutoOpen (Open) | `name_Open()`, `name_Close()`, `name_Send(text)`, `name_SendTo(address, text)`, `name_IsOpen()`, `name_Address()`, `name_LocalPort/SetLocalPort`, `name_RemoteHost/SetRemoteHost`, `name_RemotePort/SetRemotePort` | `DataArrival(data, address)`, `Error(message)` |
| **NetCfg** | Interval (ms; 0 = only on Refresh) | `name_Refresh()`, `name_Ready()`, `name_Nics()` (a list of `NetCfgNic`), `name_Nic(name)`, `name_NicNames()`, `name_Hostname()`, `name_PrimaryIP()`, `name_Gateway()`, `name_GatewayNic()`, `name_DNS()`, `name_SearchDomains()`, `name_TakenAt()`, `name_Report()`, `name_NicReport(name)`, `name_Interval/SetInterval`; `NetCfgSize(bytes)` | `Updated()`, `Changed()`, `Error(message)` |
| **HttpClient** | URL, Timeout (s) | `name_Get(url)`, `name_Post(url, contentType, body)`, `name_Cancel()`, `name_Busy()`, `name_URL/SetURL` | `Response(status, body)`, `Error(message)` |
| **Process** | Command, WorkDir, AutoRun | `name_Start()`, `name_Run(cmdline)`, `name_Send(text)`, `name_CloseInput()`, `name_Kill()`, `name_Running()`, `name_Command/SetCommand` | `Output(text)`, `Exited(code)`, `Error(message)` |
| **FileWatcher** | Path, Interval (ms), Enabled | `name_Path/SetPath`, `name_Enabled/SetEnabled`, `name_Interval/SetInterval` | `Changed(path)` |
| **Settings** | AppName | `name_Get(key, default)`, `name_Set(key, value)`, `name_Delete(key)`, `name_Keys()`, `name_File()` | — |
| **Dialog** | Kind and the rest (see the widget reference) | `Show<Name>()` | `Close(button …)` |

Notes:

- **Lines.** With LineMode on, each DataArrival is one line without its
  newline, and Send adds one; off, DataArrival gets whatever arrived.
- **Process** runs its command line through the system shell (`sh -c`, or
  `cmd /C` on Windows), so pipes and `;` work; output and errors both arrive
  as Output lines. `Run(cmdline)` sets the command and starts it.
- **FileWatcher** polls (portable, no extra package): it reports a file, or
  any file in a folder, that is created, changed or deleted.
- **Settings** keeps `key value` pairs in `settings.txt` in the user's
  config folder (`~/.config/<AppName>/` on Linux), written on every Set.
- **UdpSocket** has no connection: each Send is one datagram (it may be
  lost, or arrive out of order) and each one that arrives is one
  DataArrival, with the sender's `host:port` — pass that to `SendTo` to
  answer it. Send and SendTo open the port first if it is not open. A
  RemoteHost of `255.255.255.255` broadcasts. With LocalPort 0,
  `name_LocalPort()` says the port the system chose.
- **NetCfg** reads in the background, once at the start and then every
  Interval: every network interface as a `NetCfgNic` (Name, Index, MAC, MTU,
  Up, Running, Loopback, Flags, IPv4 and IPv6 as `address/prefix`, State,
  SpeedMbps, RxBytes, TxBytes, and RxRate / TxRate in bytes a second since
  the reading before), the host name, the default IPv4 gateway and its
  interface, the address the machine goes out from, the DNS servers and
  search domains. `Updated` follows every reading; `Changed` only when
  something other than the traffic moved. State, speed and the traffic
  come from Linux's `/sys`; elsewhere State is up or down and they stay 0.
  The gateway comes from `/proc/net/route` on Linux, `route -n get
  default` on macOS and the BSDs, `route print` on Windows; DNS from
  `resolv.conf`, or on Windows from PowerShell (asked every 30 seconds, or
  on Refresh, as it is slow).
- `examples/tools_demo` uses every tool but the Dialog and NetCfg;
  `examples/netcfg_demo` shows NetCfg.

## Your own widgets and tools (extensions)

You can add widgets and tools of your own without rebuilding DBtui. An
extension is a folder with a JSON manifest (`<Kind>.dbext`: its properties,
events and design-time look) and a DBasic template (`<Kind>.dbas`: the code
copied into every program that uses it). Once installed, it appears at the
end of the Widgets or Tools palette, marked `◇`. From there you place it,
set its properties, add its event handlers and run it like a built-in kind.

```bash
dbtui ext new widget Gauge          # a working widget to start from
dbtui ext check Gauge               # is the manifest right?
dbtui ext install Gauge             # for you; --project <dir> for one project
dbtui ext list                      # what DBtui finds, and anything it skipped
```

Extensions are read from your user folder (`$DBTUI_EXTENSIONS`, else
`~/.config/dbtui/extensions`) and from a project's own `extensions/` folder.
The generated program contains the template's code, so it builds anywhere.
**[EXTENSIONS.md](EXTENSIONS.md)** is the full guide: the manifest, the
template's placeholders and the routines DBtui calls, events, goroutines,
and the commands. `examples/ext_demo` uses a `Stepper` widget and a
`Countdown` tool from its own `extensions/` folder.

## Widgets created at run time

A program can also make widgets while it runs — a row per record, a form
built from a file. Five kinds can be created this way, each with one call
that returns the widget's name (the handle every other call takes):

| Call | Makes |
|---|---|
| `AddButton(name, x, y, w, text)` | A Button. `w` = 0 sizes it to its caption. |
| `AddLabel(name, x, y, w, text)` | A Label. `w` = 0 sizes it to its text. |
| `AddTextInput(name, x, y, w, text)` | A one-line text field (a Bubbles `textinput`) holding `text`. |
| `AddCheckbox(name, x, y, w, text, checked)` | A Checkbox. `w` = 0 sizes it to its caption. |
| `AddListBox(name, x, y, w, h, items)` | A ListBox (a Bubbles `list`) of `w` x `h` cells; `items` is a `[]STRING`. |
| `RemoveWidget(name)` | Takes the widget away. If it had the focus, the focus moves to the next widget. |

`x`, `y` are form cells, as in the designer. A name is any string that is
not empty; adding a second widget under a name replaces the first. The calls
work from any handler and from `Form_Load`.

A run-time widget behaves like a designed one of its kind. It is a Tab stop
(a Label is not), after the designed widgets and in the order created; it is
drawn over the designed widgets and gets the mouse first; the widget under
the mouse is highlighted; Enter and Space press a Button and toggle a
Checkbox; a click in a TextInput places the cursor; arrows, the wheel and a
click move a ListBox's selection. A Button wider than its caption centres
it between its brackets, as a designed one does.

**In a container, and anchored.** A new widget is on the form itself,
pinned to its top-left corner. Two calls give it what a designed widget's
Parent, Page and Anchor properties give that one:

| Call | Does |
|---|---|
| `Widget_SetParent(name, parent, page)` | Puts the widget inside the designed Panel called `parent`, or on page `page` (0-based) of the designed TabStrip of that name; `page` is ignored for a Panel. `""` puts it back on the form. A `parent` that is not a Panel or TabStrip of the form changes nothing. |
| `Widget_SetAnchors(name, edges)` | Pins it to edges of its container (the form, or its parent): any of `T`, `B`, `L`, `R`, as in `"T,R"` or `"T,B,L,R"`. `""` is top-left. |

```basic
AddButton("btnMore", 46, 10, 10, "More")
Widget_SetParent("btnMore", "pnlTools", 0)
Widget_SetAnchors("btnMore", "T,R")
```

A widget in a container is that container's child in every way a designed
one is. It is drawn inside it and clipped to it; it scrolls with it, and
counts towards how far the container scrolls and whether it shows a
scrollbar; the wheel over it scrolls the container (a ListBox takes the
wheel first, until its selection is at its end);
Tab to it scrolls it into view; it is shown only while its TabStrip page is,
and hidden or disabled together with its container. Its `x`, `y` are still
form cells as in the designer — the cell it would have there, inside the
container as designed — whatever the container has done since.

Anchors work as they do for a designed widget ([Stretching](#stretching)):
pinned to the right or bottom edge only, the widget follows that edge;
pinned to both edges of an axis, it stretches along it (a Button's brackets
move apart, a TextInput shows more text, a ListBox more rows), down to one
cell. And as for a designed widget, its `x`, `y`, `w`, `h` are its box *at
the size its container was designed* — the form's Width and Height (or,
when those are blank, the extent of the form's designed widgets), the
Panel's or TabStrip's Size. The numbers stay what you passed; where the
widget is drawn follows from them and the container's size now, on every
resize.

Its helpers take the name as their first argument:

| Helper | For |
|---|---|
| `Widget_SetText(name, s)`, `Widget_Text(name)` | The caption of a Button, Label or Checkbox; the text of a TextInput. |
| `Widget_SetChecked(name, b)`, `Widget_Checked(name)` | A Checkbox. |
| `Widget_SetItems(name, list)`, `Widget_SelectedIndex(name)`, `Widget_SelectedText(name)`, `Widget_SetSelectedIndex(name, i)` | A ListBox. |
| `Widget_SetVisible(name, b)`, `Widget_Visible(name)` | Any kind: hidden is not drawn, not a Tab stop, not clickable. |
| `Widget_SetEnabled(name, b)`, `Widget_Enabled(name)` | Any kind: disabled is drawn faint and takes no input. |
| `Widget_SetFocus(name)` | Moves the keyboard focus to it. |
| `Widget_Move(name, x, y)` | Puts it at another cell (design cells, like `x`, `y` above). |
| `Widget_Exists(name)` | TRUE while there is a run-time widget of that name. |

A helper given a name that does not exist does nothing (and returns `""`,
`FALSE` or `-1`). As with designed widgets, setters fire no event.

Events cannot have a SUB each, since the names are not known until the
program runs. They all go to one handler, if you define it:

```basic
SUB Form_DynamicEvent(name AS STRING, ev AS STRING)
    IF name = "btnOK" AND ev = "Click" THEN ...
END SUB
```

`ev` is `Click` (any kind; a Button also on Enter or Space), `Change` (a
Checkbox toggled, a TextInput's text altered, a ListBox's selection moved),
`Enter` (the Enter key in a TextInput), `DblClick` (Enter or a double-click
on a ListBox row), `GotFocus` or `LostFocus`. The handler may add and remove
widgets, the one that fired included.

All of this is generated only for a form whose code calls one of the
`Add...` functions. In a project with several forms the names carry the
form's prefix like every other generated name — `frmEdit_AddButton(...)`,
`frmEdit_Widget_SetText(...)`, `SUB frmEdit_Form_DynamicEvent(name, ev)` —
and a form that is opened again starts with its designed widgets only.
On a form that creates widgets at run time every TabStrip has pages, also
one that no designed widget is on. `examples/dynamic_demo` shows run-time
widgets on a designed form, inside its Panel and on its TabStrip's pages,
anchored; `examples/dynforms_demo` builds a whole overlay form from them in
a multi-form program; `examples/edge_demo` disables a Panel with a run-time
Button in it.

## Form-level hooks

These four are always called, so DBtui always creates their stubs:

| Hook | When |
|---|---|
| `SUB Form_Load()` | Once at startup, before the first frame. The helpers already work here. |
| `SUB Form_Close()` | Just before the program quits — also when it is stopped by SIGINT, SIGTERM or SIGHUP (see [Signals](#signals)). |
| `SUB Terminal_Resize(w, h)` | Whenever the terminal changes size. |
| `SUB Form_Wake()` | On the UI thread, after a background goroutine called `_dbtuiWake()`. Update widgets from here, not from the goroutine. |

A form with a Canvas also gets:

| Hook | When |
|---|---|
| `SUB Form_Key(key)` | Every key, before the built-in handling. Call `ConsumeKey()` to swallow it, `RequestQuit()` to quit cleanly. |
| `SUB Form_Mouse(kind, button, x, y)` | `kind` is `click` (a button press), `release`, `motion` or `wheel`. |

These are used only if you define them:

| Hook | When |
|---|---|
| `SUB Form_Paste(text)` | The terminal pasted text (bracketed paste). |
| `SUB Form_DynamicEvent(name, ev)` | An event of a widget created at run time (see [Widgets created at run time](#widgets-created-at-run-time)). |
| `SUB Form_KeyUp(key)` | A key was released, whatever has the focus (terminals with the kitty keyboard protocol only; `KeyUpSupported()` tells). |
| `FUNCTION Form_QueryClose(mode) AS BOOLEAN` | Something asked to quit. Return FALSE to refuse. `mode` is `close` (the title-bar glyph), `key` (Esc or Ctrl+C), `signal` (SIGINT or SIGTERM — see [Signals](#signals)) or `quit` (anything else). `RequestQuit()` is not asked. |
| `FUNCTION Form_StartSize(cols, rows) AS (INTEGER, INTEGER)` | The window size to ask for when the program relaunches itself in Windows Terminal. |

### Signals

A program that has a `Form_QueryClose`, or a `Form_Close` with statements in
it, catches the signals that ask a process to end, and treats them like any
other quit:

| Signal | Sent by | What runs |
|---|---|---|
| SIGTERM | `kill <pid>`, a system shutdown; on Windows the console window being closed, a logoff or a shutdown | `Form_QueryClose("signal")`, which may refuse; then `Form_Close`, and the program ends. |
| SIGINT | `kill -INT <pid>`; Ctrl+C when the program is not reading the keyboard | The same. (Ctrl+C typed into the program is a key: mode `key`.) |
| SIGHUP | The terminal window being closed, a dropped SSH connection | `Form_Close`, and the program ends. `Form_QueryClose` is not asked: nobody is left to answer. |
| SIGKILL (`kill -9`), Windows "End task" | | Nothing. No program can catch these. |

The hooks run on the UI thread like every other handler, so they may use the
helpers. A refused signal leaves the program running; the next one is asked
again. In a program with several forms every open form's `Form_QueryClose` is
asked, the one on top first, and then each form's `Form_Close` runs. A
program with neither hook (an empty `Form_Close` stub counts as none) is left
to Bubble Tea, which ends it on SIGINT and SIGTERM. Windows gives a program a
few seconds for all this before it ends it regardless. Once a signal has been
accepted and the hooks have run, the program is certain to end: if its input
is not a terminal (redirected, or a console that has gone) and so cannot be
shut down in the ordinary way, it ends itself after three seconds.
`examples/signal_demo`
and `examples/autosave_demo` show both hooks.

## Keys in a generated program

| Key | Does |
|---|---|
| Tab, Shift+Tab | Move the focus to the next / previous widget. |
| Enter, Space | Activate the focused widget (press a Button, toggle a Checkbox, open a ComboBox). |
| Arrows, PgUp, PgDn, Home, End | Move within the focused widget. |
| Esc, Ctrl+C | Quit — or close the open menu, popup, dialog or edit first. |

The mouse works throughout: click to focus and activate, wheel to scroll
(the innermost scrollable under the pointer, then the containers around
it), hover to highlight.

On Windows, a program started outside Windows Terminal relaunches itself inside
it: `wt --size <cols>,<rows> --title <title> -d <working directory> <program>
<its arguments>`. The size is the form's (or what `Form_StartSize` returns),
the title is the form's window title (else its Caption, else its Name), and
the new window starts in the same directory with the same arguments. A `;` in
any of them is passed as `\;`, because Windows Terminal ends a command at a
bare `;`. Nothing is relaunched when the program is already inside Windows
Terminal (`WT_SESSION` is set), when it is itself the relaunched copy
(`DBTUI_IN_TERMINAL` is set), when `wt.exe` is not on the PATH, or on any other
system.

To see what a program would do without doing it, set
`DBTUI_RELAUNCH_DRYRUN=1`: it prints `relaunch: no`, or `relaunch: yes` and the
command line (one quoted argument per line), and exits before the UI starts.
With that set, `DBTUI_RELAUNCH_GOOS` stands in for the operating system and
`DBTUI_RELAUNCH_WT` for the path of `wt.exe` (set but empty means "not
found"), so the Windows behaviour can be checked on any system. Neither does
anything without `DBTUI_RELAUNCH_DRYRUN=1`.

## Tests

Three scripts under `test/`. Run them from this directory; each prints
`RESULT: PASS` or `RESULT: FAIL` on its last line.

| Script | What it proves |
|---|---|
| `bash test/codegen_golden.sh` | The IDE builds, and regenerating each of the 29 example projects reproduces its committed `.dbas` files byte for byte. |
| `bash test/smoke_widgets.sh` | The generated programs behave (437 cases): twenty-seven of them are built and driven under a pseudo-terminal, and the screen is checked after keys, clicks, wheel events and changes of the terminal's size (grown, shrunk under the form's designed size, restored; a bordered form's maximise glyph). The Windows Terminal relaunch is checked through its dry run: the exact command line for a plain launch, arguments, a designed title, `Form_StartSize` and a multi-form program, and every case that must not relaunch. KeyUp is checked against a driver that answers as a kitty-protocol terminal and is sent the protocol's release reports, and against one that does not answer. The signal cases send a running program SIGTERM, SIGINT, SIGHUP and SIGKILL, and close its terminal under it, then read what its `Form_QueryClose` and `Form_Close` wrote. |
| `bash test/smoke_ide.sh` | The IDE's own UI behaves (162 cases): About, the Tools tab (its components put on a form, with their own properties) and the menu routes to the shortcuts it used to hold, the replace walk, the New Form confirmation and what a second form does to a project, the event popup (KeyUp among its events, a handler written with its signature and wired in), the designer's colour preview, its TabStrip pages and a file Dialog's properties, the Parent property's validation, Run > Clear Output, the Menu Editor, dragging a Panel or TabStrip with its children, removing and renaming a form, the offer to comment out the lines that used a removed form, a form's own names made private to it and the report of a name that is still declared twice, a widget rename carried into the other forms' files, F7 and F8 from a per-form file, the status bar making room for a long message, the project tree's folder markers, the find switches (case, whole word, regular expressions with `$1`) in Find, Replace and Find in Files, by their function keys and by Alt+C / Alt+W / Alt+R, the scope-aware outline, and Rename Symbol. It runs the IDE with a scratch HOME and working directory. |

A fourth, `bash test/real_kitty.sh`, runs `keyup_demo` in the real kitty
terminal on a virtual display (it needs `kitty`, `Xvfb` and `xdotool`, and
skips itself without them), presses a key and reads kitty's screen back: the
`KeyUp` event with nothing simulated. The repository's CI runs it, and runs
the two smoke scripts on Linux and on macOS.

The two smoke scripts need Python 3 with the `pyte` package
(`pip install pyte`) and skip themselves without it. `test/vtdrive.py` is the
driver they share; run it by hand to see a program's screen after a key
sequence:

```bash
python3 test/vtdrive.py ./myprog "tab,tab,enter,hold:0.5"
python3 test/vtdrive.py ./myprog "resize:140x50,hold:0.3,resize:40x12" --size 80x24
```

The terminal is 100 x 40 unless `--size COLSxROWS` starts it at another
size. A `resize:COLSxROWS` token in the key sequence resizes it while the
program runs — the pseudo-terminal's window size changes, the program gets
`SIGWINCH`, and the screen is read at the new size — which is how the suite
maximises a program, shrinks it under its designed size and restores it.

Three more tokens and three options reach what keys alone cannot:

```bash
# Be a kitty-protocol terminal, type "a", then report its release (ESC [ 97 ; 1 : 3 u).
python3 test/vtdrive.py ./myprog "a,raw:1b5b39373b313a3375" --kitty --want "up: a"
# Send SIGTERM; the program must have ended, having written this to that file.
python3 test/vtdrive.py ./myprog "signal:TERM,hold:0.5" --alive no --file "out.log=asked signal|closed"
# Close the terminal under the program.
python3 test/vtdrive.py ./myprog "hangup" --alive no --nofile "half-written.tmp"
```

`raw:HEX` sends those bytes as the terminal would, `signal:NAME` sends the
program a signal, and `hangup` closes its terminal. `--kitty` makes the
driver answer the program's keyboard-enhancements query the way a terminal
with the kitty keyboard protocol does (without it the query goes unanswered,
as on any other terminal); `--alive yes|no` and `--file NAME=TEXT` /
`--nofile NAME` are read after the last token, before the driver ends the
program.

After an intentional change to the generator, regenerate the examples with
`dbtui gen`, read the diff, and commit the new `.dbas` files: those are the
golden files.

## Known limitations

What is left is what a terminal cannot do. Each says why.

**A terminal cannot do it**

- **`KeyUp` fires only on a terminal that implements the kitty keyboard
  protocol.** A terminal reports key presses; it reports releases only under
  that protocol's "report event types" enhancement, which a generated program
  requests when it defines a `KeyUp` handler. At the time of writing kitty,
  Ghostty, foot, Alacritty (0.13 and later), iTerm2 (3.5 and later), Rio and
  WezTerm (with its `enable_kitty_keyboard` option on) implement it; macOS
  Terminal.app, GNOME Terminal and the other VTE-based terminals, xterm,
  PuTTY and the legacy Windows console do not, and there no `KeyUp` ever
  fires. To check the
  terminal you are on, call `KeyUpSupported()` in the program (TRUE once the
  terminal has confirmed the enhancement) or run `examples/keyup_demo` and
  press its *Supported?* button. Even where it works, the protocol does not
  report the release of Enter, Tab or Backspace at this enhancement level,
  and a terminal multiplexer (tmux, screen) in between has to pass the
  protocol through. `test/smoke_widgets.sh` tests this against the driver's
  own stand-in for such a terminal, and `test/real_kitty.sh` in the real
  kitty terminal with a real key press.
- **Alt chords depend on the terminal.** Menu mnemonics (Alt+letter), the
  file dialog's Alt+H and the IDE's Alt+C / Alt+W / Alt+R arrive only if the
  terminal sends Alt as a prefix ("Meta sends Escape"); a terminal that
  keeps Alt for itself never passes them on. A Menubar also opens with a
  click or from the keyboard once Tab has reached it, a file dialog's
  *Hidden* property sets whether hidden files are listed to begin with, and
  the IDE's find switches are on F6 / F7 / F8 as well.
- **No click count.** A double-click is two clicks on the same widget within
  half a second, timed by the program; the terminal does not report one.
- **Nothing runs when the process is killed outright.** SIGKILL (`kill -9`,
  the out-of-memory killer) and, on Windows, `TerminateProcess` ("End task")
  cannot be intercepted by any program, so neither `Form_QueryClose` nor
  `Form_Close` runs and nothing is saved. The signals that *ask* a program to
  end are caught by every program that defines one of those hooks — SIGTERM,
  SIGINT, SIGHUP (the terminal closed), and on Windows the console's close,
  logoff and shutdown events, which Windows follows with a forced end after
  a few seconds: see [Signals](#signals). On Windows `tools/verify.sh --windows` sends a
  generated program a console interrupt and checks that its hooks ran and
  that it ended, and the repository's CI closes a program's console window
  (the event Windows also raises at logoff and shutdown) and checks the
  same.
- **One window per program.** A terminal program has the one window it runs
  in — the terminal's — and cannot open another, or place one on the
  desktop. So the forms of a multi-form program are all shown inside that
  window, one over the other or as overlays drawn on the form below, and
  the start form is the one that sets the window size and title asked for
  in the Windows Terminal relaunch (`Form_StartSize`).
- **The Windows Terminal relaunch is not launched for real by the automated
  tests.** They use the dry run, which checks the decision and the exact
  `wt.exe` arguments on every platform, and a stand-in `wt.exe` under Wine.
  The real launch was verified by hand on Windows 11 — a generated program
  started outside a Terminal session reopened itself as a child of
  `WindowsTerminal.exe` with its arguments intact — and is not part of the
  automated suites because it opens a window on the desktop.
