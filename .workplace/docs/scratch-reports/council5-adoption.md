# Council v5 — adoption, re-measured on the final design

Read-only in the repository. Everything ran under
`scratchpad/c5a/`, against the syntactic-variance build
(`scratchpad/varspike/tsgo-syn`). No Git writes, no sub-agents.

**Headline.** The plan's flagged open item (§J.3: hono's 75-80 [13,112] and
zod's total-to-green were measured against the pre-synvar build) is now
closed with measurement. Under the final R1+R2+synvar+R4 design, with every
remaining Phase 1' item either measured or modelled, the five projects land
at **zod 21, hono 50, fastify 1, redux 1, zx 3** — 76 diagnostics across
38,229 lines, down from 267. hono's real figure is **50, not 75-80**; the
bracket's upper end is 120, not 112. Three of the plan's own claims are
refuted by direct measurement, all three about the same finding:

1. **hono's `#req` is not the channel.** §A.3/§J.2/§J.8/§M q10 say synvar's
   +8 on hono is caused by a mutable `#req` field on `HonoRequest` making the
   type parameter a real channel. `HonoRequest` has no `#req` field; `Context`
   does. Making `Context.#req` `readonly` with a constructor-only assignment
   leaves hono at **120 diagnostics, byte-identical**, all 12 variance
   diagnostics included. A mutable property is not an invariance source under
   `synvar` at all — only under `synvarprop`, which is Increment 2.
2. **The named local fix does not work.** §A.3/§J.8 offer "`out` annotations
   on the phantom parameters" as the local fix. An `out` annotation on a
   parameter that occurs in a method parameter position is **rejected**
   (`TS2636`), by construction, in plain TypeScript and under synvar alike.
   Only the cast or the API reshaping works, and §D.2 converts the cast into
   a permanent `unsafeCast` in Phase 2.
3. **Increment 2's declaration-conformance cost on zod is 0, not +257.** Two
   independent measurements: `synvarprop` (the mutable-property-as-invariant-
   position rule) costs **+0 on zod, +7 on hono, +0 on the other three**; and
   a source scan finds **zero** narrowing redeclarations of a mutable property
   across any heritage edge in any of the five projects. zod's four phantom
   fields are already `readonly`.

A fourth finding is new scope rather than a refutation: **§D.11's per-file
sound level is worth a lot to hono and nothing to zod.** zod's residue is
42 of 46 diagnostics in one 5,301-line file (`src/types.ts`); hono's spreads
over 40 of 188 source files. The plan calls §D.11 "the single largest
missing adoption lever" without saying that it does not reach the project
kind §J.8 rates hardest.

---

## 0. Commands, and the hono = 86 check

Every run gets its own `--tsBuildInfoFile` (`scratchpad/c5a/run.sh`);
`GOMEMLIMIT=16GiB`, `timeout 300`. Final design =
`SOUND_OFF=structfallback,recheckfailures
SOUND_EXP=synvar,arrid,synvarcondskip --sound` (the task brief's single
`SOUND_EXP` string mixes the two switches; `structfallback`/`recheckfailures`
are R1/R2 and belong in `SOUND_OFF`, per `perf-variance.md` §2).

**Required check first:**

```
hono-asshipped               rc=2    wall=0.46   diag=86    cap=0
```

hono as shipped = **86**, matching ledger 05 and §A.3 exactly. Baseline
(`--sound` off) is 0 on all five, so **total under `--sound` is
total-to-green** with no separate arithmetic.

Step 0 reproduces `perf-variance.md` §3 exactly:

| project | base wall | final wall | base diag | final diag | new TS2589/2859 |
|---|---|---|---|---|---|
| zod `tsconfig.lib.json` | 0.18 s | 0.16 s | 0 | **117** | 0 |
| hono `tsconfig.build.json` | 0.51 s | 0.41 s | 0 | **120** | 0 |
| fastify demo | 0.36 s | 0.33 s | 0 | **4** | 0 |
| redux app `tsconfig.sound.json` | 0.34 s | 0.34 s | 0 | **13** | 0 |
| zx | 0.19 s | 0.17 s | 0 | **13** | 0 |

**A correction worth stating before the tables: the strict-family forcing
contributes 0.** With every sound gate and `eopt` off but `--sound` on, all
five pristine projects report **0** diagnostics. §J.3 attributes zx's
"not green at 0 — 13" to "5 `TSpawnCtx`-optionality strict-family
diagnostics"; those are `exactOptionalPropertyTypes` diagnostics, and eOPT
is outside the strict family (`compileroptions.go:297` forces the strict
family; `checker.go:948` forces eOPT separately). Nothing in the measured
count comes from the strict family. The prototype also does not force
`noUncheckedIndexedAccess`, `checkJs` or `isolatedModules`, so §D.8's
forcing table is partly unexercised by every number in this document.

Per-gate attribution under the final design, fresh buildinfo per row, set
difference against the gate-off run (`c5a/attrib.sh`, `attrib2.sh`). Note
that the array class needs **both** `SOUND_OFF=arrays,notuples` and `arrid`
removed from `SOUND_EXP` — they are separate code paths, and turning off
only the `arrays` gate changes nothing:

| project | total | eopt | arrays + R4 | synvar + methods | union write | as never | catch any | spread |
|---|---|---|---|---|---|---|---|---|
| zod | 117 | 86 | 8 | 0 | 0 | 1 | 0 | 1 |
| hono | 120 | 50 | 49 | **12** | 3 | 4 | 0 | 2 |
| fastify | 4 | 4 | 0 | 0 | 0 | 0 | 0 | 0 |
| redux | 13 | 6 | 6 | 0 | 0 | 0 | 1 | 0 |
| zx | 13 | 5 | 8 | 0 | 0 | 0 | 0 | 0 |

Two changes against council v4's R1-R4 table: **zod's array class falls from
32 to 8** once synvar replaces R3 (zod's own generics are computed
syntactically, so most array comparisons never reach an invariant position),
and **hono's variance class rises from 4 to 12** (the method gate's 4 plus
synvar's 8). Classes overlap through cascades, so rows do not sum.

---

## 1. Per-project step tables

Method. (b) and (c) and (d) are **measured** re-runs against private copies
(`c5a/work/`, own sources copied, `node_modules` symlinked; each copy
reproduces its project's step-0 count exactly before any edit). (a) and (e)
are **post-process** drops, each diagnostic traced to its target
declaration by hand and cross-checked against the gate that owns it
(`c5a/label.sh`, `c5a/at3/`).

Step order follows the brief, except that (c) the codemod runs before (a)
the eOPT scoping, because (c) is measurable and (a) is not: applying the
codemod first means the scoping step only has to classify what the codemod
could not fix. The cumulative total is the same either way.

### Totals

| project | 0 final design | (b) skipLibCheck dropped | (c) `x?: T \| undefined` codemod | (d) `Array.isArray` Tier A | (a) eOPT file scoping | (e) sixth relation | + item 7 freshness | **total-to-green** |
|---|---|---|---|---|---|---|---|---|
| zod | 117 | 117 | **46** | 46 | 46 | **21** | 21 | **21** |
| hono | 120 | 120 | **97** | **80** | **70** | **50** | 50 | **50** |
| fastify demo | 4 | 4 | 4 | 4 | **1** | 1 | 1 | **1** |
| redux app | 13 | 13 | 13 | 13 | **7** | **2** | **1** | **1** |
| zx | 13 | 13 | **10** | **9** | **8** | **4** | **3** | **3** |
| **all** | **267** | 267 | 170 | 152 | 132 | 78 | 76 | **76** |

Bold = measured by a re-run. Unbolded changes are post-process drops or no
change. The final column is 2.0 diagnostics per 1000 lines total-to-green,
of which 1.4 per 1000 are sound-gate diagnostics (53 of 76; the other 23 are
`exactOptionalPropertyTypes` against the project's own declarations).
**§J.2's projection of "about 0.4 per 1000, of which roughly 0.3 true
positives" is not met — the measured figure is 3.5x that**, and the gap is
almost entirely zod and hono.

### Per-gate split of the residue

| project | residue | eopt (own source) | arrays + R4 | synvar + methods | union write | as never | spread | catch any | no single gate |
|---|---|---|---|---|---|---|---|---|---|
| zod | 21 | 5 | 6 | 0 | 0 | 1 | 1 | 0 | 8 |
| hono | 50 | 16 | 8 | 12 | 3 | 4 | 0 | 0 | 7 |
| fastify | 1 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| redux | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 1 | 0 |
| zx | 3 | 1 | 2 | 0 | 0 | 0 | 0 | 0 | 0 |

zod's 8 and hono's 7 "no single gate" rows are diagnostics that two
different gates each produce independently, so no single-gate-off run
removes them.

### What each step actually did

**(b) `skipLibCheck` forcing dropped (§D.8, retracted).** Already in effect:
all five projects set `skipLibCheck: true` themselves and the build leaves it
alone. Measured counterfactual, forcing it false under the final design:

| project | final | with `--skipLibCheck false` | inside `node_modules` | wall |
|---|---|---|---|---|
| redux app | 13 | **23** | 14 | 0.34 s → 0.67 s |
| fastify demo | 4 | **8** | 1 | 0.33 s → 0.95 s |
| zx | 13 | 13 | 1 | 0.17 s → 0.17 s |
| hono | 120 | 120 | 0 | 0.41 s → 0.59 s |
| zod | 117 | 117 | 0 | 0.16 s → 0.28 s |

Council v4's finding reproduces at the same magnitude under the final
design, and the retraction turns out to buy a second thing the plan does not
claim: forcing the option would have **failed the secondary 2x performance
gate on fastify** (2.9x wall), the one project §J.8 calls the cheapest of
all five.

**(c) The `x?: T | undefined` codemod** (council v4's `c4a/cm-eopt.sh`,
applied to each private copy's own sources, no `.d.ts` touched). zod
**117 → 46**, reproducing §F.6's own figure exactly. hono 120 → 97
(−25 removed, +2 added). zx 13 → 10. fastify and redux unchanged (1 codemod
site each). No syntax errors introduced (0 `TS1xxx` on all five). **The
codemod is not free on a large library**: hono gains 2 diagnostics from it
(`context.ts:681`, `jsx/dom/css.ts:77`), both signature comparisons that a
widened optional changes. Not a blocker; worth one line in §F.6, which
currently presents the codemod as purely subtractive.

**(d) `Array.isArray` Tier A retyping** (§C.3/§D.5, item 7's lib half),
emulated as a `.d.ts` overlay in the private copy: `interface
ArrayConstructor { isArray<T>(arg: readonly T[] | unknown): arg is readonly
T[] }` inside `declare global`, which is where the real Tier A file would
sit relative to the trust boundary. hono **97 → 80**: 24 removed, **7
added**. zx 10 → 9. zod, fastify, redux unchanged.

The 7 additions are the finding. Narrowing to `readonly unknown[]` makes the
positive branch unwritable, so four of them (`hono-base.ts:353`,
`jsx/base.ts:339` as `TS4104`, `jsx-dev-runtime.ts:22`, `jsx/streaming.ts:97`)
are **ordinary TypeScript errors that survive with every sound gate off** —
no `SOUND_OFF` removes them and no trust-boundary fix reaches them. §C.3
calls this retyping "purely a *precision* fix, not a soundness one"; it is
also a code-change cost of 4 sites on a 26k-line framework, unnamed in the
plan.

It is also partly redundant. Every one of the 24 removed diagnostics is a
failed `Array.isArray` narrowing, and item 11 (narrowing always uses the
ordinary relation) removes that whole class by making narrowing behave
exactly as it does with `--sound` off, where hono is 0. **Item 11 alone
gets the same 24 without the 4 new readonly errors.** Ship order matters
here in a way §K.1 does not state: item 7's lib half is only worth
shipping for the cases item 11 does not already cover, and on hono that is
none of them.

**(a) `exactOptionalPropertyTypes` file scoping** (§F.6). Each remaining
eOPT diagnostic's target traced to its declaring file:

| project | eOPT residue after (c)+(d) | target in a `.d.ts`/lib (dropped) | target in own source (survives) | relief |
|---|---|---|---|---|
| hono | 19 coded (+7 cascades) | 10 | 9 (+7) | **53%** of coded |
| redux app | 6 owned | 6 | 0 | **100%** |
| fastify demo | 4 owned | 3 | 1 | **75%** |
| zx | 2 owned | 1 | 1 | **50%** |
| zod | 5 coded | 0 | 5 | **0%** |

The asymmetry §F.6 names is confirmed, and it is **sharper after the codemod
than before**: hono's relief rises from 27% (10 of 37) pre-codemod to 53%
(10 of 19) post-codemod, because the codemod already fixed the own-source
half. The two halves of §F.6 compose better than §F.6 itself claims.

hono's 10 dropped targets are all `lib.dom`: `CloseEventInit`,
`RequestInit` ×4, `globalThis.ResponseInit` ×4, `JsonWebKey`. hono's 9
survivors are its own: `KVAssetOptions`, `InitApp`, two `ErrorBoundary`
inline types, two `formActionableElement` inline types, and three
`jsx`-internal property writes. All nine `TS2412` property-assignment sites
were traced to hono's own declarations by reading the assignment target, not
the type name in the message — a type-name proxy misclassifies four of them,
so §F.6's implementation must key on the target **property symbol**, not the
rendered target type.

**(e) The sixth relation, value-flow-only gating** (item 9, §B.2).
Diagnostics dropped when the relation at that site is one §B.2's own table
marks "always ordinary":

| class | site kind | zod | hono | fastify | redux | zx |
|---|---|---|---|---|---|---|
| `TS2344` generic constraint check | classification (`2670`/`3078`/`9432`) | 19 | 0 | 0 | 0 | 0 |
| `TS2352` `as` comparability | not in the value-flow census | 2 | 16 | 0 | 0 | 0 |
| `TS2394` overload signature conformance | declaration conformance | 2 | 0 | 0 | 0 | 0 |
| `TS2684` method `this` against a lib method | `.d.ts` target | 0 | 2 | 0 | 0 | 0 |
| `.d.ts`-declared value-flow target | trust boundary | 0 | 2 | 0 | 5 | 4 |
| narrowing consequence | classification (item 11) | 0 | 0 | 0 | 0 | 0 |
| **dropped** | | **23** | **20** | **0** | **5** | **4** |

zod's 19 `TS2344` are the single biggest block in its residue, and they
are all one shape: `ZodString`/`ZodUnknown`/`Options[number]` failing
`extends ZodType<...>`. §B.2 already routes generic constraint checks to the
ordinary relation, so item 9 removes all of them — **but nothing in §J.3 or
§J.5 says zod's post-codemod 46 is 41% constraint checks that a
classification-site fix removes for free.** That is the difference between
zod at 46 and zod at 21.

hono's 16 `TS2352` are the most debatable drop in this report. §B.2's
table enumerates value-flow sites and classification sites and puts a type
assertion's comparability check in neither; `checkAssertionWorker` uses
`comparableRelation`, which item 9 leaves alone, so the array-identity gate
stops firing there. The diagnostics do not disappear from the migration —
§D.2 re-raises all 16 in Phase 2 as cast restrictions, with a different
message. **§B.2 should name the comparability relation explicitly rather
than leave an implementer to infer it from two lists that do not mention
it.**

**Item 7's freshness half** (§B.3's alias-count rule) is not emulatable with
this build and is credited by inspection: redux's
`notificationsSlice.ts:112` (a `.map()` result, §B.3's own accept example
verbatim) and zx's `core.ts:743` (`const refs = []` … `refs.push` …
`return refs`, the evolving-array-returned-once shape §K.1 item 7 names by
line number). 2 diagnostics, both exactly the shapes the rule was written
for.

---

## 2. hono and zod: the top ten, and the `#req` question

### hono — the 50 that remain, ranked by family

| # | site | code | what the maintainer writes | semver |
|---|---|---|---|---|
| 1 | `adapter/aws-lambda/handler.ts` 631/634/637/640 | `TS2322` ×4 | Replace `getProcessor(): EventProcessor<LambdaEvent>` with a monomorphic `BoundProcessor` bound at the dispatch point; `createRequest`/`createResult` lose their `event` parameter. **Verified: 120 → 116, 4 removed, 0 added** | **major** — `getProcessor`'s exported return type and both method arities change |
| 2 | `hono-base.ts` 234/255, `helper/ssg/ssg.ts` 225, `middleware/jsx-renderer/index.ts` 162, `adapter/cloudflare-pages/handler.ts` 69, `middleware/cache/index.ts` 118, `hono-base.ts` 160 | `TS2322`/`TS2345` ×7 | The `Context`/`Hono`/`HonoRequest` family. `return this` and `return subApp` where the declared return is a differently-instantiated `Hono`; `Context<any, any, {}>` handed to a `Context<E, P, I>` parameter. A cast at each site works today; `out` annotations do not (see below); the structural fix is the same monomorphic-bundle reshaping as #1, applied to `Context`'s own method surface | **major** if reshaped, none if cast |
| 3 | `jsx/dom/css.ts` 77 | `TS2322` | `CreateCssJsxDomObjectsType`'s declared return is a `readonly [...]` tuple and the implementation returns a mutable one. Add `as const`, or drop `readonly` from the alias | minor |
| 4 | `validator/validator.ts` 162 ×2, 168, `jsx/base.ts` 458 | `TS100071` ×4 | `as never` → `unsafeCast` plus `@sound-unsafe`. A relabel, not a fix (§D.3's own framing) | none |
| 5 | `adapter/aws-lambda/handler.ts` 499/620, `jsx/dom/render.ts` 349 | `TS100070` ×3 | Union-write gate. Restructure the response builders so `multiValueHeaders`/`headers`/`p` are written through one concrete member type, not a union | minor |
| 6 | `router/reg-exp-router/router.ts` 159/162, `prepared-router.ts` 35/56 | `TS2322`/`TS2345` ×4 | `[T, any][]` into `[T, ParamIndexMap][] \| [T, Params][]`. Genuine R4 true positives: the `any` element is a real hole. Fix is a discriminated `HandlerData<T>` instead of a union of tuple arrays | **major** — `HandlerData<T>` is exported |
| 7 | `utils/html.ts` 82, `context.ts` 367, `hono-base.ts` 452, `middleware/combine/index.ts` 103, `hono-base.ts` 146, `jsx/context.ts` 93 | `TS2345`/`TS2322` ×6 | Element/tuple identity against hono's own signatures: `string[]` into `StringBuffer = (string \| Promise<string>)[]`, `Result<[H, RouterRoute]>` into `Result<[unknown, RouterRoute]>`. One-line widening at each declaration | minor |
| 8 | `KVAssetOptions`, `InitApp`, `ErrorBoundary` ×2, `formActionableElement` ×2, `jsx` writes ×3 | eOPT ×9 | `x?: T` → `x?: T \| undefined` on hono's own declarations the codemod's conservative pattern skipped (unions, function types, multi-line) | minor |
| 9 | `router/reg-exp-router/router.ts` 139 ×3, `smart-router/router.ts` 48, `context.ts` 681, `helper/factory/index.ts` 338, `utils/body.ts` 243 | `TS2322` ×7 | eOPT cascades against hono's own types: `undefined` assigned to a `Record<...>` field. Add `\| undefined` to the field, or initialise it | minor |
| 10 | `jsx/base.ts` 339, `jsx-dev-runtime.ts` 22, `jsx/streaming.ts` 97, `hono-base.ts` 353, `aws-lambda/handler.ts` 310/317, `prepared-router.ts` 95 | `TS4104`/`TS2345`/`TS2322` ×7 | The `readonly unknown[]` cost of item 7's retyping (4 sites: spread the narrowed array, `[...x]`) plus two `E["headers"]` indexed-access arguments and one binding-pattern parameter mismatch | minor |

Five of ten families are one-line or near-one-line. Two are semver-major.
Rows 1 and 6 are the only ones that change an exported shape, and both are
real design fixes rather than workarounds.

### The `#req` question, answered

**Is the `#req` mutable field write-reachable?** Yes, and it is not on
`HonoRequest`. `Context.#req: HonoRequest<P, I['out']> | undefined`
(`context.ts:301`) is lazily assigned inside the `req` getter
(`context.ts:367`, `this.#req ??= new HonoRequest(...)`), so it is written
after construction and `readonly` as written would be rejected by
TypeScript. `HonoRequest` itself has `#validatedData`, `#matchResult`,
`raw`, `routeIndex`, `path` and `bodyCache`, and `I` occurs in it exactly
once, at `request.ts:356`: `valid<T extends keyof I & keyof
ValidationTargets>(target: T): InputToDataByTarget<I, T>`.

**Would `readonly #req` or a constructor-only assignment satisfy synvar?**
No, and it makes no difference either way. Patched copy
(`c5a/work2/hono`, `c5a/patch_req.py`): `readonly #req`, eager construction
in the `Context` constructor, getter reduced to `return this.#req`.
Measured: **120 diagnostics, identical set, all 12 variance diagnostics
present.** The cost of the change would have been an eager `HonoRequest`
allocation per request in a framework that creates one `Context` per
request, for zero diagnostics removed.

**Why.** Four single-file witnesses (`c5a/witness/`, `c5a/wit.sh`):

| witness | shape | plain TS | synvar | synvar + `synvarprop` |
|---|---|---|---|---|
| `w1` | mutable **private** field carrying `I` | clean | clean | `TS2345` |
| `w2` | `readonly` private field, constructor-only | clean | clean | clean |
| `w3` | `keyof I` in a method type-parameter constraint | clean | clean | clean |
| `w4` | mutable **public** field carrying `I` | clean | clean | `TS2345` |
| `w5` | `Context`'s real shape (`#v` + getter returning `R5<I['out']>`) | clean | clean | `TS2345` |
| `w6` | `I` in a method parameter **and** a method return, no field | clean | **`TS2345`** | `TS2345` |
| `w7` | `w6` plus the plan's proposed `out I` fix | **`TS2636`** | **`TS2636`** | `TS2636` |

`w6` is the mechanism: synvar's own rule table flips polarity at a method
parameter, so a type parameter occurring in both a method parameter and a
covariant position is invariant, with no field involved. `synvar.go:334`
states the same thing in the code: "`if readonly || !soundExp("synvarprop")`"
— a mutable property stays a covariant position until Increment 2. §A.3's
mechanism sentence describes `synvarprop` behaviour and attributes it to
the Phase 1' configuration it measured.

`w7` is the more serious one: the plan's named local fix is rejected by the
`in`/`out` validation check, which is exactly the check §K.1 item 6 lists as
still working. An `out` annotation cannot lie about a method parameter. The
fix set for row 2 above is therefore: a cast (which §D.2 turns into a
permanent `unsafeCast` in Phase 2), or the semver-major reshaping. §A.3,
§J.2, §J.8 and §M q10 all need the mechanism sentence and the fix sentence
replaced.

**Confirmed, with one correction: the +8 is real and 7 of 8 are the
Context/Hono/HonoRequest family.** Pristine hono, variance class = 12:
the 4 `EventProcessor` method-contravariance diagnostics plus 8 synvar adds.
Seven of the eight are `Context`, `Hono` or `HonoRequest`
(`cloudflare-pages/handler.ts:69`, `ssg.ts:225`, `hono-base.ts:160/234/255`,
`cache/index.ts:118`, `jsx-renderer/index.ts:162`). The eighth,
`jsx/dom/css.ts:77`, is not in that family — it is a `readonly` tuple
returned from a function assigned to a `CreateCssJsxDomObjectsType`. §A.3's
count is right; its membership claim is off by one.

### zod — the 21 that remain

| # | site | code | what the maintainer writes | semver |
|---|---|---|---|---|
| 1 | `types.ts` 2876/2889/2902 | `TS2322` ×3 | `catchall: ZodNever.create()` into a `Catchall extends ZodTypeAny` field. Widen `ZodObjectDef`'s `catchall` or parameterise the three `ZodObject` factory paths | minor |
| 2 | `types.ts` 3517/3538/3595/3612 | `TS2344`/`TS2322` ×4 | `ZodString` failing `KeySchema = ZodType<string \| number \| symbol, any, any>`. `ZodString`'s `Output` is `string`, and under invariance `string ≠ string \| number \| symbol`. Fix: narrow `KeySchema` to a union of the three concrete key schemas | **major** — `KeySchema` is exported |
| 3 | `types.ts` 3988-4043 | `TS2344` ×8 | `ZodUnknown`/`ZodTuple<[], ZodUnknown>` failing `ZodTypeAny`/`ZodType<any, any, any>` in `ZodFunction`'s defaults. Same shape as #2, in the args/returns defaults | **major** |
| 4 | `types.ts` 5095/5108 | `TS2322` ×2 | `ZodAny` returned where `ZodType<T, ZodTypeDef, T>` is declared, in `custom<T>()`. This is the `as any` idiom §D.1 flags as possibly permanent; realistically `unsafeCast` | none |
| 5 | `types.ts` 3942/3951/3964/3969, 4395 | `TS2379` ×5 | `{ errorMap: ZodErrorMap \| undefined }` into `Partial<ParseParams>`. zod's own declaration; the codemod's conservative pattern skipped it (`ZodErrorMap` is a function type) | minor |
| 6 | `types.ts` 3114/3115/3116, 3223 | `TS2344`/`TS2322` ×4 | `Options[number]` failing `ZodType<any, any, any>` in `ZodDiscriminatedUnion`. Constrain `Options` to `ZodDiscriminatedUnionOption<Discriminator>[]` at the declaration instead of re-asserting it at each use | **major** |
| 7 | `types.ts` 2782/2783, 433 | `TS2344`/`TS2345` ×3 | `this` and `ZodNullable<this>` failing `ZodTypeAny`. Polymorphic `this` in a builder chain; `§D.1`'s named floor | none |
| 8 | `types.ts` 2787/2794, `helpers/partialUtil.ts` 41 | `TS2344` ×3 | Mapped-type results (`{ [k in keyof T]: ZodOptional<T[k]> }`) failing `ZodRawShape`. Fix is a `Extract<..., ZodTypeAny>` at the mapped type, not at the use site | minor |
| 9 | `types.ts` 3071/4329, `helpers/parseUtil.ts` 131, `types.ts` 2529/3582 | `TS2322`/`TS2345` ×5 | `any[]` into `Primitive[]`/`(string \| number)[]`, and `ObjectPair[]` into an inline pair type. R4 element-identity true positives; one-line widening | minor |
| 10 | `ZodError.ts` 219, `types.ts` 4166, 3478/3808, 5301 | `TS2394`/`TS2352`/`TS100071` ×5 | Two overload-vs-implementation mismatches, two `as` conversions between parse-result array types, one `as never` | minor |

**Rows 2, 3 and 6 are the same finding three times, and it is the one thing
§J.3/§J.5 do not say about zod: 19 of zod's 46 post-codemod diagnostics are
generic constraint checks (`TS2344`) against `ZodTypeAny` and friends.**
§B.2 sends constraint checks to the ordinary relation, so item 9 removes all
19 without a single source edit. What is left after that is 21, of which 5
are the codemod's leftovers, 5 are `any`-element arrays (real), 5 are
`ZodAny`/`this` polymorphic-builder sites that §D.1 already names as a
possibly permanent `unsafeCast` floor, and 6 are ordinary widening.

---

## 3. Increment 2 entry work, measured

§K.2 and §J.4 carry council v2's **+257/+264** as zod's declaration-
conformance cost, flagged as a projection against a build that could not
finish. Both halves are now measured, and both are 0.

**Half one — the variance rule.** `synvarprop` is §B.1's final mutable-
property rule (`synvar.go:330-334`: a mutable property or mutable index
signature becomes an invariant position; `readonly` stays covariant), which
is exactly the Kotlin readonly-override rule expressed in the variance
table. Measured against the final design, pristine checkouts, fresh
buildinfo:

| project | final design | + `synvarprop` | delta |
|---|---|---|---|
| zod | 117 | **117** | **+0** |
| hono | 120 | **127** | **+7** |
| fastify demo | 4 | 4 | +0 |
| redux app | 13 | 13 | +0 |
| zx | 13 | 13 | +0 |

**zod pays nothing** because `ZodType`'s four phantom fields are already
declared `readonly _type!`, `readonly _output!`, `readonly _input!`,
`readonly _def!` (`types.ts:173-176`). hono's +7 are all the same
`Context`/`WSContext` family as the synvar 8, one level deeper:
`websocket.ts:34`, `context.ts:735/746/795`,
`helper/websocket/index.ts:122/123`, `validator/validator.ts:158`. Share
fixable by adding `readonly`: **0 of 7** — they are method-parameter
occurrences, not property occurrences, which is why `synvarprop` reaches
them only through composition. Witness `w2` shows the `readonly` fix works
where the occurrence really is a property.

**Half two — declaration conformance at heritage clauses.** No switch
exists (the build has no property-invariance relation rule; the seven
shipped gates do not include one), so this is a source scan
(`c5a/declconf.py`: brace-depth member extraction, comments stripped, only
members at depth 0 of a declaration body, every hit printed):

| project | declarations with a heritage clause | property names shared across a heritage edge | of those, a narrowing | derived side mutable | fixable by `readonly` |
|---|---|---|---|---|---|
| zod | 93 | **0** | 0 | 0 | n/a |
| hono | 119 | 11 | **0** | 0 | n/a |
| zx | 6 | 0 | 0 | 0 | n/a |
| redux app | 6 | 0 | 0 | 0 | n/a |
| fastify demo | 2 | 0 | 0 | 0 | n/a |

hono's 11 shared names are all `name: string` on the six `Router`
implementations, identical type text on both sides, so not narrowings. zod
shares no property name across any heritage edge at all: subclasses
parameterise `Def` rather than redeclaring `_def`. **The Kotlin
readonly-override rule costs zero on all five projects.**

**A contradiction in §B.4 that this measurement exposes.** §B.4's first
sentence says "`extends`/`implements` narrowing a mutable property is a
shape claim, not a live write, and is exempt"; its third sentence says "a
subtype may narrow a mutable property only by redeclaring it `readonly`
(Kotlin's `val`-override rule)". §B.1's table row resolves it the first way
("ordinary structural relation at declaration-conformance sites"), which
means the rule §J.4 and §K.2 bill +257 for does not apply at all. Either
way the measured cost is 0; the plan should pick one sentence.

**What this does not measure.** Increment 2's *value-flow* half — a mutable
property being invariant at a write site, §B.1's headline `{value: string |
number}` hole — has no implementation in this build and is not covered by
either number above. §B.3's fresh-literal exemption is likewise unexercised,
so the "fresh-literal exemption" half of the brief's question is answered
only in the negative sense that nothing in these five projects needs it at a
heritage clause. The +257 that §K.2 carries should be replaced by "+0
measured for the declaration-conformance rule, value-flow half still
unmeasured," not by "+0".

---

## 4. Adoption verdict per project kind

Bar: Phase 1' within a week, full plan within a quarter, with the codemods,
per-code docs and per-file level §5 of council v4 listed.

| kind | Phase 1' in a week | full plan in a quarter | verdict | exact gap |
|---|---|---|---|---|
| **Node service** (fastify demo) | Yes. 4 → 1, and the 1 is the real `assigned_user_id`/`null` bug. Under an hour | Yes. 10 `as`, 0 `any`, 0 `!`, 0 `!:` | **MET** | None. The `skipLibCheck` retraction closed council v4's only gap, and closed a 2.9x wall-time regression with it |
| **React application** (redux app) | Yes. 13 → 1 with items 3, 7, 9, 11; the 1 is `catch (e: any)` | Yes | **MET** | None. Council v4's blocker (13 unfixable `node_modules` diagnostics) is gone. §J.3's description of the remaining 12 as "strict-family/eOPT against `.d.ts` fields" is wrong in detail — 6 are eOPT, 5 are `@reduxjs/toolkit`-target value flow that item 9 removes, 1 is the `.map()` freshness case — but right in outcome |
| **CLI / tooling** (zx) | Yes. 13 → 3 in well under a week; all 3 genuine | Yes. 51 `as`, 68 `any`, 10 `!`, 9 `!:` ≈ 2-3 weeks | **MET** | None for Phase 1'. `!:` has no codemod (9 sites in one class, §J.4's own note) and is the only part with no mechanical path |
| **Library, generics-heavy** (hono) | **No.** 120 → 50. Five of ten families are one-line; two are semver-major; the `Context`/`Hono` family has no working local fix. Realistically 3-6 weeks | **No** | **MET WITH THE PER-FILE LEVEL (§D.11).** The 50 sit in **40 of 188 source files**. A `// @sound` include list covering the other 148 is green on day one, which turns an all-or-nothing 3-6 week block into an incremental one. Without §D.11 the gap is: (a) the 7-diagnostic `Context`/`Hono`/`HonoRequest` family whose only Phase 1' fix is a cast that Phase 2 turns into a permanent `unsafeCast`; (b) 2 semver-major exported-shape changes (`getProcessor`, `HandlerData<T>`); (c) §D.11 itself is Phase 2 and design-only, so the lever is not available in the phase that needs it |
| **Library, type-level** (zod) | **Borderline yes.** 117 → 46 by one codemod, → 21 once item 9 lands; 19 of the 25 dropped are constraint checks needing no source edit. A week is plausible for 21 | **No** | **NOT MET, and §D.11 does not help.** 42 of zod's 46 are in `src/types.ts`, one 5,301-line file: per-file scoping would exempt the library. The residual gap is 5 `ZodAny`/`this` polymorphic-builder sites that §D.1 already names as a possibly permanent `unsafeCast` floor, plus 3 semver-major exported-constraint changes (`KeySchema`, `ZodFunction`'s defaults, `ZodDiscriminatedUnion`'s `Options`) |

**The per-file level is worth naming asymmetrically.** §D.11 calls itself
"the single largest missing adoption lever" and §M q9 leaves its import rule
open. Measured: it converts hono from NOT MET to MET, and does nothing for
zod, because a per-*file* granularity is the wrong unit for a library whose
type surface is one file. If §D.11 ships, zod needs a different lever —
a per-declaration `@sound-unsafe` at the ~10 sites §D.1 already identifies —
and §D.11 should say which kind of library it serves.

---

## 5. The twelve council-v4 changes against v3.3

| # | change | landed | note |
|---|---|---|---|
| 1 | `checked` marker into Phase 1', right after item 8; `sound` resolution condition; emit from `--sound --declaration`; fix `--build` | **weaker** | All three mechanics are in §K.1 **item 10**, not "immediately after item 8" — i.e. after item 9, the three-to-four-week item. The soundness-regression argument (item 8 drops a cross-package true positive the marker restores) is not restated in the item, so the ordering reads as arbitrary rather than forced |
| 2 | scope eOPT by file; scope `skipLibCheck: false` to `checked`-tier | **stronger** | §F.6 ships per-file scoping. §D.8 **retracts** the `skipLibCheck` forcing outright rather than scoping it — a better answer than the one asked for, and confirmed here (redux 13 → 23 and fastify 0.33 s → 0.95 s if forced) |
| 3 | `Array.isArray` retyping + freshness halves into Phase 1' ahead of R4 | **yes** | §K.1 item 7 precedes item 8 and is stated as "a hard prerequisite." Measured here: item 7's lib half is worth 24 on hono and costs 4 plain-TypeScript errors, and item 11 covers the same 24 without the cost — a sequencing note §K.1 still lacks |
| 4 | new §D item, per-file/per-directory sound level | **yes, design only** | §D.11 exists, Phase 2, "not yet a committed mechanism", import rule open at §M q9. Section 4 above shows it is the difference between MET and NOT MET for hono |
| 5 | restate the hono and zx rows; publish total-to-green | **yes** | §J.3 is now a total-to-green table and zx reads "not green at 0 — 13". The numbers were pre-synvar and §J.3 flags that; this report replaces them |
| 6 | `--soundArrays` a Phase 1' deliverable, not a contingency | **weaker** | §K.1 item 8 ships it "default on" and §M withdraws the sub-flag question. Council v4's point was the *off* position as an adoption lever ("zod with R4 off is 19 at baseline speed"); v3.3 keeps the flag and drops the lever. Measured here, the lever is worth less than council v4 thought: zod's array class under synvar is 8, not 32 |
| 7 | retract `perf-design.md`'s hono row | **yes** | §A.3's measurement note retracts 58, states 86, and makes fresh buildinfo a standing requirement. Re-verified: 86 |
| 8 | harness and the option-superset check both use a fresh `--tsBuildInfoFile` | **yes** | §K.1 items 2 and 12. Superset property re-checked here under the final design: no eOPT-alone location missing from the `--sound` run on zod, hono or zx. zx's eOPT-alone count is **5** under the final design (item 2 asks for this re-confirmation; council v3 measured 9, the ledger 8) |
| 9 | trust report per-package, not per-file | **yes** | §A.2 states it with the 200-600-rows-of-noise argument |
| 10 | one documentation page per sound diagnostic code | **no** | §B.7 lands the *message* half (a dedicated invariance diagnostic naming the two element types instead of a nested `concat`/`slice` mismatch), which is the underlying complaint. There is no per-code documentation deliverable in §K. Still reproducible as measured: `helper/html/index.ts:15` reports "Conversion of type 'string[]' to type 'StringBufferWithCallbacks' may be a mistake because neither type sufficiently overlaps" and never says array, element, identity or sound |
| 11 | a library's sound-mode fixes are semver-major, in §J.8 | **yes** | §J.8 says it for the `EventProcessor` fix. Re-verified under the final design: 120 → 116, 4 removed, 0 added, `getProcessor`'s exported return type and two method arities change. This report adds three more major changes on zod and one more on hono |
| 12 | re-measure Increment 2's declaration-conformance cost on zod | **tracked, not done** | §K.2 says "has not been done in this draft" and keeps +257/+264 as projections. Done here: +0 by the `synvarprop` run, 0 narrowing redeclarations by source scan |

Ten of twelve landed; two landed weaker (1, 6); one did not (10); one was
deliberately left as entry work (12) and is now measured.

---

## 6. Changes this round asks for

1. **§A.3, §J.2, §J.8, §M q10 — replace the `#req` mechanism sentence.**
   The field is `Context.#req`, not `HonoRequest`'s; it is mutable and
   write-reachable; and making it `readonly` changes nothing, measured.
   The mechanism is method-parameter contravariance on the family's own
   method surface (witness `w6`), which is synvar's core rule, not a
   property rule. A mutable property is not an invariance source until
   `synvarprop`, i.e. Increment 2 (`synvar.go:334`).
2. **§A.3, §J.8 — drop `out` annotations from the named fix.** `out` on a
   parameter occurring in a method parameter position is rejected with
   `TS2636` (witness `w7`). The fix set is a cast — which §D.2 converts
   into a permanent `unsafeCast` in Phase 2, so say that — or the
   semver-major reshaping.
3. **§J.3 — replace the bracket with the measured pipeline.** hono 120 →
   97 → 80 → 70 → **50**, zod 117 → **46** → **21**, fastify 4 → **1**,
   redux 13 → **1**, zx 13 → **3**. Total-to-green 76 across 38,229 lines.
   Retire "75-80, bracket [13, 112]".
4. **§J.2, §J.5 — say that 19 of zod's 46 are generic constraint checks.**
   §B.2 already sends them to the ordinary relation, so item 9 removes
   them with no source edit. It is the single largest line item in zod's
   own adoption and appears nowhere in §J.
5. **§K.2, §J.4 — replace +257/+264.** Declaration-conformance cost
   measured at 0 on all five projects, two ways. State that the value-flow
   half of property invariance is still unmeasured, so the row does not
   read as "Increment 2 is free."
6. **§B.4 — pick one of its two contradictory sentences** about whether
   heritage-clause narrowing of a mutable property is exempt or requires a
   `readonly` redeclaration. §B.1's table already picks the first.
7. **§B.2 — name the comparability relation.** A type assertion is in
   neither of §B.2's two lists, and 16 of hono's 49 array diagnostics are
   `as`-comparability failures. Whether item 9 leaves them alone (this
   report's reading) or gates them changes hono's Phase 1' number by 16.
8. **§K.1 item 7 — note that item 11 subsumes its lib half on hono, and
   that the retyping costs 4 plain-TypeScript errors.** Measured: the
   overlay removes 24 and adds 7, of which 4 survive with every sound gate
   off.
9. **§F.6 — key the scoping on the target property symbol, not the
   rendered target type**, and say the codemod adds 2 diagnostics on hono.
   A type-name proxy misclassifies 4 of hono's 9 `TS2412` sites.
10. **§D.11 — state which library kind it serves.** hono: 40 of 188 files,
    NOT MET becomes MET. zod: 42 of 46 diagnostics in one 5,301-line file,
    no help at all.
11. **§J.3, §J.1 — the strict-family forcing contributes 0 on all five.**
    zx's 5 are eOPT diagnostics, and eOPT is forced separately from the
    strict family. Also worth a line: the prototype does not force
    `noUncheckedIndexedAccess`, `checkJs` or `isolatedModules`, so no
    number in this document exercises those three rows of §D.8.
12. **§J.2 — the 0.4-per-1000 projection is not met.** Measured 2.0 per
    1000 total-to-green, 1.4 per 1000 sound-gate, after every Phase 1' item.

---

## 7. Confidence and unknowns

**High confidence.**

- Step 0 on all five, and hono as shipped = 86. Reproduces `perf-variance.md`
  §3 and ledger 05 exactly, fresh buildinfo per run.
- The codemod effect (zod 117 → 46, hono 120 → 97, zx 13 → 10) and the
  overlay effect (hono 97 → 80, zx 10 → 9). Each applied to a private copy
  that first reproduced its step-0 count exactly, and re-measured.
- The `readonly #req` result (120, identical set) and the seven witnesses.
  Both directions checked: the patch was verified present in the source, and
  the unpatched copy reproduces 120 independently.
- `synvarprop` costing +0 on zod and +7 on hono, and the identity of hono's 7.
- The `EventProcessor` fix under the final design (120 → 116, 0 added).
- The `skipLibCheck` counterfactual, including the wall-time cost.
- Gate attribution and the array-class correction (the `arrays` gate and
  `arrid` are separate paths; turning off only the gate changes nothing).
- hono's eOPT target split (10 `.d.ts` / 27 own source pre-codemod, 10 / 9
  post-codemod), each of the 37 traced to a declaration by reading the source.

**Medium confidence.**

- **Step (e)'s `TS2352` drop on hono (16 diagnostics).** This is a reading of
  §B.2's own two lists, neither of which mentions the comparability relation.
  If item 9 gates `as` after all, hono is 66, not 50. It is the largest
  single uncertainty in this report and it is a plan-text question, not a
  measurement question.
- **The declaration-conformance scan.** A brace-depth scanner, not a TS
  parser. It handles comments, nested bodies and `#private` names, and every
  hit is printed, but it does not resolve type aliases, intersections, or
  extension through a mapped type, so a narrowing expressed as
  `interface B extends Omit<A, 'p'> { p: Narrower }` would be missed. The
  `synvarprop` run is the independent check and agrees.
- **Item 7's freshness half (2 diagnostics) and item 11's narrowing half.**
  Credited by inspection against §B.3's and §K.1's own named shapes, not
  measured; neither is implementable with this build.
- **The per-file-level verdict for hono.** 40 of 188 files is measured; that
  a maintainer would accept a 148-file partial adoption is judgement.

**Unknowns, in the order they should be closed.**

1. **Does item 9 gate a type assertion's comparability check?** 16
   diagnostics on hono and 2 on zod turn on it, and §B.2 does not say.
2. **Increment 2's value-flow half.** Nothing in this build implements a
   mutable property being invariant at a write site, so the number §K.2
   actually needs — not the declaration-conformance one, which is 0 — is
   still unmeasured. §B.3's alias-count freshness rule is the same gap: it
   is the exemption that decides whether that number is small or large, and
   it has never been run against real code.
3. **Whether the `Context`/`Hono` family is fixable without a major
   release.** Row 2 of the hono table is 7 diagnostics whose only Phase 1'
   fix is a cast. The reshaping that removes them properly has not been
   written the way the `EventProcessor` fix was, so "the same
   discriminated-union reshaping" (§J.8) is still an assertion.
4. **zod's three exported-constraint changes** (`KeySchema`,
   `ZodFunction`'s defaults, `ZodDiscriminatedUnion`'s `Options`). Named
   from the message text and the source, not written and re-measured the
   way the hono fix was.
5. **The `.d.ts` side of §F.6.** Scoping was modelled as a post-process
   drop. The faithful check is a patched lib delivered through
   `libReplacement` (the build supports the option), which would also catch
   any cascade the hand classification misses.
