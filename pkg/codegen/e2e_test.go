package codegen

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

// -update rewrites the expected outputs in testdata/run from what the
// programs print now.
var updateOutputs = flag.Bool("update", false, "rewrite testdata/run/*.out from the programs' current output")

// compileFull runs the whole front end the way the dbasic command does --
// including turning loose top-level statements into Main -- and returns the
// generated Go along with every error reported on the way.
func compileFull(src, name string) (string, []string) {
	goCode, _, errs := compileProgram(src, name)
	return goCode, errs
}

// compileProgram is compileFull that also returns the generator, which
// knows what else the program needs in order to build: the files that go
// beside its main.go, and the files it embeds.
func compileProgram(src, name string) (string, *Generator, []string) {
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	p.WrapTopLevel(program)
	if errs := p.Errors(); len(errs) > 0 {
		return "", nil, errs
	}
	a := analyzer.New()
	a.SetSource(src)
	symbols, errs := a.Analyze(program)
	if len(errs) > 0 {
		return "", nil, errs
	}
	g := New(program, symbols)
	g.SetTypeRegistry(a.TypeRegistry())
	g.SetInfo(a.Info())
	g.SetSourceFile(name)
	return g.Generate(), g, nil
}

// TestProgramsRun compiles each program in testdata/run all the way to a
// native binary, runs it, and compares what it prints with the .out file
// beside it. (A .in file, if there is one, is fed to it as keyboard input.)
//
// Unit tests on the generated text cannot tell whether the Go actually
// builds or does the right thing; this can. It is how every statement added
// for classic-BASIC and Go compatibility is held in place.
//
// To add a case: drop in a .dbas, run `go test ./pkg/codegen -run
// TestProgramsRun -update` to write its .out, and read the .out before you
// commit it.
func TestProgramsRun(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs real programs; skipped with -short")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not on PATH")
	}
	sources, err := filepath.Glob(filepath.Join("testdata", "run", "*.dbas"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no programs found in testdata/run (%v)", err)
	}
	// Examples that are held to their output too. Their .in/.out live in
	// testdata/run under the name example_<file>.
	examples := map[string]bool{}
	for _, ex := range []string{"classic.dbas", "go_power.dbas"} {
		path := filepath.Join("..", "..", "examples", ex)
		sources = append(sources, path)
		examples[path] = true
	}

	update := *updateOutputs

	for _, srcPath := range sources {
		name := strings.TrimSuffix(filepath.Base(srcPath), ".dbas")
		// Where this program's input and expected output are kept.
		sidecar := strings.TrimSuffix(srcPath, ".dbas")
		if examples[srcPath] {
			sidecar = filepath.Join("testdata", "run", "example_"+name)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, err := os.ReadFile(srcPath)
			if err != nil {
				t.Fatal(err)
			}
			goCode, errs := compileFull(string(src), name+".dbas")
			if len(errs) > 0 {
				t.Fatalf("does not compile:\n%s", strings.Join(errs, "\n"))
			}

			dir := t.TempDir()
			write := func(file, content string) {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("main.go", goCode)
			write("go.mod", "module dbasic_program\n\ngo 1.21\n")

			env := append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
			progName := "prog"
			if runtime.GOOS == "windows" {
				progName += ".exe" // Windows will not run a file without it
			}
			build := exec.Command(goBin, "build", "-o", progName, ".")
			build.Dir, build.Env = dir, env
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("generated Go does not build: %v\n%s\n--- generated ---\n%s", err, out, goCode)
			}

			run := exec.Command(filepath.Join(dir, progName))
			run.Dir = dir
			if input, err := os.ReadFile(sidecar + ".in"); err == nil {
				run.Stdin = bytes.NewReader(input)
			}
			got, err := run.CombinedOutput()
			if err != nil {
				t.Fatalf("program failed: %v\n%s", err, got)
			}

			outPath := sidecar + ".out"
			if update {
				if err := os.WriteFile(outPath, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("no expected output (%v); run with -update to create it", err)
			}
			// Windows programs end lines with CR LF where they go through
			// the system shell; the comparison is about the text.
			got = bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n"))
			want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
			if !bytes.Equal(got, want) {
				t.Errorf("output differs\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}
