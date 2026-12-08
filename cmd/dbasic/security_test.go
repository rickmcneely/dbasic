package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Diagnostics echo source text, and an untrusted file must not be able to
// drive the terminal they are printed on.
func TestTermSafeDisarmsEscapes(t *testing.T) {
	for _, bad := range []string{"\x1b]0;owned\x07", "\x1b[2J", "a\u009b31m", "x‮y", "\xff"} {
		got := termSafe("error: " + bad)
		for _, r := range got {
			if r == 0x1b || r == 0x07 || r == 0x9b || r == 0x202e || r == 0xfffd {
				t.Errorf("termSafe(%q) = %q still holds %U", bad, got, r)
			}
		}
	}
	if s := "plain\n\tline é"; termSafe(s) != s {
		t.Errorf("termSafe changed ordinary text: %q", termSafe(s))
	}
}

// `dbasic emit -o DIR` must not write through a link planted where a
// generated file belongs.
func TestWriteGeneratedRefusesLinks(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "main.go")
	if err := os.Symlink(victim, link); err != nil {
		t.Skip("cannot make a symbolic link here: " + err.Error())
	}
	if err := writeGenerated(link, "package main\n"); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("writeGenerated through a link = %v", err)
	}
	if data, _ := os.ReadFile(victim); string(data) != "untouched" {
		t.Errorf("the file behind the link now holds %q", data)
	}
	plain := filepath.Join(dir, "other.go")
	if err := writeGenerated(plain, "x"); err != nil {
		t.Errorf("an ordinary path was refused: %v", err)
	}
}
