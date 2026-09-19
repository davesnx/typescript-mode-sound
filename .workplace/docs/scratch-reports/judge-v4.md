# Judge report: sound-plan-v4.md against the user's gist, v11's decisions, and the evidence

## 1. Sentence and code preservation

Verified by full diff of every ```ts code block and by a script that isolates each
S-point's core paragraph (the text before the first new **Mechanism/Measured/
Cost/Decision/Open** block) and compares it against the gist.

- **All 15 code examples are byte-identical** to the gist. The one addition (a
  corrected `answer<K extends string>` example) is placed only inside "Changes
  proposed" item 5, not spliced into S14's own body — the right way to do it.
- **All 15 S-point core paragraphs are byte-identical.** The only textual
  difference found was that each section's reference link (e.g.
  `[Unchecked predicates][predicates]`) moved from immediately after the core
  paragraph to the end of the section, after the new blocks. Cosmetic, not
  a content change.
- **"Reading the examples," "Prototype status" bullets (text unchanged, only
  annotated with bold **Answered**/**Still open** tags after each), and
  References are untouched.**

Two unauthorized or unlisted changes to the user's own sentences, not in
"Changes proposed":

- **"Build in steps," step 2, reverses the user's own sequencing.** Gist: "Fix
  unchecked operations, writable variance, methods, and readonly together."
  v4: "Fix writable variance and methods first. Unchecked operations (S1) and
  readonly-in-assignments (S5) ship after... — not together, as one step."
  This is the coherence review's own "sequencing conflict" (03,  Mapping A,
  row on build steps) and its outline's *recommendation* to make this exact
  change — but that recommendation never appears in v11's binding decision
  list, and v4 does not list it in "Changes proposed to the user's design."
  It is a real, substantive reversal of a user sentence's meaning, not a
  cosmetic edit, and it ships unflagged.
- **The closing sentence of "How the compiler should apply this" is rewritten
  the same way, unlisted.** Gist: "There is no schedule or performance
  estimate yet." v4: "A schedule still does not exist; a performance budget
  does — within 2x of the sound-off wall time and peak memory..." This is
  true and well-evidenced (§A.3 Invariant 2, §J.9), but it is a direct edit
  of a user sentence, not an addition after it, and it is not in "Changes
  proposed."
- Two further unlisted insertions (not rewrites — the surrounding user text
  survives intact): the ".d.ts keeps its own rules by default" paragraph
  inserted into "What sound means here," and the typed-exceptions paragraph
  after it. These don't alter an existing sentence, so they are a lesser
  violation than the two above, but they still add first-class normative
  content the user never wrote and that "Changes proposed" never itemizes.
  See §5 below for the redundancy this creates.

## 2. Decision fidelity (v11 → v4)

| v11 decision | In v4 | Verdict |
|---|---|---|
| S5 readonly-ness check | S5 Decision block, plus Changes-proposed #6 | **Landed** |
| S7 rule (reject lengthening, not hiding a default) | S7 Decision block, with the 511/10/0 numbers | **Landed** |
| S9 Phase 2 with exactness | S9 Decision block, plus Changes-proposed #2 | **Landed** |
| S11 for implementations, defer declaration side | S11 Decision block | **Landed** |
| S14 both halves adopted | S14 Decision block | **Landed** |
| .d.ts sentence with two reducers | Front matter, "How compiler applies" body, and Changes-proposed #1 — **three separate wordings of the same fact** (see §5) | **Landed, but redundantly and inconsistently worded** |
| S3 via value-flow invariance, §B.4 unchanged | S3 Decision block, near-verbatim to v11 | **Landed** |
| S12 (co-recursion stays; annotation escape "fails 3 of 5, does not ship") | S12 Decision block, plus Changes-proposed #3, near-verbatim to v11 | **Landed faithfully to v11 — but v11 itself appears to invert the cost review's own verdict here (see §3, S12 finding). v4 carries the inversion forward without flagging it.** |
| Methods non-writable | S4 Decision block, plus Changes-proposed #4 | **Landed** |
| Typed exceptions dropped, §H → appendix note | Front-matter paragraph, with 13/285 numbers | **Landed** |
| Three text repairs (S14a, S5, S8) | Changes-proposed #5, #6, #7 | **Landed** |

Nothing from v11 is missing or contradicted in the parts v11 actually decided.
The one real fidelity problem is S12, detailed next.

## 3. Numbers check

Traced every load-bearing number in v4 against 01/02/03 and v3.10. Method:
targeted `grep`/`sed` against v3.10's cited sections (§A.2, §B.2, §B.4, §D.8,
§D.9, §D.11, §F.6, §J.9, §K.1, §K.2) plus full-text search for each figure.

**Numbers that check out exactly:** 511/426/10/0 (S7 census), 116/68/29/18/1
and 67/131, 51/131 (S9 census and reducers), 70/32/17/6 (S11 overload census),
34–193 / 3-of-5 / 3-of-45 (S12 counters), 13/285/747 (exceptions — though "747"
itself never actually appears in v4's own text, only 13/285 do), 61 percent
(eOPT), 57→27 (D.11 include-list), 1,075→15 and "commander 339 of 341, preact
418 of 419" (the .d.ts/S4 figure — traced to cost review's own "three choices
with the largest cost" table, §9, which literally states "+1,075" and "the
carve-out leaves 15 of them"). The word "unfixable" for this class is fair:
the cost review's own §1.3 shows the additions are triggered by
`lib.es5.d.ts` failing its own conformance check and every class decorator
failing — genuinely nothing a consumer's own code can do about it.

**One mis-cited number.** v4, "How the compiler should apply this": "A
mechanical codemod (`x?: T` → `x?: T | undefined`)... it costs 2 extra
diagnostics on one measured project (**§K.1 item 3**)." The "+2" figure is
real, but it is hono's, and it is stated in **§F.6**, not in K.1 item 3's own
table row ("The codemod is not free on a large library... it adds 2
diagnostics on hono (`context.ts:681`, `jsx/dom/css.ts:77`)"). K.1 item 3's
own row only gives zod's codemod number (117→46). A reader following v4's
citation to K.1 item 3 will not find the number v4 attributes to it.

**One inherited overclaim, not introduced by v4 but not caught either.** S12's
Changes-proposed #3 and its body Decision block both say: "Gating [the
`isDeeplyNestedType` half] behind an annotation escape was tried and
rejected: it fails three of five measured projects..." Tracing this to its
source: cost review §6.4's own verdict is "**Adopt** the `isDeeplyNestedType`
half **only with an annotation escape**, because it fails 3 of 5 projects
with no diagnostic location to point at" — i.e., cost review recommends
*shipping the check together with an escape*, precisely because the check
alone gives no actionable diagnostic location. It does not say an escape was
built and tried and still failed — §9 item 4 of the same document states
plainly that "no gate implements any of these four rules" (S9, S7, S11, S12's
non-resource-limit half), so nothing was "tried" in the sense of a build
running. v11's decision memo already contains this same inversion ("gating it
behind an annotation escape fails 3 of 5 projects today"), and v4 carries it
forward faithfully but uncritically. Net effect: v4 tells the user the
opposite of what the cost review actually recommended for this one point —
ship with an escape, not "does not ship as an escape."

**Numbers absent that a reader would want:** the overall corpus totals from
v11 (913 → 2,234 → 928) never appear anywhere in v4, only the narrower
"1,075 → 15" figure. Not wrong (928−913=15 is the same fifteen), just a
missed chance to show the reader the full-corpus picture in one place.

## 4. Fold-in check (coherence review, Mapping B)

Checked all 18 rows against where v4 actually places them.

- **Landed correctly, under the row's own named S-point or section:** trust
  tiers/checked marker (S1), synvar (S3, with the "why S3/S4 are affordable at
  all" framing preserved almost verbatim), the value-flow relation + argument
  recheck (S1), R4 (S3), the freshness carrier (S15, cross-referenced from S3
  and S5), the `inferred` tier (S1), monorepo composition (new "Incremental
  adoption" subsection), harness rules (What would verify it), performance
  invariants and the named exception (How compiler applies + What would
  verify it), the 11-project dogfood evidence (What would verify it), eOPT
  origin-following scoping (How compiler applies, with the 61% figure),
  `UnsafeVariance<T>` (S1, S3), `Array.isArray`/`new Array(n)` lib fixes (S8),
  the codemod (How compiler applies, evidence-only framing, correct), the
  per-file sound-level's two mechanisms (new "Incremental adoption"
  subsection, correctly named as two mechanisms with only one built).
- **Missing, minor:** the checked marker's version/ruleset hash (Mapping B
  row 8, →K.1 item 10) is not mentioned; v4's S1 only names "the checked
  marker" without its versioning mechanics. Given v4's own stated brevity
  goal this is a defensible omission, not an error.
- **The 171-row ledger appendix** is not cited by name, but v4's blanket
  "v3.10 is the evidence appendix, section-referenced throughout" covers it
  by reference, which is what Mapping B asked for.

All seven Mapping-A gaps (S7, S9, S11, predicate subtyping, mutation
guarantees, S14 index-write, S3 inheritance) and all six named conflicts are
resolved or correctly left open in v4, matching the outline in review 03
section 5 point for point, with the one S12 exception noted above.

## 5. Voice and length

The S-point bodies themselves hold the line: each Mechanism/Measured/Cost/
Decision/Open block is 2-6 lines, no essays. S1's Mechanism block is the
densest at ~11 lines — worth a trim but not a violation.

Two places break the "no essays" rule and should point to v3.10 instead of
restating it:

- **"How the compiler should apply this," the `.d.ts` restatement
  paragraph** (starts "Restated: declaring the target in a `.d.ts` file
  weakens the rules by default...") runs 17 lines and repeats, in a third
  distinct wording, a fact already stated in the front matter and again in
  Changes-proposed #1. Recommend cutting it to 2-3 sentences plus "see
  Changes proposed #1 for the exact text," rather than a third, subtly
  different restatement.
- **The new "Incremental adoption for an existing, large codebase"
  paragraph** runs 15 lines bundling four mechanisms (declaration-tier
  exclusion, report-site filter, monorepo composition, the codemod).
  Recommend splitting into the same short labeled-block pattern the S-points
  use, or trimming to a pointer at §D.11/§D.9/§K.1 item 3.

Structural point beyond line-counting: the front matter ("What sound means
here") grew from 13 lines to 32, because the `.d.ts` decision paragraph was
inserted **between** the user's own second and third paragraphs, breaking a
flow that used to read as one continuous thought. Moving it to the end of
the section (after "Sound code can still throw...") would restore that flow
without losing the content.

## 6. Pasteable "Changes proposed" section

All seven blocks keep their evidence citation **outside** the blockquote, so
a reader who pastes only the `>` lines gets self-contained prose with no
dangling "cost review §1"-style reference inside the pasted text itself.
Checked each:

1. `.d.ts` restatement — self-contained. **But it duplicates, in a third
   wording, content already in the front matter and in "How compiler
   applies"** (see §5). Pick one location as the source of truth; the other
   two should point to it.
2. S9 Phase 2 — self-contained, includes its own numbers (116, 67/131), no
   external dependency.
3. S12 — self-contained as prose, but **its claim is the inherited
   overclaim from §3 above** ("was tried and rejected"). Fix the claim before
   this gets pasted into the user's own gist as if it were a settled fact.
4. Methods-readonly — self-contained.
5. S14a code repair — self-contained.
6. S5 text repair — self-contained.
7. S8 density repair — self-contained.

## 7. Verdict

**Not yet ready to hand to the user as the merged design.** The 15-point
spine, the decision fidelity to v11, and the evidence-to-number tracing are
in good shape — this is the bulk of the document and it holds up. But three
concrete defects should be fixed before it goes out, because one is a
factual inversion the user would paste verbatim into their own design, one
silently reverses the user's own stated sequencing without saying so, and
one points a citation at the wrong section:

1. **Fix the S12 escape claim** (body Decision block and Changes-proposed
   #3): change "was tried and rejected" / "fails... so it does not ship as
   an escape" to match what the cost review actually found — ship the
   `isDeeplyNestedType` check together with an annotation escape, because
   the check alone gives no actionable diagnostic location.
2. **Either drop the "Build in steps" step-2 rewrite or add it as item 8 in
   "Changes proposed"** with the K.3-item-4 evidence, since it reverses the
   user's own "together" into "not together."
3. **Restore or flag the "no schedule or performance estimate yet" edit**
   the same way — it is accurate but unlisted.
4. **Fix the citation on the codemod's "+2 diagnostics" claim**: it's §F.6,
   not §K.1 item 3.
5. **Collapse the three wordings of the `.d.ts` decision** (front matter,
   "How compiler applies," Changes-proposed #1) into one canonical
   statement, with the other two locations pointing at it instead of
   re-deriving it.
6. **Trim the two over-length paragraphs** named in §5 to the labeled-block
   pattern the rest of the document uses.

None of these require new measurement or new design work — they are edits to
text already written, on evidence already gathered. Once fixed, this is
ready.
