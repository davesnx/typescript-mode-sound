# Council v2 review — Soundness / Type Theory

## 1. Inspected

- `.workplace/docs/sound-plan-v2.md` — full, 979 lines (§A–§L).
- `.workplace/docs/unsoundness/01-mutation-variance.md` (789 ll.), `02-escape-hatches.md` (893 ll.),
  `03-spread-intersection.md` (1068 ll.), `04-inference.md` (857 ll.), `05-typed-exceptions.md` (714 ll.) — full.
- `sound-mode-design.md` (v1) — not needed; v2 supersedes it cleanly and I found no contradiction worth
  chasing back to v1.
- Built `tsc/cmd/tsc` (`7.1.0-dev`) from this checkout. Ran 11 of my own probes plus re-derived 3 of
  §K's table rows directly, cross-checked against the studies' own already-executed probes for the rest.
  Probe files: `probes/p1-generic-write-bypass.ts`, `p1b-witness.ts`, `p1-runtime.ts`,
  `p2-bitmask-enum.ts`, `p2b-witness.ts`, `p3-mapped-type-launder.ts`, `p4-implements-bivariance.ts`,
  `p5-union-write-optional.ts`, `k6-enum-range.ts`, `k8-decl-merge.ts`, `k9-nominal-interchange.ts`,
  all under this session's scratchpad `probes/`.

## 2. The plan, in short

v2 keeps TypeScript structural, keeps local bidirectional inference, and rejects both v1's ideas
(nominal-by-default records, HM generalization) in favor of ~35-40 small gates in the existing checker
plus two new subsystems (throws-inference, opt-in `nominal`). Its central claim: the two worst holes
(mutable-field widening, array covariance) are caused by comparing a **mutable position covariantly**,
not by structural typing, so **invariance**, not nominality, closes them. §A defines soundness as "every
runtime operation acts on a value within its static type, except at a declared trust boundary," and
explicitly carves out termination, aliasing-without-ownership, and host/`.d.ts` trust as permanent,
named exceptions.

## 3. Findings

### F1 — BLOCKER. The invariance rule is scoped to object-to-object assignability and does not
reach a write through a generic type parameter's own constrained property. This reopens the plan's
own headline hole.

```ts
interface Box { value: string | number }
function corrupt<T extends Box>(b: T) { b.value = 42; }
const strBox: { value: string } = { value: "hello" };
corrupt(strBox);
strBox.value.toUpperCase();  // TypeError: not a function
```
Verified: compiles clean today (exit 0); `b.value`'s write-checked type resolves to `number`
(witness: `const check: "NEVER_STRING" = b.value` reports `Type 'number' is not assignable`), and the
runtime crash reproduces exactly.

§H proposes the fix for "invariant mutable properties" as "a new case in `propertyRelatedTo`
(`relater.go:4302`), gated `c.sound`... ~15-25 lines." `propertyRelatedTo` is reached when comparing
**two concrete object types** for assignability. Here there is no such comparison: `b: T` where `T` is
a bare, unresolved type parameter, and `b.value = 42` is checked by `checkAssignmentOperator` against
`b.value`'s type as resolved *for T* — which resolves through `T`'s constraint (`Box`), not through
whatever concrete type the caller actually substituted. No rule in §B, §D, or §H's cost table touches
this code path (`checker.go`'s handling of a property write on a type-parameter-typed receiver, not
`relater.go`). This is not a corner case: it is the generic-function analogue of the plan's own
flagship example, and it is easier to write than the ordinary corrupting function is (`function
corrupt(b: Box)` is exactly what B2 targets and would close; `function corrupt<T extends Box>(b: T)`
looks almost identical to an author and is not touched by the same fix).

**A homomorphic mapped type over the same T launders the write even more easily**, confirming this
isn't specific to a bare type-parameter receiver:
```ts
type Identity<T> = { [K in keyof T]: T[K] };
function corruptViaMapped<T extends Box>(b: Identity<T>) { b.value = 42; }
corruptViaMapped(strBox);   // clean, exit 0; same runtime crash
```

**Rule to propose:** a mutable-property write through a type-parameter-typed (or mapped-type-over-a-
type-parameter-typed) receiver must be checked against the property's type as declared on the type
parameter itself (i.e., disallow narrowing the write to a bound tighter than what every possible
instantiation of `T` could accept) — concretely, ban writing through `b.value` unless `Box.value`'s
declared type is exactly what's being written, or require the parameter to be explicitly invariant-
branded. This needs its own line item in §H; it is not a byproduct of the `propertyRelatedTo` change,
and its cost is unknown (unestimated) rather than ~15-25 lines.

### F2 — BLOCKER (confidence claim). §G2's claim that throws-inference "us[es] the same call-
graph/fixed-point approach return-type inference already needs for recursion" is factually false,
and the plan inherits this from study 05 without noticing the contradiction with study 04 (also cited
by the plan).

Study 04 §1a, independently verified with this same compiler: a recursive function with no return
annotation is a **hard error**, not a fixed-point solve —
```ts
function fib(n: number) { if (n <= 1) return n; return fib(n - 1) + fib(n - 2); }
```
→ `TS7023: 'fib' implicitly has return type 'any' because it does not have a return type annotation
and is referenced directly or indirectly in one of its return expressions.` Study 04's own text: "This
is a real restriction, not a bug: computing the return type would require the return type to compute
itself. TypeScript does not attempt a fixed-point solve here; it demands an annotation."

So there is **no existing fixed-point machinery to reuse.** §G2 and §I Phase 3's "~400-600 lines"
estimate for throws-inference assume an existing mechanism that does not exist; a real fixed-point
solver over the call graph (needed because, unlike return types, a function's own throws set can
legitimately depend on itself through recursion, and — unlike return types — the plan does not propose
simply demanding a manual annotation on every recursive throwing function) is new, unbudgeted work,
with its own termination and incremental-recompilation questions the plan never raises. Either (a) the
plan should propose the same "hard error, demand annotation" fallback for throws on recursive
functions that return-type inference already uses (consistent, small, cheap), or (b) it should own that
a genuine fixed-point solver is being built for the first time in this checker and cost it honestly.
Right now it silently assumes (a réused) mechanism that §D (this same plan, this same document,
five sections earlier) explicitly and correctly states does not exist for returns.

### F3 — SHOULD-FIX (architecture completeness). §I Phase 2 schedules "deep `readonly`/`Readonly<T>`/
`as const` by default" (diagnostic 100092, study 01 rule 7) as a real, committed rule with its own
acceptance probe — but **§H's architecture table, which purports to enumerate every gate ("what remains
is almost entirely gates"), has no row for it at all.** I re-checked §H's full table twice; its 14 rows
cover B1, B2 (arrays), B2 (properties), B3, B4, B5, B7, guard-body verification, excess properties,
spread, narrowing invalidation, D1, `exactOptionalPropertyTypes`/`noUncheckedIndexedAccess`, and
`satisfies`/overloads/`strictBindCallApply`. Deep-readonly-by-default is absent, and it is not a small
rule to leave uncosted: whether it means "recursively mark the *nominal* type reached through a
readonly path as read-only for that access" (viewpoint adaptation, à la Pony's `box`/Rust's `&T`) or
"only literal nested type annotations written under `Readonly<T>`/`as const` get deep-marked" is not
specified by the text (study 01 §4(f) shows only the latter, but the "sound mode" column claims the
former: `Readonly<{server:{port:number}}>` becomes deep even though `server`'s inner type is never
itself annotated readonly). Viewpoint adaptation is the *correct*, sound answer (it is what actually
closes study 01's item 4/7, "`Readonly<T>` is shallow" / "class readonly field holding a mutable
object") — but it requires propagating a "reached through a readonly path" bit through arbitrary
chains of property access in the checker, which is a materially bigger feature than a gate, and it is
uncosted and unlocated in §H. This should get its own row with its own line estimate, and the plan
should say explicitly which of the two readings it means.

### F4 — SHOULD-FIX (internal consistency, §A vs. §K/§L). §A's "Out of scope, deliberately" list has
exactly three bullets: termination, aliasing-without-ownership, host/`.d.ts` trust. Program #30 in §K
(a detached method reference losing `this`, e.g. `const g = counter.increment; g()`) is flagged in §K
and again in §L Q7 as a real, permanently-unaddressed hole this plan does not propose a rule for — but
it is not one of §A's three named exceptions, and it does not obviously fall under any of them (it is
not a termination question, not exactly an aliasing/ownership question, and not a host/`.d.ts` trust
question — it is an ordinary in-language operation on values the checker fully sees). §A's definition
("every operation... acts on a value within the static type the checker assigned to it") is violated by
program #30 exactly as it is by the mutation-variance holes; the only difference is that this plan
chooses not to fix it. §A should list a fourth bullet ("unbound method references") so the "what sound
mode means" section and the "what sound mode admits it doesn't close" section actually match. This is
a documentation/consistency gap, not a soundness gap in the design itself — but the review brief asked
explicitly which holes "must be named as out of scope in §A instead of silently remaining," and this is
the clearest case of one that currently is not.

### F5 — SHOULD-FIX (real-world false-rejection, no migration aid offered). B19 ("enums are closed
nominal sum types; an out-of-range numeric value is rejected without a cast") breaks the ordinary
bitmask/flag-enum idiom with no stated migration path, and this is not a rare pattern — it is exactly
the idiom this codebase's own `TypeFlags`, `ModifierFlags`, `NodeFlags`, `ObjectFlags` (cited
repeatedly by the studies themselves, e.g. `ast.ModifierFlagsPrivate`) use throughout.

```ts
enum Flags { A = 1 << 0, B = 1 << 1, C = 1 << 2 }
const combined: Flags = Flags.A | Flags.B;   // clean today, exit 0
```
Witness confirms `Flags.A | Flags.B`'s own computed type is plain `number`, not `Flags` — it only
type-checks against `combined: Flags` **because today's enum rule accepts any number**, which is
precisely the hole B19 closes. Once enums become closed nominal sum types with range checking, this
assignment is rejected, and every `|`-combination of flag members throughout a codebase that uses this
(extremely common) idiom needs `unsafeCast` or a rewrite. Other languages that made enums closed
specifically carved out a *separate* declaration form for this: Rust's `bitflags!` macro produces a
distinct type from a closed `enum`; C#'s `[Flags]` attribute marks an enum for open bitwise combination
while ordinary enums stay closed. The plan's cost tables (§J, study 01's cost table) do not mention this
pattern at all, and B19's own row in §B gives only "code branching on a raw numeric value from a
database column or wire protocol" as the cost — bitmask combination is a different, much higher-
frequency pattern with a different fix (a distinct "flag enum" form, not a boundary validation). This
needs its own rule and its own row before Phase 1 ships B19, or Phase 1 will visibly break the compiler
implementing sound mode's own codebase.

### F6 — NIT (unspecified, not unsound). The union-write intersection rule (study 01 rule 5 / §B row 3)
does not say what happens when the shared property is **optional** in one union member and required in
another. Verified today's baseline (still open, as expected): `interface Cat{type:"cat";value?:string}`,
`interface Dog{type:"dog";value:number}`, `function reset(e:Cat|Dog){e.value=undefined}` compiles clean.
Under the stated rule ("the intersection of every union member's property type"), the natural reading
— `(string|undefined) & number` — is `never`, meaning **no value at all** can ever be written through
such a union, not even one both members could separately accept were they narrowed first. That is a
defensible, sound (if maximally strict) answer, but the plan never states it, and it composes with the
now-mandatory `exactOptionalPropertyTypes` (F5 in §F) in a way worth spelling out explicitly rather than
leaving to the reader's inference — a discriminant-narrow-before-write requirement is the natural
guidance TypeScript already teaches (study 01 itself gives this as the migration aid), so the fix is
free; it just needs one sentence in §D/§B row 3 saying so.

### F7 — Confirmed consistent (not a hole; positive finding). §D2's narrowing-invalidation rule and B1's
method-bivariance removal both generalize correctly to cases the text doesn't spell out by example:
- `class Shelter implements ShelterMethod { adopt(d: Dog) {...} }` (interface implemented by a class,
  not an object literal) reproduces the same bivariant-method crash today (verified: exit 0, runtime
  `TypeError: d.bark is not a function`), and since `class ... implements` is checked through the same
  signature-compatibility code path keyed on `KindMethodDeclaration` that `relater.go:1532` gates,
  removing the method-syntax exclusion closes this case too, with no separate fix needed. Worth stating
  explicitly in §H's B1 row rather than leaving it implicit, since §H's own convention elsewhere
  ("to confirm exact insertion point in Phase 1") flags similar residual uncertainty for other rules.

### F8 — Confirmed via own probes: study 01's nominality claim holds up under an independent
construction, not just its own. I did not merely re-run the study's probe; I additionally confirmed the
"non-principal generic pick" acceptance-table item (§K #9) directly:
```ts
class Dog { walk() { return "walk"; } }
class Cat { walk() { return "walk"; } }
function pick<T>(a: T, b: T): T { return Math.random() < 2 ? b : a; }
const x = pick(new Dog(), new Cat());
```
compiles clean and at runtime `x instanceof Dog` is `false`, `x instanceof Cat` is `true` — confirming
`pick` silently resolved `T` to `Dog` (the leftmost argument) while the function's actual behavior
always returns `b`. This is not a crash (nothing lies about `x`'s runtime shape when read through
`instanceof`), but it is a genuine non-principal-type hole D1 correctly targets.

## 4. Verdict against §A, by phase

- **Phase 1** (invariance, method contravariance, union-write intersection, `never`-cast ban,
  numeric-enum range, declaration-merging restriction, non-principal-pick rejection): **does not yet
  meet §A's own definition**, because F1 (generic/mapped-type write bypass) reopens exactly the
  covariant-mutable-field hole Phase 1's headline rules (B2) claim to close, through a path (`T extends
  Box`) that is at least as common as the direct case the plan tests. F5 (bitmask enums) is a
  false-rejection/migration gap, not a soundness gap, but it is severe enough to block a clean Phase 1
  ship without its own rule.
- **Phase 2** (spread, excess properties, narrowing, `as`/`!`/guards, lib overlay, deep readonly):
  internally sound as specified for the rules with worked-through mechanics (spread, excess properties,
  `as`), but F3 (deep-readonly's viewpoint-adaptation semantics and cost are unspecified) is a real gap
  in an item Phase 2 schedules with a diagnostic code and an acceptance test.
- **Phase 3** (throws, nominal opt-in, `.d.ts` trust): the throws design itself (Zig-inferred, Swift-
  polymorphic, `unknown`-absorbing default) is the most carefully reasoned part of the whole plan and I
  found no soundness hole in its *rules* — but F2 means its *cost estimate* rests on a false premise,
  which matters for scheduling and for whether "reuses existing machinery" is true at all.
- **Nominality decision (§C):** study 01's core claim — that the two worst holes are not fixed by
  nominality — holds, and I could not construct a counter-example where a private-brand/class version
  of the headline example behaves differently from the structural version. Opt-in `nominal` is the
  right call given that.

Holes that should be named explicitly in §A instead of remaining implicit: **unbound method references
/ detached `this`** (F4) should join the three existing bullets. The **generic/mapped-type write bypass**
(F1) is not something §A should carve out as accepted — it directly contradicts §A's stated definition
and the plan's own headline claim, so it needs a rule, not a disclaimer.

## 5. Recommendation

**Revise, not rework.** The architecture decision (§H, hybrid-mostly-gates) and the nominality decision
(§C) are correctly argued and I found no reason to unwind either. Required changes before this plan is
ready to implement:

1. Add a rule (and a §H line item, cost TBD — likely bigger than 15-25 lines) closing F1: writes to a
   mutable property through a type-parameter-typed or mapped-type-over-type-parameter receiver must not
   be checked against the constraint's property type alone.
2. Either drop G2's "reuses return-type inference's fixed-point" claim and cost throws-recursion as new
   work, or adopt return-type inference's own fallback (demand an annotation on recursive throwing
   functions) and say so explicitly (F2).
3. Give deep-readonly-by-default its own §H row, and specify whether it is viewpoint adaptation or
   literal-nesting-only (F3).
4. Add a fourth §A out-of-scope bullet for unbound method references, matching §K #30/§L Q7 (F4).
5. Add a flag-enum carve-out (a distinct declaration form, following Rust/C# precedent) before or
   alongside B19, with its own cost-table row (F5).
6. One sentence in §D/§B row 3 stating the optional-property composition rule for union writes (F6).

None of these require re-opening §C or §H's overall shape; all are additions or clarifications within
the plan's existing structure.

## 6. Confidence and unknowns

High confidence in F1, F2, F5, F7, F8 — each is backed by a compiler run I executed myself, with
witness diagnostics or runtime crashes, not inference from the studies' prior work alone. F1 in
particular I verified two independent ways (bare type parameter and mapped-type wrapper), both
crashing. Medium confidence in F3 and F4 — these are textual/specification gaps rather than compiler-
verified holes, since sound mode doesn't exist to compile against; my claim is about what the plan's
own words do and don't commit to, which is inherently a reading, though I believe a careful one. F6 is
low-severity by design (I could not construct a case where the natural reading is unsound, only
under-specified).

What I did not get to, given the size of the surface: `Array.isArray` narrowing specifically on
`readonly` (E6 table already proposes a fix; I did not independently re-derive it), Proxy/getter
interactions with narrowing invalidation (D2's "can reach" definition doesn't mention getters or
Proxies at all — worth a follow-up probe, not done here), and async/generator interleaving for throws
inference (G2-G5's rules read as self-consistent on paper but I did not build a probe for `for await`
or generator `.throw()` specifically). I would flag D2's silence on getters/Proxies as the single
highest-value follow-up if this council reconvenes: a getter can run arbitrary code on every read, which
means "can reach" needs to account for control transferred *by a read*, not only by a call — I did not
have time to construct and verify this before writing up.
