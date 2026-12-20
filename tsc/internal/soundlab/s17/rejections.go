package s17

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

type rejectionFacts struct {
	reasons []*checker.Type
	unknown bool
	native  bool
}

type rejectionAnalysis struct {
	ctx    *lab.Context
	active map[*ast.Node]bool
}

func InferredAsyncRejection(c *lab.Context, fn *ast.Node) *checker.Type {
	if fn == nil || !ast.IsAsyncFunction(fn) || fn.Body() == nil {
		return c.Checker.GetUnknownType()
	}
	a := rejectionAnalysis{ctx: c, active: map[*ast.Node]bool{}}
	return a.function(fn, 0).rejectionType(c)
}

func InferredCallRejection(c *lab.Context, call *ast.Node) *checker.Type {
	switch call.Expression().Name().Text() {
	case "all", "race", "allSettled":
		if effects.NativeMethod(c, call) == "" {
			return c.Checker.GetUnknownType()
		}
	}
	a := rejectionAnalysis{ctx: c, active: map[*ast.Node]bool{}}
	return a.infer(call, 0).rejectionType(c)
}

func (facts rejectionFacts) rejectionType(c *lab.Context) *checker.Type {
	if facts.unknown {
		return c.Checker.GetUnknownType()
	}
	if len(facts.reasons) == 0 {
		return c.Checker.GetNeverType()
	}
	return c.Checker.GetUnionType(facts.reasons)
}

func CheckRejectionContracts(c *lab.Context) {
	a := rejectionAnalysis{ctx: c, active: map[*ast.Node]bool{}}
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsNewExpression(n) && len(n.TypeArguments()) == 2 && effects.IsPromiseConstructor(c, n.Expression()) {
			if reason := effects.ExecutorThrow(c, n); reason != nil {
				var got rejectionFacts
				got.add(c.Checker.GetTypeAtLocation(reason))
				a.contract(n, got, c.Checker.GetTypeFromTypeNode(n.TypeArguments()[1]))
			}
		}
		if ast.IsCallExpression(n) && ast.IsPropertyAccessExpression(n.Expression()) {
			a.handler(n)
		}
		if ast.IsFunctionLike(n) && n.Body() != nil && n.Type() != nil {
			if promised := declaredError(c, n.Type()); promised != nil {
				a.contract(n, a.function(n, 0), promised)
			}
		}
		if ast.IsVariableDeclaration(n) && n.Type() != nil && n.Initializer() != nil {
			if promised := declaredError(c, n.Type()); promised != nil {
				a.assignment(n, n.Initializer(), promised)
			}
		}
		if ast.IsAssignmentExpression(n, true) && ast.IsIdentifier(n.AsBinaryExpression().Left) {
			target := n.AsBinaryExpression().Left
			sym := c.Checker.GetSymbolAtLocation(target)
			if sym != nil && sym.ValueDeclaration != nil && ast.IsVariableDeclaration(sym.ValueDeclaration) {
				if promised := declaredError(c, sym.ValueDeclaration.Type()); promised != nil {
					a.assignment(n, n.AsBinaryExpression().Right, promised)
				}
			}
		}
	})
}

func (a *rejectionAnalysis) assignment(site, expr *ast.Node, promised *checker.Type) {
	t := a.ctx.Checker.GetPromiseRejectionType(a.ctx.Checker.GetTypeAtLocation(expr))
	if t != nil && !a.ctx.Checker.IsTypeAssignableTo(t, promised) {
		return
	}
	a.contract(site, a.infer(expr, 0), promised)
}

func declaredError(c *lab.Context, n *ast.Node) *checker.Type {
	if n == nil || !ast.IsTypeReferenceNode(n) || len(n.TypeArguments()) != 2 {
		return nil
	}
	sym := c.Checker.GetSymbolAtLocation(n.AsTypeReferenceNode().TypeName)
	if sym == nil || sym.Name != "Promise" || sym.ValueDeclaration == nil ||
		!c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sym.ValueDeclaration).Path()) {
		return nil
	}
	return c.Checker.GetTypeFromTypeNode(n.TypeArguments()[1])
}

func (a *rejectionAnalysis) contract(site *ast.Node, got rejectionFacts, promised *checker.Type) {
	if promised == nil || promised.Flags()&checker.TypeFlagsUnknown != 0 {
		return
	}
	for _, reason := range got.reasons {
		if reason != nil && reason.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) == 0 &&
			!a.ctx.Checker.IsTypeAssignableTo(reason, promised) {
			a.ctx.Bug(site, "Promise rejection is outside its declared rejection type")
			return
		}
	}
	if got.unknown {
		a.ctx.Review(site, "Promise rejection type cannot be proved against its declaration")
	}
}

func (a *rejectionAnalysis) handler(call *ast.Node) {
	access := call.Expression()
	method := access.Name().Text()
	if method != "catch" && method != "then" {
		return
	}
	index := 0
	if method == "then" {
		index = 1
	}
	if len(call.Arguments()) <= index {
		return
	}
	callback := a.knownFunction(call.Arguments()[index])
	if callback == nil || len(callback.Parameters()) == 0 || callback.Parameters()[0].Type() == nil {
		return
	}
	accepted := a.ctx.Checker.GetTypeFromTypeNode(callback.Parameters()[0].Type())
	if accepted == nil || accepted.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
		return
	}
	base := a.infer(access.Expression(), 0)
	if base.native && !uncheckedCallback(a.ctx, call.Arguments()[index]) {
		return
	}
	if !base.native {
		if base.unknown || len(base.reasons) != 0 {
			a.ctx.Review(call, "rejection handler has no proved native Promise contract")
		}
		return
	}
	for _, reason := range base.reasons {
		if reason == nil || reason.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
			a.ctx.Review(call, "rejection handler parameter cannot be checked against an unknown rejection")
		} else if !a.ctx.Checker.IsTypeAssignableTo(reason, accepted) {
			a.ctx.Bug(call.Arguments()[index], "rejection handler parameter does not accept the Promise rejection")
			return
		}
	}
	if base.unknown {
		a.ctx.Review(call, "rejection handler parameter cannot be checked against an unknown rejection")
	}
}

func uncheckedCallback(c *lab.Context, n *ast.Node) bool {
	for ast.IsParenthesizedExpression(n) {
		n = n.Expression()
	}
	if !ast.IsAsExpression(n) && n.Kind != ast.KindTypeAssertionExpression {
		return false
	}
	t := c.Checker.GetTypeFromTypeNode(n.Type())
	return t != nil && t.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0
}

func (a *rejectionAnalysis) knownFunction(n *ast.Node) *ast.Node {
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	if ast.IsIdentifier(n) {
		sym := a.ctx.Checker.GetSymbolAtLocation(n)
		if sym == nil || sym.ValueDeclaration == nil || ast.GetSourceFileOfNode(sym.ValueDeclaration) != a.ctx.File {
			return nil
		}
		n = sym.ValueDeclaration
		if ast.IsVariableDeclaration(n) && ast.IsVarConst(n) && n.Initializer() != nil {
			n = ast.SkipOuterExpressions(n.Initializer(), ast.OEKAll)
		}
	}
	if ast.IsFunctionLike(n) && n.Body() != nil {
		return n
	}
	return nil
}

func (a *rejectionAnalysis) function(fn *ast.Node, depth int) rejectionFacts {
	if fn == nil || depth > 12 || a.active[fn] {
		return rejectionFacts{unknown: true}
	}
	a.active[fn] = true
	defer delete(a.active, fn)
	out := rejectionFacts{native: ast.IsAsyncFunction(fn)}
	if !ast.IsBlock(fn.Body()) {
		out.join(a.infer(fn.Body(), depth+1))
	} else {
		var visit ast.Visitor
		visit = func(n *ast.Node) bool {
			if n != fn.Body() && ast.IsFunctionLike(n) {
				return false
			}
			if ast.IsReturnStatement(n) && n.Expression() != nil {
				expr := ast.SkipOuterExpressions(n.Expression(), ast.OEKAll)
				if !ast.IsAwaitExpression(expr) || !awaitCaught(n, fn.Body()) {
					out.join(a.infer(expr, depth+1))
				}
			}
			return n.ForEachChild(visit)
		}
		visit(fn.Body())
	}
	if ast.IsAsyncFunction(fn) {
		a.addThrows(&out, fn)
	}
	return out
}

func (a *rejectionAnalysis) addThrows(out *rejectionFacts, fn *ast.Node) {
	errors, complete := effects.Throws(a.ctx, fn)
	if !complete {
		out.unknown = true
	}
	for _, e := range errors {
		t := e.Type
		if t == nil && e.Value != nil {
			t = a.ctx.Checker.GetTypeAtLocation(e.Value)
		}
		out.add(t)
	}
}

func awaitCaught(n, body *ast.Node) bool {
	for child, parent := n, n.Parent; parent != nil && parent != body; child, parent = parent, parent.Parent {
		if ast.IsTryStatement(parent) && child == parent.AsTryStatement().TryBlock &&
			parent.AsTryStatement().CatchClause != nil {
			return true
		}
	}
	return false
}

func (f *rejectionFacts) add(t *checker.Type) {
	if t == nil || t.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
		f.unknown = true
		return
	}
	f.reasons = append(f.reasons, t)
}

func (f *rejectionFacts) join(other rejectionFacts) {
	f.reasons = append(f.reasons, other.reasons...)
	f.unknown = f.unknown || other.unknown
	f.native = f.native || other.native
}

func (a *rejectionAnalysis) infer(n *ast.Node, depth int) rejectionFacts {
	if n == nil || depth > 12 {
		return rejectionFacts{unknown: true}
	}
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	if ast.IsAwaitExpression(n) {
		return a.infer(n.Expression(), depth+1)
	}
	if ast.IsIdentifier(n) {
		sym := a.ctx.Checker.GetSymbolAtLocation(n)
		if sym != nil && sym.ValueDeclaration != nil && ast.GetSourceFileOfNode(sym.ValueDeclaration) == a.ctx.File {
			decl := sym.ValueDeclaration
			if ast.IsVariableDeclaration(decl) && ast.IsVarConst(decl) && decl.Initializer() != nil && !a.active[decl] {
				a.active[decl] = true
				result := a.infer(decl.Initializer(), depth+1)
				delete(a.active, decl)
				return result
			}
		}
		return a.fromType(n)
	}
	if ast.IsConditionalExpression(n) {
		out := a.infer(n.AsConditionalExpression().WhenTrue, depth+1)
		out.join(a.infer(n.AsConditionalExpression().WhenFalse, depth+1))
		return out
	}
	if ast.IsCallExpression(n) {
		method := effects.NativeMethod(a.ctx, n)
		switch method {
		case "reject":
			out := rejectionFacts{native: true}
			if len(n.Arguments()) > 0 {
				out.add(a.ctx.Checker.GetTypeAtLocation(n.Arguments()[0]))
			} else {
				out.add(a.ctx.Checker.GetUndefinedType())
			}
			return out
		case "resolve":
			if len(n.Arguments()) > 0 && a.isPromise(n.Arguments()[0]) {
				out := a.infer(n.Arguments()[0], depth+1)
				out.native = true
				return out
			}
			if len(n.Arguments()) > 0 {
				arg := ast.SkipOuterExpressions(n.Arguments()[0], ast.OEKAll)
				if !ast.IsPrimitiveLiteralValue(arg, true) && arg.Kind != ast.KindNullKeyword {
					return rejectionFacts{native: true, unknown: true}
				}
			}
			return rejectionFacts{native: true}
		case "all", "race", "any", "allSettled":
			out := rejectionFacts{native: true}
			if len(n.Arguments()) != 1 {
				out.unknown = true
				return out
			}
			values := ast.SkipOuterExpressions(n.Arguments()[0], ast.OEKAll)
			if !ast.IsArrayLiteralExpression(values) {
				out.unknown = true
				return out
			}
			for _, value := range values.Elements() {
				if ast.IsSpreadElement(value) {
					out.unknown = true
					continue
				}
				out.join(a.infer(value, depth+1))
			}
			if method == "allSettled" {
				out.reasons = nil
			}
			if method == "any" && len(out.reasons) != 0 {
				out.reasons = nil
				out.unknown = true
			}
			return out
		}
		if ast.IsPropertyAccessExpression(n.Expression()) {
			access := n.Expression()
			name := access.Name().Text()
			if name == "then" || name == "catch" || name == "finally" {
				base := a.infer(access.Expression(), depth+1)
				if !base.native {
					base.unknown = true
					return base
				}
				if name == "catch" && len(n.Arguments()) == 0 {
					return base
				}
				if name == "catch" && len(base.reasons) == 0 && !base.unknown {
					return base
				}
				var success rejectionFacts
				for index, arg := range n.Arguments() {
					if index > 1 || index == 1 && name != "then" {
						break
					}
					handler := a.knownFunction(arg)
					if handler == nil {
						if name == "then" && index == 0 {
							success.unknown = true
						} else {
							base.unknown = true
						}
					} else {
						result := a.function(handler, depth+1)
						if !ast.IsAsyncFunction(handler) {
							a.addThrows(&result, handler)
						}
						if name == "then" && index == 0 {
							success.join(result)
						} else {
							if name == "catch" || name == "then" && index == 1 {
								base.reasons = nil
								base.unknown = false
							}
							base.join(result)
						}
					}
				}
				base.join(success)
				return base
			}
		}
		if fn := a.knownFunction(n.Expression()); fn != nil {
			if declaredError(a.ctx, fn.Type()) != nil {
				return a.fromType(n)
			}
			return a.function(fn, depth+1)
		}
	}
	return a.fromType(n)
}

func (a *rejectionAnalysis) fromType(n *ast.Node) rejectionFacts {
	value := a.ctx.Checker.GetTypeAtLocation(n)
	t := a.ctx.Checker.GetPromiseRejectionType(value)
	if t == nil || t.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
		return rejectionFacts{unknown: value == nil || value.Flags()&checker.TypeFlagsAnyOrUnknown != 0 || a.isPromise(n)}
	}
	result := rejectionFacts{native: true}
	if t.Flags()&checker.TypeFlagsNever == 0 {
		result.add(t)
	}
	return result
}

func (a *rejectionAnalysis) isPromise(n *ast.Node) bool {
	t := a.ctx.Checker.GetTypeAtLocation(n)
	if t == nil {
		return false
	}
	if t.Symbol() != nil && t.Symbol().Name == "Promise" {
		return true
	}
	if t.Flags()&checker.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if part.Symbol() != nil && part.Symbol().Name == "Promise" {
				return true
			}
		}
	}
	return false
}
