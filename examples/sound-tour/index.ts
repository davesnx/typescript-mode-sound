// A tour of the rules sound mode enforces today.
//
// Compare these examples with the diagnostics marked in rejected.ts.
//
// Check: npm run check   (../../built/local/tsc -p tsconfig.json)
// Run:   npm run run     (node --experimental-strip-types index.ts)

// ---------------------------------------------------------------------------
// Shared types for this tour. See vendor.d.ts for the external interfaces.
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
// Unsound otherwise: the implementation narrows the parameter, and a caller
// going through the interface passes a value the body cannot handle.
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
// Rule: a mutable array's element type must be IDENTICAL to the target's, not
// merely assignable to it (TS100075). A readonly array stays covariant,
// because it has no write position left. A fresh array literal keeps the
// covariant answer, because no other binding holds it yet.
// (study 01 §2.3 — no GitHub issue)
//
// Unsound otherwise: a write through the wider alias lands in the array the
// narrower alias still reads.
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

const mixed: (string | number)[] = ["a", 1, "b"];
console.log(`mixed: ${mixed.join(",")}`);

// ---------------------------------------------------------------------------
// Rule: a writable property must have the IDENTICAL type in source and target
// when the target property is declared in your own .ts sources (TS100074).
// `readonly` properties, getters and method-syntax members keep covariance. A
// fresh object literal is exempt, and so is a literal returned from a function
// whose return type was inferred. `unknown` gets no pass; `any` does.
// (S3 in the design — no GitHub issue)
//
// Unsound otherwise: a write through the wider alias is read back through the
// narrower one.
//
// Sound way: mark the property `readonly` when nothing writes it, or build the
// value at the target's own type.
// ---------------------------------------------------------------------------
interface Crate {
    readonly pet: Animal;
}
const dogCrate: { readonly pet: Dog; } = { pet: new Dog("Scout") };
const crate: Crate = dogCrate;
console.log(`crate holds ${crate.pet.name}`);

interface Pen {
    pet: Animal;
}
const pen: Pen = { pet: new Dog("Fido") };
const makePen: () => Pen = () => ({ pet: new Dog("Buddy") });
console.log(`pens hold ${pen.pet.name} and ${makePen().pet.name}`);

// The same widening into a target declared in vendor.d.ts keeps TypeScript's
// ordinary rule, even from a live binding.
const heldByBinding = { pet: new Dog("Pip") };
const vendorHolder: VendorHolder = heldByBinding;
console.log(`vendor holder holds ${vendorHolder.pet.name}`);

// ---------------------------------------------------------------------------
// Rule: writing through a union-typed reference must satisfy the
// intersection of the member property types (TS100070, GitHub #33911).
//
// Unsound otherwise: the write satisfies one member and corrupts the other.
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
// Unsound otherwise: `never` is comparable to every type, so the cast turns
// off the checker for whatever the value is used as next.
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
// Unsound otherwise: the annotation reinstates `any` inside the one block
// where the value's type is genuinely unknown.
//
// Catch as `unknown` and narrow before use, or let sound mode infer the error.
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
// Unsound otherwise: `A & B` claims both types for a key the later operand
// overwrites.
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
// Rule: exactOptionalPropertyTypes is forced on, but only for optional
// properties your own .ts sources declare, and for `Partial<>` of them. An
// optional property a declaration file or the bundled lib declares keeps
// TypeScript's ordinary rule. A project that sets the option itself keeps the
// ordinary rule everywhere.
//
// Unsound otherwise: `{ label: undefined }` satisfies `label?: string`, so a
// read of `label` returns `undefined` where the declared type says `string`.
//
// Sound way: leave the property out when you mean "absent", and write
// `| undefined` into the type when you mean "present and undefined".
// ---------------------------------------------------------------------------
interface TourOptions {
    label?: string;
    retries?: number | undefined;
}
const absentLabel: TourOptions = { retries: undefined };
const bothGiven: TourOptions = { label: "tour", retries: 2 };
console.log(`options: ${String(bothGiven.label)}, ${String(absentLabel.retries)}`);

const vendorOptions: VendorOptions = { label: undefined };
console.log(`vendor label: ${String(vendorOptions.label)}`);

// ---------------------------------------------------------------------------
// Rule: for a generic declared in your own .ts sources, variance is read off
// the declaration's syntax instead of probed by comparing two instantiations.
// An `out T` the members contradict is rejected (TS2636). A type parameter in
// a conditional type's check clause is unmeasurable, so the comparison falls
// back to structure rather than trusting a measured variance.
//
// Unsound otherwise: the probe measures a type covariant and then compares
// only the type arguments, never the members that disagree.
//
// Sound way: annotate the variance the members actually have, and give a
// conditional-typed member no write position.
// ---------------------------------------------------------------------------
interface Producer<out T> {
    produce(): T;
}
const dogProducer: Producer<Dog> = { produce: () => new Dog("Nell") };
const animalProducer: Producer<Animal> = dogProducer;
console.log(`produced ${animalProducer.produce().name}`);

interface Tagged<T> {
    readonly tag: T extends string ? "text" : "other";
}
const taggedText: Tagged<"x"> = { tag: "text" };
const taggedWide: Tagged<string | number> = taggedText;
console.log(`tag: ${taggedWide.tag}`);

// ---------------------------------------------------------------------------
// Rule: a gate fires where a value flows into a target your own .ts sources
// declare — an assignment, an argument, a return, a property initializer, a
// default. A call into a signature a declaration file declares keeps the
// ordinary rule, and `extends` inside a conditional type is a classification
// question, not a write, so it keeps TypeScript's covariant answer.
// (the trust boundary — no GitHub issue)
//
// Sound way: nothing to write differently. This is the boundary that keeps
// the gates off code you did not declare.
// ---------------------------------------------------------------------------
const registry: VendorRegistry = {
    admit(animals) {
        console.log(`registry admitted ${animals.length}`);
    },
};
registry.admit(dogs);

type IsAnimalArray<T> = T extends Animal[] ? "yes" : "no";
const classification: IsAnimalArray<Dog[]> = "yes";
console.log(`Dog[] classified against Animal[]: ${classification}`);

// ---------------------------------------------------------------------------
// The strict family (strictNullChecks, noImplicitAny,
// useUnknownInCatchVariables, exactOptionalPropertyTypes, ...) is forced on
// by sound mode. `Dog | undefined` from Array.prototype.find must be
// checked before use, exactly as under plain --strict.
// ---------------------------------------------------------------------------
function findDog(name: string): Dog | undefined {
    return dogs.find(d => d.name === name);
}
const found = findDog("Rex");
console.log(found ? `found: ${found.bark()}` : "not found");

type Placement =
    | { meta: { status: "adopted"; }; value: Dog; }
    | { meta: { status: "waiting"; }; value: string; };

function isAdopted(placement: Placement) {
    switch (placement.meta.status) {
        case "adopted":
            return true;
        case "waiting":
            return false;
    }
}

function announce(placement: Placement): string {
    if (isAdopted(placement)) return placement.value.bark();
    return placement.value.toUpperCase();
}
console.log(announce({ meta: { status: "adopted" }, value: new Dog("Luna") }));
console.log(announce({ meta: { status: "waiting" }, value: "waiting for a home" }));

let reads = 0;
const gate = {
    get state(): "open" | "closed" {
        return ++reads === 1 ? "closed" : "open";
    },
};
function gateLabel(): string {
    const state = gate.state;
    switch (true) {
        case state === "open":
            return "enter";
        case state === "closed":
            return "wait";
    }
}
console.log(`gate: ${gateLabel()} (${reads} read)`);

interface Application {
    name?: string;
}
function clearName(form: Application) {
    delete form.name;
}
function submit(form: Application) {
    if (form.name === undefined) return;
    const name = form.name;
    clearName(form);
    return name.toUpperCase();
}
console.log(`applicant: ${submit({ name: "Ada" })}`);

function normalize(id: string): string;
function normalize(id: number): number;
function normalize(id: string | number): string | number {
    if (typeof id === "string") return id.trim();
    return id;
}
console.log(`kennel: ${normalize(" north ").toUpperCase()} ${normalize(7).toFixed()}`);

function runNow(read: () => string) {
    return read();
}
const readWelcome = () => welcome.toUpperCase();
const welcome = "welcome";
console.log(runNow(readWelcome));

/** @throws {"full"} */
function checkSpace(available: boolean): string {
    if (!available) throw "full";
    return "reserved";
}
async function reserve(available: boolean): Promise<string, "full"> {
    return checkSpace(available);
}
async function reserveOrWait(available: boolean): Promise<string, never> {
    try {
        return await reserve(available);
    }
    catch (reason: "full") {
        return `waitlist (${reason})`;
    }
}
reserveOrWait(true).then(console.log);
reserveOrWait(false).then(console.log);
