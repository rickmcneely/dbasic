package codegen

import (
	"fmt"
	"math"
	"strings"

	"github.com/zditech/dbasic/pkg/analyzer"
	"github.com/zditech/dbasic/pkg/parser"
)

// This file generates Go for the classic-BASIC statements (GOSUB, DATA/READ,
// ON..GOTO, PRINT USING, file I/O ...) and the Go-facing constructs (FOR
// EACH, channel SELECT, SELECT TYPE, INTERFACE, ENUM), and holds the rules
// that let BASIC's number types mix where Go's would not.

// fastPrintMark is left after a PRINT emitted as a plain fmt.Println; see the
// end of Generate.
const fastPrintMark = "/*dbcol*/"

// --- types of expressions ------------------------------------------------

// typeOf returns the type the analyzer worked out for an expression, or nil
// if it has none on record.
func (g *Generator) typeOf(e parser.Expression) *analyzer.Type {
	if g.info == nil || e == nil {
		return nil
	}
	return g.info.ExprTypes[e]
}

// constSymbol returns the CONST declaration a name refers to, if it is one.
func (g *Generator) constSymbol(name string) *parser.ConstStatement {
	var sym *analyzer.Symbol
	if g.currentScope != nil {
		sym = g.currentScope.Resolve(name)
	}
	if sym == nil || sym.Kind != analyzer.SymConstant {
		return nil
	}
	cs, _ := sym.Node.(*parser.ConstStatement)
	if cs == nil {
		// A constant we know of but cannot look inside (an ENUM member).
		return &parser.ConstStatement{}
	}
	return cs
}

// isConstExpr reports whether an expression is a constant in the Go sense:
// built only from number literals and CONSTs. Go lets such a value take
// whatever number type its surroundings need, so it never needs converting.
func (g *Generator) isConstExpr(e parser.Expression) bool {
	switch n := e.(type) {
	case *parser.IntegerLiteral, *parser.FloatLiteral:
		return true
	case *parser.Identifier:
		cs := g.constSymbol(n.Value)
		// A CONST with a type of its own is a value of that type.
		return cs != nil && !analyzer.ConstKeepsType(cs.Type)
	case *parser.PrefixExpression:
		return (n.Operator == "-" || n.Operator == "+") && g.isConstExpr(n.Right)
	case *parser.InfixExpression:
		switch n.Operator {
		case "+", "-", "*", "/":
			return g.isConstExpr(n.Left) && g.isConstExpr(n.Right)
		}
	}
	return false
}

// hasFraction reports whether a constant expression has a fractional part
// somewhere in it (1.5, or a CONST defined as one). Such a constant cannot
// sit beside a whole-number variable in Go without one of them giving way.
func (g *Generator) hasFraction(e parser.Expression) bool {
	switch n := e.(type) {
	case *parser.FloatLiteral:
		return n.Value != math.Trunc(n.Value)
	case *parser.Identifier:
		if cs := g.constSymbol(n.Value); cs != nil && cs.Value != nil {
			return g.hasFraction(cs.Value)
		}
	case *parser.PrefixExpression:
		return g.hasFraction(n.Right)
	case *parser.InfixExpression:
		return g.hasFraction(n.Left) || g.hasFraction(n.Right)
	}
	return false
}

// isFloatConst reports whether a constant expression is written as a
// fraction somewhere -- 2.0, 1e3, or a CONST defined that way -- whether or
// not its value happens to be whole.
func (g *Generator) isFloatConst(e parser.Expression) bool {
	switch n := e.(type) {
	case *parser.FloatLiteral:
		return true
	case *parser.Identifier:
		if cs := g.constSymbol(n.Value); cs != nil && cs.Value != nil {
			return g.isFloatConst(cs.Value)
		}
	case *parser.PrefixExpression:
		return g.isFloatConst(n.Right)
	case *parser.InfixExpression:
		return g.isFloatConst(n.Left) || g.isFloatConst(n.Right)
	}
	return false
}

// fractionalDivision makes `n / 2.0` a division of fractions when n is a
// whole-number variable. Go would quietly turn the 2.0 into the integer 2
// and divide whole numbers; in DBasic a fraction on either side of `/` gives
// a fraction. (`n / 2.5` is already handled by convertPair, which sees a
// constant that cannot be a whole number.)
func (g *Generator) fractionalDivision(expr *parser.InfixExpression, ls, rs string) (string, string) {
	lt, rt := g.typeOf(expr.Left), g.typeOf(expr.Right)
	if lt == nil || rt == nil || !lt.IsNumeric() || !rt.IsNumeric() {
		return ls, rs
	}
	lc, rc := g.isConstExpr(expr.Left), g.isConstExpr(expr.Right)
	switch {
	case rc && !lc && lt.IsInteger() && g.isFloatConst(expr.Right) && !g.hasFraction(expr.Right):
		ls = "float64(" + ls + ")"
	case lc && !rc && rt.IsInteger() && g.isFloatConst(expr.Left) && !g.hasFraction(expr.Left):
		rs = "float64(" + rs + ")"
	}
	return ls, rs
}

// roundTo renders the conversion of a fractional value to a whole-number
// type. BASIC rounds to the nearest whole number here (halves to the even
// one, as CINT does); Go on its own would simply cut the fraction off.
func (g *Generator) roundTo(goType, rendered string) string {
	g.needImport("math")
	return fmt.Sprintf("%s(math.RoundToEven(float64(%s)))", goType, rendered)
}

// convertTo renders value so that it can be stored in something of type
// target. BASIC lets any number go into any number variable; Go insists the
// types match exactly, so the conversion is written out here.
//
// It only acts where the analyzer is sure of both types and they differ --
// which is exactly where Go would otherwise refuse to compile -- so it can
// never change the meaning of code that built before.
func (g *Generator) convertTo(target *analyzer.Type, value parser.Expression, rendered string) string {
	vt := g.typeOf(value)
	if target == nil || vt == nil || !target.IsNumeric() || !vt.IsNumeric() {
		return rendered
	}
	tn := analyzer.NumGoName(target)
	if g.isConstExpr(value) {
		if g.hasFraction(value) && target.IsInteger() {
			return g.roundTo(tn, rendered)
		}
		return rendered
	}
	if analyzer.NumGoName(vt) == tn {
		return rendered
	}
	if target.IsInteger() && vt.IsFloat() {
		return g.roundTo(tn, rendered)
	}
	return fmt.Sprintf("%s(%s)", tn, rendered)
}

// convertPair renders the two sides of an arithmetic or comparison operator
// so that Go will accept them together: INTEGER with DOUBLE, LONG with
// INTEGER, a BYTE from a string with an INTEGER, a whole-number variable
// with 1.5. The lesser type is raised to the greater.
func (g *Generator) convertPair(l, r parser.Expression, ls, rs string) (string, string) {
	lt, rt := g.typeOf(l), g.typeOf(r)
	if lt == nil || rt == nil || !lt.IsNumeric() || !rt.IsNumeric() {
		return ls, rs
	}
	lc, rc := g.isConstExpr(l), g.isConstExpr(r)
	switch {
	case lc && rc:
	case lc:
		if g.hasFraction(l) && rt.IsInteger() {
			rs = "float64(" + rs + ")"
		}
	case rc:
		if g.hasFraction(r) && lt.IsInteger() {
			ls = "float64(" + ls + ")"
		}
	default:
		ln, rn := analyzer.NumGoName(lt), analyzer.NumGoName(rt)
		if ln != rn {
			target := analyzer.NumGoName(analyzer.PromoteNumeric(lt, rt))
			if ln != target {
				ls = target + "(" + ls + ")"
			}
			if rn != target {
				rs = target + "(" + rs + ")"
			}
		}
	}
	return ls, rs
}

// condToGo renders an expression used as a condition. A number is true
// when it is not zero, as in every BASIC.
func (g *Generator) condToGo(e parser.Expression) string {
	rendered := g.exprToGo(e)
	if t := g.typeOf(e); t != nil && t.IsNumeric() {
		return "(" + rendered + " != 0)"
	}
	return g.toBoolGo(e, rendered)
}

// textToGo renders an operand of & (string concatenation). Anything that is
// not already text is turned into text first, so "Total: " & 42 works.
//
// A value from Go code, whose type we cannot see, is converted only when the
// other side is a STRING variable or expression. Beside a string literal it
// is left alone: Go lets a literal join a named string type (a lipgloss
// colour, say) and keep that type, which converting would lose.
func (g *Generator) textToGo(e, other parser.Expression, rendered string) string {
	t := g.typeOf(e)
	if t == nil {
		return rendered
	}
	switch t.Kind {
	case analyzer.TypeInteger, analyzer.TypeLong, analyzer.TypeSingle, analyzer.TypeDouble, analyzer.TypeBoolean:
		g.useRuntime("Str")
		return "Str(" + rendered + ")"
	case analyzer.TypeAny, analyzer.TypeExternal:
		if _, isNil := e.(*parser.NilLiteral); isNil {
			return rendered
		}
		ot := g.typeOf(other)
		_, otherIsLiteral := other.(*parser.StringLiteral)
		if ot != nil && ot.Kind == analyzer.TypeString && !otherIsLiteral {
			g.useRuntime("Str")
			return "Str(" + rendered + ")"
		}
	}
	return rendered
}

// --- scopes --------------------------------------------------------------

// generateScopedBlock generates a nested block (the body of an IF, a loop, a
// CASE) inside a scope of its own, mirroring the Go block it becomes. A
// variable DIMmed inside it is gone when the block ends.
func (g *Generator) generateScopedBlock(block *parser.BlockStatement) {
	if block == nil {
		return
	}
	saved := g.currentScope
	if saved != nil {
		g.currentScope = analyzer.NewScope("block", saved)
	}
	g.generateBlockStatement(block)
	g.currentScope = saved
}

// declaredInRoutine reports whether a variable of this name is already
// declared in the current block or one enclosing it within the same routine.
// A second DIM of it is then an assignment, not a new declaration.
func (g *Generator) declaredInRoutine(name string) bool {
	for s := g.currentScope; s != nil && s != g.symbols.GlobalScope; s = s.Parent {
		if s.ResolveLocal(name) != nil {
			return true
		}
		if g.funcRoots[s] {
			break
		}
	}
	return false
}

// --- routine bodies: labels, GOTO and GOSUB --------------------------------

// generateRoutineBody generates the body of a SUB, FUNCTION, method or
// lambda. It is where the classic jumps are dealt with:
//
//   - Go will not let a goto jump over a variable declaration, so a routine
//     that jumps has all its DIMs declared at the top.
//   - Go rejects a label nothing jumps to, so only the labels in use are
//     written out.
//   - GOSUB has no Go equivalent. Each subroutine -- the statements from a
//     GOSUB label down to its RETURN -- becomes a local function, and GOSUB
//     calls it. Because it is a closure it shares the routine's variables,
//     exactly as a GOSUB subroutine does.
func (g *Generator) generateRoutineBody(body *parser.BlockStatement) {
	if body == nil {
		return
	}
	savedUsed, savedSpelling, savedGosub, savedReads := g.usedLabels, g.labelSpelling, g.gosubTargets, g.varReads
	defer func() {
		g.usedLabels, g.labelSpelling, g.gosubTargets, g.varReads = savedUsed, savedSpelling, savedGosub, savedReads
	}()
	savedLoopLabel, savedLoopNames, savedContinued := g.loopUserLabel, g.loopLabelNames, g.continuedLabels
	defer func() {
		g.loopUserLabel, g.loopLabelNames, g.continuedLabels = savedLoopLabel, savedLoopNames, savedContinued
	}()
	g.usedLabels = map[string]bool{}
	g.labelSpelling = map[string]string{}
	g.gosubTargets = map[string]bool{}
	g.varReads = countReads(body)
	g.collectLoopLabels(body)

	savedTrap := g.trap
	g.trap = newTrapState(body)
	defer func() { g.trap = savedTrap }()

	jumps := g.trap != nil
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false // a lambda's labels and jumps are its own
		case *parser.LabelStatement:
			g.labelSpelling[strings.ToUpper(s.Name)] = s.Name
		case *parser.GotoStatement:
			g.usedLabels[strings.ToUpper(s.Label)] = true
			jumps = true
		case *parser.GosubStatement:
			g.gosubTargets[strings.ToUpper(s.Label)] = true
			jumps = true
		case *parser.OnGotoStatement:
			for _, l := range s.Labels {
				if s.IsGosub {
					g.gosubTargets[strings.ToUpper(l)] = true
				} else {
					g.usedLabels[strings.ToUpper(l)] = true
				}
			}
			jumps = true
		case *parser.OnErrStatement:
			if s.Action == parser.OnErrGoto && s.Target != nil {
				g.usedLabels[strings.ToUpper(s.Target.Value)] = true
				jumps = true
			}
		}
		return true
	})

	if jumps {
		g.hoistDims(body)
	} else {
		g.hoistLoopCounters(body)
	}
	if len(g.gosubTargets) == 0 && g.trap == nil {
		g.generateBlockStatement(body)
		return
	}
	g.generateWithGosubs(body)
}

// countReads counts, for each name (upper-cased), how many times a routine
// reads it -- every mention except being the plain target of an assignment.
//
// Go refuses to compile a variable that is declared and never read. BASIC
// has no such rule, so a DIM whose variable is never read gets a quiet
// `_ = name` after it (see markIfUnread).
func countReads(body *parser.BlockStatement) map[string]int {
	reads := map[string]int{}
	writes := map[*parser.Identifier]bool{}
	target := func(e parser.Expression) {
		if id, ok := e.(*parser.Identifier); ok {
			writes[id] = true
		}
	}
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.AssignmentStatement:
			target(s.Left)
		case *parser.MultiAssignmentStatement:
			for _, t := range s.Targets {
				target(t)
			}
		case *parser.ReceiveStatement:
			target(s.Variable)
			target(s.OkVar)
		case *parser.LineInputStatement:
			target(s.Target)
		case *parser.Identifier:
			if !writes[s] {
				reads[strings.ToUpper(s.Value)]++
			}
		}
		return true
	})
	return reads
}

// markIfUnread writes `_ = name` for a variable the routine never reads.
func (g *Generator) markIfUnread(name string) {
	if g.varReads != nil && g.varReads[strings.ToUpper(name)] == 0 {
		g.writeLine("_ = " + g.toGoIdent(name))
	}
}

// labelName returns the Go label for a BASIC label or line number.
func (g *Generator) labelName(name string) string {
	if spelled, ok := g.labelSpelling[strings.ToUpper(name)]; ok {
		name = spelled
	}
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		return "dbLine" + name
	}
	return g.toGoIdent(name)
}

func gosubFuncName(label string) string {
	var sb strings.Builder
	sb.WriteString("dbSub_")
	for _, r := range strings.ToUpper(label) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('_')
		}
	}
	return sb.String()
}

// generateWithGosubs generates a routine body that contains GOSUBs, or
// error handlers of the classic kind (see codegen_classic.go), or both.
func (g *Generator) generateWithGosubs(body *parser.BlockStatement) {
	stmts := body.Statements

	// Find each subroutine: from its label to the first RETURN at the same
	// level (a RETURN inside an IF or a loop does not end the text of the
	// subroutine, it just leaves it early). An error handler runs from its
	// label to the first RESUME at that level, and otherwise to the end of
	// the routine or the next subroutine or handler.
	type region struct {
		label      string
		start, end int
		handler    bool
		own, used  map[string]bool // a handler's labels, and those it jumps to
	}
	var regions []*region
	regionAt := make([]*region, len(stmts))
	lifted := func(st parser.Statement) (gosub, handler bool) {
		ls, ok := st.(*parser.LabelStatement)
		if !ok {
			return false, false
		}
		key := strings.ToUpper(ls.Name)
		return g.gosubTargets[key], g.trap != nil && g.trap.handlers[key]
	}
	for i, st := range stmts {
		gosub, handler := lifted(st)
		if (!gosub && !handler) || regionAt[i] != nil {
			continue
		}
		end := len(stmts) - 1
		for j := i + 1; j < len(stmts); j++ {
			if gosub {
				if rs, isRet := stmts[j].(*parser.ReturnStatement); isRet && len(rs.Values) == 0 {
					end = j
					break
				}
				continue
			}
			if _, isResume := stmts[j].(*parser.ResumeStatement); isResume {
				end = j
				break
			}
			if g2, h2 := lifted(stmts[j]); g2 || h2 {
				end = j - 1
				break
			}
		}
		r := &region{label: st.(*parser.LabelStatement).Name, start: i, end: end, handler: !gosub}
		regions = append(regions, r)
		for k := i; k <= end; k++ {
			regionAt[k] = r
		}
	}

	// A label is written out only inside the function that jumps to it, so
	// work out what each error handler jumps to and what the rest of the
	// routine does.
	routineLabels := g.usedLabels
	if g.trap != nil {
		routineLabels = map[string]bool{}
		jumpsOf := func(list []parser.Statement, visit func(label string)) {
			parser.Inspect(&parser.BlockStatement{Statements: list}, func(n parser.Node) bool {
				switch s := n.(type) {
				case *parser.FunctionLiteral:
					return false
				case *parser.GotoStatement:
					visit(s.Label)
				case *parser.OnGotoStatement:
					if !s.IsGosub {
						for _, l := range s.Labels {
							visit(l)
						}
					}
				}
				return true
			})
		}
		for _, r := range regions {
			if !r.handler {
				continue
			}
			r.own, r.used = map[string]bool{}, map[string]bool{}
			inside := stmts[r.start : r.end+1]
			parser.Inspect(&parser.BlockStatement{Statements: inside}, func(n parser.Node) bool {
				switch s := n.(type) {
				case *parser.FunctionLiteral:
					return false
				case *parser.LabelStatement:
					r.own[strings.ToUpper(s.Name)] = true
				case *parser.ResumeStatement:
					if s.Kind == parser.ResumeLabel {
						g.trap.targetIndex(s.Label)
					}
				}
				return true
			})
			jumpsOf(inside, func(label string) {
				if r.own[strings.ToUpper(label)] {
					r.used[strings.ToUpper(label)] = true
				} else {
					g.trap.targetIndex(label) // a GOTO out of the handler
				}
			})
		}
		for i, st := range stmts {
			if regionAt[i] == nil || !regionAt[i].handler {
				jumpsOf([]parser.Statement{st}, func(label string) { routineLabels[strings.ToUpper(label)] = true })
			}
		}
		for _, l := range g.trap.targets {
			routineLabels[strings.ToUpper(l)] = true
		}
		g.writeLine("var dbOnErr func() int // the error handler switched on, if any")
		g.writeLine("_ = dbOnErr")
	}
	g.usedLabels = routineLabels

	// The subroutines call each other freely, so declare them all first.
	for _, r := range regions {
		if r.handler {
			g.writeLine(fmt.Sprintf("var %s func() int", handlerFuncName(r.label)))
		} else {
			g.writeLine(fmt.Sprintf("var %s func()", gosubFuncName(r.label)))
		}
	}
	for _, r := range regions {
		saved := g.currentScope
		if r.handler {
			// An error handler: it runs when a statement fails and says, by
			// the number it returns, where the routine is to carry on.
			g.writeLine(fmt.Sprintf("%s = func() int {", handlerFuncName(r.label)))
			g.indent++
			g.currentScope = analyzer.NewScope("handler", saved)
			g.trap.inHandler, g.trap.regionLabels, g.usedLabels = true, r.own, r.used
			for _, st := range stmts[r.start : r.end+1] {
				g.generateStatement(st)
			}
			g.trap.inHandler, g.trap.regionLabels, g.usedLabels = false, nil, routineLabels
			if _, resumes := stmts[r.end].(*parser.ResumeStatement); !resumes {
				g.writeLine("return -1") // it ran off its end without a RESUME
			}
		} else {
			g.writeLine(fmt.Sprintf("%s = func() {", gosubFuncName(r.label)))
			g.indent++
			g.currentScope = analyzer.NewScope("gosub", saved)
			if g.trap != nil {
				g.trap.inGosub = true
			}
			for _, st := range stmts[r.start : r.end+1] {
				g.generateStatement(st)
			}
			if g.trap != nil {
				g.trap.inGosub = false
			}
		}
		g.currentScope = saved
		g.indent--
		g.writeLine("}")
	}

	// Then the routine itself, with the subroutines lifted out. Running off
	// the end of the main code into a subroutine runs it, as it always did.
	for i := 0; i < len(stmts); i++ {
		r := regionAt[i]
		if r == nil {
			g.generateStatement(stmts[i])
			continue
		}
		if r.start != i {
			continue
		}
		if r.handler {
			// Reached in the ordinary run of things -- by falling into it
			// or by a GOTO -- a handler is just more of the program.
			if routineLabels[strings.ToUpper(r.label)] {
				g.output.WriteString(g.labelName(r.label) + ":\n")
				g.writeLine(";")
			}
			g.useRuntime("dbTrap")
			g.writeLine(fmt.Sprintf("switch %s() {", handlerFuncName(r.label)))
			g.writeLine("case -1:")
			g.writeLine("case -2:")
			g.indent++
			g.writeLine("return")
			g.indent--
			g.writeLine("default:")
			g.indent++
			g.writeLine(`panic(dbFail(20, "")) // RESUME without error`)
			g.indent--
			g.writeLine("}")
			continue
		}
		if i == 0 || regionAt[i-1] == nil {
			g.writeLine(gosubFuncName(r.label) + "()")
		}
	}
	// A FUNCTION whose last statements were lifted into a handler still has
	// to end by handing back its result.
	if g.trap != nil && len(g.currentReturns) > 0 && len(stmts) > 0 && regionAt[len(stmts)-1] != nil {
		g.writeLine("return")
	}
}

func (g *Generator) generateGosub(stmt *parser.GosubStatement) {
	g.writeLine(gosubFuncName(stmt.Label) + "()")
}

// eventCheckBefore reports whether a statement is one a program that traps
// events looks for them in front of: anything that does something.
func eventCheckBefore(stmt parser.Statement) bool {
	switch s := stmt.(type) {
	case *parser.DimStatement:
		return false
	case *parser.LabelStatement, *parser.ConstStatement, *parser.DataStatement, *parser.OptionStatement,
		*parser.SharedStatement, *parser.TypeStatement, *parser.SubStatement, *parser.FunctionStatement,
		*parser.MethodStatement, *parser.ImportStatement, *parser.InterfaceStatement, *parser.EnumStatement:
		return false
	case *parser.BlockStatement:
		return s != nil && !s.Inline // the statements of a group have their own
	}
	return true
}

var eventModes = map[string]int{"OFF": 0, "ON": 1, "STOP": 2}

// generateEventSwitch generates TIMER ON / OFF / STOP and KEY(n) ON / OFF /
// STOP.
func (g *Generator) generateEventSwitch(stmt *parser.EventSwitchStatement) {
	if stmt.Event == "KEY" {
		g.useRuntime("dbKeyEvents")
		g.writeLine(fmt.Sprintf("dbKeySwitch(%s, %d)",
			g.convertTo(analyzer.IntegerType, stmt.Key, g.exprToGo(stmt.Key)), eventModes[stmt.Mode]))
		return
	}
	g.useRuntime("dbEvents")
	g.writeLine(fmt.Sprintf("dbTimerSwitch(%d)", eventModes[stmt.Mode]))
}

func (g *Generator) generateOnGoto(stmt *parser.OnGotoStatement) {
	// ON TIMER(n) GOSUB label, ON KEY(n) GOSUB label: the subroutine is
	// handed to the runtime, to be called when the event comes.
	if stmt.Event != "" && len(stmt.Labels) == 1 {
		arg := g.exprToGo(stmt.Selector)
		if stmt.Event == "KEY" {
			g.useRuntime("dbKeyEvents")
			g.writeLine(fmt.Sprintf("dbOnKey(%s, %s)",
				g.convertTo(analyzer.IntegerType, stmt.Selector, arg), gosubFuncName(stmt.Labels[0])))
			return
		}
		g.useRuntime("dbEvents")
		g.writeLine(fmt.Sprintf("dbOnTimer(%s, %s)",
			g.convertTo(analyzer.DoubleType, stmt.Selector, arg), gosubFuncName(stmt.Labels[0])))
		return
	}
	g.writeLine(fmt.Sprintf("switch %s {", g.exprToGo(stmt.Selector)))
	for i, label := range stmt.Labels {
		if stmt.IsGosub {
			g.writeLine(fmt.Sprintf("case %d:", i+1))
			g.indent++
			g.writeLine(gosubFuncName(label) + "()")
			g.indent--
		} else {
			g.writeLine(fmt.Sprintf("case %d:", i+1))
			g.indent++
			g.writeLine("goto " + g.labelName(label))
			g.indent--
		}
	}
	g.writeLine("}")
}

// hoistDims declares, at the top of a routine that jumps, every variable the
// routine DIMs anywhere in its body. Each DIM in the body then becomes a
// plain assignment. This is how classic BASIC treated variables anyway --
// one per routine, wherever it was first mentioned.
func (g *Generator) hoistDims(body *parser.BlockStatement) {
	seen := map[string]bool{}
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false
		case *parser.DimStatement:
			if s.IsStatic || s.Global || s.Name == nil || s.Type == nil {
				return true
			}
			key := strings.ToUpper(s.Name.Value)
			if seen[key] || g.declaredInRoutine(s.Name.Value) {
				return true
			}
			seen[key] = true
			g.emitHoistedDim(s)
		case *parser.ForStatement:
			// A FOR creates its counter if there is none yet.
			key := strings.ToUpper(s.Variable.Value)
			if seen[key] || g.currentScope.Resolve(s.Variable.Value) != nil {
				return true
			}
			seen[key] = true
			g.declareLoopCounter(s)
		}
		return true
	})
}

// declareLoopCounter writes the declaration of a FOR loop's own counter.
func (g *Generator) declareLoopCounter(stmt *parser.ForStatement) {
	goType, symType := "int", analyzer.IntegerType
	if stmt.IsFloat {
		goType, symType = "float64", analyzer.DoubleType
	}
	g.writeLine(fmt.Sprintf("var %s %s", g.toGoIdent(stmt.Variable.Value), goType))
	g.currentScope.Define(&analyzer.Symbol{
		Name: stmt.Variable.Value,
		Kind: analyzer.SymVariable,
		Type: symType,
	})
}

// --- arrays --------------------------------------------------------------

// dimCount is how many bounds a DIM or REDIM was given.
func dimExprs(dims []parser.Expression, single parser.Expression) []parser.Expression {
	if len(dims) > 0 {
		return dims
	}
	if single != nil {
		return []parser.Expression{single}
	}
	return nil
}

// arrayLen renders the number of elements for a bound written in a DIM.
// `DIM a(10)` has elements 0 to 10, as in classic BASIC -- eleven of them --
// so both the 0-based and the 1-based habit work. Under OPTION BASE 1 it has
// elements 1 to 10.
func (g *Generator) arrayLen(bound parser.Expression) string {
	if g.optionBase == 1 {
		return g.exprToGo(bound)
	}
	if n, ok := constFoldInt(bound); ok {
		return fmt.Sprintf("%d", n+1)
	}
	return "(" + g.exprToGo(bound) + ") + 1"
}

// makeArray renders the creation of an array with the given bounds. More
// than one bound makes a grid: a list of lists, each filled in.
func (g *Generator) makeArray(elemGo string, bounds []parser.Expression) string {
	if len(bounds) == 1 {
		return fmt.Sprintf("make([]%s, %s)", elemGo, g.arrayLen(bounds[0]))
	}
	typ := strings.Repeat("[]", len(bounds)) + elemGo
	return fmt.Sprintf("func() %s { dbA := make(%s, %s); for dbI := range dbA { dbA[dbI] = %s }; return dbA }()",
		typ, typ, g.arrayLen(bounds[0]), g.makeArray(elemGo, bounds[1:]))
}

// indexToGo renders one subscript, applying OPTION BASE 1 where the thing
// being indexed is a list (a map's keys are whatever they are).
func (g *Generator) indexToGo(container *analyzer.Type, index parser.Expression) string {
	idx := g.exprToGo(index)
	isMap := container != nil && (container.Kind == analyzer.TypeMap || container.Kind == analyzer.TypeJSON)
	// A subscript held in a variable with a fraction (the X of an OPTION
	// IMPLICIT program, a DOUBLE loop counter) is rounded to a whole number,
	// as BASIC did. Go refuses such a subscript outright.
	if container != nil {
		switch container.Kind {
		case analyzer.TypeSlice, analyzer.TypeArray, analyzer.TypeString, analyzer.TypeBytes:
			if it := g.typeOf(index); it != nil && it.IsFloat() {
				idx = g.convertTo(analyzer.IntegerType, index, idx)
			}
		}
	}
	// DIM a(1 TO 10): the array counts from its own lower bound.
	if container != nil && container.HasLower && !isMap {
		switch {
		case container.Lower > 0:
			idx = fmt.Sprintf("(%s - %d)", idx, container.Lower)
		case container.Lower < 0:
			idx = fmt.Sprintf("(%s + %d)", idx, -container.Lower)
		}
		return idx
	}
	// A Go value indexed by something that is not a number is a map too
	// (http.Header, url.Values).
	if container == nil || container.Kind == analyzer.TypeAny || container.Kind == analyzer.TypeExternal {
		if it := g.typeOf(index); it != nil && !it.IsNumeric() && it.Kind != analyzer.TypeAny && it.Kind != analyzer.TypeExternal {
			isMap = true
		}
	}
	if g.optionBase == 1 && !isMap {
		idx = "(" + idx + " - 1)"
	}
	return idx
}

// --- statements ----------------------------------------------------------

func (g *Generator) generateForEach(stmt *parser.ForEachStatement) {
	coll := g.exprToGo(stmt.Collection)
	val := g.toGoIdent(stmt.Value.Value)
	key := ""
	if stmt.Key != nil {
		key = g.toGoIdent(stmt.Key.Value)
	}
	collType := g.typeOf(stmt.Collection)
	isString := collType != nil && collType.Kind == analyzer.TypeString

	g.beginLoop(stmt, stmt.Body)
	defer g.popLoop()

	saved := g.currentScope
	g.currentScope = analyzer.NewScope("foreach", saved)
	defer func() { g.currentScope = saved }()
	define := func(id *parser.Identifier, t *analyzer.Type) {
		if id == nil {
			return
		}
		if t == nil {
			t = analyzer.AnyType
		}
		g.currentScope.Define(&analyzer.Symbol{Name: id.Value, Kind: analyzer.SymVariable, Type: t})
	}

	var uses []string // loop variables, marked used so an idle one is no error
	switch stmt.Kind {
	case parser.EachMap:
		if key == "" {
			g.writeLine(fmt.Sprintf("for %s := range %s {", val, coll))
			if collType != nil {
				define(stmt.Value, collType.KeyType)
			}
		} else {
			g.writeLine(fmt.Sprintf("for %s, %s := range %s {", key, val, coll))
			if collType != nil {
				define(stmt.Key, collType.KeyType)
				define(stmt.Value, collType.ElementType)
			}
			uses = append(uses, key)
		}
		uses = append(uses, val)
	case parser.EachChannel:
		g.writeLine(fmt.Sprintf("for %s := range %s {", val, coll))
		if collType != nil {
			define(stmt.Value, collType.ElementType)
		}
		uses = append(uses, val)
	case parser.EachSeq:
		// An iterator that gives one value per pass.
		g.writeLine(fmt.Sprintf("for %s := range %s {", val, coll))
		elem := analyzer.AnyType
		if collType != nil && len(collType.ParamTypes) == 1 && collType.ParamTypes[0] != nil &&
			len(collType.ParamTypes[0].ParamTypes) == 1 {
			elem = collType.ParamTypes[0].ParamTypes[0]
		}
		define(stmt.Value, elem)
		uses = append(uses, val)
	case parser.EachCount:
		g.writeLine(fmt.Sprintf("for %s := 0; %s < int(%s); %s++ {", val, val, coll, val))
		define(stmt.Value, analyzer.IntegerType)
		uses = append(uses, val)
	default:
		k := "_"
		if key != "" {
			k = key
			define(stmt.Key, analyzer.IntegerType)
			uses = append(uses, key)
		}
		if isString {
			// Each step of a string is one character, as a STRING.
			g.tempSeq++
			r := fmt.Sprintf("dbCh%d", g.tempSeq)
			g.writeLine(fmt.Sprintf("for %s, %s := range %s {", k, r, coll))
			g.indent++
			g.writeLine(fmt.Sprintf("%s := string(%s)", val, r))
			g.indent--
			define(stmt.Value, analyzer.StringType)
		} else {
			g.writeLine(fmt.Sprintf("for %s, %s := range %s {", k, val, coll))
			if collType != nil {
				define(stmt.Value, collType.ElementType)
			}
		}
		uses = append(uses, val)
	}
	g.indent++
	for _, u := range uses {
		g.writeLine("_ = " + u)
	}
	g.generateBlockStatement(stmt.Body)
	g.indent--
	g.writeLine("}")
}

func (g *Generator) generateChanSelect(stmt *parser.ChanSelectStatement) {
	// Go's `break` inside a select leaves the select, not the loop around
	// it -- the same trap as a switch, handled the same way.
	g.switchDepth++
	defer func() { g.switchDepth-- }()

	g.writeLine("select {")
	for _, c := range stmt.Cases {
		saved := g.currentScope
		g.currentScope = analyzer.NewScope("select", saved)
		var uses []string
		switch {
		case c.Recv != nil:
			ch := g.exprToGo(c.Recv.Channel)
			switch {
			case c.Recv.Variable == nil:
				g.writeLine(fmt.Sprintf("case <-%s:", ch))
			case c.Recv.Declare:
				v := g.exprToGo(c.Recv.Variable)
				uses = append(uses, v)
				if id, ok := c.Recv.Variable.(*parser.Identifier); ok {
					g.currentScope.Define(&analyzer.Symbol{Name: id.Value, Kind: analyzer.SymVariable, Type: analyzer.AnyType})
				}
				if c.Recv.OkVar != nil {
					okName := g.exprToGo(c.Recv.OkVar)
					uses = append(uses, okName)
					g.writeLine(fmt.Sprintf("case %s, %s := <-%s:", v, okName, ch))
				} else {
					g.writeLine(fmt.Sprintf("case %s := <-%s:", v, ch))
				}
			case c.Recv.OkVar != nil:
				g.writeLine(fmt.Sprintf("case %s, %s = <-%s:", g.exprToGo(c.Recv.Variable), g.exprToGo(c.Recv.OkVar), ch))
			default:
				g.writeLine(fmt.Sprintf("case %s = <-%s:", g.exprToGo(c.Recv.Variable), ch))
			}
		case c.Send != nil:
			g.writeLine(fmt.Sprintf("case %s <- %s:", g.exprToGo(c.Send.Channel), g.exprToGo(c.Send.Value)))
		}
		g.indent++
		for _, u := range uses {
			g.writeLine("_ = " + u)
		}
		g.generateBlockStatement(c.Body)
		g.indent--
		g.currentScope = saved
	}
	if stmt.Default != nil {
		g.writeLine("default:")
		g.indent++
		g.generateScopedBlock(stmt.Default)
		g.indent--
	}
	g.writeLine("}")
}

func (g *Generator) generateTypeSwitch(stmt *parser.TypeSwitchStatement) {
	g.switchDepth++
	defer func() { g.switchDepth-- }()

	subject := g.exprToGo(stmt.Subject)
	tmp := ""
	if stmt.Binding != nil {
		g.tempSeq++
		tmp = fmt.Sprintf("dbT%d", g.tempSeq)
		g.writeLine(fmt.Sprintf("switch %s := %s.(type) {", tmp, subject))
	} else {
		g.writeLine(fmt.Sprintf("switch %s.(type) {", subject))
	}

	body := func(block *parser.BlockStatement, narrowed *analyzer.Type) {
		g.indent++
		saved := g.currentScope
		g.currentScope = analyzer.NewScope("selecttype", saved)
		if stmt.Binding != nil {
			// Inside the CASE the name means the value with that CASE's type.
			name := g.toGoIdent(stmt.Binding.Value)
			g.writeLine(fmt.Sprintf("%s := %s", name, tmp))
			g.writeLine("_ = " + name)
			g.currentScope.Define(&analyzer.Symbol{Name: stmt.Binding.Value, Kind: analyzer.SymVariable, Type: narrowed})
		}
		g.generateBlockStatement(block)
		g.currentScope = saved
		g.indent--
	}

	for _, c := range stmt.Cases {
		var names []string
		narrowed := analyzer.AnyType
		for _, ts := range c.Types {
			if ts == nil {
				continue
			}
			if ts.Name == "NIL" {
				names = append(names, "nil")
				continue
			}
			names = append(names, g.typeSpecToGo(ts))
			if len(c.Types) == 1 {
				narrowed = g.typeFromTypeSpec(ts)
			}
		}
		g.writeLine(fmt.Sprintf("case %s:", strings.Join(names, ", ")))
		body(c.Body, narrowed)
	}
	if stmt.Default != nil {
		g.writeLine("default:")
		body(stmt.Default, analyzer.AnyType)
	}
	g.writeLine("}")
}

// generateSelectConditions emits a SELECT CASE that uses ranges or IS
// comparisons. Go's switch on a value cannot express those, so the value is
// held in a temporary and each CASE becomes a condition on it.
func (g *Generator) generateSelectConditions(stmt *parser.SelectStatement) {
	g.switchDepth++
	defer func() { g.switchDepth-- }()

	g.tempSeq++
	v := fmt.Sprintf("dbSel%d", g.tempSeq)
	g.writeLine(fmt.Sprintf("switch %s := %s; {", v, g.exprToGo(stmt.TestExpr)))
	for _, c := range stmt.Cases {
		var conds []string
		for _, val := range c.Values {
			conds = append(conds, fmt.Sprintf("%s == %s", v, g.exprToGo(val)))
		}
		for _, r := range c.Ranges {
			conds = append(conds, fmt.Sprintf("(%s >= %s && %s <= %s)", v, g.exprToGo(r.Low), v, g.exprToGo(r.High)))
		}
		for _, cmp := range c.Compares {
			op := cmp.Operator
			switch op {
			case "=":
				op = "=="
			case "<>":
				op = "!="
			}
			conds = append(conds, fmt.Sprintf("%s %s %s", v, op, g.exprToGo(cmp.Value)))
		}
		g.writeLine(fmt.Sprintf("case %s:", strings.Join(conds, ", ")))
		g.indent++
		g.generateScopedBlock(c.Body)
		g.indent--
	}
	if stmt.Default != nil {
		g.writeLine("default:")
		g.indent++
		g.generateScopedBlock(stmt.Default)
		g.indent--
	}
	g.writeLine("}")
}

// --- PRINT and INPUT -----------------------------------------------------

func (g *Generator) printTarget(file parser.Expression) string {
	if g.toPrinter {
		// LPRINT: there is no printer, so its output goes to standard error,
		// apart from what PRINT sends to the screen.
		g.needImport("os")
		return "os.Stderr"
	}
	if file != nil {
		g.useRuntime("dbOpen")
		return "dbFileOut(" + g.exprToGo(file) + ")"
	}
	g.needImport("os")
	return "os.Stdout"
}

func (g *Generator) generatePrint(stmt *parser.PrintStatement) {
	g.toPrinter = stmt.Printer
	defer func() { g.toPrinter = false }()
	items := stmt.Items
	if len(items) == 0 && len(stmt.Values) > 0 {
		// A statement built by hand, without the parser: values and the
		// separators between them.
		for i, v := range stmt.Values {
			items = append(items, parser.PrintItem{Value: v})
			if i < len(stmt.Separators) {
				items = append(items, parser.PrintItem{Sep: stmt.Separators[i]})
			}
		}
	}
	newline := len(items) == 0 || items[len(items)-1].Sep == ""

	// WRITE #n, a, b: values separated by commas, strings in quotes.
	if stmt.IsWrite {
		g.useRuntime("dbWrite")
		args := []string{g.printTarget(stmt.File)}
		for _, it := range items {
			if it.Value != nil {
				args = append(args, g.exprToGo(it.Value))
			}
		}
		g.writeLine(fmt.Sprintf("dbWrite(%s)", strings.Join(args, ", ")))
		return
	}

	// The common case -- nothing, or one piece of text, to the screen --
	// stays a plain Println so the generated Go reads the way you would
	// write it by hand.
	if stmt.File == nil && stmt.Using == nil && newline && !stmt.Printer {
		if len(items) == 0 {
			g.needImport("fmt")
			g.writeLine("fmt.Println()" + fastPrintMark)
			return
		}
		if len(items) == 1 && items[0].Value != nil {
			if printsPlainly(g.typeOf(items[0].Value), items[0].Value) {
				g.needImport("fmt")
				g.writeLine(fmt.Sprintf("fmt.Println(%s)%s", g.exprToGo(items[0].Value), fastPrintMark))
				return
			}
		}
	}

	g.useRuntime("dbPrint")
	args := []string{g.printTarget(stmt.File)}

	if stmt.Using != nil {
		// PRINT USING "pattern"; a, b: the values are laid out by the pattern.
		g.useRuntime("dbUsing")
		vals := []string{g.exprToGo(stmt.Using)}
		for _, it := range items {
			if it.Value != nil {
				vals = append(vals, g.exprToGo(it.Value))
			}
		}
		args = append(args, fmt.Sprintf("dbUsing(%s)", strings.Join(vals, ", ")))
	} else {
		// Go works out every argument of a call before making it, where
		// BASIC printed each item before working out the next. An item that
		// can tell the difference -- POS(0), CSRLIN, INKEY$ -- therefore
		// starts a new call, once what stands before it has been written.
		screen := stmt.File == nil && !stmt.Printer
		for _, it := range items {
			switch {
			case it.Sep == ",":
				args = append(args, "dbZone{}") // on to the next print zone
			case it.Sep == ";":
				// carry straight on: nothing to emit
			case it.Value != nil:
				if screen && len(args) > 1 && g.seesOutput(it.Value) {
					g.writeLine(fmt.Sprintf("dbPrint(%s)", strings.Join(args, ", ")))
					args = args[:1]
				}
				args = append(args, g.printItemToGo(it.Value))
			}
		}
	}
	if newline {
		args = append(args, "dbNewline{}")
	}
	g.writeLine(fmt.Sprintf("dbPrint(%s)", strings.Join(args, ", ")))
}

// outputBuiltins are the built-in functions whose answer depends on what
// has been printed so far, or that read the keyboard.
var outputBuiltins = map[string]bool{
	"POS": true, "CSRLIN": true, "INPUTCHARS": true, "INPUT": true, "INPUTINT": true,
	"INPUTFLOAT": true, "INKEY": true, "SLEEPKEY": true,
}

// seesOutput reports whether the value of an expression depends on what is
// on the screen: it asks where the cursor is, or reads the keyboard.
//
// A FUNCTION of the program's own is deliberately not counted, though it
// may PRINT: its output has always come before the line that calls it, and
// splitting there would also let another goroutine's PRINT into the middle
// of the line.
func (g *Generator) seesOutput(e parser.Expression) bool {
	found := false
	parser.Inspect(e, func(n parser.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *parser.FunctionLiteral:
			return false // not run here
		case *parser.Identifier:
			if g.info != nil && g.info.BuiltinValues[x] && !g.userTopLevel[strings.ToUpper(x.Value)] {
				found = outputBuiltins[strings.ToUpper(x.Value)]
			}
		case *parser.CallExpression:
			id, isName := x.Function.(*parser.Identifier)
			if !isName || x.IsIndex || x.ConvertTo != "" || g.userTopLevel[strings.ToUpper(id.Value)] {
				return true
			}
			if g.currentScope != nil {
				if sym := g.currentScope.Resolve(id.Value); sym != nil && !sym.Builtin {
					return true // a variable of that name
				}
			}
			found = outputBuiltins[strings.ToUpper(id.Value)]
		}
		return !found
	})
	return found
}

// printsPlainly reports whether fmt.Println shows a value exactly as PRINT
// should: text, whole numbers and booleans. (Fractional numbers do not --
// Go would print a million as 1e+06 -- so they go through the helper.)
func printsPlainly(t *analyzer.Type, e parser.Expression) bool {
	switch e.(type) {
	case *parser.StringLiteral, *parser.IntegerLiteral, *parser.BooleanLiteral:
		return true
	}
	if t == nil {
		return false
	}
	switch t.Kind {
	case analyzer.TypeString, analyzer.TypeInteger, analyzer.TypeLong, analyzer.TypeBoolean:
		return true
	}
	return false
}

// printItemToGo renders one value of a PRINT. TAB(n) and SPC(n) are not
// values at all but instructions to the print helper.
func (g *Generator) printItemToGo(e parser.Expression) string {
	if call, ok := e.(*parser.CallExpression); ok && len(call.Arguments) == 1 {
		if id, isName := call.Function.(*parser.Identifier); isName && !g.userTopLevel[strings.ToUpper(id.Value)] {
			switch strings.ToUpper(id.Value) {
			case "TAB":
				return "dbTab(" + g.exprToGo(call.Arguments[0]) + ")"
			case "SPC":
				return "dbSpc(" + g.exprToGo(call.Arguments[0]) + ")"
			}
		}
	}
	return g.exprToGo(e)
}

// addressOf renders the address of something INPUT or READ can fill.
func (g *Generator) addressOf(e parser.Expression) string {
	rendered := g.exprToGo(e)
	// A BYREF parameter is already a pointer: (*x) -> x
	if strings.HasPrefix(rendered, "(*") && strings.HasSuffix(rendered, ")") {
		if _, isName := e.(*parser.Identifier); isName {
			return rendered[2 : len(rendered)-1]
		}
	}
	return "&" + rendered
}

func (g *Generator) generateInput(stmt *parser.InputStatement) {
	targets := stmt.Targets
	if len(targets) == 0 && stmt.Variable != nil {
		targets = []parser.Expression{stmt.Variable}
	}
	var addrs []string
	for _, t := range targets {
		addrs = append(addrs, g.addressOf(t))
	}

	if stmt.File != nil {
		g.useRuntime("dbFileInput")
		g.writeLine(fmt.Sprintf("dbFileInput(%s, %s)", g.exprToGo(stmt.File), strings.Join(addrs, ", ")))
		g.refitFixed(targets)
		return
	}

	prompt := `""`
	if stmt.Prompt != nil {
		prompt = g.exprToGo(stmt.Prompt)
	}

	// One STRING variable: the whole line, exactly as typed. This is by far
	// the commonest INPUT and needs none of the number handling.
	if len(targets) == 1 {
		if t := g.typeOf(targets[0]); t == nil || t.Kind == analyzer.TypeString {
			if t != nil || g.info == nil {
				g.useRuntime("LineInput")
				g.writeLine(fmt.Sprintf("%s = %s", g.exprToGo(targets[0]), g.fixedTo(t, "LineInput("+prompt+")")))
				return
			}
		}
	}

	// Numbers, or several values separated by commas.
	g.useRuntime("dbInput")
	g.writeLine(fmt.Sprintf("dbInput(%s, %s)", prompt, strings.Join(addrs, ", ")))
	g.refitFixed(targets)
}

// generateLineInput emits LINE INPUT: one whole line, from the keyboard or
// from an open file.
func (g *Generator) generateLineInput(stmt *parser.LineInputStatement) {
	target := stmt.Target
	if target == nil && stmt.Var != nil {
		target = stmt.Var
	}
	if stmt.File != nil {
		g.useRuntime("dbOpen")
		g.writeLine(fmt.Sprintf("%s = %s", g.exprToGo(target), g.fixedTo(g.typeOf(target), "dbFileLine("+g.exprToGo(stmt.File)+")")))
		return
	}
	g.useRuntime("LineInput")
	prompt := `""`
	if stmt.Prompt != nil {
		prompt = g.exprToGo(stmt.Prompt)
	}
	g.writeLine(fmt.Sprintf("%s = %s", g.exprToGo(target), g.fixedTo(g.typeOf(target), "LineInput("+prompt+")")))
}

func (g *Generator) generateOpen(stmt *parser.OpenStatement) {
	g.useRuntime("dbOpen")
	mode := fmt.Sprintf("%q", stmt.Mode)
	if stmt.ModeExpr != nil {
		mode = g.exprToGo(stmt.ModeExpr) // the old form: OPEN "I", #1, name
	}
	reclen := "0"
	if stmt.RecLen != nil {
		reclen = "int(" + g.exprToGo(stmt.RecLen) + ")"
	}
	g.writeLine(fmt.Sprintf("dbOpen(%s, %s, %s, %s)", g.exprToGo(stmt.Path), mode, g.exprToGo(stmt.FileNum), reclen))
}

func (g *Generator) generateClose(stmt *parser.CloseStatement) {
	g.useRuntime("dbOpen")
	var nums []string
	for _, n := range stmt.FileNums {
		nums = append(nums, g.exprToGo(n))
	}
	g.writeLine(fmt.Sprintf("dbClose(%s)", strings.Join(nums, ", ")))
}

// --- DATA / READ / RESTORE -----------------------------------------------

// collectData gathers every DATA value in the program, in source order, and
// notes for each label how many values came before it (so RESTORE label can
// rewind to just there).
func (g *Generator) collectData() {
	parser.Inspect(g.program, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.LabelStatement:
			g.dataLabels[strings.ToUpper(s.Name)] = len(g.dataValues)
		case *parser.DataStatement:
			for _, v := range s.Values {
				g.dataValues = append(g.dataValues, g.exprToGo(v))
			}
		}
		return true
	})
}

func (g *Generator) generateRead(stmt *parser.ReadStatement) {
	g.useRuntime("dbRead")
	var addrs []string
	for _, t := range stmt.Targets {
		addrs = append(addrs, g.addressOf(t))
	}
	g.writeLine(fmt.Sprintf("dbRead(%s)", strings.Join(addrs, ", ")))
	g.refitFixed(stmt.Targets)
}

func (g *Generator) generateRestore(stmt *parser.RestoreStatement) {
	g.useRuntime("dbRead")
	pos := 0
	if stmt.Label != "" {
		pos = g.dataLabels[strings.ToUpper(stmt.Label)]
	}
	g.writeLine(fmt.Sprintf("dbDataPos = %d", pos))
}

// generateDataTable writes the program's DATA values out as one list, if
// anything READs them.
func (g *Generator) generateDataTable() {
	if !g.runtimeFuncs["dbRead"] {
		return
	}
	g.writeLine("// The program's DATA, in the order it was written")
	g.writeLine("var dbData = []interface{}{" + strings.Join(g.dataValues, ", ") + "}")
	g.writeLine("")
}

// --- INTERFACE and ENUM --------------------------------------------------

func (g *Generator) generateInterface(stmt *parser.InterfaceStatement) {
	g.writeLine(fmt.Sprintf("type %s interface {", g.toGoIdent(stmt.Name.Value)))
	g.indent++
	for _, e := range stmt.Embedded {
		g.writeLine(g.namedTypeToGo(e))
	}
	for _, set := range stmt.TypeSets {
		g.writeLine(g.typeSpecToGo(set)) // int | ~float64
	}
	for _, m := range stmt.Methods {
		sig := fmt.Sprintf("%s(%s)", g.toGoIdent(m.Name.Value), g.generateParams(m.Params))
		if rets := g.generateReturnTypes(m.ReturnTypes); rets != "" {
			sig += " " + rets
		}
		g.writeLine(sig)
	}
	g.indent--
	g.writeLine("}")
	g.writeLine("")
}

func (g *Generator) generateEnum(stmt *parser.EnumStatement) {
	name := g.toGoIdent(stmt.Name.Value)
	// Another name for int, so the members are ordinary whole numbers.
	g.writeLine(fmt.Sprintf("type %s = int", name))
	if len(stmt.Members) > 0 {
		g.writeLine("const (")
		g.indent++
		prev := ""
		for _, m := range stmt.Members {
			member := g.toGoIdent(m.Name.Value)
			switch {
			case m.Value != nil:
				g.writeLine(fmt.Sprintf("%s %s = %s", member, name, g.exprToGo(m.Value)))
			case prev == "":
				g.writeLine(fmt.Sprintf("%s %s = 0", member, name))
			default:
				g.writeLine(fmt.Sprintf("%s %s = %s + 1", member, name, prev))
			}
			prev = member
		}
		g.indent--
		g.writeLine(")")
	}
	g.writeLine("")
}

// namedTypeToGo renders a type given only by name (EMBED lines): one of the
// program's own types in its declared spelling, or a Go type as written.
func (g *Generator) namedTypeToGo(name string) string {
	if strings.Contains(name, ".") {
		return safeGoName(name)
	}
	if g.types != nil {
		if t := g.types.Lookup(name); t != nil {
			return g.toGoIdent(t.Name)
		}
	}
	return safeGoName(name)
}

// typeParamsToGo renders the type parameters of a generic routine:
// (OF T AS cmp.Ordered, U) becomes [T cmp.Ordered, U any].
func (g *Generator) typeParamsToGo(params []*parser.TypeParam) string {
	if len(params) == 0 {
		return ""
	}
	parts := make([]string, 0, len(params))
	for _, tp := range params {
		constraint := "any"
		if tp.Constraint != nil {
			switch strings.ToUpper(tp.Constraint.Name) {
			case "ANY":
			case "COMPARABLE":
				constraint = "comparable"
			default:
				constraint = g.typeSpecToGo(tp.Constraint)
			}
		}
		parts = append(parts, safeGoName(tp.Name.Value)+" "+constraint)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// withTypeParamNames runs body with a generic routine's type parameter
// names known, so `T` in a type position is emitted as written.
func (g *Generator) withTypeParamNames(params []*parser.TypeParam, body func()) {
	saved := g.typeParamNames
	g.typeParamNames = map[string]string{}
	for _, tp := range params {
		g.typeParamNames[strings.ToUpper(tp.Name.Value)] = tp.Name.Value
	}
	body()
	g.typeParamNames = saved
}

// --- calls ---------------------------------------------------------------

// calleeParams returns what is known about the parameters of the routine a
// call invokes: their types, which are BYREF, and whether the last is open-
// ended. Any of the results may be nil when the callee is Go code.
func (g *Generator) calleeParams(call *parser.CallExpression) (types []*analyzer.Type, decl []*parser.Parameter) {
	switch fn := call.Function.(type) {
	case *parser.Identifier:
		var sym *analyzer.Symbol
		if g.currentScope != nil {
			sym = g.currentScope.Resolve(fn.Value)
		}
		if sym == nil {
			return nil, nil
		}
		if sym.Type != nil && (sym.Type.Kind == analyzer.TypeFunction || sym.Type.Kind == analyzer.TypeSub) {
			types = sym.Type.ParamTypes
		}
		switch node := sym.Node.(type) {
		case *parser.SubStatement:
			decl = node.Params
		case *parser.FunctionStatement:
			decl = node.Params
		}
	case *parser.MemberExpression:
		objType := g.typeOf(fn.Object)
		if objType != nil && objType.Kind == analyzer.TypePointer {
			objType = objType.ElementType
		}
		if objType == nil || objType.Name == "" ||
			(objType.Kind != analyzer.TypeStruct && objType.Kind != analyzer.TypeExternal) {
			return nil, nil
		}
		sym := g.symbols.GlobalScope.ResolveLocal(objType.Name + "." + fn.Member.Value)
		if sym == nil || sym.Type == nil {
			return nil, nil
		}
		types = sym.Type.ParamTypes
		if node, ok := sym.Node.(*parser.MethodStatement); ok {
			decl = node.Params
		}
	}
	return types, decl
}

// argsToGo renders the arguments of a call, converting numbers to the type
// each parameter wants and passing BYREF arguments by address.
func (g *Generator) argsToGo(call *parser.CallExpression) []string {
	types, decl := g.calleeParams(call)
	args := make([]string, 0, len(call.Arguments))
	for i, arg := range call.Arguments {
		rendered := g.exprToGo(arg)
		if i < len(decl) && decl[i].ByRef {
			rendered = g.addressOf(arg)
		} else if i < len(types) {
			rendered = g.convertTo(types[i], arg, rendered)
		}
		args = append(args, rendered)
	}
	return args
}

// indexCallToGo renders scores(3) -- brackets after a list or map variable
// -- as the element access it is.
func (g *Generator) indexCallToGo(call *parser.CallExpression) string {
	out := g.exprToGo(call.Function)
	t := g.typeOf(call.Function)
	for _, arg := range call.Arguments {
		out += "[" + g.indexToGo(t, arg) + "]"
		if t != nil {
			t = t.ElementType
		}
	}
	return out
}

// --- loops with a name ----------------------------------------------------

// collectLoopLabels finds the loops of a routine that the program names --
// a label on the line before the loop, which some EXIT or CONTINUE inside
// then refers to. Go attaches such a label to the loop statement itself, so
// it is written out with the loop rather than where it stands.
func (g *Generator) collectLoopLabels(body *parser.BlockStatement) {
	g.loopUserLabel = map[parser.Statement]string{}
	g.loopLabelNames = map[string]bool{}
	g.continuedLabels = map[string]bool{}

	referenced := map[string]bool{}
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false // its loops are its own
		case *parser.ExitStatement:
			if s.Label != "" {
				referenced[strings.ToUpper(s.Label)] = true
			}
		case *parser.ContinueStatement:
			if s.Label != "" {
				referenced[strings.ToUpper(s.Label)] = true
				g.continuedLabels[strings.ToUpper(s.Label)] = true
			}
		}
		return true
	})
	if len(referenced) == 0 {
		return
	}
	parser.Inspect(body, func(n parser.Node) bool {
		if _, isLambda := n.(*parser.FunctionLiteral); isLambda {
			return false
		}
		block, ok := n.(*parser.BlockStatement)
		if !ok || block == nil {
			return true
		}
		for i := 1; i < len(block.Statements); i++ {
			label, isLabel := block.Statements[i-1].(*parser.LabelStatement)
			if !isLabel || label == nil || !referenced[strings.ToUpper(label.Name)] {
				continue
			}
			switch block.Statements[i].(type) {
			case *parser.ForStatement, *parser.ForEachStatement, *parser.WhileStatement, *parser.DoLoopStatement:
				g.loopUserLabel[block.Statements[i]] = label.Name
				g.loopLabelNames[strings.ToUpper(label.Name)] = true
			}
		}
		return true
	})
}

// --- literals with a written-out type --------------------------------------

// compositeLiteralToGo renders MAP OF K TO V{...}, [3]T{...}, a literal of
// a generic type or of a struct with no name.
func (g *Generator) compositeLiteralToGo(lit *parser.CompositeLiteral) string {
	parts := make([]string, 0, len(lit.Values))
	for i, v := range lit.Values {
		value := g.exprToGo(v)
		if i >= len(lit.Keys) || lit.Keys[i] == nil {
			parts = append(parts, value)
			continue
		}
		key := ""
		if id, isName := lit.Keys[i].(*parser.Identifier); isName && i < len(lit.KeyIsField) && lit.KeyIsField[i] {
			key = g.toGoIdent(id.Value) // a field name, not a variable
		} else {
			key = g.exprToGo(lit.Keys[i])
		}
		parts = append(parts, key+": "+value)
	}
	return g.typeSpecToGo(lit.Type) + "{" + strings.Join(parts, ", ") + "}"
}
