//// [tests/cases/compiler/soundArrayElementIdentity.ts] ////

//// [soundArrayElementIdentity.ts]
// Sound mode decides mutable-array element compatibility by identity, not by the two
// assignability walks an invariant variance entry would run. Identity rejects more: two
// element types can each be assignable to the other and still disagree about what a write
// through one reference means for the other.

declare const anys: any[];
const strings: string[] = anys;

interface Point { x: number }
interface MaybeLabelled { x: number; y?: number }
declare const points: Point[];
const labelled: MaybeLabelled[] = points;

declare const plain: string[];
const branded: (string & {})[] = plain;

// Identical element types still pass, and a readonly view stays covariant because it has no
// write position left to make unsound.
declare const more: string[];
const same: string[] = more;
const view: readonly (string | number)[] = more;


//// [soundArrayElementIdentity.js]
"use strict";
// Sound mode decides mutable-array element compatibility by identity, not by the two
// assignability walks an invariant variance entry would run. Identity rejects more: two
// element types can each be assignable to the other and still disagree about what a write
// through one reference means for the other.
const strings = anys;
const labelled = points;
const branded = plain;
const same = more;
const view = more;
