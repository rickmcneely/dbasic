package parser

import "reflect"

// Inspect walks the tree below node, calling fn for every statement and
// expression it meets, parents before children. If fn returns false the
// children of that node are skipped.
//
// It exists so that passes which only care about a few kinds of node -- "does
// this program call UCase anywhere?", "is there a GOSUB in this routine?" --
// do not each have to carry their own copy of how every statement nests.
// Those hand-written copies used to drift: a PRINT inside a lambda, or a
// builtin called from a WITH block, went unseen and the generated Go failed
// to build.
func Inspect(node Node, fn func(Node) bool) {
	if isNilNode(node) || !fn(node) {
		return
	}

	exprs := func(list []Expression) {
		for _, e := range list {
			Inspect(e, fn)
		}
	}
	block := func(b *BlockStatement) {
		if b != nil {
			Inspect(b, fn)
		}
	}
	expr := func(e Expression) {
		if e != nil {
			Inspect(e, fn)
		}
	}

	switch n := node.(type) {
	case *Program:
		for _, s := range n.Statements {
			Inspect(s, fn)
		}
	case *BlockStatement:
		for _, s := range n.Statements {
			Inspect(s, fn)
		}

	// --- statements ---
	case *DimStatement:
		exprs(n.Dims)
		if len(n.Dims) == 0 {
			expr(n.ArraySize)
		}
		exprs(n.Lowers)
		expr(n.Value)
	case *ReDimStatement:
		if len(n.Dims) > 0 {
			exprs(n.Dims)
		} else {
			expr(n.ArraySize)
		}
		exprs(n.Lowers)
	case *LetStatement:
		expr(n.Value)
	case *ConstStatement:
		expr(n.Value)
	case *AssignmentStatement:
		expr(n.Left)
		expr(n.Value)
	case *MultiAssignmentStatement:
		exprs(n.Targets)
		expr(n.Value)
		exprs(n.Values)
	case *PrintStatement:
		expr(n.File)
		expr(n.Using)
		if len(n.Items) > 0 {
			for _, it := range n.Items {
				expr(it.Value)
			}
		} else {
			exprs(n.Values)
		}
	case *InputStatement:
		expr(n.File)
		expr(n.Prompt)
		exprs(n.Targets)
	case *LineInputStatement:
		expr(n.File)
		expr(n.Prompt)
		expr(n.Target)
	case *WithStatement:
		expr(n.Receiver)
		block(n.Body)
	case *IfStatement:
		expr(n.Condition)
		block(n.Consequence)
		for _, ei := range n.ElseIfs {
			expr(ei.Condition)
			block(ei.Consequence)
		}
		block(n.Alternative)
	case *ForStatement:
		expr(n.Start)
		expr(n.End)
		expr(n.Step)
		block(n.Body)
	case *ForEachStatement:
		expr(n.Collection)
		block(n.Body)
	case *WhileStatement:
		expr(n.Condition)
		block(n.Body)
	case *DoLoopStatement:
		expr(n.Condition)
		block(n.Body)
	case *SelectStatement:
		expr(n.TestExpr)
		for _, c := range n.Cases {
			exprs(c.Values)
			for _, r := range c.Ranges {
				expr(r.Low)
				expr(r.High)
			}
			for _, cmp := range c.Compares {
				expr(cmp.Value)
			}
			block(c.Body)
		}
		block(n.Default)
	case *ChanSelectStatement:
		for _, c := range n.Cases {
			if c.Recv != nil {
				Inspect(c.Recv, fn)
			}
			if c.Send != nil {
				Inspect(c.Send, fn)
			}
			block(c.Body)
		}
		block(n.Default)
	case *TypeSwitchStatement:
		expr(n.Subject)
		for _, c := range n.Cases {
			block(c.Body)
		}
		block(n.Default)
	case *SubStatement:
		block(n.Body)
	case *FunctionStatement:
		block(n.Body)
	case *MethodStatement:
		block(n.Body)
	case *ReturnStatement:
		exprs(n.Values)
	case *SpawnStatement:
		if n.Call != nil {
			Inspect(n.Call, fn)
		}
	case *DeferStatement:
		if n.Call != nil {
			Inspect(n.Call, fn)
		}
	case *SendStatement:
		expr(n.Value)
		expr(n.Channel)
	case *ReceiveStatement:
		expr(n.Variable)
		expr(n.OkVar)
		expr(n.Channel)
	case *ExpressionStatement:
		expr(n.Expression)
	case *OnGotoStatement:
		expr(n.Selector)
	case *EventSwitchStatement:
		expr(n.Key)
	case *DataStatement:
		exprs(n.Values)
	case *ReadStatement:
		exprs(n.Targets)
	case *OpenStatement:
		expr(n.ModeExpr)
		expr(n.Path)
		expr(n.FileNum)
		expr(n.RecLen)
	case *RecordIOStatement:
		expr(n.File)
		expr(n.Pos)
		expr(n.Var)
	case *FieldStatement:
		expr(n.File)
		exprs(n.Widths)
		exprs(n.Vars)
	case *CloseStatement:
		exprs(n.FileNums)
	case *EnumStatement:
		for _, m := range n.Members {
			expr(m.Value)
		}

	// --- expressions ---
	case *JSONLiteral:
		for _, k := range n.Order {
			expr(n.Pairs[k])
		}
	case *ArrayLiteral:
		exprs(n.Elements)
	case *StructLiteral:
		for _, k := range n.Order {
			expr(n.Fields[k])
		}
		exprs(n.Elements)
	case *SliceLiteral:
		exprs(n.Elements)
	case *FunctionLiteral:
		block(n.Body)
	case *PrefixExpression:
		expr(n.Right)
	case *InfixExpression:
		expr(n.Left)
		expr(n.Right)
	case *CallExpression:
		expr(n.Function)
		exprs(n.Arguments)
	case *IndexExpression:
		expr(n.Left)
		expr(n.Index)
		expr(n.End)
		expr(n.Max)
	case *MemberExpression:
		expr(n.Object)
	case *TypeAssertionExpression:
		expr(n.Value)
	case *MakeChanExpression:
		expr(n.Size)
	case *SpreadExpression:
		expr(n.Value)
	case *ReceiveExpression:
		expr(n.Channel)
	case *AddressOfExpression:
		expr(n.Value)
	case *DereferenceExpression:
		expr(n.Value)
	case *ConvertExpression:
		expr(n.Value)
	case *CompositeLiteral:
		for i, v := range n.Values {
			// A key that is a field name is not an expression.
			if i < len(n.Keys) && !(i < len(n.KeyIsField) && n.KeyIsField[i]) {
				expr(n.Keys[i])
			}
			expr(v)
		}
	}
}

// isNilNode reports whether a Node interface holds nothing, including the
// case of a typed nil pointer (a nil *BlockStatement stored in a Node).
func isNilNode(node Node) bool {
	if node == nil {
		return true
	}
	v := reflect.ValueOf(node)
	return v.Kind() == reflect.Ptr && v.IsNil()
}
