# A sound TypeScript mode (v5)

If TypeScript says a value is a `string`, calling a function shouldn't silently turn
it into a number. Even with strict mode, that can happen through another reference
to the same object.

The sound mode adds stronger checks to the existing compiler. It keeps structural
typing and ordinary JavaScript output. Code that the compiler cannot prove safe
needs a different implementation, more type information, or an explicit unchecked
operation.

This draft keeps revision 2's own structure, numbering, and text as its spine.
`sound-plan-v3.md` (v3.10) and `sound-plan-v4.md` (v4.1) are the evidence appendix:
every measured claim below cites its section by number, and is not copied here.
Under each numbered point, labeled blocks state what is built or designed, what is
measured, what it costs, and what is decided or still open — v4.1's own blocks for
S1-S15, carried forward, plus new blocks for S16-S23 and for every paragraph
revision 2 added.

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

**Decision, reversing v4.1's own scope choice.** v4.1 dropped typed exceptions to
an appendix note because the forced strict family already gives every catch
variable type `unknown`, and only 13 of 285 catch clauses across eleven measured
projects annotated one at all (v4.1 front matter; cost review §7). Revision 2
reverses that, and its own version is stronger than v3.10 §H ever was: S16
requires a contract on every export, not only on a recursive function with no
clause. Adopted here with change, not as written — see S16's own blocks below.
The reversal is not free: it costs 4,136 mandatory annotations across eleven
projects before the library-contract slice exists (cost-v2 review §2.6), against
0 measured cost for dropping the feature entirely. Adopted anyway, because
inference-everywhere (not the mandatory-export form) recovers real value — 70
existing `as` casts on catch variables and 173 silently throwing exports — at a
cost near zero.

**Decision, on the runtime-profile concept.** Named only here, in the front
matter; no syntax, no default value, and no home anywhere in "How the compiler
should apply this" (soundness review §4). The stack-overflow hazard the front
matter itself warns about is real and confirmed (soundness review test 2: a
function declared to throw only a string literal still throws a real `RangeError`
at runtime). This document's own general principle already answers the missing
default: an unstated profile makes every throws type conservative about resource
errors, the same "unknown or an error, never never" rule stated two sentences
earlier. State that connection inside S16 directly; see S16's own blocks.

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

**Mechanism.** Built and shipped: bans on `any`→`unknown`, `never` as an assertion
target, and `!`/`!:` (v3.10 §D.1, §D.3, §D.4). The value-flow relation resolves
"the actual declaration" at a fixed set of call sites, never a special function
name or a mutable checker field, and re-checks an argument in a second pass once
an overload is chosen, because the checker otherwise reports on an argument only
once every candidate signature has already failed (§B.2). Trust tiers, the
`checked` marker (a version and ruleset hash stamped on a declaration's own
build, §A.2, §K.1 item 10), and an `inferred` tier for JavaScript/JSDoc files
decide which declarations already earn full checking (§A.2). Designed, not yet
built: the assignable-only `as` restriction and the `catch`-variable carve-out
(§D.2, Phase 2); `unsafeCast`'s provenance fix, so a shadowed name cannot launder
an unchecked value (§D.6).

**Mechanism (`JSON.parse`/response bodies).** Built and shipped: Tier A already
retypes `JSON.parse` and `Body.json()`/`Response.json()` to `unknown` (v3.10
§D.5, ledger 04 M10/M11).

**Decision.** A `.d.ts` target keeps ordinary rules by default (see "How the
compiler should apply this"). `UnsafeVariance<T>` (§D.12) counts as an S1-family
escape: counted, listed in the trust report, exactly like `unsafeCast`. The
"checked decoder or recorded external promise" language matches what a
`checked`-tier declaration already requires under §A.2; no new manifest entry
needed — confirm this reading with the user rather than assume it silently.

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

**Mechanism.** Designed only, tightened this round from matching a guard's
grammar shape to checking the narrowed type's own assignability (§D.7). Not
dogfooded; no spike has touched type guards.

**Decision.** One-sided predicate syntax moves from "undecided" to "proposed,
unmeasured," not to "closed" — `x is T else F` is adopted as a proposal here,
still with no mechanism built and no dogfood evidence anywhere.

**Open.** §D.7 checks only the true branch. It never checks the false branch, and
for a parameter typed `unknown` the false branch is not staticaly checkable by any
annotation-free mechanism: `unknown` has no members to narrow away, so a naive
symmetric check would also flag `isNumber` as unsafe, which it is not. Flagged
together with S4's predicate-assignment case below, which shares the same root
cause. The inferred-predicate paragraph (`isString`/`isShortString`) has no
existing mechanism; new design, matching PR #57465's own "explicit return
annotations are excluded from inference" scope note — confirm this proposal
doesn't silently widen what PR #57465 already shipped upstream.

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

**Mechanism (accessor divergence).** Designed, not yet built: **fold-in** §B.9
(ledger 01 C5/C6, Increment 2).

**Mechanism (tuple shape).** Designed, not yet built: **fold-in** §F.2/§F.9
(ledger 03 G21/G22). G22 is tagged "Phase 1'" in the appendix, v3.10's own
built-and-measured tier — **open, unverified by this draft:** confirm whether
the `sort`/`splice` rejection is already covered by the shipped tuple dispatch
fix before assuming this needs new work.

**Open.** Same-type readonly recovery, with no narrowing involved, is a separate
hole; see S5. No mechanism anywhere checks whether a library type predicate that
narrows an `unknown` value to `any[]` (for example, `Array.isArray`) erases a
`readonly` fact the value already carried (ledger 04 M16; see "Changes proposed"
#11). Whether B.4's own readonly-narrowing allowance collides with this rule's
inheritance clause has never been tested by an acceptance program either way.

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

**Mechanism.** Built and measured: method contravariance and the method-parameter
occurrence case (synvar, §B.2.1, §B.1 row 3). Designed, gated behind its own
measurement pass: detached-`this` enforcement (§G.1).

**Decision.** Methods stay non-writable under sound mode, closing the question
this rule leaves open (v3.10 appendix C7). Reasoning: a method is observed only by
being called, so a later call already re-checks whatever a reassignment could
introduce; the contravariant/covariant checking this rule already requires earns
a method its own exemption from invariance. This is the second round the user's
own text has left the question "undecided"; see "Changes proposed" #4.

**Mechanism (inner generic call-signature variance).** **Fold-in candidate**
§B.2.1 (synvar), per the coherence review's own Mapping B Finding 2. **Open:**
does synvar's declaration-site computation already reach call-signature
comparisons with inner generics, or does this need new design and a fresh spike,
matching the discipline every other synvar extension in this project got?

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

**Mechanism.** Property invariance (§K.2) requires an identical property type at
a value-flow site, but says nothing about a `readonly` source into a mutable
target of the *same* type. Confirmed directly: a `{readonly name: string}` value
still satisfies a `{name: string}`-typed target today, even with the freshness
carrier on.

**Decision.** Add a readonly-ness check: a `readonly` (or getter-only) source must
never satisfy a mutable target, regardless of whether the value types are
identical — in addition to, not instead of, the identity check property
invariance already runs. This is a one-line strengthening of §K.2's own rule, not
a new mechanism. This is a different question from the new inference paragraph
above (which matches #63666, readonly lost through nested generic inference, not
same-type readonly recovery) — both stay open, separately; neither is written
down anywhere in this revision's own text yet.

**Cost.** Not yet measured; no build implements either check yet.

**Open.** A text repair for the same-type-recovery mechanism sentence is
proposed; see "Changes proposed to the user's design" #5. The inference-preserves-
readonly paragraph matches a known open item (#63666); schedule it alongside S3's
freshness-carrier work, since both concern what a generic call is allowed to do
to a readonly fact.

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
false-positive rate would matter. A custom `Symbol.hasInstance` override needs the
same verification this section already requires of a two-sided predicate; see
"Changes proposed" #11 (ledger 02 N3).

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

**Mechanism.** Built and measured: `new Array(n)`'s length-only overload is
retyped `(T | undefined)[]` in the Tier A lib overlay, marked fresh at
construction (§C.5, §D.5). `noUncheckedIndexedAccess` is shipped, unchanged since
v2 (§F.7).

**Measured.** A dogfood pass's own false-positive finding (FP-2) confirms the
retyping removes exactly the shape it targets, with no new cost.

**Mechanism (dictionary key presence).** No fold-in exists. This is a sixth item
in the "real gap in v3.10" family alongside S7, S9, S11's generic half, and S14's
index-write half.

**Decision.** Design the presence-tracking mechanism the `Record<string,string>`→
`Record<"k",string>` example needs, then measure it with the same discipline
every other rule in this project got before shipping.

**Open.** Destructuring, spread, and generic-helper coverage over a sparse array
were never separately run as acceptance programs. A text repair on how a "dense"
fact propagates is proposed; see "Changes proposed to the user's design" #6.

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
them zod's, unreachable by either reducer named so far. Unchanged from revision 1
— this rule's text is byte-identical, and the underlying analysis still applies.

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

**Mechanism.** Built and shipped since Phase 1: the spread algorithm and its
`Object.assign` rule (§E.1, §E.2, §E.3).

**Measured.** Zero occurrences across 38,229 lines in the original five dogfood
projects; kept for correctness, not for a measured finding.

**Decision.** No change to the spread half.

**Mechanism (object rest).** **Fold-in candidate** §E.1/§E.2/§E.8: Section E's
own name and the "internal rest type" language already used elsewhere in this
project's cost review suggest rest is already modeled as spread's dual. **Open,
unverified by this draft:** confirm with a direct read of the full Section E text
whether object-rest exclusion (keeping `"a" | "b"` as one excluded key, not both)
is already built, before assuming new design work is needed.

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

**Mechanism (generic overload erasure).** No fold-in exists. Confirmed new from
GitHub issues #50050/#26631. This is a second, independent design task from the
non-generic half above, not an extension of §F.8 — §F.8 never touches generic
erasure at all.

**Open.** No cost data exists for the generic-erasure half; census it with the
same discipline the non-generic half already got.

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

**Mechanism (conditional distribution over dependent constraints).** No fold-in
exists. Confirmed new from GitHub issue #63708, a fix that merged upstream on
2026-09-16, after this project's own research closed.

**Decision.** Treat conditional distribution as a new design item, not folded
into the existing recursive-comparison machinery — it is a different mechanism
from the co-recursion assumption and the instantiation-depth cutoff.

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

**Open.** v4.1's own proposed repair for this example (rewriting the return type
with a conditional form) is **withdrawn this round**: tested directly, `const
bad: "yes" = answer("yes")` compiles clean and `answer("yes")` really returns
`"no"` at runtime — a genuine static/runtime mismatch at the call site, using the
signature exactly as written, no rewrite needed (soundness review §5, test 11).
The only worthwhile addition is a note that the mismatch is observed at a
literal call site, not inside the return statement itself. The index-signature-
write half stays open, still needing the "does this key collide with a known
specific key" tracking neither S9 nor S14 has designed yet.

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

**Mechanism.** Designed only; zero dogfood measurement anywhere, matches v3.10
§H.1-§H.3's own independently-converged design (Zig-style inference, Swift-style
covariant throws-polymorphism, an absorbing `unknown` default) almost exactly
(soundness review §3.1). **Fold-in:** §H.3 rule 6 already names a concrete v1
library slice (`DOMException`-typed DOM methods, `JSON.parse`/`stringify`,
`decodeURIComponent` family, `BigInt(string)`, `new URL(string)`); §H.4's own
`using`/`await using` rule (the disposal call is a same-scope throw site;
`SuppressedError`'s `.error`/`.suppressed` typed from the two throws types
already in hand) is absent from S16/S17 entirely and should be added verbatim
(soundness review gap 2; "Changes proposed" #11).

**Measured.** 580 throw statements, 287 catch clauses, 11 annotated (all
`unknown`/`any` — `TS1196` forbids anything narrower today), 70 `as` casts on a
catch variable across eleven projects (cost-v2 §2.1). 2,971 exported functions
and 1,165 exported callback/method types (cost-v2 §2.2): the literal rule text —
"require explicit contracts on exports and exported callback types" — makes
every one of those 4,136 a diagnostic. Of 73,698 call sites, 64.9 percent
resolve to a bundled lib or a dependency `.d.ts`; 1,688 of 3,006 exported
functions can only be written `throws unknown` on day one, because the
absorbing-`unknown` default this document's own front matter states applies
transitively through them (cost-v2 §2.3). The corpus needs 1,130 distinct
external signatures annotated (246 bundled-lib, 884 dependency) before S16 tells
anyone anything — smaller than v3.10 §H's own feared 4,262-signature surface,
because demand, not surface, sets the slice (cost-v2 §2.4). Higher-order library
calls are a smaller problem than feared: 826 calls with a callback to
`map`/`forEach`/`filter`/`reduce`/`sort`/`replace`, only 3 of those callbacks
throw; 301 Promise-chain callbacks, 7 throw.

**Cost.** 4,136 as written; 35 with the reducer below (cost-v2 §11). The value
on this corpus, either way, is 70 catch casts made checkable and 173 exported
functions that throw directly and say nothing about it today (cost-v2 §2.5).

**Decision 1.** Adopt with change, not as written: infer everywhere, and default
an unannotated export boundary to `throws unknown` instead of rejecting it. Do
not adopt the mandatory export-contract sentence; it is the one sentence
separating 4,136 from 35 (v12 decision 1; cost-v2 §2.6). Pair the inference-only
rule with the demand-driven library slice (246 + 884 signatures) shipping
*first*, not alongside — a checker that can track throws but has no external
contracts produces `throws unknown` everywhere (cost-v2 §10.2). State the
runtime-profile default inside S16 itself: an unstated profile makes every
throws type conservative about resource errors (front matter; this document's
own "unknown or an error, never never" principle, applied explicitly here per
soundness review §4). Add `using`/`await using` verbatim from v3.10 §H.4
(soundness review gap 2).

**Decision 2.** Point "a library declaration without an error contract means
`unknown`" at the existing five-tier trust architecture (§A.2) by name, rather
than restating it independently (coherence review, Mapping B Finding 1).

**Decision 3.** Fold error-type covariance ("a replacement may throw fewer
values, not more... through callbacks, overloads, constructors, and overrides")
into synvar (§B.2.1) as a new position, the thrown-value type, alongside the
parameter/return positions it already computes — or design a separate mechanism
if synvar's syntactic, declaration-site approach does not generalize to a throws
position without a new relation walk (coherence review, Mapping B Finding 2).
Open, not yet spiked either way.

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

**Mechanism.** Designed only, sketch-level; zero dogfood measurement (soundness
review §3.2). **Fold-in:** v3.10 §H.2's own `Promise<T, E=unknown>` toggle is the
narrower ancestor of this rule, already named "the riskiest single item in the
whole plan... interacts with declaration merging" before this expansion
(coherence review, Mapping A). S17 specifies combinator semantics, executor
rules, and partial-transfer tracking that §H.2 never attempted.

**Measured.** 4,487 async functions, 268 `new Promise` sites, 153 floating
Promises measured by the real type checker (0.8 per 1000 lines) — 125 native, 28
structural thenables. A first, name-based pass over-counted by nine times
(1,603), because it matched any method literally named `get`; only the
checker-based count is trustworthy (cost-v2 §1.3, §3.1). 773 Promise arguments
and 108 array-literal entries are what "reject unresolved transfers" would newly
reject; 112 Promises are stored in a local and never resolved in-file, of which
41 are hono's own `css` tagged-template idiom, safe in fact and needing the
ownership contract the rule defers (cost-v2 §3.2).

**Cost.** 1,171 as written; 237 with the locals-only reducer the rule already
states as its own initial scope (cost-v2 §3.4, §11).

**Decision.** Adopt with the locals-only scope the design already states — no
argument or storage transfers in the first release (v12 decision 2; cost-v2
§3.4). Cross-reference S3/S15 for a `Promise<T,E>[]` reference: it is exactly
the shared, writable container those rules already govern, and S17 never says
whether they apply to it — a second alias could push an unhandled-rejection
Promise into an array after the local "obligation satisfied" analysis already
ran (soundness review §3.2). Name the `Promise`-declaration-merging risk
explicitly, matching v3.10 §H.2's own classification, rather than silently
assuming a second type parameter on the language's most-used generic is free
(soundness review §3.2; v12 decision 2). `void p` still counts as unhandled,
confirmed correct: `void` discards an expression's value, not a pending
rejection (soundness review §3.2).

**Open.** S15 ("ownership types... that choice is open"), S17 ("an explicit
ownership/handling contract"), S18 ("a verified construction-safe contract"),
and S19 ("trusted augmentation contracts") all lean on one undefined primitive.
If it turns out infeasible, four rules lose their escape valve at once
(soundness review §3.2; v12 "one undefined primitive carries four rules"). One
attachment contract per framework surface (the four combinators,
`FastifyInstance`/`FastifyReply`, zx's `ProcessPromise`, hono's `css` and JSX
child) removes the 28 thenable and 41 `css` false positives (cost-v2 §3.4) — a
candidate minimal first form, not yet designed.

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

**Mechanism.** Designed only. The `this`-under-construction rule matches v3.10
§G.1/§G.2 (ledger 01 C3), generalized: §G.2's own fix is scoped to a subclass in
the same compilation; S18's "reject them when that cannot be shown" is stricter —
an exported base class with a virtual call in its constructor can never be shown
safe against an unknown downstream override (soundness review §3.3). The
closure/TDZ half has no stated algorithm: its one worked example is exactly the
shape of GitHub issue #13320, which TypeScript itself closed "Too Complex" for
the general case (soundness review §3.3, confirmed: the example crashes exactly
as claimed, test 5).

**Measured.** 24 of 28 `this`-escape findings are one idiom, `this.parse =
this.parse.bind(this)`, in zod's `ZodType` constructor, safe in fact (nothing
calls the bound function during construction) but rejected as written. 98
closures capture a later top-level binding; only 1 calls it early. Zero static
fields lack an initializer, zero nested `super()`, zero decorated derived
constructors exist in the corpus. 12 import-cycle groups span 50 files, the
largest a 17-file group in hono's own `jsx` directory (cost-v2 §4.1-§4.2).

**Cost.** 73 as written; 3 with the reducers (2 constructor virtual calls, 1
early call), plus the module-cycle item, which is unbounded by census alone
(cost-v2 §4.3, §11).

**Decision.** Adopt `this`-under-construction across all overrides — the
stricter, any-possible-override reading — re-budgeted against that stricter
version rather than §G.1/§G.2's narrower same-compilation scope (v12 decision 3;
soundness review §3.3). Adopt the static-ordering half as written; it costs
zero on this corpus. Scope the closure/TDZ rule to direct calls before
declaration in the same module scope; the general case (upstream #13320) is a
listed assumption, not a claim to have solved what TypeScript itself declined as
too complex (v12 decision 3; "Changes proposed" #9). State plainly that binding
a method to `this` in a constructor is a checked non-escaping helper, which the
design already permits in principle but the text does not clearly cover for
`.bind` — without this sentence, zod pays 24 diagnostics for a safe idiom
(cost-v2 §4.3). Module cycles are measure-first: 12 groups over 50 files, not
yet reducible to a bound (v12 decision 3). Decorated nested `super()` stays
rejected — the reported failure is loud (`Must call super constructor...`), not
silent, but a compiler should still not ship code that reliably throws
(soundness review §3.3).

**Open.** "Installed members" evidence for S19 shares this same
undefined-primitive risk; see S17's Open block.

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

**Mechanism.** Designed only, Phase 2, unchanged since v2. **Fold-in:** §G.7
(ledger 01 C13), M9 — close match, confirmed exactly by the design's own runtime
crash (soundness review §3.4, test 7).

**Measured.** The rule's own headline shape (interface merged into a class)
appears twice in 184,150 lines, both in preact. The real population is module
augmentation: 42 augmentations, of which 26+ are a type-level key registry (no
runtime member installed — a `Map`-backed `c.set()`/`c.get()` pattern already
covered by S8's key-presence question, not S19) and 8 are genuine runtime
decorations (`fastify.decorate()`), exactly the failure S19 describes and not
statically provable without modelling plugin registration order (cost-v2
§5.1-§5.2).

**Cost.** 72 as written; 12 with the reducer (cost-v2 §5.3, §11).

**Decision.** Adopt as written (v12 decision 4). State the trust-tier answer
from v3.10 §G.7 as the mechanism for "installed members" evidence — restrict
runtime augmentation to trusted ambient declarations, checker-side, because the
binder's per-file cache rules out a bind-time check — rather than leaving both
options in the rule's own text open (soundness review §3.4). Separate a
type-level registry interface from a runtime member install in the rule text
itself — the cost review's own recommendation, not something v12 decision 4
specifies: only the second needs installation evidence, and 26+ of the
corpus's 42 augmentations claim no runtime member at all (cost-v2 §5.3).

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

**Mechanism.** Designed only, Phase 2, report-only. Matches v3.10 §D.9's own M50
fix point for point — itself `arethetypeswrong`'s algorithm moved into the
compiler (soundness review §3.5). Reading the source issue (#50762) directly
confirms the coverage table's own caveat: the reporter never demonstrated an
actual runtime import failure and was "proven wrong in reality"; the issue
closed "Won't Fix."

**Measured.** 86 owned export entries across the corpus's own packages require
one `.d.ts` to describe both an ESM and a CJS branch; hono alone ships 76 of
them, in a package whose `"type"` is `"module"`, the `arethetypeswrong` "false
ESM" shape exactly. 450 further entries are recorded assumptions against
external packages. Whether any of the 86 actually mismatches could not be
determined — `dist/` is not built in this checkout (cost-v2 §6, §9 item 3).

**Cost.** 86 validation obligations as written; 0 diagnostics with the reducer,
86 recorded assumptions either way (cost-v2 §11).

**Decision.** Adopt as written, validated at publish time for owned packages (0
consumer diagnostics), with an assumption recorded for external packages,
matching the same double-resolution check M50 already does (v12 decision 4;
cost-v2 §6.3). Adopt the warning-not-error severity v3.10 §D.9 already decided
explicitly — S20's own text says only "a diagnostic," without picking one
(soundness review §3.5). Add the M51 correction (a `references` entry always
resolves to a sibling's built declaration, never source, at real measured cost
to route around) under "How the compiler should apply this," since S20's text
doesn't reach it (coherence review §5, S20 entry).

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

**Mechanism.** Designed. **Fold-in:** §I.1/§I.2 (numeric-range gap, `flags enum`
— ledger 03 G28), §I.3/M40 (reverse map). Independently convergent with v3.10's
own design, same precedent (Rust's `bitflags!`, C#'s `[Flags]`) (soundness
review §3.6).

**Measured.** The "reject" example is still open today, confirmed (`tsc
--strict` accepts `unchecked(n)`). The "accept" example is already true today,
for free, for a *literal* member — but a value that reaches the enum's own type
through an unchecked cast (`n as Color`) still silently keeps its false
membership claim, confirmed as the real, still-open gap (soundness review §3.6,
four-way test). Two corrections follow directly: issue #42080 (filed against
TypeScript 4.1) no longer reproduces for the literal-member case against this
project's own compiler; ledger 04 M40's own "does not apply" claim is imprecise
in the opposite direction — it does apply, just not to the cast-to-enum-type
case, which is the one that matters. 18 enums in the corpus, zero computed
members, zero reverse lookups, zero bitwise operations on a member (cost-v2
§7.1).

**Cost.** 17 as written (all false positives — a string literal equal to a
declared member of a completed string enum); 0 with the reducer. `Flags<E>`
answers zero measured demand: not one bitwise operation on an enum member
exists in 184,150 lines (v12 "Verified facts"; cost-v2 §7.2, §11).

**Decision.** Adopt enum-membership validation as written, plus the reducer
(accept a string literal equal to a declared member). Adopt `Flags<E>` as the
one bitflag mechanism — v3.10's own `flags enum` declaration-site syntax is
dropped in its favor — designed and unbuilt, on zero measured demand; build it
when a project asks (v12 decision 5; "Changes proposed" #10). Repair the
reverse-map text to name the cast-to-enum-type case explicitly, so a reader
does not conclude a merely-`Color`-typed value is automatically "known"
(soundness review §3.6). Carry the sequencing constraint v3.10 §I.1 already
names: the numeric-range gate and the bitflag carve-out must land together, or
the range gate breaks this very compiler's own `TypeFlags`/`ModifierFlags`/
`NodeFlags`/`ObjectFlags` bitflag fields (soundness review §3.6, coherence
review S21 entry).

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

**Mechanism.** Designed. No fold-in: v3.10's own M43 explicitly ruled numeric
refinements out of scope ("a correctness trap, not a type violation") — this is
a decided exclusion, now reopened, not an unbuilt gap (coherence review, Mapping
A).

**Measured.** Nothing runnable exists yet; the design's own reasoning was
checked instead. `-0` handling is correct (`Number.isInteger(-0)` is `true`; a
separate nonzero proof is right to require separately). The "widen unproved
results to `number`" default is sound and matches this document's own
absorbing-default principle. 1,050 arithmetic binary operators, 34 bitwise
operators, 22 existing validator calls (`isFinite`/`isNaN`/`isInteger`) that
would already establish these types — but zero sites arithmetic directly on a
parse result in TypeScript source (soundness review §3.7; cost-v2 §8).

**Cost.** 0, as written and with any reducer: refinements are opt-in intrinsic
types, and the corpus declares none (v12 "Verified facts"; cost-v2 §8.2, §11).

**Decision.** Adopt as written (v12 decision 4). Name a v1 library scope before
implementation starts — `Number.parseFloat`/`parseInt`, `Math.floor`/`ceil`/
`round`/`trunc`, and `.length` on arrays and strings are the obvious first
candidates, unlike S16 this has no existing precedent anywhere in v3.10 to
borrow (soundness review §3.7). Ship as opt-in, matching the design's own
"optional, not assumed" framing, not as a mandatory rule the current text's
silence could be read as implying (coherence review §5, S22 entry).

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

**Mechanism.** Designed. Genuinely new ground: v3.10's own M22 only ever aimed
at making an *untyped* proxy opaque (Tier A: `ProxyConstructor` retyped to
`unknown`); S23 asks for a verified contract for *typed* proxies across all trap
kinds, which nothing in v3.10 attempts (soundness review §3.8; coherence
review, Mapping A). The implementation shape is a Tier-A lib-overlay change,
reusing the existing two-tier mechanism (§D.5) rather than new checker
machinery.

**Measured.** The design's own example confirmed exactly (`TypeError:
proxy.run is not a function`). A harder case the text predicts but does not
itself work through: a fully transparent `new Proxy(box, {})` with no traps at
all still throws on a private-field method call, confirmed (soundness review
§3.8, test 10). 9 `new Proxy` sites total in 184,150 lines; read all 9: 4 true
positives, 2 already behind an explicit boundary the author wrote, 3 land in an
already-`any`-typed position (cost-v2 §9.1-§9.2).

**Cost.** 4 as written; 0 with the reducer the design already names (an
explicit unchecked trap boundary) (cost-v2 §9.2, §11).

**Decision.** Adopt as written (v12 decision 4). State the concrete
`ProxyConstructor` lib-overlay change as the implementation mechanism
(soundness review §3.8). Keep the explicit unchecked trap boundary available
permanently, not as a temporary step: zx's own `bus` mechanism and `$.sync` API
exist specifically to forward dynamically to a store chosen at call time, and
"prefer ordinary wrapper objects" would require redesigning zx's core for 2
sites (cost-v2 §9.2).

## How the compiler should apply this

Use one `sound` option in the existing Go checker. Keep structural typing and
local inference. Force strict checks, `noUncheckedIndexedAccess`, and
`exactOptionalPropertyTypes`; report conflicting settings.

**Force `exactOptionalPropertyTypes`, scoped to the target property's own
declaration, not blind.** Forcing it everywhere was tried: it produced 61
percent of every diagnostic in the first dogfood pass, almost all against a
`.d.ts`-declared optional property no consumer can fix (§F.6). Scope the
stricter rule to a property whose own declaration is sound-compiled; a
synthetic property (a mapped-type member, a mapped tuple element, an object
spread's generated optional) is scoped by its own recorded origin declaration,
symmetrically on both the adding and the stripping side. Two options this
design does not otherwise name must specifically not be forced: `checkJs` and
`skipLibCheck`, both measured to cause real, unfixable damage on a real
project when forced (§D.8).

Apply the rules to assignments, calls, returns, `satisfies`, inheritance, and
generics. Declaring the target in a `.d.ts` file must not weaken them. Existing
libraries will need compatible types and mutation descriptions.

**Restated (the canonical statement; "Changes proposed" #1 has the exact text
to paste into the document): declaring the target in a `.d.ts` file weakens the
rules by default, and this is named, not silent.** A `.d.ts` target keeps
standard, non-sound rules unless it earns them back by shipping a `checked` or
`attested` declaration, or a maintained overlay.

**Mechanism.** Two reducers keep this practical rather than absolute:
method-syntax bivariance stays for a `.d.ts`-declared method, and the
`exactOptionalPropertyTypes` scoping stated above stays keyed to a property's
own origin declaration, even where the rules elsewhere ignore the target's
file. Both are listed assumptions in the trust report, not silent exemptions.

**Measured.** Re-measured this round on a broader corpus (1,115 files, 184,150
lines, against the earlier review's 906/164,141): S1-S15's own total-to-green
is 1,878 without the reducers, 880 with them — unchanged from v4.1's own
figure, confirmed stable across the wider file set (v12 "Verified facts"). The
isolated `.d.ts`/method-bivariance mechanism, measured separately: without the
method reducer, `lib.es5.d.ts` fails its own conformance check and every class
decorator in the corpus fails, adding 1,075 diagnostics no consumer can fix
(commander 339 of 341, preact 418 of 419); with both reducers, that isolated
cost falls to 15 real diagnostics (v4.1; cost review §1, §2).

**The whole-plan headline, stated once rather than left for a reader to sum**:
revision 2, adopted in full as written, costs **7,437** total-to-green across
the eleven projects; with every reducer named in this document's own blocks,
**1,167**; v4.1's own baseline (S1-S15 only) is **880** (cost-v2 §11). The
S1-S15 share of every one of those three figures is measured, by a running
gate; the S16-S23 share is a census estimate, refined by reading, never a
diagnostic count (cost-v2 §13 item 1; see "What would verify it" below). With
reducers, the total is 880 + 287 = 1,167, a 33 percent increase over v4.1's own
baseline. As written, the total is 7,437, 8.5 times that baseline.

**Decision.** Existing libraries earn the unweakened rules back with compatible
types and mutation descriptions; a first, narrow slice already exists
(`Map`/`Set`/`Record` invariance and a short list of `Object.*` signature
fixes, §D.5, §B.6), not a rewrite of every loaded dependency. Revision 2's own
text still carries the unqualified sentence forward unchanged, with no
acknowledgment of either measurement (soundness review §5); the canonical
statement above is what should replace it — see "Changes proposed" #1.

Type relations cover values, writes, receivers, generic variables, and effects.
Flow analysis tracks mutation and initialization. The sound library supplies
error, Promise, tuple, enum, and numeric contracts. Resolver and emitter tests
cover runtime behavior that type relations alone cannot establish.

Keep mode-dependent facts out of shared binder results. Cache keys and incremental
checks must include the mode, library definitions, and assumptions they depend on.
Errors should name the invalid operation and the type promise it breaks.

**Mechanism note.** Enforced through a fresh `--tsBuildInfoFile` requirement in
the harness, after a stale incremental fingerprint was found to mask a real
regression under three different designs at once (§A.3 Invariant 1). This
design already writes one dedicated message per invariance violation (§B.7).

**Incremental adoption for an existing, large codebase.** This design does not
otherwise say how a partially-typed codebase adopts sound mode.

**Mechanism.** Two pieces are needed together, not one: a declaration-tier
exclusion that protects the rest of a program from an excluded file's own
declarations, and a per-file report-site filter, modeled on Sorbet's
`# typed: false`, that additionally excludes an excluded file's own writers
from being reported (both §D.11). A monorepo built from project references
composes soundly on its own: a reference always resolves to a sibling's
*built* `.d.ts`, never its source (§D.9's own M51 correction), so one shared
base config turns sound mode on for a whole repository at once — at a real,
measured cost to route around when a project needs the source instead (3.4x
wall / 4.1x RSS, §D.9).

**Measured.** Only the declaration-tier exclusion is built; it alone takes one
real project from 57 diagnostics to 27, not to green. Measurement found this
the single largest missing adoption lever.

**Cost.** A mechanical codemod (`x?: T` → `x?: T | undefined`) migrates a
library's own optional-property declarations at adoption time — a migration
tool, not a soundness rule — and is not free on a large library: it costs 2
extra diagnostics on one measured project (§F.6). S16-S23 will need their own
migration tooling (for example, adding `throws` clauses to existing exports);
nothing designs this yet (coherence review, Mapping B).

Build in steps:

1. Define the supported TypeScript subset and trusted libraries. Add paired
   tests. **Built**: the trust tiers and the paired sound-on/sound-off test
   mechanism.
2. Fix unchecked operations, writable variance, methods, and readonly together.

   **Mechanism note.** v3.10 ships writable variance and methods first, and
   defers unchecked operations (S1) and readonly-in-assignments (S5) until
   inference improvements land, because shipping the `as`-restriction ahead of
   them turns a fixable inference gap into permanent `unsafeCast` debt (§K.3
   item 4; v12 decision 7 keeps this sequencing). Built and measured so far:
   array/tuple/method/property invariance.
3. Add mutation and initialization analysis, predicate checks, and complete
   argument checks. **Designed**, mostly unbuilt, except the argument
   second-check pass, which is built. The closure/TDZ half of initialization
   analysis has no stated algorithm yet; see S18.
4. Add key-presence tracking, spread/rest, overloads, and generic constraints.
   **Partly built**: spread and `Object.assign` are shipped; key-presence
   tracking (S8), per-overload implementation checks (S11), and
   generic-constraint checks (S4, S11's generic half) are designed only.
5. Split into three, in order, not one step (v12 decision 7):
   1. **The demand-driven library-contract slice**: 246 bundled-lib signatures
      plus the first dependency tier (884 signatures for this corpus), each
      needing a clause even when it is `throws never`. Ships first — a
      checker that can track throws with no external contracts produces
      `throws unknown` everywhere and 4,136 empty annotation obligations (S16;
      cost-v2 §2.4, §10.2).
   2. **S16, typed throws**: inference everywhere, `throws unknown` as the
      unannotated-export default, `using`/`await using` added.
   3. **S17, Promise rejection contracts and handling obligations**:
      locals-only tracking first; transfers through arguments, storage, and
      modules deferred.
6. Split into independent items, not one step (v12 decision 7):
   1. **S20 alone**, shipping independently of everything else: a
      resolver/publish-time test over package metadata, touching no source
      at all.
   2. S21's enum-membership half.
   3. S22, checked numeric refinements.
   4. The decorator restriction and S23's Proxy rules.

   `Flags<E>` (S21's bitflag half) waits behind all four for zero measured
   demand.
7. Test combinations and real projects. Broaden ownership and effect inference
   only with evidence. **Underway** for S1-S15's eleven projects; zero of them
   measured against any S16-S23 rule yet (cost-v2 §13 item 1).

Recursive checks apply throughout. These are development steps, not separate
soundness levels. Keep the implementation marked as partial until its supported
subset meets the full rules. There is no schedule or performance estimate yet.

**Mechanism note.** A performance budget exists even without a schedule: within
2x of the sound-off wall time and peak memory, with a floor below which a ratio
does not count at all, checked per package, never averaged across a project
(§A.3 Invariant 2, §J.9) — restored to "Prototype status" below, since
revision 2 deleted the only open-question slot that used to hold it.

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

**Mechanism note, carried forward.** A crash and "errors found" can share one
exit code, so a crash is detected by matching a fatal-error pattern against
stderr, never by the exit code alone. A crashed run reports zero diagnostics,
which a count-only harness reads as a pass; discard it instead. Diff
diagnostics keyed on file, line, column, and code, never on a bare count.
Report status per package and per configuration, not only through one
project-wide build command, which stops an entire graph at the first crash and
can disagree with the per-package result in both directions. Always clear the
output tree and every `.tsbuildinfo` file first. The same discipline applies to
every new S16-S23 acceptance-test group above; none of them is exempt by being
new (coherence review §5). Watch mode is not tested anywhere yet — a real,
named gap in verification, not closed by anything above.

Repeat tests with declaration-file targets, reordered files, warm caches, watch
mode, and incremental builds. Sound-off behavior should stay unchanged except
for the new option and help text. Resource limits must produce errors, not weaker
checking.

Measure checking time, peak memory, and diagnostics on fixed real projects before
setting budgets. Distinguish unsafe code, missing library information, safe code
the checker can't prove, and compiler bugs.

**Measured, not merely planned, for S1-S15**: eleven real projects and a
45-package monorepo, with one named, permanent performance exception — a
single test configuration whose own generic accumulation exceeds the
instantiation budget under any array-invariance rule tried. **Zero of the
eleven projects have been measured against any S16-S23 rule** — every S16-S23
number above is a census population or a checker query, refined by reading,
never a diagnostic count from a running gate (cost-v2 §13 item 1). State this
difference plainly rather than let the S1-S15 measurement discipline imply the
same rigor already covers S16-S23.

Before calling the mode sound, define its semantics and justify type preservation
across operations, mutation, initialization, and error propagation. The rules and
their tests aren't a complete proof. Unsupported cases must be rejected or cross
a named boundary. Full source coverage below means a design response exists, not
that the compiler is finished or that all safe JavaScript programs are accepted.

## Coverage of the collected sources

These are the 69 main entries in the companion source collection, including
duplicates and already-merged work. A rule is a design response, not a passing
implementation test. Restricted cases are named explicitly; the three
supporting PRs and eleven Reddit discussions are not additional independent
bugs.

**The coverage table and v3.10's own 171-row ledger become one inventory, by
reference, not copied into this document's body** (v12 decision 9). Column
shape: `Source/Issue | Ledger ID(s) | Rule | v3.10 section | Build status |
Note`. Populating it in full is separate work from this draft; what follows is
what a fresh, direct check against both documents already found, stated so the
merge starts from a corrected baseline rather than repeating either document's
own stale claim.

**Two corrections to the coverage table's own text**, both confirmed by
running the actual compiler rather than reading the issue alone (coherence
review §4; soundness review §3.6, §6):

- **#42080** (reverse enum lookup under `noUncheckedIndexedAccess`) no longer
  reproduces for a *literal* enum member against this project's own compiler;
  TypeScript narrowed that case back to plain `string` after the issue was
  filed. The coverage table's response is still adequate for the case that
  *does* remain open — a value that reaches the enum's own type through an
  unchecked cast — but the supporting note needs to say so explicitly, not
  repeat the original, now-stale symptom.
- **Ledger 04 M40**'s own "`noUncheckedIndexedAccess` does not apply" claim is
  imprecise in the opposite direction: it does apply, for a general `number`
  index, but not for a value cast to the enum's own type — the actually
  dangerous, still-open case, and the one M40's own witness program uses.

**Two loose tags**, found by spot-checking the rule column against each
issue's actual text (coherence review §4): **#41016** is tagged S1 and S16;
only S16's own text supports the response ("retain unknown catches where no
narrower contract exists"), and S1 never mentions catch variables. **#17253**
is tagged S1 and S9; S9's own closing sentence runs the opposite direction
from what the response claims. Retag both to their single supported rule.

**17 of the 69 sources are new to the team**, at varying confidence: predicate
subtyping and one-sided predicates (#26981, #15048), inferred predicates and
generic `instanceof` introducing `any` (PR #57465, #17253), `instanceof`/
structural mismatch and TDZ via closure (#33481, #34975, #13320),
required-dictionary-key presence (#29698, #62796 — confirmed, drives S8's own
new paragraph), hidden optional/rest parameters (#13043, #58552, #62447),
generic overload comparison erased to `any` (#50050, #26631 — confirmed,
drives S11's own new paragraph), generic call-signature variance (#63677 —
confirmed, drives S4's own new paragraph), conditional distribution over
dependent constraints (#63708 — confirmed, a 2026-09-16 upstream fix, drives
S12's own new paragraph), and static-member definite initialization (#27899).

**More than 100 of v3.10's own 171 ledger rows have no source in the
collection.** Exact one-to-one matches exist for only 8-10 rows (C3, C13, M9,
M22, M40, M43, M50, N18, N19); even crediting a whole related cluster to one
topic generously, well over 100 rows stay uncredited. The reason is
structural, not a gap to close by searching harder: the ledger comes from the
team's own inspection of `lib.d.ts` and real-code dogfooding, which finds
things nobody would post to GitHub as a bug (`Object.assign`'s fourth overload
returning `any`; a computed-key object literal gaining an implicit index
signature); the 69-source collection comes from a top-down public search,
which finds well-known, previously-discussed holes and has no way to surface
an internal lib-typing detail. The collection's real value is the 17 new
sources above and independent confirmation for the roughly 40 it does overlap
with the ledger on; it should not try to "catch up" to the ledger's own
internal-lib-typing rows.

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
validate their feasibility, settle the proposed syntax, choose the first
library and runtime profiles, and measure checking cost.

**Still to decide, restored below — revision 2 deleted this list outright, and
with it the only open-question slot performance tracking had** (v12 decision
8; coherence review §1, "Prototype status"):

- The syntax for unchecked code and one-sided predicates. **Half moved.**
  One-sided predicates now have a proposed form (`x is T else F`, S2); still
  no mechanism, no dogfood evidence. The unchecked-code boundary syntax is
  still open in every design measured so far.
- The first supported standard-library and DOM definitions. **Answered**:
  v3.10's Tier A/B tables (§D.5), and now the demand-driven library-contract
  slice S16 needs first (246 bundled-lib signatures, 884 dependency
  signatures for this corpus).
- Which effects can be inferred and which need declarations. **Still open.**
  The built rule for S6 sidesteps the question by invalidating a narrowing on
  any call, rather than inferring an effect.
- Whether exact types and ownership need public syntax initially. **Leaning
  against, not yet decided.** A closed, lib-declared `fresh` return marker
  (S15) rather than public ownership syntax, and an exact-parameter/
  exact-return escape (S9) rather than a general exact-type system — both
  unmeasured against real authoring cost.
- Whether methods become readonly, and which operations require plain
  non-proxy objects. **Still undecided in this revision's own text (S4), for
  the second round in a row**, even though v3.10 has a decision with reasoning
  (appendix C7). Flag for the user to confirm or override.
- Time and memory budgets, and which prototype checks can be kept after
  verification. **Answered**: within 2x of the sound-off wall time and peak
  memory, with an absolute floor below which a ratio does not count, checked
  per package (v3.10 §A.3 Invariant 2). This slot did not exist in revision
  2's own structure until restored here.
- **The ownership/handling-contract primitive, named once.** S15, S17, S18,
  and S19 each lean on some notion of a checked, transferable ownership or
  installation contract, in different words, without committing to what it
  actually is (soundness review §3.2, "a structural observation, not specific
  to S17"; v12 "one undefined primitive carries four rules"). Its minimal
  first form, adequate for everything actually adopted this round: locals-only
  obligation tracking (S17), the verified `fresh` return marker (S15), and
  `checked`-tier contracts (S1, S16, S19) — a public, general contract type is
  not needed yet, because nothing adopted this round requires transferring the
  obligation across a boundary the trust tiers don't already cover.

General ownership inference, arbitrary decorators, and arbitrary typed proxies
remain restricted until their required proofs are available. These are
explicit rejection boundaries, not silent exceptions to the rules.

## Changes proposed to the user's design, with evidence

Twelve changes below: six carried forward from v4.1 (renumbered; a seventh,
S14's example repair, is withdrawn — see below), six new to this round. Each
block is text this draft's own analysis is based on; paste any of it into the
document as-is, or adapt the wording.

**Withdrawn: v4.1's own proposed repair to S14's `answer` example.** Tested
directly against the original, unmodified signature: `const bad: "yes" =
answer("yes")` compiles clean and `answer("yes")` really returns `"no"` at
runtime — a genuine static/runtime mismatch at the call site, with no rewrite
needed. v4.1's own soundness critique of the example was itself mistaken. See
S14's own Open block.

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

Add, after S12's own new paragraph on conditional distribution (citing #63708):

> Resource limits already report failure today, with no change needed. The
> recursive-comparison cycle-breaker that lets `Chain<T>` terminate at all is a
> second, different mechanism — a standing, load-bearing assumption, not a guess
> this rule forbids — and it stays. A separate, rarer cutoff for deeply-nested
> generic instantiations ships as a reported failure only together with an
> annotation escape, not alone: without the escape, it fails three of five
> measured projects, with no diagnostic able to name which line would need the
> annotation.

Evidence: cost review §6; soundness review, divergence (f); v12 decision 3 and
its own correction of a first-pass inversion.

### 4. Decide methods-readonly

Replace "Whether methods become readonly by default is undecided." with:

> Methods stay non-writable. A method is only ever observed by being called, so
> a later call already re-checks whatever a reassignment could introduce; the
> same contravariant/covariant checking this rule already requires earns a
> method its own exemption from invariance.

Evidence: v3.10 appendix C7; soundness review, item (i). Unapplied for a
second round in a row; restated in "Prototype status" above as well.

### 5. Text repair, S5's own mechanism sentence

Add, after "You shouldn't recover write permission by giving an object another
type.":

> A `readonly` (or getter-only) source must never satisfy a mutable target, even
> when the underlying value types are identical — a separate check from ordinary
> property-type invariance, not a special case of it.

Evidence: soundness review (revision 1), divergence (a). Distinct from the new
inference-preserves-readonly paragraph the user added, which answers #63666,
not this question.

### 6. Text repair, S8's own density-propagation rule

Add, after "a dense-array type could avoid these checks":

> A dense fact propagates from a literal with no elisions, and from a lib method
> documented to build a new array from an already-dense source (`.map`, `.filter`
> on one). Every other array read stays `T | undefined`.

Evidence: soundness review (revision 1), "Unsound or incomplete," item 3.
Distinct from the new dictionary-key-presence paragraph the user added, which
answers #29698/#62796, not density propagation.

### 7. S16: make the export contract optional, not mandatory

Replace "require explicit contracts on exports and exported callback types"
with:

> Default an unannotated export boundary to `throws unknown` rather than
> rejecting it. An explicit contract stays available and becomes informative
> once the demand-driven library slice (bundled-lib and first-tier dependency
> signatures) exists; it is not required before then.

Evidence: cost-v2 review §2.6 (4,136 → 35); v12 decision 1.

### 8. S17: defer transfers through storage, callbacks, and modules

Add, after S17's own "reject unresolved transfers" sentence:

> Ship the locals-only scope alone in the first release. Transfers through
> storage, callbacks, or modules are a later phase, not a rejected case now —
> the ownership/handling contract they need is not yet designed anywhere in
> this document.

Evidence: cost-v2 review §3.4 (1,171 → 237); v12 decision 2.

### 9. S18: scope the closure/TDZ rule explicitly

Add, after the closure/TDZ example in S18:

> Scope this rule to a direct call before declaration in the same module
> scope. The general case — a closure exported, passed to another module, or
> called much later — is the same problem GitHub issue #13320 already
> declined as too complex, and stays a listed assumption, not a claim to have
> solved it.

Evidence: soundness review §3.3 ("the weakest point in S16-S23"); v12
decision 3.

### 10. S21: defer `Flags<E>` until a project shows demand

Add, after the `Flags<E>` paragraphs in S21:

> Build this domain, its unsigned 32-bit carrier, and its checked flag helpers
> when a project's own corpus actually uses a bitwise operator on an enum
> member. Zero such uses were found across eleven measured projects and
> 184,150 lines at the time of this draft.

Evidence: cost-v2 review §7.2 (zero demand); v12 decision 5.

### 11. Add `using`, and two absent ledger findings

Three additions: one to S16, two as new sentences under S3 and S2.

> **Under S16, after the covariance paragraph:** `using` and `await using`
> join the throws set. A disposal call at scope exit — including exit by
> `throw` — is itself a same-scope throw site; `SuppressedError`'s `.error`
> and `.suppressed` are typed from the two throws types already in hand.

> **Under S3, after the tuple shape-mutation paragraphs:** A library type
> predicate that narrows an `unknown` value to `any[]` (for example,
> `Array.isArray`) must not erase a `readonly` fact the value already
> carried. The predicate narrows the element type; it does not relicense a
> write.

> **Under S2, after the inferred-predicate paragraph:** The same verification
> this section requires of an explicit `is`/`asserts` function applies to a
> custom `Symbol.hasInstance` override: a class claiming `instanceof`
> membership through its own trap needs the same proof a two-sided predicate
> needs, not an unchecked `true`.

Evidence: soundness review §3.1 gap 2 (`using`, reusing v3.10 §H.4 verbatim);
coherence review §6, "ledger holes absent from the 69-source collection"
(ledger 04 M16; ledger 02 N3); v12 decision 10.

### 12. Restore the deleted "Still to decide" list

Keep the paragraph beginning "This revision adds the previously missing
policies..." in full — both its sentences — and insert the list below between
it and the closing sentence on restricted rejection boundaries, which needs no
change:

> This revision adds the previously missing policies. The remaining work is to
> validate their feasibility, settle the proposed syntax, choose the first
> library and runtime profiles, and measure checking cost.
>
> Still to decide:
>
> - The syntax for unchecked code and one-sided predicates.
> - The first supported standard-library and DOM definitions.
> - Which effects can be inferred and which need declarations.
> - Whether exact types and ownership need public syntax initially.
> - Whether methods become readonly, and which operations require plain
>   non-proxy objects.
> - Time and memory budgets, and which prototype checks can be kept after
>   verification.
> - The ownership/handling-contract primitive S15, S17, S18, and S19 each lean
>   on, in different words, without committing to what it actually is. Its
>   minimal first form: locals-only obligation tracking, a verified return
>   marker, and checked-tier contracts — not a general public contract type,
>   until something adopted needs one.
>
> General ownership inference, arbitrary decorators, and arbitrary typed
> proxies remain restricted until their required proofs are available. These
> are explicit rejection boundaries, not silent exceptions to the rules.

This is the same list "Prototype status and open decisions" restores in full
above, with each item's own supporting evidence; paste the list only, or the
whole block, to match exactly.

Evidence: coherence review §1 ("Prototype status"), "Performance is no longer
tracked as an open question anywhere in the document"; v12 decision 8.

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
