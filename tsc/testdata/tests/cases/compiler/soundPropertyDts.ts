// @sound: true,false

// Only a property the target declares in sound-compiled source is governed. A target declared
// in a declaration file keeps TypeScript's rule, because the program does not choose how its
// dependencies declared their properties.

// @filename: lib.d.ts
export declare class Animal {
    private brand: void;
}
export declare class Dog extends Animal {
    bark(): void;
}
export interface LibHolder {
    pet: Animal;
}

// @filename: main.ts
import { Animal, Dog, LibHolder } from "./lib";

interface OwnHolder {
    pet: Animal;
}
interface DogHolder {
    pet: Dog;
}

declare const dogHolder: DogHolder;

// Accepted: the target property is declared in a declaration file.
const intoLib: LibHolder = dogHolder;

// Rejected: the target property is declared here.
const intoOwn: OwnHolder = dogHolder;
