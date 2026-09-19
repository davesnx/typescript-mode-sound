//// [tests/cases/compiler/soundVarianceWritablePropertyDts.ts] ////

//// [lib.d.ts]
declare class Animal {
    private brand: void;
}
declare class Dog extends Animal {
    bark(): void;
}
interface LibBox<T> {
    value: T;
}

//// [main.ts]
interface OwnBox<T> {
    value: T;
}

declare const libDog: LibBox<Dog>;
declare const ownDog: OwnBox<Dog>;

const libWide: LibBox<Animal> = libDog;
const ownWide: OwnBox<Animal> = ownDog;


//// [main.js]
"use strict";
const libWide = libDog;
const ownWide = ownDog;
