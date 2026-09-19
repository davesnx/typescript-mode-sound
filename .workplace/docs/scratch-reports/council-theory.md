# Council: type theorist — verdict REVISE; keep unification + isSubtype, 3 blockers

BLOCKER 1 (§A 240-254): Phase-1 rule "array/object literal always a syntactic value" generalizes mutable containers -> classic polymorphic-mutable-cell hole.
  let box = { data: [] }; box.data.push(1); const s: string = box.data[0]; s.toUpperCase()
  Fix: array literals and object literals with mutable fields are expansive (not generalized), as OCaml/SML. `let x = { data: [] }` stays monomorphic (weak type variable resolved by first use, or require annotation).

BLOCKER 2 (§C/§G): declared `in`/`out` variance is trusted, never verified against the body.
  interface Tree<out T> { value: T; children: Tree<T>[] }  // children is a mutable array => T invariant; `out` unsound
  Fix: variance-validity pass in declare.go: compute actual variance of every type-parameter occurrence (flip in function params, invariant in mutable array elements and mutable fields with setters/writes), reject if less permissive than declared. New diagnostic + acceptance test.

BLOCKER 3 (§A 189-218): isSubtype has no TypeVar case; "anything else: false" rejects `function first<T>(a:T,b:T):T { return a }`. Also Any leaks through unify: `identity(raw)` with raw: any binds T := Any with NO recorded crossing, breaking §I "every crossing recorded".
  Fix: isSubtype(TypeVar, X)/(X, TypeVar): prune then recurse; same variable => true; unbound var vs concrete => unify (equality) and record; bind/unify gets an Any-crossing hook. Add test: generic arg of type any records a crossing.

SHOULD-FIX 4 (§E): exhaustiveness closedness must be semantic (members drawn from one named closed alias), survive narrowing before the switch. Syntactic "must be a named alias" rejects idiomatic early-return-then-switch.
SHOULD-FIX 5 (§B): field-name fallback undefined for optional fields; pick: required ⊆ keys ⊆ required ∪ optional, unique match else ambiguous; add test with optional field.
SHOULD-FIX 6 (§B): bidirectional literal against a Union expected type (dispatch({kind:"circle", r:5}) where param is Shape): try each member, unique match wins, else ambiguous diagnostic; add test.
SHOULD-FIX 7 (§A/§H): polarity walk must treat mutable array element / mutable field as invariant NOW (both polarities); only the ergonomic relaxation is deferred.
SHOULD-FIX 8 (§E): narrowing `T | undefined` where T is an unresolved type parameter (firstOrDefault<T>(x: T | undefined, def: T): T).
NIT 9: printer needs canonical name synthesis for inference-only vars (forall T. (T) => T); not "free".
NIT 10: recursion guard key should include direction (sub, sup) or state the coinductive argument for mixed variance.
NIT 11: define type equality for mutable-to-mutable array (mutual isSubtype or union-find identity).

Verdict on §A: keep unification + isSubtype (Simple-sub would not fix blockers 1-2; only 3 is avoided by construction). Confidence high on 1-6.
