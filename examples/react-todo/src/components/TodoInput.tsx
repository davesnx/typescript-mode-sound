import type { FormEvent } from "react";
import { useState } from "react";

export interface TodoInputProps {
    readonly onAdd: (text: string) => void;
    // `| undefined` is required: exactOptionalPropertyTypes is on, and App passes
    // `placeholder={...}` with an expression that can be undefined.
    readonly placeholder?: string | undefined;
}

export function TodoInput({ onAdd, placeholder }: TodoInputProps) {
    const [text, setText] = useState("");

    function submit(event: FormEvent<HTMLFormElement>): void {
        event.preventDefault();
        onAdd(text);
        setText("");
    }

    return (
        <form className="todo-input" onSubmit={submit}>
            <input
                aria-label="New todo"
                value={text}
                placeholder={placeholder ?? "What needs doing?"}
                onChange={event => setText(event.target.value)}
            />
            <button type="submit" disabled={text.trim() === ""}>Add</button>
        </form>
    );
}
