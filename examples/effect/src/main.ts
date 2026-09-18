// Runs the four examples with `Effect.runPromise` and prints what each one produced.

import { Effect } from "effect";
import { program as pipeRetry } from "./pipe-retry.ts";
import { program as schemaDecode } from "./schema-decode.ts";
import { program as serviceLayer } from "./service-layer.ts";
import { program as taggedErrors } from "./tagged-errors.ts";

const examples: readonly (readonly [string, Effect.Effect<readonly string[]>])[] = [
    ["tagged-errors", taggedErrors],
    ["pipe-retry", pipeRetry],
    ["schema-decode", schemaDecode],
    ["service-layer", serviceLayer],
];

const main = Effect.gen(function* () {
    for (const [name, program] of examples) {
        const lines = yield* program;
        console.log(name);
        for (const line of lines) {
            console.log(`  ${line}`);
        }
    }
});

await Effect.runPromise(main);
