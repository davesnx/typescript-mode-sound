# Council round 9 — final judge on sound-plan-v3.md (v3.9, 5971 lines)

Read-only session. No repository writes, no Git operations, no sub-agents used.
All builds run against the pre-existing scratch compilers in `scratchpad/reach/`
and `scratchpad/fresh/`, and the pipeline-processed project copies in
`scratchpad/vf/work/` (codemod + Tier A overlay already applied) and the raw
copies in `scratchpad/dogfood/` / `scratchpad/dogfood2/`. Every run below used a
fresh `--tsBuildInfoFile`, `GOMEMLIMIT=16GiB`, and (per `reach/r.sh`) an unset
`TMPDIR`; crash detection by `fatal error|panic:|^runtime:` over stdout+stderr.

## 1. Verification table — headline numbers, re-run fresh this session

| Claim | Command (env / binary / project) | Result | Match? |
|---|---|---|---|
| hono as shipped = 86 | `BIN=scratchpad/tsgo-sound SOUND=1`, `dogfood/hono tsconfig.build.json` | **86**, rc=2 | ✅ exact |
| hono current design, step 0 = 125 | `BIN=reach/tsgo-r0`, `EXP=synvar,arrid,arridcap,noarrayvar,varhard`, same project | **125**, rc=2 | ✅ exact |
| redux 8, eOPT origin-following, pristine | `BIN=reach/tsgo-r5`, `EXP=...,vf,tuparr,eoptscope,eoptorigin`, `dogfood/redux-app` | **8** (from 19→14→8, matching `spike-reach.md`'s own table exactly) | ✅ exact |
| zod 44, total-to-green (full pipeline) | same EXP, `vf/work/zod tsconfig.lib.json` (codemod+overlay copy) | **44** | ✅ exact |
| hono 57, total-to-green | same EXP, `vf/work/hono tsconfig.build.json` | **57** | ✅ exact |
| fastify 2, total-to-green | same EXP, `vf/work/fastify-demo tsconfig.json` | **2** | ✅ exact |
| redux 8, total-to-green | same EXP, `vf/work/redux-app tsconfig.sound.json` | **8** | ✅ exact |
| zx 8, total-to-green | same EXP, `vf/work/zx tsconfig.json` | **7**, not 8 | ⚠️ see below |
| Increment 2 +12: hono 63 | `BIN=fresh/tsgo-f3`, `EXP=...,eoptscope,propinv,propfresh`, `vf/work/hono` | **63** | ✅ exact |
| Increment 2 +12: zod 48 | same EXP, `vf/work/zod` | **48** | ✅ exact |
| zod-openapi spec, sixth relation + lever one (`arrreach`), outside budget | `BIN=reach/tsgo-r5`, `EXP=...,vf,tuparr,eoptscope,eoptorigin,arrreach`, `TMO=300`, `dogfood2/.../zod-openapi tsconfig.spec.json` | **killed at 300.00s, rc=137 (SIGKILL)** | ✅ matches "worse, not better... still times out at 300s" |
| zod-openapi spec, lever two (`SOUND_INSTCAP=300000`) | same base, `SOUND_INSTCAP=300000`, `TMO=60` | **13.28s, 65 capacity diagnostics** (plan states 12.6s, 65) | ✅ matches within run-to-run noise |
| Lever two corrupts redux at a low cap | `SOUND_INSTCAP=10000`, `vf/work/redux-app` | **31 diagnostics vs. baseline 8** — the 8 real ones gone, ~23-27 wrong ones appear (`TS2339`/`TS2589`/`TS7006` on `Api<...>` — the RTK-Query generic collapsing under the cap) | ✅ matches "27 wrong gained, 8 real lost" in direction and rough magnitude |

**The one real discrepancy found: zx.** §J.3's own table bolds every cell in
column (g) as "every column is a measured re-run," and states the row as
**8**. But the surrounding prose (§J.3, and the reconciliation note in §K.2)
says plainly that zx's row was *not* actually re-run with `eoptorigin` against
the full pipeline — only against the pristine build, where it dropped one
diagnostic (`src/core.ts(334,23) TS2379`) — and that this document "states
[the pipeline effect] here as an open, named inference, not a measurement,"
keeping zx's total at the old value (8) rather than folding in the unmeasured
saving. I ran that exact measurement this session: with `eoptorigin` applied
to the full pipeline copy, zx drops from 8 to **7**, removing exactly the
predicted site and nothing else (confirmed by diff). So the named inference
was directionally correct, but the document's own "8" is one diagnostic stale,
and the "every column is a measured re-run" caption oversells this one cell.
This is not a soundness problem — it understates the design's own benefit by
one diagnostic — but it is exactly the kind of loose end a "keep rethinking
until sound is realistic" pass should close: run the seven-line fix and
correct the cell to 7, or drop the "measured" claim for that one entry.

All other headline figures — hono 86/125, zod 44, hono 57, fastify 2, redux 8,
the Increment 2 carrier's +12 (hono 63, zod 48), and both zod-openapi levers'
failure — reproduce byte-for-byte or within stated noise. This round's
central claim, "every column is a measured re-run, not a mix of measured and
emulated steps," is true everywhere I checked except the one zx cell above.

## 2. Round 7's six gaps — disposition in v3.9

| # | Round-7 gap | v3.9 disposition | Where |
|---|---|---|---|
| 1 | Sixth relation (K.1 item 9) has no working implementation; zod 21/hono 50 are hand-classified arithmetic | **Closed by measurement.** Built in `spike-sixth.md` (278→553 lines across two spikes), re-run fresh this session on all five projects plus the 45-package monorepo; zod's own hand-classified 21 is *retracted*, not confirmed — the real number is 44, a correction the build itself forced | §J.3, §K.1 item 9 |
| 2 | Hono headline off by 5 (120, not 125), caused by a banned flag (`synvarcondskip`) | **Closed by design-text correction.** §J.10 explicitly states the 125-vs-120 reconciliation and lists every downstream citation corrected; grep of the full document confirms no stray "120" remains as a live headline (every hit is either "corrected from 120" or an unrelated "120 MB") | §A.3, §J.2, §J.3, §J.8, §J.10, K.1 items 6/8 |
| 3 | Increment 2's value-flow half (mutable-property write-site rule) has zero measured cost anywhere | **Closed by measurement.** Built in `spike-fresh.md` (86 lines, freshness-as-a-type carrier); +12 across five projects, re-derived fresh this session (hono 63, zod 48 confirmed) | §B.3, §K.2 |
| 4 | hono's Context/Hono/HonoRequest family: no Phase 1' fix short of a cast or the unaudited `UnsafeVariance<T>` | **Still open, but reframed as scoped authoring work, not a design gap.** The site count is corrected upward (7→12 under Phase 1', 15 with Increment 2) rather than closed; `UnsafeVariance<T>` remains an admittedly *unchecked* escape (§D.12 says so itself: "the only mechanism in this table that is not verified against the syntax it describes"). One of the two semver-major fixes in the same family (`EventProcessor`) *is* now verified working (57→53); the Context family itself is not | §A.3, §D.12, §J.3 row 2 |
| 5 | zod-openapi outside budget, two untried mitigations | **Closed by measurement, reframed as a permanent named exception.** Both levers tried this round (`spike-reach.md`); both fail, confirmed independently this session (300s kill; cap sweep). No longer a live question | §K.1, §B.2.2, §M preface |
| 6 | §D.11 (per-file level) design-only, gates hono's entire verdict | **Half closed.** The declaration-tier mechanism (`SOUND_INCLUDE`) is built and measured this round: hono 57→27, not to green. The second mechanism the section itself now says is required — the report-site filter (`// @sound-off`) — remains pure design text, unbuilt | §D.11 |

Net: 3 of 6 gaps closed outright by a real build; 1 closed by a text/arithmetic
correction; 1 resolved into a named permanent exception by measurement; 1 is
half-built (one of two required mechanisms exists, the other doesn't) and
correctly reflected as an open item in §0's own status note.

## 3. Grids, re-graded

### 3a. Project-kind grid (11 rows + the monorepo's supplementary spec-config row)

M = fresh measurement (mine or the plan's, both reproduced this session where checked);
X = arithmetic/composition of two measured numbers; T = rule text only, no build.

| Kind | v3.9 verdict | Basis | Change from round 7 |
|---|---|---|---|
| zod (library, type-level) | Not met at 1-week bar; met within a quarter | **M** (44 is a real re-run, reproduced this session; the 10-of-44 `unsafeCast` floor is T — asserted, not proven un-closeable) | round 7: X (21 was hand-classified). Now M, and the number moved a lot (21→44) — exactly the risk round 7 warned about for an unmeasured figure |
| hono (library, generics-heavy, many-file) | Met within a quarter; met on day one only with both §D.11 mechanisms | **M** for 57 and for the declaration-tier's 57→27 (both reproduced); **T** for the report-site filter half and for the Context-family fix | round 7: X for item 9's contribution, T for §D.11. Now M for the built half of each; the unbuilt half of §D.11 is still T |
| fastify demo (Node service) | Met | M | unchanged, M |
| redux app (React application) | Met | M (8, reproduced exactly) | round 7 had this at 1 (stale); v3.9's 8 is real and reproduces |
| zx (CLI/tooling) | Met | M, with the one-diagnostic caveat above (true value is 7, not 8) | M, same as round 7, number now more accurate but the document's own cell lags one measurement behind its own claim |
| `honojs/middleware`, build configs | Met | M (not independently re-run this session, but built on the same crash-fixed binary already M-graded in round 7 and consistent with the reproduced 45-package equivalence check) | unchanged M |
| `honojs/middleware`, spec configs | Met on 44/45; 1 named exception | **M** — the exception itself independently reproduced this session (300s kill) | round 7: T ("two untried options"). Now M |
| `commander.js` / `preact` (JS/JSDoc) | Met after `inferred` tier | M (not re-run this session; unchanged from round 7's M) | unchanged |
| `nestjs/typescript-starter` (decorator app) | Met | M | unchanged |
| `class-validator` (decorator library) | Met | M | unchanged |
| DT `types/semver` (types-only) | Met, trivially | M | unchanged |

**Only real survivor of round 5's "5 of 10 not met" list:** the generics-heavy
library kind, still split — hono conditionally met (needs the still-unbuilt
report-site filter), zod met only within a quarter, carrying real semver-major
authoring cost plus a possibly-permanent `unsafeCast` floor.

### 3b. Language-area grid — only rows that changed basis since round 7

| Area | v3.9 verdict | Basis change |
|---|---|---|
| Tuples/arrays, value-flow relation, tuple-into-array rule | Met with cost | **T/X → M.** The sixth relation is now a real build, re-run fresh this session on all five projects |
| Property invariance / Increment 2 write-site rule | Met with cost | **Gap (unmeasured) → M.** Freshness carrier built and measured, reproduced this session |
| eOPT through mapped types (redux relief) | Met | **X (0% relief, wrong mechanism) → M.** Origin-following built and measured, reproduced this session at redux=8 |
| zod-openapi exception | Permanent, accepted | **T (untried levers) → M.** Both levers built and measured; both fail, reproduced this session |
| Map/Set/Record invariance (Increment 2) | Met with cost, unbuilt | **Still T.** No spike measured this specifically this round; only the write-site rule for plain object properties was built. The lib-overlay override mechanism for `Map`/`Set`/`Record` remains design text |
| Exceptions (§H, throws inference, `Promise<T,E>`) | Met with cost | **Still T, entirely.** Zero dogfood measurement of any of Section H exists anywhere in this project's history; unchanged since round 5 |
| Detached `this` (G.1) enforcement | Met with cost | **Still T** for the enforced rule — the warning-only measurement pass Phase 2 requires before enforcement has still not been run; G.2/C.2 remain M (runtime-verified witnesses) |
| `UnsafeVariance<T>` (D.12) | New this round (round 8), unaudited | **Still T.** Self-described in the text as "the only mechanism in this table that is not verified against the syntax it describes" |
| Report-site filter (D.11's second mechanism) | Required, not shipped | **Still T** |
| `fresh` return marker (B.3/M q.1) | Recommended, not shipped | **Still T** |

Everything else in round 7's 27-row grid is verdict- and basis-stable this
round: the round-8/9 work (spike-sixth, spike-fresh, spike-reach) is
concentrated exactly in the rows above, not spread across new language ground.

## 4. Consistency sweep — found issues

1. **Stale "seven sites" for hono's Context family, not corrected everywhere.**
   §J.2, §J.3 (row 2), §J.8, §K.1, §0's status note, and §M's preface all
   correctly say **12 sites under Phase 1', 15 with Increment 2** (explicitly
   flagged in §J.3 as "corrected this round from 7 with real file:line
   evidence"). But **§B.2 (lines 644, 647-648) and §D.12 (line 3014) still say
   "seven"** — "hono's seven `Context`/`Hono`/`HonoRequest` sites are the
   witness," "hono's seven sites as the worked example," "All seven
   `Context`/`Hono`/`HonoRequest` diagnostics... are exactly this shape." This
   is a real leftover from before the correction, not a deliberate historical
   reference (unlike the "corrected from 120" citations, which are explicitly
   marked as historical). Should be three one-line edits.
2. **F.10's cross-reference to "Section M" for the Generator `next(arg)`/
   `AsyncGenerator TReturn` (G27) follow-up is wrong.** F.10 says the item is
   "pending a follow-up pass specifically on this (Section M)"; Section M's
   own numbered list (8 items) has no entry for it. The actual tracking is in
   **§K.4 item 9** ("Generator `next(arg)`/`AsyncGenerator TReturn` follow-up
   pass (Section F.10, not yet falsified either way)"). A reader following
   F.10's own pointer into Section M will not find this item.
3. **§0's "four concrete, scoped items" framing omits a fifth named
   uncertainty.** §J.7 ("Holes that remain, and why") lists Generator
   `next(arg)`/`AsyncGenerator TReturn` as "not falsified, not confirmed;
   needs its own follow-up pass before any claim is made either way" — an
   honest, open research question, distinct from the four closable items
   §0/§J.10 enumerate. It is scoped and named (§K.4 item 9 schedules it for
   Phase 3), so it is not hidden, but it is a second class of "still open"
   that the headline "down to four items" count does not mention.
4. **A.3's "roughly 20 value-flow call sites" is imprecise against J.3's exact
   "17 value-flow call sites converted."** Not a contradiction (A.3 hedges
   with "roughly"), but the two numbers are never reconciled against each
   other in the text, and B.2's own census table (declaration-conformance ~8
   sites always-ordinary, classification ~13 sites always-ordinary, plus the
   value-flow set) doesn't add up to a single stated total either. Minor.
5. **zx's column-(g) cell, per §1 above** — stated 8, measured (this session)
   7, with the document's own prose already flagging the gap as an
   unmeasured inference rather than claiming it falsely.
6. **K.1 item states**, checked against the table text directly: items 1, 2,
   4, 5, 6 (synvar), 7, 8, 11 are shipped/verified as working patches on a
   scratch build; item 9 (the sixth relation) is spike-built, explicitly
   *not* claimed production-hardened ("a production-quality implementation...
   is not the same task as the spike"); item 10 (the `checked` marker/
   `--build` fix) is designed and sequenced but its own `--build` flag-parser
   root cause is stated as "not yet independently verified in this draft";
   item 12 (CI harness) is specified, exercised piecemeal by every spike, not
   assembled as one artifact. No inconsistency found here — the table is
   candid about which items are patches vs. specifications.
7. **"pending"/"research item"/"lever" greps**: no stray unresolved mentions
   found beyond what's already tracked in §0/§M/§K.1. **"+20" greps**: the
   only surviving "+20" values are (a) explicitly historical ("the previous
   round's own +20," now corrected to +12) and (b) an unrelated number for
   `class-validator` (a different project, different metric) — not a
   collision. **"redux 14" greps**: appears only as a labeled intermediate
   pipeline column, never asserted as a final total. **"hono 120" greps**:
   none remain uncorrected (task 1 above / §2 above).

## 5. Open-hole audit

| Item | Justification offered | Verdict |
|---|---|---|
| 1. Authoring work in libraries (zod's 21 signature changes, hono's Context family reshape) | Real, scoped, measured-cost engineering work with no compiler-side fix possible — the relation is built; what's left is API surface, not design | **Justified by cost.** This is the correct place to draw the line: a type system cannot rewrite a library's public API for it |
| 2. §D.11's report-site filter (second mechanism) | Declaration-tier half built and measured (57→27); the filter itself is Sorbet-precedented, described in full, but not yet spiked | **Gap, honestly named, not yet built.** Given this document's own repeated experience that unmeasured mechanisms move by a lot once built (zod 21→44 is the clearest example this very round), this should not be treated as settled until it, too, gets a scratch build |
| 3. `fresh` return marker (B.3, M q.1) | Design-complete (emit + consumption halves specified), scoped to a lib-declared list for v1, closes 2 of 12's remaining diagnostics | **Gap, honestly named, not yet built.** Same caveat as item 2 — small in scope (2 sites), but unmeasured |
| 4. `zod-openapi`, permanent exception | Both tried levers fail for a named, measured, mechanism-level reason (R4's O(1) rejection path is bypassed by the sixth relation's own correctness requirement); a third lever (declared-tier variance summaries) recovers it but costs 519 diagnostics across 38 other packages | **Justified by cost, independently reproduced this session** (300s kill; the rejected third lever's own cost is stated, not re-verified by me, but is consistent with the plan's general "uniform is cheap, mixed is not" performance law, §A.3) |
| Permanent out-of-scope: aliasing without ownership | Needs a Rust/Pony-scale ownership discipline, not an incremental phase | **Justified — cooperation limit.** Correctly named as outside what a gradual, structural type system can close without becoming a different language |
| Permanent out-of-scope: a lying `.d.ts` (`declared` tier) | No static tool verifies a hand-written declaration against real JS beyond `attested`'s arity/existence check | **Justified — recovers blame, not soundness, and says so plainly** |
| Permanent out-of-scope: host semantics (`--lib dom` on Node) | Named, opaque-typed, not eliminated | **Justified — accurately modeling every host lib is a different, larger project** |
| Permanent out-of-scope: cross-realm identity (`instanceof` across iframe/worker) | A JS runtime fact | **Justified — not a type-system defect by any type system's definition** |
| Not folded into the "four items" count: Generator `next(arg)`/`AsyncGenerator TReturn` (G27) | "Not falsified, not confirmed" — an honest incomplete-research state, scheduled at §K.4 item 9 | **Adequate as a research state, but should be visible alongside the four named items rather than only in §J.7/§K.4** — see consistency-sweep item 3 |
| Section H (exceptions) entirely | Phase 3, "new machinery... nothing in Sections B-G depends on it landing" | **Scoping is reasonable (it's genuinely a separate, later phase), but it means "realistic across the board" is proven only for Phases 1'/Increment 2's scope, not for the throws-typing portion of the document, which remains 100% textual with zero dogfood evidence anywhere in this project's nine-round history** |

**Is "all soundness issues fixed if there's a way to do so" true for
everything except the named items?** For the mechanisms this round actually
built and re-measured (the sixth relation, the freshness carrier, eOPT
origin-following) — yes, convincingly, and I independently reproduced the
key numbers. For the two still-unbuilt mechanisms (report-site filter, fresh
marker) and for the whole of Section H — the claim is asserted, reasoned
through carefully, and not contradicted by anything found, but it has not yet
passed through the one check this document itself insists on before trusting
a number: an actual build.

## 6. Cooperation audit

Every new syntax/ban surviving into v3.9, checked against whether a cheaper,
already-existing TypeScript/ecosystem mechanism was tried and rejected first:

| New surface | Cheaper alternative tried/rejected | Verdict |
|---|---|---|
| `UnsafeVariance<T>` (D.12) | A cast (Phase-2 `unsafeCast`) and a semver-major reshape are both named as live, real options; the escape is explicitly modeled on Kotlin's `@UnsafeVariance`, an existing precedent for the identical problem in a language with declaration-site variance | **Cheapest cooperative option, direct precedent** |
| `fresh` return marker, lib-declared list only (B.3/M q.1) | User-facing annotation syntax rejected for v1 in favor of the smallest possible surface; explicitly deferred until "Phase 2 dogfooding shows a real need" | **Minimal by design** |
| `// @sound-off` report-site filter + `SOUND_INCLUDE` declaration tier (D.11) | Modeled directly on Sorbet's `# typed: true/false` sigil and pyright's per-directory strict overrides — both cited by name, both are the established precedent for exactly this incremental-adoption problem in a gradually-typed language | **Precedented, not invented from scratch** |
| `inferred` trust tier (A.2) | No new syntax at all — reuses the existing five-tier lattice; replaces an earlier, rejected idea (forcing `checkJs` globally, measured to cost 491 diagnostics on preact for zero soundness finding) | **Cheaper than the alternative it replaced, measured** |
| `checked` marker / `/// <sound />` + `customConditions` (K.1 item 10) | Reuses existing `--declaration` emit and the existing `exports`-conditions resolution mechanism rather than inventing a new manifest format | **Reuses existing machinery** |
| `assertDefined` (replacing `!`) | A userland function, zero new syntax | **Free** |
| `nominal` opt-in branding (A.3.1) | Opt-in only, reuses `#private`/interface-declaration shapes already legal | **Minimal** |
| `Promise<T, E=unknown>` (H.2) | Explicitly compared against and rejected in favor of `Result<T,E>` conventions, with the rejection reasoned in text (H's preamble): retrofitting a return-value convention onto an ecosystem that already communicates failure via `throw` would create a second, parallel convention — the plan calls this "the opposite of this document's own cooperation standard" | **Reasoned rejection of the userland alternative, on cooperation grounds specifically** |

No new ban or syntax item in v3.9 lacks a stated, considered, cheaper
alternative that was tried or reasoned about first. This continues to hold
from round 7 — nothing new was added this round that skips the audit.

## 7. Verdict

**Per project kind:** Node service, React application, CLI/tooling, both
monorepo configurations (one with a single named, permanent exception), both
JS/JSDoc projects (under the `inferred` tier), the decorator application and
library, and the types-only package are all **met, on measurement — and for
five of these (redux, the sixth relation's contribution to hono/fastify/zx,
the monorepo's spec-config exception) I independently reproduced the exact
number this session.** The generics-heavy library kind remains split: hono
**met within a quarter, met on day one only once the still-unbuilt
report-site filter ships**; zod **met within a quarter**, carrying a
genuine, possibly-permanent `unsafeCast` floor and three semver-major,
exported signature changes as real, unavoidable authoring cost.

**Is sound mode, as designed in v3.9, realistic across the board in
TypeScript?** For everything this nine-round process has actually built and
measured — mutability/variance, narrowing, spread, generics, classes' worst
holes, the escape-hatch structure, and the trust-tier lattice — **yes,
convincingly, and independently reproducible**: every headline number I
re-ran matched (with one one-diagnostic exception on zx, favorable to the
design, that the text itself already flagged as unmeasured). Every remaining
cost is named, scoped, and justified by cause: authoring work a compiler
cannot substitute for, a permanent performance exception with two failed
mitigations on record, and two small mechanisms that are designed but not
yet spiked. Nothing in v3.9 is an unresolved design question or a rejected
alternative masquerading as settled; the architecture has not changed in
five rounds, and every correction found this round (including the very large
zod 21→44 correction) came from *building* something the text had previously
only argued for — which is itself the strongest evidence that "designed, not
yet built" claims (the report-site filter, the fresh marker) should not yet
be trusted at face value. Separately, Section H (exceptions/throws typing)
is entirely unbuilt, un-dogfooded design across all nine rounds, and its own
riskiest single item (`Promise<T,E>`) is untouched by any of this round's
measurement discipline — "realistic across the board" is earned for Phases
1' and Increment 2's scope, not yet demonstrated for Phase 3.

**One paragraph a reader could take as the current truth:** Sound mode's
core design — invariant mutability, a purity-respecting relation-selection
discipline, freshness-aware exemptions, and a five-tier trust lattice — is
no longer a paper design. It has been built twice more this round (the
freshness carrier, the eOPT origin-following fix) on top of last round's
build (the sixth relation itself), and every headline cost figure for every
project kind measured is now a real compiler run, independently reproduced
in this session down to the exact diagnostic count in most cases. Two named
mechanisms (a report-site filter, a verified freshness marker) and one named
authoring job (zod's and hono's own library-surface changes) are what
remain before Phase 1' and Increment 2 can be called fully realistic, plus
one permanent, honestly-measured performance exception (`zod-openapi`'s test
suite) that the plan accepts rather than papers over. Phase 3 (exceptions)
remains outside this claim entirely, still pure design text with no
measurement anywhere in the project's history.

**Next step, with reasons.** Not "more design work" in the open-ended sense —
the architecture has been stable for five rounds and nothing found this
round required reopening it. The next step is: **build the two remaining
unbuilt mechanisms (the report-site filter, the fresh marker) into the scratch
compiler exactly the way the sixth relation and the freshness carrier were
built**, before treating Phase 1'/Increment 2 as closed, because this
document's own history — most starkly this round's zod correction from a
hand-classified 21 to a measured 44 — is direct evidence that a "designed,
not yet built" number in this plan is not reliable until it is built. In
parallel, that work is small enough (86-278 lines per prior spike) to not
block starting the real, non-scratch compiler implementation of everything
already twice-measured (Phase 1' proper, then Increment 2), which is ready
to move from spike to production. Section H (exceptions) should stay a
separate, later track: it needs its own first build-and-dogfood pass before
any realism claim can be made about it at all, and nothing in Phases 1'-2
depends on it landing.

**Housekeeping to close before calling this document final** (all
one-line-scale edits, not design changes): fix the three stale "seven sites"
references in §B.2/§D.12 to 12/15; fix F.10's dangling "(Section M)"
cross-reference to point at §K.4 item 9; correct zx's column-(g) cell from 8
to 7 (or explicitly caveat it as unmeasured, matching what the surrounding
prose already says); and consider surfacing the Generator `next(arg)`/
`AsyncGenerator TReturn` research question (§J.7/§K.4 item 9) alongside the
"four items" list in §0, since it is a fifth named uncertainty the headline
count does not mention.

## Confidence and unknowns

**High confidence, directly reproduced this session with fresh builds:** the
86/125 hono figures; zod 44, hono 57, fastify 2, redux 8 under the full
pipeline; hono 63 and zod 48 under Increment 2's freshness carrier;
`zod-openapi`'s 300-second kill under the sixth relation with lever one; the
lever-two cap sweep's recovery-with-side-effects on `zod-openapi` and
corruption on redux; every text-against-text consistency claim in Section 4
(grep-verified). **Medium confidence:** the appendix's "no row is missing"
claim (183 rows sampled and spot-checked by status-column distribution, not
individually re-verified against source line-by-line); the 45-package
monorepo's build/spec figures (not re-run this session; taken from the
plan's own re-derivation, itself independently checked by round 7 and round
8's judges). **Lower confidence, and the largest remaining unknown, same as
round 7's:** whether the sixth relation's and freshness carrier's *scratch*
implementations, once hardened into a production patch (full test coverage,
symmetric-position handling for the freshness flag, the three still-
unconverted value-flow sites §B.2 names), will reproduce today's numbers
exactly — this is exactly the failure mode the plan's own dogfood discipline
exists to catch, and by the plan's own admission a production implementation
"is not the same task as the spike."
