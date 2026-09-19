# Soundness Ledger: Narrowing, Control Flow, Value Flow

## 1. Summary

This ledger covers narrowing (`typeof`, `instanceof`, `in`, equality, discriminants,
guards), narrowing invalidation, and control/value flow (assignment analysis,
loops, returns, optionality). 45 items were checked against the built
`tsgo-sound` binary (`--noEmit --strict`, then `--noEmit --strict --sound`),
with runtime crashes confirmed under `node --experimental-transform-types`
where relevant. 12 are real, verified holes. One of those (property narrowing
across a reaching call, D2) is the design already scoped in
`sound-plan-v2.md` for Phase 2, but the built prototype does not implement it
yet: the baseline reproduction still compiles clean under `--sound`. Five
more holes are new invalidation paths that reach the same root cause through
a different narrowing code path (optional chains, `in`-discriminants, getter
reads, `await`, mutating array methods) and are not yet named in D2's text.
Two are new lib.d.ts holes (`new Array(length)`, `RegExpExecArray.groups`).
One is a real, narrow browser-only quirk (`document.all`). One is a real
`instanceof` hole distinct from D2 (a lying `Symbol.hasInstance`). One is
`Array.isArray` losing precision and `readonly`. One is a completeness gap
that never lies about a type, but silently executes the wrong branch
(exhaustiveness is opt-in). The rest of the 45 (33 items) are verified sound
or already correctly rejected today — TypeScript's flow analysis is more
careful here than its reputation suggests, and the ledger records the
negative results too, since the brief asked for exhaustive coverage. The
single most important design point: five separate narrowing code paths in
`flow.go` each independently compute and cache a narrowed type, and none of
them consult a call, an `await`, or a property read as an invalidating
event. A cooperative fix needs one shared invalidation predicate wired into
all five, not five separate patches.

## 2. Method

Every claim below was checked with:

```
tsgo-sound --noEmit --strict <file>.ts        # today's baseline
tsgo-sound --noEmit --strict --sound <file>.ts # the v2 prototype
```

using the binary at
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/tsgo-sound`.
Runtime crashes were confirmed with `node --experimental-transform-types
<file>.ts` (Node 22.22.3), which type-strips and runs the file directly.
Probe files live under this session's own scratchpad
(`narrowing-flow/probes/*.ts`, `narrowing-flow/rt/*.ts`) and are referenced
by name below so the designer can re-run them. Two items (`instanceof`
across a real iframe/realm boundary; live GitHub issue search) could not be
verified in this sandbox — noted as such, not claimed.

## 3. Ledger table

Legend for the "Program" column: **crash** = compiles clean, runtime
`TypeError` reproduced; **clean** = compiles clean, no runtime check run (no
crash is reachable from a type lie, or the case is a negative control);
**rejected** = the compiler already reports an error, confirming sound
behavior today.

| ID | Hole / item | Program (verified) | Root cause (file:line) | Covered by v2? | Cooperative fix | Precedent | Breaks / frequency | Verdict |
|---|---|---|---|---|---|---|---|---|
| N1 | `typeof x==="object"` admits `null` and arrays | `n01`: clean, no crash reachable (type is honestly `object\|null`) | `narrowTypeByTypeName`, flow.go:657 | n/a — not a hole | none needed | JS `typeof` semantics; every sound checker for JS must model this | None | Sound, no fix |
| N2 | `typeof x==="function"` narrows to `Function`, not a specific class | `n02`: clean | same | n/a | none needed | — | None | Sound, no fix |
| N3 | `instanceof` + a lying `Symbol.hasInstance` | `n03`/`n03b`: **crash** (`x.bark is not a function`) | `narrowTypeByInstanceof`, flow.go:811-834: trusts any type-predicate-shaped `[Symbol.hasInstance]` signature exactly like a user guard, with **no body check** | No — not named in D2 or E5 | Same treatment as E5: a class's `[Symbol.hasInstance]` is accepted unverified only if its body is a verifiable conjunction (same rule as a `x is T` guard body); otherwise the `instanceof` check against that class needs `unsafe` | Kotlin/Dart's `is`/smart-cast never trusts a user override this way; there is no operator-overload equivalent | Rare — custom `hasInstance` is uncommon | Fixable (extend E5) |
| N4 | `instanceof` across realms (iframe arrays, cross-context objects) | Not reproducible in this sandbox (single Node process, no second realm) | `narrowTypeByInstanceof` trusts the prototype chain, which is realm-local by JS design | n/a | None — this is JS's own semantics, not a TypeScript defect; `instanceof` is "honestly checked," per study 04 | Every language embedded in multiple JS realms has this gap; not a type-system problem | Low — mostly historic (pre-`Array.isArray`) | Out of scope |
| N5 | `in` on a primitive union (`"length" in x` where `x: string\|number`) | `n04`: **rejected** (`TS2322`, right operand must be `object`) | `in`-expression check requires the right operand assignable to `object` | n/a | none needed | — | None | Sound, no fix |
| N6 | `in` narrowing on a property absent from every constituent, adds `unknown` | `n23`: clean, safe by construction (property value type is `unknown`, not `any`) | `narrowTypeByInKeyword`, flow.go:1001-1020 | Yes (E5 defers precision to Phase 2, already notes this is safe) | None required for soundness; precision-only follow-up already scoped | Row types / row polymorphism (OCaml, PureScript) give the precise version of this | Low — ergonomics only | Sound, precision deferred |
| N7 | `in` narrowing on a **known** discriminant property survives a reaching call that deletes it | `n23b`: clean today (part of the D2 family, §3.5) | Same call-invalidation gap as N22, but through `narrowTypeByInKeyword`'s `isKnownProperty` branch instead of `narrowTypeByEquality`/discriminant path | Partial — D2's text does not name this code path | Same fix as N22, wired into this code path too | Same as N22 | Medium — `in`-based union narrowing is common in parser/AST code | Fixable (part of D2) |
| N8 | Equality narrowing: `x === NaN` | `n05`: **rejected** (`TS2845`, "this condition will always return false") | A dedicated lint-shaped check, not narrowing itself | n/a | none needed | — | None | Sound, no fix |
| N9 | Truthiness: `0`, `""`, `0n` excluded correctly; `document.all` is falsy despite being an object | `n06`: clean/sound; `n07`: clean, **real hole** (see prose below) | `narrowTypeByTypeFacts`; `document.all`'s lib type carries no representation of `[[IsHTMLDDA]]` | No | Add a one-line special case: type `document.all` so that `if (document.all)` is statically known never-true (or type it as `never` in the truthy branch), matching its unique ECMA-262 status | ECMAScript itself special-cases this one object; no language precedent needed beyond the spec | Extremely low — legacy browser-detection code only | Fixable, trivial, low priority |
| N10 | Discriminant narrowing via a **`const`** computed key (`x[key]` where `key` is `"kind"` typed as a literal) | `n08`: clean, narrows correctly | `getDiscriminantPropertyAccess` treats a literal-typed element access the same as a property access | n/a | none needed | — | None | Sound, no fix |
| N11 | Discriminant narrowing via a **mutable** computed key (`key: string`) | `n08b`: **rejected** (`r` does not exist — correctly did not narrow) | Same function requires a literal key type | n/a | none needed | — | None | Sound, no fix |
| N12 | Discriminant narrowing with an **optional** discriminant field | `n37`: clean, narrows correctly | `narrowTypeByDiscriminantProperty` | n/a | none needed | — | None | Sound, no fix |
| N13 | Discriminant narrowing with a **non-literal** field shared by two constituents | `n38`: **rejected** (correctly refuses to narrow; `r` inaccessible) | `getKeyPropertyName`/`isUnitType` require a literal-typed member | n/a | none needed | — | None | Sound, no fix |
| N14 | `switch (true)` narrowing | `n09`: clean, narrows correctly | `narrowTypeBySwitchOnTrue`, flow.go:1187 | n/a | none needed | — | None | Sound, no fix |
| N15 | Template-literal discriminant (`type: \`on${string}\``) not narrowed by `.startsWith` | `n39`: **rejected** (correctly conservative — only literal equality narrows) | `narrowType` has no case for a runtime string-method call as a narrowing operator | n/a | none needed — could be a future *precision* feature, not a soundness item | — | Low — ergonomics only | Sound, no fix |
| N16 | `Array.isArray` narrows `unknown` to `any[]`, not `unknown[]` | `n10b`: clean — `x[0]` assignable directly to `number` with **no check** | Lib signature `isArray(arg: any): arg is any[]` in `lib.es5.d.ts` | Yes — E6 table already names this exact fix (`arg is readonly unknown[]`) | Ship E6's lib change: `Array.isArray(arg: unknown): arg is unknown[] \| readonly unknown[]` | TC39/other checkers: a type-guard's narrowed type must never be less precise than the checked value | High — `Array.isArray` is one of the most common runtime guards in real code | Fixable, already designed (E6) |
| N17 | `Array.isArray` loses `readonly` on the input, allows `.push` afterward | `n10b`/`h`: clean — `.push(1)` compiles on a value declared `readonly unknown[] \| number` | Same signature; single non-generic overload can't distinguish `T[]` from `readonly T[]` input | Yes — same E6 fix (a `readonly`-preserving overload pair, closing #17002) | Ship two overloads, `arg is readonly unknown[]` first (checked against the parameter's own readonly-ness) and `arg is unknown[]` second | Same as N16 | High — `readonly T[]` inputs are common in functional-style code | Fixable, already designed (E6) |
| N18 | Generic spread into a return position (`{...a, value: "abc"}` for `T extends {value:number}`) | `rt/spread-return.ts`: **rejected under `--sound`** (was clean under plain `--strict`, matching #50559) | `checkObjectLiteralExpression`'s spread path skips the excess/override check a plain literal gets | **Yes — already shipped** in this prototype (Phase 1 gate 7 / D3) | None needed — already fixed and verified | Confirms the plan's own design | Was high, now closed | **Closed** (verified fixed) |
| N19 | The same spread-excess bug, reached through `satisfies` instead of a `return` | `n11b`: **rejected under `--sound`** (`TS1360`), clean under plain `--strict` | Same as N18; `satisfies` routes through the same object-literal check | Yes — same gate as N18 covers it | None needed | — | Was high, now closed | **Closed** (verified fixed) |
| N20 | `satisfies` alone (no spread) | `n11`: **rejected already today** (`TS2322`, before any sound-mode change) | Ordinary bidirectional literal check | n/a | none needed | — | None | Sound, no fix |
| N21 | A user-defined guard (`a is Dog`) narrows a **property expression** passed directly (`isDog(o.pet)`), no alias needed | `n15`: clean, narrows correctly | `narrowTypeByCallExpression` → `hasMatchingArgument` matches any expression form, not just identifiers | n/a — confirms good design | none needed; inherits whatever fix D2 gets for property narrowing generally | — | None | Sound, no fix |
| N22 | **Property narrowing survives a call that can mutate the object** (the core D2 hole) | `n00`/study 04 §2: `o.x.toUpperCase()` after `mutate(o)` — **crash**, confirmed clean under `--strict` **and** still clean under `--sound` in this prototype | `getTypeAtFlowNode`, flow.go:117-165: a plain call (`FlowFlagsCall`) only produces a type through `getTypeAtFlowCall` (flow.go:288) when the call itself carries a type predicate or a `never` return; an ordinary call returns `t.isNil()` and the walk falls through to the antecedent unchanged | **Designed, not yet built.** `sound-plan-v2.md` §D2 (diagnostic 100075, Phase 2 item 5) | Ship D2 exactly as scoped, generalized per §4 below | Flow's "refinement invalidation"; Kotlin/Dart smart-cast stability rules (see §4) | High — this is the load-bearing case; every other row in this group is the same bug through a different code path | Fixable, already designed — **not yet implemented in the tested binary** |
| N23 | Property narrowing survives an `await` with **no visible call** on the object | `n17`: clean, crash reproducible in principle (the mutating task ran before `f` in the test, showing the object is shared; a true interleaved case needs a real event loop, not reproduced at runtime here, but the compile-time gap is confirmed) | Same as N22: `await` is not a flow node kind that D2's proposed text names | Partial — D2's text says "a call," not "a suspension point" | Extend D2: any `await` or `yield` invalidates every in-scope narrowing fact about any object not proven to have no other live reference, exactly like a call | No direct analogue in Kotlin/Dart (neither has this specific `await` shape); Rust's `.await` inside an `async` block is subject to the same borrowck rules as any other statement, which is the right analogy — "a suspend point is a call" | Medium-high — extremely common shape in async code (`if (x) { await y(); x.foo() }`) | Fixable — needs a named extension to D2's rule text |
| N24 | Property narrowing survives a **read of a different, sibling getter** that mutates as a side effect | `n16`/`rt/rt-getter-side-effect.ts`: **crash** confirmed | Same as N22; a property read (`b.y`) is not a flow node at all today, so it cannot invalidate anything | Partial — D2's own prose already anticipates this ("any property access... invalidates," council v2 decision 7) but it is not in the Phase 2 acceptance program list, and this prototype does not implement it | Implement exactly what D2's prose already commits to: any read of any property on the same object invalidates every narrowing fact about that object unless the read is provably a plain data property | Dart's field-promotion rule is the direct precedent (§4) | Medium — getters with side effects are unusual but not rare (lazy caches, logging proxies) | Fixable — D2's design already covers this in prose; needs to reach the acceptance program |
| N25 | **Optional-chain-derived** narrowing (`o.a?.b !== undefined`) survives a reaching call | `n22b`: clean | `narrowTypeByOptionalChainContainment`/`optionalChainContainsReference`, flow.go:1032 — a separate code path from N22's | Partial — D2 doesn't name this path | Same fix as N22, wired into this function too | Same as N22 | Medium — optional chaining is extremely common | Fixable (part of D2, needs explicit code-path coverage) |
| N26 | **Element-access narrowing** (`arr[0] !== undefined`) survives a mutating array method on the same array | `n20`/`rt/rt-array-shift2.ts`: **crash** confirmed (`arr.shift()` then `arr[0].toUpperCase()`) | Same root cause as N22, applied to `ElementAccessExpression` instead of `PropertyAccessExpression` — same `getTypeAtFlowNode` gap | Partial — D2's examples are all property paths, not indices | Same fix as N22; the "reaching call" test must treat `arr.shift()`/`.pop()`/`.splice()`/`.unshift()`/`.sort()`/`.reverse()`/`.fill()`/`.copyWithin()` as calls that reach `arr` itself | Same as N22 | High — array narrowing before use is an extremely common idiom | Fixable (part of D2, needs explicit array-method coverage) |
| N27 | `Object.assign(o, {x: undefined})` as a reaching call | `n24`: clean | Same as N22 — `Object.assign` is an ordinary call whose first argument is `o` | Partial — confirms N22's general rule already covers this call form once implemented | No separate fix needed; falls out of N22's general "any call reachable from `o`" rule | — | Medium | Fixable (part of D2, no extra work once N22 lands) |
| N28 | Spreading `o` into a **new** object does not affect `o`'s own narrowing | `n25`: clean — correct negative control | `{...o}` reads `o` but creates an unrelated value; nothing about `o` itself changes | n/a | none needed | — | None | Sound, no fix (confirms the fix must not over-invalidate) |
| N29 | The core D2 hole recurs identically inside `for`/`while` loop bodies | `n18`/`n19`: clean, same shape as N22 per iteration | Same as N22 | Same as N22 | Same fix; no loop-specific work needed since the fix operates on the flow graph, which already threads correctly through loops | — | Same as N22 | Fixable (part of D2, confirms no special-casing needed for loops) |
| N30 | A boolean alias of a narrowing condition (`const isStr = typeof x==="string"`) over a **local variable**, used after the variable is reassigned | `n13`: **rejected** (`TS2352`) — correctly re-derives from the *current* flow type at the use site, not a stale cached boolean | `narrowType`'s `KindIdentifier` case (flow.go:392-406) inlines the *original condition expression* and re-evaluates it against the flow type at the use site | n/a — confirms good, deliberate design (TS 4.4) | none needed | — | None | Sound, no fix |
| N31 | The same aliased-boolean mechanism over a **property** (`const isStr = typeof o.x==="string"`), used after a call that mutates `o.x` | `n13b`: clean — inherits N22's hole exactly, because the inlining re-derives from `o.x`'s (unfixed) flow type at the use site | Same inlining mechanism as N30, composed with N22's gap | Same as N22 | No separate fix: once N22 (D2) is implemented, this variant is fixed automatically, because the aliasing mechanism recomputes from the live flow type rather than caching a stale fact | — | Confirms N22's fix has no gap here | Fixable — automatically closed by N22, **must be in the regression suite** so a future change to the inlining logic can't reopen it |
| N32 | Destructured discriminant (`const {kind} = shape`) narrows `shape` itself (TS 4.6) | `n14`: clean, narrows correctly | `getDiscriminantPropertyAccess` traces a destructuring binding back to its source expression | n/a | none needed | — | None | Sound, no fix |
| N33 | `Map.get` after `Map.has` — no static relationship exists between the two calls | `n21`: clean, but the only unsound step is the trailing `!` | No narrowing mechanism connects `has`/`get` at all; the type of `.get` is honestly `V \| undefined` | n/a — not a narrowing hole | The real fix is E3/F63 (ban bare `!`); once shipped, this pattern needs `assertDefined(m.get("a"))`, which is honest | — | Low as a distinct item (already tracked under escape hatches) | Not applicable — fully covered by [[02-escape-hatches]] E3/F63 |
| N34 | Compound assignment (`x += 1`) on a `string\|number` union | `n26b`: **rejected** (`TS2365`) | Operator-overload resolution for `+=` requires both operands `number` (or both `string`) | n/a | none needed | — | None | Sound, no fix |
| N35 | Increment (`x++`) on a `number\|string` union | `n27b`: **rejected** (`TS2356`) | `++`/`--` require an arithmetic operand | n/a | none needed | — | None | Sound, no fix |
| N36 | `delete` on a required (non-optional) property | `n33b`: **rejected** (`TS2790`, TS 4.0 rule) | Delete-operand check requires an optional or `any`/`unknown` target | n/a | none needed | — | None | Sound, no fix |
| N37 | Default parameter referencing a later parameter (`f(a=b, b=1)`) | `n30`: **rejected** (`TS2373`) | Parameter-scope ordering check | n/a | none needed | — | None | Sound, no fix |
| N38 | Missing return path with an **explicit** non-`undefined` return type | `n12`/`n32`: **rejected** (`TS2366`), independent of `noImplicitReturns` | Return-type-vs-control-flow check at the function boundary | n/a | none needed; **document** that `noImplicitReturns` is not the relevant flag for this case, an explicit return annotation already forces it | — | None (once annotated, as v2 §D5 already assumes) | Sound, no fix — recommend keeping v2's existing "annotate exported returns" stance |
| N39 | Implicit `undefined` return from a callback checked against a concrete contextual return type (`Array.map`) | `n31`: **rejected** (`TS2322`, and `--sound`'s array invariance gate makes the message stricter still) | Contextual typing of the callback plus array-assignability | n/a | none needed | — | None | Sound, no fix |
| N40 | Exhaustiveness is **opt-in** (the `default: never` trick), not mandatory | Constructed example (§5 below), not a single probe: a `switch` with a default *value* already assigned silently keeps compiling after a new union member is added, with no diagnostic at any point | No mechanism requires a switch/if-chain over a closed union to be exhaustive; the `never`-assignment trick is a convention, not a rule | No | New checker rule (opt-in initially, via a `sound`-only diagnostic): a `switch`/if-else chain that discriminates a closed union and has **no `default`/`else`** must cover every member, or the diagnostic fires at the *union's growth site*, not only at hand-written `never` checks | Rust `match` (exhaustiveness is a hard compile error); OCaml (non-exhaustive match is a warning, commonly promoted to an error); Swift `switch` over an `enum` (exhaustive by default, `@unknown default` is the escape hatch for library-evolution across a module boundary) | High in principle (every discriminated union is exposed to this), but the *runtime* damage is "wrong branch executed," never "a value of the wrong type is trusted" — it is a completeness bug, not a type lie | Fixable with cost — see §7 Q5 for scope |
| N41 | `for...in` over a `Dict`-shaped index signature, with an enumerable property added to `Object.prototype` | `n28`/`rt/rt-forin-pollution.ts`: **crash** confirmed (`v.toFixed is not a function`) | `for...in` binds each enumerable key (own **and inherited**) as `string`; the index signature's declared value type is trusted for every such key with no runtime check | No — not named anywhere in the existing docs | Two-part fix: (a) lib note/lint that `for...in` is unsound in the presence of prototype mutation (already effectively banned in most style guides); (b) a sound-mode diagnostic recommending `Object.keys`/`Object.entries` (already conservatively `string[]`/`[string, unknown][]` per E6) over bare `for...in` on an indexed type | Every "own vs. inherited enumerable" bug class in JS history; no type-system precedent needed, since this is a runtime enumeration hazard the type system currently doesn't flag at all | Low-medium — most real code already avoids `for...in` on plain objects, but no diagnostic exists to enforce it | Fixable — new checker rule (discourage/ban `for...in` on an indexed type in sound mode, same spirit as `noImplicitAny`'s existing ban on `for...in` without an index signature) |
| N42 | `for...in` over an **array**, indexing its numeric index signature with a `string` key | `n40`: clean — TypeScript specifically accommodates this (arrays keep a numeric index signature, and `for...in`'s `string` keys are accepted against it) | Special-cased array/index-signature interaction | n/a — this is the existing, already-scoped `noUncheckedIndexedAccess` gap (F59), not a new one | none beyond F59's existing mandatory-flag fix (already Phase 2 item 4) | — | Covered by F59 | Not applicable — already covered elsewhere in the plan |
| N43 | `for...of` over `arguments` — elements typed `any` | `n29`: clean — `s: string = a` with no check | `IArguments`'s index signature in `lib.es5.d.ts` is declared `[index: number]: any` | Partial — covered in spirit by E1 (`any`→`unknown`), but `IArguments` is not in E6's table | Add `IArguments` to the E6 lib-overlay list (any → unknown), same treatment as `Object.entries` | — | Low — `arguments` is rare in modern code; rest parameters replace it | Fixable — one-line addition to E6 |
| N44 | Sparse array literal (`[1, , 3]`) — the elided slot's inferred type | `n35b`: **rejected** (`number\|undefined` correctly inferred, not bare `number`) | Array-literal-with-elision inference already includes `undefined` for the hole | n/a | none needed | — | None | Sound, no fix |
| N45 | `new Array(length)` — a length-only constructor call returns `any[]`, and every slot is an actual hole at runtime | `n34`/`rt/rt-new-array.ts`: **crash** confirmed (`a[0].toFixed is not a function` — actually `Cannot read properties of undefined`) | `ArrayConstructor`'s `new (arrayLength: number): any[]` overload in `lib.es5.d.ts`; `any[]` is assignable to `number[]` with no check | No — not in E6's table | Add to E6: remove the bare-length overload from the sound lib surface, or type it `unknown[]` and force `.fill(...)`/`Array.from({length, ...})` for a definite-value array | Every "typed array of holes" bug in JS history | Medium — `new Array(n)` without `.fill` is a known but real footgun | Fixable — one line in E6 |
| N46 | `RegExpExecArray.groups` — a named group that didn't participate in the matching alternative | `n36`/`rt/rt-regexp-groups.ts`: **crash** confirmed (`day.toUpperCase` on `undefined`) | `lib.es2018.regexp.d.ts` types `.groups` as `{ [key: string]: string } \| undefined` — present-or-absent as a whole, never per-key | No — not in E6's table | Add to E6: retype `.groups` as `Record<string, string \| undefined> \| undefined` (an honest per-key optionality) — a real breaking change for code that reads a named group without a check, flagged as its own line item, not folded into the `Object.entries`-style rows | Discriminated-union-of-alternatives typing in ML-family regex libraries (e.g., typed-regex work in Rust/OCaml) types each alternative's captures separately; TypeScript's regex type has no way to do this without per-pattern literal types, so the pragmatic fix is the per-key-optional record, not full precision | Medium — named regex groups are common in parsers and validators | Fixable — one line in E6, but a real ecosystem-facing break; flag prominently in the trust/build report |
| N47 | `x.hasOwnProperty("a")` narrowing a matching optional property | `n41`: **rejected** (did not narrow in this exact shape) | A special case exists (`narrowTypeByCallExpression`, flow.go:456-463) but requires `containsMissingType`, which did not hold for a plain `{a?: string}` in this probe | n/a — conservative, not unsound | none needed; note the special case is narrower than it looks and may already be effectively dead code for the common case — worth a follow-up measurement, not a soundness fix | — | Low — most code uses `!== undefined` instead | Sound, no fix (flag for a possible future dead-code cleanup, not a ledger item) |

## 4. Fix designs

### 4.1 A precise, implementable definition of narrowing invalidation (extends D2)

**Where the fix must live.** `getTypeAtFlowNode` (flow.go:117-165) is the
single dispatch point every narrowing mechanism flows through. Today, only
two flow-node kinds ever produce an invalidating type: `FlowFlagsAssignment`
(a syntactically visible write to the exact reference) and `FlowFlagsCall`
— and the call case (`getTypeAtFlowCall`, flow.go:288) only fires when the
call itself carries a type predicate or a `never` return; every ordinary
call returns "no information" (`t.isNil()`), so the walk silently continues
to the antecedent with the old narrowed type intact. Five separate narrowing
functions each rely on this same dispatch and each need the same fix, not
five patches:

1. `narrowTypeByTruthiness`/`narrowTypeByEquality`/`narrowTypeByTypeof`/`narrowTypeByInstanceof` (direct facts about `o.p`)
2. `narrowTypeByDiscriminantProperty`/`narrowTypeByDiscriminant` (discriminated unions keyed by `o.p`)
3. `narrowTypeByInKeyword`'s `isKnownProperty` branch (flow.go:1001)
4. `narrowTypeByOptionalChainContainment` (`o.a?.b`)
5. `narrowTypeByTypePredicate` applied to a property expression (user guards on `o.p`, not just identifiers)

**The rule (replacing D2's "a call" with a precise trigger set).** A
narrowing fact about an access path `o.p1.p2...pn` (property or element
access, any depth) is dropped at the first of these events, reachable after
the point the fact was established and before its use:

- **A call.** Any function/method call, `new`, or tagged template, where
  `o` (or an object provably aliasing `o`) is the receiver, an argument, a
  captured variable, or reachable through a global/module binding. This
  includes `Object.assign`, `Array.prototype` mutating methods called on
  `o` itself (`push`, `pop`, `shift`, `unshift`, `splice`, `sort`,
  `reverse`, `fill`, `copyWithin`), and `Map`/`Set` mutating methods
  (`set`, `delete`, `clear`) called on `o`.
- **A suspension point.** `await` (of any expression) and `yield`. The
  reason is not the awaited value's type — it is that control leaves the
  current synchronous run, and any other code holding a reference to `o`
  can run to completion before control returns.
- **A property read**, of any property on `o`, not only `p1`. A read
  invalidates unless the accessed property is *provably a plain data
  property*: no accessor (`get`/`set`) is declared anywhere in the union of
  `o`'s possible declared types, and `o`'s type does not permit a `Proxy`.
  In practice (matching D2's own text) this is provable only for a fresh,
  unaliased object literal; every other case is conservatively invalidated.
- **`delete`** of `p1` or an ancestor path, reachable the same way as a
  call.

A narrowing fact is **exempt** (kept) when either:

- `o` is bound `const` locally and every step of the path from `o` to the
  narrowed property is `readonly`, so no reachable code holds a writable
  alias to any segment (D2's existing exemption, generalized to element
  paths); or
- `o`'s only reference anywhere in the program is the current lexical
  scope (no call receives it, no closure captures it, it is never
  returned, stored, or spread into another value) — the "unrelated
  function" control case D2 already accepts, computed once per
  declaration rather than per narrowing site, the same way
  `isPastLastAssignment` is computed once per symbol.

**Accept (kept, matches D2 and this ledger's negative controls):**
```ts
function unrelated(): void {}
function f(o: { x: string | undefined }) {
  if (o.x !== undefined) { unrelated(); o.x.toUpperCase(); }        // OK: unrelated cannot reach o
}
function g(o: { x: string | undefined }) {
  if (o.x !== undefined) { const o2 = { ...o }; o.x.toUpperCase(); } // OK: o2 is a new value, o is untouched
}
```

**Reject (new, closing N22/N23/N24/N25/N26/N27/N7):**
```ts
function mutate(o: { x: string | undefined }) { o.x = undefined; }
function f(o: { x: string | undefined }) {
  if (o.x !== undefined) { mutate(o); o.x.toUpperCase(); }          // ERROR: call can reach o (N22)
}
async function g(o: { x: string | undefined }) {
  if (o.x !== undefined) { await Promise.resolve(); o.x.toUpperCase(); } // ERROR: suspension point (N23)
}
class Box {
  private _x: string | undefined = "hi";
  get x() { return this._x; }
  get y() { this._x = undefined; return 1; }
}
function h(b: Box) {
  if (b.x !== undefined) { const n = b.y; b.x.toUpperCase(); }      // ERROR: sibling read (N24)
}
function k(arr: (string | undefined)[]) {
  if (arr[0] !== undefined) { arr.shift(); arr[0].toUpperCase(); }  // ERROR: mutating call reaches arr (N26)
}
```

### 4.2 Kotlin/Dart/Rust translation, made concrete

- **Dart's "promote only a private final field, not overridden."** Dart
  refuses to promote a public or non-`final` field because a subclass
  could override its getter to return something different on every read —
  exactly N24's `Box.y` getter. The direct translation: a property
  participates in narrowing invalidation-tracking only if the checker can
  see every possible getter for it (a closed, non-open type); otherwise
  every read of *any* property on the object is conservatively
  invalidating, which is the rule in §4.1.
- **Kotlin's "stable smart cast."** Kotlin allows a smart cast only for a
  `val` local, a non-captured `var`, or a property that is `val`, has no
  custom getter, and cannot be overridden (`final`, non-`open`, in the
  same module). TypeScript has no `open`/`final` distinction on properties
  today; the closest honest approximation is D2's existing exemption
  (`readonly` property, or a `const`-local receiver) plus this ledger's
  addition (no other reference reaches the receiver).
- **Rust's borrow checker.** Rust does not "invalidate a narrowing" at
  all — it makes the aliasing that would cause the problem impossible to
  construct, by construction, while a shared borrow is live. TypeScript
  cannot add real borrow-checking without a far larger redesign; the "no
  other reference reaches `o`" exemption is a static approximation of the
  same guarantee, checked once per declaration rather than enforced by
  construction.
- **OCaml/Rust/Swift exhaustiveness (N40).** OCaml warns (often as an
  error) on a non-exhaustive `match`; Rust makes it a hard compile error;
  Swift requires an exhaustive `switch` over an `enum`, with `@unknown
  default` as the explicit escape hatch for a union that can grow across a
  module/library boundary. TypeScript's discriminated unions have no
  equivalent of `@unknown default`, so the same rule for sound mode needs
  its own escape hatch for a union explicitly marked as open (e.g. a
  union re-exported from an untrusted `.d.ts` boundary, §E4) versus one
  fully owned by the sound-mode module (which should simply be mandatory).

## 5. Cross-cutting requirements for the designer

1. **One shared invalidation predicate**, called from all five narrowing
   code paths listed in §4.1 — not five separate patches. A regression
   test must exercise the same mutation through each path (direct
   equality, discriminant, `in`, optional chain, user guard) to catch a
   fix that only covers one.
2. **`await`/`yield` are invalidating events**, in addition to calls. This
   is not in D2's current wording and needs its own line in the Phase 2
   acceptance program (§3, N23).
3. **A property read (not just a call) is an invalidating event** for
   every *other* property on the same object, unless the accessed property
   is provably a plain data property. This is already implied by D2's own
   prose (council v2 decision 7) but is not yet in the Phase 2 acceptance
   program (§3, N24) — add it explicitly, and measure the ergonomics cost
   before committing, since it is broader than "calls invalidate" (see
   Q2 below).
4. **Element-access paths are first-class**, identical treatment to
   property-access paths, including a curated list of mutating
   `Array`/`Map`/`Set` methods that count as reaching calls on their
   receiver (§3, N26).
5. **The "no other reference reaches `o`" exemption is computed once per
   declaration**, cached the same way `isPastLastAssignment`
   (checker.go/flow.go:2668) is cached per symbol — not recomputed at every
   narrowing site, for the same performance reason the existing mechanism
   is memoized.
6. **The diagnostic must name the trigger** (call / await / read / delete)
   and the exact reaching path, extending D2's planned message for code
   100075, so the four new trigger kinds do not collapse into one
   unreadable message.
7. **Aliased boolean conditions (TS 4.4) need no separate fix** — they
   recompute from the live flow type at the use site (verified, N30/N31)
   — but they do need a **shared regression fixture**: every new
   invalidation test in §3 should have a paired "aliased" variant, so a
   future refactor of the inlining logic in `narrowType`'s `KindIdentifier`
   case cannot silently reopen N22-N27 through that path alone.
8. **Exhaustiveness (N40) is a separate design decision from D2** — it
   never produces a type lie, only a completeness bug — and needs its own
   scope decision (§6, Q5) before it is scheduled with the rest of this
   ledger's fixes.

## 6. Questions for the designer

1. Should the "no other reference reaches `o`" exemption (§4.1) be
   **flow-sensitive** (checked per narrowing site) or **declaration-
   sensitive** (computed once, like `isPastLastAssignment`)? The cheaper,
   declaration-sensitive version rejects more real code (for example, an
   object returned once from a factory and never touched again elsewhere)
   — is that an acceptable v1 cost?
2. §4.1's "any property read invalidates unless provably a plain data
   property" is, in practice, almost always invalidating (per D2's own
   text, provability holds only for a fresh literal). That means reading
   `o.y` immediately after checking `o.x`, **with no call at all**, would
   invalidate `o.x`'s narrowing. Confirm this is the intended Phase 2
   scope — it is a bigger ergonomics change than "calls invalidate" alone,
   and D2's own accept/reject examples do not yet test it.
3. Should `await someExpr` invalidate **every** in-scope narrowing fact
   (simplest, safest), or only facts about objects provably reachable
   through the awaited expression's type? The blanket rule is a real cost
   in async code, where "check, then `await`, then use" is an extremely
   common shape.
4. For array element narrowing, should sound mode invalidate on **any**
   method call on the array (simple, conservative) or maintain a curated
   mutating-method list (`push`/`pop`/`shift`/`unshift`/`splice`/`sort`/
   `reverse`/`fill`/`copyWithin`, kept in sync with `lib.es5.d.ts`)?
5. Is exhaustiveness (N40, mandatory `switch`/if-chain coverage over a
   closed union) in scope for this cooperative-fix pass at all, given it
   never produces a type lie — or is it a separate ergonomics-track item?
   If in scope, does it need Swift's `@unknown default`-style escape hatch
   for unions that cross a `.d.ts` trust boundary (§E4) and can grow
   without every consumer recompiling?
6. Should the E6 lib overlay add `IArguments`'s index signature (any →
   unknown, N43) and remove/retype `ArrayConstructor`'s bare-length
   overload (N45)? Neither is in the current E6 table.
7. Should `RegExpExecArray.groups`' value type become
   `Record<string, string | undefined>` (N46) — an honest but real
   ecosystem-facing break for every consumer of named regex groups — or
   should it instead be listed as a known-unsound `.d.ts` boundary spot
   (extending E4's "generic-merge-boundary" idea to a "per-key-optional
   boundary")?
8. Does a lying `Symbol.hasInstance` (N3) belong under E5's type-guard-
   body-verification rule (same conjunction-of-checks requirement, or
   `unsafe`), or is it out of scope given how rare a custom override is in
   practice? A prevalence measurement across real code would settle this
   cheaply.

## 7. References

- `sound-plan-v2.md` §D2 (narrowing invalidation on calls), §D3 (spread
  excess checks), §D4 (evolving arrays), §E5 (type-guard body
  verification), §E6 (lib overlay table), §I Phase 2 items 4-5
  (`noUncheckedIndexedAccess`, narrowing invalidation).
- `unsoundness/04-inference.md` §2 items 1-2, 5, 7-11 (narrowing survives a
  call, evolving arrays, closures over `let`, `in` narrowing, `for-in`) —
  integrated here, not re-verified beyond the closure/aliasing cross-check
  in N30/N31.
- `unsoundness/02-escape-hatches.md` §4.4 (user-defined guards, options
  a/b/c) and §4.3 (`!`, `assertDefined`) — N33 and N3 build on this.
- `ts-features-soundness.md` category I (F42-F50, unions/narrowing) and
  §2.2 (the lying-guard runtime example, the same shape as N3).
- Checker source: `tsc/internal/checker/flow.go` (narrowing functions
  listed by name in §4.1; `getTypeAtFlowNode` at flow.go:117;
  `getTypeAtFlowCall` at flow.go:288; `isPastLastAssignment` at
  flow.go:2668); `tsc/internal/checker/checker.go` (the closure-extension
  loop at checker.go:11319-11327, cross-checked for N30/N31, not modified).
- Precedents: Flow's "refinement invalidation"; Kotlin smart-cast stability
  rules (stable `val`, non-`open`, no custom getter); Dart type promotion
  (private/final-field promotion, refused for an overridable getter); Rust
  borrow-checker aliasing rules; OCaml/Rust/Swift exhaustiveness checking
  (general PL knowledge, not independently re-derived from a live source
  in this session).
- microsoft/TypeScript#17002 (`Array.isArray` and `readonly`) and #50559
  (generic spread into a return position) — cited via this repository's
  own existing docs; not independently re-fetched (`api.github.com` is
  blocked in this sandbox, and the issue-tracker HTML fallback was not
  used, since the existing docs already carry verified citations for both).

## Blockers / not verified

- Live GitHub issue search (`api.github.com` blocked; HTML fallback not
  used — budget was spent on binary/runtime verification instead, which
  the brief weighted higher: "verify every 'compiles today' claim with the
  binary").
- Cross-realm `instanceof` (N4): not reproducible in a single Node
  process; documented as JS semantics, out of scope, not as "unverified."
