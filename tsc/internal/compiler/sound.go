package compiler

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/printer"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/effects"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s06"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s11"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s16"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s17"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s18"
)

const soundBindingPrefix = "\n/* @sound runtime "

func (p *Program) SoundAssumptions() []*ast.Diagnostic {
	var result []*ast.Diagnostic
	for _, file := range p.SourceFiles() {
		if p.IsSourceFileDefaultLibrary(file.Path()) {
			continue
		}
		record := func(node *ast.Node, what string) {
			loc := node.Loc.WithPos(scanner.GetTokenPosOfNode(node, file, false))
			result = append(result, ast.NewDiagnostic(file, loc, diagnostics.Sound_mode_Colon_cannot_prove_0, what))
		}
		if !p.Options().Sound.IsTrue() || !soundlab.IsProjectSource(p, file) || p.SkipTypeChecking(file, false) {
			record(file.AsNode(), "the implementation of "+file.FileName()+" from checked source")
			continue
		}
		for _, spec := range file.Imports() {
			if ast.IsTypeOnlyImportOrExportDeclaration(spec.Parent) {
				continue
			}
			mod := p.GetResolvedModuleFromModuleSpecifier(file, spec)
			if mod == nil || !soundlab.IsProjectSource(p, p.GetSourceFileForResolvedModule(mod.ResolvedFileName)) {
				record(spec, "the runtime behavior of "+spec.Text()+" from its declaration")
			}
		}
		soundlab.Walk(file.AsNode(), func(node *ast.Node) {
			if node.Flags&ast.NodeFlagsAmbient != 0 && node.Parent != nil && node.Parent.Flags&ast.NodeFlagsAmbient == 0 {
				record(node, "the implementation of an ambient declaration")
			}
			if ast.IsCallExpression(node) && node.Expression().Kind == ast.KindImportKeyword &&
				(len(node.Arguments()) == 0 || !ast.IsStringLiteralLike(node.Arguments()[0])) {
				record(node, "the target of a dynamic import")
			}
		})
	}
	return result
}

func soundIdentity(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimPrefix(text, "\ufeff"))))
}

func (p *Program) soundLinks(file *ast.SourceFile) string {
	var links strings.Builder
	for _, spec := range file.Imports() {
		if ast.IsTypeOnlyImportOrExportDeclaration(spec.Parent) {
			continue
		}
		mod := p.GetResolvedModuleFromModuleSpecifier(file, spec)
		if mod == nil {
			continue
		}
		dep := p.GetSourceFileForResolvedModule(mod.ResolvedFileName)
		if !soundlab.IsProjectSource(p, dep) && (dep == nil || !strings.HasPrefix(dep.Text(), core.SoundContractHeader)) {
			continue
		}
		fmt.Fprintf(&links, "\nimport /* @sound link %s */ \"%s\";", soundIdentity(dep.Text()), printer.EscapeString(spec.Text(), printer.QuoteCharDoubleQuote))
	}
	fmt.Fprintf(&links, "\n/* @sound source %s */", soundIdentity(file.Text()))
	return links.String()
}

func soundBinding(declaration, runtime string, target core.ScriptTarget) string {
	return fmt.Sprintf("%s%d %s %s */\n", soundBindingPrefix, target, soundIdentity(declaration), soundIdentity(runtime))
}

func matchesSoundBinding(text, runtime string, offset int) bool {
	if offset < 0 || !strings.HasPrefix(text, core.SoundContractHeader) {
		return false
	}
	var target core.ScriptTarget
	if _, err := fmt.Sscanf(text[offset+len(soundBindingPrefix):], "%d", &target); err != nil ||
		(target < core.ScriptTargetES2015 || target > core.ScriptTargetLatestStandard) && target != core.ScriptTargetESNext {
		return false
	}
	return text[offset:] == soundBinding(text[:offset], runtime, target)
}

func (p *Program) soundModuleDiagnostics(file *ast.SourceFile) []*ast.Diagnostic {
	if !soundlab.IsProjectSource(p, file) || len(file.Imports()) == 0 {
		return nil
	}
	var resolver *module.Resolver
	var result []*ast.Diagnostic
	seen := map[*ast.SourceFile]bool{}
	mismatch := func(site, spec *ast.Node) {
		loc := site.Loc.WithPos(scanner.GetTokenPosOfNode(site, file, false))
		result = append(result, ast.NewDiagnostic(file, loc, diagnostics.Sound_mode_Colon_runtime_module_does_not_match_the_checked_declaration_for_0, spec.Text()))
	}
	var visit func(*ast.SourceFile, *ast.Node, *ast.Node)
	visit = func(from *ast.SourceFile, spec, site *ast.Node) {
		var expected string
		if from.IsDeclarationFile && strings.HasPrefix(from.Text(), core.SoundContractHeader) {
			trivia := from.Text()[spec.Pos():scanner.GetTokenPosOfNode(spec, from, false)]
			if hash, ok := strings.CutPrefix(strings.TrimSpace(trivia), "/* @sound link "); ok {
				expected = strings.TrimSuffix(hash, " */")
			}
		}
		mod := p.GetResolvedModuleFromModuleSpecifier(from, spec)
		var decl *ast.SourceFile
		if mod != nil {
			decl = p.GetSourceFileForResolvedModule(mod.ResolvedFileName)
		}
		if decl == nil || !decl.IsDeclarationFile {
			if expected != "" {
				mismatch(site, spec)
			}
			return
		}
		text := decl.Text()
		tail := text[max(0, len(text)-len(soundBindingPrefix)-4*sha256.Size-16):]
		if expected != "" || strings.HasPrefix(text, "/* @sound contract ") || strings.Contains(tail, soundBindingPrefix) {
			if resolver == nil {
				opts := p.Options().Clone()
				opts.NoDtsResolution = core.TSTrue
				resolver = module.NewResolver(p.Host(), opts, "", "", nil)
			}
			js, _ := resolver.ResolveModuleName(spec.Text(), from.FileName(), p.GetModeForUsageLocation(from, spec), nil)
			var runtime string
			var found bool
			if js != nil && js.ResolvedFileName != "" {
				runtime, found = p.FS().ReadFile(js.ResolvedFileName)
			}
			i := strings.LastIndex(text, soundBindingPrefix)
			if !found || !matchesSoundBinding(text, runtime, i) ||
				expected != "" && !strings.HasSuffix(text[:i], "\n/* @sound source "+expected+" */") && soundIdentity(text) != expected {
				mismatch(site, spec)
			}
		}
		if !seen[decl] {
			seen[decl] = true
			for _, dep := range decl.Imports() {
				visit(decl, dep, site)
			}
		}
	}
	for _, spec := range file.Imports() {
		if !ast.IsTypeOnlyImportOrExportDeclaration(spec.Parent) {
			visit(file, spec, spec)
		}
	}
	return result
}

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
			if f.File == file.FileName() {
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
	if requirement := checker.SoundRequirement(param); requirement != "" {
		return "requires " + requirement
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
