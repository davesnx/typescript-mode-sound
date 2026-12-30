package compiler

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s06"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s11"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s16"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s17"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s18"
)

func (p *Program) soundDiagnostics(check *checker.Checker, file *ast.SourceFile) []*ast.Diagnostic {
	if !soundlab.IsProjectSource(p, file) {
		return nil
	}
	c := soundlab.Context{Program: p, File: file, Checker: check}
	var result []*ast.Diagnostic
	for _, rule := range []struct {
		analyze func(*soundlab.Context)
		message *diagnostics.Message
	}{
		{s06.Analyze, diagnostics.Sound_mode_S6_Colon_0},
		{s11.Analyze, diagnostics.Sound_mode_S11_Colon_0},
		{s16.Analyze, diagnostics.Sound_mode_S16_Colon_0},
		{s17.Analyze, diagnostics.Sound_mode_S17_Colon_0},
		{s18.Analyze, diagnostics.Sound_mode_S18_Colon_0},
	} {
		for _, f := range c.Analyze(soundlab.Rule{Analyze: rule.analyze}) {
			if f.Kind == "bug" && f.File == file.FileName() {
				result = append(result, ast.NewDiagnostic(file, f.Location, rule.message, f.Message))
			}
		}
	}
	return result
}

func (p *Program) SoundParameterEffect(check *checker.Checker, param *ast.Node) string {
	file := ast.GetSourceFileOfNode(param)
	if !soundlab.IsProjectSource(p, file) || len(file.Diagnostics()) != 0 {
		return ""
	}
	calls := effects.Calls{Context: &soundlab.Context{Program: p, File: file, Checker: check}}
	return calls.ParameterEffect(param)
}

func (p *Program) SoundEscapes(check *checker.Checker, block *ast.Node) *checker.Type {
	file := ast.GetSourceFileOfNode(block)
	if !soundlab.IsProjectSource(p, file) || len(file.Diagnostics()) != 0 {
		return check.GetUnknownType()
	}
	c := soundlab.Context{Program: p, File: file, Checker: check}
	if ast.IsCallExpression(block) {
		return s17.InferredCallRejection(&c, block)
	}
	if ast.IsAsyncFunction(block) {
		return s17.InferredAsyncRejection(&c, block)
	}
	var escapes []effects.Escape
	var complete bool
	if ast.IsFunctionLikeDeclaration(block) {
		escapes, complete = effects.Throws(&c, block)
	} else {
		escapes, complete = effects.BlockThrows(&c, block)
	}
	if !complete {
		return check.GetUnknownType()
	}
	var types []*checker.Type
	for _, e := range escapes {
		t := e.Type
		if t == nil && e.Value != nil {
			t = check.GetTypeAtLocation(e.Value)
		}
		if t == nil || t.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
			return check.GetUnknownType()
		}
		types = append(types, t)
	}
	return check.GetUnionType(types)
}
