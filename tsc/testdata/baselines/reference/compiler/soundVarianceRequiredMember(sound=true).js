//// [tests/cases/compiler/soundVarianceRequiredMember.ts] ////

//// [soundVarianceRequiredMember.ts]
// The same shape with every member required. No rule may touch it.
export interface C4Unify<A> {
  c4phantom: () => A extends C4<infer X> ? X : never
}
export interface C4<T> {
  readonly tag: "c4"
  read(): T
  u: C4Unify<C4<T>>
}
declare let sub: C4<string>
declare let sup: C4<string | number>
sup = sub


//// [soundVarianceRequiredMember.js]
sup = sub;
export {};
