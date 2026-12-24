import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'bun:test';
import { ref, type Ref } from 'vue';
import type { TriageSceneDetails } from '../app/composables/useTriageSceneDetails';
import { useTriageActions } from '../app/composables/useTriageActions';
import type { Tag } from '../app/types/tag';
import { createSerialEdits } from '../app/utils/serialEdits';
import { mountComposable, settle, stubGlobals, vueGlobals } from './helpers/composable';

const tag = (id: number) => ({ id, name: `Tag ${id}`, color: '#fff' }) as Tag;
const actor = (id: number) => ({ id, name: `Actor ${id}` });

// What the server holds, and the requests waiting for their answer (null: answered at once)
let server: { tags: Record<number, number[]>; actors: Record<number, number[]> };
let waiting: (() => void)[] | null = null;
let refused: number[] = [];
let nextId = 100;

const answer = async <T>(apply: () => T): Promise<T> => {
    if (waiting) await new Promise<void>((resolve) => waiting!.push(resolve));
    return apply();
};
/** Answers the requests in flight, then those they were holding back. */
const flush = async (order: 'sent' | 'reversed' = 'sent') => {
    while (waiting?.length) {
        const batch = waiting.splice(0);
        if (order === 'reversed') batch.reverse();
        for (const resolve of batch) {
            resolve();
            await settle();
        }
    }
};

let restore: () => void;
beforeAll(() => {
    restore = stubGlobals({
        ...vueGlobals(),
        createSerialEdits,
        useMyPermissions: () => ({ has: () => true }),
        useApiScenes: () => ({}),
        useApiStudios: () => ({}),
        useApiAdmin: () => ({}),
        useApiTags: () => ({
            setSceneTags: (id: number, ids: number[]) =>
                answer(() => {
                    if (ids.some((t) => refused.includes(t))) throw new Error('Refused');
                    server.tags[id] = ids;
                    return { data: ids.map(tag) };
                }),
            createTag: async (name: string) => ({ ...tag(nextId++), name }),
        }),
        useApiActors: () => ({
            setSceneActors: (id: number, ids: number[]) =>
                answer(() => {
                    server.actors[id] = ids;
                    return { data: ids.map(actor) };
                }),
            createActor: async ({ name }: { name: string }) => ({ ...actor(nextId++), name }),
        }),
    });
});
afterAll(() => restore());

const scene = (id: number, tags: number[] = [], actors: number[] = []) =>
    ({
        id,
        scene: { id, title: `Scene ${id}` },
        missing: false,
        tags: tags.map(tag),
        actors: actors.map(actor),
        studio: null,
        rating: 0,
        liked: false,
    }) as unknown as TriageSceneDetails;

let current: Ref<TriageSceneDetails | null>;
let currentId: Ref<number | null>;
let actions: ReturnType<typeof useTriageActions>;
let messages: string[];
let invalidated: number[];

const show = (details: TriageSceneDetails) => {
    current.value = details;
    currentId.value = details.id;
};

beforeEach(() => {
    server = { tags: {}, actors: {} };
    waiting = null;
    refused = [];
    nextId = 100;
    messages = [];
    invalidated = [];
    current = ref(null);
    currentId = ref(null);
    const say = (message: string) => messages.push(message);
    actions = mountComposable(() =>
        useTriageActions({
            current,
            details: {
                update: () => {},
                invalidate: (id: number) => invalidated.push(id),
            },
            queue: { currentId, touch: () => {} },
            toasts: { show: say, error: say },
            advance: async () => {},
        } as unknown as Parameters<typeof useTriageActions>[0]),
    ).result;
    show(scene(1, [1], [1]));
});

const tags = () => current.value!.tags.map((t) => t.id);
const actors = () => current.value!.actors.map((a) => a.id);

describe('triage edits', () => {
    test('a tag is added, created or removed, and told', async () => {
        await actions.addTag(tag(2));
        await actions.addTag(tag(2));
        expect(await actions.createTag('New')).toMatchObject({ id: 100, name: 'New' });
        await actions.removeTag(1);
        await actions.removeTag(9);
        expect(tags()).toEqual([2, 100]);
        expect(server.tags[1]).toEqual([2, 100]);
        expect(messages).toEqual([
            'Tag "Tag 2" added',
            'Tag "New" created and added',
            'Tag "Tag 1" removed',
        ]);
    });

    test('an actor is added, created or removed, and told', async () => {
        await actions.addActor(actor(2));
        await actions.addActor(actor(2));
        await actions.createActor('New');
        await actions.removeActor(1);
        expect(actors()).toEqual([2, 100]);
        expect(server.actors[1]).toEqual([2, 100]);
        expect(messages).toEqual(['Actor 2 added', 'New created and added', 'Actor 1 removed']);
    });

    test('quick edits do not undo each other', async () => {
        waiting = [];
        void actions.addTag(tag(2));
        void actions.addTag(tag(3));
        void actions.removeTag(1);
        void actions.addActor(actor(2));
        void actions.addActor(actor(3));
        await flush('reversed');
        expect(server.tags[1]).toEqual([2, 3]);
        expect(tags()).toEqual([2, 3]);
        expect(server.actors[1]).toEqual([1, 2, 3]);
        expect(actors()).toEqual([1, 2, 3]);
    });

    test('a refused edit does not take the next one with it', async () => {
        refused = [2];
        waiting = [];
        void actions.addTag(tag(2));
        void actions.addTag(tag(3));
        await flush();
        expect(tags()).toEqual([1, 3]);
        expect(messages).toEqual(['Refused', 'Tag "Tag 3" added']);
    });

    test('a refused change leaves the scene as it was', async () => {
        refused = [2];
        await actions.addTag(tag(2));
        expect(tags()).toEqual([1]);
        expect(messages).toEqual(['Refused']);
    });

    test('nothing is changed while the next scene is loading', async () => {
        currentId.value = 2;
        await actions.addTag(tag(2));
        expect(server.tags).toEqual({});
    });

    test('a change answered after the scene was left does not touch the next one', async () => {
        waiting = [];
        void actions.addTag(tag(2));
        show(scene(2, [5]));
        await flush();
        expect(server.tags[1]).toEqual([1, 2]);
        expect(tags()).toEqual([5]);
        expect(invalidated).toEqual([1]);
    });
});
