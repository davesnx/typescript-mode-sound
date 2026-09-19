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

// Accepted: the target property is declared in a declaration file.
const intoLib: LibHolder = dogHolder;

// Rejected: the target property is declared here.
const intoOwn: OwnHolder = dogHolder;


//// [main.js]
// Accepted: the target property is declared in a declaration file.
const intoLib = dogHolder;
// Rejected: the target property is declared here.
const intoOwn = dogHolder;
export {};
