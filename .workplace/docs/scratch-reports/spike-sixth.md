# spike-sixth: the value-flow relation, built and measured

Scratch build `scratchpad/vf/tsc` (copy of `arridfix/tsc`), binaries
`scratchpad/vf/tsgo-vf` … `tsgo-vf5`. Repository never touched, no Git writes,
no sub-agents. Every run: fresh `--tsBuildInfoFile`, `GOMEMLIMIT=16GiB`,
`timeout -s KILL 300`, exit code and stderr both recorded, crash detected by
the stderr/stdout pattern `fatal error|panic:|^runtime:`, diagnostic diffs
keyed on `(file, line, column, code)`. Harness: `scratchpad/vf/r.sh`,
`med.sh`, `five.sh`, `four.sh`, `pkgs.sh`, `perf.sh`, `dd.sh`, `key.sh`,
`mkcopy.sh`, `r2.sh`.

**Required checks, done before anything else.**

| check | result |
|---|---|
| hono as shipped (`scratchpad/tsgo-sound`, `tsconfig.build.json`) | **86** |
| hono under the current design (`arridfix/tsgo-fix`) | **125** |
| new build with `SOUND_EXP` lacking `vf`, five projects | **byte-identical** to `tsgo-fix` |

The equivalence check was re-run after every subsequent patch
(`eqoff`/`eqoff2`/`eqoff3`/`wD2`/`p0`/`v3-hono`) and held every time. This is
what makes the step columns below comparable: one binary measures both
designs, selected by `SOUND_EXP`.

---

## 1. What was built

`internal/checker/soundvf.go`, 278 lines, plus small edits elsewhere
(`checker.go` +32/−20, `relater.go` +39/−11, `synvar.go` +23/−5, `types.go`
+3, `jsx.go` +1/−1). Seven switches, all off by default so the base design is
still measurable from the same binary:

| switch | what it turns on |
|---|---|
| `vf` | the sixth relation and call-site selection |
| `vfvar` | synvar's variance summary consulted only at value-flow sites (two variance tables per symbol) |
| `vfnoargs` | `vf` minus the argument re-check pass |
| `tuparr` | the tuple-into-mutable-array value-flow rule |
| `propinv` | Increment 2's mutable-property invariance |
| `vfidfast` | the array identity fast path accept-only at classification sites (§7 experiment) |
| `eoptscope` | `exactOptionalPropertyTypes` scoped to the target property's declaring file |
| `SOUND_INCLUDE=<list>` | the per-file sound level (§D.11) |

### The relation itself

`c.soundValueFlowRelation` is a sixth `*Relation` with its own cache
(`checker.go:838`, initialised at `checker.go:1086`). Three sites had to learn
that it is an assignable-kind relation, or it would have differed from
`assignableRelation` for reasons unrelated to any sound gate:
`relater.go:269`, `relater.go:2924`, `relater.go:3731`, all routed through
`c.isAssignableKind(relation)`. Nothing else in `relater.go` compares against
`assignableRelation`; every other relation identity test is
`identityRelation`, `subtypeRelation`, `strictSubtypeRelation` or
`comparableRelation`, and the sound relation is correctly none of those.

Inside the relation, the gates now read `r.soundVFGate()` — a pure function of
`r.relation` — instead of `c.soundGateApplies(c.currentNode)`:

- the R4 array element-identity fast path, `relater.go:4102`;
- the mutable-tuple variance table, via a new `getVariancesEx(t, vfApply)`
  (`relater.go:1361`) that keeps the array/tuple special case relation-aware
  while leaving the cached `getVariancesWorker` path untouched;
- the tuple-into-mutable-array arm, `relater.go:4168`;
- Increment 2's property invariance, `relater.go:4700`.

`getVariances(t)` with `vf` on passes `vfApply=false`, because inference
(`inference.go:234`, `inference.go:702`) and synvar's own lookups are not
relation questions and must not pick up the sound array/tuple table.

### The 17 converted call sites

Every one passes a target declaration or a relation the caller already holds.
Line numbers are in the built tree.

| # | site | file:line | trust tier read from |
|---|---|---|---|
| 1 | binding-pattern / parameter default initializer | `checker.go:6059` | the declaration node |
| 2 | primary variable/property declaration initializer | `checker.go:6088` | the declaration node |
| 3 | secondary declaration initializer | `checker.go:6122` | the declaration node |
| 4 | constructor return | `checker.go:4158` | the containing function |
| 5 | return expression | `checker.go:4195` | the containing function |
| 6 | `for`-`of` write target | `checker.go:4112` | the target's resolved symbol |
| 7 | assignment, dot and bracket alike | `checker.go:13028` | the left-hand side's resolved symbol |
| 8 | destructuring / object-rest assignment target | `checker.go:12936` | the target's resolved symbol |
| 9 | `yield` | `checker.go:11205` | the containing generator |
| 10 | `export =` with a type annotation | `checker.go:5848` | the export assignment |
| 11 | object-literal property assignment with its own annotation | `checker.go:14009` | the property assignment |
| 12 | shorthand property assignment | `checker.go:14026` | the property assignment |
| 13 | decorator return value | `checker.go:6281` | the decorated declaration (`node.Parent`) |
| 14 | computed enum member initializer | `checker.go:24570` | the enum member |
| 15 | JSX intrinsic attributes | `jsx.go:552` | the attributes type's symbol |
| 16 | call and `new` arguments, `super()` included | `checker.go:9133` | the chosen signature's declaration |
| 17 | decorator arguments | same as 16 | same as 16 |

A merged symbol is gated if **any** contributing declaration is
sound-compiled (`vfRelationSym`), never by `ValueDeclaration` alone, per §B.2.

**Sites deliberately left on the ordinary relation**, matching §B.2's own
tables: `satisfies` (`checker.go:10958`), type assertions and the whole
comparability relation (`checkAssertionWorker`), generic constraint checks
(`checker.go:9445`, `3090`, `2682`), `in`/`out` validation (`2704`), type
predicates (`3141`), mapped-type name/constraint checks (`3439`, `3442`),
`in`-operand checks (`13345`, `13348`), `Symbol.hasInstance` (`13323`), the
eight heritage-clause conformance sites (`4381`, `4385`, `4429`, `4577`,
`4586`, `5121`), and the `using`/`await using` disposable checks (`6095`,
`6102`, whose target is always a lib type).

**Sites I could not convert.** Tagged-template substitution positions,
`accessor`-field initializers and `using` declaration *bindings* — §B.2's own
"not independently verified" row. I found no separate
`checkTypeAssignableTo*` call for any of the three; each appears to route
through the initializer or argument buckets above, but I have no witness that
proves it, so the row stays open exactly as §B.2 leaves it.

### The argument site needed a mechanism the plan does not describe

This is the largest deviation. §B.2 says overload resolution selects with the
ordinary relation and then "argument checking against its parameters selects
`soundValueFlowRelation`". In tsgo that is not a relation swap, because
argument diagnostics are only ever produced by `reportCallResolutionErrors`
(`checker.go:9855`), which runs **only when every candidate already failed the
ordinary relation**. Selecting with the ordinary relation therefore makes the
sound relation unreachable at every argument site: a call that passes the
ordinary check never reaches a reporting path at all.

The fix is a second pass, `soundRecheckCall` (`soundvf.go:109`, called at
`checker.go:9133`): once `chooseOverload` has returned a signature, and only
when that signature's own declaration is sound-compiled, re-run
`isSignatureApplicable` against it with `reportErrors=true` under the sound
relation and add whatever it reports. Signature-level granularity is exactly
right here — a signature's parameters live in the same file as the signature —
so no per-parameter threading is needed.

Measured cost: none on the five projects, none on any of the 45 packages'
build configurations, and it is **not** what costs zod-openapi (§7).

---

## 2. Step-by-step measurement, five projects

Private copies in `scratchpad/vf/work` (own sources copied, `node_modules`
symlinked); each copy reproduced its step-0 count exactly before any edit
(117 / 125 / 3 / 19 / 13). Steps in council 5's order, which puts the codemod
before the eOPT scoping because the codemod is measurable on its own.

**Every column is a measured re-run. Nothing below is a post-process
reclassification.**

| project | 0: current design | (b) skipLibCheck | (c) `x?: T \| undefined` codemod | (d) `Array.isArray` Tier A | (a) eOPT file scoping | (e) sixth relation | (f) + tuple-into-array | **total-to-green** |
|---|---|---|---|---|---|---|---|---|
| zod | 117 | 117 | **46** | 46 | 46 | **43** | **44** | **44** |
| hono | 125 | 125 | **102** | **85** | **76** | **56** | **57** | **57** |
| fastify demo | 3 | 3 | **4** | 4 | **1** | **2** | 2 | **2** |
| redux app | 19 | 19 | 19 | 19 | 19 | **14** | 14 | **14** |
| zx | 13 | 13 | **10** | **9** | 9 | **8** | 8 | **8** |
| **all** | **277** | 277 | **181** | **163** | **151** | **123** | **125** | **125** |

Baseline with `--sound` off is 0 on all five, so the last column is
total-to-green with no further arithmetic.

**This replaces §J.3's table, and the totals disagree with it materially.**

| project | §J.3 total-to-green | measured | difference | where it comes from |
|---|---|---|---|---|
| zod | 21 | **44** | **+23** | §J.3 credits item 9 with removing 19-21 `TS2344` constraint checks. They do not move (§3) |
| hono | 50 | **57** | +7 | step 0 is 125 here, not 120: the crash fix (`arridcap`, `noarrayvar`, `varhard`) unmasks diagnostics the crash was hiding |
| fastify demo | 1 | **2** | +1 | the codemod adds one on this project (§J.3 has it adding none) and the sixth relation adds one at an argument site |
| redux app | 1 | **14** | **+13** | eOPT scoping delivers 0% relief here, not 100% (§4) |
| zx | 3 | **8** | +5 | step 0 differs and eOPT scoping delivers 0% relief |
| **all** | **76** | **125** | **+49** | |

Two of the five differences are step-0 differences and are not this spike's
finding. The two that are: **zod's 23** (§3) and **redux's 13** (§4).

### What the sixth relation itself removes, keyed by code

Step 0 → sixth relation, on the pristine projects (`eqoff` → `vf1`):

| project | removed | by code |
|---|---|---|
| hono | −37 | 16 `TS2352`, 6 `TS2322`, 5 `TS2345`, 2 `TS2684`, 2 `TS2339`, 2 `TS18049`, 1 `TS7053`, 1 `TS7006`, 1 `TS2769`, 1 `TS2349` |
| redux app | −5 | 4 `TS2345`, 1 `TS2719` |
| zod | −3 | 2 `TS2352`, 1 `TS2394` |
| zx | −2 | 1 `TS2345`, 1 `TS2322` |
| fastify demo | +1 | 1 `TS2322` |

**hono's 16 `TS2352` and zod's 2 are exactly the numbers §B.2 predicts** for
the decision that a type assertion stays a classification-relation site
through Phase 1' ("16 of hono's 49 array-class diagnostics and 2 of zod's").
That is an independent confirmation of the design text from a build, not a
hand classification.

### Witness suite

`scratchpad/vf/wit` (`w.ts`, `dts.ts`, `lib2.d.ts`), 17 labelled cases.
Step 0 reports 18 diagnostics, the sixth relation 12, plain TypeScript 1.

Accepted only once the sixth relation is on, each a §B.2 requirement:

- a conditional-type `extends` classification (`w.ts:35`);
- a type assertion (`w.ts:41`, `w.ts:52`);
- a generic constraint check (`w.ts:65`, `TS2344`);
- a call argument whose parameter is `.d.ts`-declared (`dts.ts:8`);
- a property write through a `.d.ts`-declared target (`dts.ts:11`).

Still rejected, each a value-flow site: initializer, `any`-element array,
call argument, return, assignment, property write by dot and by bracket,
`yield`, `for`-`of` target, destructuring target, and a property write through
a target the application itself declares (`dts.ts:19`). `Array.isArray`
narrowing and a `readonly Animal[]` target accept in both. **The trust
boundary works in both directions**, which is accept programs 34 and 35.

With `tuparr` added, §B.2.2's three-case criterion passes exactly:
`drain(t)` rejected at `w.ts:46`, `drain(["a","b"])` accepted, `readAll(t)`
accepted. The freshness test available at the relation layer is the
`ObjectFlagsArrayLiteral` flag, which is enough for a literal passed directly
and is **not** §B.3's alias-count rule; see §5 for where that matters.

### The other item-9 acceptance criteria

| criterion | result |
|---|---|
| empty-file baseline (v2 program 33) | **0 errors** |
| file-order permutation test (§A.3, §L), same program in both orders, keyed on `(file, line, column, code)` | **PASS**, identical sets |
| probe `liba.d.ts`/`a1.ts` (dogfood 5.1): a value into a `.d.ts`-declared target | **0 diagnostics** (`dts.ts:8`, `:11`) |
| `drain(t)` rejected, `drain(["a","b"])` accepted, `readAll(t)` accepted | **PASS** |
| decorator-census check (every `checkTypeAssignableTo*` call at a value-writing site reviewed) | done; §1's two tables are the census |
| crashes across every run in this spike | **0** |

**The dogfood 5.1 probe has a real-world equivalent at scale, and it is the
strongest single result here.** `zod-validator`'s spec configuration reports
**60** diagnostics at step 0 and **0** under the sixth relation. Bisected: with
`SOUND_OFF=arrays,notuples` and `arrid` dropped the 60 vanish, so they are all
array/tuple-class; turning off `varhard` or the method gate changes nothing.
Every one of the 60 is an array/tuple-class diagnostic fired against a target
declared in zod's own `.d.ts`, purely because the *test file* being visited is
not a `.d.ts` and the shipped gate reads `c.currentNode`. That is Invariant 1's
defect, and the sixth relation removes all 60 with no source edit.

### The tuple-into-array rule's two real hits

Both are bound, non-fresh tuple sources, and one is unambiguous:

- **`hono src/helper/css/index.ts:155`.** `const escapedBuffer: [string] = ['']`
  then `escapeToBuffer(rawClassName, escapedBuffer)`, whose parameter is a
  mutable `StringBuffer`; `escapeToBuffer` appends, and the caller reads
  `escapedBuffer[0]` afterwards. This is §B.2.2's `drain(t)` hazard in shipped
  code: a fixed-length tuple handed to a function that changes the length,
  with a live second read. True positive, one-line fix (`string[]`).
- **`zod src/types.ts:4215.`** `options: expectedValues` where
  `expectedValues: T` is a type parameter constrained to a tuple, written into
  an issue object's `(string | number)[]` field. True positive by the rule; the
  fix is a constraint change.

---

## 3. zod's 21 `TS2344` do not move, and cannot be made to move cheaply

§J.3 calls this "the single largest line item": 19 of zod's post-codemod 46
are `TS2344` constraint checks, and "Section B.2 already routes constraint
checks to the ordinary relation — item 9 removes all 19 with no source edit at
all", which is the whole difference between zod at 46 and zod at 21.

**Measured: 21 `TS2344` at step 0, 21 after the sixth relation, 21 after the
full pipeline.** Constraint checks already used `assignableRelation`
(`checker.go:9445` calls `checkTypeAssignableToEx`), so routing them to the
ordinary relation is a no-op.

Bisection locates them precisely. With every sound gate off but `--sound` on,
zod reports 0. With only the forced strict family plus `synvar`, zod reports
31, of which **exactly 21 are `TS2344`**. Turning off the array gate changes
nothing; turning off the method gate changes nothing.

The cause is that **synvar is not a relation-gated mechanism.** It replaces
TypeScript's probe-based variance with a syntactic summary written into
`links.variances` (`synvar.go:199`), the single per-symbol slot every relation
reads. Once `ZodType`'s parameters measure invariant, `ZodNullable<this>` is
not assignable to `ZodTypeAny` under the *ordinary* relation too. No amount of
call-site relation selection reaches it.

I built the repair the plan's claim implies and measured it: `vfvar` gives each
symbol two variance tables — synvar's syntactic one, consulted only at
value-flow sites, and TypeScript's probe-based one, consulted at
classification sites (`types.go` `VarianceLinks.synVariances`,
`getVariancesWorkerEx(symbol, tps, vfApply)`).

| project | sixth relation | + `vfvar` | wall | RSS |
|---|---|---|---|---|
| hono | 88 | **76** | 0.42 s → **0.87 s** | 124 MB → **260 MB** |
| fastify demo | 4 | 4 | 0.34 s → 1.23 s | 120 → 172 MB |
| redux app | 14 | 14 | 0.35 s → 0.71 s | 88 → 128 MB |
| zx | 11 | 11 | 0.20 s → 0.22 s | 52 → 60 MB |
| zod | 114 | **killed at 300 s** | 0.15 s → **>300 s** | 40 MB → — |

**zod does not compile.** This is §J.5's own 1386-second problem coming back:
synvar's entire measured value on zod is that `ZodType`'s probe-based variance
measurement never runs, and `vfvar` puts it back for every classification
site, which is most of them.

So the claim has no cheap form. Either synvar's summary applies to every
relation, and zod's 21 `TS2344` stay (zod total-to-green **44**, not 21), or
variance is relation-scoped and zod is outside any performance budget. **§J.3's
zod row should read 44.**

### zod's residue, 44, by cause

| cause | count | evidence |
|---|---|---|
| synvar constraint checks (`TS2344`) against `ZodTypeAny`/`ZodRawShape`/`KeySchema` | 21 | bisection above |
| array/tuple identity (R4) | 6 | 3 `TS2345` + 3 `TS2322` removed by `SOUND_OFF=arrays,notuples` with `arrid` dropped |
| eOPT against zod's own declarations, the codemod's conservative leftovers | 5 | `TS2379`, all `errorMap`/`path` optional fields |
| `never` assertion target (§D.3) | 1 | `TS100071`, `types.ts:5301` |
| overload signature mismatch | 1 | `TS2394`, `types.ts:4166` |
| ordinary widening / `ZodAny` polymorphic-`this` builder sites | 10 | the rest, §D.1's named permanent `unsafeCast` floor |

§J.3's own breakdown of the 21 it expected ("5 codemod leftovers, 5
`any`-element arrays, 5 `ZodAny`/polymorphic-`this`, 6 widening") matches the
non-`TS2344` half of this table almost exactly: 5, 6, and 11. The whole
discrepancy is the 21 `TS2344`.

---

## 4. eOPT file scoping: implemented, and it does not reach redux

Implemented for real, keyed on the declaration rather than on the rendered
target type name — which is what council 5 asked for after finding that a
type-name proxy misclassified four of hono's nine sites.

`addOptionalityScoped` (`soundvf.go:184`) is the whole mechanism: eOPT's only
effect is that an optional property's declared type carries `missingType`
rather than `undefinedType`, so scoping the option to sound-compiled
declarations means giving a `.d.ts`-declared optional property `T | undefined`
and a sound-compiled one `T | missing`. Wired at the four
`getTypeForVariableLikeDeclaration` exits (`checker.go:17128`, `17183`,
`17200`, `17213`), plus `eoptMappedIsProperty` (`soundvf.go:196`) for a mapped
type's generated optional, which keys on the *modifiers* type's property
rather than on the mapped type's own declaration (always lib.es5.d.ts, which
would exempt every `Partial<T>` including `Partial<OwnType>`).

Witness `scratchpad/vf/eo`, six cases, all six correct: a `.d.ts` target
drops, `Partial<LibQuery>` drops, a `.d.ts` property write drops, and the
three application-declared counterparts survive.

| project | before scoping | after | relief | §J.3's expectation |
|---|---|---|---|---|
| hono | 85 | **76** | 9 of 19 coded, **47%** | 53% |
| fastify demo | 4 | **1** | **75%** | 75% |
| redux app | 19 | **19** | **0%** | 100% |
| zx | 9 | **9** | **0%** | 50% |
| zod | 46 | 46 | 0% | 0% |

hono, fastify and zod land where §J.3 puts them. **redux and zx do not.**

redux's five surviving `TS2375` are
`{equals: string | undefined}` against `Partial<StringQuery>`, and
`StringQuery` is declared in
`node_modules/@mswjs/data/lib/query/queryTypes.d.ts` — a `.d.ts`, so §F.6 says
they should drop. They do not, and turning eOPT off entirely removes them
(redux 19 → 13), so they are genuinely eOPT-caused. The reason the
implementation misses them is that the optionality is introduced by
`Partial<GetQueryFor<V>>` nested inside mswjs's own
`QuerySelectorWhere<EntityType>` mapped type, where the modifiers type is
still an unresolved conditional over a type parameter when the template is
instantiated, so no property declaration is available to key on. Going
through `getBaseConstraintOrType` and `getApparentType` first (which fixes the
direct `Partial<ConcreteType>` case) does not reach it either.

**Correction for §F.6 and §J.3: file-level eOPT scoping keyed on the target
property's declaration reaches directly declared properties and
`Partial<ConcreteType>`, and does not reach a mapped type over an unresolved
type parameter** — which is precisely the shape a third-party query DSL uses.
council 5's 100%-relief figure for redux came from reading the type name in the
message; the implementable version delivers 0% there. §J.3's redux row should
read 14, not 1, until someone finds a mechanism for the nested-mapped case.

### skipLibCheck and the Tier A overlay

skipLibCheck forcing: all five projects set `skipLibCheck: true` themselves and
the build leaves it alone, so dropping the forcing is a no-op on this corpus.
Confirmed unchanged at step (b).

`Array.isArray` Tier A overlay (`c5a/overlay.d.ts`, copied into each private
copy as `src/sound-overlay.d.ts`): hono 102 → 85, zx 10 → 9, zod/fastify/redux
unchanged. hono's change is 17 removed and **1 added** (`TS4104`,
`jsx/base.ts:339`), the readonly-narrowing cost §K.1 item 7 names. I measure 1
added, not council 5's 7 — the other six are removed by the codemod and the
sixth relation before this step in my ordering.

---

## 5. Increment 2: the value-flow half of property invariance

Implemented in `propertyRelatedTo` (`relater.go:4700`,
`soundPropInvariant`/`soundPropIdentical` at `soundvf.go:134`/`166`): under the
sound value-flow relation, a non-readonly, non-method property whose target
declaration is sound-compiled requires the source property type to be
identical, unless the source object type is a fresh literal. `readonly`
targets stay covariant. Method-syntax members, accessors and constructors are
exempt, so function subtyping still covers them. The identity question uses
`arrid`'s crash-safe mechanism: a nested question declines rather than
answers, and a declined answer falls through to the ordinary comparison inside
the caller's own relater.

Not implemented, and so not measured: the four generic-receiver write vectors
(§B.5), the accessor write-type extension (§B.9), and the `Map`/`Set`/`Record`
lib overlay (§B.6). The Kotlin `readonly`-override rule at declaration
conformance is already measured as 0 on all five and needs nothing here.

**Measured on top of the full pipeline** (`wT2` → `wP`):

| project | before | after | added |
|---|---|---|---|
| hono | 57 | 71 | **+14** |
| zod | 44 | 48 | **+4** |
| zx | 8 | 9 | **+1** |
| fastify demo | 2 | 3 | **+1** |
| redux app | 14 | 14 | **0** |
| **all** | **125** | **145** | **+20** |

Zero crashes, zero capacity diagnostics, no removals anywhere.

### Classification: 9 true positives by the rule, 11 false positives, one cause

Each site read.

**True positives by the rule (9).** Each writes through a genuinely aliased
mutable property, so the write hazard §B.1 describes is real.

| site | shape | fix |
|---|---|---|
| `hono src/middleware/combine/index.ts:49`, `:107` | `Context<any,string,{}>` into `Context<…> & Context<any,any,{}>` | the `Context` family, row 2: a cast, `UnsafeVariance<T>`, or monomorphic reshaping |
| `hono src/request.ts:214` | polymorphic `this` into `HonoRequest<"/",{}> \| Request` | same family |
| `hono src/context.ts:685` | lib `RequestInit` into hono's own `ResponseOrInit` | widen `ResponseOrInit.headers`, one line |
| `hono src/utils/cookie.ts:267`, `src/middleware/language/language.ts:232` | `CookieOptions & HostCookieConstraint` union into plain `CookieOptions` | restructure so each field is written through one concrete member, §J.3 row 5's family |
| `zod src/types.ts:879` | a narrowed `checks` element into `datetimeRegex`'s parameter | widen `precision`/`message`, one line |
| `zx src/goods.ts:132` | `Object.assign(p, {pipe(…)})` against a declared `pipe` **data** property | declare `pipe` `readonly`, one line |
| `fastify src/routes/api/tasks/index.ts:106` | `request.body` into `UpdateTask` after the codemod widened the target | one line; note the codemod created this one |

**False positives (11), all one cause.** Eight hono `conninfo` adapters
(`bun`, `deno`, `lambda-edge`, `aws-lambda`, `netlify`, `vercel`,
`cloudflare-pages`, `cloudflare-workers`) and three zod `finalizeMap`/
`finalizeSet` returns. Every one is a **fresh object literal that has lost its
freshness by the time `propertyRelatedTo` sees it**, because the comparison
happens inside a wrapper: a function return type in hono's case
(`export const getConnInfo: GetConnInfo = (c) => ({remote: {…}})`, where the
literal sits two levels inside the variable-initializer comparison), and
`Promise<… | {status: …; value: Map<any,any>}>` in zod's.

This is §B.3's own warning realised, and it is a design gap rather than a
scratch-implementation shortcut. §B.2.2 states plainly that freshness "is a
property of the expression, not the type" and therefore must live at the
call-site layer. **The call-site layer cannot see a nested property comparison
at all** — the site sees one expression and one target type, and the
invariance question is asked many frames down, about a property of a type the
expression never names. Increment 2 needs a third thing: freshness has to be
carried *into* the walk, as a per-level flag on the comparison, not consulted
at the site. `ObjectFlagsFreshLiteral`/`ObjectFlagsObjectLiteral` is the
nearest available carrier and it survives exactly one level.

Until that exists, Increment 2's value-flow half costs **+20 diagnostics on
five projects, 55% of them false positives concentrated in one idiom** (a
fresh object literal returned from a function whose type is declared
elsewhere). That idiom is common, so the number would not stay at eleven on a
larger corpus.

---

## 6. Per-file sound level (§D.11)

Implemented as the include-list half: `SOUND_INCLUDE=<file of path suffixes>`
makes `soundGateApplies` (`checker.go:14178`) treat any file outside the list
exactly like a `.d.ts` — its own declarations are a trust boundary — and the
same predicate scopes eOPT (`soundvf.go:185`). 40 lines
(`soundFileIncluded`, `soundIncludeList`). The pragma half would read the same
predicate from a file-leading comment; I did not build it, because the
include-list form is what the hono measurement needs and it costs no parser
change.

hono's build configuration checks 187 non-`.d.ts` files. Under the full
pipeline, 29 of them carry at least one of the 57 diagnostics, leaving **158
clean files**.

| configuration | hono diagnostics |
|---|---|
| full pipeline, no include list | 57 |
| include list = the 158 clean files | **27** |
| the same private copy with every sound gate off | 4 |

**The per-file level does not reach green, and the reason is structural.**
Excluding a file's *declarations* from the sound tier does nothing for a
diagnostic reported *inside* that file whose write target is declared in a
file that is still in the list. 25 of the 27 survive for that reason; the
other **2 are ordinary TypeScript errors that the same private copy still
reports with every sound gate off** (`jsx/base.ts:339` `TS4104` and
`jsx/jsx-dev-runtime.ts:22` `TS2345`, both consequences of the `Array.isArray`
Tier A retyping, §K.1 item 7's own named cost). No per-file mechanism of any
kind can remove those two.

So §D.11's design sketch and a maintainer's expectation come apart. A
maintainer who writes `// @sound-off` at the top of `hono-base.ts` means "stop
reporting sound diagnostics in this file", which is a report-site filter.
§D.11 as written is a declaration-tier rule, which is the right rule for
protecting *other* files from an excluded file's declarations, and delivers
47% relief rather than green. **Both rules are needed, and §D.11 currently
describes only one of them.** Sorbet's `# typed: false` is the report-site
rule, and it is the precedent §D.11 cites.

---

## 7. Performance

Median of three per cell, fresh buildinfo per run, pristine projects.

| project | baseline wall / RSS | step 0 | sixth relation + tuple | + Increment 2 |
|---|---|---|---|---|
| zod | 0.22 s / 60 MB | 0.23 s / 52 MB | **0.17 s / 40 MB** | 0.16 s / 36 MB |
| hono | 0.47 s / 264 MB | 0.54 s / 188 MB | **0.40 s / 144 MB** | 0.50 s / 132 MB |
| fastify demo | 0.66 s / 204 MB | 0.35 s / 96 MB | **0.35 s / 124 MB** | 0.41 s / 116 MB |
| redux app | 0.43 s / 100 MB | 0.34 s / 96 MB | **0.32 s / 100 MB** | 0.34 s / 100 MB |
| zx | 0.27 s / 76 MB | 0.23 s / 72 MB | **0.26 s / 56 MB** | 0.18 s / 48 MB |

On the five projects the sixth relation is free or slightly cheaper than step
0: it stops gating classification sites, and the work that saves more than
covers the argument re-check pass. Every cell is inside the primary gate and
inside the secondary 2x gate, and Increment 2 on top stays inside both.

### The 45-package monorepo, per package and configuration

`tsconfig.build.json`, 45 packages:

| | diagnostics | capacity | crashes | wall sum | wall max | RSS max |
|---|---|---|---|---|---|---|
| baseline | 0 | 0 | 0 | — | — | — |
| step 0 | 70 | 0 | 0 | 4.52 s | 0.27 s | 68 MB |
| sixth relation + tuple | **60** | 0 | 0 | 4.35 s | 0.22 s | 68 MB |

Per package, only where the count is nonzero or moved: `mcp` 21→21,
`zod-openapi` 12→**7**, `session` 8→8, `oauth-providers` 4→4,
`stytch-auth` 4→4, `inertia` 2→**0**, `ua-blocker` 2→**0**,
`event-emitter` 1→**0**, `otel` 2→2, `firebase-auth` 2→2,
`structured-logger` 2→2, and eleven packages at 1 unchanged.

`tsconfig.spec.json`, the 44 packages that finish:

| | diagnostics | capacity | crashes | wall sum | wall max | RSS max |
|---|---|---|---|---|---|---|
| baseline | 7 (`typedriver-validator`) | 0 | 0 | — | — | — |
| step 0 | 153 | 0 | 0 | 9.07 s | 0.37 s | 124 MB |
| sixth relation + tuple | **66** | 0 | 0 | 9.25 s | 0.38 s | 144 MB |

Twelve packages move. The two largest: **`zod-validator` 60 → 0** and
**`arktype-validator` 11 → 0**; also `conform-validator` 2→0,
`inertia` 2→0, `trpc-server` 2→0, `ua-blocker` 2→0, `mcp` 27→24,
`standard-validator` 3→1, `structured-logger` 3→2, `event-emitter` 3→2,
`clerk-auth` 2→1. A test file writes almost exclusively into targets its
dependencies declare, so the trust boundary does most of the work there; the
`zod-validator` bisection in §2 shows the mechanism. **The sixth relation's
largest single effect on this corpus is on spec configurations, not build
ones, and §J.3 makes no adoption argument from test code at all.**

### The one regression: zod-openapi's spec configuration

zod-openapi's test configuration was already the one package of 45 outside the
budget (§K.1's open research item). The sixth relation makes it **worse, from
17.93 s to a timeout**, and four experiments locate the cause exactly.

| configuration | wall | RSS | diagnostics | capacity |
|---|---|---|---|---|
| step 0 | **17.93 s** | 3,700 MB | 187 | 4 |
| step 0, variance table off, `arrid` identity path kept | **18.08 s** | 3,604 MB | 187 | 4 |
| every array/tuple gate off, no sixth relation | **killed at 100 s** | — | — | — |
| sixth relation | **killed at 300 s** | — | — | — |
| sixth relation, argument re-check disabled (`vfnoargs`) | **killed at 300 s** | — | — | — |
| sixth relation, second cache but no gates (`vfnoargs` + gates off) | **killed at 100 s** | — | — | — |
| sixth relation, identity fast path accept-only everywhere (`vfidfast`) | **killed at 100 s** | — | — | — |

Reading the rows in order:

1. **It is not the argument re-check.** Disabling `soundRecheckCall` changes
   nothing. That was my first hypothesis and it is wrong.
2. **It is not the second relation cache.** Running the sixth relation with
   every gate off is the same timeout as running *no* sixth relation with
   every gate off — both slow, and both slower than step 0.
3. **It is not the variance table.** Removing the mutable-tuple entry while
   keeping the identity fast path reproduces step 0 to within noise
   (18.08 s vs 17.93 s).
4. **It is R4's reject-in-constant-time path, firing at classification
   sites.** Keeping the fast path but making it accept-only — an identity hit
   still short-circuits, a miss falls through instead of rejecting — does not
   help either. So what holds this package inside 18 seconds is specifically
   that a mismatched `Array<S>`/`Array<T>` comparison **rejects in O(1) and
   never walks `Array`'s interface**, at every site including the
   classification ones.

`vfidfast` is verified diagnostic-identical to `vf` on all five projects, so
the experiment is clean; it simply does not pay.

**This is a real design tension, not an implementation defect.** At a
classification site the ordinary relation must produce the ordinary answer,
which means the structural walk has to run. On hono's route-type accumulation
across hundreds of registrations in one 3,734-line test file, running that
walk is the whole cost, and R4 was hiding it by answering "not related" before
the walk started — at sites §B.2 says must not be gated. Item 9's correctness
fix and this package's performance are in direct conflict, and none of the
four variants above reconciles them.

The two options §K.1 already names as untried are still the right next
attempts, and one of them now looks better motivated: **narrowing array
invariance to arrays whose element type is reachable from sound-compiled
source** would keep the fast path off third-party generics entirely, which is
where this package's cost lives. Bounding the instantiation work cap itself
is the other. Neither was tried here.

---

## 8. Corrected "what a maintainer changes"

**hono, the two families §J.3 names.**

Row 1, `EventProcessor<LambdaEvent>` (4 sites,
`adapter/aws-lambda/handler.ts:631/634/637/640`). All four survive the sixth
relation, so the family is real under the built design. I applied §J.3's own
fix (`c4a/fix-hono-eventprocessor.sh`: a monomorphic `BoundProcessor` bound at
the dispatch point) to a copy and measured: **hono 57 → 53, all four removed,
0 added.** The script as written leaves one call site with the wrong arity
(`TS2554` at `handler.ts:641`); finishing that one line is mechanical, and
with it done the result is clean. §J.3's "120 → 116, all 4 removed, 0 added"
reproduces.

Row 2, the `Context`/`Hono`/`HonoRequest` family. §J.3 says 7 sites.
**Measured under the built relation: 12** —
`cloudflare-pages/handler.ts:69`, `context.ts:795`, `helper/ssg/ssg.ts:225`,
`helper/websocket/index.ts:122` and `:123`, `hono-base.ts:234` and `:255` and
`:353`, `middleware/cache/index.ts:118`, `middleware/combine/index.ts:103`,
`middleware/jsx-renderer/index.ts:162`, `validator/validator.ts:158`. The
family is larger than §J.3's count because it is synvar-driven, and synvar is
not relation-gated (§3): the sixth relation removes the array-driven noise
around it and leaves the whole family standing. Increment 2 adds three more
(`combine:49`, `combine:107`, `request.ts:214`), so a maintainer taking
Increment 2 faces **15**, not 7. Row 2's own verdict is unchanged and now
better supported: there is no local fix short of a cast, `UnsafeVariance<T>`,
or monomorphic reshaping.

hono's remaining 57, by file: `adapter/aws-lambda/handler.ts` 8,
`hono-base.ts` 6, `validator/validator.ts` 5,
`router/reg-exp-router/router.ts` 5, then a long tail of 1-2 per file across
25 files. Four of the 57 are ordinary TypeScript errors that the same copy
still reports with every sound gate off: `hono-base.ts:353` and
`jsx/streaming.ts:97` (`TS2719`), `jsx/base.ts:339` (`TS4104`) and
`jsx/jsx-dev-runtime.ts:22` (`TS2345`). All four are the `Array.isArray` Tier A
retyping's own cost, which §K.1 item 7 already names and which no sound-mode
lever removes.

**zod's remaining 44**: §3's table. The maintainer-facing summary changes in
one important way. §J.3 says "a week is plausible: 19 of the 25
already-dropped diagnostics needed no source edit at all". That 19 does not
exist. zod's actual job is 21 `TS2344` that each need a real signature change
to `ZodTypeAny`, `ZodRawShape`, `KeySchema`, `ZodFunction`'s defaults or
`ZodDiscriminatedUnion`'s `Options` constraint — the three §J.3 already calls
semver-major, plus eighteen more of the same kind — and 23 others. Three to
six weeks is the right order, the same as hono, not a week.

---

## 9. Deviations from the plan's rule text

1. **The argument site needs a second pass, not a relation swap** (§1). §B.2's
   text is not implementable as written in tsgo, because argument diagnostics
   only exist on the all-candidates-failed path. `soundRecheckCall` is the
   minimum correct mechanism. On the five projects and on all 45 packages'
   build configurations it costs nothing measurable; it is **not** what costs
   zod-openapi (§7).
2. **synvar is outside the relation, so constraint-check scoping cannot reach
   it** (§3). §B.2's "classification sites keep the ordinary relation" is true
   and does nothing for any diagnostic whose cause is a per-symbol variance
   summary. The plan needs a sentence saying which gates are relation-gated
   (the array/tuple identity gate, the tuple-into-array rule, property
   invariance) and which are not (synvar, the union-write gate — §B.2 already
   says the latter).
3. **Freshness cannot be consulted at the call site for a nested property
   comparison** (§5). §B.2.2's argument for moving the tuple rule out of the
   Relater is sound for that rule, whose source expression *is* the site's
   expression. It does not generalise to Increment 2.
4. **eOPT scoping does not reach a mapped type over an unresolved type
   parameter** (§4).
5. **§D.11's declaration-tier rule is not the rule a maintainer wants**
   (§6).
6. `getVariances` had to become `getVariancesEx(t, vfApply)` so the array and
   tuple table stays relation-aware while the cached `getVariancesWorker`
   path does not. §B.2 does not mention that the array/tuple branch of
   `getVariances` is a gate at all; it is, and it is the one the tuple rule
   rides on.
7. Increment 2's identity check reuses `arrid`'s nesting bound. §K.2 does not
   say it needs one; it does, for the same reason R4 did, and with it there
   were zero crashes across every run in this spike.

---

## 10. Confidence and unknowns

**High confidence.** The sixth relation exists, is selected at 17 named sites
from a target declaration, keeps every classification site on the ordinary
relation, and is diagnostic-identical to the base build when switched off on
all five projects and 45 packages. The witness suite pins the behaviour in
both directions of the trust boundary. hono's 16 `TS2352` and zod's 2 match
§B.2's own predicted numbers. The 45-package sweep is clean: 0 crashes, 0
capacity diagnostics, unchanged wall and RSS on build configurations.

**High confidence, and the headline correction.** zod's 21 `TS2344` are
synvar-driven; the repair that would remove them stops zod compiling. §J.3's
zod row should read 44. redux's eOPT relief is 0%, not 100%; its row should
read 14. Both were bisected, not inferred.

**High confidence, and the second correction.** zod-openapi's spec
configuration goes from 17.93 s to a timeout, and the cause is isolated by
four experiments to R4's constant-time rejection firing at classification
sites (§7). It is not the argument re-check, not the second cache, and not the
variance table, and an accept-only fast path does not recover it.

**Medium confidence.** The Increment 2 true/false split (9 / 11) is my reading
of each site; the eleven false positives share one mechanism I am confident
about, but whether a maintainer would call hono's `context.ts:685` or
fastify's `tasks/index.ts:106` true or false is a judgement call. The
per-family counts for hono are counts of diagnostics whose message names the
family, not a dataflow attribution.

**Unknown.** (1) Whether zod-openapi's spec configuration is recoverable under
the sixth relation at all; §7 names the two untried levers. (2) Whether the
`vfvar` two-table variance repair has a cheap form — it would need the probe
to be as cheap as synvar on zod's own generics, which is the problem synvar
exists to solve. (3) Whether the nested-freshness carrier Increment 2 needs
(§5) can be built without the relation-keyed `maybeKeys`/`relationCount`
§B.2 already defers; they look like the same blocker. (4) The three §B.2 rows
I could not verify (tagged templates, `using` bindings, `accessor`
initializers) stay unverified. (5) Nothing here measures the `checked` marker
(item 10), so every cross-package number in §7 is measured with the trust
boundary at the package edge, which is the pessimistic end of §D.9.
