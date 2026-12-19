package effects

import (
	"maps"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
)

func valueParameters(fn *ast.Node) []*ast.Node {
	params := fn.Parameters()
	if ast.GetThisParameter(fn) != nil {
		return params[1:]
	}
	return params
}

func implementation(fn *ast.Node) *ast.Node {
	if fn.Body() != nil {
		return fn
	}
	if ast.IsFunctionTypeNode(fn) || ast.IsCallSignatureDeclaration(fn) {
		annotation := fn
		if ast.IsCallSignatureDeclaration(fn) && ast.IsTypeLiteralNode(fn.Parent) {
			annotation = fn.Parent
		}
		v := annotation.Parent
		if ast.IsVariableDeclaration(v) && ast.IsVarConst(v) && v.Type() == annotation && v.Initializer() != nil {
			init := ast.SkipParentheses(v.Initializer())
			if ast.IsArrowFunction(init) || ast.IsFunctionExpression(init) {
				return init
			}
		}
	} else if fn.Symbol() != nil {
		for _, candidate := range fn.Symbol().Declarations {
			if candidate.Kind == fn.Kind && candidate.Parent == fn.Parent && candidate.Body() != nil {
				return candidate
			}
		}
	}
	return nil
}

func (c *Calls) ParameterEffect(param *ast.Node) string {
	if !ast.IsFunctionLike(param.Parent) || !ast.IsIdentifier(param.Name()) || param.AsParameterDeclaration().DotDotDotToken != nil {
		return ""
	}
	fn := implementation(param.Parent)
	if fn == nil || fn.BodyData().AsteriskToken != nil {
		return ""
	}
	index := slices.Index(valueParameters(param.Parent), param)
	params := valueParameters(fn)
	if index < 0 || index >= len(params) || params[index].Initializer() != nil {
		return ""
	}
	t := c.Checker.GetTypeAtLocation(param)
	if t == nil || t.Flags()&checker.TypeFlagsPrimitive != 0 {
		return ""
	}
	arg := c.Argument(fn, index)
	if arg.Unresolved || arg.Timing == Escapes {
		return ""
	}
	if len(arg.Writes) != 0 {
		if arg.Timing != Unused {
			return ""
		}
		names := slices.Sorted(maps.Keys(arg.Writes))
		for _, name := range names {
			if !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
				return ""
			}
		}
		if len(names) == 1 && arg.Writes[names[0]] == Deletes && !arg.ConditionalWrite && !ast.IsAsyncFunction(fn) {
			return "deletes " + names[0]
		}
		return "writes " + strings.Join(names, ",")
	}
	if arg.Timing == Unused {
		return "reads"
	}
	if len(c.Checker.GetCallSignatures(c.Checker.GetNonNullableType(t))) == 0 {
		return ""
	}
	switch arg.Timing {
	case Immediate:
		return "calls"
	case Deferred:
		if len(params) == 1 && !ast.IsAsyncFunction(fn) && c.returnsCallback(returnedExpression(fn), c.Checker.GetSymbolAtLocation(params[index].Name())) {
			return "returns"
		}
		return "deferred"
	default:
		return ""
	}
}

func (c *Calls) CallArgument(call, fn *ast.Node, index int) Argument {
	if fn != nil && fn.Body() != nil {
		return c.Argument(fn, index)
	}
	return c.DeclaredArgument(call, index)
}

func (c *Calls) DeclaredArgument(call *ast.Node, index int) Argument {
	unknown := Argument{Timing: Escapes, Unresolved: true}
	if ast.IsCallOrNewExpression(call) {
		for i, arg := range call.Arguments() {
			if i > index {
				break
			}
			if ast.IsSpreadElement(arg) {
				return unknown
			}
		}
	}
	sig := c.Checker.GetResolvedSignature(call)
	if sig == nil || sig.Declaration() == nil || sig.Declaration().FunctionLikeData() == nil {
		return unknown
	}
	fn := sig.Declaration()
	file := ast.GetSourceFileOfNode(fn)
	if file == nil || !file.IsDeclarationFile || !strings.HasPrefix(file.Text(), core.SoundContractHeader) || len(file.Diagnostics()) != 0 || c.Program.IsSourceFileDefaultLibrary(file.Path()) {
		return unknown
	}
	params := valueParameters(fn)
	if index >= len(params) || !ast.IsParameterDeclaration(params[index]) || params[index].AsParameterDeclaration().DotDotDotToken != nil {
		return unknown
	}
	param := params[index]
	trivia := file.Text()[param.Pos():scanner.GetTokenPosOfNode(param, file, false)]
	const prefix = "/* @sound "
	if strings.Count(trivia, prefix) != 1 || c.Checker.GetTypeAtLocation(ast.GetInvokedExpression(call)).IsUnion() {
		return unknown
	}
	var tag string
	factory := &ast.NodeFactory{}
	comments := slices.Collect(scanner.GetTrailingCommentRanges(factory, file.Text(), param.Pos()))
	comments = slices.AppendSeq(comments, scanner.GetLeadingCommentRanges(factory, file.Text(), param.Pos()))
	for _, comment := range comments {
		text := file.Text()[comment.Pos():comment.End()]
		if len(text) > len(prefix)+3 && strings.HasPrefix(text, prefix) && strings.HasSuffix(text, " */") {
			tag = text[len(prefix) : len(text)-3]
			break
		}
	}
	switch tag {
	case "calls":
		return Argument{Timing: Immediate}
	case "deferred":
		return Argument{Timing: Deferred}
	case "returns":
		return Argument{Timing: Deferred, ReturnsCallback: true}
	case "reads":
		return Argument{}
	}
	action, properties, ok := strings.Cut(tag, " ")
	if !ok || action != "deletes" && action != "writes" {
		return unknown
	}
	writes := map[string]Write{}
	for name := range strings.SplitSeq(properties, ",") {
		if !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
			return unknown
		}
		writes[name] = core.IfElse(action == "deletes", Deletes, MayWrite)
	}
	return Argument{Writes: writes}
}
