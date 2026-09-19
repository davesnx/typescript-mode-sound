// @sound: true,false

// The same array question, asked from two files, must get the same answer whichever file the
// checker reaches first. The relation is part of the cache key, so a question asked at a
// declaration-conformance site can no longer answer a later value-flow question.
//
// The two halves are identical in shape and independent in their types. Under the rule this
// increment replaces, the file whose comparison ran first decided the answer for both.

// @filename: shapes.d.ts
export declare class Cage {
    private brandCage: void;
}
export declare class DogCage extends Cage {
    bark(): void;
}

// @filename: first.ts
import { Cage, DogCage } from "./shapes";

export class AlphaBase {
    private brandAlpha: void = undefined;
}
export class AlphaDog extends AlphaBase {
    bark(): void {}
}

// a declaration-conformance site: not a value flow, so it keeps the ordinary rule
interface AlphaKennel {
    pets: AlphaBase[];
}
interface AlphaDogKennel extends AlphaKennel {
    pets: AlphaDog[];
}

declare const alphaDogs: AlphaDog[];
export const alphaWide: AlphaBase[] = alphaDogs;

// @filename: second.ts
export class BetaBase {
    private brandBeta: void = undefined;
}
export class BetaDog extends BetaBase {
    bark(): void {}
}

declare const betaDogs: BetaDog[];
export const betaWide: BetaBase[] = betaDogs;

interface BetaKennel {
    pets: BetaBase[];
}
interface BetaDogKennel extends BetaKennel {
    pets: BetaDog[];
}
