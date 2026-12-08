// Package formatter provides a comment-preserving source formatter for DBasic.
// It re-emits the token stream with consistent indentation and spacing while
// keeping comments and blank-line groupings intact.
package formatter

import (
	"strings"

	"github.com/zditech/dbasic/pkg/lexer"
)

const indentUnit = "    "

// Format takes DBasic source and returns the formatted source.
func Format(src string) (string, error) {
	l := lexer.New(src)
	return formatTokens(l.Tokenize()), nil
}

// blockKind tracks open scopes for indentation. We push on opener lines and
// pop on closer lines. The single-byte tag identifies the kind so closers
// only pop matching scopes.
const (
	bkSub    byte = 's'
	bkType   byte = 't'
	bkIf     byte = 'i'
	bkFor    byte = 'f'
	bkWhile  byte = 'w'
	bkDo     byte = 'd'
	bkSelect byte = 'S'
	bkCase   byte = 'c'
	bkDecl   byte = 'D' // INTERFACE ... END INTERFACE, ENUM ... END ENUM
)

func formatTokens(tokens []lexer.Token) string {
	var out strings.Builder
	var stack []byte
	pos := 0
	pendingBlank := false
	haveOutput := false
	// How many { of a literal are still open from earlier lines. The lines
	// inside a literal that runs over several are indented one step each.
	braceDepth := 0

	popKind := func(b byte) {
		if len(stack) > 0 && stack[len(stack)-1] == b {
			stack = stack[:len(stack)-1]
		}
	}

	for pos < len(tokens) && tokens[pos].Type != lexer.TOKEN_EOF {
		// Blank lines (collapse runs of NEWLINE into at most one blank).
		if tokens[pos].Type == lexer.TOKEN_NEWLINE {
			if haveOutput {
				pendingBlank = true
			}
			pos++
			continue
		}

		// Collect a logical line (until NEWLINE or EOF).
		var line []lexer.Token
		for pos < len(tokens) {
			t := tokens[pos]
			if t.Type == lexer.TOKEN_NEWLINE {
				pos++
				break
			}
			if t.Type == lexer.TOKEN_EOF {
				break
			}
			line = append(line, t)
			pos++
		}
		if len(line) == 0 {
			continue
		}

		// CGO ... END CGO holds C, not BASIC: it is written back exactly as
		// it stands.
		if len(line) == 1 && line[0].Type == lexer.TOKEN_CGO_BLOCK {
			if pendingBlank && haveOutput {
				out.WriteString("\n")
				pendingBlank = false
			}
			out.WriteString("CGO\n")
			if line[0].Literal != "" {
				out.WriteString(line[0].Literal + "\n")
			}
			out.WriteString("END CGO\n")
			haveOutput = true
			continue
		}

		// Find first significant (non-comment) token.
		leadIdx := -1
		for i, t := range line {
			if !isComment(t.Type) {
				leadIdx = i
				break
			}
		}

		if leadIdx == -1 {
			// Pure comment line: render at current indent.
			if pendingBlank && haveOutput {
				out.WriteString("\n")
				pendingBlank = false
			}
			writeIndent(&out, len(stack)+braceDepth)
			out.WriteString(renderTokens(line))
			out.WriteString("\n")
			haveOutput = true
			continue
		}

		lead := line[leadIdx]

		// Adjust indent for closer / mid-block lines BEFORE rendering.
		switch lead.Type {
		case lexer.TOKEN_END:
			second := secondSig(line, leadIdx)
			switch second {
			case lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION:
				popKind(bkSub)
			case lexer.TOKEN_TYPE:
				popKind(bkType)
			case lexer.TOKEN_IF:
				popKind(bkIf)
			case lexer.TOKEN_SELECT:
				if len(stack) > 0 && stack[len(stack)-1] == bkCase {
					stack = stack[:len(stack)-1]
				}
				popKind(bkSelect)
			default:
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
		case lexer.TOKEN_ENDIF:
			popKind(bkIf)
		case lexer.TOKEN_NEXT:
			// NEXT j, i closes a loop for each name.
			popKind(bkFor)
			for _, t := range sigTokens(line) {
				if t.Type == lexer.TOKEN_COMMA {
					popKind(bkFor)
				}
			}
		case lexer.TOKEN_WEND:
			popKind(bkWhile)
		case lexer.TOKEN_LOOP:
			popKind(bkDo)
		case lexer.TOKEN_CASE:
			if len(stack) > 0 && stack[len(stack)-1] == bkCase {
				stack = stack[:len(stack)-1]
			}
		}

		renderIndent := len(stack)
		switch lead.Type {
		case lexer.TOKEN_ELSE, lexer.TOKEN_ELSEIF:
			if renderIndent > 0 {
				renderIndent--
			}
		}

		// GOTO target labels — `Foo:` on its own line — emit at column 0.
		// Go requires labels at any indent level to be syntactically valid,
		// but BASIC convention (and the rest of the toolchain) places them
		// flush-left so they read like landing pads outside the indented
		// body, not statements within it.
		if isLabelLine(line, leadIdx) {
			renderIndent = 0
		} else if braceDepth > 0 {
			renderIndent += braceDepth
			if lead.Type == lexer.TOKEN_RBRACE {
				renderIndent-- // the closing brace lines up with the opening line
			}
		}
		for _, t := range line {
			switch t.Type {
			case lexer.TOKEN_LBRACE:
				braceDepth++
			case lexer.TOKEN_RBRACE:
				if braceDepth > 0 {
					braceDepth--
				}
			}
		}

		if pendingBlank && haveOutput {
			out.WriteString("\n")
			pendingBlank = false
		}
		writeIndent(&out, renderIndent)
		rendered := renderTokens(line)
		if lead.Type == lexer.TOKEN_IDENT && isDefType(lead.Literal) {
			// DEFINT A-Z: a range of letters, not a subtraction.
			rendered = strings.ReplaceAll(rendered, " - ", "-")
		}
		out.WriteString(rendered)
		out.WriteString("\n")
		haveOutput = true

		// Apply post-line opener pushes.
		inDecl := len(stack) > 0 && stack[len(stack)-1] == bkDecl
		switch lead.Type {
		case lexer.TOKEN_IDENT:
			// INTERFACE Name / ENUM Name open a block. Neither word is
			// reserved, so check that a name follows.
			word := strings.ToUpper(lead.Literal)
			if (word == "INTERFACE" || word == "ENUM") && len(sigTokens(line)) == 2 &&
				leadIdx+1 < len(line) && isNameToken(line[leadIdx+1].Type) {
				stack = append(stack, bkDecl)
			}
			// DEF FNname(x) with no `=` on the line opens the long form,
			// which runs to END DEF.
			if sig := sigTokens(line); word == "DEF" && len(sig) > 1 && len(sig[1].Literal) > 2 &&
				strings.EqualFold(sig[1].Literal[:2], "FN") {
				long := true
				for _, t := range sig {
					if t.Type == lexer.TOKEN_ASSIGN {
						long = false
					}
				}
				if long {
					stack = append(stack, bkSub)
				}
			}
		case lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION:
			// Inside an INTERFACE these lines are signatures, not bodies.
			if !inDecl {
				stack = append(stack, bkSub)
			}
		case lexer.TOKEN_TYPE:
			// Only treat as opener if followed by a name (TYPE Foo) -- and
			// not the one-line form, TYPE Celsius AS DOUBLE, which has no
			// END TYPE.
			sig := sigTokens(line)
			oneLine := len(sig) > 2 && (sig[2].Type == lexer.TOKEN_AS || sig[2].Type == lexer.TOKEN_ASSIGN)
			if leadIdx+1 < len(line) && isNameToken(line[leadIdx+1].Type) && !oneLine {
				stack = append(stack, bkType)
			}
		case lexer.TOKEN_IF:
			if endsWithThen(line) {
				stack = append(stack, bkIf)
			}
		case lexer.TOKEN_FOR:
			stack = append(stack, bkFor)
		case lexer.TOKEN_WHILE:
			stack = append(stack, bkWhile)
		case lexer.TOKEN_DO:
			stack = append(stack, bkDo)
		case lexer.TOKEN_SELECT:
			stack = append(stack, bkSelect)
		case lexer.TOKEN_CASE:
			stack = append(stack, bkCase)
		}

		// A lambda opened part-way along the line -- `sort.Slice(xs,
		// FUNCTION(i AS INTEGER, j AS INTEGER) AS BOOLEAN` -- has a body
		// that runs to its own END FUNCTION, and is indented like one.
		for n := lambdaOpeners(line, leadIdx); n > 0; n-- {
			stack = append(stack, bkSub)
		}
	}

	return out.String()
}

// isDefType reports whether a word is DEFINT or one of its relatives.
func isDefType(word string) bool {
	switch strings.ToUpper(word) {
	case "DEFINT", "DEFLNG", "DEFSNG", "DEFDBL", "DEFSTR":
		return true
	}
	return false
}

// sigTokens returns a line's tokens without its comments.
func sigTokens(line []lexer.Token) []lexer.Token {
	var sig []lexer.Token
	for _, t := range line {
		if !isComment(t.Type) {
			sig = append(sig, t)
		}
	}
	return sig
}

// isComment reports whether a token is a comment of either kind: ' to the
// end of the line, or /* ... */.
func isComment(t lexer.TokenType) bool {
	return t == lexer.TOKEN_COMMENT || t == lexer.TOKEN_BLOCK_COMMENT
}

func isNameToken(t lexer.TokenType) bool {
	return t == lexer.TOKEN_IDENT || lexer.SoftKeywords[t]
}

// lambdaOpeners counts the anonymous FUNCTION( / SUB( literals a line opens
// and does not close. A FUNCTION( after AS is a function *type*, not a
// literal, and the line's own first token is handled by the caller.
func lambdaOpeners(line []lexer.Token, leadIdx int) int {
	sig := sigTokens(line)
	// TYPE Handler = FUNCTION(STRING) AS ERROR names a function type; there
	// is no body to come.
	if len(sig) > 2 && sig[0].Type == lexer.TOKEN_TYPE && sig[2].Type == lexer.TOKEN_ASSIGN {
		return 0
	}
	open := 0
	for i := 0; i < len(sig); i++ {
		t := sig[i]
		if t.Type != lexer.TOKEN_FUNCTION && t.Type != lexer.TOKEN_SUB {
			continue
		}
		if i == 0 {
			continue
		}
		prev := sig[i-1].Type
		switch {
		case prev == lexer.TOKEN_END:
			if open > 0 {
				open--
			}
		case prev == lexer.TOKEN_AS || prev == lexer.TOKEN_OF || prev == lexer.TOKEN_TO ||
			prev == lexer.TOKEN_DECLARE || prev == lexer.TOKEN_EXIT || prev == lexer.TOKEN_RBRACKET:
			// A function type. Whatever is inside its brackets is types too
			// -- FUNCTION(FUNCTION(INTEGER) AS BOOLEAN) -- so step over them.
			if i+1 < len(sig) && sig[i+1].Type == lexer.TOKEN_LPAREN {
				depth := 0
				for j := i + 1; j < len(sig); j++ {
					if sig[j].Type == lexer.TOKEN_LPAREN {
						depth++
					} else if sig[j].Type == lexer.TOKEN_RPAREN {
						depth--
						if depth == 0 {
							i = j
							break
						}
					}
				}
			}
		case i+1 < len(sig) && sig[i+1].Type == lexer.TOKEN_LPAREN:
			open++
		}
	}
	return open
}

func secondSig(line []lexer.Token, after int) lexer.TokenType {
	for j := after + 1; j < len(line); j++ {
		if !isComment(line[j].Type) {
			return line[j].Type
		}
	}
	return 0
}

// isLabelLine reports whether the line is a bare `IDENT:` label
// statement (optionally followed by trailing comments). The leading
// non-comment token at leadIdx must be IDENT, and the only other
// significant token must be COLON.
func isLabelLine(line []lexer.Token, leadIdx int) bool {
	if leadIdx < 0 || leadIdx >= len(line) {
		return false
	}
	if line[leadIdx].Type != lexer.TOKEN_IDENT {
		return false
	}
	sigCount := 0
	sawColon := false
	for i := leadIdx; i < len(line); i++ {
		if isComment(line[i].Type) {
			continue
		}
		sigCount++
		switch sigCount {
		case 1:
			// must be the IDENT at leadIdx
			if line[i].Type != lexer.TOKEN_IDENT {
				return false
			}
		case 2:
			if line[i].Type != lexer.TOKEN_COLON {
				return false
			}
			sawColon = true
		default:
			return false
		}
	}
	return sawColon
}

func endsWithThen(line []lexer.Token) bool {
	for i := len(line) - 1; i >= 0; i-- {
		if isComment(line[i].Type) {
			continue
		}
		return line[i].Type == lexer.TOKEN_THEN
	}
	return false
}

// maxIndent is the deepest a line is indented. Each unclosed block indents
// the lines after it one step more, so the output for n blocks that are
// opened and never closed grows as n squared: a file of 100 KB of nothing
// but `IF a THEN` lines came out as 200 MB. No real program is nested
// anywhere near this deeply (the compiler refuses one that is); lines
// further in than this simply stay at this depth.
const maxIndent = 100

func writeIndent(sb *strings.Builder, n int) {
	if n > maxIndent {
		n = maxIndent
	}
	for i := 0; i < n; i++ {
		sb.WriteString(indentUnit)
	}
}

func renderTokens(line []lexer.Token) string {
	var sb strings.Builder
	var prev, prev2 lexer.Token
	havePrev := false
	havePrev2 := false
	prevAfterDot := false // true if `prev` is the token immediately following a `.`
	prevIsName := false   // true if `prev` is a reserved word standing in as a name
	// Square brackets do two jobs: xs[i] indexes, and []T / [4]T is a type.
	// A type bracket hugs the type that follows it ([]INTEGER, [][]STRING).
	var typeBrackets []bool // one entry per open [
	prevClosedType := false // true if `prev` is the ] of a type bracket
	// A line that declares a SUB or FUNCTION (or a method signature inside
	// an INTERFACE) names it right before its parameter list.
	declLine := false
	for _, t := range line {
		if !isComment(t.Type) {
			declLine = t.Type == lexer.TOKEN_SUB || t.Type == lexer.TOKEN_FUNCTION
			break
		}
	}
	// Round brackets that hold the type arguments of a generic type --
	// Pair OF (STRING, INTEGER) -- so the brace of a literal can hug them.
	var typeArgParens []bool // one entry per open (
	prevClosedTypeArgs := false
	afterBlockComment := false
	for idx, t := range line {
		if t.Type == lexer.TOKEN_BLOCK_COMMENT {
			// Written back exactly as it was, set off by a space.
			if sb.Len() > 0 {
				sb.WriteString(" ")
			}
			sb.WriteString(t.Literal)
			afterBlockComment = true
			continue
		}
		if t.Type == lexer.TOKEN_COMMENT {
			if havePrev {
				sb.WriteString("  '")
			} else {
				sb.WriteString("'")
			}
			// An empty comment (a spacer line in a comment block) is just
			// the apostrophe, with no space trailing after it.
			// A metacommand keeps its shape: '$INCLUDE: 'file'
			if strings.HasPrefix(t.Literal, "$") {
				sb.WriteString(t.Literal)
			} else if t.Literal != "" {
				sb.WriteString(" " + t.Literal)
			}
			continue
		}
		var next lexer.Token
		for _, n := range line[idx+1:] {
			if !isComment(n.Type) {
				next = n
				break
			}
		}
		sep := separator(prev, t, havePrev, prevAfterDot || prevIsName)
		if prevClosedType {
			sep = "" // []INTEGER, [4]BYTE, [][]STRING
		}
		// A literal's brace hugs its type: Point{X: 1}, []INTEGER{1, 2},
		// Pair OF (STRING, INTEGER){...}, TYPE{X AS INTEGER}{1}.
		if t.Type == lexer.TOKEN_LBRACE && havePrev && (prev.Type == lexer.TOKEN_IDENT || isTypeWord(prev.Type) || prevIsName ||
			prev.Type == lexer.TOKEN_TYPE || prev.Type == lexer.TOKEN_RBRACE || prevClosedTypeArgs) {
			sep = ""
		}
		// IMPORT . "strings"
		if (t.Type == lexer.TOKEN_DOT && prev.Type == lexer.TOKEN_IMPORT) ||
			(prev.Type == lexer.TOKEN_DOT && havePrev2 && prev2.Type == lexer.TOKEN_IMPORT) {
			sep = " "
		}
		closedTypeArgs := false
		switch t.Type {
		case lexer.TOKEN_LPAREN:
			typeArgParens = append(typeArgParens, havePrev && prev.Type == lexer.TOKEN_OF)
		case lexer.TOKEN_RPAREN:
			if n := len(typeArgParens); n > 0 {
				closedTypeArgs = typeArgParens[n-1]
				typeArgParens = typeArgParens[:n-1]
			}
		}
		closedType := false
		switch t.Type {
		case lexer.TOKEN_LBRACKET:
			// After a name, a ) or an index's ], this bracket indexes;
			// anywhere else it starts a type.
			indexes := havePrev && !prevClosedType && (prev.Type == lexer.TOKEN_IDENT || prev.Type == lexer.TOKEN_RPAREN ||
				prev.Type == lexer.TOKEN_RBRACKET || prev.Type == lexer.TOKEN_STRING || prevAfterDot || prevIsName)
			// [] with nothing in it is never an index: FOR EACH v IN []T{...}
			if indexes && next.Type == lexer.TOKEN_RBRACKET {
				indexes = false
				if prev.Type == lexer.TOKEN_IDENT && !prevAfterDot {
					sep = " "
				}
			}
			typeBrackets = append(typeBrackets, !indexes)
		case lexer.TOKEN_RBRACKET:
			if n := len(typeBrackets); n > 0 {
				closedType = typeBrackets[n-1]
				typeBrackets = typeBrackets[:n-1]
			}
		}
		// `FUNCTION(` hugs its bracket when it is a function type or an
		// anonymous function. Only the receiver of a method declaration --
		// SUB (r AS Rect) Name() -- stands apart, and that SUB starts a line.
		if t.Type == lexer.TOKEN_LPAREN && (prev.Type == lexer.TOKEN_FUNCTION || prev.Type == lexer.TOKEN_SUB) && havePrev2 {
			sep = ""
		}
		// Suppress the space after a unary minus: when the previous emitted
		// token is MINUS and what came before MINUS is an operator-like
		// context (`=`, `(`, `,`, return, etc.), the MINUS is unary and
		// should glue to the operand.
		if (prev.Type == lexer.TOKEN_MINUS || prev.Type == lexer.TOKEN_PLUS) && havePrev2 && isUnaryContext(prev2.Type) {
			sep = ""
			// ...but two signs in a row stay apart: - -x, not --x.
			if t.Type == lexer.TOKEN_MINUS || t.Type == lexer.TOKEN_PLUS {
				sep = " "
			}
		}
		// A sign that starts the line's expression after a block comment or
		// at the very start has nothing before it to be unary against.
		if afterBlockComment && sb.Len() > 0 {
			sep = " "
			afterBlockComment = false
		}
		sb.WriteString(sep)
		// Tokens that follow a `.` are member names — never keywords —
		// even when the lexer reports them as TOKEN_ERROR/TOKEN_STRING_TYPE/
		// TOKEN_BYTES/TOKEN_TYPE. Render the literal as-written instead of
		// uppercasing it, so `e.Error()` stays `e.Error()` (not `e.ERROR`).
		afterDot := havePrev && prev.Type == lexer.TOKEN_DOT
		asName := usedAsName(prev, t, next, havePrev) ||
			(declLine && lexer.IsKeywordToken(t.Type) && prev.Type == lexer.TOKEN_RPAREN && next.Type == lexer.TOKEN_LPAREN)
		// A method may be named after any reserved word -- FUNCTION Next()
		// in an INTERFACE, SUB (r AS Rows) Print(s AS STRING) -- and keeps
		// the spelling it was given, which is the one Go will see.
		if lexer.IsKeywordToken(t.Type) && (prev.Type == lexer.TOKEN_FUNCTION || prev.Type == lexer.TOKEN_SUB) &&
			havePrev && next.Type == lexer.TOKEN_LPAREN {
			asName = true
		}
		// So does a reserved word called like a function in the middle of
		// an expression: with IMPORT . "path", Base(p) is Go's path.Base.
		if lexer.SoftKeywords[t.Type] && !isTypeWord(t.Type) && next.Type == lexer.TOKEN_LPAREN && havePrev &&
			isUnaryContext(prev.Type) && prev.Type != lexer.TOKEN_THEN && prev.Type != lexer.TOKEN_ELSE &&
			prev.Type != lexer.TOKEN_COLON {
			asName = true
		}
		// TYPE{X AS INTEGER} and EMBED POINTER TO T use the words as
		// keywords, whatever stands before them.
		if (t.Type == lexer.TOKEN_TYPE && next.Type == lexer.TOKEN_LBRACE) ||
			(t.Type == lexer.TOKEN_POINTER && next.Type == lexer.TOKEN_TO) {
			asName = false
		}
		sb.WriteString(literal(t, afterDot || asName))
		prevIsName = asName
		prevClosedType = closedType
		prevClosedTypeArgs = closedTypeArgs
		prev2 = prev
		prev = t
		havePrev2 = havePrev
		havePrev = true
		prevAfterDot = afterDot
	}
	return sb.String()
}

// isTypeWord reports whether a token is one of DBasic's own type keywords.
func isTypeWord(t lexer.TokenType) bool {
	switch t {
	case lexer.TOKEN_INTEGER, lexer.TOKEN_LONG, lexer.TOKEN_SINGLE, lexer.TOKEN_DOUBLE,
		lexer.TOKEN_STRING_TYPE, lexer.TOKEN_BOOLEAN, lexer.TOKEN_JSON, lexer.TOKEN_BYTES,
		lexer.TOKEN_BSTRING, lexer.TOKEN_ANY, lexer.TOKEN_ERROR_TYPE:
		return true
	}
	return false
}

// usedAsName reports whether a reserved word is standing in as an ordinary
// name at this spot, in which case it keeps the spelling it was given
// instead of being upper-cased: the package in `json.Marshal`, the type in
// `DIM b AS Base`, the variable in `DIM step AS INTEGER`.
func usedAsName(prev, t, next lexer.Token, havePrev bool) bool {
	if !lexer.SoftKeywords[t.Type] {
		return false
	}
	// Something is being taken from it, or it is being assigned to.
	if next.Type == lexer.TOKEN_DOT {
		return true
	}
	if !havePrev {
		// `step = 2`, or a field of a TYPE: `bytes AS INTEGER`.
		return next.Type == lexer.TOKEN_ASSIGN || next.Type == lexer.TOKEN_AS
	}
	switch prev.Type {
	case lexer.TOKEN_DIM, lexer.TOKEN_CONST, lexer.TOKEN_LET, lexer.TOKEN_TYPE,
		lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION, lexer.TOKEN_EMBED, lexer.TOKEN_IMPLEMENTS:
		// The name being declared.
		return true
	case lexer.TOKEN_AS, lexer.TOKEN_OF, lexer.TOKEN_TO:
		// A type position: DBasic's own type words are keywords there,
		// anything else is the name of a type.
		switch t.Type {
		case lexer.TOKEN_INTEGER, lexer.TOKEN_LONG, lexer.TOKEN_SINGLE, lexer.TOKEN_DOUBLE,
			lexer.TOKEN_STRING_TYPE, lexer.TOKEN_BOOLEAN, lexer.TOKEN_JSON, lexer.TOKEN_BYTES,
			lexer.TOKEN_BSTRING, lexer.TOKEN_POINTER, lexer.TOKEN_CHAN, lexer.TOKEN_MAP,
			lexer.TOKEN_ANY, lexer.TOKEN_ERROR_TYPE, lexer.TOKEN_RECEIVE, lexer.TOKEN_SEND:
			return false
		}
		return true
	}
	return false
}

func isUnaryContext(t lexer.TokenType) bool {
	switch t {
	case lexer.TOKEN_PLUS_ASSIGN, lexer.TOKEN_MINUS_ASSIGN, lexer.TOKEN_MUL_ASSIGN,
		lexer.TOKEN_DIV_ASSIGN, lexer.TOKEN_AMP_ASSIGN, lexer.TOKEN_SHL, lexer.TOKEN_SHR,
		lexer.TOKEN_MOD_ASSIGN, lexer.TOKEN_SHL_ASSIGN, lexer.TOKEN_SHR_ASSIGN,
		lexer.TOKEN_QUESTION, lexer.TOKEN_CASE:
		return true
	}
	switch t {
	case lexer.TOKEN_ASSIGN, lexer.TOKEN_EQ, lexer.TOKEN_NEQ,
		lexer.TOKEN_LT, lexer.TOKEN_GT, lexer.TOKEN_LTE, lexer.TOKEN_GTE,
		lexer.TOKEN_PLUS, lexer.TOKEN_MINUS, lexer.TOKEN_ASTERISK,
		lexer.TOKEN_SLASH, lexer.TOKEN_BACKSLASH, lexer.TOKEN_AMPERSAND,
		lexer.TOKEN_LPAREN, lexer.TOKEN_LBRACKET, lexer.TOKEN_LBRACE,
		lexer.TOKEN_COMMA, lexer.TOKEN_COLON, lexer.TOKEN_SEMICOLON,
		lexer.TOKEN_AND, lexer.TOKEN_OR, lexer.TOKEN_NOT, lexer.TOKEN_XOR, lexer.TOKEN_MOD,
		lexer.TOKEN_RETURN, lexer.TOKEN_THEN, lexer.TOKEN_ELSE,
		lexer.TOKEN_TO, lexer.TOKEN_STEP, lexer.TOKEN_OF, lexer.TOKEN_AS,
		lexer.TOKEN_PRINT, lexer.TOKEN_DIM, lexer.TOKEN_LET, lexer.TOKEN_CONST:
		return true
	}
	return false
}

func separator(prev, curr lexer.Token, havePrev, prevAfterDot bool) string {
	if !havePrev {
		return ""
	}

	// No space before these tokens. TOKEN_ELLIPSIS is the `...` variadic
	// spread, which hugs the slice it follows (`xs...`).
	switch curr.Type {
	case lexer.TOKEN_RPAREN, lexer.TOKEN_RBRACKET, lexer.TOKEN_RBRACE,
		lexer.TOKEN_COMMA, lexer.TOKEN_SEMICOLON, lexer.TOKEN_DOT, lexer.TOKEN_COLON,
		lexer.TOKEN_INC, lexer.TOKEN_DEC:
		return "" // x++ and x-- hug the variable
	case lexer.TOKEN_ELLIPSIS:
		// `xs...` hugs the list it spreads; `AS ...INTEGER` (a variadic
		// parameter) hugs the type that follows instead.
		if prev.Type == lexer.TOKEN_AS || prev.Type == lexer.TOKEN_COMMA {
			return " "
		}
		return ""
	}

	// No space after these tokens. TOKEN_LARROW is the `<-` receive
	// operator, which hugs its channel operand (like unary `@`); `#` hugs
	// its file number (PRINT #1).
	switch prev.Type {
	case lexer.TOKEN_LPAREN, lexer.TOKEN_LBRACKET, lexer.TOKEN_LBRACE,
		lexer.TOKEN_DOT, lexer.TOKEN_AT, lexer.TOKEN_LARROW, lexer.TOKEN_HASH, lexer.TOKEN_TILDE:
		return ""
	case lexer.TOKEN_ELLIPSIS:
		if curr.Type != lexer.TOKEN_RPAREN {
			return variadicTypeGap
		}
	}

	// Function call / subscript: IDENT/RPAREN/RBRACKET/CARET followed by ( or [.
	// Also treat any token directly following a `.` as a member name, since
	// reserved words like ERROR/STRING/BYTES/TYPE are valid Go method names —
	// `e.Error()` must not become `e.Error ()`.
	if curr.Type == lexer.TOKEN_LPAREN || curr.Type == lexer.TOKEN_LBRACKET {
		switch prev.Type {
		case lexer.TOKEN_IDENT, lexer.TOKEN_RPAREN, lexer.TOKEN_RBRACKET, lexer.TOKEN_CARET:
			return ""
		case lexer.TOKEN_MAKE_CHAN, lexer.TOKEN_INPUT, lexer.TOKEN_EXIT:
			// Reserved words that are called like functions:
			// MAKE_CHAN(INTEGER, 4), Input("? "), Exit(1).
			if curr.Type == lexer.TOKEN_LPAREN {
				return ""
			}
		}
		// A type word used as a conversion: DOUBLE(n), STRING(bytes).
		if curr.Type == lexer.TOKEN_LPAREN && isTypeWord(prev.Type) {
			return ""
		}
		if prevAfterDot {
			return ""
		}
	}

	// Postfix CARET (pointer deref): IDENT^ stays glued.
	if curr.Type == lexer.TOKEN_CARET {
		switch prev.Type {
		case lexer.TOKEN_IDENT, lexer.TOKEN_RPAREN, lexer.TOKEN_RBRACKET:
			return ""
		}
	}

	return " "
}

// variadicTypeGap is what goes between `...` and the type after it: nothing.
const variadicTypeGap = ""

func literal(t lexer.Token, afterDot bool) string {
	switch t.Type {
	case lexer.TOKEN_STRING:
		return "\"" + escapeString(t.Literal) + "\""
	case lexer.TOKEN_RAW_STRING:
		return "`" + t.Literal + "`"
	case lexer.TOKEN_BYTE_STRING:
		return "B\"" + escapeString(t.Literal) + "\""
	}
	// Tokens after a `.` are member names; preserve their original casing
	// so `obj.Error`, `b.Bytes`, `s.String`, `v.Type` stay readable instead
	// of becoming `obj.ERROR` etc.
	if afterDot {
		return t.Literal
	}
	if isKeywordType(t.Type) {
		return strings.ToUpper(t.Literal)
	}
	return t.Literal
}

func isKeywordType(t lexer.TokenType) bool {
	return t >= lexer.TOKEN_DIM && t <= lexer.TOKEN_MAKE_CHAN
}

func escapeString(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			sb.WriteString("\\\\")
		case '"':
			sb.WriteString("\\\"")
		case '\n':
			sb.WriteString("\\n")
		case '\t':
			sb.WriteString("\\t")
		case '\r':
			sb.WriteString("\\r")
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String()
}
