import {
    useEffect,
    useReducer,
} from "react";
import { FilterBar } from "./components/Filter";
import { TodoInput } from "./components/TodoInput";
import { TodoList } from "./components/TodoList";
import {
    loadTodosState,
    saveTodosState,
    todosReducer,
    visibleTodos,
} from "./state/todos";

export function App() {
    const [state, dispatch] = useReducer(todosReducer, undefined, loadTodosState);

    useEffect(() => {
        saveTodosState(state);
    }, [state]);

    const visible = visibleTodos(state.todos, state.filter);
    const remaining = state.todos.filter(todo => !todo.completed).length;

    return (
        <main className="app">
            <h1>Todos</h1>
            <TodoInput
                onAdd={text => dispatch({ type: "add", text })}
                placeholder={state.todos.length === 0 ? "Your first task" : undefined}
            />
            <TodoList
                todos={visible}
                onToggle={id => dispatch({ type: "toggle", id })}
                onRemove={id => dispatch({ type: "remove", id })}
                onEdit={(id, text) => dispatch({ type: "edit", id, text })}
            />
            <FilterBar
                current={state.filter}
                remaining={remaining}
                completedCount={state.todos.length - remaining}
                onSelect={filter => dispatch({ type: "setFilter", filter })}
                onClearCompleted={() => dispatch({ type: "clearCompleted" })}
            />
        </main>
    );
}
