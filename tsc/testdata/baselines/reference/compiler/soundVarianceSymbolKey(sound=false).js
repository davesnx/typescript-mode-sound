//// [tests/cases/compiler/soundVarianceSymbolKey.ts] ////

//// [soundVarianceSymbolKey.ts]
// R-c target: the phantom member's name is a computed `unique symbol` key.
export const c7Key: unique symbol = Symbol.for("c7")
export interface C7Unify<A> {
  c7phantom?: () => A extends C7<infer X> ? X : never
}
export interface C7<T> {
  readonly tag: "c7"
  read(): T
  [c7Key]?: C7Unify<C7<T>>
}
declare let sub: C7<string>
declare let sup: C7<string | number>
sup = sub
sub = sup


//// [soundVarianceSymbolKey.js]
// R-c target: the phantom member's name is a computed `unique symbol` key.
export const c7Key = Symbol.for("c7");
sup = sub;
sub = sup;
