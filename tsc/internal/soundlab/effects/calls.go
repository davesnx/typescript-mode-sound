package effects

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

type Timing uint8

const (
	Unused Timing = iota
	Deferred
	Escapes
	Immediate
)

type Write uint8

const (
	NoWrite Write = iota
	MayWrite
	Deletes
)

type Argument struct {
	Timing           Timing
	Writes           map[string]Write
	ReturnsCallback  bool
	ConditionalWrite bool
	Unresolved       bool
}

type Calls struct {
	*lab.Context
	results  map[*ast.Node][]Argument
	unstable map[*ast.Symbol]bool
}

func (c *Calls) Resolve(n *ast.Node, args map[*ast.Symbol]*ast.Node) *ast.Node {
	a := analysis{Context: c.Context, remaining: 64, active: map[*ast.Node]bool{}, callbacks: args, imports: true}
	for n != nil && a.remaining > 0 {
		n = ast.SkipOuterExpressions(n, ast.OEKAll)
		if ast.IsIdentifier(n) {
			sym := c.Checker.GetSymbolAtLocation(n)
			if sym != nil && sym.ValueDeclaration != nil && ast.IsVariableDeclaration(sym.ValueDeclaration) && ast.IsVarConst(sym.ValueDeclaration) {
				n = sym.ValueDeclaration.Initializer()
				a.remaining--
				continue
			}
		}
		if ast.IsCallExpression(n) && n.QuestionDotToken() == nil && len(n.Arguments()) == 1 && !ast.IsSpreadElement(n.Arguments()[0]) {
			body, param := a.unaryReturn(n)
			if !c.returnsCallback(body, param) && !c.DeclaredArgument(n, 0).ReturnsCallback {
				return nil
			}
			n = n.Arguments()[0]
			a.remaining--
			continue
		}
		if ast.IsPropertyAccessExpression(n) && ast.IsIdentifier(n.Expression()) {
			receiver := c.Checker.GetSymbolAtLocation(n.Expression())
			if receiver != nil && receiver.ValueDeclaration != nil && ast.IsVariableDeclaration(receiver.ValueDeclaration) {
				n = c.member(receiver, n.Name().Text())
				a.remaining--
				if n != nil && ast.IsMethodDeclaration(n) {
					return n
				}
				continue
			}
		}
		return a.knownFunction(n)
	}
	return nil
}

func (c *Calls) returnsCallback(body *ast.Node, param *ast.Symbol) bool {
	if body == nil || param == nil {
		return false
	}
	body = ast.SkipOuterExpressions(body, ast.OEKAll)
	if ast.IsFunctionExpression(body) || ast.IsArrowFunction(body) {
		if len(body.Parameters()) != 0 || ast.IsAsyncFunction(body) || body.BodyData().AsteriskToken != nil {
			return false
		}
		call := returnedExpression(body)
		if block := body.Body(); ast.IsBlock(block) && len(block.Statements()) == 1 && ast.IsExpressionStatement(block.Statements()[0]) {
			call = block.Statements()[0].Expression()
		}
		if call == nil || !ast.IsCallExpression(call) || call.QuestionDotToken() != nil || len(call.Arguments()) != 0 {
			return false
		}
		body = call.Expression()
	}
	return ast.IsIdentifier(body) && c.Checker.GetSymbolAtLocation(body) == param
}

func (c *Calls) member(sym *ast.Symbol, name string) *ast.Node {
	decl := sym.ValueDeclaration
	if !ast.IsVarConst(decl) || decl.Initializer() == nil || ast.GetSourceFileOfNode(decl) != c.File ||
		!ast.IsObjectLiteralExpression(decl.Initializer()) || ast.HasSyntacticModifier(decl.Parent.Parent, ast.ModifierFlagsExport) {
		return nil
	}
	if c.unstable == nil {
		c.unstable = map[*ast.Symbol]bool{}
		lab.Walk(c.File.AsNode(), func(n *ast.Node) {
			if !ast.IsIdentifier(n) || n.Parent == nil || ast.IsVariableDeclaration(n.Parent) && n.Parent.Name() == n {
				return
			}
			if ast.IsPropertyAccessExpression(n.Parent) && n.Parent.Expression() == n && !ast.IsAssignmentTarget(n.Parent) && !ast.IsDeleteExpression(n.Parent.Parent) {
				return
			}
			s := c.Checker.GetSymbolAtLocation(n)
			if ast.IsShorthandPropertyAssignment(n.Parent) {
				s = c.Checker.GetShorthandAssignmentValueSymbol(n.Parent)
			}
			if s != nil && s.ValueDeclaration != nil && ast.IsVariableDeclaration(s.ValueDeclaration) {
				c.unstable[s] = true
			}
		})
	}
	if c.unstable[sym] {
		return nil
	}
	var target *ast.Node
	for _, prop := range decl.Initializer().AsObjectLiteralExpression().Properties.Nodes {
		if prop.Name() == nil || ast.IsComputedPropertyName(prop.Name()) {
			return nil
		}
		if ast.GetPropertyNameForPropertyNameNode(prop.Name()) != name {
			continue
		}
		switch prop.Kind {
		case ast.KindPropertyAssignment:
			target = prop.Initializer()
		case ast.KindMethodDeclaration:
			target = prop
		case ast.KindShorthandPropertyAssignment:
			value := c.Checker.GetShorthandAssignmentValueSymbol(prop)
			if value == nil || value.ValueDeclaration == nil {
				return nil
			}
			target = value.ValueDeclaration
			if ast.IsVariableDeclaration(target) && ast.IsVarConst(target) {
				target = target.Initializer()
			}
		default:
			return nil
		}
	}
	return target
}

func (c *Calls) Argument(fn *ast.Node, index int) Argument {
	if fn != nil && fn.Body() != nil {
		var pending []func() bool
		a := c.summary(fn, 0, &pending)
		for round := 0; len(pending) > 0; round++ {
			changed := false
			for _, propagate := range pending {
				changed = propagate() || changed
			}
			if !changed {
				break
			}
			if round == 63 {
				clear(c.results)
				return Argument{Timing: Escapes, Unresolved: true}
			}
		}
		if index < len(a) {
			return a[index]
		}
	}
	return Argument{Timing: Escapes, Unresolved: true}
}

func (c *Calls) summary(fn *ast.Node, depth int, pending *[]func() bool) []Argument {
	if cached, ok := c.results[fn]; ok {
		return cached
	}
	if depth >= 12 {
		return nil
	}
	if c.results == nil {
		c.results = map[*ast.Node][]Argument{}
	}
	params := valueParameters(fn)
	result := make([]Argument, len(params))
	c.results[fn] = result
	bySymbol := map[*ast.Symbol]*Argument{}
	for i, p := range params {
		if !ast.IsIdentifier(p.Name()) || p.AsParameterDeclaration().DotDotDotToken != nil {
			result[i].Timing = Escapes
			continue
		}
		if sym := c.Checker.GetSymbolAtLocation(p.Name()); sym != nil {
			bySymbol[sym] = &result[i]
		} else {
			result[i].Unresolved = true
		}
	}
	remaining := 768
	var visit ast.Visitor
	visit = func(n *ast.Node) bool {
		remaining--
		if remaining < 0 || ast.IsTypeNode(n) {
			return remaining < 0
		}
		if n.Flags&ast.NodeFlagsUnreachable != 0 {
			return false
		}
		if !ast.IsIdentifier(n) {
			return n.ForEachChild(visit)
		}
		sym := c.Checker.GetSymbolAtLocation(n)
		if n.Text() == "arguments" && sym != nil && c.Checker.IsArgumentsSymbol(sym) && ast.FindAncestor(n.Parent, func(owner *ast.Node) bool {
			return ast.IsFunctionLikeDeclaration(owner) && !ast.IsArrowFunction(owner)
		}) == fn {
			remaining = -1
			return true
		}
		if ast.IsShorthandPropertyAssignment(n.Parent) {
			sym = c.Checker.GetShorthandAssignmentValueSymbol(n.Parent)
		}
		arg := bySymbol[sym]
		if arg == nil {
			return false
		}
		if ast.IsAssignmentTarget(n) {
			remaining = -1
			return true
		}
		c.use(fn, n, arg, depth, pending)
		return false
	}
	for _, p := range params {
		if p.Initializer() != nil {
			visit(p.Initializer())
		}
	}
	visit(fn.Body())
	if remaining < 0 {
		for i := range result {
			result[i] = Argument{Timing: Escapes, Unresolved: true}
		}
	}
	return result
}

func (a *Argument) observe(timing Timing) {
	if a.Timing == Unused {
		a.Timing = timing
	} else if timing != Unused && timing != a.Timing {
		a.Timing = Escapes
	}
}

func (a *Argument) write(name string, effect Write) bool {
	if a.Writes == nil {
		a.Writes = map[string]Write{}
	}
	if prev := a.Writes[name]; prev == effect || prev == MayWrite {
		return false
	}
	a.Writes[name] = effect
	return true
}

func (a *Argument) forward(fact *Argument, conditional, deferred bool) bool {
	before := a.Timing
	timing := fact.Timing
	if timing == Immediate && (conditional || deferred) {
		timing = Escapes
	}
	a.observe(timing)
	changed := a.Timing != before
	if fact.Unresolved && !a.Unresolved {
		a.Unresolved, changed = true, true
	}
	for name, write := range fact.Writes {
		changed = a.write(name, write) || changed
	}
	if len(fact.Writes) != 0 && !a.ConditionalWrite && (conditional || deferred || fact.ConditionalWrite) {
		a.ConditionalWrite, changed = true, true
	}
	return changed
}

func (c *Calls) use(fn, n *ast.Node, arg *Argument, depth int, pending *[]func() bool) {
	conditional := false
	var closure *ast.Node
	for p := n.Parent; p != nil && p != fn; p = p.Parent {
		if ast.IsFunctionLike(p) {
			closure = p
		}
		switch p.Kind {
		case ast.KindIfStatement, ast.KindConditionalExpression, ast.KindForStatement, ast.KindForInStatement, ast.KindForOfStatement,
			ast.KindWhileStatement, ast.KindDoStatement, ast.KindSwitchStatement, ast.KindTryStatement, ast.KindParameter:
			conditional = true
		case ast.KindBinaryExpression:
			conditional = conditional || ast.IsLogicalOrCoalescingBinaryExpression(p)
		case ast.KindBlock:
			for _, stmt := range p.Statements() {
				if stmt.End() > n.Pos() {
					break
				}
				if ast.IsIfStatement(stmt) || ast.IsSwitchStatement(stmt) || ast.IsTryStatement(stmt) || ast.IsIterationStatement(stmt, false) {
					conditional = true
					break
				}
			}
		}
	}
	if closure != nil {
		if closure == fn.Body() || ast.IsReturnStatement(closure.Parent) {
			arg.observe(Deferred)
		} else {
			arg.observe(Escapes)
		}
		return
	}
	p := n.Parent
	if ast.IsReturnStatement(p) || n == fn.Body() {
		arg.observe(Deferred)
		return
	}
	if ast.IsPropertyAccessExpression(p) && p.Expression() == n {
		if ast.IsDeleteExpression(p.Parent) || ast.IsAssignmentTarget(p) {
			write := MayWrite
			if ast.IsDeleteExpression(p.Parent) && !conditional && !ast.IsAsyncFunction(fn) && fn.BodyData().AsteriskToken == nil {
				write = Deletes
			}
			arg.write(p.Name().Text(), write)
			arg.ConditionalWrite = arg.ConditionalWrite || conditional
			return
		}
		if ast.IsReturnStatement(p.Parent) || p == fn.Body() {
			return
		}
	}
	timing := Escapes
	if ast.IsCallExpression(p) && p.QuestionDotToken() == nil {
		if p.Expression() == n {
			timing = Immediate
		} else {
			target := c.Resolve(p.Expression(), nil)
			for i, v := range p.Arguments() {
				if ast.IsSpreadElement(v) {
					break
				}
				if v == n {
					deferred := ast.IsAsyncFunction(fn) || fn.BodyData().AsteriskToken != nil
					if target != nil && target.Body() != nil {
						args := c.summary(target, depth+1, pending)
						if i >= len(args) {
							break
						}
						*pending = append(*pending, func() bool {
							return arg.forward(&args[i], conditional, deferred)
						})
					} else {
						fact := c.DeclaredArgument(p, i)
						arg.forward(&fact, conditional, deferred)
					}
					return
				}
			}
		}
	}
	if timing == Immediate && (conditional || ast.IsAsyncFunction(fn) || fn.BodyData().AsteriskToken != nil) {
		timing = Escapes
	}
	arg.observe(timing)
}
