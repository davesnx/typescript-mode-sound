// @sound: true,false
// @exactOptionalPropertyTypes: true
// @filename: lib.d.ts
interface LibOpts {
    a?: string;
}

// @filename: main.ts
interface MyOpts {
    a?: string;
}

// The project asked for exactOptionalPropertyTypes itself, so it keeps TypeScript's own rule
// everywhere. Sound mode scopes the option only when sound mode is what turned it on.
const fromLib: LibOpts = { a: undefined };
const fromOwn: MyOpts = { a: undefined };
