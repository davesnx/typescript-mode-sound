# Council review: implementation and testability of Phase 1 sound mode

Reviewer angle: implementation / testability (Go, inside the TypeScript 7 Go
compiler). Read-only in the repository. No Git writes. No sub-agents.

Reviewed against `sound-mode-design.md` as of 1250 lines. The file grew to
1312 lines while I worked, so it is being edited concurrently. Every defect
below was re-checked against the current text and all of them were still
present.

---

## 1. Files and symbols inspected

### Design inputs

| Path | Scope |
|---|---|
| `.workplace/docs/sound-mode-design.md` | Full read, 1250 lines |
| `.workplace/docs/tsgo-integration-survey.md` | Full read, 1017 lines |

### Source verified

| Path and line | What it confirms |
|---|---|
| `tsc/internal/core/compileroptions.go:78` | `NoUncheckedIndexedAccess Tristate`, the model for the new field |
| `tsc/internal/core/compileroptions.go:104` | `StrictNullChecks Tristate` |
| `tsc/internal/core/tristate.go:16` | `IsTrue()` exists as stated |
| `tsc/internal/tsoptions/parsinghelpers.go:429-430` | The `case "noUncheckedIndexedAccess":` arm, exactly as surveyed |
| `tsc/internal/tsoptions/declscompiler.go:699-707` | Full option declaration, exactly as surveyed |
| `tsc/internal/compiler/program.go:1461` | `getBindAndCheckDiagnosticsWithChecker` signature |
| `tsc/internal/compiler/program.go:1468-1469` | `slices.Clip(sourceFile.BindDiagnostics())` then the checker call. The hook line is confirmed |
| `tsc/internal/compiler/program.go:823-843` | `SkipTypeChecking` and `canIncludeBindAndCheckDiagnostics` |
| `tsc/internal/compiler/program.go:13-30` | The compiler package already imports syntax tree, binder, core, diagnostics, parser and scanner |
| `tsc/internal/ast/diagnostic.go:218-228` | `NewDiagnostic(file, loc, message, args...)` exactly as stated |
| `tsc/internal/ast/diagnostic.go:58-74` | Diagnostic accessors. There is no `Line()` method |
| `tsc/internal/ast/ast.go:241` | `Symbol()` |
| `tsc/internal/ast/ast.go:261` | `Locals()`, an accessor neither document mentions |
| `tsc/internal/ast/utilities.go:61` | `GetLocals(container *Node) SymbolTable` |
| `tsc/internal/binder/binder.go:95-101` | `BindSourceFile` guards on `file.IsBound()`, so it is idempotent |
| `tsc/internal/binder/nameresolver.go:9-23` | The hook struct, as surveyed |
| `tsc/internal/testutil/parsetestutil/parsetestutil.go` | `ParseTypeScript` and `CheckDiagnostics`, exactly as surveyed |
| `tsc/internal/scanner/scanner.go:2676,2684,2695` | Line and offset helpers. Note the real name is `GetECMALineAndByteOffsetOfPosition`, and there is no `GetECMALineAndCharacterOfPosition` |
| `tsc/internal/diagnostics/generate.go:84-95` | `maps.Copy(rawDiagnosticMessages, rawExtraMessages)` merges the two tables |
| `tsc/internal/diagnostics/generate.go:341-362` | `readRawMessages` returns a map keyed by **code**, not by text |
| `tsc/internal/diagnostics/generate.go:409-441` | `convertPropertyName(origName, code)` derives the Go variable name from the JSON key, which is the message **text** |
| `tsc/internal/diagnostics/generate.go:25` | The generator imports `github.com/klauspost/compress/gzip` |
| `tsc/internal/diagnostics/generate_deps.go:6` | The only other reference to that module |
| `tsc/internal/diagnostics/extraDiagnosticMessages.json` | 85 entries, maximum code 100068 |
| `tsc/internal/pseudochecker/checker.go`, `lookup.go`, `type.go` | 1126 lines total. An existing standalone limited checker with its own type representation. Zero callers. Neither document mentions it |
| `tsc/internal/pseudochecker/type.go:19-58` | Kind-tagged type representation, a better model than an interface with one unexported method |
| `tools/customlint/forbidparentaccess.go:41-53` | Scoped to `internal/transformers` only, so it never applies to a sound package |
| `tools/customlint/checkchildren.go:50-53` | Activates only on methods named `checkSourceElementWorker` or `checkExpressionWorker` |
| `tools/customlint/unexportedapi.go:18` | Finds exported APIs referencing unexported identifiers |
| `tools/customlint/{shadow,cleanup,emptycase,bitclear}.go` | None is package-scoped in a way that affects a new package |
| `.golangci.yml` | Exclusion list, depguard on JSON encoding, forbidigo on path and os with `analyze-types: true`, and the enabled linter set |
| `.dprint.jsonc:40-43` | The gofumpt plugin |
| `tsc/testdata/baselines/reference/tsc/commandLine/help-all.js` | 669 lines, enumerates every option including the model one |
| `tsc/testdata/baselines/reference/tsc/commandLine/help.js` | 151 lines, a curated subset that does not include it |
| `tsc/testdata/baselines/reference/tsc/commandLine/Initialized-TSConfig-with---help.js` | Also enumerates it |
| `tsc/testdata/baselines/reference/tsc/commandLine/Initialized-TSConfig-with-boolean-value-compiler-options.js` | Reflects the curated init template only, so it is unaffected |
| `tsc/go.mod` | Module path is `github.com/microsoft/TypeScript/tsc`, **not** `github.com/microsoft/typescript-go` as the task brief said. Go 1.27 |
| `tsc/internal/checker/*.go` | Size calibration: 60963 lines total, `relater.go` 5046, `flow.go` 2761, `inference.go` 1685 |
| `tsc/internal/binder/*.go` | 3616 lines |

### Probes compiled and run

All under `/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/`. Nothing was added to the repository.

| Probe | What it did |
|---|---|
| `soundprobe/probe.go` | A package mirroring the proposed public surface, `Check(file *ast.SourceFile, options *core.CompilerOptions) []*ast.Diagnostic`. Walks with `ForEachChild`, reads symbols and locals, builds diagnostics with `NewDiagnostic`. Compiles clean |
| `soundprobe/probe_test.go` | Parse, bind, walk. Confirms what binding populates for interfaces, classes, enums and aliases |
| `soundprobe/probe2_test.go` | Flow nodes, parent pointers, the container chain |
| `soundprobe/probe3_test.go` | Parent pointer population with and without binding |
| `soundprobe/probe4_test.go` | A hand-written scope-chain resolver and enum member lookup |
| `diaggen/` | A copy of the diagnostics package with two colliding entries added, then the real generator run over it |
| `checknames.py` | Reimplements the generator's name derivation and scans all 23 proposed texts against both existing tables |
| `e2e/` | Four acceptance programs run through a real `tsc` build |

The probe module compiles against the internal packages because its module
path sits under the internal tree, which satisfies Go's internal-import
rule. A module named anything else cannot import them.

Measured probe results, all tests passing:

```
IsBound=true
iface Point sym=Point members=2 typeParams=false
iface Box   sym=Box   members=2 typeParams=true
enum  Status exports=2
class Counter members=count,inc,bad
fileLocals=mode,Point,Box,Shape,Circle,p,area,Square,Status,Counter
Array -> NOT FOUND in file locals

KindInterfaceDeclaration Point  members=[y:4 x:4]            exports=[]
KindInterfaceDeclaration Box    members=[T:262144 get:8192]  exports=[]
KindTypeAliasDeclaration Shape  flags=524288
KindEnumDeclaration      Status members=[]                   exports=[Open Closed]
KindClassDeclaration     Counter members=[count:4 inc:4 bad:8192] exports=[prototype]

bind=false total=62 nilParents=0
bind=true  total=62 nilParents=0
nodes with a flow node: 29
identifier x flowNode flags=6146 / 2080 / 6208

container[0] KindSourceFile         nLocals=2
container[1] KindFunctionDeclaration nLocals=3
container[2] KindFunctionDeclaration nLocals=1
container[3] KindBlock               nLocals=1
```

After binding only, no identifier and no type reference carries a resolved
symbol. Resolution is entirely the new package's job.

---

## 2. Current design

A new leaf package runs plain Hindley-Milner unification with nominal type
constructors over an already-parsed, already-bound source file, plus a
separate `isSubtype` at fixed syntactic boundaries. It emits diagnostics
100069 through 100091 through one additive line at the existing per-file
diagnostic collection point. It resolves names from the binder's symbol
tables and depends on no part of the checker.

The architecture survives contact with the source. Every API it relies on
exists with the stated signature. There is no import cycle. The defects are
in the diagnostic table and in the acceptance tests, not in the shape of the
package.

---

## 3. Findings

### Blockers

#### B1. Four message texts in §J collide with existing diagnostics, so the generated Go file will not compile

Evidence. The generator merges the two message tables by code at
`generate.go:94`, and `readRawMessages` at `generate.go:355-359` keys them by
code, so the new codes survive. But the Go variable name comes from the JSON
key, which is the message text, at `generate.go:409`. Two entries with
identical text therefore produce two identical top-level `var` declarations
in one package, which Go rejects.

Proved by running the real generator over a copy of the package with codes
100071 and 100075 added:

```
out_generated.go:1019: var Type_0_is_not_assignable_to_type_1 = &Message{code: 2322,   ...}
out_generated.go:4431: var Type_0_is_not_assignable_to_type_1 = &Message{code: 100071, ...}
out_generated.go:3751: var X_0_is_possibly_undefined          = &Message{code: 18048,  ...}
out_generated.go:4433: var X_0_is_possibly_undefined          = &Message{code: 100075, ...}
```

A full scan of all 23 proposed texts against both existing tables finds
exactly four collisions and no others.

| Design code | Design line | Collides with | Text |
|---|---|---|---|
| 100071 | `sound-mode-design.md:796` | 2322 | `Type '{0}' is not assignable to type '{1}'.` |
| 100072 | `sound-mode-design.md:797` | 2353 | `Object literal may only specify known properties, and '{0}' does not exist in type '{1}'.` |
| 100075 | `sound-mode-design.md:800` | 18048 | `'{0}' is possibly 'undefined'.` |
| 100076 | `sound-mode-design.md:801` | 18047 | `'{0}' is possibly 'null'.` |

Codes 100069 through 100091 are all free and the maximum existing code is
still 100068, so the numbering plan itself is correct. Note the failure mode
is a compile error, not a silent renumbering, because the merge is by code.
That is the good case. It still stops the build.

Section to change: §J. Reword those four texts so each is textually unique,
for example by naming sound mode in the message.

#### B2. Acceptance test 2 contradicts §B, and test 25 has the same defect

`sound-mode-design.md:885-894`:

```ts
function makeCounter() { let n = 0; return { inc: () => n++, get: () => n } }
let box = makeCounter()
```

ACCEPT, printing `box: { inc: () => number, get: () => number }`.

Section B specifies that an object literal takes its nominal type from the
expected type, and where there is none, from a unique field-name match
against declared interfaces and object-type aliases in the file. Here the
return statement has no expected type, because the function has no declared
return type, and no declared type has fields `inc` and `get`. Section B's
rule yields diagnostic 100090. The test expects acceptance and prints a
structural record type that does not appear anywhere in §A's data
structures.

Test 25 at `sound-mode-design.md:1069` is the same:

```ts
interface Point { x: number; y: number }
const extra = { x: 1, y: 2, z: 3 }
const p: Point = { ...extra }   // REJECT 100072
```

`extra` matches no declared type, so line 2 emits 100090 before the expected
100072 on line 3. The test's expected diagnostic set is incomplete.

Section to change: §A and §B together. Either add an anonymous record type to
§A, or state that a literal with no expected type and no field match becomes a
fresh per-site anonymous nominal type, and define how the printer renders it.

#### B3. Acceptance test 7 contradicts §C, and §G repeats the defect

`sound-mode-design.md:926`:

```ts
interface Shelter<in T extends Animal> { adopt(a: T): void }
```

Section C at `sound-mode-design.md:405` states that interface and class type
parameters that are both constrained and variant are deferred to Phase 2. This
parameter is both. Per §C the declaration produces diagnostic 100070, not the
100071 the test expects. Section G's shelter example has the identical
problem, and that example is the design's own headline demonstration of the
soundness hole being closed.

Section to change: §C, §G and §L test 7. Simplest fix is to drop the
constraint from both examples. Widening §C to allow a constrained variant
parameter is the alternative and is real extra work.

### Should-fix

The first five are substantial. The rest are smaller but each will surface as
a failing or nondeterministic test.

#### S1. The prelude is underspecified and §L cannot run without more of it

Section M promises a hardcoded prelude containing `Array` and later
`Promise`. My probe confirms `Array` is genuinely absent from file locals, so
a prelude is needed. But the acceptance tests also require members the prelude
does not promise:

| Needed | Used by test |
|---|---|
| `String.length` | 1, 20, 23, 24 |
| `String.toUpperCase` | 10, 20 |
| `Number.toFixed` | 17 |
| `Math.PI` | 11, 12 |
| `Array.push` | 20 |
| numeric element read and write on `Array` | 8, 20 |

Section to change: §M. Enumerate the prelude exactly, as a table of names and
member signatures.

#### S2. No rule types any operator

Sections A through I never define the typing of `+`, `*`, `**`, `++`, `<`, or
`===`. Tests 2, 11, 20 and 30 all use them. This is not a large amount of
work, but it is currently absent, and the implementer will invent it.

Section to change: §A. Add a short operator table.

#### S3. Nominal generic supertype instantiation is unspecified and is the real work

Section A's constructor rule says the two declarations must be identical, or
one must transitively extend or implement the other, and then type arguments
are compared by declared variance. It never says the type arguments must be
substituted along the inheritance chain. Test 16 needs exactly that:

```ts
interface Box<out T> { get(): T }
class DogBox implements Box<Dog> { get() { return new Dog() } }
const b: Box<Animal> = new DogBox()
```

Accepting this requires computing, from `DogBox` with no arguments, what its
`Box` instantiation is, namely `Box<Dog>`, and only then comparing `Dog` with
`Animal` under the covariant rule. That needs a function along the lines of
`supertypeInstantiation(subDecl, subArgs, supDecl) []Type`, which appears
nowhere in §A or §M. This is where nominal generic checkers get complicated.

Section to change: §A and §M. Name the function and specify substitution
through the chain.

#### S4. Section A's `isSubtype` enumeration omits the two permissiveness cases §D promises

Under §A's primitive rule, two primitives are related only when their names
are equal, so `number <: void` is false. Test 33 at `sound-mode-design.md:1093`
therefore rejects:

```ts
const cb: () => void = () => 42   // stated ACCEPT
```

The same gap covers §D's shorter-callback permissiveness. Section A's function
rule says parameters are compared "for every required position", which does
not say whose required positions, and so does not license a callback with
fewer parameters.

Section to change: §A. Add an explicit case making anything a subtype of
`void`, and state that the subtype may declare fewer parameters than the
supertype.

#### S5. The `any` crossing rule double-counts

Section I records a crossing on every `isSubtype` call involving the boundary
marker, in either direction, and states that the side table drives exactly one
diagnostic per crossing. Test 17 therefore produces two:

```ts
let x: any = "forty two"          // crossing: string into any
function useNumber(n: number) { return n.toFixed(1) }
useNumber(x)                      // crossing: any into number, the expected 100082
```

Test 18's third line, `function f(x: any): any { return x }`, adds further
crossings to a test whose only expected diagnostic is 100070.

Section to change: §I and §J. Define which crossings are diagnosed, for
example only marker into concrete at a call argument, assignment or return,
and not concrete into marker.

#### S6. `!= null` narrowing is used but not listed

Section E lists four supported narrowing forms: `typeof`, strict equality on a
discriminant, truthiness, and `instanceof`. Test 23 and the accept examples in
both §D and §I use `if (x != null)`, which is none of them.

Section to change: §E. Add the form, or rewrite the three examples to use
truthiness.

#### S7. Which code fires on a nominal mismatch is not stated

Tests 3 and 15 expect 100080 for structurally identical interfaces and
classes. Test 13 expects 100071 for two distinct enums with identical members.
Section J describes 100080 only as "nominal mismatch". The rule that picks
between the two codes does not exist.

Section to change: §J. State it, for example 100080 when both sides are
constructors with equal member-name sets and otherwise 100071.

#### S8. Report locations are unspecified while the tests assert lines

Section M says the table asserts diagnostic codes and one-based lines. Section
L marks the expected line with a trailing comment. Several markers sit on a
line that is not where the reported node starts.

| Test | Marker sits on | Natural node |
|---|---|---|
| 12 | the switch's closing brace | the switch statement, three lines earlier |
| 31 | the constructor line | the field declaration, one line earlier, which is what 100086 names |
| 18 | the second overload signature | ambiguous, since the third signature is also a duplicate |

Section to change: §J. Give each code a reported node.

#### S9. The printer specification cannot make the tests deterministic

Section M describes the printer as a direct structural walk and nothing more.
Four things it must fix and does not:

- Naming of inferred type variables. Test 1 expects `T` for a variable with no
  declared name. Test 20 expects the declared `A` and `B`. The printer must
  prefer declared names and invent the rest by a stated scheme.
- Union member order. Section E says unions are flat and deduplicated, which
  says nothing about order, and deduplication can reorder.
- Literal rendering. Whether a string literal prints with quotes, and how
  numbers and booleans print.
- Whether parameter names appear. Tests 1 and 20 both omit them, consistently,
  but by accident rather than by rule.

Separately, the rule that `let` widens a literal while `const` does not appears
only inside test 21's own prose, not in §E where it belongs.

Section to change: §M for the printer, §E for widening.

#### S10. Test 34 is wrong

`sound-mode-design.md` test 34:

```ts
function f(p: { a: number }) {}
function g(p: { a: number }) {}
declare const px: { a: number } // from f's own parameter position
f(px)
g(px) // REJECT 100071
```

Under §B, each syntactic occurrence of an anonymous object type is its own
nominal type, so the ambient declaration creates a third one. The call on line
4 rejects for the same reason as line 5. The comment claiming the type comes
from the first function's parameter position describes no mechanism that §B
provides. Ambient `declare` is also placed in no phase in §K, and this is the
only test that uses it.

Section to change: §L test 34. Rewrite it so the accepted call genuinely
shares a declaration site, and place ambient declarations in a phase.

#### S11. The expected type may be a union, which §B does not cover

Test 19's nested literal is checked against the field type `Node | null`:

```ts
interface Node { value: number; next: Node | null }
const n: Node = { value: 1, next: { value: 2, next: null } }
```

Section B's bidirectional rule assumes the expected type is one nominal type.

Section to change: §B. Specify that a union expected type resolves to its
unique object-typed member, and which diagnostic fires when there is none or
more than one.

#### S12. Inherited members must count for the excess and missing checks

Test 32's literal supplies a field declared on the parent interface:

```ts
interface Animal2 { name: string }
interface Dog2 extends Animal2 { bark(): void }
const d: Dog2 = { name: "rex", bark() {} }
```

Section B's rule says a field not declared on the target type is an error,
without saying that inherited members count as declared. Taken literally, this
accepted test rejects with 100072 on `name`.

Section to change: §B.

#### S13. Two baselines change, and the integration plan omits them

`help-all.js`, 669 lines, is produced by `tsgo --help --all` and enumerates
every option in the declaration table. `Initialized-TSConfig-with---help.js`
does too. Adding the declaration entry changes both, and the codegen and
baseline job in continuous integration fails until they are accepted.

The curated `--init` template baselines are unaffected as long as the optional
init entry is skipped, and `help.js` is a curated subset that does not list the
model option, so it is also unaffected.

Section to change: the survey's file list and integration plan. Add the two
baselines and the acceptance step.

#### S14. The codegen step needs network access on a cold cache

`generate.go:25` imports `github.com/klauspost/compress/gzip`, and
`generate_deps.go:6` is the only other reference. Nothing in the normal build
uses it, so it is absent from the local module cache in this checkout. I
measured the generator failing to build offline:

```
go: downloading github.com/klauspost/compress v1.20.0
internal/diagnostics/generate.go:25:2: github.com/klauspost/compress@v1.20.0:
  Get "https://proxy.golang.org/...": Forbidden
```

It builds once the module proxy host is allowed. So the mandatory codegen step
for any new diagnostic cannot run until the cache is warmed once.

Section to change: the survey's command list. Note the one-time warm-up.

#### S15. Implicit-any fights the core algorithm

Measured against a real build, test 1 under `--strict`:

```
e2e/t1.ts(1,13): error TS7006: Parameter 'x' implicitly has an 'any' type.
```

Because the hook is additive, the design's headline inference example is
simultaneously an error from the existing checker. Neither document states
whether sound mode implies, suppresses, or ignores that option, nor whether
`--sound` is intended to be used alongside `--strict`.

Section to change: §K. State the interaction.

#### S16. Element access and for-of are in no phase

Section K defers index signatures and array bounds to Phase 2, and iteration
appears in no phase at all. Yet test 8 writes through an index inside `fill`,
and test 20 uses `for (const x of xs)`. Both are required by Phase 1's own
acceptance tests.

Section to change: §K. State that numeric element access and for-of over the
array constructor are Phase 1, and give the element type, which should be the
element type itself rather than a union with undefined, since bounds checking
is deferred.

### Nits

- Section M's concern about the parent-access analyzer can be dropped. That
  analyzer is scoped to `internal/transformers` at
  `tools/customlint/forbidparentaccess.go:41-53` and never applies to a new
  package. Parent pointers are populated by the parser, measured as zero nil
  parents across 62 nodes both before and after binding.
- The children analyzer activates only on methods literally named
  `checkSourceElementWorker` or `checkExpressionWorker`, at
  `tools/customlint/checkchildren.go:50-53`. Avoid those two names and it is
  inert.
- Section G's definite-assignment example still uses a bare `!` field
  assertion with code 100086, while §I rejects bare assertions outright. Test
  31 avoids the conflict by dropping the assertion. Fix §G's example.
- Diagnostics carry no line accessor, so the tests must compute lines with
  `scanner.GetECMALineOfPosition(d.File(), d.Pos())`. Worth one line in §M.
- Interface and class member tables include type parameters. Measured:
  `Box<out T>` yields members `T` with flags 262144 and `get` with flags 8192.
  Filter by symbol flags or the field list will contain the type parameter.
- Enum members live in the symbol's exports table, not its members table.
  Measured: `Status` has an empty members table and two exports. Class symbols
  also carry a synthetic `prototype` export.
- The method versus arrow-property distinction that §D's detachment rule needs
  is free from symbol flags. Measured: `bad() {}` yields flags 8192 and
  `inc = () => {}` yields flags 4.
- Test 16 is not self-contained, since it assumes a class declared above,
  while each table case is one source string.
- Section L states that accept cases print the type of every named
  declaration, which tests 9, 10, 23 and 32 do not do.
- Diagnostic 100083 advises writing `readonly` "at this position" but is
  reported at the call site, where the reader cannot act on that advice. The
  parameter belongs to the callee.
- The correct scanner helper is `GetECMALineAndByteOffsetOfPosition`. There is
  no function named `GetECMALineAndCharacterOfPosition`, which is what I first
  reached for.
- The module path is `github.com/microsoft/TypeScript/tsc`. The task brief
  said `github.com/microsoft/typescript-go`, which is wrong and would break
  every import line.

### Two assets both documents miss

**An existing standalone limited checker.** `internal/pseudochecker` is 1126
lines across three files, importing only the syntax tree, core and debug
packages, with zero callers in the repository. It is the closest precedent for
the proposed package layout, and its kind-tagged type representation at
`internal/pseudochecker/type.go:19-58` is a better model for §A's types than an
interface with one unexported method. It is also a size calibration point: a
much simpler job than sound mode already costs 1126 lines.

**The binder already builds the flow graph standalone.** Measured after
`binder.BindSourceFile` alone, with no program and no checker: 29 nodes in a
thirteen-line file carry a non-nil flow node, and identifiers carry real flow
flags. Section M's narrowing pass can walk that graph the way
`internal/checker/flow.go` does, rather than building a control-flow graph from
scratch. Neither document mentions this. It is the single largest available
saving in the plan.

---

## 4. Size estimate and riskiest items

Lines of Go per file for Phase 1, after the fixes above:

| File | Lines | Note |
|---|---|---|
| `types.go` | 120 | Kind-tagged, following the pseudo-checker |
| `unify.go` | 150 | Find, bind, occurs check, level lowering |
| `subtype.go` | 350 | Includes supertype instantiation per S3 |
| `generalize.go` | 120 | Phase 1 skips the polarity walk |
| `declare.go` | 500 | Interfaces, classes, enums, aliases, override checks, definite assignment |
| `infer.go` | 900 | Bidirectional expressions and statements, calls, literals, operators |
| `narrow.go` | 300 | Reusing the binder flow graph. 600 without it |
| `exhaustive.go` | 120 | |
| `print.go` | 150 | |
| `prelude.go` | 150 | Not in §M. Required per S1 |
| `resolve.go` | 80 | Not in §M. The core scope walk measured at 11 lines |
| `sound.go` | 120 | |
| `sound_test.go` | 700 | 34 cases plus printer assertions |
| Total | 3750 | Plus about 40 lines across four plumbing files and two baselines |

Calibration from this repository:

| Reference | Lines |
|---|---|
| `internal/checker/relater.go`, structural assignability alone | 5046 |
| `internal/checker/flow.go`, narrowing | 2761 |
| `internal/checker/inference.go` | 1685 |
| `internal/pseudochecker`, a far simpler job | 1126 |
| `internal/binder` | 3616 |

Given that the checker's relation file alone exceeds the whole estimate, plan
for 4500 rather than 3750.

Effort for one implementer:

| Phase | Hours |
|---|---|
| Specification fixes, no code | 8 |
| Plumbing and skeleton | 6 |
| Unification, subtyping, generalization | 20 |
| Declarations | 20 |
| Inference | 35 |
| Narrowing | 15 |
| Exhaustiveness | 5 |
| Printer | 6 |
| Tests | 20 |
| Total | 90 to 120 |

Riskiest three implementation items:

1. **The bidirectional plumbing in `infer.go`.** The expected type has to
   thread through calls, returns, object literals, array literals, nested
   literals and unions. Every contradiction I found in §L lives here, namely
   B2, S4, S5 and S11. Section M describes it in one line, which is where the
   estimate is most likely wrong.
2. **Nominal generic instantiation through extends and implements.**
   Unspecified today, per S3, and genuinely hard. It is the difference between
   test 16 passing and the whole variance story not working.
3. **Test determinism.** Without a pinned printer specification and a pinned
   reported node per code, per S8 and S9, the table will be rewritten every
   time the printer drifts, and the suite will not be trustworthy evidence.

---

## 5. Recommendation

**Revise, then implement.** Do not rework. The architecture is correct: the
hook point is right, there is no import cycle, the binder gives enough for
Phase 1, and the light test pattern is sufficient. The defects are in the
diagnostic table and the acceptance tests, both cheap to fix on paper and
expensive to discover in code.

### Exact changes before any code

1. §J: reword the four colliding message texts, per B1.
2. §A and §B: decide what an object literal with no expected type and no field
   match becomes, and fix tests 2 and 25, per B2.
3. §C, §G and §L test 7: remove the constrained variant parameter, or widen
   §C, per B3.
4. §M: enumerate the prelude exactly, per S1.
5. §A: add the operator table, per S2.
6. §A and §M: name and specify supertype instantiation, per S3.
7. §A: add the `void` and lesser-arity cases to `isSubtype`, per S4.
8. §I and §J: define which boundary crossings are diagnosed, per S5.
9. §E: add the null-comparison narrowing form, per S6.
10. §J: state the rule choosing between 100071 and 100080, per S7.
11. §J: give each code a reported node, per S8.
12. §M and §E: pin the printer and the widening rule, per S9.
13. §L test 34: rewrite it, per S10.
14. §B: cover union expected types and inherited members, per S11 and S12.
15. §K: place ambient declarations, element access, for-of, and the
    implicit-any interaction, per S15 and S16.
16. Survey: add the two help baselines and the module cache warm-up, per S13
    and S14.

### Increment order

Each step ends green and testable.

| Step | Work | Acceptance tests covered |
|---|---|---|
| 1 | Plumbing only. Option field, parse arm, declaration entry, all 23 messages, codegen, formatting, the two regenerated help baselines, and a `Check` that returns nothing | One new test asserting `--sound` parses |
| 2 | Nominal skeleton. Types, resolution, prelude, interface and alias declaration, printer | 3, 4, 5, 6, 19, 32, plus 100089 and 100090 |
| 3 | Hindley-Milner core. Unification, generalization, inference for literals, identifiers, calls, functions and operators | 1, 2, 20, 21, 22, plus 100081 |
| 4 | Subtyping. Variance, arrays, unions, `void` and arity | 7, 8, 9, 16, 33 |
| 5 | Classes and enums | 13, 14, 15, 29, 30, 31 |
| 6 | Narrowing and exhaustiveness on the binder's existing flow graph | 10, 11, 12, 23, 24 |
| 7 | Escape hatches. Assertions, boundary crossings, the blanket unsupported diagnostic | 17, 18, 26, 27, 28 |

Step 1 is worth doing first and alone, because it is the only step that
touches shared files, runs codegen, and moves baselines. Landing it separately
keeps every later step confined to one new package.

### What to cut if Phase 1 is too large

Cut the `this` detachment rule, which is §D, test 30 and code 100087, and
class field definite assignment, which is §G, test 31 and code 100086. Both
are flow analyses independent of the type system, both are the only consumers
of their diagnostics, and together they buy the least per hour. Cutting them
shrinks step 5 by roughly 15 hours and removes nothing the type system needs.

Do not cut exhaustiveness. It is small, it is step 6's cheapest half, and it is
one of the design's two headline features.

### Test strategy

The light pattern in §M is correct and sufficient for every Phase 1 feature,
including enums, classes and `this`. My probes confirm that
`binder.BindSourceFile` standalone populates interface members, class members,
enum exports, type alias symbols, file and function locals, parent pointers and
the flow graph, with no program and no host. Nothing in Phase 1 needs program
context.

Three additions to the test plan:

- A scope-chain resolver is needed and is not in §M. Mine is 11 lines and is
  the whole of what §M's "direct Locals-table walk" means in practice.
- Tests must compute lines from positions, since diagnostics have no line
  accessor.
- The end-to-end command-line run needs golden cases under the compiler test
  directory with a `// @sound: true` header. Those baselines will contain both
  checkers' output, because the hook is additive. Test 1 is the clearest
  example, where the existing checker reports implicit any alongside sound
  mode's acceptance. Expect that, and do not treat it as a defect.

A real build takes 0.2 seconds wall time on this machine, and the binary runs
the acceptance programs directly, so end-to-end iteration is cheap.

---

## 6. Confidence and unknowns

High confidence on B1, because I reproduced it by running the real generator
and read the duplicate declarations out of its output. High confidence on every
API claim, because I compiled a package against all of them and ran it. High
confidence on B2 and B3, which are plain readings of the sections they
violate. High confidence on S13 and S14, both measured.

Medium confidence on the size estimate. The inference file is the number I
trust least. The checker's own relation file, at 5046 lines for structural
assignability alone, suggests the total could be low by half even though sound
mode's nominal identity removes most of that file's difficulty.

Three unknowns.

- Whether reusing the binder's flow graph for narrowing is as clean as it
  looks. I confirmed the graph exists and carries real flags, but I did not
  walk it to make a narrowing decision. If it turns out to need checker-side
  state, `narrow.go` doubles to 600 lines.
- Whether the hook compiles and produces diagnostics end to end. I could not
  test this without adding files to the repository, which the task forbids. The
  wiring is traced, the imports are confirmed present, and the cycle question
  is settled, but it is not compiled.
- Whether concurrent edits have changed anything I reviewed. The design file
  grew from 1250 to 1312 lines while I worked. I re-checked all four colliding
  texts and both contradicting tests against the current text and all were
  unchanged, but I did not re-read the whole file.
