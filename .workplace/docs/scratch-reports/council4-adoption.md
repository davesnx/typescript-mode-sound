# Council v4 — adoption from both sides

Judging plan v3.2 against the bar: *sound is actually something realistic
across the board in TypeScript*. Angle: what a library maintainer and an
application team actually do, with what tooling.

Everything below was measured with the instrumented R1-R4 build
(`scratchpad/perf/tsgo-b2`) against the five dogfood checkouts. Scripts and
raw output are under `scratchpad/c4a/`. No repository file was modified; the
two library source trees I edited are private copies under
`scratchpad/c4a/work/`.

---

## 0. A measurement hazard that invalidates part of the existing record

**Finding.** The prototype's `SOUND_OFF`/`SOUND_EXP` bisection switches are
environment variables. They are not part of the `tsbuildinfo` option
fingerprint. On a `composite` or `incremental` project the compiler therefore
treats a run with different gates as up to date and **replays the previous
configuration's diagnostics**.

`scratchpad/c4a/plumb/envmask.sh`, hono, one fixed buildinfo path:

| step | command | diagnostics |
|---|---|---|
| 1 | fresh buildinfo, `SOUND_OFF=all` | 0 |
| 2 | same buildinfo, `SOUND_OFF` unset | **0** (wrong) |
| 3 | fresh buildinfo, `SOUND_OFF` unset | **86** |
| 4 | same buildinfo, a real option changed (`--skipLibCheck false`) | 86 (correct) |

A real compiler option invalidates correctly (step 4). Only the env switches
are invisible. hono is the one dogfood project with `composite: true`, so hono
is the one project affected.

**Consequence.** `perf-design.md` §7 unknown 1 ("hono does not reproduce…58
with 0 from either gate") is this artifact, not a change in the code. With a
fresh buildinfo per configuration, hono as shipped reproduces **ledger 05's 86
exactly**, and under R1-R4 the array and method gates together account for 54
of its 112 diagnostics, not 0 (§1.2). The sub-flag ledger in
`perf-design.md` §6 rests on the contaminated hono row and needs revising
(§1.2 below).

**Required plan change.** The dogfood harness (§K.1 item 11, §K.6) must pass
`--tsBuildInfoFile` to a fresh per-configuration path, or the CI check will
silently report stale counts. Add it to the harness spec.

Every number in this report was taken with `--singleThreaded` and a fresh
per-configuration buildinfo. Diagnostic counts were stable across three runs
and identical single- and multi-threaded (`scratchpad/c4a/threads.sh`).

---

## 1. Measured baseline, corrected

### 1.1 Totals

`scratchpad/c4a/matrix2.sh`, single-threaded, fresh buildinfo per row.
R1-R4 = `SOUND_OFF=structfallback,recheckfailures SOUND_EXP=varord,arrid`.

| project | lines | no `--sound` | as shipped | R1-R4 | R1-R4 wall | base wall | new TS2589/2859 |
|---|---|---|---|---|---|---|---|
| zod | 6,338 | 0 | did not finish (>300 s) | 117 | 1.26 s | 0.19 s | 0 |
| hono | 25,979 | 0 | 86 | 112 | 0.57 s | 0.60 s | 0 |
| fastify/demo | 1,534 | 0 | 7 | 4 | 0.32 s | 0.33 s | 0 |
| redux app | 1,491 | 0 | 13 | 13 | 0.31 s | 0.32 s | 0 |
| zx | 2,871 | 0 | 9 | 13 | 0.25 s | 0.27 s | 0 |

The primary acceptance gate (no new capacity diagnostics) passes on all five.
The 2x secondary gate passes on all four applications and fails on zod alone
(6.6x wall here; `perf-design.md` measured 7.6x multi-threaded). Both
findings reproduce.

**R4 is not diagnostic-neutral.** It adds 26 on hono, 27 on zod, 4 on zx, and
removes 3 on fastify. The three fastify removals, listed as unexplained in
`perf-design.md` §7, are knex query-builder cascades and one fastify
route-handler `this` mismatch: R4 fails the array comparison earlier, so the
corrupted inferred type never propagates. They were cascade false positives.

### 1.2 Per-gate attribution under R1-R4

`scratchpad/c4a/attrib2.sh`. A gate's contribution is the set difference
between the full run and the run with that gate off.

| project | total | `exactOptionalPropertyTypes` | array/tuple + R4 | method contra. | union write | `as never` | `catch any` | spread |
|---|---|---|---|---|---|---|---|---|
| zod | 117 | 86 | 32 | 0 | 0 | 1 | 0 | 1 |
| hono | 112 | 49 | 50 | 4 | 3 | 4 | 0 | 0 |
| fastify | 4 | 4 | 0 | 0 | 0 | 0 | 0 | 0 |
| redux | 13 | 6 | 6 | 0 | 0 | 0 | 1 | 0 |
| zx | 13 | 5 | 8 | 0 | 0 | 0 | 0 | 0 |

Classes overlap through cascades, so rows do not sum exactly.

**This corrects `perf-design.md` §6.** That section concludes "the method gate
produces zero diagnostics on hono, fastify-demo, redux-app and zx, and 30 on
zod which are all false positives", and therefore that the method gate is free
and finds nothing. On the uncontaminated hono run the method gate produces
**hono's four highest-value true positives** (the `EventProcessor` hierarchy,
§2.3 below, verified by writing the fix). The sub-flag recommendation in §M
question 2 still holds — put the flag on arrays, keep the method gate always
on — but the justification changes: the method gate is not a gate that finds
nothing, it is the gate that finds the one real design bug in a 26k-line
framework.

### 1.3 The trust-boundary split, by project kind

Plan §J.2 credits item 3 (`exactOptionalPropertyTypes` scoped to the target
property's own declaration) with removing 142 of 231 diagnostics. That is an
application-shaped number. Grouping each eOPT diagnostic by whether its target
type is declared in a `.d.ts` or in the project's own source:

| project | eOPT diagnostics | target in a `.d.ts`/lib (item 3 removes) | target in own source (survives) |
|---|---|---|---|
| fastify | 4 | 3 (knex, csv-stringify) | 1 |
| redux | 6 | 6 (mswjs/data) | 0 |
| zx | 5 | 2 (zurk) | 3 |
| hono | 49 | 12 (`ResponseInit`, `RequestInit`, `CloseEventInit`, `JsonWebKey`, React `RefObject`) | **37** |
| zod | 83 | 0 | **83** |

**A library owns its own declarations, so trust-boundary scoping gives it
nothing.** This is the single largest asymmetry in the plan and it is not
stated anywhere in §J. Item 3 is worth 100% to redux, 75% to fastify, 40% to
zx, 24% to hono and 0% to zod.

---

## 2. Library maintainer walk-through

### 2.1 zod: one codemod does 61% of the work

zod's 83 eOPT diagnostics concentrate in **eleven named declarations**:

| target declaration | diagnostics |
|---|---|
| `IssueData` | 37 |
| `ZodNumberCheck` | 11 |
| `ZodBigIntCheck` | 7 |
| `ZodTypeAny` | 5 |
| `Partial<ParseParams>` | 5 |
| `ZodType<T, ZodTypeDef, T>` | 2 |
| `ZodStringCheck`, `ZodDateCheck`, `ProcessedCreateParams`, `ParseContext` | 2 each |
| `KeySchema` | 1 |
| inline object literals | 7 |

All are the same shape: `{ message: string \| undefined }` flowing into
`{ message?: string }`. The documented migration is to widen the *declaration*.
I wrote that codemod (`scratchpad/c4a/cm-eopt.sh`, two `sed` passes: whole-line
optional properties, then optional members inline in a one-line object type)
and ran it on a private copy:

| zod, R1-R4 | diagnostics |
|---|---|
| unmodified | 117 |
| after the eOPT codemod (66 whole-line sites + inline members) | **46** |
| after the codemod, R4 (`arrid`) off | **19** |

`scratchpad/c4a/chk/zod-e3.lines`. No syntax errors introduced; seven
diagnostics changed code from TS2375 to TS2322 at the same locations, which is
the same underlying failure reported without the eOPT flavour.

zod's residual 46: 21 TS2344 constraint failures (`Type 'this' does not satisfy
the constraint 'ZodTypeAny'`, mapped-type shapes), 11 TS2322
(`ZodNever`/`ZodAny` into `ZodTypeAny`), 5 TS2379 (`Partial<ParseParams>`,
needs the key omitted at the call site), 4 TS2345, 2 TS2394 overload-signature
mismatches, 2 TS2352 casts, 1 `as never`.

Plan §J.5 calls zod "a research spike, not a scheduled adoption". Measured, the
first 61% is an afternoon with `sed`, and the remainder is 46 diagnostics in
one file. The real blocker is not the count, it is R4: R4 is worth 27 of the 46
and essentially all of the 6.6x slowdown.

### 2.2 hono: the plan's estimate is low by about 4x

Plan §J.3 projects hono at 11-13 under Phase 1'. I can reproduce that number
exactly — but only with `exactOptionalPropertyTypes` **and** array/tuple
invariance switched off entirely:

```
SOUND_OFF=structfallback,recheckfailures,eopt,arrays SOUND_EXP=varord
→ 13 diagnostics
```

Those 13 are: 4 method contravariance, 3 union write, 4 `as never`, 2 TS2345
on `E["headers"]`. This is ledger 05's "11 counted true" plus two. Phase 1' as
specified does not switch either option off; it scopes them. hono keeps eOPT
against its own 37 declarations and keeps array invariance against its own
array types.

Phase 1' as specified, from the measured classes:

| class | count | what Phase 1' does |
|---|---|---|
| eOPT, target in a `.d.ts`/lib | 12 | item 3 removes |
| eOPT, target in hono's own source | 37 | **stays**; the codemod is worth 23 of these (measured 112 → 89) |
| `Array.isArray` narrowing (`X & any[]`, or an `X \| X[]` union that no longer narrows) | ~21 | item 9 does not remove these on its own: the `any[]` comes from the lib signature, so the fix is the Tier A `Array.isArray` retyping, **Phase 2 item 8** |
| `[''] as StringBufferWithCallbacks` and `html.ts:82` | 5 | the freshness gap §J.3 already names; item 10 ships only the container-level half, the evolving/nested half is Phase 2 item 24 |
| `Object.keys(x) as (keyof typeof x)[]` | 2 | Phase 2 item 4 (inference) |
| `.map()` returning a fresh tuple, inferred `[T, any][]` | 5 | annotate the callback return type; mechanical |
| `Array.prototype.map.call` (lib `any[]`, TS2684) | 2 | Tier B lib fork, Phase 2 item 20 |
| genuine variance in hono's own types (`Child[]`, `HandlerData<T>`, `HtmlEscapedString[]`, `hono-base.ts:146/452`) | ~15 | real design work |
| method contravariance | 4 | real design work, verified below |
| union write | 3 | real design work |
| `as never` | 4 | become `unsafeCast` |

**Phase 1' as specified leaves hono at roughly 75-80, and about 55 after the
eOPT codemod.** Not 11-13. The gap has two causes, both structural rather than
arithmetic: R4 was measured after ledger 05 classified hono, and eOPT scoping
does nothing for a library.

### 2.3 The top ten, with the change a maintainer writes

Ranked by count. Each "verified" row was applied to a private copy and
re-measured.

| # | site(s) | count | class | the change | verified |
|---|---|---|---|---|---|
| 1 | `IssueData` and 10 more declarations (zod); 362 sites (hono) | 83 / 37 | eOPT | widen the declaration: `x?: T` → `x?: T \| undefined` | yes: zod 117→46, hono 112→89, zx 13→10 |
| 2 | `jsx/children.ts:4`, `jsx-dev-runtime.ts:22`, `jsx/context.ts:229`, `streaming.ts:97`, `jsx/base.ts:339,463`, `combine/index.ts:148`, `jwt.ts:243`, `validator.ts:132,134`, `prepared-router.ts:56`, `render.ts:539` | ~12 | `Array.isArray` yields `X & any[]` | none available in Phase 1'. Needs `Array.isArray<T>(arg): arg is readonly T[]` from the Tier A overlay | — |
| 3 | `ssg.ts:122,143,166`, `cache/index.ts:46,47`, `client/utils.ts:42`, `css/common.ts:156-159` | ~9 | an `X \| X[]` union that `Array.isArray` no longer narrows | same as #2 | — |
| 4 | `handler.ts:631,634,637,640` | 4 | method contravariance, `EventProcessor<E>` with `E` in parameter position | narrow once at the dispatch point, return a monomorphic bundle with no `E` in any parameter: a `BoundProcessor` type plus a `bindProcessor` helper, 30 lines | **yes: 112 → 108**, `scratchpad/c4a/fix-hono-eventprocessor.sh` |
| 5 | `html/index.ts:15`, `jsx/base.ts:130,178,229`, `utils/html.ts:82` | 5 | `[''] as StringBufferWithCallbacks`; a fresh literal widened through an array-and-object intersection | `Object.assign([''] as StringBuffer, { callbacks: [] })` type-checks and is honest. A double cast also passes but Phase 2 rejects it | yes, probe `scratchpad/c4a/probe/buf.ts` |
| 6 | `router.ts:159,162`, `prepared-router.ts:35,56`, `hono-base.ts:452` | 5 | `.map()` callback inferring `[T, any][]` | annotate the callback's return type | yes on the same shape in redux (§3.1) |
| 7 | `handler.ts:499,620`, `render.ts:349` | 3 | union write | restructure the response builders | — |
| 8 | `jsx/base.ts:458`, `validator.ts:162,168` | 4 | `as never` | becomes `unsafeCast` with a reason | — |
| 9 | `request.ts:486`, `serve-static/index.ts:28` | 2 | `Object.keys(x) as (keyof typeof x)[]` | a typed `keysOf` helper, or Phase 2 item 4 | — |
| 10 | `digest.ts:92`, `crypto.ts:52` | 2 | `Array.prototype.map.call` against the lib's `any[]` | rewrite as `Array.from(new Uint8Array(result), …)` | — |

Two observations from writing #4.

The obvious cheap fix does not work. Changing `getProcessor`'s return type to a
union of the four concrete processors moves all four diagnostics to four
call-site diagnostics and leaves the total at 112
(`scratchpad/c4a/chk/hono-f1.lines`). The diagnostic is a true positive and the
fix is a redesign, exactly as §J.3 says.

The fix that works **changes hono's public API**: `getProcessor` is exported and
its return type becomes a new `BoundProcessor`. A library's sound-mode fixes are
semver-major. The plan never says this, and it is the main reason a maintainer
cannot land Phase 1' in a patch release.

### 2.4 Full-plan cost per rule, from the census

`scratchpad/c4a/census2.sh` and `bang.sh`, restricted to the files each
project's own tsconfig compiles. Line counts match ledger 05 exactly.

| project | lines | `as X` | `as any` | `any` in a type position | `x!` | `x!:` | `catch (e: any)` | `Array.isArray` | `Object.*` | `readonly` | `x?:` |
|---|---|---|---|---|---|---|---|---|---|---|---|
| zod | 6,338 | 152 | 77 | 212 | 0 | 4 | 1 | 2 | 2 | 22 | 207 |
| hono | 25,979 | 582 | 72 | 254 | 16 | 9 | 0 | 58 | 52 | 33 | 1,077 |
| fastify | 1,534 | 10 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 6 |
| redux | 1,491 | 14 | 0 | 3 | 15 | 0 | 1 | 0 | 3 | 4 | 1 |
| zx | 2,871 | 51 | 3 | 68 | 10 | 9 | 0 | 3 | 11 | 2 | 71 |

Per-rule reading for the two libraries:

- **`as` assignable-only (§D.2).** hono 582 sites, zod 152. R4 already turns 14
  existing `as` casts into TS2352 errors in Phase 1' (14 of the 16
  array-related TS2352 diagnostics are R4 additions), before the Phase 2 rule
  lands. This is the plan's sequencing problem in its sharpest
  form: Phase 1' breaks casts that Phase 2's inference work (item 4) was
  supposed to fix first.
- **`any` → `unknown` (§D.1).** zod 212, hono 254. zod's concentration in one
  idiom is confirmed: 77 of 212 are `as any`, and the `ZodOptional.create(this,
  this._def) as any` family is the bulk. §D.1's warning about a permanent
  `unsafeCast` floor for this library stands.
- **`!` / `!:` (§D.4).** zod 0/4, hono 16/9. Small for libraries.
- **throws surface (§H).** zod 17 `throw` statements, hono 150, zx 27, on the
  compiled file sets. hono's middleware signatures are higher-order, so
  throws-polymorphism (§H.1) is load-bearing there, not optional.
- **Declaration conformance under property invariance (Increment 2).** Not
  re-measured here; zod now finishes under `--sound`, so council v2's +257
  figure is newly measurable and is the single largest unmeasured number in
  the plan.

### 2.5 What the maintainer gains

Nothing, for three phases. This is the core adoption problem, and it is
mechanical, not rhetorical.

`soundGateApplies` is, in full (`checker.go:14172`):

```go
return c.sound && decl != nil && !ast.GetSourceFileOfNode(decl).IsDeclarationFile
```

A library that pays the entire migration and ships `.d.ts` files gets its
guarantees discarded at every consumer boundary. That is M4, the plan knows it,
and the fix — the `checked` marker — is §K.4 Phase 3 item 6. So the reward
arrives two phases after the cost.

It is worse than that today, in a way that looks like the opposite. I built the
round trip (`scratchpad/c4a/plumb/round.sh`): a library whose exported
`adopt(pets: Animal[])` pushes into the caller's array, compiled clean under
`--sound`, emitted as `.d.ts`, consumed by a `--sound` app passing `Dog[]`.

```
consumer, --sound, library shipped as .d.ts:
    main.ts(3,7): error TS2345: Argument of type 'Dog[]' is not assignable to parameter of type 'Animal[]'.
```

The consumer **is** protected today — and for the wrong reason. Attribution
(`SOUND_OFF=arrays` → 0 diagnostics) shows it comes from the shipped array
gate reading `c.currentNode`. That is Invariant 1's violation. **Phase 1' item 8
removes this true positive**, and only the Phase 3 marker restores it.

Plan §J.2 counts those 17 diagnostics as "all array-invariance false positives
against a `.d.ts`-declared parameter". The class is mixed: whether a `.d.ts`
array parameter is a false positive depends on whether the callee mutates it,
which no `.d.ts` records. So item 8 as scheduled is a soundness *regression*
between Phase 1' and Phase 3.

### 2.6 Is the marker and exports-condition story workable?

Yes, and more of it already works than the plan assumes.

**The `sound` exports condition needs no compiler change.**
`scratchpad/c4a/plumb/setup.sh` publishes a package with

```json
"exports": { ".": {
  "sound":   { "types": "./sound.d.ts", "default": "./index.js" },
  "types":   "./plain.d.ts",
  "default": "./index.js" } }
```

and a consumer selects it with `customConditions: ["sound"]` today:

| consumer config | resolved `.d.ts` | result |
|---|---|---|
| default | `plain.d.ts` (`pick(xs: any[]): any`) | clean |
| `customConditions: ["sound"]` | `sound.d.ts` (`pick<T>(xs: readonly T[]): T \| undefined`) | `TS2322`, the precise type |

Three gaps, each small:

1. `--sound` does not add `"sound"` to the resolution conditions. A consumer
   must set `customConditions` by hand, which also requires
   `moduleResolution: node16 | nodenext | bundler`. Make `--sound` imply the
   condition.
2. `customConditions` is per project, not per package. A consumer cannot take
   the sound condition from one dependency and not another, so one
   wrong `sound` export poisons the whole build with no local opt-out.
3. The `/// <sound />` marker is not read. `--sound --declaration` emits a
   plain `.d.ts` with no marker (`scratchpad/c4a/plumb/lib/dist/index.d.ts`).

For the publish pipeline the story looks workable, with one caveat: I verified
only `tsc -d` here, not the bundlers. The marker is a leading triple-slash
comment, so `tsup` (it delegates declarations to `tsc` or `api-extractor`) and
`rollup-plugin-dts` should preserve it, and an `api-extractor` rollup needs it
re-emitted at the top of the bundle. That is an assumption to test, not a
measurement, and it is the one place where the marker could be dropped
silently in a real publish. Dual ESM/CJS is unaffected, because the condition sits
inside each `exports` branch. JSR does not use `package.json` `exports`; it
publishes TypeScript source and generates declarations, so a JSR package is
`checked` by construction if it type-checks under `--sound`, and needs no
marker at all. `--isolatedDeclarations` composes with `--sound` on my sample
with no diagnostics, and it is the right pairing: it guarantees the emitted
`.d.ts` is derivable from the source the marker is about.

---

## 3. Application team walk-through

### 3.1 redux app: two edits, then zero

13 diagnostics: 6 eOPT (5 against `@mswjs/data`'s `.d.ts`, 1 cascade), 6
array/tuple invariance false positives (`store.ts:15` TS2719 plus the
`AppDispatch` cascade into `Navbar.tsx`, `LoginPage.tsx`, `main.tsx`), 1
`catch (e: any)`.

Two fixes, applied and measured (`scratchpad/c4a/fix-redux.sh`):

```ts
// src/api/client.ts:44
- } catch (err: any) {
-   return Promise.reject(err.message ? err.message : data)
+ } catch (err: unknown) {
+   const message = err instanceof Error ? err.message : undefined
+   return Promise.reject(message ?? data)

// src/features/notifications/notificationsSlice.ts:112
- action.payload.map((notification) => ({
+ action.payload.map((notification): NotificationMetadata => ({
```

13 → 11. The remaining 11 are 5 mswjs eOPT (item 3) and 6 array/tuple false
positives (items 1 and 8). Phase 1' takes the app to **0 in about ten minutes
of edits**. §J.3's "one day" is if anything pessimistic.

### 3.2 zx: four one-line edits

13 → 9 (`scratchpad/c4a/fix-zx.sh`, about 30 minutes):

```ts
// core.ts:169   a genuine any[] leaking into a string[] field
-  args: any[]
+  args: string[]
// core.ts:739   an evolving array returned once
-  const refs = []
+  const refs: PipeAcceptor[] = []
// core.ts:889   fresh literals in a default parameter value
-  store: TSpawnStore = { stdout: [stdout], stderr: [stderr], stdall: [stdall], }
+  store: TSpawnStore = {
+    stdout: [stdout] as (string | Buffer)[],
+    stderr: [stderr] as (string | Buffer)[],
+    stdall: [stdall] as (string | Buffer)[],
+  }
```

Fixing `args: any[]` surfaced a second diagnostic one caller up
(`core.ts:208`), which is the actual source of the `any[]`. That is the rule
working as intended.

Two notes for the plan. Writing the element type out is the only
annotation-only fix at `core.ts:889`: `as TSpawnStore['stdout']` is itself
rejected under R4, because `TSpawnStoreChunks = TArrayLike<string | Buffer>`
and identity fails through the alias. And `core.ts:303` (`string[]` into
zurk's `.d.ts` parameter typed `any[]`) is a pure R4 trust-boundary false
positive that only item 8 removes.

zx's residual after Phase 1': about 5, all in zx's own code and all genuine —
3 eOPT against zx's own declarations (`ProcessOutput`, `$.timeoutSignal`,
`deps.ts`'s installer parameter), 1 `any[]`, 1 `yaml` declaration conformance.
§J.3's "zx: 0" counts only sound-gate diagnostics; the build is not green at 0.

### 3.3 fastify demo: one real bug

4 diagnostics, all eOPT. Three target `.d.ts` files (knex's `orderBy`
overloads twice, `csv-stringify`'s `columns` once) and disappear under item 3.
The fourth is the bug the plan advertises, and reading the source confirms it:

```ts
// src/routes/api/tasks/index.ts:167-170
const { userId } = request.body                                  // number | undefined
await tasksRepository.update(id, { assigned_user_id: userId ?? null })   // null in the DB
task.assigned_user_id = userId                                   // undefined in the object
```

The database write coalesces to `null`; the in-memory write does not. Phase 1'
leaves 1 diagnostic and it is a defect. About an hour to green.

### 3.4 `skipLibCheck: false` is the application blocker

§D.8 forces `skipLibCheck: false` and §K.3 item 22 schedules it. Measured cost
(`scratchpad/c4a/liblint.sh`):

| project | `--sound` | `--sound --skipLibCheck false` | new diagnostics **inside `node_modules`** | wall |
|---|---|---|---|---|
| hono | 112 | 112 | 0 | 0.71 → 0.86 s |
| zod | 117 | 117 | 0 | 1.46 → 1.55 s |
| zx | 13 | 13 | 0 | 0.25 → 0.23 s |
| fastify | 4 | 8 | 1 (`thread-stream`) | 0.34 → 1.52 s |
| redux | 13 | 22 | **14** | 0.33 → 0.81 s |

redux's 14: six in `react-router`, six in `@reduxjs/toolkit`, one in
`@mswjs/data`, one `TS2420`. All but one are caused by
`exactOptionalPropertyTypes` alone, confirmed by attribution:

```
SOUND_OFF=…,eopt  (no SOUND_EXP)  → 1 node_modules diagnostic
as built                          → 14
SOUND_OFF=all --exactOptionalPropertyTypes → 14
```

So the pair the plan forces — eOPT plus `skipLibCheck: false` — makes
**react-router and Redux Toolkit fail to compile**, in files the team cannot
edit. There is no local fix: keep `skipLibCheck: true`, patch `node_modules`,
or wait for upstream. Add 2.5-4.5x wall time on an application.

**Required plan change.** The eOPT scoping of item 3 must apply per *file*, not
only per target property, so a `declared`-tier `.d.ts` is never checked under
eOPT; and `skipLibCheck: false` must be scoped to `checked`-tier declaration
files. Both belong in the same change as item 3, in Phase 1'. Forcing
`skipLibCheck: false` globally is not adoptable for any app with a React-era
dependency tree.

### 3.5 The adoption sequence a team would follow

From the measurements, in this order:

1. **Week 0, no compiler change.** Run the strict family plus
   `exactOptionalPropertyTypes` without `--sound`. This is 4 of fastify's 4, 6
   of redux's 13, 5 of zx's 13. It needs no prototype, no codemod, and it
   surfaces the real bug in fastify.
2. **Week 1, `--sound` with the array/tuple sub-flag off.** Method
   contravariance, union write, `as never`, `catch any`, spread. Cost on the
   three applications: 1 diagnostic (redux's `catch`). Two-line fix.
3. **Week 1-2, turn array/tuple invariance on.** redux 6 (all false positives
   that Phase 1' items 1 and 8 remove), zx 8 (4 fixed by the one-line
   annotations above), fastify 0.
4. **Weeks 2-4, the `as`/`any`/`!` burn-down.** Application-scale: 10-14 `as`
   sites, 0-15 `!`, 0-3 `any` per project. Two afternoons per project at the
   measured densities.
5. **Blocked until scoped:** `skipLibCheck: false`.

Expected churn: under 20 edited lines per week per application after the
codemods, which is well inside a normal review budget. The library numbers are
an order of magnitude larger (§2).

Codemods a team needs, with the measured share of sites each fixes:

| codemod | transform | measured effect |
|---|---|---|
| eOPT declaration widening | `x?: T` → `x?: T \| undefined`, whole-line and one-line-inline forms | zod −71 of 117, hono −23 of 112, zx −3 of 13. Built: `scratchpad/c4a/cm-eopt.sh` |
| `catch (e: any)` | → `catch (e: unknown)` plus an `instanceof Error` narrowing | 1 site in redux, 1 in zod; verified |
| `.map` callback return annotation | `(x) => ({…})` → `(x): T => ({…})` where the target is an annotated array | 1 in redux, 5 in hono; verified on redux |
| explicit element type on a fresh array literal | `[x]` → `[x] as (A \| B)[]` in a default parameter or nested object | 3 in zx; verified |
| `!` → `assertDefined` | needs `assertDefined` in the sound lib first | redux 15, zx 10, hono 16, zod 0 |
| `Object.keys` cast | `Object.keys(x) as (keyof T)[]` → a typed `keysOf` helper | hono 2, redux 3, zx 11 |
| `as` triage report | not a transform: classify every `as` site into upcast / checked-downcast / inference-gap / unchecked | hono 582, zod 152, zx 51, redux 14, fastify 10 |

The first four are 30-line `sed`/`ts-morph` scripts. I wrote three of them in
about an hour, including one regex bug I had to find and fix by re-measuring
(hono went 112 → 125 before the fix, because a capture-group mixup wrote
`SSGPlugin[] | undefined[]`). That is the honest cost of "a codemod exists":
cheap to write, and it must be validated by re-running the compiler, not by
reading the diff.

---

## 4. Ecosystem plumbing

**DefinitelyTyped stays `declared`.** Correct and unavoidable: 21-37 loaded
packages per app (below), none of which will gain a sound build. The `attested`
tier is the only lever, and §K.5 rightly defers the tool.

**`sound` in `exports`.** Works today via `customConditions` (§2.6). Shape:

```json
{ "exports": { ".": {
    "sound":  { "types": "./dist/sound.d.ts", "import": "./dist/index.mjs", "require": "./dist/index.cjs" },
    "types":  "./dist/index.d.ts",
    "import": "./dist/index.mjs",
    "require": "./dist/index.cjs" } } }
```

`npm` and `pnpm` do not interpret conditions at install time, so there is
nothing to do at the package-manager layer. Bundlers ignore an unknown
condition unless configured, which is the right default: the `sound` branch
should carry the same runtime entry points, so a bundler that does select it
gets identical JS. `tsc -b` and project references work, with one bug:

| invocation | result |
|---|---|
| `tsgo -b . --sound` | `error TS5094: Compiler option '--sound' may not be used with '--build'` |
| `"sound": true` in each project's tsconfig, then `tsgo -b .` | works, gates applied |

The CLI block is wrong and should be lifted, or at minimum the message should
point at the tsconfig route, since a monorepo will reach for `tsc -b --sound`
first. Mixed monorepos work: a non-sound referenced project consumed by a sound
project still gets the gates today — again through `c.currentNode`, so item 8
will silently change this (§2.5).

`--isolatedDeclarations` composes cleanly and should arguably be *required*
for the `checked` tier, since it is what makes the emitted `.d.ts` a
mechanical function of the checked source.

**The trust report.** The plan implies a large report. The real surface is
small, because installed is not loaded (`scratchpad/c4a/deps.sh` and
`--listFiles`):

| project | installed packages shipping `.d.ts` | `.d.ts` files the compiler loads | distinct dependency packages loaded |
|---|---|---|---|
| fastify | 257 | 239 | **37** |
| redux | 89 | 607 | **24** |
| zx | 323 | 210 | **21** |
| hono | 417 | 109 | **3** |
| zod | 289 | 0 | **0** |

A per-file report would be 200-600 rows: noise. A per-package report is 21-37
rows: readable in ten seconds. Minimal format, one line per loaded package,
sorted by the number of your own imports it reaches:

```
sound: 24 dependency packages reached, 0 checked, 0 attested, 24 declared
  declared  react-router@6.22.0      41 imports   6 files   flags: -
  declared  @reduxjs/toolkit@2.2.1   33 imports  12 files   flags: any-return:4
  declared  @mswjs/data@0.16.1        9 imports   3 files   flags: condition-mismatch
  ...
  3 files in this build used unsafeCast (4 calls)  see sound-report.json
```

Rules that make it useful rather than noise: one line per package, never per
file; only non-empty flags shown; the full detail in a JSON sibling; and the
summary line is the only thing printed unless `--soundReport=verbose`. The
per-file flags §A.2 lists (`any-return`, `global-augmentation`,
`condition-mismatch`, …) belong in the JSON, aggregated to the package line.

---

## 5. Tooling the plan assumes but does not specify

| tool | scope | prerequisite for "realistic"? |
|---|---|---|
| eOPT declaration codemod | the two `sed` passes in §3.5 plus an AST version for multi-line types | **Yes.** It is 61% of zod's diagnostics and 21% of hono's. Without it, Phase 1' on a library is not a week's work |
| `catch`, `.map`-annotation, fresh-element-type codemods | ~30 lines each | No, but cheap and they close the whole application-side residual |
| `!` → `assertDefined` codemod | needs `assertDefined` shipped in the sound lib first | Yes, for Phase 2, and the lib function must land in the same release as the rule |
| `as`-site triage report | a compiler-side report, not a codemod: emit every `as` with its source and target type so a team can sort | Yes, for Phase 2. §K.3 item 4 already requires re-running the cast census before item 5 ships; that census needs to be a compiler feature, not a hand count |
| attestation tool (`stubtest`-equivalent) | v1: for each export, does it exist at runtime, is a declared function a function, does arity match. No return types, matching `mypy stubtest`'s own limit | **No.** 21-37 loaded packages per app; `declared` plus the report is enough for v1. §K.5's deferral is right |
| dogfood harness | the five projects, pinned commits, base and sound, per-project true/false breakdown — **plus a fresh `--tsBuildInfoFile` per configuration** (§0) | **Yes.** Without the buildinfo fix it reports stale counts, which is how the existing hono numbers diverged three ways |
| "explain this diagnostic" doc per code | one page per sound code with a minimal reproduction and the fix | **Yes** for TS100070/100071/100072 and for the array and method messages. Evidence: the `[''] as StringBufferWithCallbacks` failure reports *"Property 'callbacks' is missing"*, which is true but is not the rule that changed. Nothing in the message says "a mutable array's element types must now be identical". A maintainer cannot act on that without the doc |

---

## 6. Three lessons from comparable migrations, checked against the plan

**Lesson 1 — ship the codemod with the rule, never after.** `cargo fix
--edition` shipped with every Rust edition; Flow's types-first migration
shipped an annotation inserter; `pyupgrade`/`autoflake` preceded pyright
strict. The plan gets this right once and wrong twice. Right: §K.3 sequences
the inference fixes (item 4) before the `as` restriction (item 5), for exactly
this reason. Wrong: **R4 ships in Phase 1' while the two things that make its
diagnostics fixable ship in Phase 2** — the Tier A `Array.isArray` retyping
(item 8) and the freshness rule's evolving/nested half (item 24). Measured
cost of that inversion: ~21 unfixable `Array.isArray` diagnostics and 5
unfixable freshness diagnostics on hono, plus 14 existing `as` casts turned
into errors with no Phase 1' fix. Wrong again: `!` is removed in Phase 2 item
6 and `assertDefined` is added in the same item — acceptable only if both land
in one release, which the table implies but does not state.

**Lesson 2 — per-file or per-directory levels, not one global switch.**
Sorbet's `# typed: false/true/strict/strong` sigils and pyright's
per-directory `strict` lists are what made those migrations incremental;
`# type: ignore[code]` names the rule it suppresses. The plan has one global
`--sound`, one `unsafeCast`, and `// @sound-unsafe` which only unlocks
`unsafeCast`. A 26k-line library cannot turn `--sound` on for `src/jsx/` and
not for `src/adapter/`, and the measured distribution says it would want to:
hono's 112 diagnostics fall as jsx 27, middleware 18, helper 17, adapter 16,
router 9, utils 7, validator 5, client 3, top level 10. **This is the single largest missing
adoption lever in the plan.** The trust tiers already implement exactly this
ladder for *declarations*; the same ladder is missing for *source files*.

**Lesson 3 — keep a cheap, greppable escape hatch while the ecosystem catches
up.** `strictNullChecks` (2016-2018) was adoptable because `!` was one
character, greppable, and countable, and because DefinitelyTyped was fixed
centrally over about two years while application teams used `!` in the
meantime. The plan removes `!` in Phase 2 and offers `unsafeCast<T>(x,
reason)`, which is correct as a design and much more expensive per site: a
function call, an import, a reason string, and a per-file pragma. At hono's 582
`as` sites and 254 `any` positions that is a large mechanical cost with no
partial credit. Keep `!` legal, counted in the manifest, and removable later
— the manifest already gives the ratchet that `strictNullChecks` never had.

---

## 7. Verdict per project kind

"Realistic" = a team adopts Phase 1' within a week and the full plan within a
quarter, with the tooling listed in §5.

| kind | Phase 1' in a week | Full plan in a quarter | verdict |
|---|---|---|---|
| **Node service** (fastify) | Yes. 4 → 1 diagnostic, and the 1 is a real bug. About an hour | Yes. 10 `as`, 0 `any`, 0 `!`, 0 `!:` | **MET.** One gap: `skipLibCheck: false` adds 1 unfixable `node_modules` diagnostic and 4.5x wall time |
| **React app** (redux) | Yes. 13 → 0, two edits plus items 1/3/8 | Conditionally | **NOT MET, one exact gap:** `exactOptionalPropertyTypes` + `skipLibCheck: false` produces 13 diagnostics inside `react-router` and `@reduxjs/toolkit` that the team cannot fix. Scope both by trust tier and this becomes MET |
| **CLI / tooling** (zx) | Yes. 13 → 9 in 30 minutes, → ~5 after items 3/8/9, all genuine | Yes. 51 `as`, 68 `any`, 10 `!`, 9 `!:` ≈ 2-3 weeks | **MET** |
| **Library, generics-heavy** (hono) | No. Measured 112; Phase 1' as specified leaves ~75-80, ~55 after the codemod. Realistically 4-8 weeks | No | **NOT MET.** Three exact gaps: (a) eOPT scoping returns 12 of 49 for a library that owns its own declarations, so the plan's relief mechanism does not apply; (b) R4 lands a phase before the `Array.isArray` lib fix and the freshness rule, creating ~26 diagnostics with no Phase 1' fix; (c) the only library-facing reward, the `checked` tier, is Phase 3, and the verified fix for the highest-value finding is a semver-major API change |
| **Library, type-level** (zod) | No, but much closer than §J.5 says: one codemod is 117 → 46, and 19 with R4 off | No | **NOT MET.** Exact gap: R4. It is worth 27 of the residual 46 and essentially all of the 6.6x slowdown. With `--soundArrays` off, zod is 19 diagnostics at baseline speed — which is a week's work, not a research spike |

---

## 8. Exact changes to the plan

Ordered by how much adoption each unblocks.

1. **§A.2, §K.1 — move the `checked` marker into Phase 1', immediately after
   item 8.** Reading a `/// <sound />` directive and applying the gates to that
   file's declarations is small next to item 8 itself, and item 8 without it is
   a soundness regression (§2.5): today's cross-package array true positive is
   caught, item 8 drops it, Phase 3 restores it. Also make `--sound` add
   `"sound"` to the module-resolution conditions, and emit the marker from
   `--sound --declaration`. All three are days, not weeks.
2. **§F.6, §D.8, §K.1 item 3 — scope `exactOptionalPropertyTypes` by file, not
   only by target property, and scope `skipLibCheck: false` to `checked`-tier
   declarations.** Ship both in item 3. Evidence: 13 unfixable diagnostics
   inside `react-router` and `@reduxjs/toolkit` for the redux app (§3.4). As
   specified, no React-era application can adopt the forced option set.
3. **§K.1 — move the Tier A `Array.isArray` retyping (currently §K.3 item 8)
   and the freshness rule's evolving/nested half (currently §K.3 item 24) into
   Phase 1', ahead of R4 (item 7).** Evidence: ~21 + 5 hono diagnostics with no
   Phase 1' fix, and 14 existing `as` casts broken by R4 before Phase 2's
   inference work lands. If they cannot move, R4 must not ship in Phase 1'.
4. **New §D item — a per-file or per-directory sound level.** Sorbet's sigils
   and pyright's per-directory strictness are what make a 26k-line library
   adoptable at all; the plan's own trust tiers are the same idea applied to
   declarations. Without it a library is all-or-nothing.
5. **§J.3 — restate the hono and zx rows.** hono's 11-13 is the number with
   eOPT *and* array invariance fully off, which I reproduced exactly; Phase 1'
   as specified gives ~75-80. zx's "0" counts only sound-gate diagnostics and
   the build is not green at 0. Publish total-to-green, not gate-only counts,
   per project.
6. **§J.5, §M question 2 — make `--soundArrays` a Phase 1' deliverable, not a
   contingency.** zod with the eOPT codemod and R4 off is 19 diagnostics at
   baseline speed. That is the difference between "not a scheduled adoption"
   and "a week".
7. **`perf-design.md` §6 and §7 unknown 1 — retract the hono row.** The
   measurement was buildinfo-contaminated (§0). Corrected: as-built 86
   (matching ledger 05 exactly), R1-R4 112, method gate 4, array gate + R4 50.
   The sub-flag conclusion survives; its stated justification does not.
8. **§K.1 item 11, §K.6 — the harness must use a fresh `--tsBuildInfoFile` per
   configuration**, and the option-superset CI check of item 2 must too, or
   both will pass against stale replays.
9. **§A.2 — specify the trust report as per-package, not per-file**, with the
   §4 format. Measured: 21-37 loaded dependency packages per application, not
   400. A per-file report is 200-600 rows of noise; the per-package one is
   readable.
10. **§B.7, new §K item — one documentation page per sound diagnostic code.**
    Evidence: the `StringBufferWithCallbacks` failure reports a missing
    property and never names element identity, the rule that actually changed.
11. **New note in §J.8 — a library's sound-mode fixes are semver-major.** The
    verified hono fix changes an exported function's return type. Say so, so a
    maintainer plans a major release rather than discovering it mid-migration.
12. **§K.2 — re-measure Increment 2's declaration-conformance cost on zod
    now.** zod finishes under `--sound`; council v2's +257 is the largest
    unmeasured number left in the plan, and it lands on exactly the project
    kind that is already NOT MET.

---

## 9. Confidence and unknowns

High confidence:

- The corrected per-project counts and gate attribution (§1). Three runs each,
  stable, identical single- and multi-threaded, fresh buildinfo per
  configuration, and hono as-built reproduces ledger 05's 86 exactly.
- The buildinfo replay hazard (§0). Demonstrated in four steps with the
  control (a real option change) behaving correctly.
- The eOPT codemod's effect (zod 117 → 46, hono 112 → 89, zx 13 → 10) and the
  eleven-declaration concentration in zod. Each applied to a private copy and
  re-measured.
- The hono `EventProcessor` fix (112 → 108) and the refutation of the cheap
  alternative (112 → 112). Both written and run.
- `skipLibCheck: false` breaking react-router and Redux Toolkit, and the
  attribution to `exactOptionalPropertyTypes` alone rather than to any gate.
- The `sound` exports condition working today via `customConditions`;
  `--sound` rejected with `--build` while `"sound": true` in tsconfig works;
  no marker in the emitted `.d.ts`; `soundGateApplies` being "not a
  declaration file".
- The loaded-versus-installed dependency counts, from `--listFiles`.

Medium confidence:

- **My hono Phase 1' projection of 75-80** (~55 after the codemod). The 112
  and the 13 lower bound are measured; the split of the 50 array diagnostics
  into "item 8/9 removes" and "survives" is my classification from the message
  text and the source, not from a build with item 8 in it. It cannot be
  measured until item 8 exists. The bracket [13, 112] is solid; the point
  estimate is not.
- The `Array.isArray` class size (~21). I counted 12 by the `any[]` marker and
  ~9 by the "union did not narrow" shape; the second group could be as low as
  6 or as high as 12.
- The eOPT `.d.ts`-versus-own-source split for hono (12 / 37). Done by reading
  target type names and locating their declarations, not by instrumenting the
  checker.

Unknowns, in the order they should be closed:

1. **Does item 8 actually remove what §J.2 credits it with?** It is the plan's
   largest Phase 1' item, and every projection in this report and in §J
   depends on an unimplemented behaviour. My round trip (§2.5) shows the class
   it removes contains true positives.
2. **Increment 2's declaration-conformance cost on zod and hono**, now
   measurable for the first time.
3. **The editor path.** Nothing in the plan or in any measurement covers the
   language-server experience, which is where a team actually meets these
   diagnostics. A 6.6x checker on a zod-class file is a different thing in CI
   than in an editor keystroke loop.
4. **Whether the eOPT declaration-widening codemod is behaviour-preserving at
   scale.** It type-checks and reduces diagnostics, but I could not run zod's
   or hono's test suites here.
5. **`customConditions` per-package granularity.** My probe shows the
   condition works project-wide; I did not establish whether any bundler or
   package manager offers per-dependency condition selection, which is what a
   consumer needs to opt into one library's sound types and not another's.
