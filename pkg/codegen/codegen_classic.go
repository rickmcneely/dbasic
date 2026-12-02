package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/parser"
)

// This file generates Go for the second batch of classic-BASIC features:
// run-time error trapping (ON ERROR GOTO ... RESUME), explicit array bounds,
// fixed-length strings and record files.

// --- run-time error trapping -------------------------------------------------
//
// ONERR GOTO, the older mechanism, is a rewrite and nothing more: after a
// call that hands back an ERROR the generated code tests it and jumps.
//
// ON ERROR GOTO label, with RESUME, is the classic one, and needs more. A
// routine that uses it is generated like this:
//
//   - The handler -- the statements from its label down to its RESUME --
//     becomes a local function, as a GOSUB subroutine does. It returns a
//     number saying where the routine is to carry on: 0 for RESUME (run the
//     statement again), 1 for RESUME NEXT, 2 and up for RESUME label, and
//     -1 or -2 if it ended without a RESUME (the routine then ends).
//   - ON ERROR GOTO label stores that function in dbOnErr.
//   - Every simple statement of the routine (an assignment, a PRINT, a
//     call, an OPEN ...) is run through dbTry, which recovers a run-time
//     error raised inside it -- a classic one, or one of Go's own such as a
//     division by zero or a subscript out of range -- records ERR and ERL,
//     and reports that the statement failed. The handler is then called
//     where the statement stands and its answer acted on.
//
// Because the handler is called in place, RESUME NEXT works inside loops and
// IF blocks, which a jump back into them could not do in Go.

// trapState is what the generator keeps while generating such a routine.
type trapState struct {
	handlers map[string]bool // labels an ON ERROR GOTO names, upper-cased
	targets  []string        // labels a handler resumes at; number = index + 2

	inHandler    bool            // generating the inside of a handler
	inGosub      bool            // generating the inside of a GOSUB subroutine
	regionLabels map[string]bool // labels inside the handler being generated
}

// newTrapState looks a routine over and returns its trap state, or nil if
// the routine does not handle errors the classic way.
func newTrapState(body *parser.BlockStatement) *trapState {
	t := &trapState{handlers: map[string]bool{}}
	traps := false
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false
		case *parser.OnErrStatement:
			if s.Action == parser.OnErrGoto && s.Target != nil {
				t.handlers[strings.ToUpper(s.Target.Value)] = true
			}
			if s.Classic && s.Action != parser.OnErrClear {
				traps = true
			}
		case *parser.ResumeStatement:
			traps = true
		}
		return true
	})
	if !traps {
		return nil
	}
	return t
}

// targetIndex returns the number a handler returns to resume at a label.
func (t *trapState) targetIndex(label string) int {
	for i, l := range t.targets {
		if strings.EqualFold(l, label) {
			return i + 2
		}
	}
	t.targets = append(t.targets, label)
	return len(t.targets) + 1
}

func handlerFuncName(label string) string {
	return "dbErr_" + strings.TrimPrefix(gosubFuncName(label), "dbSub_")
}

// lineNumberLiteral renders a line number label as a Go number.
func lineNumberLiteral(name string) string {
	n := 0
	for _, r := range name {
		if r < '0' || r > '9' || n > 100000000 {
			break
		}
		n = n*10 + int(r-'0')
	}
	return strconv.Itoa(n)
}

// trappable reports whether a statement is one a handler can deal with: a
// simple statement, with no jump out of it and no declaration that later
// statements need.
func (g *Generator) trappable(stmt parser.Statement) bool {
	switch s := stmt.(type) {
	case *parser.AssignmentStatement, *parser.MultiAssignmentStatement, *parser.PrintStatement,
		*parser.InputStatement, *parser.LineInputStatement, *parser.OpenStatement, *parser.CloseStatement,
		*parser.ReadStatement, *parser.RestoreStatement, *parser.ReDimStatement,
		*parser.RecordIOStatement, *parser.FieldStatement:
		return true
	case *parser.LetStatement:
		return s.Reassign
	case *parser.DimStatement:
		// Declared at the top of the routine already; what is left is the
		// assignment of its starting value or its array.
		return !s.IsStatic && s.Type != nil && (s.Value != nil || len(dimExprs(s.Dims, s.ArraySize)) > 0) &&
			(s.Global || g.declaredInRoutine(s.Name.Value))
	case *parser.ExpressionStatement:
		return s.Expression != nil
	}
	return false
}

// generateTrapped generates a statement so that a run-time error in it
// reaches the routine's error handler. It reports whether it did; if not,
// the statement is generated as itself.
func (g *Generator) generateTrapped(stmt parser.Statement) bool {
	if g.trap.inHandler {
		return false
	}
	// RETURN value: the value is worked out under guard, and then the
	// routine is left. (A RETURN in a GOSUB subroutine has no value, and
	// one that passes on all the results of a call is left as it is.)
	ret, returns := stmt.(*parser.ReturnStatement)
	if returns && (g.trap.inGosub || len(ret.Values) == 0 || len(ret.Values) != len(g.currentReturns)) {
		return false
	}
	if !returns && !g.trappable(stmt) {
		return false
	}
	g.useRuntime("dbTrap")
	g.writeLine("for dbTry(dbOnErr != nil, func() {")
	g.indent++
	if returns {
		g.writeLine(g.resultAssignment(ret))
	} else {
		g.generateStatementBody(stmt)
	}
	g.indent--
	g.writeLine("}) {")
	g.indent++
	// What the handler answered: 0 is RESUME (the statement again), below 0
	// it ended without a RESUME (so the routine ends), 2 and up is RESUME
	// label, and anything else -- 1 -- is RESUME NEXT.
	answer := "if dbR := dbOnErr(); dbR == 0 { continue } else if dbR < 0 { return }"
	for i, label := range g.trap.targets {
		if g.trap.inGosub {
			answer += fmt.Sprintf(` else if dbR == %d { panic(dbFail(51, "RESUME label: a GOSUB subroutine cannot be left that way")) }`, i+2)
		} else {
			answer += fmt.Sprintf(" else if dbR == %d { goto %s }", i+2, g.labelName(label))
		}
	}
	g.writeLine(answer)
	g.writeLine("break")
	g.indent--
	g.writeLine("}")
	if returns {
		g.writeLine("return")
	}
	return true
}

// generateTrapOnErr generates ON ERROR GOTO in a routine that traps.
func (g *Generator) generateTrapOnErr(stmt *parser.OnErrStatement) {
	switch stmt.Action {
	case parser.OnErrGoto:
		g.currentOnErr = stmt
		if stmt.Target != nil {
			g.writeLine("dbOnErr = " + handlerFuncName(stmt.Target.Value))
		}
	case parser.OnErrResumeNext:
		g.currentOnErr = stmt
		g.useRuntime("dbTrap")
		g.writeLine("dbOnErr = dbResumeNext")
	case parser.OnErrGoFunc:
		g.currentOnErr = stmt
		g.writeLine("dbOnErr = nil")
	default:
		g.currentOnErr = nil
		g.writeLine("dbOnErr = nil")
	}
}

// generateResume generates RESUME, RESUME NEXT and RESUME label. Outside a
// handler there is no error to resume from.
func (g *Generator) generateResume(stmt *parser.ResumeStatement) {
	g.useRuntime("dbTrap")
	if g.trap == nil || !g.trap.inHandler {
		g.writeLine(`panic(dbFail(20, "")) // RESUME without error`)
		return
	}
	how := stmt.Kind
	if stmt.Kind == parser.ResumeLabel {
		how = g.trap.targetIndex(stmt.Label)
	}
	g.writeLine(fmt.Sprintf("return dbResume(%d)", how))
}

// generateHandlerReturn generates a RETURN written inside an error handler:
// the routine's result is set and the handler says the routine is to end.
func (g *Generator) generateHandlerReturn(stmt *parser.ReturnStatement) {
	if n := len(stmt.Values); n > 0 && n == len(g.currentReturns) {
		g.writeLine(g.resultAssignment(stmt))
	}
	g.writeLine("return -2")
}

// resultAssignment renders the values of a RETURN being stored in the
// routine's named results. There must be one value for each result.
func (g *Generator) resultAssignment(stmt *parser.ReturnStatement) string {
	n := len(stmt.Values)
	names, vals := make([]string, n), make([]string, n)
	for i, v := range stmt.Values {
		names[i] = "dbResult"
		if n > 1 {
			names[i] = fmt.Sprintf("dbResult%d", i+1)
		}
		vals[i] = g.convertTo(g.currentReturns[i], v, g.exprToGo(v))
	}
	return strings.Join(names, ", ") + " = " + strings.Join(vals, ", ")
}

// --- array bounds ------------------------------------------------------------

// boundCount renders the number of elements between a lower bound (already
// rendered; "" for the program's OPTION BASE) and the upper bound.
func (g *Generator) boundCount(upper parser.Expression, lower string) string {
	if lower == "" {
		return g.arrayLen(upper)
	}
	hi, hiKnown := constFoldInt(upper)
	lo, err := strconv.ParseInt(lower, 10, 64)
	if hiKnown && err == nil {
		return fmt.Sprintf("%d", hi-lo+1)
	}
	return fmt.Sprintf("(%s) - (%s) + 1", g.exprToGo(upper), lower)
}

// makeFilledArray renders the creation of an array with the given element
// counts, one per subscript. fill, if not empty, is the value every element
// starts out as.
func makeFilledArray(elemGo string, counts []string, fill string) string {
	if len(counts) == 1 && fill == "" {
		return fmt.Sprintf("make([]%s, %s)", elemGo, counts[0])
	}
	typ := strings.Repeat("[]", len(counts)) + elemGo
	inner := fill
	if len(counts) > 1 {
		inner = makeFilledArray(elemGo, counts[1:], fill)
	}
	return fmt.Sprintf("func() %s { dbA := make(%s, %s); for dbI := range dbA { dbA[dbI] = %s }; return dbA }()",
		typ, typ, counts[0], inner)
}

// dimArray renders the array a DIM creates.
func (g *Generator) dimArray(stmt *parser.DimStatement) string {
	bounds := dimExprs(stmt.Dims, stmt.ArraySize)
	counts := make([]string, len(bounds))
	for i, b := range bounds {
		lower := ""
		if i < len(stmt.Lowers) && stmt.Lowers[i] != nil {
			lower = g.exprToGo(stmt.Lowers[i])
		}
		counts[i] = g.boundCount(b, lower)
	}
	elemGo := g.typeSpecToGo(stmt.Type)
	return makeFilledArray(elemGo, counts, g.initValue(g.typeFromTypeSpec(stmt.Type), elemGo))
}

// redimArray renders the array a REDIM creates. A bound written without TO
// keeps the lower bound the array already has.
func (g *Generator) redimArray(stmt *parser.ReDimStatement, elemGo string) string {
	bounds := dimExprs(stmt.Dims, stmt.ArraySize)
	var t *analyzer.Type
	if g.info != nil {
		// The analyzer's symbol is the one that knows the lower bounds.
		if sym := g.symbols.GlobalScope.Resolve(stmt.Name.Value); sym != nil && sym.Kind == analyzer.SymVariable {
			t = sym.Type
		}
	}
	if lt := g.typeOf(stmt.Name); lt != nil {
		t = lt
	}
	if t == nil && g.currentScope != nil {
		if sym := g.currentScope.Resolve(stmt.Name.Value); sym != nil {
			t = sym.Type
		}
	}
	counts := make([]string, len(bounds))
	for i, b := range bounds {
		lower := ""
		switch {
		case i < len(stmt.Lowers) && stmt.Lowers[i] != nil:
			lower = g.exprToGo(stmt.Lowers[i])
		case t != nil && t.HasLower:
			lower = strconv.Itoa(t.Lower)
		}
		counts[i] = g.boundCount(b, lower)
		if t != nil {
			t = t.ElementType
		}
	}
	return makeFilledArray(elemGo, counts, g.initValue(t, elemGo))
}

// boundToGo renders UBOUND(a), LBOUND(a) and their two-argument forms,
// which ask about a later subscript: UBOUND(grid, 2).
func (g *Generator) boundToGo(call *parser.CallExpression, upper bool) string {
	target := g.exprToGo(call.Arguments[0])
	t := g.typeOf(call.Arguments[0])
	if len(call.Arguments) == 2 {
		n, _ := constFoldInt(call.Arguments[1])
		for i := int64(1); i < n && i < 16; i++ {
			target += "[0]"
			if t != nil {
				t = t.ElementType
			}
		}
	}
	lower := g.optionBase
	if t != nil && t.HasLower {
		lower = t.Lower
	}
	if !upper {
		return strconv.Itoa(lower)
	}
	switch {
	case lower == 1:
		return fmt.Sprintf("len(%s)", target)
	case lower > 1:
		return fmt.Sprintf("(len(%s) + %d)", target, lower-1)
	}
	return fmt.Sprintf("(len(%s) - %d)", target, 1-lower)
}

// hoistLoopCounters declares, at the top of a routine, the counter of any
// FOR loop that sits inside an IF, a loop or a CASE and is read after that
// block has ended. BASIC keeps the counter for the rest of the routine; Go
// would have forgotten it at the end of the block.
func (g *Generator) hoistLoopCounters(body *parser.BlockStatement) {
	if body == nil || g.currentScope == nil {
		return
	}
	// How often each name is mentioned in the routine as a whole.
	total := map[string]int{}
	declared := map[string]bool{}
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false
		case *parser.Identifier:
			total[strings.ToUpper(s.Value)]++
		case *parser.DimStatement:
			if s.Name != nil {
				declared[strings.ToUpper(s.Name.Value)] = true
			}
		case *parser.LetStatement:
			if s.Name != nil {
				declared[strings.ToUpper(s.Name.Value)] = true
			}
		case *parser.ForEachStatement:
			for _, id := range []*parser.Identifier{s.Key, s.Value} {
				if id != nil {
					declared[strings.ToUpper(id.Value)] = true
				}
			}
		}
		return true
	})
	mentions := func(node parser.Node, key string) int {
		count := 0
		parser.Inspect(node, func(n parser.Node) bool {
			if id, ok := n.(*parser.Identifier); ok && strings.ToUpper(id.Value) == key {
				count++
			}
			return true
		})
		return count
	}

	type counter struct {
		stmt  *parser.ForStatement
		mixed bool // FOR loops of this name disagree about its type
	}
	wanted := map[string]*counter{}
	var order []string
	var walk func(block *parser.BlockStatement, nested bool)
	walk = func(block *parser.BlockStatement, nested bool) {
		if block == nil {
			return
		}
		for _, st := range block.Statements {
			if f, ok := st.(*parser.ForStatement); ok && f != nil && f.Variable != nil {
				key := strings.ToUpper(f.Variable.Value)
				switch c := wanted[key]; {
				case c != nil:
					c.mixed = c.mixed || c.stmt.IsFloat != f.IsFloat
				case nested && !declared[key] && g.currentScope.Resolve(f.Variable.Value) == nil &&
					total[key] > mentions(block, key):
					wanted[key] = &counter{stmt: f}
					order = append(order, key)
				}
			}
			// Every block a statement holds is one level further in.
			parser.Inspect(st, func(n parser.Node) bool {
				if n == parser.Node(st) {
					return true
				}
				switch inner := n.(type) {
				case *parser.FunctionLiteral:
					return false
				case *parser.BlockStatement:
					walk(inner, nested || !inner.Inline)
					return false
				}
				return true
			})
		}
	}
	walk(body, false)
	for _, key := range order {
		if c := wanted[key]; !c.mixed {
			g.declareLoopCounter(c.stmt)
		}
	}
}

// --- fixed-length strings and records ------------------------------------------

// fixedTo renders a value being stored in something of type target. A
// fixed-length string is padded with spaces or cut to its length.
func (g *Generator) fixedTo(target *analyzer.Type, rendered string) string {
	if target == nil || target.Kind != analyzer.TypeString || target.FixedLen <= 0 {
		return rendered
	}
	g.useRuntime("dbFix")
	return fmt.Sprintf("dbFix(%s, %d)", rendered, target.FixedLen)
}

// refitFixed brings the fixed-length strings among the targets of an INPUT
// or READ back to their length after they have been filled.
func (g *Generator) refitFixed(targets []parser.Expression) {
	for _, target := range targets {
		if t := g.typeOf(target); t != nil && t.Kind == analyzer.TypeString && t.FixedLen > 0 {
			name := g.exprToGo(target)
			g.writeLine(fmt.Sprintf("%s = %s", name, g.fixedTo(t, name)))
		}
	}
}

// initValue renders what a new variable of type t starts out as, when that
// is not simply Go's zero value: a fixed-length string is all spaces, and so
// is each one inside a record. It returns "" otherwise.
func (g *Generator) initValue(t *analyzer.Type, goType string) string {
	if t == nil || !t.NeedsInit() {
		return ""
	}
	if t.Kind == analyzer.TypeString {
		return g.fixedTo(t, `""`)
	}
	g.useRuntime("dbRecord")
	return fmt.Sprintf("dbNew[%s]()", goType)
}

// dimInit is initValue for the variable a DIM declares (not an array).
func (g *Generator) dimInit(stmt *parser.DimStatement) string {
	if stmt.Type == nil || len(dimExprs(stmt.Dims, stmt.ArraySize)) > 0 || stmt.EmptyParens {
		return ""
	}
	return g.initValue(g.typeFromTypeSpec(stmt.Type), g.typeSpecToGo(stmt.Type))
}

// fieldTag renders the Go struct tag of a TYPE field. A fixed-length string
// carries its length there (db:"20"), which is how the record helpers know
// the layout of a record.
func (g *Generator) fieldTag(field *parser.FieldDeclaration) string {
	tag := field.Tag
	if strings.Contains(tag, "`") {
		tag = ""
	}
	if field.Type != nil && field.Type.FixedLenValue > 0 {
		fixed := fmt.Sprintf(`db:"%d"`, field.Type.FixedLenValue)
		if tag == "" {
			return fixed
		}
		return tag + " " + fixed
	}
	return tag
}

// generateMidAssignment generates MID$(s, start, count) = text.
func (g *Generator) generateMidAssignment(stmt *parser.AssignmentStatement) {
	call, ok := stmt.Left.(*parser.CallExpression)
	if !ok || len(call.Arguments) < 2 {
		return
	}
	g.useRuntime("dbMidSet")
	target := g.exprToGo(call.Arguments[0])
	count := "-1"
	if len(call.Arguments) > 2 {
		count = "int(" + g.exprToGo(call.Arguments[2]) + ")"
	}
	g.writeLine(fmt.Sprintf("%s = dbMidSet(%s, int(%s), %s, %s)", target, target,
		g.exprToGo(call.Arguments[1]), count, g.exprToGo(stmt.Value)))
}

// generateRecordIO generates GET and PUT.
func (g *Generator) generateRecordIO(stmt *parser.RecordIOStatement) {
	g.useRuntime("dbRecord")
	fn := "dbGet"
	if stmt.Put {
		fn = "dbPut"
	}
	pos := "0"
	if stmt.Pos != nil {
		pos = "int64(" + g.exprToGo(stmt.Pos) + ")"
	}
	target := "nil"
	if stmt.Var != nil {
		target = g.addressOf(stmt.Var)
	}
	g.writeLine(fmt.Sprintf("%s(int(%s), %s, %s)", fn, g.exprToGo(stmt.File), pos, target))
}

// generateField generates FIELD #n, width AS name$, ...
func (g *Generator) generateField(stmt *parser.FieldStatement) {
	g.useRuntime("dbRecord")
	args := []string{"int(" + g.exprToGo(stmt.File) + ")"}
	for i, v := range stmt.Vars {
		args = append(args, "int("+g.exprToGo(stmt.Widths[i])+")", g.addressOf(v))
	}
	g.writeLine(fmt.Sprintf("dbField(%s)", strings.Join(args, ", ")))
}
