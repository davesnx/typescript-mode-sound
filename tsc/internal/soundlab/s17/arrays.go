package s17

import (
	"fmt"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

func combinator(method string) bool {
	return method == "all" || method == "allSettled" || method == "any" || method == "race"
}

func arrayUse(c *lab.Context, value *ast.Node) (string, *ast.Node) {
	for ast.IsOuterExpression(value.Parent, ast.OEKAll) {
		value = value.Parent
	}
	parent := value.Parent
	if ast.IsPropertyAccessExpression(parent) && parent.Expression() == value {
		call := parent.Parent
		if parent.Name().Text() == "length" && !ast.IsAssignmentTarget(parent) && !ast.IsDeleteExpression(call) {
			return "length", parent
		}
		if ast.IsCallExpression(call) && call.Expression() == parent && !ast.IsOptionalChain(call) {
			switch parent.Name().Text() {
			case "push", "pop":
				return parent.Name().Text(), call
			}
		}
	}
	if ast.IsCallExpression(parent) && len(parent.Arguments()) == 1 && parent.Arguments()[0] == value {
		if method := effects.NativeMethod(c, parent); combinator(method) {
			return method, parent
		}
	}
	return "", parent
}

func trackedElement(c *lab.Context, item *ast.Node) bool {
	if !ast.IsIdentifier(item) {
		return ast.IsCallExpression(item) || ast.IsNewExpression(item)
	}
	sym := c.Checker.GetSymbolAtLocation(item)
	return sym != nil && sym.ValueDeclaration != nil && ast.IsVariableDeclaration(sym.ValueDeclaration) && sym.ValueDeclaration.Initializer() != nil
}

func arrayHandoffs(c *lab.Context, sites []*ast.Node, refs map[*ast.Node][]*ast.Node, bindings map[*ast.Node]*ast.Node, transferred map[*ast.Node]bool) (inputs, joins map[*ast.Node][]*ast.Node) {
	inputs = map[*ast.Node][]*ast.Node{}
	joins = map[*ast.Node][]*ast.Node{}
	inline := map[*ast.Node]*ast.Node{}
	consumers := map[*ast.Node]*ast.Node{}
	changed := map[*ast.Node]int{}
	for _, uses := range refs {
		for _, use := range uses {
			if changesPromise(use) {
				for _, ref := range uses {
					changed[ref] = use.Pos()
				}
				break
			}
		}
	}
	for _, decl := range sites {
		if !ast.IsVariableDeclaration(decl) || !ast.IsVarConst(decl) || !ast.IsVariableStatement(decl.Parent.Parent) {
			continue
		}
		array := ast.SkipOuterExpressions(decl.Initializer(), ast.OEKAll)
		if !ast.IsArrayLiteralExpression(array) {
			continue
		}
		scope := decl.Parent.Parent.Parent
		fn := ast.GetContainingFunction(decl)
		local, exact := true, true
		for _, ref := range refs[decl] {
			if ast.GetContainingFunction(ref) != fn {
				method, _ := arrayUse(c, ref)
				if method == "push" {
					exact = false
				} else if method != "length" && !combinator(method) {
					local = false
				}
			}
		}
		var members []*ast.Node
		add := func(items []*ast.Node, unconditional, captured bool) {
			interrupted := -1
			for i := len(items) - 1; i > 0; i-- {
				item := ast.SkipOuterExpressions(items[i], ast.OEKAll)
				if ast.IsCallExpression(item) && effects.HasExplicitThrow(c, item) {
					interrupted = i
					exact = false
					break
				}
			}
			for i, item := range items {
				item = ast.SkipOuterExpressions(item, ast.OEKAll)
				if ast.IsSpreadElement(item) {
					local = false
				}
				if ast.IsVoidExpression(item) && !ast.IsIdentifier(ast.SkipOuterExpressions(item.Expression(), ast.OEKAll)) {
					state, origin, _ := effects.Rejection(c, item, bindings, inputs)
					report(c, item, state, origin)
				}
				created := ast.IsCallExpression(item) || ast.IsNewExpression(item)
				if created {
					inline[item] = decl
				}
				if i >= interrupted && !captured && (unconditional || created) {
					members = append(members, item)
				}
			}
			exact = exact && unconditional
		}
		add(array.Elements(), true, false)
		remaining := 1024
		for _, ref := range refs[decl] {
			if ast.IsPartOfTypeNode(ref) {
				continue
			}
			method, use := arrayUse(c, ref)
			direct := ast.IsExpressionStatement(use.Parent) && use.Parent.Parent == scope
			captured := ast.GetContainingFunction(ref) != fn
			switch method {
			case "length":
				continue
			case "push":
				add(use.Arguments(), direct, captured)
			case "pop":
				if !local || !exact || !direct {
					local = false
				} else if i := len(members) - 1; i >= 0 {
					if trackedElement(c, members[i]) {
						transferred[use.Parent] = true
					}
					members = members[:i:i]
				}
			case "":
				if local && exact && !captured && ast.IsElementAccessExpression(use) && use.Expression() == ref &&
					!ast.IsAssignmentTarget(use) && !changesPromise(use) && !ast.IsDeleteExpression(use.Parent) {
					key := use.AsElementAccessExpression().ArgumentExpression
					if ast.IsNumericLiteral(key) {
						index, err := strconv.Atoi(key.Text())
						if err == nil && index >= 0 && index < len(members) {
							item := members[index]
							if site := handoff(c, use); site != nil && site != use && ast.IsCallExpression(site) && inline[item] == decl {
								bindings[use] = item
								joins[item] = append(joins[item], site)
								continue
							}
						}
					}
				}
				if ast.IsForOfStatement(use) && use.Expression() == ref {
					consumers[decl] = use
				}
				local = false
			default:
				consumers[decl] = use
				remaining -= len(members)
				if !local || captured || remaining < 0 {
					continue
				}
				for _, item := range members {
					if pos, ok := changed[item]; ok && pos < use.End() {
						local = false
						break
					}
					joins[item] = append(joins[item], use)
					if effects.NativeMethod(c, item) == "resolve" && len(item.Arguments()) == 1 {
						arg := ast.SkipOuterExpressions(item.Arguments()[0], ast.OEKAll)
						joins[arg] = append(joins[arg], use)
					}
				}
				if local && exact {
					inputs[ref] = members
				}
				if ast.IsCallExpression(use.Parent) && handoff(c, use) == nil {
					state, _, _ := effects.Rejection(c, use, bindings, inputs)
					if state == effects.Rejects || state == effects.Uncertain {
						c.Review(use, "combined Promise passed to a call without a proved handoff")
					}
				}
			}
		}
	}
	for item, decl := range inline {
		state, _, _ := effects.Rejection(c, item, bindings, inputs)
		if state != effects.Rejects && state != effects.Uncertain {
			continue
		}
		o := obligation{ctx: c, decl: item, events: map[*ast.Node]pendingPaths{}, remaining: 1024}
		if len(joins[item]) == 0 {
			o.reviewStorage(decl, consumers[decl])
			continue
		}
		for _, call := range joins[item] {
			o.events[call] = 0
		}
		o.review(item, o.visit(decl.Parent.Parent.Parent))
	}
	return inputs, joins
}

func (o *obligation) reviewStorage(array, use *ast.Node) {
	name := array.Name().Text()
	message := fmt.Sprintf("Promise stored in %s without a proved handoff", name)
	if use != nil {
		line := o.line(use)
		switch {
		case ast.IsForOfStatement(use):
			message = fmt.Sprintf("loop over %s on line %d may leave later rejections unhandled", name, line)
		case ast.GetContainingFunction(use) != ast.GetContainingFunction(o.decl):
			message = fmt.Sprintf("Promise.%s(%s) on line %d may run before this insertion", effects.NativeMethod(o.ctx, use), name, line)
		case use.End() < o.decl.Pos():
			message = fmt.Sprintf("Promise.%s(%s) on line %d does not include this later insertion", effects.NativeMethod(o.ctx, use), name, line)
		}
	}
	o.ctx.Review(o.decl, message)
}
