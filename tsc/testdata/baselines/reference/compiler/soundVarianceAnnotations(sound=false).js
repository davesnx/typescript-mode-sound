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
function produce<T>(value: T): Producer<T> { return { produce: () => value }; }
const fresh: Producer<Animal> = produce(new Dog());
const explicit: Producer<Animal> = produce<Dog>(new Dog());
function read(p: Producer<Animal> | Producer<Dog>) { return p["produce"](); }
interface ReadView<out A> { (): Producer<A> }
interface WriteView<out A> { (): WrongOut<A> }
interface DeferredView<out A> { (): Deferred<A> }
interface Deferred<out T> { consume(value: T): void }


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
function produce(value) { return { produce: () => value }; }
const fresh = produce(new Dog());
const explicit = produce(new Dog());
function read(p) { return p["produce"](); }
