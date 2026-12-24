/**
 * Edits of values the API replaces as a whole (the tags of a scene): an edit waits for the one
 * before it on the same key and starts from its result, so that two quick edits never undo each
 * other. Tests in web/tests/serialEdits.test.ts.
 *
 * `edit` gets the value to change and returns the one saved (the value it got when it was
 * refused); `shown` is the value to start from when no edit is running.
 */
export function createSerialEdits<T>() {
    const running = new Map<number, Promise<T>>();
    return async (key: number, shown: T, edit: (value: T) => Promise<T>): Promise<void> => {
        const previous = running.get(key);
        const run = previous ? previous.then(edit) : edit(shown);
        running.set(key, run);
        try {
            await run;
        } finally {
            if (running.get(key) === run) running.delete(key);
        }
    };
}
