import { beforeEach, expect, test } from 'bun:test';
import { useSilentActorMatcher } from '../app/composables/useSilentActorMatcher';
import { useBulkRequestCache } from '../app/composables/useBulkRequestCache';
import { actorInputFromPerformer } from '../app/utils/metadataFields';
import type { PornDBPerformerDetails, PornDBScenePerformer } from '../app/types/porndb';

const performer = (name: string) => ({ id: `p-${name}`, name, image: `${name}.jpg` });
const match = (...names: string[]) => names.map(performer) as PornDBScenePerformer[];

const FULL: PornDBPerformerDetails = {
    id: 'found',
    slug: 'found',
    name: 'Ann',
    image: 'ann-full.jpg',
    bio: 'bio',
    aliases: ['Annie'],
    gender: 'Female',
    birthday: '1990-01-02',
    deathday: '2020-01-02',
    astrology: 'Capricorn',
    birthplace: 'Paris',
    ethnicity: 'e',
    nationality: 'French',
    career_start_year: 2010,
    career_end_year: 2015,
    height: 170,
    weight: 60,
    measurements: 'm',
    cupsize: 'C',
    hair_colour: 'Brown',
    eye_colour: 'Green',
    tattoos: 't',
    piercings: 'p',
    fake_boobs: false,
    same_sex_only: true,
};

let calls: string[];
let created: Record<string, unknown>[];
let known: Record<string, number>;
let found: { id: string; name: string; image?: string }[];
let details: () => PornDBPerformerDetails;
let refused: string[];

beforeEach(() => {
    calls = [];
    created = [];
    known = {};
    found = [{ id: 'found', name: 'Ann (search)', image: 'ann-search.jpg' }];
    details = () => FULL;
    refused = [];
    Object.assign(globalThis, {
        actorInputFromPerformer,
        useApiActors: () => ({
            resolveActor: async (name: string) => {
                calls.push(`resolve ${name}`);
                return known[name] ? { data: { id: known[name], name } } : null;
            },
            createActor: async (input: Record<string, unknown>) => {
                calls.push(`create ${input.name}`);
                if (refused.includes(String(input.name))) throw new Error('refused');
                created.push(input);
                return { id: 100 + created.length, ...input };
            },
            fetchSceneActors: async () => ({ data: [{ id: 1 }] }),
            setSceneActors: async (scene: number, ids: number[]) => {
                calls.push(`link ${scene}: ${ids}`);
            },
        }),
        useApiPornDB: () => ({
            searchPornDBPerformers: async (name: string) => {
                calls.push(`search ${name}`);
                return found;
            },
            getPornDBPerformer: async (id: string) => {
                calls.push(`details ${id}`);
                return details();
            },
        }),
    });
});

test('a performer known by name or alias is linked, nothing is created', async () => {
    known = { Ann: 7 };
    const result = await useSilentActorMatcher().matchActors(5, match('Ann'));
    expect(result).toEqual({ actorIds: [1, 7], created: 0, errors: [] });
    expect(calls).toEqual(['resolve Ann', 'link 5: 1,7']);
});

test('an unknown performer is created with the details of ThePornDB', async () => {
    const result = await useSilentActorMatcher().matchActors(5, match('Ann'));
    expect(result).toEqual({ actorIds: [1, 101], created: 1, errors: [] });
    expect(calls).toEqual([
        'resolve Ann',
        'search Ann',
        'details found',
        'create Ann',
        'link 5: 1,101',
    ]);
    expect(created).toEqual([
        {
            name: 'Ann',
            aliases: ['Annie'],
            image_url: 'ann-full.jpg',
            gender: 'Female',
            birthday: '1990-01-02',
            birthplace: 'Paris',
            ethnicity: 'e',
            nationality: 'French',
            height_cm: 170,
            weight_kg: 60,
            measurements: 'm',
            cupsize: 'C',
            hair_color: 'Brown',
            eye_color: 'Green',
            tattoos: 't',
            piercings: 'p',
            career_start_year: 2010,
            career_end_year: 2015,
            fake_boobs: false,
            same_sex_only: true,
        },
    ]);
});

test('the name of ThePornDB may be a known actor', async () => {
    known = { Ann: 7 };
    const result = await useSilentActorMatcher().matchActors(5, match('Anna'));
    expect(result.actorIds).toEqual([1, 7]);
    expect(created).toEqual([]);
});

test('without details, the search result is used, then the performer of the scene', async () => {
    details = () => {
        throw new Error('down');
    };
    await useSilentActorMatcher().matchActors(5, match('Ann'));
    expect(created).toEqual([{ name: 'Ann (search)', image_url: 'ann-search.jpg' }]);

    created = [];
    refused = ['Ann (search)'];
    await useSilentActorMatcher().matchActors(5, match('Ann'));
    expect(created).toEqual([{ name: 'Ann', image_url: 'Ann.jpg' }]);

    created = [];
    found = [];
    await useSilentActorMatcher().matchActors(5, match('Ann'));
    expect(created).toEqual([{ name: 'Ann', image_url: 'Ann.jpg' }]);
});

test('an actor that cannot be created is reported, the others are linked', async () => {
    found = [];
    refused = ['Bob'];
    const result = await useSilentActorMatcher().matchActors(5, match('Bob', '', 'Cid'));
    expect(result).toEqual({
        actorIds: [1, 101],
        created: 1,
        errors: ['Failed to create actor "Bob": Error: refused'],
    });
    expect(calls.at(-1)).toBe('link 5: 1,101');
});

test('the cache of a bulk run avoids asking twice for the same performer', async () => {
    const cache = useBulkRequestCache();
    const { matchActors } = useSilentActorMatcher();
    await matchActors(5, match('Ann'), cache);
    calls = [];
    const again = await matchActors(6, match('ANN'), cache);
    expect(again).toEqual({ actorIds: [1, 101], created: 0, errors: [] });
    expect(calls).toEqual(['link 6: 1,101']);
});
