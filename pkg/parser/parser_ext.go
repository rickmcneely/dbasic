package parser

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
)

// This file holds the parsing of classic-BASIC statements and the Go-facing
// constructs. Most of the classic statement words (SWAP, DATA, CLS, OPEN ...)
// are deliberately NOT reserved: they are recognised only at the start of a
// statement and only when what follows could not be an ordinary assignment or
// call. So `data = 5`, `open(x)` and a SUB called Swap all keep working.

// softKeywords are the reserved words that may also be used as ordinary
// names (see lexer.SoftKeywords).
var softKeywords = lexer.SoftKeywords

// registerSoftKeywordPrefixes lets every soft keyword stand as a name at the
// start of an expression, unless something more specific already claimed it.
func (p *Parser) registerSoftKeywordPrefixes() {
	for t := range softKeywords {
		if _, taken := p.prefixParseFns[t]; !taken {
			p.registerPrefix(t, p.parseIdentifier)
		}
	}
}

// curIsWord reports whether the current token is the plain name w (in any
// letter case). Used for statement words that are not reserved.
func (p *Parser) curIsWord(w string) bool {
	return p.curToken.Type == lexer.TOKEN_IDENT && strings.EqualFold(p.curToken.Literal, w)
}

func (p *Parser) peekIsWord(w string) bool {
	return p.peekToken.Type == lexer.TOKEN_IDENT && strings.EqualFold(p.peekToken.Literal, w)
}

// isStmtEnd reports whether a token ends the statement before it.
func isStmtEnd(t lexer.TokenType) bool {
	switch t {
	case lexer.TOKEN_NEWLINE, lexer.TOKEN_EOF, lexer.TOKEN_COLON,
		lexer.TOKEN_COMMENT, lexer.TOKEN_ELSE:
		return true
	}
	return false
}

func isCompoundAssign(t lexer.TokenType) bool {
	switch t {
	case lexer.TOKEN_PLUS_ASSIGN, lexer.TOKEN_MINUS_ASSIGN, lexer.TOKEN_MUL_ASSIGN,
		lexer.TOKEN_DIV_ASSIGN, lexer.TOKEN_AMP_ASSIGN, lexer.TOKEN_MOD_ASSIGN,
		lexer.TOKEN_SHL_ASSIGN, lexer.TOKEN_SHR_ASSIGN:
		return true
	}
	return false
}

// peekMakesName reports whether the token after the current one shows that
// the current word is being used as a variable (`step = 2`, `data[i] = x`,
// `to.Field = 1`, `a, b = f()`) rather than as a statement keyword.
func (p *Parser) peekMakesName() bool {
	switch p.peekToken.Type {
	case lexer.TOKEN_ASSIGN, lexer.TOKEN_LBRACKET, lexer.TOKEN_COMMA,
		lexer.TOKEN_INC, lexer.TOKEN_DEC:
		return true
	case lexer.TOKEN_DOT:
		// Inside a WITH block `SEND .x TO ch` starts an operand with a dot,
		// so there a dot proves nothing.
		return len(p.withStack) == 0
	}
	return isCompoundAssign(p.peekToken.Type)
}

// peekIsOperand reports whether the next token could begin the operand of a
// classic statement such as `SLEEP 2`, `LOCATE r, c` or `DATA 1, 2`. It is
// false for everything that would make the current word a name instead.
func (p *Parser) peekIsOperand() bool {
	if isStmtEnd(p.peekToken.Type) || p.peekMakesName() {
		return false
	}
	switch p.peekToken.Type {
	case lexer.TOKEN_LPAREN, lexer.TOKEN_DOT, lexer.TOKEN_RPAREN, lexer.TOKEN_RBRACKET:
		return false
	}
	// A binary operator next means the word is a value in an expression.
	if _, isInfix := p.infixParseFns[p.peekToken.Type]; isInfix && p.peekToken.Type != lexer.TOKEN_MINUS {
		return false
	}
	return true
}

func (p *Parser) errorAt(tok lexer.Token, message, hint string) {
	p.errors = append(p.errors, p.formatError(tok.Line, tok.Column, message, hint))
}

// callStmt builds the statement `name(args...)`. Several classic statements
// (CLS, BEEP, LOCATE, END ...) are nothing more than a call to a runtime
// function written without brackets.
func callStmt(tok lexer.Token, name string, args ...Expression) *ExpressionStatement {
	fn := &Identifier{Token: tok, Value: name}
	return &ExpressionStatement{Token: tok, Expression: &CallExpression{Token: tok, Function: fn, Arguments: args}}
}

func intLit(tok lexer.Token, v int64) *IntegerLiteral {
	t := tok
	t.Literal = fmt.Sprintf("%d", v)
	return &IntegerLiteral{Token: t, Value: v}
}

// appendStatement adds stmt to list, splicing in the contents of an inline
// block (one source statement that produced several).
func appendStatement(list []Statement, stmt Statement) []Statement {
	// A statement that failed to parse comes back as a nil pointer inside a
	// non-nil interface. It has already been reported; leaving it out keeps
	// the tree free of holes for everything that walks it afterwards.
	if isNilNode(stmt) {
		return list
	}
	if b, ok := stmt.(*BlockStatement); ok && b != nil && b.Inline {
		for _, inner := range b.Statements {
			list = appendStatement(list, inner)
		}
		return list
	}
	return append(list, stmt)
}

// peekStartsArgument reports whether the next token can only be the first
// argument of a bracketless SUB call: a literal or a name. Anything that
// could continue an expression (an operator, a bracket, a dot) is not.
func (p *Parser) peekStartsArgument() bool {
	switch p.peekToken.Type {
	case lexer.TOKEN_STRING, lexer.TOKEN_INT, lexer.TOKEN_FLOAT, lexer.TOKEN_IDENT,
		lexer.TOKEN_TRUE, lexer.TOKEN_FALSE, lexer.TOKEN_NIL, lexer.TOKEN_NOT, lexer.TOKEN_AT:
		return true
	}
	return false
}

// parseBareCall parses `Name arg1, arg2` -- a SUB call written without
// brackets -- into the same call expression `Name(arg1, arg2)` makes.
func (p *Parser) parseBareCall() Statement {
	tok := p.curToken
	call := &CallExpression{Token: tok, Function: &Identifier{Token: tok, Value: tok.Literal}}
	for {
		p.nextToken()
		arg := p.parseExpression(LOWEST)
		if arg == nil {
			return nil
		}
		call.Arguments = append(call.Arguments, arg)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return &ExpressionStatement{Token: tok, Expression: call}
}

// parseQualifiedName reads `Name` or `pkg.Name` starting at the current
// token, insisting that both parts really are names.
func (p *Parser) parseQualifiedName() (string, bool) {
	isName := func() bool {
		return p.curTokenIs(lexer.TOKEN_IDENT) || lexer.IsKeywordToken(p.curToken.Type)
	}
	if !isName() {
		p.errorAt(p.curToken, "expected a type name", "for example Shape or io.Reader")
		return "", false
	}
	name := p.curToken.Literal
	if p.peekTokenIs(lexer.TOKEN_DOT) {
		p.nextToken()
		p.nextToken()
		if !isName() {
			p.errorAt(p.curToken, "expected a type name after the dot", "for example io.Reader")
			return "", false
		}
		name += "." + p.curToken.Literal
	}
	return name, true
}

// parseNumberedLine handles a classic line number: `10 PRINT "HI"`. The
// number becomes a label, so GOTO 10 and GOSUB 10 can find it.
func (p *Parser) parseNumberedLine() Statement {
	label := &LabelStatement{Token: p.curToken, Name: p.curToken.Literal}
	if isStmtEnd(p.peekToken.Type) {
		return label
	}
	p.nextToken()
	rest := p.parseStatement()
	return &BlockStatement{Token: label.Token, Inline: true, Statements: appendStatement([]Statement{label}, rest)}
}

// parseLabelName reads the target of a GOTO / GOSUB / RESTORE: a name or a
// line number. The current token must already be that target.
func (p *Parser) parseLabelName() (string, bool) {
	if p.curTokenIs(lexer.TOKEN_INT) || p.isIdentLike(p.curToken.Type) {
		return p.curToken.Literal, true
	}
	p.errorAt(p.curToken, "expected a label name or line number", "use: GOTO MyLabel  or  GOTO 100")
	return "", false
}

func (p *Parser) parseGosubStatement() Statement {
	stmt := &GosubStatement{Token: p.curToken}
	p.nextToken()
	name, ok := p.parseLabelName()
	if !ok {
		return nil
	}
	stmt.Label = name
	return stmt
}

// parseOnStatement parses the three classic ON forms. The current token is
// the word ON.
//
//	ON n GOTO a, b, c
//	ON n GOSUB a, b, c
//	ON ERROR GOTO label     (same as ONERR GOTO label)
func (p *Parser) parseOnStatement() Statement {
	tok := p.curToken
	if p.peekTokenIs(lexer.TOKEN_ERROR_TYPE) {
		p.nextToken() // ERROR
		if p.peekIsWord("RESUME") {
			// ON ERROR RESUME NEXT: carry on after any statement that fails.
			p.nextToken()
			if !p.expectPeek(lexer.TOKEN_NEXT) {
				return nil
			}
			return &OnErrStatement{Token: tok, Action: OnErrResumeNext, Classic: true}
		}
		// What follows is exactly an ONERR statement.
		stmt := p.parseOnErrStatement()
		if stmt == nil {
			return nil
		}
		stmt.Token = tok
		stmt.Classic = true
		return stmt
	}
	// ON TIMER(n) GOSUB label, ON KEY(n) GOSUB label: event trapping.
	for _, event := range []string{"TIMER", "KEY"} {
		if p.peekIsWord(event) && !p.userRoutines[event] {
			p.nextToken()
			if !p.expectPeek(lexer.TOKEN_LPAREN) {
				return nil
			}
			stmt := &OnGotoStatement{Token: tok, IsGosub: true, Event: event}
			p.nextToken()
			if stmt.Selector = p.parseExpression(LOWEST); stmt.Selector == nil {
				return nil
			}
			if !p.expectPeek(lexer.TOKEN_RPAREN) || !p.expectPeek(lexer.TOKEN_GOSUB) {
				return nil
			}
			p.nextToken()
			name, ok := p.parseLabelName()
			if !ok {
				return nil
			}
			stmt.Labels = []string{name}
			return stmt
		}
	}
	// The events of hardware a terminal does not have.
	for _, event := range []string{"PEN", "PLAY", "STRIG", "COM", "UEVENT"} {
		if p.peekIsWord(event) {
			p.errorAt(p.peekToken, "ON "+event+" (event trapping) is not supported",
				"the events that can be trapped are the clock and the keyboard: ON TIMER(n) GOSUB label, ON KEY(n) GOSUB label")
			for !isStmtEnd(p.peekToken.Type) {
				p.nextToken()
			}
			return nil
		}
	}

	stmt := &OnGotoStatement{Token: tok}
	p.nextToken()
	stmt.Selector = p.parseExpression(LOWEST)
	switch {
	case p.peekTokenIs(lexer.TOKEN_GOTO):
	case p.peekTokenIs(lexer.TOKEN_GOSUB):
		stmt.IsGosub = true
	default:
		p.errorAt(p.peekToken, "ON must be followed by GOTO or GOSUB", "use: ON n GOTO First, Second, Third")
		return nil
	}
	p.nextToken()
	for {
		p.nextToken()
		name, ok := p.parseLabelName()
		if !ok {
			return nil
		}
		stmt.Labels = append(stmt.Labels, name)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return stmt
}

// parseDataStatement parses `DATA 1, -2.5, "text", bare words`. As in
// classic BASIC an unquoted word is a string.
func (p *Parser) parseDataStatement() Statement {
	stmt := &DataStatement{Token: p.curToken}
	for {
		p.nextToken()
		switch {
		case p.curTokenIs(lexer.TOKEN_IDENT) || lexer.IsKeywordToken(p.curToken.Type):
			// Bare words run up to the next comma: DATA New York, Paris
			words := []string{p.curToken.Literal}
			first := p.curToken
			for !p.peekTokenIs(lexer.TOKEN_COMMA) && !isStmtEnd(p.peekToken.Type) {
				p.nextToken()
				words = append(words, p.curToken.Literal)
			}
			stmt.Values = append(stmt.Values, &StringLiteral{Token: first, Value: strings.Join(words, " ")})
		default:
			v := p.parseExpression(LOWEST)
			if v == nil {
				return nil
			}
			stmt.Values = append(stmt.Values, v)
		}
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseReadStatement() Statement {
	stmt := &ReadStatement{Token: p.curToken}
	for {
		p.nextToken()
		target := p.parseExpression(LESSGREATER)
		if target == nil {
			return nil
		}
		stmt.Targets = append(stmt.Targets, target)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseRestoreStatement() Statement {
	stmt := &RestoreStatement{Token: p.curToken}
	if !isStmtEnd(p.peekToken.Type) {
		p.nextToken()
		name, ok := p.parseLabelName()
		if !ok {
			return nil
		}
		stmt.Label = name
	}
	return stmt
}

// parseSwapStatement turns `SWAP a, b` into the tuple assignment
// `a, b = b, a`.
func (p *Parser) parseSwapStatement() Statement {
	tok := p.curToken
	p.nextToken()
	a := p.parseExpression(LESSGREATER)
	if !p.expectPeek(lexer.TOKEN_COMMA) {
		return nil
	}
	p.nextToken()
	b := p.parseExpression(LESSGREATER)
	if a == nil || b == nil {
		return nil
	}
	return &MultiAssignmentStatement{Token: tok, Targets: []Expression{a, b}, Values: []Expression{b, a}}
}

// parseCloseStatement parses `CLOSE`, `CLOSE #1` and `CLOSE #1, #2`.
func (p *Parser) parseCloseStatement() Statement {
	stmt := &CloseStatement{Token: p.curToken}
	for !isStmtEnd(p.peekToken.Type) {
		if p.peekTokenIs(lexer.TOKEN_HASH) {
			p.nextToken()
		}
		p.nextToken()
		n := p.parseExpression(LOWEST)
		if n == nil {
			return nil
		}
		stmt.FileNums = append(stmt.FileNums, n)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return stmt
}

// parseFileNumber reads the `#n,` that starts PRINT #, INPUT # and friends.
// The current token is the statement keyword and the next is known to be #.
func (p *Parser) parseFileNumber() Expression {
	p.nextToken() // #
	p.nextToken()
	n := p.parseExpression(LOWEST)
	if p.peekTokenIs(lexer.TOKEN_COMMA) || p.peekTokenIs(lexer.TOKEN_SEMICOLON) {
		p.nextToken()
	}
	return n
}

// parseClassicStatement recognises the statement words that are not
// reserved. The current token is a plain name. It returns handled=false when
// the name is not one of them (or is being used as an ordinary variable or
// function), leaving the tokens untouched.
func (p *Parser) parseClassicStatement() (Statement, bool) {
	tok := p.curToken
	end := isStmtEnd(p.peekToken.Type)
	operand := p.peekIsOperand()
	name := p.isIdentLike(p.peekToken.Type)

	if stmt, handled := p.parseClassicStatement2(end, operand, name); handled {
		return stmt, true
	}

	switch strings.ToUpper(tok.Literal) {
	case "INTERFACE":
		if name {
			return p.parseInterfaceStatement(), true
		}
	case "FALLTHROUGH":
		// At the end of a CASE: carry on into the next one.
		if end {
			return &FallthroughStatement{Token: tok}, true
		}
	case "DEF":
		// DEF FNname(x) = expression: a one-line function.
		if name && len(p.peekToken.Literal) > 2 && strings.EqualFold(p.peekToken.Literal[:2], "FN") {
			return p.parseDefFn(), true
		}
	case "ENUM":
		if name {
			return p.parseEnumStatement(), true
		}
	case "SWAP":
		if name {
			return p.parseSwapStatement(), true
		}
	case "EMBEDDED":
		if name {
			return p.parseEmbeddedStatement(), true
		}
	case "DATA":
		if operand {
			return p.parseDataStatement(), true
		}
	case "READ":
		if name {
			return p.parseReadStatement(), true
		}
	case "RESTORE":
		if end || name || p.peekTokenIs(lexer.TOKEN_INT) {
			return p.parseRestoreStatement(), true
		}
	case "GOSUB":
		// (reserved, handled by the caller; listed for completeness)
	case "ON":
		if operand {
			return p.parseOnStatement(), true
		}
		// ON (expr) GOTO ...: a bracket could equally begin the arguments
		// of a call to something named On, so try it as the statement and
		// go back if it does not turn out to be one.
		if key := (tryKey{"on", p.curToken.Line, p.curToken.Column}); p.peekTokenIs(lexer.TOKEN_LPAREN) && !p.gaveUpTries[key] {
			saved := p.snapshot()
			if stmt := p.parseOnStatement(); stmt != nil && len(p.errors) == saved.errorCount {
				return stmt, true
			}
			p.restore(saved)
			p.triedAndFailed(key)
		}
	case "OPEN":
		if operand {
			return p.parseOpenStatement(), true
		}
	case "CLOSE":
		if end || p.peekTokenIs(lexer.TOKEN_HASH) || p.peekTokenIs(lexer.TOKEN_INT) || name {
			return p.parseCloseStatement(), true
		}
	case "WRITE":
		// WRITE #n, a, b to a file; WRITE a, b to the screen.
		if p.peekTokenIs(lexer.TOKEN_HASH) || (!p.userRoutines["WRITE"] && (operand || (end && !p.labelShape()))) {
			stmt := p.parsePrintStatement()
			if stmt != nil {
				stmt.IsWrite = true
			}
			return stmt, true
		}
	case "RANDOMIZE":
		if end {
			return callStmt(tok, "Randomize", &CallExpression{Token: tok, Function: &Identifier{Token: tok, Value: "Now"}}), true
		}
		if operand {
			p.nextToken()
			seed := p.parseExpression(LOWEST)
			lng := &CallExpression{Token: tok, Function: &Identifier{Token: tok, Value: "Lng"}, Arguments: []Expression{seed}}
			return callStmt(tok, "Randomize", lng), true
		}
	case "CLS":
		if end {
			return callStmt(tok, "Cls"), true
		}
	case "BEEP":
		if end {
			return callStmt(tok, "Beep"), true
		}
	case "STOP", "SYSTEM":
		if end {
			return callStmt(tok, "Exit", intLit(tok, 0)), true
		}
	case "LOCATE":
		if operand {
			p.nextToken()
			row := p.parseExpression(LOWEST)
			var col Expression = intLit(tok, 1)
			if p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken()
				p.nextToken()
				col = p.parseExpression(LOWEST)
			}
			return callStmt(tok, "Locate", row, col), true
		}
	case "COLOR":
		if operand {
			p.nextToken()
			fg := p.parseExpression(LOWEST)
			var bg Expression = intLit(tok, -1)
			if p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken()
				p.nextToken()
				bg = p.parseExpression(LOWEST)
			}
			return callStmt(tok, "Color", fg, bg), true
		}
	case "SLEEP":
		// The statement counts in seconds, as QBasic's did. The function
		// Sleep(ms) counts in milliseconds.
		if operand {
			p.nextToken()
			secs := p.parseExpression(LOWEST)
			ms := &InfixExpression{Token: tok, Operator: "*", Left: secs, Right: intLit(tok, 1000)}
			return callStmt(tok, "Sleep", ms), true
		}
		// SLEEP on its own waits for a key.
		if end && !p.userRoutines["SLEEP"] && !p.labelShape() {
			return callStmt(tok, "SleepKey"), true
		}
	case "ERASE":
		if name {
			p.nextToken()
			target := p.parseExpression(LESSGREATER)
			return callStmt(tok, "Erase", target), true
		}
	}
	return nil, false
}

// parseDefFn parses the classic one-line function:
//
//	DEF FNarea(w, h) = w * h
//	DEF FNgreet$(who$) = "Hello, " + who$
//
// It becomes an ordinary FUNCTION. Parameters and the result are DOUBLE
// unless a type suffix (or AS type) says otherwise. The current token is DEF.
func (p *Parser) parseDefFn() Statement {
	stmt := &FunctionStatement{Token: p.curToken}
	p.nextToken()
	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}

	double := func(tok lexer.Token) *TypeSpec {
		if t := p.implicitType(tok); t != nil {
			return t
		}
		return &TypeSpec{Token: tok, Name: "DOUBLE"}
	}
	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		for !p.peekTokenIs(lexer.TOKEN_RPAREN) {
			if !p.expectPeekIdentLike() {
				return nil
			}
			param := &Parameter{Name: &Identifier{Token: p.curToken, Value: p.curToken.Literal}}
			switch {
			case p.peekTokenIs(lexer.TOKEN_AS):
				p.nextToken()
				p.nextToken()
				param.Type = p.parseTypeSpec()
			case suffixType(param.Name.Token) != nil:
				param.Type = suffixType(param.Name.Token)
			default:
				param.Type = double(param.Name.Token)
			}
			stmt.Params = append(stmt.Params, param)
			if !p.peekTokenIs(lexer.TOKEN_COMMA) {
				break
			}
			p.nextToken()
		}
		if !p.expectPeek(lexer.TOKEN_RPAREN) {
			return nil
		}
	}

	ret := suffixType(stmt.Name.Token)
	if ret == nil {
		ret = double(stmt.Name.Token)
	}
	stmt.ReturnTypes = []*TypeSpec{ret}

	// DEF FNname(x) with nothing after it begins the long form, which runs
	// to END DEF and sets its result by assigning to its name.
	if isStmtEnd(p.peekToken.Type) {
		p.nextToken()
		stmt.Body = p.parseDefBody(stmt)
		return stmt
	}

	if !p.expectPeek(lexer.TOKEN_ASSIGN) {
		return nil
	}
	tok := p.curToken
	p.nextToken()
	value := p.parseExpression(LOWEST)
	if value == nil {
		return nil
	}
	stmt.Body = &BlockStatement{Token: tok, Statements: []Statement{
		&ReturnStatement{Token: tok, Values: []Expression{value}},
	}}
	return stmt
}

// parserState is everything needed to return the parser to an earlier
// point in the source, for the rare statement that has to be tried one way
// before it is known which way to read it.
type parserState struct {
	lex        lexer.Lexer
	cur, peek  lexer.Token
	errorCount int
	withDepth  int
}

func (p *Parser) snapshot() parserState {
	return parserState{lex: *p.l, cur: p.curToken, peek: p.peekToken, errorCount: len(p.errors), withDepth: len(p.withStack)}
}

// maxNesting is how deeply the parts of a program may be nested: blocks
// inside blocks, brackets inside brackets, and the operators of one
// expression, each of which nests what stands on its left. Nothing a person
// writes comes near it. Without a limit a short file of nothing but opening
// brackets, or one very long sum, overflows the stack of every tool that
// walks the tree -- and a stack overflow cannot be recovered from: it would
// take the editor's language server down with it.
const maxNesting = 500

// enter steps one level deeper. It reports false, having recorded an error
// and skipped the rest of the file, when that is deeper than maxNesting;
// the caller gives up what it was parsing. Every enter is paired with a
// leave, whatever it reported.
func (p *Parser) enter() bool {
	p.depth++
	if p.depth <= maxNesting {
		return true
	}
	if !p.curTokenIs(lexer.TOKEN_EOF) {
		p.errorAt(p.curToken, fmt.Sprintf("this is nested more than %d levels deep", maxNesting),
			"split the expression over several statements, or move the inner blocks into a SUB of their own")
		for !p.curTokenIs(lexer.TOKEN_EOF) {
			p.nextToken()
		}
	}
	return false
}

func (p *Parser) leave(levels int) { p.depth -= levels }

// tryKey names one place in the source where one kind of statement or
// literal was tried.
type tryKey struct {
	what         string
	line, column int
}

// triedAndFailed records that what was tried at key is not there, so that
// it is not tried again when the same text is parsed a second time. Without
// it, tries nested inside each other each double the work of the one
// around them.
func (p *Parser) triedAndFailed(key tryKey) {
	if p.gaveUpTries == nil {
		p.gaveUpTries = map[tryKey]bool{}
	}
	p.gaveUpTries[key] = true
}

func (p *Parser) restore(s parserState) {
	*p.l = s.lex
	p.curToken, p.peekToken = s.cur, s.peek
	p.errors = p.errors[:s.errorCount]
	p.withStack = p.withStack[:s.withDepth]
}

// parseEndStatement handles a bare END, which stops the program.
func (p *Parser) parseEndStatement() Statement {
	return callStmt(p.curToken, "Exit", intLit(p.curToken, 0))
}

// parseInterfaceStatement parses an INTERFACE block. The current token is
// the word INTERFACE.
func (p *Parser) parseInterfaceStatement() Statement {
	stmt := &InterfaceStatement{Token: p.curToken}
	p.nextToken()
	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
	p.nextToken()
	p.skipNewlines()

	for !p.curTokenIs(lexer.TOKEN_EOF) {
		if p.curTokenIs(lexer.TOKEN_END) {
			if p.peekIsWord("INTERFACE") {
				p.nextToken()
				return stmt
			}
			p.errorAt(p.curToken, "expected END INTERFACE", "")
			return nil
		}
		switch p.curToken.Type {
		case lexer.TOKEN_EMBED:
			p.nextToken()
			name, ok := p.parseQualifiedName()
			if !ok {
				return nil
			}
			stmt.Embedded = append(stmt.Embedded, name)
		case lexer.TOKEN_FUNCTION, lexer.TOKEN_SUB:
			isSub := p.curTokenIs(lexer.TOKEN_SUB)
			m := &InterfaceMethod{Token: p.curToken}
			if !p.expectPeekIdentLike() && !p.acceptPeekKeywordName() {
				return nil
			}
			m.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
			if !p.expectPeek(lexer.TOKEN_LPAREN) {
				return nil
			}
			m.Params = p.parseParameters()
			if !p.expectPeek(lexer.TOKEN_RPAREN) {
				return nil
			}
			if !isSub && p.peekTokenIs(lexer.TOKEN_AS) {
				p.nextToken()
				p.nextToken()
				m.ReturnTypes = p.parseReturnTypeList()
			}
			stmt.Methods = append(stmt.Methods, m)
		default:
			// A line of types -- INTEGER OR ~DOUBLE -- makes the interface a
			// type set: a constraint on what a generic routine accepts.
			if p.curTokenIs(lexer.TOKEN_TILDE) || p.curTokenIs(lexer.TOKEN_IDENT) || p.curTokenIs(lexer.TOKEN_LBRACKET) ||
				lexer.IsKeywordToken(p.curToken.Type) {
				set := p.parseConstraint()
				if set == nil {
					return nil
				}
				stmt.TypeSets = append(stmt.TypeSets, set)
				break
			}
			p.errorAt(p.curToken, "unexpected "+p.curToken.Literal+" inside INTERFACE",
				"an INTERFACE lists method signatures: FUNCTION Name(args) AS T  or  SUB Name(args)")
			return nil
		}
		p.nextToken()
		p.skipNewlines()
	}
	p.errorAt(stmt.Token, "INTERFACE "+stmt.Name.Value+" has no END INTERFACE", "")
	return nil
}

// acceptPeekKeywordName lets a method be named after a reserved word, which
// Go interfaces often require (String, Error, Close, Type ...). It discards
// the "expected IDENT" error that expectPeekIdentLike just recorded.
func (p *Parser) acceptPeekKeywordName() bool {
	if lexer.IsKeywordToken(p.peekToken.Type) {
		if n := len(p.errors); n > 0 {
			p.errors = p.errors[:n-1]
		}
		p.nextToken()
		return true
	}
	return false
}

// parseReturnTypeList parses what follows AS in a signature: one type, or a
// bracketed list of them. The current token is the first token after AS.
func (p *Parser) parseReturnTypeList() []*TypeSpec {
	var types []*TypeSpec
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		for !p.curTokenIs(lexer.TOKEN_RPAREN) && !p.curTokenIs(lexer.TOKEN_EOF) {
			types = append(types, p.parseTypeSpec())
			if p.peekTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken()
			}
			p.nextToken()
		}
		return types
	}
	return append(types, p.parseTypeSpec())
}

// parseEnumStatement parses an ENUM block. The current token is the word ENUM.
func (p *Parser) parseEnumStatement() Statement {
	stmt := &EnumStatement{Token: p.curToken}
	p.nextToken()
	stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
	p.nextToken()
	p.skipNewlines()

	for !p.curTokenIs(lexer.TOKEN_EOF) {
		if p.curTokenIs(lexer.TOKEN_END) {
			if p.peekIsWord("ENUM") {
				p.nextToken()
				return stmt
			}
			p.errorAt(p.curToken, "expected END ENUM", "")
			return nil
		}
		if !p.isIdentLike(p.curToken.Type) {
			p.errorAt(p.curToken, "expected a name inside ENUM", "list one name per line, optionally with = value")
			return nil
		}
		m := &EnumMember{Token: p.curToken, Name: &Identifier{Token: p.curToken, Value: p.curToken.Literal}}
		if p.peekTokenIs(lexer.TOKEN_ASSIGN) {
			p.nextToken()
			p.nextToken()
			m.Value = p.parseExpression(LOWEST)
		}
		stmt.Members = append(stmt.Members, m)
		// Members may also share a line: Red, Green, Blue
		if p.peekTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		}
		p.nextToken()
		p.skipNewlines()
	}
	p.errorAt(stmt.Token, "ENUM "+stmt.Name.Value+" has no END ENUM", "")
	return nil
}

// parseForEach parses the rest of `FOR EACH v IN xs` / `FOR EACH k, v IN xs`.
// The current token is the word EACH.
func (p *Parser) parseForEach(tok lexer.Token) Statement {
	stmt := &ForEachStatement{Token: tok}
	if !p.expectPeekIdentLike() {
		return nil
	}
	stmt.Value = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
	if p.peekTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		if !p.expectPeekIdentLike() {
			return nil
		}
		stmt.Key = stmt.Value
		stmt.Value = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
	}
	if !p.peekIsWord("IN") {
		p.errorAt(p.peekToken, "expected IN after the FOR EACH variable", "use: FOR EACH item IN list")
		return nil
	}
	p.nextToken()
	p.nextToken()
	stmt.Collection = p.parseExpression(LOWEST)

	p.nextToken()
	stmt.Body = p.parseBlockStatement(lexer.TOKEN_NEXT)
	p.finishNext()
	return stmt
}

// parseChanSelect parses a channel SELECT. The current token is SELECT and
// the next is the end of the line.
func (p *Parser) parseChanSelect() Statement {
	stmt := &ChanSelectStatement{Token: p.curToken}
	p.nextToken()
	p.skipNewlines()

	for p.curTokenIs(lexer.TOKEN_CASE) {
		if p.peekTokenIs(lexer.TOKEN_ELSE) {
			p.nextToken()
			p.nextToken()
			stmt.Default = p.parseBlockStatement(lexer.TOKEN_END, lexer.TOKEN_CASE)
			continue
		}
		c := &ChanSelectCase{Token: p.curToken}
		p.nextToken()
		switch p.curToken.Type {
		case lexer.TOKEN_RECEIVE:
			// `CASE RECEIVE FROM ch` waits without keeping the value.
			if p.peekTokenIs(lexer.TOKEN_FROM) {
				recv := &ReceiveStatement{Token: p.curToken}
				p.nextToken()
				p.nextToken()
				recv.Channel = p.parseExpression(LOWEST)
				c.Recv = recv
			} else {
				c.Recv = p.parseReceiveStatement()
			}
		case lexer.TOKEN_SEND:
			c.Send = p.parseSendStatement()
		default:
			p.errorAt(p.curToken, "a channel SELECT needs RECEIVE or SEND after CASE",
				"use: CASE RECEIVE v FROM ch  |  CASE SEND x TO ch  |  CASE ELSE")
			return nil
		}
		if c.Recv == nil && c.Send == nil {
			return nil
		}
		p.nextToken()
		c.Body = p.parseBlockStatement(lexer.TOKEN_CASE, lexer.TOKEN_END)
		stmt.Cases = append(stmt.Cases, c)
	}

	if p.curTokenIs(lexer.TOKEN_END) && !p.abortBlock {
		p.nextToken() // SELECT
	}
	return stmt
}

// parseTypeSwitch parses `SELECT TYPE v` ... `END SELECT`. The current token
// is SELECT and the next is TYPE.
func (p *Parser) parseTypeSwitch() Statement {
	stmt := &TypeSwitchStatement{Token: p.curToken}
	p.nextToken() // TYPE
	p.nextToken()
	stmt.Subject = p.parseExpression(LOWEST)
	// `SELECT TYPE n = expr` names the narrowed value; otherwise a plain
	// variable keeps its own name.
	if inf, ok := stmt.Subject.(*InfixExpression); ok && inf.Operator == "=" {
		if id, isName := inf.Left.(*Identifier); isName {
			stmt.Binding = id
			stmt.Subject = inf.Right
		}
	} else if id, ok := stmt.Subject.(*Identifier); ok {
		stmt.Binding = id
	}

	p.nextToken()
	p.skipNewlines()

	for p.curTokenIs(lexer.TOKEN_CASE) {
		if p.peekTokenIs(lexer.TOKEN_ELSE) {
			p.nextToken()
			p.nextToken()
			stmt.Default = p.parseBlockStatement(lexer.TOKEN_END, lexer.TOKEN_CASE)
			continue
		}
		c := &TypeCase{Token: p.curToken}
		for {
			p.nextToken()
			if p.curTokenIs(lexer.TOKEN_NIL) {
				c.Types = append(c.Types, &TypeSpec{Token: p.curToken, Name: "NIL"})
			} else {
				c.Types = append(c.Types, p.parseTypeSpec())
			}
			if !p.peekTokenIs(lexer.TOKEN_COMMA) {
				break
			}
			p.nextToken()
		}
		p.nextToken()
		c.Body = p.parseBlockStatement(lexer.TOKEN_CASE, lexer.TOKEN_END)
		stmt.Cases = append(stmt.Cases, c)
	}

	if p.curTokenIs(lexer.TOKEN_END) && !p.abortBlock {
		p.nextToken() // SELECT
	}
	return stmt
}

// parseCaseValue parses one entry of a CASE list into the clause:
//
//	CASE 5            a value
//	CASE 1 TO 5       a range
//	CASE IS >= 10     a comparison
//
// The current token is the first token of the entry.
func (p *Parser) parseCaseValue(c *CaseClause) bool {
	if p.curIsWord("IS") {
		switch p.peekToken.Type {
		case lexer.TOKEN_ASSIGN, lexer.TOKEN_NEQ, lexer.TOKEN_LT, lexer.TOKEN_GT,
			lexer.TOKEN_LTE, lexer.TOKEN_GTE:
			p.nextToken()
			op := p.curToken.Literal
			p.nextToken()
			v := p.parseExpression(LOWEST)
			if v == nil {
				return false
			}
			c.Compares = append(c.Compares, &CaseCompare{Operator: op, Value: v})
			return true
		}
	}
	v := p.parseExpression(LOWEST)
	if v == nil {
		return false
	}
	if p.peekTokenIs(lexer.TOKEN_TO) {
		p.nextToken()
		p.nextToken()
		hi := p.parseExpression(LOWEST)
		if hi == nil {
			return false
		}
		c.Ranges = append(c.Ranges, &CaseRange{Low: v, High: hi})
		return true
	}
	c.Values = append(c.Values, v)
	return true
}

// suffixType returns the type a classic suffix gives a name: name$ is a
// STRING, n% an INTEGER, x# a DOUBLE, y! a SINGLE. It returns nil for a name
// with no suffix.
func suffixType(tok lexer.Token) *TypeSpec {
	name := tok.Literal
	if name == "" {
		return nil
	}
	var t string
	switch name[len(name)-1] {
	case '$':
		t = "STRING"
	case '%':
		t = "INTEGER"
	case '#':
		t = "DOUBLE"
	case '!':
		t = "SINGLE"
	case '&':
		t = "LONG"
	default:
		return nil
	}
	return &TypeSpec{Token: tok, Name: t}
}

// parseDimList parses everything after DIM / STATIC:
//
//	DIM a AS INTEGER
//	DIM a, b AS INTEGER, s AS STRING     (a and b are both INTEGER)
//	DIM total = 0                        (type taken from the value)
//	DIM name$, count%                    (type taken from the suffix)
//	DIM grid(3, 4) AS INTEGER
//	DIM SHARED score AS INTEGER          (SHARED is accepted and ignored)
func (p *Parser) parseDimList(isStatic bool) Statement {
	tok := p.curToken

	// QB's `DIM SHARED x`: every module-level variable is already visible
	// everywhere, so the word adds nothing -- unless it is the variable.
	if p.peekTokenIs(lexer.TOKEN_SHARED) {
		p.nextToken()
		if !p.isIdentLike(p.peekToken.Type) {
			return p.finishDimList(tok, isStatic)
		}
	}
	if !p.expectPeekIdentLike() {
		return nil
	}
	return p.finishDimList(tok, isStatic)
}

// finishDimList parses the declarations themselves; the current token is the
// first variable name.
func (p *Parser) finishDimList(tok lexer.Token, isStatic bool) Statement {
	var decls []*DimStatement
	// written[i] is the type as the programmer wrote it for decls[i] -- for
	// `DIM xs() AS T` that is T, although the variable itself is a list of T.
	var written []*TypeSpec
	for {
		d := &DimStatement{Token: tok, IsStatic: isStatic}
		d.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
		emptyParens := false

		if p.peekTokenIs(lexer.TOKEN_LPAREN) {
			p.nextToken()
			if p.peekTokenIs(lexer.TOKEN_RPAREN) {
				emptyParens = true // DIM xs() AS T: a list with nothing in it yet
				p.nextToken()
			} else {
				var ok bool
				if d.Dims, d.Lowers, ok = p.parseBounds(); !ok {
					return nil
				}
				d.ArraySize = d.Dims[0]
			}
		}

		if p.peekTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			p.nextToken()
			d.Type = p.parseTypeSpec()
			if d.Type == nil {
				return nil
			}
		}
		if p.peekTokenIs(lexer.TOKEN_ASSIGN) {
			p.nextToken()
			p.nextToken()
			d.Value = p.parseExpression(LOWEST)
		}
		d.EmptyParens = emptyParens
		decls = append(decls, d)
		written = append(written, d.Type)

		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
		if !p.expectPeekIdentLike() {
			return nil
		}
	}

	// `DIM a, b AS INTEGER`: a type covers the untyped names to its left.
	var pending *TypeSpec
	for i := len(decls) - 1; i >= 0; i-- {
		d := decls[i]
		switch {
		case written[i] != nil:
			pending = written[i]
		case d.Value == nil && suffixType(d.Name.Token) == nil && pending != nil:
			d.Type = pending
		}
	}
	for _, d := range decls {
		if d.Type == nil {
			d.Type = suffixType(d.Name.Token)
		}
		if d.Type == nil && d.Value == nil {
			d.Type = p.implicitType(d.Name.Token) // DEFINT A-Z and its relatives
		}
		if d.Type == nil && d.Value == nil {
			p.errorAt(d.Name.Token, "DIM "+d.Name.Value+" needs a type",
				"write DIM "+d.Name.Value+" AS INTEGER, or give it a starting value: DIM "+d.Name.Value+" = 0")
			return nil
		}
		if d.EmptyParens && d.Type != nil {
			d.Type = &TypeSpec{Token: d.Type.Token, IsArray: true, ElementType: d.Type, Name: "[]" + d.Type.Name}
		}
	}

	if len(decls) == 1 {
		return decls[0]
	}
	block := &BlockStatement{Token: tok, Inline: true}
	for _, d := range decls {
		block.Statements = append(block.Statements, d)
	}
	return block
}

// parseConstList parses `CONST A = 1`, `CONST B AS DOUBLE = 2.5` and several
// of either on one line separated by commas.
func (p *Parser) parseConstList() Statement {
	tok := p.curToken
	var decls []Statement
	for {
		stmt := &ConstStatement{Token: tok}
		if !p.expectPeekIdentLike() {
			return nil
		}
		stmt.Name = &Identifier{Token: p.curToken, Value: p.curToken.Literal}
		if p.peekTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			p.nextToken()
			stmt.Type = p.parseTypeSpec()
		}
		if !p.expectPeek(lexer.TOKEN_ASSIGN) {
			return nil
		}
		p.nextToken()
		stmt.Value = p.parseExpression(LOWEST)
		decls = append(decls, stmt)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	if len(decls) == 1 {
		return decls[0]
	}
	return &BlockStatement{Token: tok, Inline: true, Statements: decls}
}

// parseTypeParams parses `OF T, U AS constraint)` -- the type parameters of a
// generic routine. The current token is the opening bracket and the next is
// OF; on return the current token is the closing bracket.
func (p *Parser) parseTypeParams() []*TypeParam {
	var params []*TypeParam
	p.nextToken() // OF
	for {
		if !p.expectPeekIdentLike() {
			return nil
		}
		tp := &TypeParam{Name: &Identifier{Token: p.curToken, Value: p.curToken.Literal}}
		if p.peekTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			p.nextToken()
			tp.Constraint = p.parseConstraint()
			if tp.Constraint == nil {
				return nil
			}
		}
		params = append(params, tp)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}
	return params
}

// parseFuncTypeSpec parses a function type:
//
//	FUNCTION(INTEGER, STRING) AS BOOLEAN
//	FUNCTION(a AS INTEGER) AS (INTEGER, ERROR)
//	SUB(STRING)
//
// The current token is FUNCTION or SUB.
func (p *Parser) parseFuncTypeSpec() *TypeSpec {
	spec := &TypeSpec{Token: p.curToken, IsFunc: true, Name: "FUNC"}
	isSub := p.curTokenIs(lexer.TOKEN_SUB)
	if !p.expectPeek(lexer.TOKEN_LPAREN) {
		return nil
	}
	for !p.peekTokenIs(lexer.TOKEN_RPAREN) {
		p.nextToken()
		// An optional parameter name: `a AS INTEGER`.
		if p.isIdentLike(p.curToken.Type) && p.peekTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			p.nextToken()
		}
		t := p.parseTypeSpec()
		if t == nil {
			return nil
		}
		spec.FuncParams = append(spec.FuncParams, t)
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	if !p.expectPeek(lexer.TOKEN_RPAREN) {
		return nil
	}
	if !isSub && p.peekTokenIs(lexer.TOKEN_AS) {
		p.nextToken()
		p.nextToken()
		spec.FuncReturns = p.parseReturnTypeList()
	}
	return spec
}

// WrapTopLevel turns loose top-level statements into the program's Main.
// The compiler calls it once, on the whole program, after ParseProgram.
//
// Classic BASIC programs simply start at the top of the file. So when a
// program has statements outside any SUB and no SUB Main of its own, those
// statements become Main. Variables DIMmed at that level stay visible to
// every SUB and FUNCTION, as `DIM SHARED` made them in QBasic.
func (p *Parser) WrapTopLevel(program *Program) {
	if program == nil {
		return
	}
	hasMain := false
	var loose []Statement
	for _, st := range program.Statements {
		switch s := st.(type) {
		case *SubStatement:
			if s.Name != nil && strings.EqualFold(s.Name.Value, "Main") {
				hasMain = true
			}
		case *ImportStatement, *ConstStatement, *TypeStatement, *InterfaceStatement,
			*EnumStatement, *FunctionStatement, *MethodStatement, *OptionStatement, *CgoStatement,
			*SharedStatement, *DimStatement, *DataStatement:
		case *BlockStatement:
			if len(s.Statements) > 0 {
				loose = append(loose, st)
			}
		default:
			loose = append(loose, st)
		}
	}
	if len(loose) == 0 {
		return
	}
	if hasMain {
		line := StatementLine(loose[0])
		p.errors = append(p.errors, p.formatError(line, 0,
			"statement outside any SUB or FUNCTION",
			"this program has a SUB Main(), so all of its code belongs inside SUBs and FUNCTIONs"))
		return
	}

	// Everything that is not a declaration moves into Main, in order. The
	// DIMs move too -- so that `DIM a(n)` runs when it is reached, after n
	// has been given a value -- but are flagged to stay program-wide.
	main := &SubStatement{Implicit: true}
	main.Body = &BlockStatement{}
	var decls []Statement
	for _, st := range program.Statements {
		switch s := st.(type) {
		case *ImportStatement, *ConstStatement, *TypeStatement, *InterfaceStatement,
			*EnumStatement, *SubStatement, *FunctionStatement, *MethodStatement,
			*OptionStatement, *SharedStatement, *CgoStatement:
			decls = append(decls, st)
		case *DimStatement:
			if len(s.Embed) > 0 {
				decls = append(decls, st) // filled in when the program is built
				continue
			}
			s.Global = true
			main.Body.Statements = append(main.Body.Statements, st)
		default:
			if main.Name == nil {
				tok := lexer.Token{Type: lexer.TOKEN_IDENT, Literal: "Main", Line: StatementLine(st)}
				main.Token = tok
				main.Name = &Identifier{Token: tok, Value: "Main"}
				main.Body.Token = tok
			}
			main.Body.Statements = append(main.Body.Statements, st)
		}
	}
	program.Statements = append(decls, main)
}

// StatementLine returns the source line a statement starts on (0 if unknown).
func StatementLine(st Statement) int {
	return NodeLine(st)
}

// NodeLine returns the source line of a node's own token, or 0. Every node
// keeps the token it was built from in a field called Token; reading it by
// reflection saves a type switch that would need a new case for every node
// kind (and, when one was forgotten, silently lost the line number).
func NodeLine(n Node) int {
	if isNilNode(n) {
		return 0
	}
	v := reflect.ValueOf(n)
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return 0
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return 0
	}
	f := v.FieldByName("Token")
	if !f.IsValid() {
		return 0
	}
	if tok, ok := f.Interface().(lexer.Token); ok {
		return tok.Line
	}
	return 0
}

// --- literals with a written-out type ------------------------------------

// parseTypedLiteral parses a literal that begins with its type: the current
// token starts the type and a `{` must follow it.
func (p *Parser) parseTypedLiteral(fieldKeys bool) Expression {
	tok := p.curToken
	spec := p.parseTypeSpec()
	if spec == nil {
		return nil
	}
	lit := &CompositeLiteral{Token: tok, Type: spec, FieldKeys: fieldKeys}
	if !p.peekTokenIs(lexer.TOKEN_LBRACE) {
		p.errorAt(p.peekToken, "expected { after the type "+spec.String(),
			"a literal is written with its values in braces: MAP OF STRING TO INTEGER{\"a\": 1}")
		return nil
	}
	p.nextToken()
	if !p.parseCompositeElements(lit, nil) {
		return nil
	}
	return lit
}

// parseCompositeElements parses the inside of a literal's braces into lit:
// values, or key: value pairs, separated by commas and free to run over
// several lines. The current token is the `{` -- unless first is given, in
// which case that is the first key, already parsed, and the current token is
// its last one. On return the current token is the closing brace.
func (p *Parser) parseCompositeElements(lit *CompositeLiteral, first Expression) bool {
	add := func(key, value Expression) bool {
		if value == nil {
			return false
		}
		lit.Keys = append(lit.Keys, key)
		lit.Values = append(lit.Values, value)
		return true
	}
	// value parses what follows a key's colon (the colon is the next token).
	value := func() Expression {
		p.nextToken() // the colon
		p.nextToken()
		for p.curTokenIs(lexer.TOKEN_NEWLINE) || p.curTokenIs(lexer.TOKEN_COMMENT) {
			p.nextToken()
		}
		return p.parseExpression(LOWEST)
	}

	if first != nil {
		if !add(first, value()) {
			return false
		}
	} else {
		p.skipPeekNewlines()
		if p.peekTokenIs(lexer.TOKEN_RBRACE) {
			p.nextToken()
			return true
		}
	}

	for {
		if len(lit.Values) > 0 {
			p.skipPeekNewlines()
			if !p.peekTokenIs(lexer.TOKEN_COMMA) {
				break
			}
			p.nextToken() // the comma
			p.skipPeekNewlines()
			if p.peekTokenIs(lexer.TOKEN_RBRACE) {
				break // a trailing comma
			}
		}
		p.nextToken()

		// A name before a colon is taken as it stands, so a field may be
		// called anything (End: 5, Next: n).
		if (p.curTokenIs(lexer.TOKEN_IDENT) || lexer.IsKeywordToken(p.curToken.Type)) && p.peekTokenIs(lexer.TOKEN_COLON) &&
			!p.curTokenIs(lexer.TOKEN_TRUE) && !p.curTokenIs(lexer.TOKEN_FALSE) && !p.curTokenIs(lexer.TOKEN_NIL) {
			key := &Identifier{Token: p.curToken, Value: p.curToken.Literal}
			if !add(key, value()) {
				return false
			}
			continue
		}
		item := p.parseExpression(LOWEST)
		if item == nil {
			return false
		}
		if p.peekTokenIs(lexer.TOKEN_COLON) {
			if !add(item, value()) {
				return false
			}
			continue
		}
		add(nil, item)
	}
	return p.expectPeek(lexer.TOKEN_RBRACE)
}

// tryArrayLiteral parses [3]INTEGER{...} or [...]INTEGER{...}. The current
// token is the opening bracket. If what follows is not such a literal --
// [a, b] is a list of values -- nothing is consumed and nil is returned.
func (p *Parser) tryArrayLiteral(start lexer.Token) (lit Expression, first Expression, haveFirst bool) {
	spec := &TypeSpec{Token: start, IsArray: true}
	if p.peekTokenIs(lexer.TOKEN_ELLIPSIS) {
		saved := p.snapshot()
		p.nextToken()
		spec.AutoLen = true
		if !p.peekTokenIs(lexer.TOKEN_RBRACKET) {
			p.restore(saved)
			return nil, nil, false
		}
		if lit, is := p.arrayLiteralRest(start, spec); is {
			return lit, nil, false
		}
		p.restore(saved)
		return nil, nil, false
	}
	// Either way the bracket is followed by an expression: the length of
	// the array, or the first value of a list. It is parsed once and kept.
	// (Parsing it, going back and parsing it again doubled the work at
	// every level of [[[[ ... ]]]], which no file is too short to hang on.)
	p.nextToken()
	first = p.parseExpression(LOWEST)
	if first == nil || !p.peekTokenIs(lexer.TOKEN_RBRACKET) {
		return nil, first, true
	}
	key := tryKey{"array", p.peekToken.Line, p.peekToken.Column}
	if p.gaveUpTries[key] {
		return nil, first, true
	}
	saved := p.snapshot()
	spec.ArraySize = first
	if lit, is := p.arrayLiteralRest(start, spec); is {
		return lit, nil, false
	}
	p.restore(saved)
	p.triedAndFailed(key)
	return nil, first, true
}

// arrayLiteralRest parses what follows the length in [3]INTEGER{1, 2, 3}:
// the next token is the closing bracket. It reports false if what follows
// is not the type and the brace of an array literal; the caller then goes
// back. Once the brace is there it is an array literal, well formed or not
// (nil if not).
func (p *Parser) arrayLiteralRest(start lexer.Token, spec *TypeSpec) (Expression, bool) {
	errorCount := len(p.errors)
	p.nextToken() // ]
	if !p.peekStartsType() {
		return nil, false
	}
	p.nextToken()
	spec.ElementType = p.parseTypeSpec()
	if spec.ElementType == nil || len(p.errors) != errorCount || !p.peekTokenIs(lexer.TOKEN_LBRACE) {
		return nil, false
	}
	spec.Name = "[]" + spec.ElementType.Name
	p.nextToken()
	lit := &CompositeLiteral{Token: start, Type: spec}
	if !p.parseCompositeElements(lit, nil) {
		return nil, true
	}
	return lit, true
}

// structTypeAhead reports whether the TYPE{ at the current token begins a
// struct type with no name -- TYPE{X AS INTEGER} -- rather than a literal
// of a type that happens to be called Type. Nothing is consumed.
func (p *Parser) structTypeAhead() bool {
	saved := p.snapshot()
	defer p.restore(saved)
	p.nextToken() // {
	p.nextToken()
	return p.isIdentLike(p.curToken.Type) && p.peekTokenIs(lexer.TOKEN_AS)
}

// parseStructTypeFields parses the fields of TYPE{X AS INTEGER, Y AS
// STRING} into spec. The current token is TYPE and the next is the brace;
// on return the current token is the closing brace.
func (p *Parser) parseStructTypeFields(spec *TypeSpec) bool {
	spec.IsStruct = true
	spec.Name = "TYPE{}"
	p.nextToken() // {
	holder := &TypeStatement{Token: spec.Token}
	for {
		p.skipPeekNewlines()
		if p.peekTokenIs(lexer.TOKEN_RBRACE) {
			break
		}
		if !p.expectPeekIdentLike() {
			return false
		}
		name := p.curToken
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
		holder.Fields = append(holder.Fields, &FieldDeclaration{
			Token: name, Name: &Identifier{Token: name, Value: name.Literal}, Type: fieldType, Tag: tag,
		})
		p.skipPeekNewlines()
		if !p.peekTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	spec.StructFields = holder.Fields
	return p.expectPeek(lexer.TOKEN_RBRACE)
}

// parseConstraint parses what a type parameter may be: one type, or several
// joined by OR (Go's `|`), each optionally marked ~ for "any type built on
// this one". The current token is the first token of the constraint.
//
//	cmp.Ordered        INTEGER OR DOUBLE        ~INTEGER OR ~STRING
func (p *Parser) parseConstraint() *TypeSpec {
	one := func() *TypeSpec {
		tilde := p.curTokenIs(lexer.TOKEN_TILDE)
		if tilde {
			p.nextToken()
		}
		spec := p.parseTypeSpec()
		if spec != nil {
			spec.Tilde = tilde
		}
		return spec
	}
	first := one()
	if first == nil || !p.peekTokenIs(lexer.TOKEN_OR) {
		return first
	}
	set := &TypeSpec{Token: first.Token, Union: []*TypeSpec{first}}
	for p.peekTokenIs(lexer.TOKEN_OR) {
		p.nextToken()
		p.nextToken()
		alt := one()
		if alt == nil {
			return nil
		}
		set.Union = append(set.Union, alt)
	}
	return set
}
