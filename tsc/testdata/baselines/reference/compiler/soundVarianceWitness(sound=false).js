//// [tests/cases/compiler/soundVarianceWitness.ts] ////

//// [factory.d.ts]
import type { C8, C8Unify, c8Key } from "./main"
export declare function make<T>(v: T): C8<T> & { [c8Key]: C8Unify<C8<T>> & { get: () => T } }

//// [main.ts]
// Witness: a member all three rules call phantom, that a value really carries. Nothing
// in the program writes the key; the key is a unique symbol; the declared type mentions
// `this`. The value still gets the member, from a .d.ts-declared factory.
/* @sound assume ./factory */
import { make } from "./factory"

export const c8Key: unique symbol = Symbol.for("c8")

export interface C8Unify<A> {
  get?: A extends C8<infer X> ? () => X : never
}

export interface C8<T> {
  readonly tag: "c8"
  [c8Key]?: C8Unify<this>
}

export function leak(): number {
  const wide: C8<string | number> = make<string | number>(7)
  const narrow: C8<string> = wide // no cast: only the variance rule allows this
  const u = narrow[c8Key]
  const f = u?.get
  return f ? f().length : 0 // `length` of a number at run time
}


//// [main.js]
// Witness: a member all three rules call phantom, that a value really carries. Nothing
// in the program writes the key; the key is a unique symbol; the declared type mentions
// `this`. The value still gets the member, from a .d.ts-declared factory.
/* @sound assume ./factory */
import { make } from "./factory";
export const c8Key = Symbol.for("c8");
export function leak() {
    const wide = make(7);
    const narrow = wide; // no cast: only the variance rule allows this
    const u = narrow[c8Key];
    const f = u?.get;
    return f ? f().length : 0; // `length` of a number at run time
}
