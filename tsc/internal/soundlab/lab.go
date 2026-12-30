package soundlab

import (
	"cmp"
	"context"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/module"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/vfs"
)

type Program interface {
	checker.Program
	GetResolvedModuleFromModuleSpecifier(file ast.HasFileName, specifier *ast.StringLiteralLike) *module.ResolvedModule
	IsSourceFileFromExternalLibrary(file *ast.SourceFile) bool
	GetTypeCheckerForFile(ctx context.Context, file *ast.SourceFile) (*checker.Checker, func())
	FS() vfs.FS
}

type Finding struct {
	Rule, Kind, File, Message string
	Line, Column              int
	Location                  core.TextRange
}

type Context struct {
	Program Program
	File    *ast.SourceFile
	Checker *checker.Checker
	rule    string
	results []Finding
}

type Rule struct {
	ID      string
	Analyze func(*Context)
}

func (c *Context) Bug(node *ast.Node, message string) {
	c.report("bug", node, message)
}

func (c *Context) Review(node *ast.Node, message string) {
	c.report("review", node, message)
}

func (c *Context) report(kind string, node *ast.Node, message string) {
	file := ast.GetSourceFileOfNode(node)
	pos := scanner.GetTokenPosOfNode(node, file, false)
	line, col := scanner.GetECMALineAndUTF16CharacterOfPosition(file, pos)
	c.results = append(c.results, Finding{
		Rule: c.rule, Kind: kind, File: file.FileName(), Line: line + 1, Column: int(col) + 1, Message: message,
		Location: core.NewTextRange(pos, node.End()),
	})
}

func Walk(root *ast.Node, visit func(*ast.Node)) {
	if root == nil {
		return
	}
	var walk ast.Visitor
	walk = func(n *ast.Node) bool {
		visit(n)
		return n.ForEachChild(walk)
	}
	walk(root)
}

func IsProjectSource(program Program, file *ast.SourceFile) bool {
	return file != nil && !file.IsDeclarationFile && !program.IsSourceFileFromExternalLibrary(file) && !ast.IsInJSFile(file.AsNode())
}

func IsRuleDiagnostic(d *ast.Diagnostic) bool {
	return d.Code() >= 100076 && d.Code() <= 100080
}

func (c *Context) Analyze(rules ...Rule) []Finding {
	c.results = nil
	for _, rule := range rules {
		c.rule = rule.ID
		rule.Analyze(c)
	}
	return c.results
}

func Run(ctx context.Context, program Program, rules ...Rule) []Finding {
	if program.Options().Sound != core.TSTrue {
		return nil
	}
	var findings []Finding
	for _, file := range program.SourceFiles() {
		if !IsProjectSource(program, file) {
			continue
		}
		check, done := program.GetTypeCheckerForFile(ctx, file)
		c := Context{Program: program, File: file, Checker: check}
		findings = append(findings, c.Analyze(rules...)...)
		done()
	}
	slices.SortFunc(findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Message, b.Message))
	})
	return slices.Compact(findings)
}
