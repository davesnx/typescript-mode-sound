// @sound: true,false

// The trust boundary, for the writable-property occurrence. A generic declared in a
// declaration file keeps TypeScript's probe-based variance, so its writable property stays
// covariant and the program is not charged for how its dependency was written. The same
// declaration in sound-compiled source is read syntactically and is invariant.

// @filename: lib.d.ts
declare class Animal {
    private brand: void;
}
declare class Dog extends Animal {
    bark(): void;
}
interface LibBox<T> {
    value: T;
}

// @filename: main.ts
interface OwnBox<T> {
    value: T;
}

declare const libDog: LibBox<Dog>;
declare const ownDog: OwnBox<Dog>;

const libWide: LibBox<Animal> = libDog;
const ownWide: OwnBox<Animal> = ownDog;
