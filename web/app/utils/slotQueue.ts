// A few things at a time, in order: the thumbnails of a full screen (the library map) load a
// handful at once instead of hundreds. Tested in web/tests/slotQueue.test.ts.

export interface Slot {
    /** Gives the slot back, or leaves the queue (safe to call twice). */
    release: () => void;
}

export function createSlotQueue(max: number) {
    let active = 0;
    const waiting: (() => void)[] = [];

    const next = () => {
        while (active < max && waiting.length) {
            active++;
            waiting.shift()!();
        }
    };

    /** Calls `run` as soon as a slot is free (right away when there is one). */
    const acquire = (run: () => void): Slot => {
        let state: 'waiting' | 'active' | 'done' = 'waiting';
        const start = () => {
            state = 'active';
            run();
        };
        waiting.push(start);
        next();
        return {
            release: () => {
                if (state === 'waiting') {
                    const i = waiting.indexOf(start);
                    if (i >= 0) waiting.splice(i, 1);
                } else if (state === 'active') {
                    active--;
                }
                state = 'done';
                next();
            },
        };
    };

    return { acquire };
}
