#!/bin/bash
# Full verification of the DBasic tree. Run from anywhere:
#
#     tools/verify.sh              everything
#     tools/verify.sh --no-dbtui   skip the DBtui suites (the slowest part)
#     tools/verify.sh --no-wine    skip the Windows runs under Wine
#     tools/verify.sh --windows    also run natively on Windows (from WSL only:
#                                  the Windows builds are started through
#                                  WSL's interop, on the real Windows host)
#
# It builds the compiler from this checkout and uses that build throughout,
# so it tests the source in front of you, not whatever `dbasic` is installed.
#
# What it covers:
#   1. gofmt, go vet and the compiler's own tests (which build and run real
#      programs, feed the compiler damaged input, and try to inject code)
#   2. every example program builds
#   3. the compiler cross-builds for Windows, macOS and Linux/ARM
#   4. under Wine, if installed: the compiler's tests and CLI as Windows
#      binaries, and every end-to-end program built for Windows prints the
#      same output as on Linux
#   5. DBtui: generated code matches the committed examples (golden), the
#      generated programs behave (smoke), and the IDE itself behaves
set -u
export GOWORK=off WINEDEBUG=-all
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$(mktemp -d "${TMPDIR:-/tmp}/dbasic-verify.XXXXXX")"
trap 'rm -rf "$OUT"' EXIT
DBTUI=1; WINE=1; NATIVE=0
for a in "$@"; do case "$a" in --no-dbtui) DBTUI=0;; --no-wine) WINE=0;; --windows) NATIVE=1;; esac; done
fail=0
bad() { echo "   FAIL: $*"; fail=1; }
wine_run() { timeout 300 wine "$@" 2>&1 | grep -v 'wine32 is missing\|multiarch needs\|dpkg --add-architecture\|apt-get install wine32' | tr -d '\r'; }

cd "$ROOT"
echo "== compiler: format, vet, tests"
[ -z "$(gofmt -l pkg cmd)" ] || bad "gofmt: $(gofmt -l pkg cmd | tr '\n' ' ')"
go vet ./pkg/... ./cmd/... || bad "go vet"
go test ./pkg/... ./cmd/... > "$OUT/test.log" 2>&1 || { grep -E '^(--- FAIL|FAIL)' "$OUT/test.log" | sed 's/^/   /'; bad "go test"; }
go build -o "$OUT/dbasic" ./cmd/dbasic && go build -o "$OUT/dbasic-lsp" ./cmd/dbasic-lsp || bad "building the compiler"
export PATH="$OUT:$PATH"
export DBASIC="$OUT/dbasic"

echo "== examples build"
for f in examples/*.dbas; do
    n=$(basename "$f" .dbas); [ "$n" = slice_test ] && continue   # a declarations-only snippet
    dbasic build "$f" -o "$OUT/ex_$n" > "$OUT/ex_$n.log" 2>&1 || bad "$f: $(head -3 "$OUT/ex_$n.log" | tr '\n' ' ')"
done
for f in examples/edit/edit.dbas examples/curl_example/curl_example.dbas examples/termserve/termserve.dbas \
         examples/games/*/*.dbas examples/include/main.dbas examples/FirstProgram/FirstProgram.dbas examples/RaspberryPi/rpi_io.dbas; do
    case "$f" in *_tests.dbas) continue;; esac                    # INCLUDEd by their game, not programs
    n=$(basename "$f" .dbas)
    (cd "$(dirname "$f")" && timeout 900 dbasic build "$(basename "$f")" -o "$OUT/pr_$n" > "$OUT/pr_$n.log" 2>&1) ||
        bad "$f: $(grep -v '^go: \(finding\|found\|downloading\)' "$OUT/pr_$n.log" | head -3 | tr '\n' ' ')"
done
# contacts is a Windows GUI program (lxn/walk): it only builds for Windows.
(cd examples/contacts && timeout 900 dbasic build contacts.dbas --target windows/amd64 -o "$OUT/contacts.exe" > "$OUT/contacts.log" 2>&1) ||
    bad "examples/contacts: $(tail -3 "$OUT/contacts.log" | tr '\n' ' ')"

echo "== cross-builds"
for t in windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/arm64; do
    GOOS=${t%/*} GOARCH=${t#*/} go build -o /dev/null ./cmd/dbasic ./cmd/dbasic-lsp 2>"$OUT/x.log" || bad "compiler for $t: $(head -2 "$OUT/x.log")"
    GOOS=${t%/*} GOARCH=${t#*/} go vet ./pkg/... ./cmd/... 2>"$OUT/x.log" || bad "vet for $t: $(head -2 "$OUT/x.log")"
    dbasic build examples/classic.dbas --target "$t" -o "$OUT/classic_x" > "$OUT/x.log" 2>&1 || bad "classic.dbas for $t: $(tail -2 "$OUT/x.log")"
done

if [ $WINE = 1 ] && command -v wine > /dev/null; then
    echo "== Windows, under Wine"
    for p in lexer parser analyzer formatter preprocessor codegen; do
        GOOS=windows GOARCH=amd64 go test -c -o "$OUT/$p.test.exe" "./pkg/$p" || { bad "building $p tests for windows"; continue; }
        (cd "pkg/$p" && wine_run "$OUT/$p.test.exe" -test.short | tail -1 | grep -q '^PASS$') || bad "$p tests on Windows"
    done
    GOOS=windows GOARCH=amd64 go build -o "$OUT/dbasic.exe" ./cmd/dbasic
    wine_run "$OUT/dbasic.exe" emit examples/hello.dbas | diff -q - <(dbasic emit examples/hello.dbas) > /dev/null || bad "dbasic.exe emit differs from Linux"
    wine_run "$OUT/dbasic.exe" fmt examples/hello.dbas | diff -q - <(dbasic fmt examples/hello.dbas) > /dev/null || bad "dbasic.exe fmt differs from Linux"
    T=pkg/codegen/testdata/run; n_ok=0
    win_case() { # source, base name of its .in/.out
        local n d; n=$(basename "$1" .dbas); d="$OUT/win_$n"; mkdir -p "$d"
        (cd "$(dirname "$1")" && dbasic build "$(basename "$1")" --target windows/amd64 -o "$d/$n.exe" > "$d/build.log" 2>&1) || { bad "$n for windows: $(tail -2 "$d/build.log")"; return; }
        local inp=/dev/null; [ -f "$2.in" ] && inp="$ROOT/$2.in"
        (cd "$d" && wine_run "./$n.exe" < "$inp" > out.txt)
        if diff -q <(tr -d '\r' < "$2.out") "$d/out.txt" > /dev/null; then n_ok=$((n_ok+1)); else bad "$n prints differently on Windows"; fi
    }
    for f in $T/*.dbas; do win_case "$f" "${f%.dbas}"; done
    win_case examples/classic.dbas $T/example_classic
    win_case examples/go_power.dbas $T/example_go_power
    echo "   $n_ok programs match on Windows"

    # A generated full-screen program relaunches itself inside Windows
    # Terminal. Start a real Windows build with a stand-in wt.exe on PATH
    # (it records how it was called) and check the call it receives.
    mkdir -p "$OUT/wtl/bin"
    cat > "$OUT/wtl/fakewt.go" <<'GO'
package main

import (
	"os"
	"strings"
)

func main() {
	os.WriteFile(os.Getenv("FAKEWT_LOG"), []byte(strings.Join(os.Args[1:], "\n")+"\nGUARD="+os.Getenv("DBTUI_IN_TERMINAL")+"\n"), 0o644)
}
GO
    printf 'module fakewt\n\ngo 1.21\n' > "$OUT/wtl/go.mod"
    (cd "$OUT/wtl" && GOOS=windows GOARCH=amd64 go build -o bin/wt.exe .) || bad "building the stand-in wt.exe"
    (cd "$ROOT/examples/DBtui/examples/quit_demo" && dbasic build quit_demo.dbas --target windows/amd64 -o "$OUT/wtl/quit_demo.exe" > "$OUT/wtl/build.log" 2>&1) || bad "quit_demo for windows"
    printf '@echo off\r\nset PATH=%s;%%PATH%%\r\nset FAKEWT_LOG=%s\r\nquit_demo.exe one "two words" semi;colon\r\n' \
        "$(winepath -w "$OUT/wtl/bin")" "$(winepath -w "$OUT/wtl/log.txt")" > "$OUT/wtl/go.bat"
    (cd "$OUT/wtl" && env -u WT_SESSION timeout 60 wine cmd /c go.bat > /dev/null 2>&1 < /dev/null; sleep 2)
    got="$(tr -d '\r' < "$OUT/wtl/log.txt" 2>/dev/null | tr '\n' '|')"
    case "$got" in
        "--size|43,6|--title|Quit?|-d|"*"|"*"quit_demo.exe|one|two words|semi\;colon|GUARD=1|") echo "   Windows Terminal relaunch: correct command line" ;;
        *) bad "Windows Terminal relaunch called wt.exe with: $got" ;;
    esac
    rm -f "$OUT/wtl/log.txt"
    (cd "$OUT/wtl" && WT_SESSION=already-inside timeout 30 wine cmd /c go.bat > /dev/null 2>&1 < /dev/null; sleep 1)
    [ ! -f "$OUT/wtl/log.txt" ] || bad "relaunched although already inside Windows Terminal"
else
    echo "== Windows runs skipped (no wine, or --no-wine)"
fi

if [ $NATIVE = 1 ] && command -v cmd.exe > /dev/null; then
    echo "== Windows, natively: $(cmd.exe /c ver 2>/dev/null | tr -d '\r' | tail -1)"
    for p in lexer parser analyzer formatter preprocessor codegen; do
        GOOS=windows GOARCH=amd64 go test -c -o "$OUT/n_$p.test.exe" "./pkg/$p" || { bad "building $p tests for windows"; continue; }
        # With Go installed on the Windows side the tests that build and
        # run programs run too; without it they are skipped (-test.short).
        short=-test.short; (cd /tmp && cmd.exe /c "go version" > /dev/null 2>&1) && short=-test.v=false
        (cd "pkg/$p" && timeout 900 "$OUT/n_$p.test.exe" $short 2>&1 | tr -d '\r' | tail -1 | grep -q '^PASS$') || bad "$p tests on real Windows"
    done
    # Run the programs from a real Windows folder (cmd.exe objects to being
    # started in a WSL path), removed again afterwards.
    WTMP="$(wslpath "$(cmd.exe /c 'echo %TEMP%' 2>/dev/null | tr -d '\r')")/dbasic-verify-$$"
    mkdir -p "$WTMP"; T=pkg/codegen/testdata/run; n_ok=0
    native_case() { # source, base name of its .in/.out
        local n d; n=$(basename "$1" .dbas); d="$WTMP/$n"; mkdir -p "$d"
        (cd "$(dirname "$1")" && dbasic build "$(basename "$1")" --target windows/amd64 -o "$OUT/n_$n.exe" > "$OUT/n_$n.log" 2>&1) || { bad "$n for windows"; return; }
        cp "$OUT/n_$n.exe" "$d/$n.exe"
        local inp=/dev/null; [ -f "$2.in" ] && inp="$ROOT/$2.in"
        (cd "$d" && timeout 120 "./$n.exe" < "$inp" 2>&1 | tr -d '\r' > "$OUT/n_$n.out")
        if diff -q <(tr -d '\r' < "$2.out") "$OUT/n_$n.out" > /dev/null; then n_ok=$((n_ok+1)); else bad "$n prints differently on real Windows"; fi
    }
    for f in $T/*.dbas; do native_case "$f" "${f%.dbas}"; done
    native_case examples/classic.dbas $T/example_classic
    native_case examples/go_power.dbas $T/example_go_power
    echo "   $n_ok programs match on real Windows"

    # A generated TUI program must run its close hooks and end when Windows
    # interrupts it — also when its input is not a console, where Bubble Tea
    # cannot stop its reader and the program has to end itself. (Console
    # programs only: nothing here opens a window.)
    if GOOS=windows GOARCH=amd64 go build -o "$WTMP/winsig.exe" ./tools/winsig; then
        (cd examples/DBtui/examples/signal_demo && dbasic build signal_demo.dbas --target windows/amd64 -o "$WTMP/signal_demo.exe" > "$OUT/n_sig.log" 2>&1) || bad "signal_demo for windows"
        for mode in "" -noconsole; do
            rm -f "$WTMP/signal_demo.log"
            got="$(cd "$WTMP" && WT_SESSION=x WSLENV=WT_SESSION timeout 60 ./winsig.exe $mode ./signal_demo.exe signal_demo.log 2>/dev/null | tr -d '\r' | grep -a 'exited after\|STILL\|signal_demo.log')"
            case "$got" in
                *'exited after the signal'*'asked signal\nclosed'*) ;;
                *) bad "close hooks on a Windows interrupt (${mode:-console}): $got" ;;
            esac
        done
        echo "   close hooks run and the program ends on a Windows interrupt"
    else
        bad "building tools/winsig"
    fi

    # (The Windows Terminal relaunch is checked under Wine with a stand-in
    # wt.exe. It is deliberately NOT started here against the real Windows
    # Terminal: that opens a window on the desktop of whoever is using the
    # machine.)
    (cd /tmp && rm -rf "$WTMP")
fi

if [ $DBTUI = 1 ]; then
    cd "$ROOT/examples/DBtui"
    for suite in codegen_golden smoke_widgets smoke_ide; do
        [ -f test/$suite.sh ] || continue
        echo "== DBtui $suite"
        bash test/$suite.sh > "$OUT/$suite.log" 2>&1 || { grep -E 'FAIL' "$OUT/$suite.log" | head -8 | sed 's/^/   /'; bad "DBtui $suite"; }
        grep -E '^RESULT' "$OUT/$suite.log" | sed 's/^/   /'
    done
fi

echo
[ $fail = 0 ] && echo "ALL GREEN" || echo "SOMETHING FAILED"
exit $fail
