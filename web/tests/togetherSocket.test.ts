import {
    afterAll,
    afterEach,
    beforeAll,
    beforeEach,
    describe,
    expect,
    jest,
    test,
} from 'bun:test';
import { ref } from 'vue';
import { useTogetherSocket } from '../app/composables/useTogetherSocket';
import * as together from '../app/utils/together';
import * as togetherHistory from '../app/utils/togetherHistory';
import { mountComposable, stubGlobals, vueGlobals } from './helpers/composable';

class FakeSocket {
    static readonly OPEN = 1;
    static all: FakeSocket[] = [];
    readyState = 0;
    sent: { t: string }[] = [];
    onopen: () => void = () => {};
    onmessage: (ev: { data: string }) => void = () => {};
    onclose: (ev: { code: number }) => void = () => {};
    constructor(readonly url: string) {
        FakeSocket.all.push(this);
    }
    send(data: string) {
        this.sent.push(JSON.parse(data));
    }
    /** Closed by this side: the event comes later, nothing is received any more. */
    close() {
        this.readyState = 2;
    }
    open() {
        if (this.readyState !== 0) return;
        this.readyState = 1;
        this.onopen();
    }
    receive(message: unknown) {
        if (this.readyState === 1) this.onmessage({ data: JSON.stringify(message) });
    }
    drop(code = 1006) {
        this.readyState = 3;
        this.onclose({ code });
    }
}

const online = new Set<() => void>();

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        ...together,
        ...togetherHistory,
        reconnectDelay: () => 1000,
        WebSocket: FakeSocket,
        location: { protocol: 'https:', host: 'hub' },
        window: {
            addEventListener: (_: string, fn: () => void) => online.add(fn),
            removeEventListener: (_: string, fn: () => void) => online.delete(fn),
        },
        useTogetherEmotes: () => ({ load() {} }),
    });
});
afterAll(() => restore());

let room: ReturnType<typeof useTogetherSocket>;
let unmount: () => void;
beforeEach(() => {
    jest.useFakeTimers();
    FakeSocket.all = [];
    online.clear();
    const mounted = mountComposable(() => useTogetherSocket(ref('lobby')));
    room = mounted.result;
    unmount = mounted.unmount;
});
afterEach(() => {
    unmount();
    jest.useRealTimers();
});

const last = () => FakeSocket.all.at(-1)!;
const welcome = () => ({
    t: 'welcome',
    you: { id: 1 },
    config: {},
    lobby: {},
    state: { seq: 5 },
    server_time: Date.now(),
});
const join = () => {
    room.start();
    last().open();
    last().receive(welcome());
};
const chat = (id: number) => ({ t: 'chat', message: { id, text: `${id}` } });

describe('room socket', () => {
    test('is open once welcomed, and keeps the newest playback state', () => {
        room.start(true);
        expect(last().url).toBe('wss://hub/api/v1/together/lobbies/lobby/ws?v=5&anonymous=1');
        expect(room.status.value).toBe('connecting');
        last().open();
        expect(room.status.value).toBe('connecting');
        last().receive(welcome());
        expect(room.status.value).toBe('open');
        last().receive({ t: 'state', state: { seq: 4 } });
        expect(room.state.value?.seq).toBe(5);
        last().receive({ t: 'state', state: { seq: 6 } });
        expect(room.state.value?.seq).toBe(6);
    });

    test('comes back after a cut, not after a final close', () => {
        join();
        last().drop();
        expect(room.status.value).toBe('reconnecting');
        jest.advanceTimersByTime(1000);
        expect(FakeSocket.all).toHaveLength(2);
        last().open();
        last().receive(welcome());
        expect(room.status.value).toBe('open');
        last().receive({ t: 'bye', reason: 'kicked' });
        last().drop();
        expect(room.status.value).toBe('closed');
        expect(room.byeReason.value).toBe('kicked');
        expect(room.finalReason.value).toBe(together.byeReasonText('kicked'));
        jest.advanceTimersByTime(60_000);
        expect(FakeSocket.all).toHaveLength(2);
    });

    test('comes back at once when the browser is online again', () => {
        join();
        last().drop();
        for (const fn of online) fn();
        expect(FakeSocket.all).toHaveLength(2);
        jest.advanceTimersByTime(1000);
        expect(FakeSocket.all).toHaveLength(2);
    });

    test('has one connection when online again while it was reconnecting', () => {
        join();
        last().drop();
        jest.advanceTimersByTime(1000);
        const slow = last();
        for (const fn of online) fn();
        slow.open();
        last().open();
        for (const socket of FakeSocket.all.slice(1)) socket.receive(welcome());
        for (const socket of FakeSocket.all.slice(1)) socket.receive(chat(1));
        expect(room.chat.value).toHaveLength(1);
        expect(FakeSocket.all.filter((s) => s.readyState === 1)).toHaveLength(1);
        expect(room.status.value).toBe('open');
    });

    test('a silent connection is closed', () => {
        join();
        jest.advanceTimersByTime(44_000);
        expect(last().readyState).toBe(1);
        jest.advanceTimersByTime(10_000);
        expect(last().readyState).toBe(2);
    });

    test('says nothing and does not come back once left', () => {
        join();
        const socket = last();
        unmount();
        expect(socket.readyState).toBe(2);
        expect(room.send({ t: 'ping', id: 1, c: 0 })).toBe(false);
        jest.advanceTimersByTime(60_000);
        expect(FakeSocket.all).toHaveLength(1);
        expect(online.size).toBe(0);
    });
});
