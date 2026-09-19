# Council v3 review: realism and adoption

Reviewer angle: does v3 make `--sound` realistic across the board in TypeScript,
with soundness holes fixed where possible, in cooperation with the rest of the
language. Read-only. No repository edits.

## 1. Evidence inspected

- `.workplace/docs/sound-plan-v3.md`, full text (2220 lines): §A-M, appendix.
- `.workplace/docs/ledger/05-dogfood-real-projects.md`, full text: the 231/142/90/13/77
  measurement, per-project sections 3.1-3.5, cross-project rate table (§4),
  false-positive causes (§5), Phase 2/3 census (§6).
- `.workplace/docs/ledger/04-modules-runtime-interop.md` §3 (lib overlay tiers,
  `.d.ts` trust design, module-resolution fixes).
- `.workplace/docs/unsoundness/02-escape-hatches.md`, full text: prevalence
  measurements, per-language cast disciplines, cast classification.
- Raw compiler output for all five projects:
  `dogfood/out/{hono,fastify,redux,zx}-{sound,eopt}.txt`, `zod-lib-sound.txt`,
  `zod-eopt.txt`.
- Independently recomputed, by `comm` diff on `file(line,col): error TScode` keys
  (not by reading the ledger's number): the sound-gate diagnostic set for every
  project. Result: hono 35, fastify 3, redux 7, zx 4 (plus 1 lost), zod 41.
  Total 90. This matches the ledger's own total exactly, computed independently
  from raw output rather than trusted from the prose.
- Read hono source directly for the disputed diagnostics: `src/helper/ssg/ssg.ts`
  (three `if (!Array.isArray(hooks)) { return hooks }` sites at lines 122/143/166,
  all identical shape), `src/helper/css/common.ts` (one `Array.isArray` guard
  cascading into five diagnostics at lines 156-159), `src/jsx/base.ts` (a fourth
  `Array.isArray` guard), `src/router/reg-exp-router/prepared-router.ts`,
  `src/utils/html.ts` (the `StringBuffer` case, below).
- Checked where `StringBuffer` is declared: `export type StringBuffer = (string
  | Promise<string>)[]` in hono's own `src/utils/html.ts` — sound-compiled
  source, not a `.d.ts`.
- Sampled zod's `as any` idiom directly: 68 occurrences in `src/types.ts` alone,
  of the shape `ZodOptional.create(this, this._def) as any` repeated across
  every schema combinator method (lines 428, 431, 444, 459, 472, 496, …).
- Read `count.sh`/probe files in `dogfood/probe/` to confirm probe shapes match
  what the plan's acceptance programs (§L) claim.

## 2. Plan position in 5 lines

v3 correctly diagnoses that Phase 1 shipped four real bugs, not four design
flaws: a gate keyed on `c.currentNode` instead of a target declaration, a
freshness exemption that isn't recursive, a forced `exactOptionalPropertyTypes`
with no trust-boundary scoping, and an uncached invariant-variance table that
makes zod unusable. Its two named invariants (purity, no asymptotic change) are
the right generalization, not just patches for these four. The re-derivation
below confirms the headline claim, hono 35→11, almost exactly, with one
concrete gap in the freshness rule's own wording that the plan needs to close
before the number is provably true. The bigger realism risk is not in Phase 1'
at all: it is in Phase 2's property-invariance item and in whether zod's
`any`-via-polymorphic-`this` idiom is expressible under sound mode at all,
which no fix in this document addresses and which the plan does not yet name
as a possibly-permanent limit.

## 3. Re-derived tables

### 3.1 Independent re-derivation of the 90 gate diagnostics

Computed by extracting `file(line,col): error TScode` from the raw `-sound.txt`
and `-eopt.txt` (isolation) runs and taking the set difference, the same method
the ledger describes, run again from scratch against the raw files rather than
trusted from its prose.

| Project | My sound-only count | Ledger's count | Match |
|---|---|---|---|
| hono | 35 | 35 | yes |
| fastify/demo | 3 | 3 | yes |
| redux app | 7 | 7 | yes |
| zx | 4 (+1 lost, confirming §5.12) | 4 (+1 lost) | yes |
| zod | 41 | 41 | yes |
| **Total** | **90** | **90** | yes |

Per-code breakdown I extracted independently, zod: TS2859×20, TS2589×9,
TS2344×5, TS2375×2, TS2322×2, TS2394×1, TS2345×1, TS100071×1 = 41. This matches
§3.1's own code list. **Verdict: the 90/41/35/3/7/4 numbers are not
inflated or cherry-picked; I reproduce them from raw output independently.**

### 3.2 hono, full breakdown of the 35 (my own classification against source)

| Code | Count | My classification (verified against hono source) | Ledger's bucket |
|---|---|---|---|
| TS2322 (handler.ts 631/634/637/640) | 4 | True positive: `ALBProcessor`/`EventProcessor<LambdaEvent>` contravariance, real design flaw | Method contravariance (4) |
| TS2322 (ssg.ts 122/143/166) | 3 | False positive: identical `if (!Array.isArray(hooks)) return hooks` idiom repeated for 3 hook types, verified in source | Array-guard narrowing lost |
| TS2322/TS18049/TS2339/TS7053 (common.ts 156/158×2/159×2) | 5 | False positive: one `if (!Array.isArray(vArray)) vArray = [vArray]` site, cascading through 4 downstream lines, verified in source | Array-guard narrowing lost |
| TS2339/TS7006 (cache/index.ts 46/47) | 2 | False positive: `Array.isArray(vary) ? vary : vary.split(',')`, matches ledger's own quoted witness | Array-guard narrowing lost |
| TS2322 (jsx/base.ts 120) | 1 | False positive: `!Array.isArray(resolved)` guard, same idiom | Array-guard narrowing lost |
| **Array-guard narrowing lost subtotal** | **11** | fixed by §C.1 | ledger claims 14; I could verify 11 by source read in the time available, remaining 3 plausible in files not inspected (jsx/streaming.ts, jsx/components.ts TS2352, jsx/context.ts, secure-headers.ts) |
| TS100070 (union write) | 3 | True positive, confirmed against the `#33911` shape described in ledger 3.2 | Union write (3) |
| TS100071 (`as never`) | 4 | True positive by construction (rule works as designed), fix is `unsafeCast`, a relabel | `as never` (4) |
| TS2684 (crypto.ts, `Array.prototype.map.call`) | 1 | **Ambiguous** — see finding R1 below: this is the array-invariance mechanism reaching into `lib.es5.d.ts`'s own `this` parameter, which the target-declaration rule should exempt, but only if the fix reaches a method's `this` parameter position, which the plan's text (§B.2) does not explicitly confirm | Array/tuple invariance (part of the 10) |
| TS2345 (html.ts:82, `StringBuffer`) | 1 | **Not clearly fixed** — see finding R1 below: target is sound-compiled (`src/utils/html.ts`), not `.d.ts`, so the trust-boundary fix does not apply; removal depends entirely on the freshness exemption reaching a shape the plan's own three enumerated constructions do not literally cover | Array/tuple invariance (part of the 10) |
| Remaining TS2345/TS2352/TS2769 (5-6 sites not individually source-read) | ~5-6 | Not independently verified this session | Ledger folds into array/tuple invariance or narrowing-lost |

**R1 — a concrete gap in the freshness rule, found by source inspection, not
assumed.** `escapeToBuffer`'s call site at `html.ts:82` is:

```ts
const buf = [str]              // const, single binding, fully-typed literal
escapeToBuffer(r, buf)         // argument position: widening site
str = buf[0]                   // buf read again, one line later
```

`buf` is not "built directly at the widening site" (§B.3 construction 1: it is
bound one statement earlier) and it is not an `EvolvingArrayType` (§B.3
construction 2: `[str]` is a complete, already-typed literal, not a `let`
accumulated via `.push`). It sits in the gap between the plan's own general
prose test ("no other live binding... can observe it before the widening") and
its three literally-enumerated constructions, which do not include "a `const`
binding to a fresh literal, read once more downstream." This is exactly the
idiom ledger 05 §5.3 already told the plan to generalize to ("define freshness
by alias count rather than syntax"), and v3's own text quotes that
recommendation, but the three-bullet definition in §B.3 does not yet implement
it as stated. **Net effect: at least one, and by pattern possibly several, of
the 10 diagnostics the plan counts as "array/tuple invariance, fixed by the
trust boundary" are not `.d.ts`-boundary cases at all, and their removal is
not yet guaranteed by the letter of §B.3.** This does not change the 11-true-
positive headline (contravariance + union-write + `as never` = 11 regardless),
but it means hono's Phase 1' green-build count could be 12-13, not a clean 11,
until §B.3 is reworded to state the alias-count test as the actual rule rather
than as three illustrative cases.

### 3.3 Phase 1' projected table (re-derived, not merely copied)

| Project | Today (gate diagnostics) | Phase 1' projected | All true positives? | Basis |
|---|---|---|---|---|
| fastify/demo | 3 | 0 | n/a | All 3 are array-invariance/`Awaited`-flip/cascade, all against `.d.ts`-declared knex types; trust-boundary fix (§B.2) applies cleanly, no ambiguity found |
| redux app | 7 | 1 | yes (`catch (e: any)`) | Tuple-invariance false positive is against `@reduxjs/toolkit`'s own `.d.ts` `Tuple`/`Middlewares` types — clean `.d.ts` case, trust-boundary fix applies without the R1 ambiguity; 4 cascades disappear with it; 1 array-invariance is a `.map()` result, closed by the freshness fix |
| zx | 4 (+1 lost) | 0 | n/a | Both witnesses (`core.ts:743` evolving array, `core.ts:889` array-in-fresh-object) are named, explicit freshness-rule instances the plan's construction 1/2 do cover directly (unlike R1) |
| hono | 35 | 11-13 | 11 confirmed true; 0-2 uncertain pending R1 | See §3.2 |
| zod | 41 | unknown (blocked) | — | Must pass Invariant 2's performance gate first; the 34 capacity diagnostics are not soundness statements at all |

This matches the plan's own §J.3 table for fastify (0), redux (1), and zx (0)
exactly. For hono, I confirm the 11 true positives but flag that the 24
remaining are not all provably closed by the letter of the current draft — a
correction to the plan's confidence, not to its headline number.

### 3.4 Full-plan projection (Phase 2-4), from the census in ledger 05 §6

Diagnostics-per-1000-lines is not directly computable for un-shipped rules
(no binary implements them), so this is a projection from measured *exposure*
(grep counts, hand-read samples) times an estimated fix-required fraction,
stated as a range, not a point estimate — same caveat the ledger itself uses.

| Rule | zod (6,338 ln) | hono (25,979 ln) | fastify (1,550 ln) | redux (1,491 ln) | zx (2,871 ln) | Dominant driver |
|---|---|---|---|---|---|---|
| `as` assignable-only | 135 sites, ~88% need a real change (~119 sites, 18.8/kloc) | 441 sites, ~88% (~388, 14.9/kloc) | 3 sites, ~2/kloc | 8 sites, 6 hand-classified as unchecked downcast/inference-gap (~7, 4.7/kloc) | 30 sites, ~26 need a change (~9.1/kloc) | Library code: 3-10x denser than app code |
| `any`→`unknown` | 277 tokens, >90% need real signature work (~250, 39.4/kloc) | 559 tokens, ~60% (~335, 12.9/kloc) | 1 token, negligible | 5 tokens, negligible | 75 tokens, unmeasured fraction, estimate ~50-60% (~40, 14/kloc) | zod's self-referential builder-chain `this`-return idiom (§3.5 below) |
| `!`/`!:` removal | 4 `!:`, 0 `!` | 18 `!`, 9 `!:` (~1/kloc) | 0 | 15 `!`, 0 `!:` (10.1/kloc) | 14 `!`, 9 `!:` (7.9/kloc combined) | React apps: nearly all one-line `assertDefined` fixes; `!:` has no codemod |
| Property invariance (declaration conformance) | +257 diagnostics measured by council v2 pre-blockage; unmeasured post-fix | 33 `readonly` keywords (1.3/kloc) — proportionally lower density than zod but every `extends`/`implements` narrowing a mutable property still needs a `readonly` redeclaration, not just literal sites | ~0 exposure | ~4 `readonly` keywords, low | ~2 `readonly` keywords, low | **This is the rule that dominates by migration cost, not by raw count** (see §3.6) |
| Excess properties / generic spread | 0 measured firings (17 spreads hand-read, none a bare type parameter) | 0 measured firings, low `satisfies` exposure (13) | low | low | low | Already shipped, confirmed cheap by direct measurement, not merely assumed |
| Throws inference/polymorphism | 6 catch / 17 throw | 68 catch / 150 throw, 0 `catch (e: any)` (already `unknown`-disciplined) | 4/3 | 4/3 | 12/27 | hono needs throws-polymorphism on its own middleware types before the feature is usable at all, not optional |
| Enum rules | not measured directly; low exposure expected (schema-library style code rarely uses numeric enums) | low, not counted separately | low | low | low | Low frequency everywhere in this sample |
| Detached `this` | not separately counted | 3 named lib surfaces (`setTimeout`, `Map.forEach`, `addEventListener`) reach this in every project via lib use, regardless of app-level `this`-passing style | same | same | same | Structural to how JS passes methods, not app-specific |

### 3.5 Which rule dominates, and is its fix acceptable

By **raw exposure**, `any`→`unknown` dominates: it is the single largest
per-1000-lines number in every library/CLI-shaped project (zod 43.7, hono
21.5, zx 26.1 tokens/kloc). But a large share of that count is not
"sloppiness" a mechanical codemod removes. I sampled zod's own idiom directly:
68 `as any` casts in `src/types.ts` alone follow one shape,
`ZodOptional.create(this, this._def) as any`, repeated at every schema
combinator method. This exists because the method's return type depends on
`this`'s exact runtime subtype flowing through a three-parameter generic
(`ZodType<Output, Def, Input>`) in a way TypeScript's polymorphic-`this`
support does not resolve without a cast. **This is not a migration cost the
plan's rules reduce — it may not be expressible in TypeScript's type system
at all, at any phase of this plan.** The plan does not name this risk; it
estimates ">90 percent of zod's `any` uses need real signature work" as if
signature work will eventually close it, without stating that some of that
work may hit a genuine expressiveness wall, leaving `unsafeCast` as a
permanent, not transitional, feature of a sound-compiled zod.

By **migration cost per site**, property invariance (declaration conformance)
dominates, as the plan's own text already half-acknowledges (K.2: "it remains
the plan's largest single item, not its cheapest"). Its cost is not proportional
to `readonly`-keyword density, because the fix is not adding a keyword where
one is missing — it is *auditing every subtype relationship in the codebase*
to decide whether a narrowed property is ever written through the supertype
view, which is non-local reasoning across a class/interface hierarchy, not a
line-by-line grep target. Council v2's own +257 number for zod, still
unverified post-fix, is the only hard data point, and it alone is larger than
zod's entire measured baseline diagnostic count today.

**Is the fix a code edit a team would accept?** For property invariance: yes,
in the common case (add `readonly` to an override, Kotlin's own precedent), but
it requires a real design decision at every site, not a mechanical rewrite —
comparable in kind to hono's `EventProcessor` redesign, not to a `sed` pass.
For `any`→`unknown` in a schema-builder library: partially — most sites can be
fixed with real generic-signature work, but a residual, possibly permanent,
share cannot be expressed without `unsafeCast`, and the plan should say so.

## 4. Findings, cooperative-alternative audit, and adoption story

### F1 — `as`-restriction and `any`/`unknown` are correctly cooperative in kind, but not in sequence (relax)

Every escape-hatch rule in §D reuses existing syntax (`unknown`, `as`,
`unsafeCast` as one new opt-in name) — none of them invents new grammar. That
is the right tier choice. But the plan's own supporting study
(`02-escape-hatches.md` §4.4, open question 10) explicitly warns: 27 percent
of sampled `as` sites are inference gaps that better inference removes for
free, and shipping the `as`-ban (Phase 2 item 4) before those inference
improvements land converts a fixable gap into permanent `unsafeCast` debt that
"will never be revisited." Nothing in v3's Phase 2 ordering (K.3) schedules an
inference-improvement item ahead of, or in the same change as, the `as`
restriction. **Verdict: relax the sequencing, not the rule.** Add an explicit
Phase 2 item, before the `as` restriction, for the inference improvements the
study already names (array/object literal contextual widening at a call site,
`Object.keys` on a closed record, branded-literal inference), and measure the
resulting drop in cast sites before the ban ships, the same discipline the
plan already applies to the array gate itself (§A.3 Invariant 2's "measure
before shipping" principle, not yet applied here).

### F2 — the freshness rule's prose and its three bullets disagree (tighten the spec, not the rule)

Detailed in §3.2/R1 above. The general test in §B.3 ("no other live binding...
can observe it before the widening") is broader than the three enumerated
constructions that follow it, and at least one real dogfood site (hono
`html.ts:82`) falls in the gap. **Verdict: tighten the spec.** Restate §B.3's
three "constructions" as what they already are in the surrounding prose — an
alias-count test (a value is fresh if it has exactly one live binding, no
closure capture, and no store into a longer-lived location before the
widening) — with the three bullets kept only as worked examples, not as the
exhaustive list an implementer would code against literally.

### F3 — the `Map`/`Set` lib-overlay fix is the right tier choice, but ships without the same trust-boundary proof the array fix required

Section B.6 correctly identifies that `Map`/`Set` need the identical
declared-site-variance mechanism as arrays, and correctly assigns it to the
lib overlay (data, not a new checker special case) rather than inventing new
machinery. This is real cooperation with the type system's existing
`getVariances` special-casing, extended rather than duplicated (§B.6: "extend
the same table... not a per-type special case hardcoded in the checker").
**Verdict: keep**, contingent on Open Question 2's own gate (re-measure zod
under the same 2x budget before merging) actually happening before ship, not
after — the plan says this, but K.1 item 7's acceptance criterion should be
worded as a hard blocker with the same force as item 6's, not a parenthetical.

### F4 — detached `this` (§G.1) is the cleanest example of "cooperation with the rest of the language" in the whole plan (keep, cite as the model)

It reuses an existing annotation (`this: void`, already legal TypeScript
syntax since 2.0) and only adds a new *relation*, not new grammar. It reopens
a hole v2 called permanent, using ledger 04's independent finding that three
lib surfaces (`setTimeout`, `Map.forEach`, `addEventListener`) already force
the plan's own lib overlay to decide what a bare method reference means
regardless. This is exactly the "prefer existing syntax over new" order the
council brief asks every rule to be checked against, done correctly here.
**Verdict: keep**, no changes.

### F5 — `flags enum` is the plan's one clearly justified new-syntax item (keep)

Checked against the preference order: could a lib fix or inference rule
distinguish "an enum used as a closed set" from "an enum used as a bitflag" at
the *declaration* without new syntax? No — the two need different write rules
(reject any non-member `number`, versus accept `|`/`&`/`^`/`~` combinations of
members), and nothing about the *use site* distinguishes them; only the
*declaration's own intent* does. Two independent precedents (Rust's
`bitflags!`, C#'s `[Flags]`) reached the identical conclusion for the identical
reason. **Verdict: keep**, and the plan's own sequencing rule (ship the range
gate and the carve-out in the same change, never separately, because this
compiler's own `TypeFlags`/`ModifierFlags`/`NodeFlags` are exactly the bitflag
idiom) is the correct safeguard.

### F6 — throws inference is the plan's most expensive item; a Result-type convention was the cooperative alternative, and v3 is right to reject it, but should say why

A userland `Result<T,E>` discriminated-union convention needs zero checker
changes and zero new syntax — TypeScript's existing generics and narrowing
already support it. It is the design several sound-adjacent ecosystems (Rust,
Gleam) use instead of typed exceptions. v3 does not consider it as an
alternative anywhere in §H. The reason to reject it is real and should be
stated: JavaScript's entire existing surface (every DOM API, every Node API,
`JSON.parse`, `fetch`) already communicates failure via `throw`, not via a
return value, so a `Result` convention cannot retrofit onto the mechanism the
ecosystem actually uses; it would create a second, parallel error-reporting
convention living alongside the one every dependency already emits, which is
the opposite of cooperation with the rest of the language. Given that,
targeting the existing `throw`/`catch` mechanism with inference (H.3 rule 2)
is the right, if expensive, choice — but the plan should say explicitly that
it considered and rejected the cooperative-looking alternative, and why,
rather than leaving a reviewer to wonder whether a cheaper option was missed.
**Verdict: keep the design, add the one paragraph of justification.**

### F7 — readonly-parameter inference and the `fresh` marker are correctly deferred rather than forced (keep, cite as the model of caution)

Both open questions (M.1, M.5) recommend measurement before a rule, citing the
array gate's own unmeasured-inference cost as the cautionary precedent. This
is the plan explicitly refusing to make the same mistake twice. **Verdict:
keep**, and treat this caution as the standing default for every future gate
this plan has not yet measured (overload unreachability, `for...in` lint,
`RegExpExecArray` retyping), not just these two named items.

## 5. Adoption story by project kind, and the dependency/project distinction

**Library (zod, hono).** Largest cost, confirmed by direct source
inspection, not just grep. zod is blocked entirely until the performance fix
(Invariant 2) ships and is re-measured; even then, its `any`-via-`this`
idiom (§3.5) may be a structural, not transitional, limit. hono's Phase 1'
true-positive set (11, confirmed, ±2 pending F2) needs real architectural work
(discriminated-union redesign of `EventProcessor`, response-builder
restructuring), realistically weeks, matching the plan's own 2-4 week
estimate. Phase 2's cast/`any` burn-down (441/559 tokens) is separate and
larger, and F1 above shows the plan's current sequencing wastes some of that
work on sites better fixed by inference first.

**React application (redux app).** Smallest real cost. 7 diagnostics collapse
to 1 (a two-line `catch` fix) once the trust boundary and freshness fixes
land, confirmed by my clean per-site re-derivation (§3.3) with no R1-style
ambiguity in this project's cases, because both its false positives are
against a genuine `.d.ts` (`@reduxjs/toolkit`'s `Tuple`), not sound-compiled
code. `!` removal is nearly free (`assertDefined` codemod for the dominant
`getElementById(...)!`/selector-hook shapes).

**Node service (fastify/demo).** Smallest cost of all five, and the one
project where the plan's central claim — false positives dominate today,
close entirely under Phase 1', and the one surviving diagnostic is a real bug
— holds cleanly and without ambiguity in my own re-check.

**CLI/tooling (zx).** Low-medium. All four Phase 1' false positives are the
named, in-scope freshness-rule shapes (evolving array, array-in-object), not
the R1-style edge case. Phase 2 cost is proportional to subprocess/shell
interop's own untyped-boundary density (30 casts, 75 `any`).

**Dependencies vs. projects (focus item 5).** Direct evidence from this
dogfood run: React, Node's own types, lodash, zod, express, and hono all pass
cleanly as **dependencies** once the target-declaration trust-boundary fix
(§B.2) lands — every false positive this ledger measured against a `.d.ts`
target (`@reduxjs/toolkit`'s `Tuple`, `knex`'s `order?: string`, `mswjs/data`'s
optional fields) is inert once that one fix ships, confirmed directly from
the raw diagnostics I inspected. The user's original concern ("many libraries
might not compile") was, in the *shipped* Phase 1 prototype, actually
manifesting as exactly this dependency-consumption failure — the
`c.currentNode` bug made a project reject its own array argument to a
library-declared parameter. v3 correctly identifies this as a bug in the gate,
not a reason to weaken the trust boundary. As **projects** compiled under
`--sound` themselves: hono needs weeks of real design work; zod is blocked
outright and may hit a permanent `any` floor; React and Node's own source were
not tested here (out of scope of this dogfood run) but the plan's own
`lib.dom.d.ts`/`lib.es5.d.ts` overlay numbers (2238 `any` tokens, only ~5%
closeable by an additive overlay) imply that compiling the DOM/Node lib
*surface itself* under `--sound` is not attempted anywhere in this plan and
should not be read as implied by the dependency-side success.

## 6. Realism verdict

**Partially met, with two named gaps, not a blanket "not met."**

Met: the plan's central adoption claim — that the shipped prototype's 86
percent false-positive rate is a bug-fixing problem, not a fundamentally
wrong design, and that fixing four mechanical defects (trust-boundary keying,
narrowing/conditional-type isolation, recursive freshness, scoped
`exactOptionalPropertyTypes`) turns three of four measurable projects into a
same-day or same-week adoption — holds up under my own independent
re-derivation from raw compiler output, not just from trusting the ledger's
prose.

Not yet met, two concrete gaps:

1. **The freshness rule's specification is narrower than its own stated test**
   (F2), and at least one real dogfood site (hono `html.ts:82`) falls in the
   gap this creates, meaning hono's own true Phase 1' count is not provably
   11 by the letter of the current draft, only by its intent.
2. **zod's `any`-via-polymorphic-`this` idiom may not be expressible under
   this plan at any phase** (§3.5), and the plan does not name this as a
   possible permanent limit for self-referential generic builder libraries —
   a real class of code (schema/query/fluent-API builders), not a zod-specific
   quirk. "Realistic across the board" needs either a design answer for this
   shape (a lib-level `this`-return marker, analogous to the `fresh` marker's
   own treatment of return values) or an explicit, honest statement that this
   class of library keeps a permanent, non-shrinking `unsafeCast` floor under
   sound mode.

## 7. Recommendation

**Revise, not rework.** The architecture is sound (invariance over
nominality, gates inside the existing checker, five-tier trust, purity and
no-asymptotic-change as standing invariants) and the Phase 1' fix list is
correctly triaged by measured value, confirmed independently in this review.
Three concrete changes before this plan is adopted:

1. Reword §B.3's freshness definition so the alias-count test is the rule an
   implementer codes against, with the three current bullets kept as examples,
   not the literal spec — closes F2 before Phase 1' claims "done."
2. Add an inference-improvement item to Phase 2, sequenced before or with the
   `as`-restriction, targeting the specific inference-gap shapes
   `02-escape-hatches.md` §2.4 already names, and re-measure the cast count
   drop before the ban ships — closes F1.
3. Add one paragraph to §H stating why a `Result<T,E>` convention was
   considered and rejected in favor of typed-`throw` inference (ecosystem
   cooperation, not expressiveness) — closes F6 — and one paragraph to §D.1 or
   the appendix naming the self-referential-builder `any` case as a possibly
   permanent limit, with an explicit decision on whether that is acceptable —
   addresses the zod gap in §6.

## 8. Confidence and unknowns

High confidence: the 90-diagnostic total and its per-project split (§3.1),
independently reproduced from raw compiler output by the same method the
ledger describes. High confidence: fastify and zx's Phase 1' projections
(clean, unambiguous `.d.ts`-boundary or named-freshness-shape cases). Medium
confidence: hono's exact Phase 1' count (11 true positives confirmed; 24
false positives, 11 of 24 confirmed by direct source read as the
`Array.isArray`-narrowing shape, the remaining 13 not individually source-read
this session, one of them — html.ts:82 — inspected and found ambiguous under
the current spec). Low confidence, explicitly flagged as unmeasured by the
plan itself and by me: the full Phase 2-4 diagnostics-per-1000-lines
projection in §3.4, which is a range estimate from exposure counts and hand
classification, not a run binary, for any rule beyond what the seven shipped
gates + Phase 1' already implement. Not verified this session: React's or
Node's own lib source compiled as a project under `--sound` (no such run
exists in this dogfood set); the zod `any`-via-`this` expressibility question
is argued from one file's pattern, not from an attempt to actually write a
sound-typed fix and see whether TypeScript's type system can express it.
