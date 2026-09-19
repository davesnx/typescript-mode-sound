//// [tests/cases/compiler/soundPropertyReadonly.ts] ////

//// [soundPropertyReadonly.ts]
// A readonly property has no write position, so it keeps TypeScript's covariance. So does a
// getter, and so does a method-syntax member, whose parameters the method rule already
// governs.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface ReadonlyDog {
    readonly pet: Dog;
}
interface ReadonlyAnimal {
    readonly pet: Animal;
}
declare const readonlyDog: ReadonlyDog;
const readonlyWide: ReadonlyAnimal = readonlyDog;

interface GetsDog {
    get pet(): Dog;
}
interface GetsAnimal {
    get pet(): Animal;
}
declare const getsDog: GetsDog;
const getsWide: GetsAnimal = getsDog;

interface MethodDog {
    produce(): Dog;
}
interface MethodAnimal {
    produce(): Animal;
}
declare const methodDog: MethodDog;
const methodWide: MethodAnimal = methodDog;


//// [soundPropertyReadonly.js]
"use strict";
// A readonly property has no write position, so it keeps TypeScript's covariance. So does a
// getter, and so does a method-syntax member, whose parameters the method rule already
// governs.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const readonlyWide = readonlyDog;
const getsWide = getsDog;
const methodWide = methodDog;
