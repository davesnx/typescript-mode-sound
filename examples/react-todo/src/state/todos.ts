export interface Todo {
    readonly id: string;
    readonly text: string;
    readonly completed: boolean;
}

export type Filter = "all" | "active" | "completed";

export interface TodosState {
    readonly todos: readonly Todo[];
    readonly filter: Filter;
}

export type TodosAction =
    | { readonly type: "add"; readonly text: string; }
    | { readonly type: "toggle"; readonly id: string; }
    | { readonly type: "remove"; readonly id: string; }
    | { readonly type: "edit"; readonly id: string; readonly text: string; }
    | { readonly type: "clearCompleted"; }
    | { readonly type: "setFilter"; readonly filter: Filter; };

export const initialState: TodosState = { todos: [], filter: "all" };

// Sound mode rejects `x as never`, so exhaustiveness is proved by a parameter of type `never`.
function unreachable(value: never): never {
    throw new Error(`Unhandled todos case: ${JSON.stringify(value)}`);
}

export function todosReducer(state: TodosState, action: TodosAction): TodosState {
    switch (action.type) {
        case "add": {
            const text = action.text.trim();
            if (text === "") {
                return state;
            }
            const todo: Todo = { id: crypto.randomUUID(), text, completed: false };
            return { ...state, todos: [...state.todos, todo] };
        }
        case "toggle": {
            const { id } = action;
            return { ...state, todos: state.todos.map(todo => todo.id === id ? { ...todo, completed: !todo.completed } : todo) };
        }
        case "remove": {
            const { id } = action;
            return { ...state, todos: state.todos.filter(todo => todo.id !== id) };
        }
        case "edit": {
            const { id } = action;
            const text = action.text.trim();
            if (text === "") {
                return { ...state, todos: state.todos.filter(todo => todo.id !== id) };
            }
            return { ...state, todos: state.todos.map(todo => todo.id === id ? { ...todo, text } : todo) };
        }
        case "clearCompleted":
            return { ...state, todos: state.todos.filter(todo => !todo.completed) };
        case "setFilter":
            return { ...state, filter: action.filter };
        default:
            return unreachable(action);
    }
}

export function visibleTodos(todos: readonly Todo[], filter: Filter): readonly Todo[] {
    switch (filter) {
        case "all":
            return todos;
        case "active":
            return todos.filter(todo => !todo.completed);
        case "completed":
            return todos.filter(todo => todo.completed);
        default:
            return unreachable(filter);
    }
}

const STORAGE_KEY = "sound-react-todo";

function isFilter(value: unknown): value is Filter {
    return value === "all" || value === "active" || value === "completed";
}

function isTodo(value: unknown): value is Todo {
    return typeof value === "object" && value !== null
        && "id" in value && typeof value.id === "string"
        && "text" in value && typeof value.text === "string"
        && "completed" in value && typeof value.completed === "boolean";
}

// The stored JSON is untrusted input. It is validated field by field: sound mode leaves no
// four-character escape (`as never`) to skip this with, and a plain `as TodosState` would be a
// lie the checker then propagates through the whole app.
export function decodeTodosState(value: unknown): TodosState | null {
    if (typeof value !== "object" || value === null) {
        return null;
    }
    if (!("filter" in value) || !("todos" in value)) {
        return null;
    }
    const { filter, todos: rawTodos } = value;
    if (!isFilter(filter) || !Array.isArray(rawTodos)) {
        return null;
    }
    const entries: readonly unknown[] = rawTodos;
    const todos: Todo[] = [];
    for (const entry of entries) {
        if (!isTodo(entry)) {
            return null;
        }
        todos.push(entry);
    }
    return { todos, filter };
}

export function loadTodosState(): TodosState {
    try {
        const raw = window.localStorage.getItem(STORAGE_KEY);
        if (raw === null) {
            return initialState;
        }
        return decodeTodosState(JSON.parse(raw)) ?? initialState;
    }
    catch (error: unknown) {
        console.warn("Discarding unreadable saved todos", error);
        return initialState;
    }
}

export function saveTodosState(state: TodosState): void {
    try {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
    }
    catch (error: unknown) {
        console.warn("Could not save todos", error);
    }
}
