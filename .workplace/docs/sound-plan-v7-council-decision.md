# Decision memo: round 7 final judge on plan v3.6 (2026-09-18)

Report: scratchpad `council7-judge.md`. Verdict: not yet realistic across
the board; the remaining distance is implementation and re-measurement, not
design. All ~35 decisions from memos v2 to v6 landed in the text. No
architecture reopening in three rounds. Every open hole is justified except
Increment 2's value-flow half, which is a plain gap. Every new syntax and
ban has its cheaper alternative exhausted.

## Measured this round

- hono under the corrected variance rule (conditional-type occurrences
  invariant) is 125, not 120; the 120 set is a strict subset; the five
  extra diagnostics are in the Context/Hono/HonoRequest/Validator family.
  The plan must carry 125 and re-derive the pipeline endpoint (best read
  55, unconfirmed).
- §J.3's legend marks the value-flow relation step as measured; it is a
  hand-classified post-process drop. Mislabel.

## The six remaining gaps, ranked

1. The value-flow relation (K.1 item 9) is unbuilt; zod 21 and hono 50 are
   arithmetic.
2. hono headline stale by five.
3. Increment 2's value-flow half (mutable property invariant at a write
   site) has no measured cost; the measured 0 is declaration conformance
   only.
4. hono's Context family (7 of 50): no fix short of a cast or
   `UnsafeVariance<T>`; the semver-major reshaping is unwritten.
5. zod-openapi's one test configuration outside budget; two untried options.
6. The per-file level (§D.11) is design-only and gates hono's verdict.

## Decisions

1. v3.7 text: carry 125; re-derive hono's pipeline; relabel item 9's
   numbers as emulated until built; add the judge's one-paragraph statement
   of the current truth as §0's status note.
2. Build the value-flow relation in the scratch compiler (no repository
   edits, no commits) to turn gaps 1 and 3 into measurements: zod, hono,
   the 45 packages, the five projects; then the per-file level (gap 6) and
   Increment 2's value-flow half on the same build.
3. Gap 4: write the semver-major reshaping for hono's Context family in a
   private copy and measure; if it is not acceptable, `UnsafeVariance<T>`
   stands as the cooperative answer with its trust-report listing.
4. Gap 5 stays a named research item.
5. Round 8 judges realism once gaps 1, 3 and 6 are measurements.
