# Prior art on sound TypeScript + gradual boundary (from research-lit descendant)

## Topic A: prior art
1. Safe TypeScript (Rastogi, Swamy, Fournet, Bierman, Vekris, POPL 2015). https://goto.ucsd.edu/~pvekris/docs/safets.pdf ; tech report https://goto.ucsd.edu/~pvekris/docs/safets-tr.pdf ; https://www.cs.umd.edu/~aseem/safets.html
   - Interfaces can be qualified NOMINAL: inhabited only by instances of classes declared to implement them. Formal treatment of nominal class-based object types, interfaces, and structural object types with width subtyping side by side. Closest precedent for our design point.
   - Mechanism: RTTI on objects + partial erasure ("any" = values tagged with RTTI; erasure modality for untagged values); "differential subtyping" computes minimal RTTI. Soundness via inserted runtime checks, not by rejecting programs. 15% overhead on 100k+ LOC; bootstrapped compiler.
   - NOT static-only. Adopt vocabulary (nominal vs structural), not mechanism.
2/3. StrongScript / Concrete Types for TypeScript (Richards, Zappa Nardelli, Vitek, ECOOP 2015). https://drops.dagstuhl.de/entities/document/10.4230/LIPIcs.ECOOP.2015.76 ; slides https://ajacs.inria.fr/files/2015-03-23-Nardelli.pdf ; https://plg.uwaterloo.ca/~dynjs/strongscript/
   - Three annotation kinds: concrete `!C` (runtime tag-checked), `any`, optional/"like" `C` (unsound, from Thorn). Per-binding strictness dial.
   - No wrapping/blame: concrete types restrict values, checked by engine tag at point of use. Modified V8; up to 22% speedups.
   - Precedent for a two-tier trusted/enforced design and for NOT building contract/blame machinery.
4. Flow: favors soundness with a handful of exceptions. `any` contagious; `as` only widens (unsafe downcast needs `as any as T`); `unknown` true top; libdefs/flow-typed/[untyped] trusted; setState unsound (facebook/flow#3404). https://flow.org/en/docs/lang/types-and-expressions/ https://flow.org/en/docs/types/any/ https://flow.org/en/docs/types/casting/
5. Hegel: HM, OCaml-inspired, infers by declaration (`<_a>(_a) => _a`), rejects Array<number> -> Array<number|string>; trusts .d.ts. https://hegel.js.org/ https://github.com/JSMonk/hegel https://jsmonk.github.io/2024-01-29-last-days-of-hegel/
6. Sorbet: nominal; T.untyped single escape; per-file sigils (`# typed: false/true/strict/strong`); T.let/T.must static+runtime, T.cast runtime-checked, T.unsafe unchecked; RBI trusted statically. https://sorbet.org/docs/gradual https://sorbet.org/docs/type-assertions https://sorbet.org/docs/rbi
7. TypeScript's own unsoundness, 15 minimal examples (a-o): bivariant method params; covariant mutable arrays; any; assertions; unchecked indexed access; optional props + `in` narrowing with explicit undefined; numeric enum reverse mapping Color[3]; non-exhaustive switch; Function type returns any; detached method `this`; interface/class declaration merging (foo.numbers undefined); excess-property bypass via variable; shallow readonly; keyof with index signature = string|number; definite assignment `!`. Design goals disclaim soundness: https://github.com/microsoft/TypeScript/wiki/TypeScript-Design-Goals ; https://www.typescriptlang.org/docs/handbook/type-compatibility.html

## Topic B: gradual boundary
1. Wadler & Findler, "Well-Typed Programs Can't Be Blamed" (ESOP 2009) https://users.cs.northwestern.edu/~robby/pubs/papers/esop2009-wf.pdf — casts with blame labels, positive/negative blame, polarity flips under contravariance. Transferable idea for static-only: label every any/.d.ts crossing by provenance and direction; no runtime wrapping.
2. Survey: Flow (any contagious, libdefs trusted); Sorbet (sigils, tiered assertions); mypy (Any bidirectional, cast() static-only, stubs trusted, stubtest separate); pyright (Unknown vs Any diagnostics-only, https://github.com/microsoft/pyright/discussions/5101); Typed Racket (contracts at every boundary, Deep/Shallow/Optional; Takikawa et al. POPL 2016 "Is Sound Gradual Typing Dead?" mean >30x overhead https://www2.ccs.neu.edu/racket/pubs/popl16-tfgnvf.pdf). None use never/bottom as boundary vocabulary.
3. Typed Racket: Tobin-Hochstadt & Felleisen DLS 2006 (typed modules cannot go wrong), POPL 2008 (occurrence typing). https://docs.racket-lang.org/ts-guide/typed-untyped-interaction.html
4. Options for static-only Go checker:
   (a) any as silent top/bottom (mypy/Flow) - relabels current TS.
   (b) distinct "trusted but tracked" type with provenance (pyright Unknown split / Sorbet sigils) - permissive but auditable and gateable. Pragmatic default.
   (c) mandatory explicit narrowing/assertion at every untyped crossing (Flow unknown) - a lint, not soundness; a lie at the assertion site propagates.
   Recommendation: (b) as default, layer (c) selectively under sound mode. No static-only approach recovers runtime soundness; runtime casts are ruled out and POPL 2016 warns of their cost.
