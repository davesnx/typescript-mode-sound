package s18

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

func Analyze(c *lab.Context) {
	bindings := map[*ast.Symbol]*ast.Node{}
	calls := effects.Calls{Context: c}
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if n.Kind == ast.KindVariableDeclaration && n.Name() != nil && n.Name().Kind == ast.KindIdentifier {
			sym := c.Checker.GetSymbolAtLocation(n.Name())
			if sym == nil {
				return
			}
			if initializer := n.AsVariableDeclaration().Initializer; initializer != nil {
				if n.Parent != nil && n.Parent.Flags&ast.NodeFlagsConst != 0 {
					bindings[sym] = n
				}
			}
		}
	})
	checkCalls := func(scope *ast.Node) {
		walkImmediate(scope, func(n *ast.Node) {
			if n.Kind != ast.KindCallExpression && n.Kind != ast.KindNewExpression {
				return
			}
			if possiblySkipped(n, scope) {
				return
			}
			if n.Kind == ast.KindCallExpression && n.AsCallExpression().Expression.Kind == ast.KindSuperKeyword {
				return
			}
			if n.Kind == ast.KindCallExpression && n.AsCallExpression().QuestionDotToken != nil {
				return
			}
			seen := map[*ast.Node]bool{}
			sites := map[*ast.Node]*ast.Node{executionScope(n): n}
			remaining := 512
			var execute func(*ast.Node, *ast.Node, map[*ast.Symbol]*ast.Node) bool
			execute = func(node, call *ast.Node, args map[*ast.Symbol]*ast.Node) bool {
				if node == nil || seen[node] || remaining <= 0 {
					return false
				}
				if node.Body() == nil || node.BodyData().AsteriskToken != nil {
					return false
				}
				seen[node] = true
				defer delete(seen, node)
				found := false
				visit := func(ref *ast.Node) {
					remaining--
					if found || remaining < 0 || possiblySkipped(ref, node) {
						return
					}
					if ref.Kind == ast.KindIdentifier {
						if decl := bindings[c.Checker.GetSymbolAtLocation(ref)]; decl != nil {
							owner := executionScope(decl)
							if site := sites[owner]; owner != node && site != nil && decl.End() > site.Pos() {
								found = true
							}
						}
					}
					if ref.Kind != ast.KindCallExpression && ref.Kind != ast.KindNewExpression {
						return
					}
					target, callArgs := invocation(ref)
					callee := calls.Resolve(target, args)
					if callee == nil && ref.Kind == ast.KindNewExpression {
						callee = constructorOf(c, target)
					}
					if callee != nil && ast.GetSourceFileOfNode(callee) == c.File {
						if ast.IsIdentifier(target) && args[c.Checker.GetSymbolAtLocation(target)] != nil {
							sites[node] = ref
							defer delete(sites, node)
						}
						found = execute(callee, ref, callbackArgs(&calls, callee, callArgs, args)) || found
					}
				}
				if call != nil {
					_, actual := invocation(call)
					params := node.Parameters()
					if ast.GetThisParameter(node) != nil {
						params = params[1:]
					}
					for i, param := range params {
						if i < len(actual) {
							if ast.IsSpreadElement(actual[i]) {
								break
							}
							if !ast.IsIdentifier(actual[i]) || !c.Checker.IsUndefinedSymbol(c.Checker.GetSymbolAtLocation(actual[i])) {
								continue
							}
						}
						if init := param.Initializer(); init != nil && !ast.IsFunctionLike(init) {
							walkImmediate(init, visit)
						}
					}
				}
				if !ast.IsFunctionLike(node.Body()) {
					walkImmediate(node.Body(), visit)
				}
				return found
			}
			target, args := invocation(n)
			callee := calls.Resolve(target, nil)
			if callee == nil && n.Kind == ast.KindNewExpression {
				callee = constructorOf(c, target)
			}
			if callee != nil && ast.GetSourceFileOfNode(callee) == c.File {
				if execute(callee, n, callbackArgs(&calls, callee, args, nil)) {
					c.Bug(n, "call reads a binding before initialization")
					return
				}
			}
			for i, arg := range args {
				fn := calls.Resolve(arg, nil)
				if fn == nil || ast.GetSourceFileOfNode(fn) != c.File || !execute(fn, nil, nil) {
					continue
				}
				switch calls.CallArgument(n, callee, i).Timing {
				case effects.Immediate:
					c.Bug(n, "call reads a binding before initialization")
					return
				case effects.Escapes:
					c.Review(n, "unknown callee may read a captured binding before initialization")
				}
			}
		})
	}
	checkCalls(c.File.AsNode())
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsFunctionLike(n) && n.Body() != nil {
			checkCalls(n.Body())
		}
		if n.Kind == ast.KindClassDeclaration {
			if ast.HasSyntacticModifier(n, ast.ModifierFlagsAmbient) || n.Flags&ast.NodeFlagsAmbient != 0 {
				return
			}
			checkStatics(c, n)
			checkDecoratedSuper(c, n)
		}
		if n.Kind != ast.KindConstructor {
			return
		}
		class := n.Parent
		if class == nil || class.Kind != ast.KindClassDeclaration || n.AsConstructorDeclaration().Body == nil {
			return
		}
		walkImmediate(n.AsConstructorDeclaration().Body, func(callNode *ast.Node) {
			if callNode.Kind != ast.KindCallExpression {
				return
			}
			target := callNode.AsCallExpression().Expression
			if target.Kind != ast.KindPropertyAccessExpression ||
				target.AsPropertyAccessExpression().Name().Text() != "bind" {
				for i, arg := range callNode.AsCallExpression().Arguments.Nodes {
					arg = ast.SkipParentheses(arg)
					if arg.Kind == ast.KindIdentifier {
						arg = calls.Resolve(arg, nil)
						if arg == nil {
							continue
						}
					}
					if arg.Kind != ast.KindArrowFunction && arg.Kind != ast.KindFunctionExpression && arg.Kind != ast.KindThisKeyword {
						continue
					}
					method := callbackDispatch(c, class, arg)
					if method == nil && arg.Kind != ast.KindThisKeyword {
						continue
					}
					timing := calls.CallArgument(callNode, calls.Resolve(target, nil), i).Timing
					if timing == effects.Immediate && method != nil && readsDerivedField(c, class, method) {
						c.Bug(callNode, "constructor callback reaches an override before derived fields initialize")
					} else if timing >= effects.Escapes || arg.Kind == ast.KindThisKeyword {
						c.Review(callNode, "constructor receiver may escape before derived fields initialize")
					}
				}
			}
			if target.Kind != ast.KindPropertyAccessExpression {
				return
			}
			access := target.AsPropertyAccessExpression()
			if access.Expression.Kind != ast.KindThisKeyword {
				return
			}
			for _, member := range class.AsClassDeclaration().Members.Nodes {
				if member.Kind == ast.KindMethodDeclaration && member.Name() != nil &&
					!ast.IsPrivateIdentifier(member.Name()) && !ast.HasSyntacticModifier(member, ast.ModifierFlagsPrivate) &&
					c.Checker.GetSymbolAtLocation(access.Name()) != nil &&
					c.Checker.GetSymbolAtLocation(member.Name()) == c.Checker.GetSymbolAtLocation(access.Name()) {
					if readsDerivedField(c, class, member) {
						c.Bug(callNode, "constructor calls an override that reads an uninitialized derived field")
					} else {
						c.Review(callNode, "constructor dispatch may reach an override before derived fields initialize")
					}
					return
				}
			}
		})
	})
}

func checkDecoratedSuper(c *lab.Context, class *ast.Node) {
	if ast.GetClassExtendsHeritageElement(class) == nil {
		return
	}
	members := class.AsClassDeclaration().Members.Nodes
	decorated := ast.HasDecorators(class)
	for _, member := range members {
		decorated = decorated || ast.HasDecorators(member)
	}
	if !decorated {
		return
	}
	for _, member := range members {
		if member.Kind != ast.KindConstructor || member.AsConstructorDeclaration().Body == nil {
			continue
		}
		body := member.AsConstructorDeclaration().Body
		walkImmediate(body, func(n *ast.Node) {
			if n.Kind == ast.KindCallExpression && n.AsCallExpression().Expression.Kind == ast.KindSuperKeyword &&
				(n.Parent == nil || n.Parent.Parent != body) {
				c.Bug(n, "decorated derived constructor has nested or conditional super")
			}
		})
	}
}

func callbackDispatch(c *lab.Context, class, callback *ast.Node) *ast.Node {
	var method *ast.Node
	walkImmediate(callback, func(n *ast.Node) {
		if n.Kind != ast.KindCallExpression {
			return
		}
		target := n.AsCallExpression().Expression
		if target.Kind != ast.KindPropertyAccessExpression || target.AsPropertyAccessExpression().Expression.Kind != ast.KindThisKeyword {
			return
		}
		for _, member := range class.AsClassDeclaration().Members.Nodes {
			if member.Kind == ast.KindMethodDeclaration && member.Name() != nil &&
				c.Checker.GetSymbolAtLocation(member.Name()) == c.Checker.GetSymbolAtLocation(target.AsPropertyAccessExpression().Name()) {
				if method == nil || readsDerivedField(c, class, member) {
					method = member
				}
			}
		}
	})
	return method
}

func checkStatics(c *lab.Context, class *ast.Node) {
	members := class.AsClassDeclaration().Members.Nodes
	unready := map[*ast.Symbol]*ast.Node{}
	methods := map[*ast.Symbol]*ast.Node{}
	for _, member := range members {
		if member.Kind == ast.KindPropertyDeclaration && ast.IsStatic(member) {
			field := member.AsPropertyDeclaration()
			if field.Name() != nil && field.QuestionToken() == nil && !ast.HasSyntacticModifier(member, ast.ModifierFlagsAmbient) {
				sym := c.Checker.GetSymbolAtLocation(field.Name())
				if sym != nil && !c.Checker.IsTypeAssignableTo(c.Checker.GetUndefinedType(), c.Checker.GetTypeOfSymbol(sym)) {
					unready[sym] = member
				}
			}
		}
		if member.Kind == ast.KindMethodDeclaration && ast.IsStatic(member) && member.Name() != nil {
			methods[c.Checker.GetSymbolAtLocation(member.Name())] = member
		}
	}
	if len(unready) == 0 {
		return
	}
	fieldSymbol := func(ref *ast.Node) *ast.Symbol {
		if !ast.IsPropertyAccessExpression(ref) {
			return nil
		}
		obj := ref.Expression()
		if obj.Kind == ast.KindThisKeyword || ast.IsIdentifier(obj) && class.Name() != nil &&
			c.Checker.GetSymbolAtLocation(obj) == c.Checker.GetSymbolAtLocation(class.Name()) {
			return c.Checker.GetSymbolAtLocation(ref.Name())
		}
		return nil
	}
	for _, member := range members {
		seen := map[*ast.Node]bool{}
		var inspect func(*ast.Node) bool
		inspect = func(node *ast.Node) bool {
			if node == nil || seen[node] {
				return false
			}
			seen[node] = true
			early := false
			walkImmediate(node, func(ref *ast.Node) {
				if possiblySkipped(ref, node) {
					return
				}
				if ref.Kind == ast.KindPropertyAccessExpression {
					if ref.Parent != nil && ref.Parent.Kind == ast.KindBinaryExpression {
						b := ref.Parent.AsBinaryExpression()
						if b.Left == ref && b.OperatorToken.Kind == ast.KindEqualsToken {
							return
						}
					}
					if unready[fieldSymbol(ref)] != nil {
						early = true
					}
				}
				if ref.Kind == ast.KindCallExpression {
					target := ref.AsCallExpression().Expression
					if target.Kind == ast.KindPropertyAccessExpression {
						if method := methods[c.Checker.GetSymbolAtLocation(target.AsPropertyAccessExpression().Name())]; method != nil {
							early = inspect(method.AsMethodDeclaration().Body) || early
						}
					}
				}
			})
			return early
		}
		early := false
		if ast.IsPropertyDeclaration(member) && ast.IsStatic(member) && member.Initializer() != nil {
			early = !ast.IsFunctionLike(member.Initializer()) && inspect(member.Initializer())
			delete(unready, c.Checker.GetSymbolAtLocation(member.Name()))
		}
		if member.Kind == ast.KindClassStaticBlockDeclaration {
			for _, statement := range member.AsClassStaticBlockDeclaration().Body.AsBlock().Statements.Nodes {
				early = inspect(statement) || early
				if statement.Kind != ast.KindExpressionStatement {
					continue
				}
				ref := statement.AsExpressionStatement().Expression
				if ref.Kind != ast.KindBinaryExpression || ref.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsToken {
					continue
				}
				delete(unready, fieldSymbol(ref.AsBinaryExpression().Left))
			}
		}
		if early {
			c.Bug(member, "static initializer reads a field before initialization")
		}
	}
	for _, field := range unready {
		c.Bug(field, "static field is undefined when class initialization completes")
	}
}

func possiblySkipped(n, root *ast.Node) bool {
	for parent := n.Parent; parent != nil && parent != root; parent = parent.Parent {
		switch parent.Kind {
		case ast.KindIfStatement, ast.KindConditionalExpression, ast.KindForStatement,
			ast.KindForInStatement, ast.KindForOfStatement, ast.KindWhileStatement,
			ast.KindDoStatement, ast.KindSwitchStatement, ast.KindTryStatement:
			return true
		}
	}
	return false
}

func executionScope(n *ast.Node) *ast.Node {
	for parent := n.Parent; parent != nil; parent = parent.Parent {
		if ast.IsFunctionLike(parent) || parent.Kind == ast.KindSourceFile {
			return parent
		}
	}
	return nil
}

func invocation(n *ast.Node) (*ast.Node, []*ast.Node) {
	if n.Kind == ast.KindCallExpression {
		call := n.AsCallExpression()
		return call.Expression, call.Arguments.Nodes
	}
	call := n.AsNewExpression()
	if call.Arguments != nil {
		return call.Expression, call.Arguments.Nodes
	}
	return call.Expression, nil
}

func constructorOf(c *lab.Context, target *ast.Node) *ast.Node {
	if target == nil || target.Kind != ast.KindIdentifier {
		return nil
	}
	sym := c.Checker.GetSymbolAtLocation(target)
	if sym == nil || sym.ValueDeclaration == nil || sym.ValueDeclaration.Kind != ast.KindClassDeclaration {
		return nil
	}
	for _, member := range sym.ValueDeclaration.AsClassDeclaration().Members.Nodes {
		if member.Kind == ast.KindConstructor && member.AsConstructorDeclaration().Body != nil {
			return member
		}
	}
	return nil
}

func callbackArgs(c *effects.Calls, callee *ast.Node, actual []*ast.Node, args map[*ast.Symbol]*ast.Node) map[*ast.Symbol]*ast.Node {
	bound := map[*ast.Symbol]*ast.Node{}
	params := callee.Parameters()
	if ast.GetThisParameter(callee) != nil {
		params = params[1:]
	}
	for i, param := range params {
		if i >= len(actual) || ast.IsSpreadElement(actual[i]) || param.Name() == nil {
			break
		}
		value := c.Resolve(actual[i], args)
		if value != nil && c.Argument(callee, i).Timing == effects.Immediate {
			bound[c.Checker.GetSymbolAtLocation(param.Name())] = value
		}
	}
	return bound
}

func walkImmediate(root *ast.Node, visit func(*ast.Node)) {
	var walk ast.Visitor
	walk = func(n *ast.Node) bool {
		if ast.IsTypeNode(n) || n != root && ast.IsFunctionLike(n) {
			return false
		}
		visit(n)
		return n.ForEachChild(walk) || ast.IsAwaitExpression(n)
	}
	walk(root)
}

func readsDerivedField(c *lab.Context, base, method *ast.Node) bool {
	if base.Name() == nil || method.Name() == nil || method.Name().Kind != ast.KindIdentifier {
		return false
	}
	baseSymbol := c.Checker.GetSymbolAtLocation(base.Name())
	if baseSymbol == nil {
		return false
	}
	for _, stmt := range c.File.Statements.Nodes {
		if stmt.Kind != ast.KindClassDeclaration {
			continue
		}
		derived := stmt.AsClassDeclaration()
		heritage := ast.GetClassExtendsHeritageElement(stmt)
		if heritage == nil || c.Checker.GetSymbolAtLocation(heritage.Expression()) != baseSymbol {
			continue
		}
		fields := map[*ast.Symbol]bool{}
		for _, member := range derived.Members.Nodes {
			if member.Kind == ast.KindPropertyDeclaration && !ast.IsStatic(member) {
				fields[c.Checker.GetSymbolAtLocation(member.Name())] = true
			}
		}
		for _, member := range derived.Members.Nodes {
			if member.Kind != ast.KindMethodDeclaration || member.Name() == nil ||
				member.Name().Kind != ast.KindIdentifier || member.Name().Text() != method.Name().Text() ||
				member.AsMethodDeclaration().Body == nil {
				continue
			}
			found := false
			walkImmediate(member.AsMethodDeclaration().Body, func(n *ast.Node) {
				if n.Kind == ast.KindPropertyAccessExpression {
					access := n.AsPropertyAccessExpression()
					if access.Expression.Kind == ast.KindThisKeyword && fields[c.Checker.GetSymbolAtLocation(access.Name())] {
						found = true
					}
				}
			})
			if found {
				return true
			}
		}
	}
	return false
}
