# AST, diagnostics, binder (from tsgo-survey descendant); paths relative to tsc/

## AST
- Kinds (internal/ast/kind_generated.go): VariableStatement:273, VariableDeclaration:290, FunctionDeclaration:292, ArrowFunction:247, CallExpression:241, ObjectLiteralExpression:238, PropertyAccessExpression:239, InterfaceDeclaration:294, TypeAliasDeclaration:295, EnumDeclaration:296, ClassDeclaration:293, UnionType:218, LiteralType:227, TypeParameter:192, TypeReference:209.
- Type annotation = `.Type` field; accessor `(n *Node) Type() *Node` ast.go:629.
- Walk: `type Visitor func(*Node) bool` ast.go:29; `(n *Node) ForEachChild(v Visitor) bool` ast_generated.go:8691. Pattern (emitresolver.go:816-828): recursive closure calling n.ForEachChild(visit); return false.
- Text: `(n *Node) Text() string` ast.go:273. Pos/End ast.go:194-195. Line/col: scanner.GetECMALineAndByteOffsetOfPosition (scanner.go:2695), scanner.ComputeLineOfPosition (2655).
- SourceFile ast.go:2446-2486: Statements *NodeList (2457), diagnostics (2465).
- Parser: `parser.ParseSourceFile(opts ast.SourceFileParseOptions, text string, kind core.ScriptKind) *ast.SourceFile` parser.go:135.

## Diagnostics
- ast.Diagnostic internal/ast/diagnostic.go:34-56. Constructors: NewDiagnostic(file, loc, message *diagnostics.Message, args...):218, NewDiagnosticFromText:194, NewDiagnosticChain:232, NewCompilerDiagnostic:239, NewExternalDiagnostic:247.
- Messages: internal/diagnostics/diagnosticMessages.json + extraDiagnosticMessages.json (Go-port-specific) merged in generate.go:93 -> diagnostics_generated.go; `go generate` directive diagnostics.go:16; `npx hereby generate` = `go generate -v ./...` in tsc (Herebyfile.mjs:379-387).
- Ad-hoc: diagnostics.NewAdHocMessage (diagnostics.go:152, code -1) - only used by harness/api; checker always uses generated constants. Add new sound messages to extraDiagnosticMessages.json and regenerate.
- Program collection (internal/compiler/program.go): GetSyntacticDiagnostics:722, GetBindDiagnostics:766, GetSemanticDiagnostics:777, GetSuggestionDiagnostics:790, GetProgramDiagnostics:794, GetGlobalDiagnostics:1426. CLI reporter: internal/execute/tsc/diagnostics.go:27 CreateDiagnosticReporter; internal/diagnosticwriter.

## Binder
- ast.Symbol internal/ast/symbol.go:10-21 (Flags, Name, Declarations, ValueDeclaration, Members, Exports, Parent); SymbolTable map[string]*Symbol :45.
- binder.BindSourceFile(file) binder.go:95, idempotent (IsBound/BindOnce). Locals via ast.GetLocals(container) utilities.go:61; node.Symbol() ast.go:241.
- binder.NameResolver (nameresolver.go:9-24) is dependency-injected (Globals, Lookup, Error, GetSymbolOfDeclaration...); Resolve(location, name, meaning, nameNotFoundMessage, isUse, excludeGlobals) *ast.Symbol :25. Checker wires it in createNameResolver checker.go:1506-1521 (resolveName field checker.go:660, bound :973).
- Conclusion: sound/ can bind with binder.BindSourceFile and build its own NameResolver without checker.Checker.
