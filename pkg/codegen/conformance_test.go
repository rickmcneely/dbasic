package codegen

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zditech/dbasic/pkg/analyzer"
)

// conformanceGoVersion is the `go` line for the module a conformance
// program is built in: the version of the toolchain running this test.
//
// TestProgramsRun pins 1.21, but two rows of the Go table need more --
// ranging over an integer came in Go 1.22 and over a function in 1.23 --
// and `dbasic build` itself runs `go mod init`, which writes the version of
// the toolchain in use. So this is what a user's build gets.
func conformanceGoVersion() string {
	v := strings.TrimPrefix(runtime.Version(), "go")
	if i := strings.IndexAny(v, " -+"); i >= 0 {
		v = v[:i]
	}
	// A development toolchain ("devel ...") or a pre-release ("1.25rc1")
	// has no version a go.mod can name.
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return "1.23"
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return "1.23"
		}
	}
	return v
}

// TestConformance is the executable half of docs/CONFORMANCE.md. Each
// program in testdata/conformance exercises one area of the Go language
// (go_*.dbas) or of classic BASIC (basic_*.dbas) and prints labelled
// results; it is compiled to a native binary, run, and its output compared
// with the .out file beside it. (A .in file, if there is one, is fed to it
// as keyboard input.)
//
// Every "Yes" and "Different" row in the document names the program here
// that proves it. Constructs that do not work are NOT in these programs --
// the suite has to pass -- and are listed in the document with the error
// they produce.
//
// To add or change a case: edit the .dbas, run `go test ./pkg/codegen -run
// TestConformance -update` to write its .out, read the .out, and bring the
// table in docs/CONFORMANCE.md into line.
func TestConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs real programs; skipped with -short")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not on PATH")
	}
	sources, err := filepath.Glob(filepath.Join("testdata", "conformance", "*.dbas"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no programs found in testdata/conformance (%v)", err)
	}

	// The first analyzer.New() fills a package-level table of built-in
	// names without a lock. Make that first call here, before the parallel
	// subtests each make their own, or `-run TestConformance` on its own
	// dies with "concurrent map read and map write".
	analyzer.New()

	update := *updateOutputs
	goMod := "module dbasic_program\n\ngo " + conformanceGoVersion() + "\n"

	for _, srcPath := range sources {
		name := strings.TrimSuffix(filepath.Base(srcPath), ".dbas")
		if !strings.HasPrefix(name, "go_") && !strings.HasPrefix(name, "basic_") {
			t.Errorf("%s: a conformance program is named go_*.dbas or basic_*.dbas", srcPath)
			continue
		}
		// Where this program's input and expected output are kept.
		sidecar := strings.TrimSuffix(srcPath, ".dbas")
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
			write("go.mod", goMod)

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

			// The programs that write files do so in the directory they
			// are run from, which is the test's own temporary one.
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
