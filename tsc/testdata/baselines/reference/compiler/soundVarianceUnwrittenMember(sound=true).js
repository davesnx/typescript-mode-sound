//// [tests/cases/compiler/soundVarianceUnwrittenMember.ts] ////

//// [soundVarianceUnwrittenMember.ts]
// R-a target: two declared-optional members no expression in the program writes.
export interface C2Unify<A> {
  c2phantom?: () => A extends C2<infer X> ? X : never
}
export interface C2<T> {
  readonly tag: "c2"
  read(): T
  u?: C2Unify<C2<T>>
}
declare let sub: C2<string>
declare let sup: C2<string | number>
sup = sub
sub = sup


//// [soundVarianceUnwrittenMember.js]
sup = sub;
sub = sup;
export {};
