# Ledger 06: dogfood round 2 — the three unmeasured project kinds

Read-only in the repository. Every run is under
`scratchpad/dogfood2/`, against the syntactic-variance build
(`scratchpad/varspike/tsgo-syn`) and the shipped prototype
(`scratchpad/tsgo-sound`). No Git writes, no sub-agents.

**Headline.** Four new project kinds are measured. Three of them land near
the first five; one is 22x worse. The final design also **crashes the
compiler** on 4 of 45 packages in the monorepo, which no acceptance gate in
§J.9 detects, because a Go stack overflow is not a diagnostic.

| kind | project | lines | step 0 | total-to-green | per 1000 |
|---|---|---|---|---|---|
| Monorepo, project references | `honojs/middleware`, 45 packages | 19,166 | 71 | **36** | **1.9** |
| Same, with the packages' own tests | same, `tsconfig.spec.json` | 52,361 | 329 + 4 crashes | not reached | 6.3 |
| allowJs/checkJs + JSDoc | `tj/commander.js` | 4,278 | 202 | **193** | **45.1** |
| allowJs/checkJs + JSDoc | `preactjs/preact` | 9,998 | 494 | **493** | **49.3** |
| Decorator framework | `nestjs/typescript-starter` | 52 | 1 | **1** | 19.2 |
| Decorator library | `typestack/class-validator` | 5,682 | 61 (base 41) | **+20 over base** | 3.5 |
| Types-only package | `DefinitelyTyped/types/semver` | 1,122 | 0 | **0** | **0** |

Six findings the plan does not carry:

1. **`arrid` (R4, element-type identity) overflows the Go stack.** Four of 45
   packages abort with `fatal error: stack overflow` inside
   `checkTypeRelatedToEx`. Removing `arrid` from `SOUND_EXP` fixes all four.
   An 11-line witness reproduces it (§2.6).
2. **`--sound` does not force `checkJs`.** §D.8's table says it does. Measured
   on preact: with `allowJs: true, checkJs: false`, `--sound` reports 3, the
   same as the baseline. Forcing `checkJs` would report 494.
3. **The forced strict family is not free — it is the dominant class on a JS
   project.** Round 5 measured 0 on five already-strict TypeScript projects.
   On commander it owns **190 of 202** diagnostics, and no Phase 1' item
   reaches any of them.
4. **§F.6's codemod is net harmful at monorepo scale.** Applied to all 45
   packages: sound 71 → 90, and the **baseline 0 → 9**. It breaks type-level
   equality tests (`Equal<A,B> extends true`), a whole test genre.
5. **A project's own `.d.ts` files break §F.6's scoping rule.** preact has 15
   hand-written `.d.ts` files in its own program. 23 of its 29
   `exactOptionalPropertyTypes` diagnostics target a property declared in
   one. Read literally, §F.6 exempts them all; read by trust tier, none.
6. **With project references there is no "internal package as source" case.**
   A referenced package always resolves to its `dist/*.d.ts`. Unbuilt, the
   compiler reports `TS6305` and does not fall back to source (§2.3).

Also confirmed: `--sound` is rejected with `--build` (`TS5094`), and
`"sound": true` in the shared `tsconfig.base.json` composes with `tsc -b`.

---

## 0. The required check, and the commands

Every run has its own `--tsBuildInfoFile`; `GOMEMLIMIT=16GiB`,
`timeout -s KILL 300`. Harness: `scratchpad/dogfood2/run.sh` (`-p`),
`runb.sh` (`-b`), `collect.sh`/`collectbase.sh` (per package, whole
monorepo), `attrib.sh` (per-gate set difference), `lines.sh`
(`--listFiles` program size).

**Required check first.** hono as shipped, shipped prototype, dogfood
checkout:

```
hono-asshipped   rc=2  wall=0.46  rss=184384  diag=86  cap=0
```

**86**, matching ledger 05 §2 and §A.3. Final design, per the round-5
decision, is

```
SOUND_OFF=structfallback,recheckfailures  SOUND_EXP=synvar,arrid  --sound
```

with `synvarcondskip` left out so conditional-type occurrences stay
invariant.

**A compiler default that changes every baseline in this document.** In this
TypeScript 7 build `strict` defaults to **true**. A one-line probe with no
`strict` setting reports `TS7006`; adding `strict: false` reports nothing.
Real `tsc` 6.0.3 agrees (preact: 463 with no setting, 125 with
`strict: false`). So §D.8's "forces the whole `strict` family" row is a
no-op against the TS7 default and only bites a project that *explicitly*
turns a strict-family flag off. Two of the four projects here do exactly
that.

**Config changes made.** Nine options are removed in TypeScript 7.

| project | removed option used | what I wrote instead |
|---|---|---|
| preact (`jsconfig.json`) | `target: es5`, `moduleResolution: node`, `baseUrl`, `lib: es5` | `tsconfig.sound.json`: `target: ES2015`, `module: esnext`, `moduleResolution: bundler`, `lib: ["dom","es2015"]`, `paths` relative to the config file, `types: []`. `allowJs`, `checkJs`, `jsx`, `jsxFactory`, `skipLibCheck: false` kept as preact sets them |
| class-validator | `moduleResolution: node` | `tsconfig.sound.json`: `module: node16`, `moduleResolution: node16`, `noEmit`, no `outDir` |
| DefinitelyTyped folders | none | added `paths` so `semver`/`ms` resolve to the folder, which the DefinitelyTyped root config normally supplies |
| commander, nest starter, honojs/middleware | none | own configs unchanged |

**Scope, stated.** `honojs/middleware` was measured whole: every one of the
45 packages that has a `tsconfig.build.json`, one `-p --noEmit` run each,
plus the repo's own root `tsconfig.json` under `tsc -b`. Two files were added
for the composition tests: `tsconfig.sound-root.json`, a build-only root over
6 packages including both internal-dependency pairs, and
`tsconfig.buildall.json`, a build-only root over all 45. The repo's own root
references 43 packages, so the 45-package sweep is two packages wider than
its own build.

---

## 1. Projects, and why each one

| project | kind | commit | what it tests |
|---|---|---|---|
| `honojs/middleware` | monorepo, TypeScript project references | `10d755f257ff91cad73f1406302248b13f68e8ab` | 46 package directories, 45 with a `tsconfig.build.json`, every one `composite` + `emitDeclarationOnly` through the shared base; the repo's own root `tsconfig.json` references 43 of them plus 2 non-package projects; two internal `workspace:^` dependencies cross a package boundary (`zod-openapi` → `zod-validator`, `capnweb` → `node-ws`); `extends: "@tsconfig/strictest"` |
| `tj/commander.js` | allowJs/checkJs, JSDoc types | `ba6d13ddb4243e5913367734f8c159089ffe7834` | 4,278 lines of `.js`, 249 JSDoc tags, `checkJs: true`, `skipLibCheck: false`, CI runs `tsc -p tsconfig.js.json`, and it **deliberately** sets `noImplicitAny: false`, `strictNullChecks: false`, `useUnknownInCatchVariables: false` "to reduce churn in our JavaScript code" |
| `preactjs/preact` | allowJs/checkJs, JSDoc types, own `.d.ts` internals | `8101ff821690817c7786739c317af215c62a0cff` | 9,998 lines, 35 `.js` + 15 hand-written `.d.ts` in one program, `jsconfig.json` with `checkJs: true`; its CI lint config sets `checkJs: false`, so its JSDoc is not kept green |
| `nestjs/typescript-starter` | decorator framework application | `102b0391f8ada7df804288e64b12738275170e95` | the canonical starter: `experimentalDecorators`, `emitDecoratorMetadata`, `@Module`/`@Controller`/`@Get`/`@Injectable`, constructor-parameter dependency injection |
| `typestack/class-validator` | decorator library | `2e1a5c27dbd65b80e27fe96b49bd6e6641fa3603` | 5,682 lines of decorator factories returning `PropertyDecorator`; added because the starter is only 52 lines |
| `DefinitelyTyped/types/semver` and `types/ms` | types-only package | `28fd9030495005fd55f5a7eb3523a84046af8a01` | 42 of 43 program files are `.d.ts`; the one `.ts` file is the package's own type test, which consumes those declarations across the trust boundary |

An Angular starter was not attempted. The Angular CLI is needed to generate
one and no published example repo installed cleanly inside the time budget.
class-validator carries the decorator density instead.

`commander` and `preact` are both kind 2 on purpose: commander is green
under its own `checkJs` config, preact is not. The pair separates "what
`--sound` costs a JSDoc project" from "what a JSDoc project already owes".

---

## 2. Monorepo with project references

### 2.1 Does `--sound` compose with `tsc -b` and `references`?

| run | result |
|---|---|
| `tsgo -b tsconfig.sound-root.json` (baseline, emits declarations) | rc=0, **0 diagnostics**, 0.29 s |
| `tsgo -b tsconfig.sound-root.json --sound` | rc=1, **`TS5094: Compiler option '--sound' may not be used with '--build'`** |
| `"sound": true` added to `tsconfig.base.json`, then `tsgo -b` | rc=1, **15 diagnostics**, 1 `TS2589`, 0.70 s |
| the same 6 packages, one `-p --noEmit --sound` run each, fresh buildinfo | **15 diagnostics**, 1 `TS2589` — identical |

Round 4's finding reproduces exactly. The `"sound": true` route works and
gives the same answer as per-package `-p` runs, so the `-b` number is not a
stale-buildinfo artifact.

**But one `-b` run does not give the project's total.** On the repo's own
root `tsconfig.json`, which references both the build and the test
configuration of each package, one `--sound` build reported **20 diagnostics
from 5 packages and then aborted** on the stack overflow of §2.6. Per-package
`-p` runs over the same tree found **71 across 22 packages** for the build
configurations and **329** for the test ones. Two mechanisms make the single
run under-report: the build stops at the first crash, and `noEmitOnError:
true` plus `composite` means a failing package emits no `.d.ts`, so a
dependent gets `TS6305` instead of being checked (the `TS6305` behaviour is
measured in §2.3; the cascade through it follows from `noEmitOnError` and was
not isolated separately). A maintainer adopting `--sound` in a monorepo
cannot see the size of the job from one command.

### 2.2 Per-package totals

All 45 packages are **green at baseline** (0 diagnostics, build configs and
spec configs alike, except `typedriver-validator`'s spec config at 7).

| scope | files | lines | baseline | `--sound` | per 1000 |
|---|---|---|---|---|---|
| build configs (no tests) | 204 | 19,166 | 0 | **71** | 3.70 |
| spec configs (tests included) | 370 | 52,361 | 7 | **329**, plus 4 crashes | 6.28 |

Build-config diagnostics by owning gate, set difference against a
gate-off run, fresh buildinfo per configuration:

| gate | owns |
|---|---|
| `eopt` (forced `exactOptionalPropertyTypes`) | **51 of 71** |
| arrays + `arrid` | 13 |
| `asnever` | 3 |
| `catchany` | 2 |
| methods + `synvar` | 2 |
| spread | 1 |
| union write | 0 |

Rows overlap through cascades. The 51 are 36 diagnostics with an
`exactOptionalPropertyTypes` code (`TS2379`/`TS2375`/`TS2412`) plus 15
cascades carrying `TS2322`/`TS2345`/`TS1360`/`TS2769`. §D.8's "61 percent of
dogfood's total" reproduces here at 72 percent.

### 2.3 Internal packages: source, or trust boundary?

The brief asks whether an internal package is treated as sound-compiled
source or as a `.d.ts`, depending on whether references emit declarations.
Measured three ways on `zod-openapi` → `@hono/zod-validator`, which the
package's own `exports` field points at `./src/index.ts`:

| state | what the specifier resolves to | baseline | `--sound` | wall | RSS |
|---|---|---|---|---|---|
| `references` entry present, reference built | `packages/zod-validator/dist/index.d.ts` | 0 | **12** | 0.20 s | 53 MB |
| `references` entry present, reference **not** built | nothing — `TS6305: Output file ... has not been built from source file ...` | 1 | 13 | 0.20 s | 53 MB |
| `references` entry removed, `exports` unchanged | `packages/zod-validator/src/index.ts` | 0 | **12** | 0.69 s | 217 MB |

Three consequences.

- **There is no source case under `references`.** An unbuilt reference is an
  error, not a fallback. So a referenced internal package is always a `.d.ts`
  at the trust boundary, which is `declared` tier today and would be
  `checked` tier once §K.1 item 10 ships the marker.
- **§D.9's `paths` bullet is wrong about this.** It says the source case
  arises from "an editor's own resolution, or a `references`/`composite`
  build compiling the package's source rather than its declared output". A
  `references`/`composite` build reads the declared output. Only a
  bundler-style `exports` → `src` mapping with **no** `references` entry
  reaches the source.
- **The trust tier costs nothing in diagnostics and a lot in time.** The
  diagnostic set is **byte-identical** in the `.d.ts` and source readings.
  Pulling the internal package in as source costs **3.4x wall and 4.1x RSS**
  under `--sound`, because its own generics are then sound-declared and
  synvar-computed. For a monorepo, the `references` route is the cheap one.

### 2.4 The measured pipeline

Step order follows the round-5 method. (c) and (d) are measured re-runs;
(a) and (e) are post-process drops, each diagnostic traced to its target
declaration by hand.

| step | delta | total | notes |
|---|---|---|---|
| 0, final design | — | **71** | 22 of 45 packages |
| (b) drop `node_modules`-located diagnostics | −0 | 71 | **0** of 71 are in `node_modules`. `@tsconfig/strictest` already sets `skipLibCheck: true` |
| (c) `x?: T \| undefined` codemod | **+19** | 71 | **rejected**, see §2.5 |
| (d) `Array.isArray` Tier A overlay | −5, +1 | **67** | plus 1 new plain-TypeScript error |
| (a) `exactOptionalPropertyTypes` file scoping | −24 | **43** | 24 of 51 eOPT-owned diagnostics target a `.d.ts` |
| (e) sixth relation, value-flow only | −7 | **36** | 2 `TS2344`, 1 `TS2352`, 2 `TS1360`, 2 `.d.ts`-declared value-flow targets |
| item 7 freshness half | −0 | **36** | see the `new Array(n)` class in §7 |

**Total-to-green 36, or 1.9 per 1000 lines** — the same order as round 5's
2.0 per 1000 across the first five.

**(d), measured.** The overlay
(`isArray<T>(arg: readonly T[] \| unknown): arg is readonly T[]`, delivered
as a `declare global` `.d.ts` in each package) removed 5 and added 1. The 5
removed are `inertia/src/index.ts` 222/384, `ua-blocker/src/index.ts` 30/35
and `zod-openapi/src/index.ts` 644. The 1 added,
`standard-validator/src/sanitize-issues.ts:91` (`TS7053`), is an **ordinary
TypeScript error that survives with every sound gate off** — the same class
of cost round 5 measured at 4 sites on hono, here 1 site on 19,166 lines.

**(a), measured by target.** Of the 51 eOPT-owned diagnostics: 24 target a
`.d.ts` (`RequestInit`, `ClerkOptions`, `MessageExtraInfo`, `SpanOptions`,
`ClientConfig`, hono's own `CookieOptions` and `Context.set`, and 5 more) and
are dropped by scoping; 27 target the package's own declarations and survive.
**Relief 47 percent**, against hono's 53 percent post-codemod. 8 of the 27
survivors are one shape in one file: `@hono/mcp`'s
`this.#field = options?.x`, where `#field?: T` is an **optional `#private`
class field**. §F.6's codemod pattern skips `#private` names and function
types, so those 8 have no mechanical fix.

### 2.5 The codemod is net harmful here

Applied to all 45 packages' `src` trees (457 pass-A sites edited, 0 syntax
errors introduced):

| | before | after |
|---|---|---|
| `--sound` | 71 | **90** |
| eOPT-coded diagnostics | 36 | 35 |
| **baseline** (`tsc -b`, no `--sound`) | **0** | **9** |

The declarations were rebuilt after the edit, so this is not a stale-`.d.ts`
artifact. The 9 baseline breakages are two shapes:

- **Type-level equality tests, 3 sites.** `arktype-validator/src/index.test.ts:73`,
  `zod-validator/src/v4.test.ts:243`, `inertia/src/page-props.test.ts:39`:
  `Type 'false' does not satisfy the constraint 'true'`. These are
  `Equal<A, B> extends true` assertions. Widening one optional in the type
  under test makes the assertion false. **The codemod cannot be run
  mechanically on a library that type-tests its own public types**, and modern
  TypeScript libraries do.
- **Identically-named types diverging, 6 sites.**
  `bun-compress/src/index.ts:43` reports `CompressionOptions | undefined` is
  not assignable to `CompressionOptions | undefined`, "Two different types
  with this name exist, but they are unrelated";
  `esbuild-transpiler/src/transpilers/{node,wasm}.ts` report a
  `typeof import(...)` mismatch. The codemod edited a local copy of a shape a
  dependency also declares.

Sources were restored from a byte copy and re-verified: baseline 0, sound 71.

### 2.6 `arrid` crashes the compiler

Under the spec (test-inclusive) configs, **4 of 45 packages abort**:

```
runtime: goroutine stack exceeds 1000000000-byte limit
fatal error: stack overflow
... checker.(*Checker).checkTypeRelatedToEx (relater.go:367)
    checker.(*Checker).compareTypesIdentical
```

| package | baseline | `--sound` | `--sound` without `arrid` | `--sound` without the `arrays` gate | `--sound` without `synvar` |
|---|---|---|---|---|---|
| `conform-validator` | 0 | **crash**, 4.1 s / 1.6 GB | 0, 0.29 s | **crash** | **crash** |
| `firebase-auth` | 0 | **crash**, 3.6 s / 1.1 GB | 2, 0.21 s | **crash** | **crash** |
| `typebox-validator` | 0 | **crash**, 1.6 s / 1.1 GB | 0, 0.66 s | **crash** | **crash** |
| `typedriver-validator` | 7 | **crash**, 1.7 s / 1.1 GB | 8, 0.68 s | **crash** | **crash** |

Removing `arrid` from `SOUND_EXP` fixes all four. Turning off the `arrays`
gate does not, which confirms round 5's note that the gate and `arrid` are
separate code paths. So the cause is **R4's element-type identity check
(`compareTypesIdentical`) recursing without a depth bound**.

**Witness, 11 lines** (`packages/conform-validator/wit/w1.ts`):

```ts
import { parseWithZod } from '@conform-to/zod/v4'
import { Hono } from 'hono'
import * as z from 'zod'
import { conformValidator } from '../src/index.js'
const app = new Hono()
const schema = z.object({ name: z.string() })
export const route = app.post(
  '/author',
  conformValidator((formData) => parseWithZod(formData, { schema })),
  (c) => c.json({ ok: true })
)
```

Baseline 2 diagnostics, 0.12 s. `--sound` with `arrid`: **crash**, 3.1 s /
1.1 GB. `--sound` without `arrid`: the same 2, 0.10 s. Two reduced variants
do **not** crash: zod plus conform without hono, and hono plus
`conformValidator` without zod. The crash needs all three — hono's route-type
accumulation, a zod v4 schema, and `arrid`.

**§J.9's primary gate does not catch this.** It tests for new
`TS2589`/`TS2859` versus baseline. A Go stack overflow produces no
diagnostic at all: the process dies with rc=2 and an empty diagnostic set,
which a count-only harness reads as "green". The gate needs a non-zero-exit
and non-empty-stderr check.

### 2.7 Capacity and performance

| measurement | baseline | `--sound` | ratio |
|---|---|---|---|
| 45 build-config runs, sum of wall | 4.75 s | 5.23 s | 1.10x |
| 45 build-config runs, peak RSS | 70 MB | 201 MB | **2.88x** |
| `zod-validator` alone, median of 5 | 0.12 s / 32 MB | 0.53 s / 205 MB | **4.42x wall, 6.25x RSS** |
| `zod-openapi` alone, median of 5 | 0.20 s / 53 MB | 0.19 s / 57 MB | 0.95x / 1.08x |
| `zod-openapi` spec config, median of 3 | 0.76 s / 307 MB | **17.22 s / 4.5 GB**, 187 diagnostics, 4 `TS2589` | **22.7x wall, 14.7x RSS** |

Two acceptance failures beyond the crashes.

- **`zod-validator` fails the secondary 2x gate with zero diagnostics.** A
  242-line package pays 4.4x wall and 6.3x memory and reports nothing. §J.9's
  absolute floor argument covers the 0.53 s, not the 205 MB.
- **`capnweb/src/index.ts:52` is a new `TS2589`** under `--sound` on a
  126-line package, a **primary gate failure**. It is owned by the `arrays`
  gate, not by `arrid`: with `SOUND_OFF=...,arrays,notuples` it is gone,
  with `arrid` removed it remains. The spec config adds 4 more `TS2589` in
  `zod-openapi`.

---

## 3. allowJs/checkJs with JSDoc types

### 3.1 `checkJs` is not forced

§D.8 lists `checkJs, whenever allowJs is also on` as a forced option.
Measured on preact, same program, same build:

| config | baseline | `--sound` |
|---|---|---|
| `allowJs: true`, `checkJs: false` | 3 | **3** |
| `allowJs: true`, `checkJs: true` | 474 | 494 |

`--sound` reports the same 3 with `checkJs` off. The forcing is not
implemented. The gap it hides is **491 diagnostics on one project**. §D.8's
row is a design intent, not shipped behaviour; §J's numbers do not exercise
it, and round 5 said as much without measuring the size.

The 3 that remain with `checkJs` off come from `skipLibCheck: false`, which
preact sets itself: an `Options` interface in `hooks/src/internal.d.ts`
incompatibly extending the one in `src/internal.d.ts`, and a duplicate
`WeakKey` between `types/weak-key.d.ts` and `lib.es5.d.ts`.

### 3.2 The forced strict family is the whole story

commander deliberately turns three strict-family flags off. Isolation runs,
its own `tsconfig.js.json`:

| configuration | diagnostics |
|---|---|
| baseline, commander's own config | 10 |
| `+ --noImplicitAny --strictNullChecks --useUnknownInCatchVariables` | **192** |
| `+ those three + --exactOptionalPropertyTypes` | 193 |
| `--sound` | **202** |

Per-gate attribution: the `arrays` gate owns 11, `eopt` owns 1, and **190 are
owned by no gate at all** — no `SOUND_OFF` value removes them, because they
are strict-family diagnostics. By code: 131 `noImplicitAny`
(`TS7006`/`TS7053`/`TS7005`/`TS7008`/`TS7034`/`TS7022`), 14
`strictNullChecks`, 4 `useUnknownInCatchVariables`, 8 `TS2314`, and about 45
consequences of the three.

**No Phase 1' item reaches any of the 190.** §F.6 scopes
`exactOptionalPropertyTypes`; nothing scopes `noImplicitAny`. The only lever
the plan has for kind 2 is §D.11's per-file level, which is Phase 2 and
design-only.

### 3.3 The prototype's `checkJs` is not at parity with `tsc`

Cross-checked against the real compiler the projects themselves depend on:

| project | config | real `tsc` | prototype baseline | gap |
|---|---|---|---|---|
| commander | `tsconfig.js.json` | **0** (`tsc` 6.0.3) | **10** | +10 |
| preact | as written | 463 (`tsc` 6.0.3) | 474 | +11 |
| preact | `strict: false` | 125 (`tsc` 6.0.3) | 131 | +6 |
| class-validator | `tsconfig.sound.json` | 37 (`tsc` 5.4.5) | 41 | +4 |

commander's CI is green and the prototype reports 10. All 10 come from one
JSDoc parameter, `@param {(object | string)} [actionOptsOrExecDesc]` in
`lib/command.js`: seven are a property read on the `object`-typed value
(`opts.isDefault`, `opts.noHelp`, `opts.hidden`, `opts.executableFile`),
and three are that same value reaching a `string` or `boolean` position.
Real `tsc` allows the read in a `.js` file; the prototype does not. So **a
`checkJs` project's baseline is not
green under this build**, and every kind-2 number here is measured against a
baseline that already carries prototype bugs. The deltas are still sound
because they are set differences, but §K.1 item 12's harness cannot use a
JS project until this is fixed.

### 3.4 The pipeline on commander

| step | delta | total |
|---|---|---|
| 0, final design | — | **202** |
| (b) drop `node_modules`-located | −0 | 202 | 
| (c) `x?: T \| undefined` codemod | not applicable | 202 |
| (d) `Array.isArray` overlay | **+2** | 202 (rejected) |
| (a) eOPT file scoping | −0 | 202 |
| (e) sixth relation, value-flow only | −2 | 200 |
| item 7 freshness half | −7 | **193** |

- **(c) has no JavaScript form.** §F.6's codemod rewrites `x?: T` property
  declarations. A JSDoc project declares optionality as
  `@param {string} [x]` or `@type {T|undefined}`. The codemod edits no file
  in commander's program, and §F.6 does not say what the JSDoc equivalent is.
- **(d) is pure cost.** The overlay removes 0 and adds 2, and takes the
  baseline from 10 to 12. Both additions are `Property 'push' does not exist
  on type 'readonly any[]'` (`lib/argument.js:61`, `lib/option.js:170`),
  after an `Array.isArray` check followed by a mutation. Same class as hono's
  4 `TS4104` sites in round 5.
- **(a) gives nothing.** The one eOPT-owned diagnostic targets commander's
  own class field (`lib/error.js:18`).
- **(e) drops 2**, both in `eslint.config.js`, both against a type declared
  in eslint's own `.d.ts`.
- **freshness reaches 7** of the 11 array-class diagnostics: `let operands = []`,
  `unknown`, `candidateFlags`, `candidateNames`, `similar`, `globalOptions`,
  and the `result` array in `Command#_getCommandAndAncestors`, all evolving
  or fresh arrays returned once — §B.3's own named shapes.

The residue is **193, of which 190 are the forced strict family**. Sound-gate
residue is **3**, or 0.7 per 1000.

### 3.5 preact

| measurement | value |
|---|---|
| baseline, config as written (TS7 default `strict: true`) | 474 |
| baseline at preact's intended semantics (`strict: false`) | 131 |
| `--sound` | **494** |
| `--sound` on the `strict: false` config | **494** (identical — `--sound` forces it back on) |
| gate attribution over 493 distinct keys | `eopt` 29, arrays 13, no gate **451** |
| (c) codemod, 137 sites | 494 → **493** |
| (d) overlay | 494 → 495, baseline 474 → 477 (rejected) |

So `--sound` adds **18 new diagnostic locations** over preact's own
already-red `checkJs` baseline (20 by raw count), and 363 over the baseline
preact's config actually intends. The 451 no-gate diagnostics are preact's
pre-existing JSDoc debt plus the forced strict family. The attribution table
counts 493 rather than 494 because two diagnostics share one
`file(line,col)` and code.

**§F.6's scoping rule is ambiguous here, and it is worth 23 diagnostics.**
preact's program contains 15 hand-written `.d.ts` files of its own
(`src/index.d.ts`, `src/internal.d.ts`, `compat/src/internal.d.ts`, and 12
more). 23 of preact's 29 eOPT diagnostics are in `debug/src/debug.js` and
target optional properties of `VNode`, declared in `src/index.d.ts` and
`src/internal.d.ts`. §F.6 says to scope by "the target property's own
declaring **file**", exempting a `.d.ts`. §A.2 says the trust tier follows
whether the declaration is sound-compiled, and these are. Read the first
way, preact drops to 470; read the second, it stays at 493. **The rule must
say which, and it must not be the file extension**, or every project that
writes its own `.d.ts` internals silently loses the gate there.

---

## 4. Decorator framework

### 4.1 Does decorator-heavy code compile under `--sound` today?

**Yes, cleanly.** `nestjs/typescript-starter`, its own
`tsconfig.build.json`, `experimentalDecorators` and
`emitDecoratorMetadata` on:

| run | diagnostics |
|---|---|
| baseline | **0** |
| `--sound` | **1** |
| `--exactOptionalPropertyTypes` alone | **1**, the same diagnostic |

The one diagnostic is `src/main.ts:6`, `NestFactory.create(AppModule, {
instrument: ObserveInstrument })`: forced `exactOptionalPropertyTypes`
changes overload resolution, and the last overload rejects `instrument` as an
excess property. Turning the `eopt` gate off gives 0. **Nothing
decorator-shaped fires.** `@Module` with a nested options object,
`@Controller()`, `@Get()`, `@Injectable()` and constructor-parameter
injection are all silent.

So **Phase 4's deferral of legacy decorators costs nothing today**. The
deferral is about *removing* `experimentalDecorators`/`emitDecoratorMetadata`
as an ecosystem break, not about the gates refusing to run: the gates run and
find nothing. A team on NestJS can adopt Phase 1' now and pays one line.

class-validator, 5,682 lines of decorator factories, is the volume check:
baseline 41, `--sound` 61, **delta 20**, or 3.5 per 1000. Attribution: `eopt`
13, arrays 3, `synvar` 4. The 4 `synvar` findings are 3
`TS2394` overload-versus-implementation conformances in
`src/validation/Validator.ts` and one anonymous class against a
generic-method interface in `src/container.ts` — the same declaration
conformance class as zod's row 10 in round 5, not a variance channel. §B.2
sends overload conformance to the ordinary relation, so item 9 removes 3 of
the 4.

### 4.2 Are decorators' arguments and return values gated?

Council v4 added decorator argument and return-value sites to §B.2's
value-flow census. Six witnesses, one file, legacy decorators, baseline 0:

| case | shape | gated? |
|---|---|---|
| d1 | class decorator **factory argument**: `any[]` into `string[]` | **yes**, `TS2345` |
| d2 | decorator factory argument: **tuple into a mutable array** | no |
| d3 | decorator **return value** via an `as PropertyDecorator` cast | no |
| d4 | return of a method that carries a decorator | **yes**, `TS2322` |
| d5 | **parameter** decorator argument: `any[]` into `string[]` | **yes**, `TS2345` |
| d6 | decorated field initialiser | **yes**, `TS2322` |

Four of six fire. A second file checks the return-value half without a cast:
a decorator whose declared return is `PropertyDecorator` but which returns a
narrower function is already caught **at baseline**, and an unsound array
inside a returned replacement class is gated in both the cast and uncast
forms.

**Conclusion.** Decorator arguments and return values need no new site list:
they are ordinary call arguments and ordinary assignments, and the gates
already reach them. The one decorator-specific gap is d2, the
tuple-into-mutable-array rule, which is item 9 and not shipped. §B.2's
decorator census should say this, so an implementer does not build a third
mechanism for sites the first two already cover.

---

## 5. Types-only package

| program | files | lines | baseline | `--sound` |
|---|---|---|---|---|
| `types/semver`, declarations plus the package's own type test | 43 (42 `.d.ts`) | 1,122 | 0 | **0** |
| `types/semver`, declarations only | 41 | 699 | 0 | **0** |
| `types/ms`, declarations plus test | 2 (1 `.d.ts`) | 75 | 0 | **0** |

`--sound` is a **complete no-op**, confirmed by construction and by
measurement. A `.d.ts` declares shapes and contains no value flow, so no
value-flow site exists to gate; there is no assignment, no array write, no
`catch`, no spread, no cast.

The result is not vacuous. `semver-tests.ts` is 421 lines of real
sound-compiled source with 38 subpath imports. It passes arrays across the
boundary in both directions — `semver.sort(["", new semver.SemVer("")])`,
`rsort`, a `readonly string[] | null` local, a `string[][]` result from
`toComparators`, and `ReadonlyArray<readonly Comparator[]>` read off
`Range.set` — and it constructs the declared classes 16 times. It reports 0,
which is §B.2's trust boundary working exactly as designed: every target
declaration is `declared` tier, so no call site is gated.

**What a maintainer could do.** Nothing is available today, and the plan's
own answer is the `attested` tier (§A.2): a generated arity-and-existence
check against the real JavaScript, which would catch a declared function that
does not exist or takes a different number of parameters. `semver`'s own
declarations are a good test case — 25 single-function files, 3 classes and
11 range modules, all re-exported through one `index.d.ts` — and
`--isolatedDeclarations` (§D.8) does not help, because
there is no source to derive them from. A DefinitelyTyped folder cannot reach
`checked` tier at all: `checked` needs a `--sound --declaration` build of a
real implementation, and DefinitelyTyped has none.

---

## 6. Cross-project table

Round 5's five, plus these. Total-to-green, final design, after every
emulated Phase 1' step.

| project | kind | lines | step 0 | total-to-green | per 1000 | verdict |
|---|---|---|---|---|---|---|
| zod | library, type-level | 6,338 | 117 | 21 | 3.3 | borderline / not met |
| hono | library, generics-heavy | 25,979 | 120 | 50 | 1.9 | met with §D.11 |
| fastify demo | Node service | 1,550 | 4 | 1 | 0.6 | met |
| redux app | React application | 1,491 | 13 | 1 | 0.7 | met |
| zx | CLI / tooling | 2,871 | 13 | 3 | 1.0 | met |
| **honojs/middleware** | **monorepo, references** | **19,166** | **71** | **36** | **1.9** | **met, after the crash is fixed** |
| **commander.js** | **allowJs/checkJs, JSDoc** | **4,278** | **202** | **193** | **45.1** | **not met** |
| **preact** | **allowJs/checkJs, JSDoc** | **9,998** | **494** | **493** | **49.3** | **not met** |
| **nest starter** | **decorator application** | **52** | **1** | **1** | **19.2** | **met** |
| **class-validator** | **decorator library** | **5,682** | **61** | **+20 over base** | **3.5** | **met** |
| **DT `types/semver`** | **types-only** | **1,122** | **0** | **0** | **0** | **met, trivially** |
| **all eleven** | — | **78,527** | **1,096** | **819** | **10.4** | — |

class-validator contributes its sound-attributable 20, not its absolute 61,
since 41 of the 61 are a pre-existing baseline it already carries.

The aggregate is dominated by two projects. Excluding the two JSDoc
projects, the other nine are **133 over 64,251 lines, 2.1 per 1000** —
matching round 5's 2.0 almost exactly. **The JS/JSDoc kind is 22x the rest,
and the cause is one design decision: forcing the strict family.**

---

## 7. New false-positive classes

Each is a class the first five projects did not show. Each is a design bug
for the next revision.

| # | class | sites | why it is a false positive | which plan item, if any, reaches it |
|---|---|---|---|---|
| **FP-1** | **`Array.isArray` narrowing produces `X & any[]`, and R4 rejects the intersection.** `ua-blocker/src/index.ts:30` narrows `string[] \| RegExp` to `(string[] \| RegExp) & any[]`, then `listToRegex(list: string[])` rejects it. `inertia/src/index.ts:222/384` and `preact/src/diff/index.js:683` are the same shape | 4 monorepo + 1 preact | the value really is a `string[]`; the `any[]` element comes from `lib.es5`'s own `isArray(arg: any): arg is any[]`, not from the program | **item 7's lib half fixes it**, measured: `ua-blocker` 2 → 0, `inertia` 2 → 0, no new errors. **Item 11 does not**: the narrowing already succeeded; the failing comparison is a downstream ordinary assignment |
| **FP-2** | **`new Array(n)` is `any[]`.** `mcp/src/stores/memory.ts:119/173`, `this.#items = new Array(size)` where `#items: T[]` | 2 | the array is brand new, single-aliased and assigned once — fresh in every ordinary sense | **none.** §B.3's alias-count rule covers an array *literal* and an evolving `[]`. `new Array(n)`, `Array.from`, `Array.of` are not literals, so the rule never applies. §C.5 mentions `new Array(n)` only for index reads |
| **FP-3** | **A precise array into an `any[]` target.** `commander/lib/command.js:1597` (`string[]` into an `any[]` parameter), `suggestSimilar.js:89`, `preact/debug/src/debug.js:29` | 3 | `any[]` accepts every element, so nothing can go wrong. The plan's true-positive class is the *other* direction, `any[]` into `string[]` | **none.** R4 compares element types for identity, and `string` is not identical to `any`. An `any` element in the **target** is not a hole |
| **FP-4** | **A shared empty-array sentinel.** `preact/src/constants.js:35`, `export const EMPTY_ARR = []`, used in 4 modules; `src/diff/children.js:73` reports `any[] \| VNode<any>[]` into `VNode[]` | 1 direct, more through cascade | the sentinel is never written; it exists to avoid an allocation | **none, by construction.** §B.3's rule exempts an array with **one** alias. A module-level sentinel has many by design, so the freshness rule is guaranteed to refuse it |
| **FP-5** | **The codemod breaks type-level equality tests.** `Equal<A,B> extends true` assertions in 3 monorepo packages fail after §F.6's codemod widens an optional in the type under test | 3 | the test was correct before the edit and the edit changed a public type | **none.** §F.6 presents the codemod as mechanical. It cannot be, on any library that type-tests its own public API |
| **FP-6** | **Polymorphic `this` inside an array.** `commander/lib/command.js:128` returns a fresh `this[]` where the JSDoc declares `Command[]` | 1 | `this` is a subtype of `Command` and the array is fresh | **item 7's freshness half**, if it treats a `this`-element literal as fresh. §B.3 does not say |
| **FP-7** | **`noImplicitAny`'s own evolving-array diagnostics.** 20 `TS7034`/`TS7005` on commander and 62 on preact, on the same variables §B.3's freshness rule is written for | 82 | the variable does get a type; `noImplicitAny` objects to the intermediate state | **none.** §B.3 governs the sound gate's treatment of an evolving array. It does nothing about the forced `noImplicitAny` firing on the same declaration. On a JS project the evolving array costs twice |

FP-1 is the one good-news entry: item 7's lib half already fixes it, and on
this project kind it costs 1 plain-TypeScript error instead of hono's 4.
FP-2, FP-3, FP-4 and FP-7 have no item in any phase.

---

## 8. Adoption verdict per kind

Bar as in round 5: Phase 1' within a week, the full plan within a quarter.

| kind | Phase 1' in a week | full plan in a quarter | verdict | exact gap |
|---|---|---|---|---|
| **Monorepo with project references** | Yes, once `arrid` is fixed. 71 → 36 across 45 packages, 22 of which have any diagnostic at all, median 1 per package. `"sound": true` in one shared base file flips the whole repo | Yes | **MET, blocked on a crash** | Three blockers, all implementation, none design: (a) `arrid` overflows the stack on 4 of 45 packages; (b) `zod-validator` fails the 2x memory gate at 6.25x with zero diagnostics; (c) `capnweb` is a new `TS2589`. §D.11's per-file level is not needed — project references already give per-package granularity, which is the unit this kind wants |
| **allowJs/checkJs with JSDoc** | **No.** commander 202, of which 190 are the forced strict family, which no Phase 1' item touches. preact 494. Both projects deliberately run below the strict family; commander says so in a comment in its own `tsconfig.json` | **No** | **NOT MET, and no item in the plan closes it** | The gap is §D.8's strict-family forcing. A JSDoc codebase is typed by comments a human wrote for documentation, not by annotations a checker verified; `noImplicitAny` alone is 131 of commander's 202. Three things are missing: a decision to scope the strict family the way §F.6 scopes `exactOptionalPropertyTypes`; a JSDoc form of the codemod; and §D.11, so a JS directory can stay unsound while the `.ts` directories go sound |
| **Decorator framework** | Yes. The starter is 0 → 1, and the 1 is forced `exactOptionalPropertyTypes` against a `.d.ts`-declared options type, which §F.6 scoping removes. class-validator is +20 over its own baseline, 3.5 per 1000, and 3 of its 4 `synvar` findings are overload conformance that item 9 removes | Yes | **MET** | None. Phase 4's legacy-decorator deferral has no cost today: the code compiles, the gates run, and nothing decorator-shaped fires |
| **Types-only package** | Yes, trivially. 0 → 0 | Yes | **MET** | None for the consumer. For the maintainer, there is no tooling at all: `attested` (§A.2) is the only tier a DefinitelyTyped folder can reach, and it is unbuilt. `checked` is unreachable by construction, since there is no implementation to compile |

---

## 9. Method corrections this round forces

1. **Key the superset check on location, not on `file(line,col): code`.**
   Ledger 05's own method uses the code in the key. On preact that reports
   **24 lost diagnostics** under `--sound`. By location, **0** are lost: the
   same sites report `TS2379` instead of `TS2740`, `TS2322` instead of
   `TS2741`, `TS2375` instead of `TS2322`. §B.7 plans exactly this kind of
   message change, so §K.1 item 2's CI check will fail spuriously the day
   §B.7 lands unless it compares locations.
2. **The primary acceptance gate must check the exit status and stderr, not
   only `TS2589`/`TS2859`.** Four packages crash with an empty diagnostic
   set, which a count-only harness reads as green.
3. **A monorepo's total cannot be measured with one `tsc -b` run.**
   `noEmitOnError` plus `composite` stops the graph at the first failing
   package, and a crash stops it outright: 20 diagnostics from 5 packages in
   one `-b` run against 71 across 22 packages in 45 `-p` runs. §K.1 item 12's harness needs per-project
   runs for a references build.
4. **`skipLibCheck` is not universally `true`.** Round 5 noted that all five
   projects set it themselves. commander and preact both set it **false**
   deliberately, to check their own hand-written declarations. §D.8's
   retraction (leave it at the project's own setting) is the right call and
   is load-bearing for these two.

---

## 10. Questions for the designer

1. **Is the strict-family forcing negotiable?** It is the whole cost on kind
   2 and 0 on every strict TypeScript project. Scoping `noImplicitAny` by
   file the way §F.6 scopes `exactOptionalPropertyTypes` would take commander
   from 193 to 62 — arithmetic on the measured class counts, not a re-run. Is the soundness argument for forcing it on a
   `.js` file the same as on a `.ts` file, given that a JSDoc type is a
   comment and §D.8's own justification for forcing `checkJs` is that a
   JSDoc-typed `.js` file is "an unrecorded trust boundary"? If it is a trust
   boundary, should its declarations be `declared` tier rather than
   sound-compiled source?
2. **Does §F.6 scope by file extension or by trust tier?** preact has 15 of
   its own `.d.ts` files in its own program and 23 diagnostics turn on the
   answer. "Declaring file is a `.d.ts`" and "declaring file is outside
   sound-compiled code" are the same thing for a dependency and opposite
   things for a project that writes its own declarations.
3. **Should §B.3's freshness rule cover `new Array(n)`, `Array.from` and
   `Array.of`?** They are fresh, single-aliased and assigned once, and the
   alias-count rule as written cannot see them because they are not
   literals. 2 sites here; the idiom is every preallocated buffer.
4. **Is a precise array into an `any[]` target a diagnostic on purpose?**
   `string[]` into `any[]` is rejected by element identity, and an `any` in
   the *target* is not a hole. If it is intended, §B.2.2 should say so,
   because it is 3 of the 12 sound-gate diagnostics on commander.
5. **What is the JSDoc form of §F.6's codemod?** There is none today, and
   kind 2 has no other mechanical path.
6. **Should the codemod refuse to run on a file that a type test reads?**
   It breaks `Equal<A,B> extends true` assertions in 3 of 45 packages, and
   the breakage is in the baseline, not only under `--sound`.
7. **Does §D.11 apply to a monorepo at all?** Project references already
   give per-package granularity and one line in a shared base flips all 45
   packages. §D.11's own text offers "composeable with project references";
   measured, references alone are enough for this kind, and §D.11's value is
   entirely in kind 2, which §D.11 does not mention.
8. **§D.9's `paths` bullet needs the `references` case corrected.** A
   `composite` build reads the referenced project's declared output, not its
   source. Unbuilt, it reports `TS6305` and does not fall back.
9. **Is the `checked` marker (§K.1 item 10) worth more than §J implies?** In
   a references monorepo every internal dependency is a `.d.ts` today, so
   every cross-package call is at the trust boundary. The marker is the only
   thing that recovers the gate there, and it sits after item 9, the
   three-to-four-week item.

---

## 11. Confidence and unknowns

**High confidence.**

- The hono = 86 check, and the `TS5094` rejection of `--sound` with
  `--build`.
- All four projects' baselines and step-0 counts. Every monorepo package is
  green at baseline in both its build and spec configurations, verified
  twice, with fresh buildinfo per run.
- The four crashes and their attribution to `arrid`. Re-run after a source
  restore, still 4. The `noarrid` / `noarrays` / `nosynvar` grid separates
  `arrid` from the `arrays` gate cleanly, and the 11-line witness reproduces
  in isolation with two non-crashing reductions bracketing it.
- The codemod result on the monorepo, including the rebuilt declarations and
  the byte-copy restore that returns baseline 0 and sound 71.
- `--sound` not forcing `checkJs` (identical counts with `checkJs` off).
- `strict` defaulting to true in this build, cross-checked against real
  `tsc` 6.0.3 on preact.
- The three-way reference-resolution result, with `--listFiles` naming the
  resolved file in each state and identical diagnostic sets in two of them.
- The decorator witnesses. Baseline 0 for the six-case file, so every
  reported diagnostic is `--sound`'s.
- The overlay's effect on all three new kinds, each measured with its own
  baseline run.
- The types-only no-op, on both the declarations-only and
  declarations-plus-test programs.

**Medium confidence.**

- **The (a) and (e) drops on the monorepo (24 and 7).** Post-process, each
  diagnostic traced to its target declaration by reading the source. The 15
  eOPT cascades were classified by hand, not by the target-type proxy, which
  round 5 showed misclassifies. A `.d.ts`-versus-own-source call on an
  inline structural target is a judgement in 3 cases.
- **commander's freshness credit (7 diagnostics).** Credited by inspection
  against §B.3's named shapes, not measured; the alias-count rule is not
  implementable with this build.
- **The 45.1 and 49.3 per 1000 figures for kind 2.** Both are measured, but
  both are against a baseline that carries a prototype `checkJs` parity gap
  (+10 on commander, +6 to +11 on preact). The `--sound` delta is a set
  difference and is unaffected; the absolute total-to-green is 10 too high
  on commander.
- **preact's total-to-green of 493.** I did not run (e) on preact's 451
  no-gate diagnostics, because no value-flow relation owns them. The number
  is step 0 minus the codemod's 1, and the (a) reading is a bracket of
  [470, 493] pending question 2.

**Unknowns, in the order they should be closed.**

1. **Where exactly does `compareTypesIdentical` recurse?** The witness is
   11 lines and the stack names `relater.go:367`, but the cycle is not
   identified. Until it is, "R4 needs a depth bound" is a diagnosis, not a
   fix.
2. **How large is the strict-family cost across kind 2 generally?** Two
   projects, one green and one not, both deliberately below the strict
   family. Whether that is typical of JSDoc codebases or particular to these
   two is not measured.
3. **Whether `zod-validator`'s 6.25x memory is zod v4's declarations or its
   own 242 lines.** The package reports 0 diagnostics, so the cost is
   entirely in relation work over an imported `.d.ts`. That points at the
   dependency, but no per-relation count was taken.
4. **`zod-openapi`'s spec config: 17.2 s, 4.5 GB, 187 diagnostics, 4
   `TS2589`.** Measured once. This is the worst single result in this
   document and it was not attributed to a gate.
5. **Whether an `attested` tier is buildable for a DefinitelyTyped folder.**
   §A.2 names the tier; nothing in it is implemented, and `semver` is the
   obvious first test case.
