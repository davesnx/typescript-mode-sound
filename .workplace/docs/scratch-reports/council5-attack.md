# Council round 5 — Adversary pass two, against sound-plan-v3.md v3.3

Scope: break v3.3 as written. Read-only against the repo; no git writes; no sub-agents.
Builds used: `scratchpad/varspike/tsgo-syn` (`SOUND_EXP=synvar,arrid,structfallback,recheckfailures`
unless noted) and `scratchpad/tsgo-sound` (shipped prototype). Witnesses under
`scratchpad/council5-attack/`. Runtime verification via
`node --experimental-strip-types`.

## Headline verdict

**v3.3 is not sound as literally written.** Two of its own normative rules — the
conditional-type occurrence rule in §B.2.1/§F.4, and the must-accept requirement for
`acc-producer` in §L program 76 — are themselves unsound, verified with compiling
programs that produce a real runtime `TypeError`/thrown-`Error`. Both are cheap to fix
because **the reference implementation the plan's own performance numbers were measured
against already ships the correct, different behavior**, gated behind an experimental
flag (`synvarcondskip`) that contradicts the plan's prose, or simply behind the plan's
own acceptance-suite entry being wrong. Fixing both is a text correction, not new
engineering. Two more holes were found in unimplemented Phase 2 design sections (G.1
detached-`this`, C.2 narrowing stability) that must be closed before those sections ship,
following the same discipline the document already applies to R3, freshness, and G.2.
No regression was found against any round-4 witness; the round-4 decorator fix was
independently reconfirmed working.

## 1. Regression table (round-4 witnesses vs. the synvar build)

Run with `SOUND_EXP=synvar,arrid,structfallback,recheckfailures` against `tsgo-syn`,
compared against each witness's documented expected verdict (ledger/council text).

| Witness | Expected | Got | Flip? |
|---|---|---|---|
| `store.ts` | reject | `TS2345` | no |
| `g3.ts` | reject | `TS2322` | no |
| `g3sub.ts`, `g3sub2.ts`, `g3sub3.ts` | reject | `TS2345` (all three) | no |
| `g3promise.ts` | reject | `TS2322` | no |
| `g4.ts` (`in`/`out` bypass) | reject | `TS2636` | no |
| `g5a.ts`, `g5b.ts` | reject | `TS2322` | no |
| `g5c.ts` (function-typed property) | reject (already) | `TS2322` | no |
| `direct` (plain method contravariance) | reject | `TS2322` | no |
| `r4-any.ts` | reject | `TS2322` | no |
| `r4-structid.ts`, `r4-alias.ts`, `r4-arrayctor.ts`, `r4-readonly-nested.ts`, `r4-unionorder.ts` | accept | clean (all five) | no |
| `t0.ts` (`fillWithCat`/`Dog[]→Animal[]`) | reject | `TS2345` | no |
| `decorator.ts` (round-4's own decorator census fix) | reject | `TS1238`/`TS1270` | **fixed, confirmed working** — clean under plain `tsc`, rejected under `--sound` |
| `acc-producer` (perf/w) | **MUST-ACCEPT per §L#76** | `TS2322` (rejected) | **yes — see §2.2, the acceptance requirement is the bug, not the tool** |
| `acc-callback`, `acc-same` | accept | clean | no |
| `a1–a4,a6–a12,a15,a19,a20,a22` (varspike/acc must-accept set) | accept | clean (all) | no |
| `a5,a13,a14,a16–a18,a23` (varspike/acc must-reject set) | reject | rejected (all, incl. `TS100071` sound-mode `never`-cast diagnostic on a17, which is D.3's own rule firing correctly, not noise) | no |
| `r4-tuple-crash.ts`/`r4-tuple-vs-array(-runtime).ts` under default flags | reject expected once item 9 ships | clean (item 9/`tuparr` not in default `SOUND_EXP`) | **not a regression** — expected, item 9 is off by default in this build |
| same, with `tuparr` added | reject | `TS2345` (both files) | correct once enabled |
| `guard-wrong.ts`, `asserts-throw.ts`, `narrow-gen.ts` (§D.7/§C.2's own motivating witnesses) | should eventually reject (D.7 tightening, C.2 redesign) | clean, on **both** `tsgo-syn` and `tsgo-sound` | not a regression — these mechanisms are not implemented in either available binary; flagged as still-open, not attacked further here since the design text (not an implementation) is what's testable |

No round-4 witness flipped the wrong way. Two witnesses I constructed to fill acceptance-suite
gaps (§4 below) also passed correctly once the right experimental flag is present.

## 2. Blockers: the plan's own text is unsound

### 2.1 §B.2.1/§F.4's conditional-type occurrence rule is unsound, and the reference
implementation already knows it

The synvar polarity table says: *"Conditional type | Branches unchanged; the check and
extends clauses are classification positions, not occurrences (Section F.4)."* This is
the literal text council5 was asked to attack "as written."

Witness (`condgate.ts`/`condgate2.ts`):

```ts
class Gate<T> {
  flag: T extends string ? true : false;
  constructor(f: T extends string ? true : false) { this.flag = f; }
}
const stringGate = new Gate<string>(true);
const widened: Gate<number> = stringGate;   // per §B.2.1/§F.4: T doesn't occur -> Independent -> accepted
function assertNever(x: never): never { throw new Error("unreachable, but reached: " + String(x)); }
if (widened.flag) { assertNever(widened.flag); }  // widened.flag is statically `false`/`never` here
```

`T` here occurs *only* in the check clause of a conditional type, never in a branch. Per
the table this is "not an occurrence," so `T`'s measured variance is `Independent`
(occurs nowhere), and `relateVariances` treats `Independent` as a fast-path that
skips structural comparison of the corresponding member entirely (confirmed from
`synCompose` in the spike's own source, `synvar.go:61-64`: `Independent`/`Bivariant`
returns `synSkip`, "this position constrains nothing").

Verified directly against `scratchpad/varspike/tsc/internal/checker/synvar.go:506-520`.
The implementation does **not** implement the plan's stated rule by default. Its own
comment:

> // A conditional type is not monotone in its check or extends type, so the
> // conservative reading of an occurrence there is invariant. synvarcondskip takes
> // plan §F.4's position instead...

The code defaults `checkPolarity := synInv` (invariant — the safe reading) and only
switches to the plan's stated "not an occurrence" behavior when the experimental flag
`synvarcondskip` is explicitly set — a flag **not included** in
`SOUND_EXP=synvar,arrid,structfallback,recheckfailures`, the configuration this round's
build (and, per `perf-variance.md`, the configuration behind every diagnostic-count and
performance number in §A.3) actually used.

Measured:

| Config | `condgate.ts` (assignment at line 7) | `condgate2.ts` runtime |
|---|---|---|
| default (`synvar,arrid,structfallback,recheckfailures`) | `TS2322`, correctly rejected | n/a, rejected at compile time |
| `synvarcondskip` added (matches §B.2.1/§F.4 text literally) | clean, **wrongly accepted** | `node --experimental-strip-types`: `Error: unreachable, but reached: true` |
| `--sound` off (today's plain TypeScript) | `TS2322`, rejected (for an unrelated, probe-based reason) | n/a |

So: (a) today's plain TypeScript already rejects this program; (b) the plan's own
performance/diagnostic-count claims in §A.3 were measured under the *safe* behavior, not
the behavior the document's own table describes; (c) implementing the table exactly as
written is a **regression from current TypeScript**, verified with a thrown error from
an exhaustiveness (`never`) violation — exactly the class of hole this whole project
exists to close.

**Severity: blocker.** **Cheapest fix:** this needs no new engineering at all — the safe
behavior is already the shipped default. Change the §B.2.1 table row to: *"Conditional
type | Branches unchanged; the check and extends clauses are occurrences at invariant
polarity (both directions) — a conditional type is not monotone in `T`, so any
appearance of `T` there must be treated conservatively"* and delete/forbid
`synvarcondskip` as a shipping configuration. Correspondingly narrow §F.4's claim:
"conditional types are always classified with the ordinary relation" is about relation
*selection* at classification sites (`extends` clauses actually being resolved), which is
a different question from synvar's *occurrence counting* for declaration-site variance —
conflating the two produced this table row. The document should say so explicitly, since
right now a reader has no way to know these are different questions with different
answers.

### 2.2 The plan's own must-accept program (`acc-producer`, §L#76) is itself unsound

§B.2.2 claims: *"synvar reads `all(): T[]` as a return type, an unchanged occurrence, and
correctly measures T covariant, so `acc-producer` itself is not R4's bug to fix, it is
exactly what the probe-to-synvar replacement was for."* §L program 76 lists
`acc-producer` among 15 witnesses that "MUST-ACCEPT... diff-identical diagnostics... is
the required check, not merely 'compiles.'"

Both claims are false, verified two ways.

**(a) The build does not accept it.** `perf/w/acc-producer.ts`
(`interface Producer<T>{get():T;all():T[]}`, `Producer<{name,bark()}>` widened to
`Producer<{name}>`) still produces `TS2322` under the exact `synvar` configuration this
round's build uses. Reading `synvar.go:453-455`: an array-typed element position is
*hard-coded* to `synInv` regardless of the polarity it's reached at
(`w.walkType(n.AsArrayTypeNode().ElementType, synInv)`), so `all(): T[]` forces `T`
invariant through the array-element rule *before* the return-position "unchanged" rule
ever gets a say — the prose describes a composition that the code, correctly, does not
perform.

**(b) The rejection is the correct answer; the document's claim is the actual bug.**
`Producer<T>` is an interface — nothing stops a real implementation from returning its
own live backing array by reference from `all()`. Verified with a runtime crash
(`producer-crash.ts`):

```ts
class DogProducer implements Producer<Dog> {
  private items: Dog[] = [new Dog()];
  all(): Dog[] { return this.items; }   // returns the live array, not a copy
}
const pd: Producer<Dog> = new DogProducer();
const pa: Producer<Animal> = pd;        // §L#76 says this MUST-ACCEPT
pa.all().push(new Cat());               // caller only ever saw Producer<Animal>
pd.all()[1].bark();                     // TypeError: pd.all(...)[1].bark is not a function
```

`node --experimental-strip-types producer-crash.ts` throws exactly that `TypeError`. A
method returning a mutable array hands the caller a write capability into whatever the
implementation actually returns, exactly the reasoning §B.1 already uses for mutable
*properties* — "producer-only, no write position anywhere" is false for any interface
whose return type is a mutable container, because holding a mutable-array reference is
itself a write position regardless of which member handed it out.

**Severity: blocker**, in the same sense program 69 is the document's own stated
"clearest self-check": *"a suite that still asserted the old verdict would silently
certify the unsound design."* Applied to `acc-producer`, the suite is currently asserting
the wrong verdict on itself right now, this round, not historically. **Cheapest fix:**
strike `acc-producer` from §L#76's must-accept set, correct §B.2.2's prose (delete the
covariant-return claim for array-returning methods; state instead that a mutable-array
*or mutable-tuple* return type is an invariant occurrence exactly like a mutable
property, with no special case for "producer-only"), and add `producer-crash.ts`'s shape
as a new must-reject regression witness documenting why. No implementation change is
needed — the shipped default is already correct.

## 3. Two Phase-2, design-only holes, found before they ship

Neither of these mechanisms is implemented in either available binary (`tsgo-syn`,
`tsgo-sound`); confirmed empirically by testing that neither built binary implements
narrowing-stability or detached-`this` at all today. These are attacks on the *text*,
verified at the JS-runtime level, in the same spirit as programs 64-68 ("not runnable,
mechanism unbuilt... follows directly from the plan's own stated rules").

### 3.1 §C.2's narrowing-stability rule trusts `readonly` without accounting for
`Object.defineProperty`

§C.2 rule 2 marks stable: *"A `readonly` own property of a declaration no subtype
overrides."* No exclusion is stated for a property backed by a getter, even though the
Kotlin `val` precedent the section cites by name explicitly excludes a custom getter from
stability ("`val`, non-`open`, no custom getter"). Worse, TypeScript's `readonly` is a
compile-time-only annotation with zero runtime enforcement on an ordinary (non-frozen)
object: `Object.defineProperty`/`Reflect.defineProperty` can redefine *any* own,
configurable property as an accessor at any time, regardless of what the declared type
says. §B.9's own fix for `Object.defineProperty` constrains only the descriptor's `value`
attribute against the property's existing type — it says nothing about a `get`/`set`
attribute, so this exact call passes both mechanisms untouched.

Witness (`defineprop-stability.ts`), verified at runtime:

```ts
interface Config { readonly x: string | undefined; }
function corrupt(o: object): void {
  Object.defineProperty(o, "x", { get: () => undefined, configurable: true });
}
function f(o: Config) {
  if (o.x !== undefined) {
    corrupt(o);          // a call; but x is "readonly", hence stable per §C.2 rule 2
    o.x.toUpperCase();   // narrowing survives per the rule as written
  }
}
f({ x: "initial" });
```

`node --experimental-strip-types defineprop-stability.ts` →
`TypeError: Cannot read properties of undefined (reading 'toUpperCase')`.

**Severity: should-fix before C.2 ships (would be a blocker if shipped as written).**
**Cheapest fix:** two one-line additions, reusing machinery the plan already has to
build: (1) exclude any property realized via an accessor pair from stability rule 2 —
"readonly" for this purpose means a `readonly`-modified *data* property, never a getter,
matching the Kotlin precedent the section already cites; (2) since B.9 already has to
special-case `Object.defineProperty`'s signature, extend that same lib-overlay entry so a
call with a `get`/`set` attribute is always a full invalidating event with no stable-path
exemption — cheaper than trying to prove which properties it could have touched.

### 3.2 §G.1's detached-`this` rule ignores subclass overrides — a base method that
doesn't read `this` can still be a live receiver at runtime

§G.1 computes a method's "effective `this` type" from whether *that method's own body*
reads `this`, resolved via the receiver's declared type. JavaScript method dispatch is
prototype-based and dynamic: a bare reference `b.method` taken through a variable typed
`Base` grabs whatever `method` the *actual runtime object* has, which may be a subclass's
override that reads `this` even though `Base.method` itself does not. §G.1 never
cross-references subclass overrides for this question, unlike its sibling §G.2 (base
constructor calling an overridden method), which explicitly scopes itself to "any
subclass in the same compilation."

Witness (`detached-this-override.ts`), verified at runtime:

```ts
class Base { method() { return 1; } }               // no `this` read -> G.1 calls this safe
class Derived extends Base {
  count = 5;
  method() { return this.count; }                    // reads `this`
}
function register(cb: () => number) { return cb(); }
function useIt(b: Base) {
  const cb: () => number = b.method;                  // accepted under §G.1 as stated
  return register(cb);
}
console.log(useIt(new Derived()));
```

`node --experimental-strip-types detached-this-override.ts` →
`TypeError: Cannot read properties of undefined (reading 'count')`.

**Severity: should-fix before G.1 ships (blocker if shipped as written).** **Cheapest
fix:** this is not new machinery — it is the exact "any subclass in the same compilation"
scan §G.2 already has to build, reused: a method's effective `this` type must be computed
as `void`-safe only if the method's own body *and every subclass override the checker can
see in the same compilation* all fail to read `this`. Since §G.1 is already scheduled as
a warning-only measurement pass before enforcement (matching §B.8's own precedent), fold
this rule change into that same measurement rather than measuring the narrower, unsound
rule first and having to re-measure.

## 4. Sixth-relation census: spot-checked, mostly holds, three items worth naming

I ran §B.2's own census logic against several sites the plan does not mention by name in
the table (§B.2), to see whether the underlying mechanism ("caller decides which relation
based on the target's own declaration") generalizes past the sites literally listed.

**Verified covered, not gaps** (both constructed and run against `tsgo-syn`, both
correctly rejected a `Dog[]`-into-`Animal[]` witness):
- `super()` constructor arguments (`super-args.ts`) — `TS2345`, correctly caught. Routes
  through the same argument-checking bucket as an ordinary call, as the census's "no new
  plumbing" claim for `isSignatureApplicable` implies but never states by name.
- Bracket/index-signature writes (`index-sig-write.ts`, `reg["pets"] = dogs`) — `TS2322`,
  correctly caught. The assignment-target-type computation evidently doesn't distinguish
  dot- from bracket-notation targets, so this generalizes for free.

**Not independently verified, and not named anywhere in the census** (tagged-template
substitution positions, `using`/`await using` declaration bindings, `accessor`-field
initializers, a class's `extends` expression when it is not a bare identifier): these
plausibly fall under the same "initializer"/"argument checking" buckets by the same
generalization the two items above demonstrate, but I found no witness or line reference
confirming it, and the census's own "three more construction sites" row
(`5836`/`13996`/`14013`) is given only as bare line numbers with no description, so a
reader cannot check completeness from the text alone.

**Severity: should-fix, documentation only** — given the two spot-checks that were
testable both passed, I have low confidence any of these four is an actual functional
gap, and moderate confidence the census is simply under-labeled. Recommended fix: name
every site in the table by role, including the three currently bare line numbers, so
§K.6's standing CI grep-check has something checkable to enumerate against rather than an
approximate count.

## 5. Escape hatches and trust boundary

### 5.1 `unsafeCast`/`@sound-unsafe` provenance survives a trivial wrapper — verified

§D.6: `unsafeCast` is "legal only in a file whose first line is `// @sound-unsafe`,
counted per file in the build report." This is enforced (as far as either binary shows)
at the literal call site's own file, not transitively. An ordinary generic passthrough
function defined *inside* a `@sound-unsafe` file re-exports the escape to any file with no
pragma at all, with zero diagnostic and zero report entry in the caller.

Verified against both `tsgo-syn` and `tsgo-sound` (`unsafe-launder/helper.ts` +
`unsafe-launder/clean.ts`):

```ts
// helper.ts — // @sound-unsafe
export function coerce<T>(x: unknown, reason: string): T { return unsafeCast<T>(x, reason); }
// clean.ts — no pragma at all
import { coerce } from "./helper";
const dog = coerce<Dog>({}, "trust me");  // no cast token, no pragma, in this file
dog.bark();
```

Both binaries: zero diagnostics on either file. This is not a new type-hole beyond what
`unsafeCast` already licenses (the returned type is exactly what a direct call would give
too), but it defeats the stated design goal directly: "greppable," per-file counted,
audited provenance. A consumer reading the per-package manifest ("3 files in this build
used `unsafeCast`") would never learn that `clean.ts` is where an unverified value
actually entered fully-trusted code, because `clean.ts` never mentions `unsafeCast` at
all.

**Severity: should-fix**, provenance/audit integrity rather than new unsoundness.
**Cheapest fix:** reuse the existing per-file flag-aggregation mechanism (§A.2's
`any-return:<n>` style flags) rather than new machinery — any exported function whose
body calls `unsafeCast` gets a `crosses-unsafe-boundary` flag on itself, and every
*caller* of such a function outside the defining file gets the same flag attributed to
their own file in the manifest, the same way `any-return` is already attributed.

### 5.2 Merged-symbol trust tiering is stated only as a binary, not over the five-tier
lattice §A.2 actually defines

§A.3's merged-symbol fix ("gate applies if any declaration contributing that member is
sound-compiled") is phrased only as sound-compiled-vs-`.d.ts`. §A.2 defines five tiers
(`declared`/`wrapped`/`attested`/`checked`/`unsafe`), and a symbol can just as easily merge
a `checked` declaration with a `declared` one — two `.d.ts` files at different trust
tiers, neither "sound-compiled" under A.3's binary framing, so A.3's own rule, read
literally, would apply *standard* (non-sound) rules to the `checked` contribution too,
silently discarding a guarantee that declaration actually has.

**Severity: should-fix**, not independently verified against an implementation (no binary
here implements the five-tier system), but a real generalization gap in the text: A.3's
per-member rule needs restating over the full A.2 lattice ("the gate applies at the
highest trust tier among the declarations contributing that member," or equivalent),
not just the sound/`.d.ts` binary it currently states.

### 5.3 D.11's own open question is correctly flagged, but the plan should commit to one
answer now rather than leave the unsafe reading available

§D.11 (per-file sound level) is honestly marked "Phase 2, design only," with its own open
question stated: whether a sound-scoped file may import a non-sound-scoped file's mutable
export "at all, or only through the trust boundary." This is not a hidden hole — the
document already flags it — but the naive reading (no restriction) reopens §B's headline
hole one level up: a sound file writing through a mutable field declared in a plain,
un-gated sibling file in the same project is exactly symmetric to the `.d.ts` trust-
boundary attack §B.2 already spends two worked examples on. Since D.11 is not yet
designed, this isn't independently attackable beyond restating the stakes.

**Severity: should-fix (documentation commitment).** Recommend the plan state the
trust-boundary reading as a requirement when D.11 is designed, not merely "more
consistent with the rest of the plan's own trust model" as currently hedged — the
alternative is provably unsound by the same reasoning §B.2 already uses.

## 6. Narrowing, freshness, exceptions: no new blocker found

- **§D.7 guard-body verification**: the accepted grammar is a pure conjunction; a
  legitimate *disjunctive* guard (`typeof x === "string" || typeof x === "number"`,
  provably `x is string | number`) falls outside the stated grammar and is marked
  `unsafe` unconditionally. This is a real, avoidable false-positive (precision, not
  soundness), not named in the text. **Nit.**
- **§H.3/§H.4 throws inference**: rule 4's "untyped boundary defaults to `unknown`,
  absorbing" consistently pushes every case I constructed (finally-swallowing a pending
  throw, a `finally` that itself throws a different type, a rethrow of an un-narrowed
  catch variable, `await` inside a `try` of an unannotated higher-order callback) toward
  *over*-approximating the throws type, never under-approximating it. Over-approximation
  is conservative/safe, not a soundness hole — it is the design's stated tradeoff (H.1),
  and I found no witness where it under-approximates. No finding here.
- **`satisfies`/ternary/default-value freshness clarifications (§B.3)**: re-read against
  the four stated clarifications; each of the attack shapes I tried (fresh literal via
  `satisfies` then widened then mutated; ternary with one bound arm; argument-passing
  ending freshness) is already explicitly covered by the four numbered clarifications and
  their accept/reject examples. No new gap found.
- **Missing regression fixtures for §L#75's own accept siblings**: the file the prose
  names for the readonly-target accept case (`r4-tuple-vs-array`) and its `-runtime`
  sibling are *both* actually mutable-target reject cases in the repository today — no
  fixture for the readonly-target or fresh-literal-argument accept siblings program 75
  itself requires exists anywhere I could find. I constructed and verified both
  (`r4-tuple-readonly-target.ts`, `r4-tuple-fresh.ts`); both correctly accept once the
  `tuparr` flag is enabled, so the underlying mechanism is fine — this is a missing test
  fixture, not a design or implementation bug. **Nit, fixtures supplied.**
- **Program 76's own attribution**: the prose attributes `acc-producer`/`acc-callback`/
  `acc-same` to "a generic with correct, hand-written `in`/`out` annotations" — none of
  the three files actually carries an `in`/`out` annotation. Likely a drafting slip
  grouping them under the wrong clause of the sentence. **Nit.**

## 7. Ranked change list

1. **Blocker** — Correct §B.2.1's conditional-type table row and §F.4's cross-reference
   (§2.1). Zero implementation cost; the safe behavior already ships by default.
2. **Blocker** — Strike `acc-producer` from §L#76, correct §B.2.2's prose, add a
   must-reject regression witness from `producer-crash.ts`'s shape (§2.2). Zero
   implementation cost.
3. **Should-fix, before shipping** — §C.2: exclude accessor-backed properties from
   stability rule 2; make `Object.defineProperty`/`Reflect.defineProperty` with a `get`/
   `set` attribute a full invalidating event with no exemption (§3.1).
4. **Should-fix, before shipping** — §G.1: compute effective-`this`-safety as the worst
   case across every subclass override in the same compilation, reusing §G.2's own scan
   (§3.2).
5. **Should-fix** — Name every site in §B.2's census table, including the three bare line
   numbers, so §K.6's CI check has a checkable enumeration (§4).
6. **Should-fix** — Attribute `unsafeCast` usage transitively through wrapper functions
   in the per-file manifest (§5.1).
7. **Should-fix** — Restate §A.3's merged-symbol rule over the full five-tier lattice
   from §A.2, not the sound/`.d.ts` binary (§5.2).
8. **Should-fix (documentation)** — Commit §D.11 to the trust-boundary reading when it is
   designed (§5.3).
9. **Nit** — Note the disjunctive-guard false-positive in §D.7's own text (§6).
10. **Nit** — Add the missing §L#75 accept-sibling fixtures; I've supplied working ones
    (§6).
11. **Nit** — Fix program 76's `in`/`out` attribution (§6).

## 8. Confidence and unknowns

- **High confidence, directly verified** (compile + runtime crash, or compile-only
  against both available binaries): §2.1, §2.2, §3.1, §3.2, §5.1, the regression table,
  and the super()/index-signature census spot-checks.
- **Medium confidence, text-level argument only, not implementation-tested** (no binary
  here implements the relevant mechanism): §5.2 (five-tier merged-symbol lattice), §5.3
  (D.11, explicitly design-only in the plan itself).
- **Lower confidence**: §4's four unverified census items (tagged templates, `using`
  bindings, `accessor` initializers, non-identifier `extends` expressions) — plausible
  gaps, not demonstrated ones; I could not rule out that they already generalize the same
  way super()-args and index-signature writes did.
- **Not attacked further**: §D.7's tightened verification and the `asserts`-complement
  check, and §C.2's own motivating generator-closure witness (`narrow-gen.ts`), are all
  still unimplemented in both available binaries — confirmed empirically, not merely
  assumed — so there was nothing further to attack behaviorally beyond what round 4
  already found; the design text itself (§D.7's comparison rule, in particular) reads as
  sound on a second pass and I found no counter-example to it beyond the disjunction
  precision nit.
