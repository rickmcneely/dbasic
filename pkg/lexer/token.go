package lexer

import "fmt"

// TokenType represents the type of a lexical token
type TokenType int

const (
	// Special tokens
	TOKEN_EOF TokenType = iota
	TOKEN_ILLEGAL
	TOKEN_NEWLINE
	TOKEN_COMMENT
	TOKEN_BLOCK_COMMENT // /* ... */ (the literal is the whole comment, markers included)
	TOKEN_CGO_BLOCK     // CGO ... END CGO (the literal is the C text between the two lines)

	// Literals
	TOKEN_IDENT       // identifier
	TOKEN_INT         // integer literal
	TOKEN_FLOAT       // float literal
	TOKEN_STRING      // string literal
	TOKEN_BYTE_STRING // byte string literal B"..."
	TOKEN_RAW_STRING  // raw string literal in backticks (no escapes; used for struct tags)
	TOKEN_LABEL       // label (identifier followed by :)

	// Operators
	TOKEN_PLUS         // +
	TOKEN_MINUS        // -
	TOKEN_ASTERISK     // *
	TOKEN_SLASH        // /
	TOKEN_BACKSLASH    // \ (integer division)
	TOKEN_CARET        // ^ (pointer dereference / exponentiation)
	TOKEN_AT           // @ (address-of)
	TOKEN_AMPERSAND    // & (string concatenation)
	TOKEN_ASSIGN       // =
	TOKEN_EQ           // = (comparison)
	TOKEN_NEQ          // <>
	TOKEN_LT           // <
	TOKEN_GT           // >
	TOKEN_LTE          // <=
	TOKEN_GTE          // >=
	TOKEN_ARROW        // ->
	TOKEN_LARROW       // <-  (channel receive operator)
	TOKEN_SHL          // <<  (bit shift left)
	TOKEN_SHR          // >>  (bit shift right)
	TOKEN_PLUS_ASSIGN  // +=
	TOKEN_MINUS_ASSIGN // -=
	TOKEN_MUL_ASSIGN   // *=
	TOKEN_DIV_ASSIGN   // /=
	TOKEN_AMP_ASSIGN   // &=
	TOKEN_MOD_ASSIGN   // MOD=  (also written %=)
	TOKEN_SHL_ASSIGN   // <<=
	TOKEN_SHR_ASSIGN   // >>=
	TOKEN_INC          // ++  (only at the end of a statement: x++)
	TOKEN_DEC          // --  (only at the end of a statement: x--)
	TOKEN_TILDE        // ~   (in a type set: ~INTEGER)
	TOKEN_HASH         // #  (file number marker: PRINT #1, ...)
	TOKEN_QUESTION     // ?  (classic shorthand for PRINT)

	// Delimiters
	TOKEN_LPAREN    // (
	TOKEN_RPAREN    // )
	TOKEN_LBRACKET  // [
	TOKEN_RBRACKET  // ]
	TOKEN_LBRACE    // {
	TOKEN_RBRACE    // }
	TOKEN_COMMA     // ,
	TOKEN_COLON     // :
	TOKEN_SEMICOLON // ;
	TOKEN_DOT       // .
	TOKEN_ELLIPSIS  // ...  (variadic spread)

	// Keywords - Declarations
	TOKEN_DIM
	TOKEN_AS
	TOKEN_LET
	TOKEN_CONST
	TOKEN_TYPE
	TOKEN_REDIM
	TOKEN_PRESERVE
	TOKEN_STATIC
	TOKEN_SHARED
	TOKEN_OPTION
	TOKEN_EXPLICIT
	TOKEN_BASE
	TOKEN_DECLARE
	TOKEN_CALL
	TOKEN_WITH
	TOKEN_ONERR
	TOKEN_GOFUNC

	// Keywords - Types
	TOKEN_INTEGER
	TOKEN_LONG
	TOKEN_SINGLE
	TOKEN_DOUBLE
	TOKEN_STRING_TYPE
	TOKEN_BOOLEAN
	TOKEN_JSON
	TOKEN_BYTES
	TOKEN_BSTRING
	TOKEN_POINTER
	TOKEN_CHAN
	TOKEN_MAP
	TOKEN_TO
	TOKEN_OF
	TOKEN_ANY        // ANY type (maps to interface{})
	TOKEN_ERROR_TYPE // ERROR type (maps to error)
	TOKEN_EMBED      // EMBED keyword for type embedding

	// Keywords - Control Flow
	TOKEN_IF
	TOKEN_THEN
	TOKEN_ELSE
	TOKEN_ELSEIF
	TOKEN_ENDIF
	TOKEN_FOR
	TOKEN_STEP
	TOKEN_NEXT
	TOKEN_WHILE
	TOKEN_WEND
	TOKEN_DO
	TOKEN_LOOP
	TOKEN_UNTIL
	TOKEN_EXIT
	TOKEN_CONTINUE
	TOKEN_SELECT
	TOKEN_CASE
	TOKEN_END
	TOKEN_GOTO
	TOKEN_GOSUB
	TOKEN_RETURN

	// Keywords - Functions/Subs
	TOKEN_SUB
	TOKEN_FUNCTION
	TOKEN_BYREF
	TOKEN_BYVAL
	TOKEN_DEFER

	// Keywords - Logical
	TOKEN_AND
	TOKEN_OR
	TOKEN_NOT
	TOKEN_XOR
	TOKEN_MOD

	// Keywords - Boolean/Nil
	TOKEN_TRUE
	TOKEN_FALSE
	TOKEN_NIL

	// Keywords - I/O
	TOKEN_PRINT
	TOKEN_INPUT

	// Keywords - Go Integration
	TOKEN_IMPORT
	TOKEN_SPAWN
	TOKEN_IMPLEMENTS

	// Keywords - File Inclusion
	TOKEN_INCLUDE

	// Keywords - Channels
	TOKEN_CHANNEL
	TOKEN_SEND
	TOKEN_RECEIVE
	TOKEN_FROM
	TOKEN_MAKE_CHAN
)

var tokenNames = map[TokenType]string{
	TOKEN_EOF:           "EOF",
	TOKEN_ILLEGAL:       "ILLEGAL",
	TOKEN_RAW_STRING:    "RAWSTRING",
	TOKEN_NEWLINE:       "NEWLINE",
	TOKEN_COMMENT:       "COMMENT",
	TOKEN_CGO_BLOCK:     "CGO_BLOCK",
	TOKEN_BLOCK_COMMENT: "BLOCK_COMMENT",
	TOKEN_IDENT:         "IDENT",
	TOKEN_INT:           "INT",
	TOKEN_FLOAT:         "FLOAT",
	TOKEN_STRING:        "STRING",
	TOKEN_BYTE_STRING:   "BYTE_STRING",
	TOKEN_LABEL:         "LABEL",
	TOKEN_PLUS:          "+",
	TOKEN_MINUS:         "-",
	TOKEN_ASTERISK:      "*",
	TOKEN_SLASH:         "/",
	TOKEN_BACKSLASH:     "\\",
	TOKEN_CARET:         "^",
	TOKEN_AT:            "@",
	TOKEN_AMPERSAND:     "&",
	TOKEN_ASSIGN:        "=",
	TOKEN_EQ:            "==",
	TOKEN_NEQ:           "<>",
	TOKEN_LT:            "<",
	TOKEN_GT:            ">",
	TOKEN_LTE:           "<=",
	TOKEN_GTE:           ">=",
	TOKEN_ARROW:         "->",
	TOKEN_LARROW:        "<-",
	TOKEN_SHL:           "<<",
	TOKEN_SHR:           ">>",
	TOKEN_PLUS_ASSIGN:   "+=",
	TOKEN_MINUS_ASSIGN:  "-=",
	TOKEN_MUL_ASSIGN:    "*=",
	TOKEN_DIV_ASSIGN:    "/=",
	TOKEN_AMP_ASSIGN:    "&=",
	TOKEN_MOD_ASSIGN:    "MOD=",
	TOKEN_SHL_ASSIGN:    "<<=",
	TOKEN_SHR_ASSIGN:    ">>=",
	TOKEN_INC:           "++",
	TOKEN_DEC:           "--",
	TOKEN_TILDE:         "~",
	TOKEN_HASH:          "#",
	TOKEN_QUESTION:      "?",
	TOKEN_LPAREN:        "(",
	TOKEN_RPAREN:        ")",
	TOKEN_LBRACKET:      "[",
	TOKEN_RBRACKET:      "]",
	TOKEN_LBRACE:        "{",
	TOKEN_RBRACE:        "}",
	TOKEN_COMMA:         ",",
	TOKEN_COLON:         ":",
	TOKEN_SEMICOLON:     ";",
	TOKEN_DOT:           ".",
	TOKEN_ELLIPSIS:      "...",
	TOKEN_DIM:           "DIM",
	TOKEN_AS:            "AS",
	TOKEN_LET:           "LET",
	TOKEN_CONST:         "CONST",
	TOKEN_TYPE:          "TYPE",
	TOKEN_REDIM:         "REDIM",
	TOKEN_PRESERVE:      "PRESERVE",
	TOKEN_STATIC:        "STATIC",
	TOKEN_SHARED:        "SHARED",
	TOKEN_OPTION:        "OPTION",
	TOKEN_EXPLICIT:      "EXPLICIT",
	TOKEN_BASE:          "BASE",
	TOKEN_DECLARE:       "DECLARE",
	TOKEN_CALL:          "CALL",
	TOKEN_WITH:          "WITH",
	TOKEN_ONERR:         "ONERR",
	TOKEN_GOFUNC:        "GOFUNC",
	TOKEN_INTEGER:       "INTEGER",
	TOKEN_LONG:          "LONG",
	TOKEN_SINGLE:        "SINGLE",
	TOKEN_DOUBLE:        "DOUBLE",
	TOKEN_STRING_TYPE:   "STRING",
	TOKEN_BOOLEAN:       "BOOLEAN",
	TOKEN_JSON:          "JSON",
	TOKEN_BYTES:         "BYTES",
	TOKEN_BSTRING:       "BSTRING",
	TOKEN_POINTER:       "POINTER",
	TOKEN_CHAN:          "CHAN",
	TOKEN_MAP:           "MAP",
	TOKEN_TO:            "TO",
	TOKEN_OF:            "OF",
	TOKEN_ANY:           "ANY",
	TOKEN_ERROR_TYPE:    "ERROR",
	TOKEN_EMBED:         "EMBED",
	TOKEN_IF:            "IF",
	TOKEN_THEN:          "THEN",
	TOKEN_ELSE:          "ELSE",
	TOKEN_ELSEIF:        "ELSEIF",
	TOKEN_ENDIF:         "ENDIF",
	TOKEN_FOR:           "FOR",
	TOKEN_STEP:          "STEP",
	TOKEN_NEXT:          "NEXT",
	TOKEN_WHILE:         "WHILE",
	TOKEN_WEND:          "WEND",
	TOKEN_DO:            "DO",
	TOKEN_LOOP:          "LOOP",
	TOKEN_UNTIL:         "UNTIL",
	TOKEN_EXIT:          "EXIT",
	TOKEN_CONTINUE:      "CONTINUE",
	TOKEN_SELECT:        "SELECT",
	TOKEN_CASE:          "CASE",
	TOKEN_END:           "END",
	TOKEN_GOTO:          "GOTO",
	TOKEN_GOSUB:         "GOSUB",
	TOKEN_RETURN:        "RETURN",
	TOKEN_SUB:           "SUB",
	TOKEN_FUNCTION:      "FUNCTION",
	TOKEN_BYREF:         "BYREF",
	TOKEN_BYVAL:         "BYVAL",
	TOKEN_DEFER:         "DEFER",
	TOKEN_AND:           "AND",
	TOKEN_OR:            "OR",
	TOKEN_NOT:           "NOT",
	TOKEN_XOR:           "XOR",
	TOKEN_MOD:           "MOD",
	TOKEN_TRUE:          "TRUE",
	TOKEN_FALSE:         "FALSE",
	TOKEN_NIL:           "NIL",
	TOKEN_PRINT:         "PRINT",
	TOKEN_INPUT:         "INPUT",
	TOKEN_IMPORT:        "IMPORT",
	TOKEN_SPAWN:         "SPAWN",
	TOKEN_IMPLEMENTS:    "IMPLEMENTS",
	TOKEN_INCLUDE:       "INCLUDE",
	TOKEN_CHANNEL:       "CHANNEL",
	TOKEN_SEND:          "SEND",
	TOKEN_RECEIVE:       "RECEIVE",
	TOKEN_FROM:          "FROM",
	TOKEN_MAKE_CHAN:     "MAKE_CHAN",
}

// Keywords maps keyword strings to token types
var Keywords = map[string]TokenType{
	"DIM":        TOKEN_DIM,
	"AS":         TOKEN_AS,
	"LET":        TOKEN_LET,
	"CONST":      TOKEN_CONST,
	"TYPE":       TOKEN_TYPE,
	"REDIM":      TOKEN_REDIM,
	"PRESERVE":   TOKEN_PRESERVE,
	"STATIC":     TOKEN_STATIC,
	"SHARED":     TOKEN_SHARED,
	"OPTION":     TOKEN_OPTION,
	"EXPLICIT":   TOKEN_EXPLICIT,
	"BASE":       TOKEN_BASE,
	"DECLARE":    TOKEN_DECLARE,
	"CALL":       TOKEN_CALL,
	"WITH":       TOKEN_WITH,
	"ONERR":      TOKEN_ONERR,
	"GOFUNC":     TOKEN_GOFUNC,
	"INTEGER":    TOKEN_INTEGER,
	"LONG":       TOKEN_LONG,
	"SINGLE":     TOKEN_SINGLE,
	"DOUBLE":     TOKEN_DOUBLE,
	"STRING":     TOKEN_STRING_TYPE,
	"BOOLEAN":    TOKEN_BOOLEAN,
	"JSON":       TOKEN_JSON,
	"BYTES":      TOKEN_BYTES,
	"BSTRING":    TOKEN_BSTRING,
	"POINTER":    TOKEN_POINTER,
	"CHAN":       TOKEN_CHAN,
	"MAP":        TOKEN_MAP,
	"TO":         TOKEN_TO,
	"OF":         TOKEN_OF,
	"ANY":        TOKEN_ANY,
	"ERROR":      TOKEN_ERROR_TYPE,
	"EMBED":      TOKEN_EMBED,
	"IF":         TOKEN_IF,
	"THEN":       TOKEN_THEN,
	"ELSE":       TOKEN_ELSE,
	"ELSEIF":     TOKEN_ELSEIF,
	"ENDIF":      TOKEN_ENDIF,
	"END":        TOKEN_END,
	"FOR":        TOKEN_FOR,
	"STEP":       TOKEN_STEP,
	"NEXT":       TOKEN_NEXT,
	"WHILE":      TOKEN_WHILE,
	"WEND":       TOKEN_WEND,
	"DO":         TOKEN_DO,
	"LOOP":       TOKEN_LOOP,
	"UNTIL":      TOKEN_UNTIL,
	"EXIT":       TOKEN_EXIT,
	"CONTINUE":   TOKEN_CONTINUE,
	"SELECT":     TOKEN_SELECT,
	"CASE":       TOKEN_CASE,
	"GOTO":       TOKEN_GOTO,
	"GOSUB":      TOKEN_GOSUB,
	"RETURN":     TOKEN_RETURN,
	"SUB":        TOKEN_SUB,
	"FUNCTION":   TOKEN_FUNCTION,
	"BYREF":      TOKEN_BYREF,
	"BYVAL":      TOKEN_BYVAL,
	"DEFER":      TOKEN_DEFER,
	"AND":        TOKEN_AND,
	"OR":         TOKEN_OR,
	"NOT":        TOKEN_NOT,
	"XOR":        TOKEN_XOR,
	"MOD":        TOKEN_MOD,
	"TRUE":       TOKEN_TRUE,
	"FALSE":      TOKEN_FALSE,
	"NIL":        TOKEN_NIL,
	"PRINT":      TOKEN_PRINT,
	"INPUT":      TOKEN_INPUT,
	"IMPORT":     TOKEN_IMPORT,
	"SPAWN":      TOKEN_SPAWN,
	"IMPLEMENTS": TOKEN_IMPLEMENTS,
	"INCLUDE":    TOKEN_INCLUDE,
	"CHANNEL":    TOKEN_CHANNEL,
	"SEND":       TOKEN_SEND,
	"RECEIVE":    TOKEN_RECEIVE,
	"FROM":       TOKEN_FROM,
	"MAKE_CHAN":  TOKEN_MAKE_CHAN,
}

// Token represents a lexical token
type Token struct {
	Type    TokenType
	Literal string
	Line    int
	Column  int
}

// String returns a string representation of the token type
func (t TokenType) String() string {
	if name, ok := tokenNames[t]; ok {
		return name
	}
	return fmt.Sprintf("TOKEN(%d)", t)
}

// String returns a string representation of the token
func (t Token) String() string {
	return fmt.Sprintf("Token{Type: %s, Literal: %q, Line: %d, Col: %d}",
		t.Type, t.Literal, t.Line, t.Column)
}

// LookupIdent checks if an identifier is a keyword
// keywordTokens is the set of token types that come from a reserved word.
// It is built from Keywords so it can never drift out of step with it.
var keywordTokens = func() map[TokenType]bool {
	m := make(map[TokenType]bool, len(Keywords))
	for _, t := range Keywords {
		m[t] = true
	}
	return m
}()

// IsKeywordToken reports whether a token type came from a reserved word.
//
// This exists so the parser can accept any keyword where a keyword cannot
// possibly be meant -- after a dot, for instance, where `obj.Base` and
// `obj.Type` are plainly member names and nothing else. Listing those
// keywords by hand went stale the moment a new one was added, which is how
// `filepath.Base` came to be unparseable.
func IsKeywordToken(t TokenType) bool {
	return keywordTokens[t]
}

func LookupIdent(ident string) TokenType {
	if tok, ok := Keywords[ident]; ok {
		return tok
	}
	return TOKEN_IDENT
}

// SoftKeywords are reserved words that may also be used as ordinary names.
// A keyword qualifies when the places it carries its keyword meaning can be
// told apart from the places a name can appear.
var SoftKeywords = map[TokenType]bool{
	TOKEN_STEP: true, TOKEN_BYTES: true, TOKEN_STRING_TYPE: true,
	TOKEN_TYPE: true, TOKEN_CONTINUE: true,
	TOKEN_BASE: true, TOKEN_EXPLICIT: true, TOKEN_PRESERVE: true,
	TOKEN_FROM: true, TOKEN_TO: true, TOKEN_JSON: true,
	TOKEN_MAP: true, TOKEN_CHAN: true, TOKEN_POINTER: true,
	TOKEN_SEND: true, TOKEN_RECEIVE: true, TOKEN_CHANNEL: true,
	TOKEN_SHARED: true, TOKEN_STATIC: true, TOKEN_CALL: true,
	TOKEN_DECLARE: true, TOKEN_WITH: true, TOKEN_EMBED: true,
	TOKEN_IMPLEMENTS: true, TOKEN_ANY: true, TOKEN_ERROR_TYPE: true,
	TOKEN_INTEGER: true, TOKEN_LONG: true, TOKEN_SINGLE: true,
	TOKEN_DOUBLE: true, TOKEN_BOOLEAN: true, TOKEN_BSTRING: true,
	TOKEN_GOFUNC: true, TOKEN_ONERR: true, TOKEN_DEFER: true,
	TOKEN_SPAWN: true, TOKEN_OPTION: true, TOKEN_UNTIL: true,
	TOKEN_INPUT: true, TOKEN_EXIT: true,
}
