package s17

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

func Analyze(c *lab.Context) {
	CheckRejectionContracts(c)
	owner := map[*ast.Symbol]*ast.Node{}
	var sites []*ast.Node
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsNewExpression(n) {
			switch effects.DiscardedExecutor(c, n) {
			case effects.Rejects:
				c.Bug(n.Arguments()[0], "Promise executor returns a rejecting Promise; the constructor ignores that return value")
			case effects.Uncertain:
				c.Review(n.Arguments()[0], "Promise executor may return a rejecting Promise that the constructor ignores")
			}
		}
		if ast.IsVariableDeclaration(n) && ast.IsIdentifier(n.Name()) && n.Initializer() != nil {
			if s := c.Checker.GetSymbolAtLocation(n.Name()); s != nil {
				value := ast.SkipOuterExpressions(n.Initializer(), ast.OEKAll)
				if ast.IsVarConst(n) && ast.IsIdentifier(value) {
					if decl := owner[c.Checker.GetSymbolAtLocation(value)]; decl != nil && ast.IsVarConst(decl) {
						owner[s] = decl
						return
					}
				}
				owner[s] = n
				sites = append(sites, n)
			}
		}
		if ast.IsExpressionStatement(n) || ast.IsReturnStatement(n) && n.Expression() != nil {
			sites = append(sites, n)
		}
	})
	refs := map[*ast.Node][]*ast.Node{}
	discard := map[*ast.Node]*ast.Node{}
	bindings := map[*ast.Node]*ast.Node{}
	transferred := map[*ast.Node]bool{}
	var write *ast.Node
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsExpressionStatement(n) {
			expr := n.Expression()
			if write != nil && write.Parent == n.Parent && write.End() == n.Pos() {
				b := write.Expression().AsBinaryExpression()
				if receiver := handlerReceiver(c, expr, b.Left); receiver != nil {
					bindings[receiver] = b.Right
					transferred[write] = true
				}
			}
			if ast.IsAssignmentExpression(expr, true) &&
				ast.IsIdentifier(expr.AsBinaryExpression().Left) && owner[c.Checker.GetSymbolAtLocation(expr.AsBinaryExpression().Left)] != nil {
				write = n
			}
		}
		if !ast.IsIdentifier(n) {
			return
		}
		decl := owner[c.Checker.GetSymbolAtLocation(n)]
		if decl == nil {
			return
		}
		p := n.Parent
		for ast.IsOuterExpression(p, ast.OEKAll) {
			p = p.Parent
		}
		if ast.IsVariableDeclaration(p) && ast.IsIdentifier(p.Name()) && owner[c.Checker.GetSymbolAtLocation(p.Name())] == decl {
			return
		}
		if ast.IsAssignmentExpression(p, true) && p.AsBinaryExpression().Left == n {
			if receiver := handlerReceiver(c, p.AsBinaryExpression().Right, n); receiver != nil {
				if ast.IsVariableDeclarationList(decl.Parent) && len(decl.Parent.AsVariableDeclarationList().Declarations.Nodes) == 1 {
					stmt := decl.Parent.Parent
					if ast.IsVariableStatement(stmt) && ast.IsExpressionStatement(p.Parent) && stmt.Parent == p.Parent.Parent && stmt.End() == p.Parent.Pos() {
						bindings[receiver] = decl.Initializer()
					}
				}
				return
			}
		}
		for ast.IsVoidExpression(p) || ast.IsOuterExpression(p, ast.OEKAll) {
			p = p.Parent
		}
		if ast.IsVarConst(decl) && (ast.IsExpressionStatement(p) || ast.IsReturnStatement(p) && checkReturn(c, p, nil)) {
			if discard[decl] == nil {
				discard[decl] = p.Expression()
			}
			transferred[p] = true
			return
		}
		refs[decl] = append(refs[decl], n)
	})
	inputs, joins := arrayHandoffs(c, sites, refs, bindings, transferred)
	for _, n := range sites {
		if transferred[n] {
			continue
		}
		if ast.IsReturnStatement(n) {
			checkReturn(c, n, inputs)
			continue
		}
		if ast.IsExpressionStatement(n) {
			state, origin, _ := effects.Rejection(c, n.Expression(), bindings, inputs)
			report(c, n.Expression(), state, origin)
			continue
		}
		state, origin, native := effects.Rejection(c, n.Initializer(), bindings, inputs)
		if state != effects.Rejects && state != effects.Uncertain {
			continue
		}
		if len(refs[n]) != 0 && !ast.IsVoidExpression(ast.SkipOuterExpressions(n.Initializer(), ast.OEKAll)) {
			checkHandoffs(c, n, refs[n], native, joins)
			continue
		}
		if discard[n] != nil {
			n = discard[n]
		}
		report(c, n, state, origin)
	}
}

func isHandler(property *ast.Node) bool {
	switch property.Name().Text() {
	case "catch", "then", "finally":
		return true
	}
	return false
}

func handlerReceiver(c *lab.Context, expr, left *ast.Node) *ast.Node {
	expr = ast.SkipOuterExpressions(expr, ast.OEKAll)
	if ast.IsCallExpression(expr) && ast.IsPropertyAccessExpression(expr.Expression()) && isHandler(expr.Expression()) {
		receiver := expr.Expression().Expression()
		if ast.IsIdentifier(receiver) && c.Checker.GetSymbolAtLocation(receiver) == c.Checker.GetSymbolAtLocation(left) {
			return receiver
		}
	}
	return nil
}

func handoff(c *lab.Context, ref *ast.Node) *ast.Node {
	for p, child := ref.Parent, ref; p != nil; child, p = p, p.Parent {
		switch p.Kind {
		case ast.KindVariableDeclaration:
			if p.Initializer() == child && ast.IsIdentifier(p.Name()) {
				return ref
			}
			return nil
		case ast.KindAwaitExpression:
			return ref
		case ast.KindReturnStatement:
			return p
		case ast.KindConditionalExpression:
			if child == p.AsConditionalExpression().Condition {
				return nil
			}
		case ast.KindVoidExpression, ast.KindExpressionStatement:
			if ast.IsCallExpression(ast.SkipOuterExpressions(child, ast.OEKAll)) {
				return ref
			}
			return nil
		case ast.KindArrayLiteralExpression:
			parent := p.Parent
			for ast.IsOuterExpression(parent, ast.OEKAll) {
				parent = parent.Parent
			}
			if !ast.IsCallExpression(parent) {
				return nil
			}
			for _, elem := range p.Elements() {
				if !simpleInput(c, elem) {
					return nil
				}
			}
		case ast.KindCallExpression:
			if len(p.Arguments()) != 1 || p.Arguments()[0] != child {
				return nil
			}
			method := effects.NativeMethod(c, p)
			if ast.IsArrayLiteralExpression(ast.SkipOuterExpressions(child, ast.OEKAll)) {
				if !combinator(method) {
					return nil
				}
			} else if method != "resolve" {
				return nil
			}
		case ast.KindPropertyAccessExpression:
			if p.Expression() == child && ast.IsCallExpression(p.Parent) && p.Parent.Expression() == p && isHandler(p) {
				return p.Parent
			}
			return nil
		default:
			if !ast.IsOuterExpression(p, ast.OEKAll) {
				return nil
			}
		}
	}
	return nil
}

func simpleInput(c *lab.Context, n *ast.Node) bool {
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	switch n.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword:
		return true
	case ast.KindCallExpression:
		if method := effects.NativeMethod(c, n); method == "resolve" || method == "reject" {
			return len(n.Arguments()) == 0 || len(n.Arguments()) == 1 && simpleInput(c, n.Arguments()[0])
		}
	}
	return false
}

func hasRejectionContract(c *lab.Context, expr *ast.Node) bool {
	for depth := range 12 {
		expr = ast.SkipOuterExpressions(expr, ast.OEKAll)
		if depth > 0 && ast.IsIdentifier(expr) {
			sym := c.Checker.GetSymbolAtLocation(expr)
			if sym == nil || sym.ValueDeclaration == nil {
				return false
			}
			decl := sym.ValueDeclaration
			if ast.IsParameterDeclaration(decl) {
				return declaredError(c, decl.Type()) != nil
			}
			if !ast.IsVariableDeclaration(decl) {
				return false
			}
			if declaredError(c, decl.Type()) != nil {
				return true
			}
			if !ast.IsVarConst(decl) || decl.Initializer() == nil {
				return false
			}
			expr = decl.Initializer()
			continue
		}
		if !ast.IsCallExpression(expr) {
			return false
		}
		sig := c.Checker.GetResolvedSignature(expr)
		if sig == nil || sig.Declaration() == nil || !ast.IsFunctionLike(sig.Declaration()) {
			return false
		}
		if declaredError(c, sig.Declaration().Type()) != nil {
			return true
		}
		access := expr.Expression()
		if !ast.IsPropertyAccessExpression(access) || !isHandler(access) ||
			!c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(sig.Declaration()).Path()) {
			return false
		}
		expr = access.Expression()
	}
	return false
}

func report(c *lab.Context, n *ast.Node, status effects.State, origin *ast.Node) {
	detail := ""
	if origin != nil && ast.GetSourceFileOfNode(origin) != c.File {
		file := ast.GetSourceFileOfNode(origin)
		pos := scanner.GetTokenPosOfNode(origin, file, false)
		line, col := scanner.GetECMALineAndUTF16CharacterOfPosition(file, pos)
		detail = fmt.Sprintf("; check %s:%d:%d", file.FileName(), line+1, col+1)
	} else if origin != nil && ast.IsAwaitExpression(origin) {
		call := origin.Expression()
		if ast.IsCallExpression(call) {
			target := call.Expression()
			var name string
			if ast.IsIdentifier(target) {
				name = target.Text()
			} else if ast.IsPropertyAccessExpression(target) && ast.IsIdentifier(target.Expression()) {
				name = target.Expression().Text() + "." + target.Name().Text()
			}
			pos := scanner.GetTokenPosOfNode(origin, c.File, false)
			line, _ := scanner.GetECMALineAndUTF16CharacterOfPosition(c.File, pos)
			if name != "" {
				detail = fmt.Sprintf("; check await %s() on line %d", name, line+1)
			} else {
				detail = fmt.Sprintf("; check await on line %d", line+1)
			}
		}
	}
	switch status {
	case effects.Rejects:
		c.Bug(n, "rejecting Promise has no handler or return/await handoff"+detail)
	case effects.Uncertain:
		expr := n
		if ast.IsVariableDeclaration(expr) {
			expr = expr.Initializer()
		}
		for ast.IsVoidExpression(expr) || ast.IsOuterExpression(expr, ast.OEKAll) {
			expr = expr.Expression()
		}
		if hasRejectionContract(c, expr) {
			reason := c.Checker.GetPromiseRejectionType(c.Checker.GetTypeAtLocation(expr))
			if reason != nil && reason.Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsTypeParameter) == 0 {
				if reason.Flags()&checker.TypeFlagsNever == 0 {
					c.Bug(n, "declared Promise rejection has no handler or return/await handoff"+detail)
				}
				return
			}
		}
		c.Review(n, "Promise may reject without a proved handler"+detail)
	}
}
