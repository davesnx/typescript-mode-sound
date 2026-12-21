// @sound: true,false

// @filename: main.ts
export class Animal {
    private brand: void = undefined;
}
export class Dog extends Animal {
    bark(): void {}
}

// @filename: lib.d.ts
import { Animal } from "./main";
export declare function libTake(animals: Animal[]): void;

// @filename: use.ts
import { Animal, Dog } from "./main";
/* @sound assume ./lib */
import { libTake } from "./lib";

declare function ownTake(animals: Animal[]): void;
declare const dogs: Dog[];

libTake(dogs);
ownTake(dogs);
