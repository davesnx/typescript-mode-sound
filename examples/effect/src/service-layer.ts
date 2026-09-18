// A service declared with `Context.Tag` and built by a `Layer`. The implementation keeps its
// state in a `Ref`, so every use of the service inside one program shares one counter, and the
// program's requirements type says the layer must be provided before it can run.

import {
    Context,
    Effect,
    Layer,
    Ref,
} from "effect";

interface Counter {
    add(amount: number): Effect.Effect<number>;
    read(): Effect.Effect<number>;
}

class CounterTag extends Context.Tag("Counter")<CounterTag, Counter>() {}

const CounterLive = Layer.effect(
    CounterTag,
    Effect.gen(function* () {
        const cell = yield* Ref.make(0);
        return {
            add: (amount: number) => Ref.updateAndGet(cell, total => total + amount),
            read: () => Ref.get(cell),
        };
    }),
);

const counted = Effect.gen(function* () {
    const counter = yield* CounterTag;
    const first = yield* counter.add(2);
    const second = yield* counter.add(5);
    const total = yield* counter.read();
    return [`add 2 -> ${first}`, `add 5 -> ${second}`, `read -> ${total}`] as const;
});

export const program: Effect.Effect<readonly string[]> = counted.pipe(Effect.provide(CounterLive));
