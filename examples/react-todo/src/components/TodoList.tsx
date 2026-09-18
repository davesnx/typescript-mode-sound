import type { Todo } from "../state/todos";
import { TodoItem } from "./TodoItem";

export interface TodoListProps {
    // Mutable arrays are invariant under sound mode: a `Todo[]` prop would reject any array
    // whose element type is narrower than Todo. A readonly view has no write position, stays
    // covariant, and says what this component actually does with the list.
    readonly todos: readonly Todo[];
    readonly onToggle: (id: string) => void;
    readonly onRemove: (id: string) => void;
    readonly onEdit: (id: string, text: string) => void;
}

export function TodoList({ todos, onToggle, onRemove, onEdit }: TodoListProps) {
    if (todos.length === 0) {
        return <p className="empty">Nothing to show.</p>;
    }

    return (
        <ul className="todo-list">
            {todos.map(todo => (
                <TodoItem
                    key={todo.id}
                    todo={todo}
                    onToggle={onToggle}
                    onRemove={onRemove}
                    onEdit={onEdit}
                />
            ))}
        </ul>
    );
}
