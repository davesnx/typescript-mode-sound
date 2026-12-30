package s16

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
)

func Analyze(c *lab.Context) {
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if !ast.IsFunctionLike(n) || n.Body() == nil || n.BodyData().AsteriskToken != nil ||
			ast.HasSyntacticModifier(n, ast.ModifierFlagsAsync) {
			return
		}
		contracts := ThrowsTypes(n, c.File)
		if len(contracts) == 0 {
			return
		}
		errors, complete := effects.Throws(c, n)
		if !complete {
			c.Review(n, "throws analysis exceeded its budget")
			return
		}
		for _, contract := range contracts {
			if contract.Kind == ast.KindUnknownKeyword {
				return
			}
		}
		for _, e := range errors {
			if e.Value == nil && e.Type == nil {
				c.Review(e.Site, "escaping error has no proved throws type")
				continue
			}
			t := escapeType(c, e)
			proved := false
			uncertain := t == nil || t.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0
			for _, contract := range contracts {
				want := c.Checker.GetTypeAtLocation(contract)
				if want == nil || want.Flags()&checker.TypeFlagsAny != 0 {
					uncertain = true
				} else if t != nil && c.Checker.IsTypeAssignableTo(t, want) {
					proved = true
					break
				}
			}
			if !proved && uncertain {
				c.Review(e.Site, "could not resolve thrown value or @throws type")
			} else if !proved {
				c.Bug(e.Site, "escaping throw is outside the declared throws contract")
			}
		}
	})
}

func escapeType(c *lab.Context, e effects.Escape) *checker.Type {
	if e.Type != nil {
		return e.Type
	}
	if e.Value != nil {
		return c.Checker.GetTypeAtLocation(e.Value)
	}
	return nil
}

func ThrowsTypes(n *ast.Node, file *ast.SourceFile) []*ast.Node {
	if native := ast.GetThrowsType(n); native != nil {
		return []*ast.Node{native}
	}
	var types []*ast.Node
	for _, doc := range n.JSDoc(file) {
		if tags := doc.AsJSDoc().Tags; tags != nil {
			for _, tag := range tags.Nodes {
				if tag.Kind == ast.KindJSDocThrowsTag {
					typ := tag.AsJSDocThrowsTag().TypeExpression
					if typ != nil && typ.Kind == ast.KindJSDocTypeExpression {
						typ = typ.AsJSDocTypeExpression().Type
					}
					if typ != nil {
						types = append(types, typ)
					}
				}
			}
		}
	}
	return types
}
