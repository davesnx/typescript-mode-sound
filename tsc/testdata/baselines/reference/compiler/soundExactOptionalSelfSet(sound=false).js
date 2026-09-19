//// [tests/cases/compiler/soundExactOptionalSelfSet.ts] ////

//// [lib.d.ts]
interface LibOpts {
    a?: string;
}

//// [main.ts]
interface MyOpts {
    a?: string;
}

// The project asked for exactOptionalPropertyTypes itself, so it keeps TypeScript's own rule
// everywhere. Sound mode scopes the option only when sound mode is what turned it on.
const fromLib: LibOpts = { a: undefined };
const fromOwn: MyOpts = { a: undefined };


//// [main.js]
"use strict";
// The project asked for exactOptionalPropertyTypes itself, so it keeps TypeScript's own rule
// everywhere. Sound mode scopes the option only when sound mode is what turned it on.
const fromLib = { a: undefined };
const fromOwn = { a: undefined };
