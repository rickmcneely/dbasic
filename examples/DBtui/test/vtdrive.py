#!/usr/bin/env python3
# =========================================================================
# vtdrive.py — drive a built TUI program under a pty, feed it keystrokes,
# render the result through a pyte VT100 emulator, and assert that an
# expected substring is (or is NOT) present in the final screen.
#
# WHY pyte (not a naive ANSI strip): bubbletea emits cursor-positioning
# diffs, not a clean linear stream — only a real terminal emulator
# reconstructs the visible screen correctly.
#
# Used by smoke_widgets.sh. Standalone usage:
#   python3 vtdrive.py <prog> <keys> [--want STR | --not STR] ...
#     <keys>  comma-separated; tokens: tab,shift+tab,up,down,left,right,
#             enter,space,esc, f1..f12, ctrl+<letter>, alt+<letter>,
#             wheelup:COL.ROW / wheeldown:COL.ROW / move:COL.ROW,
#             hold:<seconds>, repaint (redraw everything on a cleared
#             emulator), rclick:COL.ROW / lclick:COL.ROW (SGR
#             mouse press+release; coords 1-based, '.' separates so the
#             comma token split is preserved), drag:C1.R1-C2.R2 (left
#             button pressed at C1.R1, moved to C2.R2 with it held,
#             released there), resize:COLSxROWS (the terminal changes
#             size: the pty's window size is set, the program gets
#             SIGWINCH, and the emulator is cleared at the new size —
#             a maximise, or a shrink), raw:HEX (those bytes exactly, as
#             the terminal would send them — e.g. raw:1b5b39373b313a3375,
#             the kitty keyboard protocol's report that "a" was released),
#             signal:NAME (the program is sent that signal: TERM, INT,
#             HUP, ... — after it the program has usually ended, so it
#             is normally the last token before a hold), hangup (the
#             terminal goes away, as when its window is closed: the pty
#             is closed, so the kernel sends the program SIGHUP and its
#             terminal reads and writes fail; always the last token —
#             there is no screen to drive after it), or literal text
#             (a single char, or several typed as one burst).
#   --size COLSxROWS
#                start the program in a terminal of that size (default
#                100x40)
#   --kitty      be a terminal that implements the kitty keyboard protocol:
#                answer the program's query for the keyboard enhancements
#                in force (CSI ? u) with the flags the program last set
#                (CSI > flags u / CSI = flags ; 1 u). Without it the query
#                goes unanswered, as on a terminal that has no such
#                protocol. The key reports themselves are sent with raw:.
#   --alive yes / no
#                assertion: after the last token the program is still
#                running / has ended (checked before the driver ends it)
#   --file NAME=TEXT / --nofile NAME
#                assertion: after the last token the file NAME (relative to
#                the working directory) holds exactly TEXT — its lines
#                joined with "|", the final newline dropped — or does not
#                exist. Read, like --alive, before the driver ends the
#                program, so it shows what the program itself has written.
#   --want STR   assertion: STR must appear in the final screen
#   --not  STR   assertion: STR must NOT appear
#   --fg TEXT=COLOR / --bg TEXT=COLOR
#                assertion: the first cell of the first TEXT on screen is
#                drawn in that foreground / background, as pyte names it
#                (a 256-colour index or RGB as 6 hex digits, e.g. ffff00;
#                the 16 basic colours by name, e.g. brightwhite; "default")
#   --rev TEXT=yes / TEXT=no
#                assertion: the first cell of the first TEXT on screen is
#                (not) drawn in reverse video
#   --faint TEXT=yes / TEXT=no
#                assertion: the first cell of the first TEXT on screen is
#                (not) drawn faint (SGR 2, "dim") — how a disabled widget
#                is drawn. pyte keeps no faint attribute; the Screen below
#                records it per cell as the program draws.
# Exit 0 = all assertions pass; 1 = a failure; 2 = launch error.
# With no assertions it just prints the screen (calibration mode).
# =========================================================================
import sys, os, pty, time, select, fcntl, termios, struct, signal, re
try:
    import pyte
except ImportError:
    sys.stderr.write("vtdrive: pyte not installed (pip install pyte)\n")
    sys.exit(2)

COLS, ROWS = 100, 40


# pyte knows the VT100 set; bubbletea's renderer also moves the cursor with
# two tab controls that came later, and without them rows land in the wrong
# columns: CBT (CSI n Z, back n tab stops) and CHT (CSI n I, forward n).
#
# pyte also drops SGR 2 (faint): a cell has bold, italics, reverse … but no
# faint flag. This Screen follows the attribute itself — on with SGR 2, off
# with SGR 22 or a reset — and notes, for every cell drawn, whether it was
# drawn faint (self.faint, keyed (row, column)). A cell the program has
# erased or scrolled keeps its last note, so --faint is asked about text
# that is on the screen, after a `repaint` if rows have moved.
class Screen(pyte.Screen):
    def __init__(self, *args, **kwargs):
        self.faint = {}
        self._faint_on = False
        super().__init__(*args, **kwargs)

    def reset(self):
        self.faint = {}
        self._faint_on = False
        super().reset()

    def select_graphic_rendition(self, *attrs, **kwargs):
        seq = list(attrs) or [0]
        i = 0
        while i < len(seq):
            a = seq[i]
            if a in (38, 48, 58) and i + 1 < len(seq):
                # An extended colour: 38;5;N or 38;2;R;G;B — its numbers
                # are not attributes.
                i += 3 if seq[i + 1] == 5 else 5 if seq[i + 1] == 2 else 1
                continue
            if a == 2:
                self._faint_on = True
            elif a in (0, 22):
                self._faint_on = False
            i += 1
        super().select_graphic_rendition(*attrs, **kwargs)

    def draw(self, data):
        # One character at a time, so that each lands in a known cell: after
        # a draw the cursor is just past it.
        for ch in data:
            super().draw(ch)
            x = self.cursor.x - 1
            if x >= 0 and self.buffer[self.cursor.y][x].data == "":
                x -= 1   # the stub cell after a double-width character
            if x >= 0:
                self.faint[(self.cursor.y, x)] = self._faint_on

    def cursor_back_tab(self, count=None):
        for _ in range(count or 1):
            stops = [t for t in self.tabstops if t < self.cursor.x]
            self.cursor.x = max(stops) if stops else 0

    def cursor_forward_tab(self, count=None):
        for _ in range(count or 1):
            self.tab()


pyte.ByteStream.csi = dict(pyte.ByteStream.csi, Z="cursor_back_tab", I="cursor_forward_tab")
KEYMAP = {"tab": "\t", "up": "\x1b[A", "down": "\x1b[B", "left": "\x1b[D",
          "right": "\x1b[C", "enter": "\r", "space": " ", "esc": "\x1b",
          "backspace": "\x7f", "bs": "\x7f",
          "shift+tab": "\x1b[Z",
          # Editing/navigation keys (xterm CSI ~ sequences).
          "home": "\x1b[H", "end": "\x1b[F", "delete": "\x1b[3~",
          "del": "\x1b[3~", "pgup": "\x1b[5~", "pgdown": "\x1b[6~",
          "pgdn": "\x1b[6~",
          # Ctrl+<letter> chords (control byte = letter - '@'). Note the
          # terminal aliases: ^H=BS, ^I=TAB, ^J=LF, ^M=CR.
          "ctrl+a": "\x01", "ctrl+b": "\x02", "ctrl+c": "\x03",
          "ctrl+d": "\x04", "ctrl+e": "\x05", "ctrl+f": "\x06",
          "ctrl+g": "\x07", "ctrl+h": "\x08", "ctrl+i": "\x09",
          "ctrl+j": "\x0a", "ctrl+k": "\x0b", "ctrl+l": "\x0c",
          "ctrl+m": "\x0d", "ctrl+n": "\x0e", "ctrl+o": "\x0f",
          "ctrl+p": "\x10", "ctrl+q": "\x11", "ctrl+r": "\x12",
          "ctrl+s": "\x13", "ctrl+t": "\x14", "ctrl+u": "\x15",
          "ctrl+v": "\x16", "ctrl+w": "\x17", "ctrl+x": "\x18",
          "ctrl+y": "\x19", "ctrl+z": "\x1a",
          # Function keys (xterm). F1-F4 use SS3; F5+ use CSI ~ sequences.
          "f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS",
          "f5": "\x1b[15~", "f6": "\x1b[17~", "f7": "\x1b[18~",
          "f8": "\x1b[19~", "f9": "\x1b[20~", "f10": "\x1b[21~",
          "f11": "\x1b[23~", "f12": "\x1b[24~",
          # Modified arrows (xterm CSI with modifier param; 3 = Alt,
          # 4 = Shift+Alt).
          "alt+up": "\x1b[1;3A", "alt+down": "\x1b[1;3B",
          "alt+left": "\x1b[1;3D", "alt+right": "\x1b[1;3C",
          "alt+shift+up": "\x1b[1;4A", "alt+shift+down": "\x1b[1;4B",
          "alt+shift+left": "\x1b[1;4D", "alt+shift+right": "\x1b[1;4C"}
# Alt+<letter> = ESC + letter (xterm meta). bubbletea reports these as
# "alt+a".."alt+z" — used by menu-bar mnemonics, etc.
for _c in "abcdefghijklmnopqrstuvwxyz":
    KEYMAP.setdefault("alt+" + _c, "\x1b" + _c)


KITTY_SEQ = re.compile(rb"\x1b\[(?:>(\d+)u|=(\d+);1u|(\?)u)")


def run(prog, keyspec, cols=COLS, rows=ROWS, kitty=False):
    # cols / rows are the terminal's size now; resize: changes them.
    global still_alive
    kitty_flags = 0     # the keyboard enhancements the program has asked for
    kitty_tail = b""    # the end of the last read: a sequence may be split
    screen = Screen(cols, rows)
    stream = pyte.ByteStream(screen)
    pid, fd = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm-256color"
        # Full colour, whatever terminal the suite itself was started from:
        # otherwise the program's colours are cut down to the 256-colour
        # palette on one machine and not on another, and the colour
        # assertions differ with them.
        os.environ["COLORTERM"] = "truecolor"
        # Disable XON/XOFF flow control so Ctrl+S (\x13) / Ctrl+Q (\x11)
        # reach the program instead of being swallowed by the tty driver.
        try:
            attrs = termios.tcgetattr(0)
            attrs[0] &= ~(termios.IXON | termios.IXOFF)
            termios.tcsetattr(0, termios.TCSANOW, attrs)
        except Exception:
            pass
        os.execvp(prog, [prog])
        os._exit(127)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))

    def pump(duration):
        nonlocal kitty_flags, kitty_tail, pty_eof
        end = time.time() + duration
        while time.time() < end:
            r, _, _ = select.select([fd], [], [], 0.1)
            if r:
                try:
                    data = os.read(fd, 65536)
                except OSError:
                    # The program has closed its side of the terminal: it
                    # is ending (or has ended).
                    pty_eof = True
                    return
                if data:
                    stream.feed(data)
                if data and kitty:
                    # A kitty-protocol terminal: note the flags the program
                    # pushes or sets, and answer when it asks for them.
                    buf = kitty_tail + data
                    last = 0
                    for mt in KITTY_SEQ.finditer(buf):
                        last = mt.end()
                        if mt.group(3):
                            try:
                                os.write(fd, b"\x1b[?%du" % kitty_flags)
                            except OSError:
                                pass
                        else:
                            kitty_flags = int(mt.group(1) or mt.group(2))
                    kitty_tail = buf[max(last, len(buf) - 16):]

    hung_up = False
    pty_eof = False     # a read found the program's side of the pty closed
    time.sleep(0.8)
    pump(1.0)
    toks = keyspec.split(",")
    for ti, tok in enumerate(toks):
        if not tok:
            continue
        if tok.startswith("hold:"):
            pump(float(tok[5:]))
            continue
        if tok == "repaint":
            # Make the program draw its whole screen afresh on a cleared
            # emulator (a resize there and back). When rows move up or down
            # bubbletea scrolls them with sequences pyte does not implement,
            # which leaves stale rows on pyte's screen that no real terminal
            # shows; a case that scrolls several rows at once ends with this.
            fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols - 1, 0, 0))
            os.kill(pid, signal.SIGWINCH)
            pump(0.4)
            screen.reset()
            fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
            os.kill(pid, signal.SIGWINCH)
            pump(0.5)
            continue
        if tok.startswith("resize:"):
            # The terminal itself changes size, as when its window is
            # maximised or dragged smaller: new pty window size, SIGWINCH,
            # and an emulator of the new size. The emulator starts blank, as
            # in repaint, and the program is then nudged a column there and
            # back so that it draws every row afresh on it.
            cols, rows = (int(v) for v in tok.split(":", 1)[1].lower().split("x"))
            fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols + 1, 0, 0))
            os.kill(pid, signal.SIGWINCH)
            pump(0.4)
            screen.resize(rows, cols)
            screen.reset()
            fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
            os.kill(pid, signal.SIGWINCH)
            pump(0.5)
            continue
        if tok.startswith("raw:"):
            # Bytes exactly as given (hex), e.g. a kitty-protocol key report.
            os.write(fd, bytes.fromhex(tok[4:]))
            pump(0.35)
            continue
        if tok == "hangup":
            # The terminal itself goes away. Nothing can be read or sent
            # afterwards; give the program a moment to wind up.
            os.close(fd)
            hung_up = True
            time.sleep(1.0)
            break
        if tok.startswith("signal:"):
            # The program is sent a signal, as `kill -NAME <pid>` would.
            try:
                os.kill(pid, getattr(signal, "SIG" + tok[7:].upper()))
            except ProcessLookupError:
                pass
            pump(0.5)
            continue
        if tok.startswith("rclick:") or tok.startswith("lclick:"):
            btn = 2 if tok[0] == "r" else 0
            col, row = (int(v) for v in tok.split(":", 1)[1].split("."))
            os.write(fd, f"\x1b[<{btn};{col};{row}M".encode())  # press
            os.write(fd, f"\x1b[<{btn};{col};{row}m".encode())  # release
            # The same click again straight away is a double-click: send it
            # as quickly as a person would, well inside the half second a
            # program allows, however slow the machine is.
            again = ti + 1 < len(toks) and toks[ti + 1] == tok
            pump(0.12 if again else 0.35)
            continue
        if tok.startswith("drag:"):
            # A left-button drag: press, motion reports with the button held
            # (SGR button code 32 = motion + left) — one a cell off the start,
            # so the program sees the drag begin, one halfway, one at the end
            # — then the release.
            a, b = tok.split(":", 1)[1].split("-")
            c1, r1 = (int(v) for v in a.split("."))
            c2, r2 = (int(v) for v in b.split("."))
            os.write(fd, f"\x1b[<0;{c1};{r1}M".encode())
            pump(0.2)
            step = lambda p, q: p + (q > p) - (q < p)
            for c, r in ((step(c1, c2), step(r1, r2)),
                         ((c1 + c2) // 2, (r1 + r2) // 2), (c2, r2)):
                os.write(fd, f"\x1b[<32;{c};{r}M".encode())
                pump(0.1)
            os.write(fd, f"\x1b[<0;{c2};{r2}m".encode())
            pump(0.35)
            continue
        if tok.startswith(("wheelup:", "wheeldown:", "move:")):
            name, rest = tok.split(":", 1)
            col, row = (int(v) for v in rest.split("."))
            btn = {"wheelup": 64, "wheeldown": 65, "move": 35}[name]
            os.write(fd, f"\x1b[<{btn};{col};{row}M".encode())  # SGR mouse report
            pump(0.35)
            continue
        try:
            os.write(fd, KEYMAP.get(tok, tok).encode())
        except OSError:
            pass    # the program has ended (after a signal: token, say)
        pump(0.35)
    text = "\n".join(line.rstrip() for line in screen.display)
    global last_screen
    last_screen = screen
    # What the program has written so far (--file / --nofile), before the
    # driver's own Ctrl+C below can add to it.
    for name in watch_files:
        try:
            with open(name, encoding="utf-8", errors="replace") as fh:
                file_state[name] = "|".join(fh.read().rstrip("\n").split("\n"))
        except OSError:
            file_state[name] = None
    # Is the program still running? (--alive; asked before it is ended.)
    # A program that has just let go of its terminal is on its way out; the
    # process itself is gone a moment later, so that moment is waited for.
    try:
        still_alive = os.waitpid(pid, os.WNOHANG)[0] == 0
        grace = time.time() + 3.0
        while still_alive and pty_eof and time.time() < grace:
            time.sleep(0.02)
            still_alive = os.waitpid(pid, os.WNOHANG)[0] == 0
    except ChildProcessError:
        still_alive = False
    if not still_alive:
        return text
    try:
        if hung_up:
            os.kill(pid, 9)
        os.write(fd, b"\x03")
        time.sleep(0.2)
        os.kill(pid, 9)
    except Exception:
        pass
    return text


last_screen = None
still_alive = None
watch_files = []    # the files --file / --nofile ask about
file_state = {}     # name -> its text as run() found it, None = no such file


def cell_color(needle, which):
    """fg / bg of the first cell of the first `needle` on the final screen."""
    for y, line in enumerate(last_screen.display):
        x = line.find(needle)
        if x >= 0:
            ch = last_screen.buffer[y][x]
            return ch.fg if which == "fg" else ch.bg
    return None


def main():
    if len(sys.argv) < 3:
        sys.stderr.write("usage: vtdrive.py <prog> <keys> [--size COLSxROWS] [--want STR|--not STR]...\n")
        sys.exit(2)
    prog, keyspec = sys.argv[1], sys.argv[2]
    # Parse assertions: list of (kind, string) where kind in {"want","not"}.
    asserts = []
    cols, rows = COLS, ROWS
    kitty = False
    i = 3
    while i < len(sys.argv):
        if sys.argv[i] == "--size" and i + 1 < len(sys.argv):
            cols, rows = (int(v) for v in sys.argv[i + 1].lower().split("x"))
            i += 2
        elif sys.argv[i] == "--kitty":
            kitty = True
            i += 1
        elif sys.argv[i] in ("--want", "--not", "--fg", "--bg", "--rev", "--faint", "--alive", "--file", "--nofile") and i + 1 < len(sys.argv):
            asserts.append((sys.argv[i][2:], sys.argv[i + 1]))
            if sys.argv[i] in ("--file", "--nofile"):
                watch_files.append(sys.argv[i + 1].split("=", 1)[0])
            i += 2
        else:
            i += 1

    screen = run(prog, keyspec, cols, rows, kitty)

    if not asserts:
        print(screen)
        return

    failed = False
    for kind, needle in asserts:
        if kind == "alive":
            got = "yes" if still_alive else "no"
            ok = got == needle
            print(f"  [{'ok  ' if ok else 'FAIL'}] alive: program running is {got!r}, want {needle!r}")
            if not ok:
                failed = True
            continue
        if kind in ("file", "nofile"):
            name, _, want = needle.partition("=")
            got = file_state.get(name)
            ok = got is None if kind == "nofile" else got == want
            shown = "no such file" if got is None else repr(got)
            wanted = "no such file" if kind == "nofile" else repr(want)
            print(f"  [{'ok  ' if ok else 'FAIL'}] file : {name} is {shown}, want {wanted}")
            if not ok:
                failed = True
            continue
        if kind in ("rev", "faint"):
            text, _, want = needle.rpartition("=")
            got = None
            for y, line in enumerate(last_screen.display):
                x = line.find(text)
                if x >= 0:
                    if kind == "rev":
                        on = last_screen.buffer[y][x].reverse
                    else:
                        on = last_screen.faint.get((y, x), False)
                    got = "yes" if on else "no"
                    break
            ok = got == want
            print(f"  [{'ok  ' if ok else 'FAIL'}] {kind:<4}: {text!r} is {got!r}, want {want!r}")
            if not ok:
                failed = True
            continue
        if kind in ("fg", "bg"):
            text, _, color = needle.rpartition("=")
            got = cell_color(text, kind)
            ok = got == color
            tag = "ok  " if ok else "FAIL"
            print(f"  [{tag}] {kind}  : {text!r} is {got!r}, want {color!r}")
            if not ok:
                failed = True
            continue
        present = needle in screen
        ok = present if kind == "want" else not present
        tag = "ok  " if ok else "FAIL"
        sign = "want" if kind == "want" else "not "
        print(f"  [{tag}] {sign}: {needle!r}")
        if not ok:
            failed = True
    if failed:
        print("--- final screen ---")
        for ln in screen.split("\n"):
            if ln.strip():
                print("   " + ln[:max(90, cols)])
        sys.exit(1)


if __name__ == "__main__":
    main()
