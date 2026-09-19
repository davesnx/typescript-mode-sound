# spike-reach: eOPT through mapped types, and array invariance scoped to reachable elements

Scratch build `scratchpad/reach/tsc`, my own copy of `scratchpad/vf/tsc`; binaries
`scratchpad/reach/tsgo-r0` (unmodified copy) … `tsgo-r5` (final). Repository never touched,
no Git writes, no sub-agents. Every run: fresh `--tsBuildInfoFile`, `GOMEMLIMIT=16GiB`,
`timeout -s KILL`, `$TMPDIR` unset, exit code and stderr both recorded, crash detected by
the `fatal error|panic:|^runtime:` pattern over stdout *and* stderr, diagnostic diffs keyed
on `(file, line, column, code)`. Harness: `scratchpad/reach/r.sh`, `five.sh`, `perf5.sh`,
`med.sh`, `pkgs.sh`, `agg.sh`, `capsweep.sh`, `trace.sh`, `wsweep.sh`, `permrun.sh`,
`key.sh`, `dd.sh`.

Throughout, **step 0** means `SOUND_OFF=structfallback,recheckfailures` plus
`SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard` (perf-arrid §5's recommendation), and
**the sixth relation** adds `vf,tuparr` on top.

**Required checks, done first and re-run on the final binary.**

| check | result |
|---|---|
| hono as shipped (`scratchpad/tsgo-sound`, `tsconfig.build.json`) | **86** |
| hono under the current design, own build, step 0 | **125** |
| five projects at step 0 | **117 / 125 / 3 / 19 / 13**, spike-sixth §2 exactly |
| every new switch off, five projects, vs the unmodified copy | **byte-identical**, re-verified after each of the five modified builds (`tsgo-r1`…`tsgo-r5`) |
| crashes, every run in this spike | **0** of 2,683 recorded stdout and stderr files match `fatal error\|panic:\|^runtime:` |

---

## 1. What was built

`internal/checker/soundvf.go`, 278 → **553 lines**. Everything else is small:
`checker.go` +10 lines (5 call sites and 2 fields), `relater.go` +2 lines (2 call sites),
`soundoff.go` +12 lines (one env switch). Four switches, all off by default, so one binary
measures every design.

| switch | what it turns on |
|---|---|
| `eoptorigin` | eOPT scoped through a synthetic property's *origin* declaration, on both the adding and the stripping side (Question A) |
| `eoptspread` | the same rule on an object spread's generated optional, gated separately because it acts on the source side |
| `arrreach` | array/tuple invariance only when an element type is reachable from sound-compiled source (Question B, lever one) |
| `SOUND_INSTCAP=<n>` | the per-expression type-instantiation work cap, bounded under `--sound` only (Question B, lever two) |

Call sites, in the built tree:

| # | site | file:line | what it decides |
|---|---|---|---|
| 1 | mapped-type member, `?` added | `checker.go:21475` → `soundvf.go:313` `eoptScopeMappedProp` | rewrite `missing` to `undefined` when the origin is at a trust boundary |
| 2 | mapped-type member, `-?` stripped | `checker.go:21472` → `soundvf.go:338` `eoptStripMappedProp` | strip `undefined`, not only `missing`, for the same origin |
| 3 | mapped tuple element, `?` added | `checker.go:23172` → `soundvf.go:371` `eoptScopeMappedKey` | same, keyed by the modifiers property the key names |
| 4 | mapped tuple element, `-?` stripped | `checker.go:23170` → `soundvf.go:346` `eoptStripMappedKey` | same |
| 5 | object spread's generated optional | `checker.go:13883` → `soundvf.go:359` `eoptScopeOriginProp` | same, origin passed directly (`eoptspread`) |
| 6 | R4's array element-identity fast path | `relater.go:4118` → `soundvf.go:483` `soundArrElemsReachable` | decline invariance when neither element type is reachable |
| 7 | the variance-table branch | `relater.go:4162` → `soundvf.go:492` `soundRefElemsReachable` | pass `vfApply=false` for an unreachable-element Array or tuple |
| 8 | the instantiation work cap | `checker.go:22627`, field `checker.go:842`, init `checker.go:958` | `SOUND_INSTCAP` replaces the literal 5,000,000 under `--sound` |

---

## 2. Question A: why declaration-keyed eOPT scoping missed redux, exactly

**spike-sixth §4's diagnosis is wrong, and the shape it names is not the obstacle.** §4 says
scoping "does not reach a mapped type over an unresolved type parameter". The real reason is
simpler and has nothing to do with resolution order.

**A mapped type's generated optional never makes a per-property decision about `missing`.**
`getTemplateTypeFromMappedType` (`checker.go:23217`) resolves
`Partial<T> = {[P in keyof T]?: T[P]}` to `T[P] | missing` **once, program-wide, on the
generic mapped type**, before any instantiation, with no key and no modifiers type in hand.
Every `Partial<X>` in the program instantiates that one cached template. §4's mechanism,
`eoptMappedIsProperty`, is wired into `instantiateMappedTypeTemplate` (`checker.go:23172`),
which is reached only for mapped *tuples and arrays*, and even there only on the branch
where the instantiated template carries no `undefined` yet. The object mapped-type path,
`getTypeOfMappedSymbol` (`checker.go:21454`), had no hook at all.

**Why §4's own witness looked correct anyway.** `scratchpad/vf/eo` declares
`LibQuery.equals?: string` — itself optional. The *declaration*-level hook
(`addOptionalityScoped`) gives it `string | undefined`, and `getUnionType` then reduces
`string | undefined | missing` to `string | undefined` (`checker.go:26230`, "if type set
contains both undefinedType and missingType, remove missingType"). The relief E2 showed was
the declaration hook's, absorbed through union reduction; the mapped hook contributed
nothing.

**mswjs declares the property required.** `@mswjs/data/lib/query/queryTypes.d.ts` has
`interface StringQuery { equals: string; … }` — no `?`. The whole optionality is `Partial`'s
own, applied inside `RecursiveQuerySelectorWhere`. There is no declaration-level optionality
to scope, so nothing absorbs the template's `missing`, and `getNonMissingTypeOfSymbol`
(`checker.go:16974`) strips it back to `string` at the comparison, which `string | undefined`
then fails. That is redux's five `TS2375`.

**The origin was available all along.** `resolveMappedTypeMembers` (`checker.go:21414`) sets
`MappedSymbolLinks.syntheticOrigin = modifiersProp` and copies
`prop.Declarations = modifiersProp.Declarations`. Reading that link at
`getTypeOfMappedSymbol` and rewriting `missing` to `undefined` when the origin is at a trust
boundary reaches the mswjs shape directly, and reaches it **through two levels of mapped
type** — zx's `Partial<Omit<TSpawnCtxNormalized, "child">>` also drops, because `Omit`'s own
synthetic members carry the origin declarations forward.

### A second, separate defect in the existing scoping: `Required<T>`

Found while accounting for redux's residue, and worth reporting on its own. Under eOPT,
`removeMissingOrUndefinedType` (`checker.go:29660`) removes only `missingType` — deliberately,
so an author who wrote `p?: T | undefined` keeps the `undefined` they asked for. Scoping a
`.d.ts` optional to `T | undefined` therefore leaves `Required<Pick<LibType,'p'>>.p` as
`T | undefined`, where unscoped eOPT read it as `T`. That is redux's one remaining eOPT
diagnostic: `src/features/posts/PostsList.tsx(55,21) TS18048`, through
`@reduxjs/toolkit/dist/query/react/index.d.mts:515`'s own
`& Required<Pick<UseQueryStateBaseResult<D>, 'error'>>`. **§F.5 names `Required<T>` as the
reason eOPT is load-bearing; scoped as shipped, `Required<T>` is instead a cost of the
scoping.**

The coherent rule, and the one implemented: **for a trust-boundary origin, behave exactly as
eOPT-off on both sides** — add `undefined` rather than `missing`, and strip `undefined`
rather than only `missing`. Doing one without the other is what leaves the residue.

### Result: redux 19 → 8

Pristine projects, no codemod and no Tier A overlay, so these columns are comparable with
spike-sixth §2's step-0 and sixth-relation columns.

| project | step 0 | sixth relation + tuple | + eOPT file scoping (§4's mechanism) | + origin-following | eOPT off entirely |
|---|---|---|---|---|---|
| zod | 117 | 115 | 115 | 115 | — |
| hono | 125 | 89 | 82 | 82 | — |
| fastify demo | 3 | 4 | 1 | 1 | — |
| **redux app** | **19** | 14 | 14 | **8** | **8** |
| zx | 13 | 11 | 11 | **10** | — |

**redux's eight is byte-identical, keyed on `(file, line, column, code)`, to running with
eOPT entirely off under the sixth relation.** All six eOPT-caused diagnostics are relieved
(five `TS2375` from the mapped-type half, one `TS18048` from the `Required<T>` half), nothing
is added. §J.3's "redux 100 percent" is now delivered by an implementable mechanism; its row
should read **8**, not 1 and not spike-sixth's 14.

zx's extra removal is `src/core.ts(334,23) TS2379`, whose target is
`Partial<Omit<TSpawnCtxNormalized, "child">>` from the `zurk` package's `.d.ts`. Two-sided
confirmation on the same file: `src/core.ts(414,5)`, whose target is
`Partial<Pick<ProcessOutput, …>>` over zx's **own** class, correctly survives. I did not
measure zx through the codemod and the Tier A overlay, so I cannot state zx's pipeline
total-to-green; the removed site's target is third-party, which the codemod does not touch,
so it should survive, but that is an inference and not a measurement.

### Everything else, and the one cost

| corpus | eOPT file scoping | + origin-following | difference |
|---|---|---|---|
| five projects | 115 / 82 / 1 / 14 / 11 | 115 / 82 / 1 / **8** / **10** | redux −6, zx −1 |
| 45 packages, `tsconfig.build.json` | 37 | **38** | prometheus **+1** `TS2375` |
| 44 packages, `tsconfig.spec.json` | 46 | **47** | the same site |
| 63 witnesses (`council4-witness`, `council5-attack`, `varspike/acc`, `varspike/cases`) | — | — | **identical** |
| `scratchpad/vf/eo`, 6 cases | 3 | 3 | identical, all six still correct |
| `scratchpad/vf/wit`, 17 cases | 13 | 13 | identical |

**The one added diagnostic, and why it is the rule rather than a defect.**
`prometheus/src/standardMetrics.ts(70,11)`:
`const opts: MetricOptions = { ...options, ...customOptions?.[metric] }`.
`CustomMetricsOptions` is the package's own
`{[Name in MetricName]?: Partial<Omit<MetricOptions, 'type'|'collect'|'labelNames'>>}`, and
`MetricOptions`'s `name` and `help` are inherited from `prom-client`'s `.d.ts` as **required**.
Demoting the target property to `string | undefined` necessarily makes the *read* through
that property `string | undefined` too, which the required `name: string` then rejects. It is
the same trade in both directions: once a caller may legally write `{name: undefined}` into
that `Partial`, the package has to handle it. Attribution is measured, not argued — the +1
comes from the mapped-type hook alone; with `eoptspread` additionally on, prometheus is
unchanged at 2.

The object-spread half (`eoptspread`) is **measured inert** on this corpus: five projects and
45 build configs identical with and without it. It stays behind its own switch.

### Timings, median of three, fresh buildinfo per run

| project | no `--sound` | step 0 | sixth relation + eOPT scoping | + origin-following |
|---|---|---|---|---|
| zod | 0.18 s / 52 MB | 0.15 s / 40 MB | 0.17 s / 40 MB | 0.16 s / 36 MB |
| hono | 0.47 s / 196 MB | 0.40 s / 132 MB | 0.41 s / 128 MB | 0.39 s / 132 MB |
| fastify demo | 0.36 s / 128 MB | 0.35 s / 108 MB | 0.34 s / 124 MB | 0.34 s / 112 MB |
| redux app | 0.36 s / 100 MB | 0.32 s / 96 MB | 0.34 s / 100 MB | 0.31 s / 104 MB |
| zx | 0.18 s / 48 MB | 0.18 s / 52 MB | 0.17 s / 52 MB | 0.17 s / 48 MB |

45 build configs, wall sum: 4.36 s → 4.32 s. 44 spec configs: 9.19–9.22 s → 9.34–9.42 s.
Free.

### Rule text I recommend for §F.6

> eOPT's stricter rule applies to a property write or construction only when the target
> property's own declaration is in a sound-compiled file. For a **synthetic** property — a
> mapped-type member, a mapped tuple element, or an object spread's generated optional — the
> deciding declaration is the property's **origin**, which the checker records as
> `MappedSymbolLinks.syntheticOrigin` and as the copied `Declarations`; the mapped type's own
> declaration is always `lib.es5.d.ts` and must never be read. When the origin cannot be read
> at all, the option applies, which is the stricter answer. Scoping is symmetric: for a
> trust-boundary origin the checker behaves exactly as it would with eOPT off, adding
> `undefined` where it would add `missing` **and** stripping `undefined` where `-?` would
> strip only `missing`. Adding without stripping leaves `Required<T>` over a scoped
> declaration reading as possibly-undefined, which is §F.5's own case turning into a cost.

No cooperative fallback is needed: the origin is findable for the mswjs shape, so the
lib-side codemod and the "`.d.ts`-tier by transitivity" alternatives the task named as
fallbacks are not required.

---

## 3. Question B, lever one: mutable array invariance scoped to reachable element types

### Rule text I recommend

> Sound array and tuple invariance applies only when at least one of the two element types is
> **reachable from sound-compiled source**. An element type is reachable when it is a
> primitive, literal, template-literal, string-mapping, `any`, `unknown`, `never`, the
> non-primitive `object` type, or a union or intersection with a reachable member — these have
> no declaration file and are written in the program's own source at every use; or its own
> declaration (reference, class, interface, or type alias) lives in a sound-compiled file; or,
> for a structural type, at least one of its property declarations does; or it is itself an
> array or tuple with a reachable element type. Otherwise the array is a trust-boundary value
> and keeps the ordinary covariant rule. A variance **marker** type parameter
> (`relater.go:1514`, `newTypeParameter(nil)`) has no symbol and is never reachable.
> *Either* side reachable is enough: an array with one sound-declared element type is a value
> the program can write through, whichever side of the comparison it is on.

The primitive clause is load-bearing and is the refinement the task asked me to check for.
Without it, `string[]` into `(string | number)[]` stops being rejected, because `string` has
no declaration file. With it, that witness survives — verified directly at
`varspike/cases/soundArrayInvariance.ts(27,7)` and again in three file orders at
`reach/perm/puse2.ts(12,14)`.

### The lever is live, and here is the witness that proves it

`scratchpad/reach/live/` (`libx.d.ts`, `use.ts`), run under the final binary:

| case | shape | without lever one | with lever one |
|---|---|---|---|
| L1 | `LB[]` → `LA[]`, both element types declared only in the `.d.ts` | **rejected** | **accepted** |
| L2 | `LB[]` → `AppA[]`, target element app-declared | rejected | rejected |
| L3 | `AppB[]` → `AppA[]`, both app-declared | rejected | rejected |
| L4 | `string[]` → `(string \| number)[]`, primitive element | rejected | rejected |

L1 is the lever's entire effect, and on the real corpus that shape never occurs at a
value-flow site.

### Measured: zero diagnostic cost everywhere, and no recovery for zod-openapi

| corpus | sixth relation + eOPT scoping | + lever one |
|---|---|---|
| five projects | 115 / 82 / 1 / 14 / 11 | **identical, all five** |
| 45 packages, `tsconfig.build.json` | 37 | **37, every package identical** |
| 44 packages, `tsconfig.spec.json` | 46 | **46, every package identical** |
| 63 witnesses | — | **identical** |
| file-order permutation test, 3 orders (`reach/perm`) | pass | **pass** |
| five-project wall, median of 3 | 0.17 / 0.41 / 0.34 / 0.34 / 0.17 | 0.17 / 0.41 / 0.34 / 0.34 / 0.17 |
| 45 build configs, wall sum, median of 3 | 4.43 s | **4.34 s** |
| 44 spec configs, wall sum | 9.19–9.22 s | 9.23–9.28 s |

zod-openapi's spec configuration:

| configuration | wall | RSS | diagnostics | capacity |
|---|---|---|---|---|
| baseline, no `--sound` | **0.74 s** (median of 3) | 308 MB | 0 | 0 |
| step 0 | **14.65 s** (median of 3) | 3,592 MB | 187 | 4 |
| step 0 + lever one | **23.65 s** | 5,920 MB | 185 | **6** |
| sixth relation + tuple | **killed at 300 s** | — | — | — |
| sixth relation + lever one | **killed at 300 s** | — | — | — |
| sixth relation + lever one + cap 1,000,000 | 41.56 s | 8,464 MB | 140 | 65 |

**Lever one does not recover zod-openapi, and it makes step 0 worse.** The mechanism is
clear and it is a code-level fact, not an inference: the variance measurement the lever was
meant to cheapen probes with `isTypeAssignableTo` (`relater.go:1522`), which is the
**assignable** relation, so `soundVFGate()` is already false there under the sixth relation
and R4 already does not fire during a marker-pair measurement. The sixth relation had already
collected that saving. What remains under `vf` is the classification-site covariant element
comparison on hono's route-type accumulation, and lever one only removes R4 from *value-flow*
sites, which can only cost. At step 0, where R4 does fire everywhere, removing it for zod's
third-party element types exposes exactly the comparison spike-sixth §7 said R4 was hiding,
and the package gets slower — 23.65 s against 14.65 s, with two more capacity diagnostics.

**§K.1's motivation for this lever should be retracted.** The sentence "narrowing array
invariance to arrays whose element type is reachable from sound-compiled source would keep
the fast path off third-party generics entirely, which is where this package's cost lives" is
measurably false: the cost lives in the *classification-site* comparison, which the sixth
relation has already un-gated, and the fast path is already off third-party generics during
variance measurement.

**The lever is still worth having, on soundness-precision grounds rather than performance.**
It costs nothing measurable in either diagnostics or time on 5 projects, 89 package
configurations and 63 witnesses, it keeps every witness including the primitive-element one,
and it removes a class of finding the trust boundary should never have produced (L1: an array
of two types the program cannot name in its own source). That is a separate argument from the
one §K.1 makes, and it should be made separately.

---

## 4. Question B, lever two: bounding the instantiation work cap

`SOUND_INSTCAP` replaces the literal 5,000,000 at `checker.go:22627` under `--sound` only.

### `--generateTrace` identifies the limit exactly

At cap 300,000, under the sixth relation (`reach/trace/cap300k`, 433 MB `trace.json`):

```
instantiateType_DepthLimit        1,572,811 events, every one instantiationCount=300000
  of which instantiationDepth=0   1,570,105
recursiveTypeRelatedTo_DepthLimit   572,643 events
```

**The per-expression work cap fires; the 100-deep instantiation recursion limit never does.**
Shallow and astronomically wide, the same shape perf-arrid §4.3 found at the stock cap, and
the checker keeps hitting the wall 1.57 million times rather than hitting it once. The traced
run took 77 s against 12.60 s untraced, so the trace is for attribution only.

### The sweep

zod-openapi `tsconfig.spec.json`, sixth relation + tuple + eOPT scoping. Baseline
0.74 s / 308 MB / 0 diagnostics; step 0 14.65 s / 3,592 MB / 187 / 4 capacity.

| cap | wall | RSS | diag | capacity | five projects / 45 build / 44 spec |
|---|---|---|---|---|---|
| 5,000,000 (stock) | **killed at 300 s** | — | — | — | unchanged; this is the sixth relation |
| 1,000,000 | 42.72 s | 8,540 MB | 140 | 65 | **all unchanged** |
| 500,000 | 21.42 s | 4,440 MB | 140 | 65 | five unchanged |
| **300,000** | **12.60 s** (median of 3) | 2,780 MB | 137 | **65** | **all unchanged** |
| 200,000 | 9.53 s (median of 3) | 2,200 MB | 137 | 69 | hono **+1** `TS2589` |
| 100,000 | 5.41 s | 1,372 MB | 118 | 72 | not swept |
| 50,000 | 3.19 s | 864 MB | 112 | 73 | hono +1 `TS2589` |
| 25,000 | 1.94 s | 592 MB | 110 | 74 | not swept |
| 10,000 | **0.97 s** | 300 MB | 140 | 64 | hono +2 and fastify +3 `TS2589`; **redux loses 8 real diagnostics and gains 27** (17 `TS2339`, 10 `TS7006`, 2 `TS2345`) |

Diagnostic counts are not monotone in the cap, because a capacity error yields `errorType`
and suppresses the checks downstream of it; 112 at cap 50,000 and 140 at cap 10,000 are both
*fewer real findings* than 187, not more.

### Answer to the question as asked

**Cap 300,000 is the lowest bound tested that leaves diagnostics unchanged on the five
projects, all 45 build configurations and all 44 other spec configurations**, keyed on
`(file, line, column, code)`. At that bound zod-openapi's spec configuration finishes in
12.60 s, which does recover the sixth relation's own regression — it is slightly better than
step 0's 14.65 s — but it is still **17x the 0.74 s baseline**, and it converts that package's
4 capacity diagnostics into **65** and its 187 diagnostics into 137. Every bound low enough
to bring the package near a 2x budget changes diagnostics elsewhere, and the one that reaches
0.97 s corrupts redux.

Lever one plus lever two is within noise of lever two alone: 41.56 s against 42.72 s at cap
1,000,000, 3.34 s against 3.19 s at cap 50,000.

**"For the specific recursion" is not implementable at this layer.** `instantiationCount` is a
single counter on the Checker, reset per source element and per expression
(`checker.go:2313`, `2576`, `7762`); it carries no type identity, so there is nothing to key a
targeted bound on. A per-type bound would need a different counter than the one that fires.

---

## 5. Is zod-openapi's spec configuration inside the budget?

**No, under either lever.**

| design | wall | multiple of the 0.74 s baseline | capacity |
|---|---|---|---|
| step 0 (shipped design plus perf-arrid's recommendation) | 14.65 s | 20x | 4 |
| sixth relation | killed at 300 s | — | — |
| sixth relation + lever one | killed at 300 s | — | — |
| sixth relation + cap 300,000 | 12.60 s | 17x | 65 |
| sixth relation + cap 10,000 | 0.97 s | 1.3x | 64, and redux breaks |

§K.1's open research item stays open. Both options it named as untried are now measured:
lever one does nothing for this package and makes step 0 worse; lever two recovers the sixth
relation's regression but leaves the package where §K.1 already had it, roughly 17–20x
baseline, and pays for that with 65 capacity diagnostics instead of 4. Neither is a fix.

What the measurements now say the next attempt should target, stated so a future spike does
not repeat mine: the cost is the **classification-site covariant element comparison** on
hono's route-type accumulation, un-gated by the sixth relation by design (§B.2 requires it),
and it is 1.57 million work-cap exhaustions inside one 3,734-line test file. Nothing that
changes when a *sound gate* applies can reach it, because at those sites no sound gate
applies. The levers that could are all outside the sound rules: the instantiation cap
(measured here, insufficient), `synvardts` (measured in perf-arrid §4.3, 519 extra
diagnostics), or an upstream change to how hono accumulates route types.

---

## 6. Confidence and unknowns

**High confidence.** Question A's mechanism. The template-level injection point, the
union-reduction absorption that made §4's witness look right, and the required-versus-optional
difference between `LibQuery` and `StringQuery` are all read off the source and confirmed by
the measurement: redux 14 → 8 exactly reproduces the eOPT-off diagnostic set, and the fix
touches nothing else on 5 projects, 89 package configurations and 63 witnesses except one
site with a named, understood cause.

**High confidence.** Lever one is diagnostic-neutral and time-neutral on the whole corpus,
keeps every witness including the primitive-element one, passes the permutation test in three
file orders, and is demonstrably live (the L1 witness flips). It does not recover
zod-openapi, and the reason is a code-level fact about which relation the variance probe uses.

**High confidence.** Lever two's frontier. Cap 300,000 clean everywhere, cap 200,000 costs
hono one `TS2589`, cap 10,000 corrupts redux; the trace pins the work cap as the limit that
fires, with `instantiationDepth=0` on 1,570,105 of 1,572,811 events.

**Medium confidence.** That prometheus's added `TS2375` is a true positive rather than a
false one. The reasoning is that the demoted target legalises `{name: undefined}` at the
caller, so the read must handle it; a maintainer might reasonably call it noise, since the
`?` was written by the package's own source over a third-party required property. The
alternative rule — decide a mapped optional by the file that *applies* the mapped type rather
than by the origin property — would drop this one diagnostic and keep redux's and zx's, but
the application site is not recorded on the type, so it would have to be decided at the
relation layer, at each of the four sites that consult `missing` separately
(`relater.go:4740`, `relater.go:617`, `checker.go:13024`, `jsx.go:466`). Not attempted.

**Medium confidence.** zx's extra removal surviving the `x?: T | undefined` codemod and the
Tier A overlay. The removed site's target is `zurk`'s `.d.ts`, which the codemod does not
touch, but I measured pristine projects only, so zx's pipeline total-to-green is not a
number I can state.

**Unknown.** (1) Whether zod-openapi's spec configuration is recoverable at all; §5 says
where to look next, and it is outside the sound rules. (2) Whether the reachability
predicate's property scan (`soundvf.go:423`, `getPropertiesOfType` on a symbol-less
structural type) has a pathological case on a corpus larger than this one; it is cached per
`*Type` and cost nothing measurable here, but hono's route types are the shape that would
find it and they never reached that branch because they carry symbols. (3) The `eoptspread`
half is inert on this corpus, so its rule is argued rather than measured. (4) The
`arrreach` rule's "either side reachable" choice is not differentially measured against
"both sides reachable"; on this corpus the two cannot differ, because the only shape that
exercises the rule has neither side reachable.
