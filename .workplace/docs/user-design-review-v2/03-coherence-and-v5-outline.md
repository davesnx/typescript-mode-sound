# Coherence review: revision 2 against plan v4.1, and a v5 outline

Scope: the user's design, revision 2 (`user-design-v2/SOUND_MODE_DESIGN.md`,
23 rules, S1-S23) and its source collection (`user-design-v2/
TYPESCRIPT_UNSAFETY_SOURCES.md`, 69 sources). Compare revision 2 against
revision 1 (`user-design-gist.md`). Map revision 2 onto plan v4.1
(`sound-plan-v4.md`) and its evidence base, plan v3.10
(`sound-plan-v3.md`), and the 171-row ledger appendix. Propose a v5
outline. Read-only on the repository. No file here was written except
this one.

**Method note on the ledger cross-check.** Plan v3.10 almost never cites
a GitHub issue number directly (one exception found: #50559). Its 171
ledger rows come from the team's own code inspection and dogfooding, not
from importing this GitHub/Reddit search. So most matches below are
conceptual — same hole, different discovery path — not string matches.
Where a match is uncertain, this report says so instead of guessing.

---

## 1. Revision 2 against revision 1

Verified with a line-range diff for every rule and every front-matter
section, not by reading alone.

### Front matter

- **Scope statement reversed.** Revision 1: "This proposal doesn't add
  checked exceptions, nominal types by default, or automatic runtime
  checks." Revision 2: "This revision adds typed exceptions and
  error-handling checks, including Promise rejections." This is not a
  wording change. Revision 1 rules out checked exceptions; revision 2
  adds them as S16-S17.
- **New paragraph:** a runtime profile must state its stack/memory
  assumption or list catchable resource errors; "missing analysis
  produces `unknown` or an error, never `never`." No equivalent text in
  revision 1.
- **"Reading the examples" gains three new sentences:** `ts-proposal`
  blocks are design examples, not accepted syntax; every source has a
  coverage-table response; an example's `declare` is an external
  contract a real build must record as trusted or check.

### Per-rule diff, S1-S15

| Rule | Changed? | What changed |
|---|---|---|
| S1 | Yes | New paragraph: sound library returns `unknown` from `JSON.parse`/response parsing; a generic body type needs a checked decoder, not just a type argument. |
| S2 | Yes | "Syntax for one-sided predicates is still open" replaced by a proposed `x is T else F` form. New paragraph on inferring predicates only after proving both branches, with a worked example. |
| S3 | Yes | New: accessor read/write divergence rule (setter must accept every value a wider read type promises). New: tuple shape-preserving mutation rule (`sort`/`splice` reject, same-type tuples accept). |
| S4 | Yes | New paragraph: inner type parameters in a generic call signature stay symbolic (`Both<D>` example); cross-references S16 for thrown-value types. |
| S5 | Yes | New paragraph: inference must not grant write permission through nested generic calls or circular constraints (`keep<T>` example). |
| S6 | No | Byte-identical. |
| S7 | No | Byte-identical. |
| S8 | Yes | New paragraph: an index signature doesn't prove a key's presence (`Record<string,string>` to `Record<"k",string>` example). |
| S9 | No | Byte-identical. |
| S10 | Yes | New paragraph: object rest follows the same copy rules as spread, excluding only the actual removed keys; a rest type is not `T` or `Omit<T,K>`. |
| S11 | Yes | New paragraph: generic overloads must not be compared by erasing type parameters to `any` (`consume` example). |
| S12 | Yes | New paragraph: conditional distribution must recheck each branch's dependent constraint, not filter or broaden it; cites #63708. |
| S13 | No | Byte-identical. |
| S14 | No | Byte-identical, including the `Answers[K]` example v4.1 flagged as not witnessing its own rule. |
| S15 | No | Byte-identical. |

### The seven changes v4.1 proposed: none applied

| # | v4.1's proposed change | Result in revision 2 |
|---|---|---|
| 1 | Restate the `.d.ts` sentence with the two reducers (method bivariance, eOPT origin scoping) and the 1,075→15 diagnostic evidence. | **Not applied.** The `.d.ts` sentence under "How the compiler should apply this" is unchanged from revision 1. |
| 2 | Move S9 to Phase 2 with an exactness escape; cite the 116-diagnostic estimate. | **Not applied.** S9 is byte-identical to revision 1. |
| 3 | Add to S12: resource limits already report failure; the co-recursion assumption is standing infrastructure, not a guess; the deeply-nested cutoff ships only with an annotation escape. | **Not applied as proposed.** S12 did gain new text, but about a different problem (conditional-type distribution over dependent constraints, citing #63708), not the co-recursion/cutoff text v4.1 drafted. |
| 4 | Decide methods-readonly; replace "undecided" with the non-writable decision and its reasoning. | **Not applied.** S4 still reads "Whether methods become readonly by default is undecided." |
| 5 | Text repair: give S14's `answer` example a conditional return type so it witnesses the rule. | **Not applied.** The example is unchanged; `Answers[K]` still doesn't demonstrate the hole for an unconstrained `K`. |
| 6 | Text repair: add to S5 that a readonly source must never satisfy a mutable target even at identical value types. | **Not applied as proposed.** S5 did gain new text, but about inference losing readonly through generic calls (matching #63666), not the same-type readonly-into-mutable sentence v4.1 drafted. |
| 7 | Text repair: add to S8 how a "dense" fact propagates (literals with no elisions; lib methods that build from an already-dense source). | **Not applied as proposed.** S8 did gain new text, but about dictionary key presence (matching #29698/#62796), not density propagation. |

**Reading this pattern.** Four of the seven proposed changes (#1, #2, #4,
#5) touch spots the user left completely untouched. The other three
(#3, #6, #7) touch spots where the user *did* add new text — but text
answering a different, newly-found source, not the text v4.1 drafted.
Revision 2 was written from the 69-source collection, independently of
v4.1's own findings. The two documents grew in parallel, not in
sequence.

### "How the compiler should apply this"

- New paragraph after "Existing libraries will need compatible types...":
  "Type relations cover values, writes, receivers, generic variables,
  and effects. Flow analysis tracks mutation and initialization. The
  sound library supplies error, Promise, tuple, enum, and numeric
  contracts. Resolver and emitter tests cover runtime behavior..."
- Build steps grow from 5 to 7: step 3 drops "element reads," gains
  "initialization analysis"; step 4 is reworded ("key-presence
  tracking," "generic constraints"); two new steps (5: typed throws and
  Promise obligations; 6: enum/numeric/resolver/decorator/Proxy rules)
  are inserted before the final "test combinations" step; that final
  step changes from "decide whether ownership types are needed" to
  "broaden ownership and effect inference only with evidence" — a
  policy, not an open question, and one that happens to match v3.10's
  own Section M recommendation without citing it.
- **Step 2 is untouched**, still "Fix unchecked operations, writable
  variance, methods, and readonly together" — the exact sequencing
  v4.1's own evidence (K.3 item 4) says is wrong, because shipping the
  `as`-restriction before inference improvements land turns a fixable
  gap into permanent `unsafeCast` debt. This conflict is unresolved,
  not newly created.

### "What would verify it"

- New paragraph listing acceptance-test groups for every S16-S23 rule
  (throws, Promise adoption, construction escape, decorators, module
  cycles, merged members, enum flags, numeric refinements, proxy traps).
- Final paragraph rewritten: "15 points" becomes "the rules"; "operations
  and mutation" becomes "operations, mutation, initialization, and error
  propagation"; the old list ("Initialization, declaration merging,
  enums, receiver binding, prototype tests, reflection, and host APIs
  also need coverage") is replaced by "Unsupported cases must be
  rejected or cross a named boundary. Full source coverage below means a
  design response exists, not that the compiler is finished..." — a
  pointer to the new coverage table, not a restatement of the old gap
  list.

### "Prototype status and open decisions"

The first two paragraphs (source inspection, seven paired cases) are
unchanged. **The bulleted "Still to decide" list is deleted outright**
and replaced by one paragraph: "This revision adds the previously
missing policies... choose the first library and runtime profiles...
General ownership inference, arbitrary decorators, and arbitrary typed
proxies remain restricted..." Two consequences worth naming for the
parent:

1. **Performance is no longer tracked as an open question anywhere in
   the document.** Revision 1's list had "Time and memory budgets, and
   which prototype checks can be kept after verification." Revision 2
   drops it and adds nothing in its place. v4.1's whole cost-review
   contribution (the 2x wall/RSS invariant, the eleven-project numbers,
   the named `zod-openapi` exception) now has no open-question slot to
   attach to in revision 2's own structure.
2. **Decorators appear for the first time**, in the closing sentence
   ("arbitrary decorators... remain restricted"). Revision 1 never
   mentions decorators. This lines up with S18's new decorator
   paragraph and with v3.10's own decorator findings (ledger 04 M74/M75,
   G.1, G.7), described below.

### "Coverage of the collected sources" — entirely new

A 69-row table, `[Source] | Rule | Response`, mapping every main entry
in the source collection to one or more of S1-S23. This section does not
exist in revision 1 at all. See Section 4 below for how it checks
against the ledger.

### References

Byte-identical. The 17 footnote links are unchanged; none of the dozens
of GitHub issues cited inline in S16-S23 or the coverage table were
added as footnote links.

---

## 2. Mapping A: S16-S23 onto v4.1/v3.10 and the ledger

| Rule | v3.10/ledger section(s) | Build status | Conflict or gap |
|---|---|---|---|
| S16 (typed throws) | H.1-H.3 (Zig-shaped `throws T`, inferred locals, throws-polymorphism); D.8 (forced strict family, why typed exceptions were dropped from v4.1's spine: 13 of 285 catch clauses annotated). | Designed only, Phase 3. Zero dogfood measurement anywhere. | **Direct conflict, sharper than the v4-outline review's conflict 2.** v4.1 didn't just leave §H out of the spine — it demoted it "from a phase to an appendix note" on explicit corpus evidence. Revision 2 reverses that and makes S16 stronger than §H: v3.10's rule 2 requires an explicit `throws` clause only on a *recursive* function with no clause; S16 requires one on every *export* and exported callback type, a much wider mandatory-annotation surface. Needs a parent decision: keep §H's inference-first framing, or adopt S16's export-level requirement, with new cost measurement either way. |
| S17 (Promise rejections) | H.2 (`Promise<T,E=unknown>` toggle, named "still the riskiest single item in the whole plan," decoupled from Phase 3 for that reason). | Designed only, sketch-level. Zero dogfood measurement. | **Real gap, much larger than H.2's scope.** H.2 is a one-paragraph toggle description. S17 specifies combinator semantics (`all`/`race`/`any`/`allSettled`), executor rules, partial-transfer tracking through iterators, and a non-transfer rule for a `finally`-returned value — none of which H.2 attempts. If H.2's narrower version was already "the riskiest item," the larger S17 needs its own risk classification, not inheritance of H.2's Phase 3 slot. See v5 decision list. |
| S18 (initialization) | G.1 (detached `this`, gated behind a measurement pass); G.2 (base constructor calling an overridden method, ledger 01 C3); the decorator/`super()` paragraph maps to M74, M75, G.7, K.5. | Designed only, Phase 2 (G.1/G.2); decorator half Phase 4 ("ban deferred," per appendix M74). | **Sequencing gap, not a content conflict.** S18's own example is G.2's own witness, verbatim in spirit. But S18 folds decorator-ordering enforcement into the same rule with no phase distinction, while v3.10 defers exactly that to Phase 4, the last phase. S18 is also broader than G.2: G.2 covers virtual dispatch during construction only; S18 additionally requires "a verified construction-safe contract" for *any* escape of a partially-built receiver (storing it, publishing it), which no v3.10 mechanism builds yet. |
| S19 (merged members) | G.7 (interface/class merging, "restricted to trusted ambient declarations," Phase 2, ledger 01 C13); M9 (a sound module's own interface augmented externally). | Designed only, Phase 2, unchanged since v2. | No real conflict. Close match, including the "class/namespace and module merging follow the same rule" sentence. |
| S20 (module pairing) | D.9's M50 (`types`/`exports` condition mismatch: "resolve twice... report a mismatch," decided as a warning, not a hard build error, for adoption reasons). | Designed only, Phase 2, report-only. | **No real conflict — closer match than the framing suggests.** S20's "a diagnostic or an explicit untyped boundary, not permission to pick another runtime condition" matches D.9's own warning-not-error decision. What S20 does *not* mention: M51's correction that a `references` entry always resolves to a sibling's built `.d.ts`, never its source — a related but separate module-resolution fact with real adoption cost (3.4x wall/4.1x RSS to route around it). Flag as an omission, not a conflict. |
| S21 (enums and flags) | I.1-I.2 (numeric-range gap correctly scoped to non-literal values, not bare literals; `flags enum` declaration-site syntax); I.3 (reverse map `\| undefined`, M40). | I.1/I.2 designed, Phase 2, sequenced together on purpose (shipping the range gate first breaks the compiler's own `TypeFlags`/`ModifierFlags` fields). I.3 designed, Phase 2. | **Real design conflict.** v3.10's `flags enum` is a *declaration-site* form — you declare a new kind of enum, and `\|`/`&`/`^`/`~` on its members stay typed as that enum. S21's `Flags<E>` reads as a *type-level domain* layered over an ordinary enum via "checked flag helpers" — closer in shape to S22's numeric refinements (`SafeInteger`, `Integer`) than to a new declaration form. These are two different mechanisms for the same problem. S21 also improves on I.3 (proving presence for known emitted members, not just `string \| undefined` uniformly) — an upgrade v3.10 never designed. |
| S22 (numeric refinements) | M43 ("`Number(x)`/`parseInt` `NaN` footgun — **Out of scope**, correctness trap, not a type violation"). | **None.** v3.10 explicitly ruled this out of scope. | **Sharpest reversal in the whole comparison.** Not an unbuilt gap — a decided exclusion, now reopened. S22 elevates the topic to seven new intrinsic types with arithmetic-overflow rules. Zero existing mechanism, zero measurement, and the prior decision runs the other way. |
| S23 (typed proxies) | M22 (`Proxy<T>`/`ProxyHandler` holes: Tier A retypes the constructor to `unknown`, Tier B retypes handler inputs to `unknown` — making an *untyped* proxy opaque). | Tier A built and shipped; Tier B designed, Phase 2. | **Real gap.** M22's fix is "make it opaque." S23 asks for the opposite: a verified contract for *typed* proxies across all trap kinds (get, set, has, delete, describe, define, own-keys, prototype ops, call, construct). Nothing in v3.10 attempts a typed-proxy contract; M22 only ever aimed at the untyped case. |

**Front-matter concepts with no v3.10 counterpart at all:**

- **Runtime profile.** v3.10's trust tiers (A.2) describe *library*
  trust; nothing describes *runtime resource-failure* trust (stack
  depth, memory). New concept, no design started.
- **"Missing analysis produces `unknown` or an error, never `never`."**
  Consistent with v3.10's existing discipline elsewhere (S12's "report
  failure rather than assume compatibility," already built for
  `TS2589`/`TS2859`), but never stated as a project-wide principle in
  v3.10. Worth adopting as a stated principle, not new mechanism.
- **`ts-proposal` blocks and the coverage table as a specification
  device.** Editorial, not a checker mechanism. No conflict.

---

## 3. Mapping B: v4.1 mechanisms absent from S16-S23's text

These are v4.1's built/measured mechanisms. None of them attach under
S16-S23 as new evidence — that evidence base is entirely S1-S15. Two
findings are worth stating plainly rather than forcing each mechanism
into an S16-S23 slot it doesn't fit:

**Finding 1: S16-S23 keeps re-describing the trust-tier system without naming it.**
S16 ("a library declaration without an error contract means
`unknown`"), S20 ("record it as an assumption for external packages"),
S22 ("trusted or verified predicates... establish these types"), and
S23 ("a verified or trusted contract for exposed reads...") are all
describing v3.10's existing five-tier trust architecture
(`declared`/`wrapped`/`attested`/`checked`/`inferred`/`unsafe`, §A.2)
and its trust report, in different words each time, without citing it
once. This is a naming gap in revision 2, not a missing mechanism — v5
should point every one of these sentences at the one existing
architecture instead of letting each rule reinvent "trusted"/"verified"
language independently.

**Finding 2: synvar is the plausible mechanism for S16's error-type covariance, unbuilt for that case.**
S16's "error types are covariant: a replacement may throw fewer values,
not more. Preserve this through callbacks, overloads, constructors, and
overrides" is exactly the kind of variance computation synvar (B.2.1)
already does for parameter/return types, extended to a new position
(the thrown-value type). Worth naming as the natural fold-in target,
with an open question: does synvar's syntactic, declaration-site
approach generalize to a throws-position without a new relation walk,
or does it need new design work first?

For the rest, disposition against S16-S23 specifically:

| Mechanism | v4.1 home | Disposition against S16-S23 |
|---|---|---|
| Freshness carrier (§B.3/K.2) | S3, S15 | No plausible attachment; Promise/throws/enum/proxy semantics don't involve construction-site freshness. |
| Syntactic declaration-site variance (synvar, §B.2.1) | S3, S4 | See Finding 2 above (S16). Also plausibly relevant to S4's new inner-generic-call-signature rule (below). |
| Value-flow relation, argument second pass (§B.2) | S1, S3 | No direct attachment; S20's "resolve twice and compare" is a different, already-built mechanism (D.9), not this one. |
| Crash-safe array/tuple identity (R4, §B.2.2) | S3 | No attachment. |
| `inferred` trust tier for JS/JSDoc (§A.2, D.8) | S1 | Relevant only as part of Finding 1 (the trust-tier system as a whole). |
| Monorepo composition facts (D.9) | "how the compiler applies this" | Directly relevant to S20 as an *omission* — see Mapping A. |
| The `checked` marker (§A.2, K.1 item 10) | S1 | Part of Finding 1. |
| Harness rules (crash detection, per-package reporting, fresh buildinfo) | "what would verify it" | Not mentioned for S16-S23's new acceptance-test groups; the same discipline will be needed and should be stated once, not per rule. |
| Performance invariants and the named exception (`zod-openapi`) | "what would verify it" | No plausible attachment; this is S1-S15/array-invariance-era evidence specifically. |
| Eleven-project dogfood numbers (§J) | "measure... on real projects" | None of the eleven projects were measured against any S16-S23 rule. Stated plainly: this is a zero, not a gap to fold in. |
| `UnsafeVariance<T>` (D.12) | S1, S3 | **Asymmetry worth flagging.** S1-S15 rules generally pair a strengthening with a counted, named escape (`unsafeCast`, `UnsafeVariance<T>`). S16-S23 mostly rely on "defaults to `unknown`, never `never`" instead of a comparable named escape. Whether that absorbing-default is an adequate substitute for a counted escape is an open design question. |
| The `x?: T \| undefined` codemod (F.6) | S9 adoption | Not relevant directly, but S16-S23 will need its own migration tooling (for example, adding `throws` clauses to existing exports) that nothing designs yet. |
| Per-file sound level, two mechanisms (D.11) | "how the compiler applies this" | Not mentioned for S16-S23 at all; an incremental adopter migrating typed exceptions file-by-file needs the identical mechanism, unaddressed. |
| `Array.isArray`/`new Array(n)` lib fixes (D.5) | S8 | No attachment. |

---

## 4. Coverage cross-check: 69 sources against 171 ledger rows

**Caveat, stated once rather than per row:** matches below are
conceptual. Given the scale (69 × 171), this is a careful pass, not an
exhaustive proof for every pair. Uncertain rows say so.

### (a) Sources an existing ledger row or section already covers

| Topic | Sources | v3.10 section(s) |
|---|---|---|
| Typed exceptions, catch, Promise rejection | #13219, #23060, #56365, #57943, #20024, #39680, #17440, #6283 | H.1-H.4 |
| `useUnknownInCatchVariables` (already shipped) | #41016 | D.8 (forced strict family); the 13/285 catch-clause census |
| Assertions/JSON/library `any` | #26188, #60899, #52777, #28586 | D.5 (M10, M11), A.2 (the whole trust-tier `sound` option), D.2 |
| Predicate body verification | #57436, #57676 | D.7 |
| Mutable references, readonly, variance | #51336, #13347, PR #58296, #57783, #33911, #43462, #40316, #62482 | B.1-B.9; the S3 Decision text on inheritance (v4.1) covers #62482 specifically |
| Control flow / getters | #9998, #56899 | C.2; N24 |
| Indexed access | PR #39560 | F.7 |
| Object shape/spread/reflection | #10727, #50559 (exact, cited by number in v3.10 body text and appendix N18/N19), #9726, #38520 | E.1-E.3, E.8; #12936 covered as an acknowledged open gap, not a built fix |
| Overload return checking | #13225 | G16 (F.8) |
| Generic returns / index-signature writes | #60700, #60703 | Covered by v4.1's own S14 adoption (B.5 extended), not a pre-existing ledger row |
| Recursive comparison order | #44572 | B.2.1 (synvar), the mechanism synvar was built to solve |
| Readonly lost through inference | #63666 | Already an open item under S5 in v4.1/council text ("a different path to losing readonly") |
| Class construction / receivers | #62917, #56810 | C3/G.2 |
| Receiver typing | #7968, #44513 | G.1 (exact match, `this: void` mechanism) |
| Proxies, merging, module resolution | #20846, #48439, #50762 | M22, C13/M9, M50 — all three exact |
| Enums, numeric | #26362, #42080 | I.1/I.2 (G28), I.3/M40 (exact, with explicit provenance: #42080 corrected an earlier local research note) |
| NaN/numeric safety | #28682 | M43 — covered, **but the existing verdict conflicts with revision 2's S22** (see Mapping A) |

Roughly 40 of the 69 main sources land on an existing ledger row or
section this way, at varying confidence.

### (b) Sources new to the team (no existing ledger row found)

| Source | Topic | Note |
|---|---|---|
| #26981, #15048 | Predicate subtyping / one-sided predicates | Already flagged as a gap by the earlier v4-outline review (its "gap 4"), still uncovered |
| PR #57465, #17253 | Inferred predicates (TS 5.5); generic `instanceof` introducing `any` | Not previously flagged at all |
| #33481, #34975, #13320 | `instanceof`/structural mismatch; `in`-narrowing on a union; TDZ via closure | Uncertain — no ledger row found, but ledger 02 (N-series) was read only through its appendix summary, not in full |
| #29698, #62796 | Required-dictionary-key presence | Confirmed new — drives revision 2's own new S8 paragraph |
| #13043, #58552, #62447 | Hidden optional/rest parameters | Already the v4-outline review's "gap 1" (S7 as a whole) |
| #50050, #26631 | Generic overload comparison erased to `any` | Confirmed new — drives revision 2's own new S11 paragraph |
| #63677 | Generic call-signature variance | Confirmed new — drives revision 2's own new S4 paragraph |
| #63708 | Conditional distribution over dependent constraints | Confirmed new — a 2026-09-16 upstream fix, postdates v3.10/v4.1's own research; drives revision 2's own new S12 paragraph |
| #27899 | Static-member definite initialization | Uncertain — no ledger row found specifically for static fields (distinct from G.2's instance-field case) |

**Approximately 17 of the 69 sources are new to the team**, at varying
confidence. Five of them (#29698/#62796, #50050/#26631, #63677, #63708)
are traceable directly to specific new paragraphs in revision 2 — the
user built new rule text from these sources, independently of any
ledger or council finding.

### (c) Ledger rows with no source in the collection

This is the larger, more important finding. Counting only *exact*,
one-to-one row matches (not whole-section credit), around 8-10 of the
171 ledger rows have a direct counterpart above: C3, C13, M9, M22, M40,
M43, M50, N18, N19. Even reading generously — crediting a whole cluster
of related rows to one topic's sources (for example, crediting C5/C6/C19
to #43462, or G21/G22 to #40316) — well over 100 of the 171 rows have no
counterpart anywhere in the 69-source collection.

**Why: the two evidence bases were built by different methods.** The
ledger comes from the team's own inspection of `lib.d.ts` and real-code
dogfooding — a bottom-up method that finds things like "`Object.assign`'s
fourth overload returns `any`" (M12) or "a computed-key object literal
gains an implicit index signature" (C9), which nobody would post to
GitHub as a soundness bug. The 69-source collection comes from a
top-down GitHub/Reddit search for reported unsoundness — a method that
finds well-known, previously-discussed holes (readonly, variance,
enum ranges, Proxy typing, module-exports mismatch) but has no way to
surface an internal lib-typing detail nobody has publicly complained
about. The two methods overlap heavily on well-known topics (mutable
references/variance, proxies/merging/modules, enums) and barely overlap
on everything else (most of ledger 01's C-series, nearly all of ledger
02's N-series beyond the two CFA items above, nearly all of ledger 03's
G-series beyond the overload/recursion items, and the bulk of ledger
04's M-series lib-typing catalog).

**Recommendation for the parent:** the source collection should not try
to "catch up" to the ledger's internal-lib-typing rows — those need
code inspection, not search, and the ledger already has them. The
source collection's real value is the small set of genuinely new
issues in (b) above, plus independent confirmation for the rows in (a).

### Coverage-table rule-column spot check

The task of checking whether each source's assigned rule text actually
supports its stated response, spot-checked rather than exhaustively
verified. Two imprecisions found:

- **#41016 tagged S1, S16** ("Retain unknown catches where no narrower
  contract exists"). S1's own text never mentions catch variables at
  all; only S16 supports this response. The S1 tag looks like an
  over-broad cross-reference.
- **#17253 tagged S1, S9** ("Generic instanceof narrowing cannot
  introduce usable any"). S9's closing sentence on `instanceof` runs the
  opposite direction (a structural match not proving `instanceof` true,
  not `instanceof` introducing `any`). Both tags are loose.

Everything else spot-checked (#55733, #63677, #62482, and the exact
matches in (a) above) supports its stated rule with real, on-point text.
Two loose tags out of a large table is a minor finding, not a
structural problem with the coverage table.

---

## 5. The v5 outline

**Spine: keep revision 2's structure and numbering as-is** — front
matter, reading the examples, S1-S23, "how the compiler should apply
this," "what would verify it," "coverage of the collected sources,"
"prototype status and open decisions," references. Under each S-point,
carry v4.1's four labeled blocks forward: Mechanism, Measured, Cost,
Decision, Open. v3.10 stays the evidence appendix, cited by section
number, not copied in.

**The one structural fact that governs this whole outline:** revision 2
added new example material to eight of the original fifteen rules (S1,
S2, S3, S4, S5, S8, S10, S11, S12), on top of adding S16-S23 whole. Every
one of those eight additions needs its own new block — v4.1's existing
blocks for S1-S15 cover the *old* text only. Roughly half of the new
material (S1, S2, S3's accessor half, S5) responds to sources the team
already knew about or has partial mechanism for. The other half (S3's
tuple half is a partial exception — see below; S4, S8, S11, S12) is
driven by sources with no existing ledger row at all, and needs new
design plus new measurement, not just a fold-in pointer.

### Front matter

- Keep revision 2's text. Add one paragraph resolving the checked-
  exceptions reversal: v4.1 dropped §H to an appendix note on explicit
  corpus evidence (13 of 285 catch clauses annotated); revision 2 now
  makes S16-S17 core, mandatory, and stronger than §H ever was.
  **Decision for the parent:** accept the reversal and commit to
  measuring S16-S17 properly, or ask the user to reconcile it with the
  corpus evidence first. Evidence: v4.1's own catch-clause census; H.1's
  own finding that throws-polymorphism is "not optional... for this
  plan to be useful on real code" (hono's middleware chains).
- Add one sentence naming the runtime-profile concept as new,
  unaddressed by any existing mechanism (see Mapping A).
- Add one sentence: performance tracking has no open-question slot
  left in revision 2's own structure (see Section 1 above). **Decision:**
  restore a performance question to "Prototype status," or state
  explicitly that v5 tracks cost only in the appendix from here on.

### S1. Make unchecked operations explicit

- Carry v4.1's blocks forward unchanged for the original text.
- New block for the JSON.parse/`Response<T>` paragraph: **Fold-in**
  D.5 Tier A (M10 `JSON.parse(...): unknown`, M11 `Body.json():
  Promise<unknown>`), already built and shipped. **Decision:** confirm
  the "checked decoder or recorded external promise" language matches
  what a `checked`-tier declaration already requires under A.2, or
  needs a new manifest entry.

### S2. Check type predicates

- Carry v4.1's Mechanism/Open blocks forward for D.7.
- **This closes half of v4.1's own "Open" item.** v4.1 flagged one-sided
  predicate syntax as undecided in both documents. Revision 2 now
  proposes `x is T else F`. **Decision:** adopt this syntax, still with
  no mechanism built and no dogfood evidence — this moves the item from
  "syntax undecided" to "syntax proposed, unmeasured," not to "closed."
- New block for the inferred-predicate soundness paragraph
  (`isString`/`isShortString`): no existing mechanism. **Open:** new
  design, matching PR #57465's own "explicit return annotations are
  excluded from inference" scope note — confirm this proposal doesn't
  silently widen what PR #57465 already shipped upstream.

### S3. Make writable types invariant

- Carry v4.1's Mechanism/Measured/Decision blocks forward for the
  original array/tuple/property invariance text — the best-measured
  part of the whole plan.
- New block, accessor divergence: **Fold-in** B.9 (ledger 01 C5/C6,
  Increment 2 — designed, not yet built).
- New block, tuple shape-preserving mutation: **Fold-in** F.2/F.9
  (ledger 03 G21/G22). Note for the parent: G22 is tagged "Phase 1'" in
  the appendix, v3.10's built-and-measured tier — **confirm whether the
  `sort`/`splice` rejection is already covered by the shipped tuple
  dispatch fix**, before assuming this needs new work. This is the one
  piece of new S1-S15 material that might already be built.
- **Decision, carried from the earlier v4-outline review, still open:**
  does B.4's allowance for a subtype to narrow a mutable property to
  `readonly` collide with S3's own inheritance clause? No acceptance
  program has tested the upcast-then-write case either way.

### S4. Check methods like functions

- Carry v4.1's Mechanism/Decision/Open blocks forward.
- **Decision needed, not yet made:** methods-readonly is still
  "undecided" in revision 2's own text, even though v3.10 appendix C7
  already has a decision with reasoning. v4.1's proposed change #4 was
  not applied. Restate the question for the user directly rather than
  silently overriding it a second time.
- New block, inner-generic-call-signature variance (`Both<D>`): **Fold-in
  candidate** B.2.1 (synvar), per Mapping B Finding 2. **Open:** does
  synvar's declaration-site computation already reach call-signature
  comparisons with inner generics, or does this need new design and a
  fresh spike, matching the discipline every other synvar extension in
  this project got?

### S5. Enforce readonly in assignments

- Carry v4.1's Mechanism/Decision/Cost blocks forward.
- **v4.1's proposed change #6 (a readonly source must never satisfy a
  same-type mutable target) is still needed and still not written down
  anywhere in revision 2.** The new inference paragraph answers a
  different, related question (#63666, readonly lost through nested
  generic inference), not this one. Both stay open, separately.
- New block, inference-preserves-readonly: **matches a known open
  item** (v4.1/council text already named #63666 under S5). No
  mechanism, no measurement. **Decision:** schedule alongside S3's
  freshness-carrier work, since both concern what a generic call is
  allowed to do to a readonly fact.

### S6. Forget narrowings after possible mutation

No change from revision 1. Carry v4.1's blocks forward unchanged. Open
decision (effect-based relaxation vs. C.2's stricter rule) stays exactly
as v4.1 left it.

### S7. Keep optional parameter information

No change from revision 1. **Fold-in: nothing, still** — the earlier
review's "gap 1" stands untouched. Carry v4.1's Mechanism/Measured/Cost
blocks forward (511 sites measured, 0 diagnostics, arity-hiding
representation cost named as the real cost).

### S8. Include missing array elements

- Carry v4.1's blocks forward for the `new Array(n)` and
  `noUncheckedIndexedAccess` halves.
- New block, dictionary key presence: **no fold-in exists.** This is a
  sixth item in the "real gap in v3.10" family alongside S7, S9, S11
  (generic half), and S14 (index-write half). **Decision, for the
  soundness reviewer:** design the presence-tracking mechanism the
  `Record<string,string>`→`Record<"k",string>` example needs, then
  measure it with the same discipline every other rule in this project
  got before shipping.

### S9. Account for properties hidden by a type

No change from revision 1. Carry v4.1's Decision/Open blocks forward
(Phase 2, exactness escape, 116-diagnostic estimate) even though v4.1's
proposed change #2 text was never pasted into revision 2's own body —
the underlying analysis still applies to the unchanged rule text.

### S10. Type spread as an overwrite

- Carry v4.1's Mechanism/Measured/Decision blocks forward for the
  spread half.
- New block, object rest: **Fold-in candidate** E.1/E.2/E.8, since
  Section E's own name and the "internal rest type" language already
  used elsewhere in this project's cost review suggest rest is already
  modeled as spread's dual. **Open, unverified by this report:**
  confirm with a direct read of the full Section E text whether object-
  rest exclusion (keeping `"a" | "b"` as one excluded key, not both) is
  already built, before assuming new design work is needed.

### S11. Check each overload's promise

- Carry v4.1's Mechanism/Measured/Decision blocks forward for the
  non-generic overload half — this is conflict 4 from the earlier
  v4-outline review, still unresolved (v3.10's union-of-returns
  mitigation is a stated permanent limit; the user's own example
  already defeats it).
- New block, generic overload erasure (`consume` example): **no
  fold-in exists.** Confirmed new from #50050/#26631. **Decision:**
  this is a second, independent design task from the non-generic half
  above, not an extension of F.8 — F.8 never touches generic erasure at
  all.

### S12. Don't guess when recursive checking gets stuck

- Carry v4.1's Mechanism/Measured/Decision blocks forward — the most
  measurement-dense fold-in in the whole outline (A.3, B.2.1, the
  co-recursion assumption, the deeply-nested cutoff with its annotation
  escape).
- New block, conditional distribution over dependent constraints: **no
  fold-in exists.** Confirmed new from #63708, a fix that merged
  upstream on 2026-09-16, after this project's own research closed.
  **Decision:** treat this as a new design item, not folded into the
  existing recursive-comparison machinery — distribution over dependent
  constraints is a different mechanism from the co-recursion assumption
  and the instantiation-depth cutoff.

### S13. Preserve discriminated unions when writing

No change from revision 1. Carry v4.1's blocks forward unchanged.

### S14. Check generic reads and writes against the actual type

No change from revision 1, including the un-repaired `Answers[K]`
example (v4.1's proposed change #5 was not applied). Carry v4.1's
Mechanism/Decision blocks forward: the return-position half is adopted
via B.5's extension; the index-signature-write half is a real gap,
still open, still needing the "does this key collide with a known
specific key" tracking neither S9 nor S14 has designed yet.

### S15. Distinguish a copy from a shared array

No change from revision 1. Carry v4.1's blocks forward unchanged — the
second-most measured mechanism in the whole plan, no open decision on
the mechanism itself.

### S16. Track thrown values and require handling or propagation

- **Fold-in pointers:** H.1 (throws-polymorphism priority, hono
  evidence), H.3 rules 1-6 (the base design S16 mostly restates, with
  the export-annotation requirement widened — see Mapping A), D.8 (why
  §H was dropped from v4.1's spine).
- **Decision 1 (headline):** does S16-S17 replace v3.10 §H wholesale, or
  does §H's inference-first, catch-clause-frequency evidence constrain
  how S16 is scoped? Evidence: the 13/285 catch-clause census; H.1's
  hono finding.
- **Decision 2:** Finding 1 in Mapping B — point S16's "library
  declaration without an error contract means `unknown`" at the
  existing five-tier trust architecture (A.2) by name, rather than
  restating it.
- **Decision 3:** Finding 2 in Mapping B — scope a synvar extension for
  error-type covariance, or design a separate mechanism.

### S17. Type Promise rejections and track who handles them

- **Fold-in pointer:** H.2, stated as v3.10's *narrower, already-flagged-
  risky* sketch of the same idea, not a settled mechanism.
- **Decision (headline):** is S17's handling-obligation system (far
  larger than H.2's toggle) still a Phase 3 item, or does its scope
  now demand its own phase, later than Phase 3, with a dedicated
  measurement round first? Evidence: H.2's own risk classification of
  the *smaller* version already named it "the riskiest single item in
  the whole plan."
- **Open:** the runtime-profile concept this section's own error
  contracts depend on (front matter) has no design anywhere.

### S18. Require initialization before observation

- **Fold-in pointers:** G.1 (detached `this`, gated behind a measurement
  pass), G.2 (base-constructor virtual call, ledger 01 C3), M74/M75/K.5
  (decorator ordering, Phase 4).
- **Decision:** should decorator-ordering enforcement stay inside S18's
  single rule, or keep v3.10's own Phase 4 deferral, given decorators
  were measured harmless in dogfood round 2 and nothing forces urgency?
- **Open:** the general "verified construction-safe contract" for any
  escape of a partially built receiver (not just virtual dispatch) has
  no mechanism anywhere. New design, beyond G.1/G.2's narrower scope.

### S19. Require implementations for merged class members

- **Fold-in:** G.7, M9, ledger 01 C13. Close match, no open decision.

### S20. Pair types with the selected runtime module

- **Fold-in:** D.9's M50 (report-only, warning-not-error, already
  matches S20's own wording).
- **Open, not a conflict:** add the M51 correction (a `references`
  entry always resolves to a sibling's built declaration, never source,
  at real measured cost to route around) under "how the compiler
  applies this," since S20's text doesn't reach it.

### S21. Separate enum members from arbitrary numbers and flags

- **Fold-in:** I.1/I.2 (numeric-range gap, correctly scoped; the
  sequencing requirement that the range gate and the bitflag carve-out
  land together), I.3/M40 (reverse map).
- **Decision (headline):** `flags enum` (a declaration-site form,
  already argued from Rust/C# precedent in I.2) versus `Flags<E>` (a
  type-level domain over an ordinary enum, closer to S22's refinement
  style) are two different mechanisms for the same problem. Pick one.
  Evidence: I.2's own precedent argument; no cost data exists for
  either form yet.
- **Decision:** confirm S21's reverse-map presence-proof upgrade (over
  I.3's blanket `string | undefined`) as an intentional strengthening,
  not an oversight — no v3.10 mechanism builds it yet.

### S22. Add checked numeric refinements

- **Fold-in:** none. M43 ruled this out of scope; nothing else exists.
- **Decision (headline):** reverse M43's exclusion outright, given zero
  cost data either way? Evidence for the reversal: the source
  collection's own framing ("`NaN` is not a type bug... belongs with
  stronger feature requests, like typed exceptions") already anticipates
  exactly this pairing.
- **Decision (S22's opt-in status):** ship as a mandatory rule (as the
  current text implies, with no "opt-in" language anywhere) or as an
  opt-in refinement library, given it touches ordinary arithmetic
  pervasively with no measured diagnostic count on any real project.

### S23. Type proxies by what their traps expose

- **Fold-in:** M22, but named plainly as *insufficient* — M22 only ever
  aimed at making an untyped proxy opaque, never at a typed-proxy
  contract.
- **Decision, for the soundness reviewer:** design the trap-by-trap
  contract S23 describes (13 trap kinds) as new work, not an extension
  of M22's lib-overlay fix. No cost data exists; "initially prefer
  ordinary wrapper objects" in S23's own text already suggests treating
  the full contract as a later increment.

### "How the compiler should apply this"

- Fold in A.3.1, F.6 (eOPT scoping — still needed, since S1's own
  unscoped forcing language is unchanged from revision 1 and would
  reproduce the 61%-noise mistake if shipped as written), A.2/D.5 (lib
  tiers), A.3 Invariant 1 (cache keys).
- Add: incremental adoption (D.11, D.9) — still entirely absent from
  revision 2's own text, still named by council v4 as the single
  largest missing adoption lever.
- **Decision on step 2's sequencing** (unresolved carry-forward): keep
  v3.10's evidence-driven order (unchecked ops and readonly ship after
  inference improvements) or the user's coarser step 2, with the K.3
  item 4 cost named either way.
- **New decision, S16-S23 specific:** steps 5 and 6 (typed throws/
  Promise; enum/numeric/resolver/decorator/Proxy) have no phase mapping
  onto v3.10's Phase 1'/Increment 2/Phase 2/3/4 structure yet. Assign
  one before v5 ships, since S17 alone may need a phase later than
  Phase 3 (see S17's decision above).

### "What would verify it"

- Fold in K.6, L, J, A.3/J.9 for the S1-S15 half, unchanged from v4.1.
- The new acceptance-test-group paragraph (throws, Promise adoption,
  decorators, module cycles, enum flags, numeric refinements, proxy
  traps) needs the same harness discipline named in Mapping B: crash
  detection by stderr pattern, per-package reporting, a fresh
  `--tsBuildInfoFile` per configuration. State this once, pointing at
  the existing harness rules, rather than assuming S16-S23's tests
  inherit it silently.
- Watch-mode testing: still never done, still a named gap.

### "Prototype status and open decisions"

Rewrite against what has actually moved, the same discipline the
earlier v4-outline review used for v4.1:

- Stdlib/DOM first slice: **answered**, D.5's Tier A/B tables.
- Time/memory budgets: **was answered** (A.3 Invariant 2), **but
  revision 2 deleted the question that used to hold this answer.**
  Restore it explicitly in v5, don't let it fall out silently.
- Methods-readonly: **v3.10 has a decision (C7); revision 2 still
  says undecided.** Flag for the user to confirm or override, a second
  time.
- One-sided predicate syntax: **revision 2 now proposes `x is T else
  F`**, downgrading this from "undecided" to "proposed, unmeasured."
- Ownership types for S15: **v3.10 leans against public syntax**,
  preferring the `fresh` marker — still just a lean.
- Decorators, general ownership inference, arbitrary typed proxies:
  **revision 2's own new closing sentence already states these as
  restricted rejection boundaries** — carry this forward as-is; it is
  the one piece of revision 2's rewritten closing paragraph that needs
  no correction.

### Coverage table becomes the plan's appendix

Merge the 69-source coverage table and the 171-row ledger into one
inventory, keyed by both identifiers: columns `[Source/Issue | Ledger
ID(s) | Rule | v3.10 section | Build status | Note]`. Populate the exact
matches from Section 4(a) above directly. For the "loose"/"uncertain"
rows in 4(a) and 4(b), mark them `needs verification` rather than
guessing further — a fresh read of the full ledger 02/03 documents
(not just their appendix summaries) would resolve most of them. Leave
the roughly 100+ ledger rows with no source (Section 4(c)) as ledger-only
rows in the merged table; do not manufacture a source citation for them.

---

## Report to the parent

**File written:**
`.workplace/docs/user-design-review-v2/03-coherence-and-v5-outline.md`
(this file).

**Conflicts needing a decision, one line each:**

1. Revision 2 reverses revision 1's own rejection of checked exceptions,
   and goes further than v3.10 §H, which v4.1 had already demoted to an
   appendix note on explicit corpus evidence.
2. S17's Promise-handling-obligation system is far larger than v3.10's
   own H.2 sketch, which v3.10 already called its riskiest single item
   before this expansion.
3. S18 folds decorator-ordering enforcement into its core rule; v3.10
   defers exactly that to Phase 4, the last phase, on dogfood evidence
   that decorators are otherwise harmless.
4. S21's `Flags<E>` type-level domain and v3.10's `flags enum`
   declaration-site form are two different mechanisms for the same
   bitflag problem.
5. S22 reopens a topic (NaN/numeric safety) v3.10 explicitly ruled out
   of scope, with zero cost data on either side.
6. Step 2 of "how the compiler should apply this" still bundles
   unchecked operations and readonly together, the exact sequencing
   v4.1's own evidence (K.3 item 4) says is wrong.
7. Performance tracking has no open-question slot left anywhere in
   revision 2's own structure, after the "Still to decide" list was
   deleted.

**How many of v4.1's seven proposed changes revision 2 applied:** zero,
as written. Three of the seven (S5, S8, S12) landed new text in the same
spot answering a different, newly-found source instead. Four (the
`.d.ts` sentence, S9, S4's methods-readonly decision, S14's example
repair) are completely untouched.

**Counts:**

- Sources new to the team: approximately 17 of 69, at varying
  confidence (5 confirmed by a direct link to new revision-2 text; the
  rest flagged with the uncertainty stated in Section 4(b)).
- Ledger rows missing from the source collection: exact one-to-one
  matches found for only 8-10 of 171 rows; even crediting whole
  topic clusters generously, well over 100 of 171 rows have no
  counterpart in the 69-source collection, for the structural reason
  given in Section 4(c) (bottom-up dogfooding versus top-down search).

**Blockers:** none for this deliverable. Several items above need a
fresh, full read of ledger 02 and ledger 03 (not just their appendix
summaries) to resolve the "uncertain" rows in Section 4(b), and a fresh
read of the full Section E text to confirm S10's object-rest fold-in —
neither blocks writing v5's first draft, since both are named as open
verification items in Section 5, not as decisions the parent must make
first.
