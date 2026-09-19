# Soundness review of the user's design (S1-S15) against plan v3.10

Reviewer angle: is each rule correct, and where does v3.10 agree, go
further, fall short, get it wrong, or say nothing.

## Method

Three compilers, same input file, `--noEmit --strict`:

- **TSC** — `node_modules/.bin/tsc` (this repo's own bundled `tsgo`,
  version 7.1.0-dev). Stands for "TypeScript today," no `--sound` flag.
- **PROTO** — `scratchpad/tsgo-sound`, the shipped `--sound` prototype
  named in the user's own gist ("Prototype status"). Run with `--sound`.
- **R5** — `scratchpad/reach/tsgo-r5`, the newest scratch build, the one
  spike-reach.md and spike-sixth.md measure. Run with `--sound` and:
  ```
  SOUND_OFF=structfallback,recheckfailures
  SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard,vf,tuparr,propinv,eoptorigin,eoptspread,arrreach
  ```
  This turns on every mechanism the two spike documents built: step 0
  (perf-arrid §5), the sixth relation, mutable-property invariance
  (`propinv`, Increment 2), and the three eOPT/array-reachability levers
  spike-reach.md adds. This is the closest a reviewer can get today to
  "v3.10 as designed," short of a fresh implementation.

All test files live under
`/tmp/claude-2020/…/scratchpad/soundness/`, one file per rule
(`s1.ts` … `s15.ts`, plus lettered variants for the sub-items). Exit
code 0 means "accepted"; non-zero means "rejected," with the compiler's
own diagnostic shown.

R5 is not the shipped prototype. Where R5 rejects a program PROTO still
accepts, that gap is real but expected — it is exactly the work the two
spikes describe as newly built. Where R5 *also* accepts an unsound
program, that is a live gap in the newest design, not a stale prototype
issue.

## Main table

| # | User's rule | Verified today | v3.10 status | Verdict | v4 recommendation |
|---|---|---|---|---|---|
| S1 | An assertion (`as`, `!`, `any`) must not manufacture a known type from an unknown value with no check. | `raw as string` (raw: unknown): TSC accepts, PROTO accepts, R5 accepts. | **v3.10 stricter, unbuilt.** §D.1 states a real rule ("no reverse direction" on the comparable relation, so `unknown` cannot be asserted down to `string` merely because `string` widens to `unknown`) and §D.3/§D.4 close `never`, `!`, `!:`. None of this fires in either scratch build yet. | Sound as stated. v3.10's design text is the correct fix; it is simply not the thing PROTO/R5 measure. | Ship §D.1/D.3/D.4 as designed; no change to the rule. |
| S2 | A two-sided type predicate (`x is T`) must be true only when the value is T, **and** false only when it is not. | `isSmallNumber` (`typeof x==="number" && x<10`) claimed `x is number`: TSC accepts, PROTO accepts, R5 accepts. | **v3.10 weaker.** §D.7 checks only that the **true** branch entails T. It never checks the false branch. See divergence (b). | User is right; v3.10's own §D.7 is an intentional partial fix, not a disagreement. | Ship one-sided predicate syntax (divergence (b)); keep §D.7 as the true-branch half of it. |
| S3 | Writable fields, arrays, and function-typed fields must be invariant, including through inheritance. | `Dog[]` into `Animal[]`: TSC accepts (unsound), PROTO rejects (`TS2322`), R5 rejects. | **Same rule, built.** §B.1 row 1 ("Array, mutable… element types identical") and §B.2.2 (R4). | Sound, and measured (§B.2.2, §K.1). | No change; keep R4. |
| S3 (inheritance clause) | "A derived type cannot remove a base type's write permission and still stand in for that base type." | See divergence (a): heritage-clause and class-inheritance witnesses (`s3c-heritage.ts`, `s3d-class.ts`) — **both rejected by R5 with `propinv`** (`TS2322`, "Type 'Derived' is not assignable to type 'Base'"). | **Same outcome, different mechanism.** §B.4's Kotlin rule permits the *declaration*; §B.1's separate property-invariance check (Increment 2) independently blocks the *value-level* widening whenever the two property types differ, which every real narrowing witness requires. | Sound in practice, for this witness. But the underlying general rule ("source must not be less writable than target, independent of type identity") is **not implemented** — see divergence (a) for the residual gap (same-type readonly widening). | Correct the rule text (below); do not assume §B.4 alone is the fix. |
| S4 | Methods, constructors, and callbacks must be checked contravariant-in, covariant-out; predicate assignment must preserve both branches. | `Handler.handle(dog:Dog)`: TSC accepts (unsound), PROTO rejects, R5 rejects. Predicate-only case (`s4b-predicate-only.ts`, `isOne` into `(x)=>x is number`): TSC accepts, PROTO accepts, R5 accepts. | **Method part: same rule, built** (§B.1 row 3, §B.2.1 synvar). **Predicate part: missing.** No section compares two predicate-returning function types for anything beyond ordinary covariant return comparison, which is exactly what lets `1`'s predicate widen into `number`'s. | Method check is sound. Predicate-assignment check is unsound in both TSC and every sound build — same root cause as S2/§D.7 (false branch never checked). | Fold predicate-assignment checking into the same true/false-branch machinery §D.7 needs for S2 (divergence (b)); it is one fix, not two. |
| S5 | You must not recover write permission by giving a value another (same-typed) declared type. | `{readonly name} → {name}` (same type, `string`, both sides): TSC accepts, PROTO accepts, **R5 with `propinv` still accepts**. | **v3.10 weaker than stated, confirmed by the design text itself.** §K.2 states `propertyRelatedTo`'s actual rule: "a non-readonly… property… requires the source property type to be identical, **unless** the source object is a fresh literal; `readonly` targets stay covariant" — this says nothing about a **readonly source** into a **mutable target** of the same type. Ledger row G10 maps the nearest fix to Phase 2's `Mutable<T>`-cast rule, which is scoped to a mapped-type `-readonly` operator, not a bare object-literal-typed declaration like the user's own example. | v3.10 is unsound here, exactly as the user's S5 claims, for the literal example given. This is a real, verified gap, not a difference of emphasis. | Extend §K.2's `propertyRelatedTo` rule: a non-fresh source whose property is `readonly` must not satisfy a non-readonly target property, **independent of** whether the underlying types are identical. Extend G10's Phase 2 fix to cover a bare object-literal-typed declaration, not only a mapped-type cast. |
| S6 | A narrowing must not survive an operation that can mutate the checked value. | `clear(person)` then `person.name.toUpperCase()`: TSC accepts (unsound, runtime `TypeError` confirmed), PROTO accepts, R5 accepts. | **Same rule, stricter, unbuilt.** §C.2's stability rule is *more* conservative than S6 asks for: it drops a mutable-property narrowing after **every** call, not only ones provably able to reach the object. §C.2's own witnesses (the `unrelated()` call, the generator-closure case) match S6 exactly. Neither scratch build implements it. | Sound as designed; not yet measured against either compiler under test. | Ship §C.2 as written; it already subsumes S6. |
| S7 | A shorter function type must not hide the original's optional/rest parameters. | `h("hello")` through `g: () => string = f` (f has a hidden `number` default): TSC accepts and misbehaves at runtime (confirmed: `h("hello")` calls `f("hello")`, `"hello".toFixed` does not exist — `TypeError`). PROTO accepts. R5 accepts. | **Missing.** No ledger row (G1-G29, M1-M80) names function-arity/default-parameter hiding. G19 is the opposite direction (extra arguments tolerated, e.g. `map(parseInt)`) and is explicitly out of scope; it does not cover this. | User is right; this is a real, verified runtime type violation with no coverage anywhere in v3.10. See divergence (c). | Add a new rule (divergence (c) gives the text); do not conflate with G19. |
| S8 | Checked indexing must reach iteration, destructuring, spread, and array holes from `new Array(n)`. | `new Array<number>(1)`, `for...of`, then `.toFixed()` on the possibly-missing element: TSC accepts (unsound with `noUncheckedIndexedAccess`, since it doesn't affect iteration), PROTO accepts, R5 accepts. | **Same rule, designed, unbuilt.** §C.5 retypes the length-only `Array(n)` overload as `(T \| undefined)[]` in the Tier A lib overlay, specifically to make every element read `T \| undefined` — this closes exactly the iteration case, once shipped. Neither scratch build carries the overlay yet. | Sound as designed. | Ship §C.5's lib-overlay retyping; confirm it reaches `for...of`, not only index reads. |
| S9 | A structural type usually means "at least these properties"; a later spread or read must account for extra, hidden ones. | `{name:"Ada", ...visible}` where `visible`'s static type hides a real `name:42`: TSC accepts (runtime corruption: `result.name` is `42`, not `"Ada"`), PROTO accepts, R5 accepts. | **v3.10 wrong (by its own admission).** §E.6 explicitly keeps width subtyping and `Object.keys(): string[]`; no exact-type mechanism exists. §E.1's `Spread<L,R>` is computed from the two **declared** key sets, which by construction cannot see a hidden property absent from R's type. | Unsound in both v3.10 and today's TypeScript; verified as a real runtime bug, not merely a type-precision complaint. | See divergence (d) for the corrected rule and its cost. |
| S10 | Spread is a shallow, left-to-right overwrite, never an intersection; absent vs. explicit-`undefined` on the right must differ. | `{...input, value:"hello"}` for `T extends {value:number}`, no cast: TSC accepts (unsound), PROTO rejects (`TS2322`), R5 rejects. | **Same rule, built and shipped since Phase 1** (§E.1, §E.2 — confirmed "already shipped as Phase 1 item 7," "closes #50559"). | Sound, measured (§E.2: "zero times across 38,229 lines," still kept for correctness). | No change. |
| S11 | Every overload's own promise must be checked against the implementation, not just the return union. | `convert(value: number\|string): number\|string { return 42 }`, called as `convert("hello")`: TSC accepts (runtime: `"hello".toUpperCase` called on `42`… `s.toUpperCase()` — confirmed `TypeError`), PROTO accepts, R5 accepts. | **v3.10 weaker, and admits it.** §F.8 (G16) adopts a "cheap partial mitigation": check the implementation's *unified* return type against the *union* of overload return types. `42` (number) is trivially inside `number \| string`, so this exact witness passes the mitigation unchanged — confirmed by the empirical result. | User's rule is sound; v3.10's partial mitigation is knowingly weaker, named "Section A.1's out-of-scope list for the part not covered." | See divergence (e) for the cost of closing this properly. |
| S12 | A stuck or too-deep recursive comparison must report failure, never assume compatibility. | `Chain<number> → Chain<string>`: TSC **already rejects** this simple case (`TS2322`), PROTO rejects, R5 rejects — this witness does not distinguish the designs. | **Partial.** v3.10's own two hard backstops (`TS2589` nesting limit, `TS2859` relation-count exhaustion) already report failure today, unrelated to sound mode. §A.3 Invariant 1 makes v3.10's *own new* variance mechanism (synvar) provably file-order-independent (least-fixed-point, not "restart from smallest symbol"). But the Relater's general recursive-comparison cycle-breaker (`maybeKeysSet`, an in-flight "assume related" placeholder used to terminate structural recursion) is untouched, inherited as-is from today's TypeScript, and is exactly what GH #44572 documents as order-dependent. | Sound for what v3.10 actually changed (synvar); the deeper, general-purpose recursion question the user's S12 and the cited issue raise is open in **both** designs. The user's own text already concedes this ("not a claim that TypeScript accepts it today"). | See divergence (f). |
| S13 | A discriminated union write must keep the tag and payload matching one variant. | `input.value = 42` on an unnarrowed `Value` union: TSC accepts (unsound), PROTO **rejects** with a dedicated diagnostic (`TS100070`, "Sound mode: type '42' cannot be written to property 'value' through a union type"), R5 rejects identically. | **Same rule, already shipped.** The union-write gate (§B.2, "uses a different, simpler mechanism… writes its intersection write-type onto the member symbol"). | Sound, built, measured in both compilers under test. | No change. |
| S14a | A generic function's return must match `T[K]` for every possible `K`, not the constraint's own property type. | `answer<K extends string>(key:K): Answers[K] { return "no" }`, called as `answer("yes")`: TSC accepts (runtime: a `"yes"`-typed slot holds `"no"`), PROTO accepts, R5 accepts. | **Missing** for the *return-position* case. §B.5 covers only *writes* through a generic receiver (`b.value = 42`), all four vectors — never a generic function's own return statement checked against `T[K]` pointwise. Ledger G1 → §B.5 is scoped to writes, confirmed by re-reading its four listed vectors, none of which is "return." | User is right; this is the GH #60700 case the gist itself cites, and it is genuinely absent from the appendix, not merely deferred. | Extend §B.5's mechanism (or add a sibling rule) to a generic function's return statement, checked against the unresolved `T[K]`, the same way argument/write sites already are. |
| S14b | An index-signature write must not weaken a more specific, named property. | `answers[key] = "no"` where `key: string`, `Answers = {yes:"yes"; [k:string]:string}`: TSC accepts (runtime: `answers.yes` now holds `"no"`, still typed `"yes"`), PROTO accepts, R5 accepts. | **Missing.** No ledger row addresses this (G12 is a different bundle — `keyof`/`Object.keys`/`for-in`/union-key write — and explicitly says union-key write is "already covered by the union-write gate," which is not this case). This is the GH #60703 case the gist cites, and it does not appear anywhere in the appendix. | User is right; see divergence (g) for the rule and why B.5's mechanism does not already generalize to it. | Add a dedicated rule: a bracket write through an index signature is checked against the union of every literal property's type that the key's static type could name, not only the index signature's own declared type. |
| S15 | A copy is safe to widen; a shared/aliased array is not, even if built the same way. | `shareAnimals(dogs: Dog[]): Animal[] { return dogs; }` vs. `copyAnimals` (builds a fresh array first): TSC accepts both (unsound on the second), PROTO rejects `shareAnimals` only, R5 rejects `shareAnimals` only. | **Same rule, built.** §B.1's fresh-array-literal exemption plus R4 give exactly this split for free — `copyAnimals` builds `Animal[]` directly, so no widening comparison against a `Dog[]` value ever happens; `shareAnimals` does, and R4 catches it. | Sound, measured. | No change. |
| App-1 | Force `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`; report conflicts. | — (design statement, not a program) | **Mostly same, one correction, one addition.** §D.8: `strict` forced (cost measured, small); `noUncheckedIndexedAccess` forced (§F.7, "no off switch"); `exactOptionalPropertyTypes` forced **but trust-boundary scoped** (§F.6) — a real refinement the gist does not mention, needed because unscoped forcing was "the single largest source of noise" (61% of dogfood diagnostics). §D.8 also names two options the gist doesn't mention and that must specifically **not** be forced: `checkJs` and `skipLibCheck`, both measured to cause real, unfixable damage if forced. | v3.10 stricter/more precise here — this is exactly the kind of measurement the gist's own "prototype status" section says is still needed. | Adopt §D.8's scoped `exactOptionalPropertyTypes` and its two do-not-force findings; they are evidence-based corrections, not disagreements. |
| App-2 | ".d.ts target must not weaken the rules." | See divergence (h). | **v3.10 weaker, deliberately, and says so.** §A.2's `declared` tier gives "standard (non-sound) rules on both sides" for any ordinary `.d.ts`, including a project's own hand-written one (§F.6's preact finding: exempt by trust tier, "never by file extension"). | Deliberate, named tradeoff, not a silent gap — but it is a real weakening of the plain rule as stated. See divergence (h) for which parts of it are actually achievable. | State the tradeoff in the user-facing rule text itself, so "must not weaken" is read as "must not weaken **for a `checked`- or `attested`-tier target**," not literally every `.d.ts`. |
| App-3 | Keep mode-dependent facts out of shared binder results; cache keys include mode and library assumptions. | — | **Same rule, and it is the plan's own central lesson.** §A.3 Invariant 1 (purity) is v3.10's name for exactly this requirement, motivated by two measured, real bugs (`c.currentNode` gating, load-order-dependent conditional-type caching) the user's design predicts in the abstract. | Sound, and v3.10's own history (§0, §A.3) is the evidence the user's instinct here was necessary, not merely cautious. | No change; cite §A.3 as the worked proof. |
| App-4 | Five build steps, ending with "test combinations and real projects." | — | **Same shape, more detail.** §K (Phase 1'/Increment 2/Phase 2/Phase 3) is a finer-grained version of the same five steps, with measured entry/exit criteria per phase (§0's own five-item punch list) instead of a flat list. | Consistent; v3.10 is the elaborated version of the same plan. | No change. |

## Settled divergences

### (a) S3's inheritance rule vs. v3.10's Kotlin rule

**Witnesses built:** `s3b-kotlin.ts` (two unrelated type aliases, no
heritage clause), `s3c-heritage.ts` (`interface Derived extends Base`),
`s3d-class.ts` (`class DerivedC extends BaseC`). All three: base
`{x: Animal}` mutable, derived `{readonly x: Dog}`; write a `Cat` through
the base-typed reference, read `.bark()` through the derived-typed one.

**Result, R5 with `propinv`:** all three rejected, at the widening
assignment (`const b: Base = d;` / `const bRef: BaseC = dInst;`), with
`TS2322`. Without `propinv`, all three are accepted (matching PROTO and
TSC).

**Why this is not the divergence the question expects.** §B.4's Kotlin
rule governs whether the *declaration* `interface Derived extends Base
{ readonly x: Dog }` is legal — it is, in both today's TypeScript and
v3.10, and correctly so (narrowing a property's type while adding
`readonly` is a standard, safe covariant move on its own). The actual
protection against the Animal/Dog/Cat witness comes from a *different*
mechanism: §B.1's mutable-property invariance (Increment 2, `propinv`),
applied at the **value-flow site** (the assignment, argument, or return),
never at the heritage clause. Because the witness requires the derived
type to be *narrower* (`Dog` vs. `Animal`), invariance's own "source
type must be identical to target type" test already rejects the
widening — coincidentally, on type-identity grounds, not on a
write-permission check.

**Where the real gap is.** Strip the type-narrowing away and keep only
the write-permission change: `s5.ts`, `{readonly name: string} →
{name: string}` — the same `string` type on both sides. This is
accepted by R5 **even with `propinv` on**. §K.2's own rule text confirms
why: `propertyRelatedTo`'s sound comparison requires the source type to
be *identical*, and separately says "`readonly` targets stay covariant"
— it says nothing about a `readonly` **source** into a mutable
**target**. The mechanism that incidentally blocks the Animal/Dog/Cat
witness (type mismatch) does not generalize to same-type readonly
recovery, which is S5's literal example.

**Corrected rule (folds S3's inheritance clause into S5, since they are
one mechanism, not two):** *A property comparison at a value-flow site
must require the source property to be at least as writable as the
target — a `readonly` (or getter-only) source must never satisfy a
mutable target, regardless of whether the underlying value types are
identical — in addition to, not instead of, requiring the value types
to be identical when the target is mutable and the source is not a
fresh literal.* This is a one-line strengthening of the rule §K.2
already states; it is not a new mechanism, and G10's Phase 2 fix should
be widened to match (see the main table).

### (b) S2/S4's two-sided predicates vs. §D.7's true-branch-only check

**§D.7, read closely, checks one thing:** "at every `return true`
(and at guard fall-through for the `else` branch, and at every
`throw`-free fall-through for `asserts x is T`), the parameter's
narrowed type… must be assignable to the guard's declared predicate
type." Every listed check point is a way of saying "the function
returns/asserts true"; none of them is "the function returns false."
The false branch's own claim — *false implies not-T* — is never
verified anywhere in §D.7's text.

**False-branch witness, `isSmallNumber`:** `isSmallNumber(20)` returns
`false`. §D.7's own true-branch check, applied to `isNumber` (`return
typeof x === "number"`), passes fine (the true-branch narrows `x` to
exactly `number`). Applying the *same mechanism*, symmetrically, to the
false branch of `isSmallNumber`'s conjunction (`!(typeof x === "number"
&& x < 10)`) does not narrow `x` at all under ordinary control-flow
narrowing — a failed conjunction over two different failure modes
narrows to nothing more specific than the original type. So a naive
symmetric check would correctly flag `isSmallNumber` as unsafe on the
false side — but it would *also* flag `isNumber` as unsafe on the false
side, because narrowing the false branch of `typeof x === "number"` when
`x: unknown` **also** produces no narrower type: TypeScript's negative
narrowing works by eliminating members from a union, and `unknown` has
no enumerable members to eliminate from.

**Conclusion: the false branch is not staticaly checkable in general**,
for exactly the parameter type (`unknown`) every validating type guard
actually uses. It is checkable only for the small set of primitive
forms (`typeof`, `instanceof`, discriminant-literal equality against a
**union**, not `unknown`) where the checker already tracks a genuine
negative type. Outside that set, no annotation-free mechanism can prove
"false implies not-T" without a type system with negation types, which
this plan does not otherwise need.

**This is exactly why the gist's own text asks for one-sided predicate
syntax ("give it a one-sided predicate that narrows only on true").**
It is not a stylistic alternative to a stricter check — it is the only
way to keep two-sided predicate syntax's convenience for the common,
sound case (`isNumber`) without either (1) rejecting every `unknown`-
parameterized predicate outright, or (2) silently keeping today's
unsound two-sided semantics. The cheapest cooperative form: keep §D.7's
existing true-branch check for `x is T`, and add a **one-sided**
predicate form (syntax still open, as the gist says) that makes no
false-branch claim at all, so nothing needs proving there. S4's
predicate-assignment case (`isOne` into `(x)=>x is number`) is the same
gap wearing a different hat — a two-sided predicate's *type* is being
treated as covariant in its narrowed member (`1 <: number`, so the
assignment looks safe), when the actual unsoundness is in the discarded
false-branch guarantee, not in the true-branch type. One fix (one-sided
syntax plus a same-signature predicate-assignment rule) closes both.

### (c) S7's hidden-parameter hole

**Verified today:** `s7.ts` compiles clean under TSC, PROTO, and R5.
Traced by hand: `f = (n: number = 1) => n.toFixed()`; `g: () => string =
f` (TypeScript widens the *type* to hide the parameter, keeping the same
*function value*); `h: (s: string) => string = g` (accepted, since `g`'s
type promises no parameters); `h("hello")` actually calls `f("hello")`
at runtime, `"hello".toFixed` is called, and — confirmed with `node
--experimental-strip-types` on the erased program — throws `TypeError:
"hello".toFixed is not a function`.

**v3.10 coverage:** none. No ledger row (checked G1-G29, M1-M80, and the
`ts-features-soundness.md` F1-F91 cross-reference by name) addresses
function-arity or default-parameter hiding. G19 is the mirror-image,
already-accepted case (extra arguments tolerated) and is explicitly
scoped out as "not a soundness violation." This is a genuine hole in
the ledger, not a deferred item.

**Where the unsoundness actually enters.** Two widenings happen in the
example, and only one of them is the problem:

1. `g: () => string = f` — widening away a parameter *with a default*.
   This is sound **on its own**: nothing calls `g` with an argument, so
   `f`'s default always supplies the number. The type is honest about
   what `g` itself promises to receive (nothing) even though the
   underlying value can accept more.
2. `h: (s: string) => string = g` — lengthening `g`'s type to accept an
   argument `g`'s own declared type says it takes zero of. This is the
   actual defect: `h` is typed as if it always ignores the value it is
   given, but `g`'s *provenance* (that it is really `f`, which uses its
   argument) is invisible once `g`'s type discarded the parameter.

**Proposed rule, and its cheapest cooperative form:** step 1
(`g = f`) needs no restriction — hiding a parameter that has a default
is always safe for the narrower type itself. Step 2 (`h = g`) is what
must be rejected: **a function type may not be lengthened (given more
parameters than it currently declares) unless the value assigned is a
fresh function literal that the checker can see ignores the extra
parameter.** `safe: (s: string) => string = () => f();` is accepted
under this rule because the literal `() => f()` is visibly a zero-
argument closure — the extra parameter position is filled with nothing,
by inspection, not by trusting a type that has already forgotten what
it hides. `h: (s:string)=>string = g` is rejected because `g` is not a
fresh literal; its provenance (and therefore its real arity) is opaque
at the point of the second assignment. This mirrors the fresh-literal
exemption §B.3 already uses for arrays and objects — the same
mechanism, applied to function arity instead of mutability.

### (d) S9's hidden-property spread

**Verified:** `s9.ts` — `const visible: {id:number} = {id:1, name:42};
const result = {name:"Ada", ...visible}; result.name.toUpperCase();`
compiles clean under TSC, PROTO, and R5. Traced: JavaScript's spread
copies the object's *actual* own enumerable properties, including the
hidden `name: 42`, so `result.name` is `42` at runtime; calling
`.toUpperCase()` on it throws, confirmed with the erased program.

**v3.10's own position, stated plainly in §E.6:** "width subtyping
stays; `Object.keys` stays `string[]`" — v3.10 deliberately keeps
structural width subtyping and takes no exact-types mechanism. §E.1's
`Spread<L,R>` algorithm is computed from the two operands' **declared**
key sets; it has no way to know `visible` hides a `name` property,
because `visible`'s type genuinely does not mention one. This is not an
oversight in an otherwise-covering mechanism — the mechanism is
structurally blind to this case by the same design choice that makes
width subtyping useful at all.

**Proposed rule:** *A property of an earlier spread operand becomes
`unknown` in the result — not simply "kept as the left value" — whenever
a later operand's static type is inexact (an ordinary structural type,
not a fresh object literal and not a type explicitly declared exact),
because a later inexact operand might carry that property at runtime
with no trace in its type.* Concretely, in `{name: "Ada", ...visible}`,
since `visible`'s type `{id: number}` does not rule out a `name`
property, `result.name`'s type becomes `string | unknown` (i.e.
`unknown`), forcing the author to check it before use — closing the
runtime crash by making its type honest, not by trying to detect the
hidden property statically (which is impossible without an exact type
on `visible`).

**Cost, qualitatively.** This is the sharpest, most disruptive rule in
the whole review. `{...options, count: 0}`-style "spread known defaults
over an arbitrary options bag" is one of the most common idioms in
real TypeScript, and under this rule, **every** property the left side
contributes becomes `unknown` unless the right side is a fresh literal
or explicitly exact — because almost no real function parameter or
`.d.ts`-declared type is exact today. This would either force pervasive
exact-type annotations at every spread's boundary (a large, ecosystem-
facing authoring cost with no mechanical fix, unlike the codemods v3.10
uses elsewhere) or force the rule to apply only at trust boundaries
where the risk is concentrated (a sound-compiled operand exempted, an
unchecked/`.d.ts` operand not) — the latter is the realistic version,
and it is not designed anywhere in v3.10 today.

### (e) S11's per-overload check vs. §F.8's partial mitigation

**Verified:** `s11.ts` — `convert(value: number): number;
convert(value: string): string;` implemented as `return 42;`. TSC
accepts; PROTO accepts; R5 accepts. `convert("hello")` is statically
typed `string`; at runtime it is `42`; calling `.toUpperCase()` on it
throws, confirmed with the erased program.

**§F.8's own mitigation, and why it cannot catch this witness.** The
adopted fix checks that the implementation's *unified inferred return
type* is assignable to the *union* of every overload's declared return
type. The implementation here infers `number` (from `return 42`), and
`number` is trivially a member of `number | string`. The mitigation
passes by construction — this is not a bug in an incomplete
implementation, it is the designed limit of a check that only ever
looks at the union, exactly as the user's own S11 text warns
("Matching the combined return union is not enough").

**What "check the implementation once per overload" costs.** Per-
overload checking means: for each declared overload signature, re-check
the shared implementation body as if it had *that* signature's specific
parameter and return type — i.e., verify that every code path reachable
when the parameter is `string` returns something typed `string`, not
merely something in `number | string`. This needs flow-sensitive
analysis keyed to which *narrowed* parameter type reached which
*return* statement inside one shared function body — effectively
running the body's control-flow analysis once per overload instead of
once total. §F.8 names this cost directly ("full per-branch soundness
needs flow-sensitive checking… judged too expensive to build here") and
cites Microsoft's own permanent "Design Limitation" #47939 as
independent confirmation that the general case is expensive enough to
have been declared out of scope upstream. The realistic middle ground
this review recommends: keep the union check as a cheap first pass
(catches wrong-shape implementations early), and add the full per-
overload re-check only behind a slower, opt-in tier, rather than
promising it unconditionally.

### (f) S12's "report failure, not assumption" vs. today's recursion limits

**What already reports failure, unrelated to sound mode.** TypeScript's
existing `TS2589` (100-level nesting limit) and `TS2859` (relation-count
exhaustion) are hard backstops that produce a diagnostic, not a silent
"assume related" answer, when a structural comparison gets too deep or
too expensive. v3.10's own §A.3 Invariant 2 explicitly gates every new
sound-mode rule on **not introducing new instances of either** versus
the same project's unsound baseline (§0's "primary gate"), and
`zod-openapi` is v3.10's own named, permanent exception precisely
because, under the sixth relation, it either times out at 300 seconds
(treated as a build failure) or converts capacity diagnostics from 4 to
65 (§B.2.2, §K.1) — always a reported failure, never a silent
downgrade to "assume compatible." On this specific, narrow point,
v3.10's discipline already matches S12's intent.

**What `isDeeplyNestedType`'s "Maybe" result actually does, and why it
is a different mechanism from the hard limits.** Recursive/co-recursive
type comparisons (the `Chain<T>` shape) need a cycle-breaker to
terminate at all: `r.maybeKeysSet` (§B.2's own description) is an
in-flight "assume related" placeholder used while a comparison is still
walking a type pair it has already started comparing one level up. This
is not a capacity limit — it fires long before any budget is exhausted,
on every ordinary recursive type, and it is how TypeScript decides
"probably fine, keep walking" rather than looping forever. It is
**not** a failure-report mechanism; it silently returns an optimistic
answer for the in-flight pair, and the outer comparison's own remaining
structure is what (usually) corrects a wrong optimistic guess before
the final verdict is returned. GH #44572 (cited by the gist) is exactly
the case where that correction does not happen and the optimistic guess
survives to the final answer, with the outcome depending on which
comparison happened to run first and populate the cache.

**Does v3.10's purity invariant cover this?** Only partially, and only
for a different mechanism. §A.3 Invariant 1 (purity) and its
least-fixed-point fix are stated for **synvar**, the new syntactic
*declared-variance* computation v3.10 adds (Section B.2.1) — proven,
by the file-order permutation test, to give the same answer regardless
of which symbol in a mutually-recursive cycle is visited first. This is
a real, measured, order-independence guarantee, but it is a guarantee
about *one new mechanism* (computing a type parameter's variance from
its declaration), not about the Relater's general-purpose recursive
*type-comparison* algorithm (`maybeKeysSet`) that GH #44572 and the
user's S12 witness are actually about. v3.10 never claims otherwise —
Section 0's own status list does not include general recursion
order-independence as closed, and the simple `Chain<number>` vs.
`Chain<string>` witness this review tested is already correctly
rejected by plain TypeScript today, so it does not exercise the actual
gap.

**What changes, if anything.** Nothing in v3.10 needs correcting on the
letter of S12 — its own hard backstops already report failure, and its
own new mechanism is already provably order-independent. What is
missing, in **both** the user's design and v3.10, is a fix for the
Relater's pre-existing, general recursive-comparison cycle-breaker; the
user's own text already flags this as an open issue, citing the same
GH #44572, not as a solved requirement. This should stay flagged as
open in v4, not claimed as closed by either citing the hard limits or
citing synvar's own, narrower guarantee.

### (g) S14's index-signature write

**Verified:** `s14b-index-write.ts` — `answers[key] = "no"` where
`key: string` and `Answers = {yes: "yes"; [k: string]: string}` —
compiles clean under TSC, PROTO, and R5. `answers.yes` is statically
typed `"yes"` but, after the write, actually holds `"no"` at runtime;
this is the direct GH #60703 case the gist cites by link.

**v3.10 coverage: none, and this is distinct from the nearby covered
case.** §B.5 (ledger G1) covers writing through a **generic** receiver
(`function corrupt<T extends Box>(b: T) { b.value = 42 }`), checked
against the unresolved `T["value"]`. That is a different shape: there,
the danger is that the constraint's declared type says less than a
*specific* `T` actually holds. Here, `Answers` is a concrete, non-
generic type, fully known at the write site — the danger is that a
**widened key** (`key: string`, not the literal `"yes"`) lets a write
through the index signature silently reach a more specific, named
property the index signature's own declared type does not adequately
describe. G12's bundle explicitly disclaims covering this ("union-key
write already covered by the union-write gate" — a different mechanism,
for tagged unions, not for this). No other ledger row names it.

**Corrected rule:** *A bracket write `obj[key] = v` is checked not only
against the index signature's declared value type, but against the
union of every named property's type that `key`'s static type could
possibly select* — here, `key: string` could select `"yes"`, so the
write must be checked against `"yes" | string` (i.e., against `"yes"`
as well as `string`), and `"no"` is not assignable to `"yes"`, so the
write is correctly rejected. When `key`'s static type is narrowed to a
literal that does not include any named property (`key: "other"`, say),
the check reduces to the plain index-signature type and nothing is
lost. This is the write-side mirror of what §B.5 already does for
reads/writes through a generic `T[K]`; it needs its own call site
because `Answers` here carries no type parameter for §B.5's existing
mechanism to key on.

### (h) ".d.ts must not weaken the rules" vs. the trust-tier exemption

**What each rule actually accepts and rejects, concretely.**

| Flow | User's rule (literal reading) | v3.10 (`declared` tier, §A.2/§B.1 last row) |
|---|---|---|
| `Dog[]` into a lib `take(xs: Animal[])`, `.d.ts`, unmarked | **Reject** unless the lib's declaration is `readonly Animal[]`, or the lib is `checked`/`attested` | **Accept**, "library's own unchanged rule" — explicitly named as the shipped, intended behavior (§B.2's own accept-program 34) |
| `{x: undefined}` into a lib `x?: number`, `.d.ts`, unmarked | **Reject** unless the lib's declaration says `x?: number \| undefined` | **Accept** — §F.6's own worked example (`knex`'s `order?: string`) |

**Which is sound.** The user's rule is the more sound one, in the
narrow sense that it never accepts an operation whose safety it cannot
verify. Both witnesses are real, unfixed holes in v3.10 — named,
not hidden: §A.1's own scope statement lists "a `.d.ts` that lies about
its own JS" as permanently out of scope, and the `Dog[]`-array case is
exactly the aliasing hazard S3 exists to close, simply reopened at the
consumer/library boundary. v3.10 does not dispute this; it calls the
whole class of problem a "trust boundary," lists it, and moves on by
design (§A.1: "except at a declared, listed trust boundary").

**Which is realistic.** v3.10's exemption is what makes `--sound`
usable on an ordinary project at all. §A.2's own measurement — a
typical application loads 21-37 distinct dependency packages, almost
none of which will ever be recompiled under `--sound` or hand-attested
— means the user's literal rule, applied to every unmarked `.d.ts`
target, would reject the overwhelming majority of real calls into real
dependencies on day one, with no mechanical fix available (unlike the
codemods v3.10 uses for its own, in-project cost). The user's own text
is not actually as absolute as "must not weaken the rules" reads in
isolation — the same document's "What sound means" section says "That
promise depends on external code following its declared types and
mutation rules. A `.d.ts` file is an assumption about an implementation,
not proof of it. The compiler must list those assumptions," which is
functionally v3.10's own trust-tier idea, just without the tier names.

**What the user's version needs from libraries, made concrete.**
"Compatible types and mutation descriptions" is, read this way, an
underspecified restatement of v3.10's own Tier B lib overlay (§D.5,
§B.6): a maintained, substituting declaration file that adds `readonly`
to parameters the real implementation never mutates, and marks optional
fields' explicit-`undefined`-acceptance honestly. v3.10 already commits
to building exactly this, but scoped narrowly (named stdlib generics —
`Map`, `Set`, `Record` — plus a short, explicit list of `Object.*`
signature fixes), not universally across every loaded dependency's
every array- or callback-typed parameter, because the latter has no
bounded authoring cost. The corrected statement for v4: ".d.ts targets
weaken the rules by default, and this is a named, listed trust
boundary, not a silent one; a library earns the unweakened rules back
by shipping a `checked`, `attested`, or Tier-B-overlaid declaration,
not merely by living in a `.ts`-adjacent file."

### (i) Two scope decisions, noted rather than argued

- **Checked exceptions.** The user's design explicitly drops them
  ("This proposal doesn't add checked exceptions… Authors can write
  explicit validation functions"). v3.10 Section H commits real,
  substantial machinery to typed `throws T`, throws-polymorphism, and a
  second `Promise<T,E>` type parameter, scheduled as Phase 3. Section H
  is also the one part of v3.10 with **zero** dogfood measurement in
  this document's own nine-round history (§0: "Section H stays outside
  this claim entirely… pure design text with no dogfood measurement").
  Neither position is unsound; this is a scope choice, and v3.10's own
  text does not claim otherwise. If v4 follows the user's design, Section
  H's entire Phase 3 track drops out with it — a real simplification,
  not a loss, given it is the plan's own admittedly least-verified part.
- **Methods readonly by default.** The user's S4 leaves this undecided
  ("Whether methods become readonly by default is undecided"). v3.10
  §B.1 row 3 already decides it: method-syntax members are non-writable
  (`TS2540` on assignment), unconditionally. This review finds no
  soundness objection to v3.10's decision — a method's own contravariant/
  covariant checking already gives it the exemption from invariance
  that being non-writable earns (§B.1's own stated reasoning), and no
  witness in this review or in the ledger contradicts it. Recommend v4
  simply adopt v3.10's decision and close the question.

## Unsound or incomplete in the user's design itself

Read adversarially, three of the gist's own examples do not hold up as
written, independent of anything v3.10 does or does not do:

1. **S14a's own example cannot be expressed as written.** `function
   answer<K extends string>(key: K): Answers[K] { return "no"; }` —
   for an unconstrained `K extends string`, `Answers[K]` resolves
   structurally to (the widening of) `"yes" | string`, i.e. `string`,
   for *any* `K` the checker cannot pin to the literal `"yes"` ahead of
   time. The function's own declared return type, as written, does not
   actually promise "`\"yes\"` when `K` is `\"yes\"`" — it promises
   `string` for every `K`, and `"no"` satisfies that. The witness the
   gist wants (a per-instantiation, dependent return type) requires a
   **conditional** return type (`K extends "yes" ? "yes" : string`),
   which the example does not use. As written, the example is not
   actually demonstrating a hole a "sound" checker could close without
   also requiring the author to write a different, more precise
   signature — a gap in the example, not in the rule it is trying to
   illustrate. **Fix for v4's own worked example:** write the return
   type as the conditional form, or drop the "K extends string" generic
   entirely and demonstrate the point with a concrete `K` union instead.
2. **S5's "you shouldn't recover write permission by giving an object
   another type" states a real requirement but ships no mechanism**,
   unlike every other S-point, which at least sketches "apply this
   through X, Y, Z." As divergence (a) shows, the mechanism needed
   (reject a readonly-typed source into a mutable-typed target of
   identical value type) is a real, separate rule from ordinary
   property-type invariance, and the gist's own text ("Apply this
   through inheritance, mapped types, and generics") reads as if
   invariance alone already covers it, when the empirical evidence
   (§K.2's own rule text, and R5's own behavior with `propinv` on)
   shows it does not. This should be stated as its own explicit rule in
   v4, not folded silently into S3's "make writable types invariant."
3. **S8's "start with conservative read types" advice conflicts with
   its own stated escape ("a dense-array type could avoid these
   checks").** The gist offers no rule for when an operation is allowed
   to treat an array as dense (no holes) versus when it must assume
   holes — e.g. after `.filter()`, `.map()` on a dense source, or a
   literal with no elisions, the result is provably dense, but nothing
   in S8 says how a "dense" fact should propagate, only that a
   hypothetical "dense-array type" would need "every operation on it…
   to preserve the absence of holes." Without at least the propagation
   rule for the literal/filter/map cases, every array in the language
   degrades to the fully conservative `T | undefined` element type
   everywhere, including freshly-built literals with no possible holes
   at all (`[1, 2, 3]`) — a real usability cost the gist names as a
   possible future direction but does not resolve, and should not be
   left open into v4 without at least the literal-array baseline case
   (no holes possible, by syntax) settled.

## References

- User's design: `.workplace/docs/user-design-gist.md`
- Plan under comparison: `.workplace/docs/sound-plan-v3.md` (v3.10, 6028 lines)
- Spikes read for build/switch provenance: `spike-reach.md`, `spike-sixth.md`
  (session scratchpad)
- Probe files, harness, and raw compiler output: `scratchpad/soundness/`
  under this session's scratchpad (`run.sh`, `s1.ts`…`s15.ts` and lettered
  variants; every result in the main table and in divergences (a)-(i) is
  reproducible by re-running `run.sh <file>`)
- GH issues cited by the gist and checked directly against this review's
  findings: #57436 (predicates, S2/S4), #51336 (mutation, S3), #57783
  (methods, S4), #58296 (readonly, S5), #9998 (effects, S6), #13043
  (arity, S7 — confirmed uncovered, divergence (c)), #42622/#39560
  (sparse arrays, S8), #12936 (exact types, S9), #10727/#50559 (spread,
  S10), #13225/#13235 (overloads, S11), #44572 (recursion, S12 —
  confirmed open in both designs, divergence (f)), #33911 (union writes,
  S13 — confirmed closed in both scratch builds), #60700 (generic
  return, S14a — confirmed uncovered), #60703 (index-signature writes,
  S14b — confirmed uncovered, divergence (g))
