//// [tests/cases/compiler/soundPropertyReadonly.ts] ////

//// [soundPropertyReadonly.ts]
// Readonly properties and getters remain covariant. A caller can rebind a method
// to another MethodAnimal. An implementation that uses this.produce() as a Dog
// would then receive an Animal.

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
// Readonly properties and getters remain covariant. A caller can rebind a method
// to another MethodAnimal. An implementation that uses this.produce() as a Dog
// would then receive an Animal.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const readonlyWide = readonlyDog;
const getsWide = getsDog;
const methodWide = methodDog;
