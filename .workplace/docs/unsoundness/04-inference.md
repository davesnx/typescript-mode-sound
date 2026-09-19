# Inference: return types, parameter types, and where inference is unsound

Council topic 4 of 5. Scope: how TypeScript infers types today, where that
inference is wrong (not just imprecise), how other languages infer, and what
"better inference" should mean for a `sound` compiler mode. All claims below
are checked against the fork's own Go compiler (`tsc/`, module
`github.com/microsoft/TypeScript/tsc`), built once as `tsc-bin-infer` and run
with `--noEmit --strict` or `--declaration --emitDeclarationOnly` on small
files. Probe files and outputs are reproducible; line citations point at
`tsc/internal/checker/inference.go`, `checker.go`, and `flow.go`.

## Summary

TypeScript infers return types as an exact union of return expressions, not
a lossy guess; the "leftmost supertype" heuristic the earlier research
document worried about applies only to generic type-parameter inference from
multiple call arguments, not to return-type-from-body inference. Parameter
types come only from a matching expected function type (contextual typing);
with none, an unannotated parameter is `noImplicitAny`'s job to catch, and it
does. The real unsoundness is not in return types or parameter types as such;
it is in control-flow narrowing surviving an intervening function or method
call that could have invalidated it, and in a related class of two-phase
generic inference that resolves an accumulator's type before ever looking at
the callback body. Both are reproduced below with a compiler probe and a
runtime crash. The recommendation is option (C): keep local bidirectional
inference, but close the return-type-from-generic-call gap between
`getCommonSupertype` and union inference, invalidate narrowing on any call
that shares access to the narrowed object, and require an annotation at the
handful of places inference today is silently non-principal (recursion,
generic spread into a return position, evolving `let x = []`).

## 1. Current behavior, verified

### 1a. Return types

A function's inferred return type is the union of every `return` expression's
type, computed by `checkAndAggregateReturnExpressionTypes` and combined with
`getUnionTypeEx(types, UnionReductionSubtype, nil, nil)`
(`checker.go:20513`, inside `getReturnTypeFromBody`, `checker.go:20448`). It is
**not** run through `getCommonSupertype`. That function exists
(`inference.go:1531`) but its only caller is `getCovariantInference`
(`inference.go:1458`), which is generic type-parameter inference from
multiple call arguments (§1c), a different code path entirely.

Probe:

```ts
function f(x: boolean) {
  if (x) return 1;
  return "a";
}
const r = f(true);
```

`--declaration --emitDeclarationOnly` prints:

```ts
declare function f(x: boolean): "a" | 1;
declare const r: string | number;
```

`f`'s return type keeps both literal types exactly, because
`getReturnTypeFromBody`'s final `getWidenedType` call (`checker.go:20549`)
widens fresh object/array literal types and unions/intersections/arrays of
them (`checker.go:18677-18719`), but does **not** call `getWidenedLiteralType`
(`checker.go:25875`), which is the function that turns a literal `1` into
`number`. Confirmed directly: `let check: "a" | 1 = r;` compiles with no
error, so `r`'s checked type really is `"a" | 1`; only the **declaration
file's own printer** widens it to `string | number` for an inferred `const`
whose initializer is a call, not a literal — a `.d.ts`-emission choice,
separate from the type used to check the file itself.

**Missing return** widens to `undefined`, not an error:

```ts
function f(x: boolean) { if (x) return 1; }
```
→ `declare function f(x: boolean): 1 | undefined;`

**Recursive function with no return annotation** is a hard error, reproduced
exactly:

```ts
function fib(n: number) {
  if (n <= 1) return n;
  return fib(n - 1) + fib(n - 2);
}
```
→ `error TS7023: 'fib' implicitly has return type 'any' because it does not
have a return type annotation and is referenced directly or indirectly in one
of its return expressions.`

This is a real restriction, not a bug: computing the return type would
require the return type to compute itself. TypeScript does not attempt a
fixed-point solve here; it demands an annotation.

### 1b. Parameter types

An unannotated parameter has no body-driven inference. It gets a type only
two ways:

1. **Contextual typing** — the parameter's function literal is checked
   against an expected function type from context (a variable annotation, a
   call argument position, a property in an object literal with a known
   type). `getContextuallyTypedParameterType` (`checker.go:29846`) reads the
   position off `getContextualSignature` (`checker.go:10445`), which in turn
   comes from `getContextualType` (`checker.go:29731`). Real-world case, seen
   in Redux's own `createStore` overloads (see §5): an arrow assigned to a
   parameter typed `(state: S, action: A) => S` gets `state: S, action: A`
   for free, no annotation written.
2. **`noImplicitAny`**, which fires when neither contextual typing nor a
   default value gives a type. Probe:
   ```ts
   const handlers: { onClick: (e: number) => void } = {
     onClick: (e) => { const y: number = e; } // e: number, contextual — no error
   };
   function noContext(x) { return x + 1; } // error TS7006
   ```
   Destructured parameters get the same treatment per binding element
   (`error TS7031`, one per name), not once for the whole pattern.

**Default values.** A parameter with a default and no annotation infers from
the default's widened type, **unioned with `undefined`** (since the caller
may still omit the argument) — not simply the default's type:
```ts
function g(x = "s", y) { return x + y; }
```
→ `declare function g(x: string | undefined, y: any): string;` (`y` still
errors: a default only fills in for `x`).

### 1c. Generic type-parameter inference from arguments

`inference.go` runs one pass of constraint collection per call
(`inferTypes`, `inference.go:53`), recording candidates per type parameter,
then resolves each parameter's final type from its candidates:

- **Covariant** (output/argument) positions: `getCovariantInference`
  (`inference.go:1434-1461`). If the inference priority implies combination
  (`InferencePriorityPriorityImpliesCombination` = return-type-of-generic-call
  | homomorphic-mapped-type | literal-`keyof`, `checker.go:311-318`), the
  candidates are **unioned**. Otherwise they go through `getCommonSupertype`
  (`inference.go:1531`) → `getSingleCommonSupertype` (`inference.go:1558`) →
  `findLeftmostType` (`inference.go:1569`), which walks candidates left to
  right, advancing a running candidate only while it stays a (strict, then
  plain) subtype of the next one. This is the "leftmost" rule the earlier
  research note flagged.
- **Contravariant** positions: `getContravariantInference`
  (`inference.go:1463`), the dual — `getIntersectionType` when combination is
  implied, else `getCommonSubtype` (`inference.go:1580`).
- **Priorities** (`checker.go:303-318`) rank candidate sources — a naked type
  variable in a union, a speculative tuple, a homomorphic-mapped-type
  reverse inference, a conditional-type contravariant position, and
  `InferencePriorityReturnType` (inference from a generic call's own return
  type against a contextual type) all get distinct priority bits so lower-
  priority candidates don't overrule a more specific one.
- **`NoInfer<T>`** is a substitution type whose constraint is `unknown`
  (comment at `checker.go:27211`; dispatch at `checker.go:24025`,
  `IntrinsicTypeKindNoInfer` declared `checker.go:357`). It does not change
  what a position *means*; it only tells the inference walk to skip that
  occurrence of `T` as a candidate source. Verified:
  ```ts
  function f<T>(x: T, ignore: NoInfer<T>) { return x; }
  const r = f("a", "b"); // error TS2345: "b" not assignable to "a"
  ```
  `T` is fixed to `"a"` from `x` alone; `ignore`'s position is excluded from
  inference, so it is checked, not inferred, against that fixed `T`.
- **`const` type parameters** (`function f<const T>(x: T)`) skip the normal
  widening step for the resolved candidate. Verified:
  ```ts
  function f<const T>(x: T) { return x; }
  const r = f(["a", "b"]); // r: readonly ["a", "b"]
  ```
  a literal, readonly tuple — not `string[]`.

**Callback parameter inference in overloaded/generic calls — why
`reduce((acc, x) => ..., {})` infers badly.** `resolveCall`
(`checker.go:9022`) marks a call's context-sensitive arguments (arrow/function
expressions whose parameter types depend on context,
`isContextSensitive`, `checker.go:31285`) and processes the call in **two
passes**: the first pass checks every argument *except* those
(`CheckModeSkipContextSensitive`, `checker.go:42`, set at `checker.go:9063`)
and uses only the non-context-sensitive arguments to resolve the call's type
parameters (`inferTypeArguments`, invoked with that same flag at
`checker.go:9756`); the second pass then checks the context-sensitive
arguments against the now-fixed parameter types (`checker.go:10298`,
`checker.go:10345`). `Array<number>.reduce` has three overloads
(`internal/bundled/libs/lib.es5.d.ts:1291-1297`); the third,
`reduce<U>(callbackfn: (previousValue: U, currentValue: T, ...) => U,
initialValue: U): U`, is the one selected for `.reduce((acc, x) => ..., {})`.
`U` is inferred **from the initial value `{}` alone**, in the first pass,
before the callback body is looked at: `{}` widens to the near-empty object
type with no index signature, so `acc[x] = x` inside the callback fails —
`error TS7053: ... no index signature ... on type '{}'` — reproduced exactly.
The fix has nothing to do with `reduce` specifically: annotate the initial
value (`{} as Record<number, number>`) or write `reduce<Record<number,
number>>(...)`.

### 1d. Variable types from initializers

- **Literal widening**: `let` widens a literal initializer to its base
  primitive via `widenTypeInferredFromInitializer` (`checker.go:17184`) →
  `getWidenedLiteralTypeForInitializer` (`checker.go:17199`), which returns
  the type unchanged when the declaration is `const` or `readonly`
  (`ast.NodeFlagsConstant` check, `checker.go:17200`) and otherwise calls
  `getWidenedLiteralType`. Verified: `let a = "hello"` → `string`; `const b =
  "hello"` → the literal type `"hello"`.
- **Evolving `let x = []` arrays**: represented as a distinct
  `EvolvingArrayType` (`flow.go`, `ObjectFlagsEvolvingArray`,
  `checker.go:25464`) tracked through `getEvolvingArrayType`
  (`flow.go:1509`), `addEvolvingArrayElementType` (`flow.go:1557`) on each
  `push`, and finalized to a concrete array type by
  `finalizeEvolvingArrayType`/`getFinalArrayType` (`flow.go:1566-1573`) the
  moment the value is read anywhere but another push. Verified:
  ```ts
  function f() { let x = []; x.push(1); x.push("a"); return x; }
  ```
  → `f(): (string | number)[]` — sound; the union of everything ever pushed.
  An array that stays untouched, with no annotation and no `noImplicitAny`
  suppression, stays an implicit-`any[]` and is flagged: `error TS7034`
  ("implicitly has type 'any[]' in some locations") plus `TS7005` at the read
  site.
- **`null`-initialized `let`, narrowed by assignment**: also evolves
  soundly. `let x = null; if (cond) x = 5; return x;` → `number | null`,
  matching what the control-flow graph actually proves.
- **`let` vs `const`** only controls the widening step above; it has no
  effect on array element mutability, which is a structural property of the
  array type itself (`T[]` vs `readonly T[]`), covered under the design
  document's array-invariance decision (§H there), not an inference question.

### 1e. `this` inference

An object-literal method's `this` is inferred from the literal's own shape
(`greet() { return this.name; }` inside `{ name: "a", greet() {...} }`
type-checks with no annotation). A free function's `this` is not inferred
from anything — it is `any` by default and flagged under `strict`
(`noImplicitThis`, folded into `strict`):
```ts
function standalone() { return this; } // error TS2683
```

### 1f. Contextual typing chain for callbacks in overloaded/generic calls

Covered under §1c above (the two-pass mechanism is the mechanism, not a
separate one) — restated here because it is the direct answer to "why does
`reduce` type badly": it is not that generic inference is weak in general,
it is that **the order of the two passes is fixed** (concrete arguments
first, callbacks second) and a concrete argument as uninformative as `{}` or
`[]` locks in a nearly useless type before the callback ever runs.

## 2. Where inference is unsound or produces a wrong type

Table first, detail after. "Unsound" here means a real runtime failure is
reachable from code that compiles clean under `strict`; "wrong/surprising"
means the type is not what a reasonable reader would expect but nothing
crashes.

| # | Case | Verified? | Class |
|---|---|---|---|
| 1 | Generic spread into a return position (#50559) | Yes, still present, runtime crash reproduced | Unsound |
| 2 | Narrowing survives a call that can mutate the narrowed object | Yes, runtime crash reproduced (both a free function and a same-object method) | Unsound |
| 3 | `getCommonSupertype`'s leftmost/rightmost pick between two unrelated, non-identical types | Yes; TypeScript rejects the second argument in this case | Sound (self-correcting), not a gap |
| 4 | Same, between two *structurally identical* sibling classes | Yes, silently accepted, no crash but no principal type either | Non-principal, not a runtime hole |
| 5 | Evolving arrays, read after all pushes | Yes | Sound |
| 6 | `Object.keys` | Yes, deliberately conservative (`string[]`) | Sound but imprecise; unsound only if the user casts around it |
| 7 | Narrowing lost across a closure over `let` | Yes, correctly conservative when actually needed | Sound |
| 8 | Assignment narrowing through an alias (`const a = obj.x`) | Yes, correctly rejected | Sound but imprecise |
| 9 | `in` narrowing on a structural type with no matching declared property | Yes | Safe by construction (`unknown`), surprising |
| 10 | Array destructuring of an untyped-length array vs. a tuple | Yes | Unsound only with `noUncheckedIndexedAccess` off (default) |
| 11 | `for-in` over an object | Yes | Sound by default (`noImplicitAny` blocks it) |

**1. Generic spread into a return position (#50559), confirmed still present
in this fork.**
```ts
type MyObject = { value: number };
function modify<T extends MyObject>(a: T): T {
  return { ...a, value: "abc" }; // no error
}
```
Compiles clean under `--strict` in this checkout. Splitting the same
assignment into two statements *does* error, so the spread specifically is
what defeats the check. Runtime:
```js
function modify(a) { return { ...a, value: 'abc' }; }
const r = modify({ value: 5 });
r.value.toFixed(2); // TypeError: r.value.toFixed is not a function
```
`modify` claims to return `T` (which extends `{ value: number }`); it
actually returns something whose `value` is a string. This is a genuine
return-type-inference hole: the object-literal-with-spread checker path does
not re-verify the spread-then-override result against the generic's own
constraint the way a plain object literal or a two-statement version does.

**2. Narrowing across a call, confirmed with a runtime crash, in two forms.**
```ts
interface O { x: string | undefined }
function mutate(o: O): void { o.x = undefined; }
function f(o: O) {
  if (o.x !== undefined) {
    mutate(o);
    o.x.toUpperCase(); // no error
  }
}
f({ x: "hi" });
```
Runtime: `TypeError: Cannot read properties of undefined (reading
'toUpperCase')`. The same holds for a method call on the narrowed object's
own receiver:
```ts
class O { x: string | undefined; reset() { this.x = undefined; } }
function f(o: O) {
  if (o.x !== undefined) { o.reset(); o.x.toUpperCase(); } // no error
}
```
Control (both compile clean, confirming the mutation is what matters, not
the call itself): calling a function that provably cannot reach `o` at all
(`declare function unrelated(): void;`) does **not** get flagged either, but
also cannot invalidate anything real, so that case is merely permissive, not
unsound. TypeScript's design goals wiki entry already states soundness is
not a goal; this is the concrete mechanism — narrowing on a property access
is invalidated only by a *syntactically visible* write to that same
reference in the same function, never by a call that receives the object.
Flow calls the general mechanism "refinement invalidation"; TypeScript has
no equivalent cross-call invalidation at all.

**3-4. `getCommonSupertype`'s leftmost/rightmost pick.** With two *distinct*
classes:
```ts
class Animal {}
class Dog extends Animal { bark() {} }
class Cat extends Animal { meow() {} }
function pick<T>(a: T, b: T): T { return a; }
const x1 = pick(new Dog(), new Cat());
```
→ `error TS2741: Property 'bark' is missing in type 'Cat' but required in
type 'Dog'`. `getSingleCommonSupertype` resolves `T` to the first candidate
(`Dog`) here — verified by swapping argument order, which flips the error to
name `Cat` instead — then the *second* argument is checked against that
fixed `T` and correctly fails. Self-correcting: not a hole. But when the two
classes are structurally identical (no extra members to disagree on):
```ts
class Dog { walk() { return "walk"; } }
class Cat { walk() { return "walk"; } }
function pick<T>(a: T, b: T): T { return Math.random() < 2 ? b : a; }
const x = pick(new Dog(), new Cat());
```
compiles with **no error**, and picks `Dog` (the leftmost argument) as `T`,
even though `pick`'s actual runtime behavior always returns `b` — the
runtime value is a `Cat`. `x instanceof Dog` is `false` at runtime; nothing
in `x`'s static type promised otherwise (`instanceof` is always checked
honestly), so this is not a crash. It is a *non-principal* result: the
choice of `Dog` over `Cat` is silent, arbitrary (first-argument-wins for
structurally-tied siblings), and would flip under argument reordering or a
future compiler version with no source change and no diagnostic. This is
the concrete cost of not having principal types (§3, Simple-sub's whole
selling point) — TypeScript's own prior research note already flagged this
trade-off; what is new here is the specific, verified tie-breaking rule.

**5. Evolving arrays are sound when read after every push that reaches
them** — see §1d; no counter-example was found reading the finalized type
directly at a `return` or top-level use. (A known separate class of evolving-
array bugs exists when the array escapes into a nested function *before* the
loop that pushes into it completes, e.g. a callback capturing the
not-yet-finalized array — Phase-1-of-sound-mode's monomorphic-array
treatment in `sound-mode-design.md` §A/§H sidesteps this whole class by not
generalizing array literals at all.)

**6. `Object.keys` is deliberately conservative, not unsound by itself.**
```ts
interface Shape { kind: string; sides: number }
const obj: Shape = { kind: "x", sides: 4 };
const keys = Object.keys(obj); // string[], not (keyof Shape)[]
for (const k of keys) { console.log(obj[k]); } // error TS7053: no index signature
```
TypeScript refuses to claim `keys` is `(keyof Shape)[]` (a genuinely correct
refusal — a wider-typed reference to `obj` could point at an object with
extra own keys at runtime that are not in `Shape`), forcing the user to
write `obj[k as keyof Shape]` or cast `keys` itself. Both casts reintroduce
exactly the risk the conservative default avoided; this is a real
inference/ergonomics gap (Effective TypeScript's Item 54 is the standard
citation for this exact tension), but the *default* behavior is sound.

**7-8. Closures over `let`/`const`, and aliasing, are both correctly
conservative — verified, not unsound.** The mechanism lives in
`checkIdentifier` (`checker.go:11226`); the closure-extension loop at
`checker.go:11319-11327` only extends control-flow analysis into a nested
function for a `const`, or for a mutable local/parameter proven
`isPastLastAssignment` (`flow.go:2668`) at the point of capture. Verified
three ways:
```ts
// (a) parameter never reassigned in this function: narrowing survives the closure
function f(x: string | number) {
  if (typeof x === "string") { setTimeout(() => { let ok: string = x; }, 0); }
} // no error

// (b) let reassigned LATER in the same scope: narrowing is correctly NOT extended
function g(cond: boolean) {
  let x: string | number = cond ? "a" : 1;
  if (typeof x === "string") { setTimeout(() => { let bad: string = x; }, 0); } // error TS2322
  x = 5;
}

// (c) for-of "let x of items": each iteration is its own binding, so it IS
// past its own last assignment inside that iteration; narrowing survives
for (let x of items) {
  if (typeof x === "string") { setTimeout(() => { let ok: string = x; }, 0); } // no error
}
```
All three match the JS semantics exactly (a per-iteration `for...of` binding
really cannot be reassigned again within that iteration, so extending the
closure is sound there). Aliasing is the same story:
```ts
function f(obj: { x: string | number }) {
  const a = obj.x;
  if (typeof a === "string") { obj.x.toUpperCase(); } // error TS2339
}
```
rejected — narrowing `a` never propagates back to `obj.x`, a distinct
reference. Conservative, not unsound; it costs precision, not safety.

**9. `in` narrowing on a structural type adds the property as `unknown`,
which is safe by construction.**
```ts
interface Base { a: number }
function f(x: Base) {
  if ("b" in x) {
    let check: number = x.b; // error: unknown not assignable to number
    let check2: string = x.b; // error: unknown not assignable to string
  }
}
```
Both fail with "Type 'unknown' is not assignable to ...", proving `x.b`'s
narrowed type really is `unknown`, not `any` and not a guessed concrete type.
Nothing downstream can misuse it without its own narrowing step, so this is
surprising (a Phase-1 sound-mode design doc explicitly defers `in`-narrowing
to Phase 2 for exactly this reason — it needs a real field-presence/row rule
to be more than "add `unknown`") but not a soundness hole.

**10. Array destructuring: tuples get exact per-position types; arrays of
unknown length do not add `undefined` by default.**
```ts
function f(t: [string, number]) { const [a, b] = t; } // a: string, b: number — sound, length is checked
function g(arr: string[]) { const [a, b] = arr; }      // a: string, b: string — not string | undefined
```
`arr` could have zero or one elements at runtime; `b` would then be
`undefined` while statically typed `string`. This is the same
`noUncheckedIndexedAccess` gap already catalogued in `sound-mode-design.md`
(F59), confirmed here specifically for the destructuring syntax, which
inherits the same default-off flag rather than having its own rule.

**11. `for-in` is sound by default.** `for (const k in obj) obj[k]` fails
under `strict` (`error TS7053`, no index signature) unless the object type
has an index signature — the same conservative default as `Object.keys`.

## 3. How other systems infer, and what fits TypeScript

| System | Parameter inference | Return-type inference | Recursion | Public-API boundary |
|---|---|---|---|---|
| Full HM (OCaml, Haskell, Elm) | From body usage, unified across all call sites, generalized (let-polymorphism) | Full principal inference | Needs an explicit `rec` annotation is not required, but mutual recursion needs `and`; no annotation needed for the type itself | None enforced by the type system; a `.mli`/module signature is a separate, optional discipline |
| Hegel (JS, HM) | From declaration, not usage — `(x) => x` gets full `forall T. T -> T`, unlike Flow's old usage-based unioning | Full principal inference | Same annotation cost as OCaml | None enforced |
| Old Flow (usage-based) | Inferred from every call site, unioned together | Inferred | Needed annotations | None — this is exactly what types-first replaced |
| **Flow, types-first (current)** | **Required on every function parameter** except a context-sensitive callback parameter (`arr.find(x => x % 2 === 1)` still infers `x: number` from array element type) | Inferred for ordinary functions; **required on class methods** (recursion through `this` breaks inference) | Requires annotation (class methods) or is naturally cut off (ordinary recursive function, annotated by the rule above) | **Required at every module export** — signatures are built from a module's exports alone, without looking at the implementation |
| Rust | Never inferred for a function signature; always written | Never inferred for a `fn` signature; `-> T` always written or defaults to `()` | Not an issue — always annotated | Every function, public or private, has a written signature; full HM-style inference runs only *inside* a body between those fixed points |
| Scala 3 / Kotlin / Swift | Local, bidirectional; a lambda passed to a typed parameter position infers its own parameter types from that position (same mechanism as TypeScript's contextual typing) | Inferred for a non-recursive function from its body's expression(s); **required** for a recursive function and, in Scala/Kotlin, for a public/overridable member | Required | Required for public API in Scala's own style guide and effectively required in Kotlin for anything overridable |
| C# | `var` for locals only; parameters and returns always written | Never inferred at the signature | n/a | n/a — never inferred at all |
| Go | `:=` for locals only | Never inferred at the signature | n/a | n/a |
| Dart | Local inference for `var`; parameters need annotations outside a few contextual positions (closures assigned to a typed field/parameter) | Inferred for expression-bodied members, otherwise required | Required | Encouraged, not enforced, by the linter |
| Crystal | Whole-program; a method's parameter and return types are resolved from every call site across the program | Whole-program inference | Handled by the same whole-program pass | None — and this is exactly why Crystal's compile times and error locality are the standard complaint against whole-program inference |
| Sorbet (Ruby) | **Never inferred.** `sig` blocks are mandatory for any method Sorbet is meant to check | Same — part of the same mandatory `sig` | n/a, always annotated | The `sig` itself *is* the boundary; `typed: false` files opt out entirely |
| mypy / Pyright (Python) | Not inferred from body usage; an unannotated parameter is `Unknown`/untyped unless a default value gives a type | **Pyright specifically**: "call-site return type inference" — when *every* parameter of an unannotated function is unannotated, Pyright infers a return type **per call site**, substituting each call's actual argument types, recursively through a small, fixed depth cap for performance; falls back to `Unknown` when it can't | Not specially required, but recursive call-site inference is capped, so deep recursion degrades to `Unknown` | Not enforced; a public function with no annotations still gets call-site inference, just less reliably as call sites diverge |
| Elm | Full HM, no subtyping at all | Full principal inference | Required for a function's own recursive self-reference to type-check the same as any other call | None enforced; Elm has no module-boundary annotation requirement, relying on full inference everywhere |
| Roc, Unison | Full HM-family inference (Roc: adds row-polymorphic records; Unison: content-addressed, still HM-rooted) | Full principal inference | Required | None enforced |

**Pyright's call-site return type inference is the one genuinely novel idea
in this table for TypeScript's specific problem.** It only activates when a
function's parameters are *fully* unannotated (not partially), it is capped
in recursion depth for compile-time cost, and it degrades gracefully to
`Unknown` rather than to a wrong guess. It does not touch parameter-type
inference from usage — Pyright never infers what an unannotated parameter's
type *should be* from the body; it only reuses the *caller's* concrete
argument type to specialize the return type for that one call. This is a
narrower, cheaper idea than full HM generalization, and it maps naturally
onto TypeScript's own two-phase call-checking machinery (§1f) rather than
requiring a new solver.

## 4. Proposal for sound mode's inference

Three options were asked for; here is the evaluation and the recommendation.

**(A) HM-style body-driven parameter inference for non-exported functions,
required annotations at module exports (Rust/Flow hybrid).** Gives the most
inference for free inside a module, at the cost of a second inference engine
next to TypeScript's own bidirectional one (the two would have to agree on
every shared construct — narrowing, contextual typing for callbacks,
overloads), and it needs whole-file (at minimum) analysis to unify a
parameter's uses, which does not fit sound mode Phase 1's file-local,
additive-diagnostics architecture (`sound-mode-design.md` §1, hook at
`internal/compiler/program.go:1469`). Flow's own history is a warning here,
not an endorsement: usage-based parameter inference is exactly what
types-first *replaced*, for measured performance and error-locality reasons.
Adopting (A) would be adopting the architecture Flow spent years migrating
away from.

**(B) Pyright-style call-site return type inference for unannotated
functions.** Cheaper than (A) — no new solver, just a cache-keyed
specialization of an existing return-type computation per call's argument
types, capped in depth. Directly usable for exported functions with
unannotated parameters, since it needs no whole-module analysis, only the
call site. But it only helps return types; it does nothing for the actual
gap questions 1-2 raised (parameter types, generic inference, narrowing
across calls), and TypeScript already has a form of this for generics (its
whole per-call-site type-argument inference, §1c) — the gap is specifically
*non-generic* unannotated functions, a narrower slice than it first sounds.

**(C) Keep local bidirectional inference; fix the unsound spots; require
annotations where inference is not principal. Recommended.** This is the
smallest change consistent with `sound-mode-design.md`'s own architecture
choice (plain HM core + a separate `isSubtype` at fixed boundaries, not
Simple-sub) and with what is actually broken per §2: the unsoundness is
concentrated in generic-spread return positions and narrowing-across-calls,
neither of which (A) or (B) touch, and both of which need a targeted fix,
not a new inference paradigm. Concretely:

- **Return-type inference stays union-based** (already sound, §1a) — no
  change needed there; the earlier research note's worry about a "leftmost
  supertype" return-type guess was based on a misreading of which code path
  `getCommonSupertype` serves.
- **Generic covariant inference (`getCommonSupertype`) must not silently
  pick a non-principal candidate.** When `findLeftmostType`'s two passes both
  fail to find a type every candidate is a subtype of (the case in §2.4,
  structurally-tied siblings), sound mode should require an explicit type
  argument or annotation rather than accepting an arbitrary pick — this is a
  natural extension of `sound-mode-design.md` §A's own "cannot infer a type"
  diagnostic (100081), which already exists for exactly this class of
  failure in the ternary case.
- **Narrowing must be invalidated on any call that could reach the narrowed
  reference**, closing §2's confirmed unsoundness. The precise rule (see
  "Proposed rules" below) borrows Flow's own "refinement invalidation" name
  and Kotlin's requirement that a smart-cast target be a stable, non-mutable,
  non-`open`/non-custom-getter property — translated to TypeScript, a
  narrowed property survives a call only if the call demonstrably cannot
  reach the object (no reference to it passed in, captured, or reachable
  through a global).
- **Generic spread into a return position is checked**, not specially
  handled: the object literal produced by `{...a, value: "abc"}` gets the
  same excess/override check an ordinary object literal against a declared
  type gets (already `sound-mode-design.md` §B's rule — this report confirms
  *why* it needs to be a rule: the current spread-literal path in `strict`
  mode skips exactly this check).
- **Literal widening**: keep exactly today's rule — `let` widens, `const`
  does not, `as const` and `<const T>` override in the direction of keeping
  literals. It is sound as designed (§1a, §1d); nothing here needs fixing.
- **`const`-by-default inference for un-annotated bindings**: sound mode
  should default an unannotated `let` binding whose initializer is a
  primitive/literal to the widened base type exactly as today (a `let` is a
  mutable cell; widening it is what makes later reassignment to a sibling
  literal legal, which is the entire point of choosing `let`). No change
  from current TypeScript behavior is proposed here — it is already correct
  for the reason above, and Kotlin/Swift/Scala all make the identical choice
  (`var` widens, `val`/`let` keeps the literal when a literal return is
  wanted).
- **Recursion, evolving `let x = []`, and generic-spread-into-return** all
  already require, or should require, an explicit annotation — recursion
  already does (§1a); evolving arrays are already sound when read after
  every push (§2.5) and Phase 1's decision to skip generalizing array/object
  literals entirely (`sound-mode-design.md` §A) sidesteps the one class of
  evolving-array bug that *would* need annotation (an array that escapes into
  a closure before all pushes complete).

### Accept / reject examples

| # | Code | Verdict | Rule |
|---|---|---|---|
| 1 | `function f(x: boolean) { if (x) return 1; return "a"; }` | ACCEPT, type `"a" \| 1` | Return type is the union of return expressions (§1a); unchanged |
| 2 | `function fib(n: number) { return n<=1?n:fib(n-1)+fib(n-2); }` | REJECT — annotate `fib`'s return type | Recursion needs an annotation (§1a); unchanged |
| 3 | `function pick<T>(a: T, b: T): T {...}` called with two structurally-identical, nominally-distinct classes | REJECT — "cannot infer a principal type for T; add an explicit type argument" | New: closes §2.4 |
| 4 | `function pick<T>(a: T, b: T): T {...}` called with `Dog`/`Cat` that have distinguishing members | REJECT (as today, `TS2741`-equivalent) | Unchanged — already sound |
| 5 | `if (o.x !== undefined) { mutate(o); o.x.toUpperCase(); }` where `mutate(o: {x:...}): void` | REJECT — "narrowing of 'o.x' does not survive the call to 'mutate', which can reach 'o'" | New: closes §2.2 |
| 6 | Same, but `mutate` provably cannot reach `o` (no parameter aliases it, no closure capture, no global) | ACCEPT, narrowing kept | New rule's escape hatch — matches today's already-correct `unrelated()` case |
| 7 | `function modify<T extends {value:number}>(a: T): T { return {...a, value: "abc"}; }` | REJECT — excess/override check on the spread result (closes #50559) | New: closes §2.1 |
| 8 | `let x = []; x.push(1); x.push("a"); return x;` (read only after both pushes, same scope) | ACCEPT, `(string\|number)[]` | Unchanged — already sound (§1d) |
| 9 | `let x = []` passed into a closure/callback before any push completes | REJECT — "not supported: array literal is not generalized; annotate its type" | Matches `sound-mode-design.md` §A's Phase 1 rule directly |
| 10 | `const a = obj.x; if (typeof a === "string") { obj.x.toUpperCase(); }` | REJECT (as today) | Unchanged — already sound, just imprecise |

## 5. Effects

**How many exported functions lack a return annotation, sampled from real
code.** Four real files, `raw.githubusercontent.com`, counting top-level
`export function` declarations only (arrow-function exports and class
methods are not counted, so this undercounts total exported surface, noted
below the table):

| File | Exported top-level functions found | With explicit return type |
|---|---|---|
| `reduxjs/redux/src/createStore.ts` | 2 (`createStore`, `legacy_createStore`) | 2 / 2 |
| `nestjs/nest`, `packages/common/decorators/core/injectable.decorator.ts` | 2 (`Injectable`, `mixin`) | 1 / 2 |
| `colinhacks/zod`, `packages/zod/src/v3/types.ts` (5138 lines; most exports are classes/consts, not top-level functions — this regex undercounts the file badly) | 2 (`datetimeRegex`, `custom`) | 1 / 2 |
| `vuejs/core`, `packages/reactivity/src/effect.ts` | 10 (`batch`, `startBatch`, `endBatch`, `refreshComputed`, `effect`, `stop`, `pauseTracking`, `enableTracking`, `resetTracking`, `onEffectCleanup`) | 10 / 10 |
| **Total** | **16** | **14 / 16 (88%)** |

Small, non-random sample — not a claim about the ecosystem — but consistent
with the expectation that disciplined library code (Vue's, Redux's) already
annotates every exported return type, usually via lint rule, while smaller
utility exports (NestJS's `mixin`, Zod's `datetimeRegex`) skip it when the
inferred type is "obviously" fine to the author. Redux's `createStore` is
also a real-world confirmation that `NoInfer<T>` already ships in production
code today for exactly the reason §1c describes (`enhancer?:
StoreEnhancer<Ext, StateExt>` composes with `NoInfer<Ext>` in the return
type to stop `Ext` being inferred from the wrong argument).

**How many callbacks rely on contextual typing, and would (A)/(C) still
work?** Every one of these files' callback-taking calls (`Array.prototype`
methods, event handlers, `computed(() => ...)` in Vue's file) relies on
contextual typing for the callback's parameters, not on `noImplicitAny`
tripping. Under (C) (this report's recommendation), nothing changes here —
contextual typing is untouched. Under (A), it would also still work
unchanged, since (A) only proposed replacing inference for a function's
*own declared* parameters with body-driven inference; a callback's
parameters are still contextually typed from the higher-order function's
signature either way. This is not a point in favor of (A); it just shows (A)
and (C) are equivalent on this specific, large fraction of real callback
code — the difference between them is entirely in the smaller slice of
top-level, non-contextually-typed function parameters.

**Error-message quality, HM-style vs. local, same mistake.** Take `const c =
firstOf(1, "x")` for `function firstOf<T>(a: T, b: T): T`. TypeScript today
(local/bidirectional): `Argument of type '"x"' is not assignable to
parameter of type '1'.` — one line, names the exact argument and the exact
type it collided with. A full-HM system unifying the same call across a
whole-program constraint graph (the shape Crystal's whole-program inference
or an un-annotated OCaml function used polymorphically across many call
sites produces) instead reports a unification failure between two type
variables whose origin may be several calls and several functions away —
the well-documented "HM error message far from the mistake" problem
(`research-hm-sound.md` §2's comparison table already rates plain HM/W/J
"good" and Simple-sub/MLsub "poor to moderate" specifically on this axis, and
rates today's TypeScript/LTI "best in class"). This is direct, first-hand
confirmation of why option (C), not (A), keeps TypeScript's actual strength.

**Compile-time cost.** (C) is close to free: no new solver, only new checks
at points already visited (the excess-property check already exists for
plain object literals; extending it to spread results is the same check on
one more AST shape; narrowing invalidation is one more predicate evaluated
where invalidation is already computed for direct writes). (B)-style
call-site return inference, if added for the narrow non-generic-unannotated-
function case, needs the same recursion-depth cap Pyright uses, for the same
reason: without a cap, a call chain of unannotated functions makes
compilation time depend on call-graph depth, not file size. (A) is the
expensive option: whole-module (at minimum) constraint collection per
inference run, repeated on every incremental recheck of any function in the
same inference group.

## 6. Interactions

**With nominal records (`sound-mode-design.md` §B).** Object-literal-to-
nominal-type inference is a *checking* rule (bidirectional-first, unique-
field-match fallback), not a return-type or parameter-type *inference* rule
in the sense this report covers — but the fix in §4 for generic spread into
a return position is exactly the same code path: once records are nominal,
`{...a, value: "abc"}` is checked as a nominal-`Constructor` literal like any
other, and the excess/override check that closes #50559 (rule 7 above) is
free once §B's own literal-checking rule exists — this report's finding is
the concrete justification for why that rule matters for *inference*, not
just for object-literal ergonomics.

**With variance (inferring `readonly` parameters).** TypeScript infers
nothing here today: there is no parameter modifier corresponding to C++'s
`const T&` or Rust's default-immutable bindings; the only readonly-adjacent
inferred position is an array/tuple parameter's own declared `readonly T[]`
vs `T[]`, which is a written annotation, not an inferred one. Nothing to fix
in Phase 1; declared-site variance (`sound-mode-design.md` §C) already
covers the one place variance is decided, and it is decided at the
declaration, not inferred from a parameter's usage.

**With `as` bans.** Every unsoundness case in §2 is exactly where a real
codebase reaches for `as` today: `mutate(o); (o.x as string).toUpperCase()`
"fixes" the false positive sound mode would introduce for rule 5 above by
re-asserting the narrowing after the call — which is fine, because in sound
mode's `as` rule (`sound-mode-design.md` §I), `string | undefined` and
`string` are already related by `isSubtype`, so this specific `as` stays a
legal, narrow assertion, not an escape into `Any`. The generic-spread case
(#50559) is different: today's silent accept means no `as` is needed at
all; closing it will *introduce* the first place a user needs one (`{...a,
value: "abc" as any as T["value"]}` for a genuinely intentional override),
which is the correct, visible trade — a hole becomes a visible cast.

**With spread (return types).** Covered above (#50559) — the one return-type
interaction spread has that matters for soundness. Spread inside a call
argument list (`f(...args)`) is a separate, already-sound mechanism
(`getSpreadArgumentType`, `checker.go:29888`) not implicated in any finding
here.

**With typed exceptions / inferred `throws` sets.** Not applicable to
today's TypeScript, and not recommended as an inference target for sound
mode. TypeScript has no `throws` clause and no typed-exception mechanism at
all; a Zig-style inferred error set requires the language to first have
checked, closed error types to infer *from* — a precondition sound mode's
own scope (Phase 1-3 in `sound-mode-design.md`) never establishes. Adding
inferred `throws` sets would be a new, large feature orthogonal to "better
inference of the types that already exist," not a refinement of it; out of
scope for this report's recommendation.

## Proposed rules for sound mode

1. **Return type = union of return expressions, literals kept exact.**
   Unchanged from today. ACCEPT: `function f(x: boolean) { if (x) return 1;
   return "a"; }` → `"a" | 1`.
2. **Recursive functions require a return annotation.** Unchanged. REJECT:
   `function fib(n) { return n<=1 ? n : fib(n-1)+fib(n-2); }` with no
   annotation.
3. **Generic covariant inference (`getCommonSupertype`) must find a true
   common supertype or fail loudly, never silently pick an arbitrary
   candidate.** REJECT (new): `pick(new Dog(), new Cat())` where `Dog`/`Cat`
   are structurally identical siblings with no declared relation — "cannot
   infer a principal type for T; add an explicit type argument."
4. **Narrowing on a property is invalidated by any call that can reach the
   narrowed reference** (as an argument, a captured variable, a receiver, or
   a reachable global) unless the call's own signature proves it cannot
   write to that property. REJECT (new): `if (o.x !== undefined) {
   mutate(o); o.x.toUpperCase(); }` for `mutate(o: {x: string|undefined}):
   void`. ACCEPT unchanged: the same shape where `mutate` provably cannot
   reach `o`.
5. **Object literals built with spread are checked exactly like any other
   object literal against their expected/constrained type**, including
   generic constraints. REJECT (new, closes #50559): `function
   modify<T extends {value:number}>(a: T): T { return {...a, value:
   "abc"}; }`.
6. **Evolving `let x = []` stays sound only within one straight-line scope,
   read after every push; it is never generalized and never handed to a
   closure before all pushes are visible to the checker.** ACCEPT unchanged:
   push-then-return in the same function. REJECT (new, matches
   `sound-mode-design.md` §A's Phase 1 array rule): the evolving array
   passed into a callback before its final shape is known.
7. **`let` widens literal initializers to their base type; `const` and
   `<const T>` do not.** Unchanged.
8. **Contextual typing for parameters is unchanged**, including for
   overloaded/generic higher-order functions; the two-phase
   concrete-arguments-first-then-callbacks order (§1f) stays, since it is
   the mechanism, not the bug — the bug is only ever in what a poorly-typed
   *concrete* argument (`{}`, `[]`) locks in before the callback runs, which
   is a call-site authoring problem, not an inference-engine problem.
9. **`Object.keys`, `for-in`, and array destructuring of unknown-length
   arrays keep today's conservative typing.** No change recommended; the
   ergonomic cost of the conservative default is real but the alternative
   (inferring `(keyof T)[]` or `T` without `noUncheckedIndexedAccess`) is a
   genuine soundness regression, not a strictness preference.

## Cost table

| Change | New code needed | Compile-time cost | Breaks existing code? |
|---|---|---|---|
| Rule 3 (reject non-principal generic pick) | One new branch in `getSingleCommonSupertype`'s failure path + one diagnostic (reuses 100081's shape) | None — same work already done, just a different outcome on failure | Only code relying on the arbitrary pick, i.e. code that never noticed which of two structurally-identical types it got |
| Rule 4 (narrowing invalidation across calls) | A reachability check over a call's arguments/receiver/captured scope, run where invalidation is already computed for direct writes | Small, proportional to the call's own argument list, not the whole program | Any code today relying on narrowing surviving a call that *can* mutate — by definition, exactly the unsound cases in §2.2 |
| Rule 5 (spread checked like a literal) | Route the spread-result object type through the same excess/override check §B already defines for plain literals | None beyond what §B already costs | Any code intentionally overriding a spread field to a different, compiler-invisible type — the #50559 pattern itself |
| Rule 6 (evolving-array scope limit) | None beyond `sound-mode-design.md` §A's existing Phase 1 decision (arrays are simply not generalized) | None | Code passing an in-progress evolving array into a closure — already flagged "not supported" by Phase 1 for an unrelated reason (no generalization at all) |
| Rules 1, 2, 7, 8, 9 | None | None | None — these are confirmations of already-correct behavior |

## Open questions for the designer

1. Rule 4's reachability check needs a precise definition of "can reach the
   narrowed reference" — is passing the *narrowed property's container* as
   an argument enough to invalidate, or only passing the property itself?
   The probes here only tested the container case; a narrower rule (only
   invalidate when the exact narrowed expression is itself passed) would
   under-invalidate the confirmed `o.reset()` method-call case.
2. Should rule 4 apply to `readonly` properties at all? A `readonly` field
   cannot be reassigned through any reference, so no call can invalidate a
   narrowing on it — worth confirming this exemption explicitly rather than
   leaving it as an accidental consequence of the reachability check always
   returning "no" for a field with no writable path.
3. Rule 3's diagnostic fires whenever two candidates are structurally tied;
   how often does this happen in real generic code with more than two call
   sites (e.g. a `pick`/`coalesce`-style helper called with many small,
   similar option objects)? Worth measuring against a real dependency tree,
   not just the two-argument probes here, before deciding whether it needs
   an opt-out.
4. Given `NoInfer<T>` is already real, shipped, and used in production
   (Redux's own `createStore`), should sound mode simply keep today's
   `NoInfer` semantics unchanged, or does the nominal-records/HM-core switch
   in `sound-mode-design.md` change what a "substitution type with an
   `unknown` constraint" even means once structural object types no longer
   exist?
5. Pyright's call-site return type inference (§3, §4 option B) was rejected
   as a *primary* strategy, but nothing here rules it out as a narrow,
   separate addition for the specific case of an unannotated, non-generic,
   non-exported function — is that worth prototyping on its own, independent
   of the rest of this report's recommendation?
6. This report found no evidence that TypeScript needs Zig-style inferred
   error sets (§6); confirm the council agrees this is out of scope before
   it is dropped from every later document.
7. The `.d.ts`-emission widening found in §1a (function-call results widen
   in declaration output even though the checked type keeps literals) is a
   pre-existing TypeScript behavior, not a sound-mode design point — flag it
   to whichever council member is covering declaration-file/emit boundaries,
   since it means a `.d.ts` consumer and the original file's own checker can
   legitimately disagree about a value's literal-ness.
8. Sample size in §5 is four files, two of them barely represented by the
   `export function` regex (Zod's file is overwhelmingly class- and
   const-based). Before citing the 88% figure anywhere outside this report,
   either widen the sample or narrow the claim to "top-level function
   exports specifically," not "exported functions" generally.

## References

- `tsc/internal/checker/inference.go` — `getCommonSupertype` (1531),
  `getSingleCommonSupertype` (1558), `findLeftmostType` (1569),
  `getCovariantInference` (1434), `getContravariantInference` (1463),
  `getCommonSubtype` (1580), `unionObjectAndArrayLiteralCandidates` (1470).
- `tsc/internal/checker/checker.go` — `getReturnTypeFromBody` (20448),
  `checkAndAggregateReturnExpressionTypes` (20580), `getWidenedType` (18677),
  `getWidenedLiteralType` (25875), `widenTypeInferredFromInitializer`
  (17184), `getWidenedLiteralTypeForInitializer` (17199),
  `getContextuallyTypedParameterType` (29846), `getContextualSignature`
  (10445), `inferFromAnnotatedParametersAndReturn` (10420), `resolveCall`
  (9022), `isContextSensitive` (31285), `checkIdentifier` and its closure-
  flow-container extension (11226, loop at 11319-11327), `InferencePriority`
  constants (303-318), `IntrinsicTypeKindNoInfer` (357) and its `NoInfer`
  constraint comment (27211).
- `tsc/internal/checker/flow.go` — `isPastLastAssignment` (2668),
  `getEvolvingArrayType` (1509), `getElementTypeOfEvolvingArrayType` (1520),
  `addEvolvingArrayElementType` (1557), `finalizeEvolvingArrayType` (1566).
- `tsc/internal/checker/utilities.go` — `isConstantVariable` (1083),
  `isParameterOrMutableLocalVariable` (1087).
- `tsc/internal/bundled/libs/lib.es5.d.ts` — `Array<T>.reduce` overloads
  (1291-1297).
- [microsoft/TypeScript#50559, "Type safety loss with generic return types
  and object spread"](https://github.com/microsoft/TypeScript/issues/50559)
  — reproduced against this fork, still present.
- [Pyright, `docs/type-inference.md`, "Call-site Return Type
  Inference"](https://github.com/microsoft/pyright/blob/main/docs/type-inference.md)
- [Flow, "Annotation Requirement"](https://flow.org/en/docs/lang/annotation-requirement/)
  — function parameters required except in contextual positions; module
  exports required; class method returns required.
- [Flow, "Types-First: A Scalable New Architecture for
  Flow"](https://flow.org/blog/2020/05/18/Types-First-A-Scalable-New-Architecture-for-Flow/)
  and the fuller [Medium
  post](https://medium.com/flow-type/types-first-a-scalable-new-architecture-for-flow-3d8c7ba1d4eb)
  — module-boundary annotations adopted for error locality (confusing
  inferred types found once annotations were filled in) and for parallel,
  per-file checking performance.
- [Flow, "Introducing: Local Type Inference for
  Flow"](https://medium.com/flow-type/introducing-local-type-inference-for-flow-6af65b7830aa)
- Hegel retrospective, already cited in `research-hm-sound.md` §6 — kept
  here only for the specific declaration-vs-usage inference contrast in §3's
  table.
- Effective TypeScript, "The Seven Sources of Unsoundness in TypeScript" —
  already cited in `research-hm-sound.md`; §2.6's `Object.keys` discussion
  (Item 54 in the book) is the standard reference for that specific
  ergonomics/soundness tension.
- Real-world samples (§5):
  [reduxjs/redux `createStore.ts`](https://raw.githubusercontent.com/reduxjs/redux/master/src/createStore.ts),
  [nestjs/nest `injectable.decorator.ts`](https://raw.githubusercontent.com/nestjs/nest/master/packages/common/decorators/core/injectable.decorator.ts),
  [colinhacks/zod `types.ts`](https://raw.githubusercontent.com/colinhacks/zod/main/packages/zod/src/v3/types.ts),
  [vuejs/core `effect.ts`](https://raw.githubusercontent.com/vuejs/core/main/packages/reactivity/src/effect.ts).
- Inputs from other council work: `.workplace/docs/research-hm-sound.md`,
  `.workplace/docs/sound-mode-design.md` §A (HM core), §B (nominal records),
  §C (declared-site variance), §E (unions/narrowing/exhaustiveness), §I
  (`any`/`as`/escape hatches), `.workplace/docs/sound-mode-council-decision.md`.
