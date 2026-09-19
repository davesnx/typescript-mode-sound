# A sound TypeScript mode

If TypeScript says a value is a `string`, calling a function shouldn't silently turn
it into a number. Even with strict mode, that can happen through another reference
to the same object.

The sound mode adds stronger checks to the existing compiler. It keeps structural
typing and ordinary JavaScript output. Code that the compiler cannot prove safe
needs a different implementation, more type information, or an explicit unchecked
operation.

## What sound means here

**A value must match its static type when you use it.** Changing an object through
one reference must preserve the types of its other references.

That promise depends on external code following its declared types and mutation
rules. A `.d.ts` file is an assumption about an implementation, not proof of it.
The compiler must list those assumptions. It cannot identify the cause of a
runtime failure merely by listing them.

Sound code can still throw, loop forever, run out of memory, or compute the wrong
answer. This proposal doesn't add checked exceptions, nominal types by default,
or automatic runtime checks. Authors can write explicit validation functions.

## Reading the examples

`// reject` and `// accept` describe the **proposed mode**, not what the current
prototype implements. Examples are independent unless they use these shared types:

```ts
type Animal = { name: string };
type Dog = Animal & { bark(): void };
```

### S1. Make unchecked operations explicit

An assertion must not turn an unknown value into a known type without checking it.

```ts
function readName(raw: unknown): string {
  return raw as string; // reject: nothing checked raw
}

function readNameChecked(raw: unknown): string {
  if (typeof raw !== "string") throw new TypeError("Expected a name");
  return raw; // accept
}
```

Apply this to `any`, unchecked downcasts, non-null `!`, and ambient declarations.
Safe widening and `as const` remain useful. Suppressing an error must not count as
passing the sound checker.

Unchecked code needs a named, recorded boundary. Its syntax is undecided. The
compiler must resolve the actual declaration, not recognize a special function
name that someone can shadow. Trusting a library doesn't allow passing it a
callback or writable reference with an incompatible type.

### S2. Check type predicates

`x is number` makes two claims: true means number, and false means not a number.

```ts
function isSmallNumber(x: unknown): x is number {
  return typeof x === "number" && x < 10; // reject
}

function isNumber(x: unknown): x is number {
  return typeof x === "number"; // accept
}
```

`isSmallNumber(20)` returns false. A caller must not conclude that `20` isn't a
number. Keep this function boolean-valued, or give it a one-sided predicate that
narrows only on true. Syntax for one-sided predicates is still open.

An `asserts` function must establish its claim whenever it returns normally.
Checking that a property exists doesn't prove that it is a function. Checks on
mutable properties must also survive the mutations described in S6.

[Unchecked predicates][predicates]

### S3. Make writable types invariant

Two references to one array must agree on what can be written into it.

```ts
const dogs: Dog[] = [];
const animals: Animal[] = dogs; // reject
animals.push({ name: "Nemo" }); // would put a fish in dogs

const view: readonly Animal[] = dogs; // accept: cannot push through view
```

Apply invariance to writable fields, arrays, tuples, and fields holding functions.
Function subtyping alone doesn't make a replaceable callback field safe.

A new literal can be built at its expected type. A new wrapper around an existing
array doesn't make the array new. Capturing the object in a closure can create
another reference too.

Inheritance and `implements` must preserve these rules. A derived type cannot
remove a base type's write permission and still stand in for that base type.

[Mutable covariance][mutation]

### S4. Check methods like functions

Method syntax must not permit a narrower parameter than the caller expects.

```ts
type Handler = { handle(animal: Animal): void };

const handler: Handler = {
  handle(dog: Dog) { // reject: the caller may pass any Animal
    dog.bark();
  },
};
```

A replacement must accept every argument the original type allows (contravariance)
and return only values its return type allows (covariance). Apply this to methods,
constructors, and callbacks too. Writable method fields also follow S3. Whether
methods become readonly by default is undecided. Detached methods must still
require the `this` value they use.

Predicates need an extra check when assigned to another predicate type:

```ts
const isOne = (x: unknown): x is 1 => x === 1;
const isNumber: (x: unknown) => x is number = isOne; // reject
```

`isOne` is valid, but returns false for `2`. Widening its predicate would let a
caller incorrectly exclude every number. Preserve both branch guarantees.

Preserve mutation guarantees too. A function that changes shared state cannot
replace one promised not to change it. If a conversion loses that information,
the caller must assume mutation is possible.

[Strict method types][methods]

### S5. Enforce readonly in assignments

You shouldn't recover write permission by giving an object another type.

```ts
const view: { readonly name: string } = { name: "Ada" };
const editable: { name: string } = view; // reject
editable.name = "Grace";
```

Apply this through inheritance, mapped types, and generics. But readonly still
means "you cannot write through this reference." It doesn't mean no other
reference can change the object. Deep readonly doesn't establish that either.

[`enforceReadonly` proposal][readonly]

### S6. Forget narrowings after possible mutation

A check stops being useful if another operation changes the checked value.

```ts
function clear(person: { name?: string }) {
  delete person.name;
}

function greet(person: { name?: string }) {
  if (person.name !== undefined) {
    clear(person);
    person.name.toUpperCase(); // reject: clear deleted name
  }
}
```

Re-check after the call, or copy the string into a local constant before calling.
Copying a reference to the object doesn't solve it.

Track calls, closures, globals, retained references, callbacks, and `await`.
Getters and proxy traps can execute code during a property read. Two reads need
not return the same value.

An *effect* describes what a function may change or call. Unknown effects require
conservative checking. Verified effect information can keep valid narrowings;
a `pure` annotation alone is not proof.

[Control-flow analysis][effects]

### S7. Keep optional parameter information

A shorter function type can hide parameters rather than remove them.

```ts
const f = (n: number = 1) => n.toFixed();
const g: () => string = f;
const h: (s: string) => string = g; // reject: g hides f's number parameter
h("hello");

const safe: (s: string) => string = () => f(); // accept: passes no argument
```

Track the arguments the implementation can receive, including optional and rest
parameters. Distinguish a function that ignores extra arguments from a type that
hides them. Wrapping the call makes the difference explicit.

[Optional and extra parameters][arity]

### S8. Include missing array elements

Checked indexing must also cover iteration, destructuring, spread, and generic
helpers. An array can have holes even when its length is known.

```ts
const values = new Array<number>(1); // one hole

for (const value of values) {
  value.toFixed(); // reject: value can be undefined
  if (value !== undefined) value.toFixed(); // accept
}
```

Start with conservative read types. A dense-array type could avoid these checks,
but every operation on it would need to preserve the absence of holes.

[Sparse arrays][sparse] · [Checked indexed access][index-design]

### S9. Account for properties hidden by a type

A structural type usually means "at least these properties," not "only these."

```ts
const actual = { id: 1, name: 42 };
const visible: { id: number } = actual;

const result = { name: "Ada", ...visible };
result.name.toUpperCase(); // reject: the hidden name overwrites the string
```

Track possible extra properties, or require an exact type when the full key set
matters. More excess-property warnings alone won't do this. Reflection results
must also account for extra keys.

Not listing a property doesn't prove its absence when narrowing a union. Likewise,
matching a class's fields doesn't prove that `instanceof` will return true.

[Exact types][exact]

### S10. Type spread as an overwrite

Generic spread must follow JavaScript's shallow, left-to-right copy.

```ts
function replace<T extends { value: number }>(input: T): T {
  return { ...input, value: "hello" }; // reject: no longer T
}

const result = { ...{ value: 1 }, value: "hello" };
result.value.toUpperCase(); // accept: the result has a string
```

An overwrite isn't an intersection. The first function cannot promise `T`; the
second expression is valid and should not produce `never`.

Optional properties need both possibilities:

```ts
function withDefaults(options: { count?: number }) {
  return { count: 0, ...options }; // count is present and numeric
}

function withUndefined(options: { count?: number | undefined }) {
  return { count: 0, ...options }; // count can be explicitly undefined
}
```

An absent right-hand property keeps the left value. A present one replaces it,
including an explicit `undefined`. Unknown extra keys follow S9.

Copy own enumerable properties, including symbol keys and getter results. Do not
copy inherited or non-enumerable properties. Getter effects follow S6.
`Object.assign` also writes to its target, so S3 must protect existing references.

[Spread types][spread] · [Wrong generic return type][spread-return]

### S11. Check each overload's promise

Matching the combined return union is not enough.

```ts
function convert(value: number): number;
function convert(value: string): string;
function convert(value: number | string): number | string {
  return 42; // reject: convert("hello") promises a string
}
```

Returning `value` would satisfy both overloads. Check that relationship for every
overload, including overlapping ones. A value typed as `string` may contain a
special literal at runtime, so a broad overload must account for that literal's
result too. Declaration files need the same consistency check.

[Overload bodies][overload-body] · [Overlapping signatures][overload-overlap]

### S12. Don't guess when recursive checking gets stuck

Recursive comparisons must follow the same assignment rules as other comparisons,
regardless of check order.

```ts
type Chain<T> = {
  readonly value: T;
  readonly next: Chain<T> | null;
};

const numbers: Chain<number> = { value: 1, next: null };
const strings: Chain<string> = numbers; // reject
```

This small case is a required result, not a claim that TypeScript accepts it today.
The linked issue shows how more complex recursive types can depend on earlier
comparisons.

Use a sound recursive comparison or require an annotation. Check variance
annotations against the type's structure. File order, caching, and unrelated code
must not change the answer. If checking exceeds its time or memory limit, report
failure rather than assume compatibility or return `any`.

[Recursive variance and check order][recursion]

### S13. Preserve discriminated unions when writing

S3 and S6 combine here. The tag and payload must still describe the same variant.

```ts
type Value =
  | { kind: "number"; value: number }
  | { kind: "string"; value: string };

function update(input: Value) {
  input.value = 42; // reject: input might be the string variant

  if (input.kind === "number") {
    input.value = 42; // accept
  }
}
```

Narrow before writing, or replace the whole variant. Changing its tag and payload
in separate steps can expose an invalid intermediate state. Supporting that would
need a way to prove nobody can observe it; the initial mode doesn't assume one.

[Union writes][union-write]

### S14. Check generic reads and writes against the actual type

S3, S8, and generic checking combine here. `T[K]` means the caller's chosen property
type, not the wider constraint used inside the function.

```ts
type Answers = { yes: "yes"; [key: string]: string };

function answer<K extends string>(key: K): Answers[K] {
  return "no"; // reject: when K is "yes", the result must be "yes"
}

const answers: Answers = { yes: "yes" };
const key: string = "yes";
answers[key] = "no"; // reject: the index signature must not weaken yes
```

Check every possible type argument and every property a key could address. Include
missing values in reads where needed. Apply the rules through mapped types and
aliases too.

[Generic return types][generic-return] · [Index-signature writes][index-write]

### S15. Distinguish a copy from a shared array

S3–S6 combine here. Widening a new array can be safe when widening a shared one is
not.

```ts
function copyAnimals(dogs: readonly Dog[]): Animal[] {
  const copy: Animal[] = [];
  for (const dog of dogs) {
    if (dog !== undefined) copy.push(dog);
  }
  return copy; // accept: new array, built to hold Animal values
}

function shareAnimals(dogs: Dog[]): Animal[] {
  return dogs; // reject: the caller could push a fish into dogs
}
```

The first function checks for `undefined` and skips missing elements. The second
returns the same array, so a caller's writes would change `dogs` too.

To let a readonly collection widen safely while offering `copy(): T[]`, that
method must promise a new array. Ownership types could express who may write,
or we could use more restrictive library signatures. That choice is open.

A shallow copy only creates a new outer object. Nested objects and closures may
still be shared. Until the compiler can prove the required ownership, reject the
assignment.

[The readonly-copy problem][method-faq]

## How the compiler should apply this

Use one `sound` option in the existing Go checker. Keep structural typing and
local inference. Force strict checks, `noUncheckedIndexedAccess`, and
`exactOptionalPropertyTypes`; report conflicting settings.

Apply the rules to assignments, calls, returns, `satisfies`, inheritance, and
generics. Declaring the target in a `.d.ts` file must not weaken them. Existing
libraries will need compatible types and mutation descriptions.

Keep mode-dependent facts out of shared binder results. Cache keys and incremental
checks must include the mode, library definitions, and assumptions they depend on.
Errors should name the invalid operation and the type promise it breaks.

Build in steps:

1. Define the supported TypeScript subset and trusted libraries. Add paired tests.
2. Fix unchecked operations, writable variance, methods, and readonly together.
3. Add mutation-aware narrowing, predicate checks, argument checks, and element reads.
4. Add object-key tracking, spread, overloads, and generic indexed access.
5. Test combinations and real projects. Decide whether ownership types are needed.

Recursive checks apply throughout. These are development steps, not separate
soundness levels. Keep the implementation marked as partial until its supported
subset meets the full rules. There is no schedule or performance estimate yet.

## What would verify it

For every rule, keep a failing example, a safe alternative, and the expected
diagnostic. Use the existing paired sound-on/sound-off compiler tests. Where a
runtime mismatch is claimed, observe it in the baseline and reject it in sound
mode. Run accepted alternatives too; updating a snapshot isn't proof.

Test the interactions: readonly with writable aliases; generics with mutation;
callbacks with effects; overloads with widened inputs; optional fields with spread;
and copies with shared elements. Include arrays, tuples, mapped types, constructors,
detached methods, getters, proxies, and `await`.

Repeat tests with declaration-file targets, reordered files, warm caches, watch
mode, and incremental builds. Sound-off behavior should stay unchanged except
for the new option and help text. Resource limits must produce errors, not weaker
checking.

Measure checking time, peak memory, and diagnostics on fixed real projects before
setting budgets. Distinguish unsafe code, missing library information, safe code
the checker can't prove, and compiler bugs.

Before calling the mode sound, define its semantics and justify type preservation
across operations and mutation. These 15 points and their tests aren't a complete
proof. Initialization, declaration merging, enums, receiver binding, prototype
tests, reflection, and host APIs also need coverage before they are supported.

## Prototype status and open decisions

Source inspection on 2026-09-17, at `5c2f7abf17` plus uncommitted changes, found an
initial `--sound` experiment: forced strict flags, some method and array checks,
intersected union-write types, a generic-spread change, and bans on `as never` and
explicit `any` catches. It had seven paired compiler cases and option tests.

It still left declaration-file and constructor exemptions, concrete tuple gaps,
optional-spread gaps, ordinary assertions, non-null assertions, and other `any`
flows. Checked indexing was controlled separately. This was source inspection,
not a fresh test run; earlier test reports apply to their recorded versions.

Earlier plans disagree about some of these rules. This draft proposes stronger
declaration checks, no readonly-based assumption of immutability, invariant
inherited writes, and presence-aware spread. It keeps the recorded move away from
nominal/Hindley–Milner-first design. Another design iteration was in progress;
this draft doesn't replace it or authorize implementation work.

Still to decide:

- The syntax for unchecked code and one-sided predicates.
- The first supported standard-library and DOM definitions.
- Which effects can be inferred and which need declarations.
- Whether exact types and ownership need public syntax initially.
- Whether methods become readonly, and which operations require plain non-proxy objects.
- Time and memory budgets, and which prototype checks can be kept after verification.

## References

These are proposals and documented cases, not claims that upstream has shipped
the changes.

[predicates]: https://github.com/microsoft/TypeScript/issues/57436
[mutation]: https://github.com/microsoft/TypeScript/issues/51336
[methods]: https://github.com/microsoft/TypeScript/issues/57783
[readonly]: https://github.com/microsoft/TypeScript/pull/58296
[effects]: https://github.com/microsoft/TypeScript/issues/9998
[arity]: https://github.com/microsoft/TypeScript/issues/13043
[sparse]: https://github.com/microsoft/TypeScript/issues/42622
[index-design]: https://github.com/microsoft/TypeScript/pull/39560
[exact]: https://github.com/microsoft/TypeScript/issues/12936
[spread]: https://github.com/microsoft/TypeScript/issues/10727
[spread-return]: https://github.com/microsoft/TypeScript/issues/50559
[overload-body]: https://github.com/microsoft/TypeScript/issues/13225
[overload-overlap]: https://github.com/microsoft/TypeScript/issues/13235
[recursion]: https://github.com/microsoft/TypeScript/issues/44572
[union-write]: https://github.com/microsoft/TypeScript/issues/33911
[generic-return]: https://github.com/microsoft/TypeScript/issues/60700
[index-write]: https://github.com/microsoft/TypeScript/issues/60703
[method-faq]: https://github.com/microsoft/TypeScript/wiki/FAQ#why-method-bivariance
