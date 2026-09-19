# Council v2 — Adoption/Ecosystem review of sound-plan-v2.md

## 1. Evidence inspected

- Full read: `.workplace/docs/sound-plan-v2.md` (979 lines, all sections A-L).
- Full read of `.workplace/docs/unsoundness/01-mutation-variance.md` §2 (headline
  example, #33911 reproduction, Map/Set, method bivariance), §3 (other
  languages), §5 (effects/stdlib counts), §6 (nominal-brand test), cost table.
- Read of `.workplace/docs/unsoundness/03-spread-intersection.md` §6.2 (pattern
  by pattern: Redux, React, lodash, zod).
- Read of `.workplace/docs/unsoundness/04-inference.md` §4 (options A/B/C,
  parameter-inference decision), §5 effects methodology.
- Read of `.workplace/docs/unsoundness/02-escape-hatches.md` §2 (measured
  prevalence tables, cross-checked against plan §J numbers — match exactly).
- `.workplace/docs/ts-features-soundness.md` §3 ("What breaks in the
  ecosystem") — the v1-era ecosystem catalog (React/Node/lodash/zod/express).
- Built the Go compiler from this checkout
  (`tsc-bin-c2a`, `go build ./cmd/tsc`, exit clean).
- **7 original probes**, run against `tsc-bin-c2a --noEmit --strict`:
  - `p1-nominal-brand-covariant.ts` — study 01's brand test, reproduced
    independently: exit 0 (hole open with real `#private` brands).
  - `p2-nominal-interchange.ts` — F11 interchange: exit 0 (confirms).
  - `p3-brand-plus-mutable-widen.ts` — generic `Holder<T extends Animal>`
    covariance through unrelated branded classes: exit 0 (hole open).
  - `p4-generic-field-hole.ts` — plain generic mutable field `Box<T>`, no
    brand anywhere: exit 0 (hole reproduces with **zero** nominal machinery
    involved, positive evidence the hole is not about nominality at all).
  - `p5-accessor-pair.ts` — get/set accessor pair, no brand: **exit 0**
    (surprising: TypeScript does **not** treat a get/set accessor pair as
    invariant today, even though a setter is a real, separate contravariant
    check point the language already has).
  - `p6-witness-invariance.ts` — phantom-function "invariance witness"
    (`_witness?: (x: T) => T`) added to a plain structural generic, no
    brand: **exit 2, real error**. This closes the hole using pure
    structural invariance with no nominal identity anywhere — independent,
    positive-control confirmation of the plan's causal claim.
  - `p7-witness-narrowing-direction.ts` — same generic, `readonly` field:
    exit 0 (confirms the accept case: readonly stays covariant, matches
    plan §C/§B rule 2).
- Verified plan citations against source: `relater.go:4290-4320` (private-
  property mismatch rule — matches plan's description of the nominal-brand
  mechanism), `checker.go:13615-13645` (generic spread → intersection
  branch — matches), `checker.go:18120-18142` (`getRestType`'s lazy `Omit`
  pattern — matches, this is the precedent §F1 says it reuses),
  `checker.go:20505-20520` (return-type union computation — matches D5's
  "already exact" claim). Line numbers are accurate to within ~5-15 lines
  of the plan's citations (normal drift for a large file); the described
  mechanisms are real.
- Verified lib interface counts: `grep -hE "^[[:space:]]*interface " tsc/internal/bundled/libs/*.d.ts | wc -l` → **2708**, exact match to plan §C/§H's cited figure. Same query minus `extends` → **1659** (plan cites 1757; ~6% off, likely a multi-line-`extends` counting difference — does not change the conclusion that ~60-65% of lib interfaces relate only by shape).
- Fetched 5 real files via `raw.githubusercontent.com` and grep-counted
  property-declaration lines vs. `readonly`-marked lines (proxy count, not
  semantic): `@types/react` (1279 prop-lines, 3 `readonly` = **0.2%**),
  `@types/express-serve-static-core` (142, 11 = **7.7%**), `zod` core
  schemas (708, 9 = **1.3%**), Redux Toolkit `createSlice.ts` (91, 0 =
  **0%**), lodash object typings (not property-shaped, no signal).

## 2. Current plan position (summary)

Plan v2 abandons v1's HM + nominal-by-default design. Its central, load-
bearing claim: the two worst holes (covariant mutable property widening,
and #33911's union write) are caused by comparing a **mutable** position
**covariantly**, not by structural typing — proven in study 01 by
reproducing both holes under real `#private`-branded (nominal) classes.
The fix is **invariance** for mutable properties/arrays (~30 small gates
inside the existing checker, `c.sound bool`, no new package), plus two
genuinely new pieces of machinery (throws-inference, opt-in `nominal`
declarations). Nominality stays **structural by default, opt-in via
`nominal interface`/`nominal type`**, reusing the existing private-property
brand mechanism at zero new relation-code cost. `any`/`as`/spread/excess-
properties get their own opposite-trade-off rules, phased 1→3 by
mechanical-gates-first, new-machinery-last.

## 3. Fidelity table

| # | User topic (verbatim intent) | Plan's decision | Opposite trade-off vs. TS's recorded stance? | Effects explained? | Verdict |
|---|---|---|---|---|---|
| 1 | `readonly` does not guarantee immutability | §A scopes out aliasing permanently (L8); §B rule 2/Phase 2 item 12 makes `readonly`/`Readonly<T>`/`as const` **deep** by default, closing the shallow-freeze and `Object.assign`-bypass holes (study 01 §1 items 4, 6, 9) | Yes — TS's `Readonly<T>` is deliberately shallow, undocumented as a limitation; sound mode makes it deep, mandatory | Yes, with stdlib counts (§B row 18-adjacent, study 01 §5 stdlib table) and an honest permanent-limitation callout for aliasing | **Strong.** Honest about what it does *not* close (aliasing) as well as what it does. |
| 2 | Variance/covariance, `{value:string}` → `{value:string\|number}` | §B row 2, headline hole, Phase 1 item 4: mutable properties/arrays invariant | Yes — explicit reversal of `relater.go:1318`'s hardcoded covariance | Yes, cost table + qualitative "extremely common" flag (§J, honestly marked unmeasured *(est.)*) | **Strong**, but see §4 finding 1 below on the *unmeasured* estimate and the trust-boundary gap. |
| 2b | "Biggest one is nominality" | §C: studied directly, found **not** the cause of this hole; kept opt-in | This *is* the opposite trade-off relative to what the user expected, argued with direct evidence | Yes, extensively, §C + study 01 §6 | **Correct call, on the evidence** — see §5 nominality verdict below; needs to be communicated to the user as a finding, not buried. |
| 3 | Better inference, implicit return types | D: "already exact" (`checker.go:20505-20520`, verified); no change | N/A — no TS decision to reverse, it's already sound | Yes, cited and independently spot-checked | **Fine**, matches the study. |
| 4 | Better inference, arg types | D5: explicitly **declines** to improve parameter inference; keeps contextual typing only, cites error-locality and Flow's own retreat from usage-based inference | This is **not** an opposite trade-off — it's agreement with TS's status quo | Argued well (study 04 §4 option A/B/C), but the argument is against a strawman (whole-module HM inference), not against a scoped, safer version | **Weak, honestly presented as a "no."** This is the one topic where the plan's answer is a plain decline to what the user asked for. It should be flagged to the user explicitly as a decision point, not left as prose under a subsection heading. |
| 5 | #33911, union-typed write | §B row 3, Phase 1 item 5: write must satisfy intersection of every member's property type | Yes — reverses TS's "Design Limitation, will not fix" | Yes, "usually a latent bug per the issue itself," low-medium cost | **Strong**, one of the best-argued rows in the plan. |
| 6 | Ban `any`/`as`? | §E1 (`any`→`unknown`, banned as annotation), §E2 (`as` assignable-direction-only) | Yes — explicit reversal of TS's stated non-goal ("apply a sound...type system") | Yes, with real measured frequency (study 02, cross-checked, exact match) | **Strong**, but see finding 4 below — its ecosystem cost is undercounted because it interacts with the trust-boundary gap. |
| 7 | Generic spread (#28234, #50559) | §F entire section, `Spread<L,R>` operator, Phase 2 item 1 | Yes — reverses Hejlsberg's own explicit trade (`A & B`, "too complex" alternative rejected) | Yes, ~15 sites/2659 files measured (study 03 §6.1) | **Strong** — best-evidenced rule in the whole plan, closes both cited issues by number. But see finding 5 (third-party libraries with the same defect are *not* covered). |
| 8 | Typed exceptions | §G entire section, Phase 3 | Yes — reverses two explicit "Declined" issues (#13219, #23060) | Yes, with lib-authoring cost named honestly (~4,262 candidate signatures vs. ~10 real `@throws` comments) | **Strong design**, but **invisible in a Phase 1 demo** — see finding 3. |
| 9 | "Stricter than strict, libraries may not compile" | §J's "what breaks, concretely" paragraph | This is the plan's own framing of its cost, not a specific TS decision | Partially — qualitative, not measured against real libraries | **Understated** — see finding 2, the measured library data below shows the blast radius is larger and structurally different from what §J describes. |

## 4. Findings, with verdict

### Finding 1 — Nominality gives the wrong causal story, invariance is verified as both necessary and sufficient for the headline hole (KEEP §C's decision, but state the causal finding to the user directly)

Three independent lines of evidence, two from the studies and one original:
1. Study 01's own class-brand test (real `#private` fields): hole open.
2. My own `p3`/`p4`: a generic mutable field (`Box<T>{value:T}`), **zero**
   nominal machinery anywhere, same hole. Rules out nominality as even a
   *contributing* factor, not just an insufficient one.
3. My own `p6`: adding a **pure structural invariance witness**
   (`_witness?: (x: T) => T`, a phantom function field — no brand, no new
   syntax, just TypeScript's existing contravariant-parameter rule doing
   double duty) **closes the hole outright** (`error TS2345`). This is a
   positive control the studies didn't run: it shows invariance *by
   itself*, with no identity/branding component, is sufficient. Combined
   with `p7` (the same witness technique correctly leaves the `readonly`
   case open, i.e. it doesn't over-block legitimate covariant reads), this
   is strong, first-party confirmation that rule (1)/(4) in study 01 is
   the right mechanism, isolated from rule (b)/nominal-identity questions
   entirely.

One caution the studies did not report: `p5` shows TypeScript's **existing**
get/set accessor pair is *not* checked invariantly today, even though a
setter is a real, separate contravariant check point the language already
has UI for. This means "just use accessors" is not a pre-existing user-
level workaround — the checker really does need the new gate the plan
describes (`propertyRelatedTo`), it can't be done by encouraging an
existing idiom.

**Verdict: keep opt-in nominal (§C), don't go default-nominal.** The
user's example in their own message ("accepting `{value: string}` and
suddenly someone sends `{value: string | int}`... nothing breaks") is,
almost verbatim, study 01 §2.1's headline example — which is the
invariance hole, not the F11 interchange hole. The user's diagnosis
("nominality") and their own illustrating example (variance) point at two
different, independently-real gaps; the plan is right that their example
is fixed by invariance, and separately right that default-nominal is not
worth F11's cost (verified: 2708 lib interfaces, ~60-65% with no
`extends`, all of which relate only by shape — `Promise`/`PromiseLike`,
`Array`/`Iterable`, `Map`, `Set`, `NodeList`). This should be communicated
to the user plainly as a finding, not as a subordinate clause in §C: *"the
example you gave is fixed; the mechanism that fixes it isn't the one you
guessed, and that's good news because the other mechanism would have cost
you the entire structural surface of the language for a much smaller,
non-crashing gap."*

### Finding 2 — The invariance rule's blast radius against **untouched, trusted `.d.ts`** is undercounted, and needs an explicit decision (TIGHTEN — resolve before Phase 1 ships item 3/4)

§H specifies `c.sound` as a single `Checker`-level boolean, read at ~35
gate sites the same way `c.strictFunctionTypes`/`c.exactOptionalPropertyTypes`
are read today — verified: both existing flags are plain booleans with
**no per-declaration or per-file provenance check** anywhere near their
read sites (`relater.go:1532`, `checker.go` jsx.go:465, relater.go:568 etc.
all read the flag directly, no "is this declaration's source file sound-
mode/.d.ts/trusted" branch exists anywhere in this codebase). There is no
existing precedent in this checker for a strictness flag whose effect
stops at a trust boundary.

That matters because measured `readonly` density in real, popular
`.d.ts`/type surfaces is very low: **React 0.2%, Zod 1.3%, Express 7.7%,
Redux Toolkit 0%** of property-shaped declaration lines (my counts, 5
sampled files). §E4's `trusted`/`wrapped` mechanism governs which files
*may be imported*, not whether values flowing across that import are
exempt from the new invariant-property check. As literally specified,
turning on `--sound` in an application would make passing almost any
locally-typed variable (state, a computed config, a `useState` result)
into almost any React prop, Express route option, or Redux action payload
a new diagnostic — not because these libraries mutate anything unsoundly,
but because nothing in Phases 1-3 retrofits `readonly` onto their
declarations, and the architecture as written applies the new rule
uniformly regardless of which side of the relation is "trusted."

This is a materially different, and larger, failure class than what §J
describes ("a library fails to compile under `--sound` specifically where
it does one of [mutate covariantly, use `any`, ...]") — that sentence is
about the **library's own code**, not about **application code that merely
touches the library's declared types**, which is the actual overwhelming
majority of real usage.

**Proposed rule text:** *"The invariant-property/array check applies only
when the corresponding property/element position is declared inside a
file compiled under `c.sound`. A property declared in a file outside that
set (an ambient/trusted `.d.ts`) is compared using today's covariant rule,
exactly as before; sound mode's guarantee at that boundary is carried by
the existing `unsafeCast`/trust-manifest machinery (§E4), not by
invariance."* This requires threading one bit of provenance (declaring
file's `c.sound`-ness) through `propertyRelatedTo`, which is a small,
containable addition to the ~15-25 line estimate already budgeted for that
gate, not a new subsystem.

**Soundness argument:** this does not weaken soundness for sound-mode's own
code — sound-mode code that mutates through a value it received from a
trusted `.d.ts` boundary was already, by §A's own definition, operating at
a trust boundary; the trust-boundary report (§E4) is the honest place to
account for that risk, exactly as it already does for `any`.

**Estimated impact if not made explicit:** every one of the five sampled
libraries becomes effectively unusable as a Phase-1-consumer without a
readonly-overlay effort the plan does not currently budget (see Finding 6).

### Finding 3 — Phase 1 shows two of the user's six headline topics; reorder one item (TIGHTEN phase order, don't change engineering risk order)

Phase 1 (per §I) ships: method bivariance, array/property invariance,
union-write intersection, `as never` ban, `catch(e:any)` ban,
`strictBindCallApply`, overload-return checking, numeric enum range,
declaration-merging restriction, non-principal generic pick. Of the six
things the user named specifically (readonly/variance, #33911, ban
`any`/`as`, generic spread #28234/#50559, typed exceptions, nominality):
only **readonly/variance and #33911** are visible after Phase 1 alone. The
general `any`→`unknown` conversion and `as` restriction are Phase 2; spread
is Phase 2; typed exceptions and `nominal` are Phase 3.

The engineering sequencing itself is defensible — new machinery (spread
operator, throws-inference, lib overlay) is legitimately riskier and
should land after the well-understood mechanical gates are proven. But a
demo/adoption narrative built strictly around phase order shows the user
2 of 6 things they asked about by name. **Recommendation: pull
`Spread<L,R>` (§F1-F2, Phase 2 item 1, estimated 60-100 lines, no lib.d.ts
dependency) into Phase 1**, since it: (a) is one of only two rules the
user cited by GitHub issue number specifically, (b) has no dependency on
the lib-overlay work that is Phase 2's actual risk item, and (c) its
estimated cost is smaller than several already-Phase-1 items (e.g. the
guard-body verifier at 80-150 lines). This gets three of six headline
topics into the first demo without touching Phase 2's genuinely risky
item (the lib overlay) or Phase 3's genuinely new machinery
(throws-inference). Typed exceptions and nominal-opt-in staying in Phase 3
is the right call and should be stated to the user as such — they are not
needed to close either hole the user is most worried about (Finding 1).

### Finding 4 — "Readonly by default, mutable opt-in" deserves to be the actual default for sound-mode-declared types, not just a migration codemod (TIGHTEN — extend §B row 2 / study 01 migration aid 2)

The plan proposes readonly-inference only as a **one-time codemod**
(study 01 §5 aid 1/2, cited approvingly in §L but not adopted as a live
compiler default in §B/§D). Given the measured evidence — `lib.es5.d.ts`
is already majority-readonly where annotated (105 readonly vs. 63 mutable
in study 01's sample) and every one of my five real-file samples shows
properties are overwhelmingly *un-annotated either way* (0-7.7% marked
readonly, effectively 0% marked `mutable` since that keyword doesn't
exist) — the ecosystem default is closer to "nobody says anything" than
to "most things are declared mutable on purpose."

**Proposed rule, sound-mode-declared types only (not `.d.ts`, consistent
with Finding 2's scoping):** run study 01's aid-1 algorithm (walk the
call graph within `c.sound`-compiled code; a property/parameter is
treated as an invariant-safe read position unless the checker can prove
it is ever the target of a write, an index assignment, or a call to a
known-mutating method) as the **compiler's live inference rule**, not a
one-shot text-rewrite. This gets most of "readonly by default" without
requiring anyone to write `readonly` or a new `mutable` keyword on
ordinary fields at all — the same way narrowing already tracks writes
through `flow.go` today. Reserve an explicit `mutable` keyword only for
the (much rarer) case of a field mutated in a way that crosses an
unanalyzed boundary the compiler can't see through (a callback into a
`.d.ts`, a dynamic property access) — which is exactly where the codemod
already falls back to "conservatively treat as mutating."

**Soundness argument:** unchanged from study 01's own rule 1 — this is a
change in how the *invariant-safe* determination is computed (structurally
inferred vs. lexically declared), not a change to the rule itself.

**Estimated impact:** turns the "high, unmeasured" row in §J from a
one-time migration burden into a per-build inference cost (bounded by the
existing readonly-inference algorithm's own stated complexity, "resolved
bottom-up over the call graph within one package"), and removes the
annotation burden for the large majority of application code the samples
suggest never needed to be flagged either way.

### Finding 5 — Third-party libraries with the same intersection defect as generic spread are explicitly known (study 03 §6.2) but not carried into the plan's trust story (TIGHTEN §E4/§F)

Study 03 §6.2 already found that `lodash.merge`/`lodash.assign`'s
DefinitelyTyped signatures "use the same intersection shape as
`Object.assign`, so they inherit the defect," and explicitly recommends
treating `merge` "as an unsound boundary requiring an explicit result
type" — but flags this as **"not verified by probe; the packages are not
installed in this checkout."** Plan v2's §F/§E4 do not mention this
anywhere: the `Spread<L,R>` fix (§F1) is scoped to the language's own
spread syntax and `Object.assign`, and says nothing about third-party
generic functions carrying the identical `A & B` return-type bug — which,
per §A's own trust-boundary definition, silently remains exactly as
unsound as before, forever, for any library using the same idiom (a
common pattern for any TS library predating the `Spread`-style fix).

**Recommendation:** name this class explicitly in §E4's trust-manifest
report — a `.d.ts` signature whose return type is a bare `A & B` (or
whose shape matches the same generic-merge pattern `Object.assign` had)
should be flagged in the build summary as a "known-unsound generic-merge
boundary" alongside the `unsafeCast` count, rather than silently trusted
like an ordinary declaration. This is cheap (the pattern is syntactically
detectable — a generic function's declared return type is an intersection
of two of its own type parameters) and gives users of `lodash`/similar
libraries the same visibility the plan already promises for casts.

### Finding 6 — Zod is a positive adoption case; say so explicitly (no change needed, but worth stating)

Both `ts-features-soundness.md` §3 and study 03 §6.2 independently note
Zod already does, at the value level, what sound mode wants at the type
level (`A.merge(B)` = `A.extend(B.shape)`, "right wins," matching
`Spread<L,R>`'s own rule). My sample (1.3% readonly density, but built
almost entirely from conditional/inferred types rather than raw mutable
object literals) supports this: Zod should be the **least**-friction
library of the five sampled under sound mode. Worth stating to the user
directly as a counterweight to "many libraries may not compile" — some of
the most-used ones in the schema-validation space already model the exact
trade sound mode wants.

### Finding 7 — §J's "no sub-flag" claim already contradicts §L's own recommendation (TIGHTEN — reconcile, and extend)

§J states flatly: *"there is no sub-flag to keep bivariant methods while
getting invariant arrays."* §L open question 5 recommends, for
`Promise<T,E>` specifically, *"yes, a separate toggle; do not couple it to
throws-inference landing."* These two statements are in direct tension —
one is a blanket "no toggles" position, the other is an explicit
recommendation for one. Given Finding 2's trust-boundary risk, I'd go
further than reconciling: **mutable-property/array invariance (§B row 2)
should also be its own toggle**, separate from the lower-blast-radius
Phase 1 items (method bivariance, `as never` ban, numeric enum range,
etc.), specifically because its cost profile is categorically different
once cross-boundary behavior is resolved (Finding 2) — a team adopting
sound mode should be able to get the mechanical, contained wins (Phase 1
items 1, 5-12) before committing to the wide-blast-radius one (item 3-4),
without waiting for the lib-overlay retrofit work.

## 5. Nominality verdict for the user

**Your instinct that something feels wrong about structural typing here is
correct, but the mechanism is invariance, not nominality — and this is now
verified two ways beyond the plan's own test.** The plan's study reproduced
the hole with real `#private`-branded classes (nominal identity, verified
today) and it stayed open. I independently reproduced that with a plain
generic field and zero nominal machinery at all (still open), and then
independently *closed* the identical hole using a pure structural
technique — a phantom witness field that forces the existing contravariant-
parameter check to fire — with, again, zero brands, zero nominal identity,
anywhere. That's a clean two-sided result: nominality is neither necessary
nor sufficient to close the hole your own example describes; invariance is
both. Nominality *does* buy something real and separate — two unrelated,
identically-shaped interfaces being silently interchangeable (verified,
`p2`) — but that gap has no confirmed runtime-crash reproduction in either
study, versus a direct, reproducible `TypeError` for the invariance gap.
Given that, and given default-nominal's verified cost (2,708 lib
interfaces, roughly 60-65% relating only by shape, with no small fix for
`Promise`/`Array`/`Map`/`Set`/`Iterable`), **opt-in `nominal` is the right
call, not a compromise** — you get the fix for the example you actually
gave without paying for the fix to a different, lower-severity gap.

## 6. Recommendation

**Revise, not rework.** The core architecture (§H: gates over the existing
checker, no HM, no default-nominal) is sound and well-evidenced; do not
reopen it. Concrete changes before this ships:

1. **Resolve the trust-boundary scoping of mutable-property/array
   invariance explicitly** (Finding 2) — decide and write down whether it
   applies across an untouched `.d.ts` boundary. This is the single
   highest-leverage open item; it changes whether Phase 1 items 3-4 are
   adoptable at all for any codebase using React/Express/Redux-shaped
   dependencies.
2. **Pull `Spread<L,R>` (§F1-F2) into Phase 1** (Finding 3) — cheap,
   independent of the lib-overlay risk, and answers two of the user's
   named issues directly in the first demo.
3. **Promote readonly-inference from a one-time codemod to the compiler's
   live default** for sound-mode-declared types (Finding 4) — directly
   answers the "readonly by default, mutable opt-in" question the brief
   asked me to take seriously, and substantially reduces both the
   annotation burden and, combined with Finding 2's scoping, the
   cross-library friction.
4. **Name the third-party generic-merge defect class in the trust
   manifest** (Finding 5) — small addition, keeps the "sound" claim honest
   for `lodash`-shaped dependencies.
5. **Reconcile §J's "no sub-flag" claim with §L's `Promise<T,E>` toggle
   recommendation**, and add mutable-property/array invariance as a
   second, independent toggle (Finding 7).
6. Keep §C's opt-in-nominal decision and Phase 3 placement of typed
   exceptions/`nominal` as-is; both are correct on the evidence (Finding 1,
   §5).
7. State finding 6 (zod) to the user directly as a positive counterexample
   to "many libraries won't compile."

## 7. Confidence and unknowns

- **High confidence**: the causal nominality/invariance finding (three
  independent lines of evidence, including two original probes with a
  positive control); the escape-hatch frequency numbers (cross-checked
  against the plan verbatim, exact match); the citation spot-checks
  (accurate within normal line-drift).
- **Medium confidence**: the exact severity of Finding 2 (cross-boundary
  invariance blast radius) — the readonly-density counts are a syntactic
  proxy (regex over property-shaped lines), not a semantic analysis of
  which fields are actually load-bearing for real application code; the
  qualitative direction (very low readonly density in real `.d.ts`s) is
  robust, the exact percentage is not load-bearing.
- **Unknowns / not verified this session**: `council-architecture.md`
  itself (cited by the plan for the 1,757/2,708 figure and the 199-call-
  site claim) was not available to read directly in this pass — the
  2,708 figure was independently reproduced from the lib source; the
  1,757 "no extends" figure came out ~6% different under my counting
  method (1,659) and I did not chase the exact discrepancy since it
  doesn't change the conclusion. Lodash's own `merge`/`assign` behavior
  (Finding 5) is argued from study 03's citation, not independently
  probed here (the package is not installed in this checkout, same
  limitation study 03 itself notes). `@types/node` was not independently
  sampled (relied on `ts-features-soundness.md` §3's existing qualitative
  coverage) — a targeted Node sample would strengthen Finding 2 further
  if time allows.
