// Schema turns unknown JSON into typed values. `Schema.decodeUnknown` returns an Effect whose
// success type is the decoded type and whose error type is a ParseError, so untyped input
// becomes typed by validation instead of by a cast.

import {
    Effect,
    Schema,
} from "effect";

const Task = Schema.Struct({
    id: Schema.Number,
    title: Schema.NonEmptyString,
    done: Schema.Boolean,
    tags: Schema.Array(Schema.String),
});

const Tasks = Schema.Array(Task);
type Task = typeof Task.Type;

const decode = Schema.decodeUnknown(Tasks);

const parseJson = (text: string): unknown => {
    try {
        return JSON.parse(text);
    }
    catch (error: unknown) {
        return { parseFailure: String(error) };
    }
};

const countDone = (tasks: readonly Task[]): number => tasks.filter(task => task.done).length;

// `tasks[0].title` still compiles: sound mode does not turn on noUncheckedIndexedAccess.
const firstTitle = (tasks: readonly Task[]): string => tasks[0]?.title ?? "(empty)";

const good = `[
  { "id": 1, "title": "write", "done": true, "tags": ["docs"] },
  { "id": 2, "title": "review", "done": false, "tags": [] }
]`;

const bad = `[{ "id": "nope", "title": "", "done": "yes", "tags": null }]`;

const summarise = (text: string): Effect.Effect<string> =>
    decode(parseJson(text)).pipe(
        Effect.map(tasks => `${tasks.length} tasks, ${countDone(tasks)} done, first is "${firstTitle(tasks)}"`),
        Effect.catchAll(error => Effect.succeed(`rejected: ${error._tag}`)),
    );

export const program: Effect.Effect<readonly string[]> = Effect.all([summarise(good), summarise(bad)]);
