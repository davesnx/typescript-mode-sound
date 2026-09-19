# 07 — Dogfood: the Effect library's own source under sound mode

Question: does Effect itself compile under sound mode, and at what cost?

Read-only in the repository. No Git writes. No sub-agents. All work under
`scratchpad/dogfood-effect/`. Every run: fresh `--tsBuildInfoFile`,
`GOMEMLIMIT=16GiB`, `timeout -s KILL 600`, `/usr/bin/time -v`, exit code and
stderr both recorded, crash pattern `fatal error|panic:|^runtime:` scanned over
stdout and stderr, diagnostic diffs keyed on `(file, line, column, code)`.
Harness: `scratchpad/dogfood-effect/r.sh`. 77 runs recorded; **0 crashes**.

---

## 0. Three-line answer

1. **Yes, and cheaply.** Effect's core package compiles under sound mode with
   **1,264 diagnostics** over a 3-diagnostic baseline, **no capacity
   diagnostics, no crash, and no measurable slowdown** (2.05 s sound off,
   2.05 s sound on). The zod 1,386 s blow-up does **not** reproduce.
2. **One interface causes 95 percent of it.** 1,205 of the 1,261 new
   diagnostics come from the method-contravariance gate, and almost all trace
   to the `Schema`/`Bottom`/`Top` hierarchy, whose methods take the self type
   as a parameter. `Effect<A, E, R>` itself is a pipeable with no such method
   and is **untouched**.
3. **The later design costs Effect more, not less.** The current recommended
   switch set raises 1,264 to **2,698**, and the extra lands in Effect's core
   (`Channel`, `Stream`, `internal/effect`). The cause is `synvar` reading
   Effect's phantom `Unify` members as variance-bearing. That is a design
   defect, not an Effect defect.

---

## 1. Setup

| item | value |
|---|---|
| repository | `https://github.com/Effect-TS/effect`, default branch |
| commit | `d62dd0d65252e5d3635538f0e41adc7c08aa9beb` |
| date | 2026-09-19, "Version Packages (rc)" (#8201) |
| version | `effect@4.0.0-rc.116` |
| TypeScript pinned by Effect | `^7.0.2` (the native Go compiler) |
| `packages/effect/src` | 493 `.ts` files, 362,445 lines |
| program size, src config | 685 files, 478,661 lines |

**This is Effect v4.** There is no separate `packages/schema`: Schema now lives
inside `packages/effect`. That makes the core package the right and the only
target for the schema question.

**Install.** `packages/effect` has **no runtime dependencies**; its only need is
`@types/node`, because its tsconfig sets `"types": ["node"]`. The full pnpm
install was therefore not needed. `npm` cannot read the root `package.json`
(pnpm `workspace:` protocol), so the packages were installed into a sibling
directory `deps/` and linked as `effect/node_modules`. Test-tree packages
(`vitest`, `tstyche`, `fast-check`, `immer`, `ajv`, `ajv-draft-04`) were added
the same way.

**Removed tsconfig options: none used.** Effect's `tsconfig.base.json` targets
`ES2022` with `module: NodeNext`, no `downlevelIteration`, no `outFile`, no
`baseUrl`, and does not disable `esModuleInterop` or
`allowSyntheticDefaultImports`. None of the nine options removed in TypeScript
7 appear. **No tsconfig rewrite was needed for `packages/effect`.**

Two local configs were written for the second and third configurations only,
because Effect's own test config covers the whole monorepo:

- `tsconfig.efftest.json`: `packages/effect/test` and `typetest`, with `paths`
  to `effect` source and `@effect/vitest` source.
- `tsconfig.platbrowser.json` and `tsconfig.platbrowser-dts.json`:
  `packages/platform/browser`, resolving `effect` to source and to the built
  declarations respectively.

Effect's base config also carries a `plugins` entry for
`@effect/language-service`. That is language-service only. Both compilers
ignore it.

### Baseline sanity

**Effect's own pinned compiler is clean.**

```
deps/node_modules/.bin/tsc -p packages/effect/tsconfig.json --noEmit
→ 0 diagnostics, exit 0, 2.66 s, 1,172 MB
```

Verified cold: `--extendedDiagnostics` reports 819,749 types and 2,982,852
instantiations, so the check really ran. A first attempt read a stale
`tsbuildinfo` and reported 340 types; every later run deletes its buildinfo
first.

**The sound binary is not clean with sound off.** `built/local/tsc` (7.1.0-dev)
reports **3** diagnostics with sound off, at
`SchemaAST.ts(3020,51)`, `unstable/http/HttpClient.ts(388,5)` and
`unstable/schema/SchemaCompiler/runtime.ts(78,49)`. These are upstream drift
between 7.0.2 and the 7.1.0-dev base, not sound gates: the scratch build
`reach/tsgo-r5` reports the same 3, and running with every sound gate off
(`SOUND_OFF=all --sound`) reproduces the same 3 sites. **All sound-mode counts
below are stated against this 3-diagnostic baseline.**

---

## 2. Results, per configuration

### 2.1 `packages/effect` source (the core library)

Wall and RSS are medians of three fresh runs.

| binary | sound | diagnostics | capacity (TS2589/TS2859) | crash | wall | peak RSS |
|---|---|---|---|---|---|---|
| `tsc` 7.0.2 (Effect's pin) | n/a | **0** | 0 | no | 2.66 s | 1,172 MB |
| `built/local/tsc` 7.1.0-dev | off | **3** | 0 | no | 2.05 s | 808 MB |
| `built/local/tsc` 7.1.0-dev | **on** | **1,264** | **0** | **no** | **2.05 s** | 1,108 MB |
| `reach/tsgo-r5`, no switches | on | 1,264 | 0 | no | 2.05 s | 1,088 MB |
| `reach/tsgo-r5`, step 0 | on | **2,711** | 0 | no | 1.86 s | 840 MB |
| `reach/tsgo-r5`, final design | on | **2,698** | 0 | no | 1.95 s | 872 MB |

Step 0 is `SOUND_OFF=structfallback,recheckfailures` with
`SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard`. The final design adds
`vf,tuparr,eoptscope,eoptorigin,eoptspread,arrreach`.

**Equivalence check.** `reach/tsgo-r5` with no switches gives a diagnostic set
**byte-identical**, keyed on `(file, line, column, code)`, to the Phase 1
binary. Two runs of the Phase 1 binary are also identical. The r5 attribution
below therefore describes the Phase 1 design exactly.

**Sound mode is free on Effect.** Wall time is unchanged, to the hundredth of a
second. Peak RSS rises 808 MB → 1,108 MB, 37 percent. There is no capacity
diagnostic anywhere, and no run in this ledger crashed.

Diagnostics touch **91 of 685 program files**; 67 of those come from the method
gate alone.

### 2.2 `packages/effect` tests and type tests

454 files under `test/` and `typetest/`.

| binary | sound | diagnostics | crash | wall | peak RSS |
|---|---|---|---|---|---|
| `tsc` 7.0.2 | n/a | 14 | no | 3.79 s | 1,741 MB |
| Phase 1 | off | 17 | no | 3.30 s | 1,675 MB |
| Phase 1 | **on** | **4,945** | no | 3.60 s | 2,085 MB |
| r5 final design | on | **8,294** | no | 3.73 s | 1,839 MB |

The 14-diagnostic baseline is my install, not Effect: 3 are `TS2307` for
`@effect/platform-node`, which I did not install, and 11 cascade from them.
Effect's own CI checks these through the monorepo config.

The same shape holds: with `SOUND_OFF=methods` the 4,945 falls to **191**. The
method gate is **96 percent** of the test-tree cost.

### 2.3 `packages/platform/browser`, a consumer of Effect

This is the number that matters to a user of the library. Same package, two
resolutions: through Effect's `src`, and through Effect's built `.d.ts`
(126 declaration files in the program, 0 source files, verified with
`--listFiles`).

| resolution | 7.0.2 | sound off | Phase 1 sound | r5 final |
|---|---|---|---|---|
| `effect` → `src` (whole program) | 0 | 2 | 209 | 896 |
| `effect` → `src`, browser's own files | 0 | 0 | 2 | 73 |
| **`effect` → shipped `.d.ts`** | **0** | **0** | **2** | **22** |

The method gate exempts `.d.ts` targets, so **a consumer that installs `effect`
from npm pays almost nothing.** The 1,264 is a cost Effect's maintainers pay on
their own tree, not a cost they pass on. The two remaining diagnostics are
`BrowserPersistence.ts(170,37)` and `(179,48)`, both `string[]` passed where the
DOM library wants `IDBValidKey`, which is mutable-array invariance against a
library type.

---

## 3. Classification

### 3.1 By gate, `packages/effect` source, Phase 1 design

Each row turns off exactly one gate. Measured on `reach/tsgo-r5`, which is
byte-identical to the Phase 1 binary with no switches.

| gate turned off | diagnostics | attributable to the gate | share |
|---|---|---|---|
| (none) | 1,264 | — | — |
| **methods** (method contravariance) | 59 | **1,205** | **95.6 %** |
| **arrays** (mutable array invariance) | 1,222 | **42** | 3.3 % |
| **asnever** (`as never`, TS100071) | 1,256 | **8** | 0.6 % |
| **spread** (generic spread, TS100073) | 1,259 | **5** | 0.4 % |
| eopt (`exactOptionalPropertyTypes` forcing) | 1,264 | **0** | 0 % |
| unionwrite (TS100070) | 1,264 | 0 | 0 % |
| catchany (TS100072) | 1,264 | 0 | 0 % |
| purearrays | 1,264 | 0 | 0 % |
| notuples | 1,264 | 0 | 0 % |
| arraylit (array-literal relief) | 1,293 | **−29** | relief valve |
| all | 3 | 1,261 | — |

**Strict-family forcing costs Effect nothing.** Effect already sets
`strict: true` **and** `exactOptionalPropertyTypes: true` in
`tsconfig.base.json`. Sound mode forces the strict family through
`GetStrictOptionValue` and forces eOPT at `checker.go:939`; both are already on.
The `eopt` row confirms this empirically: turning the gate off changes nothing,
because Effect's own config keeps eOPT on regardless.

`arraylit` is a relief valve worth 29 diagnostics: turning it **off** raises the
count. Nothing else interacts. One site,
`unstable/ai/McpSchema.ts(2142,71) TS2345`, appears whenever any gate is turned
off; it is an error-suppression artefact, not a gate cost.

`SOUND_OFF=all` recovers the sound-off baseline exactly, at the same three
sites. One site changes code label only, `TS2322` → `TS2719`, because the
message text names eOPT.

### 3.2 By code, Phase 1 sound on

| code | count | meaning |
|---|---|---|
| TS2322 | 415 | not assignable |
| TS2345 | 287 | argument not assignable |
| TS2339 | 208 | property does not exist — **cascade** |
| TS2344 | 119 | does not satisfy constraint |
| TS7031 | 64 | binding element implicitly any — **cascade** |
| TS7006 | 30 | parameter implicitly any — **cascade** |
| TS18046 | 27 | value is `unknown` — **cascade** |
| TS2636 | 18 | **declared `in`/`out` annotation is now wrong** |
| TS1360 | 18 | does not satisfy expected type |
| TS2375 | 16 | eOPT mismatch |
| TS2769 | 15 | no overload matches |
| TS2488 | 12 | missing `Symbol.iterator` — cascade |
| **TS100071** | **8** | `as never` |
| TS2352 | 6 | unsafe assertion |
| others | 21 | — |

Of the 1,204 method-gate blocks, **668 name a `Bottom`/`Top` method** in the
message chain (`annotate` 507, `rebuild` 119, the rest `make`/`check`), **347
carry a cascade-shaped code** with no method named, and 189 are other shapes.
The true count of independent findings is far below 1,264.

### 3.3 Where the cost sits

Diagnostics are concentrated, not spread. The method gate touches 67 files.
The top twelve carry 703 of 1,204:

| file | count |
|---|---|
| `unstable/ai/McpSchema.ts` | 112 |
| `SchemaRepresentation.ts` | 92 |
| `unstable/schema/Model.ts` | 71 |
| `unstable/ai/internal/mcpProtocol/v2025_06_18.ts` | 66 |
| `unstable/ai/Response.ts` | 65 |
| `unstable/ai/internal/mcpProtocol/v2025_11_25.ts` | 61 |
| `unstable/ai/internal/mcpProtocol/v2025_03_26.ts` | 60 |
| `Schema.ts` | 57 |
| `unstable/ai/internal/mcpSchema/v2026_07_28.ts` | 55 |
| `unstable/ai/internal/mcpProtocol/v2024_11_05.ts` | 54 |
| `unstable/ai/internal/mcpSchema/v2024_11_05.ts` | 46 |
| `unstable/ai/McpServer.ts` | 40 |

Every one of these builds schemas. The non-schema, non-`unstable` core carries
**42 diagnostics across 18 files**, the largest being
`internal/schema/fromRepresentation.ts` at 9, `Stream.ts` at 8 and
`PubSub.ts` at 6. `Effect.ts`, `Layer.ts`, `Fiber.ts`, `Chunk.ts`, `Cause.ts`
and `Context.ts` are all **clean**.

---

## 4. The root cause: `Bottom`, `Top`, and self-typed method parameters

`packages/effect/src/Schema.ts:156` declares:

```ts
export interface BottomWithoutNew<
  out T, out E, out RD, out RE,
  out Ast extends SchemaAST.AST,
  out Rebuild extends Top,
  ...
> extends Pipeable.Pipeable {
  readonly "Type": T
  annotate(annotations: Annotations.Bottom<this["Type"], this["~type.parameters"]>): this["Rebuild"]
  annotateKey(annotations: Annotations.Key<this["Type"]>): this["Rebuild"]
  check(...checks: readonly [SchemaAST.Check<this["Type"]>, ...]): this["Rebuild"]
  rebuild(ast: this["ast"]): this["Rebuild"]
  make(input: this["~type.make.in"], options?: MakeOptions): T
}
```

`T` and `Ast` appear in the **return** position (`"Type": T`) and in **method
parameter** positions (`annotate`, `check`, `rebuild`, `make`). Under
TypeScript's bivariant method parameters the `out` annotations hold. Under
method contravariance they do not: `T` is invariant.

Three things follow, and they are the whole 1,205.

**One.** The annotations themselves become wrong, at the declaration:

```
Schema.ts(157,3): TS2636: Type 'BottomWithoutNew<sub-T, …>' is not assignable to
  'BottomWithoutNew<super-T, …>' as implied by variance annotation.
  Types of property 'annotate' are incompatible.
```

18 such sites: 10 in `Schema.ts`, 4 in `SchemaAST.ts`, 2 in `PubSub.ts`,
2 more. Effect's own `in`/`out` annotations — 431 `out` and 525 `in` across the
source — are correct today and become incorrect under the gate. **This is the
direct interaction the question asked about.**

**Two.** `Top`, Effect's universal schema supertype, stops working:

```
Schema.ts(935,18): TS2430: Interface 'Schema<T>' incorrectly extends interface 'Top'.
McpSchema.ts(147,63): TS2345: Argument of type 'Struct<{…}>' is not assignable to
  parameter of type 'Top'.  Types of property 'annotate' are incompatible.
```

`Top` declares `annotate(annotations: Bottom<unknown, any>): Top`. A concrete
`Struct<{a: String}>` declares `annotate(annotations: Bottom<{a: string}>)`.
Contravariance needs `Bottom<unknown, any>` assignable to `Bottom<{a: string}>`,
and `unknown` is not assignable to a concrete object type. **Every schema value
passed where `Top` is expected fails.** That is the bulk of the 507
`annotate` chains.

**Three.** Everything downstream cascades. `Sharding.ts` alone shows 21
`TS2339` of the form `Property 'requestId' does not exist on type
'PartialRequest'`, because a schema-derived union lost its members upstream.
The 64 `TS7031` and 30 `TS7006` are the same thing: a failed call loses the
contextual type and the callback parameters become implicit `any`.

### Why `Effect<A, E, R>` escapes

```ts
export interface Effect<out A, out E = never, out R = never> extends Pipeable, Inspectable {
  readonly [TypeId]: Variance<A, E, R>
  [Symbol.iterator](): EffectIterator<Effect<A, E, R>>
  ...
}
```

Effect's operators are free functions (`Effect.map(self, f)`), not methods.
`[Symbol.iterator]()` takes no parameter. `pipe` takes functions, whose
parameters were already contravariant. **`Effect<A, E, R>` has no method with a
parameter mentioning `A`, so method contravariance cannot bite it.** The
pipeable style, chosen for tree-shaking and inference, turns out to be exactly
the style the gate rewards. The method-syntax style Schema uses for its builder
API is exactly the style it punishes.

---

## 5. Top sites read, with verdicts

Seventeen sites, covering every gate that fires. "Rule" means the rule that
would accept the code if the design changed.

| # | site | code | gate | verdict |
|---|---|---|---|---|
| 1 | `Schema.ts(157,3)` | TS2636 | methods | **True by rule, no runtime hazard.** `out T` is a lie once `annotate` takes `Bottom<this["Type"]>`. At runtime the annotations bag carries no `T` value, so nothing can go wrong. |
| 2 | `Schema.ts(935,18)` | TS2430 | methods | **True by rule.** `Schema<T>` cannot extend `Top`. Same cause. |
| 3 | `Schema.ts(161,3)` | TS2636 | methods | **True, with a hazard.** `rebuild(ast: this["ast"])`. See row 5. |
| 4 | `Schema.ts(163,3)` | TS2636 | methods | True by rule. `make(input: this["~type.make.in"])`. |
| 5 | `SchemaRepresentation.ts(611,5)` | TS2345 | methods | **True positive, real hazard.** `Null` passed as `Decoder<null, never>`. `Null.rebuild` takes a `Null` node; through the `Decoder` view a caller may hand it any `AST`, and the implementation reads `Null`-shaped fields off it. |
| 6 | `McpSchema.ts(147,63)` | TS2345 | methods | Cascade of row 2. A concrete `Struct` passed where `Top` is expected. 112 such in this file. |
| 7 | `Model.ts(338,23)` | TS2344 | methods | Cascade of row 2, through a constraint `Config` whose index signature is `Top`. |
| 8 | `Sharding.ts(700,102)` | TS2339 | methods | **Cascade, not a finding.** `Property 'requestId' does not exist on 'PartialRequest'`, after a schema union failed upstream. |
| 9 | `PubSub.ts(109,40)` | TS2636 | arrays | **True positive, named hazard.** `BackingSubscription<out A>` has `pollUpTo(n: number): Array<A>`. A holder of `BackingSubscription<Animal>` that is really `<Dog>` can push a `Cat` into the returned array. Fix: return `ReadonlyArray<A>`. |
| 10 | `Array.ts(1893,9)` | TS2322 | arrays | **False positive.** `const out: Array<A\|B> = Array.from(self)`. The array is freshly allocated and unaliased before `splice` inserts the `B`. Rule that accepts it: a fresh-allocation exemption for an unaliased initializer. Fix: `Array.from<A\|B>(self)`. Five sites in this file. |
| 11 | `Struct.ts(177,3)` | TS2352 | arrays | **Mixed.** `Object.keys(self) as Array<keyof S & string>`. The array is fresh, so the assertion is safe, but the function hands a **mutable** array to callers who may push a non-key. Fix: return `ReadonlyArray`. |
| 12 | `Graph.ts(4488,9)` | TS2322 | arrays | **False positive.** `never[][]` into `{readonly right: number; readonly edge: number}[][]`, the `Array.from({length: n}, () => [])` idiom. Fix: annotate the element type. |
| 13 | `Formatter.ts(124,7)` | TS2322 | arrays | True by rule, `(string \| symbol)[]` into `PropertyKey[]`. Harmless if the array is fresh. |
| 14 | `Option.ts(2360,27)` | TS100071 | asnever | **True positive.** `iterator.next(current.value as never)` in the generator driver. The callee is told it can never be called. There is no safe rewrite; Effect's `gen` needs an explicit escape hatch. Eight sites total, in `Option`, `Predicate`, `Result`, `Schedule` (2), `EventLog`, `RpcSerialization`, `Worker`. |
| 15 | `ManagedRuntime.ts(299,9)` | TS2322 | spread | **True positive.** `mergeRunOptions<O>(options?: O): O` returns `{...options, onFiberStart}`, which is `Omit<O, "onFiberStart"> & {…}`, not `O`. Fix: widen the return type. |
| 16 | `Record.ts(497,5)` | TS2375 | spread | **True positive.** `{...self, [key]: f(self[key])}` with a computed key widens to an index signature and is not `Record<K, A \| B>`. |
| 17 | `AtomRef.ts(280,23)` | TS2345 | spread | Same shape as 15, spread result returned as the bare type parameter. |

---

## 6. The later design costs Effect more

Each experiment switch alone, on top of the Phase 1 design:

| switch | diagnostics | change |
|---|---|---|
| (none) | 1,264 | — |
| **`synvar`** | **2,628** | **+1,364** |
| `arrid` | 1,346 | +82 |
| `noarrayvar` | 1,222 | −42 |
| `varhard` | 1,264 | 0 |
| `arridcap` | 1,264 | 0 |
| `SOUND_OFF=structfallback` | 1,264 | 0 |
| `SOUND_OFF=recheckfailures` | 1,264 | 0 |

`synvar` is the whole difference, and it moves the cost into Effect's core:

| file | diagnostics `synvar` adds |
|---|---|
| `internal/effect.ts` | 92 |
| `Channel.ts` | 78 |
| `Stream.ts` | 48 |
| `unstable/persistence/Persistence.ts` | 47 |
| `unstable/ai/McpServer.ts` | 47 |

The added codes are 640 `TS2379` and 267 `TS2375`, both `exactOptionalPropertyTypes`
shapes. **1,063 of the 1,366 added blocks (78 percent) name `Unify` or
`Symbol.iterator`:**

```
Channel.ts(142,3): TS2636: Type 'Channel<sub-OutElem, …>' is not assignable to
  'Channel<super-OutElem, …>' as implied by variance annotation.
  Types of property '[Unify.unifySymbol]' are incompatible.
```

```
internal/effect.ts(575,38): TS2379: Argument of type 'Reference<X>' is not
  assignable to parameter of type 'Key<never, X>' with 'exactOptionalPropertyTypes'.
  The types returned by '[Symbol.iterator]().next(...)' are incompatible.
```

`Effect` declares three phantom members for its type-level unification helper:

```ts
[Unify.typeSymbol]?: unknown
[Unify.unifySymbol]?: EffectUnify<this>
[Unify.ignoreSymbol]?: {}
```

`EffectUnify<this>` mentions the self type on both sides of a conditional, so it
is invariant. Syntactic variance reads it and marks `Effect`, `Channel` and
`Stream` invariant in every parameter, which breaks 42 declared annotations and
forces every previously fast-pathed comparison to go structural, where eOPT then
fails on the optional property. **No value ever carries `Unify.unifySymbol` at
runtime.** The members exist only to steer inference.

**This is a false positive of the design, at scale, against the single most
important library in the ecosystem.** A rule that excluded a declared-optional
property whose type is purely a type-level helper — or, more simply, one never
written anywhere in the program — would remove all 1,063.

The eOPT scoping work does help, but only a little here: the final design's
2,698 is 13 below step 0's 2,711. Effect sets eOPT itself, so scoping the
**forcing** cannot relieve it.

---

## 7. What a maintainer would change

Ordered by cost to Effect.

1. **The `Schema` builder API. No local fix exists.** `BottomWithoutNew`
   declares `out T` and takes `T` in four method parameters. The choices are to
   mark `T` invariant (`in out T`), which ends `Top` as a universal supertype
   and breaks the public API, or to split the interface into a covariant
   read-only view and an invariant builder. Either is a major version.
   Converting the methods to property syntax does **not** help: property
   parameters are already contravariant under `strictFunctionTypes`, so the
   annotations would break in stock TypeScript too. **1,205 diagnostics, and
   the reason Effect cannot adopt sound mode on its own tree today.**
2. **`pollUpTo` and `Struct.keys` should return `ReadonlyArray`.** Two
   one-line changes, correct under any design, and they remove a real hazard.
3. **Seven `Array.from` / `Array.from({length})` sites need an element type
   annotation.** `Array.ts` ×5, `Graph.ts` ×2. One word each.
4. **Five spread-into-generic returns need an honest return type.**
   `ManagedRuntime.ts`, `Record.ts`, `AtomRef.ts` ×2, `Rpc.ts`.
5. **Eight `as never` sites need an escape hatch.** These sit in the generator
   driver and the schedule combinators. There is no rewrite; sound mode must
   offer a documented, greppable opt-out or Effect cannot compile.
6. **The `Unify` phantoms are the design's problem, not Effect's.** Asking
   Effect to remove them would remove type-level unification from the whole
   library.

For a **user** of Effect, the list is empty. Compiling against the shipped
declarations costs 2 diagnostics on `packages/platform/browser`, and both are
about the DOM library's `IDBValidKey`, not about Effect.

---

## 8. Confidence and unknowns

**High confidence.**

- The counts. Every configuration ran with a fresh buildinfo; the Phase 1
  binary repeated identically; `reach/tsgo-r5` with no switches reproduced the
  Phase 1 set byte-for-byte, keyed on `(file, line, column, code)`.
- No blow-up and no crash. 77 runs, 0 stderr or stdout matching
  `fatal error|panic:|^runtime:`, 0 capacity diagnostics, wall time within
  0.2 s of the sound-off baseline in every configuration.
- The gate attribution. Each row is one switch changed against a fixed base.
- The root cause. Read from the declaration in `Schema.ts:156` and confirmed by
  668 message chains naming the four methods.

**Medium confidence.**

- The true-positive and false-positive verdicts in §5. Seventeen sites were
  read against their source. The remaining 1,247 were classified by message
  shape and by gate, not read one by one.
- The claim that 78 percent of `synvar`'s cost is the `Unify` phantom. That is
  a substring match on the message chains, not a per-site read.

**Unknowns.**

- **`packages/platform/node`, `packages/sql/*`, `packages/ai/*` were not
  measured.** They need the full pnpm workspace. The `platform/browser`
  measurement is the only consumer data point, and it is a small package.
- **The 3-diagnostic sound-off baseline was not traced to a specific upstream
  commit.** It is drift between 7.0.2 and the 7.1.0-dev base, shown by the fact
  that all gates off reproduces it, but the causing change was not identified.
- **`packages/effect/benchmark` and `runtimeperf` were excluded** from the test
  configuration, and `typeperf` was not run at all.
- **The test-tree baseline of 14 is my install**, not Effect's. Three
  `TS2307` come from `@effect/platform-node`, which I did not install. The
  sound-mode delta is measured against my own 17, so the delta is sound, but
  the absolute test figure is not Effect's CI figure.
- **Effect v4 is a release candidate.** Its `Schema` rewrite is new. Effect v3,
  whose `Schema` lives in a separate package and uses a different interface
  shape, was not measured and may behave differently.
