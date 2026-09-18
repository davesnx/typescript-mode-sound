// The UNSOUND form of every pattern in index.ts.
//
// Each offending line carries a trailing `// sound-error: TS<code>` comment,
// preceded by a one-line comment on the runtime failure sound mode
// prevents. This file is excluded from tsconfig.json and checked only
// through tsconfig.rejected.json.
//
// Check:    npm run check:rejected  (must report exactly the marked errors
//           under sound mode)
// Baseline: the same file compiled with "sound": false must report zero
//           errors — see README.md for that command.

class Animal {
    name: string;
    constructor(name: string) {
        this.name = name;
    }
}
class Dog extends Animal {
    bark(): string {
        return `${this.name} says woof`;
    }
}
class Cat extends Animal {}

// ---------------------------------------------------------------------------
// Method-syntax bivariance lets an implementation narrow its parameter type
// below the interface's own declared parameter type.
// ---------------------------------------------------------------------------
interface ShelterMethod {
    adopt(a: Animal): void;
}
const shelterByMethod: ShelterMethod = {
    // Runtime failure: shelterByMethod.adopt(new Cat("Tom")) type-checks by
    // ShelterMethod's own signature, then throws because `bark` does not
    // exist on a Cat.
    adopt(d: Dog) { // sound-error: TS2322
        console.log(d.bark());
    },
};

// ---------------------------------------------------------------------------
// A mutable array is covariant, so a wider write leaks into the narrower
// array a caller still holds.
// ---------------------------------------------------------------------------
function fillWithCat(animals: Animal[]): void {
    animals.push(new Cat("Felix"));
}
const dogs: Dog[] = [new Dog("Rex")];
// Runtime failure: dogs now contains a Cat; the next dogs[i].bark() call
// throws because Cat has no bark method.
fillWithCat(dogs); // sound-error: TS2345

// ---------------------------------------------------------------------------
// A write through a union type only needs to satisfy one member's property
// type today, not the intersection of all of them (GitHub #33911).
// ---------------------------------------------------------------------------
interface CatRecord {
    kind: "cat";
    value: string;
}
interface DogRecord {
    kind: "dog";
    value: number;
}
function setValue(entity: CatRecord | DogRecord): void {
    // Runtime failure: called with a DogRecord, entity.value becomes the
    // string "oops"; a later `entity.value + 1` on that DogRecord computes
    // "oops1" instead of a number or a thrown error.
    entity.value = "oops"; // sound-error: TS100070
}

// ---------------------------------------------------------------------------
// `as never` is a universal cast: `never` is comparable to everything.
// ---------------------------------------------------------------------------
function toNever(x: string) {
    // Runtime failure: `n` is claimed to be never, but it is still the string
    // `x`; code that trusts `n: never` and calls a never-only function on it
    // runs that function's body on a real string instead of on nothing.
    const n = x as never; // sound-error: TS100071
    return n;
}

// ---------------------------------------------------------------------------
// An explicit `: any` annotation on a catch variable defeats every other
// sound-mode gate.
// ---------------------------------------------------------------------------
function parseNumberUnsound(input: string): number {
    try {
        const n = Number(input);
        if (Number.isNaN(n)) {
            throw new Error(`not a number: ${input}`);
        }
        return n;
        // Runtime failure: e.message compiles with no check at all; if a caller
        // throws a non-Error value (a string, a number), e.message reads
        // `undefined` instead of failing to compile.
    }
    catch (e: any) { // sound-error: TS100072
        console.log(`parseNumberUnsound failed: ${e.message}`);
        return 0;
    }
}

// ---------------------------------------------------------------------------
// Generic object spread with a generic operand is typed as `A & B`, which is
// false whenever a key genuinely conflicts (GitHub #50559, #28234).
// ---------------------------------------------------------------------------
function modify<T extends { value: number; }>(a: T): T {
    // Runtime failure: the checker claims the result is still `T`, but
    // `value` is now the string "abc"; a caller that trusts T's numeric
    // `value` and computes `result.value + 1` gets "abc1" instead of a
    // number.
    return { ...a, value: "abc" }; // sound-error: TS2322
}

// Two concrete spread operands with a conflicting property type silently
// produced `never` with no diagnostic at all.
// Runtime failure: conflictSpread.x is the string "s" at runtime, but
// without this diagnostic the compiler infers `never` for it with no error,
// so any use of conflictSpread.x is treated as unreachable code over a
// value that actually exists.
const conflictSpread = {
    ...{ x: 1 },
    ...{ x: "s" }, // sound-error: TS100073
};
