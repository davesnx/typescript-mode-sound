# Council v2, implementation and testability review of sound-plan-v2.md §H/§I

Reviewer angle: can Phase 1 be built as described, and can each gate be proved?
Method: I copied the compiler into the scratchpad, implemented the option plumbing
and four Phase 1 gates for real, built it, and measured. Nothing below is from
reading alone unless it says so.

## 1. What I inspected and what I built

### Source sites read in /home/me/workplace/davesnx/typescript-mode-sound/tsc

| Site | Content |
|---|---|
| `internal/checker/relater.go:1532` | `strictVariance := ... && kind != KindMethodDeclaration && kind != KindMethodSignature && kind != KindConstructor` |
| `internal/checker/relater.go:1317-1322` | `getVariances`, returns `c.arrayVariances` for array, readonly array, tuple |
| `internal/checker/checker.go:937` | `c.arrayVariances = []VarianceFlags{VarianceFlagsCovariant}` |
| `internal/checker/checker.go:928` | `c.strictFunctionTypes = GetStrictOptionValue(...)`, the plumbing model |
| `internal/checker/relater.go:4302` | `propertyRelatedTo`, private-brand rule at 4306-4312, readonly/strictSubtype rule at 4336 |
| `internal/checker/relater.go:3935-4000` | `typeArgumentsRelatedTo`, the existing invariant compare pattern to copy |
| `internal/checker/checker.go:12948` | `checkAssignmentOperator`, `leftType` arrives precomputed from `checkBinaryLikeExpression` |
| `internal/checker/checker.go:11567-11568` | `case writeOnly \|\| ast.IsWriteOnlyAccess(node): propType = c.getWriteTypeOfSymbol(prop)` |
| `internal/checker/checker.go:16716-16752` | `getWriteTypeOfSymbolWithDeferredType`, `getWriteTypeOfSymbol` |
| `internal/checker/checker.go:21774, 21934-22000` | `createUnionOrIntersectionProperty`, `writeTypes`, `deferred.writeConstituents` |
| `internal/checker/checker.go:12501-12515` | `checkAssertionDeferred`, reverse compare at 12507 |
| `internal/checker/relater.go:180` and `2694` | two copies of the comparable-relation reverse branch |
| `internal/checker/relater.go:207` | `s&TypeFlagsNever != 0` returns true, the real `as never` mechanism |
| `internal/checker/checker.go:10803` | `checkNonNullAssertion`, 8 lines with an optional-chain branch |
| `internal/checker/checker.go:3099` | `checkTypePredicate` |
| `internal/checker/relater.go:2700` | excess-property freshness gate |
| `internal/checker/checker.go:28547, 28556` | `getRegularTypeOfObjectLiteral` and the freshness strip |
| `internal/checker/checker.go:13588` | `getSpreadType` |
| `internal/checker/checker.go:18131` | the generic branch of `getRestType` |
| `internal/checker/inference.go:1458, 1531, 1558, 1569` | `getCovariantInference`, `getCommonSupertype`, `getSingleCommonSupertype`, `findLeftmostType` |
| `internal/checker/checker.go:10925, 10933` | `checkSatisfiesExpression` and its assignability call |
| `internal/checker/checker.go:4270-4279` | `checkCatchClause`, the any-or-unknown grammar rule |
| `internal/checker/checker.go:3739-3745` | `isImplementationCompatibleWithOverload`, either-direction return check |
| `internal/checker/checker.go:25063` | `getGlobalStrictFunctionType` reads `c.strictBindCallApply` |
| `internal/checker/checker.go:9569, 9673` | `inferTypeArguments`, the only inference entry with an error node |
| `internal/binder/binder.go:95` | `func BindSourceFile(file *ast.SourceFile)`, no options parameter |
| `internal/testrunner/compiler_runner.go:150-193` | `getCompilerVaryByMap`, `runTest`, config naming |
| `internal/testutil/harnessutil/harnessutil.go:291-310, 1038-1074, 1182` | header to option mapping, config variations |
| `internal/diagnostics/generate.go:84-94, 409-460` | `maps.Copy` merge of both JSON files, identifier derivation |
| `internal/bundled/embed.go, noembed.go` | `Embedded = true` unless the `noembed` build tag |

### What I built and ran

Scratchpad copy at `scratchpad/v2impl/tsc`, built to `scratchpad/v2impl/tsgo-sound`.
Implemented: `Sound Tristate`, the parse arm, the declaration-table entry, `c.sound`,
and four gates: method contravariance, mutable array and tuple invariance, mutable
property invariance, union-write intersection. Each gate also got a temporary env
switch so I could attribute every error to one gate. Patch size, changed lines:

| File | Lines |
|---|---|
| `internal/core/compileroptions.go` | 1 |
| `internal/tsoptions/parsinghelpers.go` | 2 |
| `internal/tsoptions/declscompiler.go` | 9 |
| `internal/checker/checker.go` | 22 |
| `internal/checker/relater.go` | 47 |

Real Phase 1 code, without the probe switches, is about 55 lines. Builds clean,
`go vet` clean.

## 2. Current plan in three lines

Phase 1 adds one independent boolean option and 11 in-place gates in
`internal/checker`, each reading `c.sound`, with no lib change, new codes
100069 to 100080, tests as `// @sound: true` compiler cases in a parallel
`sound/` baseline directory plus light `parsetestutil` unit tests. §H claims
the three v1 objections dissolve and that the work is "almost entirely gates",
about 35 to 40 sites.

## 3. Findings

### BLOCKER 1. Method contravariance breaks the bundled lib. §H point 2 is wrong.

On an **empty file** with the default lib, `--strict --sound` reports 112 errors
inside the bundled libs. Attribution, same empty file:

| Gates enabled | Errors in bundled libs |
|---|---|
| all four | 112 |
| method contravariance only | 110 |
| array invariance only | 3 |
| property invariance only | 3 |
| union write only | 0 |
| none | 0 |

Codes: 76 TS2430 interface incorrectly extends, 35 TS2344 constraint not satisfied,
1 TS2411. Most are `lib.dom.d.ts` event-target interfaces, whose `addEventListener`
overrides widen the listener parameter. With `--lib es2022` the count falls to 5.
With `--skipLibCheck` it falls to 0.

§H asserts "`lib.d.ts` is unaffected. It stays fully structural. The 1,757-interface
wall was specific to nominal-by-default." The wall is not specific to nominality.
It reappears through method variance, and it lands on the first gate in Phase 1.
Phase 1 acceptance item 1, "`--sound` compiles a file with no other change", fails
today with the default lib.

Fix: decide and write down one of these. Force `skipLibCheck` on under `--sound`,
which is consistent with §E4 treating every `.d.ts` as a trust boundary. Or exempt
declaration files from the variance gates. Or accept a lib overlay in Phase 1,
which contradicts "No `lib.d.ts` changes". Section to change: §H point 2, §I Phase 1
preamble and acceptance row 1.

### BLOCKER 2. Mutable-property invariance as specified rejects core TypeScript.

§H estimates "~15-25 lines; to confirm exact insertion point in Phase 1". The
insertion point is easy, the rule is not. I put the reverse compare in
`propertyRelatedTo` after the existing forward compare, modelled on the invariant
branch of `typeArgumentsRelatedTo`. Seven idioms, all clean under `--strict`:

| Program | Sound result |
|---|---|
| `const a: {v: string\|number} = { v: "hello" }` | TS2322 |
| `const b: {xs: (string\|number)[]} = { xs: [] }` | TS2322 |
| `interface D extends Base` narrowing a mutable property | TS2430 |
| `f<T extends Opts>({mode: "x"})` | TS2345 |
| `const e: P = { q: 1 }` with `q?: string\|number` | TS2322 |
| `class Sq implements Shape` narrowing a mutable field | TS2420 |
| `const g: {v: string\|number} = w` where `w = {v:"hello"}` | TS2322 |

Only the last one is the hole the plan wants. The first two are the most common
expressions in the language.

I then added a three-line freshness exemption, skip invariance when
`source.objectFlags&ObjectFlagsFreshLiteral != 0`, on the ground that a newly
built literal is not aliased. That fixes rows 1, 2, 4 and 5 and still catches
row 7 and probe `01-mutable-prop.ts`. Rows 3 and 6, interface extends and class
implements, remain rejected, because declaration conformance runs through the same
`assignableRelation` and the relater cannot tell it apart from value flow.

Measured cost on real files, property gate alone, `--skipLibCheck`:

| File | strict errors | with freshness exemption | without | of the first, declaration conformance |
|---|---|---|---|---|
| `zod-schemas.ts` | 324 | +257 | +264 | 247 |
| `excalidraw-core-App.tsx` | 1490 | +11 | +40 | 0 |
| `vscode-extHostTypes.ts` | 56 | 0 | +1 | 0 |
| `vscode-editorGroupView.ts` | 150 | 0 | +2 | 0 |
| `n8n-NodeHelpers.ts` | 34 | 0 | +4 | 0 |

So with the exemption, application code pays almost nothing and generic library
code pays a lot, and 96 percent of the library cost is interface extends, class
implements and generic constraints, not value flow.

To restrict invariance to value flow you need a sixth `Relation` with its own
cache, because the five caches at `checker.go:824-828` are keyed by relation and
type pair only, and the `Relater` is pooled and reset, so a per-call flag would
poison results across call sites. A sixth relation means triaging which call sites
use it. That is the v1 objection, smaller but the same shape. §H should stop
describing this item as a gate.

Section to change: §B row 2, §H row 3, §I Phase 1 row 4. This item is not
Phase-1-cheap. Move it behind an explicit decision on freshness and on
declaration conformance.

### BLOCKER 3. B1 and B2 contradict each other.

B1 wants methods contravariant, like function-typed properties. B2 wants every
mutable property invariant. A function-typed property is a mutable property, so
B2 subsumes B1 with a stricter rule: identity. Under plain invariance
`(a: Dog) => void` and `(a: Animal) => void` never relate, so no object type with
a mutable method or callback field relates to any other, and contravariance never
gets a chance. My implementation had to exclude method symbols, accessors and
call or construct signature types from invariance to be usable at all. The plan
must say which rule wins per property kind. Section to change: §B rows 1 and 2,
§H rows 1 and 3.

### SHOULD-FIX 4. Phase 1 needs almost no new diagnostic codes.

All four gates I built fire through existing codes with correct messages:

| Probe | Code fired |
|---|---|
| `01-mutable-prop.ts` | TS2345, types of property incompatible |
| `02-union-write.ts` | TS2322 |
| `03-array-covariance.ts` | TS2345, via `push` |
| `05-method-bivariance.ts` | TS2322, via parameter mismatch |

Codes 100070 to 100073 in §I are unnecessary. A gate that tightens an existing
relation reports the relation's existing error. New codes belong only where the
message is new: the option description, the union-write conflict, the `as never`
ban, the `catch (e: any)` ban, and the non-principal pick if it survives.

One message does need work. Union-write intersection reports
`Type '"oops"' is not assignable to type 'never'`, because the intersection of
`string` and `number` is `never`. That is the confusing output §F6 says to avoid.
Give it a head message or a dedicated code.

Related constraint, confirmed: `generate.go:409` builds the Go identifier from the
message text alone, and `generate.go:94` merges both JSON files with
`maps.Copy(rawDiagnosticMessages, rawExtraMessages)`, keyed by text. A duplicate
text does not fail the build. It silently replaces the upstream entry, code and
all. One such collision already exists in the tree. Every new message text must be
checked against `diagnosticMessages.json`, not only against the extra file.

### SHOULD-FIX 5. The union-write rule is already computed, in the right place.

§H puts it in `checkAssignmentOperator` at 20 to 30 lines. That is the wrong site.
`checker.go:11567` already routes a write-only property access to
`getWriteTypeOfSymbol`, and `getWriteTypeOfSymbol` already returns an intersection
for synthetic union properties, but only when the constituents came from set
accessors, per the comment at `checker.go:16733-16735`. For plain data properties
`writeTypes` stays nil and the union type is used.

My working change is 8 lines in `createUnionOrIntersectionProperty` plus two
one-word edits in the deferred path: when `c.sound` and the parent is a union and
`writeTypes` is nil, set `writeTypes = propTypes`, and intersect instead of union
in both places. It is smaller than the plan says, it sits where the write type is
defined rather than at one assignment form, and it therefore also covers compound
assignment, destructuring targets and `for` loop targets. Verified: probe
`02-union-write.ts` errors with the gate and passes with it off. Zero new lib
errors. Zero delta on all 16 real files.

### SHOULD-FIX 6. The numeric enum item is based on a wrong example.

§B row 19 says `enum E{A,B}; const e: E = 5` compiles. It does not. Measured on
this compiler:

- `const direct: Status = 5` gives TS2322.
- `describe(5)` gives TS2345.
- `describe(99 as Status)` compiles clean.
- A computed-member enum, `enum Computed { A = f(), B = 2 }`, does accept
  `const c1: Computed = 99` and `g(12345)`, exit 0.

So the answer to the council question is: for a literal enum it is an assertion
issue, which is B4 and lands in Phase 2. There is a real enum issue, but only for
enums with a computed member. Phase 1 row 10 and §K program 6 both need rewriting,
or the item moves to Phase 2 behind the `as` rule.

### SHOULD-FIX 7. The non-principal generic pick has no witness program.

§K program 9 claims `pick(new Dog(), new Cat())` "picks the leftmost silently".
Measured: it reports TS2741 today, because the second argument is checked against
the inference fixed by the first. I tried four variants:

- `pick(new Dog(), new Cat())`: TS2741 today.
- `two([new Dog()], [new Cat()])`: TS2741 today.
- `cb(() => new Dog(), () => new Cat())`: TS2741 today.
- `fromArray([new Dog(), new Cat()])`: compiles, and infers `Cat | Dog`, a union,
  which is sound. Array and object literal candidates are unioned first, at
  `inference.go:1444`.
- `pick2(new B2(), new A2())` and the reverse both infer `A2`, the common
  supertype, which is sound.

I could not construct a program where the leftmost pick is both accepted and
unsound. Structurally identical siblings are interchangeable, so picking one is
harmless; nominally distinct siblings fail the argument check.

Separately, the cited site cannot report an error. `getSingleCommonSupertype` has
no node. The only inference entry point holding a node is
`inferTypeArguments` at `checker.go:9569`, returning at 9673, and two other
callers of `getInferredTypes`, `jsx.go:202` and `checker.go:19817`, hold no node.
So this is a flag plus a deferred report, not "~10 lines: fail instead of picking".

Recommendation: cut from Phase 1 until a witness exists. This is the plan's own
standard, stated in §K.

### SHOULD-FIX 8. Three Phase 1 rows are already true under `--strict`.

- Row 8, `strictBindCallApply` always on. Measured: `f.call(undefined, 1, 2)`
  already errors under `--strict` and only passes with the flag explicitly off.
- Row 7, half of it. `catch (e)` is already `unknown` under `--strict` through
  `useUnknownInCatchVariables`. Only the explicit `catch (e: any)` annotation
  still gets through, and that is one condition at `checker.go:4277`.
- Row 4 of §H's table, `exactOptionalPropertyTypes` mandatory, is one line at
  `checker.go:935`, not 12. The 12 reads all use the cached field.
  `noUncheckedIndexedAccess` is different: 7 reads, no cached field, so it wants
  one new field plus 7 mechanical edits.

The coherent replacement for rows 7 and 8 is one rule: `--sound` forces the whole
strict family on. One line beside `c.sound`. Then say so in §A.

### SHOULD-FIX 9. `relater.go:180` is the wrong site for the `as` rule.

The reverse-direction branch exists twice, at `relater.go:180` in the
`isTypeRelatedTo` fast path and at `relater.go:2694` inside the Relater, and both
belong to the comparable relation in general, not to assertions. Editing them
changes comparability everywhere it is used. The correct change is at
`checkAssertionDeferred`, `checker.go:12507`, replacing `isTypeComparableTo` with
`isTypeAssignableTo` and dropping the base widening at 12506. Same for `as never`:
the mechanism is `isSimpleTypeRelatedTo` returning true for a `never` source at
`relater.go:207`, and the fix is a target check at the assertion site, as §B row 5
already says. Section to change: §H row 5.

### SHOULD-FIX 10. Declaration merging cannot be a binder gate, and neither can §C's brand.

`BindSourceFile(file *ast.SourceFile)` at `binder.go:95` takes no options, and the
result is cached on the file through `file.IsBound()`. Source files are shared
across programs. So no bind-time behaviour may depend on `Sound`. Phase 1 row 11
therefore has to be a checker-side check over merged symbol declarations, not a
merge restriction, and §H's Phase 3 claim that `nominal` brand injection is "a
binder-time step, ~80-150 lines, no relation changes" has the same problem. The
acceptance program itself is real: `interface Foo{numbers} class Foo{}` then
`f.numbers.push(1)` compiles clean today, exit 0, verified.

### NIT 11. Line drift and one wrong description.

`relater.go:2699` is 2700. `checker.go:28548` is 28547 for the function and 28556
for the freshness strip. `checkNonNullAssertion` is 8 lines with an optional-chain
branch, not "three lines". Everything else in §H's table matched exactly:
1532, 1317-1322, 937, 4302, 12948, 12503-12512, 10803, 3099, 13588, 18131,
1558, 1569, 10925, 10933, 4278, 928, 3739-3749, 25063-25068.

## 4. Per-gate table

Sketch size is my measured or estimated real diff, excluding tests.

| # | Gate | Site verified | Gate or machinery | Sketch | Test approach |
|---|---|---|---|---|---|
| 1 | Option plumbing | yes | gate | 12 lines across 3 files, plus one changed baseline | `commandlineparser_test.go` case, `help-all.js` baseline |
| 2 | Method contravariance | yes, `relater.go:1532` | gate, but needs a lib decision | 1 line | `// @sound: true,false` case, plus a lib-error count guard |
| 3 | Mutable array and tuple invariance | yes, `relater.go:1317-1322`, `checker.go:937` | gate | 6 lines, second variance table, readonly and readonly-tuple excluded | paired baseline; probe 03 |
| 4 | Mutable property invariance | yes, `relater.go:4302` | machinery plus a design decision | 28 lines naive, unusable; plus freshness exemption 3 lines; plus a sixth relation if value-flow-only | paired baseline; needs the seven-idiom regression file I wrote |
| 5 | Union-write intersection | wrong site in plan; real site `checker.go:21987`, `16720` | gate | 8 lines plus 2 edits | paired baseline; probe 02; needs a better message |
| 6 | `as never` banned | `relater.go:207` is the mechanism, fix at `checker.go:12507` | gate | 3 lines plus a new message | paired baseline; probe 06 |
| 7 | `catch (e: any)` banned | yes, `checker.go:4277` | gate | 2 lines plus a new message | paired baseline; note `--strict` covers the unannotated case |
| 8 | `strictBindCallApply` always on | yes, `checker.go:929` | redundant under `--strict` | 1 line if kept | fold into "sound forces strict" |
| 9 | Strict overload return check | yes, `checker.go:3745` | gate | 3 lines, drop one direction | needs its own probe; I did not find a witness |
| 10 | Numeric enum range | premise wrong for literal enums | reclassify | assertion rule, or a computed-enum-specific check | rewrite the acceptance program first |
| 11 | Declaration merging restricted | no site in plan; binder has no options | machinery, checker-side | 40 to 80 lines, new message | acceptance program verified real |
| 12 | Non-principal pick | yes, `inference.go:1558`, `1569` | machinery, no error node | flag plus deferred report at `checker.go:9673`, 30 to 60 lines | no witness program exists; cut |

## 5. Test and CI answers

**Default behaviour is provably unchanged, measured.** With the patch applied and
`sound` off, in the scratchpad copy with a full `testdata` tree:

- `go test ./internal/testrunner/...` passes. 39.4 s test time, 48 s wall,
  512 cores. `bundled.Embedded` is a plain `const embedded = true` in
  `embed.go` under `//go:build !noembed`, so nothing is skipped and no build tag
  is needed. The survey's caveat is correct but the practical answer is that it
  runs.
- `go test ./...` produces exactly one changed baseline in the whole tree:
  `testdata/baselines/reference/tsc/commandLine/help-all.js`, which gains five
  lines for `--sound`. The `Initialized-TSConfig-with---help.js` baseline the
  survey addendum also predicted does **not** change, because that list is the
  curated `init.go` subset and adding `sound` there is optional.
- `go test ./...` also fails in `internal/astnav`, `TestGetTouchingPropertyName`,
  and panics rather than skipping. Cause is a missing
  `node_modules/typescript/lib/typescript.js` in my copy, unrelated to the patch.
  Phase 1 authors need `npm ci` before `go test ./...`.

**`// @sound: true` works with no testrunner change, and the plan's parallel
baseline directory is not needed.** Mechanism, verified end to end:
`harnessutil.SetOptionsFromTestConfig` looks the header name up in
`tsoptions.OptionsDeclarations` through `getCommandLineOption` and calls
`tsoptions.ParseCompilerOptions`, which reaches the `case "sound":` arm. So the
declaration-table entry and the parse arm are both load-bearing for test headers.

Better than that: because the entry sets `AffectsSemanticDiagnostics: true` and
`Kind: Boolean`, `sound` joins `getCompilerVaryByMap` at
`compiler_runner.go:152-170` automatically. I wrote
`testdata/tests/cases/compiler/soundMutableProperty.ts` with
`// @sound: true,false` and got two subtests and these local baselines:

```
compiler/soundMutableProperty(sound=true).errors.txt
compiler/soundMutableProperty(sound=true).js / .types / .symbols
compiler/soundMutableProperty(sound=false).js / .types / .symbols
```

The `sound=false` variant produces no `.errors.txt`, the `sound=true` variant
contains the TS2345. One file proves the gate and proves the default in one
baseline pair. Recommend this instead of `testdata/baselines/reference/sound/`.
Section to change: §I Phase 1 test-impact paragraph.

**`parsetestutil` cannot test these gates.** It only parses. Every Phase 1 gate
needs types, so it needs a `Checker`, which needs a `Program`. The pattern is
`checker_test.go:20-60`: `vfstest.FromMap`, `bundled.WrapFS`,
`compiler.NewCompilerHost`, `tsoptions.GetParsedCommandLineOfConfigFile`,
`compiler.NewProgram`, `p.BindSourceFiles()`, `p.GetTypeChecker(t.Context())`.
That is about 25 lines of setup per test and it loads lib. The cheapest real check
is the compiler test case above, not a Go unit test. The survey's §6.2
recommendation was written for a separate `internal/sound` package and does not
transfer to v2's design. Section to change: §I preamble.

**Codegen.** `go generate ./internal/diagnostics/...` regenerates the message table
offline, because `klauspost/compress` is already in the module cache, and I
verified the new constants appear and the package builds. But the same
`go:generate` block also runs `go tool golang.org/x/tools/cmd/stringer` and
`npx dprint fmt`, and `golang.org/x/tools@v0.50.0` is **not** in the module cache,
only its `.mod`. So `go generate ./...` and `npx hereby generate` fail in this
sandbox on a network denial to `proxy.golang.org`. The survey addendum names
`klauspost/compress` as the network dependency. The real one is
`golang.org/x/tools`. Workaround for an offline author: run
`go run generate.go -diagnostics ./diagnostics_generated.go -loc ./loc_generated.go -locdir ./loc`
inside `internal/diagnostics`, then format separately.

**Formatting.** `dprint` is vendored at `node_modules/.bin/dprint` and works
offline, but it needs a writable cache and the default `~/.cache/dprint` is
read-only here, giving "Error creating cache directory". `DPRINT_CACHE_DIR=<scratch>
./node_modules/.bin/dprint check <file>` works. Checked from the repo root, the
tree is format-clean today.

**Diagnostic codes.** 85 entries in `extraDiagnosticMessages.json`, max 100068,
100069 free as of this review. Re-check before the first edit, as the plan says.

**Other CI gates Phase 1 must run:** `npx hereby lint` builds `tools/custom-gcl`
into the repo, so it cannot run read-only; I did not run it. Two lint rules will
bite: `forbidigo` forbids `os` in `internal/checker`, which my probe switches use
and a real change must not, and `depguard` forbids `encoding/json`. `go vet` is
covered inside golangci-lint and passed standalone on my patched packages.

## 6. Recommendation

**Revise §H and §I before starting. Keep the architecture.** The gate approach is
right and cheaper than the plan claims in three places and much more expensive in
one. The corrected Phase 1:

| Step | Content | Effort |
|---|---|---|
| 1 | Option plumbing alone. `Sound Tristate`, parse arm, declaration entry, `c.sound`, `--sound` forces the strict family on, `help-all.js` baseline, one parser test. No behaviour change. | half a day |
| 2 | Decide the lib question. Force `skipLibCheck` under `--sound`, or exempt `.d.ts` from the variance gates. Write it into §A and §E4. | half a day, mostly writing |
| 3 | Method contravariance. One line, one paired baseline, plus a test that asserts the lib error count is zero. | half a day |
| 4 | Mutable array and tuple invariance. Six lines, paired baseline. Extend to `Map` and `Set` here only if §L question 3 is answered yes. | one day |
| 5 | Union-write intersection at `getWriteTypeOfSymbol`, with a real message and a new code. | one day |
| 6 | `as never` ban and `catch (e: any)` ban. Two small gates, two new messages. | one day |

Cut from Phase 1: `strictBindCallApply`, absorbed by step 1. Numeric enum,
premise wrong, revisit with the `as` rule in Phase 2. Non-principal pick, no
witness. Declaration merging, not a gate and no site yet, move to Phase 2 with a
design note.

Move to its own increment, after Phase 1: mutable property invariance. It needs
a written decision on fresh literals and on declaration conformance, and probably
a sixth relation. Treat it as the plan's largest single item, not its fourth
cheapest. The plan's §I risk note says to land rows 3, 4 and 5 together in one PR;
the measurements say the opposite. Rows 3 and 5 are small and independent, row 4
is the project.

Effort for the corrected Phase 1: about a week for one person, plus the property
invariance increment, which I would scope at two to three weeks including the
relation split and a real-code burn-down.

## 7. Confidence and unknowns

| Claim | Confidence | Basis |
|---|---|---|
| 112 lib errors from the gates, 110 from methods alone | high | measured, empty file, per-gate attribution |
| Naive property invariance rejects fresh literals and interface extends | high | seven-idiom probe, measured |
| No new codes needed for gates 2 to 5 | high | measured error output |
| Union write is 8 lines at `getWriteTypeOfSymbol` | high | built and measured |
| `// @sound: true,false` gives paired baselines | high | ran it, baselines listed |
| Full suite unchanged with sound off, one help baseline | high | ran `go test ./...` |
| Literal enums already reject out-of-range numbers | high | measured |
| No witness for the non-principal pick | medium | five programs tried, not a proof of absence |
| Declaration merging and `nominal` brand cannot be bind-time | medium-high | `BindSourceFile` has no options and results are cached per file; I did not try to plumb it |
| A sixth relation is the only way to scope invariance to value flow | medium | caches are keyed by relation and the Relater is pooled; I did not build the alternative |
| Real-code cost numbers | medium | 16 single files with many pre-existing errors from missing imports, not whole projects |

Not verified: `npx hereby lint`, because it writes into the repo. The Phase 2 and
Phase 3 items, except where they overlap Phase 1 sites. Whether forcing
`skipLibCheck` under `--sound` perturbs any existing baseline.
