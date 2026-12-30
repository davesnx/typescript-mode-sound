//// [tests/cases/compiler/soundPropertyDts.ts] ////

//// [lib.d.ts]
export declare class Animal {
    private brand: void;
}
export declare class Dog extends Animal {
    bark(): void;
}
export interface LibHolder {
    pet: Animal;
}

//// [main.ts]
import { Animal, Dog, LibHolder } from "./lib";

interface OwnHolder {
    pet: Animal;
}
interface DogHolder {
    pet: Dog;
}

declare const dogHolder: DogHolder;

const intoLib: LibHolder = dogHolder;

const intoOwn: OwnHolder = dogHolder;


//// [main.js]
const intoLib = dogHolder;
const intoOwn = dogHolder;
export {};
