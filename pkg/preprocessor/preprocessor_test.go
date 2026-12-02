package preprocessor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile is a small helper for the tests below.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// TestIncludeWithinProject verifies that ordinary relative includes (including
// ones in subdirectories) are expanded normally.
func TestIncludeWithinProject(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "lib", "greet.dbas"), "SUB Greet()\nEND SUB\n")
	main := filepath.Join(root, "main.dbas")
	writeFile(t, main, "INCLUDE \"lib/greet.dbas\"\nSUB Main()\nEND SUB\n")

	res, err := New(root).Process(main)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Source, "SUB Greet()") {
		t.Fatalf("included content missing from output:\n%s", res.Source)
	}
}

// TestIncludeTraversalBlocked verifies that ../ traversal and absolute paths
// outside the project are rejected by default.
func TestIncludeTraversalBlocked(t *testing.T) {
	root := t.TempDir()
	// A secret file that lives outside the project root.
	secret := filepath.Join(filepath.Dir(root), "secret.txt")
	writeFile(t, secret, "TOP SECRET\n")
	defer os.Remove(secret)

	cases := []struct{ name, include string }{
		{"parent traversal", "../secret.txt"},
		{"absolute path", secret},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			main := filepath.Join(root, "main.dbas")
			writeFile(t, main, "INCLUDE \""+tc.include+"\"\nSUB Main()\nEND SUB\n")

			res, err := New(root).Process(main)
			if err == nil {
				t.Fatalf("expected traversal to be rejected, got source:\n%s", res.Source)
			}
			if !strings.Contains(err.Error(), "escapes the project directory") {
				t.Fatalf("expected 'escapes the project directory' error, got: %v", err)
			}
		})
	}
}

// TestIncludeTraversalAllowedWithFlag verifies SetAllowExternal re-enables
// out-of-project includes for callers that opt in.
func TestIncludeTraversalAllowedWithFlag(t *testing.T) {
	root := t.TempDir()
	external := filepath.Join(filepath.Dir(root), "shared.dbas")
	writeFile(t, external, "SUB Shared()\nEND SUB\n")
	defer os.Remove(external)

	main := filepath.Join(root, "main.dbas")
	writeFile(t, main, "INCLUDE \"../shared.dbas\"\nSUB Main()\nEND SUB\n")

	pp := New(root)
	pp.SetAllowExternal(true)
	res, err := pp.Process(main)
	if err != nil {
		t.Fatalf("unexpected error with allowExternal=true: %v", err)
	}
	if !strings.Contains(res.Source, "SUB Shared()") {
		t.Fatalf("external include not expanded:\n%s", res.Source)
	}
}

// A symbolic link inside the project that points out of it must not be a
// way round the INCLUDE confinement: a project fetched from elsewhere can
// carry such a link, and `dbasic check` would then read whatever it names.
func TestIncludeThroughSymlinkIsConfined(t *testing.T) {
	outside := t.TempDir()
	project := t.TempDir()
	secret := filepath.Join(outside, "secret.dbas")
	if err := os.WriteFile(secret, []byte("' secret contents\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project, "link")); err != nil {
		t.Skip("cannot create symbolic links here: " + err.Error())
	}
	main := filepath.Join(project, "main.dbas")
	src := "INCLUDE \"link/secret.dbas\"\nSUB Main()\nEND SUB\n"
	if err := os.WriteFile(main, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	pp := New(project)
	result, err := pp.Process(main)
	if err == nil && result != nil && strings.Contains(string(result.Source), "secret contents") {
		t.Fatal("INCLUDE followed a symbolic link out of the project directory")
	}
}

// An INCLUDE inside a block comment is commented out; one after the comment
// has closed is not.
func TestBlockCommentStateAfter(t *testing.T) {
	cases := []struct {
		line    string
		in, out bool
	}{
		{`PRINT 1`, false, false},
		{`/* open`, false, true},
		{`still inside`, true, true},
		{`closes */ PRINT 1`, true, false},
		{`x = 1 /* one line */ + 2`, false, false},
		{`PRINT "/* not a comment"`, false, false},
		{`' /* not a comment either`, false, false},
		{`PRINT "a\"b /*"`, false, false},
		{`a /* b */ c /* d`, false, true},
	}
	for _, c := range cases {
		if got := blockCommentStateAfter(c.line, c.in); got != c.out {
			t.Errorf("blockCommentStateAfter(%q, %v) = %v, want %v", c.line, c.in, got, c.out)
		}
	}
}

// TestMetacommandInclude verifies that the QuickBASIC metacommand
// '$INCLUDE: 'file' (also written REM $INCLUDE: 'file') is an INCLUDE, and
// is confined to the project directory in the same way.
func TestMetacommandInclude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "decls.bi"), "CONST Limit = 5\n")
	writeFile(t, filepath.Join(root, "lib", "more.bi"), "CONST More = 6\n")
	main := filepath.Join(root, "main.dbas")
	writeFile(t, main, "'$INCLUDE: 'decls.bi'\nREM $include: 'lib/more.bi'\n' an ordinary comment about $INCLUDE\nPRINT Limit\n")

	res, err := New(root).Process(main)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"CONST Limit = 5", "CONST More = 6", "' an ordinary comment about $INCLUDE"} {
		if !strings.Contains(res.Source, want) {
			t.Errorf("%q missing from output:\n%s", want, res.Source)
		}
	}

	writeFile(t, main, "'$INCLUDE: '../outside.bi'\n")
	if res, err := New(root).Process(main); err == nil {
		t.Fatalf("expected the include to be refused, got source:\n%s", res.Source)
	} else if !strings.Contains(err.Error(), "escapes the project directory") {
		t.Fatalf("expected an \"escapes the project directory\" error, got: %v", err)
	}
}
