//// [tests/cases/compiler/soundValueFlowDtsTarget.ts] ////

//// [main.ts]
export class Animal {
    private brand: void = undefined;
}
export class Dog extends Animal {
    bark(): void {}
}

//// [lib.d.ts]
import { Animal } from "./main";
export declare function libTake(animals: Animal[]): void;

//// [use.ts]
import { Animal, Dog } from "./main";
/* @sound assume ./lib */
import { libTake } from "./lib";

declare function ownTake(animals: Animal[]): void;
declare const dogs: Dog[];

libTake(dogs);
ownTake(dogs);


//// [main.js]
export class Animal {
    brand = undefined;
}
export class Dog extends Animal {
    bark() { }
}
//// [use.js]
/* @sound assume ./lib */
import { libTake } from "./lib";
libTake(dogs);
ownTake(dogs);
