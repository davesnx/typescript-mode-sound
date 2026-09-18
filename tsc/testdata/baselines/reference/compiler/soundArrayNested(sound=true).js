//// [tests/cases/compiler/soundArrayNested.ts] ////

//// [soundArrayNested.ts]
class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

declare const dogs: Dog[];
declare const dogMatrix: Dog[][];
declare const readonlyDogs: readonly Dog[];
declare const dogTuple: [Dog];

// The outer array's element type is itself a mutable array, so the outer question is decided
// by identity of `Dog[]` and `Animal[]`, which differ.
const matrix: Animal[][] = dogMatrix;

// A readonly view keeps TypeScript's covariance, whether the source is readonly or mutable.
const readonlyView: readonly Animal[] = readonlyDogs;
const readonlyOfMutable: readonly Animal[] = dogs;

// A tuple source is compared slot by slot, not through the array rule.
const tuple: [Animal] = dogTuple;

// A freshly built array literal has no other live binding to protect, so it keeps the
// covariant answer at every nesting level.
const fromLiteral: Animal[] = [new Dog()];
const nestedLiteral: Animal[][] = [[new Dog()]];


//// [soundArrayNested.js]
"use strict";
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// The outer array's element type is itself a mutable array, so the outer question is decided
// by identity of `Dog[]` and `Animal[]`, which differ.
const matrix = dogMatrix;
// A readonly view keeps TypeScript's covariance, whether the source is readonly or mutable.
const readonlyView = readonlyDogs;
const readonlyOfMutable = dogs;
// A tuple source is compared slot by slot, not through the array rule.
const tuple = dogTuple;
// A freshly built array literal has no other live binding to protect, so it keeps the
// covariant answer at every nesting level.
const fromLiteral = [new Dog()];
const nestedLiteral = [[new Dog()]];
