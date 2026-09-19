//// [tests/cases/compiler/soundVarianceWritableProperty.ts] ////

//// [soundVarianceWritableProperty.ts]
// Two references to the same generic are decided by its variance table, never by the
// structural property comparison, so the table has to say what the property rule says: a
// writable data property is read and written through the same declared type, which makes the
// type parameters in it an invariant occurrence. A `readonly` property is a read-only view and
// stays covariant, and a method keeps the method rule.

class Animal {
    private brand: void = undefined;
}
class Dog extends Animal {
    bark(): void {}
}

interface Box<T> {
    value: T;
}
declare const dogBox: Box<Dog>;

// Rejected: `value` is writable, so a write of an `Animal` through the target's view is read
// as a `Dog` through the source's.
const animalBox: Box<Animal> = dogBox;

// Accepted: no write position is left.
interface ReadonlyBox<T> {
    readonly value: T;
}
declare const roDogBox: ReadonlyBox<Dog>;
const roAnimalBox: ReadonlyBox<Animal> = roDogBox;

// A class field is as writable as an interface property.
class Cell<T> {
    constructor(public value: T) {}
}
declare const dogCell: Cell<Dog>;
const animalCell: Cell<Animal> = dogCell;

// A method keeps the method rule: its parameter is a contravariant occurrence and its return
// type a covariant one, so this type is still contravariant in `T`.
interface Sink<T> {
    take(value: T): void;
}
declare const animalSink: Sink<Animal>;
const dogSink: Sink<Dog> = animalSink;

// A phantom variance marker is exempt, the same exemption the structural rule makes. The
// property is writable, but the type argument it carries cannot be observed: calling it needs
// an argument of type `never`, and nothing produces one. Without this, every library that
// declares variance with a marker property becomes invariant in every parameter.
type Covariant<A> = (_: never) => A;
interface Marked<A> {
    _A: Covariant<A>;
    label: string;
}
declare const dogMarked: Marked<Dog>;
const animalMarked: Marked<Animal> = dogMarked;

// The exemption reaches the marker itself, not a type that merely holds one: `holder` is a
// writable property whose type has a property of its own, so the type argument is observable
// through it and the occurrence is invariant. This is what the structural rule already does.
interface MarkerHolder<A> {
    holder: Marked<A>;
}
declare const dogHolder: MarkerHolder<Dog>;
const animalHolder: MarkerHolder<Animal> = dogHolder;

// Holding the marker type through a readonly property keeps it covariant, which is the shape
// a library writes.
interface ReadonlyMarkerHolder<A> {
    readonly holder: Marked<A>;
}
declare const roDogHolder: ReadonlyMarkerHolder<Dog>;
const roAnimalHolder: ReadonlyMarkerHolder<Animal> = roDogHolder;

// An `out` annotation wins over the members, and the existing annotation check is what reports
// that the members contradict it.
interface Declared<out T> {
    value: T;
}

export { animalBox, roAnimalBox, animalCell, dogSink, animalMarked, animalHolder, roAnimalHolder };


//// [soundVarianceWritableProperty.js]
// Two references to the same generic are decided by its variance table, never by the
// structural property comparison, so the table has to say what the property rule says: a
// writable data property is read and written through the same declared type, which makes the
// type parameters in it an invariant occurrence. A `readonly` property is a read-only view and
// stays covariant, and a method keeps the method rule.
class Animal {
    brand = undefined;
}
class Dog extends Animal {
    bark() { }
}
// Rejected: `value` is writable, so a write of an `Animal` through the target's view is read
// as a `Dog` through the source's.
const animalBox = dogBox;
const roAnimalBox = roDogBox;
// A class field is as writable as an interface property.
class Cell {
    value;
    constructor(value) {
        this.value = value;
    }
}
const animalCell = dogCell;
const dogSink = animalSink;
const animalMarked = dogMarked;
const animalHolder = dogHolder;
const roAnimalHolder = roDogHolder;
export { animalBox, roAnimalBox, animalCell, dogSink, animalMarked, animalHolder, roAnimalHolder };
