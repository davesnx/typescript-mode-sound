package labtest

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func Check(t *testing.T, analyze func(*soundlab.Context), code string, want ...string) {
	t.Helper()
	Files(t, analyze, map[string]string{"/main.ts": code}, want...)
}

func Files(t *testing.T, analyze func(*soundlab.Context), files map[string]string, want ...string) {
	t.Helper()
	if _, ok := files["/tsconfig.json"]; !ok {
		files["/tsconfig.json"] = `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.ts"]}`
	}
	fs := bundled.WrapFS(vfstest.FromMap(files, true))
	host := compiler.NewCompilerHost("/", fs, bundled.LibPath(), nil, nil, nil)
	for _, mode := range []core.Tristate{core.TSFalse, core.TSTrue} {
		opts := &core.CompilerOptions{Sound: mode, Strict: core.TSTrue, NoEmit: core.TSTrue}
		config, parseErrors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", opts, nil, host, nil)
		if len(parseErrors) > 0 {
			t.Fatalf("invalid fixture: %v", parseErrors)
		}
		if errors := config.GetConfigFileParsingDiagnostics(); len(errors) > 0 {
			t.Fatalf("invalid configuration: %v", errors)
		}
		p := compiler.NewProgram(compiler.ProgramOptions{Host: host, Config: config})
		if len(p.SourceFiles()) == 0 || p.Options().Sound != mode {
			t.Fatal("fixture must include source files and let the harness set sound")
		}
		p.BindSourceFiles()
		if errors := slices.Concat(p.GetProgramDiagnostics(), p.GetGlobalDiagnostics(t.Context())); len(errors) > 0 {
			t.Fatalf("program errors: %v", errors)
		}
		if errors := p.GetSyntacticDiagnostics(t.Context(), nil); len(errors) > 0 {
			t.Fatalf("syntax errors: %v", errors)
		}
		errors := p.GetSemanticDiagnostics(t.Context(), nil)
		var got []string
		if mode == core.TSTrue {
			for _, d := range errors {
				if !soundlab.IsRuleDiagnostic(d) {
					got = append(got, fmt.Sprintf("TS%d:%d", d.Code(), 1+strings.Count(d.File().Text()[:d.Pos()], "\n")))
				}
			}
		} else if len(errors) > 0 {
			t.Fatalf("fixture already rejected (sound=%v): %v", mode, errors)
		}
		findings := soundlab.Run(t.Context(), p, soundlab.Rule{ID: "test", Analyze: analyze})
		if mode == core.TSFalse {
			if len(findings) != 0 {
				t.Fatalf("sound off: %+v", findings)
			}
			continue
		}
		for _, f := range findings {
			if f.Message == "" {
				t.Fatal("empty finding")
			}
			got = append(got, fmt.Sprintf("%s:%d", f.Kind, f.Line))
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("want %v, got %v: %+v", want, got, findings)
		}
	}
}
