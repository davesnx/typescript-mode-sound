import { useState } from "react";
import type { Todo } from "../state/todos";

export interface TodoItemProps {
    readonly todo: Todo;
    readonly onToggle: (id: string) => void;
    readonly onRemove: (id: string) => void;
    readonly onEdit: (id: string, text: string) => void;
}

export function TodoItem({ todo, onToggle, onRemove, onEdit }: TodoItemProps) {
    const [draft, setDraft] = useState<string | null>(null);

    if (draft !== null) {
        const pending = draft;
        const commit = () => {
            onEdit(todo.id, pending);
            setDraft(null);
        };

        return (
            <li className="todo">
                <input
                    className="todo-edit"
                    aria-label={`Edit ${todo.text}`}
                    value={draft}
                    autoFocus
                    onChange={event => setDraft(event.target.value)}
                    onBlur={commit}
                    onKeyDown={event => {
                        if (event.key === "Enter") {
                            commit();
                        }
                        if (event.key === "Escape") {
                            setDraft(null);
                        }
                    }}
                />
            </li>
        );
    }

    return (
        <li className="todo">
            <label className="todo-label">
                <input
                    type="checkbox"
                    checked={todo.completed}
                    onChange={() => onToggle(todo.id)}
                />
                <span className={todo.completed ? "todo-text done" : "todo-text"}>{todo.text}</span>
            </label>
            <button type="button" className="link" onClick={() => setDraft(todo.text)}>Edit</button>
            <button type="button" className="link" aria-label={`Delete ${todo.text}`} onClick={() => onRemove(todo.id)}>
                &times;
            </button>
        </li>
    );
}
