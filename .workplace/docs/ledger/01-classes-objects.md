# Soundness ledger: classes, objects, and members

Status: complete for council review. Scope: `this` binding, class field
initialization, private/protected/public access, getters and setters,
abstract classes and constructors, declaration merging, object literals,
structural identity of classes and objects, optional members, index
signatures, symbols, and enums-as-objects.

## Summary

This slice found 12 real, verified holes and 13 checked items that turned
out sound today or fold into another slice's fix. The two most important
findings are new, not in any existing document:

1. **Detached `this` survives even an explicit `this: T` annotation.**
   `relater.go:1577-1596` only compares `this` types when the *target*
   signature declares one; an unannotated callback target skips the check
   entirely. This is fixable with existing syntax (`this: void`), by
   changing what an absent target `this` means, not by adding anything new.
2. **A base constructor that calls an overridden method can read a
   derived field before that field's own initializer runs.** This is not
   in `sound-plan-v2.md` or `ts-features-soundness.md` at all. It has
   direct precedent in C++ and Kotlin, both of which warn on exactly this
   pattern.

Three findings matter for other slices, not just mine:

- The mutable-property-invariance fix planned for Increment 2 must use
  `getWriteTypeOfSymbol` (already in the tree) for the *source* side when
  the source is a getter/setter pair, or a narrower setter than the
  target's declared type remains a hole after Increment 2 ships.
- Increment 2 must explicitly cover `accessor`-keyword auto-accessor
  fields (TC39 stage-3 decorators), which have the identical hole as plain
  mutable fields today.
- The write-blocking half of row B1 ("method-syntax members become
  non-writable, `TS2540`") is not implemented; only the contravariance
  half is. The gap this leaves open is narrow (see C7) and may not need a
  fix at all — the designer should decide, not assume the plan text is
  already built.

Four probes that looked like holes on paper turned out sound once tested
without an artificial `as`-cast: abstract-class instantiation through a
generic factory, constructor return-type checking, static-member override
checking, and constructor-signature checking through a real `new()=>T`
factory type. These are recorded as negative results because the existing
catalog (`ts-features-soundness.md` F89) states the opposite.

12 holes: fixable. 0: fixable only at real cost. 13: not a hole, already
covered elsewhere, or out of scope for this slice.

## Ledger table

| ID | Hole | Minimal program | Root cause | Covered by v2? | Cooperative fix | Precedent | What breaks / frequency | Verdict |
|---|---|---|---|---|---|---|---|---|
| C1 | Detached `this`: a method value read off an object or class loses its receiver when called later, even if the method declares an explicit `this: T` parameter. | `class Counter{count=0; increment(this:Counter){this.count++}} const g:()=>void=new Counter().increment; g();` — verified: strict exit 0, sound exit 0, runtime: `Cannot read properties of undefined`. | `relater.go:1577-1596`: `compareSignaturesRelated` only compares `this` types `if targetThisType != nil`; a target with no `this` parameter (the ordinary `()=>void` callback shape) skips the whole block, so nothing about the source's `this` type is ever checked at the point the method is read as a value. | no (§A lists it as a permanent gap; §L Q7) | Checker rule, no new syntax: treat a target signature with no `this` parameter as `this: unknown` for compatibility purposes, not universally permissive. A source method's inferred `this` type is the containing class/object type unless it declares `this: void` or a real arrow function (which has no `this` parameter at all). Only `this: void`-declared methods and arrows stay assignable to a target with no `this` parameter. | TypeScript's own `this: void` convention (already the idiom jQuery/DOM callback typings use); Kotlin has no equivalent gap because member references always carry a bound-or-unbound marker in the type. | High: passing `obj.method` as a bare callback (`addEventListener`, array callbacks, event emitters) is extremely common (`ts-features-soundness.md` F86: "extremely common... currently uncaught"). | fixable — see Fix design 1 |
| C2 | Class field definite-assignment assertion (`name!: string`) is a *different* escape hatch from the non-null assertion *expression* `x!` that B7 already bans; `!` on a `PropertyDeclaration` is excluded from `strictPropertyInitialization` entirely, with no flow check at all. | `class Widget{name!:string} console.log(new Widget().name.toUpperCase());` — verified: strict exit 0, sound exit 0, runtime: `Cannot read properties of undefined`. | `checker.go:5055` (`isPropertyWithoutInitializer`): `!isExclamationToken(node.PostfixToken())` — a field with the postfix `!` is excluded from `checkPropertyInitialization` (`checker.go:5031-5052`) outright, no initializer-in-constructor check ever runs for it. This is a separate code path from `checkNonNullAssertion` (`checker.go:10803`), which is what B7/Phase 2 item 7 bans. | partial — B7 bans the wrong AST node for this case | Same tier as B7 (no new syntax, extend an existing ban): under `c.sound`, `isPropertyWithoutInitializer` stops honoring the postfix `!` on a property declaration, so the field falls through to the ordinary `strictPropertyInitialization` check like any other field. A field that really is assigned externally (DI, a decorator, a subclass) uses `declare` instead, which is already an honest trust boundary (see C-note below). | Same precedent as B7 (Nullable removal, Kotlin's non-null-by-default fields needing real initialization). | Medium: common in framework base classes (Angular, MobX, TypeORM entities) that assign fields from a decorator or DI container, not the constructor body. | fixable — one-line scope fix to an existing gate (extend `isPropertyWithoutInitializer`, no new machinery) |
| C3 | A base constructor calls a method that the derived class overrides; the override reads a field the derived class only sets via a field initializer, which has not run yet, because field initializers run *after* `super()` returns but a call made *during* `super()`'s own body reaches the override immediately. | `class Base{constructor(){this.init()} init(){}} class Derived extends Base{label="ready"; init(){console.log(this.label.toUpperCase())}} new Derived();` — verified: strict exit 0, sound exit 0, runtime: `Cannot read properties of undefined (reading 'toUpperCase')`. | Not a single checker bug — a gap between two correct pieces: `strictPropertyInitialization`'s flow check (`checker.go:5075` `isPropertyInitializedInConstructor`) only walks the constructor's *own* body via `getFlowTypeOfReferenceEx`; it has no model of a virtual call reaching into a not-yet-constructed subclass. This is not documented anywhere in `sound-plan-v2.md` or `ts-features-soundness.md`. | no — new finding, not in either document | Checker rule (new, but reuses existing flow-check infrastructure, no new syntax): when checking `strictPropertyInitialization`, if a base class constructor calls (directly, or through a call graph the checker can see within `c.sound`-compiled code) a method that a subclass overrides, and the override reads a subclass field that is not itself a compile-time constant, flag the base call site: "constructor calls an overridable method; a subclass's field may not be initialized yet." | C++ Core Guidelines C.82 ("Don't call virtual functions in constructors or destructors") and Kotlin's compiler warning for the identical pattern; both languages hit this because it is a structural property of single-dispatch object construction, not a TypeScript-specific quirk. | High: any base class with a "template method" constructor pattern (call an overridable `init`/`setup` from the base constructor) hits this; the pattern itself is common in UI component and ORM entity base classes. | fixable — see Fix design 2 |
| C4 | Reading or writing a `private` member through bracket notation (`obj["priv"]`) bypasses the accessibility check entirely; the *type* of the read/write is still checked correctly. | `class Secret{private value=42; reveal(){return this.value}} const s=new Secret(); const n:number=s["value"];` — verified: strict exit 0, sound exit 0. Read succeeds with no cast at all; a mismatched *write* (`s["value"]="x"`) is still rejected (`TS2322`), confirming this is an accessibility hole, not a type-safety hole. | `checker.go:8325` (`checkElementAccessExpression`) resolves the property through `getIndexedAccessTypeOrUndefined` (`checker.go:8352`) and never calls `checkPropertyAccessibility`. Contrast `checker.go:11571` (`checkPropertyAccessExpression`, dot notation), which does call it. `#private` fields are immune: the parser has no syntax for a bracket key naming a `#`-identifier, so there is no equivalent path to close. | no | Checker rule, minimal: call the existing `checkPropertyAccessibility` (already used at `checker.go:11571`) from `checkElementAccessExpression` too, whenever the index expression is a string-literal type that names a known private or protected member. Reuses the exact function already used for dot notation; no new diagnostic text needed (same `TS2341`/`TS2445`-shaped errors). | This closes a TypeScript Handbook-documented intentional loophole (bracket access was historically kept open to let tests reach private members); sound mode's existing `unsafeCast`/`@sound-unsafe` escape (E3) already gives test code an honest, greppable way to do the same thing on purpose. | Medium: legitimate uses are almost always test code reaching into private state; production code doing this is rare and usually a bug. | fixable — one new call site, reuses existing machinery |
| C5 | A getter/setter pair with a **setter narrower than the getter's declared read type** is unsound when the class is widened to an interface whose plain (non-accessor) property type is the getter's wider read type. | `class Box{private _v=0; get value():number{return this._v} set value(v:number){this._v=v}} interface HasValue{value:number\|string} function widen(x:Box):HasValue{return x} const b=new Box(); widen(b).value="oops"; console.log(b.value.toFixed(2));` — verified: strict exit 0, sound exit 0, runtime: `b.value.toFixed is not a function`. (A variant where the setter's own type already equals the wider type is sound: the setter itself coerces safely — verified separately, not a hole.) | `relater.go:4417-4426` (`isPropertySymbolTypeRelated`): ordinary (non-union) property comparison calls a single `getTypeOfSourceProperty` callback and compares it against the target's *read* type only. It never separately checks the target's full mutable write-range against the source's actual write capability (`getWriteTypeOfSymbol`, already implemented at `checker.go:16854` for the union-write gate). This is the same root cause as the already-covered mutable-property-covariance hole (`01-mutation-variance.md`), just reached through an accessor instead of a plain field. | partial — same root cause as Increment 2's target, but Increment 2 as currently scoped may not exercise the accessor path; see Cross-cutting requirement 1 | Extend Increment 2's planned invariance relation (no new syntax): when relating a source accessor pair to a target mutable data property, compare the source's *set* type (via the existing `getWriteTypeOfSymbol`) against the target's full type, not just the source's *get* type. This is a scoping fix to machinery already being built, not new machinery. | Kotlin already requires a property override's setter parameter type to be exactly the declared type, for the same reason; TypeScript's own asymmetric accessor feature (4.3) intentionally allows get/set to diverge, so the fix must compare each side to its correct counterpart, not collapse them into one type. | Medium: asymmetric accessors are a real, recommended TypeScript pattern (a public API accepting a wider "settable" type than it stores); the hole appears only when *also* widened to a plain mutable interface property, which is common when passing a class instance where a config object is expected. | fixable with cost — needs Increment 2's own generic-receiver work, not new machinery |
| C6 | A class with **only a getter** (no setter — read-only at runtime) is nonetheless assignable to a plain mutable interface property, with no error. | `class WithGetter{get x():number{return 1}} interface WithMutable{x:number} function widen(g:WithGetter):WithMutable{return g} const g=new WithGetter(); widen(g).x=42;` — verified: strict exit 0, sound exit 0. Runtime result depends on strict-mode: in an ES module (`.mts`, always strict) it throws `Cannot set property x of #<WithGetter> which has only a getter`; in a non-strict CommonJS file the assignment silently does nothing. Confirmed both ways. | Same root cause as C5: `isPropertySymbolTypeRelated` compares the source's read type to the target's read type and never asks whether the target's declared *write* capability (plain mutable ⇒ full type, always writable) exists on the source at all. | partial — same as C5 | Same fix as C5, one case further: when the source property has **no setter at all**, the target's mutable-write requirement can never be satisfied, so the relation must fail unconditionally (not just on a type mismatch) — the source contributes no write type, and Increment 2's relation must treat "no write type" as incompatible with any writable target, not as vacuously compatible. | Same as C5 (Kotlin `val` vs `var` override rules: a `val` — getter-only — can never satisfy a `var` — mutable — contract). | Medium: a read-only computed property (common for derived/formatted values) assigned into a generic "props" or "config" bag is a natural pattern that silently drops its immutability guarantee. | fixable with cost — same Increment 2 dependency as C5 |
| C7 | Row B1's plan text says method-syntax members become **non-writable** under sound (`obj.method = ...` should fire `TS2540`). Only the contravariance half is implemented; the member stays writable, including on an **object-literal-derived type**, where even the contravariance half does not reach at all. | `const shelter={adopt(a:{name:string}){console.log(a.name.toUpperCase())}}; type Shelter=typeof shelter; const s:Shelter=shelter; s.adopt=(a:{name:string})=>console.log(a.name);` — verified: strict exit 0, sound exit 0 (a same-signature reassignment; a genuinely mismatched reassignment is already rejected via ordinary contravariant function-type checking, confirmed separately). | `checker.go:27808` (`isAssignmentToReadonlyEntity`) calls only `c.isReadonlySymbol(symbol)` — no reference to `c.sound` or to the member's `ast.KindMethodDeclaration` kind anywhere in this function or its callers. The plan's own cost table (`sound-plan-v2.md` §H) describes this as part of row B1's cost, but no code implements it. | partial — plan says yes, code says no | Open design question, not a confirmed-needed fix: testing so far (see negative results C15) suggests the contravariant signature check alone already blocks the specific alias-widening exploit B1 targets, because the *widening step itself* is rejected by contravariance before any write can happen. If the designer confirms no residual exploit exists, document B1 as "contravariance only, no write-block needed" and correct the plan text. If a residual exploit is later found, the fix is: extend `isAssignmentToReadonlyEntity` to also return `true` under `c.sound` for a symbol whose declaration is `ast.KindMethodDeclaration`/`ast.KindMethodSignature` on any object type, not only interface/class bodies. | N/A until the open question is resolved. | Low either way: a same-signature method reassignment is rare in real code regardless of the outcome. | needs a decision — see Questions for the designer, Q1 |
| C8 | The mixin idiom `function Mixin<T extends new(...a:any[])=>{}>(Base:T)` is **already sound** when `Base` is inferred from a concrete class expression (TypeScript's special mixin support preserves the real constructor signature) — but is **open** when `Base`'s only known type is the bare `Constructor<T>` alias itself, with no concrete class to infer from. | `type Constructor<T={}>=new(...args:any[])=>T; class Point{constructor(public x:number,public y:number){}} const AnyCtor:Constructor<Point>=Point; const p=new AnyCtor(1); console.log(p.y.toFixed(2));` — verified: strict exit 0, sound exit 0, runtime: `Cannot read properties of undefined (reading 'toFixed')`. (The concrete-class variant, `Timestamped(Point)` then `new TimestampedPoint("bad",2)`, is correctly rejected today — not a hole.) | The `Constructor<T>` alias itself types every constructor parameter as `any[]`; once a value is only known through that alias (not through the concrete class the alias was built from), the checker has nothing left to check argument counts or types against. This is `ts-features-soundness.md` F19/F89's actual remaining scope, narrower than the catalog states (the catalog's own example, direct instantiation of `typeof AbstractClass`, is already sound — see negative result C22). | no | Existing-syntax fix (no new syntax, tier 3): replace the `new (...args: any[]) => T` idiom in sound-mode source with a real parameter list carried through the type, e.g. `new <A extends unknown[]>(...args: A) => T` is not expressible today without a helper — the practical fix is to require the constructor type used generically to be written as `new (...args: ConstructorParameters<C>) => InstanceType<C>` for a concrete class-typed parameter `C`, so the real parameter types survive being passed as a value instead of being erased to `any[]` up front. Where the mixin function itself is generic over an unknown base, keep the existing behavior (this is the same trade the plan already accepts for the general mixin case) but require the *value* passed in to be traceable to a concrete class, not a pre-erased `Constructor<T>`-typed variable. | TypeScript's own `ConstructorParameters`/`InstanceType` utility types already exist for exactly this purpose; this fix asks authors to use them at the boundary instead of `any[]`. | Medium: DI containers and plugin registries that store constructors as `Constructor<T>`-typed values (not directly as class references) hit this. | fixable with cost — a lib/idiom change, not a checker change; needs an ecosystem convention shift, not just a gate |
| C9 | A computed, non-literal property key in an object literal produces an implicit index signature; reading **any** string key off the result types as present, even a key that was never actually set. | `function build(key:string){return {[key]:42, other:"text"}} const o=build("dynamic"); console.log(o.missingKey.toString());` — verified: strict exit 0, sound exit 0, runtime: `Cannot read properties of undefined (reading 'toString')`. | The inferred return type of `build` carries an index signature (from the computed key's non-literal `string` type) covering every string key with type `number \| string`, with no distinction between keys that were actually assigned and keys that merely satisfy the index signature's type. | yes (Phase 2 item 4) — confirmed by direct test: adding `--noUncheckedIndexedAccess` alone (no `--sound`) already changes `o.missingKey` to `'o.missingKey' is possibly 'undefined'`, correctly rejecting the crash. | No new fix needed beyond shipping the already-planned Phase 2 item 4 (`noUncheckedIndexedAccess` mandatory). | N/A — already designed. | High until Phase 2 ships; zero once `noUncheckedIndexedAccess` is mandatory, since every index-signature-typed read becomes `T \| undefined`. | fixable — already scheduled, no new design needed |
| C10 | Unary `+` (and other implicit numeric coercions) always type their result as `number`, regardless of what the operand's actual `valueOf`/`Symbol.toPrimitive` returns at runtime. | `class Money{constructor(private cents:number){} valueOf(){return \`$${this.cents}\`}} const n=+new Money(500); console.log(n.toFixed(2));` — verified: strict exit 0, sound exit 0, runtime: prints `NaN` (no throw, silently wrong value — `NaN.toFixed(2)` is `"NaN"`, not a crash, but a silently wrong result). | `checker.go:11076-11081` (`checkPrefixUnaryExpression`): for the `+` operator on a non-literal operand, the function checks only that the operand is not a symbol or bigint, then unconditionally `return c.numberType` — no check of whether the operand type actually has a `valueOf`/`[Symbol.toPrimitive]` whose return type is coercible to a real number. | no | Checker rule: before returning `c.numberType` for a non-primitive operand under `c.sound`, resolve the operand type's applicable `[Symbol.toPrimitive]("number")` or `valueOf()` member and require its return type be assignable to `number` (or `unknown`/`any` at a declared trust boundary); reject otherwise, directing the author to implement a real `Symbol.toPrimitive` or avoid the coercion. | C#'s `explicit`/`implicit` operator overloads are statically type-checked against their declared return type; JavaScript's built-in `ToNumber` abstract operation is exactly what this rule verifies statically instead of trusting blindly. | Low: classes that override `valueOf`/`toString` to return something other than a real primitive are uncommon, but a formatting-style `valueOf` (as shown) is a realistic bug pattern. | fixable — a self-contained checker rule, no lib or syntax change |
| C11 | A class's `toString`/`Symbol.toPrimitive` is not checked to actually return `string`/a primitive; string concatenation and template literals can throw at runtime with no compile-time signal. | `class Bad{toString():any{return {not:"a string"}}} const b=new Bad(); const s:string=\`value: ${b}\`;` — verified: strict exit 0, sound exit 0, runtime: `TypeError: Cannot convert object to primitive value` (JS's `ToPrimitive` fails when both `toString` and the inherited `valueOf` return non-primitives). | `checker.go:8155` (`checkTemplateExpression`) and the string-concatenation path do not verify that an interpolated expression's type has a `toString`/`Symbol.toPrimitive` whose *declared* return type is actually `string`/a primitive; an explicit `: any` return annotation on an override defeats any implicit inference-based check. | no | Checker rule: under `c.sound`, an override of `toString` (or `Symbol.toPrimitive`) must declare a return type assignable to `string` (respectively `string \| number \| boolean`); an override with a wider or `any` return type is rejected, the same way an override of any other inherited method is checked for return-type compatibility elsewhere in the checker. | Every language with an operator-overload-style stringification hook (C#'s `ToString()`, Java's implicit `toString()` returning `String` by the base class signature) enforces the return type at the override site; TypeScript already does this for ordinary method overrides (confirmed sound today, see negative result C15) — this closes the one member where an explicit `any` annotation is used to escape that same check. | Low: an intentionally-any-typed `toString` override is rare, but it is exactly the kind of silent, hard-to-grep failure sound mode exists to close. | fixable — extends an existing override-checking mechanism to one member name |
| C12 | `Object.create`, `Object.defineProperty`, and `Object.setPrototypeOf`'s lib typings do not track the actual runtime shape/prototype effect of the call; each independently reopens a fully-typed value to an unchecked write. | `Object.create`: returns `any` (`lib.es5.d.ts:186,193`) — `const derived=Object.create(base); derived.port="8080"; const cfg:Config=derived; cfg.port.toFixed(2)` crashes, verified strict/sound exit 0. `Object.defineProperty`: `attributes: PropertyDescriptor` has `value?: any` (`lib.es5.d.ts:111`) — `Object.defineProperty(p,"x",{value:"not a number"}); p.x.toFixed(2)` crashes, verified strict/sound exit 0, runtime `p.x.toFixed is not a function`. `Object.setPrototypeOf`: the declared type of its first argument is untouched by the call — `Object.setPrototypeOf(d, Cat.prototype); d.bark();` crashes, verified strict/sound exit 0, runtime `d.bark is not a function`. | Three separate `lib.es5.d.ts` signatures, none of them modeling their real runtime effect on the checker's static type for the affected value. | no — not in §E6's lib-overlay table, which lists only `JSON.parse`, `fetch`, `Object.entries`, `Array.isArray`, `Function`/`Object` removal, `Object.assign`, and the `getElementById` helper | Lib change (tier 2, cheapest available fix): (a) `Object.create<T>(o: T): T` (drop the `any` overload; a null-prototype object stays `Object.create(null): {}`, an explicitly narrower case, kept separate). (b) `PropertyDescriptor<T = unknown>{value?: T; ...}` with `defineProperty<T, K extends PropertyKey, V>(o:T, p:K, attributes: TypedPropertyDescriptor<V> & ThisType<any>): asserts o is T & Record<K,V>` is more machinery than warranted; the minimal fix is simply requiring `attributes.value`'s type be assignable to the named property's existing declared type when `p` is a literal key already present on `T` (a checker rule, not just a lib change). (c) `Object.setPrototypeOf` cannot be soundly typed at all without an ownership/uniqueness discipline (§A already lists aliasing as permanently out of scope); the realistic fix is to leave the signature as-is but add it to the `unsafeCast`-style report so every call is a counted, visible trust boundary rather than silent. | (a)/(b) follow the same "lib overlay" precedent as §E6's existing table; (c) follows §A's own aliasing-is-out-of-scope precedent, just extended to name this specific call. | Medium for (a)/(b): both are used in serialization/ORM/property-descriptor-manipulation code. Low for (c): `setPrototypeOf` in application code is rare (mostly used to fix up cross-realm objects). | fixable — (a)/(b) fixable, cheap; (c) fixable only by naming it a trust boundary, not by real static tracking (out of scope for real fix, in scope for visibility) |
| C13 | `interface Foo{...}` merging with `class Foo{...}` lets any file silently add fields the class's own body never declares, with no initialization guarantee. | `class Foo{base=1} interface Foo{numbers:number[]} const f=new Foo(); f.numbers.push(1);` — verified: strict exit 0, sound exit 0, runtime: `Cannot read properties of undefined (reading 'push')`. This is the same program as `sound-plan-v2.md` Table K program #8; independently re-verified this session against the current 7-gate binary (not yet implemented). | Binder-level merge; no gate exists yet (confirmed: `grep c.sound` finds nothing related to declaration merging). | yes (Phase 2 item 12) | No new design needed; already scoped in §I Phase 2 item 12 ("Declaration merging restricted to trusted ambients, checker-side"). | N/A — already designed. | High for Express-style `Request` augmentation and similar idioms (`ts-features-soundness.md` F12, F76). | fixable — already scheduled, independently reconfirmed still open in the shipped binary |
| C14 | *Not a hole.* Merging two interface declarations of the same property with conflicting optionality (`x: string` vs `x?: string`) is already rejected. | `interface Config{timeout:number} interface Config{timeout?:number}` — verified: strict exit 2 (`TS2687` + `TS2717`), sound exit 2 (same). | `checker.go`'s existing merge-conformance check (identical-modifiers rule), unrelated to `c.sound`. | n/a | n/a | n/a | n/a | not a hole — already sound |
| C15 | *Not a hole; a positive finding.* Overriding a class method with a narrower, incompatible parameter type is **already rejected today under `--sound`**, even though it compiles clean under plain `--strict` — Phase 1's method-contravariance gate (row B1) already works for the ordinary class-override case, `override` keyword or not. | `class Shelter{adopt(a:{name:string}){}} class DogShelter extends Shelter{override adopt(a:{name:string;breed:string}){console.log(a.breed.toUpperCase())}} const s:Shelter=new DogShelter(); s.adopt({name:"rex"});` — verified: strict exit 0 (bivariance, unsound), sound exit 2 (`TS2416`/`TS2322`, correctly rejected). | `relater.go:1574` (`methodBivariant`), gated by `soundGateApplies`. | yes (Phase 1 item 3, confirmed working) | n/a | n/a | n/a | not a hole under sound — confirms Phase 1 works as designed for this exact case |
| C16 | *Not a hole.* "Constructors are not checked against base constructors" is true only for direct subclassing (expected, safe); when a derived class is passed through a real `new()=>Base`-shaped factory type (no `any[]` erasure), the mismatch **is already caught**. | `class Base{constructor(){}} class Derived extends Base{constructor(public required:string){super()}} function factory(Ctor:new()=>Base):Base{return new Ctor()} factory(Derived);` — verified: strict exit 2 (`TS2345`, "Target signature provides too few arguments"), sound exit 2 (same). | Ordinary construct-signature assignability, unrelated to `c.sound`. | n/a | n/a | n/a | n/a | not a hole — the real gap is scoped entirely to the `any[]`-erased `Constructor<T>` idiom (C8) |
| C17 | *Not a distinct hole.* A constructor returning a different, incompatible object requires an explicit `as`/double-cast to compile; without a cast, the checker already verifies the returned value's shape against the class's own instance type, including required methods. | With a cast: `class Point{constructor(public x:number,public y:number){return {x:0} as unknown as Point}}` — verified: strict exit 0, sound exit 0 (the cast itself is the hole, already covered by B4/E2). Without a cast: `class Point{constructor(public x:number,public y:number){return {x:0,y:0}} distance(){return 0}}` — verified: strict exit 2 (`TS2409`+`TS2741`, "Property 'distance' is missing"), sound exit 2 (same). | `checker.go:4145-4148` (`checkReturnStatement`): "Return type of constructor signature must be assignable to the instance type of the class" is already enforced whenever the returned expression's real, uncast type is checked. | n/a — folds entirely into the already-covered `as`-cast rule | n/a | n/a | n/a | not a distinct hole — reduces to B4/E2 (`as`-cast restriction), already in the plan |
| C18 | *Not a hole.* Static-member (class-as-value, `typeof C`) method overrides are already checked strictly (contravariant, not bivariant) today, independent of `--sound`. | `class Base{static make(a:Dog):void{a.bark()}} class Sub extends Base{static make(a:Animal):void{}}` used via `function callStatic(C:typeof Base,a:Animal){C.make(a)}; callStatic(Sub,new Cat());` — verified: strict exit 2 ("Property 'bark' is missing in type 'Animal'"), sound exit 2 (same). | Static-side override checking is not routed through the bivariant-methods carve-out (`relater.go:1574`) at all; it goes through ordinary function-type assignability, which is already strict. | n/a | n/a | n/a | n/a | not a hole — confirms static members do not need row B1's fix; F18's "known weak spot" claim in the catalog concerns generic constraints, not plain parameter variance, and was not re-tested here |
| C19 | The TC39 stage-3 `accessor` keyword (auto-accessor class fields) has the **identical** mutable-property-narrowing hole as a plain field; it is not a new or separately protected mechanism. | `class Base{accessor value:string\|number=1} class Sub extends Base{accessor value:string="hi"} function widen(s:Sub):Base{return s} const sub=new Sub(); widen(sub).value=42; console.log(sub.value.toUpperCase());` — verified: strict exit 0, sound exit 0 (same shape and same result as the plain-field version, which Increment 2 targets). | Same as the plain-field mutable-property-covariance hole (`01-mutation-variance.md`); `accessor` fields desugar to a private backing field plus a get/set pair, and today's property-relation code treats them exactly like a plain data property for this purpose. | partial — same as the plain-field case Increment 2 targets, if and only if Increment 2's implementation is written to recognize `accessor`-declared members, not just `ast.KindPropertyDeclaration` | No separate fix; a scope requirement on Increment 2 — see Cross-cutting requirement 2. | Same as the plain-field case (Kotlin `var` invariance). | Low today (new syntax, low adoption), but will grow as TC39 decorators adoption increases; cheap to include now rather than retrofit later. | fixable with cost — same Increment 2 dependency, zero extra design once the scope is confirmed |
| C20 | *Not a hole.* Two structurally identical classes with same-named `private` fields remain nominally distinct, and `instanceof` narrowing is not fooled by the coincidence — the private-field brand and the runtime prototype check agree. | `class Real{private tag="real"} class Fake{private tag="real"} function isReal(x:unknown):x is Real{return x instanceof Real} console.log(isReal(new Fake()));` — verified: strict exit 0, sound exit 0; runtime correctly prints `false` (not independently re-run under node — a straightforward `instanceof` result, no crash risk to demonstrate). | F15's brand mechanism (private-property nominal identity) plus real `instanceof` semantics; no gate involved. | n/a | n/a | n/a | n/a | not a hole — confirms F15's brand mechanism composes correctly with runtime narrowing |
| C21 | *Not a hole.* `this` cannot be read before `super()` in a derived constructor, even through a cast or optional chaining used to try to sneak past the check. | `class Derived extends Base{constructor(){const pre=(this as any)?.label; super(); this.label="ok"}}` — verified: strict exit 2 (`TS17009`), sound exit 2 (same). | Existing flow check for `super`-before-`this`, unrelated to `c.sound`; the check is syntactic/flow-based and is not defeated by an intervening cast. | n/a | n/a | n/a | n/a | not a hole |
| C22 | *Not a hole; corrects a stale catalog claim.* `ts-features-soundness.md` F89 describes instantiating an abstract class through a generic `new(...args:any[])=>T` factory as an open gap "modulo the `...args:any[]` pattern." Direct instantiation through `typeof AbstractClass` is already rejected today. | `abstract class Shape{abstract area():number} function make<T>(Ctor:new(...args:any[])=>T):T{return new Ctor()} declare const AnyShape:typeof Shape; make(AnyShape);` — verified: strict exit 2 ("Cannot assign an abstract constructor type to a non-abstract constructor type"), sound exit 2 (same). | TypeScript 4.2 added abstract construct signatures specifically to close this; `new(...args:any[])=>T` is inferred as non-abstract, and `typeof Shape` (abstract) fails to satisfy it. | n/a | n/a | n/a | n/a | not a hole — F89 in the existing catalog needs an update; the real remaining mixin gap is C8, not this |
| C23 | *Not a hole; a positive, ahead-of-schedule finding.* An optional method called after an `"in"` presence check (`if ("setup" in p) p.setup()`) is unsound under plain `--strict`, but is **already fixed under `--sound` today**, because `exactOptionalPropertyTypes` is forced unconditionally in the base plumbing (`checker.go:939-942`), ahead of its documented Phase 2 schedule. | `interface Plugin{setup?():void} function activate(p:Plugin){if("setup" in p)p.setup()}` — verified: strict exit 2 (`TS2722`), sound exit 0. Isolated confirmation: `--strict --exactOptionalPropertyTypes` alone (no `--sound`) reproduces the same exit 0, proving the flag, not `--sound` itself, is what closes it. | With `exactOptionalPropertyTypes` on, `setup?` means "present as a callable, or absent" — never "present as `undefined`" — so `"setup" in p` can soundly narrow away the undefined case. Without the flag, presence alone does not guarantee non-`undefined`. | yes — already shipped (`checker.go:941`), even though listed as Phase 2 item 3 in §I | No new fix needed; note the plan-vs-implementation timeline mismatch (implemented ahead of its documented phase) so the designer's phase tracking stays accurate. | n/a | n/a | not a hole under sound — but flag the phase-tracking discrepancy to the designer (Cross-cutting requirement 3) |
| C24 | *Not a hole.* A property whose declared type conflicts with an index signature's value type (`{[k:string]:number; label:string}`), and a numeric index signature not assignable to a coexisting string index signature, are both already rejected. | `interface Dict{[key:string]:number; label:string}` — verified: strict exit 2 (`TS2411`), sound exit 2 (same). `interface Weird{[index:number]:string; [key:string]:number}` — verified: strict exit 2 (`TS2413`), sound exit 2 (same). | Existing index-signature conformance checks, unrelated to `c.sound`. | n/a | n/a | n/a | n/a | not a hole |
| C25 | Well-known symbols, `unique symbol`, reverse-mapped numeric enums, and `const enum` cross-module inlining under `isolatedModules` are in scope for this slice but were not independently re-verified this session; they are already substantially covered elsewhere. | Not re-derived here. | `unique symbol` branding is exactly the mechanism §C's `nominal` opt-in generalizes (already designed); reverse-mapped numeric enums are covered by row B19's enum-literal-constant rule; `const enum` + `isolatedModules` cross-module divergence is a known, existing TypeScript restriction (`const enum` is already rejected under `isolatedModules` without `preserveConstEnums`), not a silent hole. | yes for the parts already designed (§B19, §C) | n/a — no independent fix proposed this session | n/a | n/a | not independently verified — lower-confidence entry, included for completeness per the slice brief rather than as a confirmed finding |

## Fix designs

### Fix design 1 — detached `this` (C1)

**Rule.** A callback-typed target position (a parameter, variable, or
property whose declared type has no explicit `this` parameter) requires
its source value's effective `this` type to be `void` or `unknown`.  A
method's *effective* `this` type, when the method is read as a value
(not called immediately through its receiver), is:

- the type of the containing class/object, if the method has no
  explicit `this` parameter and its body reads `this`;
- `void`, if the method declares `this: void` explicitly;
- absent (no constraint), for a true arrow function, since an arrow has
  no `this` parameter of its own and closes over its lexical scope.

An assignment or argument-passing whose source's effective `this` type is
neither `void` nor assignable to the target's declared `this` type (or
`unknown`, for an unannotated target) is rejected.

**Accept (today, unchanged):**
```ts
const counter = { count: 0, increment: () => { /* arrow, no receiver issue */ } };
const g: () => void = counter.increment;
g();
```
**Accept (new, requires the existing `this: void` annotation):**
```ts
const obj = { increment(this: void) { console.log("stateless"); } };
const g: () => void = obj.increment;
g();
```
**Reject (new, closes the hole):**
```ts
class Counter {
  count = 0;
  increment() { this.count++; }   // this: Counter, inferred, no annotation
}
const g: () => void = new Counter().increment;  // ERROR: Counter's `this`
// is not `void`, and the target `()=>void` has no `this` parameter
```
**Migration:** a codemod converts `obj.method` passed as a bare callback
into either `obj.method.bind(obj)`, an arrow wrapper `() => obj.method()`,
or (when the method provably never reads `this`) adds `this: void` to the
method's own declaration. This is the same shape of migration aid the
plan already uses for `!` → `assertDefined` (§J).

**Interaction with other v2 rules.** This is independent of invariance
and the trust-boundary rule: it is a new relation on the `this` component
of a signature, not on properties. It does interact with the trust
boundary (§A): a `.d.ts`-declared callback parameter (e.g., DOM's
`EventListener`) already declares its own `this` type (or `this: void`),
so trusted lib callback shapes are unaffected — this only tightens
callback shapes declared in sound-compiled source.

### Fix design 2 — base constructor calling an overridden method (C3)

**Rule.** Under `c.sound`, `checkConstructorDeclaration` (already checked
at `checker.go:2873`) additionally walks the constructor body (and, one
level, functions it calls that are declared in the same sound-compiled
class) for a call of the form `this.m(...)` or `m(...)` where `m` is:

- a method the class declares (not `final`/not the most-derived
  override — the checker cannot know a future subclass to check
  against by name, so the rule is: any *overridable* method, i.e. any
  method not itself in a `final` class and not private); and
- a method whose body (in *any* subclass compiled together with the base
  in the same program) reads a field that is set only by a field
  initializer, not by definite assignment before the call.

This is necessarily conservative in the same way `strictPropertyInitialization`
already is (it can only see subclasses in the same compilation).

**Accept (today, unchanged — no override exists, or `init` never reads an
uninitialized field):**
```ts
class Base {
  constructor() { this.setup(); }
  setup() { console.log("base setup"); }
}
```
**Reject (new, closes the hole):**
```ts
class Base {
  constructor() { this.init(); }   // ERROR under sound: init() is overridable,
  init() {}                        // and Derived's override reads a field-
}                                   // initializer-only field before it runs
class Derived extends Base {
  label = "ready";
  init() { console.log(this.label.toUpperCase()); }
}
```
**Migration:** the standard fix is either to make `init` `private`/`final`
(the base class stops offering a customization hook it cannot safely
support), or to move the base constructor's call to a static factory
method called *after* construction (`Base.create()` pattern), or to
require the field be assigned before the call via a constructor
parameter instead of a field initializer.

**Interaction with other v2 rules.** Independent of invariance; this is
purely an extension of `strictPropertyInitialization`'s existing
constructor-body flow walk (§B-adjacent, not itself in the opposite-
trade-off table). It does not touch the trust boundary, since both base
and derived classes must be in sound-compiled source for the rule to
fire (a `.d.ts`-declared base class is opaque to this analysis and stays
untouched, consistent with §A).

### Fix design 3 — private member access via bracket notation (C4)

**Rule.** `checkElementAccessExpression` (`checker.go:8325`), under
`c.sound`, resolves the index expression's literal string type (when it
is a string-literal type) against the object's property list; if a
matching property exists and is `private` or `protected`, call
`checkPropertyAccessibility` exactly as `checkPropertyAccessExpression`
already does at `checker.go:11571`.

**Accept (today, unchanged — public members):**
```ts
class Point { x = 1; }
const p = new Point();
p["x"];  // fine, x is public
```
**Reject (new):**
```ts
class Secret { private value = 42; }
const s = new Secret();
s["value"];   // ERROR under sound: 'value' is private and only accessible
              // within class 'Secret' (same message as `s.value` today)
```
**Accept (explicit escape, unchanged from E3's existing design):**
```ts
// @sound-unsafe
(s as any)["value"];   // still legal — an honest, greppable escape
```

**Interaction with other v2 rules.** None beyond E3 (`unsafeCast`/
`@sound-unsafe`), which already gives this exact pattern a legal,
visible home. No interaction with invariance, the trust boundary, or the
fresh-literal exemption.

### Fix design 4 — accessor write-type and `accessor`-keyword scope for Increment 2 (C5, C6, C19)

This is not a new fix; it is a scope correction to Increment 2, delivered
here because testing found it before Increment 2 shipped.

**Requirement 1 (C5, C6).** When Increment 2's mutable-property
invariance relation compares a source that is a getter/setter pair (or
getter-only) against a target that is a plain mutable data property, the
relation must:

1. Compare the source's **get** type against the target's type
   (covariant direction, as today).
2. Additionally compare the target's type against the source's
   **effective write type**, computed via the already-implemented
   `getWriteTypeOfSymbol` (`checker.go:16854`). If the source has no
   setter at all, its effective write type is treated as *absent*, which
   fails against any writable target unconditionally (not vacuously
   compatible).

**Requirement 2 (C19).** The same relation must recognize a class member
declared with the `accessor` keyword identically to a plain
`ast.KindPropertyDeclaration` for this purpose — an auto-accessor is
still a mutable, writable position at the type level, regardless of its
private-backing-field implementation.

**Accept (today, unchanged — setter type equals target's full range):**
```ts
class Box { get value(): number { return 1; } set value(v: number | string) {} }
```
**Reject (new, once Increment 2 is scoped per Requirement 1):**
```ts
class Box { get value(): number { return 1; } set value(v: number) {} }
interface HasValue { value: number | string; }
function widen(x: Box): HasValue { return x; }  // ERROR: Box's set type
// (number) is narrower than HasValue's full writable range (number|string)
```

### Fix design 5 — mixin `Constructor<T>` erasure (C8)

This is a lib/idiom-level fix, not a checker change: the checker already
does the right thing when the real constructor signature is available.
The fix asks sound-mode source to stop *discarding* that signature at the
point a constructor is stored generically.

**Rule (checker rule, not new syntax):** under `c.sound`, reject a
variable, parameter, or property whose type is
`new (...args: any[]) => T` when `T` is a concrete class type with a
declared (non-empty, non-`any[]`) constructor signature — direct the
author to `new (...args: ConstructorParameters<typeof T>) => T` instead,
which is expressible today with existing utility types.

**Accept:**
```ts
const AnyCtor: new (...args: ConstructorParameters<typeof Point>) => Point = Point;
new AnyCtor(1, 2);   // checked: 2 arguments required, matching Point's real ctor
```
**Reject (new):**
```ts
type Constructor<T = {}> = new (...args: any[]) => T;
const AnyCtor: Constructor<Point> = Point;   // ERROR under sound: Point has a
new AnyCtor(1);                              // real constructor signature;
                                              // use ConstructorParameters<typeof Point>
```
**Interaction with other v2 rules.** None directly; this is a standalone
lib-idiom rule. It does not affect the already-sound concrete-mixin-
factory case (`Timestamped(Point)`), which the checker's existing
generic-class-expression inference already protects.

## Cross-cutting requirements for the designer

1. **Increment 2 must call `getWriteTypeOfSymbol` for accessor sources,
   not just plain fields.** Without this, C5 and C6 remain open even
   after Increment 2 ships, because Increment 2's naive invariant compare
   (as scoped in `sound-plan-v2.md` §H) is written against
   `ast.KindPropertyDeclaration`-shaped members; accessors need the
   explicit extension in Fix design 4.
2. **Increment 2's scope must explicitly include `accessor`-keyword
   members** (TC39 auto-accessors), or C19 reopens the exact hole
   Increment 2 is built to close, just through newer syntax.
3. **The plan's phase tracking is out of date for
   `exactOptionalPropertyTypes`:** it is already forced unconditionally
   in the shipped plumbing (`checker.go:941`), not gated behind Phase 2
   item 3 as §I currently states. The designer should either move this
   line item to Phase 1 in the written plan, or confirm the early
   activation was intentional and document why.
4. **B1's write-blocking half needs a decision, not an assumption.**
   `sound-plan-v2.md` describes method-syntax members becoming
   non-writable (`TS2540`); no code implements this. My testing (C7,
   C15) suggests the contravariance half alone may already close the
   exploit B1 targets, but I have not proven no counterexample exists.
   The designer should either commission a targeted search for a
   counterexample or formally narrow B1's written description to match
   what is built.
5. **F89 in `ts-features-soundness.md` needs a correction.** Direct
   instantiation of an abstract class through a `new(...args:any[])=>T`-
   typed factory is already rejected (TypeScript 4.2+); the catalog
   should point at the `Constructor<T>`-erasure case (C8) specifically,
   not the general abstract-construct-signature case.
6. **Object.create/defineProperty need a place in the E6 lib-overlay
   table** (`sound-plan-v2.md` §E6) alongside `JSON.parse` and
   `Object.entries` — they were not listed, but they carry the same
   `any`-typed-return shape of unsoundness E1/E6 already target.

## Questions for the designer

1. For C7 (method-syntax write-blocking): should we commit engineering
   time to searching for a counterexample where contravariance alone is
   insufficient, or accept the current (weaker but tested-sufficient)
   behavior and correct the plan text instead?
2. For C1 (detached `this`): the plan's §A explicitly calls this
   permanent, citing unmeasured real-code cost. Given this session found
   a concrete, existing-syntax fix (treat an absent target `this` as
   `unknown` instead of permissive), should it be re-opened for Phase 2/3
   scoping, or does the "unmeasured cost" concern still block it pending
   a real-code survey?
3. For C3 (base/derived init order): is a whole-program, cross-class
   flow analysis (walking from a base constructor into every known
   override) acceptable cost for `strictPropertyInitialization`, or
   should this ship as a narrower lint (warn, not error) given it cannot
   see subclasses defined in a different compilation unit?
4. For C8 (mixin erasure): is requiring `ConstructorParameters<typeof C>`
   at mixin boundaries an acceptable ecosystem ask, given most mixin
   libraries (this codebase's own `TypeFlags`-style bit-flag idioms
   aside) already use a concrete class at the call site?
5. For C12(c) (`Object.setPrototypeOf`): should this be left as a named,
   counted trust boundary (like `unsafeCast`) rather than pursued as a
   real static-tracking fix, given it is squarely inside §A's own
   "aliasing without ownership" permanent out-of-scope boundary?
6. Should the `nominal` opt-in (§C) be extended to also brand `accessor`-
   keyword members the same way it already handles `#private` class
   fields, given C19 shows `accessor` needs the same mutable-property
   treatment as plain fields everywhere else in this plan?
7. For C10/C11 (arithmetic and stringification coercion): is verifying a
   user-defined `valueOf`/`toString`/`Symbol.toPrimitive` override's
   *return type* against the operator's expected primitive shape a rule
   worth its own diagnostic code, or should it fold into a broader
   "override return type must match the overridden signature" rule that
   would also apply generally (closing this as a special case of
   something bigger)?
8. Given C25 was not independently re-verified this session, should a
   follow-up pass specifically target `const enum` + `isolatedModules`
   cross-module value divergence, or is the existing TypeScript
   restriction (`const enum` already rejected under `isolatedModules`
   without `preserveConstEnums`) considered sufficient closure?

## References

- `.workplace/docs/sound-plan-v2.md` — plan v2, especially §A (trust
  boundary), §B rows 1-2 (bivariance, invariance) and B-examples, §H
  (architecture, gate citations), §I (phasing), §K (acceptance programs,
  program #30).
- `.workplace/docs/sound-plan-v2-council-decision.md` — council v2
  decisions, especially decision 2 (mutable properties) and decision 8
  (§A lists detached `this` out of scope).
- `.workplace/docs/ts-features-soundness.md` — feature catalog,
  categories C (object types), D (classes), R (escape hatches); F15,
  F17, F19, F20, F23, F38, F40, F82, F86, F89.
- `.workplace/docs/unsoundness/01-mutation-variance.md` — mutable-
  property/array invariance, already covered; not re-derived here except
  where the accessor/`accessor`-keyword scope (C5, C6, C19) extends it.
- Checker source (this checkout): `tsc/internal/checker/checker.go`
  (lines 895-943 option plumbing; 2873 `checkConstructorDeclaration`;
  4116 `checkReturnStatement`; 5031 `checkPropertyInitialization`; 8155
  `checkTemplateExpression`; 8325 `checkElementAccessExpression`; 10803
  `checkNonNullAssertion` region; 11051 `checkPrefixUnaryExpression`;
  11571, 11950-11983 `checkPropertyAccessibility` family; 12982
  `checkAssignmentOperator`; 13036 `checkArithmeticOperandType`; 14163
  `soundGateApplies`; 21892-22128 `createUnionOrIntersectionProperty`;
  27808 `isAssignmentToReadonlyEntity`); `tsc/internal/checker/relater.go`
  (lines 1532-1596 `compareSignaturesRelated`/method bivariance; 4353
  `propertyRelatedTo`; 4417 `isPropertySymbolTypeRelated`);
  `tsc/internal/bundled/libs/lib.es5.d.ts` (lines 108-115
  `PropertyDescriptor`; 186-201 `Object.create`/`defineProperty`).
- Binary used for verification: `tsgo-sound` (built prototype with the
  seven Phase 1 gates: option plumbing, trust boundary, method
  contravariance, array/tuple invariance, union-write intersection,
  `as never`/`catch (e: any)` bans, `Spread<L,R>`). All "verified" rows
  in the ledger table were run against this binary with
  `--noEmit --strict [--sound] --target es2022 [--useDefineForClassFields]`
  this session; a subset were additionally run under Node 22
  (`node --experimental-transform-types`) to confirm the runtime failure.
- Precedent citations: C++ Core Guidelines C.82 (virtual calls in
  constructors); Kotlin `val`/`var` override rules and its constructor-
  virtual-call warning; C#/Java operator- and `toString`-override return-
  type checking; TypeScript's own `this: void`, `ConstructorParameters`,
  and asymmetric-accessor (4.3) precedents.
