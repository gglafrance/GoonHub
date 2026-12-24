import { expect, test } from 'bun:test';
import type { TagSort } from '../app/types/settings';
import { nextCountSort, sortByNameOrCount } from '../app/utils/countSort';

const items = [
    { name: 'b', scene_count: 2 },
    { name: 'C' },
    { name: 'a', scene_count: 2 },
    { name: 'd', scene_count: 5 },
];
const names = (sort: TagSort) => sortByNameOrCount(items, sort).map((i) => i.name);

test('sorts by name or by scene count, the same counts by name', () => {
    expect(names('az')).toEqual(['a', 'b', 'C', 'd']);
    expect(names('za')).toEqual(['d', 'C', 'b', 'a']);
    expect(names('most')).toEqual(['d', 'a', 'b', 'C']);
    expect(names('least')).toEqual(['C', 'a', 'b', 'd']);
    // the list given is left as it is
    expect(items.map((i) => i.name)).toEqual(['b', 'C', 'a', 'd']);
});

test('the sort button goes through the four orders', () => {
    const seen: TagSort[] = ['az'];
    for (let i = 0; i < 4; i++) seen.push(nextCountSort(seen.at(-1)!));
    expect(seen).toEqual(['az', 'za', 'most', 'least', 'az']);
});
