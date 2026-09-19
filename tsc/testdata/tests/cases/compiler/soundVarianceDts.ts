// @sound: true,false

// The trust boundary: a generic declared in a declaration file keeps TypeScript's
// probe-based variance, so its method parameters stay bivariant and the consumer is not
// charged for how the dependency was written. The same declaration written in
// sound-compiled source is read syntactically, and its method parameter is contravariant.

// @filename: lib.d.ts
declare class Animal {
    private brand: void;
}
declare class Dog extends Animal {
    bark(): void;
}
interface LibBox<T> {
    read(): T;
    write(value: T): void;
}

// @filename: main.ts
interface OwnBox<T> {
    read(): T;
    write(value: T): void;
}

declare const libDog: LibBox<Dog>;
declare const ownDog: OwnBox<Dog>;

const libWide: LibBox<Animal> = libDog;
const ownWide: OwnBox<Animal> = ownDog;
