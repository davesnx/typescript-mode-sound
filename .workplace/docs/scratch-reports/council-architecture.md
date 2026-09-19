# Council report: architecture contrarian

Question: is a new Hindley-Milner checker package (`tsc/internal/sound/`, sharing only
parser and binder) with plain unification plus boundary subtyping the right architecture
for a `sound` TypeScript mode, or would an alternative deliver more for less?

All claims below were checked against the code in this checkout, or run against a
compiler I built from `tsc/cmd/tsc`. Read-only; no Git writes.

---

## 1. Files and symbols inspected

### Documents

- `.workplace/docs/sound-mode-design.md`: §0 lines 13-37, §1 lines 38-50, §A lines 51-288,
  §B lines 289-404, §C lines 405-436, §J lines 784-817, §K lines 818-865, §L lines 866-1000,
  §M lines 1142-1226, §N lines 1227-1298.
- `.workplace/docs/research-hm-sound.md`: §2 lines 124-220, including the comparison table
  and the recommendation paragraph at lines 215-220.
- `.workplace/docs/tsgo-integration-survey.md`: §2 lines 148-253, §5 lines 537-645.

### Code sites

All paths relative to `/home/me/workplace/davesnx/typescript-mode-sound/tsc/`.

| Site | What it shows |
|---|---|
| `internal/checker/relater.go:1532` | `strictVariance` excludes `KindMethodDeclaration`, `KindMethodSignature`, `KindConstructor` |
| `internal/checker/relater.go:1580-1620` | bivariant parameter comparison; `compareTypes` runs both directions when `!strictVariance` |
| `internal/checker/relater.go:1317-1322` | `getVariances` hardcodes `arrayVariances` for `globalArrayType`, `globalReadonlyArrayType`, tuples |
| `internal/checker/checker.go:937` | `c.arrayVariances = []VarianceFlags{VarianceFlagsCovariant}` |
| `internal/checker/relater.go:1370-1390` | variance is *inferred* by probing `isTypeAssignableTo` on synthesized marker types |
| `internal/checker/relater.go:3298-3330` | `relateVariances` structural fallback: `allowStructuralFallback`, `hasCovariantVoidArgument`, error-state restore |
| `internal/checker/relater.go:2699` | excess-property check gated on `source.objectFlags&ObjectFlagsFreshLiteral != 0` |
| `internal/checker/relater.go:3266, 3885, 4643` | three further `ObjectFlagsFreshLiteral` reads that shape related behavior |
| `internal/checker/checker.go:13370` | `objectFlags := ObjectFlagsFreshLiteral` when an object literal type is created |
| `internal/checker/checker.go:28548-28559` | `getRegularTypeOfObjectLiteral` strips freshness |
| `internal/checker/relater.go:4306-4312` | existing nominal escape hatch: separate declarations of a private property make two types unrelated |
| `internal/checker/relater.go:3224, 3293` | `structuredTypeRelatedTo`, `structuredTypeRelatedToWorker`: the only natural insertion point for nominal identity |
| `internal/checker/relater.go:4132, 4473, 3935` | `propertiesRelatedTo`, `signaturesRelatedTo`, `typeArgumentsRelatedTo`: the recursive structural core |
| `internal/checker/checker.go:824-828` | five `Relation` caches: `subtypeRelation`, `strictSubtypeRelation`, `assignableRelation`, `comparableRelation`, `identityRelation` |
| `internal/checker/exports.go:366` | `func (c *Checker) IsTypeAssignableTo(source, target *Type) bool` is already exported |
| `internal/checker/exports.go:131, 179, 183, 80` | `GetTypeFromTypeNode`, `GetDeclaredTypeOfSymbol`, `GetTypeOfSymbol`, `GetUnionType` exported |
| `internal/core/compileroptions.go:78` | `NoUncheckedIndexedAccess Tristate`, the field the design mirrors |
| `internal/core/compileroptions.go:294-299` | `GetStrictOptionValue` returns `options.Strict != TSFalse`, so the strict family defaults ON |
| `internal/checker/checker.go:928, 932` | `c.strictFunctionTypes` and `c.noImplicitAny` derived through `GetStrictOptionValue` |
| `internal/checker/inference.go:315` | the only real `strictFunctionTypes` use outside the relater |
| `internal/checker/inference.go:1434-1460` | `getCovariantInference`: candidates merged by `getCommonSupertype` unless priority implies combination |
| `internal/checker/inference.go:1531-1566` | `getCommonSupertype`, `getSingleCommonSupertype`, `findLeftmostType` |
| `internal/compiler/program.go:1461-1494` | `getBindAndCheckDiagnosticsWithChecker`: the hook point, with the `diags` slice in hand |
| `internal/compiler/program.go:1600-1604` | `SortAndDeduplicateDiagnostics` sorts by `ast.CompareDiagnostics`, which includes the code |
| `internal/compiler/program.go:686-696` | `filterAndSortDiagnostics` |
| `internal/checker/checker.go:6430-6460` | `getIterationTypesOfIterable`: sync path resolves the iterator member directly |
| `internal/checker/checker.go:6861, 6875` | async iterable detection goes through `isTypeAssignableTo` |
| `internal/checker/jsx.go:324-325` | JSX children partitioned by `isTypeAssignableTo(t, anyIterable)` |
| `internal/checker/flow.go:958-960` | narrowing asks assignability in *both* directions |
| `internal/binder/binder.go:95` | `BindSourceFile` runs standalone, as the survey claims |
| `tools/customlint/forbidparentaccess.go:41-45` | the analyzer applies only to `internal/transformers`, never to a new package |
| `tools/customlint/unexportedapi.go:16-33` | flags exported APIs that reference unexported identifiers |
| `internal/bundled/libs/lib.es2015.iterable.d.ts:46, 74` | `interface Iterable<T, ...>` and `interface Array<T>`; `Array<T>` does **not** extend `Iterable<T>` |
| `internal/bundled/libs/lib.es5.d.ts:1535, 1575` | `interface PromiseLike<T>`, `interface ArrayLike<T>`; `Promise<T>` does **not** extend `PromiseLike<T>` |

### Counts measured in this checkout

| Measure | Count |
|---|---|
| `c.isTypeAssignableTo(` call sites in `internal/checker` | 150 |
| `r.isRelatedTo(` recursive call sites | 49 |
| `c.isTypeSubtypeOf(` call sites | 18 |
| `c.isTypeIdenticalTo(` call sites | 24 |
| `c.anyType` reads | 109 |
| `c.errorType` reads | 137 |
| `c.strictNullChecks` reads | 76 |
| `c.noImplicitAny` reads | 41 |
| `c.exactOptionalPropertyTypes` reads | 12 |
| `NoUncheckedIndexedAccess` reads | 8 |
| `c.strictFunctionTypes` real uses, excluding field and init | 2 |
| `Relation` caches on `Checker` | 5 |
| `internal/checker/checker.go` lines | 32565 |
| `internal/checker/relater.go` lines | 5046 |
| `internal/checker` total lines | 60963 |
| interface declarations across bundled libs | 2708 |
| of those, declaring an `extends` clause | 951 |
| therefore relatable only by shape | 1757 |
| `ArrayLike<` positions in bundled libs | 73 |
| `: Iterable<` parameter positions in bundled libs | 196 |
| `ast.Kind` values | 386 |
| kinds handled by `checkExpressionWorker` | 46 |

### Runtime evidence

I built the compiler with `go build -o $SCRATCH/tsgo ./cmd/tsc` after sourcing
`.workplace/tools/env.sh`, and ran every behavioral claim in this report against it.
The exact programs and outputs are reproduced inline in the sections below.

---

## 2. The design's current architecture

A new package `tsc/internal/sound/` reads only a parsed and bound `*ast.SourceFile`
and never imports `internal/checker`. It runs Algorithm J unification over its own
nominal type representation, with mutable union-find variables and Rémy levels for
let-generalization. Subtyping is not in the solver: a separate `isSubtype(sub, sup)`
is called at four syntactic boundaries, namely call arguments, return expressions,
assignments, and object literals against an expected type. Names resolve by walking
`Locals` tables directly, with a hardcoded prelude of `Array<T>` instead of lib.d.ts.
Diagnostics are appended at `program.go:1469` without touching the existing checker.

---

## 3. The alternatives

### ALT-1 "Restrict, don't rewrite": gates inside the existing checker

#### The case for it, argued hard

The mechanical rules are astonishingly cheap, and `strictFunctionTypes` proves the
pattern: two real use sites for a rule that reshapes function assignability across the
whole language. Enumerated concretely, the sound rules that *are* gates:

| Rule | Site or sites | Estimated edit |
|---|---|---|
| No method bivariance | `relater.go:1532` | drop three `kind !=` terms when sound; 1 line |
| Invariant mutable arrays, covariant readonly arrays | `relater.go:1317-1322` plus a second table beside `checker.go:937` | ~6 lines |
| Declared-site variance only, default invariant | `relater.go:1334-1436`, skipping the probe at 1378-1384 | ~10 lines |
| Excess properties at every construction site | `relater.go:2699`, and `checker.go:28548-28559` must stop stripping freshness | 2 primary, 3 related |
| Mandatory `noUncheckedIndexedAccess` | 8 reads: `flow.go:2343`, `checker.go:6280, 6364, 11542, 12840, 23949, 27335` | 8 one-line changes |
| Mandatory `exactOptionalPropertyTypes` | 12 reads | 12 one-line changes |

That is roughly 30 gate sites for behavior that would otherwise cost a second inference
engine. Nominality even has a precedent already in the relater: two types with separate
declarations of a private property are unrelated, `relater.go:4306-4312`. So the idea
that the relater "cannot do nominal" is false on its face. And the payoff is enormous:
real lib.d.ts support, real module support, one diagnostic stream, no duplicate
representation, no printer to write, and the entire language surface already handled.

I confirmed each unsoundness ALT-1 would close is real. Array covariance:

```ts
interface Animal { name: string }
interface Dog extends Animal { bark(): void }
declare const dogs: Dog[]
const animals: Animal[] = dogs
animals.push({ name: "cat" } as Animal)
```

`tsgo --noEmit --strict` reports nothing. Method bivariance, from §C of the design:

```ts
class Animal { name = "" }
class Dog extends Animal { bark() {} }
interface Cell<T> { get(): T; set(v: T): void }
class DogCell implements Cell<Dog> { get(){return new Dog()} set(v:Dog){} }
const c: Cell<Animal> = new DogCell()
```

Accepted. And the spread bypass, F10:

```ts
interface Point { x: number; y: number }
const extra = { x: 1, y: 2, z: 3 }
const q: Point = { ...extra }          // accepted
const p: Point = { x: 1, y: 2, z: 3 }  // TS2353
```

So ALT-1 targets genuine holes with a tiny diff. That is the strongest version of the
argument.

#### Where it dies

Three of the required changes are not gates.

**First: the relation is reentrant, cached, and consumed internally.** Nominal identity
has to live in `structuredTypeRelatedToWorker`, `relater.go:3293`. That function is
reached from 150 `c.isTypeAssignableTo` call sites plus 49 recursive `r.isRelatedTo`
calls. Most of those are internal probes that *require* structural semantics:

- `flow.go:958-960` narrows by asking assignability in both directions.
- `relater.go:1378-1384` discovers variance by probing assignability on marker types.
  Under nominal invariance this degenerates: variance inference asks the very relation
  it is meant to parameterize.
- `checker.go:6875` detects async iterables by `isTypeAssignableTo(t, AsyncIterable<any,any,any>)`.
- `jsx.go:324-325` partitions JSX children the same way.
- `checker.go:10116` decides callability by assignability to `globalFunctionType`.
- `checker.go:8403` decides index applicability the same way.

There is no way to tell a user-facing assignment from an internal probe at that depth.
Doing so means threading a mode flag through `checkTypeRelatedTo` into `isRelatedTo`,
`structuredTypeRelatedTo`, `recursiveTypeRelatedTo`, `propertiesRelatedTo`,
`signaturesRelatedTo`, `typeArgumentsRelatedTo`, and back into `isRelatedTo`
recursively, and adding it to the cache key on all five `Relation` caches at
`checker.go:824-828`. That is not a gate. That is a change to the signature of the
core recursion in a 5046-line file whose every path is performance-tuned.

**Second: lib.d.ts.** 1757 of 2708 interface declarations in the bundled libs have no
`extends` clause, so they can only ever relate by shape. Verified specifics:

- `Array<T>` at `lib.es2015.iterable.d.ts:74` does not extend `Iterable<T>`. It merely
  declares `[Symbol.iterator](): ArrayIterator<T>`.
- `Promise<T>` does not extend `PromiseLike<T>`.
- `Map<K,V>`, `Set<T>`, `NodeList`, `HTMLCollectionBase` extend nothing.
- Lib declares 73 `ArrayLike<` positions and 196 `: Iterable<` parameter positions.
  Every one of them is satisfied structurally.

This program compiles clean today and fails entirely under nominal assignability:

```ts
const pl: PromiseLike<number> = Promise.resolve(1)
const m = new Map<string, number>([["a", 1]])
const s = new Set([1, 2, 3])
const arr = Array.from(m.keys())
async function all() { return Promise.all([Promise.resolve(1), Promise.resolve(2)]) }
function take(x: Iterable<number>) {}
take([1, 2, 3])
take(s)
function takeLike(x: ArrayLike<number>) {}
takeLike([1, 2, 3])
```

`tsgo --noEmit --strict --lib es2022` exits 0 with no output. There is no small fix.
Either lib.d.ts is rewritten with explicit `implements` everywhere, which is upstream
work on 1757 declarations, or lib types are exempted from nominality, which reopens the
structural hole exactly where the ecosystem lives. Note the design's own Phase 1 dodges
this by having no lib and no imports at all; ALT-1 cannot dodge it, because it runs
inside the checker that loads lib.

The sync `for...of` path survives, for the record: `getIterationTypesOfIterable` at
`checker.go:6430` resolves the iterator member directly rather than through
assignability. So the break is narrower than "everything", but it still covers every
`Iterable` and `ArrayLike` parameter position and every `PromiseLike` assignment.

**Third: the structural fallback currently rescues declared variance, so it must die
too.** I verified this, and it was the most surprising finding. With an explicit
contravariance annotation:

```ts
class Animal {}
class Dog extends Animal { bark() {} }
interface Shelter<in T extends Animal> { adopt(a: T): void }
class DogShelter implements Shelter<Dog> { adopt(a: Dog) { a.bark() } }
const s: Shelter<Animal> = new DogShelter()
```

`tsgo --noEmit --strict` accepts this. The variance check fails, then
`relateVariances` at `relater.go:3310-3330` falls back to structural comparison, and
method bivariance lets it through. Rewriting `adopt` as a property-typed function makes
it fail with `TS2322`, confirming the mechanism. Worse, an outright wrong annotation is
silently accepted:

```ts
interface Box<out T> { get(): T; set(v: T): void }
```

No error. So today's declared variance annotations are checked only against
usage-inferred variance, and method bivariance makes almost any annotation consistent.
ALT-1 must therefore kill both the fallback and the inference, and the fallback is the
path that produces the good error elaborations, per the comment at `relater.go:3320-3326`.

#### Does ALT-1 meet the user's stated goal?

No. The user explicitly asked for a Hindley-Milner algorithm written in Go. ALT-1
delivers nominal structure layered on Local Type Inference with no generalization at
all. The existing checker's answer to an unannotated parameter is a hard error:

```ts
const id = (x) => x
```

```
b.ts(1,13): error TS7006: Parameter 'x' implicitly has an 'any' type.
```

That fires with no flags at all, because `GetStrictOptionValue` at
`compileroptions.go:294-299` returns `options.Strict != TSFalse`. Adding let-
generalization, levels, and schemes to a 32565-line checker built around contextual
typing is not a gate; it is a second inference engine inside the first one, sharing
`Type` but not sharing its solving discipline.

Tracked `any` has the same shape. `c.anyType` appears 109 times and `c.errorType` 137
times, almost all error recovery. Diagnosing "every crossing" from inside the checker
means first separating a user-written `any` from a recovered one, and `anyType` is a
singleton intrinsic with no provenance. That means a distinct intrinsic plus an audit
of 109 sites.

#### ALT-1 verdict

| | |
|---|---|
| Feasibility | mechanical rules yes; nominality, HM, tracked `any` no |
| Cost | ~30 gate sites, plus a signature change to the core recursion and five cache keys, plus an unbounded lib.d.ts problem, plus a second inference engine |
| Gains | real lib and module support, one diagnostic stream, no second representation, no printer |
| Loses | the HM algorithm the user asked for; puts nominality inside a cached relation that 199 internal call sites need structural |

**Reject.** It is the cheapest way to close the variance and excess-property holes, and
if the goal were only "stricter TypeScript" it would win. It is not the goal.

---

### ALT-2 "Simple-sub core": keep the new package, use biunification

#### The design's stated sacrifice is not real

§A names its own loss as this program:

```ts
function firstOf<T>(a: T, b: T): T { return a }
const c = firstOf(1, "x")
```

I ran it:

```
a.ts(2,22): error TS2345: Argument of type '"x"' is not assignable to parameter of type '1'.
```

TypeScript rejects it today. The mechanism is `getCommonSupertype` at
`inference.go:1531`, which via `getSingleCommonSupertype` and `findLeftmostType`
returns the leftmost candidate with no supertype to its right, then the second argument
fails against it. So inferring `number | string` there would make sound mode *more
permissive than strict* on that program, and would diverge from what every TypeScript
user expects. The design's headline sacrifice is parity, not a regression. ALT-2's
advertised gain evaporates on contact with the code.

#### The real gap is a missing case in `isSubtype`

§A's `isSubtype` enumerates its cases at lines 206-247: `Primitive`/`Primitive`,
`Literal`, `Union` in both positions, `Func`, `Array`, `Constructor`, `Any`, then
"Anything else: false". There is **no `TypeVar` case**.

Under plain unification an unsolved type variable is exactly what an unannotated
parameter has, and Phase 1's flagship feature, §L test 1, is unannotated parameters.
So:

```ts
declare function log(x: string | number): void
const f = (x) => log(x)
```

`x` gets a fresh variable. At the call boundary the design asks
`isSubtype(var, Union{string, number})`. No case matches, so it returns false, and the
design rejects its own central idiom. There are only two escapes:

1. Unify the variable with the union. That destroys the generalization the whole
   package exists to provide, and it is wrong for any variable that should stay
   polymorphic.
2. Record a bound on the variable and check it later. That is `constrain`, and
   therefore Simple-sub.

This lands on three Phase-1 feature groups, not an edge case: unions F42 and F44-F48,
function contravariance F38-F40, and `T | undefined`. It is the one argument for ALT-2
that survives inspection, and it is a genuine hole in the design as written.

#### Is the coalescing risk real for a nominal language?

Partly, and the design overstates it. With nominal constructors there are far fewer
type variables buried inside record field positions, so bound sets stay shallow and
co-occurrence analysis has less to chew on. But simplification is still needed: without
dead-polar-variable removal, printing produces intersections and unions of nominal
constructors that no human wrote, and the design needs a readable printer anyway for
parent decision 6. So the risk is smaller than §A claims but not zero, and the design's
argument that "printing is free under nominal identity" holds only for *solved* types,
which is the same assumption that produced the missing `TypeVar` case.

#### Cost estimate

From the research doc's own figures at lines 136-138, Simple-sub's core inference is
about 300 lines of Scala and the reference implementation under 500 including parsing
and printing. Go runs roughly two to two and a half times longer for the same logic,
given explicit error returns and no pattern matching.

| Component | Estimated Go lines |
|---|---|
| Simple-sub core: `constrain`, polarity, bounds, extrude | 600 to 750 |
| Coalescing and simplification for printable types | 400 to 500 |
| What it replaces: the design's `unify.go` plus `subtype.go` | 300 to 350 |
| **Net addition** | **700 to 900** |

#### ALT-2 verdict

| | |
|---|---|
| Feasibility | yes; same package, same hook, same tests |
| Cost | 700 to 900 net Go lines, and the highest-risk pass becomes load-bearing for test output |
| Gains | no missing `TypeVar` case; bounds survive generalization; principal types |
| Loses | single-site error locality, which the research table rates as plain HM's one clear advantage |

**Do not adopt now. Make the missing `TypeVar` case the explicit trigger for adopting
it later.** If the fix for that case grows a second bound direction, stop and port
Simple-sub whole rather than growing biunification one case at a time, which produces
the worst of both.

---

### ALT-3 "Hybrid": HM for inference, delegate boundary assignability to the relater

#### Import-feasible, and more so than expected

- `internal/checker` does not import `internal/compiler` outside its own test file, so
  `sound` importing `checker` is acyclic.
- The checker is already in scope at the hook point as the `fileChecker` parameter of
  `getBindAndCheckDiagnosticsWithChecker`, `program.go:1461`. No plumbing needed.
- `IsTypeAssignableTo` is *already exported*, `exports.go:366`. So is
  `GetTypeFromTypeNode` at `exports.go:131`, which hands back the checker's type for
  any annotation node.
- `forbidparentaccess` does not apply, `forbidparentaccess.go:41-45`. `unexportedapi`
  is satisfied because `checker.Type` is exported with unexported `data`.

So the mechanical objection fails. The design's §1 and §M are slightly too pessimistic
about what the checker exposes.

#### Why it still fails

**No exported type constructors.** The exported surface hands back only types the
checker itself built: `GetTypeFromTypeNode`, `GetDeclaredTypeOfSymbol`,
`GetTypeOfSymbol`, `GetUnionType`, and the intrinsic getters. There is no
`CreateAnonymousType`, no signature constructor, no way to lift a sound `Func` or a
fresh `TypeVar` into a `*checker.Type`. So `IsTypeAssignableTo` can only relate two
things the checker already knows, which means annotation against annotation. That is
precisely the case that needs no HM at all. Every boundary where sound has an
*inferred* type on one side, which is every interesting boundary, cannot be delegated.

**The semantics on the other side are the ones sound rejects.** Delegating to the
relater delegates method bivariance, covariant arrays, usage-inferred variance, the
structural fallback proved above, and freshness-gated excess properties. Making the
relater behave differently under a sound flag is ALT-1 smuggled in through the back
door, inheriting the reentrancy and cache-key problem in full.

**Serialization.** Checkers live in a pool of 1 to 256 behind a per-instance mutex,
`checkerpool.go:305-334` and `327-334`. Calling in from sound holds that lock for the
duration of the relation, serializing against the file that checker also owns.

#### ALT-3 verdict

| | |
|---|---|
| Feasibility | imports yes; delegation no |
| Cost | exporting new type constructors, plus ALT-1's flag threading, plus lock contention |
| Gains | in principle: lib support at boundaries only |
| Loses | everything ALT-1 loses, and it still needs the full HM package |

**Reject.** It is ALT-1's cost with the design's cost, and it buys delegation only for
the cases that did not need it.

---

### ALT-4 "Elaborate to a core language first"

#### The direction is inverted

In GHC, Core is the *output* of the type checker. In OCaml, Typedtree is the output of
the type checker. Neither elaborates before typing, because elaboration needs types:
which nominal type an object literal takes, which overload applies, which instantiation
a call gets. For TypeScript this is worse than for Haskell, because the design's own §B
makes the nominal type of an object literal depend on its expected type, which is
exactly what typing computes. An untyped elaborator cannot produce the IR that typing
would need.

#### It does not reduce the AST surface

There are 386 `ast.Kind` values. `checkExpressionWorker` at `checker.go:7898` handles
46 expression kinds. An elaborator must handle the same 46 to emit the IR, so the
surface is duplicated rather than shrunk, and the Phase-1 package now has two tree
walks instead of one.

#### The desugarings that would help are already out of scope

Genuinely type-independent lowerings exist: optional chaining, nullish coalescing,
destructuring, `for...of`, template literals, class sugar. Every one of those is pushed
out of Phase 1 by §K, either to Phase 2 or to diagnostic 100070. So in Phase 1 the pass
lowers nothing that Phase 1 supports.

#### It costs a diagnostic-provenance layer

§J attaches every diagnostic with `ast.NewDiagnostic(file, node.Loc, ...)`. An IR needs
a source-mapping layer so every core node can report a position in the original tree.
That is new infrastructure for zero Phase-1 benefit.

#### ALT-4 verdict

| | |
|---|---|
| Feasibility | yes, but backwards |
| Cost | a second tree, a second 46-kind walk, plus source mapping |
| Gains | none in Phase 1 |
| Loses | one pass of indirection between the user's code and every diagnostic |

**Reject for Phase 1.** Revisit only if Phase 3 lands decorators, JSX, and conditional
types, where a typed core IR would genuinely pay for itself as the checker's *output*.

---

## 4. Findings on the additive hook

Yes, the additive hook produces contradictory diagnostics on the same node, in both
directions. Every case below was run.

Context that makes this sharper than the design assumes: this compiler defaults the
strict family ON. `GetStrictOptionValue` at `compileroptions.go:294-299` returns
`options.Strict != TSFalse`, so with `Strict` unset, `noImplicitAny` is true. I
confirmed `TS7006` fires with no flags at all, and is silenced only by `--strict false`
or `--noImplicitAny false`.

### 4a. The existing checker errors where sound accepts

| Program | Existing checker | Design position |
|---|---|---|
| `const id = (x) => x` | `TS7006` implicit any at 1,13 | §L test 1: ACCEPT, `forall T. (T) => T` |
| `function useIt(f) { return f(1) }` | `TS7006` at 1,16 | must accept; `f` is inferred |
| `const box = { data: [] }` then `box.data.push(1)` | `TS2345`, parameter of type `never` | §A names `let x = { data: [] }` as the idiom its generalization rule "covers directly" |

The first of these is the flagship acceptance test for the whole prototype. Under the
additive hook it cannot compile clean unless the user disables `noImplicitAny`, which
means disabling the thing sound mode is supposed to be stricter than. This is the single
most consequential additive-hook finding.

### 4b. Both checkers fire on the same node

Verified with real runs:

| Existing diagnostic | Sound code | Program |
|---|---|---|
| `TS2353` object literal may only specify known properties | 100072 | §L test 4 |
| `TS2741` property missing | 100073 | §L test 5 |
| `TS18048` possibly undefined | 100075 | §B optional-property example |
| `TS2322` not assignable | 100071 | §L test 13, enum cross-assignment |
| `TS2554` expected N arguments | 100079 | arity |
| `TS2540` cannot assign to read-only property | 100085 | §B readonly example |
| `TS2564` no initializer and not definitely assigned | 100086 | §G class field |
| `TS2366` function lacks ending return statement | 100078 | §L test 12, non-exhaustive switch |

That is 8 of the 23 proposed codes duplicating an existing one on the same span.
`SortAndDeduplicateDiagnostics` at `program.go:1600-1604` sorts with
`ast.CompareDiagnostics`, which includes the code, so it will not merge them. The user
sees both.

### 4c. Sound-only codes, no conflict

100077 non-null assertion, 100080 nominal mismatch, 100082 `any` crossing, 100083 array
invariance, 100089 and 100090 ambiguous or absent nominal match. These fire where strict
is silent, which is the intended additive direction and causes no problem.

### 4d. Should sound suppress, and can it?

Yes to both.

It **can**, cheaply. At `program.go:1469` the `diags` slice is already in hand before
the directive handling and the sort. A `core.Filter` on `d.Code()`, gated on
`compilerOptions.Sound.IsTrue()`, placed immediately before the sound append, is about
ten lines and needs no other pipeline change. Survey §2.4 already describes this shape.

It **should**, for two disjoint reasons:

- The 8 duplicates in 4b are pure noise. Sound's message is strictly more specific in
  each case, so suppressing the existing code loses nothing.
- The implicit-any codes in 4a, `TS7006` and its sibling `TS7005` for variables, are not
  noise but contradiction. Sound mode's inference *supersedes* them: a parameter with no
  annotation is not an error under HM, it is a type variable. These must be suppressed or
  the prototype's central claim cannot be demonstrated.

The `never[]` case in 4a is different and should **not** be suppressed, because it
exposes a real defect in the design, covered next.

---

## 5. Recommendation

**Keep the design's architecture.** New package, parser and binder only, additive hook,
plain HM with boundary subtyping. It is the only option that delivers the Hindley-Milner
algorithm the user asked for, and the three alternatives fail on measured evidence
rather than on preference. Make three changes.

### Change 1: add a `TypeVar` case to `isSubtype`, and say which one

§A lines 206-247 must gain a case for an unresolved variable, and the design must state
which discipline it picks:

- **Option A, deferred constraint.** Record `var <: sup` on the variable and re-check at
  the enclosing generalization point. Sound, keeps polymorphism, and is the honest
  minimum.
- **Option B, unify and document.** Call `unify(var, sup)`. Simpler, loses polymorphism
  at every union-typed boundary, and must be named as a known restriction in §A
  alongside the `firstOf` note.

Pick one explicitly. Without either, the algorithm as written rejects `const f = (x) => log(x)`
where `log` takes `string | number`, which is the same shape as §L test 1. And set a
stop rule: if Option A grows a second bound direction, that is biunification, and
Simple-sub should be ported whole rather than grown case by case.

### Change 2: suppress ten diagnostic codes at the hook

Ten lines at `program.go:1469`, gated on `compilerOptions.Sound.IsTrue()`: filter the 8
duplicates from section 4b plus `TS7006` and `TS7005`. Place the filter before the sound
append so the existing directive handling and sort still see one clean list.

### Change 3: fix §A's generalization rule

§A's Phase-1 shortcut says an array or object literal "is always treated as a syntactic
value regardless of the mutability of its element/field types, so it generalizes under
the base rule without needing the polarity walk at all."

That reintroduces the polymorphic-reference unsoundness inside a mode named sound, and
it contradicts §H, which declares mutable arrays invariant in their element type.
OCaml's relaxed value restriction generalizes only variables occurring covariantly,
which is exactly why `let a = [||]` gets a weak variable while `let x = []` generalizes:
`'a array` is invariant because arrays are mutable. Under the design's shortcut,
`const box = { data: [] }` generalizes to `forall T. { data: T[] }`, and then both
`box.data.push(1)` and `box.data.push("x")` typecheck against one underlying array.

Delete the shortcut. Keep the polarity walk, and apply it to literals too. Note that the
existing checker's `never[]` evolving-array behavior, ugly as it is, does not have this
hole, which is why the `TS2345` in section 4a should be left visible.

### Further defects found while reading, independent of architecture

These are not architecture questions but they will each break a listed acceptance test.

1. **§L test 2 contradicts §B.** The test expects ACCEPT with the printed type
   `{ inc: () => number, get: () => number }` for a returned object literal. §B requires
   a unique declared-interface field-name match when no expected type is in scope, and
   that program declares no interface. §B therefore gives 100090. Either §B needs an
   explicit "anonymous structural record when nothing matches" escape, which reopens
   structural typing that §B's own rejected-alternatives list closes, or test 2 must be
   rewritten with an annotation.
2. **§L test 11 uses `Math.PI`.** §M's prelude is `Array<T>` and a few methods. `Math`
   does not resolve. Either add `Math` to the prelude or change the test.
3. **§M overstates a lint constraint.** `forbidparentaccess` applies only to
   `internal/transformers`, per `forbidparentaccess.go:41-45`. It is a non-issue for a
   new package and should be dropped from the table.
4. **§C's declared-variance rule is a larger behavior change than §C implies.** I
   verified that today's compiler accepts `interface Box<out T> { get(): T; set(v: T): void }`
   with no complaint, because method bivariance makes almost any annotation consistent
   with usage-inferred variance. So existing code carrying `in` and `out` annotations has
   never had them enforced, and re-annotation under sound mode will surface latent errors
   in code that already compiles.

### Confidence

| Claim | Confidence | Basis |
|---|---|---|
| Reject ALT-1 | High | 199 internal relation call sites; 1757 lib interfaces without `extends`; structural fallback demonstrated at runtime |
| Reject ALT-3 | High | no exported type constructors; relater semantics are the rejected ones |
| Reject ALT-4 | High | elaboration needs types; 46 kinds duplicated, not removed |
| ALT-2 deferred, not rejected | Medium-high | the missing `TypeVar` case is certain; whether a deferred-constraint patch stays small is not |
| Additive-hook findings | High | every case reproduced against a built compiler |
| Generalization defect | High | follows from §H's own invariance rule plus standard relaxed-value-restriction semantics |

### Unknowns

- Whether the `TypeVar` patch in Change 1 stays under a hundred lines, or drifts into
  biunification. This is the main thing to watch during Phase 1.
- How `narrow.go`, which §M keeps as a separate pass, interacts with unsolved HM
  variables. Neither input document specifies this, and narrowing a type variable is not
  a defined operation in either §A or §E.
- The real rate of diagnostics 100089 and 100090. Only dogfooding shows it, as §N item 2
  already says.
- Whether Phase 2 survives nominal lib.d.ts. The 1757 interfaces without an `extends`
  clause are a wall for *every* architecture considered here, not just for ALT-1. Phase 1
  avoids it by having no imports; Phase 2 cannot. This deserves its own council question
  before Phase 2 scoping, and §N item 3's answer of "every `.d.ts` value defaults to
  `Any`" does not address it, because the problem is lib's internal structural
  relationships, not the trust boundary.
