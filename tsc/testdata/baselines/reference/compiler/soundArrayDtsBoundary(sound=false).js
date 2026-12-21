//// [tests/cases/compiler/soundArrayDtsBoundary.ts] ////

//// [lib.d.ts]
/* @sound contract */
declare class Animal {
    private brand: void;
}
declare class Dog extends Animal {
    bark(): void;
}
declare function libTake(animals: Animal[]): void;

declare class Cage {
    private brandCage: void;
}
declare class DogCage extends Cage {
    bark(): void;
}
interface Kennel {
    pets: Cage[];
}
// Accepted: a declaration file's own conformance is not a value flow.
interface DogKennel extends Kennel {
    pets: DogCage[];
}

//// [main.ts]
declare const dogs: Dog[];

libTake(dogs);

declare class Crate {
    private brandCrate: void;
}
declare class DogCrate extends Crate {
    bark(): void;
}
interface Store {
    pets: Crate[];
}
// Accepted: extending an interface is declaration conformance, not a value flow, even though
// both element types are declared here.
interface DogStore extends Store {
    pets: DogCrate[];
}

// Rejected: a write into a target this program declared, with an element type it declared.
declare const crates: DogCrate[];
declare function ownTake(crates: Crate[]): void;
ownTake(crates);


//// [main.js]
"use strict";
libTake(dogs);
ownTake(crates);
