Title (proposal): TypeScript accepts this program, and it crashes

Description (proposal): I added a `sound` option to the TypeScript compiler. This is what it lets you trust.

---

TypeScript accepts this program, and it crashes at runtime:

```ts
interface Tagged<T> {
  tag: T extends string ? number : boolean;
}
const taggedText: Tagged<"x"> = { tag: 1 };
const taggedWide: Tagged<string | number> = taggedText;
taggedWide.tag = true;
taggedText.tag.toFixed(); // tag is a boolean now
```

No `any`, no `as`, `strict` on. I forked the compiler and added a `sound` option that rejects it. This post is about what that option lets you rely on, not about how it was built.

## Why TypeScript lets it through

This is not a bug. TypeScript's authors chose an unsound type system on purpose, and said so on stage: the ICFP 2023 keynote, [TypeScript: Static types for JavaScript](https://www.youtube.com/watch?v=AJV43tjKtq8) [speaker: confirm Anders Hejlsberg], walks through why. The project's [design goals](https://github.com/microsoft/TypeScript/wiki/TypeScript-Design-Goals) list it under non-goals, verbatim: "Apply a sound or 'provably correct' type system. Instead, strike a balance between correctness and productivity."

The choice buys a lot: structural typing, gradual adoption, and JavaScript patterns that a sound checker would refuse. It also means a type annotation on a mutable object is a hint, not a promise. The program above is the smallest case I know. The one everyone has hit is smaller still:

```ts
interface DogHolder { pet: Dog; }
interface AnimalHolder { pet: Animal; }

const dogHolder: DogHolder = { pet: new Dog("Rex") };
const widened: AnimalHolder = dogHolder;   // accepted
widened.pet = new Cat("Felix");             // accepted
dogHolder.pet.bark();                       // Cat has no bark
```

Two references to one object, two different types for the same property, and the write through one is read back through the other. **Every other hole in this post is this hole wearing a different syntax.**

## What `sound` does with it

```
rejected.ts(86,7): error TS2322: Type 'DogHolder' is not assignable to type 'AnimalHolder'.
  Types of property 'pet' are incompatible.
    Sound mode: property 'pet' is writable, so its type 'Dog' must be identical to 'Animal'; a wider or narrower type would let a write through one alias be read through the other.
```

The message says why, not just no.

The `Tagged` program gets the same treatment, because a type parameter in a conditional type's check clause cannot be measured, so the compiler looks at the structure instead of trusting a variance it guessed:

```
rejected.ts(215,7): error TS2322: Type 'Tagged<"x">' is not assignable to type 'Tagged<string | number>'.
  Types of property 'tag' are incompatible.
    Sound mode: property 'tag' is writable, so its type 'number' must be identical to 'number | boolean'; ...
```

## What it enables

The rule behind both errors is one sentence from the design document: **if TypeScript says a value is a `string`, calling a function must not silently turn it into a number, even through another reference to the same object.** Once the compiler holds that line, some things you do by convention today become things it checks.

**`readonly` means what you thought it meant.** A writable property must have the identical type on both sides. A `readonly` one stays covariant, so `Dog` still flows into `readonly Animal`. The compiler now tells you which is which: on Effect's own source, 18 of the 32 new property errors were phantom variance markers, and the fix the maintainers would write is one `readonly` per marker. On hono, three errors, three `readonly` keywords. The annotation stops being documentation.

**Arrays follow the same rule.** `Dog[]` into `Animal[]` is rejected; `Dog[]` into `readonly Animal[]` is accepted; a fresh array literal is exempt because nothing else holds it yet.

```
rejected.ts(53,13): error TS2345: Argument of type 'Dog[]' is not assignable to parameter of type 'Animal[]'.
  Sound mode: a mutable array's element type 'Dog' must be identical to 'Animal'; ...
```

**Variance annotations are checked, not believed.** Write `interface Sink<out T> { consume(value: T): void }` and you get TS2636, because `consume` puts `T` in a parameter position. Under TypeScript today the annotation wins and the method is checked bivariantly.

**Methods are functions.** A method-syntax member is checked contravariantly like a function property, so an implementation cannot narrow a parameter the interface declared wider.

**Optional means absent, on your own declarations.** `exactOptionalPropertyTypes` is forced on for optional properties declared in your `.ts` files, and for `Partial<>` of them. `{ label: undefined }` no longer satisfies `label?: string`. Library declarations keep TypeScript's ordinary rule, so this costs you nothing you did not write.

**The escape hatches that hide a hole are closed.** `x as never` and `catch (e: any)` are rejected. A write through a union-typed reference must satisfy every member. A generic spread `{ ...a, ...b }` is typed as the overwrite it is, instead of `A & B`.

## "Then nothing compiles"

That was my first fear too. The answer is the trust boundary: a gate fires only where a value flows into a target declared in your own `.ts` sources. A call into a `.d.ts` signature keeps TypeScript's rules. Your dependencies are assumptions, stated as such; your code is what gets checked.

| project | sound off | sound on |
|---|---|---|
| a small app using Effect 3.22 | 0 | 0 |
| Effect's own source, 362k lines | 3 | 2,043 |
| hono | 0 | 84 |
| zod | 0 | 116 |
| 15 projects, 90 package configs | | 15 s total, 0 crashes |

Installing a library costs nothing. Writing one costs what the rules cost, which for Effect is mostly one interface: its `Schema` builder takes the self type as a method parameter, and under contravariance its `out T` annotations are no longer true. That is a real finding about the API, and also the biggest bill on the list.

With the option off, the fork is diagnostic-identical to upstream TypeScript on the whole corpus. [545 diagnostics on each side, zero unique to either.] Nothing changes until you ask.

## Detours

The first version took 1,386 seconds and 209 GB to check zod. Making invariance common turned TypeScript's variance probe, which relates marker types through the whole structure, into the main path. The version you can run reads variance off the declaration syntax instead and checks zod in 0.13 seconds. [The full account is its own post.]

One scratch mechanism made zod fast and stripped the reason line from the exact error shown above. It did not ship. Another let `unknown` through the property check "like `any`", which reopens the `DogHolder` hole with `{ x: unknown }` as the target. It did not ship either. Both were found by reading what the compiler printed, not by reading the code.

## Where it is wrong today

Effect's 32 new property errors, read one by one: 21 false positives, 6 cascades of other errors, and 5 places where a writable type would let a wider alias be written through. None of those five is a bug in Effect today; the callees never write, so each is a `readonly` the code already deserves. Of the 21 false positives, 18 are the markers above and are now exempt; 3 are fresh values the compiler does not yet recognise as fresh. Index signatures have no gate at all yet. And the second half of the design, typed throws, initialization order, enums as domains, is unbuilt.

## Are sound type systems better for LLMs?

I do not have a measurement for this, so this section is a question, not a claim.

What I do have is one observation from building it. The whole port was done by agents reading the compiler's output against a corpus of real projects, and the single change I refused most often was one that made an error shorter. When a scratch mechanism cut the chain down to `Type 'Inv<Dog>' is not assignable to type 'Inv<Animal>'`, the agent could not tell which member failed, and neither could I. **The line that names the reason is the line that makes the error fixable, for a person and for a model alike.** Sound mode adds errors; it also had to add the sentence that says why, or the errors were noise.

The other half of the question is whether a type that is a promise is worth more to a model than a type that is a hint. A hint can be satisfied by an `as`. A promise cannot. I wrote about the neighbouring question, whether syntax matters for models, in [What do we lose moving from Reason to mlx?](/blog/from-reason-to-mlx). This is where that thread continues, and I would rather measure it than argue it.

If you have a benchmark in mind, tell me.

---

Try it on your own code:

```
git clone git@github.com:davesnx/typescript-mode-sound.git
cd typescript-mode-sound/tsc && go build -o ../built/local/tsc ./cmd/tsc
```

```json
{ "compilerOptions": { "sound": true } }
```

Send me the false positives.

Thanks to [names]. The design is the 23-rule document at [gist link]. The compiler is the TypeScript team's Go port, at microsoft/TypeScript. [Decide: mention the agent fleet that did the port and the measurement.]
