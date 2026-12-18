// Compare the examples below with the working versions in index.ts.
//
// Each offending line carries a trailing `// expected: TS<code>` comment.
// The examples use ordinary TypeScript syntax so the same source can be
// checked in both modes. Only tsconfig.rejected.json includes this file.
// Type-check this file without running it.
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
    adopt(d: Dog) { // expected: TS2322
        console.log(d.bark());
    },
};

// ---------------------------------------------------------------------------
// A mutable array is covariant, so a wider write leaks into the narrower
// array a caller still holds. The argument is a value flowing into a
// parameter this file declares, which is what makes the gate apply.
// ---------------------------------------------------------------------------
function fillWithCat(animals: Animal[]): void {
    animals.push(new Cat("Felix"));
}
const dogs: Dog[] = [new Dog("Rex")];
// Runtime failure: dogs now contains a Cat; the next dogs[i].bark() call
// throws because Cat has no bark method.
fillWithCat(dogs); // expected: TS2345

// ---------------------------------------------------------------------------
// Element compatibility is decided by identity, not by assignability in both
// directions. `Point` and `MaybeLabelled` are each assignable to the other,
// and still disagree about what a write through one reference means.
// ---------------------------------------------------------------------------
interface Point {
    x: number;
}
interface MaybeLabelled {
    x: number;
    y?: number;
}
const points: Point[] = [{ x: 1 }];
// Runtime failure: a write of { x: 2, y: 3 } through `labelled` puts a
// property on an element that every reader of `points` treats as absent, so
// a later Object.keys(points[0]).length reads 2 where the type says 1.
const labelled: MaybeLabelled[] = points; // expected: TS2322

// ---------------------------------------------------------------------------
// A mutable data property is covariant, so a narrower source stands in for a
// wider target and the two aliases disagree about what the property holds.
// ---------------------------------------------------------------------------
interface DogHolder {
    pet: Dog;
}
interface AnimalHolder {
    pet: Animal;
}
const dogHolder: DogHolder = { pet: new Dog("Rex") };
// Runtime failure: widened.pet = new Cat("Felix") stores a Cat, and the next
// dogHolder.pet.bark() throws because Cat has no bark method.
const widened: AnimalHolder = dogHolder; // expected: TS2322

// ---------------------------------------------------------------------------
// The explanation of an invariance failure stops at the verdict. The chain
// below names the member that fails and then reports the reason; it does not
// walk into `pet` a second time.
// ---------------------------------------------------------------------------
interface DogKennel {
    inner: DogHolder;
    other: DogHolder;
}
interface AnimalKennel {
    inner: AnimalHolder;
    other: AnimalHolder;
}
const dogKennel: DogKennel = { inner: dogHolder, other: dogHolder };
// Runtime failure: the same write hazard one level down — a Cat stored
// through animalKennel.inner.pet is read back as a Dog through
// dogKennel.inner.pet.
const animalKennel: AnimalKennel = dogKennel; // expected: TS2322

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
    entity.value = "oops"; // expected: TS100070
}

// ---------------------------------------------------------------------------
// `as never` is a universal cast: `never` is comparable to everything.
// ---------------------------------------------------------------------------
function toNever(x: string) {
    // Runtime failure: `n` is claimed to be never, but it is still the string
    // `x`; code that trusts `n: never` and calls a never-only function on it
    // runs that function's body on a real string instead of on nothing.
    const n = x as never; // expected: TS100071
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
    catch (e: any) { // expected: TS100072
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
    return { ...a, value: "abc" }; // expected: TS2322
}

// Two concrete spread operands with a conflicting property type silently
// produced `never` with no diagnostic at all.
// Runtime failure: conflictSpread.x is the string "s" at runtime, but
// without this diagnostic the compiler infers `never` for it with no error,
// so any use of conflictSpread.x is treated as unreachable code over a
// value that actually exists.
const conflictSpread = {
    ...{ x: 1 },
    ...{ x: "s" }, // expected: TS100073
};

// ---------------------------------------------------------------------------
// An optional property declared here accepts an explicit `undefined` without
// exactOptionalPropertyTypes, which sound mode turns on for exactly these
// properties.
// ---------------------------------------------------------------------------
interface TourOptions {
    label?: string;
}
// Runtime failure: `label` is present and holds undefined, so
// ownOptions.label.length throws where the declared type says `string`.
const ownOptions: TourOptions = { label: undefined }; // expected: TS2375

// ---------------------------------------------------------------------------
// An `out T` annotation the members contradict: `consume` puts T in a
// parameter position, which is contravariant, not covariant.
// ---------------------------------------------------------------------------
// Runtime failure: with the annotation believed, a Sink<Animal> stands in for
// a Sink<Dog>, and consume(new Cat("Felix")) reaches a body written for Dog.
interface Sink<out T> { // expected: TS2636
    consume(value: T): void;
}

// ---------------------------------------------------------------------------
// A type parameter in a conditional type's check clause is unmeasurable, so
// no measured variance may stand in for the structure. TypeScript's probe
// measures `Tagged` covariant, compares only the type arguments, and never
// looks at the member that disagrees.
// ---------------------------------------------------------------------------
interface Tagged<T> {
    tag: T extends string ? number : boolean;
}
const taggedText: Tagged<"x"> = { tag: 1 };
// Runtime failure: taggedWide.tag = true stores a boolean, and the next
// taggedText.tag.toFixed() throws because the declared `number` is a boolean.
const taggedWide: Tagged<string | number> = taggedText; // expected: TS2322

function describePlacement(status: "adopted" | "waiting") {
    switch (status) { // expected: TS100083
        case "adopted":
            return "found a home";
        case "adopted": // expected: TS100084
            return "still waiting";
    }
}

let reads = 0;
const gate = {
    get state(): "open" | "closed" {
        return ++reads === 1 ? "closed" : "open";
    },
};
function closedGate(): "closed" | undefined {
    switch (gate.state) {
        case "open":
            return undefined;
        case "closed":
            return gate.state; // expected: TS2322
    }
}

interface Application {
    name?: string;
}
function clearName(form: Application) {
    delete form.name;
}
function submit(form: Application) {
    if (form.name === undefined) return;
    clearName(form);
    return form.name.toUpperCase(); // expected: TS100076
}

function normalize(id: string): string;
function normalize(id: number): number;
function normalize(id: string | number): string | number {
    if (typeof id === "string") return 0; // expected: TS100077
    return id;
}

function runNow(read: () => string) {
    return read();
}
const readWelcome = () => welcome.toUpperCase();
runNow(readWelcome); // expected: TS100080
const welcome = "welcome";

/** @throws {never} */
function checkSpace(available: boolean): string {
    if (!available) throw "full"; // expected: TS100078
    return "reserved";
}
async function reserve() {
    throw "full";
}
void reserve(); // expected: TS100079
