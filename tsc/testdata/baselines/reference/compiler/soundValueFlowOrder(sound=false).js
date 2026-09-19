//// [tests/cases/compiler/soundValueFlowOrder.ts] ////

//// [shapes.d.ts]
export declare class Cage {
    private brandCage: void;
}
export declare class DogCage extends Cage {
    bark(): void;
}

//// [first.ts]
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

//// [second.ts]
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


//// [first.js]
export class AlphaBase {
    brandAlpha = undefined;
}
export class AlphaDog extends AlphaBase {
    bark() { }
}
export const alphaWide = alphaDogs;
//// [second.js]
export class BetaBase {
    brandBeta = undefined;
}
export class BetaDog extends BetaBase {
    bark() { }
}
export const betaWide = betaDogs;
