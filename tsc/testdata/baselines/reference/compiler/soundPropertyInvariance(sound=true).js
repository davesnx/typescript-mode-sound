//// [tests/cases/compiler/soundPropertyInvariance.ts] ////

//// [soundPropertyInvariance.ts]
// A mutable data property is read and written through the same declared type. A source whose
// property is narrower cannot stand in for the target: a write through the target's view puts
// a value in it that a reader through the source's view does not expect.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface DogHolder {
    pet: Dog;
}
interface AnimalHolder {
    pet: Animal;
}

declare const dogHolder: DogHolder;
const widened: AnimalHolder = dogHolder;

// A function-typed data member is as writable as any other field, so it is governed too.
interface DogHandler {
    handle: (value: Dog) => void;
}
interface AnimalHandler {
    handle: (value: Animal) => void;
}
declare const dogHandler: DogHandler;
const widenedHandler: AnimalHandler = dogHandler;

// The same property type on both sides is fine.
interface AlsoDogHolder {
    pet: Dog;
}
declare const alsoDog: AlsoDogHolder;
const same: DogHolder = alsoDog;

// `unknown` is not an escape hatch. Accepting a narrower property into a mutable `unknown`
// one is the widening hole this rule exists to close: the write below stores a number where
// the other alias still reads a string, and the read crashes at run time. No `any`, no
// assertion and no declaration file are involved.
interface UnknownHolder {
    value: unknown;
}
declare const stringHolder: { value: string };
const intoUnknown: UnknownHolder = stringHolder;

// `any` is the declared escape hatch and keeps its pass.
interface AnyHolder {
    value: any;
}
const intoAny: AnyHolder = stringHolder;


//// [soundPropertyInvariance.js]
"use strict";
// A mutable data property is read and written through the same declared type. A source whose
// property is narrower cannot stand in for the target: a write through the target's view puts
// a value in it that a reader through the source's view does not expect.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
const widened = dogHolder;
const widenedHandler = dogHandler;
const same = alsoDog;
const intoUnknown = stringHolder;
const intoAny = stringHolder;
