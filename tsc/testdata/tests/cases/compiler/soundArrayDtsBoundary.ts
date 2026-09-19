// @sound: true,false

// The trust boundary for the array rule is the target's own declaration, reached through the
// relation the call site chose. Three separate reasons appear here, and only the last one
// rejects.

// @filename: lib.d.ts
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

// @filename: main.ts
declare const dogs: Dog[];

// Accepted, and for two independent reasons. The signature is declared in a `.d.ts`, so the
// call asks the ordinary relation; and both element types are declared there too, so the
// array is not a value this program can write through in the first place.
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
