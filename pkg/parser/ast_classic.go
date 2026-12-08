package parser

import (
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
)

// This file holds the AST nodes for the second batch of classic-BASIC
// statements: run-time error trapping (RESUME) and record files (GET, PUT,
// FIELD).

// What a RESUME does once the error handler has finished.
const (
	ResumeSame  = iota // RESUME: run the statement that failed again
	ResumeNext         // RESUME NEXT: carry on with the statement after it
	ResumeLabel        // RESUME label: carry on from that label
)

// ResumeStatement ends an ON ERROR GOTO handler.
type ResumeStatement struct {
	Token lexer.Token
	Kind  int
	Label string
}

func (s *ResumeStatement) statementNode()       {}
func (s *ResumeStatement) TokenLiteral() string { return s.Token.Literal }
func (s *ResumeStatement) String() string {
	switch s.Kind {
	case ResumeNext:
		return "RESUME NEXT"
	case ResumeLabel:
		return "RESUME " + s.Label
	}
	return "RESUME"
}

// RecordIOStatement is `GET #n, position, variable` or `PUT #n, position,
// variable` on a file opened FOR RANDOM or FOR BINARY. Position and Var may
// each be left out.
type RecordIOStatement struct {
	Token lexer.Token
	Put   bool
	File  Expression
	Pos   Expression
	Var   Expression
}

func (s *RecordIOStatement) statementNode()       {}
func (s *RecordIOStatement) TokenLiteral() string { return s.Token.Literal }
func (s *RecordIOStatement) String() string {
	verb := "GET #"
	if s.Put {
		verb = "PUT #"
	}
	out := verb + s.File.String()
	if s.Pos != nil || s.Var != nil {
		out += ", "
		if s.Pos != nil {
			out += s.Pos.String()
		}
	}
	if s.Var != nil {
		out += ", " + s.Var.String()
	}
	return out
}

// FieldStatement is `FIELD #n, 20 AS name$, 4 AS amount$`: it lays the
// record of a RANDOM file out over string variables.
type FieldStatement struct {
	Token  lexer.Token
	File   Expression
	Widths []Expression
	Vars   []Expression
}

func (s *FieldStatement) statementNode()       {}
func (s *FieldStatement) TokenLiteral() string { return s.Token.Literal }
func (s *FieldStatement) String() string {
	parts := make([]string, len(s.Vars))
	for i := range s.Vars {
		parts[i] = s.Widths[i].String() + " AS " + s.Vars[i].String()
	}
	return "FIELD #" + s.File.String() + ", " + strings.Join(parts, ", ")
}

// CgoStatement is a `CGO ... END CGO` block: C source for cgo, which the
// generated Go carries as the comment above `import "C"`.
type CgoStatement struct {
	Token lexer.Token
	Text  string
}

func (s *CgoStatement) statementNode()       {}
func (s *CgoStatement) TokenLiteral() string { return "CGO" }
func (s *CgoStatement) String() string       { return "CGO\n" + s.Text + "\nEND CGO" }
