# Tests and quality gates (from tsgo-survey descendant)

## Tests
- Entrypoint: tsc/internal/testrunner/compiler_runner_test.go:12 `TestLocal`; skips when `!bundled.Embedded`; subtests named after the .ts basename.
- Option header regex: test_case_parser.go:41 `^\/{2}\s*@(\w+)\s*:\s*([^\r\n]*)`; e.g. `// @strictNullChecks: true`, `// @filename:` for multi-file.
- 6830 cases under tsc/testdata/tests/cases/compiler/.
- Baselines: tests write testdata/baselines/local/, `npx hereby baseline-accept` promotes to reference/ (Herebyfile.mjs:1529-1560).
- One test: `go -C ./tsc test -run='TestLocal/<name>' ./internal/testrunner` (CONTRIBUTING.md:129).
- Cheapest unit pattern: parser_test.go:158-179: `parser.ParseSourceFile(ast.SourceFileParseOptions{FileName:"/index.ts",Path:"/index.ts"}, src, core.ScriptKindTS)`; `file.Diagnostics()` (ast.go:2713). Uses gotest.tools/v3/assert.
- Full checker pattern (needs bundled.Embedded): checker_test.go:20-52 via vfstest.FromMap, compiler.NewCompilerHost, tsoptions.GetParsedCommandLineOfConfigFile, compiler.NewProgram, p.GetTypeChecker.

## Quality gates
- .golangci.yml v2, `default: none`, enabled: asasalint bidichk bodyclose canonicalheader copyloopvar customlint depguard durationcheck errcheck errchkjson errname errorlint fatcontext forbidigo gocheckcompilerdirectives goprintffuncname govet grouper inamedparam ineffassign intrange makezero mirror misspell modernize musttag nakedret nolintlint paralleltest perfsprint predeclared reassign testableexamples tparallel unconvert usestdlibvars usetesting.
- depguard bans encoding/json (use tsc/internal/json); forbidigo bans path, path/filepath (use tspath) and os (use host) outside listed packages and _test.go.
- customlint analyzers (tools/customlint): shadow, bitclear, emptycase, checkchildren (returns before children in checker dispatch), forbidparentaccess, unexportedapi, cleanup.
- Format: dprint with gofumpt plugin (.dprint.jsonc:40-43); `npx hereby format` / `check:format`; testdata excluded.
- Lint reproduction without hereby: `cd tools && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.2 custom` then `./tools/custom-gcl run --config ../.golangci.yml` from tsc/ and from tools/.
- CI: go-test job runs `go test ./...` and `go test -run=- -bench=. -benchtime=1x ./...` in tsc with CGO_ENABLED=0; no standalone `go vet` (govet via golangci).
