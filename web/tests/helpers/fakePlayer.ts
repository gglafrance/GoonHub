/** The part of a video.js player the composables use: events, position and play state. */
export class FakePlayer {
    private handlers = new Map<string, Set<() => void>>();
    time = 0;
    length = 100;
    isPaused = true;
    seeks: number[] = [];

    on(name: string, fn: () => void) {
        if (!this.handlers.has(name)) this.handlers.set(name, new Set());
        this.handlers.get(name)!.add(fn);
    }
    off(name: string, fn: () => void) {
        this.handlers.get(name)?.delete(fn);
    }
    trigger(name: string) {
        for (const fn of [...(this.handlers.get(name) ?? [])]) fn();
    }
    listeners(name: string) {
        return this.handlers.get(name)?.size ?? 0;
    }
    currentTime(time?: number) {
        if (time !== undefined) {
            this.seeks.push(time);
            this.time = time;
        }
        return this.time;
    }
    duration() {
        return this.length;
    }
    play() {
        this.isPaused = false;
        this.trigger('play');
        return Promise.resolve();
    }
    pause() {
        this.isPaused = true;
        this.trigger('pause');
    }
    paused() {
        return this.isPaused;
    }
    /** Plays to a position: the time moves, then the event. */
    playTo(time: number) {
        this.time = time;
        this.trigger('timeupdate');
    }
}
