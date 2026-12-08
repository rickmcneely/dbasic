package codegen

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/parser"
)

// EMBEDDED: Go's //go:embed.
//
//	EMBEDDED banner$ FROM "banner.txt"
//
// becomes
//
//	//go:embed "banner.txt"
//	var banner_s string
//
// The pattern is the one piece of a program's text that goes into a Go
// comment, where a line break would end the comment and let what follows be
// read as Go. It is therefore written with strconv.Quote -- a quoted pattern
// is something //go:embed accepts -- after the analyzer has refused any
// pattern with a control character in it; and a pattern that is not valid is
// never written at all.
//
// The files are found beside the program, but the program is built in a
// temporary directory, so they are copied there first (CopyEmbeds). The rule
// for INCLUDE holds for them too: nothing from outside the project
// directory.

func (g *Generator) generateEmbedded(stmt *parser.DimStatement) {
	quoted := make([]string, 0, len(stmt.Embed))
	for _, pattern := range stmt.Embed {
		if !analyzer.ValidEmbedPattern(pattern) {
			return // reported by the analyzer; never written into the Go
		}
		quoted = append(quoted, strconv.Quote(pattern))
		g.embeds = append(g.embeds, pattern)
	}
	if len(quoted) == 0 || stmt.Type == nil {
		return
	}
	// A string or []byte needs the package imported, though nothing names it.
	if _, imported := g.imports["embed"]; !imported {
		g.imports["embed"] = "_"
	}
	g.writeLine("//go:embed " + strings.Join(quoted, " "))
	g.writeLine(fmt.Sprintf("var %s %s", g.toGoIdent(stmt.Name.Value), g.dimGoType(stmt)))
}

// EmbedPatterns returns the file patterns of the program's EMBEDDED
// declarations, in the order they were written. Call it after Generate.
func (g *Generator) EmbedPatterns() []string {
	return append([]string(nil), g.embeds...)
}

// CopyEmbeds copies the files that the patterns name from the project
// directory into the directory the program is built in, keeping their
// paths. A file is refused if it lies outside the project directory once
// symbolic links are followed (unless allowExternal), and so is one that
// would become part of the build itself rather than data in it.
func CopyEmbeds(projectDir, buildDir string, patterns []string, allowExternal bool) error {
	if len(patterns) == 0 {
		return nil
	}
	root, err := filepath.Abs(projectDir)
	if err != nil {
		return err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	c := &embedCopier{root: root, realRoot: realRoot, buildDir: buildDir, allowExternal: allowExternal}
	for _, pattern := range patterns {
		if !analyzer.ValidEmbedPattern(pattern) {
			return fmt.Errorf("EMBEDDED: %q is not a file the program can embed", pattern)
		}
		matches, err := fs.Glob(os.DirFS(root), strings.TrimPrefix(pattern, "all:"))
		if err != nil {
			return fmt.Errorf("EMBEDDED: %q: %v", pattern, err)
		}
		if len(matches) == 0 {
			return fmt.Errorf("EMBEDDED: no file matches %q (looked in %s)", pattern, root)
		}
		for _, rel := range matches {
			if err := c.copy(rel, 0); err != nil {
				return err
			}
		}
	}
	return nil
}

type embedCopier struct {
	root, realRoot, buildDir string
	allowExternal            bool
	files                    int // files and directories seen so far
}

// MaxEmbeddedFiles is the most files and directories the EMBEDDED
// declarations of one program may bring into its build. Symbolic links inside a project are
// followed, and a few dozen of them, each directory linking twice to the
// next, name the same file millions of times over; without a limit
// `dbasic emit -o DIR` on such a project would fill the disk.
const MaxEmbeddedFiles = 100000

// copy copies one file, or a directory and all that is in it. rel is its
// path inside the project, with / between the parts.
func (c *embedCopier) copy(rel string, depth int) error {
	if depth > 64 {
		return fmt.Errorf("EMBEDDED: %s: directories nested too deeply (a link that leads back to itself?)", rel)
	}
	if c.files++; c.files > MaxEmbeddedFiles {
		return fmt.Errorf("EMBEDDED: more than %d files and directories to embed "+
			"(do links in the project lead to the same directories again and again?)", MaxEmbeddedFiles)
	}
	src := filepath.Join(c.root, filepath.FromSlash(rel))
	real, err := filepath.EvalSymlinks(src)
	if err != nil {
		return fmt.Errorf("EMBEDDED: %s: %v", rel, err)
	}
	if !c.allowExternal && real != c.realRoot && !strings.HasPrefix(real, c.realRoot+string(filepath.Separator)) {
		return fmt.Errorf("EMBEDDED: %s escapes the project directory (it is a link to %s); "+
			"pass --allow-external-includes to permit it", rel, real)
	}
	info, err := os.Stat(real)
	if err != nil {
		return fmt.Errorf("EMBEDDED: %s: %v", rel, err)
	}
	if info.IsDir() {
		entries, err := os.ReadDir(real)
		if err != nil {
			return fmt.Errorf("EMBEDDED: %s: %v", rel, err)
		}
		for _, e := range entries {
			if err := c.copy(rel+"/"+e.Name(), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("EMBEDDED: %s is not an ordinary file", rel)
	}
	// At the top of the build directory a Go file would be compiled into
	// the program, and a go.mod would replace the build's own.
	if !strings.Contains(rel, "/") {
		switch lower := strings.ToLower(rel); {
		case strings.HasSuffix(lower, ".go"), lower == "go.mod", lower == "go.sum", lower == "go.work":
			return fmt.Errorf("EMBEDDED: %s cannot be embedded from the project's top directory: "+
				"there it would be built into the program; keep it in a subdirectory", rel)
		}
	}
	dst := filepath.Join(c.buildDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// `dbasic emit -o DIR` can name the project's own directory, where the
	// file to write is the file being read: leave it be. Anything else that
	// is already there and is not an ordinary file -- a link above all,
	// which would be written through -- is in the way.
	if there, err := os.Stat(dst); err == nil && os.SameFile(there, info) {
		return nil
	}
	if there, err := os.Lstat(dst); err == nil && !there.Mode().IsRegular() {
		return fmt.Errorf("EMBEDDED: cannot copy %s: %s is in the way and is not an ordinary file", rel, dst)
	}
	// Copied a piece at a time: the file may be larger than memory.
	in, err := os.Open(real)
	if err != nil {
		return fmt.Errorf("EMBEDDED: %s: %v", rel, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("EMBEDDED: %s: %v", rel, err)
	}
	return out.Close()
}

// --- cgo ------------------------------------------------------------------
//
//	CGO
//	#include <math.h>
//	END CGO
//	IMPORT "C"
//
// cgo takes its C from the comment that stands directly above import "C".
// So the text of the block is written there -- the one place where a piece
// of a program's text reaches the generated Go as something other than a
// quoted string or a sanitised name. It is kept from being anything more
// than a comment by how it is written: every line of it becomes a line
// comment of its own, "// " and then the text. A line comment ends only at
// the end of its line, and there is no line end inside one line of the
// text: it was split at every newline, and every other control character
// is taken out here (the analyzer has already refused them). So nothing in
// the block can end the comment, and a */ in it is just two characters.
//
// What the block CAN do is what C can do: it is compiled by the C compiler
// when the program is built, and #cgo lines in it pass flags to that
// compiler. Building a program has always meant running what it says; a
// CGO block widens that from "when it runs" to "when it is built". The
// commands that do not build -- check, emit, fmt, doc -- never compile it.

// cgoText returns the C of the program's CGO blocks, a line at a time, and
// whether there are any.
func (g *Generator) cgoText() ([]string, bool) {
	var lines []string
	found := false
	for _, st := range g.program.Statements {
		block, ok := st.(*parser.CgoStatement)
		if !ok || block == nil {
			continue
		}
		found = true
		for _, line := range strings.Split(block.Text, "\n") {
			lines = append(lines, strings.Map(func(r rune) rune {
				switch {
				case r == '\t':
					return r
				case r < 0x20, r == 0x7f, r == 0x85, r == 0x2028, r == 0x2029, r == 0xFEFF:
					return -1
				}
				return r
			}, line))
		}
	}
	return lines, found
}

// generateCgoImport writes the C preamble and import "C", and reports
// whether the program has a CGO block.
func (g *Generator) generateCgoImport() bool {
	lines, found := g.cgoText()
	if !found {
		return false
	}
	for _, line := range lines {
		if line == "" {
			g.output.WriteString("//\n")
		} else {
			g.output.WriteString("// " + line + "\n")
		}
	}
	g.output.WriteString("import \"C\"\n\n")
	return true
}

// UsesCgo reports whether the program needs cgo to build: it has a CGO
// block or says IMPORT "C".
func (g *Generator) UsesCgo() bool {
	if _, ok := g.imports["C"]; ok {
		return true
	}
	_, found := g.cgoText()
	return found
}
