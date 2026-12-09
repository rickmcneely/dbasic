# Writing your own widgets and tools

DBtui comes with a set of **widgets** (things drawn on a form: Button,
ListBox, Tree …) and **tools** (things with no face that do a job for the
program: Timer, TcpClient, Process …). You can add your own of either kind
without changing or rebuilding DBtui. One you write is called an
**extension**.

An extension is a folder that holds two files:

| File | What it is |
|------|------------|
| `<Kind>.dbext` | A JSON **manifest**. It gives the kind's name, says whether it is a widget or a tool, and lists its properties, its events, the Go packages it needs and how it looks in the designer. |
| `<Kind>.dbas` | A **template**: ordinary DBasic code with a few placeholders. DBtui copies it into every program that uses the kind, once for each instance on a form, with the placeholders filled in. |

Once it is installed, your kind sits in the Widgets or Tools palette next to
the built-in ones, marked `◇`. You place it, name it, set its properties in
the Properties panel, right-click it to add event handlers and press F5 to
run, just as you would a Button.

The generated program **contains** the template's code. A program that uses
your widget builds and runs anywhere, including on a machine with no
extension installed.

`examples/ext_demo/` is a complete project that uses two extensions: a
`Stepper` widget and a `Countdown` tool. Its `extensions/` folder is worth
reading next to this page.

---

## Quick start

```bash
# 1. Make a working starting point (a widget that counts clicks)
dbtui ext new widget Gauge          # writes Gauge/Gauge.dbext and Gauge/Gauge.dbas

# 2. Edit Gauge/Gauge.dbext and Gauge/Gauge.dbas (see below)

# 3. Check the manifest and template
dbtui ext check Gauge

# 4. Install it for yourself ...
dbtui ext install Gauge
#    ... or for one project only
dbtui ext install Gauge --project path/to/myproject

# 5. Start DBtui again: Gauge is at the end of the Widgets palette
```

A tool works the same way: `dbtui ext new tool Poller` gives you a tool that
raises a `Tick` event on a timer.

The scaffolds build and run as they are, so you can install one first and
try it on a form before you change anything.

---

## Where extensions live

DBtui reads extensions in two places:

| Where | Who it is for |
|-------|---------------|
| Your **user folder**: `$DBTUI_EXTENSIONS` if set, else `~/.config/dbtui/extensions` (Linux, BSD), `~/Library/Application Support/dbtui/extensions` (macOS), `%AppData%\dbtui\extensions` (Windows) | You: every project you open |
| A project's **`extensions/` folder**, next to its `.dbproj` (and `./extensions` in the folder you start DBtui from) | That project: it goes wherever the project goes |

Each extension has its own sub-folder (`extensions/Stepper/Stepper.dbext` …).
If a project has a kind of the same name as one in your user folder, the
project's copy wins. That way a project keeps working with the version it
was written for.

DBtui reads your user folder when it starts, and reads a project's folder
when you open or generate that project. **After you change an extension,
start DBtui again** and press F5. Each time it generates code, DBtui writes
the current template into the program.

To share a project that uses extensions, ship its `extensions/` folder with
it. Anyone who opens it in DBtui then gets the kinds in their palette. The
generated `.dbas` builds without the folder.

If you open a project and one of its kinds is not installed, DBtui says
`not installed (left out of the program): …` in the status bar, and
`dbtui gen` prints a warning. The `.dbproj` keeps the instance and its
properties, but it is left out of the program until the extension is
installed again.

---

## The manifest (`<Kind>.dbext`)

```json
{
  "Kind": "Stepper",
  "Type": "widget",
  "Blurb": "a number, up and down",
  "Description": "A whole number between Min and Max ...",
  "Version": "1.0.0",
  "Author": "you",
  "Width": 18,
  "Height": 1,
  "Text": "Value",
  "Preview": ["$TEXT: ◀ 0 ▶"],
  "Imports": [],
  "Props": [
    {"Key": "Value", "Label": "Value", "Prompt": "the number it starts at:", "Kind": "int", "Default": "0"},
    {"Key": "Max",   "Label": "Max",   "Prompt": "the largest number:",      "Kind": "int", "Default": "10"}
  ],
  "Events": [
    {"Name": "Change", "Params": "value AS INTEGER", "Note": "the number changed"}
  ]
}
```

| Field | Meaning |
|-------|---------|
| `Kind` | The kind's name, as the palette shows it and as `.dbproj` files store it. Letters, digits and `_`, starting with a letter. It may not be the name of a built-in kind. |
| `Type` | `"widget"` or `"tool"`. |
| `Blurb`, `Description` | A few words, and a longer explanation. |
| `Version`, `Author` | Free text. The version is written into the generated code beside the template. |
| `Template` | The template's file name, in the same folder. The default is `<Kind>.dbas`. |
| `Imports` | Go packages the template uses, such as `"time"`, `"math/rand AS rand"` or `"github.com/x/y"`. `lipgloss`, `strings`, `fmt` and `os` are always imported. |
| `Width`, `Height`, `Text` | Widgets only: the size and Text of a newly placed widget. |
| `Preview` | Widgets only: how the widget looks on the design canvas, one string per row. `$TEXT` becomes the widget's Text. Rows are cut or padded to the widget's size. With no Preview the designer draws a dotted box with the kind's name in it. |
| `Props` | The properties the Properties panel shows for it (below). |
| `Events` | The events it raises (below). A tool needs at least one. |

### Properties

Each entry in `Props` becomes a row in the Properties panel and a
placeholder in the template:

| Field | Meaning |
|-------|---------|
| `Key` | The name: the template's placeholder is `$P_<Key>`. Letters, digits and `_`. |
| `Label` | The panel's label for the row. The default is the Key. |
| `Prompt` | The question shown when the row is edited. |
| `Kind` | `text` (the default), `int`, `bool` or `enum`. |
| `Options` | For `enum`: the choices, such as `["left", "center", "right"]`. |
| `Default` | The value a newly placed instance starts with. |

In the template, a `$P_…` placeholder becomes a value of the right kind:

| Kind | Becomes | Example |
|------|---------|---------|
| `text`, `enum` | a quoted string | `"right"` |
| `int` | a whole number | `10` |
| `bool` | `TRUE` or `FALSE` (the panel shows yes / no) | `TRUE` |

Text is always written as a correctly quoted string. Whatever someone types
into the panel stays inside the quotes.

Every widget also has the five rows that all widgets have: Kind, Name, Text,
Pos and Size. `$TEXT` is the Text, quoted.

### Events

Each entry in `Events` is an event the template can raise:

| Field | Meaning |
|-------|---------|
| `Name` | The event's name. The handler is `SUB <name>_<Event>(…)`, such as `stpQty_Change`. |
| `Params` | Its parameters as DBasic writes them, such as `"value AS INTEGER, text AS STRING"`, or `""` for none. |
| `Note` | One line. It becomes the comment above the handler's stub. |

The **first** event in the list is the main one. When you place the widget
or tool, DBtui writes an empty handler for it into your code, as it does for
a Button's Click. You add the others by right-clicking the instance, or by
writing the SUB yourself. Your template may raise every event at any time:
for an event the program has no handler for, DBtui adds an empty SUB, so the
call is always valid.

---

## The template (`<Kind>.dbas`)

The template is DBasic. DBtui copies it into the program once for each
instance, after replacing:

| Placeholder | Becomes |
|-------------|---------|
| `$N` | The instance's name, such as `stpQty` |
| `$TEXT` | Its Text, as a quoted string (widgets) |
| `$P_<Key>` | Each property's value, as in the table above |

Give every routine and variable a name that contains `$N`. That is what keeps
two instances on a form (`stpA`, `stpB`) apart, each with its own state.
Begin a name with `_$N_` for something the program is not meant to use, and
with `$N_` for what it may call.

### What DBtui calls

| Routine | Widget | Tool | When |
|---------|--------|------|------|
| `FUNCTION $N_Render(w AS INTEGER, h AS INTEGER, focused AS BOOLEAN) AS STRING` | **required** | — | Every time the screen is drawn. Return the widget's contents, `w` columns by `h` rows. Anything larger is cut. `focused` is TRUE while it has the keyboard focus, and the widget shows that however it likes. |
| `SUB $N_Key(key AS STRING)` | optional | — | A key pressed while it has the focus. `key` is bubbletea's name for it: `"a"`, `"up"`, `"enter"`, `"ctrl+s"`. Tab, Shift+Tab, Esc and Ctrl+C are not passed in: they move the focus and quit, as on every form. |
| `SUB $N_Click(x AS INTEGER, y AS INTEGER)` | optional | — | A left click inside it. `x` and `y` count from its top-left corner, starting at 0. A click also gives it the focus. |
| `SUB $N_Start()` | optional | optional | Once, when the program starts. |
| `SUB $N_Stop()` | optional | optional | Once, when the program ends. Stop goroutines here, and close files and connections. |

Like every widget on a form, yours is in the Tab order. One with no
`$N_Key` simply ignores the keys it gets.

Everything else in the template is yours: state, helper functions for the
program to call (`$N_Value()`, `$N_SetValue(n)`), and private routines.

### Raising an event

Call it: `$N_Change(_$N_Value)`. The call goes to the program's handler, or
to the empty SUB DBtui adds when there isn't one.

### Goroutines: hand events to the UI thread

A tool usually waits for something, such as a timer, a socket or a process.
Do the waiting in a goroutine (`SPAWN`), but **never** touch the program's
state or raise an event from it directly: the screen is drawn on another
thread. Wrap the work in `_dbtuiToolPost`. It runs the code on the UI
thread between two redraws, so the handler may set widgets freely:

```basic
SUB _$N_Run(quit AS CHAN OF BOOLEAN)
    DIM tk AS POINTER TO time.Ticker = time.NewTicker(time.Second)
    DEFER tk.Stop()
    DO
        SELECT
            CASE RECEIVE FROM quit
                EXIT SUB
            CASE RECEIVE FROM tk.C
                _dbtuiToolPost(SUB()
                    _$N_Left = _$N_Left - 1
                    $N_Tick(_$N_Left)        ' raise Tick, on the UI thread
                END SUB)
        END SELECT
    LOOP
END SUB
```

`_dbtuiToolPost` waits until the program is running, so a goroutine started
in `$N_Start` can post at once.

Widgets don't need this: `$N_Render`, `$N_Key` and `$N_Click` already run on
the UI thread.

### Other things a template may call

| Call | Does |
|------|------|
| `RequestQuit()` | From `$N_Key` or `$N_Click`: the program quits cleanly (Form_Close runs, the terminal is restored). |
| `_dbtuiToolPost(SUB() … END SUB)` | Runs code on the UI thread (above). |
| `_dbtuiWake()` | Asks for a redraw and fires the form's `Form_Wake`. |

### A whole widget

This is the scaffold that `dbtui ext new widget Counter` writes:

```basic
DIM _$N_Count AS INTEGER = $P_Start
DIM _$N_Caption AS STRING = $TEXT

FUNCTION $N_Render(w AS INTEGER, h AS INTEGER, focused AS BOOLEAN) AS STRING
    DIM st AS lipgloss.Style = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Width(w).Height(h)
    IF focused THEN st = st.BorderForeground(lipgloss.Color("12"))
    RETURN st.Render(_$N_Caption + ": " + Str(_$N_Count))
END FUNCTION

SUB $N_Key(key AS STRING)
    IF key = "enter" OR key = "space" THEN _$N_Bump()
END SUB

SUB $N_Click(x AS INTEGER, y AS INTEGER)
    _$N_Bump()
END SUB

SUB _$N_Bump()
    _$N_Count = _$N_Count + 1
    $N_Change(_$N_Count)        ' raise the Change event
END SUB

FUNCTION $N_Count() AS INTEGER
    RETURN _$N_Count
END FUNCTION
```

On a form, a Counter called `cntHits` becomes `cntHits_Render`,
`cntHits_Key` and so on. The program's code can then say:

```basic
SUB cntHits_Change(count AS INTEGER)
    lblStatus_SetText("hits: " + Str(count))
END SUB
```

### Projects with several forms

In a project with more than one form, each form's code is kept apart under
the form's name (see "Several forms in one project" in the README). Inside its own form a
template's names work as written. Code in another form reaches them with
the form's prefix, such as `frmMain_stpQty_Value()`.

---

## `dbtui ext` — the commands

| Command | Does |
|---------|------|
| `dbtui ext new widget <Kind> [folder]` | Writes a working widget to start from (`<folder>` defaults to `<Kind>`). It never overwrites a file. |
| `dbtui ext new tool <Kind> [folder]` | The same for a tool. |
| `dbtui ext check <folder>` | Reads the manifest and template and says what is wrong, or `ok`. |
| `dbtui ext install <folder>` | Checks it, then copies the folder into your user folder. |
| `dbtui ext install <folder> --project <dir>` | Copies it into `<dir>/extensions/` instead. |
| `dbtui ext remove <Kind> [--project <dir>]` | Deletes it from your user folder (or the project's). |
| `dbtui ext list` | The extensions DBtui finds, where each comes from, and any it skipped and why. It exits 1 if it skipped any. |

`check` and `install` find the folder's single `.dbext` file. You can also
give the path of the `.dbext` itself.

---

## What `check` refuses

The manifest's names end up in the generated code as names, so each must be
one: the `Kind`, every property `Key` and every event `Name`. An event's
`Params` may hold only names, `AS`, commas, dots and `[]`. `Imports` must be
package paths, and an alias must be a name. Preview rows may not hold line
breaks or escape codes. A property or event listed twice, an `enum` with no
`Options` and a widget template with no `$N_Render` are also refused.

An extension that fails these checks is skipped when DBtui starts.
`dbtui ext list` shows why.

## Trust

The manifest is checked, but **the template is code**. It goes into every
program that uses the kind and runs with that program's rights, as any
DBasic you paste into your own code would. DBtui itself never runs a
template. It only copies the code into programs that you then build. Install
extensions you wrote yourself or have read, as you would any library.

## Limits

- The designer shows a widget's `Preview`. It does not run its `$N_Render`.
- A widget gets left clicks, and keys while it has the focus. The form's own
  `Form_Key` / `Form_Mouse` hooks see everything else.
- An extension is a folder of plain files, one level deep. `install` copies
  only the files directly in it.
- Changes are picked up when DBtui starts or a project is opened.
