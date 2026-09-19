# 10 — Port notes: the nine checker commits

How the measured scratch design became checker code, what changed on the way, and why.
Each commit was written test-first, verified against a reference binary at its own switch
set, and gated on `go build`, `go vet`, `go test ./... -count=1`, dprint, gofmt and the
three examples.

---

## The commits

**A — 5c96c0e23c4, array gate.** Takes `Array` out of the variance table and decides
mutable-array element compatibility by one identity question at the reference site, bounded
so it cannot nest. The bound is 1, which is the value every recorded corpus number was
produced with; the scratch binary defaults to 3 and gives fastify-demo and redux-app 2 and 2
against the recorded 1 and 8.

*Changed:* the identity path declines when either element type is the wildcard. Without
that, `T[] extends X[]` resolves false for every `T`, including `T = X`, because
`getConditionalType` reads a failed permissive comparison as proof that no instantiation can
match. The scratch design has this defect.

**B — 3445addb1fe, elaboration and pinned failures.** Two mechanisms the scratch tree
carries as R1 and R2. Neither shipped as written.

*Changed:* R1 became R1b. The scratch R1 removes the invariance explanation walk outright,
which loses the member path from the diagnostic sound mode adds most often. R1b bounds the
walk to depth one instead: the outermost failure is still explained member by member, and a
failure found inside it reports its verdict alone. Cost is then linear in the target's
members.

*Changed:* R2 became R2'. The scratch R2 treats a recorded failure as authoritative and skips
the re-walk, which strips the reason from the first report a user sees, because the pair is
normally compared once without error reporting before the reporting pass reaches it. It also
emits a bare duplicate beside the elaborated one at two zod sites. R2' pins the verdict and
lets the walk run for its text, which keeps the chain and removes the duplicates.

*Left alone:* the `Unmeasurable` branch of `typeArgumentsRelatedTo` shares the fresh-relater
hole but keeps upstream's unbounded `compareTypesIdentical`. Bounding it would change what a
nested `Unmeasurable` question answers outside sound mode. A runaway loop must pass through
the array rule, which declines at depth 1, so termination does not need it.

**C — d136f46424f, exactOptionalPropertyTypes scoping.** Scopes the option to properties whose
origin declaration is in sound-compiled source, following mapped-type origins through
`syntheticOrigin`, symmetrically on the adding and the stripping side.

*Changed:* scoping applies only when sound mode turned the option on. A project that sets
`exactOptionalPropertyTypes` itself keeps TypeScript's rule everywhere. The scratch design
scopes regardless, which silently changes behaviour for a project that asked for the option.
This is why Effect's counts differ from the reference by one key: Effect sets the option.

*Dropped:* `eoptspread`. Measured inert on the corpus, and three targeted constructions
against the reference binary, including the shape where a spread generates the optionality
rather than copying it, moved nothing. A mechanism with no observable effect does not ship.

**D — 033e9796e7d, syntactic variance.** Computes variance from the declaration's syntax
instead of probing it with the relation, as a least fixed point so the answer cannot depend on
symbol order. A declaration-file generic keeps the probe, now bounded at 500.

*Included:* the D-CONDVAR package. A conditional type's check or extends clause is an
occurrence whose direction cannot be read, so the parameter is `Unmeasurable` with a
structural fallback, lifted from Independent to Bivariant so the argument is not skipped;
`any` keeps its pass in that branch; a tuple wrapper in a check clause is not a storage slot.
The earlier `synvarcondskip` is rejected: it reproduces plain TypeScript, including
TypeScript's own conditional-type hole, and sound mode may not import that hole.

*Dropped:* `synvarfluent`, `synvarwrite` and the two together, all refuted on soundness;
`synvarprop`, which is Increment 2 arriving early; `synvarnoalias`, no benefit; `synvardts`
and friends, which cost 519 diagnostics; the phantom rules and every stats instrument.

**E1 — 4c03d834c57, value-flow relation.** Each write, argument, return and construction
chooses its relation from the target's own declaration before asking anything, so the gates
read the relation instead of a mutable field and the relation is part of the cache key.
`c.currentNode` is gone from both gates. Lands the recorded design numbers.

*Included:* `arrreach`, the element-reachability lever. Its performance motivation is
retracted and measurably false, but it costs nothing across five projects, eighty-nine
package configurations and sixty-three witnesses, and it removes a class of finding the trust
boundary should never have produced. It is kept on that ground, not the retracted one.

**E3 — 0787f6ec960, mutable property invariance.** A mutable data property the target declares
in sound-compiled source is invariant. Readonly, getters, setters, methods and constructors
are exempt; a function-typed data member is not. Adds 12 on the five recorded projects.

*Changed:* the pass for `unknown` is removed; only `any` keeps it. The scratch comment calls
it "the ordinary any-escape", but `unknown` is not an escape hatch, and a mutable `unknown`
property is exactly what the rule protects. Passing it reopens the widening hole with no
`any`, no assertion and no declaration file anywhere. Measured cost on nine projects: zero.

**E2 — 38f41dd3a1d, freshness carrier.** A returned object literal keeps its freshness as a
memoised marked copy, because the widening of an inferred return type erases it before any
comparison runs. The carrier is a type, not walk state, since the relater's inputs must be
pure functions of the types compared.

*Measured:* it removes three diagnostics, all hono's conninfo shape, and adds none.
spike-fresh §5.1 records eight of eleven; three is what this configuration gives.

*Sequencing:* the carrier's only consumer is E3's rule, so shipping it first would have been
inert. E3 and E2 were therefore swapped.

**E2b — ecfd17cf9e1, invariance reasons.** Two diagnostics, 100074 for the property rule and
100075 for the array rule, so a chain ends with the reason rather than with "incompatible".
The array rule previously rejected with no reason at all. Corpus keys unchanged.

**W48 — 645b3c6cacf, inferred tier.** A site in a `.js` or `.jsx` file chooses the ordinary
relation whatever the target is, and the four source-side syntactic gates skip JavaScript
nodes. A JavaScript declaration is still consumed as checked from the outside, so only the
site moves the boundary. Removes 19 sound-gate diagnostics from JavaScript files and leaves
every TypeScript count untouched. The strict-family half is not implemented: those options
are checker-wide, and per-file resolution would need a second checker.

---

## Lint patterns this codebase wants

- `slices.ContainsFunc` for any "does some element satisfy" loop.
- `for range N` for a counted loop.
- No empty `case` arms; use an `if`.
- Run `npx hereby lint` before every commit. Every finding in this work was mechanical.
- The diagnostics generator's `npx dprint fmt` step fails in the sandbox on a read-only cache
  directory. Run `go generate ./...` in the diagnostics package, then `dprint fmt` the three
  generated files by hand with a writable cache.

---

## Porting lessons

**Charge a budget on entry.** The variance budget was first spent after the relation cache
probe, so a cached comparison cost nothing and the bound was far larger than its number said.
It showed as redux reporting 7 where the reference reported 13. A bound on work has to be
charged before the work is looked up, not after.

**Read what a mechanism costs in messages, not only in seconds.** Both of Increment B's
scratch mechanisms are faster and both make the headline diagnostic worse. The diagnostic
sound mode adds most often is the one whose explanation these mechanisms remove.

**Gate every new path on `c.sound`, and prove the non-sound path byte-identical.** Two paths
were missed and caught in review: the `any` pass in the `Unmeasurable` branch, and the
`unknown` pass in the property rule. For the JavaScript tier the proof was direct: the same
program compiled by the previous binary and this one, without `--sound`, byte for byte.

**A switch name in a scratch tree is not the mechanism.** `SOUND_OFF=structfallback` names the
upstream behaviour, and turning it off is what ships. Reading the name as the mechanism
inverts the port.

**Verify a witness is causal before trusting it.** Two constructions for the variance budget
looked right and tested nothing: one the relation cache collapsed to linear cost, the other
the array rule rejected on its own. The shipped one is checked both ways, rejected at the
bound and accepted at fifty million.
