#!/usr/bin/env bash
# real_kitty.sh — the KeyUp event in a REAL terminal.
#
# smoke_widgets.sh proves KeyUp against the driver's own stand-in for a
# kitty-protocol terminal. This runs keyup_demo inside the actual kitty
# terminal (on a virtual X display, so nothing appears on any desktop),
# presses a real key with XTEST, and reads kitty's screen back through its
# remote-control socket. It shows the whole chain — the program's request,
# the terminal's answer, the release report — with nothing simulated.
#
# Needs kitty, Xvfb and xdotool; without them it says so and exits 0
# (exits 1 instead when REQUIRE=1, as CI sets).
set -u
cd "$(dirname "$0")/.."
for t in kitty Xvfb xdotool; do
    if ! command -v "$t" > /dev/null; then
        echo "SKIP: $t is not installed"
        [ "${REQUIRE:-0}" = 1 ] && exit 1
        exit 0
    fi
done
W="$(mktemp -d)"; trap 'kill $KPID $XPID 2>/dev/null; rm -rf "$W"' EXIT
KPID=; XPID=
(cd examples/keyup_demo && GOWORK=off dbasic build keyup_demo.dbas -o "$W/keyup" > "$W/build.log" 2>&1) || { cat "$W/build.log"; echo "RESULT: FAIL (build)"; exit 1; }

# A private X display.
D=99; while [ -e /tmp/.X11-unix/X$D ]; do D=$((D+1)); done
Xvfb :$D -screen 0 1280x800x24 > "$W/xvfb.log" 2>&1 & XPID=$!
export DISPLAY=:$D; unset WAYLAND_DISPLAY
for i in $(seq 50); do [ -e /tmp/.X11-unix/X$D ] && break; sleep 0.1; done

(cd "$W" && LIBGL_ALWAYS_SOFTWARE=1 KITTY_DISABLE_WAYLAND=1 kitty --config NONE \
    -o allow_remote_control=yes -o confirm_os_window_close=0 \
    --listen-on "unix:$W/kt" ./keyup > "$W/kitty.log" 2>&1) & KPID=$!
for i in $(seq 100); do [ -S "$W/kt" ] && break; sleep 0.1; done
[ -S "$W/kt" ] || { cat "$W/kitty.log"; echo "RESULT: FAIL (kitty did not start)"; exit 1; }
screen() { kitty @ --to "unix:$W/kt" get-text 2>/dev/null; }
for i in $(seq 50); do screen | grep -q "form up" && break; sleep 0.2; done

WIN="$(xdotool search --sync --onlyvisible --class kitty | head -1)"
xdotool windowfocus --sync "$WIN" 2>/dev/null || xdotool windowfocus "$WIN"
sleep 0.5
xdotool key a          # a real press and a real release
sleep 1
screen > "$W/after_a.txt"
xdotool key Tab; sleep 0.3; xdotool key Return; sleep 1
screen > "$W/after_ask.txt"

fail=0
want() { # file, text, what
    if grep -qF -- "$2" "$1"; then echo "  [ok  ] $3"; else echo "  [FAIL] $3 — wanted '$2'"; fail=1; fi
}
want "$W/after_a.txt"   "input up: a"   "releasing a key runs the focused widget's KeyUp in kitty"
want "$W/after_a.txt"   "form up: a"    "and Form_KeyUp"
want "$W/after_ask.txt" "releases: reported by this terminal" "KeyUpSupported() is TRUE in kitty"
if [ $fail = 1 ]; then
    echo "--- screen after the key"; cat "$W/after_a.txt"; echo "--- screen after asking"; cat "$W/after_ask.txt"
    echo "--- kitty log"; cat "$W/kitty.log"
    echo "RESULT: FAIL"; exit 1
fi
echo "RESULT: PASS (3 cases, $(kitty --version | head -1))"
