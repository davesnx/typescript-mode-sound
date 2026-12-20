package s06

import (
	"maps"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

type invalidation uint8

const (
	stable invalidation = iota
	uncertain
	deleted
)

type flowResult struct {
	state   invalidation
	event   string
	guarded bool
}

type analysis struct {
	*lab.Context
	calls     *effects.Calls
	receiver  *ast.Symbol
	narrowed  *checker.Type
	name      string
	scope     *ast.Node
	aliases   map[*ast.Symbol]bool
	callbacks map[*ast.Symbol]*ast.Node
	iterators map[*ast.Symbol]*ast.Node
	active    map[*ast.Node]bool
	remaining int
	exhausted bool
	generator bool
	yielded   bool
	suspended bool
	state     invalidation
	event     string
}

func Analyze(c *lab.Context) {
	calls := &effects.Calls{Context: c}
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsAccessExpression(n) || !(ast.IsIdentifier(n.Expression()) || ast.IsPropertyAccessExpression(n.Expression())) ||
			!usesNarrowedValue(n) || n.FlowNodeData().FlowNode == nil || n.QuestionDotToken() != nil {
			return
		}
		key := propertyKey(n)
		if key == nil {
			return
		}
		prop := c.Checker.GetSymbolAtLocation(key)
		if prop == nil {
			return
		}
		declared := c.Checker.GetTypeOfSymbol(prop)
		if !declared.IsUnion() && declared.Flags()&checker.TypeFlagsUnknown == 0 {
			return
		}
		value := c.Checker.GetTypeAtLocation(n)
		if value == nil || declared == value || c.Checker.IsTypeAssignableTo(declared, value) {
			return
		}
		receiver := c.Checker.GetSymbolAtLocation(n.Expression())
		if receiver == nil {
			return
		}
		a := &analysis{
			Context: c, calls: calls, receiver: receiver, narrowed: value, name: key.Text(), scope: n,
			aliases: map[*ast.Symbol]bool{receiver: true}, callbacks: map[*ast.Symbol]*ast.Node{},
			iterators: map[*ast.Symbol]*ast.Node{}, active: map[*ast.Node]bool{}, remaining: 512,
		}
		a.outerAliases()
		if a.flow(n.FlowNodeData().FlowNode, nil, map[*ast.FlowNode]flowResult{}) && !a.exhausted {
			a.report(n)
		}
	})
}

func (a *analysis) flow(f *ast.FlowNode, reduced []*ast.FlowReduceLabelData, cache map[*ast.FlowNode]flowResult) (guarded bool) {
	if f == nil || f.Flags&(ast.FlowFlagsStart|ast.FlowFlagsUnreachable) != 0 || !a.step() {
		return false
	}
	if r, seen := cache[f]; seen {
		a.state, a.event = r.state, r.event
		return r.guarded
	}
	if f.Flags&ast.FlowFlagsShared != 0 && len(reduced) == 0 {
		defer func() {
			cache[f] = flowResult{a.state, a.event, guarded}
		}()
	}
	if f.Flags&ast.FlowFlagsCondition != 0 && a.recheck(f.Node, f.Flags&ast.FlowFlagsTrueCondition != 0) {
		if a.getter(a.scope) != nil {
			a.invalidate(uncertain, "getter may return a different value on the next read")
		}
		return true
	}
	if f.Flags&ast.FlowFlagsReduceLabel != 0 {
		return a.flow(f.Antecedent, append(reduced, f.Node.AsFlowReduceLabelData()), maps.Clone(cache))
	}
	if f.Flags&ast.FlowFlagsEffect != 0 && ast.IsBlock(f.Node) {
		return a.catchFlow(f, reduced, cache)
	}
	if f.Flags&ast.FlowFlagsLabel != 0 {
		paths := checker.GetBranchLabelAntecedents(f, reduced)
		var joined invalidation
		var event string
		found := false
		for path := paths; path != nil; path = path.Next {
			a.state, a.event = stable, ""
			guard := a.flow(path.Flow, reduced, cache)
			if path == paths && f.Flags&ast.FlowFlagsLoopLabel != 0 {
				cache[f] = flowResult{a.state, a.event, guard}
				defer delete(cache, f)
			}
			if !guard {
				continue
			}
			if !found {
				joined, event = a.state, a.event
			} else if joined != a.state {
				joined, event = uncertain, "conditional mutation"
			}
			found = true
		}
		a.state, a.event = joined, event
		return found
	}
	if !a.flow(f.Antecedent, reduced, cache) {
		return false
	}
	n := f.Node
	switch {
	case f.Flags&ast.FlowFlagsCall != 0:
		a.call(n)
	case f.Flags&ast.FlowFlagsEffect != 0:
		switch n.Kind {
		case ast.KindCallExpression:
			a.call(n)
		case ast.KindAwaitExpression, ast.KindYieldExpression:
			if a.state != deleted {
				a.invalidate(uncertain, "suspension")
			}
		case ast.KindNewExpression:
			a.invalidate(uncertain, "construction")
		case ast.KindPropertyAccessExpression:
			a.expression(n)
		}
	case f.Flags&ast.FlowFlagsAssignment != 0:
		if ast.IsVariableDeclaration(n) && n.Initializer() != nil {
			a.bind(n)
		} else if a.matches(n) && ast.IsBinaryExpression(n.Parent) {
			a.expression(n.Parent)
		} else if a.matches(n) && ast.IsDeleteExpression(n.Parent) {
			a.invalidate(deleted, "delete")
		} else if ast.IsIdentifier(n) && a.alias(n) {
			a.invalidate(stable, "")
		}
	}
	return true
}

func (a *analysis) catchFlow(f *ast.FlowNode, reduced []*ast.FlowReduceLabelData, cache map[*ast.FlowNode]flowResult) bool {
	escapes, complete := effects.BlockThrows(a.Context, f.Node)
	var joined flowResult
	for _, e := range escapes {
		if e.Site == nil || !ast.IsNodeDescendantOf(e.Site, f.Node) {
			complete = false
			break
		}
		stmt := ast.FindAncestor(e.Site, ast.IsStatement)
		if stmt == nil || stmt.FlowNodeData() == nil || stmt.FlowNodeData().FlowNode == nil {
			complete = false
			break
		}
		a.state, a.event = stable, ""
		if !a.flow(stmt.FlowNodeData().FlowNode, reduced, cache) {
			continue
		}
		a.expression(e.Site)
		if !joined.guarded {
			joined = flowResult{a.state, a.event, true}
		} else if joined.state != a.state {
			joined = flowResult{uncertain, "mutation before an exception", true}
		}
	}
	if !complete {
		guarded := a.flow(f.Antecedent, reduced, cache)
		a.invalidate(uncertain, "unresolved exception path")
		return guarded || joined.guarded
	}
	a.state, a.event = joined.state, joined.event
	return joined.guarded
}

func (a *analysis) recheck(test *ast.Node, truth bool) bool {
	test = ast.SkipParentheses(test)
	if ast.IsPrefixUnaryExpression(test) && test.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken {
		return a.recheck(test.AsPrefixUnaryExpression().Operand, !truth)
	}
	if ast.IsCallExpression(test) {
		if sig := a.Checker.GetResolvedSignature(test); sig != nil {
			if pred := a.Checker.GetTypePredicateOfSignature(sig); pred != nil {
				i := int(pred.ParameterIndex())
				return i >= 0 && i < len(test.Arguments()) && a.matches(test.Arguments()[i])
			}
		}
	}
	if ast.IsBinaryExpression(test) {
		b := test.AsBinaryExpression()
		k := b.OperatorToken.Kind
		if ast.IsEqualityOperator(k) {
			refines := func(ref, v *ast.Node) bool {
				if ast.IsTypeOfExpression(ref) {
					return ast.IsStringLiteral(v) && a.matches(ref.Expression())
				}
				return a.matches(ref) && (ast.IsLiteralExpression(v) || v.Kind == ast.KindNullKeyword ||
					v.Kind == ast.KindTrueKeyword || v.Kind == ast.KindFalseKeyword ||
					ast.IsIdentifier(v) && a.Checker.IsUndefinedSymbol(a.symbol(v)))
			}
			return refines(b.Left, b.Right) || refines(b.Right, b.Left)
		}
	}
	return truth && a.matches(test)
}

func (a *analysis) symbol(n *ast.Node) *ast.Symbol {
	if n == nil {
		return nil
	}
	return a.Checker.GetSymbolAtLocation(n)
}

func (a *analysis) alias(n *ast.Node) bool {
	if n == nil {
		return false
	}
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	return (ast.IsIdentifier(n) || ast.IsPropertyAccessExpression(n)) && a.aliases[a.symbol(n)]
}

func (a *analysis) matches(n *ast.Node) bool {
	if n == nil {
		return false
	}
	if ast.IsPropertyAccessExpression(n) {
		p := n.AsPropertyAccessExpression()
		return p.Name().Text() == a.name && a.alias(p.Expression)
	}
	if ast.IsElementAccessExpression(n) {
		p := n.AsElementAccessExpression()
		return ast.IsStringLiteral(p.ArgumentExpression) && p.ArgumentExpression.Text() == a.name && a.alias(p.Expression)
	}
	return false
}

func (a *analysis) outerAliases() {
	for symbol, depth := a.receiver, 0; symbol != nil && depth < 16; depth++ {
		decl := symbol.ValueDeclaration
		if decl == nil || !ast.IsVariableDeclaration(decl) || decl.Parent.Flags&ast.NodeFlagsConst == 0 ||
			decl.Initializer() == nil || !(ast.IsIdentifier(decl.Initializer()) || ast.IsPropertyAccessExpression(decl.Initializer())) {
			break
		}
		next := a.symbol(decl.Initializer())
		if next == nil || a.aliases[next] || a.reassigned(next) {
			break
		}
		a.aliases[next] = true
		symbol = next
	}
}

func (a *analysis) reassigned(symbol *ast.Symbol) bool {
	fn := ast.FindAncestor(a.scope, ast.IsFunctionLike)
	if fn == nil || fn.Body() == nil {
		return true
	}
	remaining := 256
	var walk ast.Visitor
	walk = func(n *ast.Node) bool {
		remaining--
		if remaining < 0 {
			return true
		}
		if ast.IsBinaryExpression(n) {
			b := n.AsBinaryExpression()
			if b.OperatorToken.Kind == ast.KindEqualsToken && ast.IsIdentifier(b.Left) && a.symbol(b.Left) == symbol {
				return true
			}
		}
		if ast.IsTypeNode(n) {
			return false
		}
		return n.ForEachChild(walk)
	}
	return walk(fn.Body())
}

func propertyKey(n *ast.Node) *ast.Node {
	if ast.IsPropertyAccessExpression(n) {
		return n.Name()
	}
	if ast.IsElementAccessExpression(n) {
		key := n.AsElementAccessExpression().ArgumentExpression
		if ast.IsStringLiteral(key) {
			return key
		}
	}
	return nil
}

func (a *analysis) getter(n *ast.Node) *ast.Node {
	key := propertyKey(n)
	if key == nil {
		return nil
	}
	sym := a.symbol(key)
	if sym == nil {
		return nil
	}
	for _, declaration := range sym.Declarations {
		if declaration.Kind == ast.KindGetAccessor {
			return declaration
		}
	}
	return nil
}

func (a *analysis) invalidate(kind invalidation, event string) {
	if kind == deleted && a.suspended {
		kind = uncertain
	}
	a.state, a.event = kind, event
}

func (a *analysis) report(n *ast.Node) {
	if a.state == deleted {
		a.Bug(n, a.event+" invalidates a narrowed property")
	} else if a.state == uncertain {
		a.Review(n, a.event+" may invalidate a narrowed property")
	}
}

func (a *analysis) step() bool {
	if a.yielded {
		return false
	}
	a.remaining--
	if a.remaining < 0 {
		if !a.exhausted {
			a.Review(a.scope, "narrowing analysis budget exhausted")
			a.exhausted = true
		}
		return false
	}
	return true
}

func (a *analysis) statement(n *ast.Node) {
	if n == nil || ast.IsFunctionLike(n) || ast.IsTypeNode(n) || !a.step() {
		return
	}
	switch n.Kind {
	case ast.KindBlock:
		for _, item := range n.AsBlock().Statements.Nodes {
			a.statement(item)
			if ast.IsReturnStatement(item) || ast.IsThrowStatement(item) || a.yielded || a.remaining < 0 {
				break
			}
		}
	case ast.KindIfStatement:
		b := n.AsIfStatement()
		a.expression(b.Expression)
		before, event := a.state, a.event
		if a.matches(guardedProperty(b.Expression)) {
			a.invalidate(stable, "")
			if a.getter(guardedProperty(b.Expression)) != nil {
				a.invalidate(uncertain, "getter may return a different value on the next read")
			}
		}
		a.statement(b.ThenStatement)
		yes, yesEvent := a.state, a.event
		a.state, a.event = before, event
		a.statement(b.ElseStatement)
		if (yes == deleted && a.state != deleted) || (a.state == deleted && yes != deleted) {
			a.invalidate(uncertain, "conditional mutation")
		} else if yes > a.state {
			a.state, a.event = yes, yesEvent
		}
	case ast.KindTryStatement:
		t := n.AsTryStatement()
		a.statement(t.TryBlock)
		if t.CatchClause != nil {
			a.statement(t.CatchClause.AsCatchClause().Block)
		}
		a.statement(t.FinallyBlock)
	case ast.KindVariableStatement:
		for _, declaration := range n.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
			a.statement(declaration)
		}
	case ast.KindVariableDeclaration:
		a.expression(n.Initializer())
		a.bind(n)
	default:
		a.expression(n)
	}
}

func (a *analysis) bind(n *ast.Node) {
	if n.Initializer() == nil || !ast.IsIdentifier(n.Name()) {
		return
	}
	symbol := a.symbol(n.Name())
	if ast.IsVarConst(n) && a.alias(n.Initializer()) {
		a.aliases[symbol] = true
	}
	if fn := a.function(n.Initializer()); fn != nil {
		a.callbacks[symbol] = fn
	}
	if ast.IsCallExpression(n.Initializer()) {
		if fn := a.function(n.Initializer().Expression()); fn != nil && fn.BodyData().AsteriskToken != nil {
			a.iterators[symbol] = fn
		}
	}
}

func (a *analysis) expression(n *ast.Node) {
	if n == nil || ast.IsTypeNode(n) || ast.IsFunctionLike(n) || !a.step() {
		return
	}
	switch n.Kind {
	case ast.KindAwaitExpression, ast.KindYieldExpression:
		a.expression(n.Expression())
		if a.state != deleted {
			a.invalidate(uncertain, "suspension")
		}
		if n.Kind == ast.KindAwaitExpression && len(a.active) != 0 {
			a.suspended = true
		}
		if n.Kind == ast.KindYieldExpression && a.generator {
			a.yielded = true
		}
	case ast.KindNewExpression:
		a.expression(n.Expression())
		for _, arg := range n.Arguments() {
			a.expression(arg)
		}
		a.invalidate(uncertain, "construction")
	case ast.KindCallExpression:
		a.expression(n.Expression())
		for _, arg := range n.Arguments() {
			a.expression(arg)
		}
		a.call(n)
	case ast.KindBinaryExpression:
		b := n.AsBinaryExpression()
		if b.OperatorToken.Kind == ast.KindEqualsToken && a.matches(b.Left) {
			a.expression(b.Right)
			rhs := a.Checker.GetTypeAtLocation(b.Right)
			if rhs != nil && rhs.Flags()&checker.TypeFlagsUndefined != 0 {
				a.invalidate(deleted, "assignment of undefined")
			} else if rhs != nil && a.Checker.IsTypeAssignableTo(rhs, a.narrowed) {
				a.invalidate(stable, "")
			} else {
				a.invalidate(uncertain, "assignment outside the narrowed type")
			}
			return
		}
		if ast.IsLogicalOrCoalescingBinaryExpression(n) {
			a.expression(b.Left)
			before, event := a.state, a.event
			a.expression(b.Right)
			if a.state == deleted {
				a.state, a.event = uncertain, "conditional mutation"
			}
			if before > a.state {
				a.state, a.event = before, event
			}
			return
		}
		a.expression(b.Left)
		a.expression(b.Right)
	case ast.KindDeleteExpression:
		if a.matches(n.Expression()) {
			a.invalidate(deleted, "delete")
		} else {
			a.expression(n.Expression())
		}
	default:
		n.ForEachChild(func(child *ast.Node) bool {
			a.expression(child)
			return a.remaining < 0
		})
	}
	if ast.IsPropertyAccessExpression(n) {
		if getter := a.getter(n); getter != nil {
			if getter.Body() != nil {
				a.invoke(getter, nil)
			}
			if a.state == stable {
				a.invalidate(uncertain, "getter read")
			}
		}
	}
}

func (a *analysis) function(n *ast.Node) *ast.Node {
	return a.calls.Resolve(n, a.callbacks)
}

func (a *analysis) call(n *ast.Node) {
	call := n.AsCallExpression()
	if ast.IsPropertyAccessExpression(call.Expression) && call.Expression.Name().Text() == "next" {
		if fn := a.iterators[a.symbol(call.Expression.Expression())]; fn != nil {
			a.invoke(fn, nil)
			if a.state == stable {
				a.invalidate(uncertain, "generator resume")
			}
			return
		}
	}
	fn := a.function(call.Expression)
	if fn == nil || fn.Body() == nil {
		a.declaredCall(n)
		return
	}
	if fn.BodyData().AsteriskToken != nil {
		a.invalidate(uncertain, "generator creation")
		return
	}
	known, conditional := false, false
	if body := fn.Body(); ast.IsBlock(body) && len(body.Statements()) == 1 {
		stmt := body.Statements()[0]
		known = ast.IsThrowStatement(stmt) && ast.IsLiteralExpression(stmt.Expression())
	}
	for i, arg := range call.Arguments.Nodes {
		fact := a.calls.Argument(fn, i)
		if a.alias(arg) {
			if fact.Unresolved {
				a.invalidate(uncertain, "call without verified effects")
				return
			}
			if fact.Timing == effects.Unused && fact.Writes[a.name] == effects.NoWrite {
				known = true
			}
			if body := fn.Body(); ast.IsBlock(body) && len(body.Statements()) == 1 && ast.IsExpressionStatement(body.Statements()[0]) &&
				i < len(fn.Parameters()) && ast.IsIdentifier(fn.Parameters()[i].Name()) {
				expr := body.Statements()[0].Expression()
				if ast.IsAssignmentExpression(expr, true) {
					b := expr.AsBinaryExpression()
					known = ast.IsPropertyAccessExpression(b.Left) && b.Left.Name().Text() == a.name &&
						ast.IsIdentifier(b.Left.Expression()) && a.symbol(b.Left.Expression()) == a.symbol(fn.Parameters()[i].Name()) &&
						ast.IsLiteralExpression(b.Right) && a.Checker.IsTypeAssignableTo(a.Checker.GetTypeAtLocation(b.Right), a.narrowed)
				}
			}
			conditional = conditional || fact.ConditionalWrite && fact.Writes[a.name] != effects.NoWrite
		}
		if fact.Timing == effects.Deferred && a.function(arg) != nil {
			known = true
		}
	}
	a.invoke(fn, call.Arguments.Nodes)
	if a.state == deleted && conditional {
		a.invalidate(uncertain, "conditional mutation")
	}
	if a.state == stable && !known {
		a.invalidate(uncertain, "call without verified effects")
	}
}

func (a *analysis) declaredCall(call *ast.Node) {
	known := false
	for i, value := range call.Arguments() {
		alias := a.alias(value)
		callback := a.function(value)
		if !alias && callback == nil {
			continue
		}
		fact := a.calls.DeclaredArgument(call, i)
		if fact.Unresolved {
			a.invalidate(uncertain, "unknown call")
			return
		}
		known = true
		if alias {
			switch fact.Writes[a.name] {
			case effects.Deletes:
				a.invalidate(deleted, "declared deletion of "+a.name)
			case effects.MayWrite:
				a.invalidate(uncertain, "declared write to "+a.name)
			}
		}
		if callback != nil && fact.Timing == effects.Immediate {
			a.invoke(callback, nil)
		}
	}
	if !known {
		a.invalidate(uncertain, "unknown call")
	}
}

func (a *analysis) invoke(fn *ast.Node, args []*ast.Node) {
	if a.active[fn] || a.remaining <= 0 {
		a.invalidate(uncertain, "recursive or unbounded call")
		return
	}
	a.active[fn] = true
	aliases := a.aliases
	callbacks := a.callbacks
	generator, yielded, suspended := a.generator, a.yielded, a.suspended
	a.generator, a.yielded, a.suspended = fn.BodyData().AsteriskToken != nil, false, false
	a.aliases, a.callbacks = maps.Clone(aliases), maps.Clone(callbacks)
	params := fn.Parameters()
	if ast.GetThisParameter(fn) != nil {
		params = params[1:]
	}
	for i, p := range params {
		if i >= len(args) || !ast.IsIdentifier(p.Name()) {
			continue
		}
		sym := a.symbol(p.Name())
		if a.alias(args[i]) {
			a.aliases[sym] = true
		}
		if callback := a.function(args[i]); callback != nil && a.calls.Argument(fn, i).Timing == effects.Immediate {
			a.callbacks[sym] = callback
		}
	}
	a.statement(fn.Body())
	a.aliases, a.callbacks = aliases, callbacks
	a.generator, a.yielded, a.suspended = generator, yielded, suspended
	delete(a.active, fn)
}

func guardedProperty(expression *ast.Node) *ast.Node {
	if ast.IsPropertyAccessExpression(expression) {
		return expression
	}
	if !ast.IsBinaryExpression(expression) {
		return nil
	}
	binary := expression.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindExclamationEqualsEqualsToken &&
		binary.OperatorToken.Kind != ast.KindExclamationEqualsToken {
		return nil
	}
	absent := func(value *ast.Node) bool {
		return ast.IsIdentifier(value) && value.Text() == "undefined" ||
			value.Kind == ast.KindNullKeyword && binary.OperatorToken.Kind == ast.KindExclamationEqualsToken
	}
	if ast.IsPropertyAccessExpression(binary.Left) && absent(binary.Right) {
		return binary.Left
	}
	if ast.IsPropertyAccessExpression(binary.Right) && absent(binary.Left) {
		return binary.Right
	}
	return nil
}

func usesNarrowedValue(node *ast.Node) bool {
	parent := node.Parent
	for parent != nil && ast.IsParenthesizedExpression(parent) {
		node, parent = parent, parent.Parent
	}
	if parent == nil {
		return false
	}
	if ast.IsAccessExpression(parent) {
		return parent.Expression() == node && parent.QuestionDotToken() == nil
	}
	if ast.IsCallExpression(parent) {
		return parent.QuestionDotToken() == nil
	}
	if ast.IsBinaryExpression(parent) {
		return parent.AsBinaryExpression().Right == node || !ast.IsAssignmentTarget(node) &&
			!ast.IsLogicalOrCoalescingBinaryExpression(parent) && !ast.IsEqualityOperator(parent.AsBinaryExpression().OperatorToken.Kind)
	}
	return ast.IsReturnStatement(parent) || ast.IsVariableDeclaration(parent) || ast.IsPropertyAssignment(parent) ||
		ast.IsArrowFunction(parent) || ast.IsArrayLiteralExpression(parent) || ast.IsSpreadElement(parent)
}
