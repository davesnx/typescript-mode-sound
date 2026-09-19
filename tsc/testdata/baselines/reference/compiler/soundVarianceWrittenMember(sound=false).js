//// [tests/cases/compiler/soundVarianceWrittenMember.ts] ////

//// [soundVarianceWrittenMember.ts]
// The same shape, but one object literal writes the T-carrying key, so that member is
// not phantom and must keep its invariant occurrence under every rule.
export interface C3Unify<A> {
  c3phantom?: () => A extends C3<infer X> ? X : never
}
export interface C3<T> {
  readonly tag: "c3"
  read(): T
  u?: C3Unify<C3<T>>
}
export const writeU: C3<string> = {
  tag: "c3",
  read: () => "s",
  u: { c3phantom: () => "s" }
}
declare let sub: C3<string>
declare let sup: C3<string | number>
sup = sub


//// [soundVarianceWrittenMember.js]
export const writeU = {
    tag: "c3",
    read: () => "s",
    u: { c3phantom: () => "s" }
};
sup = sub;
