package s18

import (
	"maps"
	"slices"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

func Analyze(c *lab.Context) {
	bindings := map[*ast.Symbol]*ast.Node{}
	calls := effects.Calls{Context: c}
	frame := initializationFrame{Calls: &calls, writes: map[*ast.Symbol][]*ast.BinaryExpression{}}
	lastBinding := map[*ast.Node]*ast.Node{}
	hasAccessors := false
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if ast.IsGetAccessorDeclaration(n) || ast.IsSetAccessorDeclaration(n) {
			hasAccessors = true
		}
		if ast.IsBinaryExpression(n) && n.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken {
			write := n.AsBinaryExpression()
			if ast.IsElementAccessExpression(write.Left) {
				if sym := tupleBinding(c, write.Left.Expression()); sym != nil {
					frame.writes[sym] = append(frame.writes[sym], write)
				}
			}
		}
		if ast.IsClassDeclaration(n) || ast.IsVariableDeclaration(n) && n.Parent.Flags&ast.NodeFlagsBlockScoped != 0 {
			scope := executionScope(n)
			if last := lastBinding[scope]; last == nil || n.End() > last.End() {
				lastBinding[scope] = n
			}
		}
		if (ast.IsVariableDeclaration(n) || ast.IsBindingElement(n)) && n.Name() != nil && ast.IsIdentifier(n.Name()) {
			root := ast.GetRootDeclaration(n)
			if ast.IsVariableDeclaration(root) && ast.IsVariableDeclarationList(root.Parent) && root.Flags&ast.NodeFlagsAmbient == 0 &&
				(root.Initializer() != nil || root.Parent.Flags&ast.NodeFlagsBlockScoped == 0) {
				if sym := c.Checker.GetSymbolAtLocation(n.Name()); sym != nil {
					bindings[sym] = n
				}
			}
		}
	})
	checkModuleInitialization(c, bindings, hasAccessors)
	isInvocation := func(n *ast.Node) bool {
		if hasAccessors && ast.IsAccessExpression(n) {
			sym := c.Checker.GetSymbolAtLocation(n)
			return sym != nil && sym.Flags&ast.SymbolFlagsAccessor != 0
		}
		return ast.IsCallOrNewExpression(n) || ast.IsTaggedTemplateExpression(n)
	}
	references := map[*ast.Node][]*ast.Node{}
	immediateReferences := func(root *ast.Node) []*ast.Node {
		if refs, ok := references[root]; ok {
			return refs
		}
		owner := executionScope(root)
		var refs []*ast.Node
		walkImmediate(root, func(ref *ast.Node) {
			if !ast.IsIdentifier(ref) && !isInvocation(ref) {
				return
			}
			if ref != root && unreachableBranch(ref, root) {
				return
			}
			if ast.IsIdentifier(ref) {
				id := ref
				if ast.IsShorthandPropertyAssignment(ref.Parent) && ref.Parent.Name() == ref {
					ref = bindings[c.Checker.GetShorthandAssignmentValueSymbol(ref.Parent)]
				} else {
					ref = bindings[c.Checker.GetSymbolAtLocation(ref)]
				}
				if ref == nil || executionScope(ref) == owner {
					return
				}
				if ast.GetRootDeclaration(ref).Parent.Flags&ast.NodeFlagsBlockScoped == 0 && ast.IsWriteOnlyAccess(id) {
					return
				}
			}
			refs = append(refs, ref)
		})
		references[root] = refs
		return refs
	}
	checkCalls := func(scope *ast.Node) {
		walkScope(scope, false, func(n *ast.Node) {
			if !isInvocation(n) {
				return
			}
			owner := executionScope(n)
			if unreachableBranch(n, scope) {
				return
			}
			if n.Kind == ast.KindCallExpression && n.AsCallExpression().Expression.Kind == ast.KindSuperKeyword {
				return
			}
			expanded := map[*ast.Node]bool{}
			active := map[*ast.Node]bool{}
			invoked := map[*ast.Node]bool{}
			sites := map[*ast.Node]*ast.Node{owner: n}
			getterBeforeInit := false
			escaped := false
			remaining := 512
			var execute func(*ast.Node, *ast.Node, []*ast.Node, map[*ast.Symbol]*ast.Node) bool
			execute = func(node, call *ast.Node, actual []*ast.Node, outer map[*ast.Symbol]*ast.Node) bool {
				if node == nil || active[node] || remaining < 0 || ast.GetSourceFileOfNode(node) != c.File {
					return false
				}
				if node.Body() == nil || node.BodyData().AsteriskToken != nil {
					return false
				}
				invoked[node] = true
				if formatter := c.Checker.SoundFormatterForCall(call); formatter != nil && formatter.MayInvokeGetter {
					for scope, site := range sites {
						last := lastBinding[scope]
						if site != nil && last != nil && last.End() > site.Pos() &&
							!(site == call && ast.IsVariableDeclaration(last) && last.Initializer() == call) {
							getterBeforeInit = true
						}
					}
				}
				args := callbackArgs(&calls, node, actual, outer)
				if len(args) != 0 || len(active) != 0 {
					active[node] = true
					defer delete(active, node)
				}
				visit := func(root *ast.Node) bool {
					if len(active) == 0 {
						if expanded[root] {
							return false
						}
						expanded[root] = true
					}
					for _, ref := range immediateReferences(root) {
						if ast.IsVariableDeclaration(ref) || ast.IsBindingElement(ref) {
							if site := sites[executionScope(ref)]; site != nil {
								decl := ast.GetRootDeclaration(ref)
								if decl.Parent.Flags&ast.NodeFlagsBlockScoped == 0 {
									if !c.Checker.VariableInitializedAt(ref, site) {
										return true
									}
								} else if decl.End() > site.Pos() {
									return true
								}
							}
							continue
						}
						remaining--
						if remaining < 0 {
							return false
						}
						if frame.targets(ref, args, func(callee, target *ast.Node, callArgs []*ast.Node) bool {
							previous := sites[node]
							if ast.IsIdentifier(target) && args[c.Checker.GetSymbolAtLocation(target)] != nil {
								sites[node] = ref
							}
							found := execute(callee, ref, callArgs, args)
							sites[node] = previous
							if !found && callee != nil && callee.Body() != nil && ast.GetSourceFileOfNode(callee) == c.File {
								for i, arg := range callArgs {
									if mayBeCallback(&calls, arg) && calls.Argument(callee, i).Timing == effects.Escapes &&
										frame.functions(arg, nil, nil, args, func(cb, _ *ast.Node, bound []*ast.Node) bool {
											return execute(cb, nil, bound, args)
										}) {
										escaped = true
									}
								}
							}
							return found
						}) {
							return true
						}
					}
					return false
				}
				params := node.Parameters()
				if ast.GetThisParameter(node) != nil {
					params = params[1:]
				}
				paramsFrame := frame
				paramsFrame.args, paramsFrame.remaining = args, 512
				spread := false
				for i, param := range params {
					spread = spread || i < len(actual) && ast.IsSpreadElement(actual[i])
					init := param.Initializer()
					if init != nil && (spread || i >= len(actual) || ast.IsOmittedExpression(actual[i]) ||
						c.Checker.IsTypeAssignableTo(c.Checker.GetUndefinedType(), c.Checker.GetTypeAtLocation(actual[i]))) {
						if !ast.IsFunctionLike(init) && visit(init) {
							return true
						}
						if ast.IsIdentifier(param.Name()) && (mayBeCallback(&calls, init) || checker.IsTupleType(c.Checker.GetTypeAtLocation(param.Name()))) {
							args[param.Symbol()] = init
						}
					}
					if ast.IsBindingPattern(param.Name()) && paramsFrame.bindingInitializers(param.Name(), visit) {
						return true
					}
				}
				return !ast.IsFunctionLike(node.Body()) && visit(node.Body())
			}
			if frame.targets(n, nil, func(fn, target *ast.Node, actual []*ast.Node) bool {
				if execute(fn, n, actual, nil) {
					return true
				}
				for i, arg := range actual {
					if remaining < 0 {
						break
					}
					if calls.Resolve(arg, nil) == nil && !mayBeCallback(&calls, arg) {
						continue
					}
					timing := calls.CallArgument(n, fn, i).Timing
					if timing == effects.Unused || timing == effects.Deferred {
						continue
					}
					clear(expanded)
					if frame.functions(arg, nil, nil, nil, func(cb, _ *ast.Node, bound []*ast.Node) bool {
						return !(timing == effects.Immediate && invoked[cb]) && execute(cb, nil, bound, nil)
					}) {
						if timing == effects.Immediate {
							return true
						}
						escaped = true
					}
				}
				return false
			}) {
				c.Bug(n, "call reads a binding before initialization")
				return
			}
			if remaining < 0 {
				c.Review(n, "initialization analysis exceeded its budget")
				return
			}
			if escaped {
				c.Review(n, "unknown callee may read a captured binding before initialization")
			}
			if getterBeforeInit {
				c.Review(n, "a formatter may invoke a getter before initialization")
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
			checkFields(c, n, true)
			checkFields(c, n, false)
			checkDecoratedSuper(c, n)
			checkMergedMembers(c, n)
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

func checkMergedMembers(c *lab.Context, class *ast.Node) {
	if class.Name() == nil {
		return
	}
	sym := c.Checker.GetSymbolAtLocation(class.Name())
	if sym == nil {
		return
	}
	for _, decl := range sym.Declarations {
		if !ast.IsInterfaceDeclaration(decl) {
			continue
		}
		for _, member := range decl.Members() {
			if member.Name() == nil || member.QuestionToken() != nil {
				continue
			}
			implemented := false
			for _, field := range class.Members() {
				if field.Name() != nil && ast.IsIdentifier(field.Name()) && ast.IsIdentifier(member.Name()) &&
					field.Name().Text() == member.Name().Text() && !ast.HasSyntacticModifier(field, ast.ModifierFlagsStatic|ast.ModifierFlagsAmbient|ast.ModifierFlagsAbstract) {
					implemented = true
					break
				}
			}
			if !implemented {
				c.Review(class.Name(), "merged interface member has no verified runtime implementation")
			}
		}
	}
}

func moduleInitializationEdge(stmt *ast.Node, verbatim bool) bool {
	if !ast.IsAnyImportOrReExport(stmt) || ast.IsExclusivelyTypeOnlyImportOrExport(stmt) || ast.IsTypeOnlyImportOrExportDeclaration(stmt) {
		return false
	}
	if verbatim || ast.IsInJSFile(stmt) {
		return true
	}
	var bindings *ast.Node
	if ast.IsImportDeclaration(stmt) {
		if clause := stmt.ImportClause(); clause != nil && clause.Name() == nil {
			bindings = clause.AsImportClause().NamedBindings
		}
	} else if ast.IsExportDeclaration(stmt) {
		bindings = stmt.AsExportDeclaration().ExportClause
	}
	return bindings == nil || !(ast.IsNamedImports(bindings) || ast.IsNamedExports(bindings)) ||
		!core.Every(bindings.Elements(), ast.IsTypeOnlyImportOrExportDeclaration)
}

func checkModuleInitialization(c *lab.Context, bindings map[*ast.Symbol]*ast.Node, hasAccessors bool) {
	if len(c.File.Imports()) == 0 {
		return
	}
	cyclic := map[*ast.SourceFile]bool{}
	verbatim := c.Program.Options().VerbatimModuleSyntax.IsTrue()
	reachesCurrent := func(start *ast.SourceFile) bool {
		seen := map[*ast.SourceFile]bool{}
		pending := []*ast.SourceFile{start}
		for len(pending) != 0 {
			file := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if file == c.File {
				return true
			}
			if result, known := cyclic[file]; known {
				if result {
					return true
				}
				continue
			}
			if seen[file] || !lab.IsProjectSource(c.Program, file) {
				continue
			}
			seen[file] = true
			for _, stmt := range file.Statements.Nodes {
				if !moduleInitializationEdge(stmt, verbatim) {
					continue
				}
				spec := ast.GetExternalModuleName(stmt)
				if spec == nil || !ast.IsStringLiteralLike(spec) {
					continue
				}
				if mod := c.Program.GetResolvedModuleFromModuleSpecifier(file, spec); mod != nil {
					pending = append(pending, c.Program.GetSourceFileForResolvedModule(mod.ResolvedFileName))
				}
			}
		}
		for file := range seen {
			cyclic[file] = false
		}
		return false
	}
	calls := effects.Calls{Context: c}
	queue := []*ast.Node{c.File.AsNode()}
	queued := map[*ast.Node]bool{}
	enqueue := func(fn *ast.Node) {
		if fn != nil && !queued[fn] && ast.GetSourceFileOfNode(fn) == c.File &&
			ast.IsFunctionLike(fn) && fn.Body() != nil {
			queued[fn] = true
			queue = append(queue, fn)
		}
	}
	accessor := func(sym *ast.Symbol, read, write bool) {
		if sym == nil || sym.Flags&ast.SymbolFlagsAccessor == 0 {
			return
		}
		for _, decl := range sym.Declarations {
			if ast.IsGetAccessorDeclaration(decl) && read || ast.IsSetAccessorDeclaration(decl) && write {
				enqueue(decl)
			}
		}
	}
	properties := func(receiver *ast.Node, name string, read, write bool) {
		seen := map[*ast.Node]bool{}
		for receiver != nil && !seen[receiver] {
			seen[receiver] = true
			t := c.Checker.GetNonNullableType(c.Checker.GetTypeAtLocation(receiver))
			if name != ast.InternalSymbolNameMissing {
				accessor(c.Checker.GetPropertyOfType(t, name), read, write)
			} else {
				for _, sym := range c.Checker.GetPropertiesOfType(t) {
					accessor(sym, read, write)
				}
			}
			if inner := ast.SkipOuterExpressions(receiver, ast.OEKAll); inner != receiver {
				receiver = inner
				continue
			}
			if !ast.IsIdentifier(receiver) {
				return
			}
			decl := bindings[c.Checker.GetSymbolAtLocation(receiver)]
			if decl == nil {
				return
			}
			receiver = ast.GetRootDeclaration(decl).Initializer()
		}
	}
	keyName := func(node *ast.Node) string {
		key := c.Checker.GetTypeAtLocation(node)
		if checker.IsTypeUsableAsPropertyName(key) {
			return checker.GetPropertyNameFromType(key)
		}
		return ast.InternalSymbolNameMissing
	}
	propertyName := func(name *ast.Node) string {
		if ast.IsComputedPropertyName(name) {
			return keyName(name.Expression())
		}
		return ast.GetPropertyNameForPropertyNameNode(name)
	}
	checkAccess := func(n *ast.Node) {
		switch n.Kind {
		case ast.KindPropertyAccessExpression:
			if ast.IsPrivateIdentifier(n.Name()) {
				accessor(c.Checker.GetSymbolAtLocation(n), !ast.IsWriteOnlyAccess(n), ast.IsWriteAccess(n))
			} else {
				properties(n.Expression(), n.Name().Text(), !ast.IsWriteOnlyAccess(n), ast.IsWriteAccess(n))
			}
		case ast.KindElementAccessExpression:
			properties(n.Expression(), keyName(n.AsElementAccessExpression().ArgumentExpression), !ast.IsWriteOnlyAccess(n), ast.IsWriteAccess(n))
		case ast.KindBindingElement:
			if ast.IsObjectBindingPattern(n.Parent) {
				name := ast.InternalSymbolNameMissing
				if n.AsBindingElement().DotDotDotToken == nil && !ast.IsBindingPattern(n.PropertyNameOrName()) {
					name = propertyName(n.PropertyNameOrName())
				}
				receiver := n.Parent
				if decl := n.Parent.Parent; ast.IsVariableDeclaration(decl) && decl.Initializer() != nil {
					receiver = decl.Initializer()
				}
				properties(receiver, name, true, false)
			}
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
			if ast.IsDestructuringAssignment(n.Parent.Parent) && n.Parent.Parent.AsBinaryExpression().Left == n.Parent {
				properties(n.Parent.Parent.AsBinaryExpression().Right, propertyName(n.Name()), true, false)
			} else if ast.IsArrayLiteralOrObjectLiteralDestructuringPattern(n.Parent) && !ast.IsComputedPropertyName(n.Name()) {
				accessor(c.Checker.GetPropertySymbolOfDestructuringAssignment(n.Name()), true, false)
			}
		case ast.KindSpreadAssignment:
			receiver := n.Expression()
			if ast.IsDestructuringAssignment(n.Parent.Parent) && n.Parent.Parent.AsBinaryExpression().Left == n.Parent {
				receiver = n.Parent.Parent.AsBinaryExpression().Right
			}
			properties(receiver, ast.InternalSymbolNameMissing, true, false)
		}
	}
	checkRead := func(n *ast.Node) {
		if !ast.IsIdentifier(n) {
			return
		}
		var sym *ast.Symbol
		if ast.IsShorthandPropertyAssignment(n.Parent) && n.Parent.Name() == n {
			sym = c.Checker.GetShorthandAssignmentValueSymbol(n.Parent)
		} else if !ast.IsDeclarationNameOrImportPropertyName(n) {
			sym = c.Checker.GetSymbolAtLocation(n)
		}
		if sym == nil || sym.Flags&ast.SymbolFlagsAlias == 0 {
			return
		}
		target := c.Checker.GetAliasedSymbol(sym)
		if target == nil || target.ValueDeclaration == nil {
			return
		}
		file := ast.GetSourceFileOfNode(target.ValueDeclaration)
		if !lab.IsProjectSource(c.Program, file) {
			return
		}
		if _, known := cyclic[file]; !known {
			cyclic[file] = reachesCurrent(file)
		}
		if cyclic[file] {
			c.Review(n, "eager use of an import in a module cycle may precede initialization")
		}
	}
	for len(queue) != 0 {
		root := queue[0]
		queue = queue[1:]
		var walk ast.Visitor
		walk = func(n *ast.Node) bool {
			if ast.IsTypeNode(n) && ast.IsPartOfTypeNode(n) || ast.IsImportDeclaration(n) || ast.IsInterfaceDeclaration(n) ||
				ast.IsClassDeclaration(n) && ast.HasSyntacticModifier(n, ast.ModifierFlagsAmbient) ||
				ast.IsPropertyDeclaration(n) && ast.HasSyntacticModifier(n, ast.ModifierFlagsAmbient|ast.ModifierFlagsAbstract) && !ast.HasDecorators(n) {
				return false
			}
			if ast.IsFunctionLike(n) {
				if ast.IsMethodOrAccessor(n) && n.Body() != nil {
					return n.ForEachChild(func(child *ast.Node) bool {
						return (ast.IsComputedPropertyName(child) || ast.IsDecorator(child)) && walk(child)
					})
				}
				return false
			}
			if hasAccessors {
				checkAccess(n)
			}
			if ast.IsCallOrNewExpression(n) || ast.IsTaggedTemplateExpression(n) {
				target, args := invocation(c.Checker, n)
				callee := calls.Resolve(target, nil)
				if formatter := c.Checker.SoundFormatterForCall(n); formatter != nil {
					enqueue(formatter.Method)
				}
				if callee == nil && ast.IsNewExpression(n) {
					callee = constructorOf(c, target)
				}
				var decl *ast.Node
				if callee == nil || hasAccessors || ast.IsTaggedTemplateExpression(n) {
					if sig := c.Checker.GetResolvedSignature(n); sig != nil {
						decl = sig.Declaration()
						enqueue(decl)
					}
				}
				if target := ast.SkipParentheses(target); ast.IsAccessExpression(target) {
					if name := ast.GetElementOrPropertyAccessName(target); name != nil && (name.Text() == "call" || name.Text() == "apply") {
						enqueue(calls.Resolve(target.Expression(), nil))
					}
				}
				enqueue(callee)
				for i, arg := range args {
					if hasAccessors {
						if i == 0 && len(args) >= 2 && decl != nil && ast.IsFunctionDeclaration(decl) && decl.Name() != nil &&
							ast.IsModuleBlock(decl.Parent) && decl.Parent.Parent.Name().Text() == "Reflect" &&
							(decl.Name().Text() == "get" || decl.Name().Text() == "set") && c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(decl).Path()) {
							properties(arg, keyName(args[1]), decl.Name().Text() == "get", decl.Name().Text() == "set")
						} else if c.Checker.GetTypeAtLocation(arg).Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnionOrIntersection) != 0 {
							properties(arg, ast.InternalSymbolNameMissing, true, true)
						}
					}
					if fn := calls.Resolve(arg, nil); fn != nil {
						switch calls.CallArgument(n, callee, i).Timing {
						case effects.Immediate, effects.Escapes:
							enqueue(fn)
						}
					}
				}
			}
			checkRead(n)
			return n.ForEachChild(walk)
		}
		if ast.IsFunctionLike(root) {
			for _, parameter := range root.Parameters() {
				walk(parameter)
			}
			walk(root.Body())
		} else {
			walk(root)
		}
	}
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

func checkFields(c *lab.Context, class *ast.Node, static bool) {
	members := class.AsClassDeclaration().Members.Nodes
	unready := map[*ast.Symbol]*ast.Node{}
	for _, member := range members {
		if member.Kind == ast.KindPropertyDeclaration && ast.IsStatic(member) == static {
			field := member.AsPropertyDeclaration()
			if field.Name() != nil && field.QuestionToken() == nil && !ast.HasSyntacticModifier(member, ast.ModifierFlagsAmbient) {
				sym := c.Checker.GetSymbolAtLocation(field.Name())
				if sym != nil && !c.Checker.IsTypeAssignableTo(c.Checker.GetUndefinedType(), c.Checker.GetTypeOfSymbol(sym)) {
					unready[sym] = member
				}
			}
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
		if obj.Kind == ast.KindThisKeyword || static && ast.IsIdentifier(obj) && class.Name() != nil &&
			c.Checker.GetSymbolAtLocation(obj) == c.Checker.GetSymbolAtLocation(class.Name()) {
			return c.Checker.GetSymbolAtLocation(ref.Name())
		}
		return nil
	}
	inspect := func(root, constructor *ast.Node) bool {
		seen := map[*ast.Node]bool{}
		var visit func(*ast.Node, *ast.Node) bool
		visit = func(node, access *ast.Node) bool {
			if node == nil || seen[node] {
				return false
			}
			seen[node] = true
			early := false
			walkImmediate(node, func(ref *ast.Node) {
				if early || unreachableBranch(ref, node) {
					return
				}
				sym := fieldSymbol(ref)
				if sym == nil {
					return
				}
				write := ast.IsAssignmentExpression(ref.Parent, true) && ref.Parent.AsBinaryExpression().Left == ref
				if !write && unready[sym] != nil {
					early = constructor == nil || access != nil && !c.Checker.FieldInitializedAt(sym, constructor, access.FlowNodeData().FlowNode)
					return
				}
				for _, decl := range sym.Declarations {
					if decl.Parent != class || ast.IsStatic(decl) != static {
						continue
					}
					if ast.IsMethodDeclaration(decl) && ast.IsCallExpression(ref.Parent) && ref.Parent.Expression() == ref ||
						ast.IsGetAccessorDeclaration(decl) && !write || ast.IsSetAccessorDeclaration(decl) && write {
						site := access
						if site == nil {
							site = ref
						}
						if visit(decl.Body(), site) {
							early = true
							return
						}
					}
				}
			})
			return early
		}
		return visit(root, nil)
	}
	for _, member := range members {
		early := false
		if ast.IsPropertyDeclaration(member) && ast.IsStatic(member) == static && member.Initializer() != nil {
			early = !ast.IsFunctionLike(member.Initializer()) && inspect(member.Initializer(), nil)
			delete(unready, c.Checker.GetSymbolAtLocation(member.Name()))
		}
		if static && member.Kind == ast.KindClassStaticBlockDeclaration {
			for _, statement := range member.AsClassStaticBlockDeclaration().Body.AsBlock().Statements.Nodes {
				early = inspect(statement, nil) || early
				if statement.Kind != ast.KindExpressionStatement {
					continue
				}
				ref := statement.AsExpressionStatement().Expression
				if ref.Kind != ast.KindBinaryExpression || ref.AsBinaryExpression().OperatorToken.Kind != ast.KindEqualsToken {
					continue
				}
				if sym := fieldSymbol(ref.AsBinaryExpression().Left); unready[sym] != nil && unready[sym].Pos() < member.Pos() {
					delete(unready, sym)
				}
			}
			for sym, field := range unready {
				if field.Pos() < member.Pos() && c.Checker.FieldInitializedAt(sym, member, member.AsClassStaticBlockDeclaration().ReturnFlowNode) {
					delete(unready, sym)
				}
			}
		}
		if early {
			c.Bug(member, "initializer reads a field before initialization")
		}
	}
	if !static {
		for _, member := range members {
			if member.Kind == ast.KindConstructor && member.Body() != nil && len(unready) > 0 {
				for _, statement := range member.Body().AsBlock().Statements.Nodes {
					if inspect(statement, member) {
						c.Bug(statement, "constructor reads a field before initialization")
					}
				}
			}
		}
		return
	}
	for _, field := range unready {
		c.Bug(field, "static field is undefined when class initialization completes")
	}
}

func unreachableBranch(n, root *ast.Node) bool {
	for parent := n.Parent; parent != nil && parent != root; parent = parent.Parent {
		if ast.IsIfStatement(parent) {
			stmt := parent.AsIfStatement()
			if stmt.Expression.Kind == ast.KindFalseKeyword && n == stmt.ThenStatement ||
				stmt.Expression.Kind == ast.KindTrueKeyword && n == stmt.ElseStatement {
				return true
			}
		}
		n = parent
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

func invocation(c *checker.Checker, n *ast.Node) (*ast.Node, []*ast.Node) {
	if ast.IsTaggedTemplateExpression(n) {
		return n.AsTaggedTemplateExpression().Tag, c.GetEffectiveCallArguments(n)
	}
	return n.Expression(), n.Arguments()
}

type initializationFrame struct {
	*effects.Calls
	writes    map[*ast.Symbol][]*ast.BinaryExpression
	args      map[*ast.Symbol]*ast.Node
	remaining int
}

func (frame initializationFrame) targets(call *ast.Node, args map[*ast.Symbol]*ast.Node, visit func(*ast.Node, *ast.Node, []*ast.Node) bool) bool {
	if ast.IsAccessExpression(call) {
		sym := frame.Checker.GetSymbolAtLocation(call)
		if sym != nil && sym.Flags&ast.SymbolFlagsAccessor != 0 {
			for _, decl := range sym.Declarations {
				if (ast.IsGetAccessorDeclaration(decl) && !ast.IsWriteOnlyAccess(call) ||
					ast.IsSetAccessorDeclaration(decl) && ast.IsWriteAccess(call)) && visit(decl, call, nil) {
					return true
				}
			}
		}
		return false
	}
	target, actual := invocation(frame.Checker, call)
	frame.args, frame.remaining = args, 512
	return frame.expand(actual, func(values []*ast.Node) bool {
		return frame.invoke(call, target, values, visit)
	})
}

func (f *initializationFrame) invoke(call, target *ast.Node, actual []*ast.Node, visit func(*ast.Node, *ast.Node, []*ast.Node) bool) bool {
	c := f.Calls
	if formatter := c.Checker.SoundFormatterForCall(call); formatter != nil {
		return visit(formatter.Method, target, actual)
	}
	var decl *ast.Node
	if sig := c.Checker.GetResolvedSignature(call); sig != nil {
		decl = sig.Declaration()
	}
	if ast.IsNewExpression(call) {
		fn := c.Resolve(target, f.args)
		if fn == nil {
			fn = constructorOf(c.Context, target)
		}
		return visit(fn, target, actual)
	}
	target = ast.SkipOuterExpressions(target, ast.OEKAll)
	apply := func(fn *ast.Node, params []*ast.Node) bool {
		if len(params) < 2 {
			return f.functions(fn, nil, decl, f.args, visit)
		}
		return f.list(params[1], func(values []*ast.Node) bool {
			return f.functions(fn, values, decl, f.args, visit)
		})
	}
	if decl != nil && decl.Name() != nil && ast.IsIdentifier(decl.Name()) && c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(decl).Path()) {
		name := decl.Name().Text()
		if name == "apply" && ast.IsFunctionDeclaration(decl) && ast.IsModuleBlock(decl.Parent) &&
			decl.Parent.Parent.Name().Text() == "Reflect" && len(actual) > 0 {
			return apply(actual[0], actual[1:])
		} else if ast.IsAccessExpression(target) && ast.IsMethodSignatureDeclaration(decl) && ast.IsInterfaceDeclaration(decl.Parent) &&
			(decl.Parent.Name().Text() == "CallableFunction" || decl.Parent.Name().Text() == "Function") {
			switch name {
			case "bind":
				return false
			case "call":
				target, actual = target.Expression(), actual[min(1, len(actual)):]
			case "apply":
				return apply(target.Expression(), actual)
			}
		}
	}
	return f.functions(target, actual, decl, f.args, visit)
}

func (frame initializationFrame) functions(target *ast.Node, actual []*ast.Node, decl *ast.Node, args map[*ast.Symbol]*ast.Node, visit func(*ast.Node, *ast.Node, []*ast.Node) bool) bool {
	var resolve func(*ast.Node, []*ast.Node) bool
	c := frame.Calls
	frame.args, frame.remaining = args, 512
	resolve = func(expr *ast.Node, values []*ast.Node) bool {
		for {
			expr = ast.SkipOuterExpressions(expr, ast.OEKAll)
			if !frame.step(expr) {
				return false
			}
			if ast.IsIdentifier(expr) {
				sym := c.Checker.GetSymbolAtLocation(expr)
				if ast.IsShorthandPropertyAssignment(expr.Parent) {
					sym = c.Checker.GetShorthandAssignmentValueSymbol(expr.Parent)
					if sym != nil && sym.ValueDeclaration != nil && ast.IsFunctionDeclaration(sym.ValueDeclaration) {
						expr = sym.ValueDeclaration
						continue
					}
				}
				if sym != nil && sym.ValueDeclaration != nil {
					d := sym.ValueDeclaration
					if value := frame.args[sym]; value != nil && !ast.IsFunctionLike(value) && ast.IsParameterDeclaration(d) {
						expr = value
						continue
					}
					if ast.IsVariableDeclaration(d) && ast.IsVarConst(d) && d.Initializer() != nil {
						expr = d.Initializer()
						continue
					}
					if ast.IsBindingElement(d) {
						if frame.binding(d, func(item *ast.Node) bool { return item != nil && resolve(item, values) }) {
							return true
						}
					}
				}
			}
			if ast.IsElementAccessExpression(expr) {
				if frame.list(expr.Expression(), func(list []*ast.Node) bool {
					key := c.Checker.GetTypeAtLocation(expr.AsElementAccessExpression().ArgumentExpression)
					if checker.IsTypeUsableAsPropertyName(key) {
						if idx, err := strconv.Atoi(checker.GetPropertyNameFromType(key)); err == nil && idx >= 0 && idx < len(list) {
							return resolve(list[idx], values)
						}
					}
					for _, item := range list {
						if resolve(item, values) {
							return true
						}
					}
					return false
				}) {
					return true
				}
			}
			if ast.IsConditionalExpression(expr) {
				choice := expr.AsConditionalExpression()
				return resolve(choice.WhenTrue, values) || resolve(choice.WhenFalse, values)
			}
			if ast.IsBinaryExpression(expr) && expr.AsBinaryExpression().OperatorToken.Kind == ast.KindCommaToken {
				expr = expr.AsBinaryExpression().Right
				continue
			}
			if ast.IsLogicalOrCoalescingBinaryExpression(expr) {
				choice := expr.AsBinaryExpression()
				return choice.OperatorToken.Kind != ast.KindAmpersandAmpersandToken && resolve(choice.Left, values) || resolve(choice.Right, values)
			}
			if ast.IsCallExpression(expr) && ast.IsAccessExpression(ast.SkipParentheses(expr.Expression())) {
				if sig := c.Checker.GetResolvedSignature(expr); sig != nil {
					method := sig.Declaration()
					if method != nil && ast.IsMethodSignatureDeclaration(method) && ast.IsIdentifier(method.Name()) && method.Name().Text() == "bind" &&
						c.Program.IsSourceFileDefaultLibrary(ast.GetSourceFileOfNode(method).Path()) {
						return frame.expand(expr.Arguments(), func(bound []*ast.Node) bool {
							return resolve(ast.SkipParentheses(expr.Expression()).Expression(), slices.Concat(bound[min(1, len(bound)):], values))
						})
					}
				}
			}
			break
		}
		if ast.IsMethodDeclaration(expr) {
			return visit(expr, expr, values)
		}
		fn := c.Resolve(expr, frame.args)
		if fn == nil && ast.IsCallExpression(expr) {
			if frame.returns(expr, func(item *ast.Node) bool { return resolve(item, values) }) {
				return true
			}
		}
		if fn == nil && decl != nil && ast.IsFunctionLike(decl) && decl.Body() != nil &&
			(ast.IsMethodDeclaration(decl) || ast.IsCallExpression(expr) || ast.IsElementAccessExpression(expr) ||
				ast.IsPropertyAccessExpression(expr) && ast.IsObjectLiteralExpression(ast.SkipParentheses(expr.Expression()))) {
			fn = decl
		}
		return visit(fn, expr, values)
	}
	return resolve(target, actual)
}

func (f *initializationFrame) step(site *ast.Node) bool {
	f.remaining--
	if f.remaining == -1 {
		f.Review(site, "initialization analysis exceeded its budget")
	}
	return f.remaining >= 0
}

func (f *initializationFrame) returns(call *ast.Node, yield func(*ast.Node) bool) bool {
	fn := f.Resolve(call.Expression(), f.args)
	if fn == nil || ast.GetSourceFileOfNode(fn) != f.File || fn.Body() == nil || ast.IsAsyncFunction(fn) || fn.BodyData().AsteriskToken != nil {
		return false
	}
	return f.expand(call.Arguments(), func(actual []*ast.Node) bool {
		outer := f.args
		f.args = callbackArgs(f.Calls, fn, actual, outer)
		defer func() { f.args = outer }()
		params := fn.Parameters()
		if ast.GetThisParameter(fn) != nil {
			params = params[1:]
		}
		for i, param := range params {
			if param.Initializer() != nil && (i >= len(actual) || ast.IsOmittedExpression(actual[i]) ||
				f.Checker.IsTypeAssignableTo(f.Checker.GetUndefinedType(), f.Checker.GetTypeAtLocation(actual[i]))) {
				f.args[param.Symbol()] = param.Initializer()
			}
		}
		if !ast.IsBlock(fn.Body()) {
			return yield(fn.Body())
		}
		return ast.ForEachReturnStatement(fn.Body(), func(stmt *ast.Node) bool {
			return stmt.Expression() != nil && yield(stmt.Expression())
		})
	})
}

func (f *initializationFrame) bindingInitializers(pattern *ast.Node, visit func(*ast.Node) bool) bool {
	for _, item := range pattern.Elements() {
		if !ast.IsBindingElement(item) || item.Name() == nil {
			continue
		}
		if key := item.PropertyNameOrName(); ast.IsComputedPropertyName(key) && visit(key.Expression()) {
			return true
		}
		init := item.Initializer()
		if init != nil || ast.IsObjectBindingPattern(pattern) {
			if f.binding(item, func(value *ast.Node) bool {
				if value != nil && ast.IsGetAccessorDeclaration(value) {
					return value.Body() != nil && visit(value.Body())
				}
				return init != nil && value == init && !ast.IsFunctionLike(ast.SkipOuterExpressions(init, ast.OEKAll)) && visit(init)
			}) {
				return true
			}
		}
		if ast.IsBindingPattern(item.Name()) && f.bindingInitializers(item.Name(), visit) {
			return true
		}
	}
	return false
}

func (f *initializationFrame) binding(d *ast.Node, yield func(*ast.Node) bool) bool {
	selectValue := func(value *ast.Node) bool {
		if init := d.Initializer(); init != nil {
			if value == nil || ast.IsOmittedExpression(value) {
				return yield(init)
			}
			if f.Checker.IsTypeAssignableTo(f.Checker.GetUndefinedType(), f.Checker.GetTypeAtLocation(value)) && yield(init) {
				return true
			}
		}
		return yield(value)
	}
	return f.bindingSource(d, func(source *ast.Node) bool {
		if ast.IsObjectBindingPattern(d.Parent) {
			return f.bindingProperty(source, d, selectValue)
		}
		return f.list(source, func(items []*ast.Node) bool {
			idx := slices.Index(d.Parent.Elements(), d)
			if idx < 0 || idx >= len(items) {
				return selectValue(nil)
			}
			return selectValue(items[idx])
		})
	})
}

func (f *initializationFrame) bindingProperty(source, d *ast.Node, yield func(*ast.Node) bool) bool {
	if source == nil || d.AsBindingElement().DotDotDotToken != nil || !ast.IsPropertyName(d.PropertyNameOrName()) {
		return yield(nil)
	}
	name := ast.GetPropertyNameForPropertyNameNode(d.PropertyNameOrName())
	source = ast.SkipOuterExpressions(source, ast.OEKAll)
	if !f.step(source) {
		return false
	}
	if ast.IsIdentifier(source) {
		sym := f.Checker.GetSymbolAtLocation(source)
		if value := f.args[sym]; value != nil && ast.IsObjectLiteralExpression(value) {
			return f.bindingProperty(value, d, yield)
		}
		if sym != nil && sym.ValueDeclaration != nil && ast.IsVariableDeclaration(sym.ValueDeclaration) && ast.IsVarConst(sym.ValueDeclaration) {
			return yield(nil) || f.bindingProperty(sym.ValueDeclaration.Initializer(), d, yield)
		}
	}
	if !ast.IsObjectLiteralExpression(source) {
		return yield(nil)
	}
	root := source.Parent
	for ast.IsArrayLiteralExpression(root) || ast.IsObjectLiteralExpression(root) || ast.IsPropertyAssignment(root) {
		root = root.Parent
	}
	uncertain := !ast.IsCallExpression(root) && !ast.IsNewExpression(root) || name == ast.InternalSymbolNameMissing || name == "__proto__"
	found := false
	for _, prop := range source.AsObjectLiteralExpression().Properties.Nodes {
		if ast.IsSpreadAssignment(prop) {
			if f.bindingProperty(prop.Expression(), d, yield) {
				return true
			}
			uncertain = true
			continue
		}
		if prop.Name() == nil || !ast.IsPropertyName(prop.Name()) {
			uncertain = true
			continue
		}
		key := ast.GetPropertyNameForPropertyNameNode(prop.Name())
		if key == ast.InternalSymbolNameMissing {
			uncertain = true
		} else if key != name && name != ast.InternalSymbolNameMissing {
			continue
		}
		found = true
		switch prop.Kind {
		case ast.KindPropertyAssignment:
			if yield(prop.Initializer()) {
				return true
			}
		case ast.KindShorthandPropertyAssignment:
			if yield(prop.Name()) {
				return true
			}
		case ast.KindMethodDeclaration, ast.KindGetAccessor:
			uncertain = uncertain || ast.IsGetAccessorDeclaration(prop)
			if yield(prop) {
				return true
			}
		default:
			uncertain = true
		}
	}
	return (!found || uncertain) && yield(nil)
}

func (f *initializationFrame) bindingSource(d *ast.Node, yield func(*ast.Node) bool) bool {
	if !f.step(d) {
		return false
	}
	parent := d.Parent.Parent
	if ast.IsBindingElement(parent) {
		return f.binding(parent, yield)
	}
	if ast.IsParameterDeclaration(parent) {
		if value := f.args[parent.Symbol()]; value != nil {
			if ast.IsIdentifier(value) {
				if forwarded := f.args[f.Checker.GetSymbolAtLocation(value)]; forwarded != nil && ast.IsIdentifier(forwarded) &&
					f.Checker.GetTypeAtLocation(forwarded).Flags()&checker.TypeFlagsUndefined != 0 {
					value = forwarded
				}
			}
			if init := parent.Initializer(); init != nil {
				t := f.Checker.GetTypeAtLocation(value)
				if t.Flags()&checker.TypeFlagsUndefined != 0 {
					return yield(init)
				}
				if f.Checker.IsTypeAssignableTo(f.Checker.GetUndefinedType(), t) && yield(init) {
					return true
				}
			}
			return yield(value)
		}
	}
	return yield(parent.Initializer())
}

func tupleBinding(c *lab.Context, n *ast.Node) *ast.Symbol {
	seen := map[*ast.Symbol]bool{}
	for {
		n = ast.SkipOuterExpressions(n, ast.OEKAll)
		if !ast.IsIdentifier(n) {
			return nil
		}
		sym := c.Checker.GetSymbolAtLocation(n)
		if sym == nil || seen[sym] || sym.ValueDeclaration == nil || !ast.IsVariableDeclaration(sym.ValueDeclaration) || !ast.IsVarConst(sym.ValueDeclaration) {
			return nil
		}
		init := sym.ValueDeclaration.Initializer()
		if init == nil || !ast.IsIdentifier(ast.SkipOuterExpressions(init, ast.OEKAll)) {
			return sym
		}
		seen[sym] = true
		n = init
	}
}

func (f *initializationFrame) list(n *ast.Node, yield func([]*ast.Node) bool) bool {
	if n == nil {
		return yield(nil)
	}
	if !f.step(n) {
		return false
	}
	n = ast.SkipOuterExpressions(n, ast.OEKAll)
	switch {
	case ast.IsArrayLiteralExpression(n):
		if len(n.Elements()) == 0 {
			return yield([]*ast.Node{})
		}
		return f.expand(n.Elements(), yield)
	case ast.IsConditionalExpression(n):
		choice := n.AsConditionalExpression()
		return f.list(choice.WhenTrue, yield) || f.list(choice.WhenFalse, yield)
	case ast.IsIdentifier(n):
		sym := f.Checker.GetSymbolAtLocation(n)
		if sym != nil && sym.ValueDeclaration != nil {
			decl := sym.ValueDeclaration
			switch {
			case ast.IsParameterDeclaration(decl) && f.args[sym] != nil:
				return f.list(f.args[sym], yield)
			case ast.IsBindingElement(decl):
				if decl.AsBindingElement().DotDotDotToken != nil && ast.IsArrayBindingPattern(decl.Parent) {
					idx := slices.Index(decl.Parent.Elements(), decl)
					return f.bindingSource(decl, func(source *ast.Node) bool {
						return f.list(source, func(items []*ast.Node) bool { return yield(items[min(idx, len(items)):]) })
					})
				}
				return f.binding(decl, func(item *ast.Node) bool { return f.list(item, yield) })
			case ast.IsVariableDeclaration(decl) && ast.IsVarConst(decl):
				if writes := f.writes[sym]; len(writes) > 0 {
					return f.list(decl.Initializer(), func(items []*ast.Node) bool {
						if yield(items) {
							return true
						}
						for _, write := range writes {
							key := f.Checker.GetTypeAtLocation(write.Left.AsElementAccessExpression().ArgumentExpression)
							for i := range items {
								if checker.IsTypeUsableAsPropertyName(key) && checker.GetPropertyNameFromType(key) != strconv.Itoa(i) {
									continue
								}
								if !f.step(write.Left) {
									return false
								}
								changed := slices.Clone(items)
								changed[i] = write.Right
								if yield(changed) {
									return true
								}
							}
						}
						return false
					})
				}
				return f.list(decl.Initializer(), yield)
			}
		}
	case ast.IsCallExpression(n):
		known := false
		if f.returns(n, func(item *ast.Node) bool {
			known = true
			return f.list(item, yield)
		}) {
			return true
		}
		if known {
			return false
		}
	}
	return yield(nil)
}

func (f *initializationFrame) expand(items []*ast.Node, yield func([]*ast.Node) bool) bool {
	i := slices.IndexFunc(items, ast.IsSpreadElement)
	if i < 0 {
		return yield(items)
	}
	if i == len(items)-1 {
		t := f.Checker.GetTypeAtLocation(items[i].Expression())
		if f.Checker.IsArrayType(t) && f.Checker.GetTypeArguments(t)[0].Flags()&checker.TypeFlagsPrimitive != 0 {
			return yield(items)
		}
	}
	return f.list(items[i].Expression(), func(values []*ast.Node) bool {
		if values == nil {
			values = items[i : i+1]
		}
		return f.expand(items[i+1:], func(tail []*ast.Node) bool {
			return yield(slices.Concat(items[:i], values, tail))
		})
	})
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

func mayBeCallback(c *effects.Calls, n *ast.Node) bool {
	return len(c.Checker.GetCallSignatures(c.Checker.GetNonNullableType(c.Checker.GetTypeAtLocation(n)))) != 0
}

func callbackArgs(c *effects.Calls, callee *ast.Node, actual []*ast.Node, args map[*ast.Symbol]*ast.Node) map[*ast.Symbol]*ast.Node {
	bound := map[*ast.Symbol]*ast.Node{}
	maps.Copy(bound, args)
	params := callee.Parameters()
	if ast.GetThisParameter(callee) != nil {
		params = params[1:]
	}
	for i, param := range params {
		if i >= len(actual) || ast.IsSpreadElement(actual[i]) || param.Name() == nil {
			break
		}
		if ast.IsBindingPattern(param.Name()) || ast.IsIdentifier(param.Name()) && checker.IsTupleType(c.Checker.GetTypeAtLocation(param.Name())) {
			bound[param.Symbol()] = actual[i]
			continue
		}
		if len(params) == 1 && param.Initializer() == nil && param.AsParameterDeclaration().DotDotDotToken == nil &&
			(ast.IsObjectLiteralExpression(actual[i]) || ast.IsIdentifier(actual[i]) && c.Checker.GetTypeAtLocation(actual[i]).Flags()&checker.TypeFlagsUndefined != 0) {
			body := callee.Body()
			if ast.IsBlock(body) && len(body.Statements()) == 1 && ast.IsReturnStatement(body.Statements()[0]) {
				body = body.Statements()[0].Expression()
			}
			if body != nil && ast.IsCallExpression(body) && ast.IsIdentifier(body.Expression()) && len(body.Arguments()) == 1 && ast.IsIdentifier(body.Arguments()[0]) &&
				c.Checker.GetSymbolAtLocation(body.Arguments()[0]) == param.Symbol() {
				bound[param.Symbol()] = actual[i]
				continue
			}
		}
		value := c.Resolve(actual[i], args)
		if value == nil && mayBeCallback(c, actual[i]) {
			value = actual[i]
		}
		if value != nil && c.Argument(callee, i).Timing == effects.Immediate {
			bound[c.Checker.GetSymbolAtLocation(param.Name())] = value
		}
	}
	return bound
}

func walkImmediate(root *ast.Node, visit func(*ast.Node)) {
	walkScope(root, true, visit)
}

func walkScope(root *ast.Node, stopAtAwait bool, visit func(*ast.Node)) {
	var walk ast.Visitor
	walk = func(n *ast.Node) bool {
		if ast.IsTypeNode(n) || n != root && ast.IsFunctionLike(n) {
			return false
		}
		visit(n)
		return n.ForEachChild(walk) || stopAtAwait && ast.IsAwaitExpression(n)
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
