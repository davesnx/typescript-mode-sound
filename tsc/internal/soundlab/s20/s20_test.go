package s20

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
)

func TestExternalSharedTypesNeedReview(t *testing.T) {
	t.Parallel()
	labtest.Files(t, Analyze, map[string]string{
		"/main.mts":                         `import { value } from "pkg"; value;`,
		"/main.cts":                         `import pkg = require("pkg"); pkg.value;`,
		"/tsconfig.json":                    `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.mts","main.cts"]}`,
		"/node_modules/pkg/package.json":    `{"name":"pkg","type":"module","exports":{".":{"types":"./dist/index.d.ts","import":"./dist/index.js","require":"./dist/index.cjs"}}}`,
		"/node_modules/pkg/dist/index.d.ts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.js":   `export const value = "esm";`,
		"/node_modules/pkg/dist/index.cjs":  `exports.value = "cjs";`,
	}, "review:1", "review:1")
}

func TestWrongBranchDeclarationIsBug(t *testing.T) {
	t.Parallel()
	labtest.Files(t, Analyze, map[string]string{
		"/main.mts":                          `import { value } from "pkg"; value;`,
		"/tsconfig.json":                     `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.mts"]}`,
		"/node_modules/pkg/package.json":     `{"name":"pkg","exports":{".":{"types":"./dist/wrong.d.cts","import":{"types":"./dist/index.d.mts","default":"./dist/index.mjs"},"require":{"types":"./dist/index.d.cts","default":"./dist/index.cjs"}}}}`,
		"/node_modules/pkg/dist/wrong.d.cts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.d.mts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.d.cts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.mjs":   `export const value = "esm";`,
		"/node_modules/pkg/dist/index.cjs":   `exports.value = "cjs";`,
	}, "bug:1")
}

func TestPairedBranchesAreSafe(t *testing.T) {
	t.Parallel()
	labtest.Files(t, Analyze, map[string]string{
		"/main.mts":                          `import { value } from "pkg"; value;`,
		"/main.cts":                          `import pkg = require("pkg"); pkg.value;`,
		"/tsconfig.json":                     `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.mts","main.cts"]}`,
		"/node_modules/pkg/package.json":     `{"name":"pkg","exports":{".":{"import":{"types":"./dist/index.d.mts","default":"./dist/index.mjs"},"require":{"types":"./dist/index.d.cts","default":"./dist/index.cjs"}}}}`,
		"/node_modules/pkg/dist/index.d.mts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.d.cts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.mjs":   `export const value = "esm";`,
		"/node_modules/pkg/dist/index.cjs":   `exports.value = "cjs";`,
	})
}

func TestUnpairedBranchesNeedReview(t *testing.T) {
	t.Parallel()
	labtest.Files(t, Analyze, map[string]string{
		"/main.mts":                          `import { value } from "pkg"; value;`,
		"/tsconfig.json":                     `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.mts"]}`,
		"/node_modules/pkg/package.json":     `{"name":"pkg","exports":{".":{"import":"./dist/index.mjs","require":"./dist/index.cjs"}}}`,
		"/node_modules/pkg/dist/index.d.mts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.mjs":   `export const value = "esm";`,
		"/node_modules/pkg/dist/index.cjs":   `exports.value = "cjs";`,
	}, "review:1")
}

func TestUnsupportedNodeConditionNeedsReview(t *testing.T) {
	t.Parallel()
	labtest.Files(t, Analyze, map[string]string{
		"/main.mts":                           `import { value } from "pkg"; value;`,
		"/tsconfig.json":                      `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.mts"]}`,
		"/node_modules/pkg/package.json":      `{"name":"pkg","exports":{".":{"import":{"types":"./dist/index.d.mts","node":"./dist/index.mjs","default":"./dist/fallback.mjs"},"require":"./dist/index.cjs"}}}`,
		"/node_modules/pkg/dist/index.d.mts":  `export declare const value: string;`,
		"/node_modules/pkg/dist/index.mjs":    `export const value = "esm";`,
		"/node_modules/pkg/dist/fallback.mjs": `export const value = "fallback";`,
		"/node_modules/pkg/dist/index.cjs":    `exports.value = "cjs";`,
	}, "review:1")
}

func TestSymlinkedDeclarationIsNotAMismatch(t *testing.T) {
	t.Parallel()
	fs := bundled.WrapFS(vfstest.FromMap(map[string]any{
		"/main.mts":                          `import { value } from "pkg"; value;`,
		"/tsconfig.json":                     `{"compilerOptions":{"target":"es2022","module":"nodenext","skipLibCheck":true},"files":["main.mts"]}`,
		"/node_modules/pkg/package.json":     `{"name":"pkg","exports":{".":{"types":"./dist/index.d.mts","import":{"types":"./dist/link.d.mts","default":"./dist/index.mjs"},"require":{"types":"./dist/index.d.cts","default":"./dist/index.cjs"}}}}`,
		"/node_modules/pkg/dist/index.d.mts": `export declare const value: string;`,
		"/node_modules/pkg/dist/link.d.mts":  vfstest.Symlink("/node_modules/pkg/dist/index.d.mts"),
		"/node_modules/pkg/dist/index.d.cts": `export declare const value: string;`,
		"/node_modules/pkg/dist/index.mjs":   `export const value = "esm";`,
		"/node_modules/pkg/dist/index.cjs":   `exports.value = "cjs";`,
	}, true))
	host := compiler.NewCompilerHost("/", fs, bundled.LibPath(), nil, nil, nil)
	config, errors := tsoptions.GetParsedCommandLineOfConfigFile("/tsconfig.json", &core.CompilerOptions{Sound: core.TSTrue, Strict: core.TSTrue, NoEmit: core.TSTrue}, nil, host, nil)
	if len(errors) != 0 {
		t.Fatalf("invalid fixture: %v", errors)
	}
	program := compiler.NewProgram(compiler.ProgramOptions{Host: host, Config: config})
	program.BindSourceFiles()
	if errors := program.GetSemanticDiagnostics(t.Context(), nil); len(errors) != 0 {
		t.Fatalf("fixture rejected: %v", errors)
	}
	if findings := soundlab.Run(t.Context(), program, soundlab.Rule{ID: "test", Analyze: Analyze}); len(findings) != 0 {
		t.Fatalf("symlink alias is not a mismatch: %+v", findings)
	}
}
