import type { Filter } from "../state/todos";

const OPTIONS: readonly Filter[] = ["all", "active", "completed"];

export interface FilterBarProps {
    readonly current: Filter;
    readonly remaining: number;
    readonly completedCount: number;
    // Function-typed properties, not `onSelect(filter: Filter): void` method syntax: sound mode
    // checks methods declared here contravariantly, so the two now mean the same thing and the
    // property form says so plainly.
    readonly onSelect: (filter: Filter) => void;
    readonly onClearCompleted: () => void;
}

export function FilterBar({ current, remaining, completedCount, onSelect, onClearCompleted }: FilterBarProps) {
    return (
        <footer className="filter-bar">
            <span className="count">{remaining} left</span>
            <nav aria-label="Filter todos">
                {OPTIONS.map(option => (
                    <button
                        key={option}
                        type="button"
                        className={option === current ? "filter active" : "filter"}
                        aria-current={option === current}
                        onClick={() => onSelect(option)}
                    >
                        {option}
                    </button>
                ))}
            </nav>
            <button type="button" className="link" disabled={completedCount === 0} onClick={onClearCompleted}>
                Clear completed
            </button>
        </footer>
    );
}
