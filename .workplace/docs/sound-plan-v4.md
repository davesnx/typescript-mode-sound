# A sound TypeScript mode (v4)

If TypeScript says a value is a `string`, calling a function shouldn't silently turn
it into a number. Even with strict mode, that can happen through another reference
to the same object.

The sound mode adds stronger checks to the existing compiler. It keeps structural
typing and ordinary JavaScript output. Code that the compiler cannot prove safe
needs a different implementation, more type information, or an explicit unchecked
operation.

This draft keeps the user's own design as its spine, in the user's own words,
structure, and numbering. `sound-plan-v3.md` (v3.10, 6,028 lines) is the evidence
appendix: every measured claim below cites its section by number, and is not copied
here. Under each numbered point, four short blocks state what is built or designed,
what is measured, what it costs, and what is decided or still open.

## What sound means here

**A value must match its static type when you use it.** Changing an object through
one reference must preserve the types of its other references.

That promise depends on external code following its declared types and mutation
rules. A `.d.ts` file is an assumption about an implementation, not proof of it.
The compiler must list those assumptions. It cannot identify the cause of a
runtime failure merely by listing them.

**Decision: a `.d.ts` file keeps its own, ordinary rules by default.** The full
statement, its two reducers, and the measured cost are under "How the compiler
should apply this."

Sound code can still throw, loop forever, run out of memory, or compute the wrong
answer. This proposal doesn't add checked exceptions, nominal types by default,
or automatic runtime checks. Authors can write explicit validation functions.

Typed exceptions stay out of this spine for the same reason: the forced strict
family already gives every catch variable type `unknown`, and only 13 of 285 catch
clauses across eleven measured projects annotate a variable at all today (cost
review §7). v3.10's own typed-exception design (§H) drops from a phase to an
appendix note; nothing here depends on it.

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

**Mechanism.** Built and shipped: bans on `any`→`unknown`, `never` as an assertion
target, and `!`/`!:` (v3.10 §D.1, §D.3, §D.4). The value-flow relation resolves
"the actual declaration" at a fixed set of call sites, never a special function
name or a mutable checker field, and re-checks an argument in a second pass once
an overload is chosen, because the checker otherwise reports on an argument only
once every candidate signature has already failed (§B.2). Trust tiers, the
`checked` marker (a version and ruleset hash stamped on a declaration's own
build, §A.2, §K.1 item 10), and an `inferred` tier for JavaScript/JSDoc files
decide which declarations already earn full checking (§A.2). Designed, not yet
built: the
assignable-only `as` restriction and the `catch`-variable carve-out (§D.2, Phase
2); `unsafeCast`'s provenance fix, so a shadowed name cannot launder an unchecked
value (§D.6).

**Decision.** A `.d.ts` target keeps ordinary rules by default (see "How the
compiler should apply this"). `UnsafeVariance<T>` (§D.12) counts as an S1-family
escape: counted, listed in the trust report, exactly like `unsafeCast`.

**Open.** The syntax for naming this boundary is undecided in both this design and
v3.10.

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

**Mechanism.** Designed only, tightened this round from matching a guard's
grammar shape to checking the narrowed type's own assignability (§D.7). Not
dogfooded; no spike has touched type guards.

**Open.** §D.7 checks only the true branch. It never checks the false branch, and
for a parameter typed `unknown` the false branch is not staticaly checkable by any
annotation-free mechanism: `unknown` has no members to narrow away, so a naive
symmetric check would also flag `isNumber` as unsafe, which it is not. One-sided
predicate syntax stays undecided in both designs; it is the only way to keep the
two-sided form for the common, sound case without either rejecting every
`unknown`-typed predicate or keeping today's unsound semantics.

**Decision.** None yet. Flagged together with S4's predicate-assignment case
below, which shares the same root cause.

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

**Mechanism.** Built and measured: array and tuple element identity, crash-safe
by construction — a nested identity question declines rather than mis-answers,
instead of recursing forever (R4, §B.2.2). Method contravariance and declaration-
site variance are computed once per declaration, not measured by a relation walk
(synvar, §B.2.1) — this is why S3/S4 are affordable at all; without it, method
contravariance alone costs hundreds of seconds on a real library. Mutable
property invariance ships through a freshness carrier that marks a memoised copy
of a type, never walk state, so the answer stays a pure function of the two types
compared (Increment 2, §B.3/§K.2). All three are selected per call site by the
value-flow relation, never by a mutable checker field (§B.2).

**Measured.** R1-R4 and synvar together stay within noise of the unchecked
baseline on all five original dogfood projects (§A.3). The freshness carrier costs
nothing measurable and removes 8 of a previous round's 11 false positives
(§K.2). `UnsafeVariance<T>` (§D.12, see S1) is the escape for a method-parameter
occurrence no redesign has reached yet.

**Decision.** The inheritance clause is already satisfied, at the value-flow
site, by property invariance: a derived `readonly x: Dog` is not assignable to a
base `x: Animal`, so the derived type cannot stand in for the base once a write is
attempted through it. This holds without changing the declaration-level rule —
§B.4's allowance for a subtype to narrow a mutable property to `readonly` governs
only whether the *declaration* is legal, and stays as it is.

**Open.** Same-type readonly recovery, with no narrowing involved, is a separate
hole; see S5.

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

**Mechanism.** Built and measured: method contravariance and the method-parameter
occurrence case (synvar, §B.2.1, §B.1 row 3). Designed, gated behind its own
measurement pass: detached-`this` enforcement (§G.1).

**Decision.** Methods stay non-writable under sound mode, closing the question
this rule leaves open (v3.10 appendix C7). Reasoning: a method is observed only by
being called, so a later call already re-checks whatever a reassignment could
introduce; the contravariant/covariant checking this rule already requires earns
a method its own exemption from invariance.

**Open.** No mechanism anywhere checks predicate-type widening (the
`isOne`/`isNumber` example above) or preserves a function's mutation guarantee
across a substitution. Both need the same true/false-branch machinery S2 needs;
neither is designed yet.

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

**Mechanism.** Property invariance (§K.2) requires an identical property type at
a value-flow site, but says nothing about a `readonly` source into a mutable
target of the *same* type. Confirmed directly: a `{readonly name: string}` value
still satisfies a `{name: string}`-typed target today, even with the freshness
carrier on.

**Decision.** Add a readonly-ness check: a `readonly` (or getter-only) source must
never satisfy a mutable target, regardless of whether the value types are
identical — in addition to, not instead of, the identity check property
invariance already runs. This is a one-line strengthening of §K.2's own rule, not
a new mechanism.

**Cost.** Not yet measured; no build implements the check yet.

**Open.** A text repair for this rule's own mechanism sentence is proposed; see
"Changes proposed to the user's design."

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

**Mechanism.** Designed, extensively witness-tested with runtime-verified
crashes, not yet dogfooded or built in any spike (§C.2). The rule is stricter than
this text asks for: it drops a mutable-property narrowing after *every* call, not
only a call provably able to reach the object.

**Open.** Whether an effect concept should relax that stricter default, as this
text's own "verified effect information can keep valid narrowings" allows, is
unmeasured — no dogfood round has run a project where the stricter rule's own
false-positive rate would matter.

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

**Mechanism.** New this round; no row in v3.10's own 171-row ledger named it
before. The gap: `g: () => string = f` (hiding a parameter that has a default) is
safe on its own; `h: (s: string) => string = g` (lengthening `g`'s type to accept
an argument it no longer promises) is the actual defect, because `g`'s real
arity is now invisible at that point.

**Decision.** Reject the lengthening assignment unless the source is a fresh
function literal the checker can see ignores the extra parameter — exactly this
rule's own text. Hiding a defaulted parameter alone stays legal.

**Measured.** 511 function-typed declaration sites across eleven projects; only
10 are initialised from a non-inline value, the only shape that can hide a
parameter. None of the 10 actually lengthens a type — every one matches arity or
gives the target *more* parameters than it needs, which is the safe direction.

**Cost.** 0 diagnostics on the corpus. The real cost is representation, not
diagnostics: the checker must carry an implementation's real arity beside its
declared arity, through inference, unions, and mapped types.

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

**Mechanism.** Built and measured: `new Array(n)`'s length-only overload is
retyped `(T | undefined)[]` in the Tier A lib overlay, marked fresh at
construction (§C.5, §D.5). `noUncheckedIndexedAccess` is shipped, unchanged since
v2 (§F.7).

**Measured.** A dogfood pass's own false-positive finding (FP-2) confirms the
retyping removes exactly the shape it targets, with no new cost.

**Open.** Destructuring, spread, and generic-helper coverage over a sparse array
were never separately run as acceptance programs. A text repair on how a "dense"
fact propagates is proposed; see "Changes proposed to the user's design."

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

**Mechanism.** No gate implements this today, in either design. Excess-property
checks (§E.4) and the spread algorithm (§E.1/§E.2) both work from a type's
*declared* key set, so neither can see a hidden property absent from that type —
structurally blind to this case, by the same design choice that makes width
subtyping useful at all.

**Measured.** A parse-only census over all eleven projects (906 files, 164,141
lines) finds 131 candidate spreads once fresh literals and fresh conditionals are
exempted; 102 are the `{key: value, ...opts}` shape, 29 are `{...defaults,
...opts}`. The Redux `{...state, x}` reducer idiom is exempt by construction — its
last operand is an explicit key.

**Cost.** 116 diagnostics estimated in a return, call-argument, or annotated
position (zod 68, hono 29, one monorepo 18, redux 1). zod alone holds 62 of the
68, and they are not one-line fixes: they build discriminated `ZodIssue` values,
so one `code` field of type `unknown` collapses the whole union at every
consumer.

**Decision.** Adopt with exactness, as a Phase 2 item, not before: fresh literals
and `as const` values are exact by construction; an exact *parameter* type
reaches an operand that is a parameter (51 of 131 candidates), but 67 of 131 last
operands are call results, which need an exact *return* type this design does not
yet name. Do not ship blind — measure again once the exactness mechanism is
built. With both reducers, the estimate falls from 131 to 80 candidates, 62 of
them zod's, unreachable by either reducer named so far.

**Open.** Exact-parameter and exact-return syntax are both undecided.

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

**Mechanism.** Built and shipped since Phase 1: the spread algorithm and its
`Object.assign` rule (§E.1, §E.2, §E.3).

**Measured.** Zero occurrences across 38,229 lines in the original five dogfood
projects; kept for correctness, not for a measured finding.

**Decision.** No change.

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

**Mechanism.** Designed: v3.10's own mitigation checks an implementation's
unified return type against the union of every overload's declared return type
(§F.8), which passes this rule's own `return 42` witness by construction — the
exact gap this rule's opening sentence names. Full per-branch checking is named a
permanent limit, citing Microsoft's own closed issue on the general case.

**Measured.** 70 overload sets across the corpus, 32 with an implementation in
sound-compiled source; 17 of those declare two or more distinct return types, so
a per-overload check can actually fail. 6 of the 17 cannot pass without
restructuring — one shared body serving several promises, with no per-overload
flow inside it.

**Decision.** Adopt the per-overload check for implementations. Defer the
declaration-side overlap check: 22 of 38 declaration-only overload sets with
distinct returns live entirely in a dependency, where a consumer cannot act on
the diagnostic — it belongs behind the same trust boundary as S1.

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

**Mechanism.** `TS2589` and `TS2859` already report failure today, unrelated to
sound mode — this half of the rule is satisfied without building anything.
Synvar's own variance computation is proven order-independent by a
least-fixed-point construction and a file-order permutation test (§A.3 Invariant
1, §B.2.1), a real, measured guarantee, but only for that one new mechanism.

**Measured.** Instrumented counts of every outermost comparison a recursion limit
answered inside: a co-recursion assumption ("these two types are already being
compared, assume related") fires on every one of five dogfood projects and all 45
monorepo packages, from 34 to 193 checks per project. A rarer, separate limit for
deeply-nested generic instantiations fires on 3 of the 5 projects and 3 of 45
packages, with no error node anywhere to name a diagnostic's own source line.

**Decision.** The co-recursion assumption is the reason this rule's own `Chain<T>`
example can be accepted at all — without it the comparison would never terminate
— so it stays, as standard, load-bearing infrastructure every recursive type
system needs, not as new guessing; the widest reading of this rule (treating the
co-recursion assumption itself as a forbidden guess) is rejected for the same
reason. The deeply-nested-generic cutoff is adopted as a reported failure, but
only together with an annotation escape, not alone: without the escape, 3 of 5
projects and 3 of 45 packages would newly fail with no source location to point
at, so the escape ships with the check, not after it.

**Open.** The general-purpose recursive-comparison cycle-breaker is the actual
subject of the linked issue; it stays open in both this design and v3.10, and
neither the hard limits above nor synvar's own guarantee closes it.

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

**Mechanism.** Built and shipped as one of the original seven gates: the
union-write gate writes its own intersection type onto the member symbol once, so
every relation sees the same answer with no per-call-site selection (§B.2, §B.7).

**Measured.** Confirmed true positives in dogfood, on both the shipped prototype
and the newest scratch build.

**Decision.** No change. Both this design and v3.10 stop at the same acknowledged
limit: neither protects against an observable invalid intermediate state between
two separate writes to tag and payload.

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

**Mechanism.** Both halves are missing today, and both are adopted as new rules.
For the return-position half (the first example above): §B.5 checks a generic
*write* against the caller's actual `T[K]`, through all four vectors, but never a
generic function's own `return` statement — the fix extends the same mechanism to
that fifth site. For the index-signature-write half (the second example): no
section addresses it anywhere; §B.5's own generic-receiver check is a different
shape (a constraint's declared type understating what one specific `T` holds),
not this one (a concrete, non-generic type, weakened by a widened key at the write
site).

**Decision.** Adopt both. The write-side check compares a bracket write not only
against the index signature's own declared value type, but against the union of
every named property's type the key's static type could select — the write-side
mirror of what §B.5 already does for reads.

**Open.** A text repair is proposed for the first example, which needs a
conditional return type to actually witness the rule as intended; see "Changes
proposed to the user's design."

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

**Mechanism.** The second-most measured mechanism in this whole design: a
freshness carrier carries freshness into a comparison as a marked copy of a type,
never as walk state, so the answer stays a pure function of the two types compared
(§B.3, §K.2). It answers exactly this rule's own split — a copy built at the
widening site is fresh at its own level; a shared array handed back unchanged is
not.

**Measured.** Costs nothing measurable across five projects and a 45-package
monorepo, and removes 8 diagnostics a fresh-literal exemption alone could not
reach (§K.2).

**Decision.** No change to the mechanism. The `copy(): T[]` promise this rule's
own closing paragraph asks for is answered by a verified `fresh` return marker,
kept to a closed, lib-declared list for the first release rather than new public
syntax — this design's own recommendation for the same open question.

**Open.** Whether ownership types are ever needed for a case the marker cannot
reach stays open; no evidence exists either way yet.

[The readonly-copy problem][method-faq]

## How the compiler should apply this

Use one `sound` option in the existing Go checker. Keep structural typing and
local inference. Force strict checks and `noUncheckedIndexedAccess`; report
conflicting settings.

**Force `exactOptionalPropertyTypes`, scoped to the target property's own
declaration, not blind.** Forcing it everywhere was tried: it produced 61 percent
of every diagnostic in the first dogfood pass, almost all against a
`.d.ts`-declared optional property no consumer can fix (§F.6). Scope the stricter
rule to a property whose own declaration is sound-compiled; a synthetic property
(a mapped-type member, a mapped tuple element, an object spread's generated
optional) is scoped by its own recorded origin declaration, symmetrically on both
the adding and the stripping side. Two options this design does not otherwise
name must specifically not be forced: `checkJs` and `skipLibCheck`, both measured
to cause real, unfixable damage on a real project when forced (§D.8).

Apply the rules to assignments, calls, returns, `satisfies`, inheritance, and
generics.

**Restated (the canonical statement; "Changes proposed" #1 has the exact text
to paste into the gist): declaring the target in a `.d.ts` file weakens the
rules by default, and this is named, not silent.** A `.d.ts` target keeps
standard, non-sound rules unless it earns them back by shipping a `checked` or
`attested` declaration, or a maintained overlay.

**Mechanism.** Two reducers keep this practical rather than absolute:
method-syntax bivariance stays for a `.d.ts`-declared method, and the
`exactOptionalPropertyTypes` scoping above stays keyed to a property's own
origin declaration, even where the rules elsewhere ignore the target's file.
Both are listed assumptions in the trust report, not silent exemptions.

**Measured.** Without the method reducer, `lib.es5.d.ts` fails its own
conformance check and every class decorator in the corpus fails, adding 1,075
diagnostics no consumer can fix (commander 339 of 341, preact 418 of 419). With
both reducers, the cost falls to 15 real diagnostics across eleven projects,
three of them library-mutability findings a maintainer can act on.

**Decision.** Existing libraries earn the unweakened rules back with compatible
types and mutation descriptions; a first, narrow slice already exists
(`Map`/`Set`/`Record` invariance and a short list of `Object.*` signature
fixes, §D.5, §B.6), not a rewrite of every loaded dependency.

Keep mode-dependent facts out of shared binder results. Cache keys and
incremental checks must include the mode, library definitions, and assumptions
they depend on — enforced through a fresh `--tsBuildInfoFile` requirement in the
harness, after a stale incremental fingerprint was found to mask a real
regression under three different designs at once. Errors should name the invalid
operation and the type promise it breaks; this design already writes one
dedicated message per invariance violation (§B.7).

**Incremental adoption for an existing, large codebase.** This design does not
otherwise say how a partially-typed codebase adopts sound mode.

**Mechanism.** Two pieces are needed together, not one: a declaration-tier
exclusion that protects the rest of a program from an excluded file's own
declarations, and a per-file report-site filter, modeled on Sorbet's
`# typed: false`, that additionally excludes an excluded file's own writers
from being reported (both §D.11). A monorepo built from project references
composes soundly on its own: a reference always resolves to a sibling's
*built* `.d.ts`, never its source, so one shared base config turns sound mode
on for a whole repository at once (§D.9).

**Measured.** Only the declaration-tier exclusion is built; it alone takes one
real project from 57 diagnostics to 27, not to green. Measurement found this
the single largest missing adoption lever.

**Cost.** A mechanical codemod (`x?: T` → `x?: T | undefined`) migrates a
library's own optional-property declarations at adoption time — a migration
tool, not a soundness rule — and is not free on a large library: it costs 2
extra diagnostics on one measured project (§F.6).

Build in steps:

1. Define the supported TypeScript subset and trusted libraries. Add paired
   tests. **Built**: the trust tiers and the paired sound-on/sound-off test
   mechanism.
2. Fix unchecked operations, writable variance, methods, and readonly
   together.

   **Mechanism note.** v3.10 ships writable variance and methods first, and
   defers unchecked operations (S1) and readonly-in-assignments (S5) until
   inference improvements land, because shipping the `as`-restriction ahead
   of them turns a fixable inference gap into permanent `unsafeCast` debt
   (§K.3 item 4). Built and measured so far: array/tuple/method/property
   invariance.
3. Add mutation-aware narrowing, predicate checks, argument checks, and element
   reads. **Designed**, mostly unbuilt, except the argument second-check pass,
   which is built.
4. Add object-key tracking, spread, overloads, and generic indexed access.
   **Partly built**: spread and `Object.assign` are shipped; per-overload
   implementation checks, S9's exactness escape, and the index-signature-write
   check are designed only.
5. Test combinations and real projects. Decide whether ownership types are
   needed. **Underway**: eleven projects and a 45-package monorepo measured so
   far, with no ownership-type need found; this design leans toward the `fresh`
   marker instead (S15).

Recursive checks apply throughout. These are development steps, not separate
soundness levels. Keep the implementation marked as partial until its supported
subset meets the full rules. There is no schedule or performance estimate yet.

**Mechanism note.** A performance budget exists even without a schedule: within
2x of the sound-off wall time and peak memory, with a floor below which a ratio
does not count at all, checked per package, never averaged
across a project (§A.3 Invariant 2, §J.9).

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

**Harness rules added this round, each found by a real failure, not chosen in
advance.** A crash and "errors found" can share one exit code, so a crash is
detected by matching a fatal-error pattern against stderr, never by the exit code
alone. A crashed run reports zero diagnostics, which a count-only harness reads as
a pass; discard it instead. Diff diagnostics keyed on file, line, column, and
code, never on a bare count. Report status per package and per configuration, not
only through one project-wide build command, which stops an entire graph at the
first crash and can disagree with the per-package result in both directions.
Always clear the output tree and every `.tsbuildinfo` file first: a warm, cached
build measured the same diagnostics under three different designs, because the
mode was not part of the cache's own key. Watch mode is not tested anywhere yet —
a real, named gap in verification, not closed by anything above.

Measure checking time, peak memory, and diagnostics on fixed real projects before
setting budgets. Distinguish unsafe code, missing library information, safe code
the checker can't prove, and compiler bugs. Measured, not merely planned: eleven
real projects and a 45-package monorepo, with one named, permanent performance
exception — a single test configuration whose own generic accumulation exceeds
the instantiation budget under any array-invariance rule tried — kept as a stated
cost, never folded into an average that would hide it.

Before calling the mode sound, define its semantics and justify type preservation
across operations and mutation. These 15 points and their tests aren't a complete
proof. Initialization, declaration merging, enums, receiver binding, prototype
tests, reflection, and host APIs also need coverage before they are supported.
Enums additionally need a carve-out for a bit-flags pattern, which is not an
ordinary enum member and would otherwise be flagged as one outside its own
declared set.

## Prototype status and open decisions

Source inspection on 2026-09-17, at `5c2f7abf17` plus uncommitted changes, found an
initial `--sound` experiment: forced strict flags, some method and array checks,
intersected union-write types, a generic-spread change, and bans on `as never` and
explicit `any` catches. It had seven paired compiler cases and option tests.

Since then, S3, S4, S8, S10, S13, and S15's own mechanisms moved from source
inspection to a real scratch build, measured against eleven real projects and a
45-package monorepo, not merely read. Nothing is committed; every number in this
draft comes from a scratch compiler under a scratchpad directory, repository
untouched.

It still left declaration-file and constructor exemptions, concrete tuple gaps,
optional-spread gaps, ordinary assertions, non-null assertions, and other `any`
flows. Checked indexing was controlled separately. This was source inspection,
not a fresh test run; earlier test reports apply to their recorded versions.

Earlier plans disagree about some of these rules. This draft proposes stronger
declaration checks, no readonly-based assumption of immutability, invariant
inherited writes, and presence-aware spread. It keeps the recorded move away from
nominal/Hindley–Milner-first design. Another design iteration was in progress;
this draft doesn't replace it or authorize implementation work.

Still to decide, and what has actually moved since this list was first written:

- The syntax for unchecked code and one-sided predicates. **Still open** in every
  design measured so far.
- The first supported standard-library and DOM definitions. **Answered**: a Tier
  A (`Array.isArray`, `new Array(n)`) and Tier B (named stdlib generics, a short
  `Object.*`/DOM list) overlay, built and measured.
- Which effects can be inferred and which need declarations. **Still open.** The
  built rule for S6 sidesteps the question by invalidating a narrowing on any
  call, rather than inferring an effect.
- Whether exact types and ownership need public syntax initially. **Leaning
  against, not yet decided.** The recommendation is a closed, lib-declared
  `fresh` return marker (S15) rather than public ownership syntax, and an
  exact-parameter/exact-return escape (S9) rather than a general exact-type
  system — both unmeasured against real authoring cost.
- Whether methods become readonly, and which operations require plain
  non-proxy objects. **Half answered.** Methods stay non-writable, with
  reasoning, above (S4). Plain-object requirements for reflective operations are
  not yet listed.
- Time and memory budgets, and which prototype checks can be kept after
  verification. **Answered**: within 2x of the sound-off wall time and peak
  memory, with an absolute floor below which a ratio does not count, checked per
  package.

## Changes proposed to the user's design, with evidence

Seven changes below: four to the design itself, three text repairs to specific
examples. Each block is text this draft's own changes are based on; paste any of
it into the gist as-is, or adapt the wording.

### 1. Restate the `.d.ts` sentence, in "How the compiler should apply this"

Replace "Declaring the target in a `.d.ts` file must not weaken them." with the
text below — the same fact now canonical under "How the compiler should apply
this":

> Declaring the target in a `.d.ts` file weakens the rules by default; this is
> named, not silent. Two reducers keep it practical: method-syntax bivariance
> stays for a `.d.ts`-declared method, and optional-property scoping stays keyed
> to a property's own origin declaration. Without the method reducer, the
> standard library fails its own conformance check and every class decorator in
> a real project fails; with both reducers, the measured cost falls from 1,075
> unfixable diagnostics to 15 real ones across eleven projects.

Evidence: cost review §1, §2; v3.10 §A.2, §B.2, §F.6.

### 2. Move S9 to Phase 2, with an exactness escape

Add, after S9's own paragraphs:

> Ship this after fresh literals, `as const`, and an exact parameter and return
> type all exist as an escape — not before. A parse-only census of eleven real
> projects finds 116 diagnostics this rule would add today (zod 68, hono 29, one
> monorepo 18, redux 1), most of them in one project's own discriminated-union
> construction, and most of them not reachable by an exact *parameter* type
> alone: 67 of 131 candidate spreads end in a call result, which needs an exact
> *return* type this design does not yet name. Measure again once that mechanism
> exists; do not ship blind.

Evidence: cost review §3.

### 3. Narrow S12 to what already works, and name what stays an assumption

Add, after S12's own paragraphs:

> Resource limits already report failure today, with no change needed. The
> recursive-comparison cycle-breaker that lets `Chain<T>` terminate at all is a
> second, different mechanism — a standing, load-bearing assumption, not a guess
> this rule forbids — and it stays. A separate, rarer cutoff for deeply-nested
> generic instantiations ships as a reported failure only together with an
> annotation escape, not alone: without the escape, it fails three of five
> measured projects, with no diagnostic able to name which line would need the
> annotation.

Evidence: cost review §6; soundness review, divergence (f).

### 4. Decide methods-readonly

Replace "Whether methods become readonly by default is undecided." with:

> Methods stay non-writable. A method is only ever observed by being called, so
> a later call already re-checks whatever a reassignment could introduce; the
> same contravariant/covariant checking this rule already requires earns a
> method its own exemption from invariance.

Evidence: v3.10 appendix C7; soundness review, item (i).

### 5. Text repair, S14's first example

Replace the `answer` function's return type with a conditional form, so the
example actually witnesses the rule:

```ts
function answer<K extends string>(key: K): K extends "yes" ? "yes" : string {
  return "no"; // reject: when K is "yes", the result must be "yes"
}
```

As written, `Answers[K]` for an unconstrained `K` resolves to `string` for every
`K`, and `"no"` satisfies that — the original example does not demonstrate a hole
a checker could close without the author writing a more precise signature.
Evidence: soundness review, "Unsound or incomplete in the user's design itself,"
item 1.

### 6. Text repair, S5's own mechanism sentence

Add, after "You shouldn't recover write permission by giving an object another
type.":

> A `readonly` (or getter-only) source must never satisfy a mutable target, even
> when the underlying value types are identical — a separate check from ordinary
> property-type invariance, not a special case of it.

Evidence: soundness review, divergence (a) and "Unsound or incomplete," item 2.

### 7. Text repair, S8's own density-propagation rule

Add, after "a dense-array type could avoid these checks":

> A dense fact propagates from a literal with no elisions, and from a lib method
> documented to build a new array from an already-dense source (`.map`, `.filter`
> on one). Every other array read stays `T | undefined`.

Evidence: soundness review, "Unsound or incomplete," item 3.

## References

These are proposals and documented cases, not claims that upstream has shipped
the changes. `sound-plan-v3.md` (v3.10) is the evidence appendix for every
measured claim in this document, section-referenced throughout, not copied here.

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
