// @sound: true,false

// Sound mode scopes exactOptionalPropertyTypes by where a property was declared, so one
// optional property yields `X` inside the boundary and `X | undefined` read from a declaration
// file. The identity relation the property rule runs on asks about every property it reaches,
// not only the one the rule was asked about, so without the same normalisation D-OPT-INV
// applies at the top, two textually identical declarations are never identical across that
// boundary, however deep the optional property sits.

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

// `opts` is writable and declared here, so the property rule demands identity of `MainOpts` and
// `LibOpts`. Both spelling differences sit below it: `inner` at depth one, `flag` at depth two.
interface Holder {
    opts: LibOpts;
}

// Accepted: the two declarations say the same thing. The source is a live binding, so the
// freshness exemption does not apply and the rule really is what decides.
declare const own: { opts: MainOpts };
const accepted: Holder = own;

// Rejected: a real difference in the property type, which the normalisation does not touch.
declare const wrong: { opts: MainWrong };
const rejected: Holder = wrong;

// The other direction never reaches identity. The target property is declared here, so sound
// mode's exactOptionalPropertyTypes governs it, and the source's optional property comes from a
// declaration file, where it keeps its explicit `undefined`. Writing that `undefined` into the
// target is what the option forbids, and it is a different question from identity.
interface OwnHolder {
    opts: MainOpts;
}
declare const lib: { opts: LibOpts };
const intoOwn: OwnHolder = lib;

export { accepted, rejected, intoOwn };
