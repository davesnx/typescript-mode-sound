//// [tests/cases/compiler/soundVarianceStatic.ts] ////

//// [soundVarianceStatic.ts]
// A phantom *static* member. synvar skips statics already, so no rule may change this
// file; the instance member `u` is the one that carries T.
export class C6<T> {
  static c6phantom?: { k?: string }
  readonly tag = "c6"
  read(): T { return undefined as unknown as T }
  declare u: { c6inst: (t: T) => T }
}
declare let sub: C6<string>
declare let sup: C6<string | number>
sup = sub


//// [soundVarianceStatic.js]
// A phantom *static* member. synvar skips statics already, so no rule may change this
// file; the instance member `u` is the one that carries T.
export class C6 {
    static c6phantom;
    tag = "c6";
    read() { return undefined; }
}
sup = sub;
