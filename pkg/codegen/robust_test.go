package codegen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

// TestBrokenInputNeverCrashes feeds damaged programs through the whole
// compiler. Whatever is wrong with the source, the answer must be a list of
// errors (or Go that fails to build) -- never a panic and never a hang.
//
// That matters beyond tidiness: `dbasic check` and the editor's language
// server run on files as they are being typed, and on files from other
// people. A crash there loses the editor's diagnostics; a hang loses the
// editor.
func TestBrokenInputNeverCrashes(t *testing.T) {
	var sources []string
	for _, pattern := range []string{
		filepath.Join("testdata", "run", "*.dbas"),
		filepath.Join("testdata", "conformance", "basic_*.dbas"),
		filepath.Join("testdata", "conformance", "go_cgo.dbas"),
		filepath.Join("testdata", "conformance", "go_embed.dbas"),
		filepath.Join("..", "..", "examples", "*.dbas"),
	} {
		matches, _ := filepath.Glob(pattern)
		sources = append(sources, matches...)
	}
	if len(sources) == 0 {
		t.Fatal("no source files to damage")
	}

	check := func(label, src string) {
		done := make(chan interface{}, 1)
		go func() {
			defer func() { done <- recover() }()
			compileFull(src, "broken.dbas")
			// The language server analyses a file even when it did not
			// parse cleanly, so the analyzer must cope with a tree that
			// has holes in it.
			p := parser.New(lexer.New(src))
			program := p.ParseProgram()
			p.WrapTopLevel(program)
			analyzer.New().Analyze(program)
		}()
		select {
		case r := <-done:
			if r != nil {
				t.Errorf("%s: compiler panicked: %v\n--- source ---\n%s", label, r, src)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: compiler did not finish\n--- source ---\n%s", label, src)
		}
	}

	for _, path := range sources {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		name := filepath.Base(path)

		// Cut off at every line end, and in the middle of every few lines.
		step := len(src)/160 + 1
		for cut := 0; cut < len(src); cut += step {
			check(name+" truncated", src[:cut])
		}

		// Drop one line at a time: unbalanced blocks, missing declarations.
		lines := strings.Split(src, "\n")
		stride := len(lines)/80 + 1
		for i := 0; i < len(lines); i += stride {
			damaged := append(append([]string{}, lines[:i]...), lines[i+1:]...)
			check(name+" with a line missing", strings.Join(damaged, "\n"))
		}

		// Swap in tokens that do not belong.
		for _, junk := range []string{"(", ")", "END", ":", ",", "\"", "=", "#", "[", "]", "{", "...", "AS", "OF", "TO"} {
			for i := 0; i < len(lines); i += stride * 3 {
				damaged := append([]string{}, lines...)
				damaged[i] = junk + " " + damaged[i] + " " + junk
				check(name+" with stray "+junk, strings.Join(damaged, "\n"))
			}
		}
	}
}
