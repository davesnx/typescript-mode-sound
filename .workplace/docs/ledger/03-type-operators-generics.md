# Soundness Ledger 03: Type-Level Operators, Generics, Functions, Tuples

Status: verified against the built `tsgo-sound` prototype (seven gates: array/tuple
invariance table, method-bivariance removal, union-write intersection, never-cast
ban, catch-any ban, generic-spread `Spread<L,R>`, spread-conflict reporting).
Every row marked "verified" was run through the binary in this session; exit codes
and diagnostic text are quoted directly. Where a runtime crash is claimed, the
program was also run through `node --experimental-transform-types` and the
`TypeError` is quoted.

## 1. Summary

Sound mode's own two hardest problems repeat themselves one level up. The plan's
headline fix — invariant mutable properties — is not reachable through a type
parameter at all: none of `b.value = 42`, destructuring writes, `Object.assign`,
or a mutating method call through a generic receiver are rejected, even in the
built prototype (§2, G1). The plan's headline fix for arrays has the identical
gap for tuples: the invariance table sound mode already built
(`getSoundInvariantArrayVariances`) is provably unreachable for tuple-to-tuple
comparisons, because `relater.go:3896` excludes tuples from the only code path
that consults it (G22) — this is a precise, one-line-diagnosable regression in
an already-started Phase 1 gate, not new machinery. Two more holes are new to
this ledger and root-caused to specific lines: `Required<T>` silently strips an
explicitly-written `| undefined` from a previously-optional property (G9,
already fixed as a side effect of the plan's mandatory `exactOptionalProperty
Types`) and `Iterable<T>`'s bare form defaults `TReturn` to `any`, so manual
protocol consumption reads `undefined` as a claimed `T` (G26). Overloads are the
single worst-covered area: the implementation signature is never checked
against what it promises (G16, upstream "Design Limitation" #47939, closed),
overload resolution is first-match-wins so a later, more specific branch can be
dead code whose literal return type never occurs (G17, upstream "Working as
Intended" #59064), and `ReturnType`/`Parameters` silently see only the last
overload (G18, upstream #28789/#56829/#61398, all open). Good news: the
existing seven gates generalize further than documented — method-bivariance
removal alone also closes the recursive-generic-variance case (G5) and the
`in`/`out` variance-annotation validation bypass (G4), with no separate
mechanism needed, and the array-invariance gate already closes the classic
`Dog[]`/`Animal[]`-through-a-function-parameter case for arrays (G23), just not
for tuples (G22). Roughly a third of the checklist turned out to already be
sound and is recorded briefly to close it out, not to pad the ledger.

## 2. Ledger table

Legend for "Covered": **No** = compiles clean under both `--strict` and
`--strict --sound` in this build. **Yes (§X)** = already rejected/fixed by an
existing v2 rule or gate, verified. **N/A** = verified not a hole.

| ID | Hole | Minimal program | Root cause (file:line) | Covered by v2/Phase1? | Cooperative fix | Precedent | Breaks / frequency | Verdict |
|---|---|---|---|---|---|---|---|---|
| G1 | Generic-receiver write bypass reopens the plan's own headline hole through **five** distinct vectors: direct write, destructuring, `Object.assign`, `.push`/`.splice` on a constrained array property. §B-examples designs a fix for the first vector only, and it is **not implemented** in this build either. | `interface Box{value:string\|number} function corrupt<T extends Box>(b:T){b.value=42} const s:{value:string}={value:"hello"}; corrupt(s); s.value.toUpperCase()` — verified: exit 0 both modes; runtime `TypeError: s.value.toUpperCase is not a function`. Same result (exit 0, same crash) for `({value:b.value}={value:42})`, `Object.assign(b,{value:42})`, and `b.items.push(42)`/`.splice(...)` on `T extends {items:string[]}`. | No dedicated site exists yet. Writes: `checkAssignmentOperator` (`checker.go:12982`, has a `c.sound` branch only for union-write, none for type-parameter receivers). Destructuring: assignment-target type computation, untouched. `Object.assign`: no `c.sound` site found in `checker.go` for it at all — F3's "mutating form banned" rule is not one of the seven built gates. Mutating methods: reached through ordinary call-checking, no invariance re-entry. | **No.** Designed in principle (§B-examples, "the T[K] rule") but unbuilt, and the design text itself only scopes the direct-assignment vector ("new code in `checkAssignmentOperator`'s left-type computation"). | Checker rule (5), reusing existing machinery, not new: the invariant-mutable-property check §B2 already built for concrete-to-concrete comparison should be invoked from every write site with a type-parameter-typed (or mapped-type-over-type-parameter) receiver, resolving the property's "declared type" through the constraint. Concretely: (a) implement the designed direct-write check; (b) route destructuring-assignment targets through the same check function, not a separate one; (c) finish F3 (`Object.assign` ban) as already designed — a bare `b:T` trivially fails "first argument is a fresh literal," so implementing F3 closes this vector for free; (d) for mutating method calls, recognize that `b.items` resolved through a type parameter must be invariance-checked exactly like a concrete receiver's array property once G23's array-invariance gate is confirmed working (§2 G23) — this is the same check, called from the property-read-for-a-known-mutating-call site, not new machinery. | Rust generics require an explicit `&mut` bound and the borrow checker enforces it at every write; OCaml's type variables carry no mutable capability unless the constraint says so. | High: any generic helper that "processes" a constrained object (validators, mergers, normalizers) is affected; this is a more natural pattern to write than the direct concrete case sound mode already targets. | **Fixable, no new machinery** — it is the existing §B2 mechanism, mis-scoped to omit its most common trigger. |
| G2 | Returning the constraint where `T` is expected (`function f<T extends {a:number}>():T{return {a:1}}`). | `const asT:{a:number;b:string}=returnConstraint<{a:number;b:string}>();` — verified: **already rejected today**, `TS2322: Type '{ a: number; }' is not assignable to type 'T'... 'T' could be instantiated with a different subtype of constraint`. Same in both modes. | `checker.go` generic-assignability check (pre-existing, not sound-specific). | Yes — pre-existing TypeScript behavior. | None needed. | — | — | **Not a hole.** |
| G3 | A type parameter used both co- and contravariantly in one (non-recursive) generic interface is accepted under plain `strict`, rejected once method bivariance is removed. | `interface Both<T>{produce():T; consume(x:T):void} declare const bothDog:Both<Dog>; let a:Both<Animal>=bothDog;` — verified: exit 0 under `--strict` (accepted, unsound: a caller can `a.consume(cat)` then `bothDog.produce().bark()`); under `--sound`, `TS2322`, "Property 'bark' is missing." | `relater.go:1574`, `methodBivariant` — `consume` is method syntax, so under plain strict it is bivariantly compared, silently permitting the contravariant direction to fail without flagging the overall relation. | **Yes (§B1)** — already fixed as a side effect of method-bivariance removal; no separate work needed. | None needed beyond confirming B1 ships. | Kotlin/Scala/Flow: declared variance (`out`/`in`, `+`/`-`) is mandatory and checked; a member used in both positions on an undeclared-variance parameter is simply rejected at the declaration, which is closer to what sound mode does structurally here. | Medium: generic container interfaces with both a getter and setter-like method (very common: `Box<T>{get():T; set(v:T):void}`), all of which are exactly what B1 already targets. | **Already fixed.** |
| G4 | `in`/`out` variance annotations are checked (`checker.go:2679`), but the check itself is fooled by method bivariance: `interface BoxOut<out T>{set(v:T):void}` is accepted today even though `set`'s parameter position is contravariant, contradicting the declared `out`. | Verified: under `--strict`, no error for `BoxOut<out T>{set(v:T):void}`. Under `--sound`, `TS2636: Type 'BoxOut<sub-T>' is not assignable to type 'BoxOut<super-T>' as implied by variance annotation.` The `in`-side case (`BoxIn<in T>{get():T}`, return-position covariant contradicting `in`) is correctly rejected in **both** modes already, since return-position comparison never goes through the bivariant-parameter exemption. | Same site as G3: `relater.go:1574`. The variance-annotation check at `checker.go:2688-2692` is itself sound-mode-blind; it inherits whatever `compareSignaturesRelated` returns. | **Yes (§B1)**, verified — the council's stated concern ("`Box<out T>{set(v:T):void}` accepted today") is real under plain strict and is closed by the existing method-bivariance gate with no dedicated variance-annotation fix needed. | None needed beyond confirming B1 ships; optionally add this exact pair as a named regression test for B1, since it is a sharper witness than the ones already in §B-examples. | — | Low-medium: `in`/`out` annotations are still uncommon in application code, but library authors who *do* write them are exactly the ones this silently betrays. | **Already fixed.** |
| G5 | Recursive generic interfaces reproduce the classic method-bivariance hole (checklist's "variance measurement wrong for recursive types" concern). | `interface Recur<T>{self:Recur<T>; set(v:T):void}` and a mutually-recursive `NodeA<T>{next:NodeB<T>} NodeB<T>{consume(x:T):void}` — both verified: exit 0 under `--strict` (unsound, `assignRecur`/`assignNodeA` from the narrower to the wider type both accepted); both rejected under `--sound` with the expected `TS2322`/missing-member message. A **third** construction using a function-typed *property* instead of a method (`set:(v:T)=>void` inside the same self-referential interface) is **already rejected under plain strict**, both modes identical — confirming the hole is specifically about method syntax, not about circular variance measurement itself. | Same as G3/G4 (`relater.go:1574`); the checker's own documented circularity fallback ("we treat type parameters as co-variant in this case," `relater.go:1465-1468`) was not independently triggered as a *separate* bug by either construction tried. | **Yes (§B1)**, verified for two independent constructions (direct self-reference and mutual recursion). | None needed beyond confirming B1 ships. If a genuine circularity-fallback-specific counterexample is wanted later (distinct from method bivariance), it needs a property-syntax, non-bivariant construction that still goes circular during marker-type computation — not found in this session; recommend as a follow-up only if B1's fix is later found insufficient elsewhere. | TypeScript's own handbook admits variance measurement "can be inaccurate" for "certain kinds of circular types" and recommends explicit variance annotations as the escape (typescriptlang.org/docs/handbook/2/generics.html). | Medium: linked-list/tree-shaped generic interfaces with a mutating method are a recognizable but not dominant pattern. | **Already fixed** for the two constructions tried; genuine circularity-fallback bug not reproduced independently of B1. |
| G6 | Bundle: instantiation with `any` (`f<any>()`), `NoInfer`, `const` type parameters, higher-rank function assignability (`<T>(x:T)=>T` vs `(x:string)=>string` both directions). | All four verified sound, no new hole. `f<any>(42).nonExistentMethod()` compiles clean — but this is `any`'s ordinary, already-documented escape-hatch behavior (category E), not new. `NoInfer<T>` correctly rejects a mismatched second argument (`TS2345`). `const T` correctly infers a readonly tuple literal type. A polymorphic function is correctly assignable to a monomorphic one; the reverse is correctly rejected (`TS2322`). | N/A (all pre-existing, non-sound-specific behavior). | Yes / N/A — the `any` case is category E's territory, not this slice's. | None needed. | — | — | **Not a hole** (bundled, verified). |
| G7 | Conditional-type distribution over `any`: does `T extends string?1:2` with `T=any` silently give one wrong branch, or the honest union? | `type R<T>=T extends string?1:2; type X1=R<any>` — verified: `X1` is genuinely `1\|2` (assigning `3` to it is rejected: `TS2322`), not silently `any`. `Extract<any,string>`/`Exclude<any,string>`/`NonNullable<any>` do collapse to `any` (verified via a `never`-target witness), because their own branches both resolve back to the substituted `T`. | Standard conditional-type-over-`any` special case (pre-existing). | N/A. | None — `Extract`/`Exclude`/`NonNullable` collapsing on `any` input is `any`'s ordinary escape-hatch behavior (category E), not a conditional-types-specific gap. | — | — | **Not a hole.** |
| G8 | Deferred conditional type assignability to/from the branch union (`T extends U?X:Y` vs `X\|Y`, both directions). | `function acceptsUnion<T>(x:Cond<T>):{s:true}\|{n:true}{return x}` (forward) and the reverse `function f<T>(x:{s:true}\|{n:true}):Cond<T>{return x}` — verified: forward direction compiles clean (sound: a deferred conditional is a subtype of its branch union); reverse is correctly rejected, `TS2322`, in both modes identically. | Standard deferred-conditional-type machinery (pre-existing). | N/A. | None. | — | — | **Not a hole.** |
| G9 | `Required<T>` (and any `-?` mapped type) silently strips an **explicitly-written** `\| undefined` from a previously-optional property's own type, not just its optionality. | `interface Opt{a?:number\|undefined} type ReqOpt=Required<Opt>; function f(x:ReqOpt){return x.a.toFixed(2)}` — verified: exit 0 under plain `--strict` (unsound: `ReqOpt["a"]` resolves to bare `number`, confirmed by a witness — `const w:ReqOpt["a"]=undefined` errors "not assignable to type 'number'" — even though the source said `number\|undefined`). Under `--strict --exactOptionalPropertyTypes` **or** `--sound` (which forces it), correctly flagged: `TS18048: 'x.a' is possibly 'undefined'`. A plain (non-mapped) property with the same declared type, `{a:number\|undefined}`, is correctly flagged even under plain strict — isolating the bug to the mapped-type path specifically. | `checker.go:23137-23138` (`instantiateMappedTypeTemplate`, the `MappedTypeModifiersExcludeOptional` branch) calls `removeMissingOrUndefinedType` (`checker.go:29628-29633`), which — **without** `exactOptionalPropertyTypes` — calls `c.getTypeWithFacts(t, TypeFactsNEUndefined)`, unconditionally stripping *any* `undefined` from the property's own type, conflating "might be absent" with "might be the value `undefined`." | **Yes (§F5)**, verified — sound mode's mandatory `exactOptionalPropertyTypes` already closes this, because the `-?` branch then takes the other arm (`c.removeType(t, c.missingType)`, which only removes the absence marker, not real `undefined`). | None needed beyond confirming §F5 ships; recommend this exact pair (`Opt`/`Required<Opt>`) as a named regression test, since it is a sharper, previously-undocumented witness for why §F5 is load-bearing beyond its originally-stated purpose. | — | High: `Required<T>` is one of the most common utility types; any codebase using it on a property whose author wrote `X \| undefined` explicitly (a common style before `exactOptionalPropertyTypes` existed) is affected without `--sound`. | **Already fixed** by an existing rule, for a reason not previously documented. |
| G10 | `Mutable<T> = {-readonly [K in keyof T]:T[K]}` fully defeats `readonly` via one ordinary cast, with **no gate at all** — not even `as`-cast scrutiny. | `interface Locked{readonly id:number} const m=x as Mutable<Locked>; m.id=999;` — verified: exit 0 in both `--strict` and `--sound`; the cast is accepted with no diagnostic whatsoever (not even a "using `as` to bypass" style warning). Runtime: the write silently succeeds (confirmed separately without `Object.freeze`; readonly has no runtime backing in JS, so nothing throws — the corruption is silent, not a crash). | No site found; `-readonly` mapped types are not covered by any of the seven built gates, and `as`-cast validation (§E2) does not appear to special-case a target that differs from the source only by modifier stripping. | **No.** | Checker rule (5): treat a cast (or even a bare structural-assignability check) between a type and a mapped type that differs from it *only* by `-readonly`/`-?` modifiers with the same scrutiny as any other `as` between differently-capable types (§E2) — reject unless the source is a fresh, unaliased value (reusing the fresh-literal exemption already used elsewhere in the plan, §B-examples idiom table), since the entire risk is aliasing a value other code still holds as `readonly`. | Rust: converting `&T` to `&mut T` requires `unsafe` (or interior mutability with its own runtime check); there is no safe, silent way to do it. | Medium: `Mutable<T>`/`Writable<T>` helpers are a known, named idiom in utility-type libraries specifically *for* this purpose, so usage is concentrated and identifiable, not diffuse. | **Fixable** — needs a new checker rule, not new machinery (reuses the `as`-cast and fresh-literal mechanisms already in the plan). |
| G11 | `Partial<T>` spread into `T` (`{...defaults, ...partial}`) where `partial.x` is explicit `undefined`, overwriting a real default. | `function withDefaults(partial:Partial<Settings>):Settings{return {...defaults,...partial}}` called as `withDefaults({retries:undefined})` — verified: exit 0 under plain `--strict`; runtime `TypeError: Cannot read properties of undefined (reading 'toFixed')`. Under `--sound`, the call itself is now rejected at the argument: `TS2379`, "Argument of type '{ retries: undefined; }' is not assignable to parameter of type 'Partial<Settings>' with 'exactOptionalPropertyTypes: true'." | Same mechanism as G9 (`exactOptionalPropertyTypes`), reached through the excess-property/exact-optional check at the call site rather than the mapped-type-instantiation path. | **Yes (§F5)**, verified for the fresh-object-literal-argument case. | None needed for the literal-argument vector. **Caveat, not yet verified:** a `Partial<Settings>`-typed value arriving indirectly (not a fresh literal at this call site — e.g. round-tripped through JSON, or built in a `.d.ts`-trusted boundary) is not re-checked here and may still carry a real `undefined`; this is the same "trust boundary" §A already names, not a new gap, but worth a named regression test for the indirect case specifically. | — | High: the defaults-merge pattern is extremely common (config objects, React props spreading). | **Already fixed** for the direct case; **flag for a follow-up probe** on the indirect case. |
| G12 | Bundle: `keyof` with an index signature (`string\|number`), `Object.keys`/`entries`/`fromEntries` widening, `for-in` over an index-signature type, writing through a union-typed key (`o[k]=v` where `k:"a"\|"b"`). | All verified sound / already-accepted tradeoffs. The union-typed-key write is **already rejected**, both modes, with the *same* "not assignable to `never`" collapse noted elsewhere in the plan for union-typed *property* writes (§B row 3 / §F6) — confirming the existing write-intersection mechanism already covers index-signature keys, not just named properties. | N/A (pre-existing / already-covered by `noUncheckedIndexedAccess`, F26/F27). | Yes (§H mandates `noUncheckedIndexedAccess`; F7 keeps `Object.keys` structural-width by design). | None needed. Optionally: give the union-key-write case the same friendlier diagnostic §F6 already recommends for union-property writes, since it hits the identical confusing "not assignable to `never`" message. | — | — | **Not a hole** (bundled). |
| G13 | `Omit<Union,K>` collapses to `{}` instead of distributing per member, discarding member-specific fields. | `type WithoutKind=Omit<Cat\|Dog,"kind">` — verified: both `wk.meow()` and `wk.bark()` are rejected (`TS2339`, "Property does not exist"), confirming `WithoutKind` really is `{}` (both members' unique methods gone), not silently permissive — so this is a **precision loss**, not an unsoundness: nothing false is claimed about `wk`. | `Pick`/`Omit` are homomorphic mapped types keyed on `keyof T`; `keyof` of a union is the *intersection* of each member's keys, which collapses to nothing here since only `kind` is shared and it is the excluded key. | N/A — not sound-mode's concern; it is a documented TypeScript limitation (upstream #47263 "Omit should distribute over union types," #39556, #54525, all open). | Lib change (2): ship a `DistributiveOmit<T,K> = T extends any ? Omit<T,K> : never` alongside the existing intrinsics (the community's own standard workaround, e.g. `type-fest`'s `DistributedOmit`), rather than changing `Omit`'s default behavior and risking existing code that relies on the collapse. | — | Medium: common on discriminated-union domain models; usually caught quickly because the result is unusably narrow, as verified here. | **Out of scope for soundness** (a precision/usability gap, not a hole); recommend the lib addition anyway. |
| G14 | `` `${number}` `` template-literal pattern accepts non-canonical numeric spellings (`"1e3"`, `"007"`, `"0x10"`) but rejects a valid TS numeric-literal spelling with a separator (`"1_000"`). | Verified: `"1_000"` is the **only** rejected case (`TS2322`); `"1e3"`, `"007"`, `"0x10"`, and (correctly) `"NaN"` all behave as expected of a "does this parse as a number" pattern, not a "is this what `${n}` actually prints" pattern — but every accepted string is still one `Number()` parses to a real, non-`NaN` value, so nothing crashes. `Uppercase<"straße">` was checked against the checklist's concern and is **already correctly Unicode-aware** (resolves to `"STRASSE"`, matching `"straße".toUpperCase()` at runtime exactly). | Template-literal intrinsic pattern matching for `${number}` (pre-existing); not sound-mode-specific. | N/A. | None — low severity; recommend only a documentation note that `` `${number}` `` models "parses as a number," not "is produced by number-to-string." | — | Low: routing/config code that pattern-matches numeric strings; no crash risk found. | **Out of scope** (imprecision, not unsoundness); `Uppercase` Unicode concern is **not a hole**. |
| G15 | *(reserved — folded into G14; no separate finding)* | — | — | — | — | — | — | — |
| G16 | Overload implementation signature is never checked against what its own overloads promise. | `function over(a:number):number; function over(a:string):string; function over(a:any):any{return a.toString().length}` — `over("hi")` is typed `string` per the second overload but the implementation always returns a `number`. Verified: exit 0 both modes; runtime `TypeError: s.toUpperCase is not a function`. Matches upstream **#47939**, confirmed via fetch: labeled **"Design Limitation,"** closed with "constraints of the existing architecture prevent this from being fixed." | No dedicated site; implementation-signature checking validates parameter/arity compatibility with the overload list but not per-branch return-type honesty. | **No.** Matches an upstream-acknowledged, permanent TypeScript limitation. | Checker rule (5), costed as expensive: a full fix needs flow-sensitive, per-branch checking of the implementation body against each overload's return type, keyed to which parameter type reached that branch — this is materially new work, not a gate. Cheaper partial mitigation: at minimum, verify the *unified* inferred return type of the implementation is assignable to the union of all overload return types (catches the case here, since `number` is not assignable to `string`), without attempting per-branch precision. | Not applicable to OCaml/Haskell/Kotlin/Scala (none have this overloading model); this is a TypeScript/Flow-family-specific feature and its own team has declared the general fix out of reach. | High: `lib.es5.d.ts`/`lib.dom.d.ts` are built on overloads; any user overload set with a shared, loosely-typed implementation is exposed. | **Fixable with cost** (the partial "unified return type" mitigation is cheap; full per-branch soundness is out of scope, matching upstream's own verdict) — recommend naming this a permanent §A exception if the partial mitigation is not taken, rather than leaving it silently unaddressed. |
| G17 | Overload resolution is first-syntactic-match, so an earlier, wider overload can make a later, more specific one permanently dead code — and the **declared literal return type is then a value that never occurs** for that call. | `function ordered(x:unknown):"unknown-branch"; function ordered(x:string):"string-branch"; function ordered(x:any){return typeof x==="string"?"string-branch":"unknown-branch"}` — `ordered("hi")`'s static type is `"unknown-branch"` (first overload matches `unknown` first); verified: no error assigning that to `const w:"unknown-branch"=orderedResult`, but runtime `console.log` prints `"string-branch"` — **the literal type names a value that is never produced for this call.** Matches upstream **#59064**, confirmed via fetch: closed **"Working as Intended,"** with an `any`-argument variant of the same shape. | Ordinary overload-resolution order (first match wins), unrelated to `any`-specific handling; my witness reproduces it with an ordinary `string` argument, no `any` needed, which is a stronger/more general case than the upstream issue's own reproduction. | **No.** Matches an upstream "Working as Intended" closure, but my construction shows it is not limited to the `any`-argument case the upstream issue used. | Checker rule (5), cheap: a purely syntactic **"unreachable overload" check** — compare each pair of overload signatures in declaration order; if an earlier signature's parameter types are a supertype of (or equal to) a later signature's, the later one can never be selected and should be flagged. No effect on any currently-accepted program's *values*, only warns about declarations; mechanical, no flow analysis needed. | Kotlin/Java reject or warn on unreachable overloads at the declaration site (erasure-permitting); OCaml/Haskell pattern-match exhaustiveness/reachability checking is the same idea applied to `match`. | Medium-high: any overload list ordered "general case first" (common when the general case was added later) silently shadows the specific ones. | **Fixable, cheap** — recommend as a Phase 1 gate: purely declaration-shape analysis, no new inference. |
| G18 | `ReturnType<T>`/`Parameters<T>` on an overloaded function type silently see only the **last** declared signature. | `ReturnType<typeof over>` where `over` has `(number)=>number` and `(string)=>string` overloads — verified: resolves to `string` only (assigning a `number` result fails, `TS2322`); same for `Parameters<typeof over>` (only `[string]`). Matches upstream **#28789**, **#56829** (both open, both confirm "last signature only"), and **#61398** (open, same effect when passing an overloaded function directly to `Array.prototype.map`). | `infer` over a signature list only ever sees the last entry — a documented, long-standing TypeScript behavior, not sound-mode-specific. | **No.** Matches multiple open upstream issues; not addressed by any gate. | Two options, in cost order: (6) ban-with-replacement, cheapest — under sound mode, flag `ReturnType`/`Parameters` applied directly to a known-overloaded declaration and require an explicit, non-overloaded named signature extracted by the author instead; or (5)/new-intrinsic, expensive — a new compiler intrinsic that enumerates a full signature list (e.g. `OverloadReturnTypes<T>` yielding a union, `OverloadParameters<T>` yielding a union of tuples), which needs genuinely new type-operator machinery beyond `infer`. | No ML-family precedent (no overloading); TypeScript's own `lib.es5.d.ts` (`Array.prototype.reduce`, 20+ overloads) is the standard "large overload set" case this would need to handle if the expensive option is chosen. | High ecosystem-facing: any codebase reflecting on an overloaded ambient declaration (very common for DOM/Node APIs) silently gets one arbitrary branch's shape. | **Fixable with cost** — cheap ban-with-replacement now; new intrinsic machinery only if the ban proves too disruptive in practice. |
| G19 | Extra-argument arity permissiveness silently changes semantics when an ambient function is passed directly as a callback (`["1","2","3"].map(parseInt)`). | Verified: exit 0 both modes; runtime `[1, NaN, NaN, NaN]` — **not a crash and not a type violation** (`NaN` is a legitimate `number`; the array genuinely is `number[]`). | `Array.prototype.map`'s callback type provides `(value,index,array)`, and `parseInt(string,radix)` accepts the second positional argument as `radix`, so `index` (1,2,3,...) is silently used as the radix. | N/A — already-documented, intentional permissiveness (ts-features-soundness F41: "Keep both as explicit, documented, safe permissiveness... Neither can cause a crash by itself"). | None from the checker — this is a semantic footgun, not a soundness violation (nothing here is unsound: every value produced really does have the type the program claims). The ecosystem already has a lint-level answer: `eslint-plugin-unicorn`'s `no-array-callback-reference` rule flags exactly this pattern. | — | High-frequency *pattern*, but zero soundness impact — recorded here only because the checklist named it explicitly. | **Out of scope for a soundness ledger** — not a type-soundness violation; recommend a lint rule, not a checker change. |
| G20 | Bundle: `this`-parameter contravariance, `strictBindCallApply` for `.call`/`.apply`/`.bind`, abstract-class-to-construct-signature assignability, callable+newable hybrid types, bare `Function` type. | All verified already sound. `useThis.call(wrongThis,"hi")` is correctly rejected (`TS2741`) even under plain `--strict`. `addTwo.call(null,"x","y")`, `.apply(null,["x","y"])`, `.bind(null,"x")` (all with no casts) are each correctly rejected, both modes identical. Abstract classes are already correctly non-assignable to a concrete `new()=>T` construct signature. | N/A (all pre-existing, correct, `strictBindCallApply`-driven behavior; §H already notes this flag folds into Phase 1 plumbing with no separate gate needed). | Yes (§H, `strictBindCallApply` folded into plumbing). | None needed. | — | — | **Not a hole** (bundled, verified). |
| G21 | Bundle: tuple length variance (`[a,b]` to `[a,b?]`, `[a]` to `[a,...b[]]`), readonly-tuple-to-mutable-tuple assignment, array-to-fixed-tuple assignment. | All verified already sound. `[a,b?]`/`[a,...b[]]` widenings are correctly accepted (both sound: a value with more elements than required always satisfies a looser shape). Readonly-tuple-to-mutable is **already rejected today**, both modes identically: `TS4104: The type 'RoTuple' is 'readonly' and cannot be assigned to the mutable type 'MutTuple'` — a dedicated, pre-existing diagnostic, separate from array covariance. `number[]` to `[number,number]` is correctly rejected: `TS2345`, "Target requires 2 element(s) but source may have fewer." | N/A / **Yes**, pre-existing (`TS4104` exists independently of the array-variance table this ledger otherwise discusses). | Yes (pre-existing TypeScript behavior, not something v2 needs to add). | None needed. This directly resolves the brief's flagged suspicion ("v2 arrays gate excludes tuples for assignability: Phase 1 gap") **for the readonly-to-mutable and arity-mismatch cases specifically** — those were never actually gap-dependent; contrast with G22, which is the real gap. | — | — | **Not a hole** for these three variants; **see G22** for the real tuple gap. |
| G22 | **Mutable tuple-to-tuple covariant mutation is not caught by sound mode's own invariance table, despite the table already having tuple support built.** | `function corrupt(t:[string\|number,string\|number]){t[0]=42} const p:[string,string]=["a","b"]; corrupt(p); p[0].toUpperCase()` — verified: exit 0 under **both** `--strict` and `--sound`; runtime `TypeError: strPair[0].toUpperCase is not a function`. Reproduced identically via a **direct assignment** with no function call (`const w:[string\|number,string\|number]=p; w[0]=42;`), ruling out a call-boundary-specific explanation. | **Precisely pinpointed:** `relater.go:3896` — the fast-path type-reference comparison (`source.Target()==target.Target() && !isTupleType(source) && ...`) that consults `getVariances`/`getSoundInvariantArrayVariances` (`relater.go:1317-1361`, confirmed present and correctly built for tuples) **explicitly excludes tuples** via `!isTupleType(source)`. Tuple-to-tuple comparisons fall through to ordinary elementwise structural comparison instead, which has no sound-mode invariance check at all. The invariance table exists and is correct; it is simply unreachable for the one case this ledger's headline concern is about. | **No — confirmed regression in an already-started Phase 1 gate**, not a missing design. Contrast with G23 (arrays), where the identical mechanism already works. | Checker rule (5), small: either (a) remove/refine the `!isTupleType(source)` exclusion at `relater.go:3896` so same-arity/same-flags tuples also take the fast path under `c.sound` (the table it would then reach is already correct), or (b) if that exclusion exists for an orthogonal reason (e.g. optional/rest-element or `TS4104`-readonly special-casing that the array fast path doesn't need), add an equivalent per-element invariance check inside the tuple-specific elementwise comparison path instead, gated identically to `isSoundInvariantArrayOrTupleTarget`. Estimated small (~10-30 lines): this is completing a partially-built gate, not new machinery. | Same as the array case already in the plan (§B row: "arrays and tuples known to be covariant"); Rust `Vec<T>`/fixed-size arrays and Kotlin `Array<T>` are both invariant by default for exactly this reason. | High: fixed-length tuples used as lightweight records/pairs (a very common pattern, including in this very checkout's own AST types) are exposed identically to the array case the plan already fixes. | **Fixable, small, high priority** — recommend as the top action item: it directly reopens the plan's own stated headline hole, through a path the plan's own array table was supposed to already cover. |
| G23 | Array-parameter covariant mutation (`Dog[]`/`Animal[]` through a function parameter) — the plan's original headline array example. | `function f(a:(string\|number)[]){a.push(42)} declare const s:string[]; f(s)` — verified: exit 0 under `--strict` (unsound); **correctly rejected under `--sound`**, `TS2345`, surfaced via a `concat`-method-incompatibility message (an artifact of comparing the two `Array<T>` shapes invariantly, not a separate bug — every array method's signature is compared once `T` itself is invariant). Same result for `.splice(...)`. | `relater.go:1317-1330` (`getVariances`, gated by `soundGateApplies`/`isSoundInvariantArrayOrTupleTarget`), reached via the type-reference fast path at `relater.go:3896` (which, unlike the tuple case, does **not** exclude arrays). | **Yes (§B2)**, verified working exactly as designed. | None needed — cite as the working positive control that isolates G22's bug to the `!isTupleType` exclusion specifically, since arrays and tuples share the same variance-table code and only differ in whether the fast path is reachable. | — | High (per plan). | **Already fixed**, confirmed by direct test; presented here as the contrast case that pinpoints G22. |
| G24 | `Array.from`/`Array.of`/`new Array(n)` holes/`fill` reference-sharing aliasing. | `new Array(3).fill({x:1})` — all three elements are literally the same object reference; mutating one mutates "all." Not independently re-verified with a fresh probe beyond source inspection, since the plan already carves this out. | N/A — this is aliasing, not a type error: the type `{x:number}[]` is accurate; every element genuinely has that shape at every moment. | Yes — **out of scope by §A's own named exception** ("aliasing-without-ownership"). | None. | — | — | **Out of scope** (already named in §A). |
| G25 | `readonly T[]`'s `.slice()`/`.map()`/`.filter()` returning a mutable array. | Verified: `ro.slice()` and `ro.map(...)` both type as plain mutable arrays with no error, and pushing into the result is fine — because these methods return a **fresh** array with no live alias to the original `readonly` one. | N/A — correct by construction, not a hole. | Yes (design is already correct). | None. | — | — | **Not a hole.** |
| G26 | Manual `Symbol.iterator` protocol consumption reads `.value` as a claimed `T` even when `.done` is `true`, because `Iterable<T>`'s bare (1-argument) form defaults `TReturn` to `any`. | `function firstOf<T>(it:Iterable<T>):T{const r=it[Symbol.iterator]().next(); return r.value} firstOf([] as number[]).toFixed(1)` — verified: exit 0 both modes; runtime `TypeError: Cannot read properties of undefined (reading 'toFixed')`. | `lib.es2015.iterable.d.ts:39` (`interface Iterator<T,TReturn=any,TNext=any>`) and `:46` (`interface Iterable<T,TReturn=any,TNext=any>`) — the default `TReturn=any` means `IteratorResult<T,any>.value` is `T\|any`, which collapses to `any`, and `any` is silently returnable as the declared `T`. | **No.** `strictBuiltinIteratorReturn` (already forced by the plan) governs a *generator's own* `return` statement, not a *consumer's* read of `.value` on a lib-typed `Iterable<T>` used with its default type arguments — this is an orthogonal, lib.d.ts-level gap. | Lib change (2), cheapest and most surgical: change the default in `lib.es2015.iterable.d.ts:39,46` from `TReturn=any` to `TReturn=undefined` (matching what every built-in iterable — arrays, `Map`, `Set`, generators — actually returns as `.value` on completion). This makes `result.value`'s type `T\|undefined` instead of collapsing to `any`, forcing exactly the `.done` narrowing that was silently skipped here, with **no checker change at all**. | Rust's `Iterator::next()` returns `Option<T>`, forcing the caller to handle "no more items" structurally, with no equivalent of a silent `any` escape. | Medium: most code uses `for...of`/`for await` (which already narrow correctly) rather than the manual protocol, but manual protocol use is exactly the pattern async-iterator polyfills and custom-iteration libraries use. | **Fixable, small, lib-only** — no checker work required. |
| G27 | Generator `yield`/`next(arg)` type roundtrip, and `for await` over an async generator. | Probed but **not falsified**: `function* gen():Generator<number,string,boolean>{const r=yield 1; const b:boolean=r; return "done"}` and a `for await` loop over an `AsyncGenerator<number>` both compiled clean with no witness of a mismatch, in both modes. | N/A. | Not independently confirmed either way beyond these two constructions. | — | — | — | **Lower confidence — flagged as needing more probes**, not claimed sound or unsound. Recommend a follow-up specifically on `next(arg)` type mismatches across multiple `yield` sites and `AsyncGenerator`'s own `TReturn` default (likely the same `any` default as G26, not independently confirmed here). |
| G28 | Numeric enums: a literal out-of-range value is already rejected, but **any `number`-typed value** (not a literal) — including the ordinary bitflag-combination idiom — remains fully assignable with **zero gate**, in both modes. | `enum E{X,Y} declare const n:number; const v:E=n;` — verified: exit 0, both modes (the general "number variable to enum" hole is wide open, broader than just bitflags). `enum Flags{A=1<<0,B=1<<1,C=1<<2} const c:Flags=Flags.A\|Flags.B;` — verified: exit 0, both modes (confirms council2-soundness's F5 bitflag finding independently). Contrast: `const bad:E=5;` (a bare literal) **is** already rejected today, `TS2322`, in both modes — the literal-specific check is pre-existing and unrelated to either gap above. | No `c.sound` site found anywhere for enum-range checking; this rule (§B row 19 in the plan) is designed but not yet built in this seven-gate prototype. | **No** — neither the general numeric-range check nor the flag-enum carve-out (both designed in the plan, per council2-soundness F5) exist in this build yet. | Two-part fix, matching the plan's own F5 recommendation: (4) new opt-in syntax for the legitimate idiom — a distinct `flags enum` declaration form (contextual keyword) whose members retain their enum type through `\|`/`&`/`^`/`~` combination via special-cased operator typing, so `Flags.A\|Flags.B` stays `Flags`, not `number`; ordinary enums get no such carve-out. (5) checker rule for ordinary enums — extend the *already-working* literal-range check to reject a general `number`-typed expression (not just an out-of-range literal), requiring an explicit cast for a non-literal numeric value, mirroring `as`'s existing explicitness requirement (§E2). | Rust's `bitflags!` macro and C#'s `[Flags]` attribute are both distinct, opt-in declaration forms specifically because their language teams independently reached the same conclusion: ordinary closed enums and open bitflag types are different contracts that need different declarations, not one enum rule with silent exceptions. | High: this codebase's own `TypeFlags`/`ModifierFlags`/`NodeFlags`/`ObjectFlags` (cited elsewhere in this plan) are exactly this idiom — shipping the numeric-range gate without the carve-out breaks the compiler implementing sound mode against itself. | **Fixable, but sequencing matters** — the flag-enum carve-out (design work, new syntax) must land no later than the numeric-range gate (mechanical, cheap) or Phase 1 visibly breaks this repository's own code, exactly as council2-soundness F5 already warned. |
| G29 | `const enum` cross-module inlining under `isolatedModules`; string enums. | Not independently re-verified this session; already catalogued (ts-features-soundness F52 "already sound," F53 "restrict or reject — the cross-file trust assumption fights modular, nominal checking"). | N/A. | Catalogued, not re-verified here. | Defer to the existing catalog entry; no new evidence to add. | — | — | **Out of scope for this session** — low priority, already recorded elsewhere, not independently re-verified for time reasons. |

## 3. Fix designs

### G1 — Generic-receiver invariant-write check (the plan's most urgent gap)

**Rule text.** Wherever a value is written through an expression whose static
type resolves through an unresolved type parameter `T` (a bare `b: T`, or a
homomorphic mapped type over `T`, e.g. `Identity<T>`), the write's right-hand
type must be assignable to the property's type *as computed against `T`
itself* (an unresolved indexed-access type, `T["prop"]`), not against
whatever the constraint's own declared type says. This is true for:

1. Direct property assignment: `b.value = x` — **designed, unbuilt.**
2. Destructuring-assignment targets: `({value: b.value} = obj)` — **not
   designed, not built.**
3. `Object.assign(b, source)` where `b: T` — closed automatically once §F3's
   existing "target must be a fresh literal" rule is actually implemented,
   since a bare type-parameter reference is never a fresh literal.
4. A mutating method call whose receiver resolves through `T`
   (`b.items.push(x)`, `.splice(...)`, element writes `b.items[i] = x`) —
   requires the same invariance re-check as G23's already-working array gate,
   invoked from the property-read site when the read feeds a known-mutating
   call, not a new mechanism.

**Accept:**
```ts
function swap<T extends Box>(a: T, b: T) {
  const tmp = a.value; a.value = b.value; b.value = tmp; // both sides are T["value"]
}
```
**Reject (all four vectors, using the ledger's own witnesses):**
```ts
function corrupt<T extends Box>(b: T) { b.value = 42; }
function corruptD<T extends Box>(b: T) { ({ value: b.value } = { value: 42 }); }
function corruptA<T extends Box>(b: T) { Object.assign(b, { value: 42 }); }
function corruptP<T extends { items: string[] }>(b: T) { b.items.push(42 as unknown as string); }
```

**Interaction with §B2.** This is not a sixth `Relation` or new cache; it
reuses the invariant-mutable-property check already scoped for concrete
receivers, triggered from an additional call site (a type-parameter-typed
property write) rather than only from `propertyRelatedTo`.

### G22 — Tuple invariance dispatch fix

**Rule text.** Under `c.sound`, a tuple-to-tuple comparison of the same arity
and readonly-ness must consult the same per-element invariance table arrays
already use, either by removing the tuple exclusion from the fast path
(`relater.go:3896`) or by adding an equivalent gate to the tuple elementwise
comparison path.

**Accept:** `const t: readonly [string, string] = ["a", "b"];` (still
covariant — read-only, no write position).
**Reject (today: compiles clean, verified crash):**
```ts
function corrupt(t: [string | number, string | number]) { t[0] = 42; }
const p: [string, string] = ["a", "b"];
corrupt(p);
p[0].toUpperCase(); // TypeError
```

**Interaction with G23/§B2.** Confirmed same underlying table
(`getSoundInvariantArrayVariances`); this is a dispatch fix, not a new rule.

### G9/G11 — `exactOptionalPropertyTypes` is load-bearing beyond its stated purpose

No new rule text: §F5 already mandates this flag under sound mode. This
ledger adds two regression tests that were not previously identified as
depending on it: `Required<T>` on an explicitly-`|undefined` optional
property (G9), and a `Partial<T>` spread with an explicit `undefined` field
in a fresh literal argument (G11). Both should be added to the plan's
acceptance suite (§K) as evidence that §F5 is necessary, not merely
sufficient, for soundness elsewhere in the type system.

### G17 — Unreachable-overload check

**Rule text.** For a function declaration with `N` overload signatures in
source order, if signature `i`'s parameter types are each a supertype of (or
equal to) the corresponding parameter types of signature `j` for some `j >
i`, emit a warning-class diagnostic on signature `j`: "this overload is
unreachable; signature `i` above it already matches every argument it
accepts." Purely a shape comparison across declared signatures; does not run
per-call, does not affect any accepted program's type at a call site — a
prerequisite check would be needed to keep this from firing on intentional,
narrowing catch-all patterns (verify against `Array.prototype.reduce`'s own
overload set in `lib.es5.d.ts` before shipping, since it is the largest real
overload set in the bundled libs).

### G28 — Flag-enum declaration form

**Rule text.** `flags enum Name { ... }` behaves like an ordinary numeric
enum for member declaration, but (a) `|`, `&`, `^`, and `~` applied to its
members or to expressions of its type produce the same enum type, not
`number`; (b) assigning any *other* `number`-typed expression to it is
rejected exactly like an ordinary enum once G28's numeric-range gate ships.
Ordinary (non-`flags`) enums gain the numeric-range gate with no carve-out.

**Accept:** `enum Flags { A = 1, B = 2 } ` declared with the `flags` modifier
→ `Flags.A | Flags.B` stays type `Flags`.
**Reject (ordinary enum, once the range gate ships):**
```ts
enum E { X, Y }
declare const n: number;
const v: E = n; // ERROR: number is not assignable to E without a cast
```

## 4. Cross-cutting requirements for the designer

- **G1 and G22 are the same category of bug**, one level apart: a headline
  invariance rule that works for a *concrete* receiver but is silently
  unreachable for a *parameterized* one (G1: type parameters; G22: tuples
  specifically, versus arrays which already work). Any future gate that
  makes a relation invariant "for concrete X" should ship with an explicit
  test for "the same relation, but through a type parameter / through a
  tuple," because this ledger found the gap in **both** of this plan's two
  invariance gates independently, via the identical failure shape.
- **The seven built gates generalize further than their own documentation
  claims** (G3, G4, G5, G23) — method-bivariance removal in particular
  closes three checklist items nobody had connected to it. When scoping
  remaining work, re-verify against the *built* gates before assuming a
  checklist item needs new code; several of this ledger's rows exist only to
  record "already fixed, no action needed."
- **Two upstream-acknowledged permanent limitations** (G16 "Design
  Limitation" #47939, G17 "Working as Intended" #59064) should be named
  explicitly in §A's out-of-scope list if the cheap partial mitigations
  (unified-return-type check for G16; unreachable-overload warning for G17)
  are not taken, following the same discipline council2-soundness already
  applied to unbound method references.
- **Sequencing risk on G28**: shipping the numeric-enum range gate before the
  flag-enum carve-out breaks this repository's own bitflag-typed AST fields
  (`ModifierFlags`, `NodeFlags`, `ObjectFlags`, `TypeFlags`) — do not land
  them as separate increments.

## 5. Questions

1. For G1's fourth vector (mutating method calls through a generic receiver),
   is it acceptable to gate on a fixed list of known-mutating `Array.prototype`
   methods (`push`, `pop`, `shift`, `unshift`, `splice`, `sort`, `reverse`,
   `copyWithin`, `fill`), or does the design want a general "does this method's
   signature contain a parameter position that writes back into `this`"
   analysis that would also catch a user-defined mutating method on a
   constrained interface?
2. For G10 (`Mutable<T>` via `-readonly`), should the fix reject the *cast*
   only, or also reject a *bare, uncast* structural assignment between a type
   and its `-readonly` mapped counterpart (not yet independently verified in
   this session — worth a follow-up probe before committing to the cast-only
   scope in §3)?
3. G17's unreachable-overload check needs a decision on severity: error (breaks
   existing code with "general case first" overload lists, high migration
   cost) or warning (safe, but sound mode's other rules are otherwise all
   errors) — which convention does the plan want for a diagnostic that is
   purely declaration-shaped and never affects a call site's type?
4. For G18, is the ban-with-replacement (reject `ReturnType`/`Parameters` on a
   known-overloaded declaration under sound mode) acceptable given how common
   reflecting on ambient (DOM/Node) overloaded declarations is, or does the
   ecosystem-impact argue for the more expensive new-intrinsic route despite
   the cost?
5. G26's lib fix (`TReturn=any` → `TReturn=undefined` in
   `lib.es2015.iterable.d.ts`) changes the default for *every* consumer of the
   bare `Iterable<T>`/`Iterator<T>` forms, not just sound-mode code — is a
   lib-wide default change in scope for this plan, or does it need to be
   sound-mode-gated somehow (and if so, how, given defaults are resolved at
   parse time, not check time)?
6. Is G9/G11's finding — that §F5 (`exactOptionalPropertyTypes`) is load-bearing
   for two mapped-type-adjacent holes nobody connected to it before — reason
   to promote §F5 earlier in the phased plan (§I) if it currently ships later
   than Phase 1, given how much it turns out to already fix?
7. G27 (generator `next(arg)`/`AsyncGenerator` `TReturn`) was not falsified in
   this session for lack of time, not because it was confirmed sound — does
   the designer want a dedicated follow-up pass on generator/async-iterator
   typing specifically, given G26 already found one real hole in the
   adjacent `Iterable<T>` default?
8. Should G13 (`Omit`/`Pick` on unions) and G14 (template-literal numeric
   pattern looseness) be recorded in the plan at all, given both are verified
   *not* to be soundness violations — or does the plan want a separate
   "known imprecision, not unsoundness" appendix so they are not lost between
   councils?

## 6. References

- This session's probes: `/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/g-ledger/*.ts`
  (every file referenced by name in §2 above; `rt_*.ts` files were run through
  `node --experimental-transform-types` for runtime confirmation, the rest
  through `tsgo-sound --noEmit --strict[--sound]`).
- Checker source read this session: `tsc/internal/checker/relater.go:1317-1475`
  (`getVariances`, `getSoundInvariantArrayVariances`, `getVariancesWorker`),
  `:1529-1620` (`compareSignaturesRelated`, `methodBivariant`), `:3896-3920`
  (tuple exclusion from the variance fast path — G22's root cause);
  `tsc/internal/checker/checker.go:2676-2697` (`checkTypeParameterDeferred`,
  `in`/`out` validation), `:12982-13018` (`checkAssignmentOperator`),
  `:14162-14183` (`soundGateApplies`), `:22058-22075` (union-write
  intersection), `:23130-23142` (`instantiateMappedTypeTemplate` — G9's root
  cause), `:29621-29633` (`removeMissingType`/`removeMissingOrUndefinedType`).
- `tsc/internal/bundled/libs/lib.es2015.iterable.d.ts:39,46` (`Iterable`/
  `Iterator` `TReturn=any` default — G26's root cause).
- Upstream microsoft/TypeScript issues fetched/searched this session:
  [#47939](https://github.com/microsoft/TypeScript/issues/47939) (G16,
  "Design Limitation"), [#59064](https://github.com/microsoft/TypeScript/issues/59064)
  (G17, "Working as Intended"), [#28789](https://github.com/microsoft/TypeScript/issues/28789),
  [#56829](https://github.com/microsoft/TypeScript/issues/56829),
  [#61398](https://github.com/microsoft/TypeScript/issues/61398) (G18, all open),
  [#47263](https://github.com/microsoft/TypeScript/issues/47263),
  [#39556](https://github.com/microsoft/TypeScript/issues/39556),
  [#54525](https://github.com/microsoft/TypeScript/issues/54525) (G13, all open).
- TypeScript handbook, Generics page (variance-measurement-inaccuracy
  admission for circular types, cited in G5):
  https://www.typescriptlang.org/docs/handbook/2/generics.html
- Read for context, not re-litigated: `.workplace/docs/sound-plan-v2.md` §B,
  §C, §D, §F, §H; `.workplace/docs/unsoundness/01-mutation-variance.md`
  §2.6, §3; `.workplace/docs/unsoundness/03-spread-intersection.md` §1.6,
  §2.9; `.workplace/docs/ts-features-soundness.md` categories F, G, H, J, K;
  `council2-soundness.md` (scratchpad) findings F1, F5, F7, F8.
