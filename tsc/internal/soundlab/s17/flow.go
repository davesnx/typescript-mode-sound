package s17

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

type pendingPaths uint8

const (
	next pendingPaths = 1 << iota
	forwarding
	returning
	throwing
	breaking
	continuing
	delayed
	unknown
)

func (p pendingPaths) replace(from, to pendingPaths) pendingPaths {
	if p&from == 0 {
		return p
	}
	return p&^from | to
}

type obligation struct {
	ctx                *lab.Context
	decl               *ast.Node
	events             map[*ast.Node]pendingPaths
	refs               map[*ast.Node]bool
	foreign            bool
	realmGuard         *ast.Node
	remaining          int
	ret, thrown, pause *ast.Node
}

func checkReturn(c *lab.Context, stmt *ast.Node, inputs map[*ast.Node][]*ast.Node) bool {
	o := obligation{ctx: c, decl: stmt, remaining: 1024}
	p := o.unwind(stmt, forwarding)
	if p&^forwarding == 0 {
		return false
	}
	replaced := p&^(returning|throwing) == 0
	value := ast.SkipOuterExpressions(stmt.Expression(), ast.OEKAll)
	if ast.IsCallExpression(value) || ast.IsNewExpression(value) {
		state, _, _ := effects.Rejection(c, value, nil, inputs)
		if state == effects.Rejects && replaced {
			c.Bug(value, "finally overrides this return and abandons a rejecting Promise")
		} else if state == effects.Rejects || state == effects.Uncertain {
			o.review(value, p)
		}
	}
	return replaced
}

func checkHandoffs(c *lab.Context, decl *ast.Node, refs []*ast.Node, native bool, joins map[*ast.Node][]*ast.Node) {
	o := obligation{ctx: c, decl: decl, events: make(map[*ast.Node]pendingPaths), remaining: 1024}
	if ast.IsVarConst(decl) {
		o.refs = make(map[*ast.Node]bool, len(refs))
	}
	handled := false
	for _, ref := range refs {
		if o.refs != nil {
			o.refs[ref] = true
		}
		if changesPromise(ref) {
			o.events[ref] = unknown
			continue
		}
		for _, call := range joins[ref] {
			handled = true
			o.events[call] = 0
		}
		if site := handoff(c, ref); site != nil {
			handled = true
			if ast.IsReturnStatement(site) {
				o.events[ref] = forwarding
			} else {
				o.events[site] = 0
			}
		}
	}
	if !handled {
		c.Review(decl, "Promise escapes local tracking without a proved handoff")
		return
	}
	stmt := decl.Parent.Parent
	if !ast.IsVariableStatement(stmt) || !stmt.Parent.CanHaveStatements() {
		c.Review(decl, "Promise handoff depends on control flow")
		return
	}
	paths := o.unwind(stmt.Parent, o.visit(stmt.Parent))
	if !native && paths&^forwarding == 0 && o.realmGuard != nil {
		o.foreign = true
		o.remaining = 1024
		if o.unwind(stmt.Parent, o.visit(stmt.Parent))&^forwarding != 0 {
			c.Review(decl, fmt.Sprintf("guard on line %d uses instanceof Promise and can miss a Promise from another realm", o.line(o.realmGuard)))
		}
		return
	}
	o.review(decl, paths)
}

func changesPromise(ref *ast.Node) bool {
	for ast.IsOuterExpression(ref.Parent, ast.OEKAll) {
		ref = ref.Parent
	}
	access := ref.Parent
	if !ast.IsAccessExpression(access) || access.Expression() != ref {
		return ast.IsAssignmentTarget(ref)
	}
	if !ast.IsAssignmentTarget(access) && !ast.IsDeleteExpression(access.Parent) {
		return false
	}
	name := ast.GetElementOrPropertyAccessName(access)
	if name == nil {
		return true
	}
	switch name.Text() {
	case "then", "catch", "finally", "constructor", "__proto__":
		return true
	}
	return false
}

func (o *obligation) unwind(child *ast.Node, p pendingPaths) pendingPaths {
	for parent := child.Parent; p&forwarding != 0 && parent != nil && !ast.IsFunctionLike(parent); child, parent = parent, parent.Parent {
		if ast.IsTryStatement(parent) && child != parent.AsTryStatement().FinallyBlock {
			p = o.cleanup(p, parent.AsTryStatement().FinallyBlock)
		}
	}
	return p
}

func (o *obligation) line(n *ast.Node) int {
	pos := scanner.GetTokenPosOfNode(n, o.ctx.File, false)
	l, _ := scanner.GetECMALineAndUTF16CharacterOfPosition(o.ctx.File, pos)
	return l + 1
}

func (o *obligation) review(node *ast.Node, p pendingPaths) {
	switch {
	case p&delayed != 0:
		operation := "await"
		if ast.IsYieldExpression(o.pause) {
			operation = "yield"
		}
		o.ctx.Review(node, fmt.Sprintf("%s on line %d may delay handler attachment until after the Promise rejects", operation, o.line(o.pause)))
	case p&returning != 0:
		o.ctx.Review(node, fmt.Sprintf("return on line %d may leave this Promise without a handler", o.line(o.ret)))
	case p&throwing != 0 && ast.IsCallExpression(o.thrown):
		o.ctx.Review(node, fmt.Sprintf("call on line %d may throw before this Promise gets a handler", o.line(o.thrown)))
	case p&throwing != 0:
		o.ctx.Review(node, fmt.Sprintf("throw on line %d may leave this Promise without a handler", o.line(o.thrown)))
	case p&^forwarding != 0:
		o.ctx.Review(node, "Promise handoff is not proved on every path")
	}
}

func (o *obligation) then(p pendingPaths, n *ast.Node) pendingPaths {
	if p&next == 0 {
		return p
	}
	return p&^next | o.visit(n)
}

func (o *obligation) cleanup(p pendingPaths, block *ast.Node) pendingPaths {
	if block == nil || p&^(delayed|unknown) == 0 {
		return p
	}
	return p&(delayed|unknown) | o.visit(block).replace(next, p)
}

func (o *obligation) branch(test, yes, no *ast.Node) pendingPaths {
	p := o.visit(test)
	if p&next == 0 {
		return p
	}
	switch o.guard(test, nil, test) {
	case core.TSTrue:
		return o.then(p, yes)
	case core.TSFalse:
		return o.then(p, no)
	}
	return p&^next | o.visit(yes) | o.visit(no)
}

func (o *obligation) guard(n *ast.Node, param *ast.Symbol, site *ast.Node) core.Tristate {
	o.remaining--
	if o.remaining < 0 {
		return core.TSUnknown
	}
	subject := func(x *ast.Node) bool {
		x = ast.SkipOuterExpressions(x, ast.OEKAll)
		if param != nil {
			return ast.IsIdentifier(x) && o.ctx.Checker.GetSymbolAtLocation(x) == param
		}
		return o.refs[x]
	}
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	switch n.Kind {
	case ast.KindTrueKeyword, ast.KindFalseKeyword:
		return core.BoolToTristate(n.Kind == ast.KindTrueKeyword)
	case ast.KindIdentifier:
		if subject(n) {
			return core.TSTrue
		}
	case ast.KindPrefixUnaryExpression:
		u := n.AsPrefixUnaryExpression()
		if u.Operator == ast.KindExclamationToken {
			if result := o.guard(u.Operand, param, site); !result.IsUnknown() {
				return core.BoolToTristate(result.IsFalse())
			}
		}
	case ast.KindCallExpression:
		if param == nil && len(n.Arguments()) == 1 && subject(n.Arguments()[0]) && !ast.IsOptionalChain(n) {
			if body, sym := effects.GuardExpression(o.ctx, n); body != nil && sym != nil {
				return o.guard(body, sym, n)
			}
		}
	case ast.KindBinaryExpression:
		b := n.AsBinaryExpression()
		op := b.OperatorToken.Kind
		left, right := ast.SkipOuterExpressions(b.Left, ast.OEKAll), ast.SkipOuterExpressions(b.Right, ast.OEKAll)
		if ast.IsLogicalBinaryOperator(op) {
			result := o.guard(left, param, site)
			if result.IsUnknown() || result.IsTrue() == (op == ast.KindBarBarToken) {
				return result
			}
			return o.guard(right, param, site)
		}
		if op == ast.KindInstanceOfKeyword && subject(left) && effects.IsPromiseConstructor(o.ctx, right) {
			o.realmGuard = site
			return core.BoolToTristate(!o.foreign)
		}
		if !ast.IsEqualityOperator(op) {
			return core.TSUnknown
		}
		equal := op == ast.KindEqualsEqualsEqualsToken || op == ast.KindEqualsEqualsToken
		if ast.IsTypeOfExpression(right) || subject(right) {
			left, right = right, left
		}
		if subject(left) && (right.Kind == ast.KindNullKeyword ||
			ast.IsIdentifier(right) && o.ctx.Checker.IsUndefinedSymbol(o.ctx.Checker.GetSymbolAtLocation(right))) {
			return core.BoolToTristate(!equal)
		}
		if ast.IsTypeOfExpression(left) && ast.IsStringLiteral(right) {
			x := ast.SkipOuterExpressions(left.Expression(), ast.OEKAll)
			switch {
			case subject(x):
				return core.BoolToTristate((right.Text() == "object") == equal)
			case effects.IsPromiseConstructor(o.ctx, x), ast.IsPropertyAccessExpression(x) && x.Name().Text() == "then" && subject(x.Expression()):
				return core.BoolToTristate((right.Text() == "function") == equal)
			}
		}
	}
	return core.TSUnknown
}

func (o *obligation) visit(n *ast.Node) pendingPaths {
	if n == nil || n.End() <= o.decl.End() || ast.IsFunctionLike(n) || ast.IsTypeNode(n) || ast.IsClassLike(n) {
		return next
	}
	o.remaining--
	if o.remaining < 0 {
		return unknown
	}
	switch n.Kind {
	case ast.KindIfStatement:
		b := n.AsIfStatement()
		return o.branch(b.Expression, b.ThenStatement, b.ElseStatement)
	case ast.KindConditionalExpression:
		b := n.AsConditionalExpression()
		return o.branch(b.Condition, b.WhenTrue, b.WhenFalse)
	case ast.KindReturnStatement, ast.KindThrowStatement:
		p := o.visit(n.Expression())
		if p&next == 0 {
			return p
		}
		if ast.IsReturnStatement(n) {
			o.ret = n
			return p.replace(next, returning)
		}
		o.thrown = n
		return p.replace(next, throwing)
	case ast.KindBreakStatement, ast.KindContinueStatement:
		if n.Label() != nil {
			return unknown
		}
		if ast.IsBreakStatement(n) {
			return breaking
		}
		return continuing
	case ast.KindTryStatement:
		t := n.AsTryStatement()
		ret, thrown := o.ret, o.thrown
		p := o.visit(t.TryBlock)
		if t.CatchClause != nil && p&throwing != 0 {
			o.thrown = thrown
			p = p.replace(throwing, o.visit(t.CatchClause.AsCatchClause().Block))
		}
		p = o.cleanup(p, t.FinallyBlock)
		if p&returning == 0 {
			o.ret = ret
		}
		if p&throwing == 0 {
			o.thrown = thrown
		}
		return p
	case ast.KindSwitchStatement:
		s := n.AsSwitchStatement()
		p := o.visit(s.Expression)
		if p&next == 0 {
			return p
		}
		unmatched := next
		for _, clause := range s.CaseBlock.AsCaseBlock().Clauses.Nodes {
			if ast.IsDefaultClause(clause) {
				unmatched = 0
			} else {
				p |= o.visit(clause.Expression()) &^ next
			}
			p |= next
			for _, stmt := range clause.Statements() {
				p = o.then(p, stmt)
				if p&next == 0 {
					break
				}
			}
		}
		return p.replace(breaking, next) | unmatched
	case ast.KindWhileStatement, ast.KindDoStatement, ast.KindForStatement, ast.KindForOfStatement, ast.KindForInStatement:
		return o.loop(n)
	case ast.KindBinaryExpression:
		if ast.IsLogicalOrCoalescingBinaryExpression(n) {
			b := n.AsBinaryExpression()
			switch b.OperatorToken.Kind {
			case ast.KindAmpersandAmpersandToken:
				return o.branch(b.Left, b.Right, nil)
			case ast.KindBarBarToken:
				return o.branch(b.Left, nil, b.Right)
			}
			p := o.visit(b.Left)
			return p | o.then(p, b.Right)
		}
	}
	p := next
	n.ForEachChild(func(child *ast.Node) bool {
		p = o.then(p, child)
		return p&next == 0
	})
	if p&next != 0 {
		if event, ok := o.events[n]; ok {
			p = p.replace(next, event)
		} else if ast.IsCallExpression(n) && effects.HasExplicitThrow(o.ctx, n) {
			o.thrown = n
			p |= throwing
		} else if ast.IsYieldExpression(n) || ast.IsAwaitExpression(n) &&
			!(effects.NativeMethod(o.ctx, n.Expression()) == "resolve" && len(n.Expression().Arguments()) == 0) {
			o.pause = n
			p = p.replace(next, delayed)
		}
	}
	if ast.IsOptionalChain(n) {
		p |= next
	}
	return p
}

func (o *obligation) loop(n *ast.Node) pendingPaths {
	p := next
	var after *ast.Node
	switch n.Kind {
	case ast.KindForStatement:
		f := n.AsForStatement()
		p = o.then(o.visit(f.Initializer), f.Condition)
		after = f.Incrementor
	case ast.KindDoStatement:
		after = n.Expression()
	default:
		p = o.visit(n.Expression())
		if ast.IsForOfStatement(n) && n.AsForInOrOfStatement().AwaitModifier != nil {
			o.pause = n.AsForInOrOfStatement().AwaitModifier
			return p.replace(next, delayed)
		}
	}
	body := o.then(p, n.Statement()).replace(continuing, next)
	body = o.then(body, after).replace(breaking, next)
	if ast.IsDoStatement(n) {
		return body
	}
	return p | body
}
