#!/usr/bin/env bash
# =========================================================================
# smoke_widgets.sh — runtime behaviour smoke tests for generated widgets.
#
# The golden codegen test (codegen_golden.sh) proves the GENERATED CODE is
# byte-stable. It does NOT prove the widgets actually BEHAVE. This does: it
# builds the committed example programs, drives each under a pty (vtdrive.py
# + pyte), and asserts that keystrokes / clicks / the wheel produce the
# expected on-screen change — the class of bug a codegen diff can never
# catch (e.g. the file-watcher modal loop).
#
# SCOPE: this builds the COMMITTED generated programs — it does NOT re-run
# codegen. Twenty-six programs: Widgets (14 kinds), chrome_demo (Menubar + Panel),
# dialog_demo (Dialog), menu_demo (cascading menus), editor_demo and
# splitpane_demo (Canvas + raw hooks), StarWord, combo_demo (dropdowns,
# click-to-cursor, anchoring, anchored Panel children), events_demo (opt-in
# events, runtime helpers, live Panel children), colors_demo (designed
# colours), tabs_demo (TabStrip pages), filedlg_demo (the file-picker
# Dialog, run in a scratch directory), multiform_demo (three forms in one
# program), pages_demo (pages that scroll and stretch, nested containers),
# overlay_demo (overlay forms, QueryClose / RequestQuit / Wake across forms),
# startsize_demo (Form_StartSize, for the relaunch dry run), stretch_demo
# (every kind stretching by its anchors), scroll_demo (container scrollbars,
# wheel scroll chaining), resize_demo (a bordered form resized, maximised and
# shrunk), dynamic_demo and dynforms_demo (widgets created at run time — in
# containers and anchored too — in one form and in a multi-form program),
# namespace_demo (per-form private names), edge_demo (a wrapping
# TextArea's scrollbar, a ScrollPanel's range after _SetContent, run-time
# children of a disabled Panel drawn faint), keyup_demo (KeyUp under the
# kitty keyboard protocol, and without it), signal_demo and autosave_demo
# (Form_QueryClose / Form_Close on SIGTERM, SIGINT, SIGHUP and a closed
# terminal). The cases under "Resizing" change
# the terminal's size while a program runs.
# Together they cover all 19 widget kinds at runtime. The
# emitter->behaviour chain is covered transitively when both suites run:
# codegen_golden.sh proves the emitters reproduce each committed .dbas
# byte-for-byte, and this proves those .dbas files behave.
#
# A Widgets case Tabs focus to a target widget (focus index = order in the
# project: Button=0, Label=1, TextInput=2, Checkbox=3, RadioButton=4,
# ComboBox=5, ListBox=6, ProgressBar=7, ScrollBar=8, TabStrip=9, Tree=10,
# TextArea=11, PropGrid=12, ScrollPanel=13), acts, and checks the result.
# Keystroke recipes were calibrated against the real binary.
#
# USAGE:   bash test/smoke_widgets.sh
# EXIT:    0 = all pass; non-zero = build broke or a behaviour regressed.
# =========================================================================
# macOS has no `timeout`; perl is there and does the same.
command -v timeout > /dev/null || timeout() { perl -e 'alarm shift; exec @ARGV' "$@"; }

set -u

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$TEST_DIR/.." && pwd)"
cd "$ROOT" || { echo "FATAL: cannot cd to DBtui root"; exit 2; }

DBASIC="${DBASIC:-dbasic}"
DRIVE="$TEST_DIR/vtdrive.py"
# (The real path: on macOS the temp folder is reached through a symlink,
# and a program reports its own location without it.)
WORK="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "$WORK"' EXIT
BIN="$WORK/show"

if ! python3 -c "import pyte" 2>/dev/null; then
    echo "SKIP: pyte not installed (pip install pyte) — runtime smoke tests skipped"
    exit 0
fi

# build <committed.dbas> <out-bin> — build a generated program; fail on error.
fail=0
progs=0
build_prog() {
    local src="$1"; local out="$2"
    progs=$((progs + 1))
    echo "== build: $src =="
    if "$DBASIC" build "$src" -o "$out" > "$WORK/build.log" 2>&1; then
        echo "  ok"
    else
        echo "FAIL: $src did not build"
        tail -20 "$WORK/build.log" | sed 's/^/    /'
        fail=1
    fi
}

# The smoke programs. Widgets covers 14 kinds; chrome_demo adds Menubar +
# Panel; dialog_demo covers Dialog; the rest are named in the SCOPE note.
SHOW="$WORK/show"; CHROME="$WORK/chrome"; DLG="$WORK/dlg"; MENU="$WORK/menu"
EDIT="$WORK/edit"; SPLIT="$WORK/split"; SW="$WORK/starword"; COMBO="$WORK/combo"
EV="$WORK/events"; COL="$WORK/colors"; TABS="$WORK/tabs"; FDLG="$WORK/fdlg"
MF="$WORK/multiform"
PAGES="$WORK/pages"
MF="$WORK/multiform"; OV="$WORK/overlay"
build_prog examples/Widgets/Widgets.dbas         "$SHOW"
build_prog examples/chrome_demo/chrome_demo.dbas "$CHROME"
build_prog examples/dialog_demo/dialog_demo.dbas "$DLG"
build_prog examples/menu_demo/menu_demo.dbas     "$MENU"
build_prog examples/editor_demo/editor_demo.dbas "$EDIT"
build_prog examples/splitpane_demo/splitpane_demo.dbas "$SPLIT"
build_prog examples/StarWord/StarWord.dbas       "$SW"
build_prog examples/combo_demo/combo_demo.dbas   "$COMBO"
build_prog examples/events_demo/events_demo.dbas "$EV"
build_prog examples/colors_demo/colors_demo.dbas "$COL"
build_prog examples/tabs_demo/tabs_demo.dbas     "$TABS"
build_prog examples/pages_demo/pages_demo.dbas   "$PAGES"
build_prog examples/filedlg_demo/filedlg_demo.dbas "$FDLG"
build_prog examples/multiform_demo/multiform_demo.dbas "$MF"
build_prog examples/startsize_demo/startsize_demo.dbas "$WORK/startsize"
build_prog examples/overlay_demo/overlay_demo.dbas "$OV"
[ "$fail" -eq 0 ] || { echo "RESULT: FAIL (build)"; exit 1; }

# case <bin> <label> <keys> <assert...>  — assert tokens pass to vtdrive.
cases=0
case_run() {
    cases=$((cases + 1))
    local bin="$1"; shift
    local label="$1"; shift
    local keys="$1"; shift
    echo "== $label =="
    if python3 "$DRIVE" "$bin" "$keys" "$@"; then :; else fail=1; fi
}

# T (tab) helper strings for reaching each focus index.
T2="tab,tab"
T3="tab,tab,tab"
T5="tab,tab,tab,tab,tab"
T6="tab,tab,tab,tab,tab,tab"
T9="tab,tab,tab,tab,tab,tab,tab,tab,tab"
T10="tab,tab,tab,tab,tab,tab,tab,tab,tab,tab"
T12="$T10,tab,tab"
T13="$T12,tab"

# --- Widgets showcase (14 placeable kinds) ---------------------------------
# Startup: the canvas renders with focus on the Button.
case_run "$SHOW" "startup renders" "hold:0.3" \
    --want "[ Button ]" --want "[ ] option"

# Checkbox (idx 3): Space toggles [ ] -> [x].
case_run "$SHOW" "checkbox toggles on Space" "$T3,space,hold:0.3" \
    --want "[x] option"

# TextInput (idx 2, at X=2 Y=3): type "hello", click its 3rd cell (terminal
# col 5, row 4), type X — the click put the cursor there, so X lands mid-word.
case_run "$SHOW" "textinput click places the cursor" "$T2,h,e,l,l,o,lclick:5.4,X,hold:0.3" \
    --want "heXllo"

# ComboBox (idx 5, at X=2 Y=6): collapsed it is one row, "[red          v]".
# Enter drops the popup list (green/blue are only on screen while it is open).
case_run "$SHOW" "combobox Enter opens the popup" "$T5,enter,hold:0.3" \
    --want "[red          v]" --want "green" --want "blue"
# Down + Enter picks the next item and closes the popup.
case_run "$SHOW" "combobox Down+Enter changes the selection" "$T5,enter,down,enter,hold:0.3" \
    --want "[green        v]" --not "blue"
# Esc closes the popup and keeps the selection it opened with.
case_run "$SHOW" "combobox Esc cancels" "$T5,enter,down,down,esc,hold:0.3" \
    --want "[red          v]" --not "blue"
# Mouse: click the face (col 5, row 7) to open, click the 3rd popup row
# (row 11: face, top border, red, green, blue) to pick it.
case_run "$SHOW" "combobox click on an item selects it" "lclick:5.7,lclick:6.11,hold:0.3" \
    --want "[blue         v]" --not "green"

# ListBox (idx 6, bubbles/list): Down moves the selection bar to item two
# (the bubbles default delegate marks the selected row with a "│" cursor bar).
case_run "$SHOW" "listbox Down moves selection" "$T6,down,hold:0.3" \
    --want "│ item two"

# TabStrip (idx 9): Right activates the next tab (bracketed) + content row.
case_run "$SHOW" "tabstrip Right switches tab" "$T9,right,hold:0.3" \
    --want "[Advanced]" --want "Advanced tab"

# Tree (idx 10): Enter on the collapsed-able root hides its children.
case_run "$SHOW" "tree Enter collapses root" "$T10,enter,hold:0.3" \
    --want "▸ Project" --not "main.dbas"

# PropGrid (idx 12, bubbles/table at X=56 Y=7): a header row, then one row
# per key=value pair.
case_run "$SHOW" "propgrid shows its rows" "hold:0.3" \
    --want "Key" --want "Widget1" --want "Height" --want "Visible"
# The selected row is highlighted either way, so focus shows on the header.
case_run "$SHOW" "an unfocused propgrid has a plain header" "hold:0.3" \
    --rev "Key=no"
case_run "$SHOW" "the focused propgrid's header is reversed" "$T12,hold:0.3" \
    --rev "Key=yes" --rev "Value=yes"
# Down moves to "Width"; Enter opens the in-place editor on its value (100),
# typing appends, Enter commits.
case_run "$SHOW" "propgrid edits a value in place" "$T12,down,enter,x,y,enter,hold:0.3" \
    --want "100xy"
# Esc drops the edit: the value is unchanged.
case_run "$SHOW" "propgrid Esc cancels the edit" "$T12,down,enter,x,y,esc,hold:0.3" \
    --want "100" --not "100x"
# Mouse: a click on a row selects it (row "Height" = terminal row 11), a
# second click on it opens the editor; a click elsewhere commits.
case_run "$SHOW" "propgrid click selects, click again edits" "lclick:60.11,lclick:60.11,Z,lclick:5.2,hold:0.3" \
    --want "40Z"

# --- chrome_demo: Menubar + Panel (focus order: menubar=0, panel=1) --------
# Panel renders its framed child at startup.
case_run "$CHROME" "panel renders child" "hold:0.3" \
    --want "child-in-panel"

# Menubar (idx 0, focused at startup): Down opens the dropdown, which paints
# its framed box of items (the highlighted item is reverse-video, not marked).
case_run "$CHROME" "menubar opens dropdown" "down,hold:0.3" \
    --want "New" --want "Open"

# --- menu_demo: multi-level cascading menus + flags (menubar=0, label=1) ----
# Down opens File: items render with shortcut, checkmark, separator.
case_run "$MENU" "menu opens with shortcut + checked item" "down,hold:0.3" \
    --want "New" --want "Ctrl+N" --want "Recent" --want "Save"
# Move to Recent (down,down) and Right to cascade its submenu (Alpha/Beta).
case_run "$MENU" "submenu cascades on Right" "down,down,right,hold:0.3" \
    --want "Alpha" --want "Beta"
# Enter on a leaf fires its handler and closes the menu (box border gone).
case_run "$MENU" "selecting a leaf closes the menu" "down,enter,hold:0.3" \
    --not "┌"

# --- dialog_demo: Dialog (btnOpen focused; OnClickDialog pops confirm) ------
# Enter on the focused button opens the confirm dialog; Esc closes it.
case_run "$DLG" "dialog opens on click" "enter,hold:0.4" \
    --want "Are you sure?" --want "[ OK ]"
case_run "$DLG" "dialog closes on Esc" "enter,esc,hold:0.4" \
    --not "Are you sure?"

# --- editor_demo: a full text editor on ONE Canvas + Form_Key (self-host #5) -
# Startup: line-number gutter + seeded buffer render.
case_run "$EDIT" "editor renders gutter + buffer" "hold:0.4" \
    --want " 1 |" --want "FUNCTION greet"
# Typing inserts at the cursor (starts on the FUNCTION line, col 0).
case_run "$EDIT" "editor inserts typed text" "X,Y,Z,hold:0.4" \
    --want "XYZFUNCTION greet"
# Enter splits the line at the cursor (4 rights into "FUNCTION").
case_run "$EDIT" "editor Enter splits line" "right,right,right,right,enter,hold:0.4" \
    --want " 8 | TION greet"
# Backspace at col 0 joins the line onto the previous one.
case_run "$EDIT" "editor Backspace joins lines" "down,home,backspace,hold:0.4" \
    --want "AS STRING    RETURN"
# Ctrl+S paints the status bar (proves command-key chords reach Form_Key).
case_run "$EDIT" "editor Ctrl+S shows status" "ctrl+s,hold:0.4" \
    --want "saved 9 lines"

# --- splitpane_demo: draggable splitters on ONE Canvas (self-host #2a) ------
# Startup: the four-region IDE shell (sidebar | editor / output) renders.
case_run "$SPLIT" "splitpane renders four regions" "hold:0.4" \
    --want "EXPLORER" --want "main.dbas" --want "OUTPUT" --want "forms.dbas"
# Vertical bar (canvas col 24 = terminal 1-based col 26): click to grab, click
# col 13 to jump it left — the narrowed sidebar clips long filenames.
case_run "$SPLIT" "splitpane vbar drag narrows sidebar" "lclick:26.5,lclick:13.5,hold:0.4" \
    --want "EXPLORER" --not "forms.dbas"
# Same drag via a live MOTION event (grab, then mouse-move) — exercises the
# Form_Mouse motion path, not just clicks.
case_run "$SPLIT" "splitpane vbar live-motion drag" "lclick:26.5,move:13.5,hold:0.4" \
    --not "forms.dbas"
# NOTE: the HORIZONTAL bar shares this exact drag mechanism on the Y axis and
# works on a real terminal (verified under tmux). It is NOT asserted here
# because shrinking a pane blanks cells, and pyte cannot faithfully emulate
# bubbletea's region-shrink repaint — it leaves stale cells that a real
# terminal clears. The vbar cases above already cover click + motion + clamp.

# --- StarWord: modern WordStar 7.0 clone on a Canvas -----------------------
# With no file argument, StarWord starts at the WordStar-style Opening Menu;
# "N" opens a new document into the editor (so editor cases press N first).
case_run "$SW" "starword opening menu at startup" "hold:0.4" \
    --want "Opening Menu" --want "Open document" --want "New document"
case_run "$SW" "starword N enters the editor" "n,hold:0.4" \
    --want "StarWord" --want "untitled.WSu" --want "INSERT" --want "UTF-8"
case_run "$SW" "starword D opens the file prompt" "d,hold:0.4" \
    --want "Open file:"
# Typing inserts text and advances the column counter.
case_run "$SW" "starword types text" "n,H,i,hold:0.4" \
    --want "Hi" --want "Col 3"
# ^V toggles INSERT <-> OVERTYPE.
case_run "$SW" "starword ^V toggles overtype" "n,ctrl+v,hold:0.4" \
    --want "OVERTYPE"
# ^K pops the Block & Save menu; ^Q pops the Quick menu (WordStar prefixes).
case_run "$SW" "starword ^K block menu" "n,ctrl+k,hold:0.4" \
    --want "BLOCK & SAVE" --want "Begin"
case_run "$SW" "starword ^Q quick menu" "n,ctrl+q,hold:0.4" \
    --want "QUICK MOVE" --want "Find"
# Block copy: 'abc' -> mark whole line -> ^KC copies it at the end -> abcabc.
case_run "$SW" "starword block copy" "n,a,b,c,ctrl+q,s,ctrl+k,b,ctrl+q,d,ctrl+k,k,ctrl+k,c,hold:0.4" \
    --want "abcabc"
# Pull-down menu bar (WordStar 7 Alt+letter keybindings).
case_run "$SW" "starword menu bar renders" "n,hold:0.4" \
    --want "File" --want "Edit" --want "Utilities" --want "Help"
case_run "$SW" "starword Alt+E opens Edit dropdown" "n,alt+e,hold:0.4" \
    --want "Mark Block Begin" --want "Find and Replace"
case_run "$SW" "starword Alt+U,W = Word Count" "n,h,i,space,t,h,e,r,e,alt+u,w,hold:0.4" \
    --want "Words: 2"
# Hovering a bar title (mouse motion, no click) opens that menu.
case_run "$SW" "starword hover opens menu" "n,move:9.2,hold:0.4" \
    --want "Mark Block Begin" --want "Find and Replace"
# ^P character formatting: a bold run shows clean with tags hidden ("xHiy");
# ^OD reveals the print-control tags ("xBHiBy").
case_run "$SW" "starword ^P bold run (tags hidden)" "n,x,ctrl+p,b,H,i,ctrl+p,b,y,hold:0.4" \
    --want "xHiy"
case_run "$SW" "starword ^OD reveals tags" "n,x,ctrl+p,b,H,i,ctrl+p,b,y,ctrl+o,d,hold:0.4" \
    --want "xBHiBy"
# ^OC centers the current line.
case_run "$SW" "starword ^OC center line" "n,h,i,ctrl+o,c,hold:0.4" \
    --want "Line centered"

# --- combo_demo: ComboBox dropdown, click-to-cursor, anchoring --------------
# Un-chromed form designed at 80x24, so in the 100x40 test terminal anchored
# widgets sit 20 columns right / 16 rows down of their design position.
# Focus order: cbColor=0 (8 items), txtName=1 ("hello world"), taNotes=2,
# lstGrow=3, mb=4 (anchored top-right), sb=5, cbLow=6 (anchored bottom-left).
# The _Change handlers echo the pick on the status bar.
case_run "$COMBO" "combo_demo renders" "hold:0.3" \
    --want "[red          v]" --want "hello world" --want "[mid        v]" --want "ready"
# Committing a different item fires <Name>_Change (and the _SelectedText /
# _SelectedIndex accessors report it).
case_run "$COMBO" "combobox commit fires _Change" "enter,down,enter,hold:0.3" \
    --want "[green        v]" --want "color=green idx=1"
# 8 items in a 6-row popup: Down x6 pages on to the 7th item.
case_run "$COMBO" "combobox popup pages past 6 items" "enter,down,down,down,down,down,down,enter,hold:0.3" \
    --want "color=black idx=6"
# Esc after moving the highlight: no change, no _Change.
case_run "$COMBO" "combobox Esc fires no _Change" "enter,down,down,esc,hold:0.3" \
    --want "[red          v]" --not "color=" --not "magenta"
# A click outside the popup closes it without changing anything.
case_run "$COMBO" "combobox click outside cancels" "enter,down,lclick:50.30,hold:0.3" \
    --want "[red          v]" --not "color=" --not "magenta"
# Tab closes the popup (committing the highlight) and still moves focus on:
# the X typed next lands in the TextInput.
case_run "$COMBO" "combobox Tab closes and moves on" "enter,down,tab,X,hold:0.3" \
    --want "color=green idx=1" --want "hello worldX" --not "magenta"
# cbLow is bottom-anchored (design row 20 -> row 36): its popup tracks it,
# opens upward near the screen bottom, and a click on "high" selects it.
case_run "$COMBO" "anchored combobox popup follows the widget" "lclick:4.37,lclick:5.35,hold:0.3" \
    --want "[high       v]" --want "level=high"
# Anchored Menubar (design X=60 -> 80): its dropdown opens under the MOVED
# bar, so a click there hits "Reset" (which swaps cbColor's items).
case_run "$COMBO" "anchored menubar dropdown is clickable" "lclick:82.1,lclick:83.3,hold:0.3" \
    --want "reset" --want "[pink         v]"
# ...and the popup re-sizes to the items set at run time.
case_run "$COMBO" "combobox popup follows SetItems" "lclick:82.1,lclick:83.3,lclick:4.4,hold:0.3" \
    --want "teal" --not "green"
# 8 items in a 6-row popup: the bottom border carries the position and an
# arrow for the side that has more.
case_run "$COMBO" "combobox popup shows there is more below" "enter,hold:0.3" \
    --want " 1/8 " --want "▼" --not "▲"
case_run "$COMBO" "combobox popup shows there is more above" "enter,down,down,down,down,down,down,hold:0.3" \
    --want " 7/8 " --want "▲" --not "▼"
# pnlPin (design 2,12 34x7, anchored T,B,L) stretches 16 rows with the
# terminal. Its children are anchored against IT: btnLow (B,L; design row 17)
# follows the bottom border to row 33 and clicks there...
case_run "$COMBO" "Panel child follows its Panel's bottom edge" "lclick:6.34,hold:0.3" \
    --want "[ Low ]" --want "pin=low"
# ...not where it was designed...
case_run "$COMBO" "anchored Panel child left its design cells" "lclick:6.18,hold:0.3" \
    --not "pin="
# ...btnTop (T,L) stays put...
case_run "$COMBO" "top-anchored Panel child stays put" "lclick:6.14,hold:0.3" \
    --want "pin=top"
# ...and lstIn (T,B,L; 3 rows by design, 10 items) stretches to show them all.
case_run "$COMBO" "ListBox in a Panel stretches with it" "hold:0.3" \
    --want "in ten"
case_run "$COMBO" "stretched ListBox in a Panel clicks its lower rows" "lclick:20.23,hold:0.3" \
    --want "in=in ten"
# TextInput: click between "hello" and " world" (col 8), type X.
case_run "$COMBO" "textinput click mid-text inserts there" "lclick:8.6,X,hold:0.3" \
    --want "helloX world"
# Same when the text has scrolled: 11 more chars overflow the 19-cell field
# (it now shows "lo worldabcdefghijk"); a click on its 4th cell inserts before
# "world" and must not scroll the field.
case_run "$COMBO" "textinput click in scrolled text" "lclick:20.6,a,b,c,d,e,f,g,h,i,j,k,lclick:6.6,Z,hold:0.3" \
    --want "lo Zworldabcdefghij"
# TextArea: click after "gamma" on its 2nd line (past the 6-cell gutter).
case_run "$COMBO" "textarea click places row + column" "lclick:14.9,X,hold:0.3" \
    --want "gammaX delta" --want "alpha beta"

# --- events_demo: opt-in events, runtime helpers, live Panel children -------
# Un-chromed form, nothing anchored, so design (X, Y) = terminal (col-1, row-1).
# Every handler appends to a log shown on the status bar (bottom row), e.g.
# " load got:btnGo lost:btnGo got:txtName". Focus order: btnGo=0, lblInfo=1, txtName=2,
# pbLoad=3, lblCount=4, btnHide=5, btnGone=6, chkOpt=7, pnlBox=8 (children
# btnIn=9, txtIn=10, chkIn=11, cbIn=12, lblDeep=13), btnDis=14, btnAsk=15,
# dlgAsk=16 (a Dialog: never a Tab stop here), sbar=17, pnlKinds=18 (children
# 19..32, one of every other kind).
T8="tab,tab,tab,tab,tab,tab,tab,tab"
# Startup: Form_Load already reaches the helpers ("load" on the status bar);
# lblDeep sits below pnlBox's interior, so it is clipped away.
case_run "$EV" "events_demo renders" "hold:0.3" \
    --want "[ Go ]" --want "[ Inside ]" --want "count 0" --want " 20%" --want "load" --not "clipped-label"

# -- 1. events --
# The widget that starts with the focus gets its GotFocus once, after Form_Load.
case_run "$EV" "GotFocus fires for the start widget" "hold:0.3" \
    --want "load got:btnGo"
# Tab x2: btnGo loses focus, txtName gains it (lblInfo has no focus handlers).
case_run "$EV" "GotFocus / LostFocus fire on Tab" "tab,tab,hold:0.3" \
    --want "lost:btnGo" --want "got:txtName"
# ...and Shift+Tab-free: a mouse click moves focus through the same path.
case_run "$EV" "GotFocus / LostFocus fire on a click" "lclick:6.11,hold:0.3" \
    --want "lost:btnGo got:btnIn"
# A printable key on the focused Button: KeyDown (key name) then KeyPress (text).
case_run "$EV" "KeyDown + KeyPress fire for a typed key" "x,hold:0.3" \
    --want "down:x press:x"
# An arrow key types nothing: KeyDown only.
case_run "$EV" "KeyPress skips non-typing keys" "up,hold:0.3" \
    --want "down:up" --not "press:"
# Label Click (lblInfo at X=14 Y=1).
case_run "$EV" "Label Click fires" "lclick:16.2,hold:0.3" \
    --want "click:lblInfo"
# Second click on it within 500 ms.
case_run "$EV" "Label DblClick fires" "lclick:16.2,lclick:16.2,hold:0.3" \
    --want "dbl:lblInfo"
# Raw mouse in widget-local cells: terminal col 16 = x 15 = lblInfo cell 1.
case_run "$EV" "MouseDown / MouseUp carry local coords" "lclick:16.2,hold:0.3" \
    --want "md:left@1,0" --want "mu:left@1,0"
# Motion over pnlBox (X=2 Y=9): col 10 row 16 = local 7,6.
case_run "$EV" "MouseMove fires with local coords" "move:10.16,hold:0.3" \
    --want "mv:7,6"
# TextInput Change fires per keystroke with the new text.
case_run "$EV" "TextInput Change fires as you type" "tab,tab,a,b,hold:0.3" \
    --want "chg:a chg:ab"
# Checkbox Click runs after the toggle, so _Checked() reads the new state.
case_run "$EV" "Checkbox Click sees the new state" "lclick:28.8,hold:0.3" \
    --want "[x] option" --want "chk=true"
# Dialog: GotFocus when shown (btnAsk at X=60), LostFocus when dismissed.
case_run "$EV" "Dialog GotFocus / LostFocus fire" "lclick:62.2,esc,hold:0.3" \
    --want "got:dlgAsk" --want "lost:dlgAsk"

# -- 2. runtime helpers --
# btnGo's Click: pbLoad_SetValue(+20) twice (20% -> 60%), lblCount_SetText
# (which fires the Label's Change).
case_run "$EV" "Button Click drives ProgressBar + Label" "enter,enter,hold:0.3" \
    --want "count 2" --want " 60%" --want "chg:lblCount"
# btnHide (idx 5) calls btnGone_SetVisible(FALSE): gone from the screen...
case_run "$EV" "SetVisible(FALSE) hides the widget" "$T5,enter,hold:0.3" \
    --want "[ Hide ]" --not "[ Gone ]"
# ...from the Tab order (Tab from btnHide lands on chkOpt, Space toggles it)...
case_run "$EV" "hidden widget is skipped by Tab" "$T5,enter,tab,space,hold:0.3" \
    --want "[x] option"
# ...and from the mouse (its old cells no longer click).
case_run "$EV" "hidden widget is not clickable" "$T5,enter,lclick:16.8,hold:0.3" \
    --not "click:btnGone"
# A second Enter shows it again, and it clicks.
case_run "$EV" "SetVisible(TRUE) brings it back" "$T5,enter,enter,lclick:16.8,hold:0.3" \
    --want "[ Gone ]" --want "click:btnGone"
# btnDis (X=46) calls txtName_SetEnabled(FALSE): a click on the field and a
# typed key change nothing.
case_run "$EV" "SetEnabled(FALSE) blocks input" "tab,tab,a,b,lclick:48.2,lclick:10.4,c,hold:0.3" \
    --want "chg:ab" --not "chg:abc"
# Enabled again: the same click + key reach it.
case_run "$EV" "SetEnabled(TRUE) restores input" "tab,tab,a,b,lclick:48.2,lclick:48.2,lclick:10.4,c,hold:0.3" \
    --want "chg:abc"
# btnAll (in pnlKinds, X=52 Y=29) sets every kind through its helper and
# reads them back: TextArea, ScrollPanel, TabStrip, Tree, RadioButton,
# PropGrid, ScrollBar, ProgressBar, ListBox, Button caption, Checkbox.
case_run "$EV" "helpers drive every kind" "lclick:54.30,hold:0.4" \
    --want "TA-SET" --want "SP-SET" --want "(o) beta" --want "[Three]" --want "[ Went ]" \
    --want "[x] inner" --want "100%" --want "all:2,leaf,false,PG-SET,9,row three,Went"
# ...and ends with txtIn_SetFocus(): the next key types into that field.
case_run "$EV" "SetFocus moves keyboard focus" "lclick:54.30,q,hold:0.4" \
    --want "in:q"

# -- 3. widgets inside a Panel are live --
# btnIn (X=4 Y=10, child of pnlBox) by mouse...
case_run "$EV" "Button in a Panel is clickable" "lclick:6.11,hold:0.3" \
    --want "click:btnIn"
# ...and by keyboard: Tab x9 reaches it, Enter fires it.
case_run "$EV" "Button in a Panel is reachable by Tab" "$T9,enter,hold:0.3" \
    --want "got:btnIn click:btnIn"
# txtIn (idx 10, X=4 Y=12) takes typing, focused by Tab or by a click.
case_run "$EV" "TextInput in a Panel accepts typing" "$T10,h,i,hold:0.3" \
    --want "in:h in:hi"
case_run "$EV" "TextInput in a Panel focuses on click" "lclick:6.13,y,o,hold:0.3" \
    --want "in:yo"
# Scrolling pnlBox (idx 8) by 3: btnIn leaves through the top border, lblDeep
# comes in at the bottom — drawing is clipped to the interior both ways.
case_run "$EV" "Panel scroll clips its children" "$T8,down,down,down,hold:0.3" \
    --want "clipped-label" --not "[ Inside ]"
# Hit-testing follows: btnIn's old cells are dead...
case_run "$EV" "scrolled-out child is not clickable" "$T8,down,down,down,lclick:6.11,hold:0.3" \
    --not "click:btnIn"
# ...while cbIn (now 3 rows up, at row 12) opens its popup and picks "two".
case_run "$EV" "ComboBox in a scrolled Panel works" "$T8,down,down,down,lclick:6.12,lclick:6.15,hold:0.3" \
    --want "[two          v]" --want "cb:two"
# Tab x13 lands on lblDeep, which sits below the interior: the Panel scrolls
# to bring the focused child into view.
case_run "$EV" "Tab to a scrolled-out Panel child reveals it" "$T13,hold:0.3" \
    --want "clipped-label" --not "[ Inside ]"
# ...and Shift+Tab back up to btnIn (idx 9) scrolls the other way.
case_run "$EV" "Shift+Tab back scrolls the Panel up again" "$T13,shift+tab,shift+tab,shift+tab,shift+tab,hold:0.3" \
    --want "[ Inside ]" --not "clipped-label"
# The wheel over the Panel (here over its empty interior) scrolls it.
case_run "$EV" "wheel scrolls a Panel" "wheeldown:40.12,wheeldown:40.12,wheeldown:40.12,hold:0.3" \
    --want "clipped-label" --not "[ Inside ]"
case_run "$EV" "wheel up scrolls it back" "wheeldown:40.12,wheeldown:40.12,wheeldown:40.12,wheelup:40.12,wheelup:40.12,wheelup:40.12,hold:0.3" \
    --want "[ Inside ]" --not "clipped-label"
# Wheel-scrolled by 2: cbIn's face is now on row 12 and its popup opens right
# under it, so "two" (two rows below the popup's top border) is at row 15.
case_run "$EV" "ComboBox popup follows a wheel-scrolled Panel" "wheeldown:40.12,wheeldown:40.12,lclick:8.13,lclick:8.16,hold:0.3" \
    --want "[two          v]" --want "cb:two"
# PropGrid (pg, in pnlKinds at X=74 Y=15: header on row 15, "name" 16, "size"
# 17): a click selects the row and fires _Change...
case_run "$EV" "PropGrid click selects a row + fires Change" "lclick:80.18,hold:0.3" \
    --want "pg:size=10"
# ...Enter edits its value in place; committing fires _Change with the new one.
case_run "$EV" "PropGrid edit commits + fires Change" "lclick:80.18,enter,5,enter,hold:0.3" \
    --want "pg:size=105" --want "105"
case_run "$EV" "PropGrid Esc cancels without a Change" "lclick:80.18,enter,5,esc,hold:0.3" \
    --want "pg:size=10" --not "pg:size=105" --not "105"
# btnTree (X=66 Y=29) calls tree_SetItems: the Tree shows the new nodes.
case_run "$EV" "Tree SetItems replaces the nodes" "lclick:68.30,hold:0.3" \
    --want "▾ fresh" --want "▾ twig a" --want "• bud" --want "refill:fresh" --not "kid a"
# Five nodes in a 4-row Tree: moving the cursor to the last one scrolls the
# first out (click the leaf "twig b" on row 13, then Down).
case_run "$EV" "Tree scrolls to keep the cursor in view" "lclick:68.30,lclick:58.14,down,hold:0.3" \
    --want "tree:twig b tree:last" --want "• last" --not "▾ fresh"
# The other kinds as children of pnlKinds (X=50 Y=3): RadioButton, TabStrip,
# TextArea, Menubar (its dropdown hangs off the bar inside the Panel), Canvas.
case_run "$EV" "RadioButton in a Panel selects" "lclick:68.5,hold:0.3" \
    --want "(o) beta" --want "radio:beta"
case_run "$EV" "TabStrip in a Panel switches tab" "lclick:60.7,hold:0.3" \
    --want "[Two]" --want "tab:1"
case_run "$EV" "TextArea in a Panel edits + fires Change" "lclick:95.11,Z,hold:0.3" \
    --want "area textZ" --want "ta:area textZ"
case_run "$EV" "Menubar in a Panel opens and selects" "lclick:55.27,lclick:56.30,hold:0.3" \
    --want "menu:second"
case_run "$EV" "Canvas in a Panel gets local clicks" "lclick:76.27,hold:0.3" \
    --want "CANVAS-IN" --want "cv:1,0"

# --- colors_demo: designed FgColor / BgColor reach the screen ---------------
# lblTitle is FgColor 226 (ffff00); lblInherit sets nothing and takes the
# form's FgColor 250 (bcbcbc); btnGo is 15 (bright white) on 27 (005fff).
case_run "$COL" "widget and form colours are drawn" "hold:0.3" \
    --fg "Per-widget colors=ffff00" --fg "Inherits form fg=bcbcbc" \
    --fg "[ Go ]=brightwhite" --bg "[ Go ]=005fff"
# The focus highlight (reverse video) keeps the widget's colours: Tab x2
# puts the focus on btnGo, still 15 on 27.
case_run "$COL" "focused widget keeps its colours" "tab,tab,hold:0.3" \
    --fg "[ Go ]=brightwhite" --bg "[ Go ]=005fff"

# --- tabs_demo: TabStrip pages ---------------------------------------------
# tabs (X=2 Y=2, 44x9, unframed): tab row on terminal row 3, page from row 5.
# Focus order: lblTitle 0, tabs 1, [General] lblName 2, txtName 3, btnHello 4,
# [Advanced] chkFast 5, btnApply 6, pnlAdv 7 (+ btnInner 8), [About] lblAbout
# 9, btnNext 10, tabs2 11 (framed, X=50 Y=2), btnOne 12, btnTwo 13.
case_run "$TABS" "only the selected page's widgets are drawn" "hold:0.3" \
    --want "[General]" --want "[ Hello ]" --want "Name:" \
    --not "[ Apply ]" --not "Fast mode" --not "[ Inner ]" --not "host live widgets"
# Keyboard: Right on the focused TabStrip turns the page and fires _Change.
case_run "$TABS" "Right switches the page and fires Change" "tab,right,hold:0.3" \
    --want "[Advanced]" --want "[ Apply ]" --want "[ ] Fast mode" --want "[ Inner ]" \
    --want "tabs changed to 1" --not "[ Hello ]" --not "Name:"
# ...and the new page's widgets are the next Tab stops: Tab lands on chkFast
# (Space toggles it), Tab again on btnApply (Enter presses it).
case_run "$TABS" "page-2 widgets are reachable by Tab" "tab,right,tab,space,hold:0.3" \
    --want "[x] Fast mode" --want "fast on"
case_run "$TABS" "page-2 Button fires from the keyboard" "tab,right,tab,tab,enter,hold:0.3" \
    --want "applied"
# Mouse: click the "Advanced" tab (cols 13-22 of row 3), then btnApply (X=4
# Y=7 -> col 6, row 8).
case_run "$TABS" "a click on a tab switches the page" "lclick:15.3,hold:0.3" \
    --want "[Advanced]" --want "[ Apply ]" --want "tabs changed to 1" --not "[ Hello ]"
case_run "$TABS" "page-2 Button fires on a click" "lclick:15.3,lclick:6.8,hold:0.3" \
    --want "applied"
# Switching back hides page 2 again and shows page 1.
case_run "$TABS" "switching back hides the page" "lclick:15.3,lclick:5.3,hold:0.3" \
    --want "[General]" --want "[ Hello ]" --want "tabs changed to 0" \
    --not "[ Apply ]" --not "Fast mode" --not "[ Inner ]"
# A hidden page takes no clicks: btnInner (X=26 Y=6 -> col 28, row 7) is on
# the Advanced page, so on General the click does nothing...
case_run "$TABS" "a hidden page's widget is not clickable" "lclick:28.7,hold:0.3" \
    --want "ready" --not "inner clicked"
# ...and on Advanced it reaches the Button inside the Panel on that page.
case_run "$TABS" "a Panel on a page hosts live children" "lclick:15.3,lclick:28.7,hold:0.3" \
    --want "inner clicked"
# Hidden pages are skipped by Tab: from the start, five Tabs pass lblTitle,
# tabs, lblName, txtName, btnHello and land on btnNext (Enter presses it; its
# handler calls tabs_SetSelected).
case_run "$TABS" "Tab skips the hidden pages" "tab,tab,tab,tab,tab,enter,hold:0.3" \
    --want "next: tab 1" --want "[Advanced]" --want "[ Apply ]"
# A page-1 TextInput takes typing; btnHello reads it back.
case_run "$TABS" "TextInput on a page accepts typing" "tab,tab,tab,h,i,tab,enter,hold:0.3" \
    --want "hello hi"
# Enter in txtName calls tabs_SetSelected(1): the field (focused) is now on a
# hidden page, so the focus moves to chkFast and Space toggles that.
case_run "$TABS" "SetSelected moves the focus off a hidden page" "tab,tab,tab,h,i,enter,space,hold:0.3" \
    --want "[x] Fast mode" --want "fast on" --not "[ Hello ]"
# Framed TabStrip (tabs2): the tab row is inside the border, on row 4.
case_run "$TABS" "framed TabStrip switches page on a click" "lclick:59.4,hold:0.3" \
    --want "[Two]" --want "[ Second ]" --want "tabs2 changed" --not "[ First ]"
case_run "$TABS" "framed TabStrip page Button fires" "lclick:59.4,lclick:55.7,hold:0.3" \
    --want "second clicked"

# --- pages_demo: pages that scroll and stretch; containers in containers ----
# Designed at 80x24 and run at 100x40: what is anchored to the right edge is
# 20 cells further right, to the bottom edge 16 rows lower.
# tabs (X=2 Y=2 W=40 H=10, anchored to all four edges) is 60 x 26 here.
RULE60="────────────────────────────────────────────────────────────"
case_run "$PAGES" "a TabStrip anchored to both edges stretches" "hold:0.3" \
    --want "[Short]│ Long │ Pinned" --want "  $RULE60  " --want "[ Alpha ]"
# The Pinned page (its tab is at col 20): btnCorner is anchored bottom-right
# and designed at X=30 Y=10, so it is drawn - and clicked - at X=50 Y=26.
PINNED="lclick:20.3"
case_run "$PAGES" "a page widget follows the page's bottom-right corner" "$PINNED,lclick:52.27,hold:0.3" \
    --want "btnCorner clicked"
case_run "$PAGES" "the widget left its design cells" "$PINNED,lclick:32.11,hold:0.3" \
    --not "btnCorner clicked"
case_run "$PAGES" "a top-left page widget stays put" "$PINNED,lclick:6.6,hold:0.3" \
    --want "btnStay clicked"
# lstFill (H=3 as designed) stretches with the page: 17 rows of items.
case_run "$PAGES" "a ListBox on a page stretches with the TabStrip" "$PINNED,hold:0.3" \
    --want "row 12" --want "row 17"
# The Long page: btnL3 is designed 31 rows down a page area of 24 rows.
LONG="lclick:12.3"
PW7="wheeldown:10.10,wheeldown:10.10,wheeldown:10.10,wheeldown:10.10,wheeldown:10.10,wheeldown:10.10,wheeldown:10.10"
# A page with more content than rows has a scrollbar in its last column (four
# cells left of pnlOuter's border here): ▲, a thumb as long as the share
# showing (17 of 22 track cells), ▼. The rows name where the page is: at the
# top btnL1 is on the thumb's first row, one row down it is on the ▲'s.
# pnlScroll always has more below and shows its own bar against its border.
PGAP="$(printf ' %.0s' $(seq 1 51))"
case_run "$PAGES" "a page cuts off what is below it" "$LONG,hold:0.3" \
    --want "[ L1 ]${PGAP}█    │" --want "[ L2 ]${PGAP}█    │" --not "[ L3 ]" --want "▲    │" --want "░    │" --want "▼    │"
case_run "$PAGES" "a page scrolled part-way moves under its scrollbar" "$LONG,wheeldown:10.10,hold:0.3,repaint" \
    --want "[ L1 ]${PGAP}▲    │" --want "▼    │"
case_run "$PAGES" "a page that fits has no scrollbar; a Panel with more below does" "hold:0.3" \
    --not "▲    │" --not "█    │" --not "▼    │" --want "▲│" --want "█│" --want "░│" --want "▼│"
case_run "$PAGES" "the wheel scrolls a page" "$LONG,$PW7,hold:0.3,repaint" \
    --want "[ L3 ]" --want "[ L2 ]" --not "[ L1 ]"
# Scrolling stops at the last row of content (7 rows; two more change nothing),
# and a click lands on the widget where it now is (X=4, Y=34-7).
case_run "$PAGES" "a scrolled page widget is clicked where it is drawn" "$LONG,$PW7,wheeldown:10.10,wheeldown:10.10,lclick:6.28,hold:0.3" \
    --want "btnL3 clicked"
case_run "$PAGES" "the wheel scrolls a page back" "$LONG,$PW7,wheelup:10.10,wheelup:10.10,wheelup:10.10,wheelup:10.10,wheelup:10.10,wheelup:10.10,wheelup:10.10,hold:0.3,repaint" \
    --want "[ L1 ]" --not "[ L3 ]"
# Keyboard, on the focused TabStrip (Tab reaches it; Right turns to Long).
case_run "$PAGES" "End / Home scroll the focused TabStrip's page" "tab,right,end,hold:0.3,repaint" \
    --want "[ L3 ]${PGAP}▼    │" --not "[ L1 ]" --want "[ L2 ]${PGAP}█    │" --want "░    │"
case_run "$PAGES" "Home scrolls it back" "tab,right,end,home,hold:0.3,repaint" \
    --want "[ L1 ]" --not "[ L3 ]"
case_run "$PAGES" "Down scrolls a line" "tab,right,down,down,hold:0.3,repaint" \
    --not "[ L1 ]" --want "[ L2 ]"
# Tab to a widget below the page area scrolls the page to show it.
case_run "$PAGES" "Tab scrolls a page widget into view" "tab,right,tab,tab,tab,enter,hold:0.3,repaint" \
    --want "[ L3 ]" --want "btnL3 clicked"
# Turning the page puts the new one at its top.
case_run "$PAGES" "a page turned to starts at its top" "tab,right,end,left,right,hold:0.3,repaint" \
    --want "tabs page 1" --want "[ L1 ]" --not "[ L3 ]"
# Nested Panels: pnlOuter (stretched in height) holds pnlInner (stretches
# with it). btnInLow (X=50 Y=8, bottom-anchored in pnlInner) is at X=70 Y=24;
# btnOutLow (X=48 Y=12, bottom-anchored in pnlOuter) at X=68 Y=28.
case_run "$PAGES" "nested Panels stretch together" "hold:0.3" \
    --want "│ │ [ InTop ]              │   │" --want "│ │ [ InLow ]              │   │" --want "│ [ OutLow ]                   │"
case_run "$PAGES" "a child follows its inner Panel's bottom edge" "lclick:72.25,hold:0.3" \
    --want "btnInLow clicked"
case_run "$PAGES" "a child follows its outer Panel's bottom edge" "lclick:70.29,hold:0.3" \
    --want "btnOutLow clicked"
case_run "$PAGES" "a top-anchored child of the inner Panel stays put" "lclick:72.6,hold:0.3" \
    --want "btnInTop clicked"
case_run "$PAGES" "the anchored children left their design cells" "lclick:72.9,lclick:70.13,hold:0.3" \
    --want "ready" --not "clicked"
# A paged TabStrip inside a scrolling Panel: pnlScroll (interior rows 30-35
# here) holds tabsIn, whose box reaches three rows below it.
case_run "$PAGES" "a TabStrip in a Panel shows its page" "lclick:8.36,hold:0.3" \
    --want "[P1]│ P2" --want "btnP1 clicked"
case_run "$PAGES" "its tabs turn the page; the Panel cuts the rest off" "lclick:11.33,hold:0.3" \
    --want "tabsIn page 1" --not "[ PageOne ]" --not "[ PageTwo ]"
# The wheel over the Panel (right of the TabStrip) scrolls the TabStrip up into view.
case_run "$PAGES" "the Panel scrolls its TabStrip; the page widget is clickable" "lclick:11.33,wheeldown:38.31,wheeldown:38.31,lclick:8.36,hold:0.3,repaint" \
    --want "[ PageTwo ]" --want "btnP2 clicked" --not "inside a scrolling Panel"
# The wheel over the TabStrip scrolls its own page (btnDeep is below it).
case_run "$PAGES" "the wheel over the inner TabStrip scrolls its page" "lclick:11.33,wheeldown:38.31,wheeldown:38.31,wheeldown:38.31,wheeldown:8.34,wheeldown:8.34,wheeldown:8.34,hold:0.3,repaint" \
    --want "[ Deep ]" --want "[ PageTwo ]"
# Tab from tabsIn: btnP2, then btnDeep - below the page AND below the Panel;
# both scroll to show it.
case_run "$PAGES" "Tab scrolls the page and the Panel around it" "lclick:11.33,tab,tab,enter,hold:0.3,repaint" \
    --want "[ Deep ]" --want "btnDeep clicked" --not "inside a scrolling Panel"

# --- filedlg_demo: the Dialog widget's file kind ---------------------------
# The picker browses real files, so these cases run in a scratch directory:
#   alpha.txt  beta.md  sub/data.bin  sub/inner.txt  sub/notes.md
# (the picker lists directories first, then files, by name).
FX="$WORK/fx"
mkdir -p "$FX/sub"
echo a > "$FX/alpha.txt"; echo b > "$FX/beta.md"
echo d > "$FX/sub/data.bin"; echo i > "$FX/sub/inner.txt"; echo n > "$FX/sub/notes.md"
# case_in <dir> <bin> <label> <keys> <assert...> — case_run with <dir> as the
# program's working directory.
case_in() {
    cases=$((cases + 1))
    local dir="$1"; shift
    local bin="$1"; shift
    local label="$1"; shift
    local keys="$1"; shift
    echo "== $label =="
    if ( cd "$dir" && python3 "$DRIVE" "$bin" "$keys" "$@" ); then :; else fail=1; fi
}
# Focus order: lblInfo 0, btnOpen 1, btnSave 2, btnText 3. Each Button shows
# its dialog (OnClick Dialog). The handlers report the path relative to the
# working directory.
case_in "$FX" "$FDLG" "Open dialog lists the start directory" "tab,enter,hold:0.5" \
    --want "Open File" --want "> sub" --want "alpha.txt" --want "beta.md" \
    --want "[ Open ]" --want "[ Cancel ]" --not "Name:"
# Enter on a directory goes into it; Enter on a file chooses it.
case_in "$FX" "$FDLG" "Enter opens a directory" "tab,enter,enter,hold:0.5" \
    --want "/fx/sub" --want "> data.bin" --want "inner.txt" --not "alpha.txt"
case_in "$FX" "$FDLG" "choosing a file in a directory reports its path" "tab,enter,enter,down,enter,hold:0.5" \
    --want "open: sub/inner.txt" --not "Open File"
# Left goes back up to the parent directory.
case_in "$FX" "$FDLG" "Left goes up a directory" "tab,enter,enter,left,down,enter,hold:0.5" \
    --want "open: alpha.txt"
# Esc cancels: an empty path, an empty button.
case_in "$FX" "$FDLG" "Esc reports cancel" "tab,enter,esc,hold:0.5" \
    --want "open: cancelled (button=\"\")" --not "Open File"
# Tab reaches the buttons: Open (first) acts on the highlighted file, Cancel
# reports its own caption.
case_in "$FX" "$FDLG" "the Open button chooses the highlighted file" "tab,enter,down,tab,enter,hold:0.5" \
    --want "open: alpha.txt"
case_in "$FX" "$FDLG" "the Cancel button reports cancel" "tab,enter,tab,tab,enter,hold:0.5" \
    --want "open: cancelled (button=\"Cancel\")"
# Mouse (the dialog is centred: its top border is on row 12, the list on rows
# 16-25, the buttons on row 27). A click highlights a row, a second one on
# it chooses the file / opens the directory.
case_in "$FX" "$FDLG" "a click highlights a row" "lclick:5.3,lclick:27.17,hold:0.5" \
    --want "> alpha.txt" --want "Open File"
case_in "$FX" "$FDLG" "a second click chooses the file" "lclick:5.3,lclick:27.17,lclick:27.17,hold:0.5" \
    --want "open: alpha.txt" --not "Open File"
case_in "$FX" "$FDLG" "clicks walk into a directory and choose" "lclick:5.3,lclick:27.16,lclick:27.17,lclick:27.17,hold:0.5" \
    --want "open: sub/inner.txt"
case_in "$FX" "$FDLG" "a click on Open chooses the highlighted file" "lclick:5.3,lclick:27.17,lclick:61.27,hold:0.5" \
    --want "open: alpha.txt"
case_in "$FX" "$FDLG" "a click on Cancel reports cancel" "lclick:5.3,lclick:72.27,hold:0.5" \
    --want "open: cancelled (button=\"Cancel\")"
case_in "$FX" "$FDLG" "the close glyph reports cancel" "lclick:5.3,lclick:79.12,hold:0.5" \
    --want "open: cancelled (button=\"\")"
case_in "$FX" "$FDLG" "the wheel moves the highlight" "lclick:5.3,wheeldown:30.18,wheeldown:30.18,lclick:61.27,hold:0.5" \
    --want "open: beta.md"
# Save mode (btnSave): a name field under the list, focused first. A typed
# name is reported in the directory being shown; dlgSave's filter is .txt,
# so a name without an extension gets it.
case_in "$FX" "$FDLG" "Save dialog has a name field" "tab,tab,enter,hold:0.5" \
    --want "Save File As" --want "Name:" --want "[ Save ]" --want "> sub"
case_in "$FX" "$FDLG" "Save with a typed name reports the new path" "tab,tab,enter,n,e,w,enter,hold:0.5" \
    --want "save: new.txt" --not "Save File As"
# Shift+Tab to the list, Enter into sub, Tab back to the field, type a name
# with its own extension.
case_in "$FX" "$FDLG" "Save into a directory browsed to" "tab,tab,enter,shift+tab,enter,tab,n,e,w,.,m,d,enter,hold:0.5" \
    --want "save: sub/new.md"
# Choosing an existing file in a Save dialog puts its name in the field
# (rows 15-24 there; the name field is on row 26, the buttons on row 28).
case_in "$FX" "$FDLG" "Save: a chosen file fills the name field" "lclick:18.3,lclick:27.16,lclick:27.16,hold:0.5" \
    --want "Name: alpha.txt" --want "Save File As"
case_in "$FX" "$FDLG" "Save: the Save button reports the name" "lclick:18.3,lclick:27.16,lclick:27.16,x,lclick:61.28,hold:0.5" \
    --want "save: alpha.txtx"
case_in "$FX" "$FDLG" "Save with no name stays open" "tab,tab,enter,enter,hold:0.5" \
    --want "Save File As" --want "(nothing chosen yet)"
case_in "$FX" "$FDLG" "Save: Esc reports cancel" "tab,tab,enter,n,esc,hold:0.5" \
    --want "save: cancelled (button=\"\")"
# Filter + start directory (btnText: .txt and .md, starting in ./sub): a file
# of another type is listed but cannot be chosen.
case_in "$FX" "$FDLG" "start directory is honoured" "tab,tab,tab,enter,hold:0.5" \
    --want "Open Text File" --want "/fx/sub" --want "> data.bin" --want "inner.txt"
case_in "$FX" "$FDLG" "a filtered-out file cannot be chosen" "tab,tab,tab,enter,enter,hold:0.5" \
    --want "Open Text File" --want "(nothing chosen yet)"
case_in "$FX" "$FDLG" "an allowed file can" "tab,tab,tab,enter,down,enter,hold:0.5" \
    --want "text: sub/inner.txt"
# Hidden files and the hint line. A hidden file joins the fixture (a picker
# lists directories first, then files by name: sub, .secret, alpha.txt, ...).
echo s > "$FX/.secret"
case_in "$FX" "$FDLG" "hidden files are not listed; the hint line names the key" "tab,enter,hold:0.5" \
    --want "Alt+H hidden files: off" --want "alpha.txt" --not ".secret" --not "Ctrl+N"
case_in "$FX" "$FDLG" "Alt+H lists the hidden files" "tab,enter,alt+h,hold:0.5" \
    --want ".secret" --want "Alt+H hidden files: on" --want "> sub"
case_in "$FX" "$FDLG" "Alt+H again hides them" "tab,enter,alt+h,alt+h,hold:0.5" \
    --want "Alt+H hidden files: off" --want "alpha.txt" --not ".secret"
case_in "$FX" "$FDLG" "a hidden file can be chosen" "tab,enter,alt+h,down,enter,hold:0.5" \
    --want "open: .secret"
# Hiding the files while the highlight is on one puts it back on the first
# row (Enter there opens sub), instead of leaving it past the list's end.
case_in "$FX" "$FDLG" "hiding the highlighted file moves the highlight" "tab,enter,alt+h,down,alt+h,enter,hold:0.5" \
    --want "/fx/sub" --want "> data.bin" --want "Open File"
# The Hidden property (dlgAll, behind btnAll at X=49 Y=2): listed at once.
case_in "$FX" "$FDLG" "the Hidden property lists them from the start" "lclick:52.3,hold:0.5" \
    --want "Open Any File" --want ".secret" --want "Alt+H hidden files: on"
case_in "$FX" "$FDLG" "...and Alt+H turns them off there" "lclick:52.3,alt+h,hold:0.5" \
    --want "Open Any File" --want "Alt+H hidden files: off" --not ".secret"
# Every row has its entry's size and date, in two columns right of the names:
# a name column of 25 characters, the size right-aligned in 9, then the date.
# Two more files join the fixture for it — one of 2048 bytes, and one whose
# name is longer than the column (it sorts last).
head -c 2048 /dev/zero > "$FX/gamma.bin"
LONGNAME="zz_a_name_much_longer_than_its_column.txt"
echo z > "$FX/$LONGNAME"
# fd_row <entry> <size> — a row's text after its mark, as the dialog draws it.
fd_row() { printf '%-25s  %9s  %s' "$(basename "$1")" "$2" "$(date -r "$FX/$1" '+%Y-%m-%d %H:%M')"; }
case_in "$FX" "$FDLG" "every row shows its size and date, in columns" "tab,enter,hold:0.5" \
    --want "> $(fd_row sub folder)" --want "  $(fd_row alpha.txt '2 B')" \
    --want "  $(fd_row beta.md '2 B')" --want "  $(fd_row gamma.bin '2.0 KB')"
case_in "$FX" "$FDLG" "the columns follow the highlight" "tab,enter,down,hold:0.5" \
    --want "> $(fd_row alpha.txt '2 B')" --want "  $(fd_row sub folder)"
case_in "$FX" "$FDLG" "a directory browsed to has them too" "tab,enter,enter,hold:0.5" \
    --want "> $(fd_row sub/data.bin '2 B')" --want "  $(fd_row sub/inner.txt '2 B')" --want "/fx/sub"
case_in "$FX" "$FDLG" "a Save dialog has them too" "tab,tab,enter,hold:0.5" \
    --want "> $(fd_row sub folder)" --want "  $(fd_row gamma.bin '2.0 KB')" --want "Name:"
# A name longer than its column is cut by characters and ends in "…"; the row
# under the list gives the whole name while that row is highlighted (the
# list: sub, alpha.txt, beta.md, gamma.bin, zz_...).
case_in "$FX" "$FDLG" "a long name is cut to its column" "tab,enter,hold:0.5" \
    --want "  zz_a_name_much_longer_th…        2 B  $(date -r "$FX/$LONGNAME" '+%Y-%m-%d %H:%M')" --not "$LONGNAME"
case_in "$FX" "$FDLG" "the row under the list gives a cut name whole" "tab,enter,down,down,down,down,hold:0.5" \
    --want "> zz_a_name_much_longer_th…        2 B" --want "    $LONGNAME"
case_in "$FX" "$FDLG" "...and is empty for a name that fits" "tab,enter,down,down,down,hold:0.5" \
    --want "> $(fd_row gamma.bin '2.0 KB')" --not "$LONGNAME"
case_in "$FX" "$FDLG" "the cut name can still be chosen" "tab,enter,down,down,down,down,enter,hold:0.5" \
    --want "open: $LONGNAME"
# Colours (the dialog is #e0def4 on #1a1b2e). The highlighted row is on the
# selection colour from its mark to its date; the other rows' size and date
# are dim, as are the hint line and the row under the list; the picker's own
# style colours the highlighted name (its pink, 212) and the directory row
# is in the accent colour.
FXDATE="$(date -r "$FX/sub" '+%Y-%m-%d %H:%M')"
case_in "$FX" "$FDLG" "colours: the highlighted row" "tab,enter,hold:0.5" \
    --bg "> sub=2d4f67" --fg "sub  =ff87d7" --bg "sub  =2d4f67" \
    --fg "folder=e0def4" --bg "folder=2d4f67" --bg "$FXDATE=2d4f67" --fg "$FXDATE=e0def4"
case_in "$FX" "$FDLG" "colours: the other rows' columns are dim" "tab,enter,hold:0.5" \
    --fg "2 B=8a8ca8" --bg "2 B=1a1b2e" --fg "2.0 KB=8a8ca8" --bg "2.0 KB=1a1b2e" \
    --bg "alpha.txt=1a1b2e" --bg "gamma.bin=1a1b2e"
case_in "$FX" "$FDLG" "colours: the selection moves with the highlight" "tab,enter,down,hold:0.5" \
    --bg "> alpha.txt=2d4f67" --fg "2 B=e0def4" --bg "2 B=2d4f67" \
    --fg "folder=8a8ca8" --bg "folder=1a1b2e" --bg "beta.md=1a1b2e"
case_in "$FX" "$FDLG" "colours: the hint line and the directory row" "tab,enter,hold:0.5" \
    --fg "Alt+H hidden files: off=8a8ca8" --bg "Alt+H hidden files: off=1a1b2e" \
    --fg "/fx=7dcfff" --bg "/fx=1a1b2e" --fg "Open File=7dcfff"
case_in "$FX" "$FDLG" "colours: the row under the list" "tab,enter,down,down,down,down,hold:0.5" \
    --fg "$LONGNAME=8a8ca8" --bg "$LONGNAME=1a1b2e"
case_in "$FX" "$FDLG" "colours: a Save dialog's name field and hint" "tab,tab,enter,hold:0.5" \
    --bg "Name:=11121f" --fg "Name:=e0def4" --fg "Alt+H hidden files: off · Ctrl+N=8a8ca8" \
    --bg "> sub=2d4f67" --fg "2.0 KB=8a8ca8"
case_in "$FX" "$FDLG" "colours: the focused button" "tab,enter,tab,hold:0.5" \
    --bg "[ Open ]=2d4f67" --bg "[ Cancel ]=1a1b2e" --fg "[ Open ]=e0def4"
# New folder (Save mode, Ctrl+N). These cases make directories, so they have
# a scratch tree of their own: ro/ (read-only)  sub/  alpha.txt
FN="$WORK/fn"
mkdir -p "$FN/sub" "$FN/ro"
echo a > "$FN/alpha.txt"
chmod 555 "$FN/ro"
# fs_check <label> <test...> — a case that looks at the disk.
fs_check() {
    cases=$((cases + 1))
    local label="$1"; shift
    echo "== $label =="
    if "$@"; then echo "  [ok  ] $*"; else echo "  [FAIL] $*"; ls -la "$FN" | sed 's/^/    /'; fail=1; fi
}
case_in "$FN" "$FDLG" "a Save dialog's hint line offers a new folder" "tab,tab,enter,hold:0.5" \
    --want "Alt+H hidden files: off · Ctrl+N new folder" --want "Name:"
case_in "$FN" "$FDLG" "Ctrl+N asks for the folder's name" "tab,tab,enter,ctrl+n,m,a,hold:0.5" \
    --want "New folder: ma" --want "Enter create · Esc back" --want "Save File As" --not "Name:"
# Esc leaves the prompt, not the dialog; nothing is made.
case_in "$FN" "$FDLG" "Esc cancels the prompt, not the dialog" "tab,tab,enter,ctrl+n,m,a,esc,hold:0.5" \
    --want "Save File As" --want "Name:" --want "Ctrl+N new folder" --want "(nothing chosen yet)" --not "New folder:"
fs_check "a cancelled prompt makes nothing" test ! -e "$FN/ma"
# Enter makes it in the directory being shown and goes into it; the name
# field has the keyboard again, so a name typed next is saved in there.
case_in "$FN" "$FDLG" "Enter makes the folder and goes into it" "tab,tab,enter,ctrl+n,m,a,d,e,enter,hold:0.5" \
    --want "/fn/made" --want "Name:" --want "Save File As" --not "alpha.txt" --not "New folder:"
fs_check "the folder is on disk" test -d "$FN/made"
case_in "$FN" "$FDLG" "a file is saved into the new folder" "tab,tab,enter,ctrl+n,i,n,enter,hold:0.3,x,enter,hold:0.5" \
    --want "save: in/x.txt"
fs_check "that folder is on disk too" test -d "$FN/in"
# Going back up (Shift+Tab to the list, Left) returns to the new folder's row.
case_in "$FN" "$FDLG" "going back up lands on the new folder" "tab,tab,enter,ctrl+n,u,p,enter,hold:0.3,shift+tab,left,hold:0.5" \
    --want "> up" --want "alpha.txt" --want "/fn"
# Made inside a directory browsed to (the list: in, made, ro, sub, up).
case_in "$FN" "$FDLG" "a folder is made in the directory being shown" "tab,tab,enter,shift+tab,down,down,down,enter,ctrl+n,d,e,e,p,enter,hold:0.5" \
    --want "/fn/sub/deep"
fs_check "it is inside that directory" test -d "$FN/sub/deep"
# A hidden name turns the hidden files on, so that it can be seen.
case_in "$FN" "$FDLG" "a hidden folder turns the hidden files on" "tab,tab,enter,ctrl+n,.,h,enter,hold:0.5" \
    --want "/fn/.h" --want "Alt+H hidden files: on"
# Errors are reported on the hint line; the prompt stays up.
case_in "$FN" "$FDLG" "an existing name is refused" "tab,tab,enter,ctrl+n,s,u,b,enter,hold:0.5" \
    --want "Already exists: sub" --want "New folder: sub" --want "Save File As"
case_in "$FN" "$FDLG" "an empty name is refused" "tab,tab,enter,ctrl+n,enter,hold:0.5" \
    --want "Type a name for the folder" --want "New folder:"
case_in "$FN" "$FDLG" "a path is not a folder name" "tab,tab,enter,ctrl+n,a,/,b,enter,hold:0.5" \
    --want "Not a folder name: a/b" --want "New folder: a/b"
fs_check "a refused name makes nothing" test ! -e "$FN/a"
# Typing again clears the message; a good name then works.
case_in "$FN" "$FDLG" "the message goes when the name is edited" "tab,tab,enter,ctrl+n,s,u,b,enter,2,hold:0.5" \
    --want "New folder: sub2" --want "Enter create · Esc back" --not "Already exists"
# A folder the system refuses to make is reported with the reason. A name
# longer than a file name may be (255 bytes) is refused for every user, root
# included; the 256 letters are typed as one burst.
TOOLONG="$(printf 'n%.0s' $(seq 1 256))"
case_in "$FN" "$FDLG" "a folder that cannot be created reports why" "tab,tab,enter,ctrl+n,$TOOLONG,enter,hold:0.5" \
    --want "Cannot create it: file name too long" --want "New folder: " --want "Save File As" --not "Name:" \
    --fg "Cannot create it=f38ba8" --bg "Cannot create it=1a1b2e"
fs_check "...and makes nothing" test -z "$(find "$FN" -name 'nnnnnnnn*')"
# The prompt's own hint line, and an error on it, in their colours.
case_in "$FN" "$FDLG" "colours: the new-folder prompt and its error" "tab,tab,enter,ctrl+n,s,u,b,enter,hold:0.5" \
    --fg "Already exists: sub=f38ba8" --bg "Already exists: sub=1a1b2e" --bg "New folder:=11121f"
case_in "$FN" "$FDLG" "colours: the new-folder hint" "tab,tab,enter,ctrl+n,hold:0.5" \
    --fg "Enter create=8a8ca8" --bg "Enter create=1a1b2e"
# A directory that cannot be written to (ro is the third row). Root can write
# anywhere, so this one case needs an ordinary user; the case above covers a
# failed creation for everyone.
if [ "$(id -u)" -ne 0 ]; then
    case_in "$FN" "$FDLG" "a read-only directory reports permission denied" "tab,tab,enter,shift+tab,down,down,enter,ctrl+n,x,enter,hold:0.5" \
        --want "/fn/ro" --want "Permission denied: x" --want "New folder: x"
fi
chmod 755 "$FN/ro"

# --- multiform_demo: several forms in one program --------------------------
# frmMain (start): lblTitle 0, lblName 1, txtName 2 (X=9 Y=2), btnEdit 3
# (X=2 Y=4), btnAbout 4 (X=18 Y=4), btnQuit 5, lblResult 6, sbar 7.
# frmDetail: lblHead 0, chkAgree 1 (X=2 Y=2), lblNote 2, txtNote 3, btnOK 4
# (X=2 Y=6), btnCancel 5, btnAbout 6, lblLoads 7.
# frmAbout: lblAbout 0, btnClose 1 (X=2 Y=2), btnQuitAll 2.
case_run "$MF" "the start form shows and its Form_Load ran" "hold:0.3" \
    --want "Main form: several forms" --want "[ Details... ]" --want "main loaded" \
    --not "I agree" --not "About: three forms"
# Type a name on form 1, then its Button opens form 2 on top: form 2 has the
# screen, and its Form_Load read form 1's field through form 1's helper.
MFOPEN="tab,tab,a,b,tab,enter,hold:0.4"
case_run "$MF" "a Button on form 1 opens form 2" "$MFOPEN" \
    --want "Details for ab" --want "[ ] I agree" --want "opened 1 time(s)" \
    --not "Main form" --not "[ Details... ]"
# Form 2's widgets work: check the box, type a note, press OK. Its handler
# writes to form 1's label and closes form 2 — form 1 is back with the name
# typed earlier still in its field, and form 2's Form_Close ran.
case_run "$MF" "form 2 works and reports back; form 1 keeps its state" "$MFOPEN,tab,space,tab,tab,h,i,tab,enter,hold:0.4" \
    --want "Main form: several forms" --want "Name:  ab" --want "agreed=yes note=hi" \
    --want "details closed" --not "I agree"
# Esc closes the form on top, not the program.
case_run "$MF" "Esc closes form 2 and returns to form 1" "$MFOPEN,esc,hold:0.4" \
    --want "Main form: several forms" --want "Name:  ab" --want "(no details yet)" \
    --want "details closed"
# A form that is shown again starts afresh and runs its Form_Load again:
# check the box, Cancel, reopen (the focus is still on form 1's Button).
case_run "$MF" "reopening a form reloads it" "$MFOPEN,tab,space,tab,tab,tab,tab,enter,hold:0.4,enter,hold:0.4" \
    --want "[ ] I agree" --want "opened 2 time(s)"
# Three deep: form 2's About... opens form 3 over it; Close returns to form 2
# with its checkbox still checked.
MFABOUT="$MFOPEN,tab,space,tab,tab,tab,tab,tab,enter,hold:0.4"
case_run "$MF" "a third form opens over the second" "$MFABOUT" \
    --want "About: three forms" --want "[ Close ]" --not "I agree" --not "Main form"
case_run "$MF" "closing it returns to the second, state intact" "$MFABOUT,tab,enter,hold:0.4" \
    --want "Details for ab" --want "[x] I agree" --want "opened 1 time(s)" --not "About: three forms"
# QuitProgram from the third form ends the program whatever is open.
case_run "$MF" "QuitProgram ends the program from any form" "$MFABOUT,tab,tab,enter,hold:0.6" \
    --not "About: three forms" --not "I agree" --not "Main form"
# Mouse: btnEdit (col 4, row 5) opens form 2; there chkAgree (col 4, row 3)
# and btnOK (col 4, row 7).
case_run "$MF" "forms open and work with the mouse" "lclick:4.5,hold:0.4,lclick:4.3,lclick:4.7,hold:0.4" \
    --want "Main form: several forms" --want "agreed=yes note=" --want "details closed"
# Both frmMain and frmDetail have a btnAbout: each fires its own handler.
case_run "$MF" "same-named widgets on two forms stay apart" "lclick:20.5,hold:0.4,lclick:4.3,hold:0.4" \
    --want "Main form: several forms" --want "main loaded" --not "About: three forms"

# --- Windows Terminal relaunch (dry run) ------------------------------------
# On Windows a generated program restarts itself inside wt.exe. The decision
# and the command line come from two pure functions, and
# DBTUI_RELAUNCH_DRYRUN=1 makes the program print what they return — the
# decision, then the argv, one Go-quoted argument per line — and exit before
# the UI starts. DBTUI_RELAUNCH_GOOS stands in for the OS and
# DBTUI_RELAUNCH_WT for where wt.exe was found (set but empty: not found), so
# the Windows path runs here. Not vtdrive cases: stdout is compared exactly.
# relaunch_case <label> <expected stdout> [VAR=value...] <bin> [args...]
RLDIR="$(cd "$WORK" && pwd -P)"
RLDLG="$(readlink -f "$DLG")"; RLMF="$(readlink -f "$MF")"
RLSS="$(readlink -f "$WORK/startsize")"
relaunch_case() {
    cases=$((cases + 1))
    local label="$1"; shift
    local want="$1"; shift
    echo "== relaunch: $label =="
    local got
    got="$(cd "$RLDIR" && timeout 10 env -u WT_SESSION -u DBTUI_IN_TERMINAL -u STARTSIZE \
        DBTUI_RELAUNCH_DRYRUN=1 DBTUI_RELAUNCH_GOOS=windows DBTUI_RELAUNCH_WT='C:\wt.exe' "$@" </dev/null 2>&1)"
    if [ "$got" = "$want" ]; then
        echo "  [ok  ] $(printf '%s' "$got" | tr '\n' ' ')"
    else
        echo "  [FAIL] expected:"; printf '%s\n' "$want" | sed 's/^/      /'
        echo "         got:";      printf '%s\n' "$got"  | sed 's/^/      /'
        fail=1
    fi
}
# rl_argv <size> <title> <exe> [arg...] — the expected output of a relaunch;
# every argument is given as it is printed (Go-quoted, without the quotes).
rl_argv() {
    printf 'relaunch: yes\n"C:\\\\wt.exe"\n"--size"\n"%s"\n"--title"\n"%s"\n"-d"\n"%s"' "$1" "$2" "$RLDIR"
    shift 2
    printf '\n"%s"' "$@"
}
# wt's own options come first (--size cols,rows, --title, -d cwd), then the
# program. dialog_demo has no size of its own: the box around its widgets.
relaunch_case "a plain launch" "$(rl_argv 43,16 "Dialog click test" "$RLDLG")" "$DLG"
# The program's own arguments follow it, each still one argument.
relaunch_case "arguments are passed on" \
    "$(rl_argv 43,16 "Dialog click test" "$RLDLG" "notes.txt" "two words" "--size" "80,24" "")" \
    "$DLG" notes.txt "two words" --size 80,24 ""
# wt ends a command at ";": one in an argument is escaped with a backslash,
# and wt turns it back.
relaunch_case "a semicolon in an argument is escaped" \
    "$(rl_argv 43,16 "Dialog click test" "$RLDLG" 'a\\;b' 'c:\\x\\;')" "$DLG" 'a;b' 'c:\x;'
relaunch_case "inside a Windows Terminal session: no relaunch" "relaunch: no" \
    WT_SESSION=1b2c "$DLG"
relaunch_case "the loop guard: a relaunched program does not relaunch" "relaunch: no" \
    DBTUI_IN_TERMINAL=1 "$DLG"
relaunch_case "wt.exe not found: no relaunch" "relaunch: no" DBTUI_RELAUNCH_WT= "$DLG"
relaunch_case "not Windows: no relaunch" "relaunch: no" DBTUI_RELAUNCH_GOOS=linux "$DLG"
relaunch_case "not Windows (macOS), with arguments: no relaunch" "relaunch: no" \
    DBTUI_RELAUNCH_GOOS=darwin "$DLG" a b
# startsize_demo defines Form_StartSize (design size 47x6 plus a margin, or
# STARTSIZE=<cols>x<rows>) and has a designed window title with a ";" in it.
relaunch_case "Form_StartSize picks the size; the designed title is used" \
    "$(rl_argv 55,10 'Start size\\; a demo' "$RLSS")" "$WORK/startsize"
relaunch_case "Form_StartSize can answer from the program's settings" \
    "$(rl_argv 132,43 'Start size\\; a demo' "$RLSS" "doc.txt")" STARTSIZE=132x43 "$WORK/startsize" doc.txt
# Form_StartSize is not asked when there will be no relaunch (a bad size
# would otherwise show): the answer is still just "no".
relaunch_case "Form_StartSize program inside Terminal: no relaunch" "relaunch: no" \
    WT_SESSION=1 STARTSIZE=132x43 "$WORK/startsize"
# Several forms: the start form (frmMain, caption "Main") decides.
relaunch_case "multi-form: the start form's size and title" \
    "$(rl_argv 91,11 "Main" "$RLMF" "x y")" "$MF" "x y"
relaunch_case "multi-form, loop guard: no relaunch" "relaunch: no" DBTUI_IN_TERMINAL=1 "$MF"
relaunch_case "multi-form, not Windows: no relaunch" "relaunch: no" DBTUI_RELAUNCH_GOOS=linux "$MF"
# Without DBTUI_RELAUNCH_DRYRUN=1 the other two variables do nothing: the
# program starts normally (here on Linux, so no relaunch either).
cases=$((cases + 1))
echo "== relaunch: the hook is inert without DBTUI_RELAUNCH_DRYRUN =="
cat > "$WORK/rl_inert.sh" <<WRAP
#!/bin/sh
DBTUI_RELAUNCH_GOOS=windows DBTUI_RELAUNCH_WT=/bin/false exec "$DLG"
WRAP
chmod +x "$WORK/rl_inert.sh"
if python3 "$DRIVE" "$WORK/rl_inert.sh" "hold:0.3" --want "Open Confirm" --not "relaunch:"; then :; else fail=1; fi
# --- overlay_demo: forms shown over forms ----------------------------------
# frmMain (full screen): btnPopup 0 (X=2 Y=2), btnDraw 1, btnWake 2, btnHit 3
# (X=47 Y=2, terminal col 49 row 3), then labels; three of them on Y=19:
# LEFT-OF-POPUP, UNDER-THE-POPUP, RIGHT-OF-POPUP.
# frmPopup is an overlay, 40x9 with a border: on the 100x40 terminal its top
# left cell is col 31 row 16. chkOn 0 (X=2 Y=3: col 33 row 19), btnMore 1
# (X=2 Y=5), btnOK 2 (X=15 Y=5: col 46 row 21); close glyph at col 68 row 16.
# frmConfirm is an overlay sized by its widgets (22x6: col 40 row 18):
# btnYes 0 (X=1 Y=2: col 41 row 20), btnNo 1.
OVOPEN="enter,hold:0.4"
case_run "$OV" "an overlay form opens over its parent, which stays visible" "$OVOPEN" \
    --want "╭ Popup" --want "A form over a form" --want "Overlay demo: forms over forms" \
    --want "[ Count ]" --want "LEFT-OF-POPUP" --want "RIGHT-OF-POPUP" --not "UNDER-THE-POPUP"
# The keys go to the overlay: Space toggles ITS first widget, not frmMain's
# focused Button.
case_run "$OV" "the overlay takes the keys" "$OVOPEN,space,hold:0.3" \
    --want "[x] Enable" --want "╭ Popup" --want "count 0"
# The mouse is translated to the overlay's own cells.
case_run "$OV" "a click inside the overlay lands on its widget" "$OVOPEN,lclick:33.19,hold:0.3" \
    --want "[x] Enable"
# btnHit counts its clicks (first without the overlay, to prove the spot)...
case_run "$OV" "the parent's Button counts a click" "lclick:49.3,hold:0.3" \
    --want "count 1"
# ...and not while the overlay is open; btnPopup under it is dead too.
case_run "$OV" "clicks on the parent do nothing under an overlay" "$OVOPEN,lclick:49.3,lclick:4.3,hold:0.3" \
    --want "count 0" --want "╭ Popup" --want "[ ] Enable"
# Closing the overlay (its OK reports to frmMain first) leaves the parent as
# it was: the count from before is still there, and all of it is drawn again.
case_run "$OV" "closing the overlay returns to the parent as it was" "lclick:49.3,lclick:49.3,lclick:4.3,hold:0.4,lclick:33.19,lclick:46.21,hold:0.4" \
    --want "count 2" --want "popup said on" --want "UNDER-THE-POPUP" --not "╭ Popup"
case_run "$OV" "Esc closes the overlay, not the program" "$OVOPEN,esc,hold:0.4" \
    --want "Overlay demo: forms over forms" --want "UNDER-THE-POPUP" --not "A form over a form"
case_run "$OV" "the overlay's own close glyph works" "$OVOPEN,lclick:68.16,hold:0.4" \
    --want "Overlay demo: forms over forms" --want "UNDER-THE-POPUP" --not "A form over a form"
# An overlay over an overlay: all three forms are on screen, only the top
# one is live (the click on frmPopup's checkbox does nothing), and it is
# drawn in its own colours.
OVTWO="$OVOPEN,tab,enter,hold:0.4"
case_run "$OV" "overlays stack" "$OVTWO,lclick:33.19,hold:0.3" \
    --want "Really sure?" --want "╭ Popup" --want "LEFT-OF-POPUP" --want "[ ] Ena" \
    --bg "Really sure?=005f87"
case_run "$OV" "the top overlay closes back to the one below" "$OVTWO,lclick:41.20,hold:0.4" \
    --want "confirmed" --want "╭ Popup" --want "[ More... ]" --not "Really sure?"

# --- overlay_demo: Form_Wake, RequestQuit, Form_QueryClose with several forms
# btnWake starts a goroutine that calls frmMain__dbtuiWake() two seconds
# later. By then frmPopup is on top: frmMain is woken all the same, and its
# label changes under the overlay.
case_run "$OV" "Form_Wake reaches a form that is not on top" "tab,tab,enter,shift+tab,shift+tab,enter,hold:2.5" \
    --want "wakes 1" --want "╭ Popup"
# frmDraw is a full-screen Canvas form.
OVDRAW="tab,enter,hold:0.4"
case_run "$OV" "a Canvas form opens full screen" "$OVDRAW" \
    --want "CANVAS FORM" --want "nothing asked yet" --not "Overlay demo"
# Its Form_Key calls frmDraw_RequestQuit() on q: that closes the form, not
# the program, and Form_QueryClose is not asked.
case_run "$OV" "RequestQuit closes its form without asking" "$OVDRAW,q,hold:0.4" \
    --want "canvas left with q" --want "Overlay demo: forms over forms" --not "CANVAS FORM"
# Esc asks frmDraw_Form_QueryClose, which refuses the first time...
case_run "$OV" "Form_QueryClose can refuse to close its form" "$OVDRAW,esc,hold:0.4" \
    --want "asked (key): press Esc again" --want "CANVAS FORM" --not "Overlay demo"
# ...and agrees the second time.
case_run "$OV" "Form_QueryClose lets the form close" "$OVDRAW,esc,esc,hold:0.4" \
    --want "canvas closed after 2 asks" --want "Overlay demo: forms over forms" --not "CANVAS FORM"

# --- stretch_demo: every kind stretches when anchored to both edges ---------
# The form is designed at 77 x 24 and run at 100 x 40, so a widget anchored
# left + right is 23 cells wider than designed and one anchored top + bottom
# 16 rows taller. Each case checks what the kind draws at that size, or
# clicks a cell that is only inside the widget if its hit box grew too.
STRETCH="$WORK/stretch"
build_prog examples/stretch_demo/stretch_demo.dbas "$STRETCH"
SP61="$(printf ' %.0s' $(seq 1 28))"
case_run "$STRETCH" "stretch_demo renders every kind at its stretched size" "hold:0.4" \
    --want "[${SP61}Wide${SP61} ]" \
    --want "[red$(printf ' %.0s' $(seq 1 57))v]" \
    --want "$(printf '▌%.0s' $(seq 1 58)) 100%" \
    --want "◄$(printf '─%.0s' $(seq 1 30))█$(printf '─%.0s' $(seq 1 30))►" \
    --want "• d2" --want "• e" --want "k9" --want "a long value that" \
    --want "line 19" --not "line 20" --want "9 i" --want "8 w" \
    --want "[             Inside              ]"
case_run "$STRETCH" "a stretched Menubar takes the mouse across the form" "lclick:91.1,hold:0.3" \
    --want "bar down 90"
case_run "$STRETCH" "a stretched Label is clicked past its design width" "lclick:60.3,hold:0.3" \
    --want "label clicked"
case_run "$STRETCH" "a stretched Button is clicked past its design width" "lclick:60.4,hold:0.3" \
    --want "wide clicked"
case_run "$STRETCH" "a stretched Checkbox toggles there" "lclick:60.5,hold:0.3" \
    --want "[x] check" --want "check changed"
case_run "$STRETCH" "a stretched RadioButton is chosen there" "lclick:60.6,hold:0.3" \
    --want "(o) radio" --want "radio changed"
# 45 characters: more than the designed field (40) holds without scrolling.
# The whole row is the text: it starts at the field's first cell.
X45="$(printf 'x%.0s' $(seq 1 45))"
case_run "$STRETCH" "a stretched TextInput shows more text" "lclick:10.7,$(printf 'x,%.0s' $(seq 1 45))enter,hold:0.3" \
    --want $'\n'"  $X45"$'\n' --want "entered $X45"
case_run "$STRETCH" "a stretched ProgressBar is clicked past its design width" "lclick:60.8,hold:0.3" \
    --want "bar clicked"
case_run "$STRETCH" "a stretched ComboBox opens a popup as wide as its face" "lclick:60.9,hold:0.3" \
    --want "┌$(printf '─%.0s' $(seq 1 61))┐"
case_run "$STRETCH" "its popup rows are clicked past the design width" "lclick:60.9,lclick:60.12,hold:0.3" \
    --want "combo green" --want "[green"
case_run "$STRETCH" "a stretched ScrollBar steps from its far end" "lclick:65.10,hold:0.3" \
    --want "hsb 51"
case_run "$STRETCH" "a stretched Tree selects a row below its design height" "lclick:8.25,hold:0.3" \
    --want "tree e"
case_run "$STRETCH" "a stretched PropGrid selects a row below its design height" "lclick:30.21,hold:0.3" \
    --want "grid k9"
case_run "$STRETCH" "a stretched ScrollPanel's ▼ is at its new bottom" "lclick:76.31,hold:0.3" \
    --want "line 20" --not "line 01"
# Its bars are a container's bar now (see "Resizing" below): a click on the
# track pages — 19 rows down the 30 lines, 13 columns along the 31 — where it
# used to jump to the spot clicked.
case_run "$STRETCH" "its track pages by its new height" "lclick:76.29,hold:0.3" \
    --want "line 12" --want "line 30" --not "line 11"
case_run "$STRETCH" "its horizontal bar follows the panel down" "lclick:74.32,hold:0.3" \
    --want "│◀░░░░░████░░▶ │" --not "line 01 is wi"
case_run "$STRETCH" "a stretched vertical ScrollBar steps from its new bottom" "lclick:99.33,hold:0.3" \
    --want "vsb 51"
case_run "$STRETCH" "a Button in a stretched Panel stretches with it" "lclick:35.36,hold:0.3" \
    --want "inside clicked"

# --- scroll_demo: a container's scrollbar ------------------------------------
# pnlLong shows 6 of its 12 rows: its bar (column 25, rows 4-9) is ▲, a
# 4-cell track with a 2-cell thumb, ▼. tabs' "Long" page shows 6 of 10 rows
# (column 32, rows 15-20). pnlFit and the "Short" page fit and have no bar.
SCROLL="$WORK/scroll"
build_prog examples/scroll_demo/scroll_demo.dbas "$SCROLL"
SG="$(printf ' %.0s' $(seq 1 14))"
case_run "$SCROLL" "an overflowing Panel has a scrollbar with a proportional thumb" "hold:0.3" \
    --want "row 01${SG}▲│" --want "row 02${SG}█│" --want "row 03${SG}█│" \
    --want "row 04${SG}░│" --want "row 05${SG}░│" --want "row 06${SG}▼│" --not "row 07"
case_run "$SCROLL" "a Panel whose content fits has none" "hold:0.3" \
    --want "│ fit one          │" --want "│ fit two          │"
case_run "$SCROLL" "its ▼ scrolls a row" "lclick:25.9,hold:0.3,repaint" \
    --want "row 02${SG}▲│" --want "row 07${SG}▼│" --not "row 01"
case_run "$SCROLL" "its ▲ scrolls back" "lclick:25.9,lclick:25.9,lclick:25.4,hold:0.3,repaint" \
    --want "row 02${SG}▲│" --not "row 01"
case_run "$SCROLL" "the track below the thumb pages down" "lclick:25.8,hold:0.3,repaint" \
    --want "row 07${SG}▲│" --want "row 08${SG}░│" --want "row 10${SG}█│" --want "row 11${SG}█│" --want "row 12${SG}▼│"
case_run "$SCROLL" "the track above the thumb pages up" "lclick:25.8,lclick:25.5,hold:0.3,repaint" \
    --want "row 01${SG}▲│" --want "row 02${SG}█│"
case_run "$SCROLL" "the thumb drags: one row down is half way" "drag:25.5-25.6,hold:0.3,repaint" \
    --want "row 04${SG}▲│" --want "row 05${SG}░│" --want "row 06${SG}█│" --want "row 07${SG}█│" --want "row 09${SG}▼│"
case_run "$SCROLL" "the thumb drags to the end and stops there" "drag:25.5-25.9,hold:0.3,repaint" \
    --want "row 07${SG}▲│" --want "row 11${SG}█│" --want "row 12${SG}▼│"
case_run "$SCROLL" "the wheel moves the thumb with the content" "$(printf 'wheeldown:10.6,%.0s' 1 2 3 4 5 6)hold:0.3,repaint" \
    --want "row 07${SG}▲│" --want "row 10${SG}█│" --want "row 08${SG}░│"
BG="$(printf ' %.0s' $(seq 1 20))"
case_run "$SCROLL" "an overflowing TabStrip page has one too" "hold:0.3" \
    --want "[ B01 ]${BG}▲" --want "[ B02 ]${BG}█" --want "[ B03 ]${BG}█" --want "[ B04 ]${BG}░" --want "[ B06 ]${BG}▼"
case_run "$SCROLL" "its ▼ scrolls the page" "lclick:32.20,hold:0.3,repaint" \
    --want "[ B02 ]${BG}▲" --want "[ B07 ]${BG}▼" --not "[ B01 ]"
case_run "$SCROLL" "its thumb drags the page to the end" "drag:32.16-32.18,hold:0.3,repaint" \
    --want "[ B05 ]${BG}▲" --want "[ B08 ]${BG}█" --want "[ B10 ]${BG}▼"
case_run "$SCROLL" "a scrolled page's widget is clicked where it is drawn" "drag:32.16-32.18,lclick:6.17,hold:0.3" \
    --want "B07 clicked"
# (lblSay is on the Short page's first row, past the bar's column: nothing
# but blanks between them means no ▲ there.)
case_run "$SCROLL" "a page that fits has none" "lclick:10.13,hold:0.3,repaint" \
    --want "a short page$(printf ' %.0s' $(seq 1 20))ready" --not "[ B01 ]"
# The ScrollBar widget is the same bar: its thumb (row 4 of rows 3-12) drags.
case_run "$SCROLL" "a ScrollBar widget's thumb drags" "drag:53.4-53.8,hold:0.3" \
    --want "v=57"
case_run "$SCROLL" "a ScrollBar widget's track still pages" "lclick:53.8,hold:0.3" \
    --want "v=14"
# Scroll chaining. pnlChain (40,16 24x7) holds lstIn, a ListBox of six items
# that shows one at a time, above three Labels; its content is ten rows in
# five. The wheel over the list moves its selection — and once that is at
# its end in the wheel's direction, scrolls the Panel around it.
CW="wheeldown:46.19"; CU="wheelup:46.19"
case_run "$SCROLL" "the wheel over a ListBox in a Panel moves the list first" "$CW,$CW,$CW,hold:0.3" \
    --want "list four" --want "│ │ four              ▲│" --not "below 2"
case_run "$SCROLL" "at the list's end the Panel is still where it was" "$CW,$CW,$CW,$CW,$CW,hold:0.3" \
    --want "list six" --want "│ │ six               ▲│" --not "below 2"
case_run "$SCROLL" "from the list's end the wheel scrolls the Panel" "$CW,$CW,$CW,$CW,$CW,$CW,$CW,$CW,hold:0.3,repaint" \
    --want "list six" --want "│ below 1             █│" --want "│ below 2             ▼│" --not "│ six"
# Back up: the Panel is not at its top, but the wheel is over the list again
# (its last rows show), so the list moves first, as far as it can.
case_run "$SCROLL" "the innermost scrollable still comes first on the way back" "$CW,$CW,$CW,$CW,$CW,$CW,$CW,$CW,$CU,$CU,$CU,$CU,hold:0.3,repaint" \
    --want "list three"
# At the list's top the wheel goes on to the Panel: six turns up from the
# end bring the list to "one" ... and the Panel back to its top.
case_run "$SCROLL" "wheel-up chains too, when the list is at its top" "$CW,$CW,$CW,$CW,$CW,$CW,$CW,$CW,$(printf 'wheelup:46.19,%.0s' $(seq 1 12))hold:0.3,repaint" \
    --want "list one" --want "│ │ one               ▲│"
# A turn the Panel cannot use either goes nowhere: nothing else scrolls.
case_run "$SCROLL" "a turn nobody can use changes nothing" "$CU,$CU,hold:0.3" \
    --want "ready" --want "│ │ one               ▲│" --want "row 01"
# --- Resizing: every anchored widget is laid out again -------------------------
# The cases above run at one size, 100x40. These change it while the program
# runs (vtdrive's resize:COLSxROWS — the pty's window size, SIGWINCH, the
# emulator at the new size): the terminal maximised, shrunk under the form's
# designed size, shrunk under the smallest size it can be laid out at, and
# restored; and a bordered form's own maximise glyph.
# rep CHAR N — CHAR repeated N times.
rep() { local out="" i; for ((i = 0; i < $2; i++)); do out="$out$1"; done; printf '%s' "$out"; }

# resize_demo: a bordered 60x20 form with a maximise glyph (terminal col 56,
# row 1). pbTop (T,L,R) spans the top; lstFill (2,3 18x8; T,B,L), taNotes
# (21,3 20x8, framed with a scrollbar; T,B,L,R) and tsTabs (42,3 16x8; T,B,R)
# stand side by side; pnlLow (2,12 56x6; B,L,R) holds lblLeft, btnRight (T,R)
# and btnWide (B,L,R). The handlers put what was clicked in lblLeft.
RSZ="$WORK/resize"
build_prog examples/resize_demo/resize_demo.dbas "$RSZ"
case_run "$RSZ" "resize_demo starts at its designed size" "hold:0.4" \
    --want "│ $(rep ▌ 26)$(rep ░ 25)  50% │" \
    --want "│ │ item 01          ┌──────────────────┐ [One]│ Two       │" \
    --want "│   item 06          │┃  19 note 19    █│                  │" \
    --want "│   •••••            └──────────────────┘  page foot       │" \
    --want "│ │ left                                      [ Right ]  │ │" \
    --want "│ │ [                      Wide                       ]  │ │" \
    --not "item 07"
# The glyph makes the form the terminal's size, 100x40: 40 columns and 20
# rows more for everything anchored to both edges, including the ListBox
# (the bug: its list was sized only when the terminal itself changed size).
MAXI="lclick:56.1,hold:0.4"
case_run "$RSZ" "the maximise glyph stretches the ListBox and everything else" "$MAXI" \
    --want "╭ Resize demo $(rep ─ 81)▢ ✕ ╮" \
    --want "│ $(rep ▌ 46)$(rep ░ 45)  50% │" \
    --want "│ │ item 01          ┌$(rep ─ 58)┐ [One]│ Two       │" \
    --want "item 26" --not "item 27" \
    --want "│┃   1 note 01" --want "│┃  20 note 20" \
    --want "└$(rep ─ 58)┘  page foot       │" \
    --want "│ │ left$(rep ' ' 78)[ Right ]  │ │" \
    --want "╰$(rep ─ 98)╯"
case_run "$RSZ" "a stretched ListBox takes a click on a row it did not have" "$MAXI,lclick:8.23,hold:0.3" \
    --want "│ │ item 20" --want "│ │ picked item 20"
case_run "$RSZ" "a widget is clicked where the resize put it" "$MAXI,lclick:90.34,hold:0.3" \
    --want "│ │ clicked Right"
case_run "$RSZ" "...and no longer where it was" "$MAXI,lclick:50.14,hold:0.3" \
    --not "clicked Right"
case_run "$RSZ" "the glyph again restores the designed size" "$MAXI,lclick:96.1,hold:0.4" \
    --want "╭ Resize demo $(rep ─ 41)▢ ✕ ╮" \
    --want "│ │ item 01          ┌──────────────────┐ [One]│ Two       │" \
    --want "│   •••••            └──────────────────┘  page foot       │" \
    --want "│ │ left                                      [ Right ]  │ │" \
    --not "item 07"
# Maximised, the form follows the terminal. Larger: the 30 items all show.
case_run "$RSZ" "a maximised form grows with the terminal" "$MAXI,resize:120x45,hold:0.4" \
    --want "╭ Resize demo $(rep ─ 101)▢ ✕ ╮" --want "item 30" --not "•" \
    --want "│ │ left$(rep ' ' 98)[ Right ]  │ │" \
    --want "╰$(rep ─ 118)╯"
case_run "$RSZ" "...and shrinks with it" "$MAXI,resize:120x45,hold:0.3,resize:70x22,hold:0.4" \
    --want "│ │ item 01          ┌$(rep ─ 28)┐ [One]│ Two       │" \
    --want "│   item 08          │┃  19 note 19              █│                  │" \
    --want "│ │ left$(rep ' ' 48)[ Right ]  │ │" \
    --not "item 09"
# A terminal smaller than the designed form (55x18): the form is the
# terminal's size and the widgets give up 5 columns and 2 rows.
case_run "$RSZ" "a terminal under the designed size shrinks the widgets" "resize:55x18,hold:0.4" \
    --want "╭ Resize demo $(rep ─ 36)▢ ✕ ╮" \
    --want "│ │ item 01          ┌─────────────┐ [One]│ Two       │" \
    --want "│ │ left                                 [ Right ]  │ │" \
    --want "│ │ [                    Wide                    ]  │ │" \
    --want "╰$(rep ─ 53)╯" --want "item 04" --not "item 05"
# Under the smallest form (51x16: the TextArea is at the least a framed
# TextArea is drawn at) the layout stops shrinking and the terminal shows
# its top-left part: the rows are cut at 40 columns, nothing is negative.
case_run "$RSZ" "a terminal under the smallest form clips it" "resize:40x12,hold:0.4" \
    --want "╭ Resize demo $(rep ─ 26)" \
    --want "│ │ item 01          ┌─────────┐ [One]│" \
    --want "│ │ [                  Wide" --not "╯"
case_run "$RSZ" "restored, everything is where it was" "resize:40x12,hold:0.3,resize:100x40,hold:0.4" \
    --want "│ $(rep ▌ 26)$(rep ░ 25)  50% │" \
    --want "│ │ item 01          ┌──────────────────┐ [One]│ Two       │" \
    --want "│   item 02          │┃  15 note 15    ▲│ ──────────────── │" \
    --want "│                    │┃  20 note 20    ▼│                  │" \
    --want "│   •••••            └──────────────────┘  page foot       │" \
    --want "│ │ left                                      [ Right ]  │ │" \
    --not "item 07"
# Sizes no form is meant for: nothing panics, and the form comes back.
TORTURE="resize:20x6,resize:3x2,resize:1x1,resize:300x5,resize:5x80,resize:100x40,hold:0.4"
case_run "$RSZ" "extreme sizes do no harm (bordered form)" "$MAXI,$TORTURE" \
    --want "╭ Resize demo $(rep ─ 81)▢ ✕ ╮" --want "item 26" --want "╰$(rep ─ 98)╯"
# A framed TextArea's scrollbar (column 40, rows 5-10) is a container's bar:
# ▲ scrolls a row, the track pages, the thumb drags. The text starts scrolled
# to its end (notes 15-20 of 20), where the cursor is.
case_run "$RSZ" "a framed TextArea's ▲ scrolls it a row" "lclick:40.5,hold:0.3" \
    --want "│┃  14 note 14    ▲│" --want "│┃  19 note 19    ▼│" --not "note 20"
case_run "$RSZ" "its track pages" "lclick:40.7,hold:0.3" \
    --want "│┃   9 note 09    ▲│" --want "│┃  14 note 14    ▼│" --not "note 15"
case_run "$RSZ" "its thumb drags to the top" "drag:40.9-40.6,hold:0.3" \
    --want "│┃   1 note 01    ▲│" --want "│┃   2 note 02    █│" --want "│┃   3 note 03    ░│" --want "│┃   6 note 06    ▼│"
case_run "$RSZ" "typing goes where the scrollbar left the cursor" "drag:40.9-40.6,X,hold:0.3" \
    --want "note 01X" --not "note 20X"

# stretch_demo: a plain form (no border), designed at 77x24, every kind
# anchored. 140x50 is 40 columns and 10 rows more than the 100x40 above.
case_run "$STRETCH" "a plain form is laid out again when the terminal grows" "resize:140x50,hold:0.4" \
    --want "  [$(rep ' ' 48)Wide$(rep ' ' 49)]" \
    --want "  $(rep ▌ 98) 100%" \
    --want "│line 29      ▼│ │┃       ░│" --want "k9$(rep ' ' 39)a long value that needs the width" \
    --want "  │ [$(rep ' ' 33)Inside$(rep ' ' 34)]$(rep ' ' 25)│"
# Its smallest form is 70x23 (btnIn is a Button's least width there, the
# framed ScrollPanel its least height): at 60x20 the right and bottom are cut.
case_run "$STRETCH" "...and shrunk under its smallest form it is clipped" "resize:60x20,hold:0.4" \
    --want "  [             Wide              ]" --want "  ╭$(rep ─ 31)╮" --not "ready"
case_run "$STRETCH" "restored, a plain form is as it was" "resize:60x20,hold:0.3,resize:140x50,hold:0.3,resize:100x40,hold:0.4" \
    --want "  [                            Wide                             ]" \
    --want "│line 19      ▼│ │┃       ░│" --want "  │ [             Inside              ]                         │" --want "ready"
case_run "$STRETCH" "extreme sizes do no harm (plain form)" "$TORTURE" \
    --want "  [                            Wide                             ]" --want "ready"
case_run "$STRETCH" "a program started in a small terminal fits it" "hold:0.4" --size 80x24 \
    --want "  [                  Wide                   ]" --want "ready"
# A framed ScrollPanel's bars (30 lines in 19 rows; the widest is 31 cells in
# 13 columns): the thumbs are as long as the share in view and drag.
case_run "$STRETCH" "a framed ScrollPanel's thumbs are proportional" "hold:0.3" \
    --want "│line 02      █│" --want "│line 11      █│" --want "│line 12      ░│" --want "│◀████░░░░░░░▶ │"
case_run "$STRETCH" "its vertical thumb drags to the end" "drag:76.14-76.25,hold:0.3" \
    --want "│line 12      ▲│" --want "│line 20      █│" --want "│line 30      ▼│" --not "line 11"
case_run "$STRETCH" "its vertical track pages" "lclick:76.25,hold:0.3,lclick:76.14,hold:0.3" \
    --want "│line 01 is wi▲│"
case_run "$STRETCH" "its horizontal thumb drags" "drag:65.32-70.32,hold:0.3" \
    --want "│der than the ▲│" --want "│◀░░░░░████░░▶ │"
case_run "$STRETCH" "its horizontal arrows step" "lclick:75.32,lclick:75.32,lclick:75.32,lclick:63.32,hold:0.3" \
    --want "│ne 01 is wide▲│"

# pages_demo: a page scrolled to its end, then given room for all of it,
# comes back down (no blank rows above a page that now fits, no scrollbar).
case_run "$PAGES" "a scrolled page that now fits is scrolled back" "lclick:12.3,tab,right,end,hold:0.3,resize:100x50,hold:0.4" \
    --want "[ L1 ]" --want "[ L3 ]" --not "▲    │"
case_run "$PAGES" "a ListBox on a page follows the TabStrip both ways" "$PINNED,resize:100x30,hold:0.4" \
    --want "row 7" --not "row 8"
case_run "$PAGES" "extreme sizes do no harm (nested containers)" "$TORTURE" \
    --want "[Short]│ Long │ Pinned" --want "  $RULE60  " --want "│ │ [ InLow ]              │   │"
# combo_demo: lstIn inside pnlPin (both T,B,L) is 10 rows taller at 100x50.
case_run "$COMBO" "a ListBox in a Panel follows it on a resize" "resize:100x50,hold:0.4,lclick:6.44,hold:0.3" \
    --want "in ten" --want "pin=low"
case_run "$COMBO" "extreme sizes do no harm (anchored Panel children)" "$TORTURE" \
    --want "in ten" --want "[ Low ]"
case_run "$SHOW" "extreme sizes do no harm (Widgets)" "$TORTURE" \
    --want "[ Button ]" --want "[ ] option"

# --- dynamic_demo: widgets created at run time ------------------------------
# The top row, four Labels, a Panel and a TabStrip are designed (focus 0..10:
# btnAdd, btnRemove, btnHide, btnDisable, txtNote, four Labels, pnlDyn,
# tsDyn). Form_Load makes the rest with the Add... functions: first the
# widgets inside the two containers (their cases are further down; eight of
# them are Tab stops while the TabStrip shows its first page), then, in this
# order: lblDyn (a Label, no Tab stop), txtDyn, chkDyn, btnDyn, btnGone,
# lstDyn. Their events all go to Form_DynamicEvent, which logs
# "<name> <event>" (and focus changes on the line below it).
DYN="$WORK/dynamic"; DYNF="$WORK/dynforms"
build_prog examples/dynamic_demo/dynamic_demo.dbas "$DYN"
build_prog examples/dynforms_demo/dynforms_demo.dbas "$DYNF"
# DT — the Tabs from btnAdd to txtDyn: ten to the last designed stop (tsDyn),
# eight through the containers' run-time widgets, one more.
DT="$T10,tab,tab,tab,tab,tab,tab,tab,tab,tab"
case_run "$DYN" "Form_Load creates the widgets" "hold:0.4" \
    --want "Name:" --want "[ ] remember" --want "[ Greet ] [ Dismiss ]" \
    --want "│ alpha" --want "delta" --want "(no event yet)"
# Tab runs through the designed widgets and on into the run-time ones; the
# run-time Label is skipped. The TextInput (a bubbles textinput) takes typing.
case_run "$DYN" "Tab reaches a run-time TextInput, which takes typing" "$DT,x,y,hold:0.3" \
    --want "focus: txtDyn GotFocus" --want "txtDyn Change [xy]"
case_run "$DYN" "Shift+Tab wraps from the first designed widget to the last run-time one" "shift+tab,down,hold:0.3" \
    --want "focus: lstDyn GotFocus" --want "lstDyn Change [1 beta]" --want "│ beta"
case_run "$DYN" "Space toggles a run-time Checkbox" "$DT,tab,space,hold:0.3" \
    --want "[x] remember" --want "chkDyn Change on"
# btnDyn's Click sets the run-time Label's caption by name (Widget_SetText)
# from the TextInput's text (Widget_Text).
case_run "$DYN" "Enter presses a run-time Button; helpers work by name" "$DT,b,o,b,tab,tab,enter,hold:0.3" \
    --want "btnDyn Click" --want "Hello bob" --not "Name:"
case_run "$DYN" "Enter in a run-time TextInput fires Enter" "$DT,a,enter,hold:0.3" \
    --want "txtDyn Enter [a]"
# The mouse. chkDyn is at X=2 Y=11 (terminal col 3, row 12).
case_run "$DYN" "a click toggles a run-time Checkbox and focuses it" "lclick:4.12,hold:0.3" \
    --want "[x] remember" --want "chkDyn Change on" --want "focus: chkDyn GotFocus"
case_run "$DYN" "a click puts the TextInput's cursor on the clicked cell" "lclick:4.11,h,e,l,l,o,lclick:5.11,X,hold:0.3" \
    --want "txtDyn Change [heXllo]"
# lstDyn is at Y=14: its third row is terminal row 17.
case_run "$DYN" "a click selects a ListBox row" "lclick:4.17,hold:0.3" \
    --want "lstDyn Change [2 gamma]" --want "│ gamma"
case_run "$DYN" "a second click on the row is a DblClick" "lclick:4.17,lclick:4.17,hold:0.3" \
    --want "lstDyn DblClick [2 gamma]"
case_run "$DYN" "the wheel moves a run-time ListBox's selection" "wheeldown:4.16,wheeldown:4.16,wheeldown:4.16,wheeldown:4.16,wheeldown:4.16,hold:0.3" \
    --want "lstDyn Change [5 zeta]" --want "│ zeta" --not "alpha"
case_run "$DYN" "the widget under the mouse is highlighted" "move:4.13,hold:0.3" \
    --rev "[ Greet ]=yes" --rev "[ Dismiss ]=no"
# Created after startup: btnAdd (focused at start) appends a Button each time.
case_run "$DYN" "a handler adds widgets while the program runs" "enter,enter,hold:0.3,lclick:33.12,hold:0.3" \
    --want "[ extra 1 ]" --want "[ extra 2 ]" --want "extra buttons: 2" --want "extra2 Click" \
    --want "focus: extra2 GotFocus"
case_run "$DYN" "the new widgets are in the Tab order" "enter,shift+tab,enter,hold:0.3" \
    --want "extra1 Click" --want "focus: extra1 GotFocus"
case_run "$DYN" "RemoveWidget takes one away" "enter,enter,tab,enter,hold:0.3,repaint" \
    --want "[ extra 1 ]" --not "[ extra 2 ]" --want "extra buttons: 1"
# btnGone removes itself from inside its own Click: the focus it had moves on
# to the next widget.
case_run "$DYN" "removing the focused widget moves the focus on" "lclick:14.13,hold:0.3,repaint" \
    --want "btnGone Click" --not "[ Dismiss ]" --want "focus: lstDyn GotFocus"
# btnHide hides lstDyn (Widget_SetVisible): not drawn, and no longer the last
# Tab stop — Shift+Tab from btnAdd now lands on btnGone.
case_run "$DYN" "a hidden run-time widget is not drawn and not a Tab stop" "lclick:25.4,shift+tab,shift+tab,shift+tab,hold:0.3,repaint" \
    --not "alpha" --want "focus: btnGone GotFocus"
case_run "$DYN" "showing it again brings it back" "lclick:25.4,lclick:25.4,hold:0.3" \
    --want "│ alpha"
# btnDisable disables txtDyn (Widget_SetEnabled): a click does not focus it
# and typing does not reach it.
case_run "$DYN" "a disabled run-time widget takes no input" "lclick:35.4,lclick:4.11,q,hold:0.3" \
    --want "(no event yet)" --want "focus: -" --not "txtDyn"
# Focus moves between designed and run-time widgets both ways. txtNote (a
# designed TextInput) is at X=48 Y=3.
case_run "$DYN" "a click on a designed widget takes the focus off a run-time one" "lclick:4.11,lclick:50.4,z,hold:0.3" \
    --want "focus: txtDyn LostFocus" --not "txtDyn Change"
# txtNote's Enter copies its text into txtDyn and focuses it by name.
case_run "$DYN" "Widget_SetText and Widget_SetFocus from a designed widget's handler" "lclick:50.4,h,e,y,enter,!,hold:0.3,repaint" \
    --want "focus: txtDyn GotFocus" --want "txtDyn Change [hey!]"

# --- dynamic_demo: run-time widgets in containers, and anchored --------------
# buildContainers puts run-time widgets inside the designed Panel pnlDyn
# (44,9 30x8, anchored T,L,R: 55 wide here, columns 45-99, rows 10-17) and on
# the pages of the designed TabStrip tsDyn (44,18 30x7, anchored T,B,L: rows
# 19-39 here), with Widget_SetParent, and pins some with Widget_SetAnchors.
# Their numbers are design cells; the form is designed 75x26, so at 100x40
# the right edge is 25 columns and the bottom 14 rows further out.
# In pnlDyn: pnlBtn; pnlRight (62,10 w10, "T,R": drawn at column 88);
# pnlWide (a TextInput, "T,L,R"); chkLock; pnlList (a 2-row ListBox); and
# pnlLow on the Panel's ninth row of six, so the Panel scrolls.
case_run "$DYN" "run-time widgets are drawn inside a designed Panel" "hold:0.4" \
    --want "│ [ In panel ]$(rep ' ' 29)[ Right  ]▲│" \
    --want "│ [ ] lock tabs   │ uno$(rep ' ' 30)░│" --not "[ Low ]"
# The Panel's scroll range counts them (three rows more than it shows), and
# the wheel over one that does not scroll is the Panel's.
DW3="wheeldown:50.11,wheeldown:50.11,wheeldown:50.11"
case_run "$DYN" "they scroll with the Panel, and are clipped to it" "$DW3,hold:0.3" \
    --want "│ [ Low ]$(rep ' ' 44)▼│" --want "│ [ ] lock tabs   │ uno$(rep ' ' 30)░│" --not "[ In panel ]"
case_run "$DYN" "a scrolled run-time widget is clicked where it is drawn" "$DW3,lclick:49.16,hold:0.3" \
    --want "pnlLow Click" --want "focus: pnlLow GotFocus"
# pnlBtn is now above the Panel's first row: a click on the border there, or
# where it was drawn before, does not reach it.
case_run "$DYN" "one scrolled out of the Panel cannot be clicked" "$DW3,lclick:49.10,hold:0.3,lclick:49.11,hold:0.3" \
    --want "(no event yet)" --not "pnlBtn"
# Focus order: 9 designed stops, pnlDyn, tsDyn, then pnlBtn, pnlRight,
# pnlWide, chkLock, pnlList, pnlLow: fifteen Tabs and one more.
case_run "$DYN" "Tab to a run-time widget scrolls its Panel to show it" "$T10,tab,tab,tab,tab,tab,tab,hold:0.3" \
    --want "focus: pnlLow GotFocus" --want "│ [ Low ]$(rep ' ' 44)▼│"
case_run "$DYN" "one anchored to the Panel's right edge is clicked there" "lclick:92.11,hold:0.3" \
    --want "pnlRight Click"
case_run "$DYN" "...and not where its numbers alone would put it" "lclick:66.11,hold:0.3" \
    --want "(no event yet)"
# pnlWide (26 wide as designed, 51 here) shows 40 typed characters whole.
case_run "$DYN" "one anchored to both edges stretches with the Panel" "lclick:48.13,$(printf 'x,%.0s' $(seq 1 40))hold:0.3" \
    --want "│ $(rep x 40)" --want "pnlWide Change"
# A run-time ListBox in the Panel: the wheel moves its selection, and when
# that is at its end the Panel scrolls instead (scroll chaining).
LW="wheeldown:66.15"
case_run "$DYN" "the wheel moves a run-time ListBox inside a Panel" "$LW,$LW,$LW,$LW,$LW,hold:0.3" \
    --want "pnlList Change [seis]" --want "│ [ In panel ]" --want "│ seis"
case_run "$DYN" "at its end the wheel scrolls the Panel around it" "$LW,$LW,$LW,$LW,$LW,$LW,$LW,$LW,hold:0.3" \
    --want "pnlList Change [seis]" --want "│ [ Low ]$(rep ' ' 44)▼│" --not "[ In panel ]"
# The TabStrip's pages. First: pgLbl, pgBtn and pgFoot ("B,L": on the page's
# last row, 39). Second: pgList ("T,B,L": 17 rows).
case_run "$DYN" "run-time widgets are on the TabStrip page they were given" "hold:0.4" \
    --want "$(rep ' ' 46)on the first page" --want "$(rep ' ' 46)[ First ]" --want "$(rep ' ' 46)[ Foot ]" --not "cuatro"
case_run "$DYN" "turning the page shows the other page's" "lclick:55.19,hold:0.4" \
    --want "$(rep ' ' 46)│ uno" --want "cuatro" --want "seis" --not "[ First ]" --not "[ Foot ]" --not "on the first page"
case_run "$DYN" "...which take the mouse; the first page's do not" "lclick:55.19,hold:0.3,lclick:50.23,hold:0.3" \
    --want "pgList Change [tres]" --not "pgBtn"
case_run "$DYN" "turning back brings the first page's back" "lclick:55.19,hold:0.3,lclick:47.19,hold:0.3,lclick:50.23,hold:0.3" \
    --want "pgBtn Click" --want "$(rep ' ' 46)[ Foot ]" --not "cuatro"
case_run "$DYN" "a widget on a page that is not showing is not a Tab stop" "lclick:55.19,hold:0.3,lclick:4.4,$T10,tab,tab,tab,tab,tab,tab,tab,hold:0.3" \
    --want "focus: pgList GotFocus"
# chkLock disables the TabStrip (tsDyn_SetEnabled): what is on its pages
# takes no input until it is unlocked again.
case_run "$DYN" "a disabled container disables its run-time widgets" "lclick:48.15,hold:0.3,lclick:50.23,hold:0.3" \
    --want "chkLock Change" --want "[x] lock tabs" --not "pgBtn"
case_run "$DYN" "...until it is enabled again" "lclick:48.15,lclick:48.15,hold:0.3,lclick:50.23,hold:0.3" \
    --want "pgBtn Click"
# lblCorner (62,23, "B,R") is on the form itself: 25 columns and 14 rows out.
case_run "$DYN" "a run-time widget anchored to the form's corner" "hold:0.4" \
    --want "$(rep ' ' 87)the corner"
# A resize lays all of them out again: 120x45 is 20 columns and 5 rows more.
case_run "$DYN" "run-time widgets follow their anchors when the terminal grows" "resize:120x45,hold:0.4" \
    --want "│ [ In panel ]$(rep ' ' 49)[ Right  ]▲│" --want "$(rep ' ' 107)the corner"
case_run "$DYN" "...and are clicked where they now are" "resize:120x45,hold:0.3,lclick:112.11,hold:0.3" \
    --want "pnlRight Click"
case_run "$DYN" "...and when it shrinks" "resize:120x45,hold:0.3,resize:80x30,hold:0.4" \
    --want "│ [ In panel ]$(rep ' ' 9)[ Right  ]▲│" --want "$(rep ' ' 67)the corner" --want "$(rep ' ' 46)[ Foot ]"
case_run "$DYN" "extreme sizes do no harm (run-time widgets)" "$TORTURE" \
    --want "│ [ In panel ]$(rep ' ' 29)[ Right  ]▲│" --want "$(rep ' ' 87)the corner" --want "[ Greet ] [ Dismiss ]"
# --- dynforms_demo: run-time widgets on a form of a multi-form program ------
# frmAsk is an overlay (40 x 8, centred: its cell 0,0 is terminal col 31,
# row 17) with NO designed widgets; its Form_Load builds it on every open,
# through frmAsk_AddLabel / frmAsk_AddTextInput / ... and focuses txtName.
case_run "$DYNF" "a form built entirely in Form_Load" "enter,hold:0.4" \
    --want "╭ Ask" --want "Your name (ask 1):" --want "[ ] shout" --want "[ OK ]  [ Cancel ]"
case_run "$DYNF" "its widgets report back to another form" "enter,hold:0.4,b,o,b,enter,hold:0.4" \
    --want "hello bob" --not "╭ Ask"
case_run "$DYNF" "Tab works on a form with only run-time widgets" "enter,hold:0.4,b,o,b,tab,space,tab,enter,hold:0.4" \
    --want "hello BOB" --not "╭ Ask"
case_run "$DYNF" "a click on a run-time Button of an overlay" "enter,hold:0.4,b,o,b,lclick:42.22,hold:0.4" \
    --want "(nothing asked yet)" --not "╭ Ask"
# btnCancel is anchored "T,R" (frmAsk_Widget_SetAnchors). The overlay is 40
# wide by design; in a 36-column terminal it is 36, and the Button is four
# cells further left (over the end of [ OK ]), where a click still closes
# the form.
case_run "$DYNF" "an anchored run-time Button follows a narrower overlay" "enter,hold:0.4" --size 36x12 \
    --want "│ [ OK[ Cancel ]                   │"
case_run "$DYNF" "...and is clicked there" "enter,hold:0.4,b,o,b,lclick:10.8,hold:0.4" --size 36x12 \
    --want "(nothing asked yet)" --not "╭ Ask"
# Opened again, the form starts from nothing: no second set of widgets, an
# empty field.
case_run "$DYNF" "a reopened form starts without the old widgets" "enter,hold:0.4,b,o,b,enter,hold:0.3,enter,hold:0.4" \
    --want "Your name (ask 2):" --want "hello bob" --not "│ bob" --not "ask 1"
# --- namespace_demo: each form's own top-level names are private to it -------
# Both forms were written declaring CONST stepBy, DIM count, TYPE Tally, DIM
# tally and SUB bump(); DBtui gave each form's the form's prefix. The shared
# section's total / lastWho / note() are global.
# frmLeft: lblTitle 0, btnBump 1, btnOther 2, lblCount 3, lblTotal 4.
# frmRight: lblTitle 0, btnBump 1, btnPeek 2, btnBack 3, lblCount 4, lblPeek 5.
NS="$WORK/namespace"
build_prog examples/namespace_demo/namespace_demo.dbas "$NS"
case_run "$NS" "a form's bump() adds its own stepBy to its own count" "hold:0.3,tab,enter,enter,hold:0.3" \
    --want "left count 2 (tally 2)" --want "total 2, last left"
# The other form's bump() is another SUB, its count another variable, its
# stepBy another constant (10), its Tally another type (starting at 100).
NSRIGHT="hold:0.3,tab,enter,enter,tab,enter,hold:0.4"
case_run "$NS" "the other form's names of the same spelling are its own" "$NSRIGHT,tab,enter,hold:0.3" \
    --want "Right form: a count" --want "right count 10 (tally 101)" --not "left count"
# A form reaches another's name with its prefix (frmLeft_count), and both
# use the shared section's names plainly.
case_run "$NS" "another form's name is reached by its prefix; shared names are global" "$NSRIGHT,tab,enter,tab,enter,hold:0.3" \
    --want "left has 2, total 12, last right"
# Back on the first form its count is what it was; the shared total moved.
case_run "$NS" "the first form's count was untouched by the second's" "$NSRIGHT,tab,enter,tab,tab,enter,hold:0.4,shift+tab,enter,hold:0.3" \
    --want "left count 3 (tally 3)" --want "total 13, last left"

# --- edge_demo: a wrapping TextArea's bar, SetContent's width, faint children -
# frmEdge: btnWide 0 (2,1), btnShort 1 (11,1), btnAdd 2 (21,1), btnOff 3
# (31,1), btnOn 4 (39,1), taWrap 5 (2,3 20x8, framed, V Scrollbar), spWide 6
# (24,3 22x7, framed, H Scrollbar), pnlBox 7 (48,3 24x6), btnDesigned 8 (in
# pnlBox), lblSay 9.
EDGE="$WORK/edge"
build_prog examples/edge_demo/edge_demo.dbas "$EDGE"

# taWrap's text is six lines of three ten-letter words; its text column is 11
# wide, so every line is shown on three rows: 18 rows, 6 in view. Its bar is
# in terminal column 21, rows 5-10: ▲, four cells of track, ▼. The thumb is
# the share of the ROWS in view (6 of 18: one cell of the four) and stands
# where the first row shown is among them — the bar used to count the six
# lines, found nothing to scroll, and drew no thumb at all.
case_run "$EDGE" "a wrapping TextArea's bar has a thumb: at the top, the first track cell" "hold:0.3" \
    --want "L1a-567890 ▲" --want "L1b-567890 █" --want "L1c-567890 ░" \
    --want "L2a-567890 ░" --want "L2b-567890 ░" --want "L2c-567890 ▼"
# A click on the track below the thumb pages down 6 rows: row 7 of 18 is
# first (the third line), and the thumb is in the middle of the track.
case_run "$EDGE" "paged to the middle rows, the thumb is mid-track" "lclick:21.9,hold:0.3,repaint" \
    --want "L3a-567890 ▲" --want "L3b-567890 ░" --want "L3c-567890 █" \
    --want "L4a-567890 ░" --want "L4b-567890 ░" --want "L4c-567890 ▼"
# Two more pages reach the last row, and stop there: the thumb is on the
# last track cell, the last wrapped row beside the ▼.
case_run "$EDGE" "paged to the last rows, the thumb is at the end of the track" "lclick:21.9,lclick:21.9,lclick:21.9,lclick:21.9,hold:0.3,repaint" \
    --want "L5a-567890 ▲" --want "L5b-567890 ░" --want "L5c-567890 ░" \
    --want "L6a-567890 ░" --want "L6b-567890 █" --want "L6c-567890 ▼"
# The ▼ arrow scrolls a row at a time — a displayed row, not a line: three
# clicks bring the second line's first row to the top.
case_run "$EDGE" "the bar's arrow scrolls one displayed row" "lclick:21.10,lclick:21.10,lclick:21.10,hold:0.3,repaint" \
    --want "L2a-567890 ▲" --want "L2b-567890 █" --want "L3c-567890 ▼"
# The keyboard scrolls it too (the cursor starts on the last row; Down brings
# the view to it), and the thumb follows.
case_run "$EDGE" "scrolled by the keyboard, the thumb follows the rows" "tab,tab,tab,tab,tab,down,hold:0.3,repaint" \
    --want "L5a-567890 ▲" --want "L6b-567890 █" --want "L6c-567890 ▼"
# The thumb drags over the whole range of rows: from the first track cell to
# the last, the view goes from the first row to the last.
case_run "$EDGE" "the thumb drags to the last displayed row" "drag:21.6-21.9,hold:0.3,repaint" \
    --want "L5a-567890 ▲" --want "L6b-567890 █" --want "L6c-567890 ▼"

# spWide shows 20 columns; its designed text is narrower, so its bar (row 9,
# columns 25-44: ◀, 18 cells of track, ▶) has no thumb. "Wide" (terminal
# 4,2) gives it a first line of 43 columns: 23 columns to scroll. The bar's
# range used to stay that of the designed text — no thumb, dead arrows.
EDGE_SP="lclick:4.2,tab,tab,tab,tab,tab,tab"
R10="right,right,right,right,right,right,right,right,right,right"
case_run "$EDGE" "designed content narrower than the box: no thumb" "hold:0.3" \
    --want "│designed one        │" --want "◀░░░░░░░░░░░░░░░░░░▶"
case_run "$EDGE" "SetContent with wider text gives the bar its range" "lclick:4.2,hold:0.3" \
    --want "│w1 0123456789abcdefg│" --want "◀████████░░░░░░░░░░▶" --want "wide"
case_run "$EDGE" "the bar's ▶ arrow scrolls the new text a column" "lclick:4.2,lclick:45.9,hold:0.3" \
    --want "│1 0123456789abcdefgh│" --want "│2 a little wider tha│"
# Right on the focused ScrollPanel scrolls it; ten of them are more than
# enough for the 23 columns. The longest line's end is against the right
# border, the thumb against the ▶.
case_run "$EDGE" "the new text scrolls right to the end of its longest line" "$EDGE_SP,$R10,hold:0.3" \
    --want "│klmnopqrstuvwxyzTAIL│" --want "│the box             │" --want "◀░░░░░░░░░░████████▶"
case_run "$EDGE" "and no further, by the keyboard" "$EDGE_SP,$R10,$R10,hold:0.3" \
    --want "│klmnopqrstuvwxyzTAIL│" --want "◀░░░░░░░░░░████████▶" --not "TAIL │"
# By the bar: a click on the track right of the thumb pages (20 columns),
# a second one reaches the end; the ▶ arrow then has nowhere to go.
case_run "$EDGE" "and no further, by the bar" "lclick:4.2,lclick:44.9,lclick:44.9,lclick:45.9,lclick:45.9,lclick:45.9,hold:0.3" \
    --want "│klmnopqrstuvwxyzTAIL│" --want "◀░░░░░░░░░░████████▶" --not "TAIL │"
# "Short" (13,2) then gives it text that fits. The viewport keeps its column
# offset over SetContent — the box used to stay 23 columns to the right of
# two short lines, blank. The offset is brought back and the thumb is gone.
case_run "$EDGE" "shorter content afterwards brings the offset back" "$EDGE_SP,$R10,lclick:13.2,hold:0.3" \
    --want "│s1 short            │" --want "│s2                  │" --want "◀░░░░░░░░░░░░░░░░░░▶" --want "short"
case_run "$EDGE" "content that fits has nothing to scroll" "$EDGE_SP,$R10,lclick:13.2,tab,tab,tab,tab,tab,$R10,lclick:45.9,hold:0.3" \
    --want "│s1 short            │" --want "◀░░░░░░░░░░░░░░░░░░▶"
case_run "$EDGE" "wide content again starts at its first column" "$EDGE_SP,$R10,lclick:13.2,lclick:4.2,hold:0.3" \
    --want "│w1 0123456789abcdefg│" --want "◀████████░░░░░░░░░░▶"

# "AddIn" (24,2) makes the Button dynIn at run time and puts it in pnlBox
# (Widget_SetParent), under the designed btnDesigned; it is at terminal
# 51-62,7. "Off" (33,2) and "On" (42,2) disable and enable the Panel. A
# disabled container's children are drawn faint (SGR 2), the run-time one
# like the designed one: no colour of their own, not reversed.
EDGE_ADD="lclick:24.2"
case_run "$EDGE" "a run-time Button in an enabled Panel is drawn normally" "$EDGE_ADD,hold:0.3" \
    --want "[ Runtime  ]" --want "added" --faint "[ Runtime=no" --faint "[ Designed=no"
case_run "$EDGE" "and takes a click" "$EDGE_ADD,lclick:55.7,hold:0.3" \
    --want "dynIn clicked"
case_run "$EDGE" "disabling the Panel draws its run-time child faint, like the designed one" "$EDGE_ADD,lclick:33.2,hold:0.3,repaint" \
    --want "panel off" --faint "[ Runtime=yes" --faint "Runtime  ]=yes" --faint "[ Designed=yes" \
    --fg "[ Runtime=default" --bg "[ Runtime=default" --rev "[ Runtime=no" \
    --faint "[ Wide=no" --faint "panel off=no"
# The pointer over it does not highlight it, and a click on it does nothing.
case_run "$EDGE" "faint under the pointer too, and it takes no click" "$EDGE_ADD,lclick:33.2,move:55.7,lclick:55.7,hold:0.3,repaint" \
    --want "panel off" --not "dynIn clicked" --faint "[ Runtime=yes" --rev "[ Runtime=no"
# A widget put into a Panel that is already disabled is faint from the start.
case_run "$EDGE" "a child added to a disabled Panel is faint at once" "lclick:33.2,$EDGE_ADD,hold:0.3,repaint" \
    --want "added" --faint "[ Runtime=yes" --faint "[ Designed=yes"
# Enabling the Panel again restores both.
case_run "$EDGE" "enabling the Panel again draws its children normally" "$EDGE_ADD,lclick:33.2,lclick:42.2,hold:0.3,repaint" \
    --want "panel on" --faint "[ Runtime=no" --faint "Runtime  ]=no" --faint "[ Designed=no"
case_run "$EDGE" "and the run-time child takes clicks again" "$EDGE_ADD,lclick:33.2,lclick:42.2,lclick:55.7,hold:0.3" \
    --want "dynIn clicked"

# --- keyup_demo: the KeyUp event ------------------------------------------
# A terminal reports a key's release only under the kitty keyboard protocol.
# A program that defines a KeyUp handler asks for it ("report event types");
# the terminal answers the program's query (CSI ? u) with the flags now in
# force, and from then on sends CSI <code> ; <modifiers> : 3 u when a key
# comes up. --kitty makes the driver such a terminal (it answers the query);
# the release reports are the protocol's own bytes, sent with raw:.
#   1b 5b 39 37 3b 31 3a 33 75         ESC [ 97 ; 1 : 3 u     "a" released
#   1b 5b 31 31 35 3b 35 3a 33 75      ESC [ 115 ; 5 : 3 u    Ctrl+S released
#   1b 5b 39 37 3b 31 3a 31 75         ESC [ 97 ; 1 : 1 u     "a" pressed
#   1b 5b 39 37 3b 31 3a 32 75         ESC [ 97 ; 1 : 2 u     "a" repeating
# Focus: txtType 0, btnAsk 1.
KUP="$WORK/keyup"
build_prog examples/keyup_demo/keyup_demo.dbas "$KUP"
KUP_A="raw:1b5b39373b313a3375"
case_run "$KUP" "a key release runs the focused widget's KeyUp and Form_KeyUp" "hold:0.3,a,$KUP_A,hold:0.3" --kitty \
    --want "input up: a" --want "form up: a (1)"
case_run "$KUP" "every release is one KeyUp" "hold:0.3,a,$KUP_A,a,$KUP_A,hold:0.3" --kitty \
    --want "input up: a" --want "form up: a (2)"
# With the focus on the Button, the TextInput's KeyUp stays quiet; the
# form's still runs, and the key is named as KeyDown names it.
case_run "$KUP" "a widget's KeyUp needs the focus; Form_KeyUp does not" "hold:0.3,tab,raw:1b5b3131353b353a3375,hold:0.3" --kitty \
    --want "input up: -" --want "form up: ctrl+s (1)"
# A press and a repeat reported the protocol's way are not releases.
case_run "$KUP" "a reported press or repeat is not a KeyUp" "hold:0.3,raw:1b5b39373b313a3175,raw:1b5b39373b313a3275,hold:0.3" --kitty \
    --want "input up: -" --want "form up: -"
case_run "$KUP" "KeyUpSupported() is TRUE once the terminal has agreed" "hold:0.3,tab,enter,hold:0.3" --kitty \
    --want "releases: reported by this terminal"
# A terminal without the protocol never answers the query and never reports
# a release: KeyUpSupported() stays FALSE, no KeyUp fires, and the rest of
# the program works as ever (the key still types, Tab and Enter still act).
case_run "$KUP" "without the protocol KeyUpSupported() is FALSE and the program works" "hold:0.3,a,b,tab,enter,hold:0.3" \
    --want "ab" --want "releases: not reported by this terminal" \
    --want "input up: -" --want "form up: -" --alive yes

# --- signal_demo / autosave_demo / overlay_demo: termination signals ---------
# A program with a Form_QueryClose, or with statements in its Form_Close,
# catches SIGINT, SIGTERM and SIGHUP: Form_QueryClose("signal") is asked for
# the first two and may refuse, a hangup is not asked, and Form_Close runs
# before the program ends. signal:NAME sends the signal; hangup closes the
# terminal under the program, as closing its window does. Each case runs in
# a directory of its own, where the program leaves what it did:
# signal_demo appends to signal_demo.log, autosave_demo saves its note in
# autosave_demo.txt.
# case_new <bin> <label> <keys> <assert...> — case_run in a new, empty
# working directory.
case_new() {
    local dir
    dir="$(mktemp -d "$WORK/sig.XXXXXX")"
    case_in "$dir" "$@"
}
SIG="$WORK/signal"; ASAVE="$WORK/autosave"
build_prog examples/signal_demo/signal_demo.dbas "$SIG"
build_prog examples/autosave_demo/autosave_demo.dbas "$ASAVE"
# signal_demo — focus: btnEdit 0, btnSave 1. Enter on btnEdit leaves unsaved
# changes, and Form_QueryClose refuses while there are any.
case_new "$SIG" "SIGTERM: Form_QueryClose(signal) is asked, Form_Close runs, the program ends" "hold:0.3,signal:TERM,hold:0.5" \
    --alive no --file "signal_demo.log=asked signal|closed"
case_new "$SIG" "SIGINT does the same" "hold:0.3,signal:INT,hold:0.5" \
    --alive no --file "signal_demo.log=asked signal|closed"
case_new "$SIG" "Form_QueryClose refuses a SIGTERM: the program runs on" "hold:0.3,enter,signal:TERM,hold:0.5" \
    --alive yes --want "unsaved changes: signal refused, Save first" --file "signal_demo.log=asked signal"
case_new "$SIG" "Form_QueryClose refuses a SIGINT" "hold:0.3,enter,signal:INT,hold:0.5" \
    --alive yes --want "unsaved changes: signal refused, Save first" --file "signal_demo.log=asked signal"
case_new "$SIG" "after a refusal the next SIGTERM is asked again and can end the program" "hold:0.3,enter,signal:TERM,tab,enter,signal:TERM,hold:0.5" \
    --alive no --file "signal_demo.log=asked signal|asked signal|closed"
# A hangup cannot be refused (nobody is left to answer), so it is not asked.
case_new "$SIG" "SIGHUP: not asked, Form_Close runs" "hold:0.3,enter,signal:HUP,hold:0.5" \
    --alive no --file "signal_demo.log=closed, unsaved changes kept"
case_new "$SIG" "the terminal closed under the program: Form_Close runs, once" "hold:0.3,enter,hangup" \
    --alive no --file "signal_demo.log=closed, unsaved changes kept"
# The keyboard's quit is what it was: asked as "key", closed once.
case_new "$SIG" "Esc still asks Form_QueryClose(key) and closes once" "hold:0.3,esc,hold:0.5" \
    --alive no --file "signal_demo.log=asked key|closed"
# autosave_demo has no Form_QueryClose: its Form_Close (which saves the
# note) runs on every one of them.
case_new "$ASAVE" "Form_Close alone: SIGTERM saves" "hold:0.3,term,signal:TERM,hold:0.5" \
    --alive no --file "autosave_demo.txt=term"
case_new "$ASAVE" "Form_Close alone: SIGINT saves" "hold:0.3,int,signal:INT,hold:0.5" \
    --alive no --file "autosave_demo.txt=int"
case_new "$ASAVE" "Form_Close alone: SIGHUP saves" "hold:0.3,hup,signal:HUP,hold:0.5" \
    --alive no --file "autosave_demo.txt=hup"
case_new "$ASAVE" "Form_Close alone: the terminal closing saves" "hold:0.3,gone,hangup" \
    --alive no --file "autosave_demo.txt=gone"
case_new "$ASAVE" "Form_Close alone: Esc saves, as before" "hold:0.3,esc1,esc,hold:0.5" \
    --alive no --file "autosave_demo.txt=esc1"
# What a signal saved is there the next time the program starts.
ASDIR="$WORK/asave2"; mkdir -p "$ASDIR"
case_in "$ASDIR" "$ASAVE" "a note is typed and the program is sent SIGTERM" "hold:0.3,kept,signal:TERM,hold:0.5" \
    --alive no --file "autosave_demo.txt=kept"
case_in "$ASDIR" "$ASAVE" "the next run has the note" "hold:0.5" \
    --want "kept" --want "note restored"
# SIGKILL is the one that cannot be caught, by any program: nothing is saved.
case_new "$ASAVE" "SIGKILL cannot be caught: Form_Close does not run" "hold:0.3,lost,signal:KILL,hold:0.5" \
    --alive no --nofile "autosave_demo.txt"
# Several forms (overlay_demo): every open form's Form_QueryClose is asked.
# frmDraw's refuses the first time it is asked, whatever asks.
case_run "$OV" "several forms: an open form's Form_QueryClose refuses a SIGTERM" "$OVDRAW,signal:TERM,hold:0.5" \
    --alive yes --want "asked (signal): press Esc again"
case_run "$OV" "several forms: the second SIGTERM ends the program" "$OVDRAW,signal:TERM,signal:TERM,hold:0.5" \
    --alive no
case_run "$OV" "several forms: with that form closed nothing refuses" "hold:0.3,signal:TERM,hold:0.5" \
    --alive no

# --- tools_demo: the Tools tab's components (no face, events only) ---------
# Timer, Settings, TcpServer+TcpClient, Process, FileWatcher, UdpSocket (HttpClient is
# left alone: it would need the network). Settings writes under the user's
# config folder, so the run gets a HOME of its own. The buttons are clicked
# (screen rows: Echo 6, Run 8, Touch 15, Ping 19).
TOOLS="$WORK/tools"
build_prog examples/tools_demo/tools_demo.dbas "$TOOLS"
TDIR="$WORK/toolsrun"; mkdir -p "$TDIR/home"
cat > "$WORK/tools.sh" <<WRAP
#!/bin/sh
cd "$TDIR" && HOME="$TDIR/home" XDG_CONFIG_HOME="$TDIR/home/.config" exec "$TOOLS"
WRAP
chmod +x "$WORK/tools.sh"
case_run "$WORK/tools.sh" "Timer ticks the clock; Settings counts the first run" "hold:2.5" \
    --want "Settings: run number 1" --not "Clock: --:--:--"
case_run "$WORK/tools.sh" "Settings remembered the run between starts" "hold:0.5" \
    --want "Settings: run number 2"
case_run "$WORK/tools.sh" "TcpClient talks to the TcpServer: the echo comes back" "hold:0.5,lclick:4.6,hold:1.5" \
    --want "echo: HELLO"
case_run "$WORK/tools.sh" "Process runs a command: each line arrives, then its exit code" "hold:0.5,lclick:4.8,hold:1.5" \
    --want "one" --want "three" --want "Process output: exit 0"
case_run "$WORK/tools.sh" "FileWatcher reports a file written into the folder" "hold:0.5,lclick:4.15,hold:1.5" \
    --want "FileWatcher: changed" --want "touched.txt"
case_run "$WORK/tools.sh" "UdpSocket sends a datagram to another: the answer comes back" "hold:0.5,lclick:4.19,hold:1.5" \
    --want "udp: PING"

# --- netcfg_demo: a NetCfg reads the network setup live -------------------
# Every machine has a loopback interface (lo, lo0, "Loopback ..."), so the
# list cannot be empty; the status line says a reading came in.
NETCFG="$WORK/netcfg"
build_prog examples/netcfg_demo/netcfg_demo.dbas "$NETCFG"
case_run "$NETCFG" "NetCfg fills in the host and its interfaces" "hold:2.5" \
    --want "Host:     $(hostname)" --want "127.0.0.1" --want "interfaces, every 1000 ms" --want "MTU"

# --- ext_demo: a widget and a tool from the project's extensions/ folder ----
# Stepper (an extension widget: its own Render, Key and Click) and Countdown
# (an extension tool: a goroutine whose Tick and Done reach the UI thread).
# Screen rows: Stepper 4 (its left half steps down, its right half up), Go 6.
EXT="$WORK/ext"
build_prog examples/ext_demo/ext_demo.dbas "$EXT"
case_run "$EXT" "an extension widget draws itself from its properties" "hold:1" \
    --want "Seconds: ◀ 3 ▶" --want "Ready"
case_run "$EXT" "an extension widget takes keys when focused and raises its event" "hold:1,tab,up,up,hold:0.3" \
    --want "Seconds: ◀ 5 ▶" --want "Count down from 5"
case_run "$EXT" "an extension widget's helper keeps it between Min and Max" "hold:1,tab,down,down,down,down,hold:0.3" \
    --want "Seconds: ◀ 1 ▶"
case_run "$EXT" "an extension widget gets clicks in its own cells" "hold:1,lclick:22.4,hold:0.3,lclick:4.4,lclick:4.4,hold:0.3" \
    --want "Seconds: ◀ 2 ▶" --want "Count down from 2"
case_run "$EXT" "an extension tool raises its first event" "hold:1,lclick:5.6,hold:1.4" \
    --want "2 left"
case_run "$EXT" "an extension tool raises its second event" "hold:1,lclick:5.6,hold:3.6" \
    --want "Lift-off!"

if [ "$fail" -ne 0 ]; then
    echo "RESULT: FAIL"
    exit 1
fi
echo "RESULT: PASS ($cases cases, $progs programs)"
