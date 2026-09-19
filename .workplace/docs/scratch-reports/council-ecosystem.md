# Council: ecosystem/adoption contrarian — verdict REVISE (not rework)

Evidence: design §B,§D,§E,§F,§H,§I,§K,§N; ts-features §3 + table; lib.es5.d.ts (4599 lines, 80 interfaces, 133 any), lib.dom.d.ts (45125 lines, 1520 interfaces, 183 any); 5 real files (React Counter.tsx, Express controller, DI Node service, Express route, tRPC+zod handler, oclif CLI), lodash object.d.ts (get: 21 overloads).

Key findings
- Q3/Q4 strongest: Phase 1 (file-local, no imports) cannot check ANY real file; all 5 fail at the first import. Strictness line is untestable until Phase 2. Dogfooding in Phase 1 is synthetic only.
- Q9 factual inconsistency: §N says JSX "unknown until Phase 2" but §K puts JSX in Phase 3. React is unsupported for two phases.
- Q10: Any-crossing diagnostic is "rare" only because Phase 1 has no imports; in Phase 2 every object literal into an imported API crosses Any -> noise risk. Evaluate the 3-way Any split BEFORE Phase 2 dogfooding (Q11 amend).
- Q7: declared-site variance is cheap now, but Phase 2 needs hand-written variance-annotated nominal wrappers for Array<T>, Promise<T>, Map<K,V>; no owner/size in the design. Add an explicit Phase 2 workstream.
- Q1 keep; Q2 keep mechanism (fallback ambiguity rarely exercised; real friction is the Any boundary); Q5 keep rule (cost overstated); Q6 keep; Q8 realistic, lower enum impact rating (numeric enums a declining idiom); Q12 agree.

Proposed rule changes (all argued sound)
1. §B Phase 2: Partial<T>, Pick<T,K>, Omit<T,K>, Readonly<T> (and Required<T>) as hand-specified primitive nominal type formers with closed transform rules; general mapped types stay Phase 3.
2. §D: exempt `obj.method.bind(obj)` and `(...args) => obj.method(...args)` from this-detachment rejection (syntactic re-attachment); still reject `const f = obj.method`.
3. §H: infer `readonly T[]` for an unannotated bare-array parameter whose body has no mutation syntax (index assignment, push/pop/shift/unshift/splice/sort/reverse/copyWithin/fill); explicit mutable annotation only when mutation present.
4. §I: evaluate three-way Any split before Phase 2.
5. §K: owned, sized Phase 2 workstream for nominal wrappers of Array/Promise/Map and the DOM/Node surface the dogfood project touches.
6. §N Q9: fix to Phase 3.
7. Adoption: per-file `// @sound` pragma + per-rule tsconfig toggles. Non-negotiable: nominal identity, mutable-array invariance, reject bare `!` and unrelated `as`. Toggleable: this-detachment scope, excess-property-at-every-site, utility-type phase placement.

Diagnostics per 200 lines (scaled, ±50%): React ~70-90 (all "unsupported"), Node DI service ~13-15 (decorators dominate), zod/tRPC ~4-6.
Confidence: high on import-gate finding and lib counts; medium on per-200-line numbers.
