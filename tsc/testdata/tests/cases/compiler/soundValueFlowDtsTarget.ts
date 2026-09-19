// @sound: true,false

// The trust boundary is the target's own declaration. A program does not choose how its
// dependencies declared their parameters, so a call into a signature declared in a `.d.ts` is
// checked the ordinary way; the same signature written here is checked by the sound rule.
//
// The element classes are declared in sound-compiled source on purpose. If they came from the
// declaration file too, the element-reachability rule would decline on its own and both calls
// would be accepted for a different reason, which would stop this case testing the boundary.

// @filename: main.ts
export class Animal {
    private brand: void = undefined;
}
export class Dog extends Animal {
    bark(): void {}
}

// @filename: lib.d.ts
import { Animal } from "./main";
export declare function libTake(animals: Animal[]): void;

// @filename: use.ts
import { Animal, Dog } from "./main";
import { libTake } from "./lib";

declare function ownTake(animals: Animal[]): void;
declare const dogs: Dog[];

libTake(dogs);
ownTake(dogs);
