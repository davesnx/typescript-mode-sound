package effects

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
)

type State uint8

const (
	none State = iota
	fulfilled
	pending
	Rejects
	Uncertain
)

type Escape struct {
	Site, Value *ast.Node
	Type        *checker.Type
	rejected    bool
}

type promise struct {
	state  State
	reason *ast.Node
	origin *ast.Node
	native bool
}

type flow struct {
	throws []Escape
	result promise
	stops  bool
}

type analysis struct {
	*lab.Context
	remaining int
	active    map[*ast.Node]bool
	caught    map[*ast.Symbol][]Escape
	callbacks map[*ast.Symbol]*ast.Node
	bindings  map[*ast.Node]*ast.Node
	inputs    map[*ast.Node][]*ast.Node
	executor  *ast.Node
	imports   bool
	typed     bool
}

func Throws(c *lab.Context, fn *ast.Node) ([]Escape, bool) {
	a := analysis{Context: c, remaining: 1024, active: map[*ast.Node]bool{fn: true}, caught: map[*ast.Symbol][]Escape{}, imports: true, typed: true}
	f := a.eval(fn.Body())
	return f.throws, a.remaining >= 0
}

func BlockThrows(c *lab.Context, block *ast.Node) ([]Escape, bool) {
	a := analysis{Context: c, remaining: 1024, active: map[*ast.Node]bool{}, caught: map[*ast.Symbol][]Escape{}, imports: true, typed: true}
	f := a.eval(block)
	return f.throws, a.remaining >= 0
}

func HasExplicitThrow(c *lab.Context, call *ast.Node) bool {
	a := analysis{Context: c, remaining: 128, active: map[*ast.Node]bool{}, caught: map[*ast.Symbol][]Escape{}, imports: true}
	fn := a.knownFunction(call.Expression())
	if fn == nil || ast.IsAsyncFunction(fn) || fn.BodyData().AsteriskToken != nil {
		return false
	}
	for _, escape := range a.invoke(fn, call.Arguments()).throws {
		if escape.Value != nil {
			return true
		}
	}
	return false
}

func Rejection(c *lab.Context, n *ast.Node, bindings map[*ast.Node]*ast.Node, inputs map[*ast.Node][]*ast.Node) (state State, origin *ast.Node, native bool) {
	a := analysis{Context: c, remaining: 128, active: map[*ast.Node]bool{}, caught: map[*ast.Symbol][]Escape{}, bindings: bindings, inputs: inputs, imports: true}
	for ast.IsVoidExpression(n) || ast.IsOuterExpression(n, ast.OEKAll) {
		n = n.Expression()
	}
	typed := a.isPromise(n)
	if !typed {
		if !ast.IsCallExpression(n) || a.Checker.GetTypeAtLocation(n).Flags()&checker.TypeFlagsVoid == 0 ||
			a.knownFunction(n.Expression()) == nil {
			return none, nil, false
		}
	}
	f := a.eval(n)
	if !typed && !f.result.native {
		return none, nil, false
	}
	if a.remaining < 0 || f.result.state == none {
		return Uncertain, nil, false
	}
	return f.result.state, f.result.origin, f.result.native
}

func DiscardedExecutor(c *lab.Context, n *ast.Node) State {
	if len(n.Arguments()) != 1 || !IsPromiseConstructor(c, n.Expression()) {
		return none
	}
	a := analysis{Context: c, remaining: 1024, active: map[*ast.Node]bool{}, caught: map[*ast.Symbol][]Escape{}, imports: true}
	fn := a.knownFunction(n.Arguments()[0])
	if fn == nil || fn.BodyData().AsteriskToken != nil {
		return none
	}
	a.executor = fn
	f := a.invoke(fn, nil)
	if ast.IsAsyncFunction(fn) {
		if a.remaining < 0 {
			return Uncertain
		}
		return f.asPromise().state
	}
	if f.result.state == Rejects && (len(f.throws) != 0 || a.remaining < 0) {
		return Uncertain
	}
	return f.result.state
}

func (a *analysis) isPromise(n *ast.Node) bool {
	t := a.Checker.GetTypeAtLocation(n)
	if t == nil {
		return false
	}
	if t.Flags()&checker.TypeFlagsUnknown != 0 && ast.IsCallExpression(n) {
		if sig := a.Checker.GetResolvedSignature(n); sig != nil {
			t = a.Checker.GetReturnTypeOfSignature(sig)
		}
	}
	if t.Flags()&checker.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if part.Symbol() != nil && part.Symbol().Name == "Promise" {
				return true
			}
		}
	}
	return t.Symbol() != nil && t.Symbol().Name == "Promise"
}

func (f *flow) add(other flow) {
	f.throws = append(f.throws, other.throws...)
	if other.result.state != none {
		if f.result.state != none && f.result != other.result {
			f.result = promise{state: Uncertain}
		} else {
			f.result = other.result
		}
	}
	f.stops = other.stops
}

func (f flow) asPromise() promise {
	if len(f.throws) != 0 {
		if f.stops && f.result.state == none && len(f.throws) == 1 && (f.throws[0].Value != nil || f.throws[0].rejected) {
			return promise{state: Rejects, reason: f.throws[0].Value, origin: f.throws[0].Site}
		}
		for _, escape := range f.throws {
			if ast.IsAwaitExpression(escape.Site) {
				return promise{state: Uncertain, origin: escape.Site}
			}
		}
		return promise{state: Uncertain}
	}
	if f.result.state == none {
		return promise{state: fulfilled}
	}
	return f.result
}

func (a *analysis) value(n *ast.Node) flow {
	f := a.eval(n)
	if n != nil && !ast.IsBlock(n) && !f.stops && f.result.state == none && a.isPromise(n) {
		f.result.state = Uncertain
	}
	return f
}

func (a *analysis) eval(n *ast.Node) flow {
	if n == nil || a.remaining < 0 || ast.IsFunctionLike(n) || ast.IsTypeNode(n) {
		return flow{}
	}
	a.remaining--
	if a.remaining < 0 {
		return flow{}
	}
	var f flow
	switch n.Kind {
	case ast.KindBlock:
		var disposals []*ast.Node
		for _, stmt := range n.AsBlock().Statements.Nodes {
			f.add(a.eval(stmt))
			if ast.IsVariableStatement(stmt) && stmt.AsVariableStatement().DeclarationList.Flags&ast.NodeFlagsUsing != 0 {
				disposals = append(disposals, stmt)
			}
			if a.remaining < 0 || f.stops {
				break
			}
		}
		if a.typed {
			for _, disposal := range slices.Backward(disposals) {
				f.throws = append(f.throws, Escape{Site: disposal})
			}
		}
	case ast.KindTryStatement:
		return a.tryStatement(n)
	case ast.KindReturnStatement:
		f = a.value(n.Expression())
		f.stops = true
		if f.result.state == none && len(f.throws) == 0 {
			f.result.state = fulfilled
			if value := n.Expression(); value != nil && a.unknownResolution(value) {
				f.result.state = Uncertain
			}
		}
	case ast.KindThrowStatement:
		value := n.Expression()
		f = a.eval(value)
		if f.stops {
			return f
		}
		f.stops = true
		f.result = promise{}
		if ast.IsIdentifier(value) {
			if incoming := a.caught[a.Checker.GetSymbolAtLocation(value)]; len(incoming) > 0 {
				for _, e := range incoming {
					f.throws = append(f.throws, Escape{Site: n, Value: e.Value, Type: e.Type})
				}
				return f
			}
		}
		f.throws = append(f.throws, Escape{Site: n, Value: value})
	case ast.KindAwaitExpression:
		f = a.value(n.Expression())
		if f.result.state == pending {
			f.stops = true
			return f
		}
		if f.result.state == Rejects || f.result.state == Uncertain {
			e := Escape{Site: n, Value: f.result.reason, rejected: f.result.state == Rejects}
			if a.typed && e.Value == nil {
				e.Type = a.Checker.GetPromiseRejectionType(a.Checker.GetTypeAtLocation(n.Expression()))
			}
			if e.Type == nil || e.Type.Flags()&checker.TypeFlagsNever == 0 {
				f.throws = append(f.throws, e)
			}
			f.stops = f.result.state == Rejects
		}
		f.result = promise{}
	case ast.KindCallExpression:
		return a.call(n)
	case ast.KindSpreadElement:
		f = a.eval(n.Expression())
		if a.typed {
			f.throws = append(f.throws, Escape{Site: n})
		}
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		if value := a.bindings[n]; value != nil {
			return flow{result: a.value(value).result}
		}
		f = a.eval(n.Expression())
		if ast.IsElementAccessExpression(n) {
			part := a.eval(n.AsElementAccessExpression().ArgumentExpression)
			f.throws = append(f.throws, part.throws...)
		}
		if a.typed {
			f.throws = append(f.throws, a.accessorErrors(n)...)
		}
	case ast.KindNewExpression:
		f = a.eval(n.Expression())
		if f.stops {
			return f
		}
		for _, arg := range n.Arguments() {
			part := a.eval(arg)
			f.throws = append(f.throws, part.throws...)
			if part.stops || a.remaining < 0 {
				f.stops = part.stops
				return f
			}
		}
		if IsPromiseConstructor(a.Context, n.Expression()) {
			f.result = a.firstSettlement(n.Arguments())
		} else if a.typed && !a.intrinsicError(n) {
			f.throws = append(f.throws, a.invocationErrors(n, nil)...)
		}
	case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindNonNullExpression, ast.KindSatisfiesExpression, ast.KindTypeAssertionExpression:
		return a.eval(n.Expression())
	case ast.KindBinaryExpression:
		b := n.AsBinaryExpression()
		f = a.eval(b.Left)
		if f.stops {
			return f
		}
		right := a.eval(b.Right)
		f.throws = append(f.throws, right.throws...)
		if a.typed && !right.stops {
			switch b.OperatorToken.Kind {
			case ast.KindSlashToken, ast.KindSlashEqualsToken, ast.KindPercentToken, ast.KindPercentEqualsToken, ast.KindAsteriskAsteriskToken, ast.KindAsteriskAsteriskEqualsToken:
				if a.Checker.GetTypeAtLocation(b.Left).Flags()&checker.TypeFlagsBigIntLike != 0 {
					f.throws = append(f.throws, Escape{Site: n})
				}
			}
		}
		if ast.IsLogicalOrCoalescingBinaryExpression(n) {
			if f.result.state != none || right.result.state == Uncertain || right.result.state == Rejects {
				f.result = promise{state: Uncertain}
			} else {
				f.result = right.result
			}
		} else {
			f.result = promise{}
			f.stops = right.stops
			if b.OperatorToken.Kind == ast.KindEqualsToken || b.OperatorToken.Kind == ast.KindCommaToken {
				f.result = right.result
			}
		}
	case ast.KindIdentifier:
		if value := a.bindings[n]; value != nil {
			return flow{result: a.value(value).result}
		}
		if !a.isPromise(n) {
			return flow{}
		}
		f.result.state = Uncertain
		sym := a.Checker.GetSymbolAtLocation(n)
		if sym != nil && sym.ValueDeclaration != nil {
			decl := sym.ValueDeclaration
			if ast.IsVariableDeclaration(decl) && decl.Initializer() != nil && decl.Parent.Flags&ast.NodeFlagsConst != 0 &&
				ast.GetSourceFileOfNode(decl) == ast.GetSourceFileOfNode(n) && !a.active[decl] {
				a.active[decl] = true
				f.result = a.value(decl.Initializer()).result
				delete(a.active, decl)
			}
		}
	case ast.KindConditionalExpression:
		b := n.AsConditionalExpression()
		f = a.eval(b.Condition)
		if f.stops {
			return f
		}
		yes, no := a.value(b.WhenTrue), a.value(b.WhenFalse)
		f.throws = append(f.throws, yes.throws...)
		f.throws = append(f.throws, no.throws...)
		f.stops = yes.stops && no.stops
		f.result = promise{}
		if yes.result.state == fulfilled && no.result.state == fulfilled {
			f.result = promise{state: fulfilled, native: yes.result.native && no.result.native}
		} else if a.isPromise(n) || yes.result.state != none || no.result.state != none {
			f.result.state = Uncertain
			f.result.native = yes.result.native && no.result.native ||
				yes.result.native && a.primitiveLiteral(b.WhenFalse) ||
				no.result.native && a.primitiveLiteral(b.WhenTrue)
		}
	case ast.KindIfStatement, ast.KindSwitchStatement, ast.KindWhileStatement,
		ast.KindDoStatement, ast.KindForStatement, ast.KindForOfStatement, ast.KindForInStatement:
		n.ForEachChild(func(child *ast.Node) bool {
			f.add(a.eval(child))
			return a.remaining < 0
		})
		f.stops = false
		if f.result.state == Rejects {
			f.result = promise{state: Uncertain}
		}
		if a.typed && ast.IsForOfStatement(n) {
			f.throws = append(f.throws, Escape{Site: n})
		}
	default:
		if a.typed && ast.IsBindingPattern(n) {
			f.throws = append(f.throws, Escape{Site: n})
		}
		n.ForEachChild(func(child *ast.Node) bool {
			part := a.eval(child)
			f.throws = append(f.throws, part.throws...)
			f.stops = part.stops
			return a.remaining < 0 || f.stops
		})
	}
	return f
}

func (a *analysis) primitiveLiteral(n *ast.Node) bool {
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	return ast.IsPrimitiveLiteralValue(n, true) || n.Kind == ast.KindNullKeyword ||
		ast.IsIdentifier(n) && a.Checker.IsUndefinedSymbol(a.Checker.GetSymbolAtLocation(n))
}

func (a *analysis) tryStatement(n *ast.Node) flow {
	t := n.AsTryStatement()
	f := a.eval(t.TryBlock)
	if len(f.throws) != 0 && t.CatchClause != nil {
		clause := t.CatchClause.AsCatchClause()
		var symbol *ast.Symbol
		if decl := clause.VariableDeclaration; decl != nil && ast.IsIdentifier(decl.Name()) {
			symbol = a.Checker.GetSymbolAtLocation(decl.Name())
			a.caught[symbol] = f.throws
		}
		handler := a.eval(clause.Block)
		delete(a.caught, symbol)
		stops := f.stops && handler.stops
		f.throws = nil
		f.add(handler)
		f.stops = stops
	}
	if t.FinallyBlock != nil && !(f.stops && f.result.state == pending && len(f.throws) == 0) {
		cleanup := a.eval(t.FinallyBlock)
		if cleanup.stops {
			return cleanup
		}
		stops := f.stops
		f.add(cleanup)
		f.stops = stops
	}
	return f
}

func NativeMethod(c *lab.Context, n *ast.Node) string {
	if !ast.IsCallExpression(n) || !ast.IsPropertyAccessExpression(n.Expression()) {
		return ""
	}
	target := n.Expression()
	if !IsPromiseConstructor(c, target.Expression()) {
		return ""
	}
	return target.Name().Text()
}

func IsPromiseConstructor(c *lab.Context, receiver *ast.Node) bool {
	if !ast.IsIdentifier(receiver) || receiver.Text() != "Promise" {
		return false
	}
	sym := c.Checker.GetSymbolAtLocation(receiver)
	return sym != nil && sym.ValueDeclaration != nil &&
		c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sym.ValueDeclaration).Path())
}

func GuardExpression(c *lab.Context, call *ast.Node) (*ast.Node, *ast.Symbol) {
	a := analysis{Context: c, remaining: 128, imports: true, active: map[*ast.Node]bool{}}
	return a.unaryReturn(call)
}

func (a *analysis) unaryReturn(call *ast.Node) (*ast.Node, *ast.Symbol) {
	fn := a.knownFunction(call.Expression())
	if fn == nil || ast.IsAsyncFunction(fn) || fn.BodyData().AsteriskToken != nil || len(fn.Parameters()) != 1 {
		return nil, nil
	}
	param := fn.Parameters()[0]
	if !ast.IsIdentifier(param.Name()) || param.AsParameterDeclaration().DotDotDotToken != nil || param.Initializer() != nil {
		return nil, nil
	}
	return returnedExpression(fn), a.Checker.GetSymbolAtLocation(param.Name())
}

func returnedExpression(fn *ast.Node) *ast.Node {
	body := fn.Body()
	if ast.IsBlock(body) {
		stmts := body.Statements()
		if len(stmts) != 1 || !ast.IsReturnStatement(stmts[0]) {
			return nil
		}
		body = stmts[0].Expression()
	}
	return body
}

func (a *analysis) unknownResolution(n *ast.Node) bool {
	t := a.Checker.GetTypeAtLocation(n)
	return t == nil || t.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsTypeParameter) != 0
}

func (a *analysis) resolve(n *ast.Node, input promise) promise {
	if input.state == none {
		input.state = Uncertain
		t := a.Checker.GetTypeAtLocation(n)
		if t != nil && t.Flags()&checker.TypeFlagsPrimitive != 0 {
			input.state = fulfilled
		}
	}
	input.native = true
	return input
}

func ExecutorThrow(c *lab.Context, n *ast.Node) *ast.Node {
	a := analysis{Context: c, remaining: 128, active: map[*ast.Node]bool{}, caught: map[*ast.Symbol][]Escape{}, imports: true}
	first := a.firstSettlement(n.Arguments())
	if first.reason != nil && ast.IsThrowStatement(first.reason.Parent) {
		return first.reason
	}
	return nil
}

func (a *analysis) firstSettlement(args []*ast.Node) promise {
	unknown := promise{state: Uncertain, native: true}
	if len(args) != 1 {
		return unknown
	}
	fn := a.knownFunction(args[0])
	if fn == nil || fn.BodyData().AsteriskToken != nil || ast.GetThisParameter(fn) != nil {
		return unknown
	}
	for _, param := range fn.Parameters() {
		if !ast.IsIdentifier(param.Name()) || param.Initializer() != nil || param.AsParameterDeclaration().DotDotDotToken != nil {
			return unknown
		}
	}
	n := fn.Body()
	if ast.IsBlock(n) {
		stmts := n.AsBlock().Statements.Nodes
		if len(stmts) == 0 {
			return unknown
		}
		if ast.IsThrowStatement(stmts[0]) && !ast.IsAsyncFunction(fn) {
			return promise{state: Rejects, native: true, reason: stmts[0].Expression()}
		}
		if !ast.IsExpressionStatement(stmts[0]) {
			return unknown
		}
		n = stmts[0].Expression()
	}
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	if !ast.IsCallExpression(n) || !ast.IsIdentifier(n.Expression()) || len(n.Arguments()) > 1 {
		return unknown
	}
	sym := a.Checker.GetSymbolAtLocation(n.Expression())
	if sym == nil || sym.ValueDeclaration == nil {
		return unknown
	}
	var value *ast.Node
	var result promise
	if len(n.Arguments()) == 1 {
		value = n.Arguments()[0]
		if ast.IsSpreadElement(value) {
			return unknown
		}
		a.active[fn] = true
		f := a.value(value)
		delete(a.active, fn)
		if f.stops || len(f.throws) != 0 {
			return unknown
		}
		result = f.result
	}
	params := fn.Parameters()
	if len(params) > 1 && sym.ValueDeclaration == params[1] {
		return promise{state: Rejects, native: true, reason: value}
	}
	if len(params) > 0 && sym.ValueDeclaration == params[0] {
		if value == nil {
			return promise{state: fulfilled, native: true}
		}
		return a.resolve(value, result)
	}
	return unknown
}

func (a *analysis) combine(method string, input *ast.Node) flow {
	elements, stored := a.inputs[input]
	if ast.IsArrayLiteralExpression(input) {
		elements = input.Elements()
	} else if !stored {
		f := a.eval(input)
		f.result = promise{state: Uncertain, native: true}
		return f
	}
	var f flow
	var rejected promise
	var success, unknown, waiting, spread bool
	for _, elem := range elements {
		part := a.eval(elem)
		if !stored {
			f.throws = append(f.throws, part.throws...)
			f.stops = part.stops
		}
		if f.stops || a.remaining < 0 {
			return f
		}
		if ast.IsSpreadElement(elem) {
			spread = true
			continue
		}
		p := a.resolve(elem, part.result)
		switch p.state {
		case Rejects:
			rejected = p
		case fulfilled:
			success = true
		case pending:
			waiting = true
		case Uncertain:
			unknown = true
		}
	}
	f.result = promise{state: Uncertain, native: true}
	if spread {
		return f
	}
	switch method {
	case "allSettled":
		f.result.state = fulfilled
		if waiting {
			f.result.state = pending
		}
	case "all":
		switch {
		case rejected.state == Rejects:
			f.result = rejected
		case !unknown && waiting:
			f.result.state = pending
		case !unknown:
			f.result.state = fulfilled
		}
	case "any":
		switch {
		case success:
			f.result.state = fulfilled
		case !unknown && waiting:
			f.result.state = pending
		case !unknown:
			f.result.state = Rejects
			f.result.reason = input
		}
	case "race":
		if !unknown {
			switch {
			case !success && rejected.state == Rejects:
				f.result = rejected
			case success && rejected.state == none:
				f.result.state = fulfilled
			case !success:
				f.result.state = pending
			}
		}
	}
	return f
}

func (a *analysis) call(n *ast.Node) flow {
	target := n.Expression()
	var f flow
	var method string
	var base promise
	if ast.IsPropertyAccessExpression(target) {
		receiver := target.Expression()
		method = target.Name().Text()
		f = a.value(receiver)
		base = f.result
		f.result = promise{}
		if a.typed {
			f.throws = append(f.throws, a.accessorErrors(target)...)
		}
	} else {
		f = a.eval(target)
	}
	if f.stops {
		return f
	}
	args := n.Arguments()
	native := NativeMethod(a.Context, n)
	switch native {
	case "all", "allSettled", "race", "any":
		if len(args) == 1 {
			return a.combine(native, ast.SkipOuterExpressions(args[0], ast.OEKAll))
		}
	}
	var first promise
	for i, arg := range args {
		part := a.eval(arg)
		f.throws = append(f.throws, part.throws...)
		if part.stops || a.remaining < 0 {
			f.stops = part.stops
			return f
		}
		if i == 0 {
			first = part.result
		}
	}
	if native == "reject" {
		f.result = promise{state: Rejects, native: true, origin: n}
		if len(args) > 0 {
			f.result.reason = args[0]
		}
		return f
	}
	if native == "resolve" {
		f.result = promise{state: fulfilled, native: true}
		if len(args) != 0 {
			f.result = a.resolve(args[0], first)
		}
		return f
	}
	if base.state != none && (method == "then" || method == "catch" || method == "finally") {
		f.result = a.chain(base, method, args)
		return f
	}
	if a.executor != nil && ast.IsIdentifier(target) {
		sym := a.Checker.GetSymbolAtLocation(target)
		if sym != nil && sym.ValueDeclaration != nil && ast.IsParameterDeclaration(sym.ValueDeclaration) && sym.ValueDeclaration.Parent == a.executor {
			return f
		}
	}
	if fn := a.knownFunction(target); fn != nil {
		if fn.BodyData().AsteriskToken != nil {
			return f
		}
		if a.typed && !ast.IsAsyncFunction(fn) && (ast.GetThrowsType(fn) != nil || ast.IsNodeDescendantOf(n, fn)) {
			f.throws = append(f.throws, a.invocationErrors(n, fn)...)
			if a.isPromise(n) {
				f.result.state = Uncertain
			}
			return f
		}
		called := a.invoke(fn, args)
		if ast.HasSyntacticModifier(fn, ast.ModifierFlagsAsync) {
			f.result = called.asPromise()
			f.result.native = true
		} else {
			for _, e := range called.throws {
				f.throws = append(f.throws, Escape{Site: n, Value: e.Value, Type: e.Type})
			}
			f.stops = called.stops && called.result.state == none
			if called.result.state != fulfilled || called.result.native {
				f.result = called.result
			}
		}
		if f.result.origin == nil && f.result.state == Uncertain && ast.GetSourceFileOfNode(fn) != a.File {
			f.result.origin = fn
		}
		return f
	}
	if a.typed {
		f.throws = append(f.throws, a.invocationErrors(n, nil)...)
	} else {
		f.throws = append(f.throws, Escape{Site: n})
	}
	if a.isPromise(n) {
		f.result.state = Uncertain
	}
	return f
}

func (a *analysis) accessorErrors(site *ast.Node) []Escape {
	sym := a.Checker.GetSymbolAtLocation(site)
	if sym == nil {
		return nil
	}
	var errors []Escape
	read, write := true, false
	parent := site.Parent
	if ast.IsBinaryExpression(parent) && parent.AsBinaryExpression().Left == site {
		op := parent.AsBinaryExpression().OperatorToken.Kind
		read, write = op != ast.KindEqualsToken, ast.IsAssignmentOperator(op)
	} else if ast.IsPostfixUnaryExpression(parent) || ast.IsPrefixUnaryExpression(parent) &&
		(parent.AsPrefixUnaryExpression().Operator == ast.KindPlusPlusToken || parent.AsPrefixUnaryExpression().Operator == ast.KindMinusMinusToken) {
		write = true
	}
	for _, decl := range sym.Declarations {
		if read && ast.IsGetAccessorDeclaration(decl) || write && ast.IsSetAccessorDeclaration(decl) {
			errors = append(errors, a.declarationErrors(site, decl)...)
		}
	}
	return errors
}

func (a *analysis) declarationErrors(site, decl *ast.Node) []Escape {
	if decl == nil {
		return []Escape{{Site: site}}
	}
	if native := ast.GetThrowsType(decl); native != nil {
		if native.Kind == ast.KindNeverKeyword {
			return nil
		}
		return []Escape{{Site: site, Type: a.Checker.GetTypeAtLocation(native)}}
	}
	if ast.IsFunctionLike(decl) && decl.Body() != nil && !a.active[decl] {
		if ast.IsAsyncFunction(decl) || decl.BodyData().AsteriskToken != nil {
			return nil
		}
		if ast.IsNodeDescendantOf(site, decl) {
			return []Escape{{Site: site}}
		}
		result := a.invoke(decl, nil)
		var errors []Escape
		for _, e := range result.throws {
			errors = append(errors, Escape{Site: site, Value: e.Value, Type: e.Type})
		}
		return errors
	}
	var errors []Escape
	found := false
	for _, doc := range decl.JSDoc(ast.GetSourceFileOfNode(decl)) {
		if tags := doc.AsJSDoc().Tags; tags != nil {
			for _, tag := range tags.Nodes {
				if tag.Kind != ast.KindJSDocThrowsTag {
					continue
				}
				typ := tag.AsJSDocThrowsTag().TypeExpression
				if typ == nil {
					continue
				}
				if typ.Kind == ast.KindJSDocTypeExpression {
					typ = typ.AsJSDocTypeExpression().Type
				}
				if typ == nil {
					continue
				}
				found = true
				if typ.Kind != ast.KindNeverKeyword {
					errors = append(errors, Escape{Site: site, Type: a.Checker.GetTypeAtLocation(typ)})
				}
			}
		}
	}
	if !found {
		return []Escape{{Site: site}}
	}
	return errors
}

func (a *analysis) invocationErrors(site, fallback *ast.Node) []Escape {
	sig := a.Checker.GetResolvedSignature(site)
	if ast.IsCallExpression(site) && ast.IsIdentifier(site.Expression()) && site.Expression().Text() == "Number" && len(site.Arguments()) == 1 &&
		sig != nil && sig.Declaration() != nil && a.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sig.Declaration()).Path()) &&
		a.Checker.GetTypeAtLocation(site.Arguments()[0]).Flags()&(checker.TypeFlagsStringLike|checker.TypeFlagsNumberLike|checker.TypeFlagsBooleanLike) != 0 {
		return nil
	}
	if sig != nil && ast.GetThrowsType(sig.Declaration()) != nil {
		t := a.Checker.GetThrownTypeOfSignature(sig)
		if t.Flags()&checker.TypeFlagsNever != 0 {
			return nil
		}
		return []Escape{{Site: site, Type: t}}
	}
	if ast.IsNewExpression(site) {
		if typ := a.Checker.GetTypeAtLocation(site); typ != nil && typ.Symbol() != nil {
			for _, decl := range typ.Symbol().Declarations {
				if ast.IsClassLike(decl) {
					return a.constructorErrors(site, decl)
				}
			}
		}
	}
	if sig != nil && sig.Declaration() != nil {
		decl := sig.Declaration()
		if ast.IsClassLike(decl) {
			return a.constructorErrors(site, decl)
		}
		return a.declarationErrors(site, decl)
	}
	if fallback != nil {
		return a.declarationErrors(site, fallback)
	}
	return []Escape{{Site: site}}
}

func (a *analysis) intrinsicError(n *ast.Node) bool {
	target := n.Expression()
	if !ast.IsIdentifier(target) || len(n.Arguments()) > 1 ||
		len(n.Arguments()) == 1 && !ast.IsStringLiteralLike(n.Arguments()[0]) {
		return false
	}
	switch target.Text() {
	case "Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "URIError", "EvalError":
		sym := a.Checker.GetSymbolAtLocation(target)
		return sym != nil && sym.ValueDeclaration != nil &&
			a.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sym.ValueDeclaration).Path())
	}
	return false
}

func (a *analysis) constructorErrors(site, class *ast.Node) []Escape {
	if a.active[class] || a.remaining <= 0 {
		return []Escape{{Site: site}}
	}
	a.remaining--
	a.active[class] = true
	defer delete(a.active, class)
	var errors []Escape
	for _, member := range class.Members() {
		if ast.IsPropertyDeclaration(member) && member.Initializer() != nil &&
			!ast.HasSyntacticModifier(member, ast.ModifierFlagsStatic) {
			for _, e := range a.eval(member.Initializer()).throws {
				errors = append(errors, Escape{Site: site, Value: e.Value, Type: e.Type})
			}
		}
		if ast.IsConstructorDeclaration(member) {
			return append(errors, a.declarationErrors(site, member)...)
		}
	}
	typ := a.Checker.GetTypeAtLocation(class)
	if typ != nil {
		for _, base := range a.Checker.GetBaseTypes(typ) {
			if base.Symbol() != nil {
				for _, decl := range base.Symbol().Declarations {
					if ast.IsClassLike(decl) {
						return append(errors, a.constructorErrors(site, decl)...)
					}
				}
			}
		}
	}
	return errors
}

func (a *analysis) projectModule(decl *ast.Node) *ast.SourceFile {
	a.remaining--
	if a.remaining < 0 || ast.IsTypeOnlyImportOrExportDeclaration(decl) {
		return nil
	}
	file := ast.GetSourceFileOfNode(decl)
	if ast.IsExportAssignment(decl) {
		return file
	}
	stmt := ast.FindAncestor(decl, ast.IsAnyImportOrReExport)
	if stmt == nil {
		return nil
	}
	spec := ast.GetExternalModuleName(stmt)
	if spec == nil && ast.IsExportDeclaration(stmt) {
		return file
	}
	if spec == nil || !ast.IsStringLiteralLike(spec) {
		return nil
	}
	resolved := a.Program.GetResolvedModuleFromModuleSpecifier(file, spec)
	if resolved == nil || resolved.IsExternalLibraryImport {
		return nil
	}
	target := a.Program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
	if !lab.IsProjectSource(a.Program, target) {
		return nil
	}
	return target
}

func (a *analysis) exportsFrom(file, target *ast.SourceFile) bool {
	if file == target {
		return true
	}
	if file == nil || file.Symbol == nil || a.active[file.AsNode()] {
		return false
	}
	stars := file.Symbol.Exports[ast.InternalSymbolNameExportStar]
	if stars == nil {
		return false
	}
	a.active[file.AsNode()] = true
	defer delete(a.active, file.AsNode())
	for _, decl := range stars.Declarations {
		if a.remaining <= 0 {
			break
		}
		if a.exportsFrom(a.projectModule(decl), target) {
			return true
		}
	}
	return false
}

func (a *analysis) functionSymbol(n *ast.Node) *ast.Symbol {
	var from *ast.SourceFile
	if ast.IsPropertyAccessExpression(n) {
		if !a.imports || !ast.IsIdentifier(n.Expression()) {
			return nil
		}
		ns := a.Checker.GetSymbolAtLocation(n.Expression())
		if ns == nil || len(ns.Declarations) != 1 || !ast.IsNamespaceImport(ns.Declarations[0]) {
			return nil
		}
		from = a.projectModule(ns.Declarations[0])
		if from == nil {
			return nil
		}
		n = n.Name()
	}
	sym := a.Checker.GetSymbolAtLocation(n)
	for sym != nil && sym.Flags&ast.SymbolFlagsAlias != 0 {
		if !a.imports || len(sym.Declarations) != 1 {
			return nil
		}
		decl := sym.Declarations[0]
		if from != nil && !a.exportsFrom(from, ast.GetSourceFileOfNode(decl)) {
			return nil
		}
		from = a.projectModule(decl)
		if from == nil {
			return nil
		}
		sym = a.Checker.GetImmediateAliasedSymbol(sym)
	}
	if sym == nil || sym.ValueDeclaration == nil {
		return nil
	}
	file := ast.GetSourceFileOfNode(sym.ValueDeclaration)
	if from == nil && file != ast.GetSourceFileOfNode(n) || from != nil && !a.exportsFrom(from, file) {
		return nil
	}
	return sym
}

func (a *analysis) knownFunction(n *ast.Node) *ast.Node {
	for n != nil && a.remaining > 0 {
		n = ast.SkipOuterExpressions(n, ast.OEKAll)
		if ast.IsIdentifier(n) || ast.IsPropertyAccessExpression(n) {
			sym := a.functionSymbol(n)
			if sym == nil {
				return nil
			}
			n = sym.ValueDeclaration
			if a.imports && ast.IsFunctionDeclaration(n) && n.Body() == nil {
				for _, decl := range sym.Declarations {
					if ast.IsFunctionDeclaration(decl) && decl.Body() != nil && ast.GetSourceFileOfNode(n) == ast.GetSourceFileOfNode(decl) {
						n = decl
						break
					}
				}
			}
			if ast.IsExportAssignment(n) {
				a.remaining--
				n = n.Expression()
				continue
			}
			if ast.IsParameterDeclaration(n) {
				n = a.callbacks[sym]
				if n == nil {
					return nil
				}
			}
			if ast.IsVariableDeclaration(n) && ast.IsVarConst(n) {
				a.remaining--
				n = n.Initializer()
				continue
			}
		}
		if (ast.IsFunctionDeclaration(n) || ast.IsArrowFunction(n) || ast.IsFunctionExpression(n)) &&
			n.Body() != nil && !a.active[n] {
			return n
		}
		return nil
	}
	return nil
}

func (a *analysis) invoke(fn *ast.Node, args []*ast.Node) flow {
	a.active[fn] = true
	defer delete(a.active, fn)
	params := fn.Parameters()
	if ast.GetThisParameter(fn) != nil {
		params = params[1:]
	}
	var bound []*ast.Symbol
	for i, param := range params {
		if i >= len(args) || ast.IsSpreadElement(args[i]) || param.AsParameterDeclaration().DotDotDotToken != nil {
			break
		}
		if !ast.IsIdentifier(param.Name()) {
			continue
		}
		if cb := a.knownFunction(args[i]); cb != nil {
			sym := a.Checker.GetSymbolAtLocation(param.Name())
			if sym != nil {
				if a.callbacks == nil {
					a.callbacks = make(map[*ast.Symbol]*ast.Node)
				}
				a.callbacks[sym] = cb
				bound = append(bound, sym)
			}
		}
	}
	if len(bound) != 0 {
		var visit ast.Visitor
		visit = func(n *ast.Node) bool {
			a.remaining--
			if ast.IsIdentifier(n) && ast.IsAssignmentTarget(n) {
				delete(a.callbacks, a.Checker.GetSymbolAtLocation(n))
			}
			return a.remaining < 0 || n.ForEachChild(visit)
		}
		visit(fn.Body())
	}
	result := a.value(fn.Body())
	if !ast.IsBlock(fn.Body()) && result.result.state == none && !result.stops && a.unknownResolution(fn.Body()) {
		result.result.state = Uncertain
	}
	for _, sym := range bound {
		delete(a.callbacks, sym)
	}
	return result
}

func (a *analysis) chain(base promise, method string, args []*ast.Node) promise {
	if !base.native || base.state == pending || method == "catch" && base.state == fulfilled {
		return base
	}
	if base.state == Uncertain {
		if method == "finally" {
			return base
		}
		success := a.chain(promise{state: fulfilled, native: true}, method, args)
		failure := a.chain(promise{state: Rejects, native: true}, method, args)
		if success.state == fulfilled && failure.state == fulfilled {
			return success
		}
		return base
	}
	i := 0
	if method == "then" && base.state == Rejects {
		i = 1
	}
	if i >= len(args) {
		return base
	}
	handler := a.knownFunction(args[i])
	if handler == nil || handler.BodyData().AsteriskToken != nil {
		if t := a.Checker.GetTypeAtLocation(args[i]); t != nil && t.Flags()&(checker.TypeFlagsNull|checker.TypeFlagsUndefined) != 0 {
			return base
		}
		return promise{state: Uncertain, native: true}
	}
	out := a.invoke(handler, nil).asPromise()
	out.native = true
	if method == "finally" && out.state == fulfilled {
		return base
	}
	return out
}
