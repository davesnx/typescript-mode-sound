//// [tests/cases/compiler/soundVarianceThisMember.ts] ////

//// [soundVarianceThisMember.ts]
// R-b target: T's only invariant occurrence is a declared-optional member whose type
// mentions `this`. Excluding it leaves T covariant, from `read(): T`.
export interface C1Unify<A> {
  C1?: () => A extends C1<infer X> ? X : never
}
export interface C1<T> {
  readonly tag: "c1"
  u?: C1Unify<this>
  read(): T
}
declare let sub: C1<string>
declare let sup: C1<string | number>
sup = sub // widening: accepted only once the member is excluded
sub = sup // narrowing: rejected either way


//// [soundVarianceThisMember.js]
sup = sub; // widening: accepted only once the member is excluded
sub = sup; // narrowing: rejected either way
export {};
