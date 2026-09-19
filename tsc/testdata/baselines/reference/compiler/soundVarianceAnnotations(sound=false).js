//// [tests/cases/compiler/soundVarianceAnnotations.ts] ////

//// [soundVarianceAnnotations.ts]
// A declared `in`/`out` annotation wins over the syntactic table, exactly as it wins over
// TypeScript's probe. The existing relation-based annotation check still rejects an
// annotation the members contradict, so the syntactic rule does not weaken it.

interface Producer<out T> {
    produce(): T;
}
declare const producesDog: Producer<Dog>;
const producesAnimal: Producer<Animal> = producesDog;

interface Both<in out T> {
    produce(): T;
    consume(value: T): void;
}
declare const bothDog: Both<Dog>;
const bothSame: Both<Dog> = bothDog;

// `out T` is contradicted by a method that takes T.
interface WrongOut<out T> {
    consume(value: T): void;
}

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}


//// [soundVarianceAnnotations.js]
"use strict";
// A declared `in`/`out` annotation wins over the syntactic table, exactly as it wins over
// TypeScript's probe. The existing relation-based annotation check still rejects an
// annotation the members contradict, so the syntactic rule does not weaken it.
const producesAnimal = producesDog;
const bothSame = bothDog;
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
