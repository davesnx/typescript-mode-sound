# Escape hatches: what sound mode costs if it bans `any` and `as`

Council topic 02. Read-only study of TypeScript's escape hatches, what they
cost in soundness, how often real code uses them, and what a sound mode must
give back.

## Summary

1. TypeScript's own design goals list "apply a sound or provably correct type
   system" as a **non-goal**. The escape hatches are not bugs; they are the
   stated trade-off.
2. The `as T` "sufficiently overlaps" rule is much weaker than its name
   suggests. It is `isTypeComparableTo` in **either direction**, on a
   **base-widened** source type (`tsc/internal/checker/checker.go:12503`,
   `:12507`). Every downcast passes.
3. `x as never` type checks for any `x`, and `never` is assignable to every
   type. This is a one-token universal cast, verified at `p43-never-cast.ts`.
4. `satisfies` is **not** sound. It uses plain assignability
   (`checker.go:10933`), so bivariant methods pass through it. Verified at
   `p39-satisfies-bivariance.ts`.
5. `!`, `!:`, `x is T`, `asserts x is T`, `declare` and every `.d.ts` are
   **completely unchecked**. The checker records the claim and moves on.
6. 45 probes were built and run against the repo's Go compiler. 36 type check
   clean under `--strict` and throw at runtime.
7. Measured: `lib.es5.d.ts` has 39.6 `any` per 1000 lines; `lib.dom.d.ts` has
   24.7. Real library code: 9.2 `any` and 7.6 `as` per 1000 lines. Real
   application code: 2.1 `any` and 4.1 `as`.
8. A hand-classified sample of 50 `as` sites: 12 % survive sound mode
   unchanged, 27 % are inference gaps, 27 % are untyped boundaries, 16 % are
   downcasts after a real check, 18 % are genuinely unsound.
9. Sound languages replace unchecked casts with four things: a runtime-checked
   cast that returns an option, pattern matching that narrows, a decoder at
   the untyped boundary, and one greppable unsafe construct.
10. The dominant cost is not `any`. It is the **untyped boundary** (JSON,
    `fetch`, DOM, `.d.ts`) plus **inference gaps**. Better inference and a
    fixed `lib.d.ts` remove more than half the casts before any migration
    work starts.

**Verification.** Compiler built from `tsc/` at version `7.1.0-dev`. Probes
are in
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/escapes/`.
Each probe was type checked with
`tsc-bin-escapes --noEmit --strict --target es2020 --lib es2020,dom <file>`
and run with `node --experimental-transform-types <file>` (Node v22.22.3).

---

## 1. Inventory of escape hatches

### 1.1 The exact `as T` rule, read from the checker

`as T` and `<T>expr` both reach `checkAssertion`
(`tsc/internal/checker/checker.go:12473`). The overlap test happens later, in
`checkAssertionDeferred` (`checker.go:12501`):

```go
12503: exprType := c.getRegularTypeOfObjectLiteral(c.getBaseTypeOfLiteralType(c.assertionLinks.Get(node).exprType))
12504: targetType := c.getTypeFromTypeNode(typeNode)
12505: if !c.isErrorType(targetType) {
12506:     widenedType := c.getWidenedType(exprType)
12507:     if !c.isTypeComparableTo(targetType, widenedType) {
...
12512:         c.checkTypeComparableTo(exprType, targetType, errNode, diagnostics.Conversion_of_type_0_to_type_1_may_be_a_mistake_because_neither_type_sufficiently_overlaps_with_the_other_If_this_was_intentional_convert_the_expression_to_unknown_first)
```

Four separate weakenings, in order:

| Step | Code | Effect |
|---|---|---|
| Source is base-widened | `getBaseTypeOfLiteralType` at `checker.go:12503` | `"a"` becomes `string`, `42` becomes `number`. So `"a" as "b"` and `99 as Status` both pass. |
| Source is widened again | `getWidenedType` at `checker.go:12506` | Fresh literal and `null`/`undefined` inference types widen. |
| The test runs target-to-source | `isTypeComparableTo(targetType, widenedType)` at `checker.go:12507` | The **target** is the source of the relation. So a downcast is tested as an upcast, which always succeeds. |
| The relation is tried in both directions | `relater.go:180` | `if relation == c.comparableRelation && target.flags&TypeFlagsNever == 0 && c.isSimpleTypeRelatedTo(target, source, ...) \|\| c.isSimpleTypeRelatedTo(source, target, ...)` |

Inside `isSimpleTypeRelatedTo` (`relater.go:205`), three lines make the rule
almost vacuous:

```go
208: if t&TypeFlagsAny != 0 || s&TypeFlagsNever != 0 || source == c.wildcardType {
209:     return true
211: if t&TypeFlagsUnknown != 0 && !(relation == c.strictSubtypeRelation && s&TypeFlagsAny != 0) {
212:     return true
261:     if s&TypeFlagsAny != 0 { return true }    // assignable or comparable relation
```

So `any` is related to everything in both directions, `unknown` accepts
everything, and `never` is related to everything as a source.

`as const` skips the test completely. `checkAssertion` returns at
`checker.go:12493` before the deferred check is ever queued.

### 1.2 What the rule accepts and rejects

Grid probe `p42-overlap-grid.ts`, 20 cases, one compiler run. Verified output:

```
p42-overlap-grid.ts(17,13): error TS2352: Conversion of type 'number' to type 'string' ...
p42-overlap-grid.ts(20,13): error TS2352: Conversion of type 'Dog' to type 'Cat' ...
p42-overlap-grid.ts(21,13): error TS2352: Conversion of type 'A' to type 'B' ...
p42-overlap-grid.ts(26,13): error TS2352: Conversion of type 'number[]' to type 'string[]' ...
p42-overlap-grid.ts(28,13): error TS2352: Conversion of type '(x: number) => void' to type '(x: string) => void' ...
p42-overlap-grid.ts(33,13): error TS2352: Conversion of type 'null' to type 'string' ...
```

| Cast | Result | Sound? |
|---|---|---|
| `num as string` | rejected | n/a |
| `anim as Dog` (supertype to subtype) | **accepted** | no |
| `dog as Animal` (subtype to supertype) | accepted | yes |
| `dog as Cat` (sibling classes) | rejected | n/a |
| `a as B` (disjoint object types) | rejected | n/a |
| `a as {a:number; extra:string}` (adds a field) | **accepted** | no |
| `str as "GET" \| "POST"` | **accepted** | no |
| `lit as "b"` (`"a"` to `"b"`) | **accepted** | no |
| `num as 42` | **accepted** | no |
| `arrN as string[]` | rejected | n/a |
| `arrN as readonly number[]` | accepted | yes |
| `fnN as (x:string)=>void` | rejected | n/a |
| `unk as A` | **accepted** | no |
| `anyv as A` | **accepted** | no |
| `a as any` | accepted | yes, but poisons everything downstream |
| `a as unknown` | accepted | yes |
| `nul as string` | rejected | n/a |
| `num as never` | **accepted** | no, and `never` then flows anywhere |
| `a as A & B` | **accepted** | no |
| `num as string \| number` | accepted | yes |

The `as never` case is the most useful single finding. Probe
`p43-never-cast.ts` type checks clean and throws:

```ts
const num: number = 42;
const n1 = num as never;      // accepted: `never` is comparable to every type
const s: string = n1;         // accepted: `never` is assignable to every type
console.log(s.toUpperCase()); // TypeError: s.toUpperCase is not a function
```

`as never` is shorter than `as unknown as T` and reaches the same place. A
sound mode that bans `as unknown as T` must ban this too.

### 1.3 Full inventory, with verified probes

Column meaning: **TC** = type checks clean under `--strict`. **RT** = the
observed runtime failure. Every row marked `CLEAN` was confirmed by the
compiler run listed in §1.4.

| # | Hatch | Probe | TC | RT |
|---|---|---|---|---|
| 1 | explicit `any` | `p01-any.ts` | CLEAN | `TypeError: r.toUpperCase is not a function` |
| 2 | `JSON.parse` returns `any` | `p02-jsonparse.ts` | CLEAN | `TypeError: c.port.toFixed is not a function` |
| 3 | `catch (e: any)` | `p03-catch-any.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'length')` |
| 4 | `catch (e)` then `e as Error` | `p04-catch-unknown.ts` | CLEAN | no throw; prints `undefined` (silent wrong value) |
| 5 | `catch (e)` then `e.message` | `p05-catch-direct.ts` | `TS18046: 'e' is of type 'unknown'` | sound already |
| 6 | `Function` type | `p06-function-type.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 7 | index signature returning `any` | `p07-indexsig-any.ts` | CLEAN | `TypeError: s.toUpperCase is not a function` |
| 8 | `arguments` | `p08-arguments.ts` | CLEAN | `TypeError: arguments[0].toUpperCase is not a function` |
| 9 | `as T` downcast | `p09-as-overlap.ts` | CLEAN | `TypeError: d.bark is not a function` |
| 10 | `as T` unrelated | `p10-as-unrelated.ts` | `TS2352` | caught |
| 11 | `as unknown as T` | `p11-as-double.ts` | CLEAN | `TypeError: s.toUpperCase is not a function` |
| 12 | `string as "GET"\|"POST"` | `p12-as-literal-union.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 13 | non-null `!` | `p13-nonnull.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 14 | definite assignment `!:` | `p14-definite-assign.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'query')` |
| 15 | `satisfies` type mismatch | `p15-satisfies.ts` | `TS2322` + `TS2353` | caught |
| 16 | `@ts-ignore` | `p16-tsignore.ts` | CLEAN | `TypeError: s.toUpperCase is not a function` |
| 17 | `declare` trust | `p17-declare.ts` | CLEAN | `TypeError: getName(...).toUpperCase is not a function` |
| 18 | lying `x is T` | `p18-guard-lies.ts` | CLEAN | `TypeError: a.bark is not a function` |
| 19 | empty `asserts x is T` | `p19-asserts.ts` | CLEAN | `TypeError: x.toUpperCase is not a function` |
| 20 | `keyof any` key | `p20-keyof-any.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 21 | `Object.keys` cast | `p21-objectkeys.ts` | CLEAN | `TypeError: p[k].toFixed is not a function` |
| 22 | `in` narrowing on a lie | `p22-in-narrow.ts` | CLEAN | `TypeError: v.x.toFixed is not a function` |
| 23 | overload vs implementation | `p23-overloads.ts` | CLEAN | `TypeError: n.toFixed is not a function` |
| 24 | `eval` returns `any` | `p24-eval.ts` | CLEAN | `TypeError: s.toUpperCase is not a function` |
| 25 | `strictBindCallApply` off | `p25-bindcallapply.ts` | `TS2345` on; CLEAN off | `TypeError: name.toUpperCase is not a function` |
| 26 | `getElementById` cast | `p26-getelementbyid.ts` | CLEAN | `TypeError: Cannot read properties of null (reading 'value')` |
| 27 | `e.target as HTMLInputElement` | `p27-eventtarget.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'trim')` |
| 28 | `reduce` with `{} as T` | `p28-reduce.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 29 | `res.json()` returns `any` | `p29-fetchjson.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'trim')` |
| 30 | cast hides array invariance | `p30-as-invariance.ts` | CLEAN | `TypeError: nums[3].toFixed is not a function` |
| 31 | object literal `as Interface` | `p31-as-object-literal.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 32 | `@ts-expect-error` | `p32-ts-expect-error.ts` | CLEAN | `TypeError: s.toUpperCase is not a function` |
| 33 | `as const` | `p33-as-const.ts` | CLEAN | no throw (sound) |
| 34 | `as` upcast | `p34-upcast.ts` | CLEAN | no throw (sound) |
| 35 | `Array.isArray` on `readonly T[]` | `p35-array-isarray.ts` | `TS2322` | over-strict, not unsound |
| 36 | `Object.entries` leak | `p36-objectentries.ts` | CLEAN | `TypeError: v.toFixed is not a function` |
| 37 | `useRef<T>(null)` then `!` | `p37-useref.ts` | CLEAN | `TypeError: Cannot read properties of null (reading 'value')` |
| 38 | `Record<keyof any, V>` lookup | `p38-keyof-any-index.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 39 | `satisfies` + bivariance | `p39-satisfies-bivariance.ts` | CLEAN | `TypeError: e.toUpperCase is not a function` |
| 40 | `as` over generic spread | `p40-spread-cast.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toFixed')` |
| 41 | `.d.ts` lies about a `.js` file | `dts/consumer.ts` | CLEAN | `TypeError: c.port.toFixed is not a function` |
| 42 | overlap grid | `p42-overlap-grid.ts` | 6 of 20 rejected | see §1.2 |
| 43 | `x as never` | `p43-never-cast.ts` | CLEAN | `TypeError: s.toUpperCase is not a function` |
| 44 | `"a" as "b"` | `p44-literal-literal.ts` | CLEAN | type-level only |
| 45 | `99 as Status` | `p45-enum-range.ts` | CLEAN | `TypeError: Cannot read properties of undefined (reading 'toUpperCase')` |

### 1.4 Notes on specific rows

**`satisfies` is not sound (row 39).** `checkSatisfiesExpression`
(`checker.go:10925`) calls
`checkTypeAssignableToAndOptionallyElaborate(exprType, targetType, ...)` at
`checker.go:10933`. It inherits every assignability hole. A method with a
narrower parameter passes, because methods compare bivariantly:

```ts
type Handler = { handle(e: string | number): void };
const h = { handle(e: string) { console.log(e.toUpperCase()) } } satisfies Handler;
const use: Handler = h;
use.handle(42);   // TypeError: e.toUpperCase is not a function
```

`satisfies` is still an improvement on `as`: it never changes the expression's
type and it keeps excess-property checking. Call it "assignability-sound", not
"sound".

**Non-null `!` is not checked at all (row 13).** `checkNonNullAssertion`
(`checker.go:10803`) is three lines:
`return c.GetNonNullableType(c.checkExpression(node.Expression()))`. There is
no test, no diagnostic, and no record that a claim was made.

**Type predicates are not checked (rows 18, 19).** `checkTypePredicate`
(`checker.go:3099`) only tests that the predicate type is assignable to the
parameter type (`checker.go:3122`). The **body is never read**. A guard whose
body is `return true` is accepted. TypeScript 5.5 added inference of
predicates from simple bodies (`getTypePredicateFromBody`,
`checker.go:20857`), but an explicit annotation still overrides it with no
check.

**Overload implementation checking is weak (row 23).**
`isImplementationCompatibleWithOverload` (`checker.go:3739`) accepts a return
type related **in either direction** (`checker.go:3745`), then calls
`isSignatureAssignableTo` with `ignoreReturnTypes=true`
(`checker.go:3746`). Two overloads with incompatible return types can share
one `any`-returning implementation.

**`strictBindCallApply` off (row 25).** `getGlobalStrictFunctionType`
(`checker.go:25063`) returns `c.globalFunctionType` when the flag is off, so
`call`, `apply` and `bind` accept anything and return `any`. Verified: the
probe errors with `--strict` and type checks clean with
`--strict --strictBindCallApply false`.

**`in` narrowing is sound in itself (row 22).** The failure comes from the
cast that built the lying object. `in` narrowing does not verify the property
type, only presence. On an honest value it is safe.

---

## 2. Measured prevalence

Method: a comment-stripping and string-stripping counter, then regular
expressions on the remaining code. Script:
`scratchpad/count.mjs`. Counts were cross-checked against plain `grep` on
sample files. Numbers are `count / count-per-1000-lines`.

### 2.1 Bundled lib files

| File | Lines | `any` | `unknown` | `x is T` | `Function` | `declare` | `as` | `!` | `@ts-ignore` |
|---|---|---|---|---|---|---|---|---|---|
| `lib.es5.d.ts` | 4 600 | 182 / **39.6** | 26 / 5.7 | 4 / 0.9 | 14 / 3.0 | 44 / 9.6 | 0 | 0 | 0 |
| `lib.dom.d.ts` | 45 126 | 1 115 / **24.7** | 7 / 0.2 | 3 / 0.1 | 3 / 0.1 | 932 / 20.7 | 0 | 0 | 0 |
| all bundled libs | 75 333 | 2 238 / 29.7 | — | — | — | — | 0 | 0 | 0 |

Declaration files have no expressions, so `as`, `!` and the suppression
comments are all zero by construction. Their whole surface is the `declare`
trust boundary. `lib.dom.d.ts` alone is 932 trusted declarations.

### 2.2 This repository's own TypeScript sources

| Group | Lines | `any` | `unknown` | `as` | `as any as` | `as const` | `!` | `!:` | `x is T` | `JSON.parse` | `@ts-ignore` |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `packages/**/src` hand-written | 27 733 | 108 / 3.9 | 86 / 3.1 | 235 / **8.5** | 26 / 0.9 | 9 / 0.3 | 36 / 1.3 | 58 / 2.1 | 152 / 5.5 | 6 / 0.2 | 0 |
| `packages/**/src/*.generated.ts` | 13 060 | 465 / **35.6** | 220 / 16.8 | 855 / **65.5** | 210 / **16.1** | 0 | 3 / 0.2 | 0 | 616 / 47.2 | 0 | 0 |
| `packages/**/test` | 20 677 | 4 / 0.2 | 53 / 2.6 | 211 / 10.2 | 38 / 1.8 | 8 / 0.4 | 616 / **29.8** | 0 | 0 | 5 / 0.2 | 3 / 0.1 |
| shipped `.d.ts` in `packages` | 1 469 | 64 / **43.6** | 0 | 0 | 0 | 0 | 0 | 23 / 15.7 | 0 | 0 | 0 |

Two results matter here. **Generated code is the worst offender by a wide
margin**: 65.5 casts and 16.1 double casts per 1000 lines. A code generator is
the easiest thing to fix, because one template change removes hundreds of
sites. **Test code holds almost all the `!`**: 29.8 per 1000 lines against 1.3
in source. Tests know their own fixtures, so an `assertDefined` helper covers
them.

### 2.3 Real projects

Fetched from `raw.githubusercontent.com`. Library-shaped code and
application-shaped code behave differently, so they are reported separately.

**Library code**, 18 003 lines across 8 projects: zod, n8n, NestJS,
TanStack Query, SWR, VS Code (`extHostTypes`), the VS Code ESLint extension
(client and server), Directus, Grafana.

| Metric | Count | Per 1000 lines |
|---|---|---|
| `any` | 166 | 9.2 |
| `unknown` | 100 | 5.6 |
| `as T` | 137 | 7.6 |
| `as any as T` | 2 | 0.1 |
| `as const` | 5 | 0.3 |
| `!` | 30 | 1.7 |
| `!:` | 10 | 0.6 |
| `x is T` | 9 | 0.5 |
| `asserts` | 7 | 0.4 |
| `JSON.parse` | 36 | 2.0 |
| `Object.keys/entries/values/assign` | 11 | 0.6 |
| `@ts-ignore` | 2 | 0.1 |
| `eslint-disable` | 27 | 1.5 |

**Application code**, 18 202 lines across 3 projects: Excalidraw
(`components/App.tsx`, 14 176 lines), VS Code (`editorGroupView`,
`suggestWidget`), Immich.

| Metric | Count | Per 1000 lines |
|---|---|---|
| `any` | 39 | 2.1 |
| `unknown` | 1 | 0.1 |
| `as T` | 75 | 4.1 |
| `as any as T` | 0 | 0.0 |
| `as const` | 7 | 0.4 |
| `!` | 35 | 1.9 |
| `x is T` | 3 | 0.2 |
| `JSON.parse` | 15 | 0.8 |

Per-project observations:

- **VS Code** is the strictest sample. `editorGroupView.ts` (2 300 lines) has
  zero `any`, zero `!`, and 4 casts. Confirmed by direct `grep`: `!.` appears
  zero times. A mature codebase already lints these away.
- **Excalidraw** carries 34 of the 35 application `!` uses and 68 of the 75
  casts. Ten of its `as any` uses are one pattern: non-standard `gesturestart`
  and `gesturechange` events that `lib.dom.d.ts` does not declare.
- **NestJS** `express-adapter.ts` is the `any` outlier at 62.7 per 1000 lines.
  It adapts one framework's `.d.ts` to another's interface, which is exactly
  the boundary case.

### 2.4 Classification of `as` uses

A random sample of 50 `as` sites from all 13 fetched files (seed 7), read with
four lines of context and classified by hand. Sample script:
`scratchpad/sample.py`.

| Class | Count | Share | Fate in sound mode |
|---|---|---|---|
| `as const` | 5 | 10 % | works unchanged |
| upcast to a supertype | 1 | 2 % | works unchanged |
| **inference gap**: the value already has the right runtime shape; the checker lost it | 13 | 27 % | better inference or a typed lib helper removes it |
| **untyped boundary**: env var, `fetch`, DOM event, `.d.ts` mismatch | 13 | 27 % | needs a decoder or a `lib.d.ts` fix |
| **downcast after a real check** the checker cannot see | 8 | 16 % | needs the checker to narrow, or a guard |
| **downcast with no check**: genuinely unsound | 9 | 18 % | needs a guard, a decoder, or the unsafe construct |
| import rename, not a cast | 1 | — | excluded |

Representative sites:

- Inference gap: `new Map(scene.getElementsMapIncludingDeleted()) as SceneElementsMap`
  (`excalidraw-core-App.tsx:5451`); `Object.keys(IMAGE_MIME_TYPES) as (keyof typeof IMAGE_MIME_TYPES)[]`
  (`:12951`); `(0 as Radians)` (`:7127`); `extractedVersion.includes(v as string)`
  (`nest-express-adapter.ts:426`).
- Untyped boundary: `env['PUBLIC_URL'] as string`
  (`directus-app.ts:282`, and 6 more in the same file);
  `(event as FontFaceSetLoadEvent).fontfaces` (`excalidraw:4018`);
  `err as Error` (`swr-use-swr.ts:659`);
  `router.use(handler as any)` (`nest-express-adapter.ts:161`).
- Downcast after a real check: `element as NonDeleted<ExcalidrawTextContainer>`
  after `if (hasBoundTextElement(element))` (`excalidraw:9892`);
  `(value as INodeParameters[])` after `if (Array.isArray(value))`
  (`n8n-NodeHelpers.ts:1759`); `key as PropertyKey` after
  `util.propertyKeyTypes.has(typeof key)` (`zod-schemas.ts:3510`).
- Downcast with no check: `(propertyValue as number) > targetValue`
  (`n8n-NodeHelpers.ts:374`); `options!.find(...) as INodePropertyCollection`
  (`:1021`); `filter as unknown as NodeParameterValue` (`:889`);
  `element as ExcalidrawElbowArrowElement` after only `if (element)`
  (`excalidraw:11758`).

---

## 3. How other languages handle casts and dynamic types

| Language | Unchecked cast | Checked downcast | Dynamic type | Boundary discipline |
|---|---|---|---|---|
| Rust | `unsafe { transmute::<A,B>(x) }`; `as` only for numeric and pointer casts | `Any::downcast_ref::<T>()` returns `Option<&T>` | `Box<dyn Any>` | `serde` at the edge; `unsafe` blocks are greppable |
| OCaml | `Obj.magic`, culturally banned | none; variants plus exhaustive matching | none | explicit parsers and `ppx` derivers |
| Haskell | `unsafeCoerce` (module `Unsafe.Coerce`) | `Data.Typeable.cast :: a -> Maybe b` | `Data.Dynamic` | `aeson` decoders |
| Kotlin | none | `as` throws `ClassCastException`; `as?` returns `null` | `Any` | smart casts narrow after `is` |
| Swift | `unsafeBitCast` | `as?` returns optional; `as!` traps | `Any`, `AnyObject` | `Codable` |
| C# | none in safe code | `as` returns `null`; `(T)x` throws `InvalidCastException` | `dynamic`, opt-in per expression | `System.Text.Json` |
| Dart | none | `as` is runtime-checked and throws `TypeError` | `dynamic` | `json_serializable` |
| Flow | `x as any as T` (documented as the unsafe escape) | none; `as` widens or verifies only | `any` versus `mixed` (a real top type) | libdefs and `[untyped]` globs are trusted |
| Sorbet | `T.unsafe` | `T.cast` and `T.must` are assumed statically, checked at runtime | `T.untyped` | RBI files trusted statically only |
| Elm | **none** | none | none | ports plus `Json.Decode`, all failures handled |
| PureScript | `unsafeCoerce` in `Unsafe.Coerce` | none | `Foreign` | `Foreign` decoders |
| Gleam | one named unsafe coerce, documented as an FFI escape | `gleam/dynamic/decode` returns a result | `Dynamic` | `@external` plus decoders |
| ReScript | `Obj.magic`, `%raw` (deprecated for removal in 13) | none | none | `external` declarations |
| Typed Racket | none | contracts derived from types wrap every crossing | `Any` | blame names the untyped module at fault |

### 3.1 The extractable pattern

Four mechanisms replace the unchecked cast. Sound languages use all four; no
language uses fewer than three.

1. **A runtime-checked cast whose failure is visible in the type or the
   control flow.** Rust returns `Option`, Haskell returns `Maybe`, Gleam
   returns a result, Kotlin's `as?` returns `null`. Where the cast throws
   instead (Kotlin `as`, C# `(T)x`, Dart `as`, Swift `as!`), the throw is
   still a defined, reportable event, not silent corruption.
2. **Pattern matching or a type test that narrows.** Kotlin's smart casts,
   Swift's `if case`, OCaml and Haskell variant matching. The check and the
   narrowing are one construct, so they cannot drift apart. TypeScript splits
   them: `x is T` claims the narrowing and never checks it.
3. **A decoder at the untyped boundary.** Elm's `Json.Decode`, Rust's
   `serde`, Haskell's `aeson`, Gleam's `dynamic/decode`. The decoder is
   ordinary checked code, so there is nothing to trust.
4. **One explicitly unsafe, greppable, auditable construct.** Rust's `unsafe`,
   Haskell's and PureScript's `unsafeCoerce`, OCaml's `Obj.magic`, Sorbet's
   `T.unsafe`. It is always named "unsafe" or "magic". No language spells it
   with two characters.

Two facts are worth carrying into the design:

- **Kotlin's smart-cast restriction** is directly relevant. Kotlin refuses to
  narrow a `var` property, because another actor can change it between the
  check and the use. TypeScript narrows mutable properties freely.
- **Typed Racket measured the cost of full runtime contracts** at a mean over
  30x and a worst case over 100x (Takikawa et al., POPL 2016). That rules out
  contracts at every boundary for a compiler that plans no runtime insertion.
  It does not rule out a decoder that the programmer writes and calls.

---

## 4. The opposite trade-off for sound mode

### 4.1 `any` is removed; `unknown` is the top type

Every untyped input produces `unknown`: `JSON.parse`, the `catch` variable,
`eval` (banned outright), `Function` (banned outright), an index signature
with no declared value type, and every value crossing from a declaration file
that sound mode has not wrapped.

```ts
// reject
let x: any = load();          // `any` is not a type in sound mode
// accept
let x: unknown = load();
if (typeof x === "string") x.length;
```

**Soundness argument.** `unknown` has no members and is assignable only to
`unknown`. Every use needs a narrowing step that the checker verifies.
`any` fails soundness twice: it is assignable **from** everything and **to**
everything (`relater.go:208`, `relater.go:261`), so it is simultaneously top
and bottom. No consistent type system has that.

### 4.2 `as T` only for upcasts and `as const`

Replace `isTypeComparableTo(target, widenedSource)` with
`isTypeAssignableTo(source, target)`, with no base-widening and no reverse
direction. `as const` keeps its current behaviour.

```ts
// accept: T is a supertype of the source
const a = dog as Animal;
const cfg = { port: 8080 } as const;
const wide = nums as readonly number[];
// reject: every downcast
const d = anim as Dog;          // use instanceof
const m = raw as Method;        // use a decoder or a discriminant check
const p = { x: 1 } as Point;    // missing y
const n = num as never;         // `never` is not a target
const s = num as unknown as string;   // double cast
```

**Soundness argument.** If `source <: target`, the assertion adds no claim the
checker has not already proved. It is a pure annotation. Every other direction
is a claim about a value the checker cannot see.

### 4.3 `!` and `!:` are removed

```ts
// reject
const el = document.getElementById("x")!;
private conn!: Connection;
// accept
const el = document.getElementById("x");
if (el === null) throw new Error("missing #x");
el.textContent = "hi";
// accept: an explicit, checked unwrap in the standard library
const el2 = assertDefined(document.getElementById("x"), "missing #x");
```

`assertDefined` ships in the sound base library:

```ts
declare function assertDefined<T>(x: T | null | undefined, msg?: string): T;
```

**Soundness argument.** `assertDefined` is a real function with a real runtime
check. `!` is a claim with no check
(`checker.go:10803`). The type `T | null | undefined -> T` is honest, because
the function throws on the cases it cannot return.

For `!:` on class fields, sound mode has two accept paths: initialise in the
constructor, or declare the field as `T | undefined` and narrow at each use.
A third path, a `@lateinit`-style marker checked by a definite-assignment
analysis over the constructor and every method, is listed as an open question
because the analysis is not cheap.

### 4.4 User-defined type guards

`x is T` is **not sound today**. The body is never read
(`checker.go:3099`); only the predicate type is checked against the parameter
type (`checker.go:3122`). Three options:

| Option | Cost | Soundness |
|---|---|---|
| (a) Check the guard body: require the body to be a conjunction of checks the checker can verify (`typeof`, `instanceof`, discriminant equality, recursive guard calls, `Array.isArray`) | High implementation cost. Rejects hand-written guards over deep shapes | Sound for the accepted subset |
| (b) Infer the predicate, never accept an annotation: extend `getTypePredicateFromBody` (`checker.go:20857`) to all guard positions and drop the explicit `x is T` form | Medium. Rejects any guard whose body the inferencer cannot follow | Sound |
| (c) Keep `x is T` but mark it as trusted: spell it `unsafe x is T`, count it in the unsoundness report | Low | Not sound, but honest and greppable |

**Recommendation: (b) as the default, (c) as the fallback.** Most real guards
are shallow. In the measured sample, guards are 0.5 per 1000 lines in library
code and 0.2 in application code, so the migration surface is small. `zod`
and every other schema library replaces the deep cases with a decoder, which
is checked code and needs no predicate at all.

`asserts x is T` gets the same treatment. An empty body is accepted today
(`p19-asserts.ts`). Sound mode should accept `asserts` only on a function
whose body provably throws on the complement, which is option (a) restricted
to the `never` return path.

### 4.5 Declaration files are a listed, auditable trust boundary

A `.d.ts` value enters as declared. That is unavoidable: no checker can verify
JavaScript it never sees (probe `dts/consumer.ts`). What changes is the
bookkeeping.

- Every declaration file is listed in a manifest with a content hash.
- The compiler reports the count and the list on every build.
- A declaration file may be marked `trusted` (accept as written) or `wrapped`
  (the project ships one adapter module per library; only the adapter may
  import the raw declarations).
- `declare global` and module augmentation of another sound-mode module are
  rejected. Augmentation of a trusted ambient module stays.

**Soundness argument.** This recovers **blame**, not soundness. If a runtime
failure happens, the manifest names the boundary that could have produced it.
That is Wadler and Findler's blame discipline applied statically: the typed
region is never at fault, and the report says which untyped region is.

### 4.6 One explicit unsafe construct

```ts
declare function unsafeCast<T>(x: unknown, reason: string): T;
```

- One name, greppable, `unsafe` in the name.
- The `reason` argument is required, so every use documents itself.
- Only allowed in a file with a `// @sound-unsafe` pragma at the top, so
  review can be scoped per file.
- Counted and listed in a build summary: "17 unsafe casts in 4 files".

```ts
// accept
const cfg = unsafeCast<Config>(raw, "trusted internal config, validated by CI");
// reject
const cfg = raw as unknown as Config;
const cfg = raw as never;
```

**Soundness argument.** None. It is deliberately the one unsound construct,
and it is the only one. The value is that the unsoundness surface of a
codebase becomes one `grep` and one build-report number, instead of `any`,
`as`, `!`, `!:`, `x is T`, `asserts`, `@ts-ignore` and `declare` scattered
through 100 000 lines.

---

## 5. What breaks, and how to migrate

### 5.1 Migration split per hatch

Shares come from the §2.4 hand-classified sample and from the §2.2 and §2.3
counts. They are estimates from a 50-site sample plus 54 000 measured lines,
not a full census.

| Hatch | Survives as-is | Needs a guard or decoder | Needs `unsafeCast` | Migration aid |
|---|---|---|---|---|
| `as T` | 12 % (`as const`, upcasts) | 70 % (27 % inference gap, 27 % boundary, 16 % checked downcast) | 18 % | codemod to `unsafeCast`, then reduce file by file |
| `any` | 0 % | most, once `unknown` narrowing works | the rest | codemod `any` to `unknown`; the checker then names each unnarrowed use |
| `!` | 0 % | almost all: `assertDefined` or narrowing | rare | mechanical codemod to `assertDefined` |
| `!:` | 0 % | constructor initialisation or `T \| undefined` | rare | no codemod; hand work per class |
| `x is T` | inferable guards | deep guards become decoders | `unsafe x is T` | keep the guard, add `unsafe` |
| `asserts x is T` | provable throws | the rest | marked unsafe | small surface (0.4 per 1000 lines) |
| `@ts-ignore` | 0 % | — | replaced by `unsafeCast` at the exact expression | already rare (0.1 per 1000 lines) |
| `declare` / `.d.ts` | all, as a listed boundary | adapters for wrapped libraries | — | manifest plus per-library adapters |
| `Function`, `eval`, `arguments` | 0 % | real function types, rest parameters | — | already rare |
| `keyof any` | 0 % | `PropertyKey` with `noUncheckedIndexedAccess` | — | `lib.d.ts` change |

### 5.2 The specific patterns named in the brief

| Pattern | Today | Sound mode |
|---|---|---|
| `JSON.parse(s) as T` | returns `any`; probe `p02` throws | returns `unknown`; a decoder produces `T` |
| `await res.json() as T` | returns `any`; probe `p29` throws | returns `unknown`; same decoder |
| `document.getElementById(id) as HTMLInputElement` | probe `p26` throws on `null`; probe `p27` throws on the wrong element | a generic overload with a runtime tag check, see §5.3 |
| `e.target as HTMLInputElement` | probe `p27` throws | `e.currentTarget` is precisely typed from the listener target; `e.target` needs `instanceof HTMLInputElement` |
| `Object.keys(o) as (keyof T)[]` | probe `p21` throws | precise keys for a closed record; `string[]` otherwise, see §5.3 |
| `Object.entries(o)` | probe `p36` throws | same |
| `Array.isArray(x)` on `readonly T[]` | probe `p35` is a **false negative**, `TS2322` | fix the lib signature; related to microsoft/TypeScript#17002, whose original symptom was narrowing to `any[]`. In 7.1.0-dev it no longer narrows at all, so the hole became an over-strict error |
| `reduce(fn, {} as Record<K,V>)` | probe `p28` throws | `Map` with `.get(): V \| undefined`, or a total record built from a closed key set |
| `useRef<T>(null)` then `!` | probe `p37` throws | `assertDefined(ref.current)`, or a `useRef` variant with a non-null initial value |
| `catch (e)` | already `unknown` since TypeScript 4.4 | keep, mandatory; narrow with `instanceof Error` |

### 5.3 `lib.d.ts` changes sound mode should ship

1. **`JSON.parse`**: `parse(text: string, reviver?: ...): unknown`. Removes
   the highest-value silent trust boundary in networked code
   (2.0 `JSON.parse` per 1000 lines in library code).
2. **`Body.json`**: `json(): Promise<unknown>`.
3. **`getElementById`**: keep `HTMLElement | null`, and add a checked helper
   instead of a generic that lies:
   ```ts
   declare function queryAs<T extends Element>(
     root: ParentNode, selector: string, ctor: new (...a: never[]) => T
   ): T | null;   // runs `instanceof ctor` before returning
   ```
   A generic `getElementById<T extends HTMLElement>(id): T | null` would be
   **unsound**, because `T` is inferred from the call site and never checked.
   The constructor argument is what makes the check real.
4. **`Object.keys`**: for a closed record type, `(keyof T & string)[]`. For a
   type with an index signature or an open field set, keep `string[]`. This
   needs the nominal, closed-record work from the parallel study; without it
   the precise signature is unsound, as probe `p21` shows.
5. **`Object.entries`**: the same rule, and the value type must include the
   index-signature value type where one exists.
6. **`Object.assign`**: remove. Object spread with a checked record operation
   replaces it.
7. **`Array.prototype.reduce`**: keep the overloads, but the `{}` initial
   value pattern stops type checking once `as` is restricted. No lib change;
   a documented `Map`-based recipe instead.
8. **`Function`, `Object`**: remove both from the sound lib surface.
9. **`Array.isArray`**: `isArray(arg: unknown): arg is readonly unknown[]`, so
   it narrows `readonly T[]` as well.
10. **`noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`**: on, with
    no off switch. Index access returns `V | undefined`, which is what the
    runtime does.
11. **Event maps**: `addEventListener` must resolve the event type from the
    event name for every target, including `FontFaceSet` and `Document`. Ten
    of Excalidraw's `as any` uses are one missing pair of gesture events.

---

## 6. Interactions with the other council topics

**Variance and mutation.** A cast hides an invariance violation with no trace.
Probe `p30-as-invariance.ts` casts `number[]` to `(number | string)[]`, pushes
a string, and the original array's element is now the wrong type. If sound
mode makes arrays invariant but keeps `as`, the cast is the one hole that
undoes the whole change. Rules 2 and 6 must land in the same release as the
variance work, or the variance work buys nothing.

**Generic spread.** Probe `p40-spread-cast.ts` shows the pattern: a function
spreads a generic `T` with a `Partial<Full>` and asserts the result is `Full`.
The cast is doing the work that row polymorphism should do. Better spread
typing removes this class of cast; without it, rule 2 turns a working idiom
into an `unsafeCast`.

**Inference.** 27 % of the sampled casts are inference gaps. Cases:
`new Map(...)` losing a branded map type, `filter` not narrowing the element
type, `Object.keys` widening to `string`, a branded numeric literal like
`0 as Radians`, `includes` refusing a value it already accepts. Every
improvement to inference pays off twice: it removes a cast, and it removes the
reason a programmer reaches for the unsafe construct.

**Typed exceptions.** `catch (e)` is already `unknown`, which is the one place
TypeScript chose soundness over convenience. Probe `p05` confirms it. Probe
`p03` shows the remaining hole: `catch (e: any)` is still legal under
`--strict`. Sound mode must reject the `any` annotation on a catch clause.
Probe `p04` shows the quieter failure: `(e as Error).message` on a thrown
number prints `undefined` with no throw, so it never becomes a bug report.

**Nominal records.** Probe `p31-as-object-literal.ts` casts `{ x: 1 }` to a
two-field `Point` and the missing field throws. This is the exact operation
nominal records are meant to forbid. It passes today because the target is
comparable to the source in the reverse direction. Rule 2 is a precondition
for nominal records to mean anything.

---

## Proposed rules for sound mode

1. **`any` is not a type in sound-mode source.** `unknown` is the top type.
   Accept: `let x: unknown`. Reject: `let x: any`, `catch (e: any)`,
   an index signature with an `any` value type. A value typed `any` by an
   imported declaration file arrives as `unknown` unless the file's adapter
   gives it a real type.
2. **`as T` requires `source <: target`.** Implement as
   `isTypeAssignableTo(source, target)` with no base-widening
   (drop `getBaseTypeOfLiteralType` at `checker.go:12503`) and no reverse
   direction (drop the `comparableRelation` branch at `relater.go:180` for
   assertions). Accept: `dog as Animal`, `nums as readonly number[]`,
   `a as unknown`. Reject: `anim as Dog`, `str as Method`, `{x:1} as Point`,
   `num as 42`, `"a" as "b"`, `99 as Status`, `a as A & B`.
3. **`as const` is unchanged.** It is sound and it is the main sound use of
   the `as` keyword today (10 % of sampled sites).
4. **`never` is not a valid assertion target.** `x as never` is rejected.
   Without this rule, rule 2 is bypassed by four characters
   (probe `p43-never-cast.ts`).
5. **`as unknown as T` and every multi-step cast are rejected.** Rule 2
   applied at each step already rejects the second step. State the rule
   explicitly so the error message can point at the idiom.
6. **`!` and `!:` are removed.** Accept: a narrowing check, or
   `assertDefined(x, msg)` from the sound base library. Reject: `x!`,
   `private conn!: C`.
7. **`satisfies` is kept, and it becomes sound when assignability does.** It
   is not itself a hatch; it inherits the holes of the relation it uses
   (probe `p39`). No separate rule; fix assignability.
8. **`x is T` must be inferred from the body, not annotated.** Accept: a
   guard whose body is a verifiable conjunction of `typeof`, `instanceof`,
   discriminant equality, `Array.isArray`, and calls to other verified guards.
   Reject: an explicit `x is T` annotation on a body the checker cannot
   follow, unless spelled `unsafe x is T`.
9. **`asserts x is T` is accepted only when the body provably throws on the
   complement.** Reject an empty body (probe `p19`).
10. **`@ts-ignore` and `@ts-expect-error` are removed from sound-mode files.**
    They suppress a whole line. `unsafeCast` suppresses one expression and
    records what was claimed. `@ts-expect-error` may stay in test files that
    assert compiler errors.
11. **`Function`, `Object`, `eval`, `arguments`, `with` are rejected.**
    Replacements exist for all of them: a real function type, a real record,
    a rest parameter.
12. **`keyof any` is replaced by `PropertyKey` with mandatory
    `noUncheckedIndexedAccess`.** Probe `p38` shows the current hole:
    `Record<keyof any, number>` claims every key is present.
13. **`strictBindCallApply` is always on.** No flag (probe `p25`).
14. **Overload implementations are checked strictly.** Every overload's return
    type must be a supertype of the implementation's return type. Drop the
    "either direction" test at `checker.go:3745` and the
    `ignoreReturnTypes=true` at `checker.go:3746` (probe `p23`).
15. **Every declaration file is a listed, hashed trust boundary.** Reported on
    every build. `declare global` and cross-module augmentation of
    sound-mode modules are rejected.
16. **One unsafe construct: `unsafeCast<T>(x, reason)`.** Only in a file with
    a `// @sound-unsafe` pragma. Counted in a build summary.

---

## Cost table

| Rule | What breaks | Measured frequency | Migration aid |
|---|---|---|---|
| 1. no `any` | every `any` annotation; `JSON.parse`, `Function`, `eval`, `catch (e: any)`, `any`-typed index signatures; 2 238 uses in the bundled libs | libs 29.7 /kloc; repo generated 35.6; shipped `.d.ts` 43.6; real libraries 9.2; real apps 2.1 | codemod `any` to `unknown`; the checker then lists every use that needs narrowing |
| 2. `as` upcast only | every downcast; 70 % of sampled `as` sites | repo generated 65.5 /kloc; repo tests 10.2; repo src 8.5; real libraries 7.6; real apps 4.1 | codemod every rejected site to `unsafeCast`, then burn down by class: inference gaps first (27 %), then boundaries (27 %) |
| 3. `as const` kept | nothing | 10 % of sampled sites keep working | none needed |
| 4. no `as never` | the `as never` idiom | rare; found in no sampled file | error message points at `unsafeCast` |
| 5. no double cast | `as unknown as T`, `as any as T` | repo generated 16.1 /kloc; repo tests 1.8; repo src 0.9; real libraries 0.1; real apps 0.0 | one codemod to `unsafeCast` |
| 6. no `!` or `!:` | DOM lookups, `useRef`, test fixtures, late-initialised class fields | repo tests 29.8 /kloc; repo src `!` 1.3 and `!:` 2.1; real apps 1.9; real libraries 1.7 | `assertDefined` codemod for `!`; hand work for `!:` |
| 7. `satisfies` | nothing directly | 0 sites found in the sample | none |
| 8. inferred guards only | guards over deep shapes | real libraries 0.5 /kloc; real apps 0.2 | keep the guard, add `unsafe`, or move to a decoder |
| 9. checked `asserts` | empty and partial assertion functions | real libraries 0.4 /kloc | small surface |
| 10. no `@ts-ignore` | line suppressions | real libraries 0.1 /kloc; repo tests 0.1 | rewrite as `unsafeCast` at the exact expression |
| 11. no `Function` or `eval` | legacy call-forwarding code | `lib.es5.d.ts` 3.0 /kloc; real code 0.2–0.4 | real function types |
| 12. `keyof any` removed | open-key record lookups | low | `PropertyKey` plus `noUncheckedIndexedAccess` |
| 13. `strictBindCallApply` on | `call`, `apply`, `bind` on untyped functions | already on under `--strict` | none |
| 14. strict overloads | implementations typed `any` | repo generated code is the main holder | tighten the generator template |
| 15. `.d.ts` manifest | `declare global`, module augmentation | `lib.dom.d.ts` alone has 932 `declare` | one adapter module per wrapped library |
| 16. `unsafeCast` only | nothing; it is the new floor | target: under 1 per 1000 lines | build report gives the number to drive down |

**Two leverage points stand out from the measurements.**

- **Generated code.** 65.5 casts and 16.1 double casts per 1000 lines in this
  repository's own generated sources, against 8.5 and 0.9 in hand-written
  sources. One generator template fix removes roughly 1 000 sites.
- **Test code.** 616 of the repository's 655 non-null assertions are in tests
  (29.8 per 1000 lines against 1.3 in source). One `assertDefined` codemod
  clears them.

---

## Open questions for the designer

1. **Is `as` worth keeping at all?** Rule 2 reduces `as` to a pure annotation.
   Flow keeps it for exactly that. Would `satisfies` plus explicit type
   annotations cover every accepted use, letting sound mode drop the `as`
   keyword and remove a whole class of confusion?
2. **Does `unsafeCast` insert a runtime check when the target type is
   checkable?** For a primitive or a discriminated union the check is cheap
   and turns unsoundness into a defined throw. For a function type or a
   generic it is impossible. A partial runtime check is worse than none if
   programmers assume it is total. Typed Racket's 30x mean cost is the warning
   on the other side.
3. **How does `!:` migrate for real class hierarchies?** Dependency injection
   and framework-owned fields cannot always initialise in a constructor. Is a
   `@lateinit` marker with a definite-assignment analysis over the constructor
   and every method worth the implementation cost, or does `T | undefined`
   plus narrowing cover it?
4. **Which guard bodies does the inferencer accept?** Option (b) in §4.4 needs
   a precise list. `typeof`, `instanceof`, discriminant equality and
   `Array.isArray` are clear. Are `in` checks accepted, given they prove
   presence and not the property's type? Are recursive guard calls accepted?
5. **Can `Object.keys` be precise without nominal records?** Probe `p21`
   shows the precise signature is unsound while a wider object can flow into a
   narrower type through a variable. Does this rule depend on the nominal work
   landing first, and if so, what ships in the meantime?
6. **Who writes the `.d.ts` adapters for `@types/react` and
   `@types/node`?** A per-library adapter is the right design and it is a
   large amount of work. Is the answer a community registry, a generator, or
   a smaller set of sound-mode-native bindings for a chosen subset of npm?
7. **Is there a soundness ratchet?** Sorbet's per-file sigils let a codebase
   tighten one file at a time. Should sound mode be a per-file mode with a
   reported score, rather than a whole-program flag? The measured spread, from
   VS Code's zero to generated code's 65 casts per 1000 lines, argues for
   per-file.
8. **Does `unsafeCast` need a blame label?** Wadler and Findler's polarity
   distinguishes the producer from the consumer of a bad value. A `reason`
   string is documentation, not a label. Is a structured provenance label
   worth the extra machinery for a static-only checker?
9. **What error message does a rejected downcast produce?** This is the single
   most frequent new error in the migration (70 % of sampled `as` sites). It
   must name the specific replacement: a decoder, an `instanceof`, a
   discriminant check, or `unsafeCast`. A generic "assertion not allowed"
   message will drive people to `unsafeCast` for all of them.
10. **Do inference improvements ship before or after rule 2?** 27 % of
    sampled casts are inference gaps. Shipping rule 2 first converts them to
    `unsafeCast` and they will never be revisited. Shipping inference first
    makes the migration smaller and the `unsafeCast` count honest.

---

## References

**This repository's checker** (TypeScript 7.1.0-dev, Go port)

- `tsc/internal/checker/checker.go:12473` `checkAssertion`
- `tsc/internal/checker/checker.go:12489-12493` `as const` bypasses the overlap test
- `tsc/internal/checker/checker.go:12501-12515` `checkAssertionDeferred`, the "sufficiently overlaps" rule
- `tsc/internal/checker/checker.go:10803` `checkNonNullAssertion`, no check
- `tsc/internal/checker/checker.go:10925-10935` `checkSatisfiesExpression`, plain assignability
- `tsc/internal/checker/checker.go:3099-3142` `checkTypePredicate`, body never read
- `tsc/internal/checker/checker.go:3739-3749` `isImplementationCompatibleWithOverload`
- `tsc/internal/checker/checker.go:20857` `getTypePredicateFromBody`, inferred predicates
- `tsc/internal/checker/checker.go:25063-25068` `getGlobalStrictFunctionType`
- `tsc/internal/checker/relater.go:161-166` `isTypeComparableTo`, `areTypesComparable`
- `tsc/internal/checker/relater.go:169-203` `isTypeRelatedTo`, both-direction comparable test at line 180
- `tsc/internal/checker/relater.go:205-263` `isSimpleTypeRelatedTo`, `any`/`never`/`unknown` early returns

**TypeScript**

- [TypeScript Design Goals, non-goal 3: "Apply a sound or 'provably correct' type system"](https://github.com/microsoft/TypeScript/wiki/TypeScript-Design-Goals)
- [Type assertions, TypeScript Handbook](https://www.typescriptlang.org/docs/handbook/2/everyday-types.html#type-assertions)
- [`satisfies`, TypeScript 4.9 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-9.html)
- [Inferred type predicates, TypeScript 5.5 release notes](https://www.typescriptlang.org/docs/handbook/release-notes/typescript-5-5.html)
- [microsoft/TypeScript#17002: `Array.isArray` does not narrow `ReadonlyArray`](https://github.com/microsoft/TypeScript/issues/17002)
- [microsoft/TypeScript#26981: covariant assignability of type guard functions is unsound](https://github.com/microsoft/TypeScript/issues/26981)
- [Effective TypeScript, "The Hidden Side of Type Predicates"](https://effectivetypescript.com/2024/02/27/type-guards/)

**Other languages**

- [Flow, Type Casting Expressions: "Unsafe downcasts are not allowed"; the documented escape is `value as any as T`](https://flow.org/en/docs/types/casting/)
- [Sorbet, Type Assertions: `T.cast` is assumed statically and checked dynamically; `T.unsafe` is an escape hatch](https://sorbet.org/docs/type-assertions)
- [Sorbet, RBI files](https://sorbet.org/docs/rbi)
- [Kotlin, Type checks and casts: `as` throws `ClassCastException`, `as?` returns `null`, smart casts do not apply to `var` properties](https://kotlinlang.org/docs/typecasts.html)
- [Rust, `std::any`: `downcast_ref` returns `Option<&T>`](https://doc.rust-lang.org/std/any/index.html)
- [Rust, `std::mem::transmute`](https://doc.rust-lang.org/std/mem/fn.transmute.html)
- [Haskell, `Data.Typeable.cast :: a -> Maybe b`](https://hackage.haskell.org/package/base/docs/Data-Typeable.html)
- [Haskell, `Unsafe.Coerce`](https://hackage.haskell.org/package/base/docs/Unsafe-Coerce.html)
- [PureScript, `Unsafe.Coerce.unsafeCoerce`](https://pursuit.purescript.org/packages/purescript-unsafe-coerce/3.0.0/docs/Unsafe.Coerce)
- [Gleam, `gleam/dynamic/decode`](https://hexdocs.pm/gleam_stdlib/gleam/dynamic/decode.html)
- [ReScript, External (bind to any JS library)](https://rescript-lang.org/docs/manual/latest/external)
- [ReScript 13 alpha: unsafe `Obj` operations deprecated for removal](https://github.com/rescript-lang/rescript/releases/tag/v13.0.0-alpha.6)
- [Elm guide, JSON: "There is no way for bad data to sneak through"](https://guide.elm-lang.org/effects/json.html)
- [Elm guide, Ports](https://guide.elm-lang.org/interop/ports)
- [C#, `as` operator returns `null` on failure](https://learn.microsoft.com/en-us/dotnet/csharp/language-reference/operators/type-testing-and-cast)
- [Dart, type system and runtime-checked casts](https://dart.dev/language/type-system)
- [Swift, type casting](https://docs.swift.org/swift-book/documentation/the-swift-programming-language/typecasting/)

**Gradual typing and blame**

- [Wadler & Findler, "Well-Typed Programs Can't Be Blamed", ESOP 2009](https://users.cs.northwestern.edu/~robby/pubs/papers/esop2009-wf.pdf)
- [Takikawa et al., "Is Sound Gradual Typing Dead?", POPL 2016: a mean over 30x and a worst case over 100x for deep contract boundaries](https://www2.ccs.neu.edu/racket/pubs/popl16-tfgnvf.pdf)
- [Tobin-Hochstadt & Felleisen, "The Design and Implementation of Typed Scheme", POPL 2008](https://www2.ccs.neu.edu/racket/pubs/popl08-thf.pdf)
- [Typed Racket guide, typed/untyped interaction](https://docs.racket-lang.org/ts-guide/typed-untyped-interaction.html)

**Prior council research**

- `.workplace/docs/ts-features-soundness.md` §L, §R, §2, §3 (features F1, F62, F63, F74, F75, F79, F87, F88)
- `.workplace/docs/research-hm-sound.md` §7, the gradual-typing boundary

**Measured sources** (fetched from `raw.githubusercontent.com`, September 2026)

TanStack Query `useBaseQuery.ts`; zod `v4/core/schemas.ts`; NestJS
`platform-express/adapters/express-adapter.ts`; Excalidraw
`excalidraw-app/App.tsx` and `packages/excalidraw/components/App.tsx`;
VS Code `extHostTypes.ts`, `editorGroupView.ts`, `suggestWidget.ts`;
vscode-eslint `client/src/extension.ts` and `server/src/eslintServer.ts`;
SWR `src/index/use-swr.ts`; Grafana `DashboardScene.tsx`; Directus
`api/src/app.ts`; n8n `packages/workflow/src/node-helpers.ts`; Immich
`server/src/services/asset.service.ts`.
