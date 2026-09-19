// The declaration-file side of sound mode's trust boundary.
//
// Sound mode's gates apply where a value flows into a target that your own
// `.ts` sources declare. Whatever a declaration file declares keeps
// TypeScript's ordinary rules, because a program does not choose how its
// dependencies were written. `index.ts` and `rejected.ts` are global scripts,
// so `Animal` is in scope here.

interface VendorRegistry {
    admit(animals: Animal[]): void;
}

interface VendorOptions {
    label?: string;
}

interface VendorHolder {
    pet: Animal;
}
