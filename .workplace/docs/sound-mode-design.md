# Sound mode: design document

Status: draft for review council. Audience: a Go implementer, and reviewers
who will attack these decisions. Scope: the `sound` compiler mode prototype,
package `tsc/internal/sound/`. Sound mode is stricter than `strict`. It can
reject code that compiles today.

Inputs used: `.workplace/docs/research-hm-sound.md` (literature),
`.workplace/docs/ts-features-soundness.md` (91-feature catalog, F1-F91),
`.workplace/docs/tsgo-integration-survey.md` (exact integration points).
Every F-number below refers to the feature catalog.

## 0. Summary

- Core algorithm: plain Hindley-Milner (HM) unification, Algorithm J style,
  with mutable union-find type variables and Rémy/OCaml levels for
  let-generalization — **not** Simple-sub biunification. A separate
  `isSubtype` check runs at fixed boundaries (call arguments, return
  statements, assignments, object literals). See §A.
- Records, interfaces, classes, and enums are nominal type constructors,
  never structural. An object literal gets its nominal type from the
  expected type in context (bidirectional), falling back to a unique
  field-name match when no expected type exists. See §B.
- Generics use declared-site variance (`in`/`out`, default invariant), no
  inferred variance. See §C.
- Methods and function values are checked contravariantly on parameters,
  with no bivariant exception. See §D.
- Unions are explicit; inference never invents one without an annotation.
  Discriminated-union exhaustiveness is mandatory and requires a named,
  closed union alias. See §E.
- Enums are closed nominal sum types with no implicit numeric interop. See §F.
- Mutable arrays are invariant in their element type; `readonly T[]` is
  covariant. See §H.
- `any` is a tracked boundary marker. Every crossing is diagnosed. See §I.
- Anything outside this list gets one diagnostic: "not supported in sound
  mode yet." See §K for the exact Phase 1 / 2 / 3 split.

## 1. Feasibility of the parent decisions

All six are feasible as stated. None needs to be relitigated.

| # | Decision | Feasible? | Evidence |
|---|---|---|---|
| 1 | New package, reuses parser/binder only, hooks in `program.go` | Yes | `binder.BindSourceFile` and `binder.NameResolver` both run standalone today, confirmed by direct callers outside `internal/checker` (survey §5.1, §5.3). Hook point `internal/compiler/program.go:1469`, inside `getBindAndCheckDiagnosticsWithChecker`, is additive, plus one filter step (§2) — no other pipeline change (survey §2.3). |
| 2 | `Sound Tristate`, tsconfig `"sound"`, CLI `--sound`, `AffectsSemanticDiagnostics`, `Type_Checking` category | Yes | Exact mirror of `NoUncheckedIndexedAccess` (`internal/core/compileroptions.go:78`, `internal/tsoptions/declscompiler.go:699-707`). Confirmed no existing `"sound"` field or case arm in this checkout. |
| 3 | New diagnostics in `extraDiagnosticMessages.json`, codes from 100069, `go generate ./...` | Yes | Measured max code in this checkout is 100068 (re-verified directly), so 100069 is free as of this writing. Must be re-checked immediately before the first edit, since other agents may claim codes concurrently (survey's own flagged risk). |
| 4 | Phase 1 is file-local, fixed feature list, built-in prelude in Go, blanket "unsupported" diagnostic for the rest | Yes | Confirmed no `internal/sound` package exists yet in this checkout; nothing to reconcile. |
| 5 | `any` as a tracked boundary marker, not top/bottom | Yes | Requires no checker dependency; implemented as one case in `isSubtype` plus a side-table of recorded crossings (§I). |
| 6 | Table-driven Go tests with `parsetestutil` + `binder.BindSourceFile` + `sound.Check`, plus an inferred-type printer | Yes | Exact pattern already used elsewhere in this repo for lighter, non-`Program` tests (survey §6.2). The printer is cheap here specifically because types are nominal (§A, §M): printing is "walk the structure and print declared names," not a simplification pass. |

## 2. Hook filter

The hook at `internal/compiler/program.go:1469` stays additive, but not
additive-only: `noImplicitAny` fires on the same unannotated bindings
sound mode's inference is meant to accept, and eight existing codes
duplicate a sound diagnostic on the same span (both confirmed against a
built compiler). When `compilerOptions.Sound.IsTrue()`, filter these ten
codes out of `diags` immediately before the sound diagnostics are appended:

| Dropped code | Reason |
|---|---|
| TS7005, TS7006 | Implicit-`any` on an unannotated variable/parameter. Sound mode's HM core treats an unannotated binding as a type variable, not an error — without this filter the flagship let-polymorphism test (§L test 1) cannot compile clean under the default `strict` (which implies `noImplicitAny`). |
| TS2322 | Duplicates 100071 (general assignability) on the same span. |
| TS2353 | Duplicates 100072 (excess property). |
| TS2741 | Duplicates 100073 (missing property). |
| TS18048 | Duplicates 100075 (possibly undefined). |
| TS2554 | Duplicates 100079 (arity). |
| TS2540 | Duplicates 100085 (readonly violation). |
| TS2564 | Duplicates 100086 (definite assignment). |
| TS2366 | Duplicates 100078 (non-exhaustive switch; the existing checker reports it as a missing return statement instead). |

`--sound` is meant to be used alongside `--strict`, not instead of it
(parent decision 2); this filter is what makes that combination usable,
since default-on `noImplicitAny` otherwise contradicts sound mode's
inference on every unannotated binding. Left unfiltered on purpose: the
existing checker's `never[]`-typed evolving-array behavior on an untyped
`[]` literal, since it lacks the polymorphic-mutable-cell hole sound
mode's monomorphic-array rule closes (§A) — both diagnostics there is
expected, not a defect.

## A. Core algorithm

**Decision: plain HM unification (Algorithm J), mutable union-find type
variables, Rémy/OCaml levels for generalization, plus a separate
`isSubtype` check invoked at defined syntactic boundaries.**

**Rejected: Simple-sub-style biunification** (type variables carrying
polarity-tagged upper/lower bound sets, a `constrain` function, and a
coalescing/simplification pass to produce printable types).

### Why plain unification, given the research recommends Simple-sub

The research document recommends Simple-sub for TypeScript in general. That
recommendation is conditioned on structural records. This prototype's
parent decision already rejects structural records: every interface, class,
alias, and enum is nominal, matched by declared identity, not by field
shape. Once records are nominal with exact match, the problem that
biunification exists to solve — principal types under *structural*
subtyping — is not present in Phase 1's scope.

What remains needing more than equality:

| Need | Handled by |
|---|---|
| Union widening at a boundary | `isSubtype`, one case |
| Literal widening at a boundary | `isSubtype`, one case |
| Function parameter contravariance | `isSubtype`, one case |
| Nominal constructor declared-site variance | `isSubtype`, one case, driven by the constructor's own declared variance (§C) |

All four fit a small, separate `isSubtype(sub, sup Type) bool`, called only
at known points: a call argument against its parameter, a `return`
expression against the declared or inferred return type, an assignment
against a variable's or field's type, an object literal against its
expected nominal type. This is exactly bidirectional/Local Type Inference
(LTI) — what TypeScript itself already implements, rated "best in class"
for error quality in the research comparison table, because a failure
names one concrete boundary, not a conflict between two bound sets.

The HM core (mutable type variables, levels, occurs check, the relaxed
value restriction, isorecursive nominal types) is identical either way —
both approaches need it. The difference is confined to how "A can stand in
for B" is decided: as bounds threaded through the whole solver, or as one
localized check at fixed points.

Cost of biunification for a first prototype: its own author states most of
the implementation weight is in the *coalescing/simplification pass*
needed to turn bound sets back into a human-readable type — required here
anyway, since parent decision 6 needs an inferred-type printer. Under plain
unification, printing is a direct structural walk (nominal names are
already fixed); under biunification, printing needs that pass to be
correct first — the highest-risk, least-tested part of any from-scratch
Simple-sub port, buying nothing here that nominal identity does not
already provide.

**What is given up: less than the original draft claimed.** Running
`function firstOf<T>(a: T, b: T): T { return a }; const c = firstOf(1,
"x")` against a real build shows today's TypeScript already rejects it
(`TS2345`, via `getCommonSupertype`'s leftmost-candidate rule). So plain
unification giving the same answer is parity with `strict`, not a
sound-mode regression — the advertised "principal-types sacrifice" was
never real for this program. The one genuine gap surfaces earlier: an
*unannotated* parameter used at a concrete boundary, e.g. `declare
function log(x: string | number): void; const f = (x) => log(x)`. `x`
gets a fresh `TypeVar`, and the boundary asks `isSubtype(TypeVar,
Union{string, number})`. Without a `TypeVar` case this rejects the
design's own flagship idiom; the case added above (unify the variable
with the boundary type) accepts it, at the cost of resolving `x` to
exactly `string | number` instead of keeping it polymorphic — the real,
named restriction, flagged again in §N, and per the stop rule above the
trigger for revisiting Simple-sub later if it proves painful.

**Independent support.** Safe TypeScript (POPL 2015) formalizes nominal
interfaces beside structural ones without biunification (runtime RTTI
tagging instead) — nominal identity and constraint-solving style are
separable concerns. Hegel, a shipped from-scratch HM checker with no
biunification, already gives `const id = (x) => x` full let-polymorphism
by plain declaration-based inference — the same payoff chosen here (test 1,
§L), demonstrated in practice, not just in theory.

### Data structures

```go
type Type interface{ isType() }

type Primitive struct{ Name string } // "number","string","boolean","undefined","null","void","never"

type Literal struct {
    Base  *Primitive // widening target
    Value any        // string, float64, or bool
}

// Mutable, union-find-style. No separate "rigid" vs "flexible" split;
// levels do that job (see Generalization below).
type TypeVar struct {
    id       int
    level    int
    instance Type // nil until unified; the union-find "representative"
}

type Param struct {
    T        Type
    Optional bool
}

type Func struct {
    Params []Param
    Ret    Type
}

type Array struct {
    Elem     Type
    ReadOnly bool
}

// One Constructor per interface/class/enum/object-type-alias declaration.
// Decl is the nominal identity: two Constructors are the same type iff
// they point at the same declaration node.
type Constructor struct {
    Decl     *ast.Node
    Name     string
    TypeArgs []Type
}

type Union struct{ Members []Type } // flat, deduplicated, never nested

// Marker, not singleton: carries where it came from, so a future audit
// report or per-file gate can distinguish sources. Phase 1 has exactly one
// provenance value in practice (see §I); the field costs nothing now and
// avoids a breaking change when Phase 2 adds import/`.d.ts` provenances.
type Any struct{ Provenance ProvenanceTag } // see §I

// A generalized let-binding: forall Vars. Body
type Scheme struct {
    Vars []*TypeVar
    Body Type
}
```

Variance for a `Constructor`'s type parameters is not stored per instance.
It is looked up on `Decl`'s own declared type parameter list (§C) at the
moment `isSubtype` compares two instances of the same constructor.

### Unification

Standard Robinson unification on `TypeVar`s: `prune`/`find` (path
compression), `bind`, occurs check. No bound sets. `unify(a, b Type) error`
fails as soon as two incompatible structures meet (different `Constructor`
declarations, mismatched arity, etc.) — this is exactly where TypeScript's
own error locality comes from, and why plain unification keeps it.

Level lowering at unification is the union-find analog of Simple-sub's
`extrude`: when a `TypeVar` at a deeper level unifies with a structure that
reaches an outer level, its level is lowered to the minimum of the two.
This is the standard OCaml-implementation trick and is simpler than
`extrude` because there are no bound sets to copy — only an integer to
adjust.

### `isSubtype`

```go
func isSubtype(sub, sup Type, seen *recursionGuard) bool
```

- `TypeVar` case (both sides pruned first via `find`): if `sub` and `sup`
  prune to the same variable, true. If exactly one side is an unbound
  variable (including both being unbound), call `unify(theVar,
  theOtherType)` and return whether it succeeded. **Named Phase 1
  restriction, not an oversight**: a variable meeting a concrete boundary
  this way resolves to exactly that type — it loses any polymorphism it
  might have kept, like every other variable meeting a concrete boundary.
  If either side became `Any` through this, record a crossing per §I's
  one-direction rule — one, not two. **Stop rule:** if this case is ever
  found to need a *second*, independent bound (keeping the variable
  polymorphic while also recording a constraint on it), that is
  biunification — port Simple-sub whole rather than growing this case by
  case.
- `Primitive`/`Primitive`: equal names.
- `Literal` <: its own `Base` primitive; `Literal` <: `Literal` only if
  equal value.
- `sub` <: `Union{members}`: true if `sub` is itself a `Union` and every
  one of its members is `<:` some member of `sup` (union to the left means
  "all of mine must fit somewhere"); otherwise true if `sub` fits any one
  member (union to the right means "any one match is enough").
- Anything <: `Primitive{"void"}`: unconditionally true, in return
  position only (a function that returns something is a subtype of one
  declared to return `void` — the value is simply dropped; §D).
- `Func`: contravariant on parameters (`sup.Params[i].T <: sub.Params[i].T`
  for every one of `sup`'s required positions, matched against `sub`'s
  parameter at the same index, §D), covariant on return (`sub.Ret <:
  sup.Ret`, using the `void` case above when `sup.Ret` is `void`). `sub`
  may declare **fewer** parameters than `sup` — a shorter callback is a
  subtype of a longer one, since unused trailing arguments are silently
  dropped, never a crash (§D); `sub` may never declare *more* required
  parameters than `sup`, since the caller would then not supply them.
- `Array`: if `sup.ReadOnly`, covariant (`sub.Elem <: sup.Elem`, and `sub`
  may be mutable or readonly); if `sup` is mutable, `sub` must also be
  mutable **and** its element type must be mutually `isSubtype` with
  `sup`'s in both directions (the Phase 1 definition of element-type
  equality for two mutable arrays, rather than a separate identity check)
  — a readonly array is never assignable to a mutable one, regardless of
  element type, because the receiver could otherwise write through what
  the caller believes is read-only (§H).
- `Constructor`: `sub.Decl == sup.Decl` is required (nominal identity), or
  `sub.Decl` transitively `extends`/`implements` `sup.Decl` (§B, §G), using
  `supertypeInstantiation` below to compute `sub`'s type arguments at
  `sup`'s declaration. Type arguments are then compared per the
  parameter's declared variance: covariant → `isSubtype(subArg, supArg)`;
  contravariant → the reverse; invariant → both directions.
- `Any`: true in both directions, unconditionally. Recording a crossing is
  **not** symmetric — see the one-diagnosed-direction rule in §I: only
  `Any` flowing into a concrete type is recorded; a concrete value flowing
  into `Any` is silent.
- Anything else: false.

**Cycle guard.** Two nominal types can be mutually recursive (`interface
Node { next: Node | null }`). `seen` is a stack of `(*ast.Node, *ast.Node,
direction)` triples currently being compared, where `direction` is
`sub-of` or `super-of` — the direction is part of the key because a mixed-
variance recursive type could otherwise coinductively assume the opposite
direction's conclusion. If a triple is already on the stack, `isSubtype`
returns true for it and continues — the standard, safe technique for
recursive type comparisons (a coinductive assumption: if comparing `Node
<: Node` requires comparing `Node <: Node` again in the same direction with
no progress in between, the recursion itself is the proof). Because
identity is nominal, there is no equirecursive unrolling and no
synthesized `μα.τ` to construct.

**Supertype instantiation.** `sub.Decl` extending or implementing
`sup.Decl` is not enough alone — type arguments must carry along the
chain. `supertypeInstantiation(subDecl *ast.Node, subArgs []Type, supDecl
*ast.Node) []Type` walks `subDecl`'s `extends`/`implements` clauses
(recorded at `declare.go` time as a substitution from `subDecl`'s own type
parameters to the arguments written there), composing substitutions until
it reaches `supDecl`. Example: `class DogBox implements Box<Dog>` records
"`Box`'s `T` := `Dog`"; comparing `DogBox` against `Box<Animal>` calls
`supertypeInstantiation(DogBox, [], Box)`, returning `[Dog]`, only then
compared against `Animal` under `Box`'s declared variance (test 16, §L).

**Operator typing.** Sound mode does not special-case operators beyond one
small, fixed table; every other expression form goes through ordinary
inference:

| Operator | Rule |
|---|---|
| `+` | `number + number -> number`; `string + anything -> string` (JS string coercion, kept as-is); any other combination is 100070 (not supported in sound mode yet) rather than a silently invented type |
| `-`, `*`, `/`, `%`, `**` | both operands `number`, result `number` |
| `++`, `--` (postfix/prefix) | operand `number`, result `number` |
| `<`, `<=`, `>`, `>=` | both operands `number` or both `string`, result `boolean` |
| `===`, `!==` | any two types, result `boolean` (equality itself is never a type error; see §E for what it narrows) |
| `&&`, `\|\|` | `A && B` is `B`'s type (narrowed by `A`'s truthiness, §E); `A \|\| B` is `Union{A-without-null/undefined, B}` |
| `!` (logical not) | operand any, result `boolean` |

### Generalization and instantiation

Levels exactly as in the research recommendation. Entering a `let`/`const`
right-hand side raises the level by one; every `TypeVar` created while
checking that expression gets the new level. At the end, `generalize`
collects every free `TypeVar` reachable from the inferred type whose level
is deeper than the enclosing scope's level, and turns them into a `Scheme`.
`instantiate` creates fresh `TypeVar`s for a `Scheme`'s bound variables on
every use.

**Value restriction: Phase 1 generalizes function literals and schemes
only.** A council review found the original draft's shortcut — treating
every array or object literal as an unconditional syntactic value — reopens
the classic polymorphic-mutable-cell hole: `let box = { data: [] };
box.data.push(1); const s: string = box.data[0]; s.toUpperCase()` would
generalize `box`'s field to `forall T. T[]`, let `push(1)` instantiate `T =
number` at one use and the read instantiate `T = string` at another, and
crash. That shortcut is deleted. The Phase 1 rule is deliberately narrow:

- Generalize a `let`/`const` binding **only if** its right-hand side is
  exactly a function or arrow literal, or an identifier that already names
  a generalized scheme (so re-exporting a polymorphic function under
  another name stays polymorphic).
- Every other right-hand side — an array literal, an object literal, a
  call, an operator expression, anything else — is **not generalized**.
  Its `TypeVar`s are left at the enclosing level and resolved by ordinary
  unification as the rest of the enclosing scope uses the binding (the
  standard ML "weak" or monomorphic type variable: whatever it is
  consistently used as, later inconsistent uses are plain unification
  failures, reported as usual, not a new diagnostic).
- If a monomorphic variable is never constrained by anything before the
  end of the file, it prints as the placeholder `?` (§M) — this is a
  print-completeness gap, not an error, and emits no diagnostic.
- The polarity walk (checking whether a type parameter occurs only
  covariantly or only contravariantly, the *relaxed* half of the relaxed
  value restriction) is **Phase 2**. Phase 1 has no case where it would
  even apply, since nothing but function literals and scheme-identifiers
  generalize in the first place.
- **Mutable containers are invariant, full stop, independent of this
  rule.** The element type of a mutable `T[]` (§H) and the type of a
  writable field (§B) are both invariant positions — this is not a
  consequence of skipping the polarity walk, it is `isSubtype`'s array and
  `Constructor` rules directly, and it holds even where a future polarity
  walk might otherwise be tempted to call a mutable position "covariant
  enough."

`let x = []` therefore stays monomorphic in Phase 1: its element type is
whatever the first consistent use fixes it to, and a later inconsistent
use is an ordinary type error, not a silent hole.

Example:

```ts
function id<T>(x: T): T { return x }
const a = id(1)        // ACCEPT: number
const b = id("x")      // ACCEPT: string, same `id`, two instantiations
```

Rejected example, matching `strict` today (not a sound-mode-specific
restriction — see above):

```ts
function firstOf<T>(a: T, b: T): T { return a }
const c = firstOf(1, "x") // REJECT 100071: T is fixed to 1 by the first
                          // argument; "x" does not unify with it
```

## B. Nominal records

**Decision: bidirectional first, unique field-name match as the fallback,
and no anonymous structural record ever results from either path.** When
an object literal is checked against a known expected type (a parameter, a
variable annotation, a return position, another literal's field), it
becomes that nominal type directly. When the expected type is a `Union`,
resolve it first: exactly one member must be an object-typed `Constructor`
whose required fields are a subset of the literal's keys; if none or more
than one member qualifies, that is 100090 or 100089 respectively, same as
the no-expected-type case below.

When no expected type is in scope (or resolves to nothing usable), the
literal's field-name set is matched against every declared
`interface`/object-type-alias in the file, using this precise rule: a
candidate type matches if `required(candidate) ⊆ keys(literal) ⊆
required(candidate) ∪ optional(candidate)` — every required field is
present, and every present field is either required or optional on the
candidate, so an unrelated interface that merely happens to share a subset
of names is not a match. **Exactly one** match: the literal becomes that
nominal type. **Zero** match: diagnostic 100090 — the literal does
**not** silently become an anonymous structural record; Phase 1 has no
such type (that would reopen the structural fallback this section's
rejected alternatives close), so the user annotates instead. A future
per-site anonymous nominal type for this case is a real Phase 2 candidate
(§K), needing its own printer and `isSubtype` rules. **More than one**
match: diagnostic 100089 ("ambiguous").

Do not confuse this with the *type-position* anonymous-literal rule below
(`{a: number}` written where a type, not a value, is expected): that rule
always succeeds, per syntactic occurrence; this one can fail, because it
matches an actual value literal's fields against a fixed, pre-existing set
of declared nominal types.

**Inherited members count as declared.** A literal checked against `Dog2
extends Animal2` may supply fields declared on `Animal2`; the excess/
missing rules below apply to the union of `Dog2`'s own members and every
ancestor's, not `Dog2`'s own member list alone.

Rejected alternatives:

- **OCaml-style field-match only, no bidirectional step.** Fails the most
  common idiom: passing an object literal directly as a function argument
  or a `return` value, which is exactly where an expected type is already
  known and should be used first.
- **Require an explicit annotation or constructor call always.** Closes
  every hole cleanly but breaks the single highest-ecosystem-impact idiom
  identified in the feature catalog (F9: "most object-literal code is
  affected"). Not worth the ergonomic cost for a prototype whose value is
  elsewhere (closing real soundness holes), not in maximal strictness on
  every literal.

### Rules

**Excess and missing properties.** Exact match. A field in the literal not
declared on the target type is an error (no bypass — a spread-built
literal `{...other, extra: 1}` is itself an object literal expression and
gets the identical check, so the historical spread bypass, F10, does not
exist as a separate code path to bypass through):

```ts
interface Point { x: number; y: number }
interface ExtraPoint { x: number; y: number; z: number }
const p: Point = { x: 1, y: 2, z: 3 } // REJECT 100072: excess property 'z'
const extra: ExtraPoint = { x: 1, y: 2, z: 3 } // ACCEPT: matches ExtraPoint
const q: Point = { ...extra }                  // REJECT 100072: same check, no bypass
```

A declared, non-optional field missing from the literal is an error:

```ts
const r: Point = { x: 1 } // REJECT 100073: missing property 'y'
```

**Optional properties.** `a?: T` means: the field may be omitted, or
present with a value of type `T`, or present with the explicit value
`undefined`. Reading it off a value of the type always yields `T |
undefined` (this is `exactOptionalPropertyTypes`, F84, made mandatory, not
a flag):

```ts
interface Config { retries?: number }
const c1: Config = {}                 // ACCEPT
const c2: Config = { retries: 3 }     // ACCEPT
const c3: Config = { retries: undefined } // ACCEPT
function f(c: Config) { return c.retries + 1 } // REJECT 100075: possibly undefined
```

**Readonly.** Field-level, checked at the point of assignment (a
`PropertyAccessExpression` on the left of an assignment whose declared
field is `readonly`). A `readonly` field of array type is implicitly
`readonly T[]` (§H). Deep readonly propagation into a field's *own* nested
object fields is deferred to Phase 2 — Phase 1 only stops direct
reassignment of the field itself, not further-nested mutation through it:

```ts
interface Box { readonly items: number[] } // items: readonly number[]
function corrupt(b: Box) { b.items = [] } // REJECT 100085
```

**Methods on interfaces.** No bivariance exception. `m(x: T): U` and `m:
(x: T) => U` produce the identical `Func` member type and the identical
contravariant check (§D).

**Interface `extends`.** Nominal subtyping between declared constructors,
by declaration only, checked once at the `extends` clause: every member
the child adds is unconstrained; every member the child overrides must be
contravariant/covariant-compatible with the parent's version (an ordinary
override check, the same one Java and Kotlin apply). No structural
fallback — two interfaces with identical members and no `extends` relation
are unrelated types:

```ts
interface A { x: number }
interface B { x: number }
let a: A = { x: 1 }
let b: B = a // REJECT 100080: same fields, not nominally related
```

**Anonymous object type literals in a type position** (`{a: number}` used
as a type, not declared via `interface`/`type`). Decision: a fresh
anonymous nominal type, one per syntactic declaration site. Rejected
alternative: treat it as sugar for an implicit alias, reused structurally
by shape at every other occurrence of the same text — rejected because
that reopens structural comparison (F11) through the back door. The fix
for wanting to reuse a shape is one line: name it.

```ts
function f(p: { a: number }) {}
function g(p: { a: number }) {}
f(g as any) // irrelevant; the point: f's and g's parameter types are
            // two distinct anonymous nominal types, not the same type,
            // even though the text is identical
type P = { a: number }
function h(p: P) {}
function k(p: P) {}
// h and k share one nominal type P — ACCEPT to pass one's argument to the other
```

**Type aliases of object types.** `type Point = {x:number,y:number}`
becomes its own `Constructor`, identical in every respect to `interface
Point {...}` (F13). `type` and `interface` are fully interchangeable for
object shapes in Phase 1. A `type` alias of a non-object type (`type ID =
string`) stays transparent — it never gets a `Constructor`, since sound
mode does not nominal-type primitives.

## C. Generics

**Declared-site variance, default invariant.** A type parameter is
invariant unless the declaration marks it `in` (contravariant) or `out`
(covariant). Rejected alternative: infer variance from usage, today's
TypeScript default. Rejected because usage-based inference needs a
whole-program occurrence analysis that a file-local Phase 1 cannot do, and
because the research document's own recommended algorithm fixes variance
at the declaration for exactly this reason.

```ts
interface Box<out T> { get(): T }
class DogBox implements Box<Dog> { get() { return new Dog() } }
const b: Box<Animal> = new DogBox() // ACCEPT: T is declared out (covariant)

interface Cell<T> { get(): T; set(v: T): void } // T defaults invariant
class DogCell implements Cell<Dog> { get(){return new Dog()} set(v:Dog){} }
const c: Cell<Animal> = new DogCell() // REJECT 100071: T is invariant here
```

**Constraints (`extends`).** Phase 1 supports a constraint only on a
function/method type parameter used to justify a member access
(`function f<T extends {id: number}>(x: T) { return x.id }`), checked as
an ordinary `isSubtype` bound at each instantiation. Interface/class type
parameters that are both constrained and variant are deferred to Phase 2 —
the interaction (the constraint must hold at every substitution site, not
just the declaration) is real extra work not needed for Phase 1's simpler
cases.

**Defaults.** `<T = Foo>` is kept as pure convenience: an omitted type
argument substitutes `Foo` (F33).

**Variance validity: the declared variance is checked, not trusted.** A
declared `in`/`out` used but never verified is unsound on its own terms:
`interface Tree<out T> { value: T; children: Tree<T>[] }` declares `T`
covariant, but `children` is a mutable array field, invariant by §H — an
`out` here is simply wrong, not a stricter opinion the checker may trust
silently. `declare.go` runs a variance-validity pass once per generic
declaration: walk the body, and for each type-parameter occurrence record
its *actual* variance —

| Occurrence | Actual variance |
|---|---|
| Return type position, or a `readonly` field's type | covariant |
| A method or plain function parameter position | contravariant (flips the enclosing polarity) |
| A mutable (non-`readonly`) array element, or a writable (non-`readonly`) field | invariant |
| Any parameter combining more than one of the above | invariant (the least permissive wins) |

— then reject if the declared variance is **more permissive** than the
computed actual variance (`out` where actual is invariant or
contravariant; `in` where actual is invariant or covariant; the default
invariant is always safe and never rejected). New diagnostic 100092.

```ts
interface Tree<out T> { value: T; children: Tree<T>[] }
// REJECT 100092: T is declared 'out' (covariant), but `children`'s
// mutable array element position makes T's actual variance invariant
```

## D. Functions

**Arity.** A `Func` has a fixed run of required `Param`s, then a trailing
run of optional ones (parse-time syntax already forbids a required
parameter after an optional one). Call-site arity (how many arguments were
actually given) is checked separately from parameter *type* checking:

```ts
function f(a: number, b: number) {}
f(1) // REJECT 100079: expected 2 argument(s), but got 1
```

**Optional parameters.** `a?: T` has type `T | undefined` inside the
function body, exactly like an optional property (§B), and needs
narrowing before use (F8, kept):

```ts
function greet(name?: string) {
  return name.length // REJECT 100075: possibly undefined
}
```

**`void` return, and arity permissiveness — kept as safe permissiveness.**
A callback slot typed `() => void` accepts a function that returns a real
value (the value is dropped, never a crash); a slot typed `(a: number, b:
number) => void` accepts a callback with fewer declared parameters
(unused trailing arguments, never a crash). Both are explicit "keep"
decisions (F41): neither can cause a runtime failure by itself, unlike the
holes sound mode closes elsewhere.

```ts
const cb: () => void = () => 42                 // ACCEPT
const cb2: (a: number, b: number) => void = (a) => {} // ACCEPT
```

**Methods vs. function-typed properties.** Both spellings produce the same
`Func` and the same contravariant check (§B). No bivariance anywhere.

**`this`.** A method referenced anywhere except as the callee of a call on
its own receiver (`obj.m(...)`) is a detached value and must be an arrow
function, not a `method(){}` (F86, F40). Phase 1 restriction: this applies
even to a method that declares an explicit `this: T` parameter — verifying
that annotation against every call site that later re-attaches the
reference is real flow work deferred to Phase 2. Two syntactic forms are
exempt, because each re-attaches `this` at the reference site itself, with
no detachment ever occurring: `obj.method.bind(obj)`, and a wrapper arrow
that calls the method on its own receiver, `(...args) => obj.method(...args)`.
A bare `const f = obj.method` is still rejected — nothing re-attaches it.

```ts
class Counter {
  count = 0
  inc = () => { this.count++ }   // arrow: safe to detach
  bad() { this.count++ }         // method: not safe to detach
}
const c = new Counter()
const f1 = c.inc               // ACCEPT
const f2 = c.bad                // REJECT 100087
const f3 = c.bad.bind(c)        // ACCEPT: bound, `this` re-attached at the reference
const f4 = () => c.bad()        // ACCEPT: wrapper calls on its own receiver
```

(If Phase 1 implementation time runs long, this rule — §D, test 30, code
100087 — and class field definite-assignment — §G, test 31, code 100086 —
are the first two cuts: both are flow analyses independent of the core
type system, and each is the sole consumer of its own diagnostic.)

**Overloads.** Rejected in Phase 1. A second signature for the same
function/method name gets the blanket "not supported in sound mode yet"
diagnostic. Rejected alternative: model overloads now as an ordered
signature intersection (research's own "needs-extension" tag on F21/F36) —
real dispatch-by-shape machinery, out of proportion for a file-local
prototype; deferred to Phase 2.

**Arrow vs. function declarations.** Identical `Func` typing. The only
difference is `this`-binding (arrows close over the enclosing `this`,
exempting them from the detachment check above) and hoisting (already
handled by the existing binder; sound reuses it for name resolution, §M).

**Higher-order functions / let-polymorphism.**

```ts
function map<A, B>(xs: A[], f: (a: A) => B): B[] {
  const out: B[] = []
  for (const x of xs) out.push(f(x))
  return out
}
const lens = map(["a", "bb"], (s) => s.length) // number[]
const upper = map(["a", "bb"], (s) => s.toUpperCase()) // string[]
```

## E. Unions, literals, narrowing, exhaustiveness

**Representation.** `Union{Members []Type}`, flat and deduplicated. Members
are primitives, literals, or nominal `Constructor`s — never bare anonymous
object shapes, since those have no structural identity outside their own
declaration site (§B).

**Unions only appear where written.** An explicit union type annotation is
always valid anywhere a type is expected. What is restricted is
*inference* spontaneously producing a union for an unannotated binding
(e.g., merging the two branches of a ternary): Phase 1 requires an
annotation in that case, the direct consequence of choosing plain
unification over biunification in §A.

```ts
let x = cond ? 1 : "a"                 // REJECT 100081: cannot infer
let y: number | string = cond ? 1 : "a" // ACCEPT
```

**Narrowing supported in Phase 1:** `typeof` on primitives; `===`/`!==` on
a literal-typed discriminant property of a nominal interface union;
truthiness for `T | undefined` and `T | null`; `instanceof` for nominal
classes; and `!= null`/`!== null`/`!== undefined` (and their positive
counterparts) on `T | undefined` and `T | null`, which several Phase 1
examples already rely on and which is not a variant of truthiness — it
narrows without excluding other falsy values of `T` itself (`0`, `""`,
`false`), unlike a bare truthiness check. **Not supported in Phase 1:**
`in`-based narrowing (F47) — it needs a field-presence rule that belongs to
row polymorphism, out of scope until Phase 2.

Narrowing a generic type parameter works the same way as narrowing a
concrete type: `T | undefined`, where `T` is itself an unresolved type
parameter, narrows to `T` under a `!= null` (or truthiness) check, exactly
as `string | undefined` would narrow to `string` — the parameter being
unresolved does not change the narrowing rule.

```ts
function f(x: string | number) {
  if (typeof x === "string") x.toUpperCase() // ACCEPT
}
function firstOrDefault<T>(x: T | undefined, def: T): T {
  if (x != null) return x // x : T here, narrowed from T | undefined
  return def
}
```

**Literal widening in `let` and `const`.** `let` widens a literal
right-hand side to its base primitive (`let mode = "dark"` gives `mode:
string`); `const` keeps the literal type (`const mode = "dark"` gives
`mode: "dark"`), matching today's TypeScript and `as const`'s role as the
explicit override for `let`.

**Exhaustiveness, and how closedness is established (research open
question 6, answered) — closedness is semantic, not syntactic.** A
`switch` over a union's discriminant, or over an enum, must be exhaustive,
with no `default: assertNever(...)` trick required (F44). The union being
switched over must ultimately trace back to a **named type alias
enumerating its members at one declaration site** — but "ultimately" is
load-bearing: closedness is checked against the switched value's *current*
type at the switch statement, after any narrowing already applied on the
paths that reach it (an early return, an `if`/`else`, a prior `typeof`
check), not against the original alias's full member list read
syntactically off the switch. A council review's own example is exactly
this idiom — narrow away one member with an early return, then switch
exhaustively over what remains:

```ts
interface Circle { kind: "circle"; r: number }
interface Square { kind: "square"; s: number }
type Shape = Circle | Square // the named, closed union

function area(s: Shape): number {
  switch (s.kind) {
    case "circle": return Math.PI * s.r ** 2
    case "square": return s.s * s.s
  }
} // ACCEPT: exhaustive

function areaBad(s: Shape): number {
  switch (s.kind) { // REJECT 100078: missing case for "square"
    case "circle": return Math.PI * s.r ** 2
  }
}
```

Rejected alternative: treat any inline union of tagged nominal interfaces,
assembled ad hoc at the switch site, as automatically exhaustive-checkable.
Rejected because nothing then stops a second, slightly different ad hoc
union of the "same" tags existing elsewhere with no compile-time link
between the two — closedness must be one fixed, named enumeration, not a
coincidence of what is in scope. The named-alias requirement costs one
extra line.

## F. Enums

**Closed nominal sum type.** `enum E { A, B }` gives one `Constructor` with
two singleton members, `E.A` and `E.B`, each usable as its own narrower
type (`type OnlyA = E.A`, F55, unchanged).

**Numeric interop: none implicit.** No number is assignable to an enum
type without going through the enum's own members or an explicit crossing
through `Any` (§I). This directly answers research's open question 9: no,
sound mode does not keep implicit numeric interop, even at the boundary —
crossing must be visible.

```ts
enum Status { Open, Closed }
const s: Status = 5 // REJECT 100084: numeric literal not assignable to enum
function fromCode(n: number): Status {
  return n as Any as Status // ACCEPT: explicit, recorded crossing (§I)
}
```

**String enums.** Already closed and sound; kept as-is (F52).

**Const enums.** Rejected in Phase 1 (blanket "not supported" diagnostic).
Their whole justification is cross-module inlining trust, which does not
even arise yet since Phase 1 has no modules; revisit in Phase 2 once
cross-file checking exists, and decide there whether it is worth the
trust assumption at all (research recommends restrict-or-reject
permanently).

**Enum declaration merging.** Rejected — sound-mode's own enum
declarations are never ambient, so there is nothing to merge into.

## G. Classes

**Nominal by declaration**, using the same brand identity `#private`
fields already give today (F15, F25) — generalized to every class, not
just ones using `#private`.

**Fields and constructors.** Every non-optional field must be definitely
assigned on every path through the constructor before it returns (the flow
check covers straight-line and `if`/`else` code only; a loop- or
helper-method-based init gets "not supported yet" instead of a false
accept). Bare `!` field assertions are rejected outright (§I, F23):

```ts
class User {
  name: string
  constructor(n: string) { this.name = n } // ACCEPT: assigned on the only path
}
class Bad {
  name: string // REJECT 100086: never assigned on this path
  constructor() {}
}
```

**Methods.** Contravariant, as §D — no bivariant exception for method
syntax. This is the rule that closes the shelter example directly, once
combined with declared variance (§C):

```ts
class Animal {}
class Dog extends Animal { bark() {} }
class Cat extends Animal {}
interface Shelter<in T> { adopt(a: T): void } // no constraint: constrained
                                               // AND variant is Phase 2 (§C)
class DogShelter implements Shelter<Dog> { adopt(a: Dog) { a.bark() } }
const s: Shelter<Animal> = new DogShelter() // REJECT 100071:
  // Shelter's T is declared 'in' (contravariant); Shelter<Dog> is not a
  // Shelter<Animal> — the substitution direction the unsound example
  // relied on is exactly the one variance forbids.
```

**`implements`.** Nominal conformance, checked once at the clause, with
the same override-compatibility rule as `extends` (§B).

**`extends` (class inheritance).** Nominal, single, linear — unchanged
from today's JS/TS rule (Keep).

**Private fields.** Brand mechanism, kept (F15).

**Out of Phase 1** (blanket diagnostic, revisited in K): decorators,
abstract classes/members, static-side generics, mixins, getters/setters
with divergent types.

## H. Arrays and mutability

**Mutable arrays are invariant in their element type. `readonly T[]` is
covariant.** This directly closes F58:

```ts
function fill(a: (string | number)[]) { a[0] = 1 }
const dogs: string[] = ["a"]
fill(dogs) // REJECT 100083: string[] is invariant, not assignable to (string|number)[]

function readAll(a: readonly (string | number)[]) {}
readAll(dogs) // ACCEPT: readonly is covariant
```

**`let` vs. `const` is irrelevant to array variance.** Variance is a
property of the array's own declared type (`Dog[]` vs `readonly Dog[]`),
not of the binding's mutability. `const dogs: Dog[]` still holds a mutable
array value (`push`/`pop` exist on it), so it is still invariant — this is
exactly why the classic covariance hole uses `const` in its own example.

**Assignment compatibility, spelled out precisely** because the direction
is easy to get backwards: mutable-to-mutable requires an identical element
type; mutable-to-readonly is covariant (one direction only, since a
`readonly` view can never be written through); **readonly-to-mutable is
never allowed**, even with an identical element type, because the receiver
could then mutate what the caller believes is unwritable.

**Generalization, interaction with H.** See §A: Phase 1 generalizes only
function/arrow literals and identifiers already bound to a scheme, so an
array literal's binding — `let empty = []` — is never a generalization
candidate in the first place, mutable or not. Its element type is a plain
monomorphic `TypeVar`, resolved by whatever the first consistent use fixes
it to; array invariance (above) is what then makes a later, inconsistent
use a type error instead of a silent hole.

## I. Assertions and escape hatches

**`as`.** Allowed only between two types already related by `isSubtype` in
either direction — a narrowing or widening assertion within a subtype
chain, never between unrelated types:

```ts
class Animal {} class Dog extends Animal {}
const a: Animal = new Dog()
const d = a as Dog // ACCEPT: Dog <: Animal, a valid narrowing direction

const raw: string = "x"
const n = raw as number // REJECT 100074: string and number are unrelated
```

An unrelated-type conversion must go through the tracked `Any` boundary
explicitly (`raw as Any as number`), which records the crossing (below)
instead of silently succeeding.

**`!` (non-null assertion).** Rejected outright (F63). Phase 1 requires
either a narrowing check or an explicit crossing through `Any`:

```ts
function f(x?: string) { return x!.length } // REJECT 100077
function g(x?: string) { if (x != null) return x.length } // ACCEPT
```

**`any` as a tracked boundary marker (not top/bottom), with provenance, and
exactly one diagnosed direction.** `isSubtype(Any, T)` and `isSubtype(T,
Any)` both hold unconditionally — no cast required, for ergonomics. A
crossing on *both* directions double-counts: a single `let x: any = "forty
two"; useNumber(x)` would produce two diagnostics when only one is a real
loss of checking. **Only `Any` flowing into a concrete type is recorded**
— at a call argument, an assignment, a `return`, or via `unify`/the
`isSubtype` `TypeVar` case above. A concrete value flowing *into* `Any` is
silent: it was fully checked before the assignment, and it is `Any` doing
the receiving that becomes unchecked from that point on — the later
crossing is what reports that loss. Each crossing carries file, position,
the two types, and a `ProvenanceTag` for where the `Any` came from — Phase
1 needs only `ExplicitAnnotation` (an `: any` written in the file under
test, the only source Phase 1 has); the field exists now so Phase 2 can
add `UntypedImport`/`UntypedParameter` later without a breaking change,
and so crossings can drive a future "unsoundness surface" audit report.
This stays contained in Phase 1: it fires only where a user's own
`any`-typed value reaches a concrete boundary, not across a file's worth
of ambient interop.

```ts
let x: any = "forty two"        // silent: concrete "forty two" into Any
function useNumber(n: number) { return n.toFixed(1) }
useNumber(x) // REJECT 100082: Any flows into useNumber's concrete parameter
```

**Why static-only for Phase 1 (and likely well beyond it).** Safe
TypeScript's own RTTI-based checks cost roughly 15% overhead on real code
even at their cheapest; Typed Racket's full contract boundaries measured a
mean of over 30x and a worst case of over 100x. Combined with the parent's
fixed architecture (diagnostics only, no codegen), this is concrete
evidence for staying static-only well beyond Phase 1 — a real
implementation would have to clear that cost bar first, not just note it.

**Per-file adoption sigil: real, but not Phase 1's problem.** A
Sorbet-style per-file strictness sigil (letting a codebase choose, file by
file, between this permissive-but-tracked treatment and a stricter
mandatory-narrowing one) layers on top of the parent's fixed `Sound
Tristate` option without conflicting with it, but has no substance until
there is more than one file to differentiate — see §K's Phase 2 workstream
for the full adoption story and its non-negotiable rules.

**Definite assignment `!` on class fields.** Covered in §G: rejected, a
constructor-checked field is required instead.

## J. Diagnostics

All new codes live in `tsc/internal/diagnostics/extraDiagnosticMessages.json`,
starting at 100069 (next free as of this writing — re-verify immediately
before the first real edit; other tasks in this checkout may claim higher
codes concurrently). Category `Error` unless noted. Regenerate with `go
generate ./...` in `tsc/`, then `dprint fmt` the generated files.

**Message texts must be unique across both message tables, not just their
codes.** The generator merges `extraDiagnosticMessages.json` into the same
table as the canonical `diagnosticMessages.json` by **code**, but derives
each generated Go variable's **name** from the message **text**. Four of
the original texts collided word-for-word with an existing message at a
different code (TS2322, TS2353, TS18048, TS18047), producing two identical
top-level Go `var` declarations in one package — a compile error, not a
silent renumbering. All four are reworded below with a `"Sound mode: ..."`
prefix, sufficient since the merge key is the code, not the text prefix.

**100071 vs. 100080.** Both report an `isSubtype` failure between two
`Constructor` types. Use 100080 only when both sides are **record-shaped**
(`interface`, `class`, or object-type alias — never `enum`) with the exact
same field-name set: the "these look interchangeable but aren't" case. An
enum-to-enum mismatch is always 100071, even with coinciding member names
(test 13) — an enum member's identity is its own singleton, not a
field-name match. 100071 covers everything else: enums, and records
sharing only some field names with the other side.

| Code | Message | Reported node | Rule |
|---|---|---|---|
| 100069 | "Enable the sound type checker." (category `Message`) | n/a, option description | — |
| 100070 | "Sound mode: {0} is not supported yet." | the unsupported construct's own node (e.g. the second signature of an overload set, a decorator) | Phase-1 scope boundary, parent decision 4 |
| 100071 | "Sound mode: type '{0}' is not assignable to type '{1}'." | the mismatched value's own expression node (argument, assigned value, return expression) | general `isSubtype` failure: functions, arrays, unions, generic variance, enums, and non-identical-field-set records |
| 100072 | "Sound mode: object literal may only specify known properties, and '{0}' does not exist in type '{1}'." | the excess property's assignment node inside the literal | excess property, §B |
| 100073 | "Property '{0}' is missing in type '{1}', required by '{2}'." | the object literal expression itself | missing property, §B |
| 100074 | "Type '{0}' has no subtype relation to type '{1}'; use an explicit unsafe conversion through 'any'." | the `as` expression node | unrelated-type `as`, §I |
| 100075 | "Sound mode: '{0}' is possibly 'undefined'." | the read expression (identifier or property access) | unnarrowed optional/union with undefined, §E/F5 |
| 100076 | "Sound mode: '{0}' is possibly 'null'." | the read expression | unnarrowed union with null, §E/F5 |
| 100077 | "Non-null assertions are not permitted in sound mode; narrow the type, or use an explicit unsafe conversion." | the `x!` expression node | bare `!`, §I |
| 100078 | "Switch on '{0}' is not exhaustive; missing case(s) for {1}." | the `switch` statement node | exhaustiveness, §E |
| 100079 | "Expected {0} argument(s), but got {1}." | the call expression node | arity, §D |
| 100080 | "Type '{0}' and type '{1}' have the same fields but are not nominally related." | the mismatched value's own expression node | nominal mismatch between equal-member-set constructors, §B; see the 100071-vs-100080 rule above |
| 100081 | "Cannot infer a type for '{0}'; add an explicit type annotation." | the expression with no candidate type (e.g. an unannotated ternary) | union-from-branches with no annotation, §A/§E |
| 100082 | "Value of type 'any' crosses the sound-mode boundary here ({0})." | the crossing site: the argument, assignment, or return expression where `Any` reaches a concrete type | `any` crossing, one direction only (§I); `{0}` is the crossing's `ProvenanceTag` (`ExplicitAnnotation` in Phase 1) |
| 100083 | "Mutable array type '{0}' is invariant; use 'readonly {1}[]' on the parameter or target to accept it." | the passed/assigned array expression at the call or assignment site | array covariance rejection, §H |
| 100084 | "Numeric literal '{0}' is not assignable to enum type '{1}'." | the numeric literal expression | enum numeric interop, §F |
| 100085 | "Property '{0}' is 'readonly' and cannot be assigned to." | the assignment's left-hand-side expression | readonly violation, §B |
| 100086 | "Field '{0}' is not definitely assigned in every constructor path." | the field's own declaration node | class field assignment, §G |
| 100087 | "Method '{0}' cannot be used as a detached value; assign it to an arrow function, bind it, or call it on its receiver." | the detached reference expression | `this` detachment, §D |
| 100088 | "Type '{0}' is defined in terms of itself with no nominal declaration to close the recursion." | the type declaration node | occurs-check / infinite type |
| 100089 | "More than one nominal type matches this object literal ({0}); add an explicit type annotation." | the object literal expression | ambiguous nominal inference, §B |
| 100090 | "No declared type matches this object literal's fields; add an explicit type annotation or declare a matching interface." | the object literal expression | no nominal match, §B |
| 100091 | "A closed union used in an exhaustive switch must be a named type alias of nominal members." | the `switch` statement node | closedness, §E |
| 100092 | "Type parameter '{0}' is declared {1} but is used {2} in the declaration body." | the type parameter's own declaration node | variance validity, §C |

## K. Phases

Phase boundaries follow the F-numbers in the feature catalog.

**Phase 1 (this prototype).** Primitives (F2-F6), optional properties and
parameters (F7-F8), object literals with mandatory excess-property and
missing-property checks (F9, F10), nominal interfaces and object-type
aliases with no structural fallback (F11, F13, F24, F25), classes with
fields/private/protected/parameter-properties (F14-F16, F22), non-bivariant
methods and function values with declared `this` (F38-F40), let-polymorphism
via HM inference (F34), unions and discriminated unions with the four
supported narrowing forms and mandatory exhaustiveness on named closed
unions (F42, F44-F46, F48), closed nominal enums including string enums and
member-as-type (F51, F52, F55), invariant mutable arrays and covariant
`readonly` arrays (F57, F58), `readonly` and `as const` (F60, F61), a
restricted `as` and a rejected bare `!` (F62, F63), `any` as a tracked
boundary (F1), generic constraints for member access, defaults, and
mandatory declared variance with validity checking (F32, F33, F35),
`void`-return and arity permissiveness kept as safe (F41), recursive
nominal types (F85), and — on the built-in `Array<T>` prelude constructor
only, not on user index signatures — numeric element read and write and
`for...of` iteration, with element type exactly `T` and no `T | undefined`
widening, since bounds checking is a Phase 2 concern (F59, F83) separable
from having element access at all. Every other construct — const enums,
decorators (F70-F71), overloads (F21, F36), mixins (F19), bare
`Function`/`Object` (F79), `arguments`/`eval`/`with` (F87),
declaration/global merging (F12, F54, F76-F77), user index signatures and
mapped/conditional/template-literal types (F26-F31, F90-F91), tuples (F56),
JSX (F72), modules, `.d.ts` imports, and ambient `declare` of any kind
(F73-F75, F78), abstract classes (F17), static-side generics (F18),
getters/setters with divergent types (F82) — gets diagnostic 100070.

**Phase 2.** Tuples with fixed/optional/rest elements (F56); row
polymorphism for true optional presence and mapped types (F7, F29, F84,
F80); user index signatures and array bounds beyond the prelude, always
`T | undefined` (F26, F59, F83); generic constraints combined with
variance on interfaces/classes; `in`-narrowing with a defined
field-presence rule (F47); the harder relaxed-value-restriction case for
non-literal container-returning calls (§H); flow-checked
`this`-parameter detachment (relaxing §D's Phase 1 restriction); abstract
classes (F17), static-side generics (F18); a verified-or-`Any`-by-default
treatment of imported `.d.ts` modules and ambient `declare` (F73-F75) —
the point modules and imports enter sound mode at all; and, at that same
point, a Sorbet-style per-file strictness sigil plus per-rule tsconfig
toggles for incremental adoption, with no substance before Phase 1 has
more than one file. Three rules are non-negotiable under any toggle,
because they are the load-bearing soundness fixes, not preferences:
nominal identity (§B), mutable-array invariance (§H), and the rejection of
bare `!` and unrelated-type `as` (§I). Toggleable: `this`-detachment
scope, excess-property-check scope, and utility-type phase placement.

**Owned Phase 2 workstream: nominal lib wrappers.** Real files fail at
their first import in Phase 1 by construction, so dogfooding needs
hand-written, variance-annotated nominal wrappers for the handful of
lib/`.d.ts` surfaces a dogfood project touches — starting with `Array<T>`
(already in the prelude), `Promise<T>`, `Map<K,V>`, sized to the dogfood
target, not all of `lib.d.ts`. No owner yet; a Phase 2 kickoff must assign
one, since §I's crossing rate depends on how much surface is wrapped
versus left as `Any`. Decide the `Any`-granularity question (§N item 11)
before, not during, that effort.

**Phase 3.** Overloads modeled as ordered signature intersections (F21,
F36); mixins with a real checked parameter list instead of `any[]` (F19,
F89); conditional types and `infer`, with `any` reaching one treated as an
error rather than a silent double branch (F30); decorators as checked,
typed record-to-record transforms (F70-F71); JSX props as bidirectionally
checked nominal records (F72); module augmentation restricted to trusted
ambient modules (F76-F77); a possible runtime-check compilation strategy
for the `Any` boundary (Safe TypeScript/Sorbet style), only once Phase 1's
static story is solid (research §7, option 3).

## L. Acceptance tests

Each program is 3-15 lines. ACCEPT gives the expected printed type of every
named **value** declaration (function, `let`/`const`, or a class used as a
constructor) — a pure type declaration (`interface`, `type`, `enum`) is not
itself a value and is not printed. REJECT gives the expected diagnostic
code, marked inline as a trailing comment on the node the code in §J names
as that diagnostic's reported node.

**1. Let-polymorphism.**
```ts
const id = (x) => x
const a = id(1)      // number
const b = id("s")     // string
```
ACCEPT. `id: forall T. (T) => T`.

**2. A monomorphic binding that must not generalize.**
```ts
interface Counter { inc(): number; get(): number }
function makeCounter(): Counter {
  let n = 0
  return { inc: () => n++, get: () => n } // matched to Counter via the
}                                           // declared return type (§B)
let box = makeCounter()
```
ACCEPT. `box: Counter`. The declared return type gives the returned object
literal its nominal home directly (bidirectional, §B) — there is no
free type parameter anywhere in `Counter` or `makeCounter`, so this is the
baseline "ordinary monomorphic binding" case: nothing here is a
generalization candidate, and nothing should be.

**3. Nominal mismatch between structurally identical interfaces.**
```ts
interface A { x: number }
interface B { x: number }
let a: A = { x: 1 }
let b: B = a // REJECT 100080
```

**4. Object literal with excess property.**
```ts
interface Point { x: number; y: number }
const p: Point = { x: 1, y: 2, z: 3 } // REJECT 100072
```

**5. Object literal with missing property.**
```ts
interface Point { x: number; y: number }
const p: Point = { x: 1 } // REJECT 100073
```

**6. Optional property, both forms.**
```ts
interface Config { retries?: number }
const c1: Config = {}
const c2: Config = { retries: 3 }
```
ACCEPT. `c1: Config`, `c2: Config`.

**7. Method contravariance (Animal/Dog shelter).**
```ts
class Animal {}
class Dog extends Animal { bark() {} }
interface Shelter<in T> { adopt(a: T): void } // no constraint (§C, Phase 1)
class DogShelter implements Shelter<Dog> { adopt(a: Dog) { a.bark() } }
const s: Shelter<Animal> = new DogShelter() // REJECT 100071
```

**8. Covariant mutable array rejection.**
```ts
function fill(a: (string | number)[]) { a[0] = 1 }
const dogs: string[] = ["a"]
fill(dogs) // REJECT 100083
```

**9. Readonly array acceptance.**
```ts
function readAll(a: readonly (string | number)[]) {}
const dogs: string[] = ["a"]
readAll(dogs)
```
ACCEPT. `readAll: (readonly (string|number)[]) => void`; `dogs: string[]`.

**10. Union narrowing by `typeof`.**
```ts
function f(x: string | number) {
  if (typeof x === "string") { x.toUpperCase() }
}
```
ACCEPT. `f: (string|number) => void`.

**11. Discriminated union exhaustiveness, pass.**
```ts
interface Circle { kind: "circle"; r: number }
interface Square { kind: "square"; s: number }
type Shape = Circle | Square
function area(s: Shape): number {
  switch (s.kind) {
    case "circle": return Math.PI * s.r ** 2
    case "square": return s.s * s.s
  }
}
```
ACCEPT. `area: (Shape) => number`.

**12. Discriminated union exhaustiveness, fail.**
```ts
interface Circle { kind: "circle"; r: number }
interface Square { kind: "square"; s: number }
type Shape = Circle | Square
function area(s: Shape): number {
  switch (s.kind) { // REJECT 100078: missing case for "square"
    case "circle": return Math.PI * s.r ** 2
  }
}
```

**13. Enum member nominality.**
```ts
enum Status { Open, Closed }
enum Other { Open, Closed }
const s: Status = Other.Open // REJECT 100071
```

**14. Numeric literal not assignable to enum.**
```ts
enum Status { Open, Closed }
const s: Status = 1 // REJECT 100084
```

**15. Class nominality.**
```ts
class A { x: number = 0 }
class B { x: number = 0 }
let a: A = new A()
let b: B = a // REJECT 100080
```

**16. Generic interface with declared variance.**
```ts
class Animal {}
class Dog extends Animal {}
interface Box<out T> { get(): T }
class DogBox implements Box<Dog> { get() { return new Dog() } }
const b: Box<Animal> = new DogBox()
```
ACCEPT. `b: Box<Animal>` — accepted via `supertypeInstantiation(DogBox, [],
Box)` (§A), which resolves `DogBox`'s `Box` instantiation to `Box<Dog>`
before comparing `Dog` against `Animal` under `Box`'s declared covariance.

**17. `any` boundary crossing diagnostic.**
```ts
let x: any = "forty two"
function useNumber(n: number) { return n.toFixed(1) }
useNumber(x) // REJECT 100082
```

**18. Unsupported feature diagnostic.**
```ts
function f(x: number): number
function f(x: string): string; // REJECT 100070: overloads not supported in
                                 // sound mode yet — fires once, on the
                                 // first redeclaration of 'f'
function f(x: any): any { return x } // not itself flagged again: one
                                       // diagnostic per redeclared name,
                                       // not one per extra signature
```

**19. Recursive type (linked list interface).**
```ts
interface Node { value: number; next: Node | null }
const n: Node = { value: 1, next: { value: 2, next: null } }
```
ACCEPT. `n: Node`.

**20. Higher-order function inference (`map`).**
```ts
function map<A, B>(xs: A[], f: (a: A) => B): B[] {
  const out: B[] = []
  for (const x of xs) out.push(f(x))
  return out
}
const lens = map(["a", "bb"], (s) => s.length)
```
ACCEPT. `map: forall A B. (A[], (A) => B) => B[]`; `lens: number[]`.

**21. Literal widening in `let`.**
```ts
let mode = "dark"
```
ACCEPT. `mode: string` (widened; would stay `"dark"` only with `const` or
`as const`).

**22. Function arity mismatch.**
```ts
function f(a: number, b: number) {}
f(1) // REJECT 100079
```

**23. Optional parameter.**
```ts
function greet(name?: string) {
  if (name != null) return name.length
  return 0
}
```
ACCEPT. `greet: (string?) => number`.

**24. Null/undefined strictness.**
```ts
function f(x: string | null) { return x.length } // REJECT 100076
```

**25. Excess property through spread (bypass closed).**
```ts
interface Point { x: number; y: number }
interface ExtraPoint { x: number; y: number; z: number }
const extra: ExtraPoint = { x: 1, y: 2, z: 3 } // ACCEPT: matches ExtraPoint
const p: Point = { ...extra } // REJECT 100072: excess property 'z'
```

**26. Readonly field reassignment.**
```ts
interface Box { readonly items: number[] }
function corrupt(b: Box) { b.items = [] } // REJECT 100085
```

**27. Bare `!` non-null assertion rejected.**
```ts
function f(x?: string) { return x!.length } // REJECT 100077
```

**28. Unrelated-type `as` cast rejected.**
```ts
const raw: string = "x"
const n = raw as number // REJECT 100074
```

**29. Related-type `as` cast accepted.**
```ts
class Animal {} class Dog extends Animal {}
const a: Animal = new Dog()
const d = a as Dog
```
ACCEPT. `d: Dog`.

**30. Detached method reference (`this` loss).**
```ts
class Counter {
  count = 0
  bad() { this.count++ }
}
const f = new Counter().bad // REJECT 100087
```

**31. Class field definite-assignment, accept and reject.**
```ts
class Good {
  name: string
  constructor(n: string) { this.name = n }
}
class Bad {
  name: string // REJECT 100086: not assigned on every constructor path
  constructor(cond: boolean) { if (cond) this.name = "x" }
}
```

**32. Interface `extends` nominal subtyping.**
```ts
interface Animal2 { name: string }
interface Dog2 extends Animal2 { bark(): void }
function feed(a: Animal2) {}
const d: Dog2 = { name: "rex", bark() {} } // inherited member 'name' counts (§B)
feed(d)
```
ACCEPT. `feed: (Animal2) => void`; `d: Dog2`.

**33. `void`-return callback permissiveness.**
```ts
const cb: () => void = () => 42
```
ACCEPT. `cb: () => void`.

**34. Anonymous object type literal, per-site nominal identity.**
```ts
type P = { a: number } // named alias: one shared declaration site
function f(p: P) {}
function g(p: P) {}
const px: P = { a: 1 }
f(px) // ACCEPT: f and g share the same nominal type P
g(px) // ACCEPT
function h(q: { a: number }) {} // its own, separate anonymous site
h(px) // REJECT 100080: h's anonymous { a: number } and P have the same
      // field set but are not the same nominal type — every anonymous
      // type-position literal is its own type, per declaration site (§B)
```

**35. Variance validity (declared variance checked against the body).**
```ts
interface Tree<out T> { value: T; children: Tree<T>[] }
```
REJECT 100092: `children` is a mutable array, so `T`'s actual variance is
invariant; the declared `out` is more permissive than that (§C).

**36. `Any` flowing into a generic type parameter records one crossing.**
```ts
function identity<T>(x: T): T { return x }
let raw: any = 1
const r = identity(raw) // REJECT 100082: Any unifies with T here (§A's
                          // TypeVar case), recorded as one crossing
```

**37. Union expected type for an object literal.**
```ts
interface Circle { kind: "circle"; r: number }
interface Square { kind: "square"; s: number }
type Shape = Circle | Square
function draw(s: Shape) {}
draw({ kind: "circle", r: 5 })
```
ACCEPT. `draw: (Shape) => void` — the literal resolves to `Circle`, the
unique member of `Shape` whose required fields are a subset of the
literal's keys (§B).

**38. Optional-field fallback match.**
```ts
interface Config { host: string; port?: number }
const c = { host: "localhost" }
```
ACCEPT. `c: Config` — `required(Config) = {host} ⊆ {host} ⊆ {host,port} =
required(Config) ∪ optional(Config)`, a unique match (§B).

**39. Early-return-then-switch exhaustiveness (semantic closedness).**
```ts
interface Circle { kind: "circle"; r: number }
interface Square { kind: "square"; s: number }
type Shape = Circle | Square
function area(s: Shape): number {
  if (s.kind === "circle") return Math.PI * s.r ** 2
  switch (s.kind) {
    case "square": return s.s * s.s
  }
}
```
ACCEPT. `area: (Shape) => number` — the early return narrows `s` to
`Square` before the switch; closedness is checked against `s`'s type at
the switch statement, not `Shape`'s full member list read syntactically
(§E).

**40. `T | undefined` narrowing in a generic.**
```ts
function firstOrDefault<T>(x: T | undefined, def: T): T {
  if (x != null) return x
  return def
}
```
ACCEPT. `firstOrDefault: forall T. (T?, T) => T` (§E).

## M. Package layout

```
tsc/internal/sound/
  sound.go       // public entry points, the checker struct, top-level walk
  types.go       // Type, Primitive, Literal, TypeVar, Func, Param, Array,
                 // Constructor, Union, Any, Scheme; kind-tagged per node,
                 // following internal/pseudochecker's model (below)
  unify.go       // prune/find, bind, occurs check, unify(a, b), level
                 // lowering
  subtype.go     // isSubtype, recursionGuard (with direction), variance
                 // lookup, supertypeInstantiation
  generalize.go  // levels, generalize, instantiate — function literals
                 // and scheme-identifiers only (§A); no polarity walk in
                 // Phase 1
  declare.go     // declareInterface/Class/Enum/TypeAlias/Function;
                 // extends/implements override checks; the
                 // variance-validity pass (§C); class field
                 // definite-assignment check
  infer.go       // infer(node, expected) — bidirectional expression and
                 // statement checking; object-literal nominal matching
                 // (including the union-expected-type case, §B); generic
                 // instantiation at call sites; the operator table (§A)
  resolve.go     // the scope-chain walk: ast.GetLocals per enclosing
                 // LocalsContainer, plus prelude lookup — about a dozen
                 // lines; no binder.NameResolver needed in Phase 1 (§M)
  prelude.go     // the hardcoded Array/String/Number/Math table below
  narrow.go      // control-flow narrowing, kept as its own pass (research
                 // §2's explicit recommendation), read by infer.go —
                 // walks the flow graph binder.BindSourceFile already
                 // builds (every node's flow-node field), rather than
                 // building a second control-flow graph from scratch
  exhaustive.go  // switch exhaustiveness against a named closed union,
                 // checked against the switched value's current
                 // (possibly narrowed) type, not the alias's raw member
                 // list (§E)
  print.go       // Type -> string, the pinned printer spec below
  sound_test.go  // table-driven tests
```

**An existing, unrelated precedent for this shape.** `internal/pseudochecker`
(1126 lines, three files, zero callers) is a standalone limited checker
with its own kind-tagged type representation — a better model for
`types.go` than a bare `interface{ isType() }` with no discriminant, and a
useful size calibration: a much simpler job than sound mode already costs
over a thousand lines.

**Prelude, exact table.** Everything below is hardcoded Go values inside
`prelude.go`, not read from any `.d.ts` (Phase 1 has none):

| Name | Members |
|---|---|
| `Array<T>` | `length: number`; numeric element read/write, type `T` (no `undefined` widening, §K); `push(x: T): number`; iterable via `for...of`, yielding `T` |
| `String` (the type of a string primitive) | `length: number`; `toUpperCase(): string` |
| `Number` (the type of a number primitive) | `toFixed(digits: number): string` |
| `Math` | `PI: number` |

`console.log` and every other lib global are omitted: no Phase 1
acceptance test needs them, and the prelude only grows to what a test
actually exercises, per parent decision 4's own "built-in prelude" scope.

**Public surface, pinned exactly** (a test-facing `Result` type in
addition to the production `Check`, so tests can assert printed types
without exposing any internal `Type` representation):

```go
package sound

// Production entry, used by the hook (§2).
func Check(file *ast.SourceFile, options *core.CompilerOptions) []*ast.Diagnostic

type Result struct {
    Diagnostics []*ast.Diagnostic
}

// Test entry.
func CheckFile(file *ast.SourceFile, options *core.CompilerOptions) *Result

// The printed, generalized type of a top-level value declaration named
// `name`; "" if `name` does not resolve to a value declaration (per §L's
// convention, a pure type declaration is never asked for here).
func (r *Result) TypeOf(name string) string
```

Every other type stays unexported. Nothing needs to leak across the
package boundary, so `unexportedapi` (the one custom analyzer relevant to
a brand-new package, per the survey's §7.2) should pass without special
effort. `forbidparentaccess` does not apply at all — it is scoped to
`internal/transformers` only (`tools/customlint/forbidparentaccess.go:41-45`)
and was wrongly listed as a concern in an earlier draft.

**Printer, pinned exactly.** `print.go` implements:

- Declared type-parameter names print first, in declared order (`Box<T>`
  prints `T`); an undeclared type variable invents one in order: `T`, `U`,
  `V`, `W`, then `T1`, `T2`, ... A monomorphic variable never resolved by
  the end of the file (§A) prints as `?`.
- A `Union`'s members print in first-occurrence order (never resorted).
  A string literal prints in double quotes (`"circle"`); numbers and
  booleans print bare.
- A function type's parameters print as **types only, no names**
  (`(number, string) => void`); an optional parameter or field prints with
  a trailing `?` (`string?`, not `string | undefined`).
- `readonly T[]` for a readonly array, `T[]` for a mutable one. A
  `Constructor` prints as its declared name plus type arguments when it
  has any (`Box<Animal>`, `Counter`). A `Scheme` prints as `forall T, U.
  body`.

**Name resolution: direct `Locals`-table walk, not `binder.NameResolver`.**
`binder.NameResolver` does work standalone outside the checker (survey
§5.3), but most of its fields exist to support module resolution and
hoisting edge cases sound mode does not need in Phase 1. Phase 1 is
strictly file-local with the hardcoded, in-package prelude above (parent
decision 4) — there is no lib.d.ts global scope to merge, and no import to
resolve against one. `resolve.go` is the smaller, direct tool instead: walk
up `ast.GetLocals(container)` / `node.Symbol()` through enclosing
`LocalsContainer` nodes (survey §5.2), falling back to the prelude table
when a name resolves to nothing in scope — measured at about a dozen lines
for the whole scope-chain walk. This also resolves the survey's own
flagged risk ("global scope for name resolution") for everything Phase 1
actually needs — the risk only becomes real in Phase 2, once `.d.ts`
imports exist, at which point revisit whether `binder.NameResolver` or a
merged-globals read from the real checker is worth adopting.

**Walking the tree.** Plain `node.ForEachChild` (survey §3.2), never the
transform-oriented `VisitEachChild`/`NodeVisitor` machinery — sound only
reads the tree, it never rewrites it.

**Diagnostics.** `ast.NewDiagnostic(file, node.Loc, diagnostics.Xxx,
args...)`, the same constructor and the same generated-constant pattern
`internal/checker` itself uses (survey §4.1). No local wrapper needed.

**Lint constraints from the survey (§7.1-7.2), and how this package meets
them by construction:**

| Rule | Constraint | How this package meets it |
|---|---|---|
| `forbidigo` | no `path`/`path/filepath`, no `os` | Sound never touches the filesystem; it only reads an already-parsed `*ast.SourceFile`. |
| `depguard` | no `encoding/json` | Sound never serializes anything. |
| gofumpt (via dprint) | `dprint fmt` before every commit | Run after every edit, including regenerated diagnostic files. |
| `paralleltest` | subtests call `t.Parallel()` | `sound.Check` takes no shared mutable state across calls (a fresh checker struct per call), so table-driven subtests can call `t.Parallel()` freely; only deviate with an explicit `//nolint:paralleltest`, matching the existing `TestLocal` precedent, if a specific case genuinely needs sequential execution. |
| `shadow` (customlint) | no variable shadowing | Ordinary Go hygiene; nothing package-specific needed. |

**Test pattern**, following survey §6.2's light parse-and-bind approach,
against the pinned test API above:

```go
file := parsetestutil.ParseTypeScript(src, false)
binder.BindSourceFile(file)
result := sound.CheckFile(file, &core.CompilerOptions{Sound: core.TSTrue})
```

One table-driven test per acceptance-test program in §L: for a REJECT
case, assert each diagnostic's code and 1-based line; for an ACCEPT case,
assert `result.TypeOf(name)` for each named value declaration (§L). A
diagnostic carries no line accessor directly — compute the line with
`scanner.GetECMALineAndByteOffsetOfPosition(file, d.Pos())` (not
`GetECMALineOfPosition` alone, and there is no
`GetECMALineAndCharacterOfPosition`; this is the one real function name).

## N. Council questions

Merged and deduped from both input documents' question lists (research §
"Open questions," 10 items; feature catalog §5 "Questions for the
council," 10 items), ranked, each with a proposed answer so the council has
concrete positions to attack rather than open prompts. The user's stated
worry — sound mode is far stricter than `strict` and existing code may not
compile — is the organizing thread; items are ordered by how directly they
bear on that cost.

1. **Method bivariance: one-time break, or a transition mode?** Every
   consumer of a generic class hierarchy that relies on bivariant methods
   breaks at once under §D/§G. Proposed: accept the one-time break; do not
   build a transition/opt-out mode speculatively before there is evidence
   it is needed.
2. **Is field-name nominal inference (§B) precise enough at TypeScript's
   scale, or too ambiguous in practice?** Proposed: ship the bidirectional-
   first, field-match-fallback design as specified; track the rate of
   diagnostic 100089/100090 as the real signal, before tightening further.
3. **`.d.ts`/ecosystem coverage, and does the prototype fork the existing
   checker?** Folds in "who draws the boundary-vs-nominal line" and
   "generated adapter tool." Proposed: Phase 1 has no imports, so this is
   moot until Phase 2, where every `.d.ts` value defaults to `Any`
   (research §7 option 2); a "verified tier" or generated adapters are
   Phase 3+ investments. The checker is not forked — confirmed feasible in
   §1, since name resolution needs only the binder (§M).
4. **Authoring-cost tolerance: how many extra annotations per 100 lines is
   acceptable?** Proposed: no fixed target yet. Phase 1 has no imports, so
   it cannot check a real project file at all (every one fails at its
   first import); a synthetic Phase 1 program only exercises the rules in
   isolation. Measure this for real only once Phase 2's lib wrappers exist
   (§K) and a real file can compile end to end, before setting any budget.
5. **Excess-property checks: TypeScript's current "fresh literal only"
   scope, or every construction site?** Decided in §B: every construction
   site, closing the spread bypass fully (F10). Presented for attack on
   its cost: spread-heavy "immutable update" code (F80, React/Redux style)
   needs a real rewrite, not a cast.
6. **Mutable-array invariance: arrays only, or every mutable nominal
   field?** Folds in "trusted covariant opt-in." Proposed: arrays only for
   Phase 1 (§H); extending to arbitrary mutable object fields is larger and
   more disruptive, deferred pending evidence from the array-only version.
7. **Declared-site variance forces re-annotation of existing generics —
   does it fully replace inferred/use-site variance?** Proposed: yes for
   Phase 1 (§C); the cost is small now since Phase 1 has no `lib.d.ts`
   generics to re-annotate, only user-declared ones in the file under test.
8. **Enum nominality breaks code that branches on a raw numeric value from
   outside the program (a database column, a wire protocol).** Proposed:
   yes, by design (§F); the fix is one explicit conversion function at the
   boundary — exactly the kind of boundary sound mode wants visible.
9. **How much of React/JSX prop-typing can bidirectional checking (§B)
   absorb without its own relaxation?** Proposed: unknown until Phase 3 —
   JSX is explicitly out of both Phase 1 and Phase 2 (§K), placed there
   because it needs its own bidirectional relaxation this design does not
   yet specify. Flag this as the single highest-risk open question for the
   whole project's practical adoption: React is unsupported for two full
   phases, given the research document's own note that JSX is the
   highest-friction ecosystem boundary.
10. **Does the single named `Any` boundary become "the new `any`" under
    real pressure?** Proposed: the mandatory recorded-crossing diagnostic
    (§I) is the intended countermeasure — grep-able, always visible, never
    silent. Whether that is enough social/tooling pressure in practice is
    an empirical Phase 1 dogfooding question, not a type-theory one.
11. **A single flat `Any` with recorded provenance, or Sorbet's fuller
    tiered model (`T.let`/`T.must` checked both ways, `T.cast` statically
    assumed but runtime-checked, `T.unsafe`/`T.untyped` fully unchecked and
    contagious)?** Proposed: single flat `Any` plus a `ProvenanceTag` field
    for Phase 1 — this is a fixed parent decision (§I), and Phase 1 has
    only one provenance value in practice, so the extra tiers have nothing
    to distinguish yet. Reopen only once Phase 2's per-file sigil and
    multi-file `.d.ts` boundary exist, since Sorbet's tiers are meaningful
    precisely at that boundary, not inside one file.
12. **Runtime-check compilation strategy: ever, or stay purely static
    indefinitely?** Proposed: static-only for Phase 1 and, on the cost
    evidence in §I (Safe TypeScript ~15%, Typed Racket 30x-100x+), likely
    well beyond it. A future phase adopting runtime checks would need to
    clear that cost bar explicitly, not just cite precedent in the abstract.
