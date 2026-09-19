//// [tests/cases/compiler/soundExactOptionalOrigin.ts] ////

//// [lib.d.ts]
interface LibOpts {
    a?: string;
}
interface LibReq {
    b: string;
}

//// [main.ts]
interface MyOpts {
    a?: string;
}
interface MyReq {
    b: string;
}

// Sound mode turns exactOptionalPropertyTypes on. The stricter rule applies only where the
// property the write lands on was declared in sound-compiled source: a program does not get
// to choose how its dependencies declared their optional properties, and most of the noise
// the option produces is on properties the program only consumes.
const fromLib: LibOpts = { a: undefined };
const fromOwn: MyOpts = { a: undefined };

// A mapped type's generated optional is decided by the property it was generated from, not by
// the mapped type's own declaration, which is always the bundled lib.
const partialLib: Partial<LibReq> = { b: undefined };
const partialOwn: Partial<MyReq> = { b: undefined };

// Reading is unchanged either way: an optional property reads as possibly undefined.
declare const lib: LibOpts;
declare const own: MyOpts;
const readLib: string | undefined = lib.a;
const readOwn: string | undefined = own.a;


//// [main.js]
"use strict";
// Sound mode turns exactOptionalPropertyTypes on. The stricter rule applies only where the
// property the write lands on was declared in sound-compiled source: a program does not get
// to choose how its dependencies declared their optional properties, and most of the noise
// the option produces is on properties the program only consumes.
const fromLib = { a: undefined };
const fromOwn = { a: undefined };
// A mapped type's generated optional is decided by the property it was generated from, not by
// the mapped type's own declaration, which is always the bundled lib.
const partialLib = { b: undefined };
const partialOwn = { b: undefined };
const readLib = lib.a;
const readOwn = own.a;
