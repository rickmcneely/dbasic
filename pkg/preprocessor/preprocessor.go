// Package preprocessor handles file inclusion and other preprocessing directives.
package preprocessor

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SourceMapping tracks the original source file and line for preprocessed code.
type SourceMapping struct {
	File string
	Line int
}

// Result contains the preprocessed source and metadata.
type Result struct {
	Source        string
	LineMap       []SourceMapping // Maps output line number to original file:line
	MainFile      string
	IncludedFiles []string
}

// Preprocessor handles INCLUDE directives and other preprocessing.
type Preprocessor struct {
	baseDir       string
	rootDir       string          // Project root; INCLUDE targets are confined here unless allowExternal
	allowExternal bool            // When true, INCLUDE may reference files outside rootDir
	includedSet   map[string]bool // Track included files to prevent circular includes
	includedList  []string        // Ordered list of included files
	lineMap       []SourceMapping
	errors        []string
}

// New creates a new preprocessor with the given base directory.
func New(baseDir string) *Preprocessor {
	return &Preprocessor{
		baseDir:     baseDir,
		includedSet: make(map[string]bool),
	}
}

// SetAllowExternal controls whether INCLUDE directives may reference files
// outside the project directory (absolute paths or ../ traversal). It is off
// by default: reading files outside the project is a path-traversal/exfiltration
// risk when tooling (check, doc, emit) is run on an untrusted .dbas file.
func (p *Preprocessor) SetAllowExternal(v bool) {
	p.allowExternal = v
}

// escapesRoot reports whether the given (possibly relative) include path
// resolves to a location outside the project root.
//
// Symbolic links are followed before comparing. A purely lexical check can
// be walked around by a link that sits inside the project and points out of
// it -- and a project fetched from somewhere else can bring such a link with
// it, so that `dbasic check` would read a file its author chose.
func (p *Preprocessor) escapesRoot(path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	root := p.rootDir
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	} else if resolvedDir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		// The file itself may not exist (that is reported elsewhere); its
		// directory still decides where it would be.
		abs = filepath.Join(resolvedDir, filepath.Base(abs))
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		// Different volume (e.g. C:\ vs D:\ on Windows) — treat as an escape.
		return true, nil
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return true, nil
	}
	return false, nil
}

// Process preprocesses the source file, expanding INCLUDE directives.
func (p *Preprocessor) Process(filename string) (*Result, error) {
	absPath, err := filepath.Abs(filename)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve path '%s': %v", filename, err)
	}

	// Set base directory from the main file's location. This is also the
	// project root that INCLUDE targets are confined to (unless allowExternal).
	p.baseDir = filepath.Dir(absPath)
	p.rootDir = p.baseDir

	source, err := p.processFile(absPath, 0)
	if err != nil {
		return nil, err
	}

	if len(p.errors) > 0 {
		return nil, fmt.Errorf("preprocessing errors:\n%s", strings.Join(p.errors, "\n"))
	}

	return &Result{
		Source:        source,
		LineMap:       p.lineMap,
		MainFile:      absPath,
		IncludedFiles: p.includedList,
	}, nil
}

// processFile reads and processes a single file, recursively handling includes.
// metaIncludeRe matches the QuickBASIC metacommand '$INCLUDE: 'file' (or
// REM $INCLUDE: 'file'). It is an INCLUDE, with the same rules.
var metaIncludeRe = regexp.MustCompile(`(?i)^\s*(?:'|REM\s)\s*\$INCLUDE\s*:\s*'([^']+)'\s*$`)

func (p *Preprocessor) processFile(filename string, depth int) (string, error) {
	const maxDepth = 100 // Prevent infinite recursion

	if depth > maxDepth {
		return "", fmt.Errorf("include depth exceeded %d (possible circular include)", maxDepth)
	}

	// Normalize the path
	absPath, err := filepath.Abs(filename)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path '%s': %v", filename, err)
	}

	// Check for circular includes
	if p.includedSet[absPath] {
		return "", fmt.Errorf("circular include detected: %s", absPath)
	}
	p.includedSet[absPath] = true
	p.includedList = append(p.includedList, absPath)

	// Read the file
	content, err := os.ReadFile(absPath)
	if err != nil {
		return "", fmt.Errorf("cannot read file '%s': %v", filename, err)
	}

	// Get the directory of this file for resolving relative includes
	fileDir := filepath.Dir(absPath)
	baseName := filepath.Base(absPath)

	// Process line by line
	var output strings.Builder
	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	lineNum := 0

	// Regex to match INCLUDE "filename" (case insensitive)
	includeRe := regexp.MustCompile(`(?i)^\s*INCLUDE\s+"([^"]+)"\s*(?:'.*)?$`)

	// Whether the line being read begins inside a /* block comment */ that
	// an earlier line opened. An INCLUDE there is commented out.
	inBlockComment := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		commentedOut := inBlockComment
		inBlockComment = blockCommentStateAfter(line, inBlockComment)

		// Check for INCLUDE directive, or the classic metacommand that
		// means the same and is written inside a comment: '$INCLUDE: 'file'
		matches := includeRe.FindStringSubmatch(line)
		if matches == nil {
			matches = metaIncludeRe.FindStringSubmatch(line)
		}
		if matches != nil && !commentedOut {
			includePath := matches[1]

			// Resolve the include path relative to the current file
			if !filepath.IsAbs(includePath) {
				includePath = filepath.Join(fileDir, includePath)
			}

			// Confine includes to the project directory unless explicitly
			// allowed. Blocks absolute paths and ../ traversal that would let
			// an untrusted .dbas pull in files like /etc/passwd.
			if !p.allowExternal {
				esc, escErr := p.escapesRoot(includePath)
				if escErr != nil {
					p.errors = append(p.errors, fmt.Sprintf("%s:%d: cannot resolve INCLUDE \"%s\": %v", baseName, lineNum, matches[1], escErr))
					continue
				}
				if esc {
					p.errors = append(p.errors, fmt.Sprintf("%s:%d: INCLUDE \"%s\" escapes the project directory %s (pass --allow-external-includes to permit)", baseName, lineNum, matches[1], p.rootDir))
					continue
				}
			}

			// Add a comment showing where the include came from (useful for debugging)
			p.lineMap = append(p.lineMap, SourceMapping{File: baseName, Line: lineNum})
			output.WriteString(fmt.Sprintf("' >>> BEGIN INCLUDE: %s (from %s:%d)\n",
				filepath.Base(includePath), baseName, lineNum))

			// Process the included file
			includedSource, err := p.processFile(includePath, depth+1)
			if err != nil {
				p.errors = append(p.errors, fmt.Sprintf("%s:%d: %v", baseName, lineNum, err))
				// Continue processing to find all errors
				continue
			}

			output.WriteString(includedSource)

			// Add end marker
			p.lineMap = append(p.lineMap, SourceMapping{File: baseName, Line: lineNum})
			output.WriteString(fmt.Sprintf("' <<< END INCLUDE: %s\n", filepath.Base(includePath)))
		} else {
			// Regular line - add to output and track source mapping
			p.lineMap = append(p.lineMap, SourceMapping{File: baseName, Line: lineNum})
			output.WriteString(line)
			output.WriteString("\n")
		}
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("error reading '%s': %v", filename, err)
	}

	return output.String(), nil
}

// Errors returns any errors encountered during preprocessing.
func (p *Preprocessor) Errors() []string {
	return p.errors
}

// GetOriginalLocation returns the original file and line for a preprocessed line number.
// Line numbers are 1-based.
func (r *Result) GetOriginalLocation(line int) (string, int) {
	if line < 1 || line > len(r.LineMap) {
		return "", 0
	}
	mapping := r.LineMap[line-1]
	return mapping.File, mapping.Line
}

// blockCommentStateAfter follows /* and */ across one line of source and
// reports whether a block comment is still open at its end. Comment markers
// inside a string, or after the apostrophe of a line comment, do not count.
func blockCommentStateAfter(line string, inBlock bool) bool {
	inString := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case inBlock:
			if c == '*' && i+1 < len(line) && line[i+1] == '/' {
				inBlock = false
				i++
			}
		case inString:
			if c == '\\' {
				i++ // an escaped character, whatever it is
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
		case c == '\'':
			return false // the rest of the line is a comment
		case c == '/' && i+1 < len(line) && line[i+1] == '*':
			inBlock = true
			i++
		}
	}
	return inBlock
}
