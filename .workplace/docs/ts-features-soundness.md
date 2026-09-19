# TypeScript Features and Soundness

This document is a catalog of TypeScript type-system features. For each
feature, it states whether TypeScript checks it soundly today, how it fits a
new stricter mode ("sound mode"), and the cost to the ecosystem.

**Sound mode** is stricter than `strict`. It uses Hindley-Milner (HM) style
inference. Interfaces, object types, classes, and enums are **nominal**, not
structural. Two record types with the same fields are still different types,
unless one is declared to extend or convert to the other.

## Method

- Handbook pages and release notes at typescriptlang.org, up to TypeScript
  7.0 (July 2026, the Go-native "Corsa" port) and 6.0 (March 2026, the last
  JavaScript-based release).
- Web search for GitHub issues tagged unsound or "Design Limitation" on
  microsoft/TypeScript. The GitHub API was blocked, so results come from web
  search and community write-ups. URLs are in the Sources section.
- Direct reads of this repo's Go checker: `tsc/internal/checker/relater.go`
  (assignability rules) and `tsc/internal/checker/checker.go`, and of
  `tsc/internal/bundled/libs/lib.es5.d.ts`. These reads confirm specific
  rules still hold in the ported Go checker. TypeScript 7.0 is a port, not a
  rewrite: Microsoft's own release notes say type-checking behavior from the
  6.x line carries over unchanged. So every soundness gap found in the Go
  code is the same gap that exists in mainline TypeScript.
- Own knowledge of the TypeScript type system.

## How to read the table

| Column | Meaning |
|---|---|
| Feature | The language or checker feature. |
| Minimal example | Short code that shows the feature. For a "no" row, this is also the failing pattern. |
| Sound today? | Does `strict` TypeScript check this feature without gaps. |
| HM+nominal fit | **keep** (fits as-is), **restrict** (keep, but only in a narrower form or narrower context), **reject** (drop the rule; sound mode needs a different rule or an explicit unsafe escape), **needs-extension** (HM unification alone cannot express it; add defined machinery). |
| Required machinery | What the type checker needs beyond plain HM unification. |
| Ecosystem impact | How much real code breaks, and what kind. |

Terms used in the "Required machinery" column:

- **Unification**: HM's core step. It solves `T1 = T2` by matching structure
  and binding type variables. No subtyping, only equality.
- **Subtyping constraints**: rules for "A can stand in for B" that are not
  plain equality, such as contravariant function parameters.
- **Row polymorphism**: a type variable that stands for "the rest of a
  record's fields." It lets a function accept "a record with at least these
  fields" without naming every other field, and lets mapped types add,
  remove, or mark fields as optional in a checked way.
- **Bidirectional checking**: checking an expression both bottom-up (infer
  its type) and top-down (check it against an expected type). This is how
  sound mode turns a structural object literal into a specific nominal type
  at the point it is built.
- **Flow typing**: narrowing a variable's type along a specific code path,
  based on a runtime check such as `typeof` or `instanceof`.
- **Trust/blame boundary**: a marked point where the checker stops
  verifying and starts trusting a claim, such as `declare`, a `.d.ts` file,
  or a cast. Sound mode's goal is to make every such point explicit and
  searchable, not silent.

Every feature has an ID (F1, F2, ...) used for cross-reference in later
sections. Rows are grouped into tables by topic; together they form one
master table of 91 features.

## 1. Master feature table

### A. Primitives and top/bottom types

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F1 | `any` | `let x: any = 1; x.foo.bar()` | No: `any` turns off checking everywhere it flows. | Reject as an ambient escape hatch. Keep only as an explicit, named `unsafe` marker at a boundary (see F75). | None; this is a removal. | High. Ordinary code, `.d.ts` files, and 169 uses in `lib.es5.d.ts` alone lean on `any`. |
| F2 | `unknown` | `function f(x: unknown){ if (typeof x === "string") x.length }` | Yes, once narrowed. | Keep as the safe top type. | Flow typing, union types. | Low. |
| F3 | `never` | `function fail(): never { throw new Error() }` | Yes. | Keep as the bottom type. | None extra. | Low. |
| F4 | `void` | `let cb: () => void = () => 42` | Yes (no crash), but it hides a return-value mismatch. See F41. | Keep as its own unit type for the return position. | A covariant rule just for function return position. | Medium. Many callback APIs rely on this. |
| F5 | `null` / `undefined`, `strictNullChecks` | `function f(x: string \| null){ return x.length }` errors under strict; without strict it throws at runtime. | Yes under strict; no without it. | Keep, and make it mandatory (no off switch). | Union types, flow narrowing. | Medium. Old code assumes implicit null. |
| F6 | Literal types (`"GET"`, `1`, `true`) | `let m: "GET" \| "POST" = "GET"` | Yes. | Keep. | Subtyping/widening rules on top of unification. | Low. |

### B. Optionality

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F7 | Optional properties `{a?: T}` | `interface P{a?:string} const p:P={}; p.a.length` errors under strict. | Yes under strict. | Keep. Model "optional" as field presence, not an ambient union with `undefined` (see F84). | Row polymorphism with a presence/absence distinction. | Medium. |
| F8 | Optional and default parameters | `function f(a?: string){ return a.length }` errors under strict. | Yes under strict. | Keep. | Same as F7. | Low. |

### C. Object types, interfaces, aliases

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F9 | Object literal types | `const p: {x:number} = {x:1,y:2}` | Partly. See F10 for the gap. | Restrict: an object literal is checked against its expected type and becomes that nominal type at the point it is built. | Bidirectional checking. | High. This is the central change; most object-literal code is affected. |
| F10 | Excess property checks | `const p:{x:number}={x:1,y:2}` errors; `const o={x:1,y:2}; const p:{x:number}=o` does not. | No: the check is bypassed through a variable, so extra fields silently pass through. | Needs-extension: make the literal-to-nominal step (F9) the only path in, so there is no bypass. | Bidirectional checking, nominal identity. | High. |
| F11 | Interfaces, structural interface assignability | `interface A{x:number} interface B{x:number} let a:A={x:1}; let b:B=a` compiles today. | Yes (matches untyped JS), but this is exactly what sound mode removes. | Reject cross-assignability by shape alone. `A` and `B` become distinct types even with identical fields. | Nominal identity checked at unification. | High. Code that passes shape-compatible objects between unrelated interfaces needs an explicit conversion. |
| F12 | Declaration merging (interfaces) | `interface W{foo:number} interface W{bar:string}` merges into one type. | Yes, and consistent for open interfaces, but it clashes with a closed nominal record. | Restrict to trusted ambient/`.d.ts` declarations only. | None extra; a restriction on where merging is legal. | Medium. Some libraries expect consumers to merge (Express `Request`). |
| F13 | Type aliases | `type Point = {x:number,y:number}` | Yes; aliases are structural like interfaces today. | Keep as a naming device. A `type` alias for an object shape becomes its own nominal record, exactly like `interface`. | Same nominal identity mechanism as F11. | Medium. Code that treats `type` and `interface` as freely interchangeable needs adjustment. |

### D. Classes

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F14 | Fields | `class C { x: number = 0 }` | Yes. | Keep. Classes are already nominal (see F24). | Nominal record with mutable fields. | Low. |
| F15 | Private fields, `private` vs `#private` | `class C{ #x=1; } class D{ #x=1 }` — `C` and `D` are not assignable even though they look identical. | Yes. `#private` is TypeScript's one real nominal feature already. | Keep, and generalize its brand mechanism to every record (F11, F24). | A brand/identity tag in the type. | Low; already used this way. |
| F16 | Protected members | Cross-hierarchy access rules for `protected`. | Yes. | Keep. | Nominal class hierarchy (already required for classes). | Low. |
| F17 | Abstract classes, members, abstract constructors | `abstract class A{ abstract f():void } new A()` errors. | Yes for direct `new`; a wrong runtime `new` can still slip through a generic `new()=>T` position. See F89. | Keep. Model `abstract` as a type with no constructor signature at all. | Nominal type with an absent constructor capability. | Low. |
| F18 | Static members | `class C{ static x=1 }`, static-side inheritance. | Mostly yes; static-side generic constraints are a known weak spot. | Keep. Treat the static side (the class value) as its own nominal record, separate from the instance type. | Two-level nominal typing (class-as-value vs instance). | Low. |
| F19 | `implements`, mixins | `class C implements Comparable<C>{}`; `function Mix<T extends new(...a:any[])=>{}>(Base:T){ return class extends Base{} }` | `implements` is sound. Mixin factories rely on `...args:any[]` and structural base typing, so they are a structural escape hatch. | `implements`: keep (checked once, nominal conformance). Mixins: restrict, require a real checked parameter list instead of `any[]`. | Generic-over-class patterns with a real signature. | High for mixin-heavy UI component libraries. |
| F20 | `this` types | `class C{ clone():this{ return new (this.constructor as any)() } }` | Mostly, but the common clone idiom needs an unsound `as any` cast. | Keep polymorphic `this`. Needs-extension for a sound "constructor of `this`" without a cast. | F-bounded polymorphism over `this`. | Medium. |
| F21 | Constructor overloads | `class C{ constructor(a:number); constructor(a:string); constructor(a:number\|string){} }` | Yes, each call site matches one signature. | Needs-extension: plain unification has no overloading. Model as an ordered intersection of signatures. | Intersection-of-signatures dispatch. | Medium. Common in DOM- and Node-style APIs. |
| F22 | Parameter properties | `class C{ constructor(public x:number){} }` | Yes, pure sugar. | Keep, as sugar over F14. | None extra. | Low. |
| F23 | Definite assignment `!` on class fields, `strictPropertyInitialization` | `class C{ x!:number; setup(){this.x=1} } new C().x.toFixed(2)` throws if `setup` is never called. | No: `!` is a manual, unchecked promise. | Reject the bare assertion. Require a constructor-checked field, or an explicit optional field. | Flow typing across the constructor body. | Medium. Common in framework classes that assign fields outside the constructor. |

### E. Structural vs. nominal, the core change

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F24 | Structural assignability of object/interface types (duck typing) | See F11. | Yes, by design. This is what sound mode replaces. | Reject as the default relation. Keep only inside an explicit, opt-in structural escape hatch. | Nominal identity comparison, plus an opt-in structural relation for boundaries. | High. This is the central, all-encompassing change. |
| F25 | Classes as today's one nominal exception | See F15, F16. | Yes. | Keep, and extend the same idea to interfaces, object types, and enums, so the whole language is uniformly nominal. | Same brand mechanism as F15, applied language-wide. | Not applicable; this is the direction sound mode already takes. |

### F. Type-level operators

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F26 | Index signatures | `interface Dict{[k:string]:number} const d:Dict={a:1}; d.b` types as `number`, is `undefined` at runtime. | No, unless `noUncheckedIndexedAccess` is on. | Keep only with unchecked access mandatory (`T \| undefined` on every read). A nominal record's fields are closed; open index signatures shrink to an explicit map-like type. | A record-field read (closed, exact) kept separate from a map/index read (open, must be `T \| undefined`). | High. 18 index signatures in `lib.es5.d.ts` alone; dictionaries are common. |
| F27 | `keyof` | `type K = keyof {a:number,b:string}` is `"a"\|"b"` | Yes for closed records. | Keep for closed records. Restrict for types with an index signature (`keyof` there is `string\|number`, honest but easy to misuse). | Field-set introspection (row polymorphism). | Medium. |
| F28 | Indexed access `T[K]` | `type V = {a:number}["a"]` is `number` | Yes. | Keep. | Same field-set introspection as F27. | Medium. |
| F29 | Mapped types, `+/-readonly`, `+/-?` | `type Partial<T> = {[K in keyof T]?: T[K]}` | Yes. | Keep. Model as a row-polymorphic transform that produces a new nominal type, not a type silently compatible with its input. | Row polymorphism. | High. `Partial`/`Required`/`Readonly` and most utility types are mapped types; almost all app code uses at least one. |
| F30 | Conditional types, `infer`, distributive conditionals | `type El<T> = T extends (infer U)[] ? U : never` | Mostly yes, but `any` short-circuits a conditional type into an unresolved union instead of an error: `type R<T> = T extends string?1:2; type X=R<any>` is `1\|2`. | Needs-extension: add controlled type-level pattern matching. Treat `any` reaching a conditional as an error, not a silent double-branch result. | Type-level pattern matching beyond unification. | High. Most modern utility-type libraries depend on conditional types. |
| F31 | Template literal types | `type Greeting = \`hello ${string}\`` | Yes for the check itself; easy to falsely claim a shape once a wide runtime string is cast into it. | Keep as a structural refinement of the primitive `string` type. Strings stay structural; nominality is for records and enums, not string shapes. | String-literal pattern types on top of unification. | Medium. Routing and CSS-in-JS libraries use these. |

### G. Generics

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F32 | Generic constraints `T extends X` | `function f<T extends {id:number}>(x:T){return x.id}` | Yes. | Keep. A constraint becomes "T must be, or extend, this nominal record." | Bounded/qualified unification (dictionary-passing, like type classes). | Low. |
| F33 | Generic defaults `<T = Foo>` | `interface Box<T = unknown>{}` | Yes, pure convenience. | Keep. | None extra. | Low. |
| F34 | Inference from arguments (contextual typing) | `function f<T>(x:T):T{return x} const y=f(3)` infers `T=number` | Mostly, but multi-argument inference can pick the wrong candidate and fail far from the call site. | Keep. This is HM's core strength (let-polymorphism), and should become simpler than TS's current best-common-type heuristic. | Unification-based inference — this is the "HM" half of the design. | Low; arguably improves on today. |
| F35 | Variance annotations `in`/`out`; generic-function assignability, including higher-rank-ish callback parameters | `interface Box<out T>{ get():T }`; a parameter typed `(cb:(x:Dog)=>void)=>void` must not accept a reversed, wider callback carelessly. | `in`/`out` annotations are checked and sound. Complex generic interfaces without an annotation sometimes fall back to an unsound bivariant comparison. | Keep declared variance, and make it mandatory: every type parameter of a nominal record declares `in`, `out`, or invariant. Remove the silent bivariant fallback. | Subtyping constraints with explicit variance. | Medium. Container libraries need annotated variance; most app code is unaffected. |

### H. Function types

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F36 | Overloads (free functions) | `function f(a:number):number; function f(a:string):string; function f(a:any):any{return a}` | Yes for the implementation check, but a generic caller can select the wrong branch. | Needs-extension: model as an ordered, finite intersection of signatures, tried in order. Not native to unification. | Intersection-of-signatures dispatch. | High. `lib.dom.d.ts` and `lib.es5.d.ts` are built on overloads; `reduce`/`reduceRight` alone carry over 20 overloads each in `lib.es5.d.ts`. |
| F37 | Optional and rest parameters | `function f(a:number,b?:string,...c:number[]){}` | Yes. | Keep. Model with the same variadic/row machinery as tuples (F56). | Variadic-aware unification. | Low. |
| F38 | Bivariant method-parameter checking | `class DogShelter implements Shelter<Dog>{ adopt(a:Dog){a.bark()} } const s:Shelter<Animal>=new DogShelter(); s.adopt(new Cat())` type-checks, throws at runtime (full example in §2.1). Confirmed in this repo: `tsc/internal/checker/relater.go:1532` excludes method declarations and constructors from strict variance, even under `strictFunctionTypes`. | No, by design, for methods. Function-typed *properties* are contravariant under `strictFunctionTypes`; `method(){}` syntax is always bivariant. | Reject. Method parameters become strictly contravariant, like ordinary functions. There is no HM-sound bivariant relation. | Subtyping constraints, contravariant in parameter position, no bivariant special case. | High. `Array<T>`, event-handler interfaces, and most class hierarchies rely on today's bivariance. The community has an open request for an opt-in `strictMethodType` (microsoft/TypeScript#57783) precisely because turning this on breaks so much code. |
| F39 | `strictFunctionTypes` for standalone function-typed values | `let f:(a:Animal)=>void=(a:Dog)=>{a.bark()}; f(new Cat())` errors under the flag. | Yes, when the flag is on. | Keep, and make it the only behavior, not a flag. | Same as F38. | Low; already sound and widely enabled. |
| F40 | `this` parameter in function types | `function f(this:HTMLElement,e:Event){ this.blur() }` | Yes when called through a correctly-typed receiver; unsound if detached and called through `.call`/`.apply` with an unrelated receiver. | Keep, as an explicit extra parameter checked like any other contravariant position. | Same as F38. | Low outside DOM-style code. |
| F41 | `void` return compatibility; arity subtyping | `xs.forEach(n=>{return n*2})` compiles though the callback promises `void`; `const g:(a:number,b:number)=>void=(a:number)=>{}` compiles with fewer parameters. | Yes (nothing crashes), but it is a deliberate hole: a return value that matters can be silently ignored, and a needed argument can go unfilled. | Keep both as explicit, documented, safe permissiveness. Neither can cause a crash by itself. | None extra. | High if tightened. Callback-passing code (`forEach`-style idioms, event handlers with unused parameters) relies on both rules. |

### I. Unions, intersections, narrowing

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F42 | Union types | `let x: string \| number = 1` | Yes. | Keep, as a sum type over unification (standard in ML-family extensions of HM). A union's members are nominal records, so a union no longer leaks shared fields across members structurally. | Sum types over unification. | Low. |
| F43 | Intersection types | `type AB = {a:1} & {b:2}` | Yes, though conflicting primitives collapse to `never` in a way beginners find surprising. | Restrict: intersecting two nominal records has no runtime meaning (no single object "is both"). Keep intersection for combining a record with capability/marker types; reject arbitrary record & record. | A defined rule for what may be intersected under nominal identity. | Medium. Mixin- and utility-type-heavy code intersects object types freely today. |
| F44 | Discriminated unions | `type Shape = {kind:"circle",r:number} \| {kind:"square",s:number}`, exhaustive `switch`. | Yes, one of TypeScript's best-behaved features. | Keep as the primary sum-type idiom. A close match for an ML-style variant. | Flow typing keyed on a literal discriminant field. | Low; likely improves. |
| F45 | Narrowing by `typeof` | `if (typeof x==="string") x.toUpperCase()` | Yes. | Keep. | Flow typing. | Low. |
| F46 | Narrowing by `instanceof` | `if (x instanceof Dog) x.bark()` | Yes for real classes. | Keep as the primary discriminator for nominal class hierarchies. | Flow typing plus nominal tags. | Low. |
| F47 | Narrowing by `in` | `if ("bark" in x) x.bark()` | Yes for closed records; on a structural union it can give a false-positive basis, since unrelated shapes can share a field name. | Restrict: prefer discriminant-field narrowing (F44) or `instanceof`. `in`-based narrowing across nominal types needs a defined per-record field-presence rule. | Row polymorphism for field presence. | Medium. |
| F48 | Equality and truthiness narrowing | `if (x==="a"){}`; `if (x){ x.toUpperCase() }` | Yes. | Keep. | Flow typing. | Low. |
| F49 | User-defined type guards (`x is T`), assertion functions (`asserts x is T`) | `function isDog(a:Animal):a is Dog{return true}` type-checks and lies; the body is never checked against the claim (full example in §2.2). | No: the annotation is trusted, unchecked. | Needs-extension: verify the guard body where possible (it reduces to `instanceof`/a discriminant check), or mark it as an explicit trust boundary. | Flow typing plus a trust/blame boundary marker. | Medium. Validation libraries and hand-written guards rely on this. |
| F50 | `satisfies` | `const config = {mode:"dark"} satisfies Config` | Yes; one of the cleanest recent additions (TypeScript 4.9). | Keep. It is exactly the bidirectional check-then-keep-the-narrower-type operation that F9 needs for every object literal. | Bidirectional checking. | Low; a template for how sound mode should treat every literal by default. |

### J. Enums

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F51 | Numeric enums | `enum E{A,B} const e:E=5` compiles (full example in §2.3). | No: any `number` is assignable to a numeric enum type. | Keep enums as closed nominal sum types. Remove the number-assignability hole. | Nominal sum type with a fixed, closed member set. | Medium. |
| F52 | String enums | `enum Color{Red="RED"} const c:Color="RED"` errors; string enums are already closed. | Yes. | Keep as-is; already the nominal behavior sound mode wants. | None extra. | Low. |
| F53 | Const enums | `const enum E{A,B}` inlines values, no runtime object; can silently break across a separately compiled module. | Mostly, but the cross-module break is a known sharp edge, often hit by surprise. | Restrict or reject. The cross-file trust assumption fights modular, nominal checking. | None; this is a removal. | Medium. Some performance-sensitive code uses `const enum` for its zero runtime cost. |
| F54 | Enum declaration merging | `enum E{A} namespace E{ export const B=2 }` | Yes narrowly, but it is another open/patchable-type pattern, like F12. | Restrict to trusted ambient declarations, same as F12. | None extra. | Low. |
| F55 | Enum member as a type | `enum E{A,B} type OnlyA = E.A` | Yes. | Keep, as a natural singleton-nominal-type view, consistent with literal types (F6). | None extra. | Low. |

### K. Tuples and arrays

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F56 | Tuples: optional, rest, variadic, labeled elements | `type Pair=[name:string,age?:number]`; `type Concat<A extends unknown[],B extends unknown[]> = [...A,...B]` | Yes. | Keep, as a fixed-length product type. Variadic tuples need a small, well-defined extension. | Variadic generics over tuple types. | Low. |
| F57 | Readonly tuples and arrays | `const t:readonly [number,number]=[1,2]; t[0]=9` errors at compile time. | Yes for the direct-write check. The real leak is aliasing (F58). | Keep `readonly` as a checked capability, not a cosmetic modifier. | Mutability tracking in the type. | Low. |
| F58 | Array covariant mutability | `function fill(a:(string\|number)[]){a[0]=1} const dogs:string[]=["a"]; fill(dogs); dogs[0].toUpperCase()` type-checks, throws (full example in §2.4). Confirmed in this repo: `tsc/internal/checker/relater.go:1318`, "Arrays and tuples are known to be covariant." | No: `T[]` is covariant though arrays are mutable. | Reject plain covariant mutable arrays. Either make mutable arrays invariant, or require `readonly T[]` at any covariant use site. | Subtyping with a mutability-aware variance rule: mutable is invariant, readonly is covariant. | High. Passing an array into a "wider" element-type parameter is extremely common. |
| F59 | Array/index bounds | `const a:number[]=[1,2,3]; const n:number=a[10]; n.toFixed(2)` types as `number`, is `undefined`, throws. | No, unless `noUncheckedIndexedAccess` is on. | Keep only with unchecked access mandatory; the array form of F26. | Same as F26. | High if made mandatory. Nearly all indexing code assumes an in-bounds read today. |

### L. Assertions and const

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F60 | `readonly` property modifier | `interface P{readonly x:number}` | Yes for the direct-write check; bypassable via a cast or `Object.assign`. | Keep, tied to the same capability tracking as F57. | Mutability tracking. | Low. |
| F61 | `as const` | `const p={x:1} as const` | Yes for the type; the runtime object is still mutable unless also frozen. | Keep, as the standard way to opt a literal into its narrowest, readonly, nominal form. | Literal-type widening control. | Low. |
| F62 | Type assertions `as T`, `<T>x` | `const x=(window as any).missingGlobal as string; x.length` (full example in §2.5). | No: `as` between unrelated types, via `any`, bypasses all checking. | Keep only a narrowing assertion between types already in a subtype relation. Require an explicit, visible `unsafeCast` for the unrelated-type case. | A trust/blame boundary marker distinct from ordinary narrowing. | High. `as` is used constantly, including as a workaround for gaps sound mode may otherwise remove. |
| F63 | Non-null assertion `!` | `function f(x?:string){ return x!.length }` throws if `x` is `undefined` (full example in §2.6). | No: an unchecked promise, like F23. | Reject the bare assertion. Require a narrowing check, or an explicit, visible unwrap call. | None extra, or an explicit unwrap function. | High. Very common, especially with DOM APIs. |

### M. `typeof`, symbols

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F64 | `typeof` type queries | `const cfg={a:1}; type Cfg=typeof cfg` | Yes. | Keep, a natural way to name the nominal type sound mode assigns a literal. | None extra. | Low. |
| F65 | `unique symbol` | `declare const brand: unique symbol; interface Meters{ [brand]:void; value:number }` | Yes; a manual branding pattern used today precisely because plain object types are structural. | Keep, though it becomes redundant for branding once every record is nominal by default (F11, F24). It stays useful for real runtime symbol identity. | None extra. | Low; simplifies some existing branded-type libraries. |
| F66 | Symbols and well-known symbols | `class Range{ [Symbol.iterator](){...} }` | Yes. | Keep, model well-known symbols as ordinary nominal-record methods with a special name. | None extra. | Low. |

### N. Iteration and async

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F67 | Iterators, generators | `function* gen(): Generator<number>{ yield 1 }` | Yes, absent an explicit `any` cast in the body. | Keep, model `Generator<Y,R,N>` as an ordinary nominal generic record. | None extra beyond generics. | Low. |
| F68 | `async`/`await` | `async function f(): Promise<number>{ return 1 }` | Yes, absent `any`. | Keep. | None extra. | Low. |
| F69 | `Promise<T>` and chaining | `Promise.resolve(1).then(x=>x.toFixed(2))` | Yes; `Promise.all`/`race` over heterogeneous tuples is the one fiddly spot, needing many overloads. | Keep as an ordinary nominal generic record. Give `Promise.all` the same variadic-tuple machinery as F56, instead of dozens of overloads. | Variadic generics (shared with F56). | Low. |

### O. Decorators

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F70 | Legacy ("experimental") decorators | `@Component({selector:"app"}) class C{}` (full example in §2.7). | No: a decorator is checked only at its own signature. What it does to the decorated class is invisible to the checker, so the declared and runtime shapes can diverge. | Needs-extension: treat a decorator as an explicit, checked type-level function from an input record type to an output record type. | Type-level functions over nominal records, checked, not opaque. | High for decorator-heavy frameworks (Angular-style DI, some ORMs). |
| F71 | Stage-3 (standard) decorators | `class C{ @logged accessor x=1 }` | Better than F70: input/output shapes are checked against the standard context types. A decorator can still return a loosely typed replacement member. | Keep as the basis, tightened so a decorator's declared output is exactly checked against the member it replaces. | Same as F70, narrower. | Medium, improving as the ecosystem adopts it (TypeScript 5.9 stabilized decorator metadata). |

### P. JSX

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F72 | JSX: intrinsic elements, component prop typing | `<div onClick={1} />` should error; component props inferred from `Props`. | Mostly yes for typed components; untyped/`any`-typed custom elements and open host-element index signatures are a wide-open escape hatch. | Restrict: treat each component's props as a nominal record, built bidirectionally from the JSX attribute literal (F9). Require a closed prop record for every custom element. | Bidirectional checking plus F9 and F26. | High. React and JSX-based UI code pass large structurally typed prop objects everywhere; a commonly hit sound-mode boundary. |

### Q. Modules and ambient declarations

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F73 | Namespaces (`namespace`, legacy `module`) | `namespace Utils{ export function f(){} }` | Yes. | Keep as a purely organizational feature; it does not affect structural vs. nominal directly. | None extra. | Low, mostly legacy code. |
| F74 | `declare`, ambient declarations | `declare function legacyGlobal(x:number):string` | No, by construction: a trust assertion with zero verification. | Keep, but mark every `declare` as an explicit, visible trust boundary. | A trust/blame boundary marker. | High. This is how all of `lib.d.ts` and every `.d.ts` package is written. |
| F75 | `.d.ts` files as a trust boundary | A shipped `index.d.ts` describes JS that nobody checked it against. | No, same reason as F74. | Needs-extension: import every `.d.ts` as an explicitly unsafe module. Require an explicit nominal wrapper at the point a value crosses into sound-mode code. | An explicit unsafe-import mechanism, plus F9's wrapping, applied at the library boundary. | High. Essentially all of `@types/*`, and so most of npm. |
| F76 | Module augmentation | `declare module "express"{ interface Request{ user?:User } }` | Yes narrowly (it is F12 across module boundaries), but it means a type's field set is not really closed. | Restrict: allow augmentation only of trusted/ambient modules, never of another sound-mode module's own records. | None extra; a restriction. | High. Augmenting Express's `Request` or the global `Window` is idiomatic today. |
| F77 | Global augmentation (`declare global`) | Adding a property to `Window` or `globalThis` from application code. | Yes narrowly, same caveat as F76. | Restrict, same reasoning as F76. | None extra. | Medium. |
| F78 | `import type`; `export =` | `import type {Foo} from "./foo"`; `export = MyNamespace` | Yes; these are module-format mechanics, not type-safety mechanics. | Keep `import type` (a useful, erasure-time hint). Restrict `export =` to ambient/CommonJS-interop declarations only. | None extra. | Medium. Many older Node packages and their `.d.ts` files use `export =`. |

### R. Escape hatches, structural stdlib surface, utility types

| ID | Feature | Minimal example | Sound today? | HM+nominal fit | Required machinery | Ecosystem impact |
|---|---|---|---|---|---|---|
| F79 | `Function` and `Object` types | `function call(f:Function){f(1,2,3)}`; `let o:Object={anything:true}` | No: `Function` barely checks a call; `Object` allows almost any value and almost no field access, which pushes people toward `any` instead. | Reject both as meaningless. Require a real function type or a real nominal record everywhere. | None; a removal. | Medium. A legacy pattern, still seen in older code and some `.d.ts` files. |
| F80 | Object spread and rest | `const merged={...base,extra:1}` | Mostly, but spreading into an excess-property-checked target can bypass the check (see microsoft/TypeScript#26798, #17422). | Needs-extension: define spread as a checked, field-set-aware record operation, not an untyped merge that forgets excess-property checking. | Row polymorphism. | High. Spread-based "immutable update" is idiomatic in React/Redux-style code. |
| F81 | Destructuring with defaults | `function f({a,b=2}:{a:number,b?:number}){}` | Yes. | Keep, sugar over F7 and F56. | None extra. | Low. |
| F82 | Getters/setters with divergent types | `class C{ get x():number{return 1} set x(v:string\|number){} }` (allowed since TypeScript 4.3). | Yes for the direct check; the risk is downstream code assuming the pair is symmetric. | Keep as an explicit asymmetric pair. Do not hide the asymmetry behind one "property type." | None extra. | Low. |
| F83 | `noUncheckedIndexedAccess` | See F26, F59. Off by default today. | Only when explicitly enabled. | Keep, made mandatory, not a flag. | Same as F26. | High if made mandatory. |
| F84 | `exactOptionalPropertyTypes` | Without the flag, `interface P{a?:number} const p:P={a:undefined}` type-checks, though `a?:number` should mean "present as a number, or absent," not "present as `undefined`." | Only with the flag on. | Keep, mandatory. This is the row-polymorphism presence model from F7; sound mode must not conflate "optional" with "or explicitly `undefined`." | Row polymorphism with a true presence/absence distinction. | Medium. Some code passes explicit `undefined` for optional fields today (from spread, or a partial config) and needs adjustment. |
| F85 | Recursive types | `type Json = string\|number\|boolean\|null\|Json[]\|{[k:string]:Json}` | Yes, within a compiler-enforced recursion-depth limit. | Keep. Recursive records become recursive nominal types (standard in ML-family systems). A `Json`-like structural type stays structural, since it describes untyped data at a boundary. | Recursive nominal type definitions, plus F26 for the untyped-data case. | Low. |
| F86 | `this` in ordinary (non-arrow) callbacks | `const obj={x:1,f(){return this.x}}; const g=obj.f; g()` — detached call has `this` as `undefined` at runtime (full example in §2.8). | No, unless every method declares an explicit `this` parameter (F40) and every call site is checked against it, which is rare in practice. | Needs-extension: require an explicit `this` parameter on any non-arrow function that reads `this`. Reject passing a bare method reference as a detachable function value; only arrow or bound functions may be passed freely. | Mandatory `this`-parameter checking, no opt-out. | High. Passing `obj.method` as a bare callback (for example to `addEventListener`) is extremely common and currently uncaught. |
| F87 | `arguments`, `eval`, `with` | `function f(){ return arguments[0].toUpperCase() }`; `eval("x+1")` returns `any`; `with(obj){ x }` makes `x`'s origin unresolvable. | No: all three are checker escape hatches by nature. | Reject all three from sound-mode source. Rest parameters (F37) replace `arguments`; `eval`/`with` have no sound typing, and `with` is already forbidden in strict JavaScript. | None; a removal. | Low for `eval`/`with` (already rare). Low-medium for `arguments` (mostly replaced by rest parameters already). |
| F88 | `Object.assign`/`Object.keys`/`Object.entries` typing; `JSON.parse` returning `any`; the `catch` clause variable | `const merged=Object.assign({},a,b)` re-opens F10's gap on `merged`; `JSON.parse('{"a":1}') as Config` compiles with zero verification; `catch(e){ e.message }` errors today, because `e` is `unknown` by default since TypeScript 4.4. | `Object.keys`/`entries` are widened to `string[]` because of structural typing, not precise key literals. `JSON.parse` is unsound. `catch` is already sound. | Keep the sound `catch` behavior, mandatory. Treat `JSON.parse` as returning `unknown`, requiring an explicit checked parse step into a nominal record. `Object.keys` can become precise once records are closed (F11, F24). | F9/F75-style boundary wrapping for `JSON.parse`; nothing extra for `catch`; closed field sets for a precise `Object.keys`. | High. `JSON.parse(...) as T` is an extremely common, silent trust boundary in networked code. |
| F89 | `new`-able signatures, `InstanceType`, constructor-position utility types | `function make<T>(Ctor:new(...args:any[])=>T):T{return new Ctor()}`; `type Inst=InstanceType<typeof MyClass>` | Mostly, modulo the `...args:any[]` pattern, the same gap as F19's mixins. | Keep `new(...)=>T` and `InstanceType` as ordinary nominal-record machinery. Require a real, checked parameter list instead of `any[]`. | Same as F19. | Medium. Dependency-injection and factory-style code relies on this pattern. |
| F90 | Utility types over structural shape: `Partial`, `Required`, `Readonly`, `Pick`, `Omit`, `Record` | `type Draft=Partial<Config>`; `type Sub=Pick<Config,"a"\|"b">` | Yes; they are mapped types (F29) under the hood. | Keep, but each application produces a new nominal type, distinct from its source. A `Partial<Config>` is no longer freely interchangeable with `Config`-shaped objects. | Row polymorphism (F29), nominal identity per instantiation. | High. These utility types are used almost everywhere generic object manipulation happens. |
| F91 | Type-level function-shape utilities: `ReturnType`, `Parameters`, `InstanceType`, `Awaited` | `type R = ReturnType<typeof f>` | Yes. | Keep, ordinary type-level projections over a function/generic type; built from F30. | Same as F30. | Low. |

## 2. Runtime failure snippets

Every "Sound today? no" row above already names its failure in the Minimal
example column. This section gives full, runnable snippets for the most
important or least obvious cases, one per major mechanism. Each snippet
type-checks under `strict` and throws, or silently returns a wrong value, at
runtime.

### 2.1 Bivariant methods (F38)

```ts
class Animal {}
class Dog extends Animal { bark() { console.log("woof") } }
class Cat extends Animal {}

interface Shelter<T extends Animal> {
  adopt(a: T): void
}

class DogShelter implements Shelter<Dog> {
  adopt(a: Dog) { a.bark() }
}

const s: Shelter<Animal> = new DogShelter() // allowed: methods compare bivariantly
s.adopt(new Cat())  // type-checks; throws: Cat has no bark()
```

### 2.2 A lying type guard (F49)

```ts
function isDog(a: unknown): a is Dog {
  return true // never actually checked; a bug, not caught
}

function bark(a: unknown) {
  if (isDog(a)) a.bark() // "safely" narrowed to Dog; a can be anything
}

bark({}) // throws: a.bark is not a function
```

### 2.3 Numeric enum out of range (F51)

```ts
enum Status { Open, Closed }

function describe(s: Status): string {
  switch (s) {
    case Status.Open: return "open"
    case Status.Closed: return "closed"
  }
  return "unreachable" // TypeScript thinks this line is dead code
}

describe(99 as Status) // type-checks (any number is a Status); returns "unreachable"
```

### 2.4 Covariant mutable arrays (F58)

```ts
function fill(a: (string | number)[]) { a[0] = 1 }

const dogs: string[] = ["fido", "rex"]
fill(dogs)                  // type-checks: string[] is assignable to (string|number)[]
dogs[0].toUpperCase()       // throws: dogs[0] is now the number 1
```

### 2.5 An unrelated-type cast (F62)

```ts
const raw: unknown = 42
const name = raw as string
name.toUpperCase() // throws: 42 has no toUpperCase
```

### 2.6 Non-null assertion on a missing element (F63)

```ts
const el = document.getElementById("does-not-exist")!
el.textContent = "hi" // throws: cannot read properties of null
```

### 2.7 A decorator that changes shape invisibly (F70)

```ts
function AddsTimestamp(ctor: Function) {
  return class extends (ctor as any) {
    createdAt = Date.now()
  }
}

@AddsTimestamp
class Task {
  title: string = ""
}

const t = new Task()
console.log((t as any).createdAt.toFixed(2))
// throws at runtime if AddsTimestamp is ever removed or changed,
// because Task's declared type never mentions createdAt
```

### 2.8 A detached method losing `this` (F86)

```ts
const counter = {
  count: 0,
  increment() { this.count++ }
}

const handler = counter.increment // detached; type is just "() => void"
document.body.addEventListener("click", handler)
// at runtime, `this` is undefined (strict mode) or the wrong object;
// throws or silently updates nothing, with no compile error
```

## 3. What breaks in the ecosystem

- **`lib.es5.d.ts` / `lib.dom.d.ts`.** These files are almost entirely
  structural: 80 interfaces in `lib.es5.d.ts` alone, 18 open index
  signatures, and heavy overload use (`reduce`/`reduceRight` carry over 20
  overloads each). They use `any` 169 times, for `JSON.parse`,
  `Function.prototype.apply`/`call`, and several `Object` methods. Under
  sound mode these files cannot be checked as ordinary source; they must be
  treated as a trusted, `unsafe`-boundary `.d.ts` layer (F75), with a hand
  written nominal wrapper for anything an application actually uses soundly.
- **React / `@types/react`.** Components take a structural props object;
  JSX builds an object literal per element (F9, F72); `React.FC`,
  `useState`, and context all lean on generic inference over open shapes.
  This is the single highest-friction boundary for typical application
  code, because nearly every render call constructs a fresh, structurally
  checked object.
- **Node / `@types/node`.** Deep overload use (`fs.readFile`, `Buffer`),
  `EventEmitter`'s stringly-typed, structurally-checked event maps, and
  `any`-typed callback arguments (`(err: any, data: any) => void` in older
  APIs). A nominal event-emitter needs a closed, declared event map instead
  of open string keys.
  **lodash.** Deeply overloaded, generic, point-free functions
  (`_.get`, `_.merge`, `_.pick`) that infer types from structural shapes and
  string paths. Path-based access (`_.get(obj, "a.b.c")`) has no sound
  nominal equivalent without a schema.
- **zod (and schema-validation libraries generally).** These libraries
  already do, at the value level, roughly what sound mode wants at the type
  level: turn untrusted, structural input into a checked, closed shape.
  They are a natural model for the `JSON.parse` boundary (F88) and the
  `.d.ts` trust boundary (F75): a schema's `.parse()` is exactly a
  bidirectional check (F9, F50) from `unknown` into a nominal record.
- **express.** Middleware passes a structurally typed `Request`/`Response`
  through a chain, and applications routinely augment `Request` with extra
  fields (F76). A nominal `Request` needs a declared, closed extension
  point instead of ambient augmentation from anywhere in the program.
- **Typical application code.** The largest-volume breakage sources are, in
  order: object literals passed where a differently-named but same-shaped
  type is expected (F9, F11, F24); non-null assertions and `as` casts used
  to work around a real or perceived checker limitation (F62, F63); bare
  method references passed as callbacks (F86); array parameters typed wider
  than their actual mutation needs (F58); and `JSON.parse`/`fetch` response
  handling with no validation step (F88).

**Mitigations**, in order of how much of the above they recover:

1. **Structural typing only at declared boundaries.** Allow a structural
   relation only where a type is explicitly marked as a boundary type (an
   imported `.d.ts` value, a JSON-shaped value, a JSX attributes object).
   Everywhere else, structural comparison is a type error.
2. **Treat every `.d.ts` import as untrusted/unsafe by default.** Give it an
   explicit `unsafe` or `trust` marker in its type. Require one written
   nominal adapter function per library surface an application actually
   uses, instead of trusting the whole surface.
3. **Bidirectional wrapping of object literals.** When an object literal is
   checked against a known expected nominal type, build it directly as that
   nominal type (F9, F50), instead of checking a separate structural type
   and hoping it is compatible. This removes most of the friction from
   ordinary application code (config objects, JSX props, API request
   bodies) without touching library boundaries at all.
4. **"`any` as a blame boundary."** Keep one clearly named, grep-able unsafe
   type (not plain `any`) for the few places a real escape hatch is needed.
   Every unsound operation in a codebase becomes searchable by that one
   name, instead of hiding inside ordinary-looking code.
5. **A small standard schema/validation type in the base library**,
   covering the `JSON.parse`/`fetch` boundary (F88) and the `.d.ts` boundary
   (F75) with one consistent pattern, instead of ad hoc casts everywhere.

## 4. Recommended prototype subset

The smallest set of features that shows sound mode working end to end,
without requiring every ecosystem mitigation above on day one:

1. HM unification and let-polymorphism for ordinary function inference (F34).
2. Nominal interfaces and object types, no structural fallback (F11, F24).
3. Bidirectional checking, so an object literal becomes its declared nominal
   type at the point it is built (F9, F50).
4. Excess property checks that cannot be bypassed through a variable (F10).
5. Classes as nominal records, reusing the existing `#private` brand
   mechanism (F14, F15, F25).
6. Strict, non-bivariant function and method parameters (F38, F39).
7. `strictNullChecks` semantics, made mandatory, not a flag (F5).
8. Discriminated unions with exhaustive flow narrowing (F44, F45, F46, F48).
9. One explicit, named unsafe/`trust` escape hatch, in place of ambient
   `any` (F1, F62, F75).
10. A minimal `.d.ts`-as-unsafe-import mechanism, so the prototype can call
    into one real library (for example, a small slice of Node's `fs`) to
    prove the boundary story, without porting all of `lib.d.ts` first.

Ordered list of what to add after that core works:

1. Row polymorphism: optional fields with a true presence/absence
   distinction (F7, F84), mapped types (F29), object spread (F80).
2. Tuples, arrays with invariant mutable typing and covariant `readonly`
   arrays (F56, F57, F58).
3. Generic constraints and mandatory declared variance (F32, F35).
4. Conditional types and `infer`, with `any` treated as an error inside
   them rather than a silent double-branch (F30).
5. Enums as closed nominal sum types, string and numeric alike (F51, F52).
6. Index signatures and array access, always `T | undefined` (F26, F59, F83).
7. Overloads modeled as ordered signature intersections (F21, F36).
8. Module augmentation restricted to ambient/trusted modules only (F76, F77).
9. JSX props as bidirectionally checked nominal records (F72).
10. Decorators as checked, typed record-to-record transforms (F70, F71).

## 5. Questions for the council

1. Is method bivariance (F38) an acceptable one-time break for every
   consumer of a generic class hierarchy, or does the prototype need a
   transition mode that keeps bivariance for a defined migration window?
2. Should `.d.ts` files be unsafe by default forever (F75), or does the
   prototype eventually want a "verified `.d.ts`" tier, checked once against
   its real implementation, that regains soundness for popular libraries?
3. Where is the line between a boundary type (JSON, a JSX attributes
   object, a parsed CLI argument) that structural typing is allowed to
   touch, and application code that must be fully nominal? Who draws that
   line: the library author, or the application author at the import site?
4. Is nominal typing for enums (F51) worth breaking every codebase that
   currently branches on a raw numeric value received from outside the
   program (a database column, a wire protocol)?
5. Does the prototype reject covariant mutable arrays (F58) outright, or
   allow a documented, checked "trusted covariant" opt-in for the many APIs
   that pass an array somewhere only to read it?
6. How much of React's prop-typing story can bidirectional checking (F9)
   actually absorb, versus needing its own JSX-specific relaxation, given
   how central object literals are to that ecosystem?
7. Should sound mode keep TypeScript's current excess-property-check
   design (fresh literals only), or make every object construction site
   excess-property-checked, closing the F10 bypass at the cost of new
   friction on `Object.assign`/spread-heavy code (F80, F88)?
8. Is an explicit, single named unsafe type (recommendation 4 in §3) enough
   of a deterrent, or does real-world pressure just make it "the new
   `any`," used everywhere the checker is inconvenient?
9. Given that TypeScript 7.0 (Go-native "Corsa") is a behavior-preserving
   port, does sound mode fork the checker's assignability rules
   (`relater.go`), or does it live as a separate, from-scratch checker that
   only shares the parser and binder?
10. For libraries the ecosystem cannot realistically rewrite (lodash,
    Express middleware chains), is a hand-written nominal adapter per
    project an acceptable ongoing cost, or does the prototype need a
    generated-adapter tool to make sound mode viable at all outside
    greenfield code?

## Sources

- TypeScript Handbook: https://www.typescriptlang.org/docs/handbook/
- TypeScript release notes index: https://www.typescriptlang.org/docs/handbook/release-notes/
- TypeScript 4.9 (`satisfies`): https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-9.html
- TypeScript 4.4 (`unknown` in catch, F88): https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-4.html
- TypeScript 4.3 (getter/setter divergent types, F82): https://www.typescriptlang.org/docs/handbook/release-notes/typescript-4-3.html
- `noUncheckedIndexedAccess`: https://www.typescriptlang.org/tsconfig#noUncheckedIndexedAccess
- `exactOptionalPropertyTypes`: https://www.typescriptlang.org/tsconfig#exactOptionalPropertyTypes
- TypeScript 5.8 announcement: https://devblogs.microsoft.com/typescript/announcing-typescript-5-8/
- TypeScript 5.9 announcement: https://www.typescriptlang.org/docs/handbook/release-notes/typescript-5-9.html
- TypeScript 6.0 announcement (last JS-based release): https://devblogs.microsoft.com/typescript/announcing-typescript-6-0/
- TypeScript native previews / "Corsa" port: https://devblogs.microsoft.com/typescript/announcing-typescript-native-previews/
- microsoft/typescript-go (staging repo for the native port): https://github.com/microsoft/typescript-go
- Bivariant methods, `strictFunctionTypes` FAQ: https://github.com/microsoft/TypeScript/issues/49803
- Proposed `strictMethodType` option: https://github.com/microsoft/TypeScript/issues/57783
- Method arguments not obeying strict function types: https://github.com/microsoft/TypeScript/issues/48301
- Standardizing treatment of unsoundness issues: https://github.com/microsoft/TypeScript/issues/9825
- `void`/`unknown`/`undefined` interactions: https://github.com/microsoft/TypeScript/issues/52486
- Coercion from `{}` to `object` is unsound: https://github.com/microsoft/TypeScript/issues/52447
- Excess property check bypass via spread: https://github.com/microsoft/TypeScript/issues/26798
- Object spread allowing unknown properties as a return value: https://github.com/microsoft/TypeScript/issues/17422
- "The Seven Sources of Unsoundness in TypeScript": https://effectivetypescript.com/2021/05/06/unsoundness/
- This repository, read directly: `tsc/internal/checker/relater.go` (bivariant methods at line 1532, covariant arrays at line 1318, excess property checks at lines 2699-2748, index signature lookup at lines 594, 2848-2850, 4614-4617), `tsc/internal/bundled/libs/lib.es5.d.ts` (169 uses of `any`, 80 interfaces, 18 index signatures, 20+ overloads on `reduce`/`reduceRight`).
