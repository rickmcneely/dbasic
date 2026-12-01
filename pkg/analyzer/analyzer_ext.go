package analyzer

import (
	"strings"

	"github.com/zditech/dbasic/pkg/parser"
)

// Info is what the analyzer learned that the code generator needs and that
// does not fit in the symbol table.
type Info struct {
	// ExprTypes is the type of every expression that was analysed. The code
	// generator uses it to convert between number types where BASIC lets
	// them mix freely and Go does not.
	ExprTypes map[parser.Expression]*Type
	// BuiltinValues are the places a built-in function taking no arguments
	// was written without brackets -- RND, TIMER, DATE$ -- and so must be
	// emitted as a call.
	BuiltinValues map[*parser.Identifier]bool
}

// Info returns the analyzer's side tables.
func (a *Analyzer) Info() *Info {
	return a.info
}

// resolveName finds the symbol a name refers to.
//
// BASIC names are not case-sensitive: Total, total and TOTAL are one
// variable. Go names are, and a good deal of existing DBasic code leans on
// that (a local `view` beside a function `View`). So an exact-case match in
// any enclosing scope wins; only when there is none does the nearest
// case-insensitive match apply.
func (a *Analyzer) resolveName(name string) *Symbol {
	var nearest *Symbol
	for s := a.symbols.CurrentScope; s != nil; s = s.Parent {
		if sym := s.ResolveLocal(name); sym != nil {
			if sym.Name == name {
				return sym
			}
			if nearest == nil {
				nearest = sym
			}
		}
	}
	return nearest
}

// isPackageName reports whether a name refers to an imported package. A
// package shares its name with something else often enough -- time and the
// built-in Time, filepath and a variable called filePath -- that the import
// has to win. Only something the program declared with exactly the same
// spelling hides a package.
func (a *Analyzer) isPackageName(name string) bool {
	if a.symbols.GetImport(name) == nil {
		return false
	}
	sym := a.resolveName(name)
	return sym == nil || sym.Builtin || sym.Name != name
}

// ValidImportPath reports whether a string is fit to be a Go import path.
// The path of an IMPORT is copied into the generated Go between quotes, so
// it must not be able to close them: only the characters real import paths
// are made of are allowed.
func ValidImportPath(path string) bool {
	if path == "" || len(path) > 255 {
		return false
	}
	for _, r := range path {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._-/~+", r):
		default:
			return false
		}
	}
	return !strings.Contains(path, "..") && path[0] != '/' && path[len(path)-1] != '/'
}

// ValidModuleVersion reports whether a string is fit to be the version in
// IMPORT "path@version": a semantic version, a pseudo-version, a branch or a
// commit. It is handed to `go get` as part of one argument, so it must not
// be able to look like an option or carry anything but version characters.
func ValidModuleVersion(v string) bool {
	if v == "" || len(v) > 100 || v[0] == '-' {
		return false
	}
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._-+/", r):
		default:
			return false
		}
	}
	return !strings.Contains(v, "..")
}

// suffixBuiltins maps the classic `$` names that do not simply drop the
// dollar onto the built-in that does the job.
var suffixBuiltins = map[string]string{
	"STRING$": "StringOf",
	"DATE$":   "Date",
	"TIME$":   "Time",
	"SPACE$":  "Space",
	"INPUT$":  "Input",
}

// builtinBySuffix resolves a classic suffixed function name -- LEFT$, MID$,
// CHR$, STR$ -- to the built-in of the same name without the suffix.
func (a *Analyzer) builtinBySuffix(name string) *Symbol {
	if name == "" {
		return nil
	}
	if alias, ok := suffixBuiltins[strings.ToUpper(name)]; ok {
		if sym := a.symbols.GlobalScope.ResolveLocal(alias); sym != nil && sym.Builtin {
			return sym
		}
	}
	switch name[len(name)-1] {
	case '$', '%', '#', '!':
		if sym := a.symbols.GlobalScope.ResolveLocal(name[:len(name)-1]); sym != nil && sym.Builtin {
			return sym
		}
	}
	return nil
}

// typeToSpec writes a type back out as a type specification, for a variable
// whose type was taken from its starting value. It returns nil when the type
// is not known well enough to name (the value came from Go code we cannot
// see into), in which case the generated Go infers it instead.
func typeToSpec(t *Type) *parser.TypeSpec {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case TypeInteger, TypeLong, TypeSingle, TypeDouble, TypeString, TypeBoolean,
		TypeJSON, TypeBytes, TypeError:
		return &parser.TypeSpec{Name: t.Name}
	case TypeStruct, TypeExternal:
		if t.Name == "" {
			return nil
		}
		return &parser.TypeSpec{Name: t.Name}
	case TypePointer:
		if elem := typeToSpec(t.ElementType); elem != nil {
			return &parser.TypeSpec{IsPointer: true, ElementType: elem}
		}
	case TypeSlice, TypeArray:
		if elem := typeToSpec(t.ElementType); elem != nil {
			return &parser.TypeSpec{IsArray: true, ElementType: elem, Name: "[]" + elem.Name}
		}
	case TypeMap:
		k, v := typeToSpec(t.KeyType), typeToSpec(t.ElementType)
		if k != nil && v != nil {
			return &parser.TypeSpec{IsMap: true, KeyType: k, ElementType: v}
		}
	case TypeChannel:
		if elem := typeToSpec(t.ElementType); elem != nil {
			return &parser.TypeSpec{IsChannel: true, ElementType: elem}
		}
	}
	return nil
}

// isConstExpr reports whether an expression is a constant in the Go sense:
// number literals and CONSTs, and arithmetic on them. Go lets such a value
// take on whatever number type it is used with.
func (a *Analyzer) isConstExpr(e parser.Expression) bool {
	switch n := e.(type) {
	case *parser.IntegerLiteral, *parser.FloatLiteral:
		return true
	case *parser.Identifier:
		sym := a.resolveName(n.Value)
		return sym != nil && sym.Kind == SymConstant
	case *parser.PrefixExpression:
		return n.Operator == "-" && a.isConstExpr(n.Right)
	case *parser.InfixExpression:
		switch n.Operator {
		case "+", "-", "*", "/":
			return a.isConstExpr(n.Left) && a.isConstExpr(n.Right)
		}
	}
	return false
}

// constHasFraction reports whether a constant expression has a fractional
// part somewhere in it (1.5, or a CONST defined as one).
func (a *Analyzer) constHasFraction(e parser.Expression) bool {
	switch n := e.(type) {
	case *parser.FloatLiteral:
		return n.Value != float64(int64(n.Value))
	case *parser.Identifier:
		if sym := a.resolveName(n.Value); sym != nil && sym.Kind == SymConstant {
			if cs, ok := sym.Node.(*parser.ConstStatement); ok && cs.Value != nil {
				return a.constHasFraction(cs.Value)
			}
		}
	case *parser.PrefixExpression:
		return a.constHasFraction(n.Right)
	case *parser.InfixExpression:
		return a.constHasFraction(n.Left) || a.constHasFraction(n.Right)
	}
	return false
}

// arithmeticType is the type of `left op right` for two numbers. It follows
// exactly what the code generator will emit (convertPair): a constant takes
// the type of the value beside it -- so a BYTE plus 1 is still a BYTE and a
// Celsius times 9 still a Celsius -- unless the constant has a fraction and
// the value is a whole number, in which case both become DOUBLE. Two values
// of different types meet at the greater of the two.
func (a *Analyzer) arithmeticType(left, right parser.Expression, lt, rt *Type) *Type {
	lc, rc := a.isConstExpr(left), a.isConstExpr(right)
	switch {
	case lc && rc:
		return PromoteNumeric(lt, rt)
	case lc:
		if a.constHasFraction(left) && rt.IsInteger() {
			return DoubleType
		}
		return rt
	case rc:
		if a.constHasFraction(right) && lt.IsInteger() {
			return DoubleType
		}
		return lt
	}
	return PromoteNumeric(lt, rt)
}

// isTruthy reports whether a type may stand as a condition: a boolean, or a
// number (0 is false, anything else true), or something we cannot see into.
func isTruthy(t *Type) bool {
	return t != nil && (t.Kind == TypeBoolean || t.Kind == TypeAny || t.Kind == TypeExternal || t.IsNumeric())
}

// declareGlobalDims defines the variables a classic program DIMs at its top
// level. Those statements live inside the Main the parser built, but the
// variables belong to the whole program.
func (a *Analyzer) declareGlobalDims(body *parser.BlockStatement) {
	if body == nil {
		return
	}
	for _, st := range body.Statements {
		ds, ok := st.(*parser.DimStatement)
		if !ok || !ds.Global {
			continue
		}
		var varType *Type
		if ds.Type == nil {
			// The type comes from the starting value. Work it out quietly;
			// any real mistake in the value is reported when Main itself is
			// analysed.
			saved := len(a.errors)
			varType = a.analyzeExpression(ds.Value)
			a.errors = a.errors[:saved]
			spec := typeToSpec(varType)
			if spec == nil {
				// Cannot be named, so it cannot be declared program-wide;
				// it stays an ordinary variable of Main.
				ds.Global = false
				continue
			}
			spec.Token = ds.Token
			ds.Type = spec
		} else {
			varType = a.dimType(ds)
		}
		sym := &Symbol{Name: ds.Name.Value, Kind: SymVariable, Type: varType, Node: ds}
		if err := a.symbols.DefineGlobal(sym); err != nil {
			existing := a.symbols.GlobalScope.ResolveLocal(ds.Name.Value)
			if existing == nil || existing.Type == nil || existing.Type.Kind != varType.Kind {
				a.error(ds.Token.Line, "duplicate definition: %s (cannot rebind with different type)", ds.Name.Value)
			}
		}
	}
}

// dimType is the type of the variable a DIM with a written type declares:
// the type itself, wrapped in one list per array bound.
func (a *Analyzer) dimType(stmt *parser.DimStatement) *Type {
	t := a.resolveTypeSpec(stmt.Type)
	dims := len(stmt.Dims)
	if dims == 0 && stmt.ArraySize != nil {
		dims = 1
	}
	for i := 0; i < dims; i++ {
		t = NewSliceType(t)
	}
	return t
}

// checkLabels makes sure every GOTO and GOSUB in a routine has somewhere to
// go. Labels belong to the routine they are written in.
func (a *Analyzer) checkLabels(body *parser.BlockStatement) {
	if body == nil {
		return
	}
	labels := map[string]bool{}
	type ref struct {
		verb, label string
		line        int
	}
	var refs []ref
	parser.Inspect(body, func(n parser.Node) bool {
		switch s := n.(type) {
		case *parser.FunctionLiteral:
			return false // its labels are its own
		case *parser.LabelStatement:
			labels[strings.ToUpper(s.Name)] = true
		case *parser.GotoStatement:
			refs = append(refs, ref{"GOTO", s.Label, s.Token.Line})
		case *parser.GosubStatement:
			refs = append(refs, ref{"GOSUB", s.Label, s.Token.Line})
		case *parser.OnGotoStatement:
			verb := "ON ... GOTO"
			if s.IsGosub {
				verb = "ON ... GOSUB"
			}
			for _, l := range s.Labels {
				refs = append(refs, ref{verb, l, s.Token.Line})
			}
		case *parser.OnErrStatement:
			if s.Action == parser.OnErrGoto && s.Target != nil {
				refs = append(refs, ref{"ONERR GOTO", s.Target.Value, s.Token.Line})
			}
		}
		return true
	})
	// A GOSUB subroutine must start at the outer level of its routine: its
	// label cannot sit inside an IF or a loop.
	outer := map[string]bool{}
	for _, st := range body.Statements {
		if ls, ok := st.(*parser.LabelStatement); ok {
			outer[strings.ToUpper(ls.Name)] = true
		}
	}
	for _, r := range refs {
		key := strings.ToUpper(r.label)
		switch {
		case !labels[key]:
			a.errorWithHint(r.line, "%s %s: there is no label %s in this routine",
				"a label is a name followed by a colon on a line of its own (or a line number)",
				r.verb, r.label, r.label)
		case strings.HasSuffix(r.verb, "GOSUB") && !outer[key]:
			a.errorWithHint(r.line, "%s %s: the subroutine's label is inside an IF or a loop",
				"move the subroutine (label through RETURN) out to the end of the routine",
				r.verb, r.label)
		}
	}
}

// methodSymbol finds the method a member expression names, when the object
// is one of the program's own types. It returns nil for anything else
// (Go types, embedded methods), which simply are not checked.
func (a *Analyzer) methodSymbol(objType *Type, member string) *Symbol {
	if objType == nil {
		return nil
	}
	if objType.Kind == TypePointer && objType.ElementType != nil {
		objType = objType.ElementType
	}
	// A struct's methods, or the methods an INTERFACE declares. (A Go type
	// has a dotted name, pkg.Type, and is never found here.)
	if (objType.Kind != TypeStruct && objType.Kind != TypeExternal) || objType.Name == "" {
		return nil
	}
	return a.symbols.GlobalScope.ResolveLocal(objType.Name + "." + member)
}

// findField looks a field up in a struct type and in the program's own types
// it embeds. known is false when the answer cannot be had because the type
// embeds something from Go.
func (a *Analyzer) findField(structType *Type, name string) (field *StructField, known bool) {
	for _, f := range structType.Fields {
		if strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	known = true
	for _, emb := range structType.Embedded {
		inner := a.types.Lookup(emb)
		if inner == nil || inner.Kind != TypeStruct || inner == structType {
			known = false
			continue
		}
		if f, ok := a.findField(inner, name); f != nil {
			return f, true
		} else if !ok {
			known = false
		}
	}
	return nil, known
}

// --- the statements added for classic BASIC and for Go ------------------

func (a *Analyzer) analyzeForEachStatement(stmt *parser.ForEachStatement) {
	collType := a.analyzeExpression(stmt.Collection)

	a.symbols.EnterScope("foreach")
	defer a.symbols.ExitScope()

	keyType, valType := AnyType, AnyType
	switch collType.Kind {
	case TypeSlice, TypeArray:
		stmt.Kind = parser.EachSlice
		keyType, valType = IntegerType, collType.ElementType
	case TypeString:
		stmt.Kind = parser.EachSlice
		keyType, valType = IntegerType, StringType
	case TypeBytes:
		stmt.Kind = parser.EachSlice
		keyType, valType = IntegerType, ByteType
	case TypeMap:
		stmt.Kind = parser.EachMap
		keyType, valType = collType.KeyType, collType.ElementType
		if stmt.Key == nil {
			valType = collType.KeyType // one variable over a map is the key
		}
	case TypeJSON:
		stmt.Kind = parser.EachMap
		keyType, valType = StringType, AnyType
		if stmt.Key == nil {
			valType = StringType
		}
	case TypeChannel:
		stmt.Kind = parser.EachChannel
		valType = collType.ElementType
		if stmt.Key != nil {
			a.error(stmt.Token.Line, "FOR EACH over a channel takes one variable, not two")
		}
	case TypeInteger, TypeLong:
		stmt.Kind = parser.EachCount
		valType = IntegerType
		if stmt.Key != nil {
			a.error(stmt.Token.Line, "FOR EACH over a number takes one variable, not two")
		}
	default:
		// A Go value we cannot see into: assume it is a list.
		stmt.Kind = parser.EachSlice
		keyType = AnyType
	}
	if valType == nil {
		valType = AnyType
	}
	if keyType == nil {
		keyType = AnyType
	}

	if stmt.Key != nil {
		a.symbols.Define(&Symbol{Name: stmt.Key.Value, Kind: SymVariable, Type: keyType, Node: stmt})
	}
	a.symbols.Define(&Symbol{Name: stmt.Value.Value, Kind: SymVariable, Type: valType, Node: stmt})

	a.loopDepth++
	a.analyzeBlockStatement(stmt.Body)
	a.loopDepth--
}

func (a *Analyzer) analyzeChanSelectStatement(stmt *parser.ChanSelectStatement) {
	for _, c := range stmt.Cases {
		a.symbols.EnterScope("select")
		switch {
		case c.Recv != nil:
			chanType := a.analyzeExpression(c.Recv.Channel)
			elem := AnyType
			switch chanType.Kind {
			case TypeChannel:
				elem = chanType.ElementType
			case TypeAny, TypeExternal:
			default:
				a.error(c.Token.Line, "CASE RECEIVE source must be a channel")
			}
			if id, ok := c.Recv.Variable.(*parser.Identifier); ok && id.Value != "_" && a.resolveName(id.Value) == nil {
				// The CASE creates the variable.
				c.Recv.Declare = true
				a.symbols.Define(&Symbol{Name: id.Value, Kind: SymVariable, Type: elem, Node: c.Recv})
				if okID, isName := c.Recv.OkVar.(*parser.Identifier); isName && a.resolveName(okID.Value) == nil {
					a.symbols.Define(&Symbol{Name: okID.Value, Kind: SymVariable, Type: BooleanType, Node: c.Recv})
				}
			} else if c.Recv.Variable != nil {
				a.analyzeExpression(c.Recv.Variable)
				if c.Recv.OkVar != nil {
					a.analyzeExpression(c.Recv.OkVar)
				}
			}
		case c.Send != nil:
			a.analyzeExpression(c.Send.Value)
			chanType := a.analyzeExpression(c.Send.Channel)
			if chanType.Kind != TypeChannel && chanType.Kind != TypeAny && chanType.Kind != TypeExternal {
				a.error(c.Token.Line, "CASE SEND target must be a channel")
			}
		}
		a.analyzeBlockStatement(c.Body)
		a.symbols.ExitScope()
	}
	if stmt.Default != nil {
		a.symbols.EnterScope("select")
		a.analyzeBlockStatement(stmt.Default)
		a.symbols.ExitScope()
	}
}

func (a *Analyzer) analyzeTypeSwitchStatement(stmt *parser.TypeSwitchStatement) {
	a.analyzeExpression(stmt.Subject)
	body := func(block *parser.BlockStatement, narrowed *Type) {
		a.symbols.EnterScope("selecttype")
		if stmt.Binding != nil {
			// Inside the CASE the value has the CASE's type. Replace rather
			// than Define: the name usually exists already in an outer scope.
			a.symbols.CurrentScope.Define(&Symbol{Name: stmt.Binding.Value, Kind: SymVariable, Type: narrowed, Node: stmt})
		}
		a.analyzeBlockStatement(block)
		a.symbols.ExitScope()
	}
	for _, c := range stmt.Cases {
		narrowed := AnyType
		for _, ts := range c.Types {
			if ts == nil || ts.Name == "NIL" {
				continue
			}
			t := a.resolveTypeSpec(ts)
			if len(c.Types) == 1 {
				narrowed = t
			}
		}
		body(c.Body, narrowed)
	}
	if stmt.Default != nil {
		body(stmt.Default, AnyType)
	}
}

func (a *Analyzer) declareInterface(stmt *parser.InterfaceStatement) {
	// An interface is checked by Go, not by us: to the analyzer it is a
	// type we cannot see into, exactly like one imported from a package.
	a.types.Register(stmt.Name.Value, &Type{Kind: TypeExternal, Name: stmt.Name.Value})
}

// declareInterfaceMethods records what each method of an INTERFACE takes and
// returns, so a call through the interface is known as well as a call to a
// method of a TYPE.
func (a *Analyzer) declareInterfaceMethods(stmt *parser.InterfaceStatement) {
	for _, m := range stmt.Methods {
		var params, rets []*Type
		variadic := false
		for _, p := range m.Params {
			if p.Variadic {
				variadic = true
				break
			}
			params = append(params, a.resolveTypeSpec(p.Type))
		}
		for _, rt := range m.ReturnTypes {
			rets = append(rets, a.resolveTypeSpec(rt))
		}
		t := NewFunctionType(params, rets)
		t.Variadic = variadic
		a.symbols.DefineGlobal(&Symbol{
			Name: stmt.Name.Value + "." + m.Name.Value,
			Kind: SymFunction,
			Type: t,
		})
	}
}

func (a *Analyzer) declareEnum(stmt *parser.EnumStatement) {
	// The enum's name is another name for INTEGER, and its members are
	// integer constants.
	a.types.Register(stmt.Name.Value, &Type{Kind: TypeInteger, Name: stmt.Name.Value, GoName: "int"})
	for _, m := range stmt.Members {
		sym := &Symbol{Name: m.Name.Value, Kind: SymConstant, Type: IntegerType, Node: stmt}
		if err := a.symbols.DefineGlobal(sym); err != nil {
			a.error(m.Token.Line, "duplicate definition: %s", m.Name.Value)
		}
	}
}

func (a *Analyzer) analyzeReadStatement(stmt *parser.ReadStatement) {
	for _, t := range stmt.Targets {
		tt := a.analyzeExpression(t)
		switch tt.Kind {
		case TypeInteger, TypeLong, TypeSingle, TypeDouble, TypeString, TypeBoolean, TypeAny:
		default:
			a.error(stmt.Token.Line, "READ can fill numbers and strings, not %s", tt.String())
		}
	}
}

// convertibleTypeName returns the type a call like DOUBLE(x) or UINT16(x)
// converts to, or nil if name is not a number or string type.
func convertibleTypeName(name string) *Type {
	t := TypeFromName(name)
	if t == nil {
		return nil
	}
	if t.IsNumeric() || t.Kind == TypeString || t.Kind == TypeBoolean || t.Kind == TypeBytes {
		return t
	}
	return nil
}

// indexableKind reports whether a value of this type can be indexed, which
// is what makes `scores(3)` an element rather than a call.
func indexableKind(t *Type) bool {
	if t == nil {
		return false
	}
	switch t.Kind {
	case TypeSlice, TypeArray, TypeMap, TypeString, TypeBytes, TypeJSON:
		return true
	}
	return false
}
