# Dogfood acceptance harness

One scripted measurement of the whole corpus under one compiler binary, and one
comparison between two such measurements. Run it after every checker increment.

## Run a measurement

```bash
cd /home/me/workplace/davesnx/typescript-mode-sound/.workplace/dogfood
cp ../../built/local/tsc /tmp/.../scratchpad/harness/tsc-<increment>   # the build changes under you
./measure.sh /tmp/.../scratchpad/harness/tsc-<increment> --label inc3-on --sound
```

Options: `--label <name>` (required), `--sound`, `--projects a,b,c`, `--runs N`
(median wall and peak memory over N runs; the diagnostic set comes from run 1
and any run that disagrees is marked UNSTABLE), `--parallel N` (correctness
passes only, the timings stop meaning anything).

`SOUND_EXP`, `SOUND_OFF`, `SOUND_ARRID_DEPTH`, `SOUND_VARCAP` and
`SOUND_INSTCAP` pass through to the compiler and are recorded in the results.
`--sound` is always a command-line flag; no project tsconfig is ever edited.

Output: `results/<label>/<project>.json` (full diagnostic set, counts, capacity
list, crash flag, timeout flag, wall, peak RSS, exit code, first 5 stderr
lines, binary path and sha256) and `results/<label>/summary.json`. Re-running
one project updates that project and rebuilds the summary from disk, so the
rest of the label stays intact.

`node --experimental-strip-types` runs the scripts; `measure.sh` is a wrapper
for the same thing. Typecheck them with
`../../node_modules/.bin/tsc -p tsconfig.json`.
Run the comparison and measurement tests from this directory with
`node --experimental-strip-types --test ../../tools/scripts/sound-gates.test.mts`.

## Compare two measurements

```bash
node --experimental-strip-types compare.ts phase1-on inc3-on [--no-increase]
```

By default, the comparison checks every project in either label, including
projects marked `releaseExcluded`. Both labels must contain the same projects.
The output shows each project's counts and the first ten differences in each
direction as `file(line,col): TScode`.

A missing or mixed build, crash, timeout, unstable run, incomplete
measurement or new capacity diagnostic fails the comparison. The harness checks
each package in each run before it combines the results. An unparsed diagnostic,
an inconsistent exit code or missing timing or memory data marks the project
`INCOMPLETE`.

For the release check, measure **all** projects, including opt-in entries via
`--projects`, on the same checkouts. Use `--no-increase` for each pair of
labels. It requires matching modes, sound environment and project configs.
Ordinary diagnostics must match exactly. New sound diagnostics require review.
Wall time and peak RSS must each stay within twice the base for every project,
ignoring results under 1 s and 256 MB. Only `--no-increase` skips projects
marked `releaseExcluded` and prints the reason for each exclusion.
Record the checkout commits separately. The harness checks the recorded binary
digests within each label but does not authenticate the measurements.

## Rules the harness enforces

- A fresh `--tsBuildInfoFile` for every run, unique per invocation and deleted
  afterwards. Composite projects replay stale diagnostics **and stale timings**
  otherwise; this was measured, not assumed.
- `GOMEMLIMIT=16GiB`, `TMPDIR` unset, `timeout -s KILL 600` per run,
  `/usr/bin/time -v` for wall and peak RSS.
- Crash means stdout or stderr matches `fatal error|panic:|^runtime:`. The exit
  code is 2 for ordinary diagnostics and for a crash alike, so it is never used
  to detect one. Exit 124 or 137 means the timeout killed the run.
- The comparison counts every occurrence of `(file, line, column, code)`.
  File paths are relative to the project root. An extra copy needs review even
  if a different diagnostic disappears. TS2589 and TS2859 also count toward
  capacity.
- Projects run sequentially by default.

## Corpus

`corpus.json` pins every project: checkout path, the tsconfig used, the remote
and the commit. `configs/<id>/` holds the six tsconfig files that are not in
any upstream repository, because TypeScript 7 removed options those projects
use. `restore.ts <dir>` clones a missing project at its pinned commit and
writes those files back; it does not install dependencies.

```bash
node --experimental-strip-types restore.ts /path/to/new/corpus [--projects zod,hono]
```

`hono-middleware` and `hono-middleware-spec` run one `-p --noEmit` per package,
45 each, because `--sound` is rejected with `--build` (TS5094).
`hono-middleware-spec` is marked opt-in and runs only when named in
`--projects`: it is the blow-up canary and costs 10 minutes under the r5 switch
set.

## Reference measurements, 2026-09-18

`phase1-off` and `phase1-on`: `built/local/tsc` 7.1.0-dev copied to
`scratchpad/harness/tsc-phase1`,
sha256 `b900c2e88aff24c842e0fde06d9508e33bbaeae2053670441b3c5eb97ce3a78b`.

`r5-final`: `scratchpad/reach/tsgo-r5`,
sha256 `9d90f97dfa8efe472c233f440a22bab910c564d09a7b79dd3e1599cb1954ecd3`, with

```
SOUND_OFF=structfallback,recheckfailures
SOUND_EXP=synvar,arrid,arridcap,noarrayvar,varhard,vf,tuparr,eoptscope,eoptorigin,eoptspread,arrreach
SOUND_ARRID_DEPTH=1 SOUND_VARCAP=500 --sound
```

`SOUND_ARRID_DEPTH=1` and `SOUND_VARCAP=500` are load-bearing. The binary's own
defaults give fastify-demo 2 and redux-app 2 instead of 1 and 8.

Diagnostics, then capacity in brackets when not zero. Wall is one run.

| project | off | on | r5-final | off wall | on wall | r5 wall |
|---|---|---|---|---|---|---|
| zod | 0 | timeout | 115 | 0.20 s | >600 s | 0.18 s |
| hono | 0 | 86 | 82 | 0.49 s | 0.78 s | 0.45 s |
| fastify-demo | 0 | 7 | 1 | 0.35 s | 0.62 s | 0.34 s |
| redux-app | 0 | 13 | 8 | 0.47 s | 0.65 s | 0.35 s |
| zx | 0 | 9 | 10 | 0.48 s | 0.32 s | 0.17 s |
| hono-middleware, 45 build configs | 0 | 61 [1] | 38 | 5.50 s | 7.94 s | 6.72 s |
| hono-middleware-spec, 45 spec configs | 7 | 127 [2] | 47 + 1 timeout | 15.51 s | 33.22 s | >600 s |
| commander | 10 | 194 | 204 | 2.00 s | 2.62 s | 3.27 s |
| preact | 474 | 482 | 486 | 0.26 s | 0.37 s | 0.47 s |
| nest-starter | 0 | 1 | 0 | 0.16 s | 0.34 s | 0.39 s |
| class-validator | 41 | 59 | 59 | 0.07 s | 0.08 s | 0.13 s |
| dt-semver | 0 | 0 | 0 | 0.05 s | 0.04 s | 0.09 s |
| effect | 3 | 1264 | 2698 | 2.18 s | 2.73 s | 2.86 s |
| effect-tests | 17 | 4945 | 8294 | 4.11 s | 5.54 s | 5.79 s |
| effect-platbrowser-dts | 0 | 2 | 22 | 0.19 s | 0.20 s | 0.20 s |

Zero crashes in all three labels.

## Cross-check against the recorded numbers

Every recorded value the corpus covers reproduces exactly: hono 86 as shipped;
Effect 3 off, 1264 on, 2698 final; Effect tests 17 off, 4945 on, 8294 final;
the Effect consumer view 0 / 2 / 22; and the whole spike-reach origin-following
row, zod 115, hono 82, fastify-demo 1, redux-app 8, zx 10, 45 build configs 38,
44 spec configs 47.

Two things need saying rather than adjusting:

- **zod cannot be measured under the Phase 1 design inside the 600 s limit.**
  W17 records 1,386 s and 209 GB for that run. The harness reports it as a
  timeout and refuses to compare the count.
- **One spec-config package exceeds 600 s under the r5 switch set.** That is
  zod-openapi, which spike-reach recorded as killed at 300 s without
  `SOUND_INSTCAP`. The other 44 packages give 47, the recorded number.

commander, preact, nest-starter, class-validator and dt-semver have no recorded
r5-final value. Ledger 06 measured them at step 0, a different switch set
(`SOUND_EXP=synvar,arrid`): 202, 494, 1, 61, 0 against r5-final's 204, 486, 0,
59, 0. Not a mismatch, not a check either.

## What the harness does not do

- It does not measure `tsc -b`. `--sound` is rejected there; only
  `"sound": true` in a tsconfig composes with a build, and the harness never
  edits a tsconfig.
- It does not rebuild `built/local/tsc`, install any project's dependencies, or
  write to Git.
- A timed-out project reports whatever it printed before the kill. That count
  is flagged and excluded from comparison, never repaired.
- `--runs N` gives a median, not a confidence interval. Two runs that disagree
  on the diagnostic set are flagged UNSTABLE, not reconciled.
