//// [tests/cases/compiler/soundVarianceDeclarationFile.ts] ////

//// [lib.d.ts]
export interface C5Unify<A> {
  c5phantom?: () => A extends C5<infer X> ? X : never
}
export interface C5<T> {
  readonly tag: "c5"
  read(): T
  u?: C5Unify<C5<T>>
}

//// [main.ts]
// The phantom member is declared in a .d.ts. synvar does not read declaration files
// while synvardts is off, so no rule may change this file.
import type { C5 } from "./lib.js"
declare let sub: C5<string>
declare let sup: C5<string | number>
sup = sub
sub = sup


//// [main.js]
sup = sub;
sub = sup;
export {};
