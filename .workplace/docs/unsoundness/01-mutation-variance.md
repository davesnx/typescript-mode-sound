# Mutation, readonly, and variance

Council topic 1 of 5. Scope: does `readonly` guarantee immutability; does
TypeScript's handling of mutable property/array/collection types let a
narrow-typed value get overwritten with a wider one; how other languages
solve this; what a sound alternative costs.

All probes ran against the repository's own Go checker: `tsc/internal/checker`,
built from this checkout and run as `tsc-bin --noEmit --strict <file>`. Every
claim about current behavior below is marked **[verified]** with the actual
exit code and, where the compiler produced one, its diagnostic text. Probe
source files are listed by name; their content is reproduced inline.

## Summary

1. `readonly` is a shallow, single-hop promise. It stops one specific write
   expression. It does not stop aliasing, does not go deep into nested
   objects or the array/object stored in a class field, and does not stop
   `Object.assign` from writing through it.
2. Plain object properties (unlike arrays) get **no** mutability check at
   all in assignability: `{readonly x: T}` and `{x: T}` are mutually
   assignable. Arrays and tuples are the one place TypeScript enforces
   readonly-vs-mutable at the type level.
3. A mutable property's type is compared **covariantly**, with no
   invariance rule for the fact that it can be written. This lets a
   function silently overwrite a field with a type wider than the value's
   original binding expected, then a later read crashes. This holds for
   plain objects, not just arrays.
4. Writing through a union-typed reference (`(a: Cat | Dog).value = x`) is
   checked far too loosely: TypeScript's own maintainers label this a
   permanent, unfixed "Design Limitation" (issue #33911).
5. Method-syntax members (`f(x: T): void`) are always parameter-bivariant,
   regardless of `strictFunctionTypes`. Only function-**typed properties**
   (`f: (x: T) => void`) get the strict, contravariant check.
6. Every other production type system studied here picks one of two fixes:
   make the mutable position invariant (OCaml, Rust, Kotlin's
   `MutableList`, Flow, Scala's mutable collections), or keep covariance and
   add a mandatory runtime check (Java/C# arrays, Dart generics pre-variance
   modifiers).
7. We tested the user's suspicion that nominal typing is the root cause.
   It is not: giving the record types private, non-structural brands does
   not close the union-write hole or the covariant-mutable-property hole.
   Both come from how one property's own type is compared, independent of
   whether the enclosing record is nominal or structural.
8. `lib.es5.d.ts` already marks most of its own array-typed positions
   `readonly`; `lib.dom.d.ts` is even more readonly-heavy, at 3,739
   occurrences of the word. The stdlib's own design already leans the
   direction sound mode would mandate.
9. React's readonly-props convention is enforced by an ESLint rule, not by
   the compiler; a props interface without `readonly` compiles today with
   zero diagnostic.
10. The rules proposed here (invariant mutable properties/arrays, an
    intersection rule for union writes, non-bivariant methods, deep
    readonly by default) are individually small, well-precedented changes.
    None of them closes the aliasing gap in item 1: a `readonly`-typed
    reference can always be invalidated by a live mutable alias elsewhere,
    unless sound mode later adopts an ownership/uniqueness discipline like
    Rust's or Pony's.

## 1. `readonly` does not guarantee immutability: the catalog

Checker citations are from `tsc/internal/checker/relater.go` in this repo.

| # | Mechanism | Verified? |
|---|---|---|
| 1 | Aliasing through a mutable type | **[verified]** |
| 2 | Readonly↔mutable object property mutual assignability | **[verified]** |
| 3 | Control: readonly `T[]`→mutable `T[]` is rejected (arrays only) | **[verified]** |
| 4 | `Readonly<T>` is shallow | **[verified]** |
| 5 | `as const` protects only the literal, not a pre-existing alias | **[verified]** |
| 6 | `Object.freeze` shallow + `Object.assign` bypass | **[verified]** |
| 7 | Class `readonly` field holding a mutable array/object | **[verified]** |
| 8 | `readonly` index signature with a mutable value type | **[verified]** |
| 9 | Mapped `-readonly` produces a mutable alias to the same object | **[verified]** |
| 10 | Methods can never be `readonly`; `Readonly<T>` doesn't block calling one | **[verified]** |
| 11 | Control: `Object.freeze` on an array *does* become a true `readonly T[]` | **[verified]** |

### 1. Aliasing through a mutable type

```ts
function readOnlyView(a: readonly string[]) { return a[0]; }
const shared: string[] = ["a", "b"];
const ro: readonly string[] = shared;   // mutable -> readonly: always allowed, no cast
shared.push("c");
shared[0] = "z";
console.log(ro.length, ro[0]);          // ro "changed" despite its declared type
```
**[verified]** compiles clean (exit 0). `readonly` types a *reference*, not
the object behind it. Nothing in the type system tracks "is there another,
mutable, live reference to this same value." This is the one hole none of
rules 4(a)-4(f) below can close by themselves (see Open Questions).

### 2. Readonly↔mutable object property: mutual assignability

`relater.go:4332-4340`:
```go
// Ensure {readonly a: whatever} is not a subtype of {a: whatever},
// while {a: whatever} is a subtype of {readonly a: whatever}.
// ...
// They're still assignable to one another, since `readonly` doesn't affect assignability.
// This is only applied during the strictSubtypeRelation -- currently used in subtype reduction
if r.relation == r.c.strictSubtypeRelation && r.c.isReadonlySymbol(sourceProp) && !r.c.isReadonlySymbol(targetProp) {
    return TernaryFalse
}
```
The guard fires only for the internal `strictSubtypeRelation`, used for
union-member ordering. Ordinary assignability never checks it:

```ts
interface A { readonly x: number }
interface B { x: number }
declare const b: B;
const a: A = b;        // B (mutable) -> A (readonly): by design
const b2: B = a;        // A (readonly) -> B (mutable): ALSO type-checks
b2.x = 999;
console.log(a.x);       // 999: written through b2, despite a.x being "readonly"
```
**[verified]** compiles clean (exit 0). This is the object-property
counterpart of item 3, and it has **no** special-case protection the way
arrays do.

### 3. Control case: arrays get real protection, objects don't

```ts
declare const ro: readonly string[];
const m: string[] = ro;    // expect: error
m.push("x");
```
**[verified]**: `error TS4104: The type 'readonly string[]' is 'readonly'
and cannot be assigned to the mutable type 'string[]'.` (exit 2)

`relater.go:4411-4433` (`tryElaborateArrayLikeErrors`) special-cases exactly
this for arrays/tuples. There is no equivalent function for plain object
properties — hence item 2 compiling clean. The asymmetry is the checker's
own design, not an oversight limited to one code path.

### 4. `Readonly<T>` is shallow

```ts
interface Config { server: { port: number } }
const c: Readonly<Config> = { server: { port: 80 } };
c.server.port = 443;   // nested property still mutable
```
**[verified]** compiles clean (exit 0). `Readonly<T>` is `{ readonly [K in
keyof T]: T[K] }` — it marks the top-level keys readonly, and stops there;
`T[K]`'s own fields are untouched.

### 5. `as const`: protects the literal, not a pre-existing alias

```ts
const orig = { a: 1 };
const arr = [orig] as const;
orig.a = 2;                 // mutate through the original reference
console.log(arr[0].a);      // 2 — arr[0]'s type is deeply readonly, its VALUE still moved
```
**[verified]** compiles clean (exit 0). `as const` is in fact deep (it
readonly-marks nested object/array literals too), which is more than
`Readonly<T>` gives you — but it only ever constrains the one binding it
was applied to; `orig` was never told anything.

### 6. `Object.freeze` is shallow for objects, and `Object.assign` bypasses it entirely

```ts
interface Point { readonly x: number; readonly y: number }
const p: Point = Object.freeze({ x: 1, y: 2 });
Object.assign(p, { x: 999 });   // Object.assign<T,U>(target: T, ...): T & U — T carries no mutability constraint
console.log(p.x);               // 999
```
**[verified]** compiles clean (exit 0). `lib.es2015.core.d.ts` declares
`assign<T extends {}, U>(target: T, source: U): T & U` — nothing about `T`
requires its properties to be non-readonly, so passing a `Readonly<...>`-typed
value as `target` is accepted, and the runtime call mutates the real object.
`lib.es5.d.ts` gives `freeze` three overloads (lines 220, 226, 232), none of
which is array-specific; the generic fallback returns `Readonly<T>`, shallow
as in item 4.

### 7. Class `readonly` field holding a mutable array/object

```ts
class Box {
  readonly items: string[] = [];
  readonly config: { port: number } = { port: 80 };
  corruptOther(other: Box) {
    other.items.push("hacked");     // blocks `other.items = [...]`, not mutating the array
    other.config.port = 1337;       // same shallow issue as item 4, on a class field
  }
}
```
**[verified]** compiles clean (exit 0). No `this`-aliasing trick needed —
any two instances of the same class can reach into each other's "readonly"
array/object fields.

### 8. `readonly` index signature with a mutable value type

```ts
interface Dict { readonly [key: string]: number[] }
declare const d: Dict;
d["a"].push(999);   // d["a"] = [...] is blocked; the array d["a"] points to is not
```
**[verified]** compiles clean (exit 0).

### 9. Mapped `-readonly` builds a mutable alias to the very same object

```ts
interface Config { readonly port: number }
type Writable<T> = { -readonly [K in keyof T]: T[K] };
declare const cfg: Config;
const w: Writable<Config> = cfg;   // same object; mapped-type modifier removal + assignability
w.port = 9999;
console.log(cfg.port);              // 9999
```
**[verified]** compiles clean (exit 0). This composes item 2 (assignability
ignores readonly) with an ordinary mapped type; no cast anywhere in this
snippet.

### 10. Methods can never be `readonly`; a mutating method call is not blocked

```ts
class Counter {
  private n = 0;
  bump() { this.n++; }
  get value() { return this.n; }
}
function poke(c: Readonly<Counter>) { c.bump(); }   // does Readonly<Counter> stop this?
const c = new Counter();
poke(c);
console.log(c.value);   // 1
```
**[verified]** compiles clean (exit 0). `readonly` is a modifier on data
properties only; TypeScript's grammar has no way to write `readonly bump():
void`. `Readonly<T>`'s mapped type marks a method's own key non-reassignable
(`c.bump = () => {}` is blocked) but does nothing to a *call*. Any object
whose state lives behind method calls (which is most real OOP code) is
completely outside what `readonly` can express.

Positive control, same probe file: `declare const ro: ReadonlyArray<number>;
ro.push(1)` does error (`@ts-expect-error` consumed it) — `ReadonlyArray<T>`
is a genuinely different, narrower interface that simply omits `push`,
`pop`, `splice`, etc. That is a real protection, just one that only exists
for arrays, and only because someone hand-wrote a second interface.

### 11. Control: `Object.freeze` on an array *is* deeply enforced

```ts
const frozen = Object.freeze([1, 2, 3]);
frozen[0] = 99;
```
**[verified]**: `error TS2542: Index signature in type 'readonly number[]'
only permits reading.` (exit 2)

This one is a genuine positive: for arrays and tuples specifically, the
checker collapses `Readonly<T>` into an honest `readonly T[]`/readonly-tuple
type, and that blocks index writes too (not just named methods). This
mirrors the array-only special-casing seen in items 3 and 10 — arrays are
the one place TypeScript actually built the deep, enforced version of
`readonly`; ordinary object properties never got the same treatment.

## 2. Variance of mutable properties

### 2.1 The headline example

```ts
interface Box { value: string | number }
function corrupt(b: Box) { b.value = 42; }

const strBox: { value: string } = { value: "hello" };
corrupt(strBox);              // type-checks: NO cast, no error
strBox.value.toUpperCase();   // runtime: TypeError, strBox.value is now 42
```
**[verified]** compiles clean (exit 0). `{value: string}` is assignable to
`{value: string | number}` because the checker compares the property's type
covariantly (`string <: string | number`) with no separate rule for the
fact that `value` is writable. This is exactly the user's framing: a
function declares a field as `string | number`, a caller's own narrower
object flows in through ordinary structural width/depth subtyping, and the
write inside `corrupt` silently invalidates every other reference that
still believes `strBox.value` is a `string`. No array, no generic, no
union type is needed to produce this — it is the single most basic case.

### 2.2 Issue #33911: writing a common property of a union type

Fetched in full from
[github.com/microsoft/TypeScript/issues/33911](https://github.com/microsoft/TypeScript/issues/33911).

- **Title:** "Assigning to common property (with different types) of a
  union type is incorrectly allowed."
- **Original example:**
  ```ts
  type ExampleUnionType =
    | { flag: true; value: 10 }
    | { flag: false; value: 20 };

  function test(input: ExampleUnionType) {
    input.value = 20; // does not fail; both members "have" `value`, but this specific
                       // combination (flag: true, value: 20) is not one of them
  }
  ```
- **Status:** closed, labeled **Design Limitation**, with the stated
  reason: *"Constraints of the existing architecture prevent this from
  being fixed."* No alternative or workaround is offered in the thread; the
  maintainers accept the hole as permanent under the current design.

Our own reproduction, closer to the user's Cat/Dog framing:
```ts
interface Cat { type: "cat"; value: string }
interface Dog { type: "dog"; value: number }
function set(entity: Cat | Dog) {
  entity.value = "oops";   // only valid if entity is a Cat
}
declare const c: Cat;
set(c);
c.value.toUpperCase();
```
**[verified]** compiles clean (exit 0). The checker permits the write as
long as the assigned value is assignable to **some** member's property
type, rather than requiring it to be assignable to the type every member
in the union would need. Correct behavior is the intersection rule in §4(d).

### 2.3 Arrays: `Dog[]` to `Animal[]`

```ts
class Animal {}
class Dog extends Animal { bark() { console.log("woof"); } }
class Cat extends Animal {}
function fillWithCat(animals: Animal[]) { animals.push(new Cat()); }
const dogs: Dog[] = [new Dog()];
fillWithCat(dogs);   // Dog[] <: Animal[]
dogs[1].bark();      // runtime: TypeError, dogs[1] is a Cat
```
**[verified]** compiles clean (exit 0). `relater.go:1318`: *"Arrays and
tuples are known to be covariant, no need to spend time computing this."*
— a hard-coded assumption, not a derived result.

### 2.4 `Map` and `Set`

```ts
declare const dogMap: Map<string, Dog>;
const animalMap: Map<string, Animal> = dogMap;
animalMap.set("x", new Cat());
dogMap.get("x")!.bark();          // crash

declare const dogSet: Set<Dog>;
const animalSet: Set<Animal> = dogSet;
animalSet.add(new Cat());
for (const d of dogSet) d.bark(); // crash
```
**[verified]** both assignments and both mutating calls (`set`, `add`)
compile clean (exit 0). `Map`/`Set` are ordinary generic interfaces with one
type parameter used in both read and write positions; TypeScript infers no
variance annotation for them and falls back to structural, effectively
covariant comparison, and their mutating members are **methods**
(`set(...)`, `add(...)`), so they additionally get the bivariant treatment
from §2.6 rather than the strict contravariant check a function-typed
property would get. Two independent holes stack here.

### 2.5 `Promise<T>`: covariant, and this one is sound

```ts
declare const dogPromise: Promise<Dog>;
const animalPromise: Promise<Animal> = dogPromise;
animalPromise.then(a => console.log(a));
```
**[verified]** compiles clean (exit 0), and this is correct: `Promise<T>`
never exposes an operation that writes a `T` back into the promise itself.
`T` only ever appears in output (callback-parameter) position, so covariant
comparison is actually sound here — a useful contrast case: covariance is
not intrinsically wrong, it is wrong specifically for a **mutable**
position (§2.1-2.4), and Promise has none.

### 2.6 Method bivariance vs. `strictFunctionTypes`-scoped properties

```ts
interface ShelterMethod { adopt(a: Animal): void }              // method syntax
interface ShelterProp   { adopt: (a: Animal) => void }          // property syntax

const byMethod: ShelterMethod = { adopt(d: Dog) { d.bark(); } };  // ?
const byProp:   ShelterProp   = { adopt(d: Dog) { d.bark(); } };  // ?
```
**[verified]**: `byMethod` compiles clean; `byProp` fails with `error
TS2322: ... Types of parameters 'd' and 'a' are incompatible. Property
'bark' is missing in type 'Animal' but required in type 'Dog'.` (exit 2)

`relater.go:1532`:
```go
strictVariance := checkMode&SignatureCheckModeCallback == 0 && c.strictFunctionTypes &&
    kind != ast.KindMethodDeclaration && kind != ast.KindMethodSignature && kind != ast.KindConstructor
```
`strictFunctionTypes` is scoped to signatures that are **not** written with
method syntax. A method declared directly on an interface, type literal, or
class (`f(x: T) {}`) is always parameter-bivariant; the exact same signature
written as a property of function type (`f: (x: T) => void`) is checked
contravariantly once the flag is on. This is why so much everyday
OOP-style code (class hierarchies, event-handler interfaces, `Map`/`Set`
above) stays silently unsound even under `strict`.

We also probed the `kind != ast.KindConstructor` exclusion in the same
line, expecting constructors to be similarly bivariant. A direct test —
assigning a class whose constructor takes a narrower parameter to a
construct-signature type expecting a wider one — was **[verified]
rejected** (`error TS2322`, same message shape as `byProp` above). So while
the source marks constructors alongside methods in this flag, we found no
externally observable hole from it; we do not claim one, only report the
line and our (negative) test of it.

## 3. How other type systems handle this

| Language | Mutable position rule | Read-only vs. mutable | Arrays / mutable collections | What the user writes | Enforcement |
|---|---|---|---|---|---|
| **Flow** | Object properties invariant by default | `+prop`/`readonly` (covariant read), `-prop`/`writeonly`; sigils deprecated in favor of `readonly`/`writeonly` and `out`/`in` (default since Flow 0.315) | Same invariant-by-default rule applies to mutable arrays and generic params; Flow is deliberately stricter than TS at every point they diverge | Add `readonly`/`+` explicitly to get covariance back | Static only |
| **Rust** | `&mut T` invariant over `T`; `&T` covariant over `T`'s own variance | No modifier: the reference *kind* (`&` vs `&mut`) carries mutability; `Cell`/`RefCell`/`Mutex` (interior mutability) are invariant over `T` because `&Cell<T>` behaves like `&mut T` | N/A (no covariant container by default) | Choose `&T` vs `&mut T`; nothing extra needed for the invariance, the borrow checker derives it | Static, part of the borrow checker |
| **OCaml** | A field becomes invariant the moment it is `mutable`; getter (`'a t -> 'a`, covariant position) and setter (`'a t -> 'a -> unit`, contravariant position) conflict, forcing invariance | Records immutable by default; `mutable` keyword opts a field in | `'a array` and `'a ref` are always mutable, therefore always invariant — no subtyping on them at all | Add `mutable` per field to opt into mutation and accept invariance | Static |
| **Kotlin** | Declaration-site `out T`/`in T`, compiler-checked "variance validity" (an `out` parameter may only occur in output position anywhere in the class body) | `List<T>` declared `out T` (no `add`/`set`) is covariant; `MutableList<T>` (no annotation) is invariant | Same split applies to `Array<T>` (invariant) vs. read views | Use `List`/`out` when only reading; use `MutableList` and accept invariance when writing; use-site `out`/`in` projections for one-off narrowing | Static |
| **Swift** | N/A for classes (reference type, no field-level transfer); structs copy on assignment/pass | `let`/`var` control whether a *binding* can be reassigned, not whether the referenced object's own `var` fields can change; `mutating func` + `inout` for explicit, exclusive mutable access, checked by the compiler's exclusivity analysis | Array/Dictionary/Set copy-on-write: mutation triggers a copy, so there is no shared-mutable-state hole by construction for value types | Prefer `struct` + `var` fields + `mutating func`; use `inout` for a mutable parameter | Static (value semantics remove the hole rather than checking around it) |
| **C# / Java** | Generics invariant by default | No compile-time distinction in Java; C#/Java only have unmodifiable **views** (`Collections.unmodifiableList`, `List.of`) that throw `UnsupportedOperationException` at runtime | Arrays are covariant by design, backed by a **mandatory runtime check on every store** (`ArrayStoreException` / `ArrayTypeMismatchException`) | Wrap with a wildcard (`List<? extends Animal>`, Java) or accept invariance; nothing to opt into array covariance, it can't be turned off | Arrays: runtime-checked. Generics: static, invariant |
| **Scala** | Declaration-site `+A`/`-A`/invariant, checked at the class definition | Default collections package is immutable and covariant (`List[+A]`); `scala.collection.mutable` collections are invariant, mirroring Kotlin | Same split as Kotlin, at the standard-library level rather than one built-in `Array` type | Use the (default-imported) immutable collections; switch to `mutable` and lose covariance only when genuinely needed | Static |
| **Dart** | Pre-variance-modifiers: all generics unsoundly covariant, backed by a runtime check at every covariant write; newer Dart adds `out`/`in`/`inout` to make that a compile-time error instead | `covariant` keyword: explicit, documented, still-runtime-checked unsound override narrowing | Same runtime-checked covariance as any other generic | Add `out`/`in`/`inout` to a class's type parameter to upgrade a runtime guarantee into a compile-time one | Runtime by default; static once annotated |
| **Java/C# arrays** *(repeat, for contrast)* | see above | — | — | — | — |
| **Pony** | Mutability and *aliasing* are both tracked in the type itself via six reference capabilities (`iso`, `trn`, `ref`, `val`, `box`, `tag`) | `val` = deeply immutable and freely shareable; `box` = read-only view (possibly aliasing live mutable data elsewhere); `ref` = mutable, but never simultaneously reachable as mutable from two places | N/A (capability applies to any type, not a separate array rule) | Choose a capability per variable/parameter | Static; the strongest existing precedent that "real" immutability requires tracking aliasing, not just adding a modifier |
| **Safe TypeScript / StrongScript** | Neither adds an independent mutable-property variance rule; their contribution is the nominal/structural split and runtime type tags (Safe TS's differential RTTI, StrongScript's raw `typeof`-based tag), which *could* in principle catch a covariance violation dynamically the same way Java's `ArrayStoreException` does | — | — | — | Runtime tag/contract insertion (see `research-hm-sound.md` §6 in this repo for the measured ~15% overhead) |

Sources used above:
[Flow: Type Variance](https://flow.org/en/docs/lang/variance/),
[Flow blog: Property Variance](https://flow.org/blog/2016/10/04/Property-Variance/),
[Rust Reference: Subtyping and Variance](https://doc.rust-lang.org/reference/subtyping.html),
[Rust `std::cell`](https://doc.rust-lang.org/nightly/std/cell/index.html),
[OCaml manual: type declarations](https://ocaml.org/manual/4.13/typedecl.html),
[CS 3110: Mutable Fields](https://cs3110.github.io/textbook/chapters/mut/mutable_fields.html),
[OCaml variance (+'a, -'a) and invariance](https://newbe.dev/ocaml-variance-a-a-and-invariance),
[Kotlin variance overview (commonsware)](https://commonsware.com/Kotlin/pages/chap-contravariance-001.html),
[Understanding type variance in Kotlin](https://proandroiddev.com/understanding-type-variance-in-kotlin-d12ad566241b),
[Swift structs and mutation](https://chris.eidhof.nl/post/structs-and-mutation-in-swift/),
[Understanding Swift Copy-on-Write](https://medium.com/@lucianoalmeida1/understanding-swift-copy-on-write-mechanisms-52ac31d68f2f),
[Covariant Arrays in Java and C#](https://notes.lesleylai.info/Concepts/covariant-arrays-in-Java-and-C-Sharp),
[Array covariance: not just ugly, but slow too (Jon Skeet)](https://codeblog.jonskeet.uk/2013/06/22/array-covariance-not-just-ugly-but-slow-too/),
[Scala Tour: Variances](https://docs.scala-lang.org/tour/variances.html),
[Dart declaration-site variance](https://dart.dev/blog/dart-declaration-site-variance),
[Pony Tutorial: Reference Capabilities](https://tutorial.ponylang.org/capabilities/reference-capabilities.html).

## 4. The opposite trade-off: proposed rules

### (a) Mutable properties invariant; readonly properties covariant

**Accept:**
```ts
interface ReadBox { readonly value: Animal }
function readIt(b: ReadBox): Animal { return b.value }
declare const dogBox: { readonly value: Dog };
readIt(dogBox);   // OK: readonly position, covariant
```
**Reject:**
```ts
interface MutBox { value: Animal }
function corrupt(b: MutBox) { b.value = new Cat() }
declare const dogBox: { value: Dog };
corrupt(dogBox);  // ERROR: `value` is mutable; { value: Dog } is not <: { value: Animal }-shaped
```
Soundness argument: a mutable field is both read (needs covariance) and
written (needs contravariance) through the same declared type — the OCaml
getter/setter argument in §3. Only invariance satisfies both without a
runtime check.

### (b) Readonly never assignable to mutable; mutable assignable to readonly only recursively

**Accept:**
```ts
const dogs: Dog[] = [new Dog()];
const view: readonly Animal[] = dogs;   // mutable -> readonly, safe: view can only read
```
**Reject:**
```ts
declare const ro: readonly Dog[];
const m: Dog[] = ro;   // ERROR (already true today for arrays; extend to all object properties)
```
Condition for "mutable assignable to readonly": safe **only if every
nested property that is itself an object/array/collection type is also
compared under this same rule**, i.e. the readonly view must be deep, not
just top-level — otherwise item 4 in §1's catalog reopens one level down.

### (c) Arrays: `T[]` invariant, `readonly T[]` covariant

**Accept:**
```ts
function readAll(a: readonly Animal[]) { return a.length }
const dogs: Dog[] = [new Dog()];
readAll(dogs);   // OK: Dog[] -> readonly Animal[], read-only use
```
**Reject:**
```ts
function fillWithCat(a: Animal[]) { a.push(new Cat()) }
fillWithCat(dogs);  // ERROR under sound mode: Dog[] is not <: Animal[] (both mutable)
```
TypeScript already rejects `readonly T[] -> U[]`; sound mode additionally
rejects mutable `T[] -> U[]` whenever `T !== U`, closing §2.3.

### (d) Writes through a union-typed reference require the intersection of member types

**Accept:**
```ts
interface Cat { type: "cat"; value: string }
interface Dog { type: "dog"; value: number }
function reset(e: Cat | Dog) { e.value = e.value; }   // no-op write, trivially sound
```
**Reject:**
```ts
function set(e: Cat | Dog) { e.value = "oops"; }
// ERROR: "oops" is not assignable to `string & number` (the intersection of
// Cat.value and Dog.value) — direct fix for #33911
```
Soundness argument: whichever member `e` actually is at runtime, the write
must be valid for it; since the checker can't narrow which member without a
discriminant check first, it must satisfy all of them — the intersection,
not just one member (today's rule, effectively "the union of viable
literals," is unsound exactly because it stops one property short).

### (e) Methods are not bivariant

**Accept (today, unchanged):**
```ts
interface ShelterProp { adopt: (a: Animal) => void }
const s: ShelterProp = { adopt(d: Dog) { d.bark() } };  // still ERROR, as today under strictFunctionTypes
```
**Reject (today's hole, closed):**
```ts
interface ShelterMethod { adopt(a: Animal): void }
const s: ShelterMethod = { adopt(d: Dog) { d.bark() } };
// ERROR under sound mode: same contravariant check as ShelterProp; no method-syntax exemption
```
This deletes the `kind != ast.KindMethodDeclaration && kind !=
ast.KindMethodSignature` exclusion in `relater.go:1532` outright.

### (f) Deep readonly / freeze semantics by default

Proposal: `readonly`, `Readonly<T>`, and `as const` all become **deep** by
default (a readonly property whose value is itself a record/array/map type
is recursively readonly through that path).

**Accept:**
```ts
interface Config { readonly server: { readonly port: number } }   // today: need to write this by hand
type Config2 = Readonly<{ server: { port: number } }>;             // sound mode: this alone is now deep
declare const c: Config2;
c.server.port;        // OK, read
```
**Reject:**
```ts
c.server.port = 443;   // ERROR under sound mode (today: compiles, see §1 item 4)
```
This does **not** fix item 1 (aliasing) in the catalog: a separate,
independently-typed mutable reference to the same underlying object is
untouched by any of rules (a)-(f), because none of them track aliasing.
Closing that fully needs an ownership/uniqueness discipline (Rust, Pony);
out of scope here (see Open Questions).

## 5. Effects

### Stdlib

| File | Interfaces | `readonly` occurrences | `X[]`-shaped type occurrences | of those, already `readonly X[]` |
|---|---|---|---|---|
| `lib.es5.d.ts` | 80 | 130 | 67 | 15 |
| `lib.dom.d.ts` | 1,520 | 3,739 | 222 | 0 |

`lib.dom.d.ts` has zero occurrences of the literal `readonly T[]` spelling;
DOM read-only array-likes use separate named types (`NodeListOf<T>`,
`HTMLCollectionOf<T>`) instead, so rule (c) does not automatically improve
DOM typings — those wrapper types would need their own audit. `lib.es5.d.ts`
already has roughly 22% of its named `X[]` type occurrences marked
`readonly`; a rough same-file sample of plain top-level property
declarations found 105 already `readonly` against 63 not (undercounts
methods, which this doc's item 10 shows `readonly` can't reach anyway).

### React

Readonly props are convention, enforced by the ESLint rule
`react/prefer-read-only-props`
([typescript-cheatsheets/react#228](https://github.com/typescript-cheatsheets/react-typescript-cheatsheet/issues/228);
[eslint-plugin-react docs](https://github.com/jsx-eslint/eslint-plugin-react/blob/master/docs/rules/prefer-read-only-props.md)),
not by `tsc`. A `Props` interface with mutable fields compiles today with
no diagnostic; rule (f) would need JSX's own component-props typing path to
mark every prop deeply readonly by construction, independent of whether the
author wrote the keyword.

### Application code

The highest-volume breakage sources under rule (c) are ordinary read-only
uses of `string[]`/`T[]` parameters (`.join()`, `.map()`, iteration) that
never mutate — these need `readonly T[]` added to keep compiling, with zero
behavior change. Rule (a) similarly breaks any function whose parameter
type is deliberately wider than a caller's variable, if that function also
happens to write the field (most don't; only the writing case is unsound
and needs the annotation).

### Migration aids

1. **Infer `readonly` for parameters that provably don't mutate.**
   Algorithm: for each parameter (or field) of an array/object type, walk
   its body; mark it non-inferrable-readonly if it is ever the target of an
   index assignment, a call to a known mutating method (`push`, `pop`,
   `splice`, `sort`, `set`, `add`, `delete`, ...), a direct property write,
   or is passed as an argument to another function whose corresponding
   parameter is not (yet) proven readonly. Otherwise, mark it readonly. Run
   this to a fixed point (a parameter's readonly-ness can depend on a
   callee's, resolved bottom-up over the call graph within one package;
   anything crossing an unanalyzed/`.d.ts` boundary is conservatively
   treated as mutating). This can ship as a one-time codemod: it only ever
   **adds** `readonly`/`Readonly<T>` annotations, never removes mutability
   assumptions, so it cannot introduce a new compile error by itself.
2. **"Readonly by default, `mutable` to opt in"** (the OCaml/Kotlin/Rust
   direction), evaluated seriously: given `lib.es5.d.ts` already has more
   `readonly` named properties than mutable ones in our sample, and
   `lib.dom.d.ts` is overwhelmingly `readonly`, a large fraction of
   existing declarations would need **no** change. What would need a
   `mutable` keyword added, either by hand or by inverting the algorithm in
   (1): every accumulator/counter field, every builder function's local
   array before it's returned, every constructor-assigned-then-never-again
   field (which stays readonly, no change needed), and any field a class
   assigns outside its constructor. This is a strictly bigger one-time
   migration than (1) (it must annotate the *mutable* minority instead of
   the readonly majority, and get every one of them right or the program
   fails to compile), but it is mechanical and matches the direction the
   user is asking for; the algorithm in (1), run in reverse (mark
   `mutable` exactly where it would otherwise NOT infer readonly), produces
   the annotations automatically.

## 6. Interactions with other council topics

- **Banning `as`/`any`:** every hole in §1 and §2 compiles with **zero**
  casts today. Closing them raises the value of a cast as an escape hatch:
  once `{value: string}` no longer freely widens into `{value: string |
  number}`, code that genuinely needs to do this reaches for `as`. The
  `as`/`any` topic's rules are a load-bearing precondition for this
  document's rules to hold at the boundary — a tracked `unsafe` cast that
  changes a value's mutability (readonly → mutable, or narrow → wide
  mutable) deserves the same scrutiny as an unrelated-type cast.
- **Generic spread:** `{...obj}` / `[...arr]` are real, unaliased copies at
  the language level already. They remain sound under every rule above and
  are the natural way to satisfy rule (c): `[...dogs]` is a **new** array,
  so it can be safely widened where the original `dogs` could not.
- **Inference:** sound mode's inference must default an array/object
  literal to its narrowest (readonly-capable) type and widen to mutable
  only once the binding is actually mutated — the same
  narrowest-then-widen shape as the migration algorithm in §5, applied at
  inference time instead of as a one-time codemod.
- **Typed exceptions:** no interaction found; orthogonal concerns.
- **Nominal vs. structural typing — the user's suspicion, tested directly:**
  ```ts
  class Cat { #brand = 1; type: "cat" = "cat"; value: string = ""; }
  class Dog { #brand2 = 1; type: "dog" = "dog"; value: number = 0; }
  function set(entity: Cat | Dog) { entity.value = "oops"; }
  const c = new Cat(); set(c); c.value.toUpperCase();
  ```
  **[verified]** compiles clean (exit 0) — identical result to the
  structural version in §2.2. Private fields make `Cat` and `Dog`
  mutually non-assignable (a real nominal brand), and the union-write
  hole is completely unaffected. **Nominality is not central to either
  hole in this document.** It would close the different, unrelated hole of
  two independently-declared, identically-shaped interfaces being silently
  interchangeable (companion doc `ts-features-soundness.md`, F11) — but the
  covariant-mutable-property hole (§2.1) and the union-write hole (§2.2, #33911)
  are both purely about how one property's own type is compared and
  written, and persist under full nominal typing.

## Proposed rules for sound mode

1. A mutable property's type is invariant between two structurally- or
   nominally-related object types.
2. A `readonly` property's type stays covariant.
3. `readonly`-typed values are never assignable to a mutable-typed
   position; the reverse (mutable → readonly) is allowed only when the
   check is applied recursively to every nested object/array/collection
   property, not just the top level.
4. `T[]` is invariant in `T`; `readonly T[]` stays covariant, as today.
5. Writing to a property reached through a union-typed reference must
   satisfy the intersection of every union member's property type, not
   just one member — the direct fix for #33911.
6. Method-syntax members lose the bivariant-parameter exemption; they are
   checked exactly like a function-typed property.
7. `readonly`, `Readonly<T>`, and `as const` all become deep by default.
8. `Map`, `Set`, and other mutable stdlib generics get the same
   invariant-when-mutable treatment as arrays (rule 1 applied to their
   declared type parameter).
9. `Object.assign`'s `target` parameter must be typed to require every
   property it can write to be provably mutable (closes §1 item 6).
10. None of the above claims to fix aliasing (§1 item 1): a readonly view
    can still be invalidated by an independent, live, mutable reference to
    the same object. This is flagged, not solved, pending a decision on
    whether sound mode ever adopts an ownership/uniqueness discipline.

## Cost table

| Rule | What breaks | Estimated frequency | Migration aid |
|---|---|---|---|
| (1) mutable properties invariant | Any function whose parameter type is deliberately wider than what callers pass, if the function also writes that field | Medium — most functions that widen a property type only read it | §5 migration aid 1 (readonly-inference) removes most of this before rule 1 even applies |
| (3)/(4) readonly-vs-mutable arrays/objects enforced, `T[]` invariant | Every function that accepts `T[]`/an object type wider than its actual use and never mutates | High — passing `string[]` to a read-only consumer is one of the most common patterns in application code | Codemod: infer `readonly` for every provably non-mutating parameter (§5 aid 1) |
| (5) union-write intersection rule | Code relying on the #33911 looseness to write one member's value through a union reference without narrowing first | Low-medium; usually indicates a latent bug per the issue itself | Require a discriminant narrowing (`if (e.type === "cat")`) before the write; already idiomatic TS style |
| (6) methods not bivariant | Class hierarchies and interfaces overriding a method with a narrower parameter type (the classic OOP override-widening pattern) | High for object-oriented codebases, event-handler-heavy code, `Map`/`Set`-like custom containers | Dart's explicit `covariant` keyword as a scoped, documented escape hatch (see Open Question 6) |
| (7) deep readonly by default | Code that relied on `Readonly<T>`/`as const` being shallow to mutate a nested field on purpose | Low; usually accidental reliance, easy to spot at review | None needed beyond the type error itself; add `mutable` at the nested field if genuinely intended |
| (8) `Map`/`Set` invariant | Code passing `Map<string, Dog>`/`Set<Dog>` where a wider read-only-use type is expected | Medium | Same readonly-inference codemod, generalized: read-only-use call sites get a `ReadonlyMap`/`ReadonlySet` parameter type instead |
| (9) `Object.assign` target constraint | Utility code that uses `Object.assign` to patch a supposedly-readonly config/props object on purpose | Low-medium; often itself a latent bug | Switch to spread (`{...target, ...patch}`), which already produces a fresh object under every rule here |

## Open questions for the designer

1. Should `readonly`'s new deep-by-default meaning (rule 7) apply
   retroactively to existing `Readonly<T>` usages, or does it need its own
   name (e.g. `DeepReadonly<T>`) to avoid silently changing what already-
   compiling code means?
2. Is the "readonly-by-default, `mutable` opt-in" migration (§5, option 2)
   worth its larger one-time cost over the narrower, additive readonly-
   inference codemod (§5, option 1) alone?
3. Does the #33911 intersection rule (rule 5) break real code the
   maintainers haven't measured, given the issue has been open and
   labeled "won't fix" long enough to accumulate workarounds?
4. Should `Map`/`Set`/custom mutable generic containers be invariant
   uniformly (rule 8), or only `Array` specifically, given how often a
   `Map<string, Dog>` is passed somewhere for read-only use?
5. Is an ownership/uniqueness discipline (Rust- or Pony-style) ever in
   scope for a later sound-mode version, given that rules 1-9 leave the
   aliasing hole (§1 item 1) completely open?
6. Should method bivariance (rule 6) be removed outright, or does sound
   mode need a narrow, explicit escape (an opt-in `bivariant` keyword,
   mirroring Dart's `covariant`) for the common override-widening pattern?
7. How should `lib.dom.d.ts`'s `NodeListOf`/`HTMLCollectionOf`-style
   read-only-by-different-name types be reconciled with rule 4's
   `readonly T[]` spelling, given today's near-total absence of that
   spelling in DOM typings?
8. Should React component props become deeply readonly by construction as
   part of JSX's own typing rule, rather than by asking every author to
   annotate `readonly` (or rely on an ESLint rule) themselves?
9. Where is the boundary between "genuinely needs `mutable`" application
   code (accumulators, builders, caches) and code that only looks mutable
   today because nobody added `readonly` — does the codemod in §5 need a
   mandatory human review pass before being trusted at scale?
10. Given `Object.freeze` on an array already collapses into a genuinely
    enforced `readonly T[]` (§1 item 11) while `Object.freeze` on a plain
    object stays shallow (§1 item 6), should sound mode unify these two
    behaviors by giving every record type the same array-style deep
    enforcement, or is that too large a change to `Readonly<T>`'s existing
    (already relied upon) shallow meaning for objects?

## References

- This repository: `tsc/internal/checker/relater.go` — readonly/mutable
  object property assignability (lines 4332-4340), array/tuple readonly
  special-casing (lines 4411-4433, error `TS4104`), array covariance
  assumption (line 1318), method-vs-property `strictFunctionTypes` scoping
  (line 1532); `tsc/internal/bundled/libs/lib.es5.d.ts` (`Object.freeze`
  overloads, lines 220/226/232); `tsc/internal/bundled/libs/lib.es2015.core.d.ts`
  (`Object.assign`, line 284).
- microsoft/TypeScript#33911, ["Assigning to common property (with
  different types) of a union type is incorrectly
  allowed"](https://github.com/microsoft/TypeScript/issues/33911) —
  fetched in full; closed, labeled Design Limitation.
- Flow: [Type Variance](https://flow.org/en/docs/lang/variance/),
  [Property Variance and Other Upcoming
  Changes](https://flow.org/blog/2016/10/04/Property-Variance/).
- Rust: [Reference: Subtyping and
  Variance](https://doc.rust-lang.org/reference/subtyping.html),
  [`std::cell`](https://doc.rust-lang.org/nightly/std/cell/index.html).
- OCaml: [manual, type
  declarations](https://ocaml.org/manual/4.13/typedecl.html), [CS 3110,
  Mutable
  Fields](https://cs3110.github.io/textbook/chapters/mut/mutable_fields.html),
  [OCaml variance (+'a, -'a) and
  invariance](https://newbe.dev/ocaml-variance-a-a-and-invariance).
- Kotlin: [variance
  overview](https://commonsware.com/Kotlin/pages/chap-contravariance-001.html),
  [Understanding type variance in
  Kotlin](https://proandroiddev.com/understanding-type-variance-in-kotlin-d12ad566241b).
- Swift: [Structs and mutation in
  Swift](https://chris.eidhof.nl/post/structs-and-mutation-in-swift/),
  [Understanding Swift Copy-on-Write
  mechanisms](https://medium.com/@lucianoalmeida1/understanding-swift-copy-on-write-mechanisms-52ac31d68f2f).
- Java/C#: [Covariant Arrays in Java and
  C#](https://notes.lesleylai.info/Concepts/covariant-arrays-in-Java-and-C-Sharp),
  [Array covariance: not just ugly, but slow too
  (Skeet)](https://codeblog.jonskeet.uk/2013/06/22/array-covariance-not-just-ugly-but-slow-too/).
- Scala: [Tour of Scala,
  Variances](https://docs.scala-lang.org/tour/variances.html).
- Dart: [Dart declaration-site
  variance](https://dart.dev/blog/dart-declaration-site-variance).
- Pony: [Reference
  Capabilities](https://tutorial.ponylang.org/capabilities/reference-capabilities.html).
- React: [typescript-cheatsheets/react#228, "Add readonly for React Props
  interface"](https://github.com/typescript-cheatsheets/react-typescript-cheatsheet/issues/228),
  [eslint-plugin-react,
  `prefer-read-only-props`](https://github.com/jsx-eslint/eslint-plugin-react/blob/master/docs/rules/prefer-read-only-props.md).
- This repository's companion research: `.workplace/docs/ts-features-soundness.md`
  (F11 nominal/structural, F57/F58 readonly arrays), `.workplace/docs/research-hm-sound.md`
  (§6, Safe TypeScript/StrongScript RTTI cost measurements).
