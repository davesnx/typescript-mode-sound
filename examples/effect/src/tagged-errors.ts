// Typed errors. `Effect.gen` carries a union of `Data.TaggedError` classes in the error
// channel, and `Effect.catchTag` removes one tag at a time. The remaining error type is
// visible in the signature, so an unhandled tag is a compile error, not a runtime surprise.

import {
    Data,
    Effect,
} from "effect";

class UserNotFound extends Data.TaggedError("UserNotFound")<{ readonly id: string; }> {}

class Timeout extends Data.TaggedError("Timeout")<{ readonly ms: number; }> {}

const directory: ReadonlyMap<string, string> = new Map([["1", "Ada"], ["2", "Grace"]]);

const fetchUser = (id: string): Effect.Effect<string, UserNotFound | Timeout> =>
    Effect.gen(function* () {
        if (id === "slow") {
            return yield* new Timeout({ ms: 50 });
        }
        const name = directory.get(id);
        if (name === undefined) {
            return yield* new UserNotFound({ id });
        }
        return name;
    });

const describe = (id: string): Effect.Effect<string> =>
    fetchUser(id).pipe(
        Effect.map(name => `found ${name}`),
        Effect.catchTag("UserNotFound", error => Effect.succeed(`no user with id ${error.id}`)),
        Effect.catchTag("Timeout", error => Effect.succeed(`gave up after ${error.ms}ms`)),
    );

export const program: Effect.Effect<readonly string[]> = Effect.all(["1", "404", "slow"].map(describe));
