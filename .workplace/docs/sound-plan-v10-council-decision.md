# Round 9 judge verdict on plan v3.9 (2026-09-18)

Report: scratchpad `council9-judge.md`. The judge re-ran the final scratch
builds: hono 86/125, zod 44, hono 57, fastify 2, redux 8, Increment 2 hono
63 and zod 48, zod-openapi killed at 300 s under lever one, lever two's cap
sweep (13.3 s, 65 capacity; low cap corrupts redux) all reproduce. One stale
digit: zx is 7, not 8, with the origin-following fix applied.

## Verdict

For everything built and measured across nine rounds (mutability and
variance, narrowing, spread, generics, classes, escape hatches, the trust
lattice), sound mode as designed is realistic across the board, and
essentially every number reproduces independently. What remains is scoped:

1. Library authoring work no compiler can do: zod's 21 signature changes
   (three semver-major) and hono's Context family (12 sites; 15 with
   Increment 2), a quarter of work per library, or `UnsafeVariance<T>`.
2. One permanent named exception: zod-openapi's test configuration, both
   mitigations tried and failed.
3. Two designed-but-unbuilt mechanisms: §D.11's report-site filter and the
   verified `fresh` marker. Designed-not-built numbers moved a lot this
   project (zod 21 became 44 once built), so they are not trusted at face
   value.
4. Section H (typed exceptions) is text only, with no dogfood measurement;
   the "across the board" claim holds for Phase 1' and Increment 2, not yet
   for Phase 3.

Round 7's six gaps: three closed by real builds, one closed into the named
exception, one half closed (declaration tier built, report-site filter
not), one reframed as authoring work.

Housekeeping (v3.10): three "seven sites" leftovers in §B.2 and §D.12; the
F.10 cross-reference to §M should point at §K.4 item 9; §0 lists the
generator `next(arg)`/`TReturn` question beside the four items; zx reads 7.

## Recommended next step (judge)

Not more open-ended design work. Build the two remaining mechanisms as
scratch spikes (100 to 300 lines each, on the precedent of the value-flow
relation and the freshness carrier), and start the production
implementation of Phase 1' and Increment 2, which has been measured twice
and is ready to move off scratch. Treat Section H as a separate later track
with its own first build-and-dogfood pass.

## Status

Design converged. No commits (user instruction). Next step is the user's
decision.
