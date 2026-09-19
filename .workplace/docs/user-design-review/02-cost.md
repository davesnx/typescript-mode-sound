# Review 02: measured cost and realism of the user's stricter choices

Angle: what the user's design (`.workplace/docs/user-design-gist.md`) costs on the
dogfood corpus, compared with plan v3.10 (`.workplace/docs/sound-plan-v3.md`), on the
same projects, with the same build.

Everything below is a measured re-run unless the line says "estimate". Scratch build,
harness, and every output file are under
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/cost/`.
No Git writes. No sub-agents. The repository was not touched.

---

## 0. Method, build, and the required checks

### 0.1 The build

`scratchpad/cost/tsc` is my own copy of `scratchpad/reach/tsc` (the final value-flow
build). Binaries `tsgo-c1` … `tsgo-c5`. Four additions, all behind switches that are
off by default, so one binary measures every design:

| switch | what it does | why it exists |
|---|---|---|
| `notrust` | `soundGateApplies` stops treating a declaration file as a trust boundary, so every value-flow site selects the sound relation and every gate keyed on the target declaration applies (`checker.go:14189`, 6 lines) | the user's rule 1: ".d.ts target must not weaken the rules" |
| `notrustnm` | the method-bivariance gate keeps the trust boundary even under `notrust` (`relater.go:1706` → `soundGateAppliesMethodTier`, `soundvf.go`) | cooperative reducer 1, found necessary by the measurement |
| `notrusteo` | the eOPT origin scoping keeps the trust boundary even under `notrust` (`soundvf.go` `soundGateAppliesEoptTier`) | cooperative reducer 2 |
| `SOUND_STATS` counters `limitAccepted`, `limitAtSite`, `deepNestedTop`, `depth100Top`, `coRecTop` | count outermost relation checks that answered "related" only because a recursion limit returned `TernaryMaybe` (`relater.go:330-430`, `soundoff.go`) | item 6 |

Whether a `.d.ts` is itself checked stays `skipLibCheck`'s decision, unchanged. Where a
project sets `skipLibCheck: false`, the user's rule also tightens checking *inside* the
declaration files; those diagnostics are counted separately in every table below
(column "in decl. files").

### 0.2 Measurement rules

Fresh `--tsBuildInfoFile` per run. `GOMEMLIMIT=16GiB`. `timeout -s KILL 300` (600 for
the `notrust` runs on the five). `$TMPDIR` unset. Exit code and stderr recorded. Crash
detection over stdout and stderr with `fatal error|panic:|^runtime:`. Diffs keyed on
`(file, line, column, code)` through `scratchpad/reach/key.sh`. Per package and per
configuration.

### 0.3 Required checks, done first

| check | result |
|---|---|
| hono as shipped (`scratchpad/tsgo-sound`, `tsconfig.build.json`) | **86** |
| hono under the current design, step 0, my build | **125** |
| my build with every new switch off, five projects, vs `reach/tsgo-r5` | **byte-identical** (re-verified for `tsgo-c2`, `tsgo-c3`, `tsgo-c4`, `tsgo-c5`) |
| 45 build configs under v3.10 | **38**, matching spike-reach §2 |
| 44 spec configs under v3.10 | **47**, matching spike-reach §2 |
| crashes in the measurement runs | **0** |

Two crashes did happen, both in the **instrumented** build only, and both were mine or
inherited, not the design: `SOUND_STATS` writes two package-level maps
(`varianceLog` in `relater.go:1609` and `synvar.go:217`, my `limitSites`) from the
checker's concurrent file walk, which Go kills with "concurrent map writes". Fixed with
one mutex (`soundoff.go` `statsNoteVariance`, `statsNoteLimitSite`). **The inherited
scratch build has this defect: any `SOUND_STATS` run can die on it.** Worth carrying
into the harness (§K.6), because a stats run that dies looks like a compiler crash.

### 0.4 The four configurations

| tag | `SOUND_EXP` (all with `SOUND_OFF=structfallback,recheckfailures`) | meaning |
|---|---|---|
| **A2** | `synvar,arrid,arridcap,noarrayvar,varhard,eoptorigin,eoptscope,vf,tuparr` | plan v3.10 as written |
| **B** | A2 minus `eoptorigin,eoptscope` | v3.10 with eOPT forced unscoped (the user's item 2 alone) |
| **U** | B plus `notrust` | the user's design as written (items 1 and 2 together) |
| **UR3** | A2 plus `notrust,notrustnm,notrusteo` | the user's design with both cooperative reducers |

**One correction to the brief's switch list.** The brief names
`eoptorigin` but not `eoptscope`. With `eoptscope` off the five projects read
115/89/2/9/10; spike-reach §2's own final column is 115/82/1/8/10, which needs both
halves. §F.6 also describes both halves (a declaration-level check and origin
following). I therefore use both for v3.10, and I flag the gap because a reader of the
brief alone would measure v3.10 12 diagnostics too high.

**Items 1 and 2 are one decision, not two.** The eOPT scoping in §F.6 *is* the trust
exemption: `eoptDeclsAreTrustBoundary` asks `soundGateApplies`. So `notrust` deletes
the origin-following half of the eOPT fix as a side effect. That is why U merges items 1
and 2, and why reducer 2 (`notrusteo`) exists at all.

---

## 1. ".d.ts target must not weaken the rules" (application section, and S1)

### 1.1 Method

Configuration B against configuration U on the same sources: the only difference is
whether a declaration file is a trust boundary. Then attribution by bisection with
`SOUND_OFF=methods` and with `notrustnm`, and classification by reading each added
diagnostic.

```
BIN=…/cost/tsgo-c2 SOUND=1 OFF=structfallback,recheckfailures \
  EXP=synvar,arrid,arridcap,noarrayvar,varhard,vf,tuparr,notrust bash five.sh cU
BIN=…/cost/tsgo-c2 SOUND=1 OFF=structfallback,recheckfailures \
  EXP=…,vf,tuparr,notrust bash pkgs.sh mU tsconfig.build.json
```

### 1.2 Per project: what removing the trust exemption costs

Pristine sources, each project's own tsconfig. Column "own" is the project's own
source; "decl" is inside a dependency or bundled declaration file.

| project | A2 (v3.10) | B | **U own** | **U decl** | U total | added by `notrust` |
|---|---|---|---|---|---|---|
| zod | 115 | 115 | 115 | 0 | **115** | **0** |
| hono | 82 | 89 | 154 | 0 | **154** | **+65** |
| fastify demo | 1 | 4 | 7 | 0 | **7** | **+3** |
| redux app | 8 | 14 | 48 | 0 | **48** | **+34** |
| zx | 10 | 11 | 14 | **72** | **86** | **+75** |
| honojs/middleware, 45 build | 38 | 60 | — | — | **73** | **+13** |
| honojs/middleware, 44 spec | 47 | 66 | 356 | 0 | **356** | **+105** (see §1.6) |
| commander | 2 | 0 | 0 | **341** | **341** | **+341** |
| preact | 486 | 490 | 499 | **410** | **909** | **+419** |
| nest | 0 | 1 | 9 | 0 | **9** | **+8** |
| class-validator | 59 | 59 | 64 | **4** | **68** | **+9** |
| types/semver | 65 | 65 | 65 | **3** | **68** | **+3** |

zod is the one project with no cost at all, because zod has no dependency it takes
values from.

preact's 486 baseline is not a v3.10 figure to trust on its own: this configuration sets
`checkJs: true`, which §D.8 retracts, and the `inferred` trust tier is not in this
build. Read preact's row as a delta only.

### 1.3 Attribution: one gate produces almost all of it

Bisection, measured:

| project | U | U with `SOUND_OFF=methods` | U with `notrustnm` | share from method contravariance |
|---|---|---|---|---|
| hono | 154 | **89** (= B exactly) | 93 | **65 of 65** |
| zx | 86 | **12** | 12 | **74 of 75** |
| inertia (spec) | 72 | — | **0** | **72 of 72** |
| commander | 341 | — | **2** | **339 of 341** |
| nest | 9 | — | **0** | **9 of 9** |
| preact | 909 | — | 491 | **418 of 419** |

So the user's sentence "trusting a library doesn't allow passing it a callback or
writable reference with an incompatible type" is not what costs. What costs is **S4
applied to library-declared method signatures**. Two root causes, both reproducible in
nine lines (`cost/probe/p1.ts`, `p2.ts`):

```ts
declare const el: HTMLElement;
const n: Node = el;              // reject under the user's rule
const et: EventTarget = el;      // reject
const cb = (e: HTMLElement) => {};
const fn: Function = cb;         // reject
```

1. **`strictBindCallApply`.** `Function` declares `apply`/`call`/`bind`, and
   `CallableFunction` re-declares them with a narrower `this`. Under contravariance no
   function value is assignable to `Function`. The elaboration says so directly:
   "Types of property 'apply' are incompatible."
2. **Derived DOM and Node.js interfaces narrow base method parameters.** `HTMLElement`
   re-declares `addEventListener` with `type: K extends keyof HTMLElementEventMap`,
   narrower than `EventTarget`'s `type: string`. Under contravariance no element is an
   `EventTarget` or a `Node`.

Two consequences worth stating as results, not as arguments:

- **The bundled standard library fails its own conformance check.** Measured on
  class-validator, which leaves `skipLibCheck` at its default:
  `lib.es5.d.ts(329,11) TS2430: Interface 'CallableFunction' incorrectly extends
  interface 'Function'`, the same for `NewableFunction` at line 366, and
  `lib.es2015.generator.d.ts(19,11)` for `Generator extends IteratorObject`. Under the
  user's rule as written, `lib.es5.d.ts` is not a valid program.
- **Every class decorator fails.** nest's 9 diagnostics on a 79-line starter are all
  `TS1238`/`TS1270`: `ClassDecorator` takes `TFunction extends Function`, and
  `typeof AppController` is no longer assignable to `Function`. That is NestJS, TypeORM,
  Angular, MobX and class-validator's own decorator surface.

### 1.4 Classification of the additions that are not method variance

With both reducers (UR3), the five projects add **7** diagnostics over v3.10, and every
one is readable:

| class | count | sites |
|---|---|---|
| **(a)** real mutability the library's own declaration exposes, fixable by `readonly` | **3** | redux 2 × `classnames(...args: ArgumentArray)`, where `interface ArgumentArray extends Array<Argument>` and classnames only reads (the package already ships `ReadonlyArgumentArray`); zx 1 × `zurk`'s `buildCmd(quote, pieces, args: any[])`, which only interpolates `args` |
| **(b)** real unsoundness, the library can write | **1** | hono `src/jsx/context.ts:93`, `store.set(ctx, values)` puts a `T[]` into a `WeakMap<…, unknown[]>`; a later reader holds `unknown[]` and may push. §B.6 already plans to catch this through the `Map`/`Set` overlay, so the user's rule reaches it sooner, not differently |
| **(c)** other | **3** | hono 2 × `Array.prototype.map.call(new Uint8Array(…), …)`, where `Array.prototype`'s own `array: any[]` meets a borrowed `this` (consumer fix: `Array.from`); hono 1 × its own `[T, ParamIndexMap] & [T, Params]` intersection |

**The two classnames sites are a false positive by the design's own freshness rule.** A
rest parameter's array is created by the call; the caller cannot alias it. §B.3's
alias-count rule would exempt it, but the tuple the checker synthesises for rest
arguments does not carry `ObjectFlagsArrayLiteral` (spike-sixth §2 names this same
gap). Fixing it is a freshness fix, not a trust-tier fix, and it removes 2 of the 7.

### 1.5 How much `readonly` in the lib overlay would fix

Counted over the bundled libs (`tsc/internal/bundled/libs`) and the projects'
`node_modules`:

| surface | count |
|---|---|
| bundled libs: parameter positions with a mutable array type | **401** |
| … lines carrying one, by lib | lib.dom 92, lib.webworker 68, lib.es5 67, lib.es2015.core 22, others 28 |
| bundled libs: `: Function` parameters | **13** |
| lib.dom.d.ts: interfaces re-declaring `addEventListener<K extends keyof …>` | **233** |
| lib.dom.d.ts: the same for `removeEventListener` | **232** |
| per project, `node_modules` lines declaring a mutable array parameter | zod 1,653 · hono 3,226 · fastify 1,354 · redux 1,230 · zx 1,894 |

**The answer to the question as asked: `readonly` fixes 3 of the 177 diagnostics the
user's rule adds to the five projects.** The remaining 174 are method-signature
variance. No `readonly` annotation changes them. They need 465 signature positions in
lib.dom rewritten so a derived interface does not narrow a base method parameter, plus
`CallableFunction`/`NewableFunction` restructured, plus `ClassDecorator` re-typed off
`Function`. That is a redesign of lib.d.ts, not an overlay, and the DOM half is
generated from Web IDL, so it is upstream of TypeScript as well.

### 1.6 One package completes only under the user's rule, and it is the plan's open timeout

**Found while checking exit codes, not looked for.** `zod-openapi`'s **spec**
configuration is the plan's one open performance blocker (spike-reach §5, §K.1's open
research item). Measured, reproduced twice, `timeout -s KILL`, fresh buildinfo:

| configuration | exit | wall | RSS | diagnostics |
|---|---|---|---|---|
| v3.10 (A2) | **137, killed** | 300 s and 120 s | — | 0 reported |
| B (eOPT unscoped) | 137, killed | 60 s | — | 0 reported |
| **U (user's rule)** | **2** | **0.47 s** | **208 MB** | **185** |
| U with `SOUND_OFF=methods` | 137, killed | 60 s | — | 0 |
| UR2 / UR3 (with the method carve-out) | 137, killed | 300 s | — | 0 |

So **the method-bivariance gate applied to `.d.ts`-declared methods is the only thing
measured that makes this package complete.** The mechanism is not that the work got
cheaper: `ZodObject → ZodType` is now rejected at the boundary, so hono's route-type
accumulation — the 1.57 million work-cap exhaustions spike-reach §5 traced — never runs.

Two consequences:

1. **spike-reach §5's own conclusion needs a correction.** It states "Nothing that
   changes when a sound gate applies can reach it, because at those sites no sound gate
   applies." A sound gate does reach it, from the other direction: by failing the input
   before the expensive accumulation starts.
2. **This is not a fix a maintainer can use.** The package completes by reporting 185
   diagnostics instead of 0. For a green build it is worse, not better. But it locates
   the cost precisely, and it means the timeout is a property of *accepting* zod's
   generics through hono's route accumulation, not of the checker's cap alone.

**Effect on the numbers in this review.** Under A2, B, UR2 and UR3 this configuration
is killed and contributes 0, so the 44-spec totals of 47, 66, 47 and 48 are over 44
completing configurations with one timeout each. Under U it contributes 185 of the 356.
Compared over the 44 configurations that complete in both, the user's rule adds **+105**,
not +290.

### 1.7 Verdict, item 1

**Adopt the user's rule with the two reducers (UR3), not as written.**

- Adopt: the value-flow relation and the array/property gates apply regardless of the
  target's file. Measured cost with the reducers: **+7 on the five projects, +2 on the 45
  build configs, +1 on the spec configurations, +5 on preact, 0 elsewhere — 15 in
  total.** It buys 1 real unsoundness finding (hono's `WeakMap`), 3 real library
  mutability findings, and it deletes a whole class of "a `.d.ts` hides the gate" holes
  at a price the corpus can pay.
- Keep the trust boundary for **S4 method bivariance**. Measured reason, per project
  rather than as one sum (§1.3): the carve-out removes 65 of hono's 65, 74 of zx's 75,
  339 of commander's 341, all 9 of nest's, all 72 of inertia's, 418 of preact's 419, 32
  of redux's 34, and all of class-validator's, semver's and fastify's. What survives the
  carve-out is the 15 above. Two results settle it: `lib.es5.d.ts` fails its own
  conformance check (`CallableFunction extends Function`), and every class decorator in
  the corpus fails.
- Keep the trust boundary for the **eOPT origin** (see §2).
- **State the one argument against this verdict, because it is measured:** the same S4
  gate is what makes `zod-openapi`'s spec configuration finish at all (§1.6). The
  carve-out keeps that timeout. That is a reason to fix the timeout at its own cause —
  hono's route-type accumulation, which spike-reach §5 already traced — not a reason to
  accept 1,200 diagnostics.

---

## 2. Forced `exactOptionalPropertyTypes`, unscoped

### 2.1 Method

Configuration A2 (scoped, both halves) against B (forced, unscoped) against eOPT off
entirely (`SOUND_OFF=…,eopt`), on the same sources.

### 2.2 Numbers

| project | eOPT off | A2 scoped | B unscoped | caused by eOPT, **target sound-compiled** | caused by eOPT, **target `.d.ts`** |
|---|---|---|---|---|---|
| zod | 39 | 115 | 115 | **76** | **0** |
| hono | 40 | 82 | 89 | **42** | **+7** |
| fastify demo | 1 | 1 | 4 | 0 | **+3** |
| redux app | 8 | 8 | 14 | 0 | **+6** |
| zx | 6 | 10 | 11 | **4** | **+1** |
| **five total** | 94 | 216 | 233 | **122** | **+17** |
| 45 build configs | — | 38 | 60 | — | **+22** |
| 44 spec configs (both designs time out on `zod-openapi`) | — | 47 | 66 | — | **+19** |
| commander | — | 2 | 0 | — | **−2** |
| preact | — | 486 | 490 | — | **+4** |
| nest | — | 0 | 1 | — | **+1** |
| class-validator | — | 59 | 59 | — | **0** |
| types/semver | — | 65 | 65 | — | **0** |

### 2.3 Classification: consumer-fixable or not

- **Fixable where the code is (122 on the five).** Every one has its target property
  declared in sound-compiled source: zod 76, hono 42, zx 4. These are the codemod's
  population (`x?: T` → `x?: T | undefined`), and §F.6 already measures the codemod at
  zod 117 → 46 and hono 125 → 102. This half is not affected by the scoping decision at
  all, and the user's rule and v3.10 agree about it.
- **Not fixable by the consumer (+58 across the corpus: 17 on the five, 22 build, 19
  spec).** The target property is declared in a dependency's `.d.ts`. redux's 5
  `TS2375` against mswjs's `StringQuery.equals`, redux's `TS18048` through
  `@reduxjs/toolkit`'s `Required<Pick<…>>`, zx's `TS2379` against `zurk`'s
  `Partial<Omit<TSpawnCtxNormalized, "child">>`. The consumer can add a cast or widen
  its own local, both of which lose information; the real fix is the dependency writing
  `equals?: string | undefined`.
- **v3.10's own scoping is not free either.** commander goes 0 → 2 *because of* the
  scoping. Bisected: the **declaration-level half** (`eoptscope`) reports 2 `TS2420`
  inside `@tsd/typescript`'s declaration file that the unscoped rule never reaches;
  origin-following alone reports 0. Small, and worth naming rather than presenting the
  scoping as purely subtractive.
- **Round 1 figures stand.** §F.6's 142 of 231 (61 percent) and preact's 29 eOPT
  diagnostics, 23 against preact's own hand-written `.d.ts`, are consistent with what I
  measure here: the unscoped rule's cost is concentrated in targets the consumer does
  not own.

### 2.4 `skipLibCheck`, measured

The brief asks whether `skipLibCheck` as configured hides or shows the lib-internal
diagnostics under the user's rule. Measured, per project:

| project | `skipLibCheck` | lib-internal diagnostics under U |
|---|---|---|
| zod, hono, redux app | `true` | **hidden**, 0 of the total |
| zx | not set (false) | **shown**, 72 of 86 |
| fastify demo | not set (false) | shown, 0 (no dependency `.d.ts` fails) |
| commander | `false`, deliberately | **shown**, 341 of 341 |
| preact | `false`, deliberately | **shown**, 410 of 909 |
| class-validator, types/semver | not set (false) | **shown**, 4 and 3, inside the **bundled** lib |

So the user's rule makes `skipLibCheck` load-bearing for whether a project can build at
all, and the two projects that set it `false` on purpose (§D.8) are exactly the two that
pay most. §D.8's retraction of forcing `skipLibCheck: false` is therefore not enough on
its own under the user's rule: the rule has to exempt declaration-file-internal
conformance explicitly, or those projects must turn `skipLibCheck` on and lose the check
they wanted.

### 2.5 Verdict, item 2

**Keep v3.10's rule (scoped by the target property's own declaration, both halves).**
Measured reason: unscoped forcing adds 58 diagnostics across the corpus whose target
declaration the consumer does not own, and removes zero real findings — redux's eight is
byte-identical to eOPT off (spike-reach §2). The user's own "compatible types and
mutation descriptions" is the right long-term answer and is exactly what the codemod
does for the 122 own-source diagnostics; it does not work for the 58 until the
dependencies ship it.

---

## 3. S9: properties hidden by a type, in spread

### 3.1 Method

Parse-only census over all eleven projects with the TypeScript parser
(`cost/census.ts`, 906 files, 164,141 lines, `node --experimental-strip-types`). For
each object literal containing a spread: find the last spread operand, decide whether it
is a fresh literal, and whether an earlier operand contributes keys. No gate implements
S9, so the diagnostic count is an estimate from this census plus reading.

"Fresh" counts an object literal, a parenthesised or `as`-wrapped one, a conditional
whose branches are all literals (`...(cond ? {a} : {})`) and `...(cond && {a})`.

### 3.2 Census

| project | literals with a spread | exempt | **candidates** | keys then spread | spread then spread | candidates in a typed position |
|---|---|---|---|---|---|---|
| zod | 118 | 50 | **68** | 62 | 6 | 68 |
| hono | 100 | 64 | **36** | 23 | 13 | 29 |
| honojs/middleware | 93 | 68 | **25** | 16 | 9 | 18 |
| redux app | 7 | 5 | **2** | 1 | 1 | 1 |
| fastify demo | 3 | 3 | 0 | 0 | 0 | 0 |
| zx | 4 | 4 | 0 | 0 | 0 | 0 |
| class-validator | 1 | 1 | 0 | 0 | 0 | 0 |
| commander, preact, nest, types/semver | 0 | 0 | 0 | 0 | 0 | 0 |
| **total** | **326** | **195** | **131** | **102** | **29** | **116** |

commander's and preact's own source is JavaScript, which this census skips; their
TypeScript is declarations and tests only. Their real S9 exposure is unmeasured.

### 3.3 Which idioms are affected, and which are not

- **Not affected: `{...state, x}`,** the Redux reducer idiom. The last operand is an
  explicit key, which is exact by construction, so nothing earlier can be hidden. This
  is why redux app has 2 candidates in 7 spreads. Worth stating plainly, because the
  reducer idiom is the first thing a reader fears for.
- **Not affected: `{...(cond ? {protocol} : {}), ...options}`** only when the *last*
  operand is fresh. hono's conditional spreads are usually not last, so they stay
  candidates. The fresh-conditional rule moves the corpus from 138 candidates to 131.
- **Affected: `{key: value, ...opts}`,** 102 of the 131. Real examples:
  `{ kind: "email", ...errorUtil.errToObj(message) }` (zod, ×many),
  `{ code: ZodIssueCode.custom, ...getIssueProperties(val) }` (zod),
  `{ loader, ...transpilerOptions }` (honojs esbuild-transpiler),
  `{ user, ...session }` (honojs auth-js),
  `{ typeName: ZodFirstPartyTypeKind.ZodBranded, type: this, ...processCreateParams(this._def) }` (zod).
- **Affected: `{...defaults, ...opts}`,** 29 of the 131, including
  `{ ...args?.header, ...(typeof opt?.headers === 'function' ? await opt.headers() : opt?.headers) }`
  (hono client) and `{ ...headers, ...customConfig.headers }` (redux app).

### 3.4 Estimate

**116 diagnostics**, the candidates in a return, call-argument or annotated position,
where the earlier key becoming `unknown` fails immediately against the declared target:
zod 68, hono 29, honojs 18, redux 1. The other 15 candidates flow into inferred types
and surface later or not at all.

zod's 68 are the expensive ones and they are not one-line fixes: they construct
`ZodIssue` values, and a `code` field of type `unknown` does not select a member of the
discriminated union, so the issue type collapses at every consumer of it.

### 3.5 Cooperative cost reducer, and the re-estimate

1. **Fresh-literal exemption** (already in the user's rule text): removes the 195
   exempt sites from consideration and 7 more with the fresh-conditional reading.
2. **Exact types for parameters that are spread.** `function withDefaults(o: exact {count?: number})`
   makes the operand's key set statically complete, so nothing is hidden. An exact
   *parameter* type only reaches a spread operand that is a parameter. Counted over the
   131 candidates, by the kind of the last spread operand:

   | last spread operand | count | reached by an exact parameter type? |
   |---|---|---|
   | a call result (`...errorUtil.errToObj(message)`) | **67** | no — needs an exact **return** type, which the design does not name |
   | a plain identifier (a parameter or a local) | **51** | yes, where the identifier is a parameter |
   | a property access (`...customConfig.headers`) | **10** | no — needs the declaring property to be exact |
   | other | **3** | no |

   zod is the whole problem: 62 of its 68 candidates are call results.

3. Re-estimate with both reducers: **131 → 80**, and 62 of the 80 are zod's, unreachable
   by either reducer the design names.

### 3.6 Verdict, item 3

**Adopt with the reducer, and not in Phase 1.** S9 is the one user rule whose cost is
large, real, concentrated in one project, and not removable by the reducers the design
names. Exact types need public syntax, which the user's own text lists as undecided; an
exact-return form is needed as well and is not listed. Shipping S9 before exact types
exist means 116 diagnostics with no expressible fix.

---

## 4. S7: hidden optional parameters

### 4.1 Method

Census (same script) plus reading. No gate implements S7. Two populations matter: a
declaration whose written type is a function type, and the value it is initialised from.
An inline function's arity is visible at the site, so only a non-inline initialiser can
hide a parameter.

### 4.2 Census

| population | count |
|---|---|
| declaration sites with a written function type | **511** |
| … whose written type has arity 0 or 1 (the "shorter type" shape) | **426** |
| … initialised from a non-inline value (the only shape that can hide a parameter) | **10** |
| functions with an optional, default or rest parameter | **818** |
| … exported, so they can cross a boundary | **271** |
| variable declarations annotated with a function type and initialised from a bare identifier | **0** |

Per project the 10 are: zod 1, hono 6, honojs/middleware 3.

### 4.3 Reading the 10

The ten non-inline initialisers, by project: zod 1, hono 6, honojs/middleware 3.

```
zod/ZodError.ts:221       mapper: (issue: ZodIssue) => any = _mapper || function (issue) {…}
hono/jsx/base.ts:439      propsAreEqual: (prev: Readonly<T>, next: Readonly<T>) => boolean = shallowEqual
hono/jsx/streaming.ts:159 onError: (e: unknown) => string | void = console.trace
hono/utils/url.ts:320     getQueryParam: (url: string, key?: string) => … = _getQueryParam
honojs/inertia:247        merge: <T>(data: T, options?: MergeOptions) => T = buildMerge('append')
```

One further site is annotated with a function type and initialised with an *inline*
function that has rest parameters, `hono/utils/url.ts:171`,
`mergePath: (...paths: string[]) => string = (base, sub, ...rest) => …`. The
implementation arity is visible at the site, so S7 has nothing to hide there.

None of the ten widens a shorter type into a longer one. Every one either matches arity
or gives the target *more* parameters than the source needs, which is the safe
direction. `console.trace(...data: any[])` assigned to `(e: unknown) => string | void`
is the only mismatch, and it is source-accepts-more, which S7 permits.

### 4.4 Estimate under the two candidate rules

| rule | estimated diagnostics on the corpus |
|---|---|
| reject the widening assignment (`h: (s: string) => string = g`, where `g: () => string`) | **0** |
| reject the lengthening assignment of an unknown-provenance function value | **0 of 10 candidate sites** |

### 4.5 Verdict, item 4

**Adopt as is, rule (i) — reject the widening assignment.** Zero measured diagnostics on
the corpus. The cost is not diagnostics; it is representation: the checker must carry an
implementation arity beside the declared arity on every function type, and propagate it
through inference, unions and mapped types. That is a type-representation change with
no diagnostic payoff visible in this corpus, so it earns a place in the design and a low
place in the phase order.

---

## 5. S11: per-overload implementation checks

### 5.1 Method

Census of overload sets (sibling declarations sharing a name with two or more
body-less signatures), with each set's signature return types and its implementation's
return type. Then reading.

### 5.2 Census

| population | count |
|---|---|
| overload sets | **70** |
| overload signatures in them | **160** |
| sets with an implementation, in sound-compiled source | **32** |
| … declaring two or more **distinct** return types (a per-overload check can fail) | **17** |
| … declaring one return type (the existing combined check is already equivalent) | **15** |
| sets declared only in a `.d.ts` (the user also requires the declaration-side check) | **38** |
| … declaring two or more distinct return types | **22** |

By project: zod 12 sets, commander 23 (all `.d.ts`), preact 12 (all `.d.ts`),
class-validator 10, hono 6, types/semver 3 (all `.d.ts`), zx 2, honojs 2.

### 5.3 Reading the 17 at-risk implementations

Certain failures, read from the source:

| site | why it fails a per-overload return check |
|---|---|
| hono `request.ts:91` `param`, 4 signatures | implementation declares `unknown`. The overloads promise `string`, `string \| undefined`, and `Simplify<UnionToIntersection<…>>`. `unknown` satisfies none |
| hono `request.ts:145` `query`, `:164` `queries`, `:182` `header` | implementation return inferred from `getQueryParam(this.url, key)`, which is `string \| undefined \| Record<string, string>`. The 1-argument overload promises `string \| undefined` |
| zod `ZodError.ts:299` `flatten` | implementation declares `any`, which S1 bans independently |
| zod `types.ts:4022` `create`, 4 signatures, 3 distinct returns | one body, three promises |
| honojs `zod-validator:84` `zValidatorFunction` | implementation returns a union of two middleware handler types; each overload promises one |

Likely-pass, needing a check rather than a rewrite: zod `refine`, `refinement`,
`superRefine`, `partial`, `required`, `createZodEnum`, `format`; hono `useRef`; honojs
`route`.

**6 of the 17 cannot pass without restructuring**: hono `param`, `query`, `queries`,
`header`, zod `flatten` and `create`. One body serves several promises, and the body has
no per-overload flow. The fix is either an implementation per overload (a real
refactor of a hot public API) or a cast at each return, which S1 bans.

### 5.4 Verdict, item 5

**Adopt as is for the implementation side.** The population is small and bounded: 32
sets in 164k lines, 17 needing work, 6 needing a real refactor. The rule is correct and
the cost is concentrated in a handful of public APIs whose authors can see it.

**Defer the declaration-side overlap check.** 22 of the 38 declaration-only sets would
be subject to it, and every one of them lives in a dependency (commander, preact,
types/semver), so a consumer cannot act on the diagnostic. It belongs behind the same
trust boundary as §1's verdict.

---

## 6. S12: failure instead of assumption at a recursion limit

### 6.1 Method

Instrumented the scratch build. At each outermost check (`checkTypeRelatedToEx`) record
which recursion limit, if any, answered `TernaryMaybe` inside it, then count the checks
whose overall answer was **not** False. Three limits exist and they are different
things:

| limit | site | what it means |
|---|---|---|
| co-recursion assumption | `relater.go` `maybeKeysSet.Has(id)` | "these two types are already being compared, assume related" |
| `isDeeplyNestedType` | the `expandingFlags == Both` branch | "both sides are deeply nested generic instantiations, assume equal and infinitely expanding" |
| 100-frame backstop | `len(r.sourceStack) == 100` | runaway recursion the previous check missed |

Plus `TS2589`/`TS2859`, the complexity overflow, which is **already an error today**.

### 6.2 Numbers, under the v3.10 configuration

| project | accepted with a limit inside | `isDeeplyNestedType` | 100-frame | co-recursion | at a source site | TS2589/TS2859 |
|---|---|---|---|---|---|---|
| zod | 34 | **0** | 0 | 34 | 5 | **0** |
| hono | 100 | **4** | 0 | 96 | 2 | **0** |
| fastify demo | 123 | **0** | 0 | 123 | 0 | **0** |
| redux app | 193 | **12** | 0 | 193 | 0 | **0** |
| zx | 93 | **4** | 0 | 89 | 34 | **0** |
| 45 packages | 165 | **4** (3 packages) | 0 | 165 | 2 | **0** |

The columns overlap: one check can hit two limits. `limitRejected` (a limit fired and
the answer was False anyway, so nothing changes) is 27/21/156/81/25 on the five.

### 6.3 Estimate, by reading of S12

- **Resource limits only** (the user's own words: "if checking exceeds its time or
  memory limit, report failure"): **0 new failures in the whole corpus.** `TS2589` never
  fires here and it is already an error. This half of S12 is satisfied today.
- **Plus `isDeeplyNestedType`:** 20 accepted checks on the five projects and 4 on the
  monorepo, so **3 of 5 projects and 3 of 45 packages** would newly fail at least one
  check. None of those 24 carries an error node — they are all on the query path — so I
  cannot name the source line the diagnostic would land on. That is a real gap in this
  estimate and I state it rather than guess.
- **Plus the co-recursion assumption:** every project I instrumented (the five, plus all
  45 packages), 34 to 193 checks each, so **every one of them fails**. This reading is
  self-contradictory. The user's own S12 example
  requires `Chain<number>` to be assignable to `Chain<number>`, and that acceptance *is*
  the co-recursion assumption: without it the comparison does not terminate. So S12
  cannot mean this, and the rule text should say which limits it covers.

### 6.4 Verdict, item 6

**Adopt the resource-limit half as is** (cost 0, already an error). **Adopt the
`isDeeplyNestedType` half only with an annotation escape**, because it fails 3 of 5
projects with no diagnostic location to point at. **Reject the widest reading
explicitly in the rule text**, and say that the co-recursion assumption stays, with the
user's own `Chain<T>` example as the reason.

---

## 7. Dropping typed exceptions

### 7.1 What the corpus contains

| project | `throw` sites | `catch` blocks | typed `catch` clauses |
|---|---|---|---|
| hono | 376 | 98 | 0 |
| honojs/middleware | 264 | 51 | 4 |
| zod | 38 | 109 | 8 |
| commander | 31 | 1 | 0 |
| zx | 27 | 11 | 0 |
| class-validator | 4 | 3 | 0 |
| fastify demo | 3 | 4 | 0 |
| redux app | 2 | 2 | 1 |
| preact | 1 | 6 | 0 |
| types/semver | 1 | 0 | 0 |
| nest | 0 | 0 | 0 |
| **total** | **747** | **285** | **13** |

Counted by grep over each project's source, including tests, so these are above §H.1's
own figures for hono (150 throws, 68 catches), which exclude tests.

### 7.2 What §H would have cost

From §H and §H.1-H.3, all of it Phase 3:

- A second type parameter on `Promise`, which §H.2 calls "the riskiest single item in
  the whole plan": the most-used generic in the language, interacting with declaration
  merging.
- Throws-polymorphism on higher-order signatures. §H.1 is explicit that without it every
  hono handler's inferred throws set collapses to `unknown` at the first higher-order
  call, so hono, the project with 376 throw sites, gets no value from the feature until
  this lands.
- An annotation pass over lib.d.ts. §H.3 rule 6 names a first slice (`DOMException`,
  `JSON.parse`/`stringify`, `decodeURIComponent` family, `BigInt(string)`, `new URL`,
  DOM methods whose MDN entry names a `DOMException`) out of about 4,262 signatures.
  Everything else defaults to `unknown`.
- Hand annotation of every recursive function's throws clause (§H.3 rule 2, no solver).

### 7.3 What dropping it saves and costs

**Saves:** the whole Phase 3 exceptions item, the `Promise<T, E>` risk, the lib
annotation pass, and the throws-polymorphism work that §H.1 makes a precondition for
usefulness.

**Costs, measured: nothing in this corpus.** `--sound` already forces the strict family,
which includes `useUnknownInCatchVariables`, so every catch variable is `unknown`
already, and only 13 of 285 catch clauses annotate their variable at all. The corpus
gains no checking from §H that it does not already have.

**Verdict, item 7: agree with dropping it.** It removes the largest single Phase 3 item
at zero measured cost, and the user's own text keeps the honest limit ("sound code can
still throw"). The one thing to keep from §H is the `using`/`await using` disposable
work in §H.4, which is a gate, not exception machinery, and does not travel with this
decision.

---

## 8. Combined table: total-to-green per project

Pristine sources, each project's own tsconfig, measured. "User as written" is
configuration U; "user + reducers" is UR3 (method bivariance and the eOPT origin keep
the trust boundary; everything else applies regardless of the target's file).

| project | v3.10 | user as written | user + reducers |
|---|---|---|---|
| zod | 115 | 115 | **115** |
| hono | 82 | 154 | **86** |
| fastify demo | 1 | 7 | **1** |
| redux app | 8 | 48 | **10** |
| zx | 10 | 86 | **11** |
| honojs/middleware, 45 build configs | 38 | 73 | **40** |
| honojs/middleware, 44 spec configs | 47 † | 356 | **48 †** |
| commander | 2 | 341 | **2** |
| preact | 486 | 909 | **491** |
| nest | 0 | 9 | **0** |
| class-validator | 59 | 68 | **59** |
| types/semver | 65 | 68 | **65** |
| **total** | **913** | **2,234** | **928** |

† `zod-openapi`'s spec configuration is killed at the timeout under v3.10 and under the
reducers, so it contributes 0 to those two columns; under the user's rule it completes
in 0.47 s and contributes 185 of the 356 (§1.6).

Read the totals as an order of magnitude, not a sum of comparable things: preact's 486
carries a `checkJs` configuration §D.8 retracts, and zod's 115 is a pre-codemod number
(§F.6's codemod takes it to 46). The columns are comparable to each other, because every
column is the same sources under the same binary.

Rules no build implements, so estimates, added on top of any column:

| rule | estimated additional diagnostics |
|---|---|
| S9 spread | **116** (zod 68, hono 29, honojs 18, redux 1); 80 candidates survive the exact-parameter reducer, 62 of them zod's |
| S11 per-overload | **17 sets** need work, 6 need a refactor |
| S7 arity | **0** |
| S12 recursion limits | **0** under the resource-limit reading; 3 of 5 projects fail under the `isDeeplyNestedType` reading |

### Timing

Median of three, fresh buildinfo per run:

| configuration | hono wall | hono RSS | zod-openapi spec |
|---|---|---|---|
| v3.10 (A2) | 0.43 s | 132 MB | killed at the timeout |
| user as written (U) | 0.44 s | 128 MB | **0.47 s, 208 MB** |
| user + reducers (UR3) | 0.48 s | 140 MB | killed at the timeout |

On the whole corpus the user's rule is not a performance question: every individual run
sits inside v3.10's own range (hono 0.36-0.51 s, 112-184 MB across all four
configurations), and the 45 build configurations are unchanged in wall time. The only
material difference is `zod-openapi`'s spec configuration, and it goes the other way
(§1.6).

---

## 9. What I could not verify, and blockers

1. **Timing for the four configurations on the other nine projects.** I have
   median-of-three for hono and for `zod-openapi`'s spec configuration only. The rest are
   single runs, all inside v3.10's range. Nothing in this review depends on it.
2. **The source line for S12's `isDeeplyNestedType` failures.** All 24 accepted checks
   are on the query path with no error node. The counter proves they exist and that they
   are accepted; it cannot say which expression would report.
3. **S9 and S7 for commander and preact.** Their own source is JavaScript, which the
   census skips. Their TypeScript is declarations and tests.
4. **S9, S7, S11, S12 diagnostics are estimates.** No gate implements any of these four
   rules, so their numbers come from an AST census plus reading, not from a compiler run.
   Items 1, 2 and 6's *counters* are measured.
5. **The `notrust` switch is one line in `soundGateApplies`,** so it removes the trust
   exemption from every gate keyed on a target declaration at once, including
   declaration-file-internal conformance where `skipLibCheck` is off. I separated those
   by the reported file rather than by suppressing them in the checker. A production
   implementation of the user's rule would have to decide that explicitly, and §2.4
   shows it is not a detail: it is 341 of commander's 341.
6. **The stats build in `scratchpad/reach/tsc` and its ancestors can die** on
   "concurrent map writes" under `SOUND_STATS`. My copy is fixed; theirs is not.

### The three choices with the largest cost

| rank | choice | measured cost |
|---|---|---|
| 1 | ".d.ts target must not weaken the rules", through **S4 method bivariance** | **+1,075** diagnostics over the configurations that complete under both designs, **+1,260** counting `zod-openapi`'s spec configuration, which completes only under the user's rule. The carve-out leaves 15 of them. `lib.es5.d.ts` fails its own conformance check; every class decorator in the corpus fails |
| 2 | **S9** hidden-property spread | **+116** estimated, 62 of them in zod and not reachable by the reducers the design names |
| 3 | forced **eOPT** without scoping | **+58** measured, every one against a target declaration the consumer does not own |

### Verdict summary

| item | verdict |
|---|---|
| 1. `.d.ts` must not weaken the rules | **adopt with the reducers**: apply value flow and the array/property gates regardless of the target's file; keep the trust boundary for S4 method bivariance and for the eOPT origin. 15 added diagnostics across the eleven projects, against 1,075 as written |
| 2. eOPT forced unscoped | **keep v3.10's rule.** Unscoped forcing adds 58 unfixable diagnostics and removes no finding |
| 3. S9 spread | **adopt with the reducer, after exact types exist.** Needs an exact *return* form the design does not yet name |
| 4. S7 arity | **adopt as is**, rule (i). Zero measured diagnostics |
| 5. S11 overloads | **adopt as is** for implementations (17 of 32 sets need work). **Defer** the declaration-side overlap check behind the trust boundary |
| 6. S12 recursion limits | **adopt the resource-limit half as is** (cost 0). Gate the `isDeeplyNestedType` half behind an annotation escape. Say in the rule text that the co-recursion assumption stays, because the user's own `Chain<T>` example needs it |
| 7. drop typed exceptions | **agree.** Removes the largest Phase 3 item at zero measured cost |
