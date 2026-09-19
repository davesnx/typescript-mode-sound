# Judge report: plan v5 against revision 2

Scope as assigned: read-only audit of `.workplace/docs/sound-plan-v5.md` (2108
lines) against the user's revision-2 design, the binding v11/v12 council
decisions, the three revision-2 reviews, and v4.1 (`sound-plan-v4.md`). No
files were written except this one and disposable scratch scripts under
`/tmp/claude-2020/.../scratchpad/judge/`.

Method: rather than eyeball eight 500-2000-line documents against each other,
every claim below was checked by extracting and diffing the actual text (a
small Node script split both documents into per-rule sections and compared
them character-for-character after stripping the added blocks; a second pass
fuzzy-matched every line of v4.1's structural sections against v5 to surface
anything silently dropped). Numbers were checked against the specific table
cells in `02-cost-s16-s23.md` and `01-soundness-s16-s23.md` cited alongside
them, not re-derived independently.

## 1. Preservation findings

**All 23 S-section headings, all prose paragraphs, all code blocks, and all
trailing reference links are byte-identical to revision 2.** Confirmed
programmatically for every rule S1-S23, not by sampling: each section's prose
up to its first `**Mechanism/Decision/Measured/Cost/Open**` block matches
revision 2 exactly, including the reference-link line that v5 relocates to
after the new blocks. Headings diff clean. The `## References` section is
byte-identical. The front matter (title paragraph, "What sound means here,"
"Reading the examples") is byte-identical except for the version suffix in
the title and two new, clearly-labeled Decision paragraphs appended after the
original text — the same append-only pattern used everywhere else in the
document. No unauthorized rewrite or dropped sentence found anywhere in the
S1-S23 text or front matter.

**One real, unitemized drop, outside the S1-S23 spine: v4.1's
`exactOptionalPropertyTypes` scoping paragraph is gone, and it leaves a
dangling forward-reference.** v4.1's "How the compiler should apply this" had
a full paragraph — "**Force `exactOptionalPropertyTypes`, scoped to the
target property's own declaration, not blind.**" — carrying the 61-percent
dogfood finding, the origin-declaration scoping mechanism, and, critically,
the explicit instruction that `checkJs` and `skipLibCheck` must **not** be
forced because forcing them was "measured to cause real, unfixable damage on
a real project" (§D.8). None of this exists anywhere in v5 (confirmed by
grep: no hits for "61 percent," "checkJs," or "skipLibCheck"). Yet v5's own
Mechanism block still says "the `exactOptionalPropertyTypes` scoping *below*
stays keyed to a property's own origin declaration" (line 1598-1599) — a
forward reference to a paragraph that no longer exists. This is not itemized
in "Changes proposed," and it is the one place in the whole document where a
v4.1 evidence-carrying block was silently cut rather than carried forward or
explicitly withdrawn. It also happens to be the one place a specific,
measured "do not force this flag" safety decision lived.

Two smaller, low-stakes detail losses from v4.1's structural sections, also
unitemized: "kept as a stated cost, never folded into an average that would
hide it" (the instruction that the one named performance exception must
never be averaged away) drops from the end of "What would verify it"; and
"three of them library-mutability findings a maintainer can act on" drops
from the restated 15-diagnostics finding under "How the compiler should
apply this." Neither changes a number or a decision, both are just trimmed
qualifiers.

Everything else flagged by the automated fuzzy-diff turned out to be
expected divergence, not a defect: v4.1's own step 3/4/5/final-paragraph
wording is revision-1-era text that revision 2 itself already reworded (the
coherence review documents this rewording directly), and v5 correctly
follows revision 2's wording, not v4.1's. The "since then, S3/S4/S8/S10/
S13/S15 moved to a scratch build" paragraph in v4.1's "Prototype status" is
also absent from v5 — but it is absent from revision 2 as well; it was
v4.1's own narrative insertion, never part of the user's design, so not
carrying it forward when re-basing onto revision 2 is correct, not a drop.

## 2. Decision-fidelity table

| Decision | Landed in v5? | Where |
|---|---|---|
| v12 #1: S16 inference-everywhere, `throws unknown` default, export contract optional, library slice first, `using` added, runtime-profile default stated | **Landed**, complete | S16 Decision 1; Changes Proposed #7 |
| v12 #2: S17 locals-only first, transfers deferred not rejected, S3/S15 cross-ref, Promise-merge risk named, `void p` still unhandled | **Landed**, complete | S17 Decision; Changes Proposed #8 |
| v12 #3: S18 `this`-under-construction across all overrides, static ordering as written, closure/TDZ scoped to same-module direct calls with #13320 as listed assumption, module cycles measure-first, decorated nested `super()` stays rejected | **Landed**, complete | S18 Decision; Changes Proposed #9 |
| v12 #4: S19/S20/S22/S23 adopted; S20 publish-time validation + external assumption | **Landed.** S20/S22/S23 match exactly. S19's Decision block adds the registry-vs-install reducer (cost-v2 §5.3's own recommendation) while citing "v12 decision 4," which itself only said "adopted as written" — the substance is right and better-evidenced, but the citation slightly overstates what decision 4's text says | S19/S20/S22/S23 Decision blocks |
| v12 #5: S21 membership adopted + reducer; `Flags<E>` is the one bitflag mechanism, `flags enum` dropped, unbuilt, zero demand | **Landed**, complete | S21 Decision; Changes Proposed #10 |
| v12 #6: `.d.ts` sentence keeps the two v4.1 reducers; 1,878/880 | **Landed**, complete | "How the compiler..." Measured/Restated blocks |
| v12 #7: split step 5 (slice→S16→S17), split step 6 (S20 alone + 3 others), step 2 sequencing per v4.1 | **Landed**, complete, correctly ordered | Build steps 2, 5, 6 |
| v12 #8: restore "Still to decide" with performance budgets + the ownership primitive named once with its minimal first form | **Landed**, complete, wording matches decision text closely | "Prototype status," restored list |
| v12 #9: coverage table + 171-row ledger become one inventory in v5's appendix; fix #42080/M40; retag #41016/#17253; list 17 new sources + 100+ uncredited rows | **Landed for the corrections; weakened for the deliverable.** All four named corrections are present and correct. The actual merged `[Source/Issue \| Ledger ID \| Rule \| v3.10 section \| Build status \| Note]` table that decision 9 calls for is not built — v5 states explicitly that "populating it in full is separate work from this draft." Matches the task's own "coverage appendix described with the corrections" framing, but is short of decision 9's literal "become one inventory" instruction | "Coverage of the collected sources" |
| v12 #10: v4.1's 6 changes stay, renumbered, S14 withdrawal noted; add `using`, M16, N3 | **Landed**, complete | Changes Proposed 1-6, withdrawal note, #11 |
| v11 (carried): S12 co-recursion correction | **Landed**, wording near-verbatim | S12 Decision |
| v11→v12: S14 withdrawal | **Landed**, explicit callout + S14 Open block | Pre-#1 withdrawal note; S14 Open |
| v11: `.d.ts` two reducers | **Landed** | Restated block |
| v11: S9 Phase 2 + exactness | **Landed** | S9 Decision; Changes Proposed #2 |
| v11: methods non-writable (C7) | **Landed**, correctly flagged as still-undecided in the user's own text for a second round | S4 Decision; Changes Proposed #4 |
| v11→v12: typed exceptions now IN, reversing v11's "dropped" | **Landed**, explicitly framed as a reversal with its cost named | Front matter, "Decision, reversing v4.1's own scope choice" |

No contradictions found. Every decision landed in the correct location with
correct content; the only shortfall is v12 #9's deliverable (description
without the populated table) and the minor S19 attribution noted above.

## 3. Numbers check

Every per-rule as-written/with-reducer pair named in the task matches
`02-cost-s16-s23.md` §11 exactly: S16 4,136/35, S17 1,171/237, S18 73/3, S19
72/12, S20 86/0, S21 17/0, S22 0/0, S23 4/0, S1-S15 1,878/880. Spot-checked a
further ~30 supporting numbers scattered through the S16-S23 blocks (throw/
catch counts, exported-function counts, floating-Promise counts, `this`-escape
counts, module-cycle counts, enum/proxy census counts, arithmetic-operator
counts) against their cited cost-v2/soundness-review table cells — all
matched exactly, including the "70/173/1,688/246+884/826+3/301+7" cluster for
S16 and the four-way enum test for S21. Numbers carried from v4.1 (511
function-typed sites, 70 overload sets, 34-193 recursion checks, 131/116/80
spread candidates) also matched v4.1's own text exactly.

Census vs. measurement labeling is handled correctly and explicitly: v5
states plainly, in "What would verify it," that "every S16-S23 number above
is a census population or a checker query, refined by reading, never a
diagnostic count from a running gate," distinguishing this from the S1-S15
numbers, which are gate-measured. This is exactly the discipline the task
asked to check for, and it is present.

**One real gap: the headline totals never appear.** cost-v2 §11 gives the
whole-plan bottom line — 7,437 as-written, 1,167 with reducers, against
v4.1's 880 (an 8.5x increase as written, +287/+33% with reducers) — and the
task explicitly asks whether these numbers trace correctly. They are simply
absent from v5's text (confirmed by grep: no hit for "7,437," "1,167," or
"8.5"). A reader gets every per-rule number and can sum them, but the
single most decision-relevant figure — what does adopting revision 2 in full
cost, all in — is never stated. This is a real, fixable omission, not a
tracing error.

Two very minor precision slips: cost-v2's "26+" augmentations without a
runtime member (a lower bound) is restated in S19's Decision block as a flat
"26"; and the soundness review's four-field list "TypeFlags/ModifierFlags/
NodeFlags/ObjectFlags" is trimmed to three fields in S21's Decision block.
Neither changes a conclusion.

## 4. Fold-in check

All nine S1-S15 new-paragraph fold-ins the task named are present and
correctly attributed, several matching the coherence review's own wording
almost verbatim: S1 JSON.parse → Tier A/M10/M11; S2 `x is T else F` +
inferred predicates → "proposed, unmeasured" + PR #57465 scope-note caveat;
S3 accessors → §B.9/C5/C6, tuple shape → §F.2/§F.9/G21/G22 with the "confirm
whether already covered by the shipped dispatch fix" caveat intact; S4 inner
generic variance → synvar/Mapping-B-Finding-2 fold-in candidate; S5
inference-preserves-readonly → correctly kept separate from the older
same-type-recovery text repair; S8 dictionary presence → "sixth item in the
real-gap family," no fold-in exists; S10 object rest → §E.1/E.2/E.8
fold-in candidate with the "confirm by reading Section E directly" caveat;
S11 generic overload erasure → no fold-in, new from #50050/#26631; S12
conditional distribution → no fold-in, new from #63708.

All S16-S23 memo-specified content items landed: S16 (inference everywhere,
`throws unknown` default, contracts optional not mandatory, 246+884 slice
first, `using` added, runtime-profile default stated), S17 (locals-only,
transfers deferred not rejected, S3/S15 cross-reference, Promise-merge risk
named), S18 (`this` across all overrides, TDZ scoped with #13320 as a listed
assumption, cycles measure-first), and S19-S23 per the decision table above.

The one place a fold-in was expected and is missing is the structural one
already flagged in §1: the `exactOptionalPropertyTypes` scoping paragraph
from v4.1 was not carried forward, despite being referenced by pointer.

## 5. Structure check

Build steps 5 and 6 are split exactly as v12 decision 7 specifies (library
slice → S16 → S17; S20 alone + three independent items + `Flags<E>` deferred
behind all four). There is exactly one canonical `.d.ts` statement — under
"How the compiler should apply this," introduced with "**Restated (the
canonical statement...)**" — and every other mention (S1's Decision, Changes
Proposed #1) points at it rather than restating it, matching the v11
addendum's explicit instruction. The "Still to decide" list is restored in
full, including the performance-budget item and the ownership/handling-
contract primitive named once with its minimal first form (locals-only
obligations, the `fresh` marker, `checked`-tier contracts) — close to
verbatim from v12 decision 8. The coverage appendix is described with all
five named corrections (#42080 stale, M40 imprecise, #41016/#17253 retagged,
17 new sources, 100+ uncredited rows), matching the task's own framing of
what this deliverable should contain, though as noted in §2 the actual
merged table itself is deferred rather than populated.

## 6. Pasteable "Changes proposed" section check

Twelve items, S14 withdrawal stated up front in its own paragraph before
item 1. Items 1-10 each have a self-contained blockquote with evidence
citations kept outside the quote, matching v4.1's own established pattern
exactly for items 1-6. Item 11 (three separate additions: `using` under S16,
`Array.isArray`/readonly under S3, `Symbol.hasInstance` under S2) puts each
target location as a bolded lead-in *inside* its own blockquote rather than
outside it, unlike every other item — a minor, harmless style inconsistency,
arguably even more paste-ready for a multi-location item, but not the
established pattern.

**Item 12 has no blockquote at all**, and is the one accuracy problem in
this section. It reads: "Replace the paragraph beginning 'This revision
adds the previously missing policies...' (keep its first sentence) with the
bulleted list this draft restores in full under 'Prototype status and open
decisions' above." There is no pasteable text — the person applying it has
to go find the referenced list themselves. Worse, the instruction itself
doesn't match what the draft's own body already did: the instruction says
to keep only the *first* sentence of that paragraph, but "Prototype status"
in this same document keeps *both* of the paragraph's original sentences
("This revision adds the previously missing policies. The remaining work is
to validate their feasibility...") before inserting the restored list. So a
user following item 12 literally would produce a different, shorter result
than what this draft's own body already shows working. This needs a real
blockquote with text matching what "Prototype status" actually does, not a
pointer plus a stale instruction.

## 7. Voice notes

Blocks generally hold to the established terse, citation-heavy house style.
A few new blocks run close to or past the ~12-line guideline — S16's
Measured block (~16 lines) and Decision 1 (~12 lines), and the front
matter's "reversing v4.1's own scope choice" Decision (~13 lines) — but all
three cover genuinely new ground (S16 is repeatedly, correctly, called the
single largest cost item in the plan, and the typed-exceptions reversal has
no shorter existing text to point to instead), so length looks proportionate
rather than padded. Minor label inconsistency: the two new front-matter
Decision blocks use descriptive suffixes ("Decision, reversing v4.1's own
scope choice") where every S-block elsewhere just uses "Decision." or a
numbered "Decision 1./2./3." — harmless, but worth normalizing if the
document gets another pass.

## 8. Verdict and fix list

**Not quite ready to hand to the user, but close — one real gap, one
missing pasteable block, one deferred deliverable, and two nits.** The
sentence-preservation, decision-fidelity, and fold-in work is unusually
thorough: all ten v12 decisions and every named v11 carry-over landed
correctly, in the right place, with the right content, and all 23 S-sections
are verified byte-identical including code blocks and reference links. The
remaining issues are narrow and each has a one-line fix:

1. Restore v4.1's `exactOptionalPropertyTypes` scoping paragraph (the
   61-percent finding and the `checkJs`/`skipLibCheck` exclusion) under "How
   the compiler should apply this," or delete the dangling "scoping below"
   reference in the Mechanism block if it's being cut deliberately — either
   way, say which, since right now it points at nothing.
2. State the headline totals somewhere (7,437 as-written / 1,167 with
   reducers, against v4.1's 880) — the reader gets every per-rule number but
   never the bottom line that matters most for an adoption decision.
3. Give Changes Proposed #12 an actual blockquote, and reconcile it with
   "Prototype status," which already keeps both original sentences of the
   replaced paragraph, not just the first as #12's instruction claims.
4. Attribute S19's registry-vs-install reducer to cost-v2 §5.3 rather than
   "v12 decision 4," which didn't specify it.
5. Optional polish: restore "26+" (not "26") for S19's augmentation count,
   and the fourth field ("ObjectFlags") in S21's sequencing-risk list.
