# Sound mode: integration survey for the Go compiler (tsc/)

Goal: add a new package `tsc/internal/sound/`. It runs a Hindley-Milner
checker with nominal records and enums. It reuses the parser and AST. It
sends diagnostics through the normal pipeline. This file lists every file
and hook an implementer needs. All paths are relative to
`/home/me/workplace/davesnx/typescript-mode-sound/tsc/` unless marked
otherwise.

Method: read the source directly. Every claim below has a file path and, in
most cases, a line number.

---

## 1. Compiler options: how to add `Sound Tristate`

Traced two real options end to end: `strictNullChecks` (a strict sub-flag)
and `noUncheckedIndexedAccess` (a plain boolean flag, the closer model for
`sound`).

### 1.1 The struct field

`internal/core/compileroptions.go:104`:

```go
StrictNullChecks Tristate `json:"strictNullChecks,omitzero"`
```

`internal/core/compileroptions.go:78`:

```go
NoUncheckedIndexedAccess Tristate `json:"noUncheckedIndexedAccess,omitzero"`
```

Add, in alphabetical position among the other `Tristate` fields:

```go
Sound Tristate `json:"sound,omitzero"`
```

`Tristate` is a three-value bool (`TSUnknown`, `TSFalse`, `TSTrue`) defined
in the same package. `IsTrue()` is the standard read helper.

### 1.2 Command-line parsing

`internal/tsoptions/parsinghelpers.go:429-430` maps the JSON/CLI name to the
struct field:

```go
case "noUncheckedIndexedAccess":
    allOptions.NoUncheckedIndexedAccess = ParseTristate(value)
```

Add a `case "sound":` arm the same way.

### 1.3 The option declaration table (`--help`, tsconfig validation, category)

`internal/tsoptions/declscompiler.go:699-707` is the full declaration for
`noUncheckedIndexedAccess`:

```go
{
    Name:                       "noUncheckedIndexedAccess",
    Kind:                       CommandLineOptionTypeBoolean,
    AffectsSemanticDiagnostics: true,
    AffectsBuildInfo:           true,
    Category:                   diagnostics.Type_Checking,
    Description:                diagnostics.Add_undefined_to_a_type_when_accessed_using_an_index,
    DefaultValueDescription:    false,
},
```

Add a matching entry for `sound`. `AffectsSemanticDiagnostics: true` is
required. It tells incremental build info that this option changes checker
output, so cached builds re-check when it flips.

If `sound` were a strict sub-flag (it is not, by the brief: it is its own
mode, not folded into `strict`), the entry would also carry
`strictFlag: true` (see `strictNullChecks` at
`internal/tsoptions/declscompiler.go:562-570`) and would read through
`GetStrictOptionValue` (`internal/core/compileroptions.go:294-299`, used at
`internal/checker/checker.go:927`). Sound does not need this: it is a
plain, independent boolean like `noUncheckedIndexedAccess`.

### 1.4 Diagnostic message for the description

`Description: diagnostics.Add_undefined_to_a_type_when_accessed_using_an_index`
is a generated Go constant, sourced from `diagnosticMessages.json` in that
case because `noUncheckedIndexedAccess` already existed upstream when this
option was added. `sound` has no upstream TypeScript equivalent (see the
full explanation in section 4.2), so its description and error messages go
in **`internal/diagnostics/extraDiagnosticMessages.json`** instead, using a
new code starting at 100069 (the next free code after the measured max of
100068), for example:

```json
"Enable the sound type checker.": { "category": "Message", "code": 100069 }
```

Then run `go generate ./...` in `tsc/` (see section 4) to regenerate
`internal/diagnostics/diagnostics_generated.go` with the new constant, and
`dprint fmt` it (section 7.3).

### 1.5 `tsc --init` template (optional, not required)

`internal/execute/tsc/init.go:178` lists `noUncheckedIndexedAccess` under
"Stricter Typechecking Options" for the `--init` scaffold file. This is a
curated, hand-picked subset. Adding `sound` here is optional and cosmetic,
not required for the option to work.

### 1.6 Generated TypeScript-side mirror (only if the option must reach the JS API package)

`packages/typescript/src/api/proto.generated.ts` is generated from
`internal/api/proto.go`, which embeds `core.CompilerOptions` directly
(`internal/api/proto.go:408,660,758,784`). Adding `Sound` to
`CompilerOptions` flows into this file automatically the next time
`generate:api` runs (Herebyfile.mjs, see section 4). No manual edit needed
here, only a regeneration step.

### 1.7 Tests that enumerate options

`internal/tsoptions/commandlineparser_test.go:65,67,243` shows the pattern
used to test boolean flags (`--strictNullChecks`, `--strictNullChecks false`,
combined with another flag). Add a `sound` case beside these once the option
exists, and add a couple of `.ts` files under `testdata/tests/cases/` that
use `// @sound: true` (see section 6).

### 1.8 Full list of files to touch for the option alone

1. `internal/core/compileroptions.go` — add `Sound Tristate` field.
2. `internal/tsoptions/parsinghelpers.go` — add the `case "sound":` arm.
3. `internal/tsoptions/declscompiler.go` — add the option declaration entry.
4. `internal/diagnostics/extraDiagnosticMessages.json` — add the
   description message (and every sound-mode error message), then run
   codegen (regenerates `diagnostics_generated.go`).
5. `internal/execute/tsc/init.go` — optional, cosmetic `--init` entry.
6. `packages/typescript/src/api/proto.generated.ts` — regenerated, not
   hand-edited (`generate:api` task).
7. `internal/tsoptions/commandlineparser_test.go` (or a new test) — option
   parsing coverage.

No JSON schema file exists in this repo for tsconfig (checked: only
`tools/scripts/tsc/ast.schema.json` exists, and it is for AST codegen, not
compiler options). There is no separate options doc file to update.

---

## 2. Program / checker pipeline: where to hook in

### 2.1 How a checker is created

`internal/compiler/checkerpool.go:363-406`, `createCheckers()`:

```go
p.checkers[i], p.locks[i] = checker.NewChecker(p.program, tracer)
```

`checker.NewChecker` signature, `internal/checker/checker.go:910`:

```go
func NewChecker(program Program, tracer *Tracer) (*Checker, *sync.Mutex) {
    program.BindSourceFiles()
    ...
    c.strictNullChecks = c.compilerOptions.GetStrictOptionValue(c.compilerOptions.StrictNullChecks)
    ...
}
```

A pool holds 1 to 256 checkers (`newCheckerPoolWithTracing`,
`internal/compiler/checkerpool.go:305-321`; default 4, or
`Program.Options().Checkers` if set). Files are distributed across checkers
by an import-adjacency heuristic. A checker is not per-file; several files
share one checker instance, locked with a mutex per checker
(`GetChecker`, `internal/compiler/checkerpool.go:327-334`).

This detail does not block a sound checker: sound diagnostics are computed
per-file inside the existing collection loop (section 2.2), so it does not
need its own checker pool.

### 2.2 Where semantic diagnostics are collected

`internal/compiler/program.go:777-778`:

```go
func (p *Program) GetSemanticDiagnostics(ctx context.Context, sourceFile *ast.SourceFile) []*ast.Diagnostic {
    return p.collectCheckerDiagnostics(ctx, sourceFile, p.getSemanticDiagnosticsWithChecker)
}
```

`getSemanticDiagnosticsWithChecker` (`program.go:1451-1456`) calls
`getBindAndCheckDiagnosticsWithChecker` (`program.go:1461-1490`), the exact
place where bind diagnostics and checker diagnostics are combined per file:

```go
func (p *Program) getBindAndCheckDiagnosticsWithChecker(ctx context.Context, fileChecker *checker.Checker, sourceFile *ast.SourceFile) []*ast.Diagnostic {
    compilerOptions := p.Options()
    if p.SkipTypeChecking(sourceFile, false) {
        return nil
    }
    // Checker creation forces binding, so bind diagnostics will be populated.
    diags := slices.Clip(sourceFile.BindDiagnostics())
    diags = append(diags, fileChecker.GetDiagnostics(ctx, sourceFile)...)
    // ... plain-JS filtering, @ts-ignore/@ts-expect-error handling ...
    return filtered
}
```

### 2.3 The hook point (additive mode: run both checkers)

Insert right after the `fileChecker.GetDiagnostics(ctx, sourceFile)` call,
`program.go:1469`:

```go
diags := slices.Clip(sourceFile.BindDiagnostics())
diags = append(diags, fileChecker.GetDiagnostics(ctx, sourceFile)...)
if compilerOptions.Sound.IsTrue() {
    diags = append(diags, sound.Check(sourceFile, compilerOptions)...)
}
```

Placed here, sound diagnostics automatically:
- get the same `@ts-ignore` / `@ts-expect-error` directive handling
  (`getDiagnosticsWithPrecedingDirectives`, `program.go:1483`),
- get the same plain-JS filtering,
- get sorted and deduplicated by the caller
  (`filterAndSortDiagnostics`, `program.go:684-691`),
- appear in `GetSemanticDiagnostics`, and therefore in the CLI, in
  `--noEmit` runs, and in the language server, with zero other pipeline
  changes.

`sound.Check` needs only `(sourceFile *ast.SourceFile, options
*core.CompilerOptions) []*ast.Diagnostic`. It does not need the `*checker.Checker`.
Binding already happened (`NewChecker` calls `program.BindSourceFiles()` at
checker.go:911, and `GetBindDiagnostics` calls `binder.BindSourceFile`
directly at `program.go:766-768`), so `sourceFile` already carries its
`Locals` symbol tables (section 5) by the time this line runs.

### 2.4 If sound should replace some checks instead

Same hook point. Guard the existing checker call instead of the new one, or
filter `fileChecker.GetDiagnostics` output by diagnostic code before
appending. Not recommended for a first version: the brief says "produce
diagnostics through the normal pipeline", which reads as additive, and
additive is the smaller, reversible change.

### 2.5 Program-level (non-per-file) diagnostics

`GetProgramDiagnostics()` (`program.go:794-800`) collects program-wide
diagnostics (config errors, project reference errors). Not needed for a
per-file type checker; ignore unless sound needs a whole-program pass later.

---

## 3. AST: what the new package reads

### 3.1 Node kinds (all in `internal/ast/kind_generated.go`)

| Construct | Kind constant | Line |
|---|---|---|
| Variable statement | `KindVariableStatement` | 273 |
| Variable declaration | `KindVariableDeclaration` | 290 |
| Function declaration | `KindFunctionDeclaration` | 292 |
| Arrow function | `KindArrowFunction` | 247 |
| Call expression | `KindCallExpression` | 241 |
| Object literal | `KindObjectLiteralExpression` | 238 |
| Property access | `KindPropertyAccessExpression` | 239 |
| Interface declaration | `KindInterfaceDeclaration` | 294 |
| Type alias declaration | `KindTypeAliasDeclaration` | 295 |
| Enum declaration | `KindEnumDeclaration` | 296 |
| Class declaration | `KindClassDeclaration` | 293 |
| Union type node | `KindUnionType` | 218 |
| Literal type node | `KindLiteralType` | 227 |
| Type parameter declaration | `KindTypeParameter` | 192 |
| Type reference node | `KindTypeReference` | 209 |

Each node's typed data (fields) lives in `internal/ast/ast_generated.go`
(419k lines, generated — do not hand-edit; see section 3.4) as a struct
like `VariableStatement`, `CallExpression`, etc. Access a typed view with
`node.AsCallExpression()`, `node.AsInterfaceDeclaration()`, and so on
(one `As<Kind>()` accessor per kind, all generated).

### 3.2 Walking children

`Visitor` type, `internal/ast/ast.go:29`:

```go
type Visitor func(*Node) bool
```

Every node has a `ForEachChild(v Visitor) bool` method (default no-op at
`internal/ast/ast.go:1214`, overridden per node type in
`ast_generated.go`, e.g. `internal/ast/ast_generated.go:8691`). A real,
minimal usage example already in this codebase,
`internal/compiler/program.go:1440-1449`; the same recursive-closure shape
is also used in `internal/checker/emitresolver.go:816-828`:

```go
var walk ast.Visitor
walk = func(node *ast.Node) bool {
    if node.SubtreeFacts()&ast.SubtreeContainsDecorators == 0 {
        return false // prune: nothing interesting below this node
    }
    if node.Kind == ast.KindParameter && ast.HasDecorators(node) {
        // ... do something with node ...
    }
    node.ForEachChild(walk)
    return false
}
file.AsNode().ForEachChild(walk)
```

Returning `true` from a `Visitor` stops the whole walk early (used for
"find first match" searches); returning `false` continues. `SubtreeFacts()`
is a precomputed bitset per node (set during parsing) that lets a walker
skip whole subtrees cheaply — worth reusing if sound needs to prune, for
example "only recurse into subtrees that contain type declarations".

There is also a heavier `NodeVisitor` / `VisitEachChild` machinery
(`internal/ast/visitor.go:1-40+`) for building transformed copies of the
tree (used by the printer/transformer pipeline). A checker does not need
this: it only reads the tree, so plain `ForEachChild` is the right tool.

### 3.3 Identifier text, positions, source file

`Node.Text()`, `internal/ast/ast.go:273-274`:

```go
func (n *Node) Text() string {
    switch n.Kind {
    case KindIdentifier:
        return n.AsIdentifier().Text
    ...
```

Positions: `internal/ast/ast.go:194-195`:

```go
func (n *Node) Pos() int { return n.Loc.Pos() }
func (n *Node) End() int { return n.Loc.End() }
```

`Loc` is a `core.TextRange` (`internal/core/text.go:9`), a plain
byte-offset pair into the file's text. For line/column, use
`scanner.GetECMALineOfPosition(sourceFile, pos)`
(`internal/scanner/scanner.go:2676`), the same helper `program.go:1546` uses
for `@ts-ignore` directive matching; also available:
`scanner.GetECMALineAndByteOffsetOfPosition` (`scanner.go:2695`) for a
line+column pair in one call, and the lower-level
`scanner.ComputeLineOfPosition` (`scanner.go:2655`) if line starts are
already at hand.

A type annotation on a declaration is read through `Node.Type()`
(`internal/ast/ast.go:629`), a per-kind switch, not a shared field name:

```go
func (n *Node) Type() *Node {
    switch n.Kind {
    case KindVariableDeclaration:
        return n.AsVariableDeclaration().Type
    case KindParameter:
        return n.AsParameterDeclaration().Type
    case KindPropertySignature:
        ...
```

`ast.SourceFile` (`internal/ast/ast.go:2446-2475`; `Statements` at line
2457, the parse-time `diagnostics` field at line 2465), relevant fields:

```go
type SourceFile struct {
    NodeBase
    DeclarationBase
    LocalsContainerBase // carries Locals SymbolTable, see section 5
    CompositeBase
    fileName   string
    text       string
    Statements *NodeList // NodeList[*Statement], the top-level statements
    EndOfFileToken *TokenNode
    ...
}
```

Top-level walk: `file.AsNode().ForEachChild(walk)`, or iterate
`file.Statements.Nodes` directly for a shallow, top-level-only pass.

### 3.4 Parsing entry point

`parser.ParseSourceFile`, `internal/parser/parser.go:135`:

```go
func ParseSourceFile(opts ast.SourceFileParseOptions, sourceText string, scriptKind core.ScriptKind) *ast.SourceFile
```

`ast.SourceFileParseOptions` (`internal/ast/parseoptions.go:8-12`) needs
only `FileName`, `Path`, and JSX-related flags — no host, no filesystem, no
compiler options. This is what the normal pipeline already uses to produce
the `*ast.SourceFile` that reaches `getBindAndCheckDiagnosticsWithChecker`
(section 2.3); the sound package never calls this itself in production, it
only receives the already-parsed, already-bound `*ast.SourceFile`.

Note on codegen: `ast_generated.go` and `kind_generated.go` are generated
from `tools/scripts/tsc/*.json`/`generate.ts` (Herebyfile.mjs task
`generate:ast`, line 979). Sound reuses existing node kinds only — no new
AST codegen is expected for this feature.

---

## 4. Diagnostics: construction, message tables, codegen, printing

### 4.1 Constructing a diagnostic

`ast.NewDiagnostic`, `internal/ast/diagnostic.go:218-228`:

```go
func NewDiagnostic(file *SourceFile, loc core.TextRange, message *diagnostics.Message, args ...any) *Diagnostic {
    return &Diagnostic{
        file: file, loc: loc, code: message.Code(), category: message.Category(),
        message: message, messageKey: message.Key(), messageArgs: diagnostics.StringifyArgs(args),
        ...
    }
}
```

Usage (from `program.go:1444`, real code in this repo):

```go
diags = append(diags, ast.NewDiagnostic(file, decorator.Loc, diagnostics.Decorators_are_not_valid_here))
```

For a node instead of a raw `Loc`, pass `node.Loc` (every node embeds a
`core.TextRange` through `NodeBase`), for example:

```go
ast.NewDiagnostic(sourceFile, node.Loc, diagnostics.Some_sound_specific_message, argText)
```

Other constructors in the same file: `NewCompilerDiagnostic` (no file/loc,
for whole-program errors, `diagnostic.go:239`), `NewDiagnosticChain` (attach
a related-information chain, `diagnostic.go:232`), `NewExternalDiagnostic`
(for diagnostics from outside the compiler, e.g. content mappers,
`diagnostic.go:247`).

### 4.2 Message tables: generated, not ad hoc

`internal/diagnostics/diagnosticMessages.json` (300k; spot-checked its
first entries, starting at code 1002 "Unterminated string literal.") is the
message table this Go port inherited from upstream TypeScript: it mirrors
the canonical, cross-version TypeScript diagnostic codes (parser/checker
errors in the low thousands, `2xxx`-range type-check errors, etc). This
numbering is shared with the JS compiler and is not this fork's to
renumber.

`internal/diagnostics/extraDiagnosticMessages.json` (12k, 85 entries
measured, full file read) is where every message that has **no upstream
TypeScript
equivalent** goes, regardless of `category`. Checked its full contents:
it is not purely CLI/tool text — it holds real `"category": "Error"`
compiler diagnostics too (e.g. `5090` "Non-relative paths are not
allowed...", `6424`/`6425` about declaration-emit serialization, `1550`
"An ambient module declaration with import attributes must use a pattern
name..."), alongside genuinely Go-port-only tool strings with invented
codes starting at 100000 (`100000`-`100068` measured range: "Do not print
diagnostics.", "Set the number of checkers per project.", "{0}
references", etc). The dividing line is not "error vs. tool text", it is
"does this message exist in upstream TypeScript's own table or not".

**Conclusion: sound-mode messages belong in `extraDiagnosticMessages.json`,
not `diagnosticMessages.json`.** A Hindley-Milner checker with nominal
records and enums is a mode invented for this fork; it has no upstream
TypeScript equivalent and no reserved code in the canonical numbering.
Follow the established convention for wholly-new, fork-only diagnostics:
add entries with `"category": "Error"` for real type errors (or
`"Message"` for the option's description text) using new codes starting
at 100069 (next free after the current max of 100068), the same pattern
already used for Go-port-only entries like `100003` "Set the number of
checkers per project.". This also avoids any future collision or merge
friction if `diagnosticMessages.json` is ever re-synced against upstream
TypeScript's own file.

Both JSON files feed `internal/diagnostics/generate.go`
(`//go:build ignore`, run via `go generate`, not compiled into the normal
build) which emits `internal/diagnostics/diagnostics_generated.go` (928k):
one `var Some_message_text = &Message{...}` per JSON entry, plus
`loc_generated.go` for localization. The `go:generate` directive is at
`internal/diagnostics/diagnostics.go:16`:

```go
//go:generate go run generate.go -diagnostics ./diagnostics_generated.go -loc ./loc_generated.go -locdir ./loc
```

Herebyfile.mjs task that runs it, root `Herebyfile.mjs:379-388`:

```js
async function runGenerate() {
    return await run("go", ["generate", "-v", "./..."], { cwd: "./tsc" });
}
export const generate = task({ name: "generate", ... run: runGenerate });
```

Command: `npx hereby generate` (repo root) — or, without npm,
`(cd tsc && go generate ./...)`.

### 4.3 Ad hoc messages: technically possible, not the convention

`diagnostics.NewAdHocMessage(message string) *Message`
(`internal/diagnostics/diagnostics.go:152`, code `-1`) exists and lets any
code build a `*Message` from a raw string with no table entry. Checked
every caller in the repo (`grep -rl NewAdHocMessage`): it is used only in
`internal/api/proto.go` (relaying an external RPC error string) and
`internal/testutil/harnessutil/harnessutil.go` (test harness plumbing). It
is **never** used by `internal/checker` for real compiler diagnostics.
Conclusion: do not use ad hoc messages for sound-mode errors; add table
entries (to `extraDiagnosticMessages.json`, section 4.2) and regenerate,
matching every existing checker diagnostic.

### 4.4 Attaching diagnostics to a program, and printing

Diagnostics are plain `[]*ast.Diagnostic` values returned up through
`GetSemanticDiagnostics` (section 2.2) — nothing needs to be "attached"
beyond returning them from the hook point in section 2.3.

Printing: `internal/diagnosticwriter/diagnosticwriter.go` —
`WriteFormatDiagnostics` (line 565) and
`FormatDiagnosticsWithColorAndContext` (line 217) render a
`[]Diagnostic` (a print-ready view, built from `ast.Diagnostic` with
`diagnosticwriter.FromASTDiagnostics`) to an `io.Writer`, with source
snippets, colors, and file:line:col. The CLI's own entry point is
`CreateDiagnosticReporter` at `internal/execute/tsc/diagnostics.go:27`,
which builds the reporter used after collecting `GetSemanticDiagnostics` +
`GetSyntacticDiagnostics` + `GetProgramDiagnostics`
(`internal/compiler/program.go:722,777,794`; `GetGlobalDiagnostics` at
`program.go:1426` for checker-pool-level globals); sound diagnostics reach
it automatically once section 2.3 is in place, no CLI change needed.

---

## 5. Binder and symbols: what is reusable without the checker

### 5.1 The binder runs standalone today

`binder.BindSourceFile(file *ast.SourceFile)`, `internal/binder/binder.go:95`,
is already called independently of the checker in two places:
- `internal/compiler/program.go:766-770`, `GetBindDiagnostics`, calls it
  directly for bind-only diagnostics.
- `checker.NewChecker` (`internal/checker/checker.go:911`) calls
  `program.BindSourceFiles()` (which calls `BindSourceFile` per file) before
  building the checker.

So binding is not a checker-only side effect. Calling
`binder.BindSourceFile(sourceFile)` is safe and idempotent to call again if
needed, but by the time `sound.Check` runs at the hook point in section
2.3, binding has already happened — the sound package should just read the
already-populated symbol data, not re-bind.

### 5.2 What binding populates

Per-declaration: `node.DeclarationData().Symbol = symbol`
(`internal/binder/binder.go:2544`) — every declaration node (interface,
class, enum, function, variable, etc.) gets a `*ast.Symbol` pointer.

Per-scope-container: nodes with `ContainerFlagsHasLocals`
(`internal/binder/binder.go:38`, set for function bodies, blocks, source
files, and similar containers — see the flag combinations at
`binder.go:2593-2603`) get a `Locals SymbolTable` populated. The field comes
from `LocalsContainerBase` (`internal/ast/ast_generated.go:139-142`):

```go
type LocalsContainerBase struct {
    Locals        SymbolTable
    NextContainer *Node
}
```

Read it with `node.LocalsContainerData().Locals` after checking
`ast.IsLocalsContainer(node)` (`internal/ast/ast.go:1531-1533`), or with the
plain helper `ast.GetLocals(container *Node) SymbolTable`
(`internal/ast/utilities.go:61`), which does the same lookup. Likewise,
prefer the plain accessor `node.Symbol() *Symbol` (`internal/ast/ast.go:241`)
over reaching through `DeclarationData()` by hand when just reading a
declaration's already-bound symbol.

`ast.Symbol` (`internal/ast/symbol.go:10-21`):

```go
type Symbol struct {
    Flags SymbolFlags
    Name string
    Declarations []*Node
    ValueDeclaration *Node
    Members SymbolTable
    Exports SymbolTable
    Parent *Symbol
    ...
}
```

This is enough for a sound checker to do its own local name resolution
directly (walk up `Locals` tables through enclosing containers) without
calling anything in `internal/checker`.

### 5.3 Name resolution: `resolveName` is a wired-up `NameResolver`, not a free function

There is no free `resolveName` function. `internal/binder/nameresolver.go:9-23`
defines a hook-based struct:

```go
type NameResolver struct {
    CompilerOptions        *core.CompilerOptions
    GetSymbolOfDeclaration func(node *ast.Node) *ast.Symbol
    Error                  func(location *ast.Node, message *diagnostics.Message, args ...any) *ast.Diagnostic
    Globals                ast.SymbolTable
    Lookup                 func(symbols ast.SymbolTable, name string, meaning ast.SymbolFlags) *ast.Symbol
    ...
}
func (r *NameResolver) Resolve(location *ast.Node, name string, meaning ast.SymbolFlags, ...) *ast.Symbol
```

`internal/checker/checker.go:973` wires the checker's own version:

```go
c.resolveName = c.createNameResolver().Resolve
```

Confirming it works standalone: `internal/binder/referenceresolver.go:99-101`
builds its own `&NameResolver{CompilerOptions: r.options}` — with
`Globals` and `Lookup` left as their zero values (nil) when unused — inside
`internal/binder`, without any `*checker.Checker` involved. This is a real,
existing example of the binder package using `NameResolver` on its own.

**Conclusion for sound**: yes, a new package can construct its own
`binder.NameResolver{ Lookup: ..., Globals: someTable, ... }` and call
`.Resolve(...)` for local/module-level name lookup, with no dependency on
`internal/checker`. The one thing the full `Checker` provides that a
from-scratch `NameResolver` does not automatically get is a **merged global
scope** (lib.d.ts symbols such as `Array`, `Promise`, ambient globals) —
that table is assembled during full checker construction, not by the
binder alone. If sound's prototype only needs file-local nominal
records/enums and does not resolve against lib globals, this does not
block anything. If it later needs lib globals too, that is the one piece
worth revisiting (either read the full checker's globals via
`checker.Checker` accessors, or defer lib resolution to a later
iteration).

---

## 6. Tests: how to run and add them, cheaply

### 6.1 Full-file "golden" compiler tests (existing infra, heavier)

`internal/testrunner/compiler_runner_test.go:12`:

```go
func TestLocal(t *testing.T) { runCompilerTests(t) } //nolint:paralleltest
```

This skips entirely when `!bundled.Embedded`
(`internal/testrunner/compiler_runner_test.go:16`) — `bundled.Embedded` is a
build-tag-gated flag for whether lib.d.ts content is compiled into the
binary; a plain `go test` picks this up automatically in this repo (default
build tags embed it), but it is worth knowing if `TestLocal` ever appears to
silently do nothing.

Test cases: `testdata/tests/cases/compiler/*.ts` (6,692 files measured) and
`testdata/tests/cases/conformance/**/*.ts`. The `// @option: value` header
is parsed by one regex,
`internal/testrunner/test_case_parser.go:41`:

```go
var optionRegex = regexp.MustCompile(`(?m)^\/{2}\s*@(\w+)\s*:\s*([^\r\n]*)`)
```

so `@FileName` (multi-file tests) and `@link` (a second regex,
`test_case_parser.go:44`) use the same `// @` prefix. Example header format,
from a
real existing case that already exercises `noUncheckedIndexedAccess`
(`testdata/tests/cases/compiler/noUncheckedIndexAccess.ts:1-4`):

```ts
// @strict: false
// @target: es2015
//@noUncheckedIndexedAccess: true
//@strictNullChecks: true
```

Both `// @opt: value` and `//@opt: value` (no space) are accepted. Once
`sound` is a real option (section 1), add `// @sound: true` headers to new
`.ts` cases the same way.

Each case becomes a Go subtest keyed by file basename
(`internal/testrunner/compiler_runner.go:188,191`):

```go
t.Run(basename, func(t *testing.T) { r.runSingleConfigTest(t, basename, test, nil) })
```

Run one case (documented in the repo's own root `CONTRIBUTING.md:127-129`):

```sh
go -C ./tsc test -run='TestLocal/<test name>' ./internal/testrunner
```

Output is compared against `testdata/baselines/reference/**` (`.types`,
`.symbols`, `.js`, `.errors.txt`, depending on what the test produces).
`npx hereby baseline-accept` (Herebyfile.mjs, `baselineAccept` task, root)
copies the just-produced local baseline over the reference baseline — use
it only after checking the diff is the intended change, since it silently
overwrites what the test asserts.

Full local run: `npx hereby test:tsc` (root) or `go test ./...` inside
`tsc/` for everything, or narrower package paths for less.

### 6.2 Minimal unit test pattern (recommended for the new package)

This repo already has a lighter pattern for exactly this shape of test:
parse a string, assert on what comes out, no filesystem, no baselines.

`internal/testutil/parsetestutil/parsetestutil.go`:

```go
func ParseTypeScript(text string, jsx bool) *ast.SourceFile {
    fileName := core.IfElse(jsx, "/main.tsx", "/main.ts")
    return parser.ParseSourceFile(ast.SourceFileParseOptions{
        FileName: fileName, Path: tspath.Path(fileName),
    }, text, core.GetScriptKindFromFileName(fileName))
}

func CheckDiagnostics(t *testing.T, file *ast.SourceFile) {
    t.Helper()
    if len(file.Diagnostics()) > 0 {
        var b strings.Builder
        diagnosticwriter.WriteFormatDiagnostics(&b, diagnosticwriter.FromASTDiagnostics(file.Diagnostics()),
            &diagnosticwriter.FormattingOptions{NewLine: "\n"})
        t.Error(b.String())
    }
}
```

`internal/checker/checker_test.go` (`TestGetSymbolAtLocation`) shows the
heavier, full-`Program` pattern (in-memory `vfstest.FromMap`, a real
`tsconfig.json` string, `compiler.NewProgram`, `p.BindSourceFiles()`) for
when a test genuinely needs module resolution, multiple files, or lib
symbols.

**Recommendation**: for `internal/sound/sound_test.go`, use the light
pattern, not the full-`Program` one:

```go
file := parsetestutil.ParseTypeScript(src, false)
binder.BindSourceFile(file)
diags := sound.Check(file, &core.CompilerOptions{Sound: core.TSTrue})
assert.Equal(t, len(diags), 1)
assert.Equal(t, diags[0].Code(), diagnostics.Some_sound_message.Code())
```

Table-driven, one `src string` + expected diagnostic count/codes per case.
No vfs, no tsconfig, no lib.d.ts loading, no baseline files. This is
cheapest and most direct: it exercises exactly the same
parse-then-bind-then-check sequence the real pipeline uses (section 2.3),
without paying for module resolution or a real filesystem. Add
`testdata/tests/cases/compiler/*.ts` golden cases (section 6.1) later, once
the option and a few diagnostics are stable, for end-to-end / regression
coverage and to catch interaction with `@ts-ignore`, other options, etc.

---

## 7. Quality gates

### 7.1 Linters (`.golangci.yml`, repo root)

`version: '2'`, `linters.default: none`, explicit `enable:` list — 30-some
linters including `govet`, `errcheck`, `ineffassign`, `unconvert`,
`paralleltest`, `nolintlint`, and the project's own **`customlint`**
plugin. Notably `staticcheck`, `unused`, `gocritic`, `revive`, `gosec` are
commented out under a "# Check" heading — not currently enforced.

Two custom rules matter for a brand-new internal package:
- `depguard`: forbids `encoding/json` (use `internal/json` instead) —
  relevant if sound ever serializes anything.
- `forbidigo`: forbids `path`/`path/filepath` (use `tspath`) and `os`
  (use a host abstraction) in most packages — a new `internal/sound`
  package is not in the exclusion list (`internal/(repo|testutil|...)`), so
  it is subject to this rule like `internal/checker` is.

### 7.2 Custom analyzers (`tools/customlint/`, driven by `.custom-gcl.yml`)

`.custom-gcl.yml` (repo root) pins `version: v2.13.2` and registers the
`tools/customlint` Go module as a golangci-lint plugin
(`module: type: module` in `.golangci.yml`). Analyzers found in
`tools/customlint/*.go` (`Name:` field per file): `cleanup`, `bitclear`,
`checkchildren`, `emptycase`, `forbidparentaccess`, `shadow`,
`unexportedapi`. Most check code shape (unreachable case fallthroughs,
unexported-API leaks across internal package boundaries, variable
shadowing) — a new package following normal Go conventions should pass
these without special effort, but `unexportedapi` and `forbidparentaccess`
are worth a look if sound exposes anything across a package boundary.

### 7.3 Formatting

Not `gofmt`/`goimports` directly — this repo uses **dprint** for
everything, `.go` files included, through dprint's `gofumpt` plugin
(`.dprint.jsonc:40-43`, root):

```jsonc
"gofumpt": {
    "langVersion": "go1.26",
    "modulePath": "github.com/microsoft/TypeScript/tsc"
}
```

`gofumpt` is a stricter superset of `gofmt`, so plain `gofmt`-clean code can
still fail this check — run `dprint fmt` rather than relying on `gofmt` or
an editor's default Go formatter. `.dprint.jsonc`'s `excludes` list
(same file) excludes `**/testdata`, so files under `testdata/tests/cases`
and `testdata/baselines` are not dprint-formatted.

`Herebyfile.mjs:1373-1379,1441-1444`:

```js
export const format = task({ name: "format", ... run: () => run("dprint", ["fmt"]) ... });
export const checkFormat = task({ name: "check:format", ... run: () => run("dprint", ["check"]) ... });
```

Commands: `dprint fmt` (fix) / `dprint check` (verify only), run from the
repo root. Several generated-file tasks additionally call `npx dprint fmt
<generated file>` right after generating it (e.g. line 861, 968, 986) — so
generated Go files are dprint-formatted, not left in raw `go generate`
output. This applies to the new `diagnostics_generated.go` entries too
(section 4.2): run `dprint fmt` after `go generate`, matching the
existing generated-file tasks.

### 7.4 Reproducing `npx hereby lint` with raw commands

`Herebyfile.mjs:1288-1358`, `runLint`:
1. Build a custom golangci-lint binary once (`buildCustomLinter`), from
   `.custom-gcl.yml`'s pinned `golangci-lint` version plus the
   `customlint` plugin, cached at `tools/custom-gcl` (rebuilt only if
   `tools/go.mod`, `tools/customlint/**`, or `.custom-gcl.yml` changed —
   tracked by a hash file `tools/custom-gcl.hash`).
2. Run it twice:

```sh
cd tools && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.2 custom   # builds ./tools/custom-gcl
./tools/custom-gcl run --config ../.golangci.yml    # from tsc/
./tools/custom-gcl run --config ../.golangci.yml    # from tools/
```

(`--build-tags <tags>` is appended when the build has extra tags; `--fix`
when `hereby lint --fix` was requested.)

### 7.5 `go vet` in CI

Not a separate CI step. It is covered indirectly: `govet` is one of the
enabled linters in `.golangci.yml` (section 7.1), and golangci-lint runs
`go vet`'s checks as part of `npx hereby lint` /
`.github/workflows/ci.yml`'s `lint` job (line 230, `- run: npx hereby
lint`). There is no bare `go vet ./...` invocation anywhere in
`.github/workflows/*.yml`.

### 7.6 What CI actually runs for the Go code (`.github/workflows/ci.yml`)

- `go-test` job (line 64-81): copies `tsc/` out to a temp dir with no
  Node.js on `PATH`, and runs, from inside that copy:
  ```sh
  go test ./...
  go test -run=- -bench=. -benchtime=1x ./...
  ```
  (the second line runs every benchmark once, as a smoke test, without
  running the real test suite twice).
- `lint` job (line 230-267): `npx hereby lint`.
- `format` job (line 269-278): `npx hereby check:format`.
- `generate` job (line 280-292): runs every codegen task (`generate`,
  `generate:enums`, `generate:ast`, `generate:vendor`, LSP protocol
  codegen, `generate:extension`), then `git add .` and `git diff --staged
  --exit-code --stat` — **any generated file left stale fails CI**. This
  matters directly for section 1.4 and 4.2: after editing
  `extraDiagnosticMessages.json`, run `go generate ./...` (or `npx hereby
  generate`) and commit the regenerated file, or CI's `generate` job fails.

---

## 8. Size and build (measured on this machine, 512 cores, warm module cache)

All commands run with `source .workplace/tools/env.sh` first, from `tsc/`.

| Command | Wall time |
|---|---|
| `go build ./...` | 2.3 s |
| `go test ./internal/checker/...` | 21.0 s (build-dominated; the actual test run reports 0.065 s) |
| `go build -o /tmp/.../tsc ./cmd/tsc` | 1.8 s |

Confirmed the built binary runs: `tsc --version` → `Version 7.1.0-dev`.
End-to-end check once `--sound` exists:
`go build -o ./tsc-sound ./cmd/tsc && ./tsc-sound --sound file.ts`.

These are warm-cache numbers (module cache and most build cache already
populated in this environment) — a genuinely cold build (no `$GOCACHE`,
network available for modules) will be slower, but `go build ./...` here is
already fully parallel across 512 cores, so a new leaf package like
`internal/sound` adds negligible time to the whole-repo build.

---

## Recommended integration plan

1. `internal/core/compileroptions.go`: add `Sound Tristate` field, near the
   other boolean options.
2. `internal/tsoptions/parsinghelpers.go`: add the `case "sound":` parse
   arm (mirrors `noUncheckedIndexedAccess`, line 429-430).
3. `internal/diagnostics/extraDiagnosticMessages.json`: add the option's
   description message and every sound-mode error message, new codes from
   100069 up (`"category": "Error"` for the type errors, `"Message"` for
   the description) — not `diagnosticMessages.json`: that file mirrors
   upstream TypeScript's own numbering, and `sound` has no upstream
   equivalent to match.
4. Run `cd tsc && go generate ./...` (or `npx hereby generate` from repo
   root), then `dprint fmt` the regenerated files — regenerates
   `diagnostics_generated.go`.
5. `internal/tsoptions/declscompiler.go`: add the option declaration entry
   (`Kind: CommandLineOptionTypeBoolean`, `AffectsSemanticDiagnostics:
   true`, `Category: diagnostics.Type_Checking`, `Description:` the new
   message).
6. New package `internal/sound/`: implement `Check(file *ast.SourceFile,
   options *core.CompilerOptions) []*ast.Diagnostic`, walking
   `file.AsNode().ForEachChild` and reading `LocalsContainerData().Locals` /
   `node.DeclarationData().Symbol` for name resolution (no dependency on
   `internal/checker`).
7. `internal/compiler/program.go:1469` (inside
   `getBindAndCheckDiagnosticsWithChecker`): after
   `fileChecker.GetDiagnostics(...)`, add `if
   compilerOptions.Sound.IsTrue() { diags = append(diags,
   sound.Check(sourceFile, compilerOptions)...) }`.
8. `internal/sound/sound_test.go`: table-driven tests using
   `parsetestutil.ParseTypeScript` + `binder.BindSourceFile` + `sound.Check`
   — no vfs, no baselines.
9. Optional: `internal/execute/tsc/init.go` — add `sound` to the `--init`
   template; `packages/typescript/src/api/proto.generated.ts` —
   regenerated automatically by `generate:api`, no manual edit.
10. A few `testdata/tests/cases/compiler/sound*.ts` cases with `// @sound:
    true`, accepted via `npx hereby baseline-accept` after manual review,
    for end-to-end regression coverage.

Raw commands:

```sh
source .workplace/tools/env.sh   # every shell, before any `go` command

# build / test
cd tsc
go build ./...
go test ./...
go test ./internal/sound/...
go test -run='TestLocal/<case-basename>' ./internal/testrunner   # already inside tsc/; from repo root use `go -C ./tsc test ...` (CONTRIBUTING.md:127-129)
go build -o ./tsc-sound ./cmd/tsc && ./tsc-sound --sound path/to/file.ts

# codegen (after editing extraDiagnosticMessages.json or CompilerOptions)
go generate ./...
cd .. && npx dprint fmt tsc/internal/diagnostics/diagnostics_generated.go tsc/internal/diagnostics/loc_generated.go
npx hereby generate:api   # only if internal/api/proto.go's shape changed

# format / lint (repo root)
npx dprint fmt            # or: npx dprint check   (verify only)
npx hereby lint            # or, without npm:
  cd tools && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.2 custom
  ./tools/custom-gcl run --config ../.golangci.yml   # run from tsc/, then again from tools/
```

---

## Unresolved risks / open questions

- **Global scope for name resolution.** `binder.NameResolver` works
  standalone (section 5.3), but a merged global symbol table (lib.d.ts:
  `Array`, `Promise`, ambient globals) is currently assembled only inside
  full `checker.NewChecker` construction. If sound's HM checker needs to
  resolve against lib globals (not just file-local nominal
  records/enums), that piece needs a design decision: read the real
  checker's globals, or build a separate minimal env for sound. Not
  needed for a first, file-local-only prototype.
- **Diagnostic code allocation.** `extraDiagnosticMessages.json`'s
  Go-port-only code space (100000+, currently maxing at 100068) is a
  shared, hand-maintained numeric range; the next free code (100069+ as of
  this survey) must be re-checked right before the first real edit, since
  other tasks may be running in parallel on this checkout and could have
  claimed higher codes in the meantime.
- **`forbidigo`/`depguard` exposure.** `internal/sound` is not in
  `.golangci.yml`'s exclusion list for the "should likely be used
  instead" rule, so any accidental `os.*`/`path/filepath.*`/`encoding/json`
  use will fail lint — plan to use `tspath` / `internal/json` from the
  start rather than fixing it after the fact.
- **Not verified in this survey**: actually writing and building a
  throwaway `internal/sound` package to confirm the hook at
  `program.go:1469` compiles and produces diagnostics end to end — this
  survey is read-only by design (per task rules), so the wiring above is
  traced and cited, not yet compiled.

---

## Descendants

Two `Explore` sub-agents were launched to parallelize sections 3-5 (AST,
diagnostics, binder) and sections 6-7 (tests, quality gates). Both
completed their research, but a harness-level handback failure meant their
reports could not reach me directly ("subagent ended without delivering a
report" on two attempts each); they had, in fact, finished and their
findings reached the parent session instead, which relayed them back to me
afterward. By that point I had already completed all eight sections
directly by reading the source myself, so the two reports were used as an
independent cross-check: they agreed with my own findings on every point
except one, where they were right and I was wrong — sound-mode diagnostic
messages belong in `extraDiagnosticMessages.json`, not
`diagnosticMessages.json` (section 4.2), which I corrected throughout this
file after verifying it myself. Their reports also added a few citations I
folded in: `ast.GetLocals`/`node.Symbol()` as friendlier accessors (section
5.2), `Node.Type()` (section 3.3), the option-header regex location and
`bundled.Embedded` test-skip condition (section 6.1), and the `gofumpt`
dprint plugin (section 7.3). No source files were edited; no other files
were written by me or by the two sub-agents.

## Addendum (parent, after council-impl review, 2026-09-17)

- Adding the `sound` entry to the option declaration table changes two
  baselines that enumerate every option:
  `tsc/testdata/baselines/reference/tsc/commandLine/help-all.js` and the
  `Initialized-TSConfig-with---help.js` baseline. Run the tsc tests, then
  `npx hereby baseline-accept`, and include both files in the change.
- The diagnostics generator (`internal/diagnostics/generate.go`) imports
  `github.com/klauspost/compress/gzip`, which the normal build does not
  fetch. The first `go generate ./...` needs network access to
  proxy.golang.org once to warm the module cache.
