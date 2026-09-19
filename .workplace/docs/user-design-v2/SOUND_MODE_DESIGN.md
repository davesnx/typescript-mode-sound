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
answer. This revision adds typed exceptions and error-handling checks, including
Promise rejections. It keeps structural typing and adds no automatic runtime
validation. Authors call explicit validators where needed.

The error contracts describe ordinary exceptions in the supported JavaScript
runtime. Examples assume sufficient stack and memory. A runtime profile must
either state that assumption or include catchable resource errors in its error
types. If the assumption fails, the guarantee does not cover that execution,
including catches; a stack overflow must not silently become a value in a narrow
catch type. Missing analysis produces `unknown` or an error, never `never`.

## Reading the examples

`// reject` and `// accept` describe the **proposed mode**, not what the current
prototype implements. Examples are independent unless they use these shared types:

```ts
type Animal = { name: string };
type Dog = Animal & { bark(): void };
```

Blocks marked `ts-proposal` contain new syntax or library types. They are design
examples, not programs accepted by current TypeScript. Every collected source has
a response in the coverage table below; that is a specification target, not a
claim that its implementation or proof is complete.
An example's `declare` supplies an external contract; a real build must record
that declaration as trusted or check its implementation.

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

The sound library returns `unknown` from `JSON.parse` and response-body parsing.
A generic request/response body type is accepted only with a checked decoder or
recorded external promise. Choosing `Response<User>` alone doesn't validate data.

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
number. Keep this function boolean-valued, or use a one-sided predicate. Proposed
`x is T else F` syntax gives each branch its own checked fact. `unknown` leaves
that branch unchanged: `x is T else unknown` narrows only on true, while
`x is unknown else F` narrows only on false. Intersect each fact with the original
input type; neither form invents the other branch's complement.

Retain inferred predicates, but infer them only after proving both branches:

```ts
const isString = (x: unknown) => typeof x === "string";
// infer x is string

const isShortString = (x: unknown) =>
  typeof x === "string" && x.length < 10;
// keep boolean: a long string also returns false
```

Start with one boolean return and no reassignment or unproved mutation of the
tested value. Check that a false return is impossible when the input is already
in the candidate type. Comparing with `Exclude<unknown, T>` is not that proof.
Inference failure keeps `boolean`; an unsupported explicit predicate is rejected.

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

Accessors have separate read and write types. A replacement getter must return a
compatible value; its setter must accept every value the target allows:

```ts
const narrow = {
  get value(): number { return 0; },
  set value(input: number) {},
};
const wide: {
  get value(): number;
  set value(input: number | string);
} = narrow; // reject: the setter doesn't accept strings
```

A setter can normalize or ignore its input, so an assignment doesn't establish
what a later getter returns. Check compound assignments using both contracts.

Tuples also need shape-preserving mutations, not only invariant element types:

```ts
const pair: [number, string] = [1, "a"];
pair[0] = 2;       // accept
pair.sort();       // reject: changes which type occupies each position
pair.splice(0, 1); // reject: removes a required position

const same: [number, number] = [2, 1];
same.sort();       // accept under the checked library's shape rule
```

Check resulting lengths and positions for optional and rest tuples too. A rest
tail may grow, but `pop` must not remove its required prefix. Include deletion,
`length` writes, borrowed methods, and reflection. Reject a mutation without a
proved shape rule; changing one variable's type doesn't repair its aliases.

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

Keep inner type parameters symbolic when comparing generic call signatures:

```ts
type Both<D> = <T>(x: T & D, y: T) => T & D;
const second: Both<unknown> = (x, y) => y;
const numeric: Both<number> = second; // reject: y need not be numeric
```

`D` appears in both input and output, so `Both<D>` is invariant. Intersections and
inner generics must not erase those occurrences. Use structural comparison when
variance is unresolved, and reject if that comparison cannot establish safety.
The same function relation checks thrown-value types in S16.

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

Inference must not grant write permission to an existing reference:

```ts
function keep<T>(value: T): T { return value; }
const pair = [1, 2] as const;
const result = keep(keep(pair));
result[0] = 3; // reject: the tuple remains readonly
```

Preserve this through nested generic calls, conditional inference, and circular
constraints. Recheck final inferred arguments with the sound assignment rules.
Literal widening and removal of readonly are different operations. If inference
gets stuck, require an annotation; don't recover by making the value mutable.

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

An index signature constrains existing values; it doesn't prove a key exists:

```ts
const dictionary: Record<string, string> = {};
const required: Record<"k", string> = dictionary; // reject: k may be absent

const value = dictionary["k"];
if (typeof value === "string") {
  const copy: Record<"k", string> = { k: value }; // accept
}
```

Require separate presence evidence for each required key. Preserve it through
mapped types, aliases, inference, and variance shortcuts. Readonly doesn't create
missing keys. Checks on shared dictionaries can expire after deletion or mutation;
building a checked copy avoids that dependency.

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

Object rest uses the same copy rules, excluding the actual removed keys:

```ts
function removeId<T extends { id: number }>(input: T): T {
  const { id, ...rest } = input;
  return rest; // reject: required id is gone
}

const { id, ...rest } = { id: 1, label: "Ada" };
rest.label.toUpperCase(); // accept
```

Keep an unresolved rest result as an internal rest type. Do not equate it with `T`
or unrestricted `Omit<T, K>`: copying loses prototypes, call signatures, and
non-enumerable members. A removed key typed `"a" | "b"` removes one actual key,
not both. Preserve those alternatives, optional fields, hidden keys, symbol keys,
and getter effects. An index signature excluding a key needs a real exclusion
fact; `Exclude<string, "id">` cannot express it.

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

Generic overloads must not be compared by replacing their type parameters with
`any`:

```ts
function consume(value: string): void;
function consume<T extends number>(value: T): void;
function consume(value: string | number): void { value.toString(); }

const anything: (value: unknown) => void = consume; // reject: null isn't covered
```

For a generic target, treat its type parameters as fixed choices made by the
caller. The source must work for every permitted choice. A source generic can be
instantiated only while preserving its constraints and input/output relationships.
Initially require one compatible source signature per target signature; unsupported
joint coverage needs an explicit dispatch wrapper. Repeated identical declarations
must not remove obligations or change the result. Apply this to overrides too.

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

Conditional distribution must also preserve dependent constraints:

```ts
type Show<A, B extends A> = [A, B];
type Bad<A, B extends A> =
  A extends unknown ? Show<A, B> : never; // reject

type Good<A, B extends A> =
  A extends unknown ? B extends A ? Show<A, B> : never : never;
```

`B extends A` refers to the original `A`. It doesn't prove that `B` extends each
member after `A` distributes. Recheck applications in each branch. Do not silently
filter `B` or use a broad constraint as the result type. Cache with the branch's
constraint environment. Retain the upstream fix and regression for #63708.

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

### S16. Track thrown values and require handling or propagation

Add a thrown-value type to function signatures. Infer local functions; require
explicit contracts on exports and exported callback types. Check each body's
escaping errors against its declaration.

```ts-proposal
function positive(n: number): number throws "negative" {
  if (n < 0) throw "negative";
  return n;
}

function orZero(n: number): number throws never {
  try {
    return positive(n);
  } catch (error: "negative") {
    return 0;
  }
}

const cannotThrow: (n: number) => number throws never = positive; // reject
```

`throws never` means no ordinary escaping exception; `throws unknown` permits any
thrown value. A missing local annotation requests inference, not `never`.
Calls must be caught or included in the enclosing function's error type. The
entry-point host contract decides which errors may escape the program.

Catch variables receive the union of every error reaching that catch. An annotation
must contain the entire incoming type; it doesn't filter errors. Unknown external
errors remain `unknown`, so `catch (e: Error)` needs proof or a runtime guard.
Rethrows, failures inside a handler, and `finally` contribute their own errors.

Flow analysis carries normal, return, throw, break, and continue completions with
their mutation, initialization, and Promise-handling state. A normal `finally`
preserves the pending completion; a return or throw from `finally` replaces it.
Transfer a returned value's obligations only when the return actually leaves.
Mutations made before a throw remain visible in catch and finally paths.

Include implicit throws from supported operations, getter calls, iterator steps,
and evaluation of the thrown expression. Unmodelled operations contribute `unknown`
or are rejected. A library declaration without an error contract means `unknown`.
The library and runtime profile must state any resource-failure exclusions.

Error types are covariant: a replacement may throw fewer values, not more. Preserve
this through callbacks, overloads, constructors, and overrides. A helper can carry
the error type of its callback:

```ts-proposal
function invoke<T, E>(work: () => T throws E): T throws E {
  return work();
}
```

Infer finite recursive error unions where possible; otherwise require and verify
an annotation on the recursive group. A deferred callback's errors belong to its
host contract, not automatically to the call that registers it.

For editors, retain known error candidates alongside an unknown remainder. This
supports incomplete error documentation, but `KnownError | unknown` is still
`unknown` for checking and cannot justify an exhaustive catch.

### S17. Type Promise rejections and track who handles them

Use `Promise<T, E = unknown>` in the sound library. `T` describes fulfillment;
`E` describes rejection. A synchronous function can both throw while being called
and return a Promise that rejects later. Keep those channels separate.

```ts-proposal
declare function load(): Promise<string, "offline"> throws never;
declare function parse(text: string): number throws "invalid";

async function read(): Promise<number, "offline" | "invalid"> {
  return parse(await load());
}

read(); // reject: nobody handles or takes responsibility for the rejection
```

An async function puts escaping body errors, including awaited rejections, into
`E`. `await` returns `T` or throws `E`; evaluating its operand can also throw.
`return p` adopts p's rejection after the return, so a surrounding synchronous
catch cannot handle it. `return await p` can expose that rejection to the catch.

For supported native Promises:

| Operation | Rejection type of the result |
|---|---|
| `p.then(f)` | Original rejection, plus errors thrown or returned by `f`. |
| `p.catch(g)` | Errors thrown or returned by `g`; the original rejection is passed to `g`. |
| `p.then(f, g)` | Errors from either handler; `g` does not catch a new failure from `f`. |
| `p.finally(h)` | Original rejection, plus any failure from `h`. |

Use one resolution rule for executor `resolve`, `Promise.resolve`, async returns,
handler returns, and combinator inputs. It includes adopted fulfillment/rejection,
self-resolution's `TypeError`, and failures when reading or invoking `then`.
Hidden then properties follow S9; ordinary structural object types do not prove
non-thenability. Unknown protocols need conservative result and error types.
Respect first settlement; a sound over-approximation is allowed.

Executors are called immediately, route synchronous throws to the outer rejection,
and **ignore their return value**. A Promise returned from an executor retains its
own handling obligation. Reject unhandled returns from async or synchronous
executors, including through aliases and conversions to `void` callbacks.

`all` and `race` may reject with an input error. `any` rejects with a typed
`AggregateError<E>` when all inputs reject; the sound library exposes its errors
through a readonly property of type `readonly E[]`, not `any`. `allSettled` stores
ordinary input failures in result values. All four also account for iterator and
resolution failures. Empty `all` and `allSettled` fulfill with empty arrays,
empty `race` stays pending, and empty `any` rejects with `AggregateError<never>`.

A rejecting Promise must be awaited, returned with its rejection type, or given
to a checked handler. Every derived Promise has the same obligation. A `.catch`
whose handler can fail creates a new obligation. Neither `void p` nor an unused
variable handles it. Explicit unchecked detachment records the omission without
pretending to attach a runtime handler.

A cancelled return does not transfer responsibility:

```ts-proposal
function lose() {
  try { return load(); }
  finally { return undefined; } // reject: load's Promise was abandoned
}
```

Initially track this obligation through local variables and all control-flow paths.
Transfer through storage, callbacks, or modules needs an explicit ownership/handling
contract; reject unresolved transfers. Before an operation can yield to the host,
attach a handler or prove a handoff will attach one before that host's unhandled-
rejection checkpoint. Merely planning to await it later is insufficient. Returning
to an unchecked host does not transfer responsibility without a host contract.

Combinators take responsibility only for inputs whose rejection handlers are
attached. Iterator failure can leave later, already-created Promises unhandled.
Track partial transfer, or initially accept only checked collections and protocols
whose attachment behavior is proved. After successful attachment, losing inputs
of `race` and `any` do not retain duplicate obligations.

These rules need a checked Promise library, not only a new type parameter. Track
evidence of native construction and intrinsic operations separately from structural
`Promise<T, E>` compatibility. Mutation of methods, constructors, or prototypes
invalidates that evidence; aliases cannot restore it. Exported library contracts
must carry the evidence or record the equivalent assumption. The example's `load`
uses that contract.

Unknown thenables, subclasses, species constructors, or replaced methods can change
both fulfillment and failure behavior. Keep them at an explicit boundary or use
conservative types. Calling an unknown `.catch` never discharges an obligation
merely because its return type looks like a Promise. This also prevents async or
synchronous Promise-returning callbacks from losing obligations through `void`.

### S18. Require initialization before observation

Track whether a binding, field, or receiver is ready separately from its declared
value type. A closure may capture a binding early; it may not read it early.

```ts
const read = () => value;
read(); // reject: value is not initialized
const value = "ready";
read(); // accept

class Settings {
  static label: string; // reject: no initialization on normal class completion
}
```

Check static fields and blocks in execution order. A `string | undefined` field
can deliberately remain partial. Calls from initializers must satisfy the captured
reads and callback requirements of their callees. Unknown code may call or retain
a supplied callback immediately; `async` is not proof of delayed execution.

Treat `this` as under construction until the most-derived instance is ready:

```ts
class Base {
  constructor() { this.show(); } // reject: may reach uninitialized derived state
  show() {}
}
class Derived extends Base {
  #text = "ready";
  override show() { console.log(this.#text); }
}
```

Passing, storing, or publishing a partially initialized receiver needs a verified
construction-safe contract. Widening it to a smaller type must not erase its state.
Allow direct initialization and checked non-escaping helpers. Open virtual calls
must establish the readiness requirements of every possible override; reject them
when that cannot be shown. A bound receiver alone is not necessarily ready.

Imports are live bindings, not proof that their values are initialized. Check
reads during module cycles, including reads through functions and accessors.
Support cycles without premature reads; reject unresolved initialization paths.
CommonJS partial exports and top-level `await` require their own evaluation rules.

Decorator and field-initializer emission must follow the runtime's ordering after
successful `super()`. Initially reject decorated derived constructors with nested
or conditional `super()` until their transforms are verified. Add source-to-runtime
tests for each supported target and decorator mode. Rejecting unrelated `any` in
a reported example would not repair an incorrect transform.

### S19. Require implementations for merged class members

Merging declarations adds obligations. It doesn't create runtime fields.

```ts
interface Person { name: string }
class Person {} // reject: construction doesn't establish the merged name field

new Person().name.toUpperCase();
```

Interface/interface merging can combine structural contracts. Interface/class
merging must be checked against actual class initialization or installed members.
A prototype method can satisfy an inherited method requirement, not an own-field
requirement. Getters carry read types and effects, not proof of stored values.

Runtime augmentation needs evidence of installation before use, including required
setup imports and own-property shadowing. It cannot validate earlier reads
retroactively. Start with explicit members or trusted augmentation contracts when
installation order cannot be proved. Class/namespace and module merging follow
the same rule. Repeated type declarations must not weaken overload checking.

### S20. Pair types with the selected runtime module

Resolve the runtime branch for the chosen host and then establish which declarations
describe it. Don't silently recover declarations from an unrelated fallback branch.

```json
{
  "exports": {
    ".": {
      "types": "./dist/index.d.ts",
      "import": "./dist/index.js",
      "require": "./dist/index.cjs"
    }
  }
}
```

Here `index.d.ts` must describe both runtime implementations. Validate that for
checked packages; record it as an assumption for external packages. Different
runtime interfaces need branch-specific declarations. Missing or unpaired types
are a diagnostic or an explicit untyped boundary, not permission to pick another
runtime condition.

Record the Node version, import/require mode, conditions, and selected target.
Invalidate checks when package metadata changes. Test resolver results against
the supported host. Custom loaders and deployment rewrites need separate contracts.
This addresses the resolution mismatch without claiming its source report proved
a runtime import failure.

### S21. Separate enum members from arbitrary numbers and flags

A closed enum contains its declared runtime values. A general number must be
validated before it can claim membership.

```ts
enum State { Idle = 0, Done = 1 }

function unchecked(n: number): State {
  return n; // reject
}
function checked(n: number): State | undefined {
  if (n === State.Idle || n === State.Done) return n;
  return undefined;
}

const name: string = State[State.Idle]; // accept for a completed, stable enum
```

Start with compiler-known member values; reject unresolved computed values for a
closed-enum contract. Keep general reverse lookups as `string | undefined`, but
prove presence for known emitted numeric members. Protect the relevant enum
properties from mutation before using that proof. Duplicate values share the last
written reverse name; string members and const enums do not create numeric reverse
entries. Ambient enums require a runtime contract, including version alignment.

Bitwise combinations need a separate proposed `Flags<E>` domain. Admit only
validated combinations of the enum's permitted bits, including zero. They are not
automatically enum members and may have no reverse name.

Use a specified unsigned 32-bit carrier and checked flag helpers. Normalize the
result of bitwise operations, mask complements, and respect JavaScript's shift-count
and signed-conversion rules. Ordinary `a | b` stays numeric without a proof.
Arbitrary-width bigint flags need a separate API; don't silently truncate them.

### S22. Add checked numeric refinements

`number` still includes `NaN`, infinities, fractions, and signed zero. Add intrinsic
refinements rather than changing that meaning: `NaN`, `NonNaN`, `Finite`, `Integer`,
`SafeInteger`, `Int32`, and `Uint32`. They describe subsets of JavaScript numbers,
not new runtime representations. `Float64` can name `number`; it is not a separate
fraction-only representation.

```ts-proposal
function add(a: SafeInteger, b: SafeInteger): SafeInteger {
  return a + b; // reject: the result may exceed the safe-integer range
}

function parseFinite(text: string): Finite | undefined {
  const n = Number.parseFloat(text);
  return Number.isFinite(n) ? n : undefined; // accept: checked refinement
}
```

Trusted or verified predicates such as `Number.isNaN`, `Number.isFinite`, and
`Number.isSafeInteger` establish these types. Apply S2 to both branches: a failed
integer test doesn't exclude numbers. `NaN === NaN` is false, so equality with
`NaN` is not a validator. Integer-valued refinements include `-0`; a separate
nonzero proof is needed where zero would be invalid.

Arithmetic must prove its result remains in the subset. Finite multiplication can
overflow; integer division can produce a fraction, infinity, or `NaN`; safe-integer
addition can become unsafe. Initially widen unproved results to `number` and require
validation. Bitwise results can use their specified 32-bit subsets, while recording
the lossy conversion. Parsing and external inputs remain broad until checked.

This supplies the numeric-safety request without calling `NaN: number` a type bug.
Checked helpers provide a useful first implementation; general range inference is
optional, not assumed.

### S23. Type proxies by what their traps expose

A target's type does not prove what a proxy returns.

```ts
const target = { run: () => "ready" };
const proxy = new Proxy(target, { get() { return 42; } });
proxy.run(); // reject: an arbitrary proxy doesn't inherit target's callable type
```

The sound library gives arbitrary proxies an opaque/unknown result. A typed proxy
requires a verified or trusted contract for exposed reads, accepted writes,
presence, deletion, descriptors, enumeration, calls, construction, and effects.
Unsupported traps stay unchecked explicitly; an assertion to `T` is not validation.

Writes must also preserve aliases to the target. A proxy exposing a numeric field
cannot forward numeric writes into a target field promised to be a function.
Hidden keys and getters follow S6, S9, and S14. Private-field methods require a
valid receiver: even a transparent proxy is not automatically its target.

Initially prefer ordinary wrapper objects with checked methods and accessors.
Forwarding or binding methods changes behavior and needs an explicit contract.
This is a deliberate restriction on typed Proxy use, not a claim to have inferred
arbitrary trap behavior.

## How the compiler should apply this

Use one `sound` option in the existing Go checker. Keep structural typing and
local inference. Force strict checks, `noUncheckedIndexedAccess`, and
`exactOptionalPropertyTypes`; report conflicting settings.

Apply the rules to assignments, calls, returns, `satisfies`, inheritance, and
generics. Declaring the target in a `.d.ts` file must not weaken them. Existing
libraries will need compatible types and mutation descriptions.

Type relations cover values, writes, receivers, generic variables, and effects.
Flow analysis tracks mutation and initialization. The sound library supplies
error, Promise, tuple, enum, and numeric contracts. Resolver and emitter tests
cover runtime behavior that type relations alone cannot establish.

Keep mode-dependent facts out of shared binder results. Cache keys and incremental
checks must include the mode, library definitions, and assumptions they depend on.
Errors should name the invalid operation and the type promise it breaks.

Build in steps:

1. Define the supported TypeScript subset and trusted libraries. Add paired tests.
2. Fix unchecked operations, writable variance, methods, and readonly together.
3. Add mutation and initialization analysis, predicate checks, and complete argument checks.
4. Add key-presence tracking, spread/rest, overloads, and generic constraints.
5. Add typed throws, Promise rejection contracts, and handling obligations with the sound library.
6. Add enum/numeric refinements and runtime-backed declaration, resolver, decorator, and Proxy rules.
7. Test combinations and real projects. Broaden ownership and effect inference only with evidence.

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

Add checks for every new group: caught, propagated, and unknown throws; failing
handlers and Promise adoption; dropped derived Promises; construction escape and
module cycles; static blocks; decorated nested `super()` rejection; merged members
without implementations; Node export-condition fixtures; enum flags and reverse
entries; NaN/overflow refinements; and proxy traps that change exposed types.
Retain upstream regression cases for predicate inference and distributed constraints.

Repeat tests with declaration-file targets, reordered files, warm caches, watch
mode, and incremental builds. Sound-off behavior should stay unchanged except
for the new option and help text. Resource limits must produce errors, not weaker
checking.

Measure checking time, peak memory, and diagnostics on fixed real projects before
setting budgets. Distinguish unsafe code, missing library information, safe code
the checker can't prove, and compiler bugs.

Before calling the mode sound, define its semantics and justify type preservation
across operations, mutation, initialization, and error propagation. The rules and
their tests aren't a complete proof. Unsupported cases must be rejected or cross
a named boundary. Full source coverage below means a design response exists, not
that the compiler is finished or that all safe JavaScript programs are accepted.

## Coverage of the collected sources

These are the 69 main entries in the companion source collection, including
duplicates and already-merged work. A rule is a design response, not a passing
implementation test. Restricted cases are named explicitly; the three supporting
PRs and eleven Reddit discussions are not additional independent bugs.

| Source | Rule | Response |
|---|---|---|
| [#13219](https://github.com/microsoft/TypeScript/issues/13219) | S16 | Typed throws, inferred locals, checked exports and catch types. |
| [#23060](https://github.com/microsoft/TypeScript/issues/23060) | S16–S17 | Handle or declare errors; record deliberately unchecked handling. |
| [#56365](https://github.com/microsoft/TypeScript/issues/56365) | S16–S17 | Exception discussion addressed by the typed-error design. |
| [#57943](https://github.com/microsoft/TypeScript/issues/57943) | S16 | Known error candidates plus an unknown remainder for editors. |
| [#20024](https://github.com/microsoft/TypeScript/issues/20024) | S16 | Catch annotations must cover every incoming thrown value. |
| [#41016](https://github.com/microsoft/TypeScript/issues/41016) | S1, S16 | Retain unknown catches where no narrower contract exists. |
| [#39680](https://github.com/microsoft/TypeScript/issues/39680) | S17 | Promise rejection type and propagation through chains. |
| [#17440](https://github.com/microsoft/TypeScript/issues/17440) | S17 | Rejection callbacks receive E or unknown, not implicit any. |
| [#6283](https://github.com/microsoft/TypeScript/issues/6283) | S17 | Typed rejection parameter; unsafe annotations cannot narrow it. |
| [#26188](https://github.com/microsoft/TypeScript/issues/26188) | S1 | Unknown at unvalidated library-data boundaries. |
| [#60899](https://github.com/microsoft/TypeScript/issues/60899) | S1 | Sound library definitions selected by the sound option. |
| [#52777](https://github.com/microsoft/TypeScript/issues/52777) | S1 | Body generics require decoding or explicit external trust. |
| [#28586](https://github.com/microsoft/TypeScript/issues/28586) | S1 | Assertions cannot invent missing fields. |
| [#57436](https://github.com/microsoft/TypeScript/issues/57436) | S2 | Verify explicit predicates and assertion functions. |
| [#57676](https://github.com/microsoft/TypeScript/issues/57676) | S2 | Check both predicate branches against the input type. |
| [#26981](https://github.com/microsoft/TypeScript/issues/26981) | S4 | Predicate assignment preserves both branch claims. |
| [#15048](https://github.com/microsoft/TypeScript/issues/15048) | S2 | One-sided predicates add no false-branch exclusion. |
| [PR #57465](https://github.com/microsoft/TypeScript/pull/57465) | S2 | Retain predicate inference with verified branch guarantees. |
| [#17253](https://github.com/microsoft/TypeScript/issues/17253) | S1, S9 | Generic instanceof narrowing cannot introduce usable any. |
| [#51336](https://github.com/microsoft/TypeScript/issues/51336) | S3 | Invariant shared writable storage. |
| [#13347](https://github.com/microsoft/TypeScript/issues/13347) | S5 | Assignment cannot regain readonly write permission. |
| [PR #58296](https://github.com/microsoft/TypeScript/pull/58296) | S5 | Readonly checks through structural and mapped types. |
| [#57783](https://github.com/microsoft/TypeScript/issues/57783) | S4, S15 | Strict methods; copy contracts rather than bivariance. |
| [#33911](https://github.com/microsoft/TypeScript/issues/33911) | S13 | Writes preserve a valid discriminated-union member. |
| [#43462](https://github.com/microsoft/TypeScript/issues/43462) | S3 | Compare accessor read and write types independently. |
| [#40316](https://github.com/microsoft/TypeScript/issues/40316) | S3 | Tuple mutations must preserve lengths and positional types. |
| [#62482](https://github.com/microsoft/TypeScript/issues/62482) | S3–S4 | Inherited writes and polymorphic receivers keep their constraints. |
| [#9998](https://github.com/microsoft/TypeScript/issues/9998) | S6 | Invalidate facts after possible reachable mutation. |
| [#56899](https://github.com/microsoft/TypeScript/issues/56899) | S6 | Repeated getter reads are not assumed stable. |
| [#33481](https://github.com/microsoft/TypeScript/issues/33481) | S9 | Structural class shape does not prove instanceof membership. |
| [#34975](https://github.com/microsoft/TypeScript/issues/34975) | S9 | Hidden properties prevent false union-member exclusions. |
| [#13320](https://github.com/microsoft/TypeScript/issues/13320) | S18 | Calls satisfy captured-binding initialization requirements. |
| [PR #39560](https://github.com/microsoft/TypeScript/pull/39560) | S8 | Retain checked reads and extend them to all element access. |
| [#42622](https://github.com/microsoft/TypeScript/issues/42622) | S8 | Sparse iteration includes undefined. |
| [#29698](https://github.com/microsoft/TypeScript/issues/29698) | S8 | Required keys need independent presence evidence. |
| [#62796](https://github.com/microsoft/TypeScript/issues/62796) | S8 | Broad dictionaries cannot imply required finite keys. |
| [#12936](https://github.com/microsoft/TypeScript/issues/12936) | S9 | Track open shapes or require exact key information. |
| [#10727](https://github.com/microsoft/TypeScript/issues/10727) | S10 | Internal spread and rest types model copying and exclusion. |
| [#50559](https://github.com/microsoft/TypeScript/issues/50559) | S10 | An incompatible overwrite cannot preserve generic T. |
| [#9726](https://github.com/microsoft/TypeScript/issues/9726) | S10 | Copy only own enumerable members and getter results. |
| [#27273](https://github.com/microsoft/TypeScript/issues/27273) | S9–S10 | Preserve hidden keys and index constraints through copies. |
| [#38520](https://github.com/microsoft/TypeScript/issues/38520) | S9 | Reflection results include possible hidden property values. |
| [#13043](https://github.com/microsoft/TypeScript/issues/13043) | S7 | Preserve hidden optional-argument restrictions. |
| [#58552](https://github.com/microsoft/TypeScript/issues/58552) | S7 | Required arguments cannot become an empty rest call. |
| [#62447](https://github.com/microsoft/TypeScript/issues/62447) | S7 | Same rest-argument rule, including function unions. |
| [#13225](https://github.com/microsoft/TypeScript/issues/13225) | S11 | Each overload's input/output promise is checked. |
| [#13235](https://github.com/microsoft/TypeScript/issues/13235) | S11 | Overlapping overloads must agree on possible results. |
| [#50050](https://github.com/microsoft/TypeScript/issues/50050) | S11 | Generic overload comparisons do not erase parameters to any. |
| [#26631](https://github.com/microsoft/TypeScript/issues/26631) | S11 | Repeated declarations preserve universal generic obligations. |
| [#60700](https://github.com/microsoft/TypeScript/issues/60700) | S14 | Returns satisfy the caller's actual indexed type. |
| [#60703](https://github.com/microsoft/TypeScript/issues/60703) | S14 | Index signatures cannot weaken a known property's writes. |
| [#44572](https://github.com/microsoft/TypeScript/issues/44572) | S12 | Recursive compatibility is independent of check order. |
| [#63454](https://github.com/microsoft/TypeScript/issues/63454) | S12 | Unresolved recursive comparisons cannot accept incompatible leaves. |
| [#63677](https://github.com/microsoft/TypeScript/issues/63677) | S4 | Track outer variance through inner generic call signatures. |
| [#55733](https://github.com/microsoft/TypeScript/issues/55733) | S12, S14 | Unresolved conditional/indexed types cannot use a broad constraint as proof. |
| [#63666](https://github.com/microsoft/TypeScript/issues/63666) | S5 | Final inference preserves readonly under nested circular constraints. |
| [#63708](https://github.com/microsoft/TypeScript/issues/63708) | S12 | Retain the upstream fix; recheck distributed dependent constraints. |
| [#27899](https://github.com/microsoft/TypeScript/issues/27899) | S18 | Definite initialization includes static fields and blocks. |
| [#62917](https://github.com/microsoft/TypeScript/issues/62917) | S18 | Partially initialized this cannot escape as a ready instance. |
| [#56810](https://github.com/microsoft/TypeScript/issues/56810) | S18 | Virtual calls must establish derived/private readiness. |
| [#57212](https://github.com/microsoft/TypeScript/issues/57212) | S18 | Restrict unverified decorated super forms; verify supported emission. |
| [#7968](https://github.com/microsoft/TypeScript/issues/7968) | S4 | Preserve receiver requirements at calls and assignments. |
| [#44513](https://github.com/microsoft/TypeScript/issues/44513) | S4 | A receiver-using method cannot promise receiver-free use. |
| [#20846](https://github.com/microsoft/TypeScript/issues/20846) | S23 | Arbitrary proxies are opaque; typed traps need checked contracts. |
| [#48439](https://github.com/microsoft/TypeScript/issues/48439) | S19 | Merged runtime members need implementation and initialization. |
| [#50762](https://github.com/microsoft/TypeScript/issues/50762) | S20 | Declarations are paired with the selected runtime export. |
| [#26362](https://github.com/microsoft/TypeScript/issues/26362) | S21 | Validate enum membership; flag combinations use a separate domain. |
| [#42080](https://github.com/microsoft/TypeScript/issues/42080) | S21 | Prove reverse-key presence for completed stable numeric enums. |
| [#28682](https://github.com/microsoft/TypeScript/issues/28682) | S22 | Validated numeric refinements with conservative arithmetic results. |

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

This revision adds the previously missing policies. The remaining work is to
validate their feasibility, settle the proposed syntax, choose the first library
and runtime profiles, and measure checking cost. General ownership inference,
arbitrary decorators, and arbitrary typed proxies remain restricted until their
required proofs are available. These are explicit rejection boundaries, not
silent exceptions to the rules.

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
