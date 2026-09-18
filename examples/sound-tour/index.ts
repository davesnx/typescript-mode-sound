// A tour of sound mode's Phase 1 rules.
//
// Every section below is the SOUND-COMPLIANT way to write a pattern that
// sound mode would otherwise reject. See rejected.ts for the unsound form of
// each one, and the diagnostic it produces.
//
// Check: npm run check   (../../built/local/tsc -p tsconfig.json)
// Run:   npm run run     (node --experimental-strip-types index.ts)

// ---------------------------------------------------------------------------
// Shared types for this tour.
// ---------------------------------------------------------------------------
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
// Rule: method-syntax members are checked contravariantly, like function
// properties, when the target interface is declared in a non-.d.ts file.
// (study 01 §2.6, council2-soundness F7 — no GitHub issue)
//
// Sound way: declare the implementation's parameter as the interface's own
// parameter type. The body then only relies on what every caller-supplied
// value is guaranteed to have.
// ---------------------------------------------------------------------------
interface Shelter {
    adopt(a: Animal): string;
}
const shelter: Shelter = {
    adopt(a: Animal) {
        return `adopted ${a.name}`;
    },
};
console.log(shelter.adopt(new Dog("Rex")));
console.log(shelter.adopt(new Cat("Tom")));

// ---------------------------------------------------------------------------
// Rule: mutable arrays are invariant in their element type. `Dog[]` is not
// assignable to `Animal[]`; `readonly Animal[]` still accepts `Dog[]`; a
// fresh array literal is contextually typed and stays fine when widened.
// (study 01 §2.3 — no GitHub issue)
//
// Sound way: declare a read-only parameter as `readonly T[]`, and a
// write-through parameter with the exact element type it writes.
// ---------------------------------------------------------------------------
function totalNameLength(animals: readonly Animal[]): number {
    return animals.reduce((sum, a) => sum + a.name.length, 0);
}
const dogs: Dog[] = [new Dog("Rex"), new Dog("Fido")];
console.log(`total name length: ${totalNameLength(dogs)}`);

function fillWithDogs(animals: Dog[]): void {
    animals.push(new Dog("Buddy"));
}
fillWithDogs(dogs);
console.log(`dogs after fill: ${dogs.length}`);

// A fresh array literal has no other live binding to protect, so widening
// it here is safe.
const mixed: (string | number)[] = ["a", 1, "b"];
console.log(`mixed: ${mixed.join(",")}`);

// ---------------------------------------------------------------------------
// Rule: writing through a union-typed reference must satisfy the
// intersection of the member property types (TS100070, GitHub #33911).
//
// Sound way: narrow to a single member before writing its property. That
// turns the write into an ordinary, single-type property write.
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
    if (entity.kind === "cat") {
        entity.value = "purring";
    }
    else {
        entity.value = 42;
    }
}
const catRecord: CatRecord = { kind: "cat", value: "" };
setValue(catRecord);
console.log(`cat value: ${catRecord.value}`);

// ---------------------------------------------------------------------------
// Rule: `x as never` is rejected (TS100071).
//
// Sound way: use an explicit exhaustiveness-check function instead — one
// that only accepts `never`, called from a position the checker has already
// narrowed to nothing.
// ---------------------------------------------------------------------------
type Status = "pending" | "done";
function assertUnreachable(x: never): never {
    throw new Error(`unreachable: ${String(x)}`);
}
function describe(status: Status): string {
    switch (status) {
        case "pending":
            return "waiting";
        case "done":
            return "finished";
        default:
            return assertUnreachable(status);
    }
}
console.log(describe("done"));

// ---------------------------------------------------------------------------
// Rule: `catch (e: any)` is rejected (TS100072); use `unknown`.
//
// Sound way: catch as `unknown` (or leave the annotation off — --strict
// already makes a bare catch variable `unknown`) and narrow before use.
// ---------------------------------------------------------------------------
function parseNumber(input: string): number {
    try {
        const n = Number(input);
        if (Number.isNaN(n)) {
            throw new Error(`not a number: ${input}`);
        }
        return n;
    }
    catch (e: unknown) {
        const message = e instanceof Error ? e.message : String(e);
        console.log(`parseNumber failed: ${message}`);
        return 0;
    }
}
console.log(`parsed: ${parseNumber("42")}`);
console.log(`parsed bad: ${parseNumber("nope")}`);

// ---------------------------------------------------------------------------
// Rule: generic object spread `{...a, ...b}` with a generic operand is
// typed as `Omit<A, keyof B> & B`, not `A & B` (GitHub #50559, #28234); a
// key not in T's constraint can never conflict and stays accepted; two
// concrete operands with a conflicting property type report TS100073.
//
// Sound way: only spread a generic key that is provably absent from the
// constraint, and let concrete merges flow through the ordinary structural
// algorithm.
// ---------------------------------------------------------------------------
function withTag<T extends object>(obj: T, tag: string) {
    return { ...obj, tag };
}
console.log(JSON.stringify(withTag({ id: 1 }, "example")));

interface Options {
    retries: number;
    label: string;
}
const defaultOptions: Options = { retries: 3, label: "default" };
function withOverrides(overrides: Partial<Options>): Options {
    return { ...defaultOptions, ...overrides };
}
console.log(JSON.stringify(withOverrides({ label: "custom" })));

// ---------------------------------------------------------------------------
// The strict family (strictNullChecks, noImplicitAny,
// useUnknownInCatchVariables, exactOptionalPropertyTypes, ...) is forced on
// by sound mode. `Dog[] | undefined` from Array.prototype.find must be
// checked before use, exactly as under plain --strict.
// ---------------------------------------------------------------------------
function findDog(name: string): Dog | undefined {
    return dogs.find(d => d.name === name);
}
const found = findDog("Rex");
console.log(found ? `found: ${found.bark()}` : "not found");
