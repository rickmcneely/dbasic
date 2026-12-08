package parser

import (
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
)

// This file holds the AST nodes for the classic-BASIC statements (GOSUB,
// DATA/READ, ON..GOTO, file I/O, ...) and for the Go-facing constructs
// (INTERFACE, ENUM, FOR EACH, channel SELECT, SELECT TYPE, conversions).

// GosubStatement is `GOSUB label`: call the routine that starts at the label
// and come back when it reaches RETURN.
type GosubStatement struct {
	Token lexer.Token
	Label string
}

func (s *GosubStatement) statementNode()       {}
func (s *GosubStatement) TokenLiteral() string { return s.Token.Literal }
func (s *GosubStatement) String() string       { return "GOSUB " + s.Label }

// OnGotoStatement is `ON n GOTO a, b, c` (or `ON n GOSUB ...`): pick the
// n-th label, counting from 1. Anything out of range falls through.
type OnGotoStatement struct {
	Token    lexer.Token
	Selector Expression
	Labels   []string
	IsGosub  bool
	// Event is "TIMER" or "KEY" for an event trap -- ON TIMER(n) GOSUB
	// label, ON KEY(n) GOSUB label -- and "" otherwise. Selector is then
	// the n, and there is the one label.
	Event string
}

func (s *OnGotoStatement) statementNode()       {}
func (s *OnGotoStatement) TokenLiteral() string { return s.Token.Literal }
func (s *OnGotoStatement) String() string {
	verb := " GOTO "
	if s.IsGosub {
		verb = " GOSUB "
	}
	if s.Event != "" {
		return "ON " + s.Event + "(" + s.Selector.String() + ")" + verb + strings.Join(s.Labels, ", ")
	}
	return "ON " + s.Selector.String() + verb + strings.Join(s.Labels, ", ")
}

// EventSwitchStatement is TIMER ON, TIMER OFF, TIMER STOP and the same for
// KEY(n): it turns an event trap on, off, or holds its events back.
type EventSwitchStatement struct {
	Token lexer.Token
	Event string     // "TIMER" or "KEY"
	Key   Expression // the n of KEY(n); nil for TIMER
	Mode  string     // "ON", "OFF" or "STOP"
}

func (s *EventSwitchStatement) statementNode()       {}
func (s *EventSwitchStatement) TokenLiteral() string { return s.Token.Literal }
func (s *EventSwitchStatement) String() string {
	if s.Key != nil {
		return s.Event + "(" + s.Key.String() + ") " + s.Mode
	}
	return s.Event + " " + s.Mode
}

// DataStatement is `DATA 1, 2, "three"`: values a later READ picks up.
type DataStatement struct {
	Token  lexer.Token
	Values []Expression
	// AfterLabel is the nearest label above this DATA line ("" if none), so
	// `RESTORE label` knows where to rewind to.
	AfterLabels []string
}

func (s *DataStatement) statementNode()       {}
func (s *DataStatement) TokenLiteral() string { return s.Token.Literal }
func (s *DataStatement) String() string {
	parts := make([]string, len(s.Values))
	for i, v := range s.Values {
		parts[i] = v.String()
	}
	return "DATA " + strings.Join(parts, ", ")
}

// ReadStatement is `READ a, b$`: take the next DATA values in order.
type ReadStatement struct {
	Token   lexer.Token
	Targets []Expression
}

func (s *ReadStatement) statementNode()       {}
func (s *ReadStatement) TokenLiteral() string { return s.Token.Literal }
func (s *ReadStatement) String() string {
	parts := make([]string, len(s.Targets))
	for i, v := range s.Targets {
		parts[i] = v.String()
	}
	return "READ " + strings.Join(parts, ", ")
}

// RestoreStatement is `RESTORE` (back to the first DATA value) or
// `RESTORE label` (back to the first DATA after that label).
type RestoreStatement struct {
	Token lexer.Token
	Label string
}

func (s *RestoreStatement) statementNode()       {}
func (s *RestoreStatement) TokenLiteral() string { return s.Token.Literal }
func (s *RestoreStatement) String() string {
	if s.Label != "" {
		return "RESTORE " + s.Label
	}
	return "RESTORE"
}

// OpenStatement is `OPEN path FOR mode AS #n [LEN = recordLength]`, or the
// older `OPEN "I", #n, path [, recordLength]`.
type OpenStatement struct {
	Token   lexer.Token
	Path    Expression
	Mode    string // INPUT, OUTPUT, APPEND, RANDOM or BINARY ("" with ModeExpr)
	FileNum Expression
	// ModeExpr is the mode of the older form, a string worked out when the
	// program runs: "I", "O", "A", "R" or "B".
	ModeExpr Expression
	// RecLen is the record length of a RANDOM file (nil: 128).
	RecLen Expression
}

func (s *OpenStatement) statementNode()       {}
func (s *OpenStatement) TokenLiteral() string { return s.Token.Literal }
func (s *OpenStatement) String() string {
	if s.ModeExpr != nil {
		return "OPEN " + s.ModeExpr.String() + ", #" + s.FileNum.String() + ", " + s.Path.String()
	}
	return "OPEN " + s.Path.String() + " FOR " + s.Mode + " AS #" + s.FileNum.String()
}

// CloseStatement is `CLOSE #1, #2` or a bare `CLOSE` (every open file).
type CloseStatement struct {
	Token    lexer.Token
	FileNums []Expression
}

func (s *CloseStatement) statementNode()       {}
func (s *CloseStatement) TokenLiteral() string { return s.Token.Literal }
func (s *CloseStatement) String() string {
	parts := make([]string, len(s.FileNums))
	for i, v := range s.FileNums {
		parts[i] = "#" + v.String()
	}
	return strings.TrimSpace("CLOSE " + strings.Join(parts, ", "))
}

// InterfaceMethod is one method signature inside an INTERFACE block.
type InterfaceMethod struct {
	Token       lexer.Token
	Name        *Identifier
	Params      []*Parameter
	ReturnTypes []*TypeSpec
}

// InterfaceStatement declares a Go interface:
//
//	INTERFACE Shape
//	    FUNCTION Area() AS DOUBLE
//	    SUB Draw(x AS INTEGER)
//	END INTERFACE
type InterfaceStatement struct {
	Token    lexer.Token
	Name     *Identifier
	Embedded []string
	Methods  []*InterfaceMethod
	// TypeSets are the lines that list types instead of methods --
	// `INTEGER OR ~DOUBLE` -- which make the interface a constraint for
	// generic routines.
	TypeSets []*TypeSpec
}

func (s *InterfaceStatement) statementNode()       {}
func (s *InterfaceStatement) TokenLiteral() string { return s.Token.Literal }
func (s *InterfaceStatement) String() string       { return "INTERFACE " + s.Name.String() }

// EnumMember is one name in an ENUM block, with an optional explicit value.
type EnumMember struct {
	Token lexer.Token
	Name  *Identifier
	Value Expression
}

// EnumStatement declares a run of integer constants:
//
//	ENUM Color
//	    Red          ' 0
//	    Green        ' 1
//	    Blue = 10    ' 10
//	END ENUM
type EnumStatement struct {
	Token   lexer.Token
	Name    *Identifier
	Members []*EnumMember
}

func (s *EnumStatement) statementNode()       {}
func (s *EnumStatement) TokenLiteral() string { return s.Token.Literal }
func (s *EnumStatement) String() string       { return "ENUM " + s.Name.String() }

// What a FOR EACH loop walks over. The analyzer fills this in, because the
// same source means different Go for a list, a map and a channel.
const (
	EachUnknown = iota
	EachSlice   // list or string: one variable is the element
	EachMap     // map: one variable is the key
	EachChannel // channel: values until it is closed
	EachCount   // a whole number n: 0 .. n-1
	EachSeq     // an iterator function giving one value per pass (iter.Seq)
)

// ForEachStatement is `FOR EACH v IN xs` or `FOR EACH k, v IN xs`.
type ForEachStatement struct {
	Token      lexer.Token
	Key        *Identifier // nil when only one variable was written
	Value      *Identifier
	Collection Expression
	Body       *BlockStatement
	Kind       int // EachSlice, EachMap, ... (set by the analyzer)
}

func (s *ForEachStatement) statementNode()       {}
func (s *ForEachStatement) TokenLiteral() string { return s.Token.Literal }
func (s *ForEachStatement) String() string {
	names := s.Value.String()
	if s.Key != nil {
		names = s.Key.String() + ", " + names
	}
	return "FOR EACH " + names + " IN " + s.Collection.String()
}

// ChanSelectCase is one arm of a channel SELECT: a RECEIVE or a SEND.
type ChanSelectCase struct {
	Token lexer.Token
	Recv  *ReceiveStatement
	Send  *SendStatement
	Body  *BlockStatement
}

// ChanSelectStatement waits on several channels at once (Go's select):
//
//	SELECT
//	    CASE RECEIVE v FROM a
//	    CASE SEND x TO b
//	    CASE ELSE
//	END SELECT
type ChanSelectStatement struct {
	Token   lexer.Token
	Cases   []*ChanSelectCase
	Default *BlockStatement
}

func (s *ChanSelectStatement) statementNode()       {}
func (s *ChanSelectStatement) TokenLiteral() string { return s.Token.Literal }
func (s *ChanSelectStatement) String() string       { return "SELECT" }

// TypeCase is one arm of a SELECT TYPE: the types it matches and its body.
type TypeCase struct {
	Token lexer.Token
	Types []*TypeSpec
	Body  *BlockStatement
}

// TypeSwitchStatement branches on what is actually inside an ANY value
// (Go's type switch). Inside each CASE the variable has that CASE's type.
//
//	SELECT TYPE v
//	    CASE INTEGER
//	    CASE STRING, BYTES
//	    CASE ELSE
//	END SELECT
type TypeSwitchStatement struct {
	Token   lexer.Token
	Binding *Identifier // name the narrowed value goes by inside the cases
	Subject Expression
	Cases   []*TypeCase
	Default *BlockStatement
}

func (s *TypeSwitchStatement) statementNode()       {}
func (s *TypeSwitchStatement) TokenLiteral() string { return s.Token.Literal }
func (s *TypeSwitchStatement) String() string       { return "SELECT TYPE " + s.Subject.String() }

// CaseRange is the `lo TO hi` form of a CASE value.
type CaseRange struct {
	Low  Expression
	High Expression
}

// CaseCompare is the `IS > 5` form of a CASE value.
type CaseCompare struct {
	Operator string
	Value    Expression
}

// TypeParam is one type parameter of a generic FUNCTION or SUB:
// `FUNCTION Largest(OF T AS cmp.Ordered)(a AS T, b AS T) AS T`.
type TypeParam struct {
	Name       *Identifier
	Constraint *TypeSpec // nil means "any type at all"
}

// ConvertExpression is a conversion to a type that takes more than a name
// to write, such as `[]BYTE(s)` or `[]RUNE(s)`.
type ConvertExpression struct {
	Token lexer.Token
	Type  *TypeSpec
	Value Expression
}

func (e *ConvertExpression) expressionNode()      {}
func (e *ConvertExpression) TokenLiteral() string { return e.Token.Literal }
func (e *ConvertExpression) String() string {
	return e.Type.String() + "(" + e.Value.String() + ")"
}

// CompositeLiteral is a literal whose type takes more than a plain name to
// write: a map (MAP OF STRING TO INTEGER{"a": 1}), a fixed-size array
// ([3]INTEGER{1, 2, 3}), a generic type (Pair OF (STRING, INTEGER){...}), a
// struct with no name, or a named map type written with keys that are not
// plain names (template.FuncMap{"up": f}).
//
// Keys and Values run in step; Keys[i] is nil for an element written with
// no key.
type CompositeLiteral struct {
	Token  lexer.Token
	Type   *TypeSpec
	Keys   []Expression
	Values []Expression
	// FieldKeys is set by the parser when a key that is a plain name is
	// most likely a field name (the type is not written as a map or list).
	FieldKeys bool
	// KeyIsField is filled in by the analyzer: whether Keys[i] is the name
	// of a struct field (and so not an expression to evaluate).
	KeyIsField []bool
}

func (e *CompositeLiteral) expressionNode()      {}
func (e *CompositeLiteral) TokenLiteral() string { return e.Token.Literal }
func (e *CompositeLiteral) String() string {
	var out strings.Builder
	if e.Type != nil {
		out.WriteString(e.Type.String())
	}
	out.WriteString("{")
	for i, v := range e.Values {
		if i > 0 {
			out.WriteString(", ")
		}
		if i < len(e.Keys) && e.Keys[i] != nil {
			out.WriteString(e.Keys[i].String() + ": ")
		}
		if v != nil {
			out.WriteString(v.String())
		}
	}
	out.WriteString("}")
	return out.String()
}

// FallthroughStatement is FALLTHROUGH at the end of a CASE: carry on into
// the next CASE's statements, as Go's fallthrough does.
type FallthroughStatement struct {
	Token lexer.Token
}

func (s *FallthroughStatement) statementNode()       {}
func (s *FallthroughStatement) TokenLiteral() string { return s.Token.Literal }
func (s *FallthroughStatement) String() string       { return "FALLTHROUGH" }
