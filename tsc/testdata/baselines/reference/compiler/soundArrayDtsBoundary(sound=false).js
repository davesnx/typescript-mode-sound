//// [tests/cases/compiler/soundArrayDtsBoundary.ts] ////

//// [lib.d.ts]
// The trust boundary for the array rule is the file whose declaration is being checked, not
// the file the target was declared in. A declaration file's own conformance keeps TypeScript's
// covariance, so the bundled lib still compares itself the way it always has.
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
// Accepted: the declaration under check lives in a declaration file.
interface DogKennel extends Kennel {
    pets: DogCage[];
}

//// [main.ts]
declare function localTake(animals: Animal[]): void;
declare const dogs: Dog[];

// Both rejected. `libTake` is declared in a `.d.ts` and is still checked by the sound rule,
// because the boundary is the call site's own file, not the signature's.
libTake(dogs);
localTake(dogs);

declare class Crate {
    private brandCrate: void;
}
declare class DogCrate extends Crate {
    bark(): void;
}
interface Store {
    pets: Crate[];
}
// Rejected: the same shape as DogKennel, written in sound-compiled source.
interface DogStore extends Store {
    pets: DogCrate[];
}

// Known defect, recorded so that a change to it is visible: the relation cache is keyed on the
// type pair alone, so the answer the declaration file already obtained for `DogCage[]` against
// `Cage[]` is reused here and this passes. Until the rule stops consulting the file under
// check, the answer to one array question depends on which file asked it first.
interface Shelter {
    pets: Cage[];
}
interface DogShelter extends Shelter {
    pets: DogCage[];
}


//// [main.js]
"use strict";
// Both rejected. `libTake` is declared in a `.d.ts` and is still checked by the sound rule,
// because the boundary is the call site's own file, not the signature's.
libTake(dogs);
localTake(dogs);
