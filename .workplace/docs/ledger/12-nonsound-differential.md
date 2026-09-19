# 12 — The fork with sound off matches the upstream base

**Verdict: PASS.** With the `sound` option off, the fork produces the same
diagnostics as the upstream base on all 15 dogfood projects and all 4 example
programs. Zero diagnostics are unique to either side. No project is measurably
slower.

One difference exists, and it is by design: upstream rejects the `sound` key.
Section 4 records it.

## 1. Binaries

| role | path | sha256 |
| --- | --- | --- |
| upstream base | built from worktree `upstream-base/tsc`, commit `5c2f7abf173` | `33497b5de8d6c1028181601f85f69d8b19d67a9e4bcae8d252acd1d3ad42d5d2` |
| fork | `scratchpad/parent-verify/tsc-w51`, commit `8beee40b4ae` | `535e44fda7885693708cb4bcfe0e4a3b7d7ee205ab637578feac2a59cbeb5014` |

Commit `5c2f7abf173` is `Update to Go 1.27 (#63902)` on `upstream/main`. The
fork adds eleven commits on top of it, all in `tsc/`.

Go 1.27.1 from `.workplace/tools`, `GOFLAGS=-p=16`, `GOMAXPROCS=16`.

## 2. Corpus differential

Labels `upstream-off` and `fork-off` (14 projects), then `upstream-off-spec`
and `fork-off-spec` (the opt-in canary). Neither pass used `--sound`.

`compare.ts upstream-off fork-off` and `compare.ts upstream-off-spec
fork-off-spec` both print `OK` and exit 0.

| project | upstream diags | fork diags | only upstream | only fork | upstream wall | fork wall |
| --- | --- | --- | --- | --- | --- | --- |
| zod | 0 | 0 | 0 | 0 | 0.16 s | 0.12 s |
| hono | 0 | 0 | 0 | 0 | 0.36 s | 0.33 s |
| fastify-demo | 0 | 0 | 0 | 0 | 0.26 s | 0.24 s |
| redux-app | 0 | 0 | 0 | 0 | 0.25 s | 0.24 s |
| zx | 0 | 0 | 0 | 0 | 0.10 s | 0.11 s |
| hono-middleware, 45 configs | 0 | 0 | 0 | 0 | 2.34 s | 2.43 s |
| commander | 10 | 10 | 0 | 0 | 1.18 s | 1.27 s |
| preact | 474 | 474 | 0 | 0 | 0.20 s | 0.18 s |
| nest-starter | 0 | 0 | 0 | 0 | 0.08 s | 0.08 s |
| class-validator | 41 | 41 | 0 | 0 | 0.03 s | 0.03 s |
| dt-semver | 0 | 0 | 0 | 0 | 0.02 s | 0.02 s |
| effect | 3 | 3 | 0 | 0 | 1.40 s | 1.48 s |
| effect-tests | 17 | 17 | 0 | 0 | 2.57 s | 2.62 s |
| effect-platbrowser-dts | 0 | 0 | 0 | 0 | 0.12 s | 0.11 s |
| hono-middleware-spec, 45 configs | 7 | 7 | 0 | 0 | 6.93 s | 6.87 s |

Totals: 552 diagnostics on each side. Zero capacity diagnostics, zero crashes
and zero timeouts on each side.

Every count equals the recorded `off` column of the dogfood README.

### 2.1 No timeout with sound off

The task expected the spec canary to take about 10 minutes because one package
times out at 600 s. That timeout belongs to the r5 switch set with sound on.
With sound off the whole canary finishes in 7 s on both binaries, as the
README's `off` column already records at 15.51 s.

### 2.2 Wall times

The largest single-run increase is zx at +10 %, which is one 10 ms tick on a
0.10 s run. No project reaches the 20 % threshold, so the rule asked for no
medians. The four largest positive deltas were re-measured anyway with
`--runs 3`:

| project | upstream median | fork median | delta |
| --- | --- | --- | --- |
| zx | 0.10 s | 0.10 s | 0.0 % |
| hono-middleware | 2.39 s | 2.38 s | -0.4 % |
| commander | 1.19 s | 1.21 s | +1.7 % |
| effect | 1.40 s | 1.44 s | +2.9 % |

The single-run deltas are measurement noise. Peak RSS agrees to within 8 %.

## 3. Examples differential

All three example tsconfig files set `"sound": true`, so a plain `-p` run is
not a sound-off run for either binary. The comparison therefore passes the same
explicit flags to both binaries, with `--ignoreConfig` and the source files
named, replicating each tsconfig's options minus `sound`.

| program | upstream output | fork output | diff |
| --- | --- | --- | --- |
| sound-tour `index.ts` | empty, exit 0 | empty, exit 0 | identical |
| sound-tour `rejected.ts` | empty, exit 0 | empty, exit 0 | identical |
| effect, 5 source files | empty, exit 0 | empty, exit 0 | identical |
| react-todo, 7 source files | empty, exit 0 | empty, exit 0 | identical |

`rejected.ts` is clean on both binaries. This confirms the sound-tour README:
all thirteen diagnostics of that file come from sound mode, not from an
ordinary type mistake.

The fork was also run the requested way, `-p tsconfig.json --sound false`, on
all three examples and on `tsconfig.rejected.json`. Each exits 0 with no
output, so the command-line flag does override `"sound": true` in a tsconfig.

## 4. The one difference, and it is by design

The upstream binary cannot read the example tsconfig files:

```
tsconfig.json(3,9): error TS5023: Unknown compiler option 'sound'.
```

It rejects the flag too:

```
error TS5023: Unknown compiler option '--sound'.
```

This is the new option itself, not a change to any existing behaviour. No
dogfood project sets the `sound` key, so the corpus differential is unaffected.

## 5. Conclusion

No non-sound behaviour change was found, so no fork commit had to be bisected.
The eleven fork commits gate every change behind the `sound` option.

## 6. Commands

```sh
source .workplace/tools/env.sh
export GOFLAGS=-p=16 GOMAXPROCS=16
cd .workplace/worktrees/upstream-base/tsc && go build -o <scratch>/tsc-upstream ./cmd/tsc

cd .workplace/dogfood
./measure.sh <scratch>/tsc-upstream --label upstream-off
./measure.sh <parent-verify>/tsc-w51 --label fork-off
./measure.sh <scratch>/tsc-upstream --label upstream-off-spec --projects hono-middleware-spec
./measure.sh <parent-verify>/tsc-w51 --label fork-off-spec --projects hono-middleware-spec
node --experimental-strip-types compare.ts upstream-off fork-off
node --experimental-strip-types compare.ts upstream-off-spec fork-off-spec
```

Raw logs and example outputs: `scratchpad/nonsound-diff/`. Harness results:
`.workplace/dogfood/results/{upstream,fork}-off{,-spec,-m3}/`.
