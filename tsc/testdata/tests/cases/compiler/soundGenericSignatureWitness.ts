// @sound: true,false

// Assignability of two generic signatures is existential: the source is assignable when some
// instantiation of it relates to the target with the target's own type parameters held rigid.
// Upstream tries the one instantiation inference produces. Sound mode tries the positional
// mapping first, the source's i-th type parameter to the target's i-th, which is the witness a
// reader means when the two declarations read the same. Trying it only ever adds an accepting
// witness: where it does not relate, the walk falls through to upstream's candidate unchanged.

// @filename: pkg.ts
export type Same<Out, In extends Out> = In & { [K in Exclude<keyof In, keyof Out>]: never };
export interface Opts {
    loader?: string;
}
export interface Res<P extends Opts = Opts> {
    code: string;
    legal: string | (P["loader"] extends "x" ? never : undefined);
}

// @filename: vendored.ts
// The same alias declared a second time, the way a vendored copy of a package's types declares
// it. Nothing else here differs from importing the first one.
export type Same<Out, In extends Out> = In & { [K in Exclude<keyof In, keyof Out>]: never };

// @filename: main.ts
import type { Opts, Res, Same as PkgSame } from "./pkg";
import type { Same as VendoredSame } from "./vendored";

interface PkgLike {
    transform: <T extends Opts>(input: string, options?: PkgSame<Opts, T>) => Promise<Res<T>>;
}
interface VendoredLike {
    transform: <T extends Opts>(input: string, options?: VendoredSame<Opts, T>) => Promise<Res<T>>;
}

// Accepted. `transform` is writable and declared here, so the property rule demands identity of
// the two signatures, and they are the same signature written twice. Inference cannot decompose
// `Same<Opts, T>`, so it binds the source's `T` to the whole parameter type, the source return
// type comes out as `Promise<Res<Same<Opts, T>>>`, a type no value holds, and the property rule
// then fires on `legal`. The positional witness is not exposed to that.
declare const vendored: VendoredLike;
const asPkg: PkgLike = vendored;

// Rejected. The positional witness is tried and does not relate, so the answer is upstream's.
// The return type puts the type parameter in a writable property, and widening it there is a
// real hazard: a write of `undefined` through the target's view is read as `T` through the
// source's.
declare const widen: <T>(x: T) => { value: T };
const widened: <T>(x: T) => { value: T | undefined } = widen;

// Rejected. Neither witness relates: the parameter types differ.
declare const takesNumber: <T>(x: number) => T;
const takesString: <T>(x: string) => T = takesNumber;

// Rejected, and the same hazard as the case above with the writable property behind a named
// generic. Two references to the same generic interface are decided by its declaration-site
// variance table, and `Box` is invariant in `T` because `value` is writable, so the type
// argument fails and the structural fallback reports the reason. The positional witness does
// not change that either way.
interface Box<T> {
    value: T;
}
declare const boxed: <T>(x: T) => Box<T>;
const boxedWider: <T>(x: T) => Box<T | undefined> = boxed;

export { asPkg, widened, takesString, boxedWider };
