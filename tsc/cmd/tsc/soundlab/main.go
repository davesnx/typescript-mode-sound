package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/locale"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s01"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s02"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s03"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s04"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s05"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s06"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s07"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s08"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s09"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s10"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s11"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s12"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s13"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s14"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s15"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s16"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s17"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s18"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s19"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s20"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s21"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s22"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/s23"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"
)

var rules = []soundlab.Rule{
	{ID: "S1", Analyze: s01.Analyze},
	{ID: "S2", Analyze: s02.Analyze},
	{ID: "S3", Analyze: s03.Analyze},
	{ID: "S4", Analyze: s04.Analyze},
	{ID: "S5", Analyze: s05.Analyze},
	{ID: "S6", Analyze: s06.Analyze},
	{ID: "S7", Analyze: s07.Analyze},
	{ID: "S8", Analyze: s08.Analyze},
	{ID: "S9", Analyze: s09.Analyze},
	{ID: "S10", Analyze: s10.Analyze},
	{ID: "S11", Analyze: s11.Analyze},
	{ID: "S12", Analyze: s12.Analyze},
	{ID: "S13", Analyze: s13.Analyze},
	{ID: "S14", Analyze: s14.Analyze},
	{ID: "S15", Analyze: s15.Analyze},
	{ID: "S16", Analyze: s16.Analyze},
	{ID: "S17", Analyze: s17.Analyze},
	{ID: "S18", Analyze: s18.Analyze},
	{ID: "S19", Analyze: s19.Analyze},
	{ID: "S20", Analyze: s20.Analyze},
	{ID: "S21", Analyze: s21.Analyze},
	{ID: "S22", Analyze: s22.Analyze},
	{ID: "S23", Analyze: s23.Analyze},
}

func main() {
	project := flag.String("p", "tsconfig.json", "project directory or tsconfig file (forces --sound --noEmit)")
	filter := flag.String("rules", "", "comma-separated rule IDs, e.g. S6,S11,S16,S17,S18 (default: all)")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	os.Exit(run(context.Background(), *project, *filter, os.Stdout, os.Stderr))
}

func run(ctx context.Context, project, filter string, out, stderr io.Writer) int {
	selected := rules
	if filter != "" {
		selected = nil
		for name := range strings.SplitSeq(filter, ",") {
			id := strings.ToUpper(strings.TrimSpace(name))
			index := slices.IndexFunc(rules, func(rule soundlab.Rule) bool { return rule.ID == id })
			if index < 0 {
				fmt.Fprintf(stderr, "unknown rule %q (expected S1 through S23)\n", name)
				return 2
			}
			if !slices.ContainsFunc(selected, func(rule soundlab.Rule) bool { return rule.ID == id }) {
				selected = append(selected, rules[index])
			}
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	fs := bundled.WrapFS(osvfs.FS())
	host := compiler.NewCompilerHost(cwd, fs, bundled.LibPath(), nil, nil, nil)
	path := tspath.GetNormalizedAbsolutePath(project, cwd)
	if fs.DirectoryExists(path) {
		path = tspath.CombinePaths(path, "tsconfig.json")
	}
	opts := &core.CompilerOptions{Sound: core.TSTrue, NoEmit: core.TSTrue, NoCheck: core.TSFalse}
	config, errors := tsoptions.GetParsedCommandLineOfConfigFile(path, opts, nil, host, nil)
	if len(errors) > 0 {
		printDiagnostics(stderr, errors)
		return 2
	}
	if errors := config.GetConfigFileParsingDiagnostics(); len(errors) > 0 {
		printDiagnostics(stderr, errors)
		return 2
	}
	p := compiler.NewProgram(compiler.ProgramOptions{Host: host, Config: config})
	p.BindSourceFiles()
	if errors := p.GetSyntacticDiagnostics(ctx, nil); len(errors) > 0 {
		printDiagnostics(stderr, errors)
		return 2
	}
	diagnostics := compiler.SortAndDeduplicateDiagnostics(slices.Concat(
		p.GetProgramDiagnostics(), p.GetGlobalDiagnostics(ctx), p.GetSemanticDiagnostics(ctx, nil),
	))
	diagnostics = slices.DeleteFunc(diagnostics, soundlab.IsRuleDiagnostic)
	printDiagnostics(stderr, diagnostics)
	findings := soundlab.Run(ctx, p, selected...)
	bugs := 0
	for _, f := range findings {
		fmt.Fprintf(out, "%s:%d:%d %s %s: %s\n", f.File, f.Line, f.Column, f.Rule, f.Kind, f.Message)
		if f.Kind == "bug" {
			bugs++
		}
	}
	fmt.Fprintf(out, "Rules: %d, bugs: %d, reviews: %d, TypeScript diagnostics: %d\n",
		len(selected), bugs, len(findings)-bugs, len(diagnostics))
	if bugs > 0 || len(diagnostics) > 0 {
		return 1
	}
	return 0
}

func printDiagnostics(out io.Writer, diagnostics []*ast.Diagnostic) {
	for _, d := range diagnostics {
		if file := d.File(); file != nil && d.Pos() >= 0 {
			line, col := scanner.GetECMALineAndUTF16CharacterOfPosition(file, d.Pos())
			fmt.Fprintf(out, "%s:%d:%d ", file.FileName(), line+1, col+1)
		}
		fmt.Fprintf(out, "TS%d: %s\n", d.Code(), d.Localize(locale.Default))
	}
}
