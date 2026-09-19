// @sound: true,false
// @exactOptionalPropertyTypes: true

// The control for soundIdentityOptionalDepth. The project asked for exactOptionalPropertyTypes
// itself, so sound mode does not scope it: both declarations yield the same optional property
// type, identity holds at every depth without the normalisation, and the answers here are the
// same before and after it.

// @filename: lib.d.ts
interface LibOpts {
    inner?: { flag?: boolean };
}

// @filename: main.ts
interface MainOpts {
    inner?: { flag?: boolean };
}
interface MainWrong {
    inner?: { flag?: string };
}
interface Holder {
    opts: LibOpts;
}

declare const own: { opts: MainOpts };
const accepted: Holder = own;

declare const wrong: { opts: MainWrong };
const rejected: Holder = wrong;

export { accepted, rejected };
