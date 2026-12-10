#!/usr/bin/env bash
# =========================================================================
# smoke_ide.sh — runtime smoke tests for the DBtui IDE itself.
#
# codegen_golden.sh and smoke_widgets.sh cover what the IDE GENERATES. This
# drives the IDE's own UI the same way (vtdrive.py: a pty + the pyte VT100
# emulator, 100x40): Help > About, the Tools tab, the replace walk, the
# New Form confirmation and what a second form does to a project, the
# designer's colour preview, TabStrip pages and file Dialogs, the Parent
# property's validation, Run > Clear Output, the Menu Editor, container
# drags, form removal / rename and per-form names, the project tree's folder
# markers, the find switches, the scope-aware outline and Rename Symbol.
#
# The IDE restores its session from ~/.dbtui-state.json and works on the
# files in its working directory, so every case starts it through a wrapper
# that points HOME and the working directory at a fresh scratch tree (never
# the repo). A fresh session opens with no tabs.
#
# USAGE:   bash test/smoke_ide.sh
# EXIT:    0 = all pass; non-zero = build broke or a behaviour regressed.
# =========================================================================
set -u

TEST_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$TEST_DIR/.." && pwd)"
cd "$ROOT" || { echo "FATAL: cannot cd to DBtui root"; exit 2; }

DBASIC="${DBASIC:-dbasic}"
DRIVE="$TEST_DIR/vtdrive.py"
# (Under /tmp by name: macOS's own temp folder has a path so long that the
# file names the IDE prints no longer fit on a line of the test screen.)
WORK="$(mktemp -d /tmp/dbtui.XXXXXX)"
trap 'rm -rf "$WORK"' EXIT
BIN="$WORK/dbtui_ide"

if ! python3 -c "import pyte" 2>/dev/null; then
    echo "SKIP: pyte not installed (pip install pyte) — IDE smoke tests skipped"
    exit 0
fi

echo "== build: dbtui.dbas =="
if ! "$DBASIC" build dbtui.dbas -o "$BIN" > "$WORK/build.log" 2>&1; then
    echo "FAIL: IDE did not build"
    tail -20 "$WORK/build.log" | sed 's/^/    /'
    echo "RESULT: FAIL (build)"
    exit 1
fi
echo "  ok"

# The wrapper vtdrive launches: a clean HOME + project directory each time.
# The project directory holds:
#   colors.dbproj   a form with designed colours
#   quit.dbproj     a one-form project, with its partner quit.dbas
#   tabs.dbproj     a form with TabStrip pages
#   fdlg.dbproj     a form with file-picker Dialogs
#   multiform_demo  a project with three forms (its .dbproj and four .dbas)
#   chrome.dbproj   a form with a Menubar and a Panel that has a child
#   notes.dbas      three lines of text for the replace cases
#   $WORK/seed/*    whatever a later section put there (the form-management
#                   cases seed three.dbproj and clash.dbproj that way)
# Files are opened through the Quick Switcher (Ctrl+P, type, Enter): unlike a
# tree click it does not depend on which row happens to be selected.
PROJ="$WORK/proj"
cat > "$WORK/ide.sh" <<WRAP
#!/bin/sh
rm -rf "$WORK/home" "$PROJ"
mkdir -p "$WORK/home" "$PROJ"
cp "$ROOT/examples/colors_demo/colors_demo.dbproj" "$PROJ/colors.dbproj"
cp "$ROOT/examples/quit_demo/quit_demo.dbproj" "$PROJ/quit.dbproj"
cp "$ROOT/examples/quit_demo/quit_demo.dbas" "$PROJ/quit.dbas"
cp "$ROOT/examples/tabs_demo/tabs_demo.dbproj" "$PROJ/tabs.dbproj"
cp "$ROOT/examples/filedlg_demo/filedlg_demo.dbproj" "$PROJ/fdlg.dbproj"
cp "$ROOT"/examples/multiform_demo/multiform_demo* "$PROJ/"
cp "$ROOT/examples/chrome_demo/chrome_demo.dbproj" "$PROJ/chrome.dbproj"
printf 'alpha beta\nbeta gamma\nbeta beta\n' > "$PROJ/notes.dbas"
[ -d "$WORK/seed" ] && cp "$WORK/seed"/* "$PROJ/"
cd "$PROJ" || exit 2
HOME="$WORK/home" DBTUI_EXTENSIONS="$WORK/userext" exec "$BIN"
WRAP
chmod +x "$WORK/ide.sh"
IDE="$WORK/ide.sh"

fail=0
cases=0
# case <label> <keys> <assert...>  — assert tokens pass to vtdrive. Every key
# sequence starts with hold:2 so the IDE has settled before the first key.
case_run() {
    cases=$((cases + 1))
    local label="$1"; shift
    local keys="$1"; shift
    echo "== $label =="
    if python3 "$DRIVE" "$IDE" "hold:2,$keys" "$@"; then :; else fail=1; fi
}

# --- Help ------------------------------------------------------------------
# Help > About (Alt+H opens the menu on its first item) has its own content.
case_run "Help > About shows the About box" "alt+h,enter,hold:1" \
    --want "About DBtui" --want "Written entirely in DBasic" --want "Compiler:" \
    --want "Licence:  MIT" --not "Keybindings"
# F1 is still the keybindings sheet (which now documents the replace walk).
case_run "F1 shows the keybindings" "f1,hold:0.5" \
    --want "DBtui Keybindings" --not "About DBtui"

# --- Status bar: the message comes first ------------------------------------
# A message too long to sit beside every key hint is shown whole; hints are
# dropped from the right to make room (View > Menu Editor with no form open).
case_run "a long status message is shown whole" "alt+v,m,hold:0.5" \
    --want "Menu Editor: open a form first (F7)" --want "F5 Run" --not "^W Close"

# --- Tools tab (right pane; its tab label is on row 2, rows start at row 4) --
# It lists the components with no face (Timer, sockets ...), not shortcuts.
case_run "Tools tab lists the components with no face" "lclick:95.2,hold:0.5" \
    --want "Timer" --want "TcpServer" --want "HttpClient" --want "FileWatcher" \
    --want "Settings" --want "Dialog" --want "UdpSocket" --want "NetCfg" --not "Command Palette" --not "Find in Files"
# A Tool goes on a form: from the code editor a click only says so (Timer is
# the 9th row).
case_run "a Tool clicked in the code editor asks for a form" "lclick:95.2,lclick:90.12,hold:0.5" \
    --want "Tools go on a form: open one with F7, then pick Timer"
# On a short terminal (30 rows: 11 list rows) the Tools list overflows — 10
# tools, a blank and the "open a form" hint — so it gets a scrollbar down its
# right edge (column 99), and the wheel or a click on ▼ scrolls it.
case_run "an overflowing Tools list has a scrollbar" "lclick:95.2,hold:0.5" --size 100x30 \
    --want "▲│" --want "▼│" --want "◆ Dialog" --not "open a form with F7"
case_run "the wheel scrolls the Tools list" "lclick:95.2,hold:0.3,wheeldown:80.8,wheeldown:80.8,hold:0.5" --size 100x30 \
    --want "open a form with F7" --want "◆ UdpSocket" --not "◆ Dialog"
case_run "▼ on the Tools scrollbar scrolls the list" "lclick:95.2,hold:0.3,lclick:99.14,hold:0.5" --size 100x30 \
    --want "open a form with F7" --not "◆ Dialog"
case_run "the wheel scrolls the Tools list back up" "lclick:95.2,hold:0.3,wheeldown:80.8,wheelup:80.8,hold:0.5" --size 100x30 \
    --want "◆ Dialog" --not "open a form with F7"
# The Widgets palette (form designer) has the same scrollbar.
case_run "an overflowing Widgets palette has a scrollbar and scrolls" \
    "ctrl+p,q,u,i,t,.,d,b,p,enter,hold:1.5,wheeldown:80.8,wheeldown:80.8,wheeldown:80.8,wheeldown:80.8,wheeldown:80.8,wheeldown:80.8,wheeldown:80.8,wheeldown:80.8,hold:0.5" --size 100x30 \
    --want "+ Tree" --want "▲│" --want "▼│" --not "+ Button" --not "+ Label"
# The shortcuts the tab used to hold are in the menus.
case_run "View > Command Palette opens it" "alt+v,p,hold:0.5" \
    --want "File: New"
case_run "Edit > Go to Line opens its prompt" "alt+e,g,hold:0.5" \
    --want "Go To Line" --want "Line number:"
case_run "View > Menu Editor needs a form" "alt+v,m,hold:0.5" \
    --want "Menu Editor: open a form"

# --- Replace (F4): find prompt, replace-with prompt, then HOW --------------
OPEN="ctrl+p,n,o,t,e,s,enter,hold:1"
REPL="$OPEN,f4,b,e,t,a,enter,X,Y,enter"
case_run "Replace asks one-by-one or all" "$REPL,hold:0.5" \
    --want "Replace 'beta' with 'XY'" --want "[ One by one ]" --want "[ Replace All ]"
# One by one: the status bar shows the walk's keys and what is left.
case_run "replace walk shows its key hints" "$REPL,enter,hold:0.5" \
    --want "replace 'beta' with 'XY'? (4 left)" --want "Enter Replace" --want "N Skip" \
    --want "A All the rest" --want "Esc Stop"
# Enter replaces the current match and moves to the next one; N skips it.
case_run "replace-next replaces one match, N skips one" "$REPL,enter,enter,n,enter,hold:0.5" \
    --want "alpha XY" --want "beta gamma" --want "XY beta" --want "(1 left)"
# A replaces the current match and every later one, and ends the walk.
case_run "replace walk: A replaces all the rest" "$REPL,enter,n,a,hold:0.5" \
    --want "alpha beta" --want "XY gamma" --want "XY XY" --want "replaced 3"
# Esc stops the walk; the global key hints come back.
case_run "replace walk: Esc stops it" "$REPL,enter,enter,esc,hold:0.5" \
    --want "alpha XY" --want "beta gamma" --want "stopped: 1" --want "F5 Run"
# The other button is the old behaviour: every match at once.
case_run "Replace All still replaces everything" "$REPL,right,enter,hold:0.5" \
    --want "alpha XY" --want "XY gamma" --want "XY XY" --want "replaced 4"

# --- New Form on a saved project: says what multi-form means first ---------
# Open quit.dbproj (its form); File > New Form is the third File item.
FORM="ctrl+p,q,u,i,t,.,d,b,p,enter,hold:1.5,alt+f,down,down,enter,hold:0.5"
# Tools tab in the form designer (quit.dbp is a form): a click puts the Tool
# on the form as a stamp, selected, with its own properties and no resize
# handle (rows: Dialog 4, FileWatcher 5 ... NetCfg 7 ... TcpServer 11, Timer 12, UdpSocket 13).
TQ="ctrl+p,q,u,i,t,.,d,b,p,enter,hold:1.5,lclick:95.2,hold:0.3"
case_run "a Tool clicked in the designer goes on the form" "$TQ,lclick:90.12,hold:0.5" \
    --want "◆ Timer timer1" --want "Kind   Timer" --want "Interval 1000" --want "Enabled yes" --not "◢"
case_run "each Tool has its own properties" "$TQ,lclick:90.11,hold:0.5" \
    --want "◆ TcpServer tcpserver1" --want "Port    7000" --want "Lines   no" --want "Listen  yes"
case_run "the UdpSocket Tool has its own properties" "$TQ,lclick:90.13,hold:0.5" \
    --want "◆ UdpSocket udpsocket1" --want "Port    7001" --want "Host    localhost" --want "ToPort  7001" --want "Open    yes"
case_run "the NetCfg Tool has its own properties" "$TQ,lclick:90.7,hold:0.5" \
    --want "◆ NetCfg netcfg1" --want "Kind   NetCfg" --want "Interval 2000"
case_run "a Tool's property is edited in place" "$TQ,lclick:90.12,hold:0.3,lclick:80.24,hold:0.3,backspace,backspace,backspace,backspace,2,5,0,enter,hold:0.5" \
    --want "Interval 250"
case_run "New Form explains what several forms mean first" "$FORM" \
    --want "Add Form" --want "several forms is still one" --want "frmStart_btnGo_Click" \
    --want "Show<Form>() opens a form" --want "[ Add Form ]" --want "[ Cancel ]"
case_run "New Form > Cancel adds nothing" "$FORM,right,enter,hold:0.5" \
    --want "no form added"
[ ! -e "$PROJ/quit_frmStart.dbas" ] || { echo "  [FAIL] Cancel still copied the .dbas"; fail=1; }
# Add Form: the form is added, and the first form's handlers are carried to
# its new per-form file name.
case_run "New Form > Add Form adds it" "$FORM,enter,hold:1" \
    --want "added form frm2"
cases=$((cases + 1))
echo "== first form's .dbas is carried to its per-form name =="
if [ -f "$PROJ/quit_frmStart.dbas" ] && cmp -s "$PROJ/quit.dbas" "$PROJ/quit_frmStart.dbas" && grep -q '"frm2"' "$PROJ/quit.dbproj"; then
    echo "  [ok  ] quit_frmStart.dbas = quit.dbas, quit.dbproj has frm2"
else
    echo "  [FAIL] expected quit_frmStart.dbas (a copy of quit.dbas) and frm2 in quit.dbproj"
    ls -la "$PROJ" | sed 's/^/    /'
    fail=1
fi

# With two forms the project generates as ONE program: a file per form, the
# first form's handlers renamed into its namespace, and quit.dbas the program
# that joins them. Regenerate the project the last case left behind (frmStart
# + frm2) and build it.
cases=$((cases + 1))
echo "== two forms generate one namespaced program that builds =="
( cd "$PROJ" && "$BIN" gen quit.dbproj > "$WORK/gen2.log" 2>&1 && "$DBASIC" build quit.dbas -o "$WORK/quit2" > "$WORK/quit2.log" 2>&1 )
if [ -x "$WORK/quit2" ] \
   && head -1 "$PROJ/quit.dbas" | grep -q "program of a project with several forms" \
   && grep -q '^INCLUDE "quit_frmStart.dbas"' "$PROJ/quit.dbas" \
   && grep -q '^INCLUDE "quit_frm2.dbas"' "$PROJ/quit.dbas" \
   && grep -q '^SUB frmStart_btnDiscard_Click()' "$PROJ/quit_frmStart.dbas" \
   && ! grep -q '^SUB btnDiscard_Click()' "$PROJ/quit_frmStart.dbas" \
   && grep -q '^SUB frm2_Form_Load()' "$PROJ/quit_frm2.dbas"; then
    echo "  [ok  ] quit.dbas joins quit_frmStart.dbas + quit_frm2.dbas; handlers carry their form's name"
else
    echo "  [FAIL] expected a namespaced two-form program"
    tail -5 "$WORK/gen2.log" "$WORK/quit2.log" 2>/dev/null | sed 's/^/    /'
    grep -n '^SUB ' "$PROJ/quit_frmStart.dbas" 2>/dev/null | tail -8 | sed 's/^/    /'
    fail=1
fi
# ...and the program it builds starts on the first form.
cases=$((cases + 1))
echo "== the two-form program runs its start form =="
if ( cd "$PROJ" && python3 "$DRIVE" "$WORK/quit2" "hold:0.3" --want "Unsaved changes will be lost" --want "[ Discard ]" ); then :; else fail=1; fi

# --- A project with several forms in the IDE -------------------------------
# multiform_demo.dbproj opens with a tab per form; the Window menu (Alt+W)
# names each by its form.
MULTI="ctrl+p,m,u,l,t,i,f,o,r,m,_,d,e,m,o,.,d,b,p,enter,hold:1.5"
case_run "a multi-form project opens a tab per form" "$MULTI,alt+w,hold:0.5" \
    --want "multiform_demo.dbproj:frmDetail" --want "multiform_demo.dbproj:frmAbout" \
    --want "multiform_demo.dbproj:frmMain"
# The start form is the one in front.
case_run "its start form is in front" "$MULTI" \
    --want "Form Designer — frmMain" --want "[ Details... ]"
# The event popup (right-click btnEdit at X=2 Y=4, then GotFocus, its third
# row) writes the handler under the form's name, into that form's file.
case_run "the event popup writes a namespaced handler" "$MULTI,rclick:32.8,hold:0.5,lclick:36.11,hold:1.5" \
    --want "SUB frmMain_btnEdit_GotFocus()" --want "SUB frmMain_btnAbout_Click()"
cases=$((cases + 1))
echo "== the handler is wired in and the project still builds =="
if grep -q 'THEN frmMain_btnEdit_GotFocus()' "$PROJ/multiform_demo_frmMain.dbas" \
   && ( cd "$PROJ" && "$DBASIC" build multiform_demo.dbas -o "$WORK/mf_ev" > "$WORK/mf_ev.log" 2>&1 ); then
    echo "  [ok  ] frmMain_btnEdit_GotFocus is dispatched; multiform_demo.dbas builds"
else
    echo "  [FAIL] handler not wired, or the program no longer builds"
    tail -5 "$WORK/mf_ev.log" 2>/dev/null | sed 's/^/    /'
    fail=1
fi
# KeyUp is in the popup (its seventh row for a Button: Click, DblClick,
# GotFocus, LostFocus, KeyDown, KeyPress, KeyUp), and picking it writes the
# handler with the key it is called with.
case_run "the event popup lists KeyUp" "$MULTI,rclick:32.8,hold:0.5" \
    --want "KeyPress" --want "KeyUp" --want "MouseDown"
case_run "picking KeyUp writes its handler with its real signature" "$MULTI,rclick:32.8,hold:0.5,lclick:36.15,hold:1.5" \
    --want "SUB frmMain_btnEdit_KeyUp(key AS" --want "_ = key"
# Defining the handler is what makes the program ask the terminal for key
# releases: the form's View requests them, its Update dispatches them, the
# program file keeps the terminal's answer for KeyUpSupported().
cases=$((cases + 1))
echo "== the KeyUp handler is wired in, the enhancement requested, and the project builds =="
# (The editor pane cuts the line short on screen; the file has it whole.)
if grep -q '^SUB frmMain_btnEdit_KeyUp(key AS STRING)$' "$PROJ/multiform_demo_frmMain.dbas" \
   && grep -q 'THEN frmMain_btnEdit_KeyUp(krKey)' "$PROJ/multiform_demo_frmMain.dbas" \
   && grep -q 'vw.KeyboardEnhancements.ReportEventTypes = TRUE' "$PROJ/multiform_demo_frmMain.dbas" \
   && grep -q 'frmMain__dbtuiKeyUpOK = ke.SupportsEventTypes()' "$PROJ/multiform_demo.dbas" \
   && ! grep -q 'KeyboardEnhancements' "$PROJ/multiform_demo_frmDetail.dbas" \
   && ( cd "$PROJ" && "$DBASIC" build multiform_demo.dbas -o "$WORK/mf_ku" > "$WORK/mf_ku.log" 2>&1 ); then
    echo "  [ok  ] frmMain_btnEdit_KeyUp is dispatched and requested; multiform_demo.dbas builds"
else
    echo "  [FAIL] KeyUp not wired or not requested, or the program no longer builds"
    tail -5 "$WORK/mf_ku.log" 2>/dev/null | sed 's/^/    /'
    fail=1
fi

# --- Removing and renaming a form; name clashes; F7 / F8 on a form's file --
# The IDE wrapper copies $WORK/seed/* into the project directory. Seeded here:
#   three.dbproj   quit_demo plus two empty forms (frm2, frm3), generated: a
#                  three-form program in which no form uses another
#   clash.dbproj   multiform_demo under another name, with a SUB helper() in
#                  two forms' files and gDetailOpens declared by a form as
#                  well as the shared section (neither is a clash: a form's
#                  own names are private to it), and frmMain_helper declared
#                  by the shared section too (which is one)
SEED="$WORK/seed"
mkdir -p "$SEED"
cp "$ROOT/examples/quit_demo/quit_demo.dbproj" "$SEED/three.dbproj"
cp "$ROOT/examples/quit_demo/quit_demo.dbas" "$SEED/three.dbas"
# ...with a global and a SUB of the user's own, which follow the form into
# its namespace and back out of it.
printf '\nDIM hits AS INTEGER\n\nSUB hit()\n    hits = hits + 1\nEND SUB\n' >> "$SEED/three.dbas"
cp "$SEED/three.dbas" "$WORK/three.orig"
python3 - "$SEED/three.dbproj" <<'PY'
import json, sys
p = json.load(open(sys.argv[1]))
if "Forms" not in p:                      # the legacy one-form shape
    p.setdefault("Name", "frmStart")
    p = {"Name": "three", "StartForm": p["Name"], "Forms": [p]}
for name in ("frm2", "frm3"):
    p["Forms"].append({"Name": name, "Title": name, "Widgets": []})
json.dump(p, open(sys.argv[1], "w"), indent=2)
PY
( cd "$SEED" && "$BIN" gen three.dbproj > "$WORK/seed3.log" 2>&1 ) || { echo "  [FAIL] could not seed three.dbproj"; fail=1; }
# refs.dbproj and blk.dbproj: three.dbproj again, where frm2's code uses frm3.
for stem in refs blk; do
    for f in "$SEED"/three*; do cp "$f" "$SEED/$(basename "$f" | sed "s/^three/$stem/")"; done
    sed -i.bak "s/three_frm/${stem}_frm/g" "$SEED/$stem.dbas" && rm -f "$SEED/$stem.dbas.bak"
done
printf '\nSUB frm2_third()\n    Showfrm3()\n    IF IsOpenfrm3() THEN Closefrm3()\n    frm3_Form_Wake()\nEND SUB\n' >> "$SEED/refs_frm2.dbas"
printf '\nSUB frm2_third()\n    IF IsOpenfrm3() THEN\n        Closefrm3()\n    END IF\nEND SUB\n' >> "$SEED/blk_frm2.dbas"
for stem in refs blk; do
    ( cd "$SEED" && "$BIN" gen $stem.dbproj > "$WORK/seed_$stem.log" 2>&1 ) || { echo "  [FAIL] could not seed $stem.dbproj"; cat "$WORK/seed_$stem.log"; fail=1; }
done
for f in "$ROOT"/examples/multiform_demo/multiform_demo*; do
    cp "$f" "$SEED/$(basename "$f" | sed 's/^multiform_demo/clash/')"
done
printf '\nSUB helper()\nEND SUB\n' >> "$SEED/clash_frmMain.dbas"
printf '\nSUB helper()\nEND SUB\n' >> "$SEED/clash_frmDetail.dbas"
printf '\nCONST gDetailOpens AS INTEGER = 3\n' >> "$SEED/clash_frmAbout.dbas"
# The same project without the real clash, as the user wrote it (own.*): the
# cases on private names generate it afresh.
mkdir -p "$WORK/own0"
for f in "$SEED"/clash*; do cp "$f" "$WORK/own0/$(basename "$f" | sed 's/^clash/own/')"; done
printf '\nSUB frmMain_helper()\nEND SUB\n' >> "$SEED/clash.dbas"
# Generated once here (gen fails on the clash, having written the files), so
# that the cases know the line each declaration is on.
( cd "$SEED" && "$BIN" gen clash.dbproj > /dev/null 2>&1 )
line_of() { grep -n "$1" "$SEED/$2" | head -1 | cut -d: -f1; }
CL_MAIN="clash_frmMain.dbas:$(line_of '^SUB frmMain_helper()' clash_frmMain.dbas): SUB frmMain_helper()"
CL_PROG="clash.dbas:$(line_of '^SUB frmMain_helper()' clash.dbas): SUB frmMain_helper()"

# check <label> <command...> — a case that is a shell test, not a screen.
check() {
    cases=$((cases + 1))
    local label="$1"; shift
    echo "== $label =="
    if "$@"; then echo "  [ok  ] $label"; else echo "  [FAIL] $label"; ls "$PROJ" | sed 's/^/    /'; fail=1; fi
}
BS4="backspace,backspace,backspace,backspace"
BS9="$BS4,$BS4,backspace"
# The Window menu lists the tabs in the order they were opened: the other
# forms first, the start form last (and in front). Alt+W, Enter brings the
# first one to the front. File > Remove Form is the 4th File item, Rename
# Form the 5th. (Once the Output pane has opened, the emulator's picture of
# the panes ABOVE it is no longer reliable — bubbletea scrolls a region and
# pyte does not implement that — so these cases read the Output pane and
# the files on disk.)
FRONT1="alt+w,enter,hold:0.5"
REMOVE="alt+f,down,down,down,enter,hold:0.5"
RENAME="alt+f,down,down,down,down,enter,hold:0.5"

# Rename: frmDetail (brought to the front) becomes frmInfo.
case_run "Rename Form renames a form of a multi-form project" "$MULTI,$FRONT1,$RENAME,$BS9,f,r,m,I,n,f,o,enter,hold:1.5" \
    --want "[rename form] frmDetail -> frmInfo in multiform_demo.dbproj" \
    --want "multiform_demo_frmDetail.dbas is now multiform_demo_frmInfo.dbas" \
    --want "renamed in 4 file(s)"
renamed_on_disk() {
    [ -f "$PROJ/multiform_demo_frmInfo.dbas" ] && [ ! -e "$PROJ/multiform_demo_frmDetail.dbas" ] \
    && grep -q '^SUB frmInfo_btnOK_Click()' "$PROJ/multiform_demo_frmInfo.dbas" \
    && grep -q '^SUB frmInfo_Form_Load()' "$PROJ/multiform_demo_frmInfo.dbas" \
    && grep -q '^    ShowfrmInfo()' "$PROJ/multiform_demo_frmMain.dbas" \
    && grep -q '^INCLUDE "multiform_demo_frmInfo.dbas"' "$PROJ/multiform_demo.dbas" \
    && grep -q '"Name": "frmInfo"' "$PROJ/multiform_demo.dbproj" \
    && ! grep -q 'frmDetail' "$PROJ"/multiform_demo*.dbas "$PROJ/multiform_demo.dbproj"
}
check "the form's file, its names and the other files' references follow" renamed_on_disk
renamed_builds() { ( cd "$PROJ" && "$DBASIC" build multiform_demo.dbas -o "$WORK/mf_ren" > "$WORK/mf_ren.log" 2>&1 ) || { tail -5 "$WORK/mf_ren.log"; return 1; }; }
check "the renamed project builds" renamed_builds
# ...and runs: the main form opens the renamed form, which reports back
# through the main form's helper as before.
cases=$((cases + 1))
echo "== the renamed project runs =="
if ( cd "$PROJ" && python3 "$DRIVE" "$WORK/mf_ren" "tab,tab,a,b,tab,enter,hold:0.4,tab,space,tab,tab,h,i,tab,enter,hold:0.4" \
        --want "Main form: several forms" --want "agreed=yes note=hi" --want "details closed" ); then :; else fail=1; fi
# A name another form has, or one that is no identifier, is refused.
case_run "Rename Form refuses a name another form has" "$MULTI,$RENAME,$BS4,A,b,o,u,t,enter,hold:1" \
    --want "'frmAbout' cannot be the form's name" --want "already has a form called frmAbout"
unchanged_multi() { cmp -s "$PROJ/multiform_demo.dbproj" "$ROOT/examples/multiform_demo/multiform_demo.dbproj" && [ -f "$PROJ/multiform_demo_frmMain.dbas" ]; }
check "a refused rename changes nothing" unchanged_multi
case_run "Rename Form refuses a name that is no identifier" "$MULTI,$RENAME,_,x,enter,hold:1" \
    --want "'frmMain_x' cannot be the form's name" --want "letters and digits only"
# One form: a click on the form's Name row in Properties (row 22) renames it;
# no code carries the name, so only the .dbproj changes.
QUIT="ctrl+p,q,u,i,t,.,d,b,p,enter,hold:1.5"
case_run "a one-form project's form is renamed from its Name row" "$QUIT,lclick:80.22,hold:0.5,$BS4,backspace,O,n,l,y,enter,hold:1" \
    --want "[rename form] frmStart -> frmOnly in quit.dbproj" --want "one form: no code carries its name"
one_renamed() {
    grep -q '"StartForm": "frmOnly"' "$PROJ/quit.dbproj" && grep -q '"Name": "frmOnly"' "$PROJ/quit.dbproj" \
    && ( cd "$PROJ" && "$BIN" gen quit.dbproj > /dev/null 2>&1 && "$DBASIC" build quit.dbas -o "$WORK/q_ren" > "$WORK/q_ren.log" 2>&1 )
}
check "it is renamed in the .dbproj and the project builds" one_renamed

# Remove: the confirmation names what will happen — here the start form.
case_run "Remove Form says what it will do" "$MULTI,$REMOVE" \
    --want "Remove form frmMain from the project?" --want "multiform_demo_frmMain.dbas.bak" \
    --want "frmMain is the start form" --want "will start with frmDetail instead" \
    --want "listed in the Output pane" --want "asked whether to comment" \
    --want "[ Remove Form ]" --want "[ Cancel ]"
case_run "Remove Form > Cancel removes nothing" "$MULTI,$REMOVE,right,enter,hold:0.5" \
    --want "no form removed"
check "the project is as it was" unchanged_multi
# Removing the start form: the next form starts the program, the form's file
# is kept as .bak, and the lines of other forms that still use the removed
# form are listed — and a second dialog offers to comment them out.
case_run "removing a form offers to comment out the lines that use it" "$MULTI,$REMOVE,enter,hold:1.5" \
    --want "3 line(s) still use frmMain:" --want "multiform_demo_frmDetail.dbas:" \
    --want "Comment these lines out?" --want "' DBTUI:REMOVED(frmMain)" \
    --want "[ Comment Out ]" --want "[ Leave ]"
# Leave: nothing is changed, and the list is in the Output pane as before.
case_run "removing the start form reports what still uses it" "$MULTI,$REMOVE,enter,hold:1.5,right,enter,hold:0.5" \
    --not "[ Comment Out ]" --not "commented out" --not "DBTUI:REMOVED" \
    --want "[remove form] frmMain removed from multiform_demo.dbproj" \
    --want "frmMain was the start form: the program now starts with frmDetail" \
    --want "kept multiform_demo_frmMain.dbas as multiform_demo_frmMain.dbas.bak" \
    --want "3 line(s) still use the removed form frmMain" \
    --want "multiform_demo_frmDetail.dbas:" --want ": frmMain_lblResult_SetText(" \
    --want ": frmMain_sbar_SetText("
start_removed() {
    [ -f "$PROJ/multiform_demo_frmMain.dbas.bak" ] && [ ! -e "$PROJ/multiform_demo_frmMain.dbas" ] \
    && grep -q '"StartForm": "frmDetail"' "$PROJ/multiform_demo.dbproj" \
    && ! grep -q '"Name": "frmMain"' "$PROJ/multiform_demo.dbproj" \
    && ! grep -q 'INCLUDE "multiform_demo_frmMain.dbas"' "$PROJ/multiform_demo.dbas" \
    && grep -q '^    ShowfrmDetail()$' "$PROJ/multiform_demo.dbas" \
    && grep -q 'program of a project with several forms' "$PROJ/multiform_demo.dbas"
}
check "the form is out of the project, its file kept as .bak" start_removed
refs_left() {
    grep -q '^    frmMain_sbar_SetText("details closed")' "$PROJ/multiform_demo_frmDetail.dbas" \
    && ! grep -q 'DBTUI:REMOVED' "$PROJ"/multiform_demo*.dbas
}
check "Leave left the lines that use the removed form as they were" refs_left
# Comment Out: each line is kept behind the marker, with its indentation; no
# code uses the removed form any more.
case_run "Comment Out comments the lines out and reports them" "$MULTI,$REMOVE,enter,hold:1.5,enter,hold:1" \
    --want "[remove form] commented out 3 line(s) that used frmMain" \
    --want "each now starts with ' DBTUI:REMOVED(frmMain)" \
    --want "multiform_demo_frmDetail.dbas:" --not "[ Comment Out ]" --not "left as they are"
refs_commented() {
    local f="$PROJ/multiform_demo_frmDetail.dbas"
    grep -qxF "    ' DBTUI:REMOVED(frmMain) frmMain_sbar_SetText(\"details closed\")" "$f" \
    && grep -qF "    ' DBTUI:REMOVED(frmMain) frmMain_lblResult_SetText(\"agreed=\" + agreed + \" note=\" + frmDetail_txtNote_Text())" "$f" \
    && grep -qF "    ' DBTUI:REMOVED(frmMain) frmDetail_lblHead_SetText(\"Details for \" + frmMain_txtName_Text())" "$f" \
    && [ "$(grep -c 'DBTUI:REMOVED(frmMain)' "$f")" = 3 ] \
    && ! grep -v "^ *'" "$PROJ"/multiform_demo*.dbas | grep -q 'frmMain'
}
check "the lines are comments now, nothing deleted, and no code uses the form" refs_commented
# refs.dbproj: frm2 opens and closes frm3 on plain lines and on a one-line
# IF. frm3 removed and the offer taken, the two-form program builds and runs.
REFS="ctrl+p,r,e,f,s,.,d,b,p,enter,hold:1.5"
case_run "the offer lists calls of Show / IsOpen / Close" "$REFS,alt+w,down,enter,hold:0.5,$REMOVE,enter,hold:1.5" \
    --want "3 line(s) still use frm3:" --want ": Showfrm3()" --want ": IF IsOpenfrm3() THEN" \
    --want "[ Comment Out ]"
case_run "taking it comments all three out" "$REFS,alt+w,down,enter,hold:0.5,$REMOVE,enter,hold:1.5,enter,hold:1" \
    --want "commented out 3 line(s) that used frm3"
refs_build() {
    grep -qxF "    ' DBTUI:REMOVED(frm3) Showfrm3()" "$PROJ/refs_frm2.dbas" \
    && grep -qxF "    ' DBTUI:REMOVED(frm3) IF IsOpenfrm3() THEN Closefrm3()" "$PROJ/refs_frm2.dbas" \
    && grep -qxF "    ' DBTUI:REMOVED(frm3) frm3_Form_Wake()" "$PROJ/refs_frm2.dbas" \
    && ( cd "$PROJ" && "$DBASIC" build refs.dbas -o "$WORK/refs2" > "$WORK/refs2.log" 2>&1 ) || { tail -5 "$WORK/refs2.log"; return 1; }
}
check "the program without the form builds" refs_build
cases=$((cases + 1))
echo "== ...and runs =="
if ( cd "$PROJ" && python3 "$DRIVE" "$WORK/refs2" "hold:0.3" --want "Unsaved changes will be lost" --want "[ Discard ]" ); then :; else fail=1; fi
# blk.dbproj: frm2 also asks IsOpenfrm3() on a line that opens a block. That
# line is not commented out — its END IF would be left hanging — and is
# listed as left; the plain line inside the block is.
BLK="ctrl+p,b,l,k,.,d,b,p,enter,hold:1.5"
case_run "a line that opens a block is left and said so" "$BLK,alt+w,down,enter,hold:0.5,$REMOVE,enter,hold:1.5,enter,hold:1" \
    --want "commented out 1 line(s) that used frm3" \
    --want "1 line(s) left as they are" --want ": IF IsOpenfrm3() THEN"
blk_left() {
    grep -qxF "    IF IsOpenfrm3() THEN" "$PROJ/blk_frm2.dbas" \
    && grep -qxF "        ' DBTUI:REMOVED(frm3) Closefrm3()" "$PROJ/blk_frm2.dbas" \
    && [ "$(grep -c 'DBTUI:REMOVED' "$PROJ/blk_frm2.dbas")" = 1 ]
}
check "the block line stands, the line inside it is a comment" blk_left
# three.dbproj: remove frm3 (second in the Window menu). Two forms are left:
# still several files, and — nothing used frm3 — it builds and runs.
THREE="ctrl+p,t,h,r,e,e,.,d,b,p,enter,hold:1.5"
case_run "removing one of three forms leaves a two-form project" "$THREE,alt+w,down,enter,hold:0.5,$REMOVE,enter,hold:1.5" \
    --want "[remove form] frm3 removed from three.dbproj" --want "kept three_frm3.dbas as three_frm3.dbas.bak" \
    --not "still use"
two_left() {
    [ -f "$PROJ/three_frm3.dbas.bak" ] && [ ! -e "$PROJ/three_frm3.dbas" ] \
    && [ -f "$PROJ/three_frmStart.dbas" ] && [ -f "$PROJ/three_frm2.dbas" ] \
    && ! grep -q 'frm3' "$PROJ/three.dbas" "$PROJ/three.dbproj" \
    && ( cd "$PROJ" && "$DBASIC" build three.dbas -o "$WORK/three2" > "$WORK/three2.log" 2>&1 )
}
check "its files are right and it builds" two_left
cases=$((cases + 1))
echo "== the two-form project runs =="
if ( cd "$PROJ" && python3 "$DRIVE" "$WORK/three2" "hold:0.3" --want "Unsaved changes will be lost" --want "[ Discard ]" ); then :; else fail=1; fi
# Remove frm2 as well (now first in the Window menu): one form is left, and
# the project goes back to ONE file — the form's code and names exactly as a
# one-form project has them. three.dbas started as a copy of quit_demo.dbas,
# so that is what it must be again, byte for byte.
case_run "removing down to one form returns to the one-file shape" "$THREE,alt+w,down,enter,hold:0.5,$REMOVE,enter,hold:1.5,$FRONT1,$REMOVE,enter,hold:1.5" \
    --want "[remove form] frm2 removed from three.dbproj" \
    --want "kept three_frmStart.dbas as three_frmStart.dbas.bak (its code is now in three.dbas)" \
    --want "three.dbas is the whole program again, names without the frmStart_ prefix"
one_left() {
    [ ! -e "$PROJ/three_frmStart.dbas" ] && [ ! -e "$PROJ/three_frm2.dbas" ] && [ ! -e "$PROJ/three_frm3.dbas" ] \
    && [ -f "$PROJ/three_frmStart.dbas.bak" ] \
    && grep -q '^SUB btnDiscard_Click()' "$PROJ/three.dbas" && ! grep -q 'frmStart_' "$PROJ/three.dbas" \
    && grep -q '^DIM hits AS INTEGER' "$PROJ/three.dbas" && grep -q '^    hits = hits + 1' "$PROJ/three.dbas" \
    && cmp -s "$PROJ/three.dbas" "$WORK/three.orig" \
    && ( cd "$PROJ" && "$DBASIC" build three.dbas -o "$WORK/three1" > "$WORK/three1.log" 2>&1 )
}
check "one file again, identical to the one-form original, and it builds" one_left
cases=$((cases + 1))
echo "== the one-form project runs =="
if ( cd "$PROJ" && python3 "$DRIVE" "$WORK/three1" "hold:0.3" --want "Unsaved changes will be lost" --want "[ Discard ]" ); then :; else fail=1; fi

# A form's own names. What a form's file declares at top level is private to
# the form: generating gives it the form's prefix, declaration and uses.
# own.dbproj has SUB helper() in two forms' files and CONST gDetailOpens in
# a third beside the shared section's DIM gDetailOpens — a clash before, a
# program now.
own_fresh() { rm -rf "$WORK/own" && mkdir -p "$WORK/own" && cp "$WORK/own0"/* "$WORK/own/"; }
own_private() {
    own_fresh || return 1
    ( cd "$WORK/own" && "$BIN" gen own.dbproj > "$WORK/own.log" 2>&1 ) || { cat "$WORK/own.log"; return 1; }
    ! grep -q '\[names\]' "$WORK/own.log" \
    && grep -q '^SUB frmMain_helper()' "$WORK/own/own_frmMain.dbas" \
    && grep -q '^SUB frmDetail_helper()' "$WORK/own/own_frmDetail.dbas" \
    && grep -q '^CONST frmAbout_gDetailOpens AS INTEGER = 3' "$WORK/own/own_frmAbout.dbas" \
    && grep -q '^DIM gDetailOpens AS INTEGER' "$WORK/own/own.dbas" \
    && grep -q 'gDetailOpens = gDetailOpens + 1' "$WORK/own/own_frmDetail.dbas" \
    && ! grep -q '^SUB helper()' "$WORK/own"/own_frm*.dbas
}
check "the same name in two forms' files becomes each form's own" own_private
# The shared section's gDetailOpens is still the one frmDetail counts with,
# and the program builds and runs as multiform_demo does.
own_builds() { ( cd "$WORK/own" && "$DBASIC" build own.dbas -o "$WORK/own_bin" > "$WORK/own_b.log" 2>&1 ) || { tail -5 "$WORK/own_b.log"; return 1; }; }
check "the program with private names builds" own_builds
cases=$((cases + 1))
echo "== ...and runs =="
if ( cd "$WORK/own" && python3 "$DRIVE" "$WORK/own_bin" "tab,tab,a,b,tab,enter,hold:0.4" --want "Details for ab" --want "opened 1 time(s)" ); then :; else fail=1; fi
# Generating again changes nothing: a name that has the prefix is left alone.
own_idempotent() {
    rm -rf "$WORK/own1" && cp -r "$WORK/own" "$WORK/own1" \
    && ( cd "$WORK/own" && "$BIN" gen own.dbproj > /dev/null 2>&1 ) \
    && for f in "$WORK/own"/*.dbas; do cmp -s "$f" "$WORK/own1/$(basename "$f")" || return 1; done
}
check "generating again renames nothing more" own_idempotent
# A use written before the name was private follows it: frmDetail calls
# solo(), which only frmMain declares — it becomes frmMain_solo() in both
# files, and the program builds. A local of that name elsewhere is left.
own_follows() {
    own_fresh || return 1
    printf '\nSUB solo()\nEND SUB\n' >> "$WORK/own/own_frmMain.dbas"
    printf '\nSUB frmDetail_callsSolo()\n    solo()\nEND SUB\n' >> "$WORK/own/own_frmDetail.dbas"
    printf '\nSUB frmAbout_hasItsOwn()\n    DIM solo AS INTEGER = 1\n    _ = solo\nEND SUB\n' >> "$WORK/own/own_frmAbout.dbas"
    ( cd "$WORK/own" && "$BIN" gen own.dbproj > "$WORK/own.log" 2>&1 ) || { cat "$WORK/own.log"; return 1; }
    grep -q '^SUB frmMain_solo()' "$WORK/own/own_frmMain.dbas" \
    && grep -q '^    frmMain_solo()' "$WORK/own/own_frmDetail.dbas" \
    && grep -q '^    DIM solo AS INTEGER = 1' "$WORK/own/own_frmAbout.dbas" \
    && ( cd "$WORK/own" && "$DBASIC" build own.dbas -o "$WORK/own_bin2" > "$WORK/own_b.log" 2>&1 ) || { tail -5 "$WORK/own_b.log"; return 1; }
}
check "a plain use in another form's file follows the one form that declares it" own_follows
# ...but not when two forms declare it: frmAbout's helper() could be either,
# so it is left as written, named, and gen fails.
own_ambiguous() {
    own_fresh || return 1
    printf '\nSUB frmAbout_callsHelper()\n    helper()\nEND SUB\n' >> "$WORK/own/own_frmAbout.dbas"
    ( cd "$WORK/own" && "$BIN" gen own.dbproj > "$WORK/own.log" 2>&1 ) && return 1
    grep -q '^\[names\] own_frmAbout.dbas uses helper, which frmMain and frmDetail each declare for themselves — write frmMain_helper' "$WORK/own.log" \
    && grep -q '^    helper()' "$WORK/own/own_frmAbout.dbas"
}
check "a plain use that two forms could answer is reported, not guessed" own_ambiguous
# The seeded three.dbproj: the one-form project's own global and SUB took
# the first form's prefix when the project got its second form.
carried() {
    grep -q '^DIM frmStart_hits AS INTEGER' "$SEED/three_frmStart.dbas" \
    && grep -q '^SUB frmStart_hit()' "$SEED/three_frmStart.dbas" \
    && grep -q '^    frmStart_hits = frmStart_hits + 1' "$SEED/three_frmStart.dbas"
}
check "a one-form project's own names take the form's prefix with a second form" carried

# Name clashes that are left. A name can still be declared twice: here the
# shared section declares frmMain_helper, the very name frmMain's helper has.
# `dbtui gen` writes the files, names both places, says what to do, and
# fails.
clash_gen() {
    ( cd "$PROJ" && "$BIN" gen clash.dbproj > "$WORK/clash.log" 2>&1 ) && return 1
    grep -q '^\[names\] frmMain_helper is declared 2 times — a name can be declared once. Rename one of them.' "$WORK/clash.log" \
    && grep -qxF "$CL_MAIN" "$WORK/clash.log" && grep -qxF "$CL_PROG" "$WORK/clash.log" \
    && ! grep -q '^\[names\] helper ' "$WORK/clash.log" && ! grep -q '^\[names\] gDetailOpens' "$WORK/clash.log"
}
check "dbtui gen reports a name declared in two files, and fails" clash_gen
# Not a clash: the same local name in two forms' SUBs, even written without
# indentation (a DIM in column 0, but inside a SUB).
no_false_clash() {
    rm -rf "$WORK/nc" && mkdir -p "$WORK/nc" && cp "$SEED"/three* "$WORK/nc/" || return 1
    printf '\nSUB frm2_local()\nDIM i AS INTEGER\ni = 1\n_ = i\nEND SUB\n' >> "$WORK/nc/three_frm2.dbas"
    printf '\nSUB frm3_local()\nDIM i AS INTEGER\ni = 2\n_ = i\nEND SUB\n' >> "$WORK/nc/three_frm3.dbas"
    ( cd "$WORK/nc" && "$BIN" gen three.dbproj > "$WORK/nc.log" 2>&1 \
      && "$DBASIC" build three.dbas -o "$WORK/nc_bin" >> "$WORK/nc.log" 2>&1 ) || { tail -5 "$WORK/nc.log"; return 1; }
}
check "locals of the same name in two forms are no clash" no_false_clash
# In the IDE, F5 regenerates, finds the same and does not build: the Output
# pane has both declarations of each name as file:line.
CLASH="ctrl+p,c,l,a,s,h,.,d,b,p,enter,hold:1.5"
case_run "F5 reports the clash in the Output pane" "$CLASH,f5,hold:1.5" \
    --want "[run] not built — a name is declared more than once" \
    --want "[names] frmMain_helper is declared 2 times" --want "Rename one of them" \
    --want "$CL_MAIN" --want "$CL_PROG"
# F8 (check) says the same instead of the compiler's one-line "duplicate".
case_run "F8 reports the clash too" "$CLASH,f8,hold:1.5" \
    --want "[check FAIL] clash.dbas" --want "[names] frmMain_helper is declared 2 times" \
    --want "$CL_MAIN" --want "$CL_PROG"
rm -f "$SEED"/clash*

# Renaming a WIDGET of one form: frmMain's lblResult (X=2 Y=6: terminal col 32
# row 10) is used by frmDetail's code as frmMain_lblResult_SetText. Its Name
# row (23) is edited in place; Ctrl+S saves the form.
case_run "a widget of a multi-form project is renamed" "$MULTI,lclick:32.10,hold:0.3,lclick:80.23,hold:0.3,$BS9,l,b,l,O,u,t,enter,hold:0.5,ctrl+s,hold:0.8" \
    --want "Name   lblOut"
widget_renamed() {
    grep -q 'frmMain_lblOut_SetText("agreed=' "$PROJ/multiform_demo_frmDetail.dbas" \
    && grep -q 'frmMain_lblOut_SetText(s)' "$PROJ/multiform_demo.dbas" \
    && ! grep -q 'lblResult' "$PROJ"/multiform_demo*.dbas "$PROJ/multiform_demo.dbproj" \
    && ( cd "$PROJ" && "$BIN" gen multiform_demo.dbproj > /dev/null 2>&1 \
         && "$DBASIC" build multiform_demo.dbas -o "$WORK/mf_wren" > "$WORK/mf_wren.log" 2>&1 )
}
check "the other form's file and the shared code follow; the project builds" widget_renamed

# F7 and F8 with a form's own file (multiform_demo_frmDetail.dbas) in front:
# F7 goes to THAT form's designer, not the start form's...
FDET="ctrl+p,d,e,m,o,_,f,r,m,D,e,t,enter,hold:1.5"
case_run "F7 on a form's file opens that form" "$FDET,f7,hold:1" \
    --want "Form Designer — frmDetail" --want "[ ] I agree" --not "[ Details... ]"
# ...and F8 checks the program the file belongs to (the file alone has no
# Main and cannot be checked).
case_run "F8 on a form's file checks the whole program" "$FDET,f8,hold:6" \
    --want "[check OK] $PROJ/multiform_demo.dbas" --not "[check FAIL]" --not "[check OK] $PROJ/multiform_demo_frm"
# F8 with a FORM in front checks the code generated from it — not the
# .dbproj, which is no DBasic at all.
case_run "F8 on a form checks its generated program" "$MULTI,f8,hold:6" \
    --want "[check OK] $PROJ/multiform_demo.dbas" --not "parse error" --not "[check FAIL]"

# The Overlay property (form Properties row 34): a click turns it over, and
# it is saved with the form.
case_run "a form's Overlay property toggles" "$QUIT,lclick:80.34,hold:0.3,ctrl+s,hold:0.8" \
    --want "Overlay yes"
overlay_saved() { grep -q '"Overlay": true' "$PROJ/quit.dbproj"; }
check "Overlay is saved in the .dbproj" overlay_saved

# --- Designer: designed colours are previewed ------------------------------
# colors.dbproj: btnGo is 15 on 27 (005fff), lblInherit takes the form's
# FgColor 250 (bcbcbc).
case_run "designer previews widget + form colours" "ctrl+p,c,o,l,o,r,s,enter,hold:1.5" \
    --fg "Inherits form fg=bcbcbc" --bg "[ Go ]=005fff"

# --- Designer: TabStrip pages ----------------------------------------------
# tabs.dbproj: the canvas starts at terminal col 28 / row 4; tabs is at X=2
# Y=2, so its tab row is terminal row 6 and "Advanced" starts at col 40.
TABS="ctrl+p,t,a,b,s,enter,hold:1.5"
case_run "designer shows only the selected page" "$TABS" \
    --want "[General]" --want "[ Hello ]" --not "[ Apply ]" --not "Fast mode"
case_run "a click on a tab turns the designer's page" "$TABS,lclick:42.6,hold:0.5" \
    --want "[Advanced]" --want "[ Apply ]" --want "[ ] Fast mode" --not "[ Hello ]"
# Selecting a page widget (chkFast, X=4 Y=5) lists its Page under Parent.
case_run "a page widget shows its Page property" "$TABS,lclick:42.6,lclick:34.9,hold:0.5" \
    --want "chkFast" --want "Parent tabs" --want "1 (Advanced)"
# The Page row (29) is edited in place: Backspace, 2, Enter moves chkFast to
# the About page, so it is gone from the Advanced page being shown.
case_run "editing Page moves a widget to another page" "$TABS,lclick:42.6,lclick:34.9,hold:0.3,lclick:80.29,hold:0.3,backspace,2,enter,hold:0.5" \
    --want "[Advanced]" --want "[ Apply ]" --want "2 (About)" --not "[ ] Fast mode"
# With the TabStrip selected (a click on its rule), a widget picked from the
# palette (Label: row 8) lands on the page it is showing.
case_run "a widget added on a TabStrip joins its page" "$TABS,lclick:38.7,lclick:75.8,hold:0.5" \
    --want "label1" --want "Parent tabs" --want "0 (General)"

# --- Designer: the Dialog widget's file kind -------------------------------
# fdlg.dbproj: dlgSave is at X=2 Y=8 (terminal col 32, row 12). Its
# Properties rows: DlgKind (27), Mode (28), StartDir (29), Filter (30).
FDLG="ctrl+p,f,d,l,g,enter,hold:1.5"
case_run "a file Dialog lists its picker properties" "$FDLG,lclick:32.12,hold:0.5" \
    --want "Dialog(save file)" --want "DlgKind file" --want "Mode    save" \
    --want "StartDir (current)" --want "Filter  .txt"
# Mode is a fixed set of values: a click turns it over.
case_run "a click on Mode switches open / save" "$FDLG,lclick:32.12,lclick:75.28,hold:0.5" \
    --want "Mode    open"
# Hidden (row 31) is the picker's hidden files at the start: no | yes. A
# click turns it over, and the project file takes it.
case_run "a file Dialog has a Hidden property, off by default" "$FDLG,lclick:32.12,hold:0.5" \
    --want "Hidden  no"
case_run "a click on Hidden switches no / yes" "$FDLG,lclick:32.12,lclick:75.31,hold:0.3,ctrl+s,hold:0.5" \
    --want "Hidden  yes" --want "Mode    save"
cases=$((cases + 1))
echo "== the Hidden property is saved in the project =="
if python3 - "$PROJ/fdlg.dbproj" <<'PY'
import json, sys
ws = {w["Name"]: w for f in json.load(open(sys.argv[1]))["Forms"] for w in f["Widgets"]}
sys.exit(0 if ws["dlgSave"].get("DialogHidden") is True and not ws["dlgOpen"].get("DialogHidden") else 1)
PY
then echo "  [ok  ] dlgSave has DialogHidden, dlgOpen has not"
else echo "  [FAIL] expected DialogHidden true on dlgSave only"; fail=1
fi
# dlgAll (X=28 Y=7: terminal col 58, row 11) was designed with it on.
case_run "a Dialog designed with Hidden shows yes" "$FDLG,lclick:58.11,hold:0.5" \
    --want "dlgAll" --want "Hidden  yes" --want "Mode    open"

# --- Designer + IDE behaviours that used to be checked by hand -------------
# widget_is <project file> <widget> <field>=<value>... — the saved project
# has those values on that widget (X=7, Parent=tabs, ...).
widget_is() {
    python3 - "$@" <<'PY'
import json, sys
path, name, wants = sys.argv[1], sys.argv[2], sys.argv[3:]
ws = {w["Name"]: w for f in json.load(open(path))["Forms"] for w in f["Widgets"]}
bad = [x for x in wants if str(ws[name].get(x.split("=", 1)[0], "")) != x.split("=", 1)[1]]
for x in bad:
    print("    %s: want %s, have %r" % (name, x, ws[name].get(x.split("=", 1)[0], "")))
sys.exit(1 if bad else 0)
PY
}
# disk_case <label> <project file> <widget> <field>=<value>... [-- <widget> ...]
# — one case: every widget named has its values in the saved project.
disk_case() {
    cases=$((cases + 1))
    local label="$1"; shift
    local file="$1"; shift
    echo "== $label =="
    local ok=1 grp=()
    for a in "$@" --; do
        if [ "$a" = "--" ]; then
            widget_is "$file" "${grp[@]}" || ok=0
            grp=()
        else
            grp+=("$a")
        fi
    done
    if [ "$ok" -eq 1 ]; then echo "  [ok  ] $*"; else echo "  [FAIL] $*"; fail=1; fi
}

# a. Parent validation. chrome.dbproj: lblChild (X=4 Y=3: terminal col 33,
# row 7) is inside panel1; its Parent row is row 27, edited in place (six
# Backspaces clear "panel1"). A refused name leaves the property as it was
# and says why in the status bar (which has room for the start of it).
CHROME="ctrl+p,c,h,r,o,m,e,enter,hold:1.5"
BS6="backspace,backspace,backspace,backspace,backspace,backspace"
PAR="$CHROME,lclick:35.7,hold:0.3,lclick:80.27,hold:0.3,$BS6"
case_run "Parent: a name that is no widget is refused" "$PAR,n,o,p,e,enter,hold:0.4,ctrl+s,hold:0.5" \
    --want "Parent panel1" --not "Parent nope"
disk_case "...and is not stored" "$PROJ/chrome.dbproj" lblChild Parent=panel1
case_run "Parent: it says why" "$PAR,n,o,p,e,enter,hold:0.4" \
    --want "Parent not changed: no Panel or TabStrip named 'nope' on this form"
# menubar1 exists, but is not a container.
case_run "Parent: a widget that is not a container is refused" "$PAR,m,e,n,u,b,a,r,1,enter,hold:0.4" \
    --want "Parent panel1" --want "Parent not changed: no Panel or TabStrip named 'menubar1' on this form" --not "Parent menubar1"
case_run "Parent: the widget itself is refused" "$PAR,l,b,l,C,h,i,l,d,enter,hold:0.4" \
    --want "Parent panel1" --want "Parent not changed: a widget cannot be its own Parent" --not "Parent lblChild"
# tabs.dbproj: pnlAdv is inside tabs, so tabs cannot go inside pnlAdv. tabs
# is selected by a click on its rule; its Parent row (33) is blank.
case_run "Parent: a descendant is refused" "$TABS,lclick:38.7,hold:0.3,lclick:80.33,hold:0.3,p,n,l,A,d,v,enter,hold:0.4,ctrl+s,hold:0.5" \
    --want "Name   tabs" --not "Parent pnlAdv"
disk_case "...and is not stored" "$PROJ/tabs.dbproj" tabs Parent=
case_run "Parent: a descendant says why" "$TABS,lclick:38.7,hold:0.3,lclick:80.33,hold:0.3,p,n,l,A,d,v,enter,hold:0.4" \
    --want "Parent not changed: 'pnlAdv' is already inside tabs"
# btnNext (X=2 Y=12: col 33, row 16) is top-level; its Parent row is row 28.
# A TabStrip is accepted (the widget joins the page it is showing) ...
NEXT="$TABS,lclick:33.16,hold:0.3,lclick:80.28,hold:0.3"
case_run "Parent: a TabStrip is accepted" "$NEXT,t,a,b,s,enter,hold:0.4,ctrl+s,hold:0.5" \
    --want "Name   btnNext" --want "Parent tabs" --want "Page   0 (General)" --not "Parent not changed"
disk_case "...and stored" "$PROJ/tabs.dbproj" btnNext Parent=tabs Page=0
# ... and so is a Panel.
case_run "Parent: a Panel is accepted" "$NEXT,p,n,l,A,d,v,enter,hold:0.4,ctrl+s,hold:0.5" \
    --want "Name   btnNext" --want "Parent pnlAdv" --not "Parent not changed"
disk_case "...and stored" "$PROJ/tabs.dbproj" btnNext Parent=pnlAdv

# b. Run > Clear Output (the third Run item). A failing Check (F8 on
# notes.dbas, which is not a program) fills the Output pane first.
CHECK="$OPEN,f8,hold:4"
case_run "a failing Check fills the Output pane" "$CHECK" \
    --want "Output" --want "[check FAIL]" --want "undefined function: alpha"
case_run "Run > Clear Output empties it" "$CHECK,alt+r,down,down,enter,hold:0.5" \
    --want "Output" --want "alpha beta" --not "[check FAIL]" --not "undefined function" --not "analysis failed"

# c. The Menu Editor on a form that has a Menubar (chrome.dbproj: menubar1,
# File > New, Open, Quit and Edit > Cut, Copy). View > Menu Editor finds the
# Menubar by itself. In the editor (rows: File 20, New 21, Open 22, Quit 23,
# Edit 24; the Caption field is row 14, OK / Cancel row 28) a click on a row
# selects it, a click on Caption edits it.
MENUED="$CHROME,alt+v,m,hold:0.5"
case_run "View > Menu Editor opens on the form's Menubar" "$MENUED" \
    --want "Menu Editor — menubar1" --want "Caption:  File" --want "Name:     mnuFile" \
    --want "Quit" --want "Copy" --want "[ OK ]"
case_run "Menu Editor: an edited caption is saved with OK" "$MENUED,lclick:26.23,lclick:35.14,X,lclick:24.28,hold:0.3,ctrl+s,hold:0.5" \
    --not "Menu Editor — menubar1" --want "File  Edit"
cases=$((cases + 1))
echo "== the edit reached the project file =="
if grep -q '"Caption": "QuitX"' "$PROJ/chrome.dbproj" && ! grep -q '"Caption": "Quit"' "$PROJ/chrome.dbproj"; then
    echo "  [ok  ] chrome.dbproj has QuitX in place of Quit"
else
    echo "  [FAIL] expected the caption QuitX in chrome.dbproj"; fail=1
fi
# Ctrl+E opens it on the selected Menubar (a click on it: col 31, row 4); a
# top-level caption shows on the form as soon as OK is pressed.
case_run "Ctrl+E opens the Menu Editor on the selected Menubar" "$CHROME,lclick:31.4,hold:0.3,ctrl+e,hold:0.5" \
    --want "Menu Editor — menubar1" --want "Caption:  File"
case_run "Menu Editor: OK changes the form" "$CHROME,lclick:31.4,hold:0.3,ctrl+e,hold:0.5,lclick:24.24,lclick:35.14,Z,lclick:24.28,hold:0.5" \
    --want "File  EditZ" --want "Menus File  EditZ" --not "Menu Editor — menubar1"
case_run "Menu Editor: Cancel changes nothing" "$CHROME,lclick:31.4,hold:0.3,ctrl+e,hold:0.5,lclick:24.24,lclick:35.14,Z,lclick:33.28,hold:0.3,ctrl+s,hold:0.5" \
    --want "Menus File  Edit" --not "EditZ" --not "Menu Editor — menubar1"
cases=$((cases + 1))
echo "== a cancelled edit is not in the project file =="
if ! grep -q 'EditZ' "$PROJ/chrome.dbproj"; then echo "  [ok  ] no EditZ in chrome.dbproj"
else echo "  [FAIL] EditZ reached chrome.dbproj"; fail=1
fi

# d. Dragging a container carries what is inside it. panel1 (X=2 Y=2, its
# top border on terminal row 6) dragged 5 right and 3 down: lblChild, inside
# it, moves by the same amount; menubar1 stays.
case_run "dragging a Panel moves it on the canvas" "$CHROME,drag:40.6-45.9,hold:0.3,ctrl+s,hold:0.5" \
    --want "Name   panel1" --want "Pos    7, 5"
disk_case "a dragged Panel takes its children along" "$PROJ/chrome.dbproj" \
    panel1 X=7 Y=5 -- lblChild X=9 Y=6 Parent=panel1 -- menubar1 X=0 Y=0
# tabs (X=2 Y=2, grabbed by its rule on row 7) dragged 3 right and 2 down:
# the widgets of every page move, shown or not, and so does what is inside
# the Panel on one of them; the widgets outside stay.
case_run "dragging a TabStrip moves it on the canvas" "$TABS,drag:38.7-41.9,hold:0.3,ctrl+s,hold:0.5" \
    --want "Name   tabs" --want "Pos    5, 4" --want "[General]"
disk_case "a dragged TabStrip takes every page's widgets along" "$PROJ/tabs.dbproj" \
    tabs X=5 Y=4 -- lblName X=7 Y=7 -- btnHello X=7 Y=9 -- chkFast X=7 Y=7 -- lblAbout X=7 Y=7 \
    -- pnlAdv X=27 Y=6 -- btnInner X=29 Y=8 -- btnNext X=2 Y=12 -- tabs2 X=50 Y=2 -- btnOne X=53 Y=6

# ===========================================================================
# Project tree, find options, scope (a wrapper of their own: the project
# directory here has folders, a word list and a file with nested scopes).
# ===========================================================================
PROJ2="$WORK/proj2"
cat > "$WORK/ide2.sh" <<WRAP
#!/bin/sh
rm -rf "$WORK/home2" "$PROJ2"
mkdir -p "$WORK/home2" "$PROJ2/sub/deep"
printf 'alpha beta\nbeta gamma\nbeta beta\n' > "$PROJ2/notes.dbas"
printf 'cat concat Cat\ncat\n' > "$PROJ2/words.dbas"
printf 'SUB Inner()\nEND SUB\n' > "$PROJ2/sub/inner.dbas"
printf 'x\n' > "$PROJ2/sub/deep/leaf.dbas"
cat > "$PROJ2/scope.dbas" <<'SRC'
DIM total AS INTEGER = 5
CONST limit AS INTEGER = 9

TYPE Box
    DIM total AS INTEGER
    DIM wide AS INTEGER
END TYPE

SUB Alpha(n AS INTEGER)
    DIM total AS INTEGER = n ' total here is local
    PRINT "total", total
END SUB

FUNCTION Beta(k AS INTEGER) AS INTEGER
    DIM i AS INTEGER
    FOR i = 1 TO k
        total = total + i
    NEXT i
    RETURN total + limit
END FUNCTION

SUB Main()
    DIM b AS Box
    b.total = total
    Alpha(total)
    PRINT Beta(3)
END SUB
SRC
cd "$PROJ2" || exit 2
HOME="$WORK/home2" exec "$BIN"
WRAP
chmod +x "$WORK/ide2.sh"
case2() {
    cases=$((cases + 1))
    local label="$1"; shift
    local keys="$1"; shift
    echo "== $label =="
    if python3 "$DRIVE" "$WORK/ide2.sh" "hold:2,$keys" "$@"; then :; else fail=1; fi
}

# --- Project tree: a folder's marker toggles it on the first click ---------
# The tree starts as  proj/ (row 3) / ▸ sub (row 4, selected) / files. A
# folder at depth d has its marker in column 3 + 2d (1-based: sub 5, deep 7).
# `repaint` redraws on a cleared emulator: pyte keeps cells of rows that
# moved when the tree grows or shrinks.
EXPSUB="lclick:5.4,hold:0.3"
case2 "a click on a folder's marker expands it at once" "$EXPSUB,lclick:7.5,hold:0.3,repaint,hold:0.5" \
    --want "▾ deep" --want "leaf.dbas"
case2 "a second click on the marker collapses it again" "$EXPSUB,lclick:7.5,hold:0.3,lclick:7.5,hold:0.3,repaint,hold:0.5" \
    --want "▸ deep" --not "leaf.dbas" --want "inner.dbas"
# A click on the folder's name still only selects it; the second one toggles.
case2 "a click on a folder's name only selects it" "$EXPSUB,lclick:10.5,hold:0.3,repaint,hold:0.5" \
    --want "▸ deep" --not "leaf.dbas"
case2 "a second click on the name toggles it" "$EXPSUB,lclick:10.5,hold:0.3,lclick:10.5,hold:0.3,repaint,hold:0.5" \
    --want "▾ deep" --want "leaf.dbas"
# A file: the first click selects, the second opens (its tab appears).
case2 "a click on a file selects it without opening" "lclick:9.5,hold:0.5" \
    --want "notes.dbas" --not "notes.dbas ✕"
case2 "a second click on the file opens it" "lclick:9.5,hold:0.3,lclick:9.5,hold:0.8" \
    --want "notes.dbas ✕" --want "alpha beta"

# --- Find / Replace: match case, whole word, regular expression ------------
ONOTES="ctrl+p,n,o,t,e,s,enter,hold:1"
OWORDS="ctrl+p,w,o,r,d,s,enter,hold:1"
case2 "the find prompt shows its switches" "$ONOTES,ctrl+f,hold:0.5" \
    --want "[x] Case F6  [ ] Word F7  [ ] Regex F8"
case2 "F6 / F7 / F8 flip the switches" "$ONOTES,ctrl+f,f6,f7,f8,hold:0.5" \
    --want "[ ] Case F6  [x] Word F7  [x] Regex F8"
case2 "Alt+R flips Regex too, and the typed text stays" "$ONOTES,ctrl+f,g,a,alt+r,m,hold:0.5" \
    --want "[x] Case F6  [ ] Word F7  [x] Regex F8" --want "> gam"
# Plain text: a dot is a dot.
case2 "plain text takes the pattern literally" "$ONOTES,f4,b,.,t,a,enter,X,enter,right,enter,hold:0.5" \
    --want "no matches: b.ta" --want "alpha beta"
# Regex: the same pattern matches, and \$1 in the replacement is the group.
case2 "a regular expression matches" "$ONOTES,f4,f8,b,.,t,a,enter,X,enter,right,enter,hold:0.5" \
    --want "replaced 4 occurrence(s)" --want "alpha X" --want "X gamma" --want "X X"
case2 "\$1 in the replacement is the first group" "$ONOTES,f4,f8,b,(,e,+,),t,a,enter,<,\$,1,>,enter,right,enter,hold:0.5" \
    --want "alpha <e>" --want "<e> gamma" --want "<e> <e>" --want "replaced 4 occurrence(s)"
case2 "in plain text \$1 is just text" "$ONOTES,f4,g,a,m,m,a,enter,\$,1,enter,right,enter,hold:0.5" \
    --want "beta \$1" --want "replaced 1 occurrence(s)"
# The walk uses the same pattern: one match replaced, the rest counted.
case2 "the replace walk follows a regular expression" "$ONOTES,f4,f8,(,b,),e,t,a,enter,\$,1,\$,1,enter,enter,enter,hold:0.5" \
    --want "alpha bb" --want "beta gamma" --want "(3 left)"
# A pattern that does not compile is reported and the prompt asks again.
case2 "a bad pattern is reported, not run" "$ONOTES,f4,f8,(,enter,hold:0.5" \
    --want "bad pattern: missing closing )" --want "[x] Regex F8" --want "> (" --not "Replace with:"
case2 "Find reports a bad pattern too" "$ONOTES,ctrl+f,f8,[,enter,hold:0.5" \
    --want "bad pattern: missing closing ]" --want "> ["
# Whole word: "cat" inside "concat" is not a match; case still counts ...
case2 "whole word skips the word inside a word" "$OWORDS,f4,f7,c,a,t,enter,X,enter,right,enter,hold:0.5" \
    --want "X concat Cat" --want "replaced 2 occurrence(s)"
# ... until Case is switched off.
case2 "with Case off, Cat matches cat" "$OWORDS,f4,f6,f7,c,a,t,enter,X,enter,right,enter,hold:0.5" \
    --want "X concat X" --want "replaced 3 occurrence(s)"
case2 "without the switches cat matches inside concat" "$OWORDS,f4,c,a,t,enter,X,enter,right,enter,hold:0.5" \
    --want "X conX Cat" --want "replaced 3 occurrence(s)"
# Find puts the cursor on the match (line 2, column 6 of notes.dbas).
case2 "Find with a regular expression moves the cursor" "$ONOTES,ctrl+f,f8,g,a,m,+,enter,hold:0.5" \
    --want "found 'gam+' (F3 = next)" --want "Ln 2 Col 6"
# The Alt chords do what the function keys do (a terminal sends Alt+letter as
# ESC followed by the letter). Alt+W and Alt+R are also the Window and Run
# menus' mnemonics: inside the prompt they are the switches.
case2 "Alt+C flips Case" "$ONOTES,ctrl+f,alt+c,hold:0.5" \
    --want "[ ] Case F6  [ ] Word F7  [ ] Regex F8"
case2 "Alt+W flips Word, and opens no menu" "$ONOTES,ctrl+f,alt+w,hold:0.5" \
    --want "[x] Case F6  [x] Word F7  [ ] Regex F8" --want "Find:"
case2 "a second Alt+W flips it back" "$ONOTES,ctrl+f,alt+w,alt+w,hold:0.5" \
    --want "[x] Case F6  [ ] Word F7  [ ] Regex F8"
case2 "Alt+C, Alt+W and Alt+R between typed letters leave the text alone" "$ONOTES,ctrl+f,b,alt+c,e,alt+w,t,alt+r,a,hold:0.5" \
    --want "[ ] Case F6  [x] Word F7  [x] Regex F8" --want "> beta"
# What they switch is what the search then does, as with F6 / F7 / F8 above.
case2 "Alt+W in Replace: whole word skips the word inside a word" "$OWORDS,f4,alt+w,c,a,t,enter,X,enter,right,enter,hold:0.5" \
    --want "X concat Cat" --want "replaced 2 occurrence(s)"
case2 "Alt+C and Alt+W in Replace: Cat matches cat" "$OWORDS,f4,alt+c,alt+w,c,a,t,enter,X,enter,right,enter,hold:0.5" \
    --want "X concat X" --want "replaced 3 occurrence(s)"
case2 "Alt+R in Replace: a regular expression matches" "$ONOTES,f4,alt+r,b,.,t,a,enter,X,enter,right,enter,hold:0.5" \
    --want "replaced 4 occurrence(s)" --want "alpha X" --want "X gamma" --want "X X"
# Find in Files (Edit menu) has the switches; it ignores case
# unless Case is on.
FIF="alt+e,i,hold:0.5"
case2 "Find in Files shows the switches, Case off" "$FIF" \
    --want "Search:" --want "[ ] Case F6  [ ] Word F7  [ ] Regex F8"
case2 "Find in Files takes a regular expression" "$FIF,f8,g,a,m,+,a,\$,enter,hold:1" \
    --want "[find] 'gam+a\$' — 1 hit(s)" --want "notes.dbas:2: beta gamma"
case2 "Find in Files ignores case by default" "$FIF,G,A,M,M,A,enter,hold:1" \
    --want "[find] 'GAMMA' — 1 hit(s)"
case2 "Find in Files with Case on does not" "$FIF,f6,G,A,M,M,A,enter,hold:1" \
    --want "[find] 'GAMMA' — 0 hit(s)"
case2 "Alt+C / Alt+W / Alt+R flip Find in Files' switches" "$FIF,alt+c,alt+w,alt+r,hold:0.5" \
    --want "Search:" --want "[x] Case F6  [x] Word F7  [x] Regex F8"
case2 "Find in Files with Alt+C does not ignore case" "$FIF,alt+c,G,A,M,M,A,enter,hold:1" \
    --want "[find] 'GAMMA' — 0 hit(s)"
case2 "Find in Files with Alt+R takes a regular expression" "$FIF,alt+r,g,a,m,+,a,\$,enter,hold:1" \
    --want "[find] 'gam+a\$' — 1 hit(s)" --want "notes.dbas:2: beta gamma"
case2 "Find in Files with Alt+W matches whole words only" "$FIF,alt+w,g,a,m,enter,hold:1" \
    --want "[find] 'gam' — 0 hit(s)"

# --- Scope: the outline and Rename Symbol (F2) -----------------------------
# scope.dbas has a top-level `total`, a field `total` in TYPE Box, a local
# `total` in SUB Alpha (lines 9-12) and uses of the top-level one in Beta
# and Main.
OSCOPE="ctrl+p,s,c,o,p,e,enter,hold:1"
case2 "the outline lists top-level declarations" "$OSCOPE" \
    --want "V  total" --want "C  limit" --want "T  Box" --want "S  Alpha" --want "F  Beta" \
    --not "p  n" --not "l  i"
case2 "the outline shows the names of the routine the cursor is in" "$OSCOPE,ctrl+g,1,1,enter,hold:0.5" \
    --want "S  Alpha" --want "p  n" --want "l  total" --want "In     SUB Alpha" --not "l  i"
case2 "a TYPE under the cursor shows its fields" "$OSCOPE,ctrl+g,5,enter,hold:0.5" \
    --want "f  total" --want "f  wide" --want "In     TYPE Box"
# Line 13 is after END SUB: no routine, so no nested names.
case2 "between two routines is top-level" "$OSCOPE,ctrl+g,1,3,enter,hold:0.5" \
    --want "In     (top-level)" --not "p  n"
# F2 on the local (line 11, cursor at the end of "total").
RNLOCAL="$OSCOPE,ctrl+g,1,1,enter,hold:0.3,end,f2,hold:0.4"
BS5="backspace,backspace,backspace,backspace,backspace"
case2 "F2 on a local says how far the rename reaches" "$RNLOCAL" \
    --want "Rename Symbol" --want "Rename 'total', local to SUB Alpha" --want "> total"
case2 "a local is renamed inside its routine only" "$RNLOCAL,$BS5,s,u,m,enter,hold:0.5" \
    --want "renamed total to sum: 2 in SUB Alpha" \
    --want "DIM sum AS INTEGER = n ' total" --want "PRINT \"total\", sum" \
    --want "DIM total AS INTEGER = 5" --want "total = total + i" --want "Alpha(total)"
# F2 on the top-level name (line 1, in "total"): the whole file, except the
# routine and the TYPE that declare a `total` of their own, and the member.
RNTOP="$OSCOPE,ctrl+g,1,enter,hold:0.3,right,right,right,right,right,f2,hold:0.4"
case2 "F2 on a top-level name says whole file" "$RNTOP" \
    --want "Rename 'total' in the whole file"
case2 "a top-level name is renamed everywhere but where it is shadowed" "$RNTOP,$BS5,a,l,l,enter,hold:0.5" \
    --want "renamed total to all: 6 in this file; 2 block(s) keep their own" \
    --want "DIM all AS INTEGER = 5" --want "all = all + i" --want "RETURN all + limit" \
    --want "b.total = all" --want "Alpha(all)" \
    --want "DIM total AS INTEGER = n" --want "PRINT \"total\", total" --want "    DIM total AS INTEGER"
# A parameter (line 16, cursor after "k") is renamed in its declaration too.
case2 "a parameter is renamed with its uses" "$OSCOPE,ctrl+g,1,6,enter,hold:0.3,end,f2,hold:0.4,backspace,t,o,p,enter,hold:0.5" \
    --want "renamed k to top: 2 in FUNCTION Beta" --want "FUNCTION Beta(top AS INTEGER)" --want "FOR i = 1 TO top"
# Refusals: a name already in use there, a member, a keyword.
case2 "a name already used in the scope is refused" "$RNLOCAL,$BS5,n,enter,hold:0.5" \
    --want "rename: n is already used in SUB Alpha (line 9)" --want "PRINT \"total\", total"
case2 "a member is not renamed" "$OSCOPE,ctrl+g,2,4,enter,hold:0.3,end,left,left,left,left,left,left,left,left,left,f2,hold:0.5" \
    --want "rename: .total is a member" --not "Rename Symbol"
case2 "a keyword is not renamed" "$OSCOPE,ctrl+g,1,enter,hold:0.3,f2,hold:0.5" \
    --want "rename: DIM is a keyword" --not "Rename Symbol"

# --- Extensions: widgets and tools a user writes (EXTENSIONS.md) -----------
# The IDE's wrapper points DBTUI_EXTENSIONS at $WORK/userext, which is empty
# except here, so a user's own installed extensions never change a case.
# First the command line: dbtui ext new / check / install / list / remove.
ext_cli() {
    cases=$((cases + 1))
    local label="$1"; shift
    local want="$1"; shift
    local code="$1"; shift
    echo "== ext: $label =="
    local got rc
    got="$(cd "$WORK/extcli" && DBTUI_EXTENSIONS="$WORK/userext" "$BIN" ext "$@" 2>&1)"; rc=$?
    if [ "$rc" -ne "$code" ]; then
        echo "  [FAIL] exit $rc, want $code: $got"; fail=1
    elif ! printf '%s' "$got" | grep -qF -- "$want"; then
        echo "  [FAIL] want '$want' in: $got"; fail=1
    else
        echo "  [ok  ] $want"
    fi
}
rm -rf "$WORK/extcli" "$WORK/userext"; mkdir -p "$WORK/extcli"
ext_cli "nothing installed" "no extensions installed" 0 list
ext_cli "new widget scaffold" "wrote Gizmo/Gizmo.dbext" 0 new widget Gizmo
ext_cli "new tool scaffold" "wrote Beeper/Beeper.dbext" 0 new tool Beeper
ext_cli "a scaffold is never overwritten" "not overwriting" 1 new widget Gizmo
ext_cli "a built-in kind's name is refused" "one of DBtui's own" 1 new widget Button
ext_cli "the scaffold passes check" "ok: widget Gizmo (1 properties, 1 events)" 0 check Gizmo
ext_cli "install copies it into the user folder" "installed widget Gizmo" 0 install Gizmo
ext_cli "install into a project" "installed tool Beeper in p/extensions/Beeper" 0 install Beeper --project p
ext_cli "list shows it" "Gizmo            widget 0.1.0" 0 list
ext_cli "remove takes it away" "removed Gizmo" 0 remove Gizmo
ext_cli "remove of one not installed" "no extension Gizmo" 1 remove Gizmo
# A manifest that would reach the generated code as something other than a
# name or a quoted string is refused. (sed -i.bak, not -i: macOS's sed
# takes the word after -i as the backup suffix.)
sed -i.bak 's/"Name": "Change"/"Name": "Change()\\nEND SUB"/' "$WORK/extcli/Gizmo/Gizmo.dbext" && rm -f "$WORK/extcli/Gizmo/Gizmo.dbext.bak"
ext_cli "an event that is not a name is refused" "an event Name must be a name" 1 check Gizmo
sed -i.bak 's/"Kind": "Beeper"/"Kind": "Beep er"/' "$WORK/extcli/Beeper/Beeper.dbext" && rm -f "$WORK/extcli/Beeper/Beeper.dbext.bak"
ext_cli "a Kind that is not a name is refused" "Kind must be a name" 1 check Beeper
rm -rf "$WORK/userext"
# A project opened without the extensions it was made with: gen warns that
# those kinds are left out of the program (the .dbproj keeps them).
cases=$((cases + 1))
echo "== ext: gen warns about a kind that is not installed =="
mkdir -p "$WORK/extcli/noext" && cp "$ROOT/examples/ext_demo/ext_demo.dbproj" "$ROOT/examples/ext_demo/ext_demo.dbas" "$WORK/extcli/noext/"
got="$(cd "$WORK/extcli/noext" && DBTUI_EXTENSIONS="$WORK/userext" "$BIN" gen ext_demo.dbproj 2>&1)"
if printf '%s' "$got" | grep -qF "not installed, left out of the program: Stepper, Countdown"; then
    echo "  [ok  ] warned"
else
    echo "  [FAIL] no warning in: $got"; fail=1
fi

# Then the IDE, with ext_demo's Stepper and Countdown installed for the
# user: each joins its palette marked ◇ (the Widgets list scrolls to show
# Stepper after Tree), and a Countdown put on a form has its own properties.
mkdir -p "$WORK/userext" && cp -r "$ROOT/examples/ext_demo/extensions/"* "$WORK/userext/"
EXTQ="ctrl+p,q,u,i,t,.,d,b,p,enter,hold:1.5"
case_run "an extension widget joins the Widgets palette" "$EXTQ,wheeldown:80.10,wheeldown:80.10,wheeldown:80.10,wheeldown:80.10,hold:0.5" \
    --want "+ Stepper ◇"
case_run "an extension tool joins the Tools tab" "$EXTQ,lclick:95.2,hold:0.5" \
    --want "◇ Countdown" --want "UdpSocket"
case_run "an extension tool goes on a form with its own properties" "$EXTQ,lclick:95.2,hold:0.3,lclick:90.14,hold:0.5" \
    --want "◆ Countdown countdown1" --want "Kind   Countdown" --want "Seconds" --want "Auto"
rm -rf "$WORK/userext"

if [ "$fail" -ne 0 ]; then
    echo "RESULT: FAIL"
    exit 1
fi
echo "RESULT: PASS ($cases cases)"
