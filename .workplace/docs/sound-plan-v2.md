# Sound TypeScript Mode: Plan v2

Status: draft for review. Owner: designer (this document only).

## 0. Why v2

Plan v1 (`sound-mode-design.md`) designed a new Hindley-Milner (HM) checker
with nominal records, in a separate package. The user judged it too rigid:
HM does not fit how real TypeScript code is written and shared. Five council
studies then measured, with a built compiler, where TypeScript is actually
unsound, topic by topic:

- `01-mutation-variance.md` — `readonly`, covariant mutable properties and
  arrays, method bivariance.
- `02-escape-hatches.md` — `any`, `as`, `!`, type guards, `.d.ts` trust.
- `03-spread-intersection.md` — generic object spread, `Object.assign`.
- `04-inference.md` — return types, parameter types, narrowing.
- `05-typed-exceptions.md` — `throw`/`catch`, `throws` clauses.

This plan takes the **opposite trade-off** from the decisions TypeScript's
own GitHub issues recorded, wherever the studies show soundness is
achievable without rebuilding the type system. The headline finding that
drives the whole plan: **the two worst holes (a mutable field silently
widening, and array covariance) are not caused by structural typing.**
Study 01 tested this directly with private-field brands and found the holes
open under nominal typing too. They are caused by **comparing a mutable
position covariantly**. The fix is **invariance**, not nominality. This one
finding changes the architecture (§H): sound mode does not need a second
type system. It needs about thirty small, targeted changes to the type
system TypeScript already has, plus two pieces of genuinely new machinery
(throws-type inference, opt-in nominal identity).

Every rule below cites its source study, its checker location (file:line,
verified in this checkout unless marked "to confirm in Phase 1"), and an
accept/reject example.

---

## A. What "sound" means for this mode

**Definition.** A program is sound under this mode if every operation it
performs at runtime acts on a value within the static type the checker
assigned to it, except at a declared, listed trust boundary. A trust
boundary is any point where a value enters from code the checker did not
verify: a `.d.ts` import, an `unsafeCast`, a JSON payload. Every trust
boundary is visible, greppable, and counted in a build report. Nothing is
silently unsound.

**In scope:**

- **Type safety of operations.** A value's static type must describe every
  operation the runtime performs on it: property reads, calls, arithmetic,
  array indexing.
- **Exhaustiveness.** A `switch` or narrowing chain over a closed union or
  enum must handle every member, or the checker must show what is missing.
- **Error typing.** A function's `throws` type (§G) must describe every
  value that can leave it as an exception, except through a declared,
  untyped boundary.

**Out of scope, deliberately:**

- **Termination.** Sound mode does not prove a function returns, or a loop
  ends. No language reviewed in the studies attempts this outside dependent
  type theory (`research-hm-sound.md` §5), and it is orthogonal to type
  safety.
- **Aliasing without ownership.** `readonly` stops one write expression. It
  does not stop a live mutable alias elsewhere from changing the same
  object (study 01 §1 item 1). Closing this needs an ownership/uniqueness
  discipline (Rust, Pony); it is flagged as future work in §L, not
  attempted here.
- **Host and runtime bugs.** A `.d.ts` file that lies about what its JS
  actually does is a trust-boundary violation, not a type-system bug. Sound
  mode reports the boundary; it does not verify the JS behind it.
- **Unbound method references.** A method value read off an object and
  called detached from it (`const g = counter.increment; g()`) loses
  `this` at runtime, with no compile error (`ts-features-soundness.md`
  F86, §K program 30). Closing this needs a mandatory `this`-parameter
  check on every method that reads `this`, with no opt-out; the studies
  did not measure its real-code cost (council v2, soundness review F4), so
  it stays a named, permanent gap for this plan (§L Q7), not a rule.

**The trust-boundary rule, stated precisely** (council v2 decision 1). A
sound-mode gate in §B-§G — invariance, contravariance, or any other new
check — applies only when the declaration that fixes the property's,
parameter's, or return position's type lives in a file compiled under
`--sound`. A type declared in a `.d.ts` file, trusted or wrapped (§E4),
keeps today's standard rules (covariant, bivariant, `as`-comparable) on
both sides of any relation touching it. Three consequences follow, and
each is a required acceptance check (§K):

1. An empty sound-mode file with the default lib produces **zero errors**.
   The lib itself is never gated, because every lib declaration lives in a
   `.d.ts` file.
2. A value flowing from sound-mode application code into a library-
   declared (`.d.ts`) parameter is checked by the library's own, unchanged
   rule. Consumer-to-library flows keep compiling.
3. A value flowing from a library import back into sound-mode application
   code, written to through a property the application itself declared, is
   gated by the application's own sound rule. Library-to-consumer flows
   are gated exactly where the application's own code does the writing.

Soundness holds because a value crossing a `.d.ts` boundary is already,
by this section's own definition, at a trust boundary; §E4's manifest is
where that risk is accounted for, exactly as it already is for `any`.

**`--sound` forces the whole strict family on.** `strictNullChecks`,
`strictFunctionTypes`, `noImplicitAny`, `strictBindCallApply`,
`alwaysStrict`, `useUnknownInCatchVariables`, and every other
`strict`-scoped flag are forced true the moment `--sound` is true; there
is no way to combine `--sound` with `strict: false` or an individual
strict flag turned off. This removes the need for several rules below
(B row cost table; §I) to gate anything separately — they are already
true under a forced strict family, not new gates.

**Accept:** a value typed `string` is a string at every point it is read, in
every file that compiles under sound mode, except inside a file or
expression the trust-boundary report names.
**Reject:** "sound mode never crashes." It does not attempt to prove
absence of stack overflows, infinite loops, or out-of-memory failures.

---

## B. The opposite-trade-off table

One row per recorded TypeScript decision. "What breaks" is measured where a
study measured it; otherwise it is an estimate, marked *(est.)*.

| # | TS decision & stated rationale | Sound-mode decision | Soundness argument | What breaks | Migration aid |
|---|---|---|---|---|---|
| 1 | Method-syntax parameters are bivariant regardless of `strictFunctionTypes` (`relater.go:1532`). Rationale: matches common OOP override-widening; opt-in `strictMethodType` request (#57783) shows the community wants strictness but fears the break. | **Only method-syntax members** (`f(x: T): void` written directly in an interface/class/type-literal body) are exempt from row 2's invariance rule, because they are made **non-writable** under sound: assigning to a method member (`obj.f = ...`) is rejected (fires as the existing `TS2540`, "cannot assign to a read-only property," applied to method-syntax members specifically). Being non-writable, they are compared purely as call signatures — contravariant parameters, covariant return, bivariant exemption removed. A function-typed *property* (`f: (x:T)=>void`, declared with `:`) is a writable data member and is **not** exempt — it falls under row 2. | A position that can never be written to needs only the ordinary contravariant/covariant function-subtyping rule; making it non-writable is what earns it the exemption, not merely "being a function type" — a mutable function-typed property is exactly as writable as any other mutable field, and applying function-subtyping alone to it (instead of invariance) reopens a write-through-an-alias hole (council v2 correction, see §B-examples). | High: class hierarchies, event-handler interfaces (study 01 §2.6, §3); measured 110 of 112 lib errors from an empty file come from this one rule alone against `lib.dom.d.ts`'s `addEventListener` overrides (council2-impl, empty-file probe) — see the trust-boundary rule (§A) for why the lib itself stays clean once scoped. | Dart's `covariant` keyword as a scoped, explicit escape (study 01 OQ6). |
| 2 | Covariant mutable properties and arrays. `relater.go:1318`: "Arrays and tuples are known to be covariant, no need to spend time computing this" — a hardcoded assumption. | Mutable *data* property and array element types invariant for value flow (assignment, argument passing); `readonly` stays covariant. **A function-typed property (`cb: (a: Animal) => void`) is a data member and is covered by this rule too** — it is invariant when mutable, covariant only when declared `readonly` (council v2 correction; see §B-examples). Exemptions: a fresh, unaliased object literal on the source side; declaration conformance (`interface ... extends`, `class ... implements`); a `.d.ts`-declared target (§A trust-boundary rule — this is how DOM callback properties such as `onclick` stay unaffected). A subtype may narrow a mutable property only by redeclaring it `readonly`. A write through a type-parameter-typed (or mapped-type-over-a-type-parameter) receiver is checked against the indexed access type `T[K]`, not the constraint's property type. | A written-to position is both read (needs covariance) and written (needs contravariance); only invariance satisfies both (study 01 §3, the OCaml/Kotlin/Rust precedent) — but a fresh literal has no other live reference to invalidate, and a declaration relationship is a shape claim, not a live write, so both are safe to exempt. The generic-receiver rule closes a bypass a bare invariance gate misses entirely (council v2, council2-soundness F1). A mutable function-typed property is exactly as writable as any other mutable field, so applying only function-subtyping (rather than invariance) to it leaves a write-through-an-alias hole open (council v2 correction, §B-examples). | High: naive invariance with no exemptions adds 257 errors to one real schema file, 96% from declaration conformance (council2-impl, measured); with the fresh-literal and declaration-conformance exemptions, four of five sampled real files gain 0-11 errors. Passing a narrower array/object where a wider one is only ever read stays common (study 01 §5, *(est.)*, qualitative). Callback-typed properties (React-style `onClick` props, event-handler fields) are the highest-volume case of this row specifically. | A live Phase 2 compiler inference rule, not a one-time codemod: treat a property/parameter as invariant-safe-as-read unless the checker can prove it is ever written, index-assigned, or passed to a known-mutating call, within `c.sound`-compiled code (study 01 §5 aid 1's algorithm, adopted as a standing rule — council v2 decision 10, §L Q updated). For a callback field specifically: declare it `readonly` (the React props convention already does this for `onClick`-shaped members) to keep covariant assignability with no write restriction. |
| 3 | #33911, writing a common property of a union type: closed, labeled **Design Limitation**, "constraints of the existing architecture prevent this from being fixed." | Writing through a union-typed reference must satisfy the intersection of every member's property type. | Whichever member the value is at runtime, the write must be valid for it — the checker cannot narrow without a check, so it must satisfy all members. | Low-medium; usually a latent bug per the issue itself (study 01 §4d). | Require a discriminant check before the write; already idiomatic. |
| 4 | `as T` accepts a downcast whenever `isTypeComparableTo(target, widenedSource)` holds in **either** direction (`checker.go:12503-12512`). Non-goal: "apply a sound or provably correct type system." | `as T` requires `source <: target`: `isTypeAssignableTo(source, target)`, no base-widening, no reverse direction. | An assertion should add no claim the checker has not proved; anything else is an unverified claim about a value the checker cannot see. | High: 70% of a hand-classified 50-site sample is a downcast, an inference gap, or an untyped boundary (study 02 §2.4). | Codemod rejected sites to `unsafeCast`; burn down inference gaps first (27%), then boundaries (27%). |
| 5 | `x as never` type-checks for any `x`, because `never` is comparable to everything as a source (`relater.go:208-261`). | `never` is not a valid assertion target. | `as never` is a four-character universal cast, shorter than `as unknown as T`; banning it closes rule 4's own back door (study 02 §1.2, §4.4). | Rare; found in no sampled file (study 02 cost table). | None needed. |
| 6 | `satisfies` uses plain assignability (`checker.go:10933`), so it inherits bivariance and every other assignability hole. | No separate rule; `satisfies` becomes sound automatically once assignability (rules 1, 2) is sound. | It never widens the checked expression's type and it keeps excess-property checking; the only gap is the relation it calls (study 02 §4.1.4). | None directly (study 02 cost table: 0 sites in sample). | None. |
| 7 | `!`, `x is T`, `asserts x is T` are unchecked: `checkNonNullAssertion` is three lines with no test (`checker.go:10803`); a type-predicate body is never read (`checker.go:3099-3142`). | `!` removed, replaced by `assertDefined(x, msg)`. Guards must be inferred from a verifiable body or marked `unsafe`. `asserts` must provably throw on the complement. | Each is a claim with no check; a real function or a body-verified guard has a real runtime check behind the claim (study 02 §4.3-4.4). | High for `!` (repo tests alone: 29.8/1000 lines); medium for guards (0.2-0.5/1000 lines, study 02 §2.3-2.4). | Mechanical codemod `!` → `assertDefined`; keep shallow guards, add `unsafe` to deep ones. |
| 8 | Excess-property checks fire only on a fresh object literal directly assigned; passing the same literal through a variable or a spread bypasses it (#19775, #26798). | Excess-property checks fire at every construction site: variable initializer, argument, array element, return, class field, spread operand with a known key set. | The check belongs to the value being constructed, not to the syntax that names it (study 03 rule 5). | High: any object built with extra keys through a variable or spread (study 03 cost table, ≥100/1000 files). | Existing quick-fix (add the missing key) extended to spread operands. |
| 9 | Generic object spread returns the intersection `A & B` (#28234), an explicit, informed trade Anders Hejlsberg made against a `Pick`/`Exclude` encoding judged "too complex." Follow-up #50559 shows it still breaks. | One spread algorithm. Concrete spread's already-sound property-by-property rule (`checker.go:13640-13694`) applies to the generic case too, via a `Spread<L,R>` operator computed the way `getRestType` already computes `Omit` for the generic case (`checker.go:18131`). | A conflicting key becomes `never`, a value assignable to everything; `Spread<L,R>` never produces `never` for an inhabited construction (study 03 §2.1, rule 1). | Low: ~15 sites in 2659 production files, ~6/1000 files (study 03 §6.1). | Codemod generic return types to `Spread<A,B>`; the diagnostic already names the type. |
| 10 | `Object.assign<T,U>(target: T, source: U): T & U`, plus a fourth, variadic overload returning `any` (`lib.es2015.core.d.ts:284-311`). | Typed via `Spread`, same as rule 9; the `any` overload removed; a non-literal `target` is rejected (it silently corrupts the variable's declared type). | Same intersection defect, plus an unconstrained `any` escape, plus a type that goes stale the moment the call mutates its argument (study 03 §2.6). | Medium: ~50/1000 files call `Object.assign` (study 03 cost table). | Codemod to spread for the copy form; hand review for the mutating form. |
| 11 | `Function` and bare `Object` type almost anything through (`c.anyType`-shaped return, near-`any` field access). | Both rejected from sound-mode source. | Neither expresses a real capability; every real use has a real function type or record type available (`ts-features-soundness.md` F79). | Medium: legacy call-forwarding code, some older `.d.ts` files. | Replace with a real signature or record type. |
| 12 | `any` is assignable to and from everything (`relater.go:208,261`); design non-goal: soundness. | `any` is not a type in sound-mode source. `unknown` is the top type everywhere `any` appeared implicitly. | `any` is simultaneously top and bottom; no consistent type system has that (study 02 §4.1). | High: 29.7 `any`/1000 lines across bundled libs; 9.2 in real library code, 2.1 in real app code (study 02 §2.1-2.3). | Codemod `any` → `unknown`; the checker then lists every use needing narrowing. |
| 13 | Every `.d.ts` is trusted at face value; `declare` makes an unverified claim (F74, F75). | Every `.d.ts` is a listed, hashed trust boundary, reported on every build; may be `trusted` or `wrapped` behind an adapter. | Recovers blame (Wadler & Findler): a runtime failure names the boundary that could have caused it, without claiming to verify the untyped JS (study 02 §4.5). | High: essentially all of `@types/*`; `lib.dom.d.ts` alone is 932 `declare` (study 02 §2.1). | Per-library adapter module; community or generated over time. |
| 14 | Narrowing is invalidated only by a syntactically visible write to the same reference in the same function; a call that receives the narrowed object and mutates it is invisible to the flow graph. | Narrowing on a property is invalidated by any call that can reach it (§D rule 2 gives the exact reachability rule). | A call that receives a live reference to the narrowed object can write through it exactly like a direct assignment; the flow graph must treat both the same way (study 04 §2.2). | Medium; the reachability check is proportional to a call's own argument list, not the whole program (study 04 cost table). | None generic; rewrite to re-check after the call, or restructure to avoid the call in between. |
| 15 | `throws` clause and typed `catch` declined twice: #13219 (279 comments, "Declined," citing Hejlsberg's 2003 critique of Java) and #23060 (duplicate). | `throws T` clause, inferred by default (Zig-style), with throws-polymorphism on generics (Swift SE-0413-style) so higher-order functions do not need Java's per-lambda annotation burden. | Java's failure was mandatory, hand-maintained, non-polymorphic clauses; an inferred, polymorphic, optional clause avoids all three (study 05 §2.1, §4). | High to author `lib.d.ts` (~4,262 signatures with ~10 real `@throws` comments today); low to adopt, since inference is the default (study 05 §5). | None for existing code (additive); an eslint-style nudge for exported APIs. |
| 16 | `Promise`'s rejection channel is `reason: any` in both `.then`/`.catch` and the executor (`lib.es5.d.ts`). | `Promise<T, E = unknown>`, a second, defaulted type parameter; `await` inside a `try` contributes `E` to the block's throws type. | `any` on the one channel every async function uses is the single largest unstated risk in the language (study 05 §1.3). | High: touches the most-used generic type; interacts with declaration merging (study 05 OQ10). | Defaulted parameter keeps existing `Promise<T>` code compiling unchanged. |
| 17 | `Object.keys`/`Object.entries` widen to `string[]`/`[string, any][]`, correct given width subtyping, except the `any` in `entries`' value. | Keep `string[]` (width subtyping stays, study 03 rule 7 option A); fix `entries`'s value type to `unknown`. | Precise `(keyof T)[]` is unsound while width subtyping lets a wider object satisfy a narrower type (study 03 §3.5). Widening `any` to `unknown` costs nothing it was providing soundly. | Low (study 03 cost table, <5/1000 files). | Narrow with a runtime check where precision is needed. |
| 18 | `exactOptionalPropertyTypes` and `noUncheckedIndexedAccess` are off by default. | Both mandatory, no off switch. | `a?: T` must mean "present as `T`, or absent," not "present as `T \| undefined`" (F84); an index read must be `T \| undefined`, matching what the runtime returns (F26, F59). | High if made mandatory: nearly all indexing code, and code passing explicit `undefined` for an optional field (study 03 cost table: 20-50/1000 files for the first; ~high for the second). | Quick fix `{a: undefined}` → `{}`; widen to `T \| undefined` where genuinely intended. |
| 19 | **Corrected premise** (council2-impl SHOULD-FIX 6: `enum E{A,B}; const e: E = 5` already errors, `TS2322`, today). The real holes are narrower: (a) `describe(99 as Status)` compiles clean, an assertion-rule bypass; (b) an enum with any computed member (`enum Computed{A=f(),B=2}`) accepts any `number`, `const c1: Computed = 99` compiles clean. | (a) closed by row 4's `as`-rule (B4), no separate rule needed. (b) every sound-mode enum member's initializer must be a compile-time literal constant; a computed initializer is rejected outright. **Bitflag carve-out:** a `flags enum` (new form) whose members are declared as disjoint powers of two, or as a `\|`-combination of other members, accepts any value provably built from `\|` of its own members, following Rust's `bitflags!`/C#'s `[Flags]` precedent (soundness review F5). | A `switch` believed exhaustive is not, if any `number` can enter the type (`ts-features-soundness.md` §2.3); a computed-member enum is exactly as open as `number`, measured directly. | Low for (a) (folded into B4). Low for (b) (computed enum members are rare). The bitflag carve-out is necessary, not optional: this codebase's own `TypeFlags`/`ModifierFlags`/`NodeFlags` are exactly this idiom (soundness review F5) — without the carve-out, Phase 2 would fail on the compiler's own source. | (a) none beyond B4. (b) rewrite the computed member as a literal, or mark the enum `flags`. |
| 20 | Declaration merging lets an open interface or enum gain members from anywhere in the program (F12, F54); a `class`/`interface` pair of the same name merges even when nothing connects them at the value level. | Merging restricted to trusted ambient/`.d.ts` declarations; rejected across two sound-mode source declarations. | An open, patchable type is not closed, and a nominal identity is not exactly one shape if any file can add to it (`research-hm-sound.md`, declaration-merging example). | Medium: Express `Request` augmentation and similar idioms rely on merging (`ts-features-soundness.md` F12, F76). | Explicit extension point (a declared, closed intersection type) instead of ambient augmentation. |

### B-examples. Rows 1-2, resolved: which rule applies to which member kind

**Only method-syntax members** (`f(x: T): void`, written directly in an
interface/class/type-literal body) are governed by row 1: they are
non-writable under sound, so ordinary contravariant/covariant function
subtyping is sufficient and correct for them. **Every other member,
including a function-typed property** (`f: (x: T) => void`, written with
`:`), is a writable data member and is governed by row 2 — invariant when
mutable, covariant only when `readonly`. This is not two competing rules
on the same member: a member is either non-writable-and-callable (row 1)
or writable data whose type happens to be a function (row 2), never both,
so B1 and B2 do not contradict on a real program (council v2, resolving
council2-impl BLOCKER 3; corrected again below after an initial drafting
error applied row 1 to function-typed properties too).

**Accept (row 1, method syntax, closes the bivariance hole):**
```ts
interface ShelterMethod { adopt(a: {name: string}): void }
class Dog { name = "rex"; bark() {} }
const s: ShelterMethod = { adopt(d: Dog) { d.bark(); } };
// ERROR under sound: Dog's adopt is not assignable to ShelterMethod's — d
// lacks bark() from ShelterMethod's point of view once s.adopt(new Cat())
// is possible. Today: compiles clean, runtime TypeError.
```
**Accept (row 1 also closes the identical hole through `class ... implements`,**
**no separate fix needed — council2-soundness F7):**
```ts
class Shelter implements ShelterMethod { adopt(d: Dog) { d.bark(); } }
// ERROR under sound, same mechanism: class-implements is checked through
// the same signature-compatibility path relater.go:1532 gates.
```

**Reject (row 2, a mutable function-typed property — writable, so**
**invariant, not merely function-subtyped; closes a write-through-an-alias**
**hole the drafting error above would have left open):**
```ts
type General = { cb: (a: Animal) => void };
type Specific = { cb: (a: Dog) => void };
const g: General = { cb: (a) => console.log(a.name) };
const s: Specific = g;            // today: accepted, (a:Animal)=>void <: (a:Dog)=>void
s.cb = (d: Dog) => d.bark();      // write through the alias s
g.cb(new Cat());                  // TypeError: bark is not a function
// ERROR under sound at `const s: Specific = g`: cb is mutable, so General
// and Specific must relate invariantly on cb, not covariantly — General's
// cb is not a subtype of Specific's cb in the direction invariance needs.
```
**Accept (the same field declared `readonly` — no write is possible, so**
**covariant assignment is safe, exactly like row 2's array/object case):**
```ts
type GeneralRO = { readonly cb: (a: Animal) => void };
type SpecificRO = { readonly cb: (a: Dog) => void };
const g2: GeneralRO = { cb: (a) => console.log(a.name) };
const s2: SpecificRO = g2;   // OK: readonly, no alias can write through cb
```
**Mitigation:** declare a callback field `readonly` wherever it is never
reassigned — the React props convention already does this for `onClick`-
shaped members (study 01 §5, "React" row), so most real component-prop
interfaces need no change. A `.d.ts`-declared callback property (DOM
`onclick`, a library's event-handler field) is exempt regardless, by the
§A trust-boundary rule: the rule applies only to a mutable property
*declared in sound-mode source*, not to one declared in a trusted or
wrapped `.d.ts`.

**The seven idioms** (council2-impl BLOCKER 2, re-measured against row 2's
final rule with both exemptions applied):

| # | Program | Naive invariance (no exemptions) | Final rule (fresh-literal + declaration-conformance exempt) |
|---|---|---|---|
| 1 | `const a: {v: string\|number} = { v: "hello" }` | `TS2322` | **Accept** — fresh literal |
| 2 | `const b: {xs: (string\|number)[]} = { xs: [] }` | `TS2322` | **Accept** — fresh literal |
| 3 | `interface D extends Base` narrowing a mutable property | `TS2430` | **Accept** — declaration conformance exempt |
| 4 | `f<T extends Opts>({mode: "x"})` | `TS2345` | **Accept** — fresh literal argument |
| 5 | `const e: P = { q: 1 }` with `q?: string\|number` | `TS2322` | **Accept** — fresh literal |
| 6 | `class Sq implements Shape` narrowing a mutable field | `TS2420` | **Accept** — declaration conformance exempt |
| 7 | `const g: {v: string\|number} = w` where `w = {v:"hello"}` was bound earlier | `TS2322` | **Reject** — `w` is not fresh; this is the actual headline hole (§K program 1) |

Only idiom 7 is unsound; the other six are ordinary TypeScript. The final
rule rejects exactly the one that matters.

**Reject (the generic-receiver bypass, council2-soundness F1 — the plan's**
**own headline hole reopened through a type parameter, closed by the T[K] rule):**
```ts
interface Box { value: string | number }
function corrupt<T extends Box>(b: T) { b.value = 42; }
const strBox: { value: string } = { value: "hello" };
corrupt(strBox);
strBox.value.toUpperCase();
// ERROR under sound: 42 is not assignable to T["value"] (an unresolved
// indexed-access type) — writing a value not already of type T["value"]
// through a type-parameter-typed receiver is rejected, regardless of what
// Box's own declared property type would separately allow.
```
**Accept (writing back a value already of the receiver's own indexed type):**
```ts
function swap<T extends Box>(a: T, b: T) {
  const tmp = a.value; a.value = b.value; b.value = tmp;   // OK: T["value"] both sides
}
```
The same rule closes the mapped-type variant with no extra machinery,
since `Identity<T> = {[K in keyof T]: T[K]}` resolves through the same
per-key indexed-access type:
```ts
type Identity<T> = { [K in keyof T]: T[K] };
function corruptViaMapped<T extends Box>(b: Identity<T>) { b.value = 42; }
// ERROR under sound, same T["value"] check.
```

---

## C. Nominal records: decide

**The user's original idea:** make interfaces, records, and enums nominal by
default, so two independently-declared, identically-shaped interfaces are
never interchangeable by accident.

**What the studies show nominality does and does not fix.**

Study 01 tested the user's own suspicion directly: it re-ran the headline
covariant-mutable-property example and the #33911 union-write example with
`Cat`/`Dog` as classes carrying real `#private` brands (a genuine, verified
nominal type today). Both holes reproduced identically, exit 0, runtime
crash unchanged (study 01 §6, "Nominality is not central to either hole in
this document"). **Neither hole is a structural-typing problem.** Both come
from comparing one property's type covariantly when it is written to. This
is the single most important finding for this section: it means sound mode
does not have to choose nominality to be sound.

**What nominality still buys**, from the studies and the catalog:

- **Excess-property soundness at every site** (F10). Already achievable
  structurally (§F rule 5); nominality is not required for it.
- **No accidental structural matches between unrelated interfaces** (F11):
  `interface A{x:number}` and `interface B{x:number}` are freely
  interchangeable today (verified, probe `29-nominal-interchange.ts` in
  this session, exit 0). This is a real, separate gap nominality closes
  that invariance does not touch.
- **Intent at a construction site.** A value built as a `Config` should be
  a `Config`, not "anything with these fields," when the author means to
  say so.
- **Brand-free identity for interfaces and type aliases.** Classes already
  have this, for free, via `#private` (F15); interfaces and `type` aliases
  do not.

**What nominality costs**, measured by the architecture report against the
prior (rejected) all-nominal design:

- 1,757 of 2,708 interface declarations across `lib.es5.d.ts` and
  `lib.dom.d.ts` have no `extends` clause and relate only by shape
  (council-architecture.md §3, ALT-1). `Promise<T>` does not extend
  `PromiseLike<T>`; `Array<T>` does not extend `Iterable<T>`; `Map`, `Set`,
  `NodeList` extend nothing. Making these nominal by default breaks
  `Promise.all`, `for...of` over a `Set`, and every `ArrayLike`/`Iterable`
  parameter, with no small fix (verified: a program using exactly these
  passes clean under `--strict --lib es2022`, and fails entirely under a
  nominal relation).
- Object literals are the dominant TypeScript idiom (options bags, JSON
  configs, JSX props). Nominal-by-default forces every one of them through
  an inference-or-annotate step (study `research-hm-sound.md` §3).

**Recommendation: keep structural typing as the default relation. Ship an
opt-in nominal declaration form, not nominal by default.**

The evidence gives one answer cleanly: the holes the user cared about most
(mutable covariance, union writes) are closed by invariance, which works
identically whether the record is structural or nominal. Nominal-by-default
buys only the narrower F11 gap, at the cost of breaking the entire
structural surface of `lib.d.ts` that the ecosystem depends on. That trade
is not close.

**The opt-in mechanism, and why it is nearly free.** The checker already
has a real, working nominal-identity rule: two types with separate
declarations of a same-named `private` property are unrelated
(`relater.go:4302-4312`, `propertyRelatedTo`, case
`sourcePropFlags&ast.ModifierFlagsPrivate != 0`; `ValueDeclaration !=` check
at line 4308 fails the relation). This is exactly the brand mechanism F15
already gives classes. Sound mode generalizes it: a declaration written
`nominal interface X { ... }` (or `nominal type X = { ... }`) gets a
synthetic, uniquely-named private member injected **at checker time**, not
bind time — the same brand a `#private` class field gets, built the first
time the checker computes the declaration's type, not by the author. This
must be checker-side, not binder-side: `binder.BindSourceFile` takes no
options and its result is cached on the source file, shared across any
program that reuses it (council v2, council2-impl SHOULD-FIX 10), so no
bind-time behavior may depend on `c.sound`. No new relation code is
needed: the existing private-property mismatch rule at `relater.go:4306`
already makes two such types unrelated, since their synthetic brands have
different `ValueDeclaration`s. This sidesteps the entire "thread nominal
identity through 199 call sites" problem the architecture report raised
against a default-nominal design (§H) — there is no new case in
`structuredTypeRelatedToWorker`, because the case already exists and
already fires correctly once the brand is present.

**Accept:**
```ts
nominal interface Meters { value: number }
nominal interface Feet { value: number }
const m: Meters = { value: 5 } as Meters;   // constructor-style: brand attached explicitly
function distance(m: Meters): number { return m.value; }
```
**Reject:**
```ts
const f: Feet = m;   // ERROR: Meters and Feet have distinct synthetic brands, unrelated
```
**Unaffected (ordinary structural interfaces, unchanged):**
```ts
interface A { x: number }
interface B { x: number }
let a: A = { x: 1 };
let b: B = a;   // still legal; A and B are not declared nominal
```

Classes keep their existing idiom (`#private` for a real brand). `nominal`
is new syntax for `interface` and `type` alias declarations specifically,
since those have no nominal form today. `lib.d.ts` stays entirely
structural; nothing there is retrofitted.

---

## D. Inference

Adopt study 04's option C: **keep local bidirectional inference. Do not add
HM-style generalization.** This is the second load-bearing simplification
in this plan: v1 needed HM because the user's original ask was an HM
algorithm; the studies show the actual unsoundness is not an inference
weakness at all (return types are already exact, `checker.go:20513`), it is
two narrow, fixable holes. Adding HM here would mean building a second
inference engine next to the one TypeScript already has (study 04 §4,
option A verdict), for no soundness gain.

### D1. Loud failure on generic candidate conflicts

`getSingleCommonSupertype` (`inference.go:1558`) picks the leftmost
candidate with no supertype to its right (`findLeftmostType`,
`inference.go:1569`) and never fails, even when no candidate is a
supertype of the others. Sound mode requires a true common supertype or an
explicit diagnostic — never a silent, order-dependent pick.

**Accept (today, unchanged):**
```ts
function pick<T>(a: T, b: T): T { return a; }
pick(new Dog(), new Cat());   // ERROR (already TS2741-shaped): Cat is missing bark()
```
**Reject (new):**
```ts
class Dog { walk() { return "walk"; } }
class Cat { walk() { return "walk"; } }
function pick<T>(a: T, b: T): T { return Math.random() < 2 ? b : a; }
const x = pick(new Dog(), new Cat());
// ERROR (new, diagnostic 100083): "cannot infer a principal type for T;
// add an explicit type argument" — today this silently picks Dog (the
// leftmost argument), though pick() always returns b (a Cat) at runtime.
```

### D2. Narrowing invalidation on calls that can reach the narrowed object

Today, narrowing on a property survives any call, because invalidation
looks only for a syntactically visible write in the same function
(study 04 §2.2, reproduced with a runtime crash for both a free function
and a same-object method call).

**Rule, "can reach" defined exactly:** a call invalidates narrowing on a
property `o.x` of a non-`const`-local object `o` if the call happens while
that narrowing is in scope, **unless** `o` is a local whose only reference
anywhere in the program is this scope (so no other code, including the
callee, can have received a copy of it). This resolves study 04's open
question 1 (whether passing the container or only the exact narrowed
expression should invalidate): the container is enough, because any
in-scope call can write through it.

**Accept (today, unchanged — narrowing survives, because `mutate` provably
cannot reach `o`):**
```ts
function unrelated(): void {}
function f(o: { x: string | undefined }) {
  if (o.x !== undefined) { unrelated(); o.x.toUpperCase(); }   // OK
}
```
**Reject (new, diagnostic 100082 — closes the confirmed runtime crash):**
```ts
interface O { x: string | undefined }
function mutate(o: O): void { o.x = undefined; }
function f(o: O) {
  if (o.x !== undefined) {
    mutate(o);                 // o is reachable: passed as an argument
    o.x.toUpperCase();         // ERROR: narrowing of 'o.x' does not survive this call
  }
}
```
A `readonly` property is exempt: no call can invalidate a narrowing on a
field that cannot be written through any reference (study 04 OQ2,
resolved: yes, exempt).

**"Call" includes an accessor read and any property access that might be a
Proxy trap** (council v2 decision 7, soundness review's own flagged follow-
up). A getter can run arbitrary code, including a write to the narrowed
object, on every read; a `Proxy`'s trap can do the same, and no static type
distinguishes a Proxy-wrapped object from a plain one. So the reachability
rule above treats **any property access** on the narrowed object (not only
a function/method call) as invalidating, unless the accessed property is
provably a plain data property (no accessor declared anywhere in the
object's declared type) on a value the checker can prove is not
Proxy-wrapped (in practice: never provable, so a Proxy is always
conservatively assumed possible for a non-`const`-local object of a
structural or nominal record type — only a fresh, unaliased literal is
exempt, matching row 2's fresh-literal exemption in §B).

### D3. Spread-literal excess checks

An object literal built with a spread must be checked against its expected
or constrained type exactly like an ordinary literal, closing #50559 (study
04 §2.1; mechanism shared with §F rule 1/5).

**Reject (new, closes #50559):**
```ts
function modify<T extends { value: number }>(a: T): T {
  return { ...a, value: "abc" };   // ERROR: excess/override check on the spread result
}
```

### D4. Evolving arrays confined to straight-line scope

`let x = []` tracked through pushes (`flow.go:1509-1573`) is already sound
when read after every push in the same scope (study 04 §1d, §2.5). Sound
mode adds one restriction: the array may not be handed to a closure or
callback before every push that reaches it has been type-checked in the
same straight-line scope.

**Accept (unchanged):** `let x = []; x.push(1); x.push("a"); return x;` →
`(string | number)[]`.
**Reject (new):** an evolving array captured by a callback before its final
shape is known — "not supported: array literal is not generalized; annotate
its type."

### D5. What "better inference" means for parameters

**Contextual typing stays exactly as it is.** It is not weakened or
extended; every callback-parameter case in the studies' sampled real code
(Redux, Vue, array methods) already relies on it and needs no change
(study 04 §5).

The cheapest possible improvement — usage-based parameter inference for
**non-exported, local functions only** (never crossing a module boundary,
so it cannot create Java-style versioning risk) — is evaluated and **not
recommended for this plan**. Study 04 found the current combination of
contextual typing plus `noImplicitAny` already sound and already good at
error locality (§4, §5: local/bidirectional inference keeps single-site
error messages, which a whole-program or even whole-function usage pass
would give up). The safest default is **none**: leave parameter inference
exactly as today. If a future version wants this, scope it to a single,
non-exported function body, with no whole-module analysis, and treat it as
a strictly separate, optional pass — not a precondition for soundness.

**Accept (unchanged):** `const handlers = { onClick: (e: number) => {} }`
— `e: number` from context, no annotation. **Reject (unchanged):**
`function noContext(x) { return x + 1; }` — `TS7006`, same as today.

---

## E. Escape hatches

Adopt study 02's rules 1-10, with the two adjustments the parent brief asks
for.

### E1. `any` → `unknown`

`any` is rejected as a type annotation in sound-mode source. Every place
the checker produces an implicit `any` (an unannotated `JSON.parse`, a
`catch (e: any)`, `Function`, an index signature with no value type)
produces `unknown` instead. No per-use provenance tracking is needed (a
simplification over the abandoned v1 `Any{provenance}` marker type,
`research-hm-sound.md` "Recommended algorithm"): sound mode does not try to
audit every `c.anyType` read; it simply removes the annotation and repoints
the handful of `lib.d.ts` signatures that produced `any` today (§E, lib
list below).

**Accept:** `let x: unknown = load(); if (typeof x === "string") x.length;`
**Reject:** `let x: any = load();`

### E2. `as T`: source assignable to target only

`isTypeAssignableTo(source, target)`. No base-widening of literal types
(drop `getBaseTypeOfLiteralType`, `checker.go:12503`), no reverse
direction — both changed **at the assertion site itself**,
`checkAssertionDeferred` (`checker.go:12501-12515`), not at
`relater.go:180`'s general comparable-relation fast path, which is shared
by every other caller of `isTypeRelatedTo` and must stay untouched
(council v2, council2-impl SHOULD-FIX 9).

**Accept:** `dog as Animal`, `nums as readonly number[]`, `a as unknown`,
`{port: 8080} as const`.
**Reject:** `anim as Dog` (downcast — use `instanceof`), `raw as Method`
(untyped boundary — use a decoder), `{x: 1} as Point` (missing field),
`num as 42`, `num as never`, `x as unknown as T`.

### E3. `unsafeCast<T>(x, reason)` and the `@sound-unsafe` pragma

```ts
declare function unsafeCast<T>(x: unknown, reason: string): T;
```
One name, greppable, `unsafe` in the name; the `reason` argument documents
every use. Allowed only in a file whose first line is `// @sound-unsafe`.
No compiler type-system change is needed to support this beyond
recognizing the identifier: implementation is a plain library declaration,
plus a build-time scan that counts calls to it per file for the report
below. This is deliberately not a new type-system feature — it is the one
place sound mode is honest that it is not sound.

**Accept:** `const cfg = unsafeCast<Config>(raw, "validated by CI");` in a
file marked `// @sound-unsafe`.
**Reject:** the same call in a file without the pragma; `raw as unknown as
Config` anywhere (rule E2 already rejects the double cast).

### E4. `.d.ts` trust list and build summary

Every `.d.ts` import is a listed, hashed trust boundary. A build reports
the count and the list: "N declaration files trusted, M wrapped, K unsafe
casts in J files." A file may be marked `trusted` (accept as written) or
`wrapped` (only a project-owned adapter module may import the raw
declarations; every other import goes through the adapter). `declare
global` and augmentation of a sound-mode module's own declarations are
rejected; augmentation of a trusted ambient module stays legal.

### E5. Type-guard body verification (v1 scope)

A `x is T` guard is accepted without the `unsafe` marker only when its body
is a conjunction the checker can verify: `typeof`, `instanceof`, `in`
(presence, not type — this resolves study 02's open question 4: yes, `in`
is verifiable in v1, for field presence only), discriminant-literal
equality, `Array.isArray`, and calls to other already-verified guards,
nested to any depth. Everything else needs `unsafe x is T`. `asserts x is T`
is accepted only when the body provably throws on the complement.

**Accept:**
```ts
function isDog(a: unknown): a is Dog {
  return typeof a === "object" && a !== null && "bark" in a;
}
```
**Reject (unless marked `unsafe`):**
```ts
function isDog(a: unknown): a is Dog {
  return true;   // body is not a verifiable conjunction
}
```

### E6. `lib.d.ts` changes (Phase 2 overlay, §I)

| Signature | Today | Sound mode |
|---|---|---|
| `JSON.parse` | returns `any` | returns `unknown` |
| `Body.json` (`fetch`) | `Promise<any>` | `Promise<unknown>` |
| `Object.keys` | `string[]` | unchanged, `string[]` (study 03 rule 7, option A) |
| `Object.entries` | `[string, any][]` | `[string, unknown][]` |
| `Array.isArray` | does not narrow `readonly T[]` (#17002) | `arg is readonly unknown[]`, narrows both forms |
| `Function`, `Object` | present, near-`any` | removed from the sound lib surface |
| `Object.assign` | `T & U`, plus an `any` overload | `Spread<T,U>` (§F); `any` overload removed |
| `getElementById`-shaped generics | lie via an inferred `T` | replaced by a checked `queryAs<T>(root, selector, ctor)` helper that runs `instanceof` |

---

## F. Spread and object model

Adopt study 03's rules. Keep the concrete spread algorithm — it is already
sound (`checker.go:13640-13694`) — and make the generic case agree with it,
rather than inventing new object-model theory.

### F1. One spread algorithm, `Spread<L,R>`

Delete the generic branch that returns an intersection
(`checker.go:13622-13639`). For a generic operand, compute the same
property-by-property table the concrete path already uses, lazily, the way
`getRestType` already computes `Omit` for its generic case
(`checker.go:18131`):

| `k` in `L` | `k` in `R` | Result type | Modifier |
|---|---|---|---|
| required | required | `R[k]` | required |
| required | optional | `L[k] \| NonUndefined<R[k]>` | required |
| required | absent | `L[k]` | required |
| optional | optional | `NonUndefined<L[k]> \| NonUndefined<R[k]>` | optional |
| absent | required/optional | `R[k]` | required/optional |

Class methods, accessors, private/protected members, and call/construct
signatures are dropped from both sides, exactly as the concrete path does
today. `readonly` is stripped unless the spread is in a `const` context.

**Accept:** `const c = {...{x:1,y:"s"}, ...{x:true}}; const ok: boolean =
c.x;` **Reject:** `const bad: number = c.x;` — `boolean` is not assignable
to `number`.

### F2. Generic spread needs a known key set, or `Spread<L,R>`

**Accept (no conflict is possible):**
```ts
function tag<T extends object>(obj: T) { return { ...obj, tag: "t" }; }
```
**Reject (closes #28234/#50559, diagnostic 100081):**
```ts
function merge<A extends object, B extends object>(a: A, b: B): A & B {
  return { ...a, ...b };   // ERROR: result is Spread<A,B>, not assignable to A & B
}
function modify<T extends {value:number}>(a: T): T {
  return { ...a, value: "abc" };   // ERROR: same rule, shared with §D3
}
```

### F3. Object.assign uses `Spread`; the mutating form is banned

```ts
assign<T extends {}, U>(target: T, source: U): Spread<T, U>;
```
The variadic `any` overload is removed. A call whose first argument is not
a fresh literal is rejected (it silently invalidates the declared type of
whatever variable `target` was).

**Accept:** `const merged = Object.assign({}, a, b);`
**Reject:** `const t = {x:1}; Object.assign(t, {x:"s"});` — use
`{...t, x:"s"}` instead.

### F4. Excess-property checks at every construction site

Applies wherever an object value is built against an expected type:
initializer, argument, array element, return, class field, mapped value,
JSX attributes, and every spread operand whose key set is known.

**Accept:** `const p: {x:number} = {...{x:1}};`
**Reject:** `const p: {x:number} = {...{x:1,y:2}};` — `y` does not exist in
type `{x:number}` (today this compiles clean, study 03 §3.1).

### F5. `exactOptionalPropertyTypes` mandatory

`a?: T` means "present as `T`, or absent." It never means `T | undefined`.

**Accept:** `const o: {a?: number} = {};`
**Reject:** `const o: {a?: number} = {a: undefined};` — use `{}`.

### F6. Report the conflict; never let it collapse to `never`

Extend `TS2783` (`checker.go:13402`, `checkSpreadPropOverrides`) to
spread-to-spread key overlap where the two property types are not related
by assignability. No property of a constructed value may ever have type
`never`.

**Accept:** `{...{x:1}, ...{x:2}}` — number over number.
**Reject:** `{...{x:1}, ...{x:"s"}}` — `x` overwritten with an unrelated
type (today: silently `never`, study 03 §2.1).

### F7. What stays structural

Width subtyping stays (study 03 rule 7, option A): a wider object can still
satisfy a narrower declared type. `Object.keys` stays `string[]`, never
`(keyof T)[]` — making it precise would require closing the width-subtyping
hole, at a cost the studies judge not worth it (§B row 17). A fresh object
literal no longer gains an implicit index signature by spreading into it
(closes study 03 §3.3's laundering case).

### F8. Deep `readonly` by viewpoint adaptation

Study 01 rule 7 ("`readonly`/`Readonly<T>`/`as const` become deep by
default") is specified here as **viewpoint adaptation**, not a syntactic
nesting rule (council v2 decision 7, soundness review F3): reading a
property through a `readonly`-typed reference yields a `readonly` view of
whatever that property's own type is, recursively, for as long as the
access chain stays behind the original `readonly` link — the same
discipline Rust's `&T` and Pony's `box` use. This is stronger than, and
different from, "only a literal type annotation written directly under
`Readonly<T>` gets marked" (today's actual, narrower behavior, per study
01 §4(f)).

**Mechanism:** a property access `a.b.c` computes its type normally; once
any link in the chain is typed `readonly`/`Readonly<T>`, every later link
in that same access is typed as its `readonly` view (record types: every
property becomes `readonly`, recursively; arrays: `readonly T[]`) for the
duration of that read. Writing through the chain is rejected at the first
`readonly` link and at every link after it — closing study 01 §1 items 4,
6, and 9 together, not one at a time.

**Accept:**
```ts
interface Config { server: { port: number } }
const c: Readonly<Config> = { server: { port: 80 } };
c.server.port;              // OK: recursive readonly view
```
**Reject (today: compiles clean):**
```ts
c.server.port = 443;        // ERROR: c.server is itself a readonly view
```

**Cost:** viewpoint adaptation touches property-access type computation
generally, not one call site — a parameter threaded through
`getTypeOfPropertyOfType`-shaped functions recording "reached through a
readonly link," plus a check at every write site consuming it. This is why
§H gives it its own line item (~150-250 lines) rather than folding it into
the array/property invariance gates, and why it is scheduled in Phase 2,
not Phase 1.

---

## G. Typed exceptions

Adopt study 05's design. This is **Phase 3** (§I), not Phase 1: it is new
machinery, not a gate (an inference pass with no prior art in this
checker), and its lib-authoring cost (~4,262 candidate signatures against
~10 existing, uninformative `@throws` comments, study 05 §5) is large
enough to budget as its own effort, independent of the mechanical rules in
§B-§F. Nothing in §B-§F depends on it landing.

### G1. Syntax and typed `catch`

A function type may carry `throws T`. `catch (e: T)` is legal (reversing
today's `TS1196`, confirmed at `checker.go:4277-4278`) exactly when the `try`
block's throws type is assignable to `T`.

**Accept:**
```ts
function parseAge(s: string): number throws RangeError {
  const n = Number(s);
  if (n < 0) throw new RangeError("negative");
  return n;
}
try { parseAge("x"); } catch (e: RangeError) { console.log(e.message); }
```
**Reject:** the same `try` with `catch (e: TypeError)` — `parseAge`'s
throws type (`RangeError`) is not assignable to `TypeError`.

### G2. Inference is the default

A function with no `throws` clause gets one inferred: the union of every
`throw`n type in its body plus the throws type of every function it calls,
transitively, over the non-recursive call graph. **A recursive cycle
demands an explicit `throws` clause instead of being solved** — the same
fallback return-type inference already uses for a recursive function with
no return annotation (`TS7023`, verified this checkout: "TypeScript does
not attempt a fixed-point solve here; it demands an annotation," study 04
§1a). No fixed-point solver exists in this checker to reuse for throws
either (council v2 decision 6, correcting this section's earlier claim).

**Accept:** `function f(n: number): number { if (n<=1) return n; return
f(n-1)+f(n-2); }` — return type still needs its own annotation, unrelated
to throws.
**Reject (new):** a recursive function that also throws, with no `throws`
clause — "recursive function must declare its own `throws` clause;
inference cannot solve a throws type that depends on itself."

### G3. Throws-polymorphism on higher-order functions

Without this, every callback-taking API in `lib.d.ts` (`map`, `filter`,
`sort`, `addEventListener`) reproduces the exact "checked exceptions plus
lambdas" complaint that got Java's design rejected (study 05 §3, §5).

```ts
map<U, E>(fn: (v: T, i: number, arr: T[]) => U /* throws E */): U[] /* throws E */
```
**Accept:** `arr.map(x => { if (x < 0) throw new RangeError("neg"); return
x*2; })` — the expression's inferred throws type is `RangeError`, with no
annotation at the call site.

### G4. Untyped-boundary default and `Promise<T, E>`

Any call the checker cannot see into (`any`, a call through an unwrapped
`.d.ts` signature) has throws type `unknown`, never `never`. `unknown` is
absorbing — one such call taints the whole enclosing function's inferred
throws type until the author re-annotates by hand. `Promise<T, E =
unknown>` is a second, defaulted type parameter so existing code keeps
compiling; `await`ing one inside a `try` contributes `E` exactly like a
direct `throw`.

### G5. Exhaustiveness is advisory

A `try` whose inferred throws type is a closed, concrete union may warn —
lint level, not a type error — if the `catch` body's `instanceof` chain
does not cover every member. Mandatory exhaustiveness is Java's mistake
(study 05 §2.1); rule 8 (untyped default is `unknown`) already means most
real throws types are not closed, so this is the rare case, not the
default one.

### G6. `lib.d.ts` annotation scope for v1

`DOMException` (already `extends Error`, `lib.dom.d.ts:11315`),
`JSON.parse`/`stringify` (`SyntaxError`/`TypeError`),
`decodeURIComponent`/`encodeURIComponent`/`decodeURI` (`URIError`),
`BigInt(string)` (`SyntaxError`), `new URL(string)` (`TypeError`), and DOM
methods whose MDN entry documents a specific `DOMException` name. This is a
first slice, not the full 4,262-signature surface; the rest defaults to
`unknown` (still sound, per G4) until annotated.

---

## H. Architecture decision

Compared: (1) gates inside the existing checker (`relater.go`,
`checker.go`, `flow.go`, `inference.go`) behind `options.Sound`; (2) a
separate package; (3) hybrid.

**The v1 architecture report rejected option 1 for v1's goal** (an HM
algorithm), on three grounds: nominal identity would have to thread through
199 internal relation call sites; 1,757 of 2,708 lib interfaces relate only
by shape and break under nominal-by-default; and a second inference engine
(HM generalization) would have to live beside the existing bidirectional
one. **All three objections dissolve under v2's goal**, because v2 does not
adopt nominal-by-default (§C) and does not adopt HM generalization (§D):

1. **Nominality is opt-in and reuses an existing rule.** §C's brand
   injection needs no new case in `structuredTypeRelatedToWorker`
   (`relater.go:3293`) — the private-property mismatch rule at
   `relater.go:4302-4312` already produces the right answer once a
   synthetic brand is present. No mode flag needs to thread through the
   199 call sites (`c.isTypeAssignableTo`) or the five relation caches
   (`checker.go:824-828`), because the relation itself does not change;
   only which declarations carry a brand changes, at bind time.
2. **`lib.d.ts` is unaffected.** It stays fully structural. The 1,757-
   interface wall was specific to nominal-by-default; v2 never proposes
   that.
3. **No second inference engine.** §D keeps local bidirectional inference
   exactly as it is. The `id = (x) => x` flagship failure the architecture
   report raised against ALT-1 was a v1 problem (HM's `noImplicitAny`
   conflict): v2 does not try to accept that program under sound mode; it
   still errors, exactly as `strict` does today.

**What remains is almost entirely gates, corrected against a built
implementation.** The v1 estimates below were desk estimates; council v2's
implementation review built the option plumbing and four of these gates
for real in a scratch copy of this checkout and measured actual diffs and
actual lib-error counts. Three items turned out cheaper than estimated,
one turned out to be real machinery rather than a gate, and two site
citations were wrong. The table is corrected accordingly (council v2,
`council2-impl.md`):

| Rule (§ ref) | Site(s), corrected | Estimated edit |
|---|---|---|
| No method bivariance (B1) | `relater.go:1532` (verified twice, built and measured) | 1 line when `c.sound`; **requires the §A trust-boundary rule to ship in the same change**, or an empty file reports 110 of 112 measured lib errors (council2-impl BLOCKER 1) |
| Invariant mutable arrays (B2) | `relater.go:1317-1322`, `checker.go:937` (`c.arrayVariances`) | a second, sound-mode variance table, readonly/readonly-tuple excluded; ~6 lines (built and measured) |
| Invariant mutable properties (B2) | new case in `propertyRelatedTo` (`relater.go:4302`) | **not a gate — machinery plus a written decision.** A naive invariant compare (~28 lines) rejects fresh literals and every `extends`/`implements` narrowing a mutable property (the seven idioms, §B-examples); a 3-line fresh-literal exemption fixes most of that, but scoping invariance to value-flow only (excluding declaration conformance) needs a **sixth `Relation`** with its own cache, because the checker's five caches are keyed by relation and type pair only and the `Relater` is pooled and reset per call (council2-impl BLOCKER 2). Plus the generic-receiver `T[K]` rule (§B-examples), unestimated, new code in `checkAssignmentOperator`'s left-type computation, not `propertyRelatedTo` at all (council2-soundness F1). Scoped as its own increment after Phase 1 (§I). |
| Union-write intersection (B3) | **not** `checkAssignmentOperator` — the real site is `createUnionOrIntersectionProperty` (`checker.go:21774`, `writeTypes`/`deferred.writeConstituents` at `21934-22000`) and `getWriteTypeOfSymbol`/`getWriteTypeOfSymbolWithDeferredType` (`checker.go:16716-16752`), reached from the write-only property-access path at `checker.go:11567-11568` | ~8 lines plus two one-word edits (built and measured): when `c.sound` and the parent is a union with `writeTypes` nil, set `writeTypes = propTypes` and intersect instead of union. Smaller than first estimated, and it already covers compound assignment and destructuring, not just simple `=` (council2-impl SHOULD-FIX 5). Needs its own diagnostic text — the raw result is a confusing "not assignable to `never`" message (§F6-style fix). |
| `as` rule, general (B4) | `checker.go:12501-12515` (`checkAssertionDeferred`) | ~10 lines; **not** `relater.go:180` — that line is the general comparable-relation fast path used everywhere (`isTypeRelatedTo`), and editing it changes comparability outside assertions too (council2-impl SHOULD-FIX 9) |
| `never` cast ban (B5) | Same site, `checker.go:12507`, a target-is-`never` check at the assertion; the underlying mechanism (`never` as a source relates to everything) is `relater.go:207`, read-only, not edited | ~3 lines |
| `catch (e: any)` ban (B7 half) | `checker.go:4277` (verified; the diagnostic call is at 4278) | 2 lines; note `--strict` already makes bare `catch (e)` `unknown` — only the explicit `: any` annotation needs a new gate |
| `!` ban (B7 half) | `checkNonNullAssertion` (`checker.go:10803`, 8 lines including an optional-chain branch, not 3) becomes an error when `c.sound`; add `assertDefined` to the sound base lib | ~5 lines + a lib declaration |
| Guard body verification (E5) | `checkTypePredicate` (`checker.go:3099-3142`); needs a new body-walker, not a one-line gate | ~80-150 lines (new, bounded: recognizes a fixed grammar of checks) |
| Excess properties everywhere (F4) | `relater.go:2700` (freshness gate — corrected from 2699) and `checker.go:28547` (function)/`28556` (freshness strip — corrected from 28548/28556) | ~10-20 lines: stop stripping freshness when `c.sound`, extend the check's call sites |
| Spread `Spread<L,R>` (F1-F2) | `checker.go:13588-13694` (`getSpreadType`), reusing the `Omit`-instantiation pattern already at `checker.go:18131` | ~60-100 lines: new lazy operator, modeled on existing `Omit`/mapped-type machinery. **Pulled into Phase 1** (§I): no lib.d.ts dependency, and it answers two of the user's own cited issue numbers directly. |
| Deep `readonly` (viewpoint adaptation) | No existing site; new parameter threaded through every property-access type computation, plus a check at each write site | ~150-250 lines (new machinery, not a gate — council v2 decision 7); Phase 2, its own line item, not folded into the array/property invariance gates above |
| Narrowing invalidation (D2) | `flow.go`, the `narrowType*` family (20+ functions from line 316) and `isPastLastAssignment` (`flow.go:2668`); extended to treat an accessor read or a possible Proxy access as a call (§D2) | ~40-60 lines |
| Non-principal generic pick (D1) | `inference.go:1558`/`1569` | **Cut from Phase 1, no witness found.** Council v2 tried five programs (`pick`, array/object candidates, callbacks, two more structurally-tied siblings) and could not construct one where the leftmost pick is both accepted and unsound: structurally-identical types behave identically at runtime for every operation their shared static type permits, so the "wrong" pick never actually misbehaves (council2-impl SHOULD-FIX 7, council2-soundness F8 confirms independently). Also, the cited site has no diagnostic-capable node; only `inferTypeArguments` (`checker.go:9569-9673`) does. Kept as a possible type-quality improvement, not a soundness requirement; revisit only with a real witness. |
| `exactOptionalPropertyTypes` mandatory | `checker.go:935`, the single assignment site (**1 line, not 12** — the 12 reads all consume this one cached field, council2-impl SHOULD-FIX 8) | 1 line: `\|\| c.sound` at the assignment |
| `noUncheckedIndexedAccess` mandatory | 7 reads (`checker.go`, `flow.go`), no cached field exists yet | ~8 edits: one new cached bool field plus the 7 reads |
| `satisfies`, strict overloads (B6, §B row cost table) | `checker.go:10925-10935` (`satisfies`, no change needed, automatic); `checker.go:3739-3749` (overload return strictness) | ~3 lines for overloads; **moved to Phase 2, no witness program confirmed yet** (council2-impl per-gate table #9), consistent with cutting non-principal pick for the same reason |
| `strictBindCallApply` | `checker.go:929` | **Not a separate gate.** Redundant once §A's "sound forces the whole strict family on" ships; folded into Phase 1 item 1 (plumbing). |
| Declaration merging restricted | No site in the checker yet; **must be checker-side, not bind-time**, since `binder.BindSourceFile` (`binder.go:95`) takes no options and its result is cached per file (council2-impl SHOULD-FIX 10) | ~40-80 lines, new message; Phase 2 |

That is roughly **20-25 confirmed-cheap gate sites**, one item reclassified
as machinery-plus-decision (mutable property invariance), one new
mechanism costed separately (deep readonly), plus two items that are
genuinely new machinery rather than a flip:

- **Throws-type inference (§G).** A new pass, shaped like return-type
  inference, living in new files inside `internal/checker` (not a separate
  top-level package — it needs the same `Type`/`Symbol` universe return-
  type inference already uses). Estimated 400-600 lines plus the lib
  annotation authoring effort (§G6).
- **Opt-in nominal brand injection (§C).** A checker-time step (not
  bind-time — §C) that adds a synthetic private symbol to a
  `nominal`-declared type's member list the first time its declared type
  is computed. Estimated 80-150 lines: parser support for the `nominal`
  modifier, plus the injection itself. No relation-code changes (§C).

**Recommendation: hybrid, weighted almost entirely toward gates.** No new
top-level package. `c.sound bool` on the `Checker`, read exactly like
`c.strictFunctionTypes` (`checker.go:928`, via `GetStrictOptionValue`-style
plumbing, though `sound` is its own independent flag, not a `strict`
sub-flag, per the integration survey §1.3). The throws-inference pass and
the nominal-brand injection are new files in the same package, not a new
package, because both need direct access to `Checker`'s symbol and type
machinery the way every existing pass does.

**`Sound` is consulted the same way `strictFunctionTypes` is today:**

```go
// internal/core/compileroptions.go, alongside StrictNullChecks etc.
Sound Tristate `json:"sound,omitzero"`

// internal/checker/checker.go, in NewChecker, beside c.strictFunctionTypes:
c.sound = c.compilerOptions.Sound.IsTrue()
```
Every gate above reads `c.sound` exactly where it already reads
`c.strictFunctionTypes` or `c.exactOptionalPropertyTypes` — no new plumbing
pattern, reusing the one the compiler options system already has (traced
end to end for `noUncheckedIndexedAccess` in `tsgo-integration-survey.md`
§1).

**The additive-hook risk the v1 council found still applies and is still
cheap to fix.** The v1 architecture report found the existing checker
errors (`TS2353`, `TS2741`, `TS18048`, ...) on several of the same programs
sound mode's new diagnostics fire on, and that `noImplicitAny`'s `TS7006`
actively contradicts an HM-based sound mode. **Neither problem recurs
here**: v2's gates change existing checker behavior in place (under
`c.sound`), they do not run a second checker beside the first, so there is
exactly one diagnostic per node, not two competing ones. `TS7006` is
untouched, because v2 does not change parameter inference (§D5).

---

## I. Phased implementation plan

All phases produce diagnostics in `internal/diagnostics/extraDiagnosticMessages.json`
starting at code **100069** (confirmed: the current max in this file is
100068 — re-check immediately before the first real edit, since other work
may claim codes in the meantime). **New codes are needed only for new
message text** (council v2, council2-impl SHOULD-FIX 4): a gate that
tightens an existing relation reports that relation's existing code
(`TS2322`, `TS2345`, `TS2430`, `TS2420`, ...), measured directly against
four built gates. Every new message text must be checked against **both**
`diagnosticMessages.json` and `extraDiagnosticMessages.json` before it is
added: the generator merges both files keyed by text
(`generate.go:94`, `maps.Copy`) and a duplicate text silently replaces the
upstream entry, code and all, with no build failure.

Tests: `// @sound: true,false` on one `tsc/testdata/tests/cases/compiler/*.ts`
case yields paired `(sound=true)`/`(sound=false)` baselines automatically,
with **no test-runner change** — `sound` joins `getCompilerVaryByMap`
(`compiler_runner.go:152-170`) the moment its declaration-table entry sets
`Kind: Boolean`, confirmed by building and running one such case
(council2-impl §5). This replaces the earlier idea of a parallel
`testdata/baselines/reference/sound/` directory; that directory is not
used. `parsetestutil` (the light parse-only harness) **cannot** test any
Phase 1 gate — every gate needs a real `Checker`, which needs a
`Program`, so the applicable pattern is `internal/checker/checker_test.go`'s
full setup (`vfstest.FromMap`, `bundled.WrapFS`, `compiler.NewProgram`,
`p.BindSourceFiles()`, `p.GetTypeChecker`), about 25 lines per test, or —
cheaper — the compiler test case above. `go test ./...` needs `npm ci`
first in this checkout (an unrelated `internal/astnav` test panics on a
missing `node_modules/typescript/lib/typescript.js` otherwise). Codegen:
`go generate ./internal/diagnostics/...` works offline once
`klauspost/compress` is cached; the repo-wide `go generate ./...`/`npx
hereby generate` additionally needs `golang.org/x/tools`, not cached in an
offline sandbox — run `go run generate.go -diagnostics
./diagnostics_generated.go -loc ./loc_generated.go -locdir ./loc` inside
`internal/diagnostics` directly instead. `dprint` works offline with
`DPRINT_CACHE_DIR=<writable dir>` set. `npx hereby lint` builds
`tools/custom-gcl` into the repo tree and so cannot run against a
read-only checkout; run it once a real branch exists.

### Phase 1 — option plumbing + the confirmed-cheap gates

Re-cut exactly to what the implementation review built or costed as a real
gate (council v2 decision 3). No `lib.d.ts` changes. No new inference or
nominal machinery. Mutable property invariance is **not** in this phase —
see Increment 2, below.

| Order | Gate | § | Diagnostic | Acceptance program |
|---|---|---|---|---|
| 1 | Option plumbing: `Sound Tristate`, parse arm, decl-table entry, `c.sound`, `--sound` forces the whole strict family on, `help-all.js` baseline updated, one parser test | — | 100069 (description) | §K program "empty file, default lib, `--sound`": 0 errors |
| 2 | The §A trust-boundary rule: a sound gate applies only when the target declaration is outside a `.d.ts` file | §A | — (scoping logic, not itself a diagnostic) | §K programs "consumer→`.d.ts`-mutable-prop, accepted" and "`.d.ts`→consumer write, gated" |
| 3 | Method contravariance | B1 | fires as existing `TS2322`/`TS2345` | probe `05-method-bivariance.ts` (verified, exit 0 today), plus a test asserting the lib error count is zero once step 2 lands |
| 4 | Mutable array/tuple invariance | B2 | fires as existing `TS2345` | probe `03-array-covariance.ts` (verified, exit 0 today) |
| 5 | Union-write intersection, at `getWriteTypeOfSymbol`/`createUnionOrIntersectionProperty` | B3 | 100070 (new message: today's raw result is a confusing "not assignable to `never`") | probe `02-union-write.ts` (verified, exit 0 today) |
| 6 | `as never` ban and `catch (e: any)` ban | B5, B7 | 100071 (`never` target), 100072 (`catch` annotation) | probe `06-as-never.ts` (verified, exit 0 today); study 02 probe `p03-catch-any.ts` |
| 7 | `Spread<L,R>` for generic object spread, via the `getRestType`/`Omit` pattern, plus its conflict diagnostic | F1, F2, F6 | 100073 (spread-to-spread conflict, extending `TS2783`'s reach — may end up reusing `TS2783`'s own code if the message needs no new text) | probe `13-spread-intersection.ts` (verified, exit 0 today); study 03 probe `p50559`-shaped `modify<T>` |

**Test impact, measured:** with the four built gates applied and `sound`
off, `go test ./internal/testrunner/...` passes unchanged (39.4s test
time). `go test ./...` changes exactly one baseline in the whole tree,
`testdata/baselines/reference/tsc/commandLine/help-all.js` (+5 lines);
`Initialized-TSConfig-with---help.js` does **not** change, because that
list is the curated `--init` subset (council2-impl §5). **Risk:** step 1
must land with the trust-boundary rule (step 2) in the same change as step
3 (method contravariance) — shipping contravariance alone against the
unscoped lib produces 110 of 112 measured errors on an empty file
(council2-impl BLOCKER 1); steps 4-7 are independent of each other and of
this pairing. **Effort:** about a week for one person (council2-impl §6).

### Increment 2 — mutable property invariance (its own increment, after Phase 1)

Not folded into Phase 1's row count, because it is the plan's largest
single item, not its fourth cheapest (council2-impl's own correction of
the original estimate). Ships as:

1. The naive invariant compare in `propertyRelatedTo`, plus the 3-line
   fresh-literal exemption (§B-examples' seven idioms, rows 1/2/4/5
   accepted, 3/6 still rejected without more work).
2. A **sixth `Relation`**, scoped to value-flow call sites only (variable
   initializer, argument, return, assignment — the same sites §F4's
   excess-property check already enumerates), so declaration conformance
   (`extends`/`implements`, idioms 3 and 6) keeps using the ordinary
   `assignableRelation`, unchanged. This is the real cost: triaging which
   of the 150 `c.isTypeAssignableTo` call sites route through the new
   relation.
3. The generic-receiver `T[K]` rule (§B-examples), in
   `checkAssignmentOperator`'s left-type computation for a
   type-parameter-typed or mapped-type-over-a-type-parameter receiver —
   unestimated, new code, its own regression test (`corrupt<T extends
   Box>`, §K).
4. The regression file: the seven idioms (§B-examples), run before and
   after each of steps 1-2, with the measured counts kept in the test
   comment for future reference (zod +257/+264 with/without the
   exemption, Excalidraw +11/+40, three smaller files 0/+1..+4 —
   council2-impl §3 BLOCKER 2).

**Effort:** 2-3 weeks, including the relation split and a real-code
burn-down against a handful of sampled files (council2-impl §6).
**Diagnostic:** fires as existing `TS2322`/`TS2345`/`TS2430`/`TS2420`; no
new code.

### Phase 2 — property invariance's aftermath, excess properties, narrowing, `as`/`!`/guards, lib overlay

Continues Increment 2's diagnostic-code range from 100074. Items that fire
through an existing TS code need none new (marked "no new code").

| Order | Gate | § | Diagnostic | Acceptance program |
|---|---|---|---|---|
| 1 | `Object.assign` typed via `Spread` (built on Phase 1 item 7); `any` overload removed; non-literal-target rejected | F3 | 100074 (new: "target of `Object.assign` must be a fresh object literal") | study 03 probe `p13-assign.ts` |
| 2 | Excess-property checks at every construction site | F4 | no new code (existing `TS2353`) | probe `16-excess-property-bypass.ts` (verified, exit 0 today) |
| 3 | `exactOptionalPropertyTypes` mandatory, 1 line at `checker.go:935` | F5 | no new code (existing `TS2375`) | study 03 probe `rt03.ts` (defaults-merge) |
| 4 | `noUncheckedIndexedAccess` mandatory, new cached field + 7 reads | B18 | no new code | array-index probe from `research-hm-sound.md` §6 |
| 5 | Narrowing invalidated across a reaching call (calls, accessor reads, and possible Proxies — §D2) | D2 | 100075 (new message) | probe `17-narrowing-survives-call.ts` (verified, exit 0 today) |
| 6 | `as T`: assignable-only, no reverse, no widening (general rule; `never` already banned in Phase 1) | B4 | no new code (existing `TS2352`, reworded to describe the assignable-only condition) | study 02 probe `p09-as-overlap.ts` |
| 7 | `!` removed; `assertDefined` added to sound lib | B7 | 100076 (new: `!` was previously unchecked, so rejecting it is new text) | probe `08-nonnull.ts` (verified, exit 0 today) |
| 8 | Type-guard body verification | E5 | 100077 | probe `09-lying-guard.ts` (verified, exit 0 today) |
| 9 | `asserts` requires a provable throw | study 02 rule 9 | 100078 | study 02 probe `p19-asserts.ts` |
| 10 | `any` → `unknown`; lib overlay (§E6 table) | E1, E6 | 100079 | study 02 probes `p01-any.ts`, `p02-jsonparse.ts` |
| 11 | Deep `readonly` by viewpoint adaptation (§F8) | §F8 | no new code (existing `TS2540`, fired at more positions in a property chain) | probe `23-deep-readonly.ts` (verified, exit 0 today) |
| 12 | Declaration merging restricted to trusted ambients, checker-side | B20 | 100080 | research-hm-sound.md's `interface Foo{numbers} class Foo{}` example |
| 13 | Enum members must be compile-time constants unless `flags`; bitflag carve-out (§B row 19) | B19 | 100081 | `enum Computed{A=f(),B=2}` (council2-impl SHOULD-FIX 6); accept-case `flags enum Flags{A=1<<0,B=1<<1}; Flags.A\|Flags.B` |
| 14 | Readonly-by-default inference for sound-mode-declared types — **design item, not yet a concrete diagnostic.** Reduces item-count in row 2 of §B rather than adding one: a property/parameter is treated as invariant-safe-as-read unless the checker proves a write, index-assignment, or mutating call reaches it, walked over the call graph within `c.sound`-compiled code (study 01 §5 aid 1's algorithm as a live rule, not a codemod — council v2 decision 10) | §B row 2 | — | needs its own design pass before a Phase 2 acceptance program can be written |

**Risk:** the lib overlay (item 10) is the largest single risk in this
phase — it needs a second, sound-mode variant of the handful of signatures
in §E6, loaded conditionally, not a rewrite of `lib.d.ts` itself. Confirm
the loading mechanism (a small additive `.d.ts` merged only under
`c.sound`) before committing to line estimates. Item 14 needs a design
decision before it is scheduled with the rest. **Test impact:** this phase
is the first to touch `lib.d.ts` consumption; expect the widest baseline
diffs of the three phases, concentrated in any test that calls `JSON.parse`
or spreads a generic.

### Phase 3 — throws inference, nominal opt-in, `.d.ts` trust summary, per-file pragma

| Order | Item | § | Diagnostic | Notes |
|---|---|---|---|---|
| 1 | `throws T` syntax + typed `catch` | G1 | 100082 | parser change: optional clause after a function type's parameter list |
| 2 | Throws-set inference, **with a hard-error fallback on a recursive cycle** | G2 | 100083 ("recursive function must declare its own `throws` clause") | ~300-500 lines: an ordinary bottom-up call-graph walk for the non-recursive case, reusing the checker's existing circular-type-computation detector for the cycle case (the same guard that produces `TS7023` today); no new fixed-point solver (recost below) |
| 3 | Throws-polymorphism on `lib.d.ts` higher-order functions | G3 | — | authoring effort across `Array`, `Promise` first; rest default to `unknown` |
| 4 | `Promise<T, E=unknown>` — **its own toggle, decoupled from the rest of Phase 3** (§J, §L Q5) | G4 | — | touches the most-used generic type; verify declaration-merging interaction before landing |
| 5 | `nominal` declaration form, checker-time brand injection (not bind-time — §C, §H) | §C | 100084 | parser + checker-time injection, ~80-150 lines; no relation changes |
| 6 | `.d.ts` trust manifest + build summary, including a "known-unsound generic-merge boundary" flag for a `.d.ts` signature whose declared return type is a bare intersection of two of its own type parameters (the `lodash.merge`/`lodash.assign` pattern, study 03 §6.2) | E4 | 100085 (report text) | tooling: hash + list every `.d.ts`, plus the `unsafeCast` count from E3 and the generic-merge-boundary count |
| 7 | `// @sound-unsafe` per-file pragma enforcement | E3 | 100086 | file-header scan, gates `unsafeCast` legality |

**Risk:** item 4 (`Promise<T,E>`) is the riskiest single change in the
whole plan — it is the most heavily used generic type in the language, and
interacts with declaration merging (an open question, §L); it ships behind
its own separate toggle for exactly this reason, not folded into the
single `sound` flag. Item 2's cost estimate is corrected below — it was
budgeted assuming reuse of a solver that does not exist. **Files touched:**
primarily new files (`internal/checker/throws.go` or similar) plus
`lib.es5.d.ts`/`lib.dom.d.ts` overlay entries; existing checker files
touched only at the `catch`-clause check site (`checker.go:4277-4278`) and
the `Promise` declaration. **Test impact:** none for code that never uses
`throws`/`Promise<T,E>`, by construction (additive default, matching how
`useUnknownInCatchVariables` shipped, per study 05 §1.5).

**Recost of item 2 (council v2 decision 6, council2-soundness F2).** §G2's
original text claimed throws-inference "uses the same call-graph/fixed-
point approach return-type inference already needs for recursion." That
mechanism does not exist: a recursive function with no return annotation
is a hard error today (`TS7023`, verified, study 04 §1a — "TypeScript does
not attempt a fixed-point solve here; it demands an annotation"), not a
solved fixed point. Throws-inference therefore either (a) adopts the exact
same fallback return-type inference already uses — a recursive function
with no `throws` clause is a hard error demanding one, cheap and
consistent, or (b) is a genuinely new fixed-point solver over the call
graph, with its own termination and incremental-recompilation questions
this plan has not otherwise raised. **This plan adopts (a).** It is the
smaller, safer, and more consistent choice, and it removes the false
"reuses existing machinery" premise from the cost estimate; item 2's line
count above (~300-500) assumes no solver is built and only the annotation-
demanding fallback is added, which is closer to G1's own parser/typing cost
than to a new inference engine.

---

## J. Effects and migration

**Estimated diagnostics per 1,000 lines**, from the studies' own
measurements where available:

| Rule cluster | Application code | Library code | Source |
|---|---|---|---|
| `any` (E1) | 2.1 | 9.2 | study 02 §2.3 |
| `as` (E2) | 4.1 | 7.6 | study 02 §2.3 |
| `!` (B7) | 1.9 | 1.7 (30 in library sample; 616 of 655 non-null assertions in this repo are in tests, 29.8/1000) | study 02 §2.2-2.3 |
| Generic spread conflict (F2) | — | ~6/1000 files (not lines) | study 03 §6.1 |
| `Object.assign` (F3) | — | ~50/1000 files | study 03 §6.1 |
| Excess property (F4) | — | ≥100/1000 files | study 03 cost table |
| `exactOptionalPropertyTypes` (F5) | — | 20-50/1000 files | study 03 cost table |
| Array/property invariance (B2) | high, unmeasured *(est.)* | high, unmeasured *(est.)* | study 01 §5 (qualitative: "extremely common") |

**Ordered migration story**, per study 02's own warning (open question 10):
inference fixes and the `lib.d.ts` overlay ship **before** the `as`
restriction tightens, not after. Shipping `as`-restriction first converts
every inference-gap cast (27% of the sampled `as` sites) permanently into
`unsafeCast`, since nothing then motivates revisiting them. Concretely:
Phase 1's mechanical rules do not touch `as` at all; Phase 2 lands the
`Spread` operator and the excess-property fix (which remove real inference
gaps) in the same phase as the `as` tightening, not before it in a separate
release, so the same PR that restricts `as` also removes several of the
casts that restriction would otherwise create.

**Non-negotiable vs. toggleable, reconciled (council v2 decision 9).** One
`sound` flag controls every gate in §H's table: there is no sub-flag to
keep bivariant methods while getting invariant arrays. The single named
exception is `Promise<T, E>` (§G4, Phase 3 item 4), which ships behind its
own separate toggle, decoupled from the rest of Phase 3 — it is the single
riskiest, most-used-generic-type change in the plan, and a team should be
able to get every other Phase 3 item without committing to it (§L Q5).
Separately, `unsafeCast` is scoped per file by `// @sound-unsafe` (E3) —
this is sound mode's Sorbet-style ratchet (`research-hm-sound.md` §7), a
per-file escape from one rule's enforcement, not a second compiler flag.

**What "many libraries will not compile" means, concretely, vs. v1.** Under
v1 (nominal-by-default, HM), essentially every object-literal-passing
pattern and every use of `Promise`/`Map`/`Set`/`Iterable` needed a rewrite
or a wrapper, because those lib types are structural (§C). Under v2,
`lib.d.ts` stays structural; a library fails to compile under `--sound`
specifically where it does one of: mutate a covariant array/property
parameter, use `any`/`Function`/an unverified guard, downcast with `as`, or
build with the spread-intersection idiom. This is a strictly smaller,
more targeted set of failures, each with a named migration aid in §B.

---

## K. Acceptance programs

36 programs (council v2 added six: the seven-idiom regression set, the
generic-receiver bypass, the empty-file baseline, the two trust-boundary
cases, and the mutable-callback-property write). **Compiles today (verified column):** ✓ means re-run this
session against the built compiler (`tsc-bin-v2`, `--noEmit --strict`,
exit 0 confirmed); a study citation means the compiling study's own probe
run is the source. All compile clean under `--strict` today (or, for
program 33, trivially have no code to fail) and are expected to fail,
change behavior, or (programs 31 idioms 1-6, 33, 34) explicitly continue
to compile clean under `--sound`.

| # | Program (abridged) | Compiles today | Runtime result today | Sound-mode diagnostic | Phase |
|---|---|---|---|---|---|
| 1 | `corrupt({value:string})` widens to `{value:string\|number}`, writes 42 | ✓ (verified) | `TypeError: toUpperCase is not a function` | existing `TS2322` (Increment 2, §B-examples idiom 7) | 2 (Increment 2) |
| 2 | `set(c: Cat\|Dog)` writes `.value = "oops"` | ✓ (verified) | `TypeError: toUpperCase is not a function` | 100070 (Phase 1 item 5) | 1 |
| 3 | `fillWithCat(dogs: Dog[])` pushes a `Cat` | ✓ (verified) | `TypeError: dogs[1].bark is not a function` | existing `TS2345` (Phase 1 item 4) | 1 |
| 4 | `ShelterMethod.adopt` bivariant method call with mismatched arg | ✓ (verified) | `TypeError: bark is not a function` | existing `TS2322` (Phase 1 item 3) | 1 |
| 5 | `num as never` then used as `string` | ✓ (verified) | `TypeError: toUpperCase is not a function` | 100071 (Phase 1 item 6) | 1 |
| 6 | `describe(99 as Status)` on a two-member enum | ✓ (verified) | returns `"unreachable"` (wrong value, no throw) | existing `TS2352` reworded (B4's general `as`-rule, Phase 2 item 6 — **not** Phase 1: the narrow `never`-ban alone does not close this) | 2 |
| 7 | `catch (e: any) { e.foo() }` on a thrown string | study 02 `p03` | `TypeError` | 100072 (Phase 1 item 6) | 1 |
| 8 | `interface Foo{numbers} class Foo{}` merged, `.numbers.push` | `research-hm-sound.md` §6 | `TypeError` | 100080 (Phase 2 item 12 — declaration merging is checker-side, not bind-time; council2-impl SHOULD-FIX 10) | 2 |
| 9 | `pick<T>(a,b):T` with structurally-identical, nominally-distinct classes | ✓ (re-verified) | picks the leftmost (`Dog`) silently at the type level; **downgraded, not a soundness fix** — council v2 tried five variants and found none where this is both accepted and unsound: structurally-identical types behave identically at runtime for every operation the shared static type permits (council2-impl SHOULD-FIX 7, council2-soundness F8) | none (D1 cut from Phase 1; kept only as a possible future type-quality improvement, §H) | — |
| 10 | `dogMap: Map<string,Dog>` widened to `Map<string,Animal>`, `.set("x", new Cat())` | study 01 §2.4 | `TypeError` on later `.bark()` | existing `TS2345`, closed automatically once method bivariance (B1) is removed — `Map.set`/`Set.add` are methods, so no `Map`/`Set`-specific gate is needed beyond Phase 1 item 3 | 1 |
| 11 | `merge<A,B>(a,b):A&B { return {...a,...b} }` with conflicting `x` | ✓ (verified) | `absurd(r.x)` runs with `r.x` still a live string | 100073 (Phase 1 item 7, `Spread<L,R>` pulled forward) | 1 |
| 12 | `modify<T extends {value:number}>(a:T):T { return {...a, value:"abc"} }` | study 03 `rt05` (#50559) | `TypeError: out.value.toFixed is not a function` | 100073 (Phase 1 item 7, same rule as #11) | 1 |
| 13 | `Object.assign(p, {x:999})` on a `Readonly<Point>` | study 01 §1 item 6 | `p.x` is 999 despite `readonly` | 100074 (Phase 2 item 1) | 2 |
| 14 | `const p: P = {...v}` where `v` has an extra key | ✓ (verified) | no throw; silent extra field | existing `TS2353` (Phase 2 item 2) | 2 |
| 15 | `{a: number} = {a:1}; const b: Partial<Opts>={a:undefined}` merged over defaults | study 03 `rt03` | `TypeError: .toFixed is not a function` | existing `TS2375` (Phase 2 item 3) | 2 |
| 16 | `{...{x:1},...{x:"s"}}` | study 03 `p32` extended | `x` is `never`-typed at the type level | 100073 (Phase 1 item 7, F6's conflict diagnostic) | 1 |
| 17 | `mutate(o); o.x.toUpperCase()` after narrowing `o.x !== undefined` | ✓ (verified) | `TypeError: Cannot read properties of undefined` | 100075 (Phase 2 item 5) | 2 |
| 18 | `anim as Dog` (supertype-to-subtype downcast, no check) | study 02 `p09` | `TypeError: d.bark is not a function` | existing `TS2352` reworded (Phase 2 item 6) | 2 |
| 19 | `f(x?:string){ return x!.length }` called with `undefined` | ✓ (verified) | `TypeError: Cannot read properties of undefined` | 100076 (Phase 2 item 7) | 2 |
| 20 | `isDog(a):a is Dog { return true }` then `a.bark()` | ✓ (verified) | `TypeError: a.bark is not a function` | 100077 (Phase 2 item 8) | 2 |
| 21 | `asserts x is T` with an empty body | study 02 `p19` | `TypeError` | 100078 (Phase 2 item 9) | 2 |
| 22 | `JSON.parse('{"a":1}') as Config` then use a missing field | study 02 `p02` | `TypeError: c.port.toFixed is not a function` | 100079 (Phase 2 item 10) | 2 |
| 23 | `Readonly<Config>` then `c.server.port = 443` | ✓ (verified) | no throw; silent nested mutation | existing `TS2540`, fired via viewpoint adaptation (Phase 2 item 11, §F8) | 2 |
| 24 | `Promise.reject("a string").catch(e => e.toUpperCase())` | study 05 `p4` | `TypeError` (reason typed `any`) | `Promise<T,E>` toggle (Phase 3 item 4, its own sub-flag) | 3 |
| 25 | `BigInt("abc")` vs. `Number.parseInt("abc")`, identical signatures | study 05 `p7` | `SyntaxError` (uncaught) vs. `NaN` | G6 lib annotation (Phase 3 item 3, no dedicated new code) | 3 |
| 26 | `decodeURIComponent("%")` | study 05 `p14` | `URIError` (uncaught, no throws signal) | G6 lib annotation (Phase 3 item 3, no dedicated new code) | 3 |
| 27 | `arr.map(x => { if (x<0) throw new RangeError(); return x*2 })` | study 05 `p13` | possibility of throw invisible in `number[]` result | G3, throws-polymorphism (Phase 3 item 3, informational — the throws type becomes visible, not an error) | 3 |
| 28 | `interface A{x:number}` / `interface B{x:number}`, `let b:B = a` | ✓ (verified, `29-nominal-interchange.ts`) | no runtime failure, but an unintended identity match | 100084, only if one interface is declared `nominal` (Phase 3 item 5); no diagnostic otherwise, by design (§C) | 3 |
| 29 | Deep spread of two objects across 3+ levels, only outer key conflicts today | derived from study 03 §2.1/§4.3 gap 2 (union on the right) | inner `never` never surfaces until read | 100073 (Phase 1 item 7, `Spread<L,R>`'s distributed-union case) | 1 |
| 30 | `const g = counter.increment; g()` (detached method, loses `this`) | `ts-features-soundness.md` §2.8 | `TypeError` or silent no-op, no compile error | not covered by §B-§G; flagged in §A and §L as a gap this plan does not close in v1 | — |
| 31 | The seven idioms (§B-examples): fresh literals, `extends`/`implements` narrowing a mutable property, an aliased widening | council2-impl, measured | see §B-examples table for each idiom's per-row result | idioms 1-6 accept; idiom 7 alone gets the row-2 diagnostic (Increment 2) | 2 |
| 32 | `function corrupt<T extends Box>(b: T) { b.value = 42; }` then `corrupt(strBox)` — the generic-receiver bypass | ✓ (verified this session) | `TypeError: toUpperCase is not a function` | new, `T[K]` rule (Increment 2, §B-examples) | 2 (Increment 2) |
| 33 | An empty file, default lib, `--sound` | ✓ (verified this session, exit 0 — trivially, no code) | n/a | **0 errors** — the acceptance test for the §A trust-boundary rule; measured 112 errors without it (council2-impl BLOCKER 1) | 1 |
| 34 | A consumer passes `{value: string}` into a `.d.ts`-declared parameter typed `{value: string \| number}` | ✓ (ordinary today) | no crash (the library's own code, not the consumer's, is responsible for what it does with the value) | **accepted** — consumer-to-library flow, `.d.ts` keeps its standard rule (§A) | 1 |
| 35 | A trusted `.d.ts` function returns `{name: string}`; the consumer's own `interface MutableHolder {name: string\|number}` and `function corrupt(h: MutableHolder){h.name=42}` receive it | ✓ (verified this session) | would corrupt the returned value if unsound | **gated** — the write is checked by the *application's own* declared type (`MutableHolder`), even though the value's origin is a trusted `.d.ts` call (§A consequence (c)) | 1 (Increment 2 for the invariance part) |
| 36 | `type Specific = {cb: (a:Dog)=>void}; const s: Specific = g` (`g: {cb: (a:Animal)=>void}`); `s.cb = (d:Dog)=>d.bark(); g.cb(new Cat())` — write through a mutable function-typed-property alias | ✓ (verified this session) | `TypeError: bark is not a function` | row 2's invariance rule, applied to `cb` because it is a writable data member, not exempted by row 1 (§B-examples) | 2 (Increment 2) |

20 of the 36 (marked "✓") were independently run this session against
`tsc-bin-v2` (built from this checkout, `go build -o tsc-bin-v2 ./cmd/tsc`),
all exit 0 under `--noEmit --strict`. The rest cite the study or council
review that ran them; none is re-derived from memory.

Program #30 is included deliberately as a **negative result**: it is a real,
measured (`ts-features-soundness.md` F86) unsoundness this plan does not
propose a rule for, because it would require a mandatory `this`-parameter
check with no opt-out, and the studies did not measure its cost. It is
listed in §L as an open item, not silently dropped.

---

## L. Open questions for the user

1. **`nominal` syntax.** Is `nominal interface X`/`nominal type X = ...` the
   right spelling, or would a decorator-like `@nominal` modifier, or a
   brand-only convention (`interface X { readonly __brand: unique symbol
   }`, no new syntax at all) be preferred? **Recommendation:** new syntax
   (`nominal interface`) — a `@nominal` decorator collides with the
   decorator-typing work in F70/F71, and a manual brand field is exactly
   the workaround nominal support exists to remove.
2. **Method bivariance escape hatch.** Should sound mode ship a `covariant`
   or `bivariant` keyword (Dart's precedent) for the common override-
   widening OOP pattern, or force every case through contravariance with no
   escape? **Recommendation:** no escape hatch in v1; add one only if
   Phase 1 dogfooding shows a real, common pattern that contravariance
   cannot express reasonably.
3. **`Map`/`Set`/custom mutable generics.** Extend invariance (B2) to every
   mutable stdlib container uniformly, or only `Array` first? **Recommen-
   dation:** extend to `Map` and `Set` in the same Phase 1 change as
   arrays (§H's variance table generalizes trivially); leave user-defined
   generic containers to declared-site variance annotations, out of scope
   for v1.
4. **Declared-site variance annotations (`in`/`out`).** Now that mutable
   invariance is unconditional (not opt-in per type), is the existing
   `in`/`out` annotation syntax still needed for anything, or does it
   become redundant for the container types this plan covers? **Recommen-
   dation:** keep it for user-defined generics sound mode does not cover
   by default, and delete the structural fallback that currently rescues a
   wrong annotation (council decision item 2) in the same change.
5. **`Promise<T,E>` and declaration merging.** Section G4/I Phase 3 flags
   this as the riskiest single item. Should it ship behind its own
   sub-toggle, separate from the rest of Phase 3, given how much existing
   code augments or re-declares `Promise`? **Recommendation:** yes, a
   separate toggle; do not couple it to throws-inference landing.
6. **Migration tooling ownership.** Several rules name a codemod as their
   migration aid (readonly-inference, `!`→`assertDefined`,
   `Object.assign`→spread). Who builds and maintains these: this project,
   or left to the ecosystem? **Recommendation:** this project ships the
   three highest-leverage codemods (readonly-inference, `assertDefined`,
   `Spread` return-type rewrite) alongside Phase 1/2, since each maps to a
   measured, high-frequency break.
7. **Program #30 (detached `this`).** Not covered by any rule in §B-§G.
   Is a mandatory `this`-parameter check (reject passing a bare method
   reference as a callback unless explicitly bound or arrow-wrapped) worth
   scoping for a v3, given the studies did not measure its cost? **Recom-
   mendation:** defer; measure real-code frequency before committing a
   rule, the same standard applied everywhere else in this plan.
8. **Aliasing/ownership (§A "out of scope").** This plan explicitly does
   not close the aliasing hole behind `readonly` (a live mutable alias can
   still invalidate a `readonly` view). Is this an acceptable permanent
   boundary for sound mode, or a future phase? **Recommendation:**
   permanent boundary for the foreseeable future; an ownership discipline
   is a different kind of project (Rust/Pony-scale), not an incremental
   phase on this one.
9. **`unsafeCast` runtime checking.** Should `unsafeCast<T>` insert a cheap
   runtime tag check when `T` is a primitive or discriminated union (partial
   safety), or stay purely static (§E3)? **Recommendation:** stay purely
   static for v1 — Typed Racket's measured 30-100x cost for full contracts
   and Safe TypeScript's 15% for a cheaper tagging scheme (`research-hm-
   sound.md` §6) are both real costs this plan does not want to take on
   without a separate, explicit decision.
10. **Per-file ratchet vs. whole-program flag.** `--sound` in this plan is
    a whole-program `tsconfig` flag. Given the measured spread from zero
    `any`/`!` (VS Code's cleanest files) to tens per 1,000 lines (generated
    code), does sound mode need a Sorbet-style per-file sigil instead, so a
    codebase can adopt file by file? **Recommendation:** the `// @sound-
    unsafe` pragma (E3) is already a narrow per-file escape; a full per-
    file *strictness* sigil (the reverse — opting individual files in
    while the project default stays off) is a real, separate feature this
    plan does not include, and should be its own follow-on decision, not
    bundled into Phase 1-3.
