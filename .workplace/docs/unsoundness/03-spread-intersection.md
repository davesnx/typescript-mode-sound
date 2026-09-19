# Object spread, intersections, and the object model

Council study 03. Read-only study of TypeScript unsoundness for a planned sound
compiler mode.

Compiler under test: `tsc/cmd/tsc`, version `7.1.0-dev`, built from this
checkout. All probes ran with `--noEmit --strict`. Runtime probes ran with
`--target es2020 --module commonjs` on Node v22.22.3. The 44 probe files are in
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/spread/`.
For an unsoundness probe, "clean, exit 0" is the failure result.

## Summary

1. TypeScript has two spread algorithms. The concrete one is sound. The generic
   one is not.
2. Concrete spread merges property by property, right wins, and drops methods,
   accessors and call signatures. Probes confirm it is correct.
3. Generic spread returns the intersection `A & B`. The runtime overwrites the
   property, so the intersection is a false statement about the value.
4. Six runtime probes were built and run. Five throw `TypeError` from code that
   passes `--strict` with no error and no cast. The sixth delivers a
   `never`-typed value to a `never` parameter.
5. A conflicting key becomes `never`. A `never` value that exists at runtime is
   assignable to every type, so one spread erases all later checking.
6. The compiler reports nothing at any point: no error, no warning, no note.
7. The same source file already holds the fix. Object rest uses `Omit<T, keys>`
   for the generic case, with a comment saying it does so to match the concrete
   case. Spread does not. Both features shipped in TypeScript 3.2.
8. `Object.assign` has the same defect by declaration, plus an `any` overload and
   a stale type on its mutated target.
9. Cost is low. In 2659 production files, object spread appears 1662 times, but
   only about 15 sites sit inside a generic function.
10. Flow fixed the same defect in v0.111. PureScript, Elm, OCaml, Rust and zod
    all use a sound rule already.

---

## 1. The design decision and the implementation

### 1.1 What was decided

PR [#28234](https://github.com/microsoft/TypeScript/pull/28234), "Generic spread
expressions in object literals", by Anders Hejlsberg. Merged 31 October 2018,
shipped in TypeScript 3.2.

The rule: an object literal that spreads a generic type produces an intersection
type. Property assignments and non-generic spreads merge as far as possible on
each side of the generic spread.

```ts
function taggedObject<T, U extends string>(obj: T, tag: U) {
    return { ...obj, tag };  // T & { tag: U }
}
```

The 3.2 release notes state the split plainly: non-generic spread strips call and
construct signatures, keeps non-method properties only, and takes the rightmost
type for a shared name; intersection concatenates signatures, keeps all
properties, and intersects the types of shared names.

The same release shipped generic object rest, and typed it with `Pick` and
`Exclude`. So both features landed together, one sound, one not.

### 1.2 The stated reason

From the PR:

> An alternative [...] would be to introduce a higher-order type operator
> `{ ...T, ...U }` [...] it would produce little or no gain in precision for most
> scenarios. The differences really only matter when spread expressions involve
> objects with overlapping property names that have _different_ types.

Hejlsberg judged intersection to "strike the best balance between accuracy and
complexity for this feature". He rejected a `Pick`/`Exclude` encoding because it
"ends up generating very complex types (and commensurately complex error
messages), and even then we still lack accurate representation of which
properties were declared optional and which properties are 'own enumerable'
properties."

The decision was explicit and informed. The team knew the answer was wrong for
overlapping keys with different types, and accepted that case as rare.

### 1.3 Alternatives considered

| Alternative | Where | Why rejected |
|---|---|---|
| Higher-order operator `{ ...T, ...U }` | [#10727](https://github.com/microsoft/TypeScript/issues/10727) | Large work, small precision gain in common code |
| `Pick` / `Exclude` encoding | PR #28234 | Complex types, complex messages, no optional tracking |
| Row polymorphism | Not considered | — |

Issue #10727 is still open, labelled "Revisit" and "Suggestion". It matters
because it already states the correct rule:

> The combined type `A ... B` includes property P if either type has it
> (excluding methods). The resulting property type follows precedence: B's type
> if non-optional, union of both if B's optional and A has P, otherwise A's type.

That is exactly what the concrete path implements today, verified in 2.4. Sound
mode needs no new theory. It needs the existing concrete rule applied to the
generic case.

### 1.4 Follow-up issues

| Issue | Subject |
|---|---|
| [#50559](https://github.com/microsoft/TypeScript/issues/50559) | Generic return type loses safety when spread is used |
| [#28312](https://github.com/microsoft/TypeScript/issues/28312) | Generic object rest variables and parameters |
| [#29121](https://github.com/microsoft/TypeScript/issues/29121) | Rest type inference broken by #28234 |
| [#32022](https://github.com/microsoft/TypeScript/issues/32022) | Missing properties after spread of an abstract type |
| [#33579](https://github.com/microsoft/TypeScript/issues/33579) | Destructure and spread on generics not typing |
| [#26798](https://github.com/microsoft/TypeScript/issues/26798) | Excess property check bypassed by spread |
| [#17422](https://github.com/microsoft/TypeScript/issues/17422) | Spread allows unknown properties in a return value |

Issue #50559 (31 August 2022), "Type safety lost with generic return type when
object spread is used", is the clearest report. Its sample is reproduced and run
in 2.3. The reporter noted that moving the spread to a variable restores the
error. The issue has no maintainer resolution in the page fetched.

### 1.5 The implementation

All paths reach `getSpreadType`, `tsc/internal/checker/checker.go:13588`. Callers:
`checkObjectLiteral` at `checker.go:13474`, `13491`, `13530`; the JSX attribute
path at `internal/checker/jsx.go:770`, `778`, `794`, `851`. It folds left, one
spread element at a time.

The branch that matters, `checker.go:13622`:

```go
if c.isGenericObjectType(left) || c.isGenericObjectType(right) {
	if c.isEmptyObjectType(left) { return right }
	// ... merges the last constituent when left is already an intersection
	return c.getIntersectionType([]*Type{left, right})   // line 13638
}
```

`isGenericObjectType` is at `checker.go:25260`. One generic operand on either
side sends the whole spread down this path.

The concrete algorithm runs below it, `checker.go:13640`-`13694`. Four steps, all
sound. Every spreadable right property enters the member table first
(`13648`-`13653`). Private and protected members are dropped, and blocked from
the left (`13650`). A left property is added only if the right has no such key
(`13655`-`13687`). If the right property is optional, the result is the left type
unioned with the right type minus `undefined` (`13663`-`13684`).

Method and accessor dropping lives in `isSpreadableProperty`, `checker.go:13781`:
a class method or accessor is not spreadable, matching a runtime that copies own
enumerable properties only. `getSpreadSymbol`, `checker.go:13786`, strips
`readonly` and turns a set-only accessor into `undefined`. `getUnionIndexInfos`,
`checker.go:13712`, keeps an index signature only when every operand has one.
Call and construct signatures are never copied: `newAnonymousType` at
`checker.go:13691` receives `nil` for both lists.

**The correct code already exists next door.** `getRestType`, `checker.go:18110`,
types object rest. Its generic branch, `checker.go:18131`:

```go
if c.isGenericObjectType(source) || c.isGenericIndexType(omitKeyType) {
	if len(unspreadableToRestKeys) != 0 {
		// If the type we're spreading from has properties that cannot
		// be spread into the rest type (e.g. getters, methods), ensure
		// they are explicitly omitted, as they would in the non-generic case.
		omitKeyType = c.getUnionType(append([]*Type{omitKeyType}, unspreadableToRestKeys...))
	}
	return c.getTypeAliasInstantiation(omitTypeAlias, []*Type{source, omitKeyType}, nil)
}
```

The comment states the principle the spread path lacks: keep the generic case
equal to the concrete case. The rest path builds `Omit<T, keys>` and adds the
unspreadable keys to the omit set. The spread path returns an intersection and
adds nothing. One algorithm in one file already does the right thing, and its
author wrote down why.

### 1.6 Concrete against generic

| Property situation | Concrete | Generic |
|---|---|---|
| Key in right only | Right type | Intersection member |
| Key in both, same type | That type | That type |
| Key in both, different types | Right type | `left & right` |
| Key in both, right optional | `left \| right` | `left & (right \| undefined)` |
| Class method | Dropped | Kept |
| Class getter or setter | Dropped | Kept |
| Call signature | Dropped | Kept |
| Private or protected member | Dropped | Kept |
| `readonly` modifier | Stripped | Kept |
| Index signature | Kept only if in all operands | Kept from both |

Every row after the second is a false claim about the value the runtime produces.

---

## 2. Verified unsound results

### 2.1 The overwritten key becomes `never`, and the value launders everywhere

`p01.ts` and `rt02.ts`:

```ts
function merge<A extends object, B extends object>(a: A, b: B): A & B { return { ...a, ...b }; }
const r = merge({ x: 1 }, { x: "hello" });
const asNumber: number = r.x;   // clean
const asString: string = r.x;   // clean
function absurd(n: never): string { return "reached with " + JSON.stringify(n); }
console.log(absurd(r.x));       // clean
```

Typecheck clean, exit 0. Runtime: `reached with "hello"`.

The witness probe resolves the member type:

```
p04-never.ts(6,7): error TS2322: Type '"NEVER"' is not assignable to type '0'.
```

`r.x` has type `never`. TypeScript 3.9 and later reduce `number & string` to
`never`, which is correct arithmetic on types. The defect is that a value of that
type exists. `never` is the bottom type, so it is assignable to everything. One
generic spread of two objects with a conflicting key mints a value that launders
into any type with no cast, and every later check on it is void.

Nothing is reported. `p34-never-reported.ts` assigns `r` to `A & B`, to `A`, to
`B`, and passes it to a function taking `A & B`: clean, exit 0. The intersection
itself is not `never`, so no emptiness check fires:

```
p18-conflict.ts(7,7):  error TS2322: Type '"NEVER"' is not assignable to type '0'.      // AB["x"] is never
p18-conflict.ts(13,7): error TS2322: Type '"NOT_NEVER"' is not assignable to type '0'.  // AB is not never
```

A type literal cannot construct such a value: `const lit: A & B = { x: 1 }` gives
`TS2322: Type 'number' is not assignable to type 'never'`. Spread is the only
operation that produces one without a cast.

### 2.2 Methods and call signatures dropped at runtime, kept in the type

`rt01.ts` and `rt06.ts`:

```ts
class C { constructor(public x: number) {} greet(): string { return "hi " + this.x; } }
function copyGeneric<T extends object>(t: T): T { return { ...t }; }
console.log(copyGeneric(new C(1)).greet());      // TypeError: r.greet is not a function

interface Callable { (): string; tag: string }
const c: Callable = Object.assign(() => "called", { tag: "t" });
function genCall<T extends Callable>(t: T): T { return { ...t }; }
console.log(genCall(c)());                       // TypeError: gc is not a function
```

Both typecheck clean, exit 0. `rt06` prints `tag = t` first, so the object exists
and only the call signature is missing.

The concrete forms are correct. `p09-class.ts` spreads the instance directly:

```
p09-class.ts(9,6):  error TS2339: Property 'greet' does not exist on type '{ x: number; }'.
p09-class.ts(10,24): error TS2339: Property 'doubled' does not exist on type '{ x: number; }'.
p09-class.ts(11,7): error TS2739: Type '{ x: number; }' is missing the following properties from type 'C': greet, doubled
```

`{ ...c }` is `{ x: number }`. Methods and the prototype getter are gone from the
type, which is right. Adding one type parameter removes all three errors.
Concrete spread of the callable gives `{ tag: string }` (`p35`), also right.

### 2.3 Issue #50559 reproduces and throws

`rt05.ts`:

```ts
type MyObject = { value: number };
function modifyNoCast<T extends MyObject>(a: T): T { return { ...a, value: "abc" }; }
const out = modifyNoCast({ value: 1, extra: true });
console.log(out.value.toFixed(2));
```

Typecheck clean, exit 0. Runtime:

```
declared number, value: abc
TypeError: out.value.toFixed is not a function
```

Mechanism: the spread produces `T & { value: string }`. An intersection is
assignable to each of its members, so it satisfies the declared return type `T`.
The assignability rule is right; the spread type is wrong.

The variable form is checked:

```
p28-50559.ts(10,3): error TS2322: Type 'string' is not assignable to type 'number'.
```

So `const b = { ...a }; b.value = "abc";` errors and
`return { ...a, value: "abc" }` does not. Two spellings of one operation, two
answers.

### 2.4 Optional properties: the concrete table, verified

`p29-table.ts`. Each line prints the computed type through a deliberate error.
The Result column quotes the compiler's own text from `TS2322`, lines 5 to 9.

| Left `k` | Right `k` | Result | Sound |
|---|---|---|---|
| `k: number` | `k: string` | `{ k: string; }` | Yes |
| `k: number` | `k?: string` | `{ k: string \| number; }`, required | Yes |
| `k?: string` | `k: number` | `{ k: number; }`, required | Yes |
| `k?: string` | `k?: boolean` | `{ k?: string \| boolean \| undefined; }`, optional | Yes |
| `k: number` | absent | `{ k: number; other: 1; }` | Yes |

The generic path on the same inputs is worse, not merely different.
`p11-optgen.ts` with `A { x: number }` and `B { x?: string }`:

```
p11-optgen.ts(8,7): error TS2322: Type '"NEVER"' is not assignable to type '0'.
```

`(A & B)["x"]` is `never`, because `number & (string | undefined)` reduces to
`never | never`. The correct answer is `string | number`, which the concrete path
computes. `p07-optional-generic.ts` confirms clean exit 0 for the generic call.

### 2.5 Sound parts of the current behaviour

| Behaviour | Probe | Output |
|---|---|---|
| Spread of a union distributes | `p08-union` | `'{ kind: "a"; a: number; extra: number; } \| { kind: "b"; b: string; extra: number; }'` |
| Own getter becomes a plain writable property | `p12-getter` | `'{ x: number; y: number; }'` |
| `readonly` stripped on copy; `as const` keeps it | `p23-readonly` | `'{ x: number; }'` then `'{ readonly x: number; }'` |
| Optional modifier preserved | `p21-exactopt` | `'{ a?: number; b: number; }'` |
| Declaration merging rejects conflicts | `p26-declmerge` | `TS2717: Subsequent property declarations must have the same type.` |
| Readonly array cannot be assigned to mutable | `p37-variance` | `TS4104` |

Union distribution happens at `checker.go:13601` and `13610` via `mapType`, and
discriminated narrowing survives it. These need no change.

### 2.6 `Object.assign` has the same defect, plus two more

`tsc/internal/bundled/libs/lib.es2015.core.d.ts`:

```ts
assign<T extends {}, U>(target: T, source: U): T & U;                          // :284
assign<T extends {}, U, V>(target: T, s1: U, s2: V): T & U & V;                // :293
assign<T extends {}, U, V, W>(target: T, s1: U, s2: V, s3: W): T & U & V & W;  // :303
assign(target: object, ...sources: any[]): any;                                // :311
```

`p13-assign.ts`:

```
p13-assign.ts(4,7):  error TS2322: Type '{ x: number; } & { x: string; }' is not assignable to type '0'.
p13-assign.ts(10,7): error TS2322: Type '{ x: number; }' is not assignable to type '0'.
```

Three defects:

1. The intersection is wrong for the same reason as spread. `r.x` is `never`.
2. The fourth overload returns `any`. Four or more sources erase all typing.
3. `Object.assign` mutates its target. After `Object.assign(target, { x: "s" })`
   the runtime value of `target.x` is `"s"`, and `target` still has declared type
   `{ x: number }`. The probe line `const n2: number = target.x` is accepted.
   Spread at least makes a copy; `Object.assign` corrupts a variable whose type
   nobody updated.

### 2.7 Array spread with tuples: imprecise, not unsound

```
p14-tuple.ts(4,7): error TS2322: Type '("a" | 1 | true)[]' is not assignable to type '0'.
p14-tuple.ts(7,7): error TS2322: Type '[1, "a", true]' is not assignable to type '0'.
```

`[...t, ...u]` on two `as const` tuples widens to an array and loses length and
position. A variadic generic signature `[...A, ...B]` keeps the tuple exactly.
Array spread is positional, so there is no overwrite and no unsoundness. This is
a precision bug, not a soundness bug.

### 2.8 Rest destructuring is sound, including for generics

```
p15-rest.ts(6,7):  error TS2322: Type 'Omit<{ a: number; b: string; }, "a">' is not assignable to type '0'.
p15-rest.ts(10,4): error TS2339: Property 'm' does not exist on type 'Omit<C, "a" | "m">'.
p17-asym.ts(7,7):  error TS2322: Type 'Omit<C, "a" | "m">' is not assignable to type '0'.
```

The rest type of a class is `Omit<C, "a" | "m">`, so the method `m` is in the omit
set and `rest.m()` is correctly an error. In the same file `p17-asym.ts`, line 2
holds `function viaSpread<T extends C>(t: T): T { return { ...t }; }`, reports
nothing, and `s.m()` is accepted.

This is the asymmetry in one file, from one compiler run. Rest is right, spread is
wrong, and the code for the right answer is 4500 lines away in the same source
file.

### 2.9 A generic body poisons concrete call sites

```
p35-record-generic.ts: error TS2322: Type '{ a: number; } & { added: number; }' is not assignable to type '0'.
```

`addKey({ a: 1 })` is a fully concrete call. The result is still an intersection,
because the type was computed inside the generic body where `T` is a type
parameter. The unsoundness is not confined to generic code; it is exported to
every caller.

---

## 3. Related object-model unsoundness

### 3.1 Excess property checks fire only on a fresh literal

`p16-epc.ts` reports one error, on line 2. `p36-epc-sites.ts` widens the test to
every construction site, and only `satisfies` fires:

```
p16-epc.ts(2,27):       error TS2353: Object literal may only specify known properties, and 'y' does not exist in type 'P'.
p36-epc-sites.ts(8,21): error TS2353: Object literal may only specify known properties, and 'y' does not exist in type 'P'.
```

| Form | Checked |
|---|---|
| `const direct: P = { x: 1, y: 2 }` | Yes |
| `const sat = { x: 1, y: 2 } satisfies P` | Yes |
| `const viaVar: P = v` | No |
| `const viaSpread: P = { ...v }` | No |
| `const viaSpreadExplicit: P = { ...{ x: 1, y: 2 } }` | No |
| `take({ ...v })`, array element, arrow return, class field, `Record` value | No |

The fifth row matters most. The spread operand is an inline literal with the same
text as the first row. Wrapping it in `{ ... }` removes the check. This is
[#26798](https://github.com/microsoft/TypeScript/issues/26798) and
[#17422](https://github.com/microsoft/TypeScript/issues/17422).

### 3.2 Intersection with conflicting properties

Covered in 2.1. `A & B` with conflicting `x` gives `x: never` while `A & B` is
not `never`. The type is uninhabitable by literal construction and inhabitable by
spread, and no diagnostic marks it.

### 3.3 Spread launders a missing index signature

`p22-implicit-index.ts` reports one error, on line 3, and accepts line 4:

```
p22-implicit-index.ts(3,7): error TS2322: Type 'Narrow' is not assignable to type '{ [k: string]: number; }'.
  Index signature for type 'string' is missing in type 'Narrow'.
```

```ts
const direct: { [k: string]: number } = nw;          // rejected, line 3
const spread: { [k: string]: number } = { ...nw };   // accepted, line 4
const got: number = take({ ...nw });                 // accepted
```

`rt04.ts` runs it: `declared number, value: undefined`, then
`TypeError: Cannot read properties of undefined (reading 'toFixed')`.

A fresh object literal gets an implicit index signature, so spreading a value
into a fresh literal gives it a signature its source does not have. The reader
then asks for an absent key and receives `undefined` typed as `number`.

In the other direction the signature is silently lost. `p20-index.ts`:
`{ ...wi, extra: "s" }`, where `wi: { [k: string]: number; known: number }`,
gives `{ known: number; extra: string }`. `getUnionIndexInfos` keeps a signature
only when every operand has one, and a literal operand reports none. Losing an
index signature is safe. Gaining one is not.

### 3.4 Optional against explicit `undefined`

Without the flag, `{ a: undefined }` satisfies `{ a?: number }`. With
`--exactOptionalPropertyTypes` it does not:

```
p21-exactopt.ts(2,7): error TS2375: Type '{ a: undefined; }' is not assignable to type 'O' with 'exactOptionalPropertyTypes: true'.
```

The interaction with spread is where this becomes a real failure. `rt03.ts`:

```ts
interface Opts { a: number; b: string; c: boolean }
const defaults: Opts = { a: 1, b: "x", c: true };
function f(opts: Partial<Opts>): Opts { return { ...defaults, ...opts }; }
console.log(f({ a: undefined }).a.toFixed(2));
```

Typecheck clean, exit 0. Runtime:

```
typechecked. r.a has declared type number, value: undefined
TypeError: Cannot read properties of undefined (reading 'toFixed')
```

This is the most common real pattern in the study: merge options over defaults.
The spread rule is right here. `Partial<Opts>` gives `a?: number`, so the result
of `{ ...defaults, ...opts }` is `number`. The break comes from the default
meaning of `a?: number`, which permits a present `undefined`. Spread then copies
that `undefined` over a good default.

So `exactOptionalPropertyTypes` is a prerequisite for a sound spread rule, not a
separate concern. Without it, "optional" does not mean "absent", and the
`left | right` union for an optional right operand is not justified.

### 3.5 Key enumeration and width subtyping

`p19-keys.ts`:

```
p19-keys.ts(5,7):  error TS2322: Type 'string[]' is not assignable to type '0'.
p19-keys.ts(7,7):  error TS2322: Type '[string, any][]' is not assignable to type '0'.
p19-keys.ts(12,7): error TS2322: Type 'keyof P' is not assignable to type '0'.
```

`Object.keys(p)` is `string[]`. `Object.entries(p)` is `[string, any][]`, with
`any` for the value. `keyof P` is `"x" | "y"` while the runtime object also has
`z`, because `const p: P = extra` is accepted by width subtyping.

`string[]` is the sound answer given width subtyping. The `any` in
`Object.entries` is not; it should be `unknown`.

Width subtyping is the root cause of 3.3 and 3.5, and the reason spread cannot be
precise in general. It is not itself unsound for reads: reading a declared
property always succeeds. It becomes unsound only when an operation claims to see
the whole object, which means key enumeration, serialisation, and spread of a
generic.

---

## 4. How other systems type record merge and update

| System | Operation | Rule | Sound |
|---|---|---|---|
| OCaml | `{ r with x = v }` | Result has the type of `r`. No merge of two record types exists. | Yes |
| Elm 0.19 | `{ r \| x = v }` | Same record type. Extensible records for reading only. No merge primitive. | Yes |
| PureScript | `Record.merge a b` | `Union r1 r2 r3 => Nub r3 r4 => Record r1 -> Record r2 -> Record r4`. Left wins. `Nub` keeps the first label. | Yes |
| PureScript | `Record.union a b` | `Union r1 r2 r3` only. Left wins at runtime. Duplicate labels stay in the row. | Type imprecise; use `merge` |
| PureScript | `Record.disjointUnion a b` | `Union r1 r2 r3 => Nub r3 r3`. Only when no label overlaps. | Yes |
| Haskell `row-types` | `.+` union, `.//` override | `.+` requires disjoint rows. `.//` is the explicit right-biased override. | Yes |
| Haskell `vinyl` | `rappend` | Type-level list append. Disjointness is the programmer's duty. | Yes |
| Flow 0.111+ | `{ ...a, ...b }` | Exact by default. Later keys overwrite. Exactness propagates. Spreading an inexact object is allowed only before any named property, and the result is inexact. | Yes |
| Rust | `Struct { x, ..base }` | Same struct type only. | Yes |
| Kotlin | `data.copy(x = v)` | Same type, named parameters. | Yes |
| Scala | `case.copy(x = v)` | Same type. | Yes |
| F# | `{ r with X = v }` | Same record type. | Yes |
| Dart | Hand-written `copyWith` | Same type. No language-level merge. | Yes |
| TypeScript | concrete `{ ...a, ...b }` | Right wins, methods dropped, `readonly` stripped | Yes |
| TypeScript | generic `{ ...a, ...b }` | `A & B` | **No** |

### 4.1 Two lessons

**Almost nobody has a merge of two different record types.** OCaml, Elm, Rust,
Kotlin, Scala, F# and Dart all offer update in place only: same type in, same
type out. They avoid the problem rather than solve it. So "reject generic merge"
is an ordinary design point, not an exotic one.

**The systems that do have it use rows, and make disjointness explicit.**
PureScript separates three operations by strength of guarantee: `disjointUnion`
demands no overlap, `merge` resolves overlap by `Nub`, and `union` leaves the row
imprecise. Haskell's `row-types` splits `.+` from `.//`. Neither ever intersects
the two field types.

Note the direction: PureScript `merge` is left-biased, JavaScript spread is
right-biased. `{ ...a, ...b }` corresponds to `Record.merge b a`.

### 4.2 Flow is the closest precedent

Flow had the same defect and fixed it in v0.111. From the Flow team's write-up:

> Prior to this change, the model for type spread was sound but confusing, and
> the value spread model was both unsound and confusing.

Flow's rules after the change: exact object types are the default; spread copies
own properties only; later keys overwrite earlier ones and exactness propagates;
spreading an inexact object works only when the spread appears before any named
property and the result is also inexact. The stated reason for the last rule:
"The spread inexact object may have unknown properties that can override previous
properties in unknown ways."

That is the answer to the generic case. An unknown key set is the same problem as
an inexact object, and Flow forbids a precise claim about it.

### 4.3 TypeScript's own correct encoding

`Merge<A, B> = Omit<A, keyof B> & B` works today. `p24-omit-encoding.ts`:

```
p24-omit-encoding.ts(6,7):  error TS2322: Type 'boolean' is not assignable to type 'number'.
p24-omit-encoding.ts(14,7): error TS2322: Type 'boolean' is not assignable to type 'number'.
```

Line 6 is the concrete case, line 14 the generic case. Both reject the wrong type
and accept the right one. `p31-mergegen.ts` confirms it under two type parameters:

```
p31-mergegen.ts(7,9): error TS2322: Type 'string' is not assignable to type 'number'.
```

With `A extends { k: number }` and `B extends { k: string }`, `asString: string = r.k`
is accepted and `asNumber: number = r.k` rejected. The encoding is sound for
generics, and needs only `keyof` on a type parameter plus `Omit`, both of which
exist. It has two gaps.

**Gap 1, optional properties.** `p25-omit-optional.ts`:

```
p25-omit-optional.ts(5,7): error TS2322: Type 'string | undefined' is not assignable to type '0'.
```

`Merge<{ x: number }, { x?: string }>` gives `x: string | undefined`. The correct
answer is `string | number`. `Omit` deletes `A["x"]` unconditionally, but the
runtime keeps it whenever `B` has no own `x`. A sound `Merge` must not omit a key
that is optional in `B`.

**Gap 2, a union on the right.** `p33-merge-union.ts`:

```
p33-merge-union.ts(8,7): error TS2322: ... Type 'Omit<A, never> & { k: number; }' ...
p33-merge-union.ts(9,7): error TS2322: ... Type 'Omit<A, "j"> & { j: string; }' ...
```

`keyof (X | Y)` is `keyof X & keyof Y`, often `never`. So `Omit<A, keyof B>` omits
nothing when `B` is a union. Distributing first fixes it:
`B extends unknown ? Omit<A, keyof B> & B : never` gives `Omit<A, "j"> & { j: string }`
for the first branch, which is right.

---

## 5. Proposed rules for sound mode

Guiding choice: keep the concrete algorithm, which is already sound, and make the
generic case agree with it. Do not invent a new object model.

### Rule 1 — One spread algorithm

Delete the generic branch at `checker.go:13622`-`13639`. Compute spread by the
same property-by-property rule in every case. For `{ ...L, ...R }`, for each key
`k`:

| `k` in `L` | `k` in `R` | Result type | Modifier |
|---|---|---|---|
| required | required | `R[k]` | required |
| required | optional | `L[k] \| NonUndefined<R[k]>` | required |
| required | absent | `L[k]` | required |
| optional | required | `R[k]` | required |
| optional | optional | `NonUndefined<L[k]> \| NonUndefined<R[k]>` | optional |
| optional | absent | `L[k]` | optional |
| absent | required | `R[k]` | required |
| absent | optional | `R[k]` | optional |

Drop from the result, on both sides: class methods, class accessors, private and
protected members, call signatures, construct signatures. Strip `readonly` unless
the spread is in a `const` context. Keep an index signature only when every
operand has one.

This is what `checker.go:13640`-`13694` already computes, and it matches the rule
in issue #10727. The optional rows are only meaningful under Rule 6.

```ts
const a = { x: 1, y: "s" }; const b = { x: true };
const c = { ...a, ...b };
const ok: boolean = c.x;        // accept
const bad: number = c.x;        // reject: 'boolean' is not assignable to 'number'
```

### Rule 2 — Generic spread needs a known key set

When either operand's key set is not statically known, the spread has no precise
type. Two forms; the designer must choose.

**Form (a), compute a `Spread` type.** Introduce a built-in operator
`Spread<L, R>` that applies the Rule 1 table lazily and instantiates when the
type parameters are known. In terms the checker already has:

```
Spread<L, R> = R extends unknown
  ? Omit<L, RequiredKeys<R>> & Pick<R, RequiredKeys<R>>
      & { [K in OptionalKeys<R> & keyof L]: L[K] | NonUndefined<R[K]> }
      & { [K in Exclude<OptionalKeys<R>, keyof L>]?: R[K] }
  : never
```

The distribution over `R` is required by gap 2 of 4.3. Splitting by
`RequiredKeys<R>` instead of `keyof R` is required by gap 1. This form must also
subtract the unspreadable keys, exactly as `getRestType` does at
`checker.go:18134`.

**Form (b), reject it.** `{ ...L, ...R }` with a generic operand is an error. The
programmer writes the intent: a concrete type, or `Merge<L, R>` with an explicit
annotation. This is Flow's rule for inexact objects and OCaml's position by
omission.

**Recommendation: (a) for the value, (b) as a diagnostic gate.** Compute
`Spread<L, R>` so existing correct code keeps working, and report an error only
when the two key sets could overlap with incompatible types. The compiler can
decide this: if `keyof L` and `keyof R` are both resolved, compare them; if
either is an unresolved type parameter, require the annotation.

```ts
// accept: "tag" is not in the constraint of T, so no conflict is possible
function tag<T extends object>(obj: T) { return { ...obj, tag: "t" }; }

// reject: the result is Spread<A, B>, which is not assignable to A & B
function merge<A extends object, B extends object>(a: A, b: B): A & B { return { ...a, ...b }; }

// reject: Spread<T, { value: string }> is not assignable to T
function modify<T extends { value: number }>(a: T): T { return { ...a, value: "abc" }; }
```

The two rejections are the two source issues of this study.

### Rule 3 — Spread never produces a callable or a class instance

A spread result is a plain object. Its type carries no call signature, no
construct signature, and no class nominal identity. The concrete path already
does this; Rule 1 extends it to the generic path.

```ts
class C { constructor(public x: number) {} greet(): string { return "hi"; } }
const plain = { ...new C(1) };
const n: number = plain.x;                  // accept
plain.greet();                              // reject (already rejected today)
const asC: C = { ...new C(1) };             // reject (already rejected today)
function copy<T extends C>(t: T): T { return { ...t }; }   // reject: loses greet
```

### Rule 4 — `Object.assign` uses the same rule; the mutating form is banned

Replace the declarations at `lib.es2015.core.d.ts:284`, `293`, `303`, `311`:

```ts
assign<T extends {}, U>(target: T, source: U): Spread<T, U>;
assign<T extends {}, U, V>(target: T, s1: U, s2: V): Spread<Spread<T, U>, V>;
assign<T extends {}, U, V, W>(target: T, s1: U, s2: V, s3: W): Spread<Spread<Spread<T, U>, V>, W>;
// delete the variadic `any` overload
```

The variadic overload returning `any` has no sound replacement and must go.

`Object.assign` also writes into `target`, and the declared type of the variable
holding `target` is not updated, so that variable's type becomes false. Reject a
call whose first argument is not a fresh literal:

```ts
const merged = Object.assign({}, a, b);       // accept: fresh literal target
const target = { x: 1 };
Object.assign(target, { x: "s" });            // reject: mutates a typed variable
```

The correct form is `const next = { ...target, x: "s" }`. In-place mutation stays
available as a property assignment, which is checked.

### Rule 5 — Excess property checks at every construction site

The check belongs to the construction, not to the surrounding syntax. Apply it
wherever an object value is built against an expected type: variable initialiser,
argument, array element, return position, class field initialiser, mapped value,
JSX attributes.

A spread inside a literal does not lift the check. For each spread operand whose
key set is known, check its keys against the target. For an operand whose key set
is unknown, the construction is checked only if the target permits extra keys.

```ts
interface P { x: number }
const v = { x: 1 };
const w = { x: 1, y: 2 };
const p1: P = { ...v };              // accept: v's keys are a subset of P's
const p2: P = { ...w };              // reject: 'y' does not exist in type 'P'
take({ ...w });                      // reject
const p3: P = { ...{ x: 1, y: 2 } }; // reject
```

### Rule 6 — `exactOptionalPropertyTypes` is always on

`a?: T` means "a present value of type `T`, or the key is absent". It does not
mean `T | undefined`. Without this, the optional rows of the Rule 1 table have no
justification, and the defaults-merge failure of 3.4 stays.

```ts
interface O { a?: number }
const o1: O = {};                   // accept
const o2: O = { a: 1 };             // accept
const o3: O = { a: undefined };     // reject: use `{}`, or declare `a?: number | undefined`
```

### Rule 7 — Keep width subtyping; keep key enumeration imprecise

Two sound options. This study recommends the first.

**Option A, recommended.** Keep width subtyping. Accept that a value's runtime
key set is not known from its static type. Therefore:

- `Object.keys(o)` stays `string[]`. Never `(keyof T)[]`.
- `Object.entries(o)` becomes `[string, unknown][]`. The `any` in 3.5 is a
  separate hole and must close.
- `for (const k in o)` binds `k: string`.
- A fresh object literal does **not** gain an implicit index signature. This
  closes the laundering of 3.3. An index signature must be declared.

**Option B.** Adopt exact object types for literals, in Flow's style. Key
enumeration and spread of an exact type then become precise, at the cost of a new
type form, new syntax, and a variance question on every signature. Too high for
the gain, given that Option A removes every failure catalogued here.

```ts
interface P { x: number; y: string }
const extra = { x: 1, y: "a", z: true };
const p: P = extra;                             // accept: width subtyping stays
const ks: string[] = Object.keys(p);            // accept
const ks2: (keyof P)[] = Object.keys(p);        // reject: 'string[]' is not '("x"|"y")[]'
const idx: { [k: string]: number } = { ...nw }; // reject: no implicit index signature
```

### Rule 8 — Report the conflict; do not reduce it to `never`

When Rule 1 or Rule 2 finds a conflict, report it at the spread site. Do not let
it flow as a `never`-typed value.

Extend the existing diagnostic rather than inventing one. TS2783 already fires in
one direction, for a literal property before an overwriting spread:

```
p32-overwrite-diag.ts(2,14): error TS2783: 'x' is specified more than once, so this usage will be overwritten.
p32-overwrite-diag.ts(4,14): error TS2783: 'x' is specified more than once, so this usage will be overwritten.
```

It does not fire between two spreads, because `checkSpreadPropOverrides` at
`checker.go:13402` checks only the literal property table. Extend it to
spread-to-spread overlap where the two property types are not related by
assignability.

```ts
const c = { ...{ x: 1 }, ...{ x: 2 } };     // accept: number over number
const d = { ...{ x: 1 }, ...{ x: "s" } };   // reject TS2783: 'x' overwritten with an unrelated type
```

Additionally, no property of a constructed value may have type `never`. If the
rule computes `never` for a key, that is a bug in the rule, and sound mode must
report it rather than emit the value.

---

## 6. Effects on real code

### 6.1 Measured frequency

Corpus A: `~/.librarian/github.com/anomalyco/opencode`, 2659 non-declaration
`.ts` and `.tsx` files, production TypeScript.

| Measure | Count |
|---|---|
| Object-literal spread expressions | 1662 |
| Files with at least one | 468 of 2659 (17.6%) |
| Spread sites within 25 lines after a generic declaration | about 15 |
| `Object.assign` calls | 131 |
| `Object.keys` calls | 442 |
| Object rest patterns | 52 |

Most frequent operands: `{...props` 407, `{...rest` 115, `{ ...state` 62,
`{ ...input` 62, `{ ...options` 26.

Corpus B: `tsc/testdata/tests`, 12757 files, the conformance suite. 603 spread
expressions in 202 files; 55 files hold both a generic declaration and a spread.
This corpus over-represents edge cases by design.

Object spread is everywhere. Generic object spread is close to absent: roughly 1
site in 100 spread sites, and about 15 sites in 2659 files. The unsound rule
covers the rare case, so Rules 1 and 2 break very little. Rules 5 and 6 are the
expensive ones.

### 6.2 Pattern by pattern

**Redux reducers, `{ ...state, x }`.** Unaffected. `state` is a concrete
interface, and Rule 1 already computes the right type today. A generic reducer
helper typed `<S>(s: S) => S` returning `{ ...s, ...patch }` breaks under Rule 2,
and is repaired by returning `Spread<S, P>`.

**React props, `{ ...props, className }`.** Mostly unaffected. A generic wrapper
`function Wrap<P extends Base>(props: P)` returning `P` breaks, correctly.
`p30-jsx.tsx` shows the same hole on the JSX attribute path, which calls
`getSpreadType` at `jsx.go:770`. A wholly disjoint spread is still caught
(`TS2559: Type '{ nope: number; }' has no properties in common`), so the gap is
specific to overlap. Higher-order components and `forwardRef` wrappers need work.

**Options over defaults, `{ ...defaults, ...opts }`.** Unaffected by Rule 1.
Broken today by the optional-`undefined` conflation (3.4, `rt03.ts`), and fixed
by Rule 6. The cost lands on callers that pass explicit `undefined`.

**lodash `merge` and `assign`.** Their DefinitelyTyped signatures use the same
intersection shape as `Object.assign`, so they inherit the defect. `merge` is
worse: it recurses into nested objects, and no TypeScript type expresses a deep
merge correctly. Ship `Spread`-based declarations for `assign`, and treat `merge`
as an unsound boundary requiring an explicit result type. Not verified by probe;
the packages are not installed in this checkout.

**zod `.merge()`.** Already sound, and the ecosystem's own verdict on this
question. `A.merge(B)` is defined as `A.extend(B.shape)`; if the schemas share
keys, B's property overrides A's. The zod documentation contrasts this with
`A.and(B)`, which "returns a less useful ZodIntersection instance". The most used
schema library in TypeScript considered intersection for merge and chose
right-wins. Deprecated in zod v4 in favour of `.extend()`, same semantics.

### 6.3 Migration aid

1. **Codemod, generic spread to `Spread`.** Find a function with a type parameter
   whose return expression or return type mentions a spread of that parameter, and
   replace the declared return type with `Spread<A, B>`. The compiler emits the
   suggested type in the error, so the codemod reads it back from the diagnostic.
   Covers most of the 15 measured sites.
2. **Codemod, `Object.assign` to spread.** `Object.assign({}, a, b)` becomes
   `{ ...a, ...b }`; mechanical and safe. A non-literal target needs a human,
   because the change turns mutation into a copy.
3. **Quick fix, add the missing key to the target type.** For Rule 5 errors. The
   editor has this fix for direct literals; extend it to spread operands.
4. **Quick fix, `{ a: undefined }` to `{}`.** For Rule 6 errors on a literal.
   Where the value is a variable, widening to `a?: T | undefined` needs a human.

---

## 7. Interactions

**Variance and `readonly`.** Spread makes a fresh copy, so it creates no
aliasing, which is good news for `readonly`. A copy of a `readonly` source may be
mutable, and a mutable source may be copied into a `readonly` target; both are
safe and both are accepted today. Stripping `readonly` in `getSpreadSymbol`
(`checker.go:13786`) is correct and must stay. `readonly` on an object property
remains a view rather than a guarantee: `const alias: Mut = ro; alias.x = 5` is
accepted, which is a separate unsoundness outside this topic. Spread is the one
operation that makes the `readonly` story sound, because it produces a new value
rather than a new view.

**Nominal records.** If sound mode makes object types nominal, spread needs a
nominal answer. OCaml's answer applies to update only: `{ r with x = v }` has the
type of `r`, and no merge exists, so the question never arises. Proposal for
sound mode: a spread result is a structural, anonymous record, never a nominal
one. Rule 3 says this for classes; extend it so that no interface or class name
is ever the type of a spread result. To get a nominal value the programmer names
the target type, and the construction is checked against it under Rule 5. So
`const next: State = { ...state, x: 1 }` stays legal and becomes the idiom: the
annotation carries both nominal identity and the excess-property check. This
keeps the immutable-update idiom while removing the claim that a spread of a `C`
is a `C`.

**Inference.** Return-type inference of a spread is where the failures surface
(2.2, 2.3). Under Rule 2 form (a), an inferred return type may mention
`Spread<A, B>`, which must be printable and must appear in declaration output.
Three requirements:

1. `Spread` must be a named built-in, so error messages and `.d.ts` files stay
   readable. This answers Hejlsberg's objection from 1.2 by naming the operator
   rather than expanding it to `Omit`, `Pick` and a mapped type at every site.
2. Inference into `Spread<A, B>` from a concrete argument must resolve eagerly to
   the Rule 1 table, so callers never see the operator when they do not need it.
   `p35` shows this matters: today even a concrete call site sees the
   intersection.
3. `Spread` must be deferred, not eager, when its arguments are unresolved. The
   rest path already meets this requirement with `Omit` at `checker.go:18131`.

**Casts.** If sound mode bans or restricts `as`, spread becomes more important,
not less. Today `as` is the escape hatch for a wrong spread type, and
`{ ...a, ...b } as Merge<A, B>` is the pattern. So Rule 2 must produce a type good
enough that no cast is needed: a correct rule with an unusable operator sends
users to `as unknown as T`, and the mode achieves nothing. The `Object.assign`
variadic overload returning `any` (Rule 4) is a cast in declaration form, and
removing it is part of the same work as restricting `as`.

---

## Cost table

Frequency is per 1000 files. Rules 2 and 4 are computed from the corpus A counts
in 6.1 (15 generic spread sites and 131 `Object.assign` calls in 2659 files).
Rules 1, 3, 5, 6, 7 and 8 are estimates, not measurements.

| Rule | What breaks | Frequency | Migration aid |
|---|---|---|---|
| 1. One spread algorithm | Nothing that was correct. Types change only where they were wrong. | Under 1 | None needed |
| 2. Generic spread gate | `<A, B>(a, b): A & B => ({...a, ...b})`. Generic wrappers returning `T`. HOC and `forwardRef` props merging. | About 6 | Codemod to `Spread<A, B>`; the compiler suggests the type |
| 3. No callable or nominal result | Generic spread of a class instance or a callable. Rare, always a defect. | Under 1 | Manual redesign, usually a `copyWith` method |
| 4. `Object.assign` typed by `Spread`; mutating form banned; `any` overload removed | `Object.assign(target, src)` on a typed variable. Calls with four or more sources. | About 50 | Codemod for the copy form; manual for the mutating form |
| 5. Excess property checks everywhere | Any object built against a type with fewer keys than the value, through a variable or a spread. | 100 or more | Quick fix to add the key; the existing fix extends to spread operands |
| 6. `exactOptionalPropertyTypes` always on | Code passing explicit `undefined` for an optional field, including from a `Partial<T>` patch. | 20 to 50 | Quick fix `{ a: undefined }` to `{}`; widening is a human decision |
| 7. No implicit index signature; `Object.entries` returns `unknown` | Passing a spread literal where an index signature is expected. Reading entry values without a check. | Under 5 | Declare the index signature; add a narrowing step |
| 8. Report spread conflicts | Code that relied on the `never` collapse. All of it is already broken. | Under 1 | None needed; the diagnostic names the key |

Rules 1, 2, 3, 7 and 8 together cost under 10 sites per 1000 files, and every one
is a real defect. Rules 5 and 6 need a migration programme, and both belong to
the wider object model rather than to spread.

---

## Open questions for the designer

1. **Rule 2, form (a) or form (b)?** A computed `Spread<A, B>` keeps correct code
   working but adds an operator to every inferred signature that uses it.
   Rejecting generic spread is simpler and matches Flow and OCaml, but forces an
   annotation at every generic merge. Recommended here: (a) for the type, (b) as
   the diagnostic gate. Confirm or overrule.
2. **Must `Spread` be printable in `.d.ts` output, or may it expand?** A named
   operator answers Hejlsberg's complexity objection. Does the declaration
   emitter keep the name, and what happens when a consumer's compiler does not
   know the operator?
3. **How eager is `Spread` resolution?** Probe `p35` shows a fully concrete call
   site receiving an intersection today. Should `Spread<X, Y>` with both arguments
   resolved always collapse at instantiation, and what does that cost in type
   identity and caching?
4. **Rule 7, Option A or Option B?** Option B gains precise `Object.keys` and
   precise spread, at the price of exactness declared on every signature in every
   library. Is that in scope for this mode?
5. **Is `Object.assign` on a non-literal target banned, or is the target's type
   updated?** An update needs flow analysis through every alias of the target,
   which the checker does not do for object properties. Ban, or attempt it?
6. **What is the nominal type of a spread result?** Section 7 proposes "always
   structural and anonymous", making `const next: State = { ...state, x: 1 }` the
   idiom. Does this hold once nominal records exist, and does it interact badly
   with inference of a reducer's return type?
7. **Is Rule 6 a prerequisite, or can spread ship first?** Section 3.4 shows the
   defaults-merge failure comes from the optional conflation, not from spread, so
   Rule 1 alone leaves it in place. May the mode land in phases that are each
   sound for a stated subset?
8. **Do we ship replacement declarations for lodash `assign` and `merge`?**
   `merge` recurses, and no TypeScript type states a deep merge correctly. A
   `Spread`-based `assign` plus an unsound boundary for `merge`, or refuse both?
9. **Does the tuple asymmetry get fixed in the same change?** Section 2.7 shows a
   precision bug, not a soundness bug. Separate work item, or same change?
10. **What is the diagnostic text for Rule 8?** Extending TS2783 to
    spread-to-spread overlap needs wording naming the key, the two types, and the
    remedy. Does it suggest `Spread<A, B>`, or removing the key from one operand?

---

## References

Primary sources:
- PR #28234, Generic spread expressions in object literals: https://github.com/microsoft/TypeScript/pull/28234
- TypeScript 3.2 release notes: https://www.typescriptlang.org/docs/handbook/release-notes/typescript-3-2.html
- Issue #50559, Type safety lost with generic return type when object spread is used: https://github.com/microsoft/TypeScript/issues/50559
- Issue #10727, Add spread/rest higher-order types operator: https://github.com/microsoft/TypeScript/issues/10727
- Issue #26798, Excess property check bypassed by spread: https://github.com/microsoft/TypeScript/issues/26798
- Issue #17422, Spread allows unknown properties in a return value: https://github.com/microsoft/TypeScript/issues/17422
- Issue #28312, Generic object rest variables and parameters: https://github.com/microsoft/TypeScript/issues/28312
- Issue #29121, Rest type inference broken by #28234: https://github.com/microsoft/TypeScript/issues/29121
- Issue #32022, Missing properties after spread of an abstract type: https://github.com/microsoft/TypeScript/issues/32022
- Issue #33579, Destructure and spread on generics not typing: https://github.com/microsoft/TypeScript/issues/33579
- Issue #26412, Spread operator fails for object type generics: https://github.com/microsoft/TypeScript/issues/26412

Implementation, this checkout. All line numbers in `tsc/internal/checker/checker.go`
unless named otherwise:
- `13588` `getSpreadType`; `13622`-`13638` the generic branch returning an intersection; `13640`-`13694` the sound concrete algorithm; `13663`-`13684` the optional-property union rule
- `13402` `checkSpreadPropOverrides`, the TS2783 diagnostic; `13712` `getUnionIndexInfos`; `13781` `isSpreadableProperty`, drops methods and accessors; `13786` `getSpreadSymbol`, strips `readonly`; `25260` `isGenericObjectType`
- `18110` `getRestType`; `18131`-`18145` its correct generic branch, using `Omit`
- `internal/checker/jsx.go:770`, `778`, `794`, `851` — the JSX attribute spread path
- `internal/bundled/libs/lib.es2015.core.d.ts:284`, `293`, `303`, `311` — `Object.assign`

Other systems:
- Flow, Objects: https://flow.org/en/docs/types/objects/
- Flow, Spreads: Common Errors & Fixes, v0.111: https://medium.com/flow-type/spreads-common-errors-fixes-9701012e9d58
- Flow, Coming Soon: Changes to Object Spreads: https://medium.com/flow-type/coming-soon-changes-to-object-spreads-73204aef84e1
- Flow issue #8448, Flow is too restrictive about spreading objects: https://github.com/facebook/flow/issues/8448
- Flow issue #3608, Spread breaks exact object types: https://github.com/facebook/flow/issues/3608
- PureScript `Record`: https://pursuit.purescript.org/packages/purescript-record/4.0.0/docs/Record
- zod, Defining schemas: https://zod.dev/api

Prior work in this repository:
- `.workplace/docs/ts-features-soundness.md` — F80 object spread and rest, F10 excess property checks, F84 `exactOptionalPropertyTypes`, F88 `Object.assign` and `Object.keys`

Probe files, 44 in total, in
`/tmp/claude-2020/-home-me-workplace-davesnx-typescript-mode-sound/28ed5a66-1169-4020-b407-317eee72d53a/scratchpad/spread/`.
`p*.ts` are typecheck probes. The six runtime probes: `rt01` method dropped,
`rt02` `never` value reached, `rt03` defaults merge, `rt04` index signature
laundered, `rt05` issue #50559, `rt06` call signature dropped.
