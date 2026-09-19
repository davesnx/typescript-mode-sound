# Research: HM-style inference for a sound TypeScript mode

Scope: literature research to support a new `sound` compiler mode, stricter
than `strict`, implemented in Go inside `tsc/`. Records, interfaces, classes,
and enums become nominal. Goal: recommend one concrete algorithm.

## Summary

- Use a **Simple-sub / MLstruct-style algebraic-subtyping core**: type
  variables carry polarity-tagged upper/lower bounds, not plain unification.
  This is the only line of work that gives principal types with unions,
  intersections, and literals in a tractable, implementable form.
- Make **interfaces, classes, and enums nominal type constructors**, not row
  types. Row polymorphism (Rémy, PureScript, Elm) is a structural mechanism;
  it solves the wrong problem here. Nominal identity comes from declared type
  constructors with declared-site variance, the OCaml/Java/Kotlin way. Safe
  TypeScript already formalized nominal interfaces alongside structural ones
  ([POPL 2015](https://goto.ucsd.edu/~pvekris/docs/safets.pdf)) — this split
  is not a novel risk, it has one real precedent in a TS-shaped system.
- Use **Rémy/OCaml-style levels** for let-generalization, gated by a
  **relaxed value restriction** adapted to JS mutability (arrays, object
  literals, `let`).
- Use **isorecursive** nominal types (the declaration itself is the
  fold/unfold boundary). Equirecursive unification is not needed once records
  are nominal.
- Treat **enums and discriminated unions as closed nominal sum types** with
  mandatory exhaustiveness checking, the SML/OCaml/Haskell way.
- Keep TypeScript's existing **control-flow narrowing** as a separate pass on
  top of the type system; do not fold narrowing into constraint solving.
- `any` stops being a silent top-and-bottom type. It becomes an explicit,
  visible **gradual-typing boundary**, adopted per file/module via a
  Sorbet-style strictness sigil for incremental rollout, not a wildcard that
  unifies with everything. Runtime cast/contract insertion (Safe TypeScript,
  Typed Racket) is deliberately **not** adopted for the first prototype:
  Typed Racket's own measurement found deep-contract boundaries cost a mean
  of over 30x and worst case over 100x
  ([Takikawa et al., POPL 2016, "Is Sound Gradual Typing
  Dead?"](https://www2.ccs.neu.edu/racket/pubs/popl16-tfgnvf.pdf)), and even
  Safe TypeScript's cheaper, differential-tagging approach still cost ~15%
  on real code. A static-only, tracked boundary is the pragmatic start.
- Full dependent/refinement typing (F*, Liquid Haskell) is out of scope: too
  heavy for a compiler that must stay fast and largely automatic.

---

## 1. HM core: Algorithm W vs J, levels, value restriction, recursive types

**Algorithm W vs J vs M.** Algorithm W (Hindley, Milner) is the classic
bottom-up algorithm: unification variables stand for unknown types, and
substitution happens eagerly on each step. Algorithm J is structurally
similar but assigns a fresh type variable to every AST node and unifies it
with the expected type as it goes, which maps more directly onto an
imperative implementation with mutable unification variables (union-find
style) — this is the version most real compilers implement, including OCaml's
type checker. Algorithm M is a top-down variant that fails faster on
ill-typed programs but is less commonly used. W, J, and M are deterministic
instances of the same underlying HM type system, not different type systems
([Heeren, "Generalizing Hindley-Milner Type Inference Algorithms"](https://webdoc.sub.gwdg.de/ebook/serien/ah/UU-CS/2002-031.pdf);
[Bernstein, "Damas-Hindley-Milner inference two ways"](https://bernsteinbear.com/blog/type-inference/)).
Recommendation: implement Algorithm J with mutable, union-find-backed type
variables — it is what OCaml, Go implementers, and Simple-sub itself use, and
it is a natural match for a Go compiler that already favors mutation over
persistent data structures.

**Level-based generalization.** Naive HM generalizes a `let`-bound
expression's type by scanning the entire type environment for free type
variables, which is slow. Rémy's method (1988) tags every type variable with
an integer **level** equal to the let-nesting depth at which it was created.
Generalization at the end of a `let` simply generalizes every variable whose
level is deeper than the enclosing scope, with no environment scan. This is
the algorithm OCaml's compiler uses today, and it composes cleanly with
catching locally-scoped types that would otherwise escape
([Kiselyov, "Efficient and Insightful Generalization"](https://okmij.org/ftp/ML/generalization.html)).
Simple-sub reuses the same level mechanism, adding an `extrude` step that
creates a conservative approximation when a variable from a deeper level
would otherwise escape into a shallower one
([Parreaux, "the Simple Essence of Algebraic Subtyping" blog](https://lptk.github.io/programming/2020/03/26/demystifying-mlsub.html)).
This is directly reusable in a subtyping-based sound mode.

**Value restriction and JS mutability.** ML-family languages restrict
generalization of `let`-bound expressions to syntactic values, because
polymorphic references break type safety: a `ref` cell (or a mutable array)
of an unconstrained polymorphic type variable lets a value of one
instantiation type leak out as another
([mlton.org, ValueRestriction](http://mlton.org/ValueRestriction)). OCaml
relaxed this in 2004: an expression that is not a syntactic value can still
be generalized if every type parameter of its inferred type occurs only
covariantly, or only contravariantly, never both — the **relaxed value
restriction**
([Garrigue, "Relaxing the Value Restriction"](https://caml.inria.fr/pub/papers/garrigue-value_restriction-fiwflp04.pdf)).
This matters directly for JS: patterns like `let x = { data: [] }` or
`let box = makeBox()` are pervasive, and a naive value restriction would make
them monomorphic and annoying. The relaxed rule, phrased in terms of
polarity, is exactly what a Simple-sub-style bounds-based solver already
computes — polarity is a first-class concept in that system, so implementing
the relaxed value restriction is nearly free once biunification is in place.
JS's mutable arrays and objects still need an **invariant** treatment at the
point of mutation (see §6, array covariance) independent of the value
restriction, which governs generalization, not element variance.

**Occurs check and recursive types.** The occurs check (rejecting `α = α →
β`) is standard and unavoidable for termination of unification. TypeScript
already has recursive type aliases and interfaces
([Joshtronic, "Recursive types and interfaces in TypeScript"](https://joshtronic.com/2020/04/19/recursive-types-and-interfaces-in-typescript/)).
The literature distinguishes **isorecursive** types (recursion is opened and
closed by explicit, or implicit-but-named, fold/unfold points — the type
`μα.τ` is isomorphic, not equal, to its unrolling) from **equirecursive**
types (a recursive type is definitionally equal to its unrolling, with no
term-level marker). Equirecursive types add real complexity to both
type-checking and inference algorithms compared to isorecursive types
([arXiv:2010.10859, "On the Semantic Expressiveness of Iso- and
Equi-Recursive Types"](https://arxiv.org/pdf/2010.10859); [arXiv:1202.2486,
"Subtyping for F-Bounded Quantifiers and Equirecursive
Types"](https://arxiv.org/pdf/1202.2486)). Because sound mode makes
interfaces, classes, and enums nominal, each such declaration already gives a
named binder for recursion — the declaration itself is the fold/unfold point.
This makes the isorecursive treatment nearly free: a nominal type constructor
occurring inside its own definition just refers to itself by name; no
equirecursive unification of infinite trees is needed. Simple-sub /
MLstruct's own equirecursive machinery (`μα.τ` synthesized during type
simplification, see §2) is reserved for structural pieces (e.g. inferred
function/union shapes), not for user-declared nominal types.

## 2. HM with subtyping: MLsub, Simple-sub, MLstruct, LTI

TypeScript needs unions, literal types, and some parameter/return
subsumption. Plain HM unification cannot express any of that; it only ever
proves two types *equal*. Four bodies of work are relevant, in increasing
order of practical fit:

**MLsub / algebraic subtyping** (Dolan & Mycroft). Extends HM with
subtyping while preserving *principal types* (every expression still has one
most-general type) by restricting where unions and intersections can appear:
unions only in **positive** (output) position, intersections only in
**negative** (input) position — the **polar types** discipline. Unification
is replaced by **biunification**, which produces bounds on type variables
instead of solving them to a single answer
([Dolan's PhD thesis, "Algebraic Subtyping"](https://www.cs.tufts.edu/~nr/cs257/archive/stephen-dolan/thesis.pdf);
[Dolan & Mycroft, "Polymorphism, Subtyping, and Type Inference in
MLsub"](https://www.researchgate.net/publication/316898428_Polymorphism_subtyping_and_type_inference_in_MLsub)).
MLsub's own presentation is mathematically dense (bisubstitution, lattice
theory), which the follow-up work below addresses directly.

**Simple-sub** (Parreaux, ICFP 2020 Pearl). A from-scratch, engineering-first
re-derivation of the same underlying algorithm, explicitly designed to be
implementable and explainable: reference implementation is under 500 lines
including parsing and pretty-printing, core inference around 300 lines
([dl.acm.org/doi/10.1145/3409006](https://dl.acm.org/doi/abs/10.1145/3409006);
[github.com/LPTK/simple-sub](https://github.com/LPTK/simple-sub)). Mechanics,
confirmed by direct read of the author's own explainer
([lptk.github.io, "demystifying MLsub"](https://lptk.github.io/programming/2020/03/26/demystifying-mlsub.html)):
- Each type variable has upper and lower **bound sets**, populated by a
  `constrain(lhs, rhs)` function instead of `unify`.
- Function types and record types decompose structurally during
  constraining (function parameters contravariantly, results covariantly);
  primitives match directly.
- Unions, intersections, and recursive types are not primitive constructors —
  they *emerge* during a final **type expansion** step: a variable's positive
  occurrences expand to the union of its lower bounds, negative occurrences
  to the intersection of its upper bounds, and a self-referential bound
  produces a `μα.τ` (equirecursive) type.
- Generalization reuses Rémy/OCaml **levels** exactly as in plain HM; an
  `extrude` operation copies a type conservatively when a deeper-level
  variable would escape into a shallower scope.
- Most of the implementation complexity is in a **simplification** pass
  (co-occurrence analysis, dead polar-variable removal, variable unification,
  hash-consing) that keeps inferred types human-readable — this is also
  exactly where TypeScript-quality error messages and readable inferred types
  would have to be earned in a Go implementation.

**MLstruct** (Parreaux & Chau, OOPSLA 2022). Extends Simple-sub's core with a
full **Boolean algebra of types**: union, intersection, and *negation* are
first-class, plus subtyped structural records and equirecursive types, still
with principal-type inference and no backtracking
([dl.acm.org/doi/10.1145/3563304](https://dl.acm.org/doi/abs/10.1145/3563304);
[github.com/hkust-taco/mlstruct](https://github.com/hkust-taco/mlstruct)).
MLstruct's records are explicitly **structural** (width/depth subtyping,
row-like extensible variants) — this is the one place sound mode should
deliberately diverge from MLstruct, replacing its structural record
subtyping with nominal type-constructor subtyping while keeping everything
else (the Boolean core, biunification, polarity discipline). MLstruct's
negation types are a nice-to-have, not a requirement, for a first prototype.

**Bidirectional typing / Local Type Inference (LTI)** (Pierce & Turner
2000). What TypeScript actually implements today. Splits type-directed work
into **synthesis** (compute a type from an expression) and **checking**
(verify an expression against an expected type), and solves polymorphic
instantiation and parameter inference locally, using only immediately
adjacent syntax — no global unification variables threaded through the whole
program
([Pierce & Turner, "Local Type Inference"](https://www.cis.upenn.edu/~bcpierce/papers/lti-toplas.pdf);
survey: [Dunfield & Krishnaswami, "Bidirectional
Typing"](https://arxiv.org/pdf/1908.05839)). LTI is in production use in
Java, C#, TypeScript, Flow, and Scala, but its purely local nature is
precisely why it cannot infer principal (most general) types in the presence
of subtyping — it makes locally-good-enough choices and moves on, which is
why today's TypeScript sometimes infers a type wider or narrower than a
human would pick, with no promise of optimality.

**Comparison table** (how each handles the features that matter here):

| | Unions | Literals | Param contravariance | Records | Recursion | Principal types | Error quality | Go complexity |
|---|---|---|---|---|---|---|---|---|
| Plain HM (W/J) | not expressible | not expressible | n/a (no subtyping) | via row vars only | isorecursive, easy | yes | good (unify fails at one spot) | low |
| MLsub | positive-only, sound | fits as base-type refinement | native (negative position) | structural, via records | equirecursive, native | yes | poor (dense bisubstitution errors) | high |
| Simple-sub | positive-only, sound | fits as base-type refinement | native | structural | equirecursive, native | fair, improvable | moderate, well-documented | moderate |
| MLstruct | full Boolean algebra | native | native | structural (the part we replace) | equirecursive, native | yes | fair | moderate-high |
| LTI / bidirectional (today's TS) | ad hoc widening/narrowing | native (as of TS 2.x) | via variance-annotated checks | structural, ad hoc | isorecursive, ad hoc | **no** (locally optimal only) | best in class today | already built |

Recommendation: adopt the **Simple-sub constraint core** (constrain function,
polarity, levels, expansion+simplification), replace its structural record
handling with nominal type-constructor subtyping, and keep TypeScript's
existing bidirectional/LTI machinery for the *statement-level* narrowing
workflow developers already rely on (see §6), rather than trying to make
narrowing itself part of the constraint solver.

## 3. Row polymorphism and records vs. the nominal choice

Row polymorphism (Rémy) types records and variants by a set of labeled
fields plus a **row variable** standing for "and possibly more," giving
structural width subtyping without losing full type inference
([Wikipedia, "Row polymorphism"](https://en.wikipedia.org/wiki/Row_polymorphism);
[Cambridge lecture notes on rows](https://www.cl.cam.ac.uk/teaching/1415/L28/rows.pdf)).
OCaml uses exactly this for **objects** and **polymorphic variants**, which
are explicitly structural, in contrast to OCaml's ordinary records and
variants, which are nominal
([OCaml manual, polymorphic variants](https://ocaml.org/manual/5.4/polyvariant.html)).
PureScript and Elm both expose row-polymorphic **extensible records** as a
core language feature, used constantly for things like "any record with at
least a `name` field"
([PureScript row polymorphism guide](https://jordanmartinez.github.io/purescript-jordans-reference-site/content/11-Syntax/01-Basic-Syntax/src/05-Records/03-Row-Polymorphism-ps.html)).

**What nominal records give up.** Choosing nominal interfaces/classes over
row-polymorphic or structural records gives up:
- **Width subtyping for free**: an object literal `{x: 1, y: 2, z: 3}` no
  longer automatically satisfies `interface Point { x: number; y: number }`
  by having extra fields; the literal must be nominally *of* a declared type.
- **Passing plain object literals where an interface is expected**, one of
  the most common TypeScript idioms (function options bags, JSON-shaped
  config objects, etc.).
- **Structural duck-typing between independently-declared interfaces** with
  the same shape (today, two differently-named interfaces with identical
  members are freely interchangeable; under nominal typing they would not
  be).

**How ML-family users live with this.** OCaml, SML, and Haskell programmers
handle exactly this loss via: (a) explicit **constructors** — a record or
variant value is built through its type's own constructor (`{ Point.x = 1;
y = 2 }`, or a `Point.make` function), which fixes its nominal identity at
construction time; (b) **type annotations on literals** where OCaml's
field-name-based inference would otherwise be ambiguous (OCaml infers a
record's nominal type from its field-label set when the labels uniquely
identify one declared record type in scope, and asks for an annotation only
when they don't); (c) accepting that "does this shape satisfy that
interface" is a question asked once, at a construction or conversion site,
not implicitly at every call site. This is a real ergonomic cost, and it is
the central trade-off sound mode is choosing to make; it should be called
out explicitly to the council (see Open Questions).

Recommendation: keep OCaml's field-name-based inference for a first
prototype — an object literal whose field-name set uniquely matches one
nominal record type in scope infers that type automatically; an ambiguous or
unmatched literal requires an explicit annotation or constructor call. This
keeps most existing "pass an object literal as an argument" code working
unchanged while still closing the identity hole for named, pre-existing
values (see §6, the excess-property/duck-typing discussion).

## 4. Nominal algebraic data types and exhaustiveness

SML `datatype`, OCaml variants, and Haskell `data`/GADTs are all nominal sum
types: each constructor belongs to exactly one named type, and pattern
matching over that type can be checked for **exhaustiveness** — did the
`match`/`case` cover every constructor? GADTs additionally let a
constructor's type parameters be constrained per-case, which lets
exhaustiveness checking rule out cases that are well-typed but provably
unreachable given those constraints
([arXiv:1702.02281, "GADTs and Exhaustiveness: Looking for the
Impossible"](https://arxiv.org/pdf/1702.02281); [OCaml manual, GADTs
tutorial](https://ocaml.org/manual/5.4/gadts-tutorial.html)). TypeScript's
discriminated unions (a union of interfaces sharing a common literal "tag"
property) are structurally the same idea as a nominal sum type, and today's
TypeScript already supports narrowing over the tag, but exhaustiveness is
opt-in and manual: a developer must add a `default` branch that assigns the
narrowed-to-`never` value to force a compile error on a missed case
([TypeScript Handbook exhaustiveness pattern, summarized across multiple
sources](https://gibbok.github.io/typescript-book/book/exhaustiveness-checking/);
a live request to make this automatic is tracked at
[microsoft/TypeScript#51116](https://github.com/microsoft/TypeScript/issues/51116)).

Recommendation: make TypeScript enums and discriminated unions over nominal
tagged interfaces into genuine **closed nominal sum types**, and make
exhaustiveness checking on `switch`/pattern matching over them **mandatory**,
not an opt-in `never`-assignment trick — matching SML, OCaml, and Haskell's
default behavior. This is a natural consequence of making enums nominal at
all, not an additional feature.

## 5. Refinement and dependent typing (F*, Liquid Haskell)

Refinement types attach a logical predicate to a base type (`{x : int | x >
0}`) and use an SMT solver to discharge the resulting proof obligations;
Liquid Haskell is the most mature real-world implementation, verifying
properties like array-bounds safety or termination across tens of thousands
of lines of real Haskell code, at a cost of roughly 1.7 annotation lines per
100 lines of code and successfully discharging around 96% of automatically
generated termination obligations in one reported study
([Vazou, "Refinement Types for Haskell"](https://goto.ucsd.edu/~nvazou/refinement_types_for_haskell.pdf);
["Experience with Refinement Types in the Real
World"](https://goto.ucsd.edu/~nvazou/real_world_liquid.pdf)). F* goes
further into full dependent types.

**Assessment: out of scope, and correctly so.** Refinement/dependent typing
requires (a) an SMT solver in the compilation pipeline, a heavy new
dependency and failure mode for a compiler that must stay fast and mostly
non-interactive; (b) programmer-supplied predicates and often
termination/measure annotations, which is a fundamentally different
authoring experience than "infer types, then check them," the whole premise
of an HM-rooted mode; (c) none of TypeScript's actual pain points (unsound
`any`, structural object identity, array covariance, missing exhaustiveness)
are refinement problems — they are ordinary type-soundness problems that HM
+ subtyping + nominal ADTs already solves. Nothing from F*/Liquid Haskell is
recommended for this prototype; if numeric range checking becomes a later
goal, it would be a narrow, separate extension, not a foundation-level
choice.

## 6. Prior art on sound TypeScript, and TypeScript's own unsoundness

**Safe TypeScript** (Rastogi, Swamy, Fournet, Bierman, Vekris, POPL 2015,
"Safe & Efficient Gradual Typing for TypeScript"). Designs a "Safe"
compilation mode that recovers soundness while still emitting plain JS for
stock VMs
([POPL 2015 paper](https://goto.ucsd.edu/~pvekris/docs/safets.pdf);
[ACM DL](https://dl.acm.org/doi/10.1145/2676726.2676971);
[tech report](https://goto.ucsd.edu/~pvekris/docs/safets-tr.pdf)). Directly
relevant to the nominal-vs-structural split this doc proposes: Safe
TypeScript already lets some interfaces be qualified **nominal** — inhabited
only by instances of classes specifically declared to implement them — side
by side with ordinary structural interfaces and width subtyping, giving a
formal treatment of both in one system. This is the closest existing
precedent for exactly the split `sound` mode is making. Its soundness
mechanism is not static, though: objects carry **runtime type information
(RTTI)** tags, `any` is redefined as "values tagged with RTTI" (with a
separate erasure modality for untagged, fully unchecked values), and a
**differential subtyping** analysis computes the *minimum* RTTI needed per
object so checks stay cheap. The main theorem guarantees inserted runtime
checks catch every dynamic type error without changing the behavior of
already-safe code. Measured over 100,000+ lines of real TypeScript
(including bootstrapping the compiler on ~90,000 lines of itself): about 15%
runtime overhead for full type safety, negligible overhead for
already-statically-typed code, and real bugs caught both statically and
dynamically. Since sound mode plans no runtime cast insertion, the
*mechanism* is not directly reusable — but the *vocabulary* (nominal vs.
structural side by side, a minimal-tagging budget as a conceptual target) is
worth keeping, and the 15% figure is a useful reference point for how much a
"do it properly" runtime-checked boundary would eventually cost.

**StrongScript / Concrete Types for TypeScript** (Richards, Zappa Nardelli,
Vitek, ECOOP 2015). Splits annotations into three kinds: **concrete** types
(`!C`, enforced by a raw runtime tag-check tied to the engine's own `typeof`
at the point of use — no wrapping, no proxy objects), the **dynamic** type
(`any`), and unmarked **optional/"like"** types (unsound, inherited from
Thorn's "like types")
([ECOOP 2015 paper](https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.ECOOP.2015.76);
[slides](https://ajacs.inria.fr/files/2015-03-23-Nardelli.pdf);
[project page](https://plg.uwaterloo.ca/~dynjs/strongscript/)). The authors
are explicit that concrete types "do not support the notion of wrapped
values or blame," trading away Typed-Racket-style guarantees for
predictable, engine-friendly performance — implemented against a modified
V8 with intrinsics for direct offset reads and check-free float ops,
reporting speedups up to 22%. This is direct precedent both for a
per-binding, multi-tier trust model (dynamic / optional / concrete) and for
**not** building contract/blame machinery when a raw tag-check suffices.

**Flow** (Meta). States its own trade-off plainly: "Flow tends to favor
soundness over completeness," with only a handful of deliberate exceptions
([Flow docs, types and expressions](https://flow.org/en/docs/lang/types-and-expressions/)).
In practice: `any` "opts out of type checking entirely" and is explicitly
called "unsafe and should be avoided"
([Flow docs, `any`](https://flow.org/en/docs/types/any/)); `as` casts are
restricted to widening/verifying, with a genuinely unsafe downcast requiring
the double-cast idiom `value as any as T`
([Flow docs, casting](https://flow.org/en/docs/types/casting/)); `unknown`
is offered as the sound alternative to `any`, a true top type that must be
refined before use; and ambient trust boundaries (`declare module` libdefs,
the community `flow-typed` repository, `[untyped]` config globs) are all
collapsed to `any` with no verification
([Flow docs, libdefs](https://flow.org/en/docs/libdefs/);
[flow-typed](https://github.com/flow-typed/flow-typed)). Flow's soundness has
known gaps even outside these deliberate ones — e.g. a long-open issue that
`setState`'s type is unsound
([facebook/flow#3404](https://github.com/facebook/flow/issues/3404)).

**Hegel.** A from-scratch, explicitly OCaml-inspired HM type checker for JS
([hegel.js.org](https://hegel.js.org/); [GitHub](https://github.com/JSMonk/hegel)).
The concrete technical difference from both Flow and TypeScript: Hegel
infers function types **by declaration**, not by usage — `const id = (x) =>
x` gets the fully generic `<_a>(_a) => _a`, so `id(4)` and `id("4")` each get
their own precise instantiation, where Flow infers by usage and unions the
call sites together, losing genericity. Consistent with pursuing real
soundness, Hegel rejects patterns TypeScript accepts today — e.g. assigning
an `Array<number>` value where `Array<number | string>` is expected and then
mutating it, exactly the array-covariance hole below — and it dropped `any`
and implicit coercion entirely as a direct consequence of the soundness
goal. Its interop story is unremarkable, though: `.d.ts` files are trusted
at face value, exactly like TypeScript
([Hegel docs](https://hegel.js.org/docs/)). Hegel's own retrospective is
worth noting for what proved hard to sustain as a small project — mostly
ecosystem/tooling burden, not the core type theory
([jsmonk.github.io, "The last days of my type checker for
JavaScript"](https://jsmonk.github.io/2024-01-29-last-days-of-hegel/)).

**Sorbet** (Ruby). Nominal typing built directly on Ruby's own class/module
nominal system — a deliberate simplicity choice over a structural design
([sorbet.org](https://sorbet.org/); [GitHub](https://github.com/sorbet/sorbet)).
Three mechanics transfer directly to a TypeScript sound mode:
- **File-level strictness sigils** (`# typed: false/true/strict/strong`) —
  incremental adoption is per file, not one global switch, letting a large
  existing codebase migrate gradually
  ([sorbet.org/docs/gradual](https://sorbet.org/docs/gradual)).
- **Tiered escape hatches by enforcement level**: `T.let`/`T.must` are
  checked both statically and at runtime; `T.cast` is checked only at
  runtime despite being statically assumed true; only `T.unsafe` and
  `T.untyped` are fully unchecked, and `T.untyped` is contagious to any
  method it flows into
  ([sorbet.org/docs/type-assertions](https://sorbet.org/docs/type-assertions);
  [sorbet.org/docs/untyped](https://sorbet.org/docs/untyped)).
- **Ambient RBI files** (Sorbet's `.d.ts` equivalent) are trusted statically
  with "no runtime impact" — even a runtime-backstopped gradual system still
  trusts its own ambient-interop boundary silently
  ([sorbet.org/docs/rbi](https://sorbet.org/docs/rbi)).

Sorbet's sigil model is the direct template this doc recommends for `sound`
mode's own incremental-adoption story (see "Recommended algorithm" below).

**TypeScript's own documented unsoundness.** TypeScript states plainly that
soundness is a non-goal: "Apply a sound or 'provably correct' type system.
Instead, strike a balance between correctness and productivity"
([TypeScript wiki, Design Goals](https://github.com/microsoft/TypeScript/wiki/TypeScript-Design-Goals)),
and its own handbook has a section titled "A Note on Soundness" stating that
"the places where TypeScript allows unsound behavior were carefully
considered"
([Handbook, Type Compatibility](https://www.typescriptlang.org/docs/handbook/type-compatibility.html)).
One minimal example per feature, all type-checking under `strict` today:

**Bivariant method parameters**
([microsoft/TypeScript#14973](https://github.com/microsoft/TypeScript/issues/14973)).
```ts
interface Animal { name: string }
interface Dog extends Animal { breed: string }
interface Shelter { adopt(a: Animal): void } // method syntax => bivariant
const dogShelter: Shelter = {
  adopt(d: Dog) { console.log(d.breed.toUpperCase()); } // compiles under strict
};
dogShelter.adopt({ name: "Cat" } as Animal); // runtime: TypeError
```

**Covariant mutable arrays.**
```ts
function pushNumber(arr: (string | number)[]) { arr.push(42); }
const strings: string[] = ["a", "b"];
pushNumber(strings); // compiles: string[] assignable to (string|number)[]
strings[2].toUpperCase(); // runtime: TypeError
```

**`any` escape hatch.**
```ts
const value: any = 42;
console.log(value.toUpperCase()); // compiles; runtime: TypeError
```

**Type assertions**
([typescript-eslint, `no-unsafe-type-assertion`](https://typescript-eslint.io/rules/no-unsafe-type-assertion/)).
```ts
const input: unknown = "hello";
const n = input as number; // compiles, no runtime check
console.log(n + 1); // runtime: "hello1", silently wrong
```

**Unchecked indexed access**
([`noUncheckedIndexedAccess`](https://www.typescriptlang.org/tsconfig/noUncheckedIndexedAccess.html),
off by default).
```ts
function first(arr: string[]) {
  const item = arr[10]; // typed `string`, not `string | undefined`, by default
  return item.toUpperCase(); // compiles; runtime: TypeError
}
```

**Optional properties**
([`exactOptionalPropertyTypes`](https://www.typescriptlang.org/tsconfig/#exactOptionalPropertyTypes)).
```ts
interface Options { color?: string }
function paint(o: Options) {
  if ("color" in o) { o.color.toUpperCase(); }
}
paint({ color: undefined }); // compiles under strict (default); runtime: TypeError
```

**Numeric enums**
([microsoft/TypeScript#38806](https://github.com/microsoft/TypeScript/issues/38806)).
```ts
enum Color { Red, Green, Blue }
const name: string = Color[3]; // no member 3; typed `string` anyway
console.log(name.toUpperCase()); // compiles; runtime: TypeError
```

**Non-exhaustive `switch`**
([microsoft/TypeScript#51116](https://github.com/microsoft/TypeScript/issues/51116)).
```ts
type Shape = { kind: "circle"; r: number } | { kind: "square"; s: number };
function area(sh: Shape): number {
  switch (sh.kind) {
    case "circle": return Math.PI * sh.r * sh.r;
    // "square" forgotten — compiles with zero diagnostic
  }
  return 0;
}
```

**The `Function` type**
([typescript-eslint, `no-unsafe-function-type`](https://typescript-eslint.io/rules/no-unsafe-function-type/)).
```ts
function callWithOneArg(fn: Function) { return fn(42); } // unchecked args, `any` return
const result: string = callWithOneArg((x: number) => x * 2);
console.log(result.toUpperCase()); // compiles; runtime: TypeError
```

**`this` typing pitfalls**
([typescript-eslint, `unbound-method`](https://typescript-eslint.io/rules/unbound-method/)).
```ts
class Greeter {
  greeting = "Hello";
  greet() { return `${this.greeting}, world!`; }
}
const g = new Greeter();
const greetFn = g.greet; // compiles: this-context silently dropped
console.log(greetFn()); // runtime: TypeError
```

**Declaration merging**
([typescript-eslint, `no-unsafe-declaration-merging`](https://typescript-eslint.io/rules/no-unsafe-declaration-merging/)).
```ts
interface Foo { numbers: number[] }
class Foo {}
const foo = new Foo();
foo.numbers.push(1); // compiles; runtime: TypeError
```

**Object spread / excess-property-check bypass**
([microsoft/TypeScript#19775](https://github.com/microsoft/TypeScript/issues/19775)).
```ts
interface SquareConfig { color?: string; width?: number }
function createSquare(config: SquareConfig) { return config; }
let squareOptions = { colour: "red", width: 100 }; // typo, direct literal would error
createSquare(squareOptions); // compiles: no excess-property check via intermediate variable
```

**`readonly` not enforced deeply.**
```ts
interface State { readonly user: { name: string } }
function corrupt(s: State) { s.user.name = "hacked"; } // compiles: readonly is shallow
```

**`keyof` with index signatures.**
```ts
interface Dict { [key: string]: number }
function get(d: Dict, k: keyof Dict) { return d[k]; } // keyof Dict = string | number
const d: Dict = { a: 1, b: 2 };
console.log(get(d, 999).toFixed(2)); // compiles; runtime: TypeError
```

**Definite assignment assertions (`!`).**
```ts
class Component {
  name!: string;
  render() { return this.name.toUpperCase(); }
}
new Component().render(); // compiles under strict; runtime: TypeError
```

## 7. The gradual-typing boundary: `any`, assertions, `.d.ts`, JS interop

**Blame calculus** (Wadler & Findler, ESOP 2009). Adds Findler & Felleisen's
contract "blame" into a Siek-&-Taha-style gradual/Flanagan-hybrid system:
every typed/untyped crossing inserts a cast `⟨S⟸T⟩^p s` carrying a blame
label `p`; a runtime failure raises blame tagged with that label
([Wadler & Findler, "Well-Typed Programs Can't Be
Blamed"](https://users.cs.northwestern.edu/~robby/pubs/papers/esop2009-wf.pdf)).
Blame is directional: **positive** blame falls on the producer of a bad
value, **negative** on the consumer, and polarity flips contravariantly
through function-argument position — the same positive/negative split
central to MLsub's polar types (§2), not a coincidence, since both trace to
the same subtyping-decomposition idea. The paper's central theorem,
informally "well-typed programs can't be blamed," guarantees a typed region
can never be blamed for a boundary failure, only the dynamic side can. For a
Go implementer with no runtime-cast insertion planned, the transferable idea
is not the cast mechanism but the **responsibility-assignment discipline**:
label every `any`/`.d.ts` boundary crossing by provenance and direction, so a
mismatch can at least be attributed to the right side, as static bookkeeping
rather than a runtime wrapper.

**How other systems draw this line, in more detail:**
- **Flow**: `any` fully permissive and contagious in both directions; `as`
  casts only widen or verify, an unsafe downcast needs the explicit
  double-cast `value as any as T`; ambient libdefs, `flow-typed`, and
  `[untyped]` config globs are all trusted at face value with no
  verification.
- **Sorbet**: no single boundary treatment — a *tiered* one. `T.untyped` is
  the single fully permissive escape hatch; `T.let`/`T.must` are checked
  both statically and at runtime; `T.cast` is statically assumed but only
  checked at runtime; ambient RBI files are trusted statically with no
  runtime effect at all
  ([sorbet.org/docs/type-assertions](https://sorbet.org/docs/type-assertions);
  [sorbet.org/docs/rbi](https://sorbet.org/docs/rbi)).
- **mypy** (Python): `Any` is bidirectionally assignable and propagates
  through inference exactly like TypeScript's `any`; `typing.cast()` is a
  pure static hint with zero runtime effect; `.pyi` typeshed stubs are
  trusted directly, with any drift from real runtime behavior caught only by
  a wholly separate tool, `stubtest`, not by the type checker itself.
- **pyright** (Python): the implicit `Unknown` (an un-annotated `Any`) versus
  an explicit `Any` is a **diagnostics-only** distinction per its lead
  maintainer — both are operationally fully permissive; the split exists
  purely to let a linter flag the implicit case
  ([microsoft/pyright#5101](https://github.com/microsoft/pyright/discussions/5101)).
- **Typed Racket**: the strictest of the group. Contracts **derived
  automatically from types** wrap every typed/untyped boundary crossing by
  default; a runtime contract violation names the specific untyped module at
  fault, the direct realization of Wadler & Findler's blame theorem in a
  real system. It offers three enforcement levels — **Deep** (full,
  recursive contracts), **Shallow** (cheap, non-recursive local checks), and
  **Optional** (unenforced) — because Deep's cost turned out to be
  significant in practice: a later measurement found deep-contract
  boundaries cost a mean of over 30x and a worst case over 100x
  ([Takikawa et al., POPL 2016, "Is Sound Gradual Typing
  Dead?"](https://www2.ccs.neu.edu/racket/pubs/popl16-tfgnvf.pdf)). This is
  the strongest concrete evidence available that full runtime-contract
  enforcement at every boundary is not a free upgrade, even when a system is
  designed around it from the start.

None of these five systems use `never`/bottom as boundary vocabulary; it
remains purely an exhaustiveness construct in every one of them.

**Typed Racket's contracts-at-the-boundary specifically** (Tobin-Hochstadt &
Felleisen). The lineage: "Interlanguage Migration: From Scripts to Programs"
(DLS 2006) established the core guarantee — "code in typed modules cannot go
wrong," even when linked against untyped modules — the origin of "migratory
typing"
([DLS 2006](https://dl.acm.org/doi/10.1145/1176617.1176755)). "The Design
and Implementation of Typed Scheme" (POPL 2008) mechanizes this with
**occurrence typing** and proves the whole system sound
([POPL 2008](https://www2.ccs.neu.edu/racket/pubs/popl08-thf.pdf);
[arXiv version](https://arxiv.org/abs/1106.2575)). Mechanically, every
crossing is wrapped in a type-derived contract at the module boundary
([Typed Racket guide, typed/untyped
interaction](https://docs.racket-lang.org/ts-guide/typed-untyped-interaction.html)).

**Menu of options for a static-only Go checker (no runtime cast insertion),
in order of increasing static strictness:**
1. **`any` as a silent top-and-bottom type** (mypy's and Flow's treatment of
   `Any`): the least work, but it simply relabels what TypeScript already
   does and defeats the purpose of a `sound` mode. Not recommended.
2. **A distinct "trusted but tracked" type with recorded provenance**
   (pyright's `Unknown`-vs-`Any` split, generalized; Sorbet's per-file sigil
   model): as permissive as option 1 at the value level, but every crossing
   is a recorded, queryable, gate-able event — the checker can report an
   "unsoundness surface" and later require a sigil-style opt-in to tighten a
   given file or module, exactly the way Sorbet lets a codebase ratchet up
   file-by-file.
3. **Mandatory explicit narrowing/assertion at every untyped crossing**
   (Flow's `unknown`, generalized to every ambient/`.d.ts` boundary): the
   closest static analogue of blame-calculus bookkeeping, but the assertion
   itself is never runtime-checked, so a wrong assertion is still a silent
   lie at exactly the point it was made — a compiler lint, not a soundness
   guarantee.

Recommendation: **option 2 as the default**, with option 3 layered in
selectively per file/module once a Sorbet-style sigil marks that scope as
wanting the stricter treatment. No purely static option recovers actual
runtime soundness the way Typed Racket's contracts do — but runtime cast
insertion is ruled out for this prototype, and the POPL 2016 measurement is
a concrete warning about what that mechanism would cost if adopted later
without care.

---

## Recommended algorithm

Aimed at a Go implementer.

**Type representation**
- `TypeVar { id, level int, lowerBounds, upperBounds []Type }` — mutable,
  union-find-style variable, as in Simple-sub. No separate "unification
  variable" vs "bound variable" split; levels do that job.
- `Constructor { name string, typeArgs []Type, variance []Variance }` — a
  **nominal** type constructor: every `interface`, `class`, and `enum`
  declaration produces exactly one `Constructor` with a fixed, declared
  identity (module path + name), directly following Safe TypeScript's
  precedent for formalizing nominal interfaces (§6). Variance per type
  parameter is **declared at the type's definition site**
  (covariant/contravariant/invariant), not inferred — this is what OCaml,
  Kotlin, and C# all do for nominal generics, and it avoids the cost of
  inferring variance structurally.
- `Func { params []Param, ret Type }`, `Param { t Type, optional bool }` —
  fixed arity plus a trailing run of optional parameters; call-site arity
  checking (how many args were actually supplied) is a separate, ordinary
  check from unification/biunification of parameter *types*.
- `Union { members []Type }` — flat, n-ary, appears only in positive
  polarity per the polar-types discipline; members are nominal constructors,
  literals, or primitives, never anonymous structural object shapes (those
  don't exist once records are nominal).
- `Literal { base Primitive, value }` — a singleton subtype of its base
  primitive; widens to the base primitive at generalization boundaries
  exactly like today's TypeScript literal-widening-in-`let` behavior.
- `Any { provenance ProvenanceTag }` — a distinguished marker type (§7,
  option 2), not `Top ⊓ Bottom`, carrying where it came from (an untyped
  parameter, a `.d.ts` declaration, an explicit assertion) so the checker
  can later report or gate on it per file/module.

**Constraint solving.** Biunification à la Simple-sub, not plain
unification: a `constrain(lhs Type, rhs Type)` procedure that:
- matches identical primitives/literals directly;
- decomposes `Func` contravariantly on params, covariantly on return;
- decomposes nominal `Constructor` types **by declared variance**, not
  structurally — `List<Dog> <: List<Animal>` only if `List`'s parameter is
  declared covariant, full stop, no field-by-field comparison;
- records bounds on `TypeVar`s rather than solving them immediately;
- treats `Any` as satisfying every constraint silently but **recording the
  crossing** (direction and provenance, per the blame-calculus discipline in
  §7) in a side-table for later audit or gating.

**Generalization/instantiation.** Rémy/OCaml levels, exactly as in Simple-sub:
raise the level on entering a `let`-RHS, generalize free variables whose
level is deeper than the enclosing scope at the end of it, instantiate with
fresh variables at each use. Apply `extrude` when a deeper-level variable
would escape to a shallower one.

**`let` mutability.** Apply the relaxed value restriction: generalize a
`let`-bound expression's type only if the expression is a syntactic value
(literal, variable, function literal, or a tuple/record/array literal built
from other non-expansive subexpressions) **or** every type parameter of its
inferred type occurs only covariantly or only contravariantly (never both).
Otherwise the binding is monomorphic. Independently of generalization, the
**element type of a mutable array is invariant**; only `readonly` arrays get
covariant element subtyping. This directly closes the array-covariance hole
in §6 without inventing new machinery — it is the same fix Java's arrays
never got, and it is exactly the pattern Hegel rejects that TypeScript
allows (§6).

**Nominal records and enums.** Every `interface`/`class`/`enum` declaration
introduces one `Constructor`. An object literal infers a nominal type when
its field-name set uniquely matches one declared record type in scope
(OCaml-style field-based inference); otherwise it requires an explicit
annotation or a constructor/factory call. Enums are closed nominal sum
types: each member is a distinct nominal singleton, no implicit numeric
identity, no reverse mapping unless the enum is explicitly declared to have
one over a verified-total domain.

**Unions and narrowing.** Keep TypeScript's existing control-flow narrowing
pass largely as-is, operating after the nominal+HM types are known: narrow
on a discriminant literal property for nominal tagged unions, on
`typeof`/`instanceof` for primitives and classes. Exhaustiveness checking on
a `switch`/match over a closed nominal union is mandatory, computed directly
from the `Union`'s member list, no `never`-assignment trick required.

**`any` and incremental adoption.** A distinguished `Any` marker (not
`Top`/`Bottom`), per §7 option 2: assignable in both directions without an
explicit cast for ergonomics, but every crossing is recorded as a boundary
node for a future unsoundness-audit report. Adopt Sorbet's **per-file
strictness sigil** model directly for rollout: a file opts into `sound` mode
incrementally, and only sigil-marked files are held to option-3-style
mandatory explicit narrowing at their `any`/`.d.ts` boundaries; unmarked
files keep today's `strict`-mode behavior. This gives the same
file-by-file migration path Sorbet uses for large existing Ruby codebases,
without requiring a whole-program rewrite on day one, and without adopting
Typed Racket's costlier runtime-contract machinery (§7).

---

## Feature decisions table

| Feature | Decision | Reason |
|---|---|---|
| Bivariant method parameters | **Restrict** | Check methods contravariantly like function properties (`strictFunctionTypes` semantics, no bivariance exception); the bivariance-for-arrays justification disappears once arrays are invariant. |
| Covariant mutable arrays | **Restrict** | Element type invariant for mutable arrays; keep covariance only for `readonly T[]`. Classic mutation+covariance hole, same one Java has, and the one Hegel explicitly rejects. |
| `any` | **Restrict** | Kept as an explicit, tracked boundary marker with recorded provenance (§7), not a silent top/bottom type; rollout follows Sorbet's per-file sigil model. |
| Type assertions (`as`, `<T>`) | **Restrict** | Allowed only between related types the checker can verify, or as an explicit, logged unsafe-boundary crossing — not an unchecked override between arbitrary types. |
| Unchecked indexed access | **Reject** (i.e. make `noUncheckedIndexedAccess` the mandatory default) | Cheap, well-understood fix; already an optional flag today. |
| Optional properties | **Keep** | Legitimate feature; `?:` means `T \| undefined` with no silent absence/undefined conflation. |
| Numeric enums (reverse mapping / any-number assignability) | **Restrict** | Enums become closed nominal sum types; drop "any number assignable" special case and unrestricted reverse mapping. |
| Non-exhaustive `switch` | **Reject** | Mandatory exhaustiveness on nominal sum types/enums, matching SML/OCaml/Haskell; falls out naturally once unions are closed and nominal. |
| `Function` type (bare, callable) | **Restrict** | Calling a bare `Function` value returns `any` with no checking; keep typed function values, drop the bare callable escape hatch. |
| `this` typing pitfalls | **Restrict** | Require an explicit `this` parameter type for any method that can be detached/passed as a callback; reject implicit `this: any`. |
| Declaration merging | **Restrict** | Keep only for ambient augmentation of external (already-untyped-boundary) `.d.ts` modules; reject merging across sound-mode's own nominal interface/class declarations, since nominal identity requires one fixed shape. |
| Object spread / excess-property bypass | **Reject** | Apply excess-property checks to spread-derived object literals too; pure checker gap with no compensating benefit. |
| `readonly` not enforced deeply | **Restrict** | Deep-by-default readonly propagation for nominal record types (shallow was a historical convenience, not a design goal). |
| `keyof` with index signatures | **Keep, with restriction** | `keyof` only widens to include `string`/`number` when an index signature is explicitly declared; no implicit index-signature inference. |
| Definite assignment assertions (`!`) | **Restrict** | Verify assignment via control-flow analysis wherever feasible (e.g. all paths through a constructor); keep `!` only as a last-resort, explicitly logged unsound-boundary marker, not silently trusted. |

## Open questions for the council

1. Nominal object-literal inference (§3): is OCaml-style field-name-based
   inference precise enough for TypeScript's far larger surface of
   structurally-similar interfaces, or will it produce too many ambiguous-match
   errors in practice?
2. How much of the existing `.d.ts` ecosystem (`node_modules/@types`, `lib.d.ts`)
   can be treated as sound-mode-verified vs. must default to the `Any`
   boundary treatment in §7 — is a full re-audit of `lib.d.ts` in scope for
   the prototype?
3. Should mutable-array invariance (§6) extend to all mutable nominal record
   fields by default, or only to arrays specifically, given how much
   existing code relies on covariant reads of object properties?
4. Is declared-site variance for nominal generics (§"Recommended algorithm")
   acceptable given TypeScript today infers variance from usage — will this
   force existing generic interfaces to be re-annotated by hand?
5. Should `sound` mode ever adopt a runtime-check compilation strategy (Safe
   TypeScript/Sorbet style), given Safe TypeScript's own measured ~15%
   overhead versus Typed Racket's measured 30x-100x+ for full contracts — or
   should it stay purely static-check indefinitely?
6. For discriminated unions built from independently-declared nominal
   interfaces (not a single closed enum), how is the union's "closedness"
   established — does the union type itself need to be a declared, named,
   closed construct, or can any ad hoc union of nominal tags be checked for
   exhaustiveness?
7. How should generic function inference interact with nominal-record
   subtyping when a generic parameter is only ever compared, never
   constructed — does declared-site variance fully replace the need for any
   inferred/use-site variance at all?
8. What is the actual authoring-cost tolerance: how many additional
   annotations per 100 lines (cf. Liquid Haskell's 1.7/100 for a very
   different kind of check) is acceptable before "sound mode" is judged too
   heavy to adopt?
9. Should sound mode's `enum` keep any numeric-value interop with plain JS
   numbers at its JS-interop boundary, or become fully opaque (nominal-only,
   no numeric coercion at all, even at the `Any` boundary)?
10. Is a single flat `Any` boundary type enough, or does sound mode need
    Sorbet's tiered model (`T.let`/`T.must` checked both ways, `T.cast`
    runtime-checked only, `T.unsafe`/`T.untyped` fully unchecked) to
    distinguish "untyped JS value," "sound-mode value crossing into legacy
    code," and "fully verified value" as genuinely different things?

## References

- Heeren, ["Generalizing Hindley-Milner Type Inference Algorithms"](https://webdoc.sub.gwdg.de/ebook/serien/ah/UU-CS/2002-031.pdf)
- Bernstein, ["Damas-Hindley-Milner inference two ways"](https://bernsteinbear.com/blog/type-inference/)
- Kiselyov, ["Efficient and Insightful Generalization"](https://okmij.org/ftp/ML/generalization.html)
- Garrigue, ["Relaxing the Value Restriction"](https://caml.inria.fr/pub/papers/garrigue-value_restriction-fiwflp04.pdf)
- MLton wiki, ["ValueRestriction"](http://mlton.org/ValueRestriction)
- Joshtronic, ["Recursive types and interfaces in TypeScript"](https://joshtronic.com/2020/04/19/recursive-types-and-interfaces-in-typescript/)
- arXiv:2010.10859, ["On the Semantic Expressiveness of Iso- and Equi-Recursive Types"](https://arxiv.org/pdf/2010.10859)
- arXiv:1202.2486, ["Subtyping for F-Bounded Quantifiers and Equirecursive Types"](https://arxiv.org/pdf/1202.2486)
- Dolan, ["Algebraic Subtyping" (PhD thesis)](https://www.cs.tufts.edu/~nr/cs257/archive/stephen-dolan/thesis.pdf)
- Dolan & Mycroft, ["Polymorphism, Subtyping, and Type Inference in MLsub"](https://www.researchgate.net/publication/316898428_Polymorphism_subtyping_and_type_inference_in_MLsub)
- Parreaux, ["The Simple Essence of Algebraic Subtyping" (ICFP 2020)](https://dl.acm.org/doi/abs/10.1145/3409006)
- Parreaux, ["Demystifying MLsub" (blog explainer)](https://lptk.github.io/programming/2020/03/26/demystifying-mlsub.html)
- Parreaux, [github.com/LPTK/simple-sub](https://github.com/LPTK/simple-sub)
- Parreaux & Chau, ["MLstruct: Principal Type Inference in a Boolean Algebra of Structural Types" (OOPSLA 2022)](https://dl.acm.org/doi/abs/10.1145/3563304)
- [github.com/hkust-taco/mlstruct](https://github.com/hkust-taco/mlstruct)
- Pierce & Turner, ["Local Type Inference"](https://www.cis.upenn.edu/~bcpierce/papers/lti-toplas.pdf)
- Dunfield & Krishnaswami, ["Bidirectional Typing" (survey)](https://arxiv.org/pdf/1908.05839)
- Wikipedia, ["Row polymorphism"](https://en.wikipedia.org/wiki/Row_polymorphism)
- Cambridge lecture notes, ["Row polymorphism"](https://www.cl.cam.ac.uk/teaching/1415/L28/rows.pdf)
- OCaml manual, ["Polymorphic variants"](https://ocaml.org/manual/5.4/polyvariant.html)
- PureScript, ["Row Polymorphism"](https://jordanmartinez.github.io/purescript-jordans-reference-site/content/11-Syntax/01-Basic-Syntax/src/05-Records/03-Row-Polymorphism-ps.html)
- arXiv:1702.02281, ["GADTs and Exhaustiveness: Looking for the Impossible"](https://arxiv.org/pdf/1702.02281)
- OCaml manual, ["Generalized algebraic datatypes"](https://ocaml.org/manual/5.4/gadts-tutorial.html)
- TypeScript Book, ["Exhaustiveness checking"](https://gibbok.github.io/typescript-book/book/exhaustiveness-checking/)
- microsoft/TypeScript issue #51116, ["Exhaustiveness checking for switch statements"](https://github.com/microsoft/TypeScript/issues/51116)
- Vazou, ["Refinement Types for Haskell"](https://goto.ucsd.edu/~nvazou/refinement_types_for_haskell.pdf)
- Vazou et al., ["Experience with Refinement Types in the Real World"](https://goto.ucsd.edu/~nvazou/real_world_liquid.pdf)
- Rastogi, Swamy, Fournet, Bierman, Vekris, ["Safe & Efficient Gradual Typing for TypeScript" (POPL 2015)](https://goto.ucsd.edu/~pvekris/docs/safets.pdf)
- ACM DL record, [dl.acm.org/doi/10.1145/2676726.2676971](https://dl.acm.org/doi/10.1145/2676726.2676971)
- Rastogi et al., [tech report MSR-TR-2014-99](https://goto.ucsd.edu/~pvekris/docs/safets-tr.pdf)
- Richards, Zappa Nardelli, Vitek, ["Concrete Types for TypeScript" (ECOOP 2015)](https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.ECOOP.2015.76)
- StrongScript slides, [ajacs.inria.fr](https://ajacs.inria.fr/files/2015-03-23-Nardelli.pdf)
- StrongScript project page, [plg.uwaterloo.ca/~dynjs/strongscript](https://plg.uwaterloo.ca/~dynjs/strongscript/)
- Flow docs, ["Types and Expressions"](https://flow.org/en/docs/lang/types-and-expressions/)
- Flow docs, [`any`](https://flow.org/en/docs/types/any/)
- Flow docs, ["Type Casting"](https://flow.org/en/docs/types/casting/)
- Flow docs, ["Library Definitions"](https://flow.org/en/docs/libdefs/)
- [github.com/flow-typed/flow-typed](https://github.com/flow-typed/flow-typed)
- facebook/flow issue #3404, ["setState type is unsound"](https://github.com/facebook/flow/issues/3404)
- Hegel docs, ["What & Why"](https://hegel.js.org/docs/)
- Hegel, [github.com/JSMonk/hegel](https://github.com/JSMonk/hegel)
- ["The last days of my type checker for JavaScript" (Hegel retrospective)](https://jsmonk.github.io/2024-01-29-last-days-of-hegel/)
- Sorbet, [sorbet.org](https://sorbet.org/)
- Sorbet, [github.com/sorbet/sorbet](https://github.com/sorbet/sorbet)
- Sorbet docs, ["Gradual Type Checking"](https://sorbet.org/docs/gradual)
- Sorbet docs, ["Type Assertions"](https://sorbet.org/docs/type-assertions)
- Sorbet docs, ["`T.untyped`"](https://sorbet.org/docs/untyped)
- Sorbet docs, ["RBI files"](https://sorbet.org/docs/rbi)
- Wadler & Findler, ["Well-Typed Programs Can't Be Blamed" (ESOP 2009)](https://users.cs.northwestern.edu/~robby/pubs/papers/esop2009-wf.pdf)
- Tobin-Hochstadt & Felleisen, ["Interlanguage Migration: From Scripts to Programs" (DLS 2006)](https://dl.acm.org/doi/10.1145/1176617.1176755)
- Tobin-Hochstadt & Felleisen, ["The Design and Implementation of Typed Scheme" (POPL 2008)](https://www2.ccs.neu.edu/racket/pubs/popl08-thf.pdf)
- Tobin-Hochstadt & Felleisen, [arXiv version](https://arxiv.org/abs/1106.2575)
- Typed Racket guide, ["Typed-Untyped Interaction"](https://docs.racket-lang.org/ts-guide/typed-untyped-interaction.html)
- Takikawa et al., ["Is Sound Gradual Typing Dead?" (POPL 2016)](https://www2.ccs.neu.edu/racket/pubs/popl16-tfgnvf.pdf)
- microsoft/pyright discussion #5101, ["`Unknown` vs `Any`"](https://github.com/microsoft/pyright/discussions/5101)
- Effective TypeScript, ["The Seven Sources of Unsoundness in TypeScript"](https://effectivetypescript.com/2021/05/06/unsoundness/)
- TypeScript wiki, ["TypeScript Design Goals"](https://github.com/microsoft/TypeScript/wiki/TypeScript-Design-Goals)
- TypeScript Handbook, ["Type Compatibility" (A Note on Soundness)](https://www.typescriptlang.org/docs/handbook/type-compatibility.html)
- microsoft/TypeScript issue #14973, ["Docs: function parameter bivariance"](https://github.com/microsoft/TypeScript/issues/14973)
- microsoft/TypeScript issue #19775, ["Do not report excess property errors on spread"](https://github.com/microsoft/TypeScript/issues/19775)
- microsoft/TypeScript issue #38806, ["Type of reverse mappings of numeric enums"](https://github.com/microsoft/TypeScript/issues/38806)
- typescript-eslint, [`no-unsafe-type-assertion`](https://typescript-eslint.io/rules/no-unsafe-type-assertion/)
- typescript-eslint, [`no-unsafe-function-type`](https://typescript-eslint.io/rules/no-unsafe-function-type/)
- typescript-eslint, [`unbound-method`](https://typescript-eslint.io/rules/unbound-method/)
- typescript-eslint, [`no-unsafe-declaration-merging`](https://typescript-eslint.io/rules/no-unsafe-declaration-merging/)
- TypeScript docs, [`noUncheckedIndexedAccess`](https://www.typescriptlang.org/tsconfig/noUncheckedIndexedAccess.html)
- TypeScript docs, [`exactOptionalPropertyTypes`](https://www.typescriptlang.org/tsconfig/#exactOptionalPropertyTypes)
