# Syntactic declaration-site variance under `--sound`: rule, soundness, cost

Design spike with measurement. The repository was not modified. Everything built and run
under `scratchpad/varspike/`.

**Headline.** Syntactic declaration-site variance (`synvar`) closes every witness R3 gives
up, including the council v4 blocker (`store.ts`), the plan's own study-01 `Box<T>` example
and two new fluent-builder crash witnesses, and it is **cheaper than R3**: zod goes from
1.46 s / 764 MB under R1-R4 to **0.17 s / 40 MB** with byte-identical diagnostics, which is
baseline (0.18 s / 52 MB) and the first configuration measured anywhere in this work that
meets the plan's §A.3 Invariant 2 *secondary* gate (wall/RSS within 2x) on zod. The cost is
**+8 diagnostics on hono and 0 on zod, fastify-demo, redux-app and zx**.

Two measurement corrections come out of this spike and are stated up front because they
invalidate numbers in `perf-design.md` §6 and resolve its unknown #1:

1. **hono's numbers in `perf-design.md` are stale-cache replays.** `hono/tsconfig.base.json`
   sets `"composite": true`, so every run writes and then reuses
   `hono/tsconfig.build.tsbuildinfo` and replays the *first* run's diagnostics regardless of
   `SOUND_OFF`/`SOUND_EXP`. With a private `--tsBuildInfoFile` per run, hono reproduces
   ledger 05 §3.2's **86** diagnostics exactly (see §4.2), and the two variance gates
   produce 28 of them, not 0. `perf-design.md` §6's sub-flag ledger ("the method gate
   produces zero diagnostics on hono … switching R3 on loses nothing measurable") rests on
   the replayed number and needs redoing.
2. **The plan's own must-accept `acc-producer`** (`Producer<T>{get():T;all():T[]}`, a
   producer-only generic) is **already falsely rejected under R1-R4** — the probe measures
   `T` invariant because a mutable `T[]` sits in a return type. It is not a synvar
   regression; it is an R4 consequence nobody had measured.

---

## 1. The rule, as implemented

`SOUND_EXP=synvar`, behind `c.sound`. Source: `scratchpad/varspike/tsc/internal/checker/synvar.go`
(new, ~430 lines), hook at `relater.go:getVariancesWorker`, one new `Checker` field group.

> **Rule (synvar).** Under `--sound`, for a generic interface, class or type alias **all** of
> whose declarations are in sound-compiled (non-`.d.ts`) files, each type parameter's
> variance is computed once per declaration from the syntax of its own members, with no
> marker-type probing and no relation walk. Polarity starts covariant at the member list and
> propagates:
>
> | syntax | polarity of the type inside |
> |---|---|
> | method parameter (method-syntax member, call/construct signature, function or constructor type) | flipped |
> | method return type, getter return type | unchanged |
> | `readonly` property | unchanged |
> | mutable property, mutable index signature | unchanged (with `synvarprop`: invariant — plan §B.1's final rule, Increment 2 semantics) |
> | setter parameter | flipped |
> | mutable array element, mutable tuple element | invariant |
> | `readonly T[]`, `readonly [A, B]` | unchanged |
> | union, intersection, parenthesized, optional, rest, named tuple member | unchanged |
> | `T[K]` (indexed access) | object type unchanged, index type invariant |
> | `keyof T` | flipped |
> | conditional type | branches unchanged; check and extends clauses are classification positions, **not occurrences** (plan §F.4) |
> | mapped type | template unchanged if `readonly`, else invariant; constraint invariant, except the homomorphic `keyof X` shape, which is not an occurrence |
> | type predicate, mapped-type name type | invariant |
> | `this` type | an occurrence, at the current polarity, of every type parameter |
> | another generic's type argument | composed with that generic's own variance, recursively |
> | heritage clause type arguments (`extends`, `implements`) | composed with the base's variance at covariant polarity |
> | constructor parameters | skipped, except parameter properties, which are properties |
> | `static` members, a member's own type-parameter constraints and defaults | not occurrences |
> | a member with no type annotation | an occurrence, at that member's polarity, of every type parameter the checker's own `isTypeParameterPossiblyReferenced` says the inferred type could mention (invariant for an unannotated property, covariant for an unannotated method return) |
>
> Occurring both covariantly and contravariantly is invariant; occurring nowhere is
> `Independent`, exactly as TypeScript's unrelated-marker test reports it. A declared
> `in`/`out` annotation wins over the syntactic result, and the existing relation-based
> annotation check (`checker.go:2688`) still rejects an annotation the members contradict.
> Mutually recursive declarations are resolved as the **least fixed point**: a cycle edge
> starts at "not witnessed" and the computation is iterated until stable (at most 8 rounds;
> non-convergence falls back to invariant, never observed).
> Types declared in `.d.ts` keep TypeScript's probe-based variance, including a lib interface
> that sound-compiled code augments.

Cost model: one AST walk per declaration per fixed-point round, plus one symbol resolution
per type reference. No `isTypeAssignableTo`, no marker types, no relation cache traffic.

### 1.1 Two implementation findings that a reviewer should not skip

**The probe's cycle trick is wrong for a syntactic rule, and I measured it being wrong.**
`getVariancesWorker` handles circular measurement by restarting from the numerically
smallest symbol in the circular region and otherwise answering covariant. That is safe for
the probe, because the structural walk underneath still visits every member. Copied into a
syntactic rule it silently answers Covariant for a parameter that is really Invariant, and
the answer depends on which file was checked first — a direct violation of plan §A.3
Invariant 1. The permutation test (`varspike/perm.sh`, plan program 67's shape: a mutually
recursive `Chain<T>`/`Wrapped<T>` pair in one file, two files using one side each, compiled
in both orders) reproduced it: order A reported both diagnostics, order B reported one and
measured `Chain` covariant. The least-fixed-point iteration fixes it; both orders now report
both diagnostics, and zod's `ZodOptional`/`ZodNullable`/`ZodCatch`/`ZodUnion` move from
Covariant to Invariant, which is the correct answer for them.

**`VarianceFlagsBivariant | VarianceFlagsIndependent` is not a valid encoding** for "not
witnessed": the combined mask matches none of `relateVariances`' cases and falls into its
invariant arm, which silently made every parameter invariant and broke the plan's
`acc-callback` must-accept. The correct bottom/absent value is `VarianceFlagsIndependent`
alone. Anyone implementing this should keep the encoding to the four values
`relateVariances` actually tests.

---

## 2. Soundness

`varspike/w.sh`, single files, `--strict --sound --target es2018`. "plain TS" is the same
binary with `--sound` off. R1-R4 = `SOUND_OFF=structfallback,recheckfailures
SOUND_EXP=varord,arrid`. synvar = same, `SOUND_EXP=synvar,arrid,synvarcondskip`.

| witness | shape | plain TS | R1-R4 (R3) | synvar |
|---|---|---|---|---|
| `perf/w/g3` (ledger 03 G3) | `Both<T>{produce():T;consume(x:T)}` | clean | clean | **TS2322** |
| `perf/w/g4` (G4) | `BoxOut<out T>{set(v:T)}` | clean | TS2636 | TS2636 |
| `perf/w/g5a` (G5) | self-recursive `Recur<T>` | clean | clean | **TS2322** |
| `perf/w/g5b` (G5) | mutual `NodeA`/`NodeB` | clean | clean | **TS2322** |
| `perf/w/g5c` | function-typed property | TS2322 | TS2322 | TS2322 |
| `perf/w/direct` | method contravariance, no generics | clean | TS2322 | TS2322 |
| `council4/store.ts` | **the v4 blocker**: `class DogStore extends Store<Dog> {}` widened to `Store<Animal>` | clean | clean | **TS2345** |
| `council4/g3sub` | subclass with an overriding member | clean | TS2345 | TS2345 |
| `council4/g3sub2` | subclass with a matching override | clean | TS2345 | TS2345 |
| `council4/g3sub3` | **subclass with no override** (R3's real boundary) | clean | clean | **TS2345** |
| `council4/g3promise` | G3 one hop through `await` | clean | clean | **TS2322** |
| `acc/a18` | study 01 §3 `Box<T>{get():T;set(v:T)}` | clean | clean | **TS2322** |
| `acc/a16` | **new**: fluent setter `set(v:T): this`, runtime crash verified | clean | clean | **TS2345** |
| `acc/a17` | **new**: fluent method returning a wrapper capturing `T` | TS2339 | TS2339 | **TS2322 TS2344** |
| `acc/a5` | emitter with `on(cb)` and `emit(e:T)` | clean | clean | **TS2322** |
| `acc/a13` | `Registry<V>` with `get`/`set` | clean | clean | **TS2322** |
| `acc/a1` | producer, `readonly T[]` return | clean | clean | clean |
| `acc/a2` | readonly-heavy `Snapshot<T>` | clean | clean | clean |
| `acc/a3` | Promise-like `MyThenable<T>{then<U>(cb)}` | clean | clean | clean |
| `acc/a4` | event emitter, listener callbacks only | clean | clean | clean |
| `acc/a6`, `acc/a7` | fluent builder returning `this`, same and widened instantiation | clean | clean | clean |
| `acc/a8` | lib `Promise`/`ReadonlyArray`/`ReadonlyMap` widening | clean | clean | clean |
| `acc/a9` | class with an unannotated method return | clean | clean | clean |
| `acc/a10`, `acc/a11` | generic object alias, generic conditional alias | clean | clean | clean |
| `acc/a12` | zod-shaped fluent schema, `Optional<this>` chain | clean | clean | clean |
| `acc/a15` | sound-file `declare global` augmentation of `Array<T>` | clean | clean | clean |
| `acc/a19` | recursive readonly `List<T>`/`Tree<T>` | clean | clean | clean |
| `acc/a20` | recursive `MList<T>` with mutable properties | clean | clean | clean (`+synvarprop`: TS2322) |
| `acc/a23` | correct `in`/`out` annotations accepted, contradicted ones TS2636 | — | TS2636 ×2 | TS2636 ×2 |
| `perf/w/acc-producer` | `Producer<T>{get():T;all():T[]}` | clean | **TS2322** | TS2322 |
| `perf/w/acc-callback` | `refine(check:(arg:T)=>boolean)` | clean | clean | clean |
| `perf/w/acc-same` | identical instantiation, fluent class | clean | clean | clean |
| `acc/a21` (§L 37) | `.d.ts` array parameter, sound-compiled argument | clean | **TS2345** | **TS2345** |
| `acc/a22` (§L 44) | `Map<string,Dog>` → `Map<string,Animal>` | clean | clean | clean |
| `acc/t3` (§L 43, G22) | mutable tuple target, wider elements | clean | clean | clean |

- **Closed by synvar, open under R3:** g3, g5a, g5b, store.ts, g3sub3, g3promise, a18, a16,
  a17, a5, a13. `a16` is verified at runtime: `node --experimental-strip-types a16-fluent-set.ts`
  → `TypeError: dc.get(...).bark is not a function`.
- **Kept:** g4 (the `in`/`out` check is a separate code path and still works, including on
  correct annotations), g5c, direct.
- **False positives:** none introduced. The two rejections that are not synvar's doing are
  `acc-producer` (R4, pre-existing) and `a21`/§L 37 (the `c.soundGateApplies(c.currentNode)`
  impurity of §A.3 Invariant 1, which item 8 fixes; synvar neither causes nor fixes it).
- **Still open:** §L 44 (`Map`, needs the §B.6 lib overlay — `Map` is `.d.ts`, so synvar
  cannot reach it by design) and §L 43 / G22 (tuple-to-tuple, needs §F.2's dispatch fix,
  which is *not* what I implemented in §5).
- All seven `tsc/testdata/tests/cases/compiler/sound*.ts` cases produce **byte-identical**
  diagnostics under synvar and under R1-R4 (split per `@filename`, run as one program each).
- **Determinism:** the permutation test passes in both orders; three multi-threaded runs of
  each project produce identical output.

---

## 3. Performance

Median of 3, default thread count, `GOMEMLIMIT=24GiB`, `timeout 300`, `/usr/bin/time -v`,
**a private `--tsBuildInfoFile` per run** (see the hono correction above). Raw output in
`varspike/res5` and `varspike/res6`; runner `varspike/sweep.sh`, `varspike/sweep3.sh`.

| project | base | R1-R4 | synvar + R1,R2,R4 (+condskip) |
|---|---|---|---|
| zod `tsconfig.lib.json` | 0.18 s / 52 MB / 0 diag | 1.46 s / 764 MB / 117 | **0.17 s / 40 MB / 117** |
| hono `tsconfig.build.json` | 0.51 s / 192 MB / 0 | 0.47 s / 196 MB / 112 | **0.41 s / 136 MB / 120** |
| fastify demo | 0.36 s / 136 MB / 0 | 0.34 s / 120 MB / 4 | **0.33 s / 116 MB / 4** |
| redux app `tsconfig.sound.json` | 0.36 s / 96 MB / 0 | 0.34 s / 100 MB / 13 | **0.34 s / 92 MB / 13** |
| zx | 0.19 s / 56 MB / 0 | 0.18 s / 48 MB / 13 | **0.18 s / 48 MB / 13** |

**New TS2589/TS2859 versus baseline: 0 on all five projects, in every configuration
measured.** Against §A.3 Invariant 2: the primary gate passes, and the secondary gate
(within 2x wall and RSS) **passes on all five projects including zod** — R1-R4 fails it on
zod at 8.1x wall and 14.7x RSS in this build.

zod counters, single-threaded (`varspike/stats.sh`, `SOUND_STATS`):

| counter | base | R1-R4 | synvar |
|---|---|---|---|
| wall | 0.16 s | 1.42 s | 0.16 s |
| peak RSS | 64 MB | 576 MB | 60 MB |
| `isRelatedToEx` entries | 47 755 | 265 700 | **39 590** |
| `structuredTypeRelatedToWorker` | 13 422 | 88 246 | 9 485 |
| `signaturesRelatedTo` | 7 207 | 98 871 | 2 999 |
| invariant type-argument positions | 14 | 11 904 | 364 |
| … second (contravariant) leg run | 12 | 10 477 | 231 |
| symbols measured by probing | 86 | 83 | **23** |
| … with an Invariant position | 7 | 26 | 10 |
| symbols measured syntactically | 0 | 0 | **88** (39 with an Invariant position) |
| time inside variance measurement | 36 ms | 987 ms | **4 ms** |

The mechanism is exactly the one `perf-design.md` §2.3 identified, removed rather than
worked around: the single `ZodType` probe that was 81 % of all relation work never runs.
What replaces it is 88 AST walks costing 4 ms in total, and the resulting invariance is
*cheaper* than R3's covariance at the use sites too (39 590 relation steps against the
non-sound baseline's 47 755), because zod instantiates its own generics with `any`
internally, `any` satisfies invariance in both directions in one cached comparison, and
genuine mismatches fail early — `perf-design.md` §3's "failure prunes" law, with nothing
left to mix.

**R1 and R2 are still required.** synvar with `SOUND_OFF` empty (elaboration fallback and
cached-failure reuse both off) takes **69 s** on zod against 0.15 s with them on. synvar
replaces R3 only.

`varord` (R3) on top of synvar changes nothing on any project, because no sound-declared
generic is probed any more and `.d.ts` generics are already method-bivariant by the trust
boundary. R3 becomes dead code, not a complement.

---

## 4. Diagnostic classification

### 4.1 zod: 117 diagnostics, identical set to R1-R4, 0 attributable to synvar

`diff` over the sorted diagnostic lists is **empty** on all five projects: synvar's answers
differ from R1-R4's for 88 symbols and change no reported diagnostic anywhere. The 39
diagnostics that the two variance gates add over the other five gates (78 → 117) split:

| family | count | classification |
|---|---|---|
| TS2344 "does not satisfy the constraint" (`this`, `ZodUnknown`, `Options[number]`, `ZodString`, `ZodTuple<[],ZodUnknown>`, mapped-type shapes) | 21 | **artifact**: generic-constraint checks are classification sites (plan §B.2's own list, `checker.go:2670`/`3078`/`9432`). Item 8's sixth relation removes them. Present identically under R1-R4. |
| TS2375/TS2379 with the `exactOptionalPropertyTypes` wording (`ZodNever`, `ZodString`, `ZodAny`, `ZodEffects`) | 9 | **artifact**, same comparisons as the row above, reported through the eOPT message because `--sound` forces that option |
| TS2322/TS2345/TS2352 on `any`-element arrays (`any[]` → `Primitive[]`, `ObjectPair[]`, `(AsyncParseReturnType…)[]`) | 7 | **true positive** with adoption cost, R4's documented `any`-element family (§B.2.2) |
| TS2394 overload signature vs implementation | 2 | **artifact**: a declaration-conformance site (§B.4/§F.8) that should use the ordinary relation |

**zod's own generics under the rule:** 88 declarations get syntactic variance, **39
invariant in at least one parameter** (56 without the §F.4 conditional-type refinement),
against 26 of 83 under the probe. `ZodType`'s three parameters all come out invariant —
`Output` because `catch(def: Output)` is a method parameter while `readonly _output` is a
read, `Input` because of `default(def: util.noUndefined<Input>)`, `Def` through the
`ZodOptionalDef<T>`-style heritage chain. That is **correct for how zod is written**, and it
is free in practice for how zod is *used*: schema chains flow `ZodTypeAny = ZodType<any,
any, any>`, and `.optional()` returns `ZodOptional<this>` where the type argument is
identical on both sides. The probe agreed on `ZodType`'s `Output` and `Input` already; it
called `Def` covariant and `ZodOptional`/`ZodNullable`/`ZodCatch` invariant where synvar
says the opposite, and neither difference reaches a diagnostic.

### 4.2 hono: +8 diagnostics, and a corrected gate ledger

With a private `.tsbuildinfo` per run, hono reproduces ledger 05 §3.2:

| hono configuration | diagnostics |
|---|---|
| base, no `--sound` | 0 |
| A+B, array and method gates both off | 58 |
| A+B, method gate off | 82 |
| A+B, array gate off | 62 |
| **A+B, all seven gates (the shipped mixed rule)** | **86** ← ledger 05 §3.2's number |
| A+B + R4 (`arrid`) | 112 |
| R1-R4 (`varord,arrid`) | 112 |
| synvar + R1,R2,R4 | 125 |
| synvar + R1,R2,R4 + §F.4 conditional refinement | **120** |

So on hono the array gate contributes 24 diagnostics and the method gate 4 — not 0 — and R4
adds a further 26 that `perf-design.md` never saw. The 8 synvar adds over R1-R4 are one
family: hono relating two instantiations of **its own** generic class where one side is
hono's erased default instantiation.

| site | shape | classification |
|---|---|---|
| `src/context.ts(795)` and `src/middleware/jsx-renderer/index.ts(162)`, `src/adapter/cloudflare-pages/handler.ts(69)`, `src/validator/validator.ts(158)` | `Context<any, any, {}>` ↔ `Context<E, P, I>` | **true positive under sound mode's premises, adoption cost**: `Context`'s `#req: HonoRequest<P, I['out']>` is a mutable field and `HonoRequest`'s own `P`/`I` are invariant, so `I` is a real channel. hono erases it with `{}` deliberately; the local fixes are an explicit cast or `out` annotations on the phantom parameters. |
| `src/helper/ssg/ssg.ts(225)`, `src/hono-base.ts(234)`, `src/hono-base.ts(255)` | `Hono<E,S,BasePath>` ↔ `Hono<E, BlankSchema, "/">` | same family, on the router's schema and base-path parameters |
| `src/middleware/cache/index.ts(118)` | `HonoRequest<any, unknown>` ↔ `HonoRequest<"/", {}>` | same family |
| `src/hono-base.ts(160)`, `src/jsx/dom/css.ts(77)` | method assigned to a `MiddlewareHandler`/`FC` slot | same family, one hop away |

I could not build a runtime crash for these in the time available, because hono's `S`, `P`
and `I` are phantom at runtime (they only shape `req.valid()`'s return type), so I classify
them as *true positives under the plan's own premises with an adoption cost*, not as
verified crashes. Five of the original 13 were false positives of an over-conservative
conditional-type reading and the §F.4 refinement in §1's table removes them at no cost to
any witness.

### 4.3 The method gate's four hono true positives survive synvar, byte for byte

Confirmed on request (`varspike/methodgate.sh`, fresh build info per configuration; the four
sites are the ones `council4-adoption.md` §1 names):

| hono configuration | diagnostics |
|---|---|
| A+B, all seven gates | 86 |
| A+B, method gate off | 82 |
| R1-R4 | 112 |
| synvar + R1,R2,R4 + §F.4 refinement | 120 |

The four the method gate owns are `src/adapter/aws-lambda/handler.ts` 631, 634, 637 and 640:
`Type 'ALBProcessor' / 'EventV2Processor' / 'LatticeV2Processor' / 'EventV1Processor' is not
assignable to type 'EventProcessor<LambdaEvent>'`. All four are reported under R1-R4 **and**
under synvar, with identical text (`diff` clean). Turning the method gate off while leaving
synvar on removes all four, which locates them precisely: they come from relation-level
method contravariance, the `direct` witness category, not from the variance summary. synvar
replaces only the summary, so it cannot lose them — and `perf-design.md` §6's "the method
gate produces zero diagnostics on hono" was the stale-cache artifact, not a property of the
gate.

fastify-demo, redux-app and zx: **synvar fires on nothing at all** (`synvarSyms=0` with
non-zero relation counters). Those three applications never relate two instantiations of a
generic they declare themselves; every generic they compare is `.d.ts`-declared, where the
trust boundary keeps TypeScript's probe. That is the reason the rule is quiet on
applications: its scope is exactly "a sound-declared generic compared against itself at
different type arguments".

---

## 5. The tuple gap (council v4 §2): the fix works and must not ship yet

`SOUND_EXP=tuparr`, one guard at the tuple/array dispatch arm in `relater.go`
(`isArrayType(target) && everyType(source, isMutableTupleType)`): under `--sound`, a mutable
tuple source flowing to a **mutable** `Array<T>` target is rejected; a `readonly T[]` target
keeps the covariant answer, and a fresh array/tuple literal keeps the freshness exemption.

Witnesses: `r4-tuple-crash.ts` and `r4-tuple-vs-array.ts` go from accepted (in both MIXED
and R1-R4) to **TS2345**, and `r4-structid`, `r4-alias`, `r4-arrayctor`,
`r4-readonly-nested`, `r4-unionorder` stay clean. Rest arguments (`clsx("a", {b:true})`,
`variadic("a","b")`) and fresh array literals stay accepted; a named, aliased tuple passed
to a `string[]` parameter is rejected. The tuple-to-**tuple** case (§L 43 / G22) is
untouched: that still needs §F.2's `!isTupleType(source)` removal, which I did not
implement.

The cost, median of 3:

| project | synvar | synvar + tuple fix | rejections fired |
|---|---|---|---|
| zod | 117 | 124 | 26 |
| hono | 120 | **491** | not captured |
| fastify-demo | 4 | 15 | 234 |
| redux-app | 13 | 20 | 13 |
| zx | 13 | 15 | 10 |

**Verdict: correct rule, not landable as a blanket relation rule.** The +366 on hono and the
readable additions elsewhere fall into two already-named plumbing gaps:

- **classification sites**: `Type '[string, number]' does not satisfy the constraint
  'unknown[]'`, zod's `Type '[]' does not satisfy the constraint 'unknown[]'` — generic
  constraint checks, which item 8's sixth relation removes.
- **`.d.ts`-declared targets judged by `c.currentNode`**: redux's
  `classnames('notification', {new: …})` against `interface ArgumentArray extends
  Array<Argument>` declared in `classnames/index.d.ts`. The synthesized rest tuple is fresh
  and the target is trusted; the gate applies only because of the §A.3 Invariant 1
  impurity. Same mechanism behind fastify's 7 `TS2769` and the `never` cascades that follow
  them.

Land it with item 8 and B.3's freshness mechanism, as one change, and re-measure. Ship it
before them and it is the most expensive single diagnostic source measured in this
investigation.

---

## 6. Variants (task 4)

All measured at median of 3 on all five projects, with the full witness set.

| variant | switch | witnesses | zod | hono | verdict |
|---|---|---|---|---|---|
| **synvar as specified** | `synvar` | all closed | 117, 0.17 s | 120 | **recommended** |
| (a) parameters of a `this`-mentioning-return method are not occurrences | `synvarfluent` | **loses `a16`, `a17`** (verified runtime crash) | 117 | 125 | **unsound, refuted** |
| (b) (a), allowed only when the class has no mutable `T` storage | `synvarfluent,synvarwrite` | **loses g3, g3sub3, g3promise** | 117 | 120 | **unsound, refuted** |
| (c) write-reachable: a contravariant occurrence forces invariance only with mutable `T` storage | `synvarwrite` | **loses g3, g3sub3, g3promise** (an interface has no storage; the implementor's does) | 117 | 120 | **unsound, refuted** |
| mutable property is an invariant position (plan §B.1's final rule) | `synvarprop` | all closed, plus `a20` | 117 | 128 | **defer to Increment 2**: +0 on zod/fastify/redux/zx, +8 on hono; it is Increment 2's semantics arriving early through the variance summary |
| type aliases keep the probe | `synvarnoalias` | all closed | 117 | — | no benefit; aliases are cheap |
| §F.4 conditional-type refinement | `synvarcondskip` | all closed | 117 | **120 (−5)** | **include it** |

Variants (a), (b) and (c) are all refuted on soundness and none of them buys a single
diagnostic or a millisecond. (c)'s failure is structural, not incidental: `Both<T>` is an
*interface*, so the write lives in an implementation the declaration cannot see. The
task's own acceptance bar ("closes store.ts and G3/G5") rules them out.

---

## 7. Recommendation for the plan

**Replace R3 with synvar.** It is strictly better on every axis measured: it closes the
council v4 blocker and G3/G5 rather than disclaiming them, it is 8.6x faster and 19x smaller
than R3 on zod, it changes no diagnostic on four of five dogfood projects, and it is the
only configuration measured in this work that meets §A.3 Invariant 2's secondary gate on
zod. R1, R2 and R4 all stay; `varord` becomes dead code.

Plan edits this implies:

1. **§B.2.1 (R3) is replaced** by the rule text in §1 above. The justification changes
   shape: variance measurement is still classification, but under sound mode it is *computed
   from the declaration*, not probed with the ordinary relation.
2. **§B.1's method row** loses its "TypeScript's bivariant rule is kept inside
   `getVariancesWorker`" carve-out. A method parameter is a contravariant occurrence
   everywhere, including in the variance summary.
3. **§F.3** becomes: G3, G4 and G5 are all closed, by a declaration-site rule, and the
   `in`/`out` check at `checker.go:2688` keeps working unchanged (verified: correct
   annotations accepted, contradicted ones still TS2636).
4. **§L program 69 must flip from MUST-REMAIN-ACCEPTED to MUST-REJECT**, together with the
   Appendix's G3/G5 rows. Add as new acceptance programs: `store.ts` (the v4 blocker),
   `g3sub3` (subclass with no override), `a16` (fluent setter, runtime-verified), `a18`
   (study 01's `Box<T>`), and the permutation test of §1.1 as the §A.3 Invariant 1 guard for
   variance.
5. **§L program 37's status is worse than recorded**: `acc-producer` joins it as a
   pre-existing R4 false positive. Both are item 8's, not synvar's.
6. **§A.3's structural CI check** should gain a second clause: no syntactic-variance result
   may depend on symbol ordering. The fixed point is what makes that true; the probe's
   restart-from-smallest-symbol trick is not enough (§1.1).
7. **§K.1's cost re-measurement and §6's sub-flag decision must be redone with a private
   `.tsbuildinfo` per run.** hono's shipped-gate number is 86, the array gate contributes
   24, the method gate 4, R4 a further 26. "The method gate produces zero diagnostics on
   hono" is false.
8. **The tuple fix (§5) belongs in the same change as item 8 and B.3**, not in Phase 1'.

Against `sound-plan-v4-council-decision.md` (written while this spike ran): decision item 5
asks for exactly this answer and it is **yes** — the rule closes the container hole, and the
cost is negative rather than acceptable, so the fallback ("keep R3 and name the container
hole as in scope for Increment 2") is not needed. Decision item 4 already states the tuple
rule this spike implemented and already sequences R4 behind freshness; §5's measurement
supports that sequencing with numbers and adds that the sixth relation is the other
prerequisite, not just freshness.

Hybrid worth stating explicitly, if the +8 on hono blocks adoption: synvar with
`synvarcondskip` **and** a project-level opt-out on variance alone would be the wrong knob —
the whole 8 is hono's own framework plumbing, has local fixes in hono's source, and the rule
costs nothing anywhere else. The honest choice is to adopt it and record hono's 8 as the
first real adoption cost the variance rule has produced on a real library.

---

## 8. Confidence and unknowns

High confidence:

- The witness table. Every row was run; `a16`'s crash was confirmed with
  `node --experimental-strip-types`; the seven compiler test cases are byte-identical.
- zod's cost and the counter attribution: three runs within 4 %, counters taken from the
  exact branch that computes the answers, and the diagnostic set is `diff`-identical to
  R1-R4.
- The two implementation findings in §1.1. Both were found by a failing measurement (the
  permutation test, and `acc-callback` regressing), not by reading the code.
- That variants (a), (b) and (c) are unsound: each was built and each loses a named witness.
- The hono stale-cache correction: the 86 figure is reproducible and matches ledger 05
  independently.

Medium confidence:

- **hono's 8 remaining diagnostics are classified by mechanism, not by a crash.** I traced
  `Context`'s `#req` chain and read four of the eight sites; I did not write a runtime
  witness, because the parameters are phantom. If any of the eight is in fact safe, the rule
  that would accept it is "a type parameter that occurs only in phantom positions is
  Independent", which the syntactic scan cannot see through hono's mutable `#req` field.
- The fixed point's round count. It converged in every run measured (`synvarNoConverge=0`
  everywhere, including zod's 88-symbol graph), but the bound of 8 rounds and the
  fall-back-to-invariant path are untested by a real program.
- Whether `synvarprop` is free. It is +0 on four projects and +8 on hono, which is the same
  family as §4.2; Increment 2 should re-measure rather than assume.

Unknowns, in the order they should be closed:

1. **Interaction with item 8 (the sixth relation).** 30 of zod's 39 gate-attributable
   diagnostics and both of the tuple fix's false-positive families are classification sites
   that item 8 removes. Every number here should be re-measured after it lands.
2. **A project that exercises the rule at scale.** Only zod and hono declare generics the
   rule reaches; the three applications fire it zero times. A generic-heavy application
   (tRPC, TanStack Query, an Effect codebase) is the missing data point.
3. **Unannotated members.** The `isTypeParameterPossiblyReferenced` fallback is conservative
   per member but I did not measure how often it fires, nor build a witness where it is the
   only thing standing between the rule and a hole.
4. **`this`-type occurrences** are recorded against *every* type parameter at the current
   polarity. That is sound and cheap, and it is the reason `acc-same`/`a6` still pass, but a
   class with many parameters and a `this`-parameter method will see all of them go
   invariant at once. Unmeasured beyond the witnesses here.
5. **Incremental and watch builds.** Not measured, and §3's whole hono correction is about
   an incremental artefact — the rule's per-declaration cache invalidation under `--watch`
   is unexamined.
6. `Map`/`Set` (§L 44) still needs the lib overlay; synvar cannot reach `.d.ts` by design.
