package lexer

import (
	"regexp"
	"strings"
	"unicode"
)

// Lexer tokenizes DBasic source code
type Lexer struct {
	input        string
	position     int      // current position in input (points to current char)
	readPosition int      // current reading position in input (after current char)
	ch           byte     // current char under examination
	line         int      // current line number
	column       int      // current column number
	lines        []string // source lines for error reporting

	// longNames are the names known to carry the LONG suffix (COUNT&,
	// upper-cased with the &), so that `count&=5` and `Fact&(n)` are read
	// as that name and not as a string join. See readTypeSuffix.
	longNames map[string]bool

	// noCgoEnd is set once a search for the END CGO line has run to the end
	// of the input without finding one. No later search can find one
	// either, so a file of lone CGO lines is not searched again for each.
	noCgoEnd bool
}

// longRoutine finds a FUNCTION or SUB whose name ends in the LONG suffix.
// Such a name is usually called before the line that defines it.
var longRoutine = regexp.MustCompile(`(?i)\b(?:FUNCTION|SUB)[ \t]+([A-Za-z_][A-Za-z0-9_]*)&`)

// New creates a new Lexer for the given input
func New(input string) *Lexer {
	l := &Lexer{
		input:  input,
		line:   1,
		column: 0,
		lines:  strings.Split(input, "\n"),
	}
	if strings.Contains(input, "&") {
		for _, m := range longRoutine.FindAllStringSubmatch(input, -1) {
			if l.longNames == nil {
				l.longNames = map[string]bool{}
			}
			l.longNames[strings.ToUpper(m[1])+"&"] = true
		}
	}
	l.readChar()
	return l
}

// GetSourceLine returns the source line at the given line number (1-indexed)
func (l *Lexer) GetSourceLine(lineNum int) string {
	if lineNum < 1 || lineNum > len(l.lines) {
		return ""
	}
	return l.lines[lineNum-1]
}

// maxExcerpt is the longest source line an error message shows whole.
const maxExcerpt = 240

// Excerpt returns the part of a source line that an error message shows
// under the error, and the column of the error within it. A line of
// ordinary length is shown as it is. Of a very long one only the stretch
// around the column is: a file can have thousands of errors on one line,
// and showing the whole line for each made megabytes of messages out of
// kilobytes of source.
func Excerpt(line string, column int) (string, int) {
	if len(line) <= maxExcerpt {
		return line, column
	}
	start := 0
	if column > maxExcerpt/2 {
		start = column - maxExcerpt/2
	}
	if start > len(line)-maxExcerpt {
		start = len(line) - maxExcerpt
	}
	end := start + maxExcerpt
	if end > len(line) {
		end = len(line)
	}
	// Do not cut a character in two.
	for start > 0 && start < len(line) && line[start]&0xC0 == 0x80 {
		start++
	}
	for end < len(line) && line[end]&0xC0 == 0x80 {
		end--
	}
	text := line[start:end]
	if end < len(line) {
		text += "..."
	}
	if start > 0 {
		text = "..." + text
		if column > 0 {
			column = column - start + 3
		}
	}
	return text, column
}

// GetSource returns the full source code
func (l *Lexer) GetSource() string {
	return l.input
}

// readChar reads the next character and advances the position.
//
// The line counter advances when we step OFF a newline, not when we land on
// one. That distinction matters: a newline belongs to the line it ends, so
// checking the character we are leaving keeps a token that finishes at
// end-of-line -- a bare RETURN, CONTINUE, WEND, ENDIF and so on -- reported
// on the line it was actually written on. Checking the character we arrive
// at (which is what this used to do) reported every such token one line too
// far down, which showed up in error messages, in the //line directives the
// code generator emits, and therefore in the debugger.
func (l *Lexer) readChar() {
	if l.ch == '\n' {
		l.line++
		l.column = 1 // the character about to be read is first on the new line
	} else {
		l.column++
	}

	if l.readPosition >= len(l.input) {
		l.ch = 0 // EOF
	} else {
		l.ch = l.input[l.readPosition]
	}
	l.position = l.readPosition
	l.readPosition++
}

// peekChar returns the next character without advancing the position
func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition]
}

// NextToken returns the next token from the input
func (l *Lexer) NextToken() Token {
	var tok Token

	l.skipWhitespace()

	// Where this token begins. Tokens made of several characters -- names,
	// numbers, strings -- only know their extent after they have been read,
	// by which time the cursor has moved past them. Remembering the start
	// here means such a token reports the column it STARTS at, so an error
	// caret points at the token rather than just past it.
	startLine, startCol := l.line, l.column

	tok.Line = startLine
	tok.Column = startCol

	switch l.ch {
	case '=':
		tok = l.newToken(TOKEN_ASSIGN, l.ch)
	case '+':
		if l.peekChar() == '=' {
			tok = l.twoCharToken(TOKEN_PLUS_ASSIGN)
		} else if l.peekChar() == '+' && l.statementEndsAfter(2) {
			tok = l.twoCharToken(TOKEN_INC)
		} else {
			tok = l.newToken(TOKEN_PLUS, l.ch)
		}
	case '-':
		if l.peekChar() == '=' {
			tok = l.twoCharToken(TOKEN_MINUS_ASSIGN)
		} else if l.peekChar() == '-' && l.statementEndsAfter(2) {
			// x-- is a statement only at the end of one; anywhere else two
			// minus signs are a subtraction of a negative (a--b).
			tok = l.twoCharToken(TOKEN_DEC)
		} else if l.peekChar() == '>' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: TOKEN_ARROW, Literal: string(ch) + string(l.ch), Line: l.line, Column: l.column}
		} else {
			tok = l.newToken(TOKEN_MINUS, l.ch)
		}
	case '*':
		if l.peekChar() == '=' {
			tok = l.twoCharToken(TOKEN_MUL_ASSIGN)
		} else {
			tok = l.newToken(TOKEN_ASTERISK, l.ch)
		}
	case '/':
		if l.peekChar() == '*' {
			// A block comment: everything up to the closing */, which may
			// be lines away.
			start := l.position
			l.readChar()
			l.readChar()
			for l.ch != 0 && !(l.ch == '*' && l.peekChar() == '/') {
				l.readChar()
			}
			if l.ch != 0 {
				l.readChar() // onto the closing slash
				l.readChar() // and past it
			}
			return Token{Type: TOKEN_BLOCK_COMMENT, Literal: l.input[start:l.position], Line: startLine, Column: startCol}
		}
		if l.peekChar() == '=' {
			tok = l.twoCharToken(TOKEN_DIV_ASSIGN)
		} else {
			tok = l.newToken(TOKEN_SLASH, l.ch)
		}
	case '%':
		// x %= 4 (with a space: x%= 4 assigns to the variable x%).
		if l.peekChar() == '=' {
			tok = l.twoCharToken(TOKEN_MOD_ASSIGN)
		} else {
			tok = l.newToken(TOKEN_ILLEGAL, l.ch)
		}
	case '~':
		tok = l.newToken(TOKEN_TILDE, l.ch)
	case '#':
		tok = l.newToken(TOKEN_HASH, l.ch)
	case '?':
		tok = l.newToken(TOKEN_QUESTION, l.ch)
	case '`':
		// Raw string: everything up to the closing backtick, verbatim.
		l.readChar()
		start := l.position
		for l.ch != '`' && l.ch != 0 {
			l.readChar()
		}
		tok.Type = TOKEN_RAW_STRING
		tok.Literal = l.input[start:l.position]
		tok.Line = startLine
		tok.Column = startCol
	case '\\':
		tok = l.newToken(TOKEN_BACKSLASH, l.ch)
	case '^':
		tok = l.newToken(TOKEN_CARET, l.ch)
	case '@':
		tok = l.newToken(TOKEN_AT, l.ch)
	case '&':
		// Classic radix literals: &HFF (hex), &O17 (octal), &B1010 (binary).
		if lit, ok := l.readRadixLiteral(); ok {
			tok.Type = TOKEN_INT
			tok.Literal = lit
			return tok
		}
		if l.peekChar() == '=' {
			tok = l.twoCharToken(TOKEN_AMP_ASSIGN)
		} else {
			tok = l.newToken(TOKEN_AMPERSAND, l.ch)
		}
	case '<':
		if l.peekChar() == '>' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: TOKEN_NEQ, Literal: string(ch) + string(l.ch), Line: l.line, Column: l.column}
		} else if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: TOKEN_LTE, Literal: string(ch) + string(l.ch), Line: l.line, Column: l.column}
		} else if l.peekChar() == '<' {
			tok = l.twoCharToken(TOKEN_SHL)
			if l.peekChar() == '=' {
				l.readChar()
				tok.Type, tok.Literal = TOKEN_SHL_ASSIGN, "<<="
			}
		} else if l.peekChar() == '-' {
			// Channel receive operator `<-`. As in Go, the two characters
			// are tokenized together whenever adjacent, so a comparison
			// against a negative value needs a space: `x < -5`.
			ch := l.ch
			l.readChar()
			tok = Token{Type: TOKEN_LARROW, Literal: string(ch) + string(l.ch), Line: l.line, Column: l.column}
		} else {
			tok = l.newToken(TOKEN_LT, l.ch)
		}
	case '>':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: TOKEN_GTE, Literal: string(ch) + string(l.ch), Line: l.line, Column: l.column}
		} else if l.peekChar() == '>' {
			tok = l.twoCharToken(TOKEN_SHR)
			if l.peekChar() == '=' {
				l.readChar()
				tok.Type, tok.Literal = TOKEN_SHR_ASSIGN, ">>="
			}
		} else {
			tok = l.newToken(TOKEN_GT, l.ch)
		}
	case '(':
		tok = l.newToken(TOKEN_LPAREN, l.ch)
	case ')':
		tok = l.newToken(TOKEN_RPAREN, l.ch)
	case '[':
		tok = l.newToken(TOKEN_LBRACKET, l.ch)
	case ']':
		tok = l.newToken(TOKEN_RBRACKET, l.ch)
	case '{':
		tok = l.newToken(TOKEN_LBRACE, l.ch)
	case '}':
		tok = l.newToken(TOKEN_RBRACE, l.ch)
	case ',':
		tok = l.newToken(TOKEN_COMMA, l.ch)
	case ':':
		tok = l.newToken(TOKEN_COLON, l.ch)
	case ';':
		tok = l.newToken(TOKEN_SEMICOLON, l.ch)
	case '.':
		if isDigit(l.peekChar()) {
			tok.Type = TOKEN_FLOAT
			tok.Literal = l.readNumber()
			tok.Literal += l.readNumberSuffix(tok.Literal)
			return tok
		}
		// `...` variadic spread: three dots in a row.
		if l.peekChar() == '.' && l.readPosition+1 < len(l.input) && l.input[l.readPosition+1] == '.' {
			l.readChar() // move onto the 2nd dot
			l.readChar() // move onto the 3rd dot
			tok = Token{Type: TOKEN_ELLIPSIS, Literal: "...", Line: l.line, Column: startCol}
		} else {
			tok = l.newToken(TOKEN_DOT, l.ch)
		}
	case '"':
		tok.Type = TOKEN_STRING
		tok.Literal = l.readString()
		tok.Line = startLine
		tok.Column = startCol
		return tok
	case '\'':
		// Comment - read until end of line
		tok.Type = TOKEN_COMMENT
		tok.Literal = l.readComment()
		return tok
	case '\n':
		tok = l.newToken(TOKEN_NEWLINE, l.ch)
	case 0:
		tok.Literal = ""
		tok.Type = TOKEN_EOF
	default:
		if isLetter(l.ch) {
			// Check for B"..." byte string literal
			if (l.ch == 'B' || l.ch == 'b') && l.peekChar() == '"' {
				l.readChar() // skip B
				tok.Type = TOKEN_BYTE_STRING
				tok.Literal = l.readString()
				tok.Line = startLine
				tok.Column = startCol
				return tok
			}
			identStart := l.position
			tok.Literal = l.readIdentifier()
			if text, ok := l.readCgoBlock(identStart, tok.Literal); ok {
				tok.Type, tok.Literal = TOKEN_CGO_BLOCK, text
				tok.Line, tok.Column = startLine, startCol
				return tok
			}
			tok.Literal += l.readTypeSuffix(tok.Literal)
			// REM acts as a comment-to-end-of-line: when an identifier
			// "REM" is followed by whitespace or end-of-line, swallow the
			// rest of the line and emit it as a TOKEN_COMMENT.
			if strings.EqualFold(tok.Literal, "REM") && (l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == 0) {
				for l.ch == ' ' || l.ch == '\t' {
					l.readChar()
				}
				start := l.position
				for l.ch != '\n' && l.ch != 0 {
					l.readChar()
				}
				tok.Type = TOKEN_COMMENT
				tok.Literal = strings.TrimSpace(l.input[start:l.position])
				return tok
			}
			tok.Type = LookupIdent(strings.ToUpper(tok.Literal))
			tok.Line = startLine
			tok.Column = startCol
			// x MOD= 4: the remainder, assigned back.
			if tok.Type == TOKEN_MOD && l.ch == '=' {
				l.readChar()
				tok.Type, tok.Literal = TOKEN_MOD_ASSIGN, "MOD="
			}
			return tok
		} else if isDigit(l.ch) {
			tok.Literal = l.readNumber()
			tok.Literal += l.readNumberSuffix(tok.Literal)
			if isFloatLiteral(tok.Literal) {
				tok.Type = TOKEN_FLOAT
			} else {
				tok.Type = TOKEN_INT
			}
			tok.Line = startLine
			tok.Column = startCol
			return tok
		} else {
			tok = l.newToken(TOKEN_ILLEGAL, l.ch)
		}
	}

	l.readChar()
	return tok
}

// statementEndsAfter reports whether nothing but the end of the statement
// follows the n characters starting at the cursor: the end of the line, a
// colon, a comment, or the ELSE of a one-line IF.
func (l *Lexer) statementEndsAfter(n int) bool {
	i := l.position + n
	for i < len(l.input) && (l.input[i] == ' ' || l.input[i] == '\t' || l.input[i] == '\r') {
		i++
	}
	if i >= len(l.input) {
		return true
	}
	switch l.input[i] {
	case '\n', ':', '\'':
		return true
	}
	if i+4 <= len(l.input) && strings.EqualFold(l.input[i:i+4], "ELSE") {
		return i+4 == len(l.input) || !(isLetter(l.input[i+4]) || isDigit(l.input[i+4]))
	}
	return false
}

// twoCharToken builds a token from the current character and the one after
// it, leaving the cursor on the second so the shared readChar at the end of
// NextToken steps past both.
func (l *Lexer) twoCharToken(tokenType TokenType) Token {
	ch := l.ch
	col := l.column
	l.readChar()
	return Token{Type: tokenType, Literal: string(ch) + string(l.ch), Line: l.line, Column: col}
}

// readRadixLiteral reads a classic BASIC radix literal -- &HFF, &O17 or
// &B1010 -- and returns it spelled the way Go (and strconv) understand:
// 0xFF, 0o17, 0b1010. The cursor is on the '&'. If what follows is not a
// radix literal nothing is consumed and ok is false, so '&' stays the
// string-concatenation operator.
func (l *Lexer) readRadixLiteral() (string, bool) {
	var prefix string
	var valid func(byte) bool
	switch l.peekChar() {
	case 'H', 'h':
		prefix, valid = "0x", isHexDigit
	case 'O', 'o':
		prefix, valid = "0o", func(c byte) bool { return c >= '0' && c <= '7' }
	case 'B', 'b':
		prefix, valid = "0b", func(c byte) bool { return c == '0' || c == '1' }
	default:
		return "", false
	}
	// There must be at least one digit, and the literal must not run straight
	// into more identifier characters -- `a &Hello` is concatenation with a
	// variable called Hello, not a hex number.
	i := l.readPosition + 1
	j := i
	for j < len(l.input) && valid(l.input[j]) {
		j++
	}
	if j == i || (j < len(l.input) && (isLetter(l.input[j]) || isDigit(l.input[j]))) {
		return "", false
	}
	lit := prefix + l.input[i:j]
	for l.position < j {
		l.readChar()
	}
	return lit, true
}

func isHexDigit(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// isFloatLiteral reports whether a number, as read by readNumber, is a
// floating-point one. Hex/octal/binary literals are never floats even though
// a hex number may well contain the letter 'e'.
func isFloatLiteral(lit string) bool {
	if len(lit) > 1 && lit[0] == '0' {
		switch lit[1] {
		case 'x', 'X':
			return strings.ContainsAny(lit, "pP") // a hex float: 0x1p4
		case 'b', 'B', 'o', 'O':
			return false
		}
	}
	// 1D+2 is the classic way to write a DOUBLE with an exponent, and a
	// trailing ! or # makes any number a SINGLE or a DOUBLE: 7!, 3#.
	return strings.ContainsAny(lit, ".eEdD!#")
}

// NumberText returns a number token's text without its classic type suffix
// (10%, 100&, 2.5!, 3#) and with a D exponent respelled E, which is the
// form strconv reads.
func NumberText(lit string) string {
	if n := len(lit); n > 1 {
		switch lit[n-1] {
		case '%', '&', '!', '#':
			lit = lit[:n-1]
		}
	}
	if len(lit) > 1 && lit[0] == '0' {
		switch lit[1] {
		case 'x', 'X', 'b', 'B', 'o', 'O':
			return lit
		}
	}
	if strings.ContainsAny(lit, "dD") {
		lit = strings.NewReplacer("d", "e", "D", "e").Replace(lit)
	}
	return lit
}

// readNumberSuffix consumes a classic type suffix written straight after a
// decimal number -- 10% (INTEGER), 100& (LONG), 2.5! (SINGLE), 3# (DOUBLE)
// -- and returns it (or ""). The number's value is unchanged; ! and # make
// it a fraction.
func (l *Lexer) readNumberSuffix(lit string) string {
	if len(lit) > 1 && lit[0] == '0' {
		switch lit[1] {
		case 'x', 'X', 'b', 'B', 'o', 'O':
			return ""
		}
	}
	switch l.ch {
	case '!', '#':
		ch := l.ch
		l.readChar()
		return string(ch)
	case '%':
		if l.peekChar() == '=' {
			return ""
		}
		l.readChar()
		return "%"
	case '&':
		if l.peekChar() != '=' && l.ampEndsOperand() {
			l.readChar()
			return "&"
		}
	}
	return ""
}

// ampEndsOperand decides what an & written straight after a name or a
// number is: the LONG type suffix (count&, 100&) or the operator that joins
// strings (a&b, n&"x"). The cursor is on the &. It is the suffix when what
// comes next could not be the right-hand side of a join: the end of the
// statement, a closing bracket, a separator, an operator, or one of the
// words that follow a value (TO, STEP, THEN ...).
func (l *Lexer) ampEndsOperand() bool {
	i := l.readPosition
	if i < len(l.input) {
		c := l.input[i]
		if isLetter(c) || isDigit(c) || c == '"' || c == '(' || c == '.' || c == '&' || c == '_' {
			return false
		}
	}
	for i < len(l.input) && (l.input[i] == ' ' || l.input[i] == '\t' || l.input[i] == '\r') {
		i++
	}
	if i >= len(l.input) {
		return true
	}
	c := l.input[i]
	switch c {
	case '\n', ')', ',', ';', ':', '\'', '+', '*', '/', '\\', '^', '=', '<', '>', ']', '}':
		return true
	}
	if isLetter(c) {
		j := i
		for j < len(l.input) && (isLetter(l.input[j]) || isDigit(l.input[j])) {
			j++
		}
		switch strings.ToUpper(l.input[i:j]) {
		case "TO", "STEP", "THEN", "AND", "OR", "XOR", "MOD", "ELSE", "GOTO", "GOSUB", "EQV", "IMP", "AS":
			return true
		}
	}
	return false
}

// readTypeSuffix consumes a classic BASIC type-suffix character directly
// after a name -- name$ (string), count% (integer), total# (double),
// ratio! (single) -- and returns it (or ""). The suffix is part of the name.
//
// '#' needs care because it also introduces a file number: `PRINT #1` has a
// space, but `PRINT#1` does not, so a keyword never takes a '#' suffix.
func (l *Lexer) readTypeSuffix(name string) string {
	switch l.ch {
	case '$', '%', '!':
		ch := l.ch
		l.readChar()
		return string(ch)
	case '#':
		if _, isKeyword := Keywords[strings.ToUpper(name)]; isKeyword {
			return ""
		}
		l.readChar()
		return "#"
	case '&':
		// count& is a LONG. The & is also the operator that joins strings,
		// so it is the suffix only where it could not be that -- or where
		// the name has already been seen as a LONG.
		if _, isKeyword := Keywords[strings.ToUpper(name)]; isKeyword {
			return ""
		}
		key := strings.ToUpper(name) + "&"
		if l.longNames[key] {
			// A known LONG followed by text to join (n&"x", n&(a)) is still
			// a join of something called n; everything else is the variable.
			if c := l.peekChar(); c == '"' || c == '&' {
				return ""
			}
			l.readChar()
			return "&"
		}
		if l.peekChar() == '=' || !l.ampEndsOperand() {
			return ""
		}
		if l.longNames == nil {
			l.longNames = map[string]bool{}
		}
		l.longNames[key] = true
		l.readChar()
		return "&"
	}
	return ""
}

// newToken creates a new token with the given type and character
func (l *Lexer) newToken(tokenType TokenType, ch byte) Token {
	return Token{
		Type:    tokenType,
		Literal: string(ch),
		Line:    l.line,
		Column:  l.column,
	}
}

// skipWhitespace skips whitespace characters (but not newlines)
func (l *Lexer) skipWhitespace() {
	for {
		// Skip regular whitespace
		for l.ch == ' ' || l.ch == '\t' || l.ch == '\r' {
			l.readChar()
		}

		// Check for line continuation: _ followed by optional whitespace and newline
		if l.ch == '_' {
			pos := l.position
			l.readChar() // skip _

			// Skip any spaces/tabs after _
			for l.ch == ' ' || l.ch == '\t' {
				l.readChar()
			}

			// If we hit a newline or comment, it's a line continuation
			if l.ch == '\n' || l.ch == '\'' {
				if l.ch == '\'' {
					// Skip the comment
					for l.ch != '\n' && l.ch != 0 {
						l.readChar()
					}
				}
				if l.ch == '\n' {
					l.readChar() // skip newline
				}
				continue // continue skipping whitespace on next line
			} else {
				// Not a line continuation, back up
				l.position = pos
				l.readPosition = pos + 1
				l.ch = l.input[pos]
				return
			}
		}

		return
	}
}

// readIdentifier reads an identifier
func (l *Lexer) readIdentifier() string {
	position := l.position
	for isLetter(l.ch) || isDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}
	return l.input[position:l.position]
}

// readNumber reads a number (integer or float)
func (l *Lexer) readNumber() string {
	position := l.position
	hasDecimal := false

	// Go-style radix prefixes: 0x1F, 0b1010, 0o17.
	if l.ch == '0' {
		var valid func(byte) bool
		switch l.peekChar() {
		case 'x', 'X':
			valid = isHexDigit
		case 'b', 'B':
			valid = func(c byte) bool { return c == '0' || c == '1' }
		case 'o', 'O':
			valid = func(c byte) bool { return c >= '0' && c <= '7' }
		}
		if valid != nil && l.readPosition+1 < len(l.input) && valid(l.input[l.readPosition+1]) {
			isHex := l.peekChar() == 'x' || l.peekChar() == 'X'
			l.readChar() // 0
			l.readChar() // x / b / o
			l.readDigits(valid)
			if isHex {
				l.readHexFloatTail()
			}
			return l.input[position:l.position]
		}
	}

	// Handle leading decimal point
	if l.ch == '.' {
		hasDecimal = true
		l.readChar()
	}

	l.readDigits(isDigit)

	// Check for decimal point
	if l.ch == '.' && !hasDecimal {
		l.readChar()
		l.readDigits(isDigit)
	}

	// Check for exponent
	// An exponent only counts when digits actually follow, so a name that
	// starts with e right after a number is left alone.
	// (1D+2 is the same number written the classic way: D for a DOUBLE.)
	if l.ch == 'e' || l.ch == 'E' || l.ch == 'd' || l.ch == 'D' {
		next := l.peekChar()
		signed := (next == '+' || next == '-') && l.readPosition+1 < len(l.input) && isDigit(l.input[l.readPosition+1])
		if isDigit(next) || signed {
			l.readChar()
			if l.ch == '+' || l.ch == '-' {
				l.readChar()
			}
			l.readDigits(isDigit)
		}
	}

	return l.input[position:l.position]
}

// readDigits reads a run of digits. An underscore between two digits is
// part of the number, as in Go: 1_000_000, 0xFF_FF. (An underscore that is
// not followed by a digit is left alone -- it may be a line continuation.)
func (l *Lexer) readDigits(valid func(byte) bool) {
	for valid(l.ch) || (l.ch == '_' && valid(l.peekChar()) && l.position > 0 && valid(l.input[l.position-1])) {
		l.readChar()
	}
}

// readHexFloatTail reads the rest of a hexadecimal floating-point number
// after its whole part: an optional fraction and the exponent that such a
// number must have (0x1p4, 0x1.8p-3). If there is no exponent nothing is
// read and the number is a plain hexadecimal integer.
func (l *Lexer) readHexFloatTail() {
	i := l.position
	if i < len(l.input) && l.input[i] == '.' {
		i++
		for i < len(l.input) && (isHexDigit(l.input[i]) || l.input[i] == '_') {
			i++
		}
	}
	if i >= len(l.input) || (l.input[i] != 'p' && l.input[i] != 'P') {
		return
	}
	i++
	if i < len(l.input) && (l.input[i] == '+' || l.input[i] == '-') {
		i++
	}
	if i >= len(l.input) || !isDigit(l.input[i]) {
		return
	}
	for i < len(l.input) && isDigit(l.input[i]) {
		i++
	}
	for l.position < i {
		l.readChar()
	}
}

// readString reads a string literal
func (l *Lexer) readString() string {
	var sb strings.Builder
	l.readChar() // skip opening quote

	for l.ch != 0 {
		if l.ch == '"' {
			// Classic BASIC writes a quote inside a string by doubling it.
			// A lone quote ends the string.
			if l.peekChar() == '"' {
				sb.WriteByte('"')
				l.readChar()
				l.readChar()
				continue
			}
			break
		}
		if l.ch == '\\' {
			l.readChar()
			switch l.ch {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case '"':
				sb.WriteByte('"')
			case '\\':
				sb.WriteByte('\\')
			default:
				sb.WriteByte('\\')
				sb.WriteByte(l.ch)
			}
		} else {
			sb.WriteByte(l.ch)
		}
		l.readChar()
	}

	l.readChar() // skip closing quote
	return sb.String()
}

// readComment reads a comment until end of line
func (l *Lexer) readComment() string {
	position := l.position + 1 // skip the '
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
	// Keep the comment's own indentation. Only the single space that
	// conventionally follows the apostrophe is dropped, so an example or a
	// table laid out inside a comment survives being formatted:
	//     '     IF x THEN
	//     '         y = 1
	text := strings.TrimRight(l.input[position:l.position], " \t\r")
	return strings.TrimPrefix(text, " ")
}

// isLetter checks if a character is a letter
func isLetter(ch byte) bool {
	return unicode.IsLetter(rune(ch)) || ch == '_'
}

// isDigit checks if a character is a digit
func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}

// Tokenize returns all tokens from the input
func (l *Lexer) Tokenize() []Token {
	var tokens []Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == TOKEN_EOF {
			break
		}
	}
	return tokens
}

// readCgoBlock recognises the block that holds C source for cgo:
//
//	CGO
//	#include <math.h>
//	static int twice(int n) { return 2 * n; }
//	END CGO
//
// What stands between the two lines is C, not BASIC: an apostrophe there is
// a character constant, not a comment. So it is taken whole, as written,
// and handed on as one token. CGO is not a reserved word: the block is
// recognised only when the word stands alone on its line and a line reading
// END CGO follows somewhere below. The identifier has just been read; start
// is where it began. On success the lexer is left at the end of the END CGO
// line.
func (l *Lexer) readCgoBlock(start int, word string) (string, bool) {
	if l.noCgoEnd || !strings.EqualFold(word, "CGO") {
		return "", false
	}
	blank := func(s string) bool { return strings.Trim(s, " \t\r") == "" }
	lineStart := strings.LastIndexByte(l.input[:start], '\n') + 1
	if !blank(l.input[lineStart:start]) {
		return "", false
	}
	rest := l.input[l.position:]
	nl := strings.IndexByte(rest, '\n')
	if nl < 0 || !blank(rest[:nl]) {
		return "", false
	}
	body := rest[nl+1:]
	var text []string
	consumed := nl + 1
	for {
		end := strings.IndexByte(body, '\n')
		line := body
		if end >= 0 {
			line = body[:end]
		}
		if strings.EqualFold(strings.Join(strings.Fields(line), " "), "END CGO") {
			consumed += len(line)
			break
		}
		if end < 0 {
			l.noCgoEnd = true
			return "", false // no END CGO: the word is an ordinary name
		}
		text = append(text, strings.TrimRight(line, "\r"))
		consumed += end + 1
		body = body[end+1:]
	}
	// Move to the end of the END CGO line, keeping count of the lines.
	stop := l.position + consumed
	l.line += strings.Count(l.input[l.position:stop], "\n")
	l.column = stop - strings.LastIndexByte(l.input[:stop], '\n')
	l.position, l.readPosition = stop, stop+1
	if stop >= len(l.input) {
		l.ch = 0
	} else {
		l.ch = l.input[stop]
	}
	return strings.Join(text, "\n"), true
}
