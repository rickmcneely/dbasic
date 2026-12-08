package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
)

// Operator precedence levels
const (
	LOWEST   int = iota
	IMP_PREC     // IMP binds loosest of all, then EQV, as in classic BASIC
	EQV_PREC
	OR_PREC
	AND_PREC
	NOT_PREC
	EQUALS
	LESSGREATER
	CONCAT // & joins text, after the arithmetic on either side is done
	SUM
	PRODUCT
	POWER
	PREFIX
	CALL
	INDEX
)

var precedences = map[lexer.TokenType]int{
	lexer.TOKEN_OR:        OR_PREC,
	lexer.TOKEN_XOR:       OR_PREC,
	lexer.TOKEN_AND:       AND_PREC,
	lexer.TOKEN_EQ:        EQUALS,
	lexer.TOKEN_ASSIGN:    EQUALS,
	lexer.TOKEN_NEQ:       EQUALS,
	lexer.TOKEN_LT:        LESSGREATER,
	lexer.TOKEN_GT:        LESSGREATER,
	lexer.TOKEN_LTE:       LESSGREATER,
	lexer.TOKEN_GTE:       LESSGREATER,
	lexer.TOKEN_PLUS:      SUM,
	lexer.TOKEN_MINUS:     SUM,
	lexer.TOKEN_AMPERSAND: CONCAT,
	lexer.TOKEN_ASTERISK:  PRODUCT,
	lexer.TOKEN_SLASH:     PRODUCT,
	lexer.TOKEN_BACKSLASH: PRODUCT,
	lexer.TOKEN_MOD:       PRODUCT,
	lexer.TOKEN_SHL:       PRODUCT,
	lexer.TOKEN_SHR:       PRODUCT,
	lexer.TOKEN_CARET:     POWER,
	lexer.TOKEN_LPAREN:    CALL,
	lexer.TOKEN_LBRACKET:  INDEX,
	lexer.TOKEN_DOT:       INDEX,
}

type (
	prefixParseFn func() Expression
	infixParseFn  func(Expression) Expression
)

// Parser parses DBasic source code into an AST
type Parser struct {
	l      *lexer.Lexer
	errors []string

	curToken  lexer.Token
	peekToken lexer.Token

	prefixParseFns map[lexer.TokenType]prefixParseFn
	infixParseFns  map[lexer.TokenType]infixParseFn

	// WITH-statement support: stack of synthetic identifiers for the
	// current WITH receivers, so `.field` resolves to `<top>.field`.
	withStack   []Expression
	withCounter int

	// depth counts how deeply the construct being parsed is nested (see
	// enter), and gaveUpTries remembers where a statement or literal that
	// has to be tried one way first turned out not to be that (see
	// triedAndFailed).
	depth       int
	gaveUpTries map[tryKey]bool

	// abortBlock is set when a block is found to be unclosed because the
	// END SUB / END FUNCTION of the routine around it has been reached. The
	// blocks in between unwind without consuming that END, which is left
	// for the routine itself.
	abortBlock bool

	// userRoutines are the names of the SUBs and FUNCTIONs the program
	// defines anywhere in it, upper-cased. A statement word that is not
	// reserved (SWAP, KILL, WRITE ...) gives way to a routine of the same
	// name, as a built-in function does.
	userRoutines map[string]bool
	// defTypes holds what DEFINT / DEFSTR ... have said so far: the type a
	// declared name takes from its first letter when it has no suffix and
	// no AS.
	defTypes map[byte]string
	// nextList is set when a NEXT names more than one loop (NEXT j, i) and
	// the loops after the first are still to be closed.
	nextList bool
	// defSteps is the history of defTypes, handed to the Program.
	defSteps []DefTypeStep
}

// formatError creates a formatted error message with source context
func (p *Parser) formatError(line, column int, message string, hint string) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("parse error at line %d", line))
	if column > 0 {
		sb.WriteString(fmt.Sprintf(", column %d", column))
	}
	sb.WriteString(": ")
	sb.WriteString(message)
	sb.WriteString("\n")

	// Get source line and show context
	sourceLine, column := lexer.Excerpt(p.l.GetSourceLine(line), column)
	if sourceLine != "" {
		sb.WriteString(fmt.Sprintf("  %d | %s\n", line, sourceLine))
		if column > 0 {
			lineNumWidth := len(fmt.Sprintf("%d", line))
			padding := lineNumWidth + 3 + column - 1
			sb.WriteString(strings.Repeat(" ", padding))
			sb.WriteString("^\n")
		}
	}

	if hint != "" {
		sb.WriteString(fmt.Sprintf("  hint: %s\n", hint))
	}

	return sb.String()
}

// New creates a new Parser
func New(l *lexer.Lexer) *Parser {
	p := &Parser{
		l:      l,
		errors: []string{},
	}

	p.prefixParseFns = make(map[lexer.TokenType]prefixParseFn)
	p.registerPrefix(lexer.TOKEN_IDENT, p.parseIdentifier)
	// Reserved-word relaxation: these keywords can appear as identifiers in
	// expression contexts. Syntactic positions (FOR..STEP, AS BYTES, top-level
	// TYPE-decl) are still recognized contextually before parseExpression runs.
	p.registerPrefix(lexer.TOKEN_STEP, p.parseIdentifier)
	p.registerPrefix(lexer.TOKEN_BYTES, p.parseIdentifier)
	p.registerPrefix(lexer.TOKEN_STRING_TYPE, p.parseIdentifier)
	p.registerPrefix(lexer.TOKEN_TYPE, p.parseIdentifier)
	p.registerPrefix(lexer.TOKEN_CONTINUE, p.parseIdentifier)
	// INPUT and EXIT are statements, but they are also the names of runtime
	// functions -- Input("Name? ") and Exit(1). In an expression there is no
	// statement to confuse them with, so they read as ordinary names there.
	p.registerPrefix(lexer.TOKEN_INPUT, p.parseIdentifier)
	p.registerPrefix(lexer.TOKEN_EXIT, p.parseIdentifier)
	p.registerPrefix(lexer.TOKEN_INT, p.parseIntegerLiteral)
	p.registerPrefix(lexer.TOKEN_FLOAT, p.parseFloatLiteral)
	p.registerPrefix(lexer.TOKEN_STRING, p.parseStringLiteral)
	p.registerPrefix(lexer.TOKEN_RAW_STRING, p.parseStringLiteral)
	p.registerPrefix(lexer.TOKEN_BYTE_STRING, p.parseByteStringLiteral)
	p.registerPrefix(lexer.TOKEN_TRUE, p.parseBooleanLiteral)
	p.registerPrefix(lexer.TOKEN_FALSE, p.parseBooleanLiteral)
	p.registerPrefix(lexer.TOKEN_NIL, p.parseNilLiteral)
	p.registerPrefix(lexer.TOKEN_LBRACE, p.parseJSONLiteral)
	p.registerPrefix(lexer.TOKEN_LBRACKET, p.parseArrayLiteral)
	p.registerPrefix(lexer.TOKEN_LPAREN, p.parseGroupedExpression)
	p.registerPrefix(lexer.TOKEN_MINUS, p.parsePrefixExpression)
	p.registerPrefix(lexer.TOKEN_PLUS, p.parsePrefixExpression)
	p.registerPrefix(lexer.TOKEN_NOT, p.parsePrefixExpression)
	p.registerPrefix(lexer.TOKEN_AT, p.parseAddressOf)
	p.registerPrefix(lexer.TOKEN_CARET, p.parseDereference)
	p.registerPrefix(lexer.TOKEN_LARROW, p.parseReceiveExpression)
	p.registerPrefix(lexer.TOKEN_MAKE_CHAN, p.parseMakeChan)
	p.registerPrefix(lexer.TOKEN_FUNCTION, p.parseFunctionLiteral)
	p.registerPrefix(lexer.TOKEN_SUB, p.parseFunctionLiteral)
	// `.field` shorthand inside WITH blocks. Outside a WITH this errors;
	// inside, it resolves to the current WITH receiver's member.
	p.registerPrefix(lexer.TOKEN_DOT, p.parseWithMember)

	p.infixParseFns = make(map[lexer.TokenType]infixParseFn)
	p.registerInfix(lexer.TOKEN_PLUS, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_MINUS, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_ASTERISK, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_SLASH, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_BACKSLASH, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_CARET, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_AMPERSAND, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_MOD, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_SHL, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_SHR, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_ASSIGN, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_NEQ, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_LT, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_GT, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_LTE, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_GTE, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_AND, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_OR, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_XOR, p.parseInfixExpression)
	p.registerInfix(lexer.TOKEN_LPAREN, p.parseCallExpression)
	p.registerInfix(lexer.TOKEN_LBRACKET, p.parseIndexExpression)
	p.registerInfix(lexer.TOKEN_DOT, p.parseMemberExpression)

	// Most reserved words can also be used as plain names.
	p.registerSoftKeywordPrefixes()

	p.registerPrefix(lexer.TOKEN_HASH, p.parseFileNumberArg)
	p.collectUserRoutines()

	// Read two tokens to initialize curToken and peekToken
	p.nextToken()
	p.nextToken()

	return p
}

func (p *Parser) registerPrefix(tokenType lexer.TokenType, fn prefixParseFn) {
	p.prefixParseFns[tokenType] = fn
}

func (p *Parser) registerInfix(tokenType lexer.TokenType, fn infixParseFn) {
	p.infixParseFns[tokenType] = fn
}

func (p *Parser) nextToken() {
	p.curToken = p.peekToken
	p.peekToken = p.l.NextToken()
	// A block comment is not there as far as the grammar goes -- unless it
	// runs over a line end, in which case (as in Go) it counts as one.
	for p.peekToken.Type == lexer.TOKEN_BLOCK_COMMENT {
		if strings.Contains(p.peekToken.Literal, "\n") {
			p.peekToken.Type, p.peekToken.Literal = lexer.TOKEN_NEWLINE, "\n"
			break
		}
		p.peekToken = p.l.NextToken()
	}
}

func (p *Parser) curTokenIs(t lexer.TokenType) bool {
	return p.curToken.Type == t
}

func (p *Parser) peekTokenIs(t lexer.TokenType) bool {
	return p.peekToken.Type == t
}

func (p *Parser) expectPeek(t lexer.TokenType) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	}
	p.peekError(t)
	return false
}

func (p *Parser) peekError(t lexer.TokenType) {
	var hint string
	switch t {
	case lexer.TOKEN_RPAREN:
		hint = "check for unmatched parentheses"
	case lexer.TOKEN_THEN:
		hint = "IF statements require THEN after the condition"
	case lexer.TOKEN_AS:
		hint = "variable declarations require AS followed by a type"
	case lexer.TOKEN_ASSIGN:
		hint = "use = for assignment"
	case lexer.TOKEN_IDENT:
		hint = "expected an identifier (variable or function name)"
	}

	msg := p.formatError(
		p.peekToken.Line,
		p.peekToken.Column,
		fmt.Sprintf("expected %s, got %s instead", t, p.peekToken.Type),
		hint,
	)
	p.errors = append(p.errors, msg)
}

func (p *Parser) Errors() []string {
	return p.errors
}

func (p *Parser) peekPrecedence() int {
	if p, ok := precedences[p.peekToken.Type]; ok {
		return p
	}
	if prec := p.peekWordOperator(); prec != 0 {
		return prec
	}
	return LOWEST
}

func (p *Parser) curPrecedence() int {
	if p, ok := precedences[p.curToken.Type]; ok {
		return p
	}
	if prec := wordOperator(p.curToken); prec != 0 {
		return prec
	}
	return LOWEST
}

// skipNewlines skips whatever separates one statement from the next: line
// ends, comments, and the colon that puts two statements on one line.
func (p *Parser) skipNewlines() {
	for p.curTokenIs(lexer.TOKEN_NEWLINE) || p.curTokenIs(lexer.TOKEN_COMMENT) || p.curTokenIs(lexer.TOKEN_COLON) {
		p.nextToken()
	}
}

// skipPeekNewlines advances past newlines in the peek position
func (p *Parser) skipPeekNewlines() {
	for p.peekTokenIs(lexer.TOKEN_NEWLINE) || p.peekTokenIs(lexer.TOKEN_COMMENT) {
		p.nextToken()
	}
}

// ParseProgram parses the entire program
func (p *Parser) ParseProgram() *Program {
	program := &Program{}
	program.Statements = []Statement{}

	for !p.curTokenIs(lexer.TOKEN_EOF) {
		p.skipNewlines()
		if p.curTokenIs(lexer.TOKEN_EOF) {
			break
		}

		program.Statements = appendStatement(program.Statements, p.parseStatement())
		if p.abortBlock {
			p.abortBlock = false
			continue
		}
		p.nextToken()
	}

	program.DefTypes = p.defSteps
	return program
}

func (p *Parser) parseStatement() Statement {
	if !p.enter() {
		p.depth--
		return nil
	}
	defer p.leave(1)
	// A reserved word followed by `=`, `[`, `,` or `.` is being used as a
	// variable name, not as a statement.
	if softKeywords[p.curToken.Type] && p.peekMakesName() {
		return p.parseAssignmentOrExpression()
	}
	// The rest of a NEXT j, i that had no loop left to close.
	if p.nextList && p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextList = false
		p.errorAt(p.curToken, "NEXT names more loops than are open", "each name after NEXT closes one FOR")
		for !p.peekTokenIs(lexer.TOKEN_NEWLINE) && !p.peekTokenIs(lexer.TOKEN_EOF) {
			p.nextToken()
		}
		return nil
	}
	// A SUB of the program's own that happens to be named after a reserved
	// word, called the classic way: Explicit v
	if nameOnlyKeywords[p.curToken.Type] && p.userRoutines[strings.ToUpper(p.curToken.Literal)] && p.peekStartsArgument() {
		return p.parseBareCall()
	}

	switch p.curToken.Type {
	case lexer.TOKEN_ERROR_TYPE:
		// ERROR n raises run-time error n.
		if p.peekIsOperand() {
			tok := p.curToken
			p.nextToken()
			code := p.parseExpression(LOWEST)
			if code == nil {
				return nil
			}
			return callStmt(tok, "RaiseError", code)
		}
		return p.parseExpressionStatement()
	case lexer.TOKEN_INT:
		// A classic line number: 10 PRINT "HELLO". (A number followed by an
		// operator is just an expression.)
		if _, isOperator := p.infixParseFns[p.peekToken.Type]; !isOperator {
			return p.parseNumberedLine()
		}
		return p.parseExpressionStatement()
	case lexer.TOKEN_QUESTION:
		// ? is the classic shorthand for PRINT
		return p.parsePrintStatement()
	case lexer.TOKEN_GOSUB:
		return p.parseGosubStatement()
	case lexer.TOKEN_END:
		if isStmtEnd(p.peekToken.Type) {
			return p.parseEndStatement()
		}
		if p.peekTokenIs(lexer.TOKEN_IF) {
			p.errorAt(p.curToken, "END IF without IF", "check that the block above it is opened and closed properly")
		} else {
			p.errorAt(p.curToken, "unexpected END "+p.peekToken.Literal,
				"there is no open block here for it to close")
		}
		p.nextToken()
		return nil
	case lexer.TOKEN_NEXT, lexer.TOKEN_WEND, lexer.TOKEN_LOOP, lexer.TOKEN_ENDIF,
		lexer.TOKEN_ELSE, lexer.TOKEN_ELSEIF, lexer.TOKEN_CASE, lexer.TOKEN_THEN:
		// A block keyword with no block open for it.
		without := map[lexer.TokenType]string{
			lexer.TOKEN_NEXT: "NEXT without FOR", lexer.TOKEN_WEND: "WEND without WHILE",
			lexer.TOKEN_LOOP: "LOOP without DO", lexer.TOKEN_ENDIF: "END IF without IF",
			lexer.TOKEN_ELSE: "ELSE without IF", lexer.TOKEN_ELSEIF: "ELSEIF without IF",
			lexer.TOKEN_CASE: "CASE outside SELECT CASE", lexer.TOKEN_THEN: "THEN without IF",
		}
		p.errorAt(p.curToken, without[p.curToken.Type], "check that the block above it is opened and closed properly")
		// Skip the rest of the line so one slip gives one message.
		for !p.peekTokenIs(lexer.TOKEN_NEWLINE) && !p.peekTokenIs(lexer.TOKEN_EOF) {
			p.nextToken()
		}
		return nil
	case lexer.TOKEN_IMPORT:
		return p.parseImportStatement()
	case lexer.TOKEN_DIM:
		return p.parseDimList(false)
	case lexer.TOKEN_STATIC:
		return p.parseDimList(true)
	case lexer.TOKEN_SHARED:
		return p.parseSharedStatement()
	case lexer.TOKEN_CGO_BLOCK:
		return &CgoStatement{Token: p.curToken, Text: p.curToken.Literal}
	case lexer.TOKEN_OPTION:
		return p.parseOptionStatement()
	case lexer.TOKEN_DECLARE:
		return p.parseDeclareStatement()
	case lexer.TOKEN_CALL:
		return p.parseCallStatement()
	case lexer.TOKEN_WITH:
		return p.parseWithStatement()
	case lexer.TOKEN_ONERR:
		return p.parseOnErrStatement()
	case lexer.TOKEN_DOT:
		// `.field = value` or `.field()` at statement-start (inside WITH).
		return p.parseAssignmentOrExpression()
	case lexer.TOKEN_REDIM:
		return p.parseReDimStatement()
	case lexer.TOKEN_LET:
		return p.parseLetStatement()
	case lexer.TOKEN_CONST:
		return p.parseConstList()
	case lexer.TOKEN_PRINT:
		return p.parsePrintStatement()
	case lexer.TOKEN_INPUT:
		// `INPUT name` is the statement; `Input("prompt")` is a call to the
		// runtime function of the same name. The bracket tells them apart.
		if p.peekTokenIs(lexer.TOKEN_LPAREN) {
			return p.parseAssignmentOrExpression()
		}
		return p.parseInputStatement()
	case lexer.TOKEN_IF:
		return p.parseIfStatement()
	case lexer.TOKEN_FOR:
		return p.parseForStatement()
	case lexer.TOKEN_WHILE:
		return p.parseWhileStatement()
	case lexer.TOKEN_DO:
		return p.parseDoLoopStatement()
	case lexer.TOKEN_SELECT:
		return p.parseSelectStatement()
	case lexer.TOKEN_TYPE:
		// Type declarations are `TYPE Name ...`. If the next token is not a
		// name (e.g. `TYPE = 5`, `TYPE.Method()`), treat TYPE as an identifier
		// referring to a user variable named `TYPE`.
		if p.isIdentLike(p.peekToken.Type) {
			return p.parseTypeStatement()
		}
		return p.parseAssignmentOrExpression()
	case lexer.TOKEN_STEP, lexer.TOKEN_BYTES, lexer.TOKEN_STRING_TYPE:
		// These reserved words can stand in as identifiers at statement start
		// (assignments, expressions). Their keyword meaning is consumed
		// contextually inside FOR / type specs.
		return p.parseAssignmentOrExpression()
	case lexer.TOKEN_SUB:
		return p.parseSubStatement()
	case lexer.TOKEN_FUNCTION:
		return p.parseFunctionStatement()
	case lexer.TOKEN_RETURN:
		return p.parseReturnStatement()
	case lexer.TOKEN_EXIT:
		// `EXIT FOR` is the statement; `Exit(1)` is a call to the runtime
		// function that stops the program. Without this check `Exit(1)`
		// parsed as an EXIT statement with a exit-type of "(" and then
		// quietly generated nothing at all.
		if p.peekTokenIs(lexer.TOKEN_LPAREN) {
			return p.parseAssignmentOrExpression()
		}
		return p.parseExitStatement()
	case lexer.TOKEN_CONTINUE:
		// CONTINUE is a contextual keyword. It only means "skip to the next
		// iteration" when it stands alone or is followed by the loop kind
		// (CONTINUE FOR / WHILE / DO). Anywhere else -- `CONTINUE = 5`,
		// `CONTINUE.Reset()`, `CONTINUE(x)` -- it is an ordinary identifier,
		// so programs that already use CONTINUE as a name keep working.
		if p.peekTokenIs(lexer.TOKEN_FOR) || p.peekTokenIs(lexer.TOKEN_WHILE) ||
			p.peekTokenIs(lexer.TOKEN_DO) || isStmtEnd(p.peekToken.Type) ||
			p.peekTokenIs(lexer.TOKEN_IDENT) || p.peekTokenIs(lexer.TOKEN_INT) {
			return p.parseContinueStatement()
		}
		return p.parseAssignmentOrExpression()
	case lexer.TOKEN_GOTO:
		return p.parseGotoStatement()
	case lexer.TOKEN_SPAWN:
		return p.parseSpawnStatement()
	case lexer.TOKEN_DEFER:
		return p.parseDeferStatement()
	case lexer.TOKEN_SEND:
		return p.parseSendStatement()
	case lexer.TOKEN_RECEIVE:
		return p.parseReceiveStatement()
	case lexer.TOKEN_IDENT:
		// LINE INPUT (two-keyword statement; LINE is not a reserved word
		// so it lexes as IDENT).
		if strings.EqualFold(p.curToken.Literal, "LINE") && p.peekTokenIs(lexer.TOKEN_INPUT) {
			return p.parseLineInputStatement()
		}
		// The classic statement words (SWAP, DATA, CLS, OPEN ...) are not
		// reserved; they are recognised here by what follows them.
		if stmt, handled := p.parseClassicStatement(); handled {
			return stmt
		}
		// Check if it's a label (identifier followed by colon)
		if p.peekTokenIs(lexer.TOKEN_COLON) {
			return p.parseLabelStatement()
		}
		// A SUB called the classic way, without brackets: Greet "World", 3
		if p.peekStartsArgument() {
			return p.parseBareCall()
		}
		// Otherwise it's an assignment or expression
		return p.parseAssignmentOrExpression()
	case lexer.TOKEN_LPAREN:
		// Could be a grouped expression that's assigned to
		// e.g., (^ptr).field = value
		return p.parseAssignmentOrExpression()
	case lexer.TOKEN_CARET:
		// Could be a dereference that's assigned to
		// e.g., ^ptr = value
		return p.parseAssignmentOrExpression()
	default:
		return p.parseExpressionStatement()
	}
}

func (p *Parser) parseImportStatement() *ImportStatement {
	stmt := &ImportStatement{Token: p.curToken}

	// Check for blank import: IMPORT _ "package"
	if p.peekTokenIs(lexer.TOKEN_IDENT) && p.peekToken.Literal == "_" {
		p.nextToken() // consume _
		stmt.Alias = "_"
	} else if p.peekTokenIs(lexer.TOKEN_DOT) {
		// Dot import: IMPORT . "package" brings its names in unqualified.
		p.nextToken()
		stmt.Alias = "."
	}

	if !p.expectPeek(lexer.TOKEN_STRING) {
		return nil
	}

	stmt.Package = p.curToken.Literal
	// "path@version" asks for one particular version of the module.
	if at := strings.LastIndex(stmt.Package, "@"); at > 0 {
		stmt.Package, stmt.Version = stmt.Package[:at], stmt.Package[at+1:]
	}

	// Check for optional AS alias (only if we didn't already get blank import)
	//
	// The alias accepts the reserved words that are allowed as names
	// elsewhere, so `IMPORT "bytes" AS bytes` works -- the obvious alias for
	// a package is usually its own name, and refusing it was a nasty
	// surprise for exactly the packages whose names we happen to use as
	// keywords (bytes, strings).
	if stmt.Alias == "" && p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		if !p.expectPeekIdentLike() {
			return nil
		}
		stmt.Alias = p.curToken.Literal
	}

	return stmt
}

// parseDeclareStatement consumes a QB-style forward declaration:
//
//	DECLARE SUB Name(params)
//	DECLARE FUNCTION Name(params) AS T
//
// DBasic auto-resolves forward references, so we accept the syntax and
// emit nothing. Returns an empty BlockStatement so the parser's statement
// loop continues without producing anything in the output AST.
// parseLineInputStatement parses `LINE INPUT [prompt$,] var$`. Curtoken
// is the IDENT "LINE"; we consume INPUT and the optional prompt + var.
func (p *Parser) parseLineInputStatement() *LineInputStatement {
	stmt := &LineInputStatement{Token: p.curToken}
	p.nextToken() // consume INPUT

	// LINE INPUT #n, var  reads a whole line from an open file.
	if p.peekTokenIs(lexer.TOKEN_HASH) {
		stmt.File = p.parseFileNumber()
		p.nextToken()
		stmt.Target = p.parseExpression(LESSGREATER)
	} else {
		p.nextToken() // step onto first token after INPUT
		first := p.parseExpression(LESSGREATER)
		if p.peekTokenIs(lexer.TOKEN_COMMA) || p.peekTokenIs(lexer.TOKEN_SEMICOLON) {
			// `LINE INPUT prompt, var` — first was the prompt expression.
			p.nextToken() // consume separator
			p.nextToken() // step onto var
			stmt.Prompt = first
			stmt.Target = p.parseExpression(LESSGREATER)
		} else {
			stmt.Target = first
		}
	}
	if stmt.Target == nil {
		p.errorAt(p.curToken, "LINE INPUT requires a variable to read into",
			"use LINE INPUT varName or LINE INPUT \"Prompt: \", varName")
		return nil
	}
	if ident, ok := stmt.Target.(*Identifier); ok {
		stmt.Var = ident
	}
	return stmt
}

// parseWithStatement parses `WITH expr` ... `END WITH`. The receiver
// expression itself is pushed onto the parser's WITH stack so any
// `.field` shorthand in the body parses as `receiver.field` directly —
// QB-style. This way assignments through `.field` reach the original
// receiver instead of a copy. The receiver is re-evaluated per access,
// so users wanting to bind a function-call result should assign it to
// a variable first.
func (p *Parser) parseWithStatement() *WithStatement {
	stmt := &WithStatement{Token: p.curToken}
	p.nextToken()
	stmt.Receiver = p.parseExpression(LOWEST)
	stmt.Synthetic = nil

	// Push the original receiver expression onto the stack.
	p.withStack = append(p.withStack, stmt.Receiver)

	p.nextToken()
	p.skipNewlines()
	stmt.Body = p.parseBlockStatementUntilEnd("WITH")

	p.withStack = p.withStack[:len(p.withStack)-1]
	return stmt
}

// parseWithMember handles the `.field` prefix syntax used inside WITH
// blocks. We resolve it against the top of the parser's WITH stack and
// produce a plain MemberExpression so codegen treats it like any other
// member access.
func (p *Parser) parseWithMember() Expression {
	if len(p.withStack) == 0 {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"`.field` shorthand only valid inside a WITH block",
			"wrap your member access with WITH obj ... END WITH")
		p.errors = append(p.errors, msg)
		return nil
	}
	if !p.isIdentLike(p.peekToken.Type) && !p.isKeywordToken(p.peekToken.Type) {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"expected member name after `.`",
			"use .fieldName or .MethodName")
		p.errors = append(p.errors, msg)
		return nil
	}
	p.nextToken()
	member := &Identifier{Token: p.curToken, Value: p.curToken.Literal}
	receiver := p.withStack[len(p.withStack)-1]
	return &MemberExpression{Token: p.curToken, Object: receiver, Member: member}
}

func (p *Parser) parseDeclareStatement() Statement {
	if !p.peekTokenIs(lexer.TOKEN_SUB) && !p.peekTokenIs(lexer.TOKEN_FUNCTION) {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"DECLARE must be followed by SUB or FUNCTION",
			"use DECLARE SUB Name(params) or DECLARE FUNCTION Name(params) AS T")
		p.errors = append(p.errors, msg)
		return nil
	}
	p.nextToken() // SUB or FUNCTION
	if !p.expectPeekIdentLike() {
		return nil
	}
	// DECLARE SUB Name, with no brackets, is a SUB that takes nothing. The
	// parameters of a DECLARE may also be the classic bare names (x, n%).
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		depth := 1
		for depth > 0 && !p.peekTokenIs(lexer.TOKEN_NEWLINE) && !p.peekTokenIs(lexer.TOKEN_EOF) {
			p.nextToken()
			switch p.curToken.Type {
			case lexer.TOKEN_LPAREN:
				depth++
			case lexer.TOKEN_RPAREN:
				depth--
			}
		}
		if depth != 0 {
			p.errorAt(p.curToken, "DECLARE: the parameter list is not closed", "")
			return nil
		}
	} else if !isStmtEnd(p.peekToken.Type) && !p.peekTokenIs(lexer.TOKEN_AS) && !p.peekTokenIs(lexer.TOKEN_STATIC) {
		p.peekError(lexer.TOKEN_LPAREN)
		return nil
	}
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		_ = p.parseTypeSpec()
	}
	p.acceptStaticRoutine()
	return &BlockStatement{Token: p.curToken, Statements: nil}
}

// parseCallStatement parses `CALL Name(args)` as an ordinary call expression.
// CALL is optional in QB; we strip it and parse what follows as a normal call.
func (p *Parser) parseCallStatement() Statement {
	p.nextToken() // step past CALL onto the identifier
	expr := p.parseExpression(LOWEST)
	return &ExpressionStatement{Token: p.curToken, Expression: expr}
}

func (p *Parser) parseOptionStatement() *OptionStatement {
	stmt := &OptionStatement{Token: p.curToken}
	p.nextToken()
	switch p.curToken.Type {
	case lexer.TOKEN_EXPLICIT:
		stmt.Kind = "EXPLICIT"
	case lexer.TOKEN_BASE:
		stmt.Kind = "BASE"
		if !p.expectPeek(lexer.TOKEN_INT) {
			return nil
		}
		v, err := strconv.Atoi(p.curToken.Literal)
		if err != nil || (v != 0 && v != 1) {
			msg := p.formatError(p.curToken.Line, p.curToken.Column,
				"OPTION BASE expects 0 or 1",
				"use OPTION BASE 0 or OPTION BASE 1")
			p.errors = append(p.errors, msg)
			return nil
		}
		stmt.Value = v
	case lexer.TOKEN_IDENT:
		if strings.EqualFold(p.curToken.Literal, "IMPLICIT") {
			stmt.Kind = "IMPLICIT"
			return stmt
		}
		fallthrough
	default:
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"unknown OPTION pragma: "+p.curToken.Literal,
			"supported: OPTION EXPLICIT, OPTION IMPLICIT, OPTION BASE 0|1")
		p.errors = append(p.errors, msg)
		return nil
	}
	return stmt
}

func (p *Parser) parseSharedStatement() *SharedStatement {
	stmt := &SharedStatement{Token: p.curToken}
	if !p.expectPeekIdentLike() {
		return nil
	}
	stmt.Names = append(stmt.Names, &Identifier{Token: p.curToken, Value: p.curToken.Literal})
	// Optional `AS T` per name (QB syntax) — accept and discard.
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		_ = p.parseTypeSpec()
	}
	for p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		if !p.expectPeekIdentLike() {
			return nil
		}
		stmt.Names = append(stmt.Names, &Identifier{Token: p.curToken, Value: p.curToken.Literal})
		if p.peekTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			p.nextToken()
			_ = p.parseTypeSpec()
		}
	}
	return stmt
}

func (p *Parser) parseReDimStatement() *ReDimStatement {
	stmt := &ReDimStatement{Token: p.curToken}

	if p.peekTokenIs(lexer.TOKEN_PRESERVE) {
		p.nextToken()
		stmt.Preserve = true
	}

	if !p.expectPeekIdentLike() {
		return nil
	}
	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}
	var ok bool
	if stmt.Dims, stmt.Lowers, ok = p.parseBounds(); !ok {
		return nil
	}
	stmt.ArraySize = stmt.Dims[0]

	// The element type may be left off: the list already has one.
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		stmt.Type = p.parseTypeSpec()
	}

	return stmt
}

func (p *Parser) parseLetStatement() Statement {
	tok := p.curToken
	p.nextToken()
	stmt := p.parseAssignmentOrExpression()
	// `LET x = 5` gives x a value, creating it if this is its first use.
	// `LET a(i) = 5` and `LET p.x = 5` are ordinary assignments.
	if as, ok := stmt.(*AssignmentStatement); ok && as != nil && as.Operator == "" {
		if id, isName := as.Left.(*Identifier); isName {
			return &LetStatement{Token: tok, Name: id, Value: as.Value}
		}
	}
	return stmt
}

func (p *Parser) parseTypeSpec() *TypeSpec {
	if !p.enter() {
		p.depth--
		return nil
	}
	defer p.leave(1)
	spec := &TypeSpec{Token: p.curToken}

	// A struct with no name: TYPE{X AS INTEGER, Y AS INTEGER}
	if p.curTokenIs(lexer.TOKEN_TYPE) && p.peekTokenIs(lexer.TOKEN_LBRACE) && p.structTypeAhead() {
		if !p.parseStructTypeFields(spec) {
			return nil
		}
		return spec
	}

	switch p.curToken.Type {
	case lexer.TOKEN_FUNCTION, lexer.TOKEN_SUB:
		return p.parseFuncTypeSpec()
	case lexer.TOKEN_ELLIPSIS:
		// `...T`: the last parameter takes any number of arguments.
		p.nextToken()
		elem := p.parseTypeSpec()
		if elem != nil {
			elem.Variadic = true
		}
		return elem
	case lexer.TOKEN_LBRACKET:
		// Slice type: []TYPE, or a fixed-size Go array: [16]TYPE
		if p.peekTokenIs(lexer.TOKEN_ELLIPSIS) {
			p.nextToken() // [...]T: the length is counted from a literal
			spec.AutoLen = true
		} else if !p.peekTokenIs(lexer.TOKEN_RBRACKET) {
			p.nextToken()
			spec.ArraySize = p.parseExpression(LOWEST)
		}
		if !p.expectPeek(lexer.TOKEN_RBRACKET) {
			return nil
		}
		p.nextToken() // move to element type
		spec.IsArray = true
		spec.ElementType = p.parseTypeSpec()
		if spec.ElementType != nil {
			spec.Name = "[]" + spec.ElementType.Name
		}
	case lexer.TOKEN_POINTER:
		spec.IsPointer = true
		if !p.expectPeek(lexer.TOKEN_TO) {
			return nil
		}
		p.nextToken()
		spec.ElementType = p.parseTypeSpec()
	case lexer.TOKEN_CHAN:
		spec.IsChannel = true
		if !p.expectPeek(lexer.TOKEN_OF) {
			return nil
		}
		p.nextToken()
		spec.ElementType = p.parseTypeSpec()
	case lexer.TOKEN_RECEIVE, lexer.TOKEN_SEND:
		// Directional channel: `RECEIVE CHAN OF T` (<-chan T) or
		// `SEND CHAN OF T` (chan<- T).
		if p.curToken.Type == lexer.TOKEN_RECEIVE {
			spec.ChanDir = ChanRecv
		} else {
			spec.ChanDir = ChanSend
		}
		if !p.expectPeek(lexer.TOKEN_CHAN) {
			return nil
		}
		spec.IsChannel = true
		if !p.expectPeek(lexer.TOKEN_OF) {
			return nil
		}
		p.nextToken()
		spec.ElementType = p.parseTypeSpec()
	case lexer.TOKEN_MAP:
		// MAP OF KeyType TO ValueType
		spec.IsMap = true
		if !p.expectPeek(lexer.TOKEN_OF) {
			return nil
		}
		p.nextToken()
		spec.KeyType = p.parseTypeSpec()
		if !p.expectPeek(lexer.TOKEN_TO) {
			return nil
		}
		p.nextToken()
		spec.ElementType = p.parseTypeSpec()
	case lexer.TOKEN_ANY:
		spec.Name = "ANY"
	case lexer.TOKEN_ERROR_TYPE:
		spec.Name = "ERROR"
	default:
		if !p.curTokenIs(lexer.TOKEN_IDENT) && !lexer.IsKeywordToken(p.curToken.Type) {
			p.errorAt(p.curToken, "expected a type name",
				"for example INTEGER, STRING, []DOUBLE, POINTER TO Thing, MAP OF STRING TO INTEGER")
			return nil
		}
		typeName := p.curToken.Literal
		// Check for package.Type syntax (e.g., tea.Model)
		if p.peekTokenIs(lexer.TOKEN_DOT) {
			p.nextToken() // consume dot
			p.nextToken() // consume type name
			if !p.curTokenIs(lexer.TOKEN_IDENT) && !lexer.IsKeywordToken(p.curToken.Type) {
				p.errorAt(p.curToken, "expected a type name after the dot", "for example time.Duration")
				return nil
			}
			typeName = typeName + "." + p.curToken.Literal
			spec.Name = typeName // Keep original case for Go types
		} else {
			spec.Name = strings.ToUpper(typeName)
		}
		// STRING * 20: a string that is always exactly that long.
		if spec.Name == "STRING" && p.peekTokenIs(lexer.TOKEN_ASTERISK) {
			p.nextToken()
			p.nextToken()
			switch {
			case p.curTokenIs(lexer.TOKEN_INT):
				spec.FixedLen = p.parseIntegerLiteral()
			case p.curTokenIs(lexer.TOKEN_IDENT):
				spec.FixedLen = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
			}
			if spec.FixedLen == nil {
				p.errorAt(p.curToken, "expected the length of the string after *",
					"a fixed-length string is written STRING * 20, or STRING * a constant")
				return nil
			}
			return spec
		}
		p.parseTypeArgs(spec)
	}

	return spec
}

// parseTypeArgs reads the type arguments of a generic type, if the next
// token is OF:
//
//	atomic.Pointer OF Config      list.Pair OF (STRING, INTEGER)
func (p *Parser) parseTypeArgs(spec *TypeSpec) {
	if !p.peekTokenIs(lexer.TOKEN_OF) {
		return
	}
	p.nextToken()
	p.nextToken()
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		for !p.curTokenIs(lexer.TOKEN_RPAREN) && !p.curTokenIs(lexer.TOKEN_EOF) {
			spec.TypeArgs = append(spec.TypeArgs, p.parseTypeSpec())
			if p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken()
			}
			p.nextToken()
		}
	} else {
		spec.TypeArgs = append(spec.TypeArgs, p.parseTypeSpec())
	}
}

func (p *Parser) parsePrintStatement() *PrintStatement {
	stmt := &PrintStatement{Token: p.curToken}
	stmt.Values = []Expression{}
	stmt.Separators = []string{}

	// PRINT #n, ...  writes to an open file.
	if p.peekTokenIs(lexer.TOKEN_HASH) {
		stmt.File = p.parseFileNumber()
	}

	// PRINT USING "###.##"; x  formats numbers to a picture. USING is not a
	// reserved word, so check that it is not simply a variable being printed.
	if p.peekIsWord("USING") {
		p.nextToken()
		_, isOperator := p.infixParseFns[p.peekToken.Type]
		if isStmtEnd(p.peekToken.Type) || isOperator ||
			p.peekTokenIs(lexer.TOKEN_SEMICOLON) || p.peekTokenIs(lexer.TOKEN_COMMA) {
			v := p.parseExpression(LOWEST)
			stmt.Items = append(stmt.Items, PrintItem{Value: v})
			stmt.Values = append(stmt.Values, v)
		} else {
			p.nextToken()
			stmt.Using = p.parseExpression(LOWEST)
			if p.peekTokenIs(lexer.TOKEN_SEMICOLON) || p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken()
			}
		}
	}

	for !isStmtEnd(p.peekToken.Type) {
		if p.peekTokenIs(lexer.TOKEN_SEMICOLON) || p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			stmt.Items = append(stmt.Items, PrintItem{Sep: p.curToken.Literal})
			stmt.Separators = append(stmt.Separators, p.curToken.Literal)
			continue
		}
		p.nextToken()
		v := p.parseExpression(LOWEST)
		if v == nil {
			return nil
		}
		stmt.Items = append(stmt.Items, PrintItem{Value: v})
		stmt.Values = append(stmt.Values, v)
	}

	return stmt
}

func (p *Parser) parseInputStatement() *InputStatement {
	stmt := &InputStatement{Token: p.curToken}

	if p.peekTokenIs(lexer.TOKEN_HASH) {
		// INPUT #n, a, b  reads values from an open file.
		stmt.File = p.parseFileNumber()
	} else {
		// `INPUT; "prompt"; x` -- the leading semicolon (stay on this line)
		// is accepted and makes no difference here.
		if p.peekTokenIs(lexer.TOKEN_SEMICOLON) {
			p.nextToken()
		}
		if p.peekTokenIs(lexer.TOKEN_STRING) {
			p.nextToken()
			stmt.Prompt = &StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
			if !p.peekTokenIs(lexer.TOKEN_SEMICOLON) && !p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.errorAt(p.peekToken, "expected ; or , after the INPUT prompt",
					"use: INPUT \"Your name\"; name")
				return nil
			}
			p.nextToken()
		}
	}

	for {
		p.nextToken()
		target := p.parseExpression(LESSGREATER)
		if target == nil {
			p.errorAt(p.curToken, "INPUT needs a variable to read into",
				"use: INPUT name   or   INPUT \"Prompt\"; a, b")
			return nil
		}
		stmt.Targets = append(stmt.Targets, target)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	if id, ok := stmt.Targets[0].(*Identifier); ok {
		stmt.Variable = id
	}

	return stmt
}

func (p *Parser) parseIfStatement() *IfStatement {
	stmt := &IfStatement{Token: p.curToken}

	p.nextToken()
	stmt.Condition = p.parseExpression(LOWEST)

	// The oldest form of all: IF x > 5 GOTO 100
	if p.peekTokenIs(lexer.TOKEN_GOTO) {
		p.nextToken()
		jump := p.parseGotoStatement()
		if jump == nil {
			return nil
		}
		stmt.Consequence = &BlockStatement{Token: p.curToken, Statements: []Statement{jump}}
		return stmt
	}

	if !p.expectPeek(lexer.TOKEN_THEN) {
		return nil
	}

	// `IF x THEN ' why` is still a block IF: the comment is not a statement.
	if p.peekTokenIs(lexer.TOKEN_COMMENT) {
		p.nextToken()
	}

	// Single-line IF: IF cond THEN statements [ELSE statements]
	// Several statements may share the branch, separated by colons, and a
	// bare line number means GOTO that line.
	if !p.peekTokenIs(lexer.TOKEN_NEWLINE) && !p.peekTokenIs(lexer.TOKEN_EOF) {
		p.nextToken()
		stmt.Consequence = p.parseInlineBranch()
		if p.peekTokenIs(lexer.TOKEN_ELSE) {
			p.nextToken() // consume ELSE
			p.nextToken() // step onto the alternative's first token
			stmt.Alternative = p.parseInlineBranch()
		}
		return stmt
	}

	p.nextToken()
	stmt.Consequence = p.parseBlockStatement(lexer.TOKEN_ENDIF, lexer.TOKEN_ELSE, lexer.TOKEN_ELSEIF)

	// Handle ELSEIF clauses
	for p.curTokenIs(lexer.TOKEN_ELSEIF) {
		elseif := &ElseIfClause{Token: p.curToken}
		p.nextToken()
		elseif.Condition = p.parseExpression(LOWEST)
		if !p.expectPeek(lexer.TOKEN_THEN) {
			return nil
		}
		p.nextToken()
		elseif.Consequence = p.parseBlockStatement(lexer.TOKEN_ENDIF, lexer.TOKEN_ELSE, lexer.TOKEN_ELSEIF)
		stmt.ElseIfs = append(stmt.ElseIfs, elseif)
	}

	// Handle ELSE
	if p.curTokenIs(lexer.TOKEN_ELSE) {
		p.nextToken()
		stmt.Alternative = p.parseBlockStatement(lexer.TOKEN_ENDIF)
	}

	return stmt
}

// parseInlineBranch parses one branch of a single-line IF: one or more
// statements separated by colons, ending at ELSE or the end of the line.
// The current token is the first token of the branch.
func (p *Parser) parseInlineBranch() *BlockStatement {
	block := &BlockStatement{Token: p.curToken}
	for {
		if p.curTokenIs(lexer.TOKEN_INT) {
			// IF x THEN 100  means  IF x THEN GOTO 100
			block.Statements = append(block.Statements, &GotoStatement{Token: p.curToken, Label: p.curToken.Literal})
		} else {
			block.Statements = appendStatement(block.Statements, p.parseStatement())
		}
		if !p.peekTokenIs(lexer.TOKEN_COLON) {
			break
		}
		p.nextToken() // the colon
		if isStmtEnd(p.peekToken.Type) {
			break
		}
		p.nextToken()
	}
	return block
}

func (p *Parser) parseForStatement() Statement {
	tok := p.curToken

	if !p.expectPeekIdentLike() {
		return nil
	}

	// FOR EACH item IN list. EACH is not reserved, so a loop counter that
	// happens to be called `each` (FOR each = 1 TO 5) still works.
	if p.curIsWord("EACH") && !p.peekTokenIs(lexer.TOKEN_ASSIGN) {
		return p.parseForEach(tok)
	}

	stmt := &ForStatement{Token: tok}

	stmt.Variable = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	if !p.expectPeek(lexer.TOKEN_ASSIGN) {
		return nil
	}

	p.nextToken()
	stmt.Start = p.parseExpression(LOWEST)

	if !p.expectPeek(lexer.TOKEN_TO) {
		return nil
	}

	p.nextToken()
	stmt.End = p.parseExpression(LOWEST)

	// Optional STEP
	if p.peekTokenIs(lexer.TOKEN_STEP) {
		p.nextToken()
		p.nextToken()
		stmt.Step = p.parseExpression(LOWEST)
	}

	p.nextToken()
	stmt.Body = p.parseBlockStatement(lexer.TOKEN_NEXT)
	p.finishNext()

	return stmt
}

func (p *Parser) parseWhileStatement() *WhileStatement {
	stmt := &WhileStatement{Token: p.curToken}

	p.nextToken()
	stmt.Condition = p.parseExpression(LOWEST)

	p.nextToken()
	stmt.Body = p.parseBlockStatement(lexer.TOKEN_WEND)

	return stmt
}

func (p *Parser) parseDoLoopStatement() *DoLoopStatement {
	stmt := &DoLoopStatement{Token: p.curToken}

	// Check for DO WHILE or DO UNTIL at the start
	if p.peekTokenIs(lexer.TOKEN_WHILE) {
		stmt.IsPreCondition = true
		stmt.IsWhile = true
		p.nextToken()
		p.nextToken()
		stmt.Condition = p.parseExpression(LOWEST)
	} else if p.peekTokenIs(lexer.TOKEN_UNTIL) {
		stmt.IsPreCondition = true
		stmt.IsWhile = false
		p.nextToken()
		p.nextToken()
		stmt.Condition = p.parseExpression(LOWEST)
	}

	p.nextToken()
	stmt.Body = p.parseBlockStatement(lexer.TOKEN_LOOP)

	// Check for LOOP WHILE or LOOP UNTIL
	if p.peekTokenIs(lexer.TOKEN_WHILE) {
		stmt.IsWhile = true
		p.nextToken()
		p.nextToken()
		stmt.Condition = p.parseExpression(LOWEST)
	} else if p.peekTokenIs(lexer.TOKEN_UNTIL) {
		stmt.IsWhile = false
		p.nextToken()
		p.nextToken()
		stmt.Condition = p.parseExpression(LOWEST)
	}

	return stmt
}

func (p *Parser) parseSelectStatement() Statement {
	// Three statements start with SELECT:
	//   SELECT CASE x     choose by value
	//   SELECT TYPE v     choose by what is inside an ANY value
	//   SELECT            wait on several channels
	if p.peekTokenIs(lexer.TOKEN_TYPE) {
		return p.parseTypeSwitch()
	}
	if p.peekTokenIs(lexer.TOKEN_NEWLINE) || p.peekTokenIs(lexer.TOKEN_COMMENT) {
		return p.parseChanSelect()
	}

	stmt := &SelectStatement{Token: p.curToken}

	if !p.expectPeek(lexer.TOKEN_CASE) {
		return nil
	}

	p.nextToken()
	stmt.TestExpr = p.parseExpression(LOWEST)

	p.nextToken()
	p.skipNewlines()
	// A line number in front of the first CASE (160 CASE 1).
	if p.curTokenIs(lexer.TOKEN_INT) && p.peekTokenIs(lexer.TOKEN_CASE) {
		p.nextToken()
	}

	// Parse CASE clauses
	for p.curTokenIs(lexer.TOKEN_CASE) {
		if p.peekTokenIs(lexer.TOKEN_ELSE) {
			// CASE ELSE
			p.nextToken()
			p.nextToken()
			stmt.Default = p.parseBlockStatement(lexer.TOKEN_END, lexer.TOKEN_CASE)
		} else {
			caseClause := &CaseClause{Token: p.curToken}

			// Each entry is a value, a range (1 TO 5) or a comparison (IS > 5).
			for {
				p.nextToken()
				if !p.parseCaseValue(caseClause) {
					return nil
				}
				if !p.peekTokenIs(lexer.TOKEN_COMMA) {
					break
				}
				p.nextToken()
			}

			p.nextToken()
			caseClause.Body = p.parseBlockStatement(lexer.TOKEN_CASE, lexer.TOKEN_END)
			stmt.Cases = append(stmt.Cases, caseClause)
		}
	}

	// Expect END SELECT
	if p.curTokenIs(lexer.TOKEN_END) && !p.abortBlock {
		p.nextToken() // skip SELECT after END
	}

	return stmt
}

func (p *Parser) parseTypeStatement() *TypeStatement {
	stmt := &TypeStatement{Token: p.curToken}

	if !p.expectPeekIdentLike() {
		return nil
	}

	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Generic: TYPE Stack(OF T) ... END TYPE
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		if !p.peekTokenIs(lexer.TOKEN_OF) {
			p.errorAt(p.peekToken, "expected OF after the bracket", "a generic type is written TYPE Name(OF T)")
			return nil
		}
		stmt.TypeParams = p.parseTypeParams()
		if stmt.TypeParams == nil {
			return nil
		}
	}

	// A new name for an existing type, all on one line:
	//     TYPE Celsius AS DOUBLE     a new type, made from DOUBLE
	//     TYPE Real = DOUBLE         another name for DOUBLE itself
	if p.peekTokenIs(lexer.TOKEN_AS) || p.peekTokenIs(lexer.TOKEN_ASSIGN) {
		stmt.Alias = p.peekTokenIs(lexer.TOKEN_ASSIGN)
		p.nextToken()
		p.nextToken()
		stmt.Underlying = p.parseTypeSpec()
		if stmt.Underlying == nil {
			return nil
		}
		return stmt
	}

	// Check for IMPLEMENTS clause
	if p.peekTokenIs(lexer.TOKEN_IMPLEMENTS) {
		p.nextToken() // consume IMPLEMENTS
		p.nextToken() // move to interface name

		// Parse interface name (could be package.Interface like tea.Model)
		interfaceName, ok := p.parseQualifiedName()
		if !ok {
			return nil
		}
		stmt.Implements = interfaceName
	}

	p.nextToken()
	p.skipNewlines()

	// Parse field declarations and embedded types until END TYPE
	for !p.curTokenIs(lexer.TOKEN_EOF) {
		if p.curTokenIs(lexer.TOKEN_END) {
			if p.peekTokenIs(lexer.TOKEN_TYPE) {
				p.nextToken() // consume TYPE
				break
			}
		}

		// Parse EMBED statements for type embedding
		if p.curTokenIs(lexer.TOKEN_EMBED) {
			embed := &EmbeddedDeclaration{Token: p.curToken}

			p.nextToken() // move to type name

			// EMBED POINTER TO T embeds a pointer to the type.
			if p.curTokenIs(lexer.TOKEN_POINTER) && p.peekTokenIs(lexer.TOKEN_TO) {
				embed.Pointer = true
				p.nextToken()
				p.nextToken()
			}

			// Parse type name (could be package.Type like walk.TableModelBase)
			typeName, ok := p.parseQualifiedName()
			if !ok {
				return nil
			}
			embed.TypeName = typeName
			stmt.Embedded = append(stmt.Embedded, embed)
		}

		// Fields. The DIM is optional -- classic BASIC wrote `Name AS STRING`
		// with nothing in front -- and several names can share a type.
		if p.curTokenIs(lexer.TOKEN_DIM) {
			if !p.expectPeekIdentLike() {
				return nil
			}
			if !p.parseTypeFields(stmt) {
				return nil
			}
		} else if p.isIdentLike(p.curToken.Type) && (p.peekTokenIs(lexer.TOKEN_AS) || p.peekTokenIs(lexer.TOKEN_COMMA)) {
			if !p.parseTypeFields(stmt) {
				return nil
			}
		} else if p.isIdentLike(p.curToken.Type) && p.peekTokenIs(lexer.TOKEN_LPAREN) {
			// An array inside the record: scores(1 TO 5) AS INTEGER
			if !p.parseArrayField(stmt) {
				return nil
			}
		} else if p.isIdentLike(p.curToken.Type) && suffixType(p.curToken) != nil {
			stmt.Fields = append(stmt.Fields, &FieldDeclaration{
				Token: p.curToken,
				Name:  &Identifier{Token: p.curToken, Value: p.curToken.Literal},
				Type:  suffixType(p.curToken),
			})
		}

		p.nextToken()
		p.skipNewlines()
	}

	return stmt
}

// parseTypeFields parses the fields on one line of a TYPE block. The current
// token is the first field name.
//
//	Name AS STRING
//	X, Y AS DOUBLE
//	Email AS STRING `json:"email"`
func (p *Parser) parseTypeFields(stmt *TypeStatement) bool {
	for {
		names := []lexer.Token{p.curToken}
		for p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			if !p.expectPeekIdentLike() {
				return false
			}
			names = append(names, p.curToken)
		}
		if !p.expectPeek(lexer.TOKEN_AS) {
			return false
		}
		p.nextToken()
		fieldType := p.parseTypeSpec()
		if fieldType == nil {
			return false
		}
		tag := ""
		if p.peekTokenIs(lexer.TOKEN_RAW_STRING) {
			p.nextToken()
			tag = p.curToken.Literal
		}
		for _, n := range names {
			stmt.Fields = append(stmt.Fields, &FieldDeclaration{
				Token: n,
				Name:  &Identifier{Token: n, Value: n.Literal},
				Type:  fieldType,
				Tag:   tag,
			})
		}
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			return true
		}
		p.nextToken()
		if !p.expectPeekIdentLike() {
			return false
		}
	}
}

func (p *Parser) parseSubStatement() Statement {
	subToken := p.curToken

	// Check for method syntax: SUB (recv AS Type) Name(params)
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		return p.parseSubMethodStatement(subToken)
	}

	stmt := &SubStatement{Token: subToken}

	if !p.expectPeekIdentLike() {
		return nil
	}

	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// The classic `SUB Name` with nothing after it takes no parameters.
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()

		// Generic: SUB Show(OF T)(x AS T)
		if p.peekTokenIs(lexer.TOKEN_OF) {
			stmt.TypeParams = p.parseTypeParams()
			if stmt.TypeParams == nil || !p.expectPeek(lexer.TOKEN_LPAREN) {
				return nil
			}
		}

		stmt.Params = p.parseParameters()

		if !p.expectPeek(lexer.TOKEN_RPAREN) {
			return nil
		}
	} else if !isStmtEnd(p.peekToken.Type) && !p.peekTokenIs(lexer.TOKEN_STATIC) {
		p.peekError(lexer.TOKEN_LPAREN)
		return nil
	}
	static := p.acceptStaticRoutine()

	p.nextToken()
	stmt.Body = p.parseBlockStatementUntilEnd("SUB")
	if static {
		makeLocalsStatic(stmt.Body)
	}

	return stmt
}

func (p *Parser) parseSubMethodStatement(subToken lexer.Token) *MethodStatement {
	stmt := &MethodStatement{Token: subToken}

	// Expect opening paren for receiver
	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}

	// Parse receiver name
	if !p.expectPeekIdentLike() {
		return nil
	}
	stmt.ReceiverName = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Expect AS
	if !p.expectPeek(lexer.TOKEN_AS) {
		return nil
	}

	// Parse receiver type
	p.nextToken()
	stmt.ReceiverType = p.parseTypeSpec()

	// Expect closing paren for receiver
	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	// Parse method name. After the receiver only a name can follow, so a
	// reserved word is fine here: Go interfaces ask for Next, Select, Print.
	if !p.expectPeekIdentLike() && !p.acceptPeekKeywordName() {
		return nil
	}
	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Parse parameter list
	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}

	stmt.Params = p.parseParameters()

	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	// SUB methods have no return types, use empty slice
	stmt.ReturnTypes = nil

	p.nextToken()
	stmt.Body = p.parseBlockStatementUntilEnd("SUB")

	return stmt
}

func (p *Parser) parseFunctionStatement() Statement {
	funcToken := p.curToken

	// Check for method syntax: FUNCTION (recv AS Type) Name(params)
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		return p.parseMethodStatement(funcToken)
	}

	stmt := &FunctionStatement{Token: funcToken}

	if !p.expectPeekIdentLike() {
		return nil
	}

	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// The classic `FUNCTION Name%` with no brackets takes no parameters.
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()

		// Generic: FUNCTION Largest(OF T AS cmp.Ordered)(a AS T, b AS T) AS T
		if p.peekTokenIs(lexer.TOKEN_OF) {
			stmt.TypeParams = p.parseTypeParams()
			if stmt.TypeParams == nil || !p.expectPeek(lexer.TOKEN_LPAREN) {
				return nil
			}
		}

		stmt.Params = p.parseParameters()

		if !p.expectPeek(lexer.TOKEN_RPAREN) {
			return nil
		}
	} else if !isStmtEnd(p.peekToken.Type) && !p.peekTokenIs(lexer.TOKEN_STATIC) && !p.peekTokenIs(lexer.TOKEN_AS) {
		p.peekError(lexer.TOKEN_LPAREN)
		return nil
	}

	// The return type. A name with a classic suffix carries its own:
	// FUNCTION Greeting$(who$) returns a STRING. Failing both, a DEFINT or
	// one of its relatives may have settled it.
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		stmt.ReturnTypes = p.parseReturnTypeList()
	} else if st := p.implicitType(stmt.Name.Token); st != nil {
		stmt.ReturnTypes = []*TypeSpec{st}
	} else if !p.expectPeek(lexer.TOKEN_AS) {
		return nil
	}
	static := p.acceptStaticRoutine()

	p.nextToken()
	stmt.Body = p.parseBlockStatementUntilEnd("FUNCTION")
	if static {
		makeLocalsStatic(stmt.Body)
	}

	return stmt
}

func (p *Parser) parseMethodStatement(funcToken lexer.Token) *MethodStatement {
	stmt := &MethodStatement{Token: funcToken}

	// Expect opening paren for receiver
	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}

	// Parse receiver name
	if !p.expectPeekIdentLike() {
		return nil
	}
	stmt.ReceiverName = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Expect AS
	if !p.expectPeek(lexer.TOKEN_AS) {
		return nil
	}

	// Parse receiver type
	p.nextToken()
	stmt.ReceiverType = p.parseTypeSpec()

	// Expect closing paren for receiver
	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	// Parse method name. After the receiver only a name can follow, so a
	// reserved word is fine here: Go interfaces ask for Next, Select, Print.
	if !p.expectPeekIdentLike() && !p.acceptPeekKeywordName() {
		return nil
	}
	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Parse parameter list
	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}

	stmt.Params = p.parseParameters()

	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	// Check for return type(s)
	if p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()

		// Check for multiple return types
		stmt.ReturnTypes = p.parseReturnTypeList()
	}

	p.nextToken()
	stmt.Body = p.parseBlockStatementUntilEnd("FUNCTION")

	return stmt
}

func (p *Parser) parseParameters() []*Parameter {
	params := []*Parameter{}

	// Check for empty parameter list
	if p.peekTokenIs(lexer.TOKEN_RPAREN) {
		return params
	}

	p.nextToken()

	for {
		param := &Parameter{}

		// Check for BYREF/BYVAL
		if p.curTokenIs(lexer.TOKEN_BYREF) {
			param.ByRef = true
			p.nextToken()
		} else if p.curTokenIs(lexer.TOKEN_BYVAL) {
			param.ByRef = false
			p.nextToken()
		}

		if !p.isIdentLike(p.curToken.Type) {
			msg := p.formatError(p.curToken.Line, p.curToken.Column,
				"expected parameter name",
				"parameters should be: name AS TYPE")
			p.errors = append(p.errors, msg)
			return nil
		}

		param.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

		if p.peekTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			p.nextToken()
			param.Type = p.parseTypeSpec()
			if param.Type == nil {
				return nil
			}
			if param.Type.Variadic {
				param.Variadic = true
			}
		} else if st := p.implicitType(param.Name.Token); st != nil {
			// A classic suffix says the type: name$, count% (or a DEFINT
			// and its relatives did, by the name's first letter)
			param.Type = st
		} else if !p.expectPeek(lexer.TOKEN_AS) {
			return nil
		}

		// BYREF / BYVAL may also follow the type: x AS INTEGER BYREF
		if p.peekTokenIs(lexer.TOKEN_BYREF) {
			p.nextToken()
			param.ByRef = true
		} else if p.peekTokenIs(lexer.TOKEN_BYVAL) {
			p.nextToken()
		}
		params = append(params, param)

		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
		p.nextToken()
	}

	return params
}

func (p *Parser) parseReturnStatement() *ReturnStatement {
	stmt := &ReturnStatement{Token: p.curToken}

	// A bare RETURN ends the statement. So does anything that ends a
	// statement after it: a trailing comment (`RETURN   ' why`), a colon, or
	// the ELSE of a single-line IF.
	if isStmtEnd(p.peekToken.Type) {
		return stmt
	}
	p.nextToken()

	stmt.Values = append(stmt.Values, p.parseExpression(LOWEST))

	for p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		p.nextToken()
		stmt.Values = append(stmt.Values, p.parseExpression(LOWEST))
	}

	return stmt
}

func (p *Parser) parseExitStatement() *ExitStatement {
	stmt := &ExitStatement{Token: p.curToken}

	switch p.peekToken.Type {
	case lexer.TOKEN_FOR, lexer.TOKEN_WHILE, lexer.TOKEN_DO, lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION:
		p.nextToken()
		stmt.ExitType = strings.ToUpper(p.curToken.Literal)
		// EXIT FOR outer: leave the loop that carries that label.
		// (A line number is a label too: EXIT FOR 100.)
		if !p.curTokenIs(lexer.TOKEN_SUB) && !p.curTokenIs(lexer.TOKEN_FUNCTION) &&
			(p.peekTokenIs(lexer.TOKEN_IDENT) || p.peekTokenIs(lexer.TOKEN_INT)) {
			p.nextToken()
			stmt.Label = p.curToken.Literal
		}
	default:
		// EXIT DEF leaves a DEF FN ... END DEF, which is a FUNCTION.
		if p.peekIsWord("DEF") {
			p.nextToken()
			stmt.ExitType = "FUNCTION"
			return stmt
		}
		p.errorAt(p.peekToken, "EXIT must say what to leave",
			"use EXIT FOR, EXIT WHILE, EXIT DO, EXIT SUB or EXIT FUNCTION")
		return nil
	}

	return stmt
}

// parseContinueStatement parses `CONTINUE`, optionally followed by the kind
// of loop it belongs to. Like EXIT, the kind is documentation only -- CONTINUE
// always applies to the innermost enclosing loop.
func (p *Parser) parseContinueStatement() *ContinueStatement {
	stmt := &ContinueStatement{Token: p.curToken}

	switch p.peekToken.Type {
	case lexer.TOKEN_FOR, lexer.TOKEN_WHILE, lexer.TOKEN_DO:
		p.nextToken()
		stmt.LoopType = strings.ToUpper(p.curToken.Literal)
	}
	// CONTINUE outer / CONTINUE FOR outer: the next pass of a labelled loop.
	if p.peekTokenIs(lexer.TOKEN_IDENT) || p.peekTokenIs(lexer.TOKEN_INT) {
		p.nextToken()
		stmt.Label = p.curToken.Literal
	}

	return stmt
}

func (p *Parser) parseGotoStatement() *GotoStatement {
	stmt := &GotoStatement{Token: p.curToken}

	p.nextToken()
	name, ok := p.parseLabelName()
	if !ok {
		return nil
	}
	stmt.Label = name

	return stmt
}

func (p *Parser) parseLabelStatement() *LabelStatement {
	stmt := &LabelStatement{
		Token: p.curToken,
		Name:  p.curToken.Literal,
	}
	p.nextToken() // skip colon
	return stmt
}

func (p *Parser) parseSpawnStatement() *SpawnStatement {
	stmt := &SpawnStatement{Token: p.curToken}

	p.nextToken()

	expr := p.parseExpression(LOWEST)
	call, ok := expr.(*CallExpression)
	if !ok {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"SPAWN requires a function call",
			"use: SPAWN SubName(args)")
		p.errors = append(p.errors, msg)
		return nil
	}

	stmt.Call = call
	return stmt
}

// parseOnErrStatement parses one of:
//
//	ONERR GOTO LabelName    — install goto-label handler
//	ONERR GOFUNC FuncName   — install handler-function (called with err; sub returns)
//	ONERR GOTO 0            — clear active handler
//
// Codegen treats this purely as a per-function lexical directive. It
// does not insert any defer/recover machinery; instead, it emits
// `if err != nil { ... }` automatically after each multi-return
// assignment whose final value is of type ERROR.
func (p *Parser) parseOnErrStatement() *OnErrStatement {
	stmt := &OnErrStatement{Token: p.curToken}
	p.nextToken()

	switch {
	case p.curTokenIs(lexer.TOKEN_GOTO):
		// ONERR GOTO label  OR  ONERR GOTO 0
		p.nextToken()
		if p.curTokenIs(lexer.TOKEN_INT) && p.curToken.Literal == "0" {
			stmt.Action = OnErrClear
			return stmt
		}
		if !p.curTokenIs(lexer.TOKEN_IDENT) && !p.curTokenIs(lexer.TOKEN_INT) {
			p.errors = append(p.errors, p.formatError(p.curToken.Line, p.curToken.Column,
				"ONERR GOTO requires a label name (or 0 to clear)",
				"use: ONERR GOTO MyLabel  or  ONERR GOTO 0"))
			return nil
		}
		stmt.Action = OnErrGoto
		stmt.Target = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	case p.curTokenIs(lexer.TOKEN_GOFUNC):
		// ONERR GOFUNC funcName
		p.nextToken()
		if !p.curTokenIs(lexer.TOKEN_IDENT) {
			p.errors = append(p.errors, p.formatError(p.curToken.Line, p.curToken.Column,
				"ONERR GOFUNC requires a handler function name",
				"use: ONERR GOFUNC MyHandler"))
			return nil
		}
		stmt.Action = OnErrGoFunc
		stmt.Target = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	default:
		p.errors = append(p.errors, p.formatError(p.curToken.Line, p.curToken.Column,
			"ONERR must be followed by GOTO or GOFUNC",
			"use: ONERR GOTO Label  |  ONERR GOFUNC Handler  |  ONERR GOTO 0"))
		return nil
	}
	return stmt
}

// parseFunctionLiteral parses an anonymous function expression:
//
//	FUNCTION(params) AS Type ... END FUNCTION
//	FUNCTION(params) AS (T1, T2) ... END FUNCTION
//	SUB(params) ... END SUB
//
// Used as an expression value: assignments, arguments, etc.
func (p *Parser) parseFunctionLiteral() Expression {
	tok := p.curToken
	isSub := p.curTokenIs(lexer.TOKEN_SUB)

	lit := &FunctionLiteral{Token: tok, IsSub: isSub}

	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}

	lit.Params = p.parseParameters()

	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	if !isSub {
		// FUNCTION literal: AS Type or AS (T1, T2, ...) is required
		if !p.expectPeek(lexer.TOKEN_AS) {
			return nil
		}
		p.nextToken()
		lit.ReturnTypes = p.parseReturnTypeList()
	}

	p.nextToken()
	if isSub {
		lit.Body = p.parseBlockStatementUntilEnd("SUB")
	} else {
		lit.Body = p.parseBlockStatementUntilEnd("FUNCTION")
	}

	return lit
}

func (p *Parser) parseDeferStatement() *DeferStatement {
	stmt := &DeferStatement{Token: p.curToken}

	p.nextToken()

	expr := p.parseExpression(LOWEST)
	call, ok := expr.(*CallExpression)
	if !ok {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"DEFER requires a function call",
			"use: DEFER FuncName(args)")
		p.errors = append(p.errors, msg)
		return nil
	}

	stmt.Call = call
	return stmt
}

func (p *Parser) parseSendStatement() *SendStatement {
	stmt := &SendStatement{Token: p.curToken}

	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)

	if !p.expectPeek(lexer.TOKEN_TO) {
		return nil
	}

	p.nextToken()
	stmt.Channel = p.parseExpression(LOWEST)

	return stmt
}

func (p *Parser) parseReceiveStatement() *ReceiveStatement {
	stmt := &ReceiveStatement{Token: p.curToken}

	p.nextToken()
	stmt.Variable = p.parseExpression(LOWEST)

	// Optional comma-ok target: `RECEIVE v, ok FROM ch`.
	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken() // consume ','
		p.nextToken() // move to the ok target
		stmt.OkVar = p.parseExpression(LOWEST)
	}

	if !p.expectPeek(lexer.TOKEN_FROM) {
		return nil
	}

	p.nextToken()
	stmt.Channel = p.parseExpression(LOWEST)

	return stmt
}

// parseReceiveExpression parses the channel-receive operator `<-ch` as an
// expression. Binds at PREFIX precedence, so `<-ch + 1` is `(<-ch) + 1` and
// `<-obj.field` receives from `obj.field`.
func (p *Parser) parseReceiveExpression() Expression {
	expr := &ReceiveExpression{Token: p.curToken}
	p.nextToken()
	expr.Channel = p.parseExpression(PREFIX)
	return expr
}

func (p *Parser) parseAssignmentOrExpression() Statement {
	// Parse left-hand side at a higher precedence to avoid consuming '='
	// This allows person.age = 31 to be parsed correctly
	left := p.parseExpression(LESSGREATER)
	if left == nil {
		return nil
	}

	// Check for assignment
	if p.peekTokenIs(lexer.TOKEN_ASSIGN) {
		p.nextToken()
		tok := p.curToken
		p.nextToken()
		value := p.parseExpression(LOWEST)
		return &AssignmentStatement{Token: tok, Left: left, Value: value}
	}

	// Compound assignment: x += 1, total *= 2, s &= "more"
	if isCompoundAssign(p.peekToken.Type) {
		p.nextToken()
		tok := p.curToken
		p.nextToken()
		value := p.parseExpression(LOWEST)
		op := tok.Literal[:1]
		switch tok.Type {
		case lexer.TOKEN_MOD_ASSIGN:
			op = "%"
		case lexer.TOKEN_SHL_ASSIGN:
			op = "<<"
		case lexer.TOKEN_SHR_ASSIGN:
			op = ">>"
		}
		return &AssignmentStatement{Token: tok, Left: left, Value: value, Operator: op}
	}

	// x++ and x-- add or take away one.
	if p.peekTokenIs(lexer.TOKEN_INC) || p.peekTokenIs(lexer.TOKEN_DEC) {
		p.nextToken()
		tok := p.curToken
		return &AssignmentStatement{Token: tok, Left: left, Value: intLit(tok, 1), Operator: tok.Literal[:1]}
	}

	// If no assignment, we need to continue parsing any comparison/logical operators
	// that may follow the left-hand side
	for p.peekPrecedence() > LOWEST {
		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			if p.peekWordOperator() == 0 {
				break
			}
			infix = p.parseInfixExpression
		}
		p.nextToken()
		left = infix(left)
	}

	// Check for multiple assignment: a, b = func()   or   a, b = b, a
	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		targets := []Expression{left}
		for p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken() // consume comma
			p.nextToken() // move to next target

			// Stop short of the = sign, which belongs to the assignment.
			target := p.parseExpression(LESSGREATER)
			if target == nil {
				return nil
			}
			targets = append(targets, target)
		}
		if !p.peekTokenIs(lexer.TOKEN_ASSIGN) {
			p.errorAt(p.peekToken, "expected = after the list of variables",
				"use: a, b = FunctionCall()   or   a, b = b, a")
			return nil
		}
		p.nextToken()
		tok := p.curToken
		p.nextToken()
		value := p.parseExpression(LOWEST)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			return &MultiAssignmentStatement{Token: tok, Targets: targets, Value: value}
		}
		values := []Expression{value}
		for p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			p.nextToken()
			values = append(values, p.parseExpression(LOWEST))
		}
		return &MultiAssignmentStatement{Token: tok, Targets: targets, Values: values}
	}

	return &ExpressionStatement{Token: p.curToken, Expression: left}
}

func (p *Parser) parseExpressionStatement() *ExpressionStatement {
	stmt := &ExpressionStatement{Token: p.curToken}
	stmt.Expression = p.parseExpression(LOWEST)
	return stmt
}

func (p *Parser) parseBlockStatement(endTokens ...lexer.TokenType) *BlockStatement {
	block := &BlockStatement{Token: p.curToken}
	block.Statements = []Statement{}

	p.skipNewlines()

	for !p.isEndToken(endTokens...) && !p.curTokenIs(lexer.TOKEN_EOF) {
		// A line number in front of the line that closes the block --
		// `30 NEXT` -- is a label at the end of the body.
		if p.curTokenIs(lexer.TOKEN_INT) && p.numberedCloser(func() bool { return p.isEndToken(endTokens...) }) {
			block.Statements = append(block.Statements, &LabelStatement{Token: p.curToken, Name: p.curToken.Literal})
			p.nextToken()
			continue
		}
		// END SUB / END FUNCTION closes the routine this block is in, so the
		// block itself was never closed. Say so here, once, and leave the
		// END for the routine -- rather than reporting a stray END SUB and
		// then a missing one.
		if p.curTokenIs(lexer.TOKEN_END) && (p.peekTokenIs(lexer.TOKEN_SUB) || p.peekTokenIs(lexer.TOKEN_FUNCTION)) && len(endTokens) > 0 {
			p.errorAt(p.curToken, "expected "+blockCloser(endTokens[0])+" before END "+strings.ToUpper(p.peekToken.Literal),
				fmt.Sprintf("the block that starts on line %d is not closed", block.Token.Line))
			p.abortBlock = true
			return block
		}
		block.Statements = appendStatement(block.Statements, p.parseStatement())
		if p.abortBlock {
			return block // an inner block gave up; so does this one, quietly
		}
		p.nextToken()
		p.skipNewlines()
	}

	if p.curTokenIs(lexer.TOKEN_EOF) && len(endTokens) > 0 {
		p.errorAt(block.Token, "this block is never closed: expected "+blockCloser(endTokens[0])+" before the end of the file", "")
	}

	return block
}

// blockCloser names the keyword that closes a block, for error messages.
func blockCloser(t lexer.TokenType) string {
	switch t {
	case lexer.TOKEN_ENDIF:
		return "END IF"
	case lexer.TOKEN_NEXT:
		return "NEXT"
	case lexer.TOKEN_WEND:
		return "WEND"
	case lexer.TOKEN_LOOP:
		return "LOOP"
	case lexer.TOKEN_END, lexer.TOKEN_CASE:
		return "END SELECT"
	}
	return t.String()
}

func (p *Parser) parseBlockStatementUntilEnd(blockType string) *BlockStatement {
	block := &BlockStatement{Token: p.curToken}
	block.Statements = []Statement{}

	p.skipNewlines()

	closed := false
	for !p.curTokenIs(lexer.TOKEN_EOF) {
		// `90 END SUB`: a line number on the closing line.
		if p.curTokenIs(lexer.TOKEN_INT) && p.numberedCloser(func() bool {
			return p.curTokenIs(lexer.TOKEN_END) && (p.peekTokenIs(lexer.TOKEN_SUB) ||
				p.peekTokenIs(lexer.TOKEN_FUNCTION) || p.peekTokenIs(lexer.TOKEN_WITH))
		}) {
			block.Statements = append(block.Statements, &LabelStatement{Token: p.curToken, Name: p.curToken.Literal})
			p.nextToken()
			continue
		}
		if p.curTokenIs(lexer.TOKEN_END) {
			// Check if it's END SUB / END FUNCTION / END WITH
			if p.peekTokenIs(lexer.TOKEN_SUB) ||
				p.peekTokenIs(lexer.TOKEN_FUNCTION) ||
				p.peekTokenIs(lexer.TOKEN_WITH) {
				p.nextToken() // consume SUB / FUNCTION / WITH
				closed = true
				break
			}
		}
		block.Statements = appendStatement(block.Statements, p.parseStatement())
		if p.abortBlock {
			// The END that stopped an unclosed block is ours to deal with.
			p.abortBlock = false
			continue
		}
		p.nextToken()
		p.skipNewlines()
	}

	if !closed {
		p.errorAt(block.Token, "missing END "+blockType+" before the end of the file", "")
	}

	return block
}

// numberedCloser reports whether the line number at the current token is
// followed by the keyword that closes the block being parsed (closes says
// whether the current token does). Nothing is consumed.
func (p *Parser) numberedCloser(closes func() bool) bool {
	saved := p.snapshot()
	p.nextToken()
	is := closes()
	p.restore(saved)
	return is
}

func (p *Parser) isEndToken(tokens ...lexer.TokenType) bool {
	for _, t := range tokens {
		// END closes a SELECT only as `END SELECT`. A bare END is the
		// statement that stops the program, and may sit inside a CASE.
		if t == lexer.TOKEN_END {
			if p.curTokenIs(lexer.TOKEN_END) && p.peekTokenIs(lexer.TOKEN_SELECT) {
				return true
			}
			continue
		}
		if p.curTokenIs(t) {
			return true
		}
		// NEXT j, i: the comma after j stands for the NEXT that closes i.
		if t == lexer.TOKEN_NEXT && p.nextList && p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextList = false
			return true
		}
		// Support "END IF" as alternative to "ENDIF"
		if t == lexer.TOKEN_ENDIF && p.curTokenIs(lexer.TOKEN_END) && p.peekTokenIs(lexer.TOKEN_IF) {
			p.nextToken() // consume IF
			return true
		}
	}
	return false
}

// Expression parsing

func (p *Parser) parseExpression(precedence int) Expression {
	// Every operand nests one level, and so does every operator applied to
	// what stands on its left: a + b + c is (a + b) + c, a tree as deep as
	// the chain is long.
	levels := 1
	defer func() { p.leave(levels) }()
	if !p.enter() {
		return nil
	}
	prefix := p.prefixParseFns[p.curToken.Type]
	if prefix == nil {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			fmt.Sprintf("unexpected token: %s", p.curToken.Type),
			"expected an expression (variable, literal, or function call)")
		p.errors = append(p.errors, msg)
		return nil
	}
	leftExp := prefix()

	for !p.peekTokenIs(lexer.TOKEN_NEWLINE) && precedence < p.peekPrecedence() {
		levels++
		if !p.enter() {
			return nil
		}
		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			if p.peekWordOperator() != 0 {
				p.nextToken()
				leftExp = p.parseInfixExpression(leftExp)
				continue
			}
			return leftExp
		}
		p.nextToken()
		leftExp = infix(leftExp)
	}

	return leftExp
}

func (p *Parser) parseIdentifier() Expression {
	// A literal whose type takes more than a name to write:
	//   MAP OF STRING TO INTEGER{"a": 1}     Pair OF (STRING, INTEGER){...}
	//   TYPE{X AS INTEGER, Y AS INTEGER}{1, 2}
	switch {
	case p.peekTokenIs(lexer.TOKEN_OF) && (p.curTokenIs(lexer.TOKEN_MAP) || p.curTokenIs(lexer.TOKEN_IDENT)):
		return p.parseTypedLiteral(!p.curTokenIs(lexer.TOKEN_MAP))
	case p.curTokenIs(lexer.TOKEN_TYPE) && p.peekTokenIs(lexer.TOKEN_LBRACE) && p.structTypeAhead():
		return p.parseTypedLiteral(true)
	}

	ident := &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	// Check for struct literal: TypeName{field: value, ...}
	if p.peekTokenIs(lexer.TOKEN_LBRACE) {
		return p.parseStructLiteral(ident)
	}

	return ident
}

func (p *Parser) parseStructLiteral(typeName *Identifier) Expression {
	lit := &StructLiteral{
		Token:    typeName.Token,
		TypeName: typeName.Value,
		Fields:   make(map[string]Expression),
	}

	if !p.expectPeek(lexer.TOKEN_LBRACE) {
		return nil
	}

	// Skip newlines after opening brace (multi-line struct literals)
	p.skipNewlines()

	// Handle empty struct literal
	if p.peekTokenIs(lexer.TOKEN_RBRACE) {
		p.nextToken()
		return lit
	}

	// Parse field: value pairs
	for {
		p.nextToken() // move to field name
		p.skipNewlines()

		// Check for closing brace (handles trailing comma)
		if p.curTokenIs(lexer.TOKEN_RBRACE) {
			return lit
		}

		// Values with no field names: Names{"Ann", "Bob"}. Told apart from
		// `field: value` by the colon that is not there.
		isFieldName := p.curTokenIs(lexer.TOKEN_IDENT) || (lexer.IsKeywordToken(p.curToken.Type) &&
			!p.curTokenIs(lexer.TOKEN_TRUE) && !p.curTokenIs(lexer.TOKEN_FALSE) && !p.curTokenIs(lexer.TOKEN_NIL))
		if len(lit.Order) == 0 && (!p.peekTokenIs(lexer.TOKEN_COLON) || !isFieldName) {
			for {
				value := p.parseExpression(LOWEST)
				if value == nil {
					return nil
				}
				// A key that is not a plain name -- Headers{"Accept": v} --
				// makes this a map written with its named type.
				if len(lit.Elements) == 0 && p.peekTokenIs(lexer.TOKEN_COLON) {
					comp := &CompositeLiteral{Token: lit.Token, Type: &TypeSpec{Token: lit.Token, Name: lit.TypeName}}
					if !p.parseCompositeElements(comp, value) {
						return nil
					}
					return comp
				}
				lit.Elements = append(lit.Elements, value)
				p.skipPeekNewlines()
				if !p.peekTokenIs(lexer.TOKEN_COMMA) {
					break
				}
				p.nextToken() // the comma
				p.skipPeekNewlines()
				if p.peekTokenIs(lexer.TOKEN_RBRACE) {
					break // trailing comma
				}
				p.nextToken()
			}
			if !p.expectPeek(lexer.TOKEN_RBRACE) {
				return nil
			}
			return lit
		}

		if !p.curTokenIs(lexer.TOKEN_IDENT) && !lexer.IsKeywordToken(p.curToken.Type) {
			msg := p.formatError(p.curToken.Line, p.curToken.Column,
				"expected field name in struct literal",
				"struct literals use field: value syntax")
			p.errors = append(p.errors, msg)
			return nil
		}

		fieldName := p.curToken.Literal

		if !p.expectPeek(lexer.TOKEN_COLON) {
			return nil
		}

		p.nextToken() // move to value
		p.skipNewlines()
		if _, dup := lit.Fields[fieldName]; !dup {
			lit.Order = append(lit.Order, fieldName)
		}
		lit.Fields[fieldName] = p.parseExpression(LOWEST)

		// Skip newlines after value (in peek position)
		p.skipPeekNewlines()

		if p.peekTokenIs(lexer.TOKEN_RBRACE) {
			break
		}

		if !p.expectPeek(lexer.TOKEN_COMMA) {
			return nil
		}

		// Skip newlines after comma (in peek position)
		p.skipPeekNewlines()
	}

	if !p.expectPeek(lexer.TOKEN_RBRACE) {
		return nil
	}

	return lit
}

func (p *Parser) parseIntegerLiteral() Expression {
	lit := &IntegerLiteral{Token: p.curToken}

	value, err := strconv.ParseInt(lexer.NumberText(p.curToken.Literal), 0, 64)
	if err != nil {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			fmt.Sprintf("could not parse %q as integer", p.curToken.Literal),
			"integer values should be whole numbers like 42 or -17")
		p.errors = append(p.errors, msg)
		return nil
	}

	lit.Value = value
	return lit
}

func (p *Parser) parseFloatLiteral() Expression {
	lit := &FloatLiteral{Token: p.curToken}

	value, err := strconv.ParseFloat(lexer.NumberText(p.curToken.Literal), 64)
	if err != nil {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			fmt.Sprintf("could not parse %q as float", p.curToken.Literal),
			"float values should be like 3.14 or 2.5e10")
		p.errors = append(p.errors, msg)
		return nil
	}

	lit.Value = value
	return lit
}

func (p *Parser) parseStringLiteral() Expression {
	return &StringLiteral{Token: p.curToken, Value: p.curToken.Literal}
}

func (p *Parser) parseByteStringLiteral() Expression {
	return &ByteStringLiteral{Token: p.curToken, Value: p.curToken.Literal}
}

func (p *Parser) parseBooleanLiteral() Expression {
	return &BooleanLiteral{Token: p.curToken, Value: p.curTokenIs(lexer.TOKEN_TRUE)}
}

func (p *Parser) parseNilLiteral() Expression {
	return &NilLiteral{Token: p.curToken}
}

func (p *Parser) parseJSONLiteral() Expression {
	lit := &JSONLiteral{Token: p.curToken, Pairs: make(map[string]Expression)}

	p.nextToken()

	for !p.curTokenIs(lexer.TOKEN_RBRACE) && !p.curTokenIs(lexer.TOKEN_EOF) {
		// Parse key
		if !p.curTokenIs(lexer.TOKEN_STRING) && !p.curTokenIs(lexer.TOKEN_IDENT) && !lexer.IsKeywordToken(p.curToken.Type) {
			msg := p.formatError(p.curToken.Line, p.curToken.Column,
				"expected string key in JSON object",
				"JSON keys should be strings like \"name\" or identifiers")
			p.errors = append(p.errors, msg)
			return nil
		}
		key := p.curToken.Literal

		if !p.expectPeek(lexer.TOKEN_COLON) {
			return nil
		}

		p.nextToken()
		value := p.parseExpression(LOWEST)
		if _, dup := lit.Pairs[key]; !dup {
			lit.Order = append(lit.Order, key)
		}
		lit.Pairs[key] = value

		if p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		}
		p.nextToken()
	}

	return lit
}

func (p *Parser) parseArrayLiteral() Expression {
	startToken := p.curToken

	// Check for slice literal: []Type{...}, or a conversion: []BYTE(text)
	if p.peekTokenIs(lexer.TOKEN_RBRACKET) {
		p.nextToken() // consume ]

		if p.peekStartsType() {
			p.nextToken() // move to the element type
			first := p.curToken
			elem := p.parseTypeSpec()
			if elem == nil {
				return nil
			}
			// The element type as written, for the simple one-name case.
			typeName := first.Literal
			if strings.Contains(elem.Name, ".") {
				typeName = elem.Name
			}

			if p.peekTokenIs(lexer.TOKEN_LBRACE) {
				lit := p.parseSliceLiteral(startToken, typeName)
				if sl, ok := lit.(*SliceLiteral); ok && sl != nil {
					if elem.IsPointer || elem.IsArray || elem.IsMap || elem.IsChannel || elem.IsFunc || elem.IsStruct || len(elem.TypeArgs) > 0 {
						sl.ElemSpec = elem
					}
				}
				return lit
			}
			if p.peekTokenIs(lexer.TOKEN_LPAREN) {
				p.nextToken()
				p.nextToken()
				value := p.parseExpression(LOWEST)
				if !p.expectPeek(lexer.TOKEN_RPAREN) {
					return nil
				}
				slice := &TypeSpec{Token: startToken, IsArray: true, ElementType: elem, Name: "[]" + elem.Name}
				return &ConvertExpression{Token: startToken, Type: slice, Value: value}
			}
		}
		// Not a slice literal, this is an error
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			"expected type name after [] for slice literal",
			"use []Type{elem1, elem2} for slice literals")
		p.errors = append(p.errors, msg)
		return nil
	}

	// A fixed-size array literal: [3]INTEGER{1, 2, 3} or [...]INTEGER{1, 2, 3}.
	arr, first, haveFirst := p.tryArrayLiteral(startToken)
	if arr != nil {
		return arr
	}

	// Regular array literal: [expr1, expr2]
	lit := &ArrayLiteral{Token: startToken}
	if haveFirst {
		lit.Elements = p.parseExpressionListAfter(first, lexer.TOKEN_RBRACKET)
	} else {
		lit.Elements = p.parseExpressionList(lexer.TOKEN_RBRACKET)
	}
	return lit
}

// peekStartsType reports whether the next token could begin a type.
func (p *Parser) peekStartsType() bool {
	switch p.peekToken.Type {
	case lexer.TOKEN_IDENT, lexer.TOKEN_LBRACKET, lexer.TOKEN_FUNCTION, lexer.TOKEN_SUB:
		return true
	}
	return lexer.IsKeywordToken(p.peekToken.Type)
}

// peekIsTypeName checks if the peek token is a valid type name (identifier or type keyword)
func (p *Parser) peekIsTypeName() bool {
	return p.peekTokenIs(lexer.TOKEN_IDENT) ||
		p.peekTokenIs(lexer.TOKEN_INTEGER) ||
		p.peekTokenIs(lexer.TOKEN_LONG) ||
		p.peekTokenIs(lexer.TOKEN_SINGLE) ||
		p.peekTokenIs(lexer.TOKEN_DOUBLE) ||
		p.peekTokenIs(lexer.TOKEN_STRING_TYPE) ||
		p.peekTokenIs(lexer.TOKEN_BOOLEAN)
}

func (p *Parser) parseSliceLiteral(token lexer.Token, elementType string) Expression {
	lit := &SliceLiteral{
		Token:       token,
		ElementType: elementType,
		Elements:    []Expression{},
	}

	if !p.expectPeek(lexer.TOKEN_LBRACE) {
		return nil
	}

	// Skip newlines after opening brace (multi-line slice literals)
	p.skipPeekNewlines()

	// Handle empty slice literal
	if p.peekTokenIs(lexer.TOKEN_RBRACE) {
		p.nextToken()
		return lit
	}

	// Parse elements
	p.nextToken()
	p.skipNewlines()
	lit.Elements = append(lit.Elements, p.parseExpression(LOWEST))

	// Skip newlines after value
	p.skipPeekNewlines()

	for p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken() // move to comma
		p.skipPeekNewlines()
		if p.peekTokenIs(lexer.TOKEN_RBRACE) {
			break // a trailing comma
		}
		p.nextToken() // move past comma
		p.skipNewlines()
		lit.Elements = append(lit.Elements, p.parseExpression(LOWEST))
		p.skipPeekNewlines()
	}

	if !p.expectPeek(lexer.TOKEN_RBRACE) {
		return nil
	}

	return lit
}

func (p *Parser) parseExpressionList(end lexer.TokenType) []Expression {
	list := []Expression{}

	if p.peekTokenIs(end) {
		p.nextToken()
		return list
	}

	p.nextToken()
	return p.parseExpressionListAfter(p.parseExpression(LOWEST), end)
}

// parseExpressionListAfter is parseExpressionList once the first expression
// of the list has been parsed.
func (p *Parser) parseExpressionListAfter(first Expression, end lexer.TokenType) []Expression {
	list := []Expression{first}
	list = p.wrapTrailingSpread(list)

	for p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		p.nextToken()
		list = append(list, p.parseExpression(LOWEST))
		list = p.wrapTrailingSpread(list)
	}

	if !p.expectPeek(end) {
		return nil
	}

	return list
}

// wrapTrailingSpread rewrites the just-parsed final element `xs` into a
// SpreadExpression when it is immediately followed by `...` (variadic
// spread, e.g. `f(a, xs...)`).
func (p *Parser) wrapTrailingSpread(list []Expression) []Expression {
	if p.peekTokenIs(lexer.TOKEN_ELLIPSIS) {
		p.nextToken() // consume '...'
		i := len(list) - 1
		list[i] = &SpreadExpression{Token: p.curToken, Value: list[i]}
	}
	return list
}

func (p *Parser) parseGroupedExpression() Expression {
	// (POINTER TO T)(value): a conversion to a pointer type, Go's (*T)(p).
	if p.peekTokenIs(lexer.TOKEN_POINTER) {
		saved := p.snapshot()
		start := p.curToken
		p.nextToken()
		if p.peekTokenIs(lexer.TOKEN_TO) {
			spec := p.parseTypeSpec()
			if spec == nil || !p.expectPeek(lexer.TOKEN_RPAREN) || !p.expectPeek(lexer.TOKEN_LPAREN) {
				return nil
			}
			p.nextToken()
			value := p.parseExpression(LOWEST)
			if value == nil || !p.expectPeek(lexer.TOKEN_RPAREN) {
				return nil
			}
			return &ConvertExpression{Token: start, Type: spec, Value: value}
		}
		p.restore(saved)
	}
	p.nextToken()
	exp := p.parseExpression(LOWEST)

	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	return exp
}

func (p *Parser) parsePrefixExpression() Expression {
	expression := &PrefixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
	}

	// How tightly the operator holds on to what follows, as BASIC has it:
	//   NOT a = b   is  NOT (a = b)    -- NOT is looser than comparisons
	//   -a ^ 2      is  -(a ^ 2)       -- negation is looser than a power
	precedence := PREFIX
	switch p.curToken.Type {
	case lexer.TOKEN_NOT:
		precedence = NOT_PREC
	case lexer.TOKEN_MINUS, lexer.TOKEN_PLUS:
		precedence = PRODUCT
	}

	p.nextToken()
	expression.Right = p.parseExpression(precedence)

	return expression
}

func (p *Parser) parseAddressOf() Expression {
	expr := &AddressOfExpression{Token: p.curToken}
	p.nextToken()
	expr.Value = p.parseExpression(PREFIX)
	return expr
}

func (p *Parser) parseDereference() Expression {
	expr := &DereferenceExpression{Token: p.curToken}
	p.nextToken()
	expr.Value = p.parseExpression(PREFIX)
	return expr
}

func (p *Parser) parseMakeChan() Expression {
	expr := &MakeChanExpression{Token: p.curToken}

	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}

	p.nextToken()
	expr.ChannelType = p.parseTypeSpec()

	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		p.nextToken()
		expr.Size = p.parseExpression(LOWEST)
	}

	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	return expr
}

func (p *Parser) parseInfixExpression(left Expression) Expression {
	expression := &InfixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
		Left:     left,
	}
	if wordOperator(p.curToken) != 0 {
		expression.Operator = strings.ToUpper(p.curToken.Literal)
	}

	precedence := p.curPrecedence()
	p.nextToken()
	expression.Right = p.parseExpression(precedence)

	return expression
}

func (p *Parser) parseCallExpression(function Expression) Expression {
	exp := &CallExpression{Token: p.curToken, Function: function}

	// Explicit generic instantiation: f(OF T1, T2, ...)(args...)
	// We're sitting on `(`. If the next token is OF, this paren group holds
	// type arguments; the call's value arguments live in a second `(...)`.
	if p.peekTokenIs(lexer.TOKEN_OF) {
		p.nextToken() // consume `(`-position; curToken is now OF after move
		// (we're actually still on `(`; advance past it to OF then to first type)
		p.nextToken() // move to first type token
		for !p.curTokenIs(lexer.TOKEN_RPAREN) && !p.curTokenIs(lexer.TOKEN_EOF) {
			ts := p.parseTypeSpec()
			if ts != nil {
				exp.TypeArgs = append(exp.TypeArgs, ts)
			}
			if p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken() // consume comma
				p.nextToken() // move to next type
				continue
			}
			break
		}
		if !p.expectPeek(lexer.TOKEN_RPAREN) {
			return nil
		}
		// Now expect the value-args `(`
		if !p.expectPeek(lexer.TOKEN_LPAREN) {
			return nil
		}
	}

	exp.Arguments = p.parseExpressionList(lexer.TOKEN_RPAREN)
	return exp
}

func (p *Parser) parseIndexExpression(left Expression) Expression {
	exp := &IndexExpression{Token: p.curToken, Left: left}

	p.nextToken()

	// Check for slice syntax: [:end], [start:], [start:end], [:]
	if p.curTokenIs(lexer.TOKEN_COLON) {
		// [:end] or [:]
		exp.IsSlice = true
		exp.Index = nil // start is omitted
		if p.peekTokenIs(lexer.TOKEN_RBRACKET) {
			// [:] - full slice
			exp.End = nil
		} else {
			p.nextToken()
			exp.End = p.parseExpression(LOWEST)
		}
	} else {
		// Parse the first expression (index or start)
		exp.Index = p.parseExpression(LOWEST)

		// Check if this is a slice operation
		if p.peekTokenIs(lexer.TOKEN_COLON) {
			p.nextToken() // consume the colon
			exp.IsSlice = true
			if p.peekTokenIs(lexer.TOKEN_RBRACKET) {
				// [start:] - slice from start to end
				exp.End = nil
			} else {
				p.nextToken()
				exp.End = p.parseExpression(LOWEST)
			}
		}

		// grid[row, col] is grid[row][col]
		for !exp.IsSlice && p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			p.nextToken()
			exp = &IndexExpression{Token: exp.Token, Left: exp, Index: p.parseExpression(LOWEST)}
		}
	}

	// a[lo:hi:max] also limits the capacity of the result.
	if exp.IsSlice && exp.End != nil && p.peekTokenIs(lexer.TOKEN_COLON) {
		p.nextToken()
		p.nextToken()
		exp.Max = p.parseExpression(LOWEST)
	}

	if !p.expectPeek(lexer.TOKEN_RBRACKET) {
		return nil
	}

	return exp
}

func (p *Parser) parseMemberExpression(left Expression) Expression {
	dotToken := p.curToken

	p.nextToken()

	// Check for type assertion: value.(Type)
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		return p.parseTypeAssertion(left, dotToken)
	}

	// After a dot, accept identifiers OR keywords as member names
	// This allows calling Go methods like .String(), .Error(), .Type(), etc.
	if !p.curTokenIs(lexer.TOKEN_IDENT) && !p.isKeywordToken(p.curToken.Type) {
		msg := p.formatError(p.curToken.Line, p.curToken.Column,
			fmt.Sprintf("expected member name, got %s instead", p.curToken.Type),
			"member access requires an identifier after the dot")
		p.errors = append(p.errors, msg)
		return nil
	}

	memberName := p.curToken.Literal

	// A literal of a generic Go type: pkg.Pair OF (STRING, INTEGER){...}
	if ident, ok := left.(*Identifier); ok && p.peekTokenIs(lexer.TOKEN_OF) {
		spec := &TypeSpec{Token: ident.Token, Name: ident.Value + "." + memberName}
		p.parseTypeArgs(spec)
		lit := &CompositeLiteral{Token: ident.Token, Type: spec, FieldKeys: true}
		if !p.expectPeek(lexer.TOKEN_LBRACE) || !p.parseCompositeElements(lit, nil) {
			return nil
		}
		return lit
	}

	// Check for struct literal with dotted type name: package.Type{...}
	// Only do this if left is a simple identifier (package name)
	if ident, ok := left.(*Identifier); ok && p.peekTokenIs(lexer.TOKEN_LBRACE) {
		// This is a struct literal like declarative.Size{...}
		fullTypeName := ident.Value + "." + memberName
		typeIdent := &Identifier{Token: ident.Token, Value: fullTypeName}
		return p.parseStructLiteral(typeIdent)
	}

	exp := &MemberExpression{Token: dotToken, Object: left}
	exp.Member = &Identifier{Token: p.curToken, Value: memberName}

	return exp
}

// parseTypeAssertion parses a type assertion expression: value.(Type)
func (p *Parser) parseTypeAssertion(value Expression, dotToken lexer.Token) Expression {
	exp := &TypeAssertionExpression{Token: dotToken, Value: value}

	// Current token is '(', move to the type
	p.nextToken()

	// Parse the target type
	exp.TargetType = p.parseTypeSpec()
	if exp.TargetType == nil {
		return nil
	}

	// Expect closing paren
	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}

	return exp
}

// isIdentLike returns true for tokens that can stand in for an identifier in
// declaration positions: TOKEN_IDENT itself plus the reserved words we
// contextually allow as variable / parameter / field / type / sub names.
func (p *Parser) isIdentLike(t lexer.TokenType) bool {
	return t == lexer.TOKEN_IDENT || softKeywords[t]
}

// expectPeekIdentLike is like expectPeek(TOKEN_IDENT) but also accepts
// reserved words that we contextually allow as names.
func (p *Parser) expectPeekIdentLike() bool {
	if p.isIdentLike(p.peekToken.Type) {
		p.nextToken()
		return true
	}
	p.peekError(lexer.TOKEN_IDENT)
	return false
}

// isKeywordToken returns true if the token type is a keyword that can be
// used as a member name. After a dot there is no ambiguity -- a reserved
// word can only be a name there -- so every keyword qualifies, and asking
// the lexer means this can never fall behind the keyword list.
func (p *Parser) isKeywordToken(t lexer.TokenType) bool {
	return lexer.IsKeywordToken(t)
}
