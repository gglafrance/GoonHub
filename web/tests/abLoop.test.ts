import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'bun:test';
import { shallowRef } from 'vue';
import { useABLoop } from '../app/composables/useABLoop';
import { mountComposable, stubGlobals, vueGlobals } from './helpers/composable';
import { FakePlayer } from './helpers/fakePlayer';

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals(vueGlobals());
});
afterAll(() => restore());

type Loop = ReturnType<typeof useABLoop>;

let player: FakePlayer;
let loop: Loop;
let unmount: () => void;

beforeEach(() => {
    player = new FakePlayer();
    const mounted = mountComposable(() =>
        useABLoop(shallowRef(player) as unknown as Parameters<typeof useABLoop>[0]),
    );
    loop = mounted.result;
    unmount = mounted.unmount;
});

const at = (time: number, action: () => void) => {
    player.time = time;
    action();
};
const looping = () => player.listeners('timeupdate') > 0;
const state = () => [loop.enabled.value, loop.pointA.value, loop.pointB.value, looping()];

describe('A/B loop', () => {
    test('the O key sets A, then B with the loop on, then clears', () => {
        at(10, loop.toggle);
        expect(state()).toEqual([false, 10, null, false]);
        at(20, loop.toggle);
        expect(state()).toEqual([true, 10, 20, true]);
        loop.toggle();
        expect(state()).toEqual([false, null, null, false]);
    });

    test('playing past B goes back to A, only while the loop is on', () => {
        loop.setRange(10, 20);
        player.playTo(19.9);
        expect(player.seeks).toEqual([]);
        player.playTo(20);
        expect(player.seeks).toEqual([10]);
        loop.toggleEnabled();
        player.playTo(25);
        expect(player.seeks).toEqual([10]);
    });

    test('B can be set first; A at or after B is refused, and B at or before A', () => {
        at(20, loop.setEnd);
        expect(state()).toEqual([false, null, 20, false]);
        at(20, loop.setStart);
        expect(loop.pointA.value).toBeNull();
        at(10, loop.setStart);
        expect(state()).toEqual([true, 10, 20, true]);
        at(10, loop.setEnd);
        expect(loop.pointB.value).toBe(20);
    });

    test('moving a point keeps the loop on, and turns it on again when it was off', () => {
        loop.setRange(10, 20);
        at(12, loop.setStart);
        expect(state()).toEqual([true, 12, 20, true]);
        expect(player.listeners('timeupdate')).toBe(1);
        loop.toggleEnabled();
        expect(state()).toEqual([false, 12, 20, false]);
        at(18, loop.setEnd);
        expect(state()).toEqual([true, 12, 18, true]);
    });

    test('a marker range turns the loop on or off as asked', () => {
        loop.setRange(5, 5);
        expect(state()).toEqual([false, null, null, false]);
        loop.setRange(5, 8, false);
        expect(state()).toEqual([false, 5, 8, false]);
        loop.setRange(6, 9);
        expect(state()).toEqual([true, 6, 9, true]);
        loop.setRange(7, 9, false);
        expect(state()).toEqual([false, 7, 9, false]);
    });

    test('the loop cannot be turned on without both points', () => {
        at(10, loop.setStart);
        loop.toggleEnabled();
        expect(state()).toEqual([false, 10, null, false]);
    });

    test('the buttons seek to a point, to the beginning when it is not set', () => {
        loop.seekToStart();
        loop.seekToEnd();
        loop.setRange(10, 20);
        loop.seekToStart();
        loop.seekToEnd();
        expect(player.seeks).toEqual([0, 0, 10, 20]);
    });

    test('positions on the progress bar follow the duration of the player', () => {
        loop.setRange(10, 25);
        expect([loop.progressA.value, loop.progressB.value]).toEqual([10, 25]);
        player.length = 50;
        player.trigger('durationchange');
        expect([loop.progressA.value, loop.progressB.value]).toEqual([20, 50]);
        player.length = 0;
        player.trigger('loadedmetadata');
        expect([loop.progressA.value, loop.progressB.value]).toEqual([null, null]);
        expect(loop.formattedA.value).toBe('0:10.00');
        expect(loop.hasPoints.value).toBe(true);
    });

    test('nothing listens to the playback once the page is left', () => {
        loop.setRange(10, 20);
        unmount();
        expect(state()).toEqual([false, null, null, false]);
    });
});
