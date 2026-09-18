// Composition with `pipe`: `Effect.map` and `Effect.flatMap` build the happy path, and
// `Effect.retry` with a `Schedule` handles the failure path. The schedule is exponential
// backoff intersected with a recurrence cap, so it gives up after five retries. `retry`
// does not clear the error channel, so each pipeline still ends with a handler.

import {
    Data,
    Duration,
    Effect,
    pipe,
    Schedule,
} from "effect";

class Flaky extends Data.TaggedError("Flaky")<{ readonly attempt: number; }> {}

const makeFlaky = (succeedOnAttempt: number): Effect.Effect<number, Flaky> => {
    let attempts = 0;
    return Effect.suspend(() => {
        attempts += 1;
        return attempts < succeedOnAttempt
            ? Effect.fail(new Flaky({ attempt: attempts }))
            : Effect.succeed(attempts);
    });
};

const backoff = Schedule.exponential(Duration.millis(5)).pipe(Schedule.intersect(Schedule.recurs(5)));

const settle = (succeedOnAttempt: number): Effect.Effect<string> =>
    pipe(
        makeFlaky(succeedOnAttempt),
        Effect.retry(backoff),
        Effect.map(attempt => attempt * 10),
        Effect.flatMap(score => Effect.succeed(`recovered on attempt ${score / 10}, score ${score}`)),
        Effect.catchTag("Flaky", error => Effect.succeed(`gave up after attempt ${error.attempt}`)),
    );

export const program: Effect.Effect<readonly string[]> = Effect.all([settle(3), settle(99)]);
