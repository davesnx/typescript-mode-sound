# React todo under sound mode

A small todo application (Vite, React 19, TypeScript) that type-checks with `"sound": true`
and builds. It is here to answer one question: what does an ordinary React app have to be
written like for sound mode to accept it, and what does that cost?

The app does the usual things: add, edit, toggle, remove, filter (all / active / completed),
clear completed, and persist to `localStorage`. State lives in one `useReducer` with a
discriminated-union action type.

## Files

| Path | What it holds |
| --- | --- |
| `src/state/todos.ts` | `Todo`, `Filter`, `TodosState`, the action union, the reducer, the `localStorage` decoder |
| `src/App.tsx` | wires the reducer to the three components, saves on change |
| `src/components/TodoInput.tsx` | the new-todo form |
| `src/components/TodoList.tsx` | the list, or an empty message |
| `src/components/TodoItem.tsx` | one row, with inline edit |
| `src/components/Filter.tsx` | the filter bar and remaining count |

`vite.config.ts` is deliberately outside `include: ["src"]`, so `npm run check` does not type-check
it and no second `tsconfig.node.json` is needed. Vite compiles it with esbuild, which does not
type-check either.

## Running it

Build the compiler first, from the repository root:

```sh
npx hereby build
```

That produces `built/local/tsc`. Then, in this directory:

```sh
npm install
npm run check    # ../../built/local/tsc -p tsconfig.json
npm run dev      # vite dev server
npm run build    # vite production build into dist/
```

`npm run check` is the sound-mode type check. To see the same sources checked without it:

```sh
../../built/local/tsc --sound false -p tsconfig.json
```

## What sound mode changed

Sound mode turns on the whole strict family and adds seven gates. Only one of them forced a
change to code that plain `--strict` accepts. The rest changed how the code was written rather
than whether it compiles: each is a habit that sound mode makes mandatory somewhere, so it is
cheaper to adopt everywhere than to discover later.

**Optional props need an explicit `| undefined`.** This is the one place the app visibly pays.
`exactOptionalPropertyTypes` is forced on, and `App.tsx` passes a placeholder that may be
undefined:

```tsx
<TodoInput placeholder={state.todos.length === 0 ? "Your first task" : undefined} />
```

Declaring the prop as `placeholder?: string`, which is what you would write under plain strict,
fails:

```
src/App.tsx(28,14): error TS2375: Type '{ onAdd: (text: string) => void; placeholder: string | undefined; }'
is not assignable to type 'TodoInputProps' with 'exactOptionalPropertyTypes: true'.
```

The same file is clean under `--sound false`. The fix is `placeholder?: string | undefined`,
which is also the more honest type: the prop can be present and undefined. The general
consequence is that "absent" and "present but undefined" stop being the same thing, so optional
properties are worth reserving for genuinely absent ones and using `| null` elsewhere. That is
why the inline-edit state in `TodoItem.tsx` is `useState<string | null>(null)` rather than an
optional draft.

**Array props are `readonly Todo[]`.** Mutable arrays are invariant under sound mode, so a
`todos: Todo[]` prop rejects any array whose element type is narrower than `Todo`. Every array
here has element type exactly `Todo`, so no diagnostic fires either way in this app; the rule
was confirmed separately, by passing a `Todo[]` to a parameter typed `Labelled[]` where `Todo`
extends `Labelled`. That is accepted under plain strict and rejected under sound mode, with a
message that takes a moment to read:

```
error TS2345: Argument of type 'Todo[]' is not assignable to parameter of type 'Labelled[]'.
  Types of property 'concat' are incompatible.
```

A readonly view has no write position left to make unsound, so it stays covariant and accepts
the narrower array. For a component that only renders a list this is the correct type anyway,
which is why the props use it rather than waiting to be forced. The state holds
`readonly Todo[]` for the same reason, and the reducer builds new arrays with `map`, `filter`
and spread rather than mutating.

**A decoder, not a cast, for stored JSON.** `x as never` is rejected outright (TS100071), which
removes the four-character universal cast, and `catch (e: any)` is rejected (TS100072). With
both gone there is no cheap way to tell the checker that parsed JSON is a `TodosState`, so
`decodeTodosState` in `src/state/todos.ts` validates the `unknown` field by field using `in`
narrowing and two type guards, and returns `TodosState | null`. Nothing in the app uses `as`.
This is the change with the clearest payoff: stored state is untrusted input, and a cast there
is a lie the checker then propagates through every component.

**Exhaustiveness through a `never` parameter.** With `as never` banned, the switch in the
reducer ends at `unreachable(action)`, where `unreachable` takes a parameter of type `never`.
Adding an action variant without a case turns into a compile error at that call. The ordinary
`assertNever` idiom was always the better one; sound mode just removes the shortcut.

**Function-typed callback props, not method syntax.** Sound mode checks methods declared in
non-`.d.ts` files contravariantly, so `onSelect(filter: Filter): void` and
`onSelect: (filter: Filter) => void` finally mean the same thing. The props interfaces use the
property form, which is what the bivariant method form was only pretending to be.

Two gates that changed nothing here, listed so the set is complete. Writing through a union-typed
reference must satisfy every member (TS100070); the reducer narrows on `action.type` before
touching anything, so its writes are ordinary single-member writes. Generic object spread is
typed as `Omit<A, keyof B> & B` and a concrete conflict is reported (TS100073); every spread
here overrides a field with the same type it already had, which is not a conflict.

React and the DOM types are a trust boundary: they are declared in `.d.ts` files, so consuming
them is checked with ordinary rules. None of the gates above fire on React's own types, which
is the reason an unmodified React 19 app can be made sound-clean at all.

## Measured

Type check, median of five runs each, on the same sources:

| | diagnostics | wall time |
| --- | --- | --- |
| `tsc -p tsconfig.json` (sound on) | 0 | 0.08 s |
| `tsc --sound false -p tsconfig.json` | 0 | 0.08 s |

Both exit 0. No `TS2589`, `TS2859`, `fatal error` or `panic:` appeared in stderr in either mode.
The app is too small for the timing difference to be meaningful; the point of the number is that
sound mode did not introduce a pathological cost, not that it is free at scale.

Production build, `npm run build`:

| Asset | Size | Gzipped |
| --- | --- | --- |
| `dist/index.html` | 0.41 kB | 0.27 kB |
| `dist/assets/index-*.css` | 1.02 kB | 0.50 kB |
| `dist/assets/index-*.js` | 226.94 kB | 70.89 kB |

Sound mode is type-check only, so the emitted bundle is identical either way.
