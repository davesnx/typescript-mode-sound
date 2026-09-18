//// [tests/cases/compiler/soundEmptyFile.ts] ////

//// [soundEmptyFile.ts]
// The trust-boundary rule (§A) exempts every declaration in the bundled default lib: a program
// that touches nothing but the ambient lib must produce zero errors under sound mode.
export {};


//// [soundEmptyFile.js]
export {};
