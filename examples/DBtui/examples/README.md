# DBtui example projects

Each directory here is one DBtui project: a `<name>.dbproj` (the designed
form) and its partner `<name>.dbas` (the generated program above the
`DBTUI:USER` marker, hand-written code below it). A project with several
forms (`multiform_demo`) has one more `.dbas` per form. The user guide is
[`../README.md`](../README.md).

```bash
cd examples/DBtui
dbasic build dbtui.dbas -o dbtui

./dbtui gen examples/<name>/<name>.dbproj     # regenerate the .dbas (keeps your code)
dbasic run examples/<name>/<name>.dbas        # build + run it
```

Or open the `.dbproj` in DBtui and press F5.

All twenty-five projects are in the codegen test (`test/codegen_golden.sh`
regenerates each and compares it with the committed `.dbas`). The ones marked
*smoke* are also built and driven by `test/smoke_widgets.sh`.

| Project | What it shows | Smoke |
|---|---|---|
| [Widgets](#widgets) | One of each ordinary widget kind | yes |
| [quit_demo](#quit_demo) | The smallest useful form: a label and two buttons | |
| [dialog_demo](#dialog_demo) | Dialog widgets: confirm and input | yes |
| [chrome_demo](#chrome_demo) | A Menubar and a Panel with a child | yes |
| [menu_demo](#menu_demo) | Cascading submenus, checked and disabled items | yes |
| [colors_demo](#colors_demo) | Form and widget colours | yes |
| [combo_demo](#combo_demo) | ComboBox popups, click-to-cursor, anchoring | yes |
| [events_demo](#events_demo) | Every optional event and helper; live Panel children | yes |
| [filedlg_demo](#filedlg_demo) | Dialog widgets: the Open / Save file picker | yes |
| [tabs_demo](#tabs_demo) | TabStrip pages hosting widgets | yes |
| [pages_demo](#pages_demo) | Pages that scroll and stretch; Panels in Panels; a TabStrip in a scrolling Panel | yes |
| [stretch_demo](#stretch_demo) | Every widget kind anchored to both edges, stretching with the terminal | yes |
| [resize_demo](#resize_demo) | A bordered form that re-lays itself out when resized, maximised or shrunk | yes |
| [scroll_demo](#scroll_demo) | A scrollbar on a Panel and a TabStrip page: arrows, paging, a thumb to drag; wheel scroll chaining | yes |
| [multiform_demo](#multiform_demo) | Three forms in one program | yes |
| [startsize_demo](#startsize_demo) | `Form_StartSize` and a window title for the Windows Terminal relaunch | yes |
| [overlay_demo](#overlay_demo) | Forms shown as windows over other forms | yes |
| [dynamic_demo](#dynamic_demo) | Widgets created while the program runs, in containers and anchored too | yes |
| [dynforms_demo](#dynforms_demo) | A form built entirely at run time, in a multi-form program | yes |
| [namespace_demo](#namespace_demo) | Two forms that declare the same names | yes |
| [edge_demo](#edge_demo) | A wrapping TextArea's scrollbar, a ScrollPanel given wider text, a disabled Panel's run-time child | yes |
| [keyup_demo](#keyup_demo) | The `KeyUp` event and `KeyUpSupported()` | yes |
| [signal_demo](#signal_demo) | `Form_QueryClose` and `Form_Close` when the program is sent SIGTERM, SIGINT or SIGHUP | yes |
| [autosave_demo](#autosave_demo) | Saving in `Form_Close`, which also runs when the program is stopped from outside | yes |
| [canvas_demo](#canvas_demo) | A Canvas drawn by hand | |
| [editor_demo](#editor_demo) | A text editor on one Canvas | yes |
| [splitpane_demo](#splitpane_demo) | Draggable split panes on one Canvas | yes |
| [radio](#radio) | An internet radio player | |
| [StarWord](#starword) | A WordStar-style word processor | yes |

`DBMaxx/` is not a project: it holds reference documents for a DOS program
(Automaxx) kept as source material for a future example.

## Widgets

A showcase form with fourteen kinds side by side — Button, Label, TextInput,
Checkbox, RadioButton, ComboBox, ListBox, ProgressBar, ScrollBar, TabStrip,
Tree, TextArea, PropGrid (in its own colours) and a framed ScrollPanel — plus
a Dialog. Run it and Tab through them. It is the owner's working test project,
so its layout changes from time to time.

## quit_demo

A quit confirmation modelled on DBtui's own: a message Label and two Buttons
(Discard / Cancel). The handlers below the marker print the choice to stderr
and exit. Open `quit_demo.dbas` to see how little hand-written code a form
needs, and where it goes.

## dialog_demo

Three Buttons and two Dialog widgets, a confirm and an input. Two of the
Buttons name a dialog in their *OnClick Dialog* property, so it shows without
any code; the `<Name>_Close(button)` handler receives the button chosen (and,
for the input dialog, the text typed).

## filedlg_demo

The Dialog widget's *file* kind: four Buttons, each showing a file picker.
**Open...** browses from the directory the program runs in; **Save As...** is
a Save dialog with a name field and a `.txt` filter (a name typed without an
extension gets `.txt`); **Open text...** starts in `./sub` and offers only
`.txt` and `.md` files; **Open any...** lists hidden files from the start
(its Hidden property). `<Name>_Close(button, path)` receives the path chosen,
or `""` when the dialog was cancelled; the handlers show it on the form.
In every one Alt+H turns the hidden files on and off and every row of the
list gives its entry's size and date; in the Save dialog Ctrl+N
makes a new folder and goes into it. Apart from such a folder nothing is
read or written — the dialogs only report a path.

## chrome_demo

A Menubar across the top and a Panel holding a Label. Down or a click opens a
menu; each item has its own `<ItemName>_Click` handler. The Panel's child is a
live widget clipped to the Panel.

## menu_demo

What the Menu Editor can build: multi-level cascading submenus, separators,
checked and disabled items, and shortcut labels. Right opens a submenu, Left
closes it.

## colors_demo

A form with a foreground colour and three widgets: a Label with its own
colour, a Label that inherits the form's, and a Button with both a foreground
and a background. The designer previews the same colours.

## combo_demo

A fixture as much as a demo. Two ComboBoxes with real dropdowns — Enter, Space,
Down or a click opens the list; Up and Down move; Enter or a click picks
(firing `<Name>_Change`); Esc or a click elsewhere cancels. The first has eight
items in a six-row list, so its bottom border shows the position and an arrow
for the side with more. A TextInput and a TextArea show a click placing the
cursor. The rest shows anchoring as the terminal is resized: a Menubar pinned
to the top-right corner, a ListBox that stretches, a ComboBox pinned to the
bottom edge (its popup opens upward), and a Panel that stretches downward with
a Button pinned to *its* bottom edge and a ListBox that stretches with it.
Tools > Reset swaps the first combo's items with `cbColor_SetItems`.

## events_demo

The fixture for everything a generated program does on request. Its handlers
write what happened to the status bar, so it doubles as a live reference:

- **Events.** Beyond a kind's primary event, an event is wired in by defining
  its SUB below the marker: `btnGo_GotFocus()`, `btnGo_KeyPress(key)`,
  `lblInfo_Click()`, `lblInfo_MouseDown(button, x, y)`, `txtName_Change()`,
  `dlgAsk_LostFocus()`. The start widget's `GotFocus` fires once after
  `Form_Load` (the status bar starts with `load got:btnGo`).
- **Runtime helpers.** Calling one generates it: `pbLoad_SetValue(60)`,
  `lblCount_SetText("count 2")`, `btnGone_SetVisible(FALSE)`,
  `txtName_SetEnabled(FALSE)`, `txtIn_SetFocus()`, `tabs_SetSelected(2)`,
  `pg_SetValue("name", "x")`. The **SetAll** button calls one per kind;
  **Refill** replaces the Tree's nodes with `tree_SetItems`.
- **Live Panel children.** The widgets inside the two Panels take focus,
  clicks and typing like any other. The left Panel is shorter than its
  content: scroll it with the wheel, or Tab down to the label below its
  border and the Panel scrolls to show it.
- **PropGrid editing.** Click a row, press Enter, type, press Enter: the
  status bar shows the `Change` with the new value.

## tabs_demo

TabStrip pages. The left TabStrip has three tabs, each a page with its own
widgets: a Label, a TextInput and a Button on *General*; a Checkbox, a Button
and a Panel (with a Button inside) on *Advanced*; a Label on *About*. Each
widget's Parent is the TabStrip and its Page the tab. Left and Right on the
TabStrip or a click on a tab turn the page; only the page showing is drawn,
tabbed through and clickable. **Next tab** turns the page from code with
`tabs_SetSelected`, and Enter in the name field does the same while the field
has the focus, so the focus moves to the new page. The second TabStrip has a
border: its pages sit inside it. A fixture as well as a demo.

## pages_demo

Containers that scroll, stretch and nest. Run it in a terminal larger than
80x24 to see the anchors work. The TabStrip is anchored to all four edges, so
it grows with the terminal: on *Pinned* one Button follows the page's
bottom-right corner and a ListBox stretches with the page. *Long* holds
Buttons far below the page area; the page scrolls with the wheel, with Up,
Down, PgUp, PgDn, Home and End on the focused TabStrip, and when Tab reaches
a Button that is out of view. On the right a Panel stretched in height holds
a second Panel that stretches with it, each with a Button that follows its
bottom edge. At the bottom left a Panel that scrolls holds another TabStrip,
whose second page scrolls too. A fixture as well as a demo.

## stretch_demo

One widget of every kind, each anchored to both edges of an axis. The form
is designed at 77x24; in a larger terminal the widgets of rows 2-9 widen
(a Button's brackets move apart, a ProgressBar lengthens, a ComboBox's popup
is as wide as its face), the Tree, PropGrid, ScrollPanel, TextAreas and the
vertical ScrollBar grow taller, and the Panel at the bottom widens with the
Button inside it. The status bar says what was clicked, wherever in the
stretched box the click lands. A fixture as well as a demo.

## resize_demo

A bordered 60x20 form with a maximise glyph: a ProgressBar across the top, a
ListBox, a framed TextArea with a scrollbar and a TabStrip side by side, and
a Panel along the bottom, all anchored. Click `▢` (or resize the terminal
once it is maximised) and every one is laid out again: the ListBox and the
TextArea show more rows, the TabStrip keeps to the right edge with its
page's last Label on its bottom row, the Panel's Buttons follow its right
edge. On a terminal smaller than the form the widgets shrink, down to the
smallest form (51x16 here), and under that the form is clipped. The
TextArea's scrollbar pages and drags. A fixture as well as a demo.

## scroll_demo

A Panel with twelve rows of content in six, and a TabStrip page with ten
Buttons in six rows: each draws a scrollbar in its last column. Click `▲` /
`▼` to scroll a row, the track to scroll a page, or drag the thumb, whose
length is the share of the content showing. The second Panel and the
*Short* page fit and have no scrollbar. The ScrollBar widget on the right is
the same bar; its thumb drags too. The third Panel holds a ListBox above
some Labels: the wheel over the list moves its selection, and once that is
at its end the same wheel scrolls the Panel (scroll chaining). A fixture as
well as a demo.

## multiform_demo

A project with three forms, generated as one program. **Details...** on the
main form opens `frmDetail` on top of it; its `Form_Load` reads the name typed
on the main form, and **OK** writes the result into the main form's label and
closes the form — the main form is back just as it was left, its field still
filled in. **About...** (there is one on each of the two forms: the names do
not collide) opens a third form over whichever is showing. Esc closes the form
on top; **Quit program** ends the program from anywhere.

Four files: `multiform_demo.dbas` is the program (`ShowfrmDetail()`,
`ClosefrmDetail()`, `QuitProgram()` and a shared section with a global all
forms use), and `multiform_demo_frmMain.dbas`, `_frmDetail.dbas` and
`_frmAbout.dbas` hold each form with its handlers, every name prefixed with
the form's: `frmDetail_btnOK_Click`, `frmMain_lblResult_SetText`. Build and
run `multiform_demo.dbas`.

## startsize_demo

A small form for the Windows Terminal relaunch. Its user section defines
`Form_StartSize(cols, rows)`, which is given the form's design size and
returns the size the new window should open at — here a margin around the
design size, or `STARTSIZE=<cols>x<rows>` from the environment where a real
program would read its settings. The form also has a window title of its own,
with a `;` in it (Windows Terminal's command separator, which the generated
code escapes). On any system,
`DBTUI_RELAUNCH_DRYRUN=1 DBTUI_RELAUNCH_GOOS=windows DBTUI_RELAUNCH_WT=wt.exe ./startsize_demo`
prints the command line it would start instead of running. A fixture as well
as a demo.
## overlay_demo

Four forms in one program, two of them **overlays**. **Popup...** opens
`frmPopup`, whose Overlay property is set: it is drawn 40 x 9 cells (its
Width and Height), centred over the main form, with its own border and close
glyph. The main form stays on screen around it but is not live — a click on
its **Count** button does nothing until the popup is closed. **More...** on
the popup opens `frmConfirm`, an overlay over the overlay; it has no size of
its own, so it is as large as its widgets need, and its form colours set it
apart. **Canvas...** opens `frmDraw`, an ordinary full-screen form with a
Canvas: `q` leaves through `frmDraw_RequestQuit()`, and Esc asks
`frmDraw_Form_QueryClose`, which says no the first time. **Wake later**
starts a goroutine that wakes the main form two seconds on — open the popup
meanwhile and the main form's label still changes under it.

Five files: `overlay_demo.dbas` (the program and the shared globals) and one
`overlay_demo_<form>.dbas` per form. A fixture as well as a demo.

## dynamic_demo

Widgets created **while the program runs**. Only the top row, a Panel and a
TabStrip were drawn in the designer; `Form_Load` makes the rest with
`AddLabel`, `AddTextInput`, `AddCheckbox`, `AddButton` and `AddListBox`. **Add** appends one more Button
each time and **Remove** takes the newest away (`RemoveWidget`); **Dismiss**
is a run-time Button that removes itself. **Hide** and **Disable** use the
by-name helpers (`Widget_SetVisible`, `Widget_SetEnabled`), and Enter in the
designed field at the top right copies its text into the run-time one and
moves the focus there. Every event of a run-time widget arrives in
`Form_DynamicEvent(name, ev)`, which logs it.

The Panel and the TabStrip are filled at run time too
(`Widget_SetParent`): the Panel's widgets are clipped to it and scroll with
it — one is below its last row, so it has a scrollbar — and the TabStrip's
two pages each show their own. `Widget_SetAnchors` pins a Button to the
Panel's right edge, stretches a TextInput across it, keeps a Button on the
TabStrip page's bottom row and a Label in the form's bottom-right corner:
resize the terminal and they follow. The *lock tabs* Checkbox disables the
TabStrip, and with it the run-time widgets on its pages. A fixture as well
as a demo.

## dynforms_demo

The same in a program with two forms. `frmAsk` is an overlay with **no**
designed widgets: its `Form_Load` builds it each time it is opened
(`frmAsk_AddLabel`, `frmAsk_AddTextInput`, ...), and OK reports what was
typed back to the main form. Cancel is anchored to the form's right edge
(`frmAsk_Widget_SetAnchors`), so in a terminal narrower than the overlay it
moves left with that edge. A fixture as well as a demo.

## namespace_demo

Two forms, each written with a `count`, a `stepBy`, a `Tally` type, a
`tally` and a `bump()` of its own. What a form declares at top level in its
file is private to it: DBtui gave each name the form's prefix
(`frmLeft_count`, `frmRight_bump()`), so the two do not clash and **Bump**
on either form counts for that form alone, by its own step. **Peek left** on
the right form reads the left form's count by its full name. `total`,
`lastWho` and `note()` are declared in the shared section of
`namespace_demo.dbas` and are the same for both. The comments in the forms'
files show what stays unrenamed: a field, a `count:` key, a method's name.
A fixture as well as a demo.

## edge_demo

Three corners of the generated runtime, mostly a fixture. A framed TextArea
whose six lines each wrap onto three rows: its scrollbar is about the
eighteen rows shown, so the thumb is a third of the track and reaches the
end only at the last wrapped row. A framed ScrollPanel with a horizontal
bar: **Wide** gives it text wider than the designed text (`_SetContent`)
and the bar scrolls to the end of the new longest line, no further;
**Short** gives it text that fits, and the panel comes back from wherever it
was scrolled to. A Panel with one designed Button: **AddIn** puts a second
one in it at run time (`AddButton`, `Widget_SetParent`), and **Off** / **On**
disable and enable the Panel — both Buttons are drawn faint while it is off.

## canvas_demo

A paint grid drawn entirely by the program on a Canvas: arrows move a cursor,
Space or a click toggles a dot. The Canvas is anchored to all four edges, so it
grows with the terminal. Start here to learn `<Name>_Render`, `<Name>_Click`
and `Form_Key`.

## editor_demo

A complete multi-line text editor on one Canvas: a line-number gutter, a
cursor, insert and delete, Enter splitting and Backspace joining lines,
vertical and horizontal scrolling, click-to-place, and Ctrl+S reporting on a
status row. It shows that an editor like DBtui's own can be written in a
generated program.

## keyup_demo

A TextInput, a Button and three Labels that report key releases:
`txtType_KeyUp(key)` for a release while the box has the focus,
`Form_KeyUp(key)` for every release. Defining either is what makes the program
ask the terminal for them. They arrive only on a terminal that implements the
kitty keyboard protocol (kitty, Ghostty, foot, Alacritty, iTerm2, ...); the
*Supported?* button shows what `KeyUpSupported()` says about the one you are
on. On any other terminal the labels stay as they are and the rest works.

## signal_demo

What happens when a program is stopped from outside. **Edit** leaves unsaved
changes, **Save** clears them, and `Form_QueryClose` refuses to quit while
there are any — whether the quit is Esc (`mode` is `key`) or `kill <pid>` from
another terminal (`signal`). Closing the terminal window (SIGHUP) is not
asked; `Form_Close` runs regardless. Each step is appended to
`signal_demo.log` in the working directory, so run it from a scratch
directory and read the log afterwards. `kill -9` leaves no line: nothing can
run then.

## autosave_demo

The smallest program that keeps its user's work: `Form_Close` writes the note
to `autosave_demo.txt` and `Form_Load` reads it back. Because `Form_Close`
also runs on SIGTERM, SIGINT and SIGHUP, the note survives `kill <pid>` and a
closed terminal window. Run it from a scratch directory.

## splitpane_demo

The shell of an IDE — a sidebar beside an editor above an output pane — drawn
on one full-form Canvas, with a vertical and a horizontal splitter dragged
through `Form_Mouse`. Click a bar to grab it, move, click to drop.

## radio

A real program: browse and play internet radio from the free
[radio-browser.info](https://www.radio-browser.info/) directory. Type a name
and Tab to **Search** (or **Top 100**), Tab into the list and pick with the
arrow keys, Tab to **Play** / **Stop**, Esc to quit.

It shows two things. First, widgets filled at run time: the station ListBox is
loaded from live API data with `lstStations_SetItems()`. Second, a real audio
pipeline: the stream URL is decoded by an `ffmpeg` child process into raw PCM,
which `github.com/ebitengine/oto/v3` plays. Because ffmpeg does the decoding,
every codec works (MP3, AAC, AAC+). The `ffmpeg` binary must be on your PATH;
without it, Play shows a one-line hint. It needs network access and an audio
device.

## StarWord

A word processor in the style of WordStar 7.0, built on one Canvas and the raw
key and mouse hooks: the WordStar control-key commands (`^K` block and save
menu, `^Q` quick menu), pull-down menus, block operations, find and replace,
character formatting, a ruler and status line. About 7,000 lines of DBasic
below the marker. It starts at an opening menu; press N for a new document.
It saves files where you run it, so run it from a scratch directory.
